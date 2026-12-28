//go:build windows

package win32

import (
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/raster"
)

// ── 呈现链路（DIB + 脏区 BitBlt，逻辑与 platform/lcl 平移） ─────────
//
// 引擎交付 BGRA32 预乘像素（raster.Backing，帧线程复用）。Presenter 在
// 帧线程把脏区转换进 24bpp staged，主线程（WM_PAINT 的 BeginPaint HDC 或
// PresentNow 的 GetDC）只做行 memcpy + BitBlt/StretchBlt/FillRect。
//
// 历史与语义见 platform/lcl/present_windows.go：持久 DIB section、top-down
// 负高度、24bpp 不用 32bpp（GDI 混合路径把第 4 字节当 alpha）、闭环
// presenting/missed 槽、慢帧 inputBreath、needsFull 让位语义。
type Presenter struct {
	hwnd       uintptr
	clientSize func() geom.Size

	mu sync.RWMutex
	// plat 是持久 24bpp DIB section + 内存 DC。
	plat struct {
		hdc    uintptr
		hbm    uintptr
		old    uintptr
		pixels []byte
		w, h   int
		stride int
	}

	// repaint 请求窗口重绘（InvalidateRect + UpdateWindow，同步提交）。
	repaint func()

	staged []byte
	sw, sh int

	damage  geom.Rect
	frames  int
	painted int

	// post 请求主线程尽快呈现（PostMessage(WM_APP+n)）。
	post func()
	// presenting 是闭环槽：一条呈现消息在队列里或正在主线程画时保持 true，
	// 画完才允许投下一帧，避免 posted 队列压住硬件输入。
	presenting atomic.Bool
	// missed 表示"上一帧还在画时又来了新帧"：画完立刻补投一次。
	missed atomic.Bool
	// paintCostUs 是最近一次主线程提交的耗时（微秒）。
	paintCostUs atomic.Int64
	// stretchResize 为 true 时过渡帧整窗缩放；默认 1:1 + 背景填边。
	stretchResize bool
	background    geom.Color
	// dirty 表示 staged 里有尚未提交的新像素。
	dirty bool
	// allowPaint 表示当前 WM_PAINT 是 PresentDone 主动 Repaint 触发的。
	allowPaint atomic.Bool
	// needsFull 在"WM_PAINT 被让位给 posted 呈现"时置位。
	needsFull atomic.Bool
	// suppressPost 表示渲染已在主线程，present 不再投递消息。
	suppressPost atomic.Bool
}

// newPresenter 创建呈现器（clientSize 用于过渡帧尺寸校验）。
func newPresenter(hwnd uintptr, clientSize func() geom.Size) *Presenter {
	return &Presenter{hwnd: hwnd, clientSize: clientSize}
}

// PendingSubmit 表示有尚未提交的新帧或呈现消息在途。
func (p *Presenter) PendingSubmit() bool {
	p.mu.RLock()
	d := p.dirty
	p.mu.RUnlock()
	return d || p.presenting.Load()
}

// SetRepaint 设置重绘请求函数（Invalidate+Update）。
func (p *Presenter) SetRepaint(fn func()) {
	p.mu.Lock()
	p.repaint = fn
	p.mu.Unlock()
}

// SetResizePresent 设置过渡帧呈现方式与背景色。
func (p *Presenter) SetResizePresent(stretch bool, bg geom.Color) {
	p.mu.Lock()
	p.stretchResize = stretch
	p.background = bg
	p.mu.Unlock()
}

// SetPost 设置"请求主线程尽快呈现"的投递函数。
func (p *Presenter) SetPost(fn func()) {
	p.mu.Lock()
	p.post = fn
	p.mu.Unlock()
}

// SetSuppressPost 控制 present 是否还投递 posted 消息。
func (p *Presenter) SetSuppressPost(v bool) { p.suppressPost.Store(v) }

// Present 在主线程同步完成一次呈现。
func (p *Presenter) Present() {
	p.allowPaint.Store(true)
	p.RepaintNow()
	p.allowPaint.Store(false)
}

// PresentDone 在主线程处理完一条呈现消息后调用：同步提交 + 释放闭环槽。
func (p *Presenter) PresentDone() {
	p.allowPaint.Store(true)
	p.RepaintNow()
	p.allowPaint.Store(false)
	p.presenting.Store(false)
	if !p.missed.Swap(false) {
		return
	}
	if p.paintCostUs.Load() > int64(frameBudget) {
		time.AfterFunc(inputBreath, p.postMissed)
	} else {
		p.postMissed()
	}
}

