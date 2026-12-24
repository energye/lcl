//go:build windows

package lclhost

import (
	"syscall"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
)

// Win32 呈现：合成器产出 BGRA32 预乘内存帧，最终画到窗口上。
//
// 呈现采用**持久 DIB section + 逐帧 BitBlt**（WPF 前身/Qt QBackingStore/
// WinForms 的同款语义）：主线程只把脏区行从 staged 拷进 DIB 内存，再在
// OnPaint 的画布 HDC 上 BitBlt 脏区。
//
// 历史与教训：
//   - 旧实现走 LCL TBitmap + LazIntfImage：每帧 LoadFromIntfImage 做**整张
//     位图**回灌（1080×1100 实测 1.6–3.2ms/帧，与脏区面积无关），成为稳态
//     动画帧的隐性主项（60Hz 下 ≈2% 整机 CPU，子树录制复用后被测量出）。
//   - 更早期曾 GetDC + StretchDIBits 写窗口：那是**画布生命周期外**的窗口
//     DC，与 DWM 重定向表面竞争会间歇性失败。现在写入点是 OnPaint 的
//     画布 HDC（与 LCL 自身 CopyRect 完全同一条 DC），语义等价于标准控件
//     绘制，不绕画布。
//
// 像素格式：24bpp BGR、top-down DIB（BitCount 24 + 负高度）。32bpp 的
// 第 4 字节在 GDI 混合路径上会被当 alpha 处理（矢量图元变全透明），不用。
//
// 线程模型：Frame 在帧泵 goroutine 记录**自有副本**（staged，合成缓冲下
// 一帧就会被覆写）；行拷贝与 BitBlt 在窗口主线程 OnPaint 里执行。
type presentPlatform struct {
	hdc    uintptr // 内存 DC（DIB 伴侣）
	hbm    uintptr // DIB section
	old    uintptr // 选入前的旧位图（释放时恢复）
	pixels []byte  // DIB 像素字节视图（Stride*H）
	w, h   int
	stride int
}

var (
	gdiPresent             = syscall.NewLazyDLL("gdi32.dll")
	userPresent            = syscall.NewLazyDLL("user32.dll")
	procPresentCompDC      = gdiPresent.NewProc("CreateCompatibleDC")
	procPresentDIBSection  = gdiPresent.NewProc("CreateDIBSection")
	procPresentSelect      = gdiPresent.NewProc("SelectObject")
	procPresentDeleteObj   = gdiPresent.NewProc("DeleteObject")
	procPresentDeleteDC    = gdiPresent.NewProc("DeleteDC")
	procPresentBitBlt      = gdiPresent.NewProc("BitBlt")
	procPresentStretchBlt  = gdiPresent.NewProc("StretchBlt")
	procPresentStretchMode = gdiPresent.NewProc("SetStretchBltMode")
	procPresentSolidBrush  = gdiPresent.NewProc("CreateSolidBrush")
	// FillRect 在 user32.dll（winuser.h），不在 gdi32.dll。
	procPresentFillRect = userPresent.NewProc("FillRect")
	procPresentGdiFlush = gdiPresent.NewProc("GdiFlush")
)

// GDI 常量：SRCCOPY 位块传输；COLORONCOLOR 拉伸模式（LCL CopyRect 同款）。
const (
	bitbltSrcCopy  = 0x00CC0020
	stretchColorOn = 3
)

type bitmapInfoHeader struct {
	Size, Width, Height int32
	Planes, BitCount    uint16
	Compression         uint32
	SizeImage           uint32
	XPelsPerMeter       int32
	YPelsPerMeter       int32
	ClrUsed             uint32
	ClrImportant        uint32
}

// ensureBuffer 准备持久 DIB section 与像素视图；尺寸变化时重建。
func (p *Presenter) ensureBuffer(w, h int) bool {
	pl := &p.plat
	if pl.hdc != 0 && pl.w == w && pl.h == h && pl.pixels != nil {
		return true
	}
	p.releaseBuffer()

	hdc, _, _ := procPresentCompDC.Call(0)
	if hdc == 0 {
		return false
	}
	bi := bitmapInfoHeader{
		Size: 40, Width: int32(w),
		Height: int32(-h), // 负高度 = top-down（第 0 行在内存起始处）
		Planes: 1, BitCount: 24, Compression: 0,
	}
	var bits unsafe.Pointer
	hbm, _, _ := procPresentDIBSection.Call(hdc,
		uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		procPresentDeleteDC.Call(hdc)
		return false
	}
	old, _, _ := procPresentSelect.Call(hdc, hbm)
	stride := ((w*24 + 31) / 32) * 4 // 24bpp 行按 4 字节对齐
	pl.hdc, pl.hbm, pl.old = hdc, hbm, old
	pl.w, pl.h, pl.stride = w, h, stride
	pl.pixels = unsafe.Slice((*byte)(bits), stride*h)
	return true
}

// releaseBuffer 释放 DIB 与内存 DC。顺序：恢复旧位图 → 删位图 → 删 DC。
func (p *Presenter) releaseBuffer() {
	pl := &p.plat
	pl.pixels = nil
	if pl.hdc != 0 {
		if pl.old != 0 {
			procPresentSelect.Call(pl.hdc, pl.old)
		}
		if pl.hbm != 0 {
			procPresentDeleteObj.Call(pl.hbm)
		}
		procPresentDeleteDC.Call(pl.hdc)
	}
	pl.hdc, pl.hbm, pl.old = 0, 0, 0
	pl.w, pl.h, pl.stride = 0, 0, 0
}

