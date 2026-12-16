//go:build linux

package x11

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/raster"
)

// ── 呈现链路（MIT-SHM 脏区上屏） ───────────────────────────────────
//
// 帧线程 Submit：BGRA32 预乘 → 共享内存里的 BGRX（X 服务器忽略 X 字节），
// 脏区直拷；UI 线程 presentIfNeeded：把脏区 ShmPutImage 到窗口。
// 闭环 presenting/missed/inputBreath/needsFull 与 Windows 壳同语义。

type Presenter struct {
	win *Window
	seg *ShmSegment
	gc  uint32

	mu     sync.RWMutex
	staged []byte // 全帧 BGRX（段内 stride = sw*4）
	sw, sh int

	damage  geom.Rect
	frames  int
	painted int

	stretchResize bool
	background    geom.Color

	dirty        bool
	presenting   atomic.Bool
	missed       atomic.Bool
	paintCostUs  atomic.Int64
	suppressPost atomic.Bool
	needsFull    atomic.Bool
}

func newPresenter(w *Window, seg *ShmSegment) *Presenter {
	gc := w.conn().NewXID()
	w.conn().CreateGC(gc, w.wid)
	return &Presenter{win: w, seg: seg, gc: gc}
}

// SetResizePresent 设置过渡帧语义（X11 v1 仅精确模式；stretch 记录未用）。
func (p *Presenter) SetResizePresent(stretch bool, bg geom.Color) {
	p.mu.Lock()
	p.stretchResize, p.background = stretch, bg
	p.mu.Unlock()
}

// SetSuppressPost 控制 present 是否还唤醒（渲染在主线程时）。
func (p *Presenter) SetSuppressPost(v bool) { p.suppressPost.Store(v) }

// Submit 记录一帧（帧线程）：BGRA32→BGRX 脏区转换 + 唤醒。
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
		p.staged = make([]byte, w*4*h)
		p.sw, p.sh = w, h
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
	dstride := w * 4
	for y := y0; y < y1; y++ {
		srow := y * sstride
		drow := y * dstride
		for x := x0; x < x1; x++ {
			s := srow + x*4
			d := drow + x*4
			p.staged[d+0] = src[s+0]
			p.staged[d+1] = src[s+1]
			p.staged[d+2] = src[s+2]
			p.staged[d+3] = 0xFF
		}
	}
	p.damage = damage
	p.frames++
	p.dirty = true
	p.mu.Unlock()
	trace("submit frames=%d damage=%v suppress=%v", p.frames, damage, p.suppressPost.Load())
	if p.suppressPost.Load() {
		return
	}
	if !p.presenting.CompareAndSwap(false, true) {
		p.missed.Store(true)
		return
	}
	p.breathIfSlow()
	p.win.app.wake()
}

const (
	inputBreath = 1500 * time.Microsecond
	frameBudget = 16 * time.Millisecond
)

func (p *Presenter) breathIfSlow() {
	if p.paintCostUs.Load() > int64(frameBudget) {
		time.Sleep(inputBreath)
	}
}

// presentIfNeeded 在 UI 线程提交缓存帧（脏区；needsFull 时整帧）。
func (p *Presenter) presentIfNeeded() {
	if !p.presenting.Load() {
		return
	}
	p.mu.RLock()
	dirty := p.dirty
	damage := p.damage
	w, h := p.sw, p.sh
	p.mu.RUnlock()
	trace("presentIfNeeded dirty=%v damage=%v", dirty, damage)
	if dirty && p.seg != nil && w > 0 && h > 0 {
		region := damage
		if p.needsFull.Swap(false) || region.IsEmpty() {
			region = geom.RectXYWH(0, 0, float32(w), float32(h))
		}
		began := time.Now()
		p.upload(region)
		p.paintCostUs.Store(int64(time.Since(began)))
		p.mu.Lock()
		p.dirty = false
		p.painted++
		p.mu.Unlock()
	}
	p.presenting.Store(false)
	if p.missed.Swap(false) {
		if p.paintCostUs.Load() > int64(frameBudget) {
			time.AfterFunc(inputBreath, p.postMissed)
		} else {
			p.postMissed()
		}
	}
}