// postMissed 补投一帧。
func (p *Presenter) postMissed() {
	if !p.presenting.CompareAndSwap(false, true) {
		return
	}
	p.mu.RLock()
	post := p.post
	p.mu.RUnlock()
	if post == nil {
		p.presenting.Store(false)
		return
	}
	post()
}

// RepaintNow 在主线程同步提交（Invalidate+Update → 立即 WM_PAINT）。
func (p *Presenter) RepaintNow() {
	p.mu.RLock()
	fn := p.repaint
	p.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// inputBreath / frameBudget 与 platform/lcl 同值（showcase §9 实证值）。
const (
	inputBreath = 1500 * time.Microsecond
	frameBudget = 16 * time.Millisecond
)

// breathIfSlow 在上一帧超预算时睡 inputBreath（帧泵 goroutine 调用）。
func (p *Presenter) breathIfSlow() {
	if p.paintCostUs.Load() > int64(frameBudget) {
		time.Sleep(inputBreath)
	}
}

// Submit 记录一帧合成结果（BGRA32 预乘 + 脏区；damage 空=整帧）。
func (p *Presenter) Submit(b *raster.Backing, damage geom.Rect) {
	if b == nil {
		return
	}
	w, h := b.W(), b.H()
	if w <= 0 || h <= 0 {
		return
	}
	p.mu.Lock()
	if p.staged == nil || p.sw != w || p.sh != h {
		p.staged = make([]byte, w*3*h)
		p.sw, p.sh = w, h
		// 新尺寸的新缓冲必须整帧拷贝：只拷部分 damage 会让其余区域留零
		// （窗口移出屏幕/拖回可视区后露出黑块）。
		damage = geom.Rect{}
	}
	x0, y0, x1, y1 := 0, 0, w, h
	if !damage.IsEmpty() {
		r := damage.Intersect(b.Bounds())
		if r.IsEmpty() {
			p.mu.Unlock()
			return
		}
		x0, y0 = int(r.Min.X), int(r.Min.Y)
		x1, y1 = int(r.Max.X), int(r.Max.Y)
	}
	src := b.Bytes()
	sstride := b.Stride()
	dstride := w * 3
	for y := y0; y < y1; y++ {
		srow := y * sstride
		drow := y * dstride
		for x := x0; x < x1; x++ {
			s := srow + x*4
			d := drow + x*3
			p.staged[d+0] = src[s+0] // B
			p.staged[d+1] = src[s+1] // G
			p.staged[d+2] = src[s+2] // R
		}
	}
	p.damage = damage
	p.frames++
	p.dirty = true
	p.mu.Unlock()
	if p.hwnd != 0 {
		p.invalidate(damage)
	}
}

// PaintTo 处理 WM_PAINT（在 BeginPaint 的 HDC 上提交）：
//   - 专用呈现（PresentDone 主动 Repaint 触发）：按帧脏区/整帧提交；
//   - 有在途新帧：让位给 posted 呈现，记 needsFull 覆盖系统重绘区；
//   - 其余系统重绘：只补 update（原生 rcPaint 语义）。
func (p *Presenter) PaintTo(hdc uintptr, update geom.Rect) {
	if p.allowPaint.Load() {
		p.paintRegion(hdc, geom.Rect{})
		return
	}
	if p.PendingSubmit() {
		p.needsFull.Store(true)
		return
	}
	if update.IsEmpty() {
		return
	}
	p.paintRegion(hdc, update)
}

// Paint 立即把最近一帧提交到窗口 DC（GetDC 路径，PresentNow/自检用）。
func (p *Presenter) Paint() bool {
	began := time.Now()
	if p.hwnd == 0 {
		return false
	}
	p.mu.RLock()
	buffered := p.staged != nil
	p.mu.RUnlock()
	if !buffered {
		return false
	}
	hdc, _, _ := procGetDC.Call(p.hwnd)
	if hdc == 0 {
		return false
	}
	ok := p.paintRegion(hdc, geom.Rect{})
	procReleaseDC.Call(p.hwnd, hdc)
	// GetDC 画完要验证区域，避免系统补发一次多余的 WM_PAINT。
	procValidateRect.Call(p.hwnd, 0)
	p.paintCostUs.Store(int64(time.Since(began)))
	return ok
}

// paintRegion 提交缓存帧；region 非空时只更新该区域。
func (p *Presenter) paintRegion(hdc uintptr, region geom.Rect) bool {
	began := time.Now()
	if p.hwnd == 0 {
		return false
	}
	p.mu.RLock()
	buffered := p.staged != nil
	p.mu.RUnlock()
	if !buffered || !p.submitRegion(hdc, region) {
		return false
	}
	p.mu.Lock()
	p.painted++
	p.mu.Unlock()
	p.paintCostUs.Store(int64(time.Since(began)))
	return true
}

// ensureBuffer 准备持久 DIB section 与像素视图；尺寸变化时重建。
func (p *Presenter) ensureBuffer(w, h int) bool {
	if p.plat.hdc != 0 && p.plat.w == w && p.plat.h == h && p.plat.pixels != nil {
		return true
	}
	p.releaseBuffer()
	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return false
	}
	bi := bitmapInfoHeader{
		Size: 40, Width: int32(w),
		Height: int32(-h), // 负高度 = top-down（第 0 行在内存起始处）
		Planes: 1, BitCount: 24, Compression: 0,
	}
	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(hdc,
		uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		procDeleteDC.Call(hdc)
		return false
	}
	old, _, _ := procSelectObject.Call(hdc, hbm)
	stride := ((w*24 + 31) / 32) * 4 // 24bpp 行按 4 字节对齐
	p.plat.hdc, p.plat.hbm, p.plat.old = hdc, hbm, old
	p.plat.w, p.plat.h, p.plat.stride = w, h, stride
	p.plat.pixels = unsafe.Slice((*byte)(bits), stride*h)
	return true
}