// submitRegion 把 staged（24bpp BGR）提交到窗口画布 DC。
//
// 遵循成熟框架的 resize 语义：
//   - 尺寸吻合：有新帧只更新脏区；没有新帧（被遮挡后重露）整帧重放；
//     region 非空（系统无效区）时只补该区域。
//   - 尺寸失配（过渡帧）：默认精确模式——内容 1:1 **绝不缩放**，只画
//     帧/客户区交集，多出的条带填背景色；只有显式 ResizePresentStretch
//     才整窗缩放。
//
// 主线程只做：行 memcpy（紧凑 stride → DIB 对齐 stride）、GdiFlush、
// BitBlt/StretchBlt/FillRect；逐像素转换已在帧线程完成。
func (p *Presenter) submitRegion(region geom.Rect) bool {
	p.mu.RLock()
	st := p.staged
	w, h := p.sw, p.sh
	damage := p.damage
	dirty := p.dirty
	gen := p.frames
	stretch := p.stretchResize
	bg := p.background
	p.mu.RUnlock()
	if st == nil || p.canvas == nil || w <= 0 || h <= 0 || len(st) < w*3*h {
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

	// 1:1 更新区：系统无效区优先；否则新帧只搬脏区；没有新帧
	// （重露/系统重绘）或系统要求整帧重绘（needsFull）时整帧。
	r := geom.RectXYWH(0, 0, float32(w), float32(h))
	full := !dirty || p.needsFull.Swap(false)
	switch {
	case scale:
		// 尺寸失配：过渡帧需要完整帧内容（plan 会画交集），忽略局部区。
		if !full && !damage.IsEmpty() {
			if d := damage.Intersect(r); !d.IsEmpty() {
				r = d
			}
		}
	case !region.IsEmpty():
		if d := region.Intersect(r); !d.IsEmpty() {
			r = d
		} else {
			return false // 无效区完全在帧外，无需绘制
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

	dstCanvas := p.canvas()
	if dstCanvas == nil || !dstCanvas.IsValid() {
		return false
	}
	hdst := uintptr(dstCanvas.Handle())
	if hdst == 0 {
		return false
	}
	// CPU 写 DIB 内存 → GDI 读取：批量提交前冲刷（MSDN DIB 读写序约定）。
	procPresentGdiFlush.Call()
	blitDone := true
	if scale {
		if stretch {
			// 显式整窗缩放（ResizePresentStretch）：整帧拉伸到客户区。
			procPresentStretchMode.Call(hdst, stretchColorOn)
			ret, _, _ := procPresentStretchBlt.Call(hdst,
				0, 0, uintptr(cw), uintptr(ch),
				pl.hdc, 0, 0, uintptr(w), uintptr(h), bitbltSrcCopy)
			blitDone = ret != 0
		} else {
			// 精确模式：1:1 交集 + 背景填边（几何见 exactPresentPlan）。
			plan := exactPresentPlan(w, h, cw, ch)
			cp := plan.Copy
			procPresentBitBlt.Call(hdst, 0, 0, uintptr(int(cp.Max.X)), uintptr(int(cp.Max.Y)),
				pl.hdc, 0, 0, bitbltSrcCopy)
			if len(plan.Fill) > 0 {
				if bg.A == 0 && bg == (geom.Color{}) {
					bg = geom.RGBA(255, 255, 255)
				}
				ref := uintptr(bg.R) | uintptr(bg.G)<<8 | uintptr(bg.B)<<16
				brush, _, _ := procPresentSolidBrush.Call(ref)
				if brush != 0 {
					for _, f := range plan.Fill {
						fr := winRect{Left: int32(f.Min.X), Top: int32(f.Min.Y),
							Right: int32(f.Max.X), Bottom: int32(f.Max.Y)}
						procPresentFillRect.Call(hdst, uintptr(unsafe.Pointer(&fr)), brush)
					}
					procPresentDeleteObj.Call(brush)
				}
			}
		}
	} else {
		ret, _, _ := procPresentBitBlt.Call(hdst,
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

// markPresented 清掉"有新像素"标记；提交期间若又来了新帧（frames 变化）
// 则保留标记，下一次提交仍按新帧处理。
func (p *Presenter) markPresented(gen int) {
	p.mu.Lock()
	if p.frames == gen {
		p.dirty = false
	}
	p.mu.Unlock()
}

// invalidate 请求把新帧提交到窗口。
//
// 优先走 posted 消息（高优先级：GetMessage 顺序 sent > posted > 输入 >
// WM_PAINT，拖动/连续输入下 WM_PAINT 会被饿死）；没有 post 通道时退回
// LCL Repaint。
func (p *Presenter) invalidate(damage geom.Rect) {
	if p.suppressPost.Load() {
		// 渲染已在主线程：渲染方随后同步 Present，不再经过队列。
		return
	}
	p.mu.RLock()
	post := p.post
	repaint := p.repaint
	p.mu.RUnlock()
	if post != nil {
		// 闭环：上一帧还在队列里或正在画 → 只记 missed（合成缓冲区里已是
		// 最新像素，下一次投递自然取到），不往队列里再压一条。
		if !p.presenting.CompareAndSwap(false, true) {
			p.missed.Store(true)
			return
		}
		// 慢帧后先空出队列让输入先走，再投下一帧（showcase §9）。
		p.breathIfSlow()
		post()
		return
	}
	if repaint != nil {
		repaint()
	}
}

// release 释放平台资源。
func (p *Presenter) release() { p.releaseBuffer() }