func (p *Presenter) postMissed() {
	if !p.presenting.CompareAndSwap(false, true) {
		return
	}
	p.win.app.wake()
}

// onExpose 处理 Expose：有缓存帧立即整帧重放（系统要求重绘区域）。
func (p *Presenter) onExpose() {
	p.mu.RLock()
	w, h := p.sw, p.sh
	has := p.staged != nil
	p.mu.RUnlock()
	if has && w > 0 && h > 0 {
		p.needsFull.Store(true)
		p.upload(geom.RectXYWH(0, 0, float32(w), float32(h)))
		p.mu.Lock()
		p.painted++
		p.mu.Unlock()
		return
	}
	if b := p.win.binder.Load(); b != nil {
		b.sink.RequestFrame()
	}
}

// RepaintNow 立即提交最近脏区（PresentOnMain 路径）。
func (p *Presenter) RepaintNow() {
	p.mu.RLock()
	dirty := p.dirty
	damage := p.damage
	w, h := p.sw, p.sh
	p.mu.RUnlock()
	trace("repaintNow dirty=%v damage=%v w=%d h=%d", dirty, damage, w, h)
	if !dirty || p.seg == nil || w == 0 || h == 0 {
		return
	}
	if damage.IsEmpty() {
		damage = geom.RectXYWH(0, 0, float32(w), float32(h))
	}
	began := time.Now()
	p.upload(damage)
	p.paintCostUs.Store(int64(time.Since(began)))
	p.mu.Lock()
	p.dirty = false
	p.painted++
	p.mu.Unlock()
}

// Present 同步呈现（渲染在主线程时由渲染方调用）。
func (p *Presenter) Present() { p.RepaintNow() }

// Paint 立即整帧重放（PresentNow/自检）。
func (p *Presenter) Paint() bool {
	p.mu.RLock()
	has := p.staged != nil
	w, h := p.sw, p.sh
	p.mu.RUnlock()
	if !has {
		return false
	}
	p.upload(geom.RectXYWH(0, 0, float32(w), float32(h)))
	p.mu.Lock()
	p.painted++
	p.mu.Unlock()
	return true
}

// upload 把 staged 的区域写进共享段并 ShmPutImage 到窗口。
func (p *Presenter) upload(region geom.Rect) {
	p.mu.RLock()
	w, h := p.sw, p.sh
	staged := p.staged
	p.mu.RUnlock()
	if staged == nil || p.seg == nil || region.IsEmpty() {
		return
	}
	// staged 就是段内全帧布局（stride = w*4）：直接拷该区域。
	seg := p.seg.Bytes()
	dstride := w * 4
	x0, y0 := int(region.Min.X), int(region.Min.Y)
	x1, y1 := int(region.Max.X), int(region.Max.Y)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	if x0 >= x1 || y0 >= y1 || len(seg) < w*4*h {
		return
	}
	for y := y0; y < y1; y++ {
		row := y * dstride
		copy(seg[row+x0*4:row+x1*4], staged[row+x0*4:row+x1*4])
	}
	// offset 必须为 0：服务器按 totalW×totalH 整图检查段容量并从段首按
	// 行宽采样，子区选择只走 srcX/srcY（把 offset 指向子区起点会让
	// offset+totalH*行宽 越过段尾 → BadValue，滚动脏区上传实测）。
	p.win.conn().ShmPutImage(p.seg, p.win.wid, p.gc,
		uint16(w), uint16(h), // 段内整图尺寸（行宽 w*4）
		int16(x0), int16(y0), uint16(x1-x0), uint16(y1-y0),
		int16(x0), int16(y0), 24, 0)
}

// Stats 返回呈现统计。
func (p *Presenter) Stats() platform.PresentStats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return platform.PresentStats{
		Frames: p.frames, Painted: p.painted, LastDamage: p.damage,
		Buffered: p.staged != nil, LastPaintCost: time.Duration(p.paintCostUs.Load()),
	}
}

// Close 释放 SHM 段。
func (p *Presenter) Close() {
	if p.seg != nil {
		p.seg.Release()
		p.seg = nil
	}
	p.mu.Lock()
	p.staged = nil
	p.dirty = false
	p.mu.Unlock()
}

var _ platform.Presenter = (*Presenter)(nil)