// releaseBuffer 释放 DIB 与内存 DC（恢复旧位图 → 删位图 → 删 DC）。
func (p *Presenter) releaseBuffer() {
	if p.plat.hdc != 0 {
		if p.plat.old != 0 {
			procSelectObject.Call(p.plat.hdc, p.plat.old)
		}
		if p.plat.hbm != 0 {
			procDeleteObject.Call(p.plat.hbm)
		}
		procDeleteDC.Call(p.plat.hdc)
	}
	p.plat.pixels = nil
	p.plat.hdc, p.plat.hbm, p.plat.old = 0, 0, 0
	p.plat.w, p.plat.h, p.plat.stride = 0, 0, 0
}

// submitRegion 把 staged（24bpp BGR）提交到目标 HDC。
//
// 遵循与 platform/lcl 完全一致的 resize 语义：尺寸吻合时按脏区/系统无效区
// 提交；尺寸失配（过渡帧）默认精确模式（1:1 交集 + 背景填边），只有
// SetResizePresent(true) 才整窗 StretchBlt。
func (p *Presenter) submitRegion(hdc uintptr, region geom.Rect) bool {
	p.mu.RLock()
	st := p.staged
	w, h := p.sw, p.sh
	damage := p.damage
	dirty := p.dirty
	gen := p.frames
	stretch := p.stretchResize
	bg := p.background
	p.mu.RUnlock()
	if st == nil || w <= 0 || h <= 0 || len(st) < w*3*h || hdc == 0 {
		return false
	}
	cw, ch := w, h
	scale := false
	if p.clientSize != nil {
		cs := p.clientSize()
		if cs.W > 0 && cs.H > 0 {
			cw, ch = int(cs.W), int(cs.H)
			scale = cw != w || ch != h
		}
	}
	if !p.ensureBuffer(w, h) {
		return false
	}

	r := geom.RectXYWH(0, 0, float32(w), float32(h))
	full := !dirty || p.needsFull.Swap(false)
	switch {
	case scale:
		if !full && !damage.IsEmpty() {
			if d := damage.Intersect(r); !d.IsEmpty() {
				r = d
			}
		}
	case !region.IsEmpty():
		if d := region.Intersect(r); !d.IsEmpty() {
			r = d
		} else {
			return false
		}
	case !full && !damage.IsEmpty():
		if d := damage.Intersect(r); !d.IsEmpty() {
			r = d
		}
	}
	x0, y0 := int(r.Min.X), int(r.Min.Y)
	x1, y1 := int(r.Max.X), int(r.Max.Y)

	// 行拷贝：staged 紧凑 BGR → DIB 行（真实 stride，4 字节对齐）。
	pl := &p.plat
	p.mu.RLock()
	if pl.stride > 0 && len(p.staged) >= w*3*h {
		for y := y0; y < y1; y++ {
			srow := y * w * 3
			drow := y * pl.stride
			copy(pl.pixels[drow+x0*3:drow+x1*3], p.staged[srow+x0*3:srow+x1*3])
		}
	}
	p.mu.RUnlock()

	// CPU 写 DIB 内存 → GDI 读取：批量提交前冲刷（MSDN DIB 读写序约定）。
	procGdiFlush.Call()
	blitDone := true
	if scale {
		if stretch {
			procSetStretchBltMode.Call(hdc, stretchColorOn)
			ret, _, _ := procStretchBlt.Call(hdc,
				0, 0, uintptr(cw), uintptr(ch),
				pl.hdc, 0, 0, uintptr(w), uintptr(h), bitbltSrcCopy)
			blitDone = ret != 0
		} else {
			plan := exactPresentPlan(w, h, cw, ch)
			cp := plan.Copy
			procBitBlt.Call(hdc, 0, 0, uintptr(int(cp.Max.X)), uintptr(int(cp.Max.Y)),
				pl.hdc, 0, 0, bitbltSrcCopy)
			if len(plan.Fill) > 0 {
				if bg.A == 0 && bg == (geom.Color{}) {
					bg = geom.RGBA(255, 255, 255)
				}
				ref := uintptr(bg.R) | uintptr(bg.G)<<8 | uintptr(bg.B)<<16
				brush, _, _ := procCreateSolidBrush.Call(ref)
				if brush != 0 {
					for _, f := range plan.Fill {
						fr := winRect{Left: int32(f.Min.X), Top: int32(f.Min.Y),
							Right: int32(f.Max.X), Bottom: int32(f.Max.Y)}
						procFillRect.Call(hdc, uintptr(unsafe.Pointer(&fr)), brush)
					}
					procDeleteObject.Call(brush)
				}
			}
		}
	} else {
		ret, _, _ := procBitBlt.Call(hdc,
			uintptr(x0), uintptr(y0), uintptr(x1-x0), uintptr(y1-y0),
			pl.hdc, uintptr(x0), uintptr(y0), bitbltSrcCopy)
		blitDone = ret != 0
	}
	if !blitDone {
		return false
	}
	p.markPresented(gen)
	return true
}

// markPresented 清掉"有新像素"标记；提交期间若又来了新帧则保留标记。
func (p *Presenter) markPresented(gen int) {
	p.mu.Lock()
	if p.frames == gen {
		p.dirty = false
	}
	p.mu.Unlock()
}

// invalidate 请求把新帧提交到窗口（posted 消息优先于硬件输入与 WM_PAINT）。
func (p *Presenter) invalidate(damage geom.Rect) {
	if p.suppressPost.Load() {
		return
	}
	p.mu.RLock()
	post := p.post
	repaint := p.repaint
	p.mu.RUnlock()
	if post != nil {
		if !p.presenting.CompareAndSwap(false, true) {
			p.missed.Store(true)
			return
		}
		p.breathIfSlow()
		post()
		return
	}
	if repaint != nil {
		repaint()
	}
}

// Stats 返回呈现统计。
func (p *Presenter) Stats() platform.PresentStats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return platform.PresentStats{
		Frames:        p.frames,
		Painted:       p.painted,
		LastDamage:    p.damage,
		Buffered:      p.staged != nil,
		LastPaintCost: time.Duration(p.paintCostUs.Load()),
	}
}

// Close 释放平台资源（可重复调用）。
func (p *Presenter) Close() {
	p.mu.Lock()
	p.staged = nil
	p.sw, p.sh = 0, 0
	p.dirty = false
	p.post = nil
	p.repaint = nil
	p.mu.Unlock()
	p.presenting.Store(false)
	p.missed.Store(false)
	p.releaseBuffer()
}

// exactPresentPlan 描述一帧过渡呈现（帧尺寸 ≠ 客户区）的几何方案。
//
// 语义与成熟框架一致：**内容永不缩放**。只把帧与客户区的交集按 1:1
// 画到客户区左上角（窗口缩小时自然成为裁剪），客户区多出的条带用背景色
// 填住，等下一帧（尺寸吻合）覆盖。
type presentPlan struct {
	Copy geom.Rect
	Fill []geom.Rect
}

func exactPresentPlan(fw, fh, cw, ch int) presentPlan {
	var p presentPlan
	iw, ih := fw, fh
	if cw < iw {
		iw = cw
	}
	if ch < ih {
		ih = ch
	}
	if iw <= 0 || ih <= 0 {
		return p
	}
	p.Copy = geom.RectXYWH(0, 0, float32(iw), float32(ih))
	if cw > fw {
		p.Fill = append(p.Fill, geom.RectXYWH(float32(fw), 0, float32(cw-fw), float32(ch)))
	}
	if ch > fh {
		hx := fw
		if cw < hx {
			hx = cw
		}
		if hx > 0 {
			p.Fill = append(p.Fill, geom.RectXYWH(0, float32(fh), float32(hx), float32(ch-fh)))
		}
	}
	return p
}
