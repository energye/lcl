//go:build linux

package wayland

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/raster"
)

// ── 呈现链路（wl_shm 双缓冲提交） ──────────────────────────────────
//
// 与 X11/Win32 壳同语义：帧线程 Submit（BGRA32 → XRGB 拷贝进后缓冲 +
// 唤醒）；UI 线程 presentIfNeeded 把脏区 attach/damage_buffer/commit；
// 合成器 wl_buffer.release 归还缓冲。闭环 presenting/missed/inputBreath/
// needsFull 与既有壳同值。Wayland 无客户端反读：整帧始终在段内。

type Presenter struct {
	win *Window
	seg *ShmSegment

	mu     sync.RWMutex
	staged []byte // 全帧 XRGB（stride = sw*4）
	sw, sh int

	damage  geom.Rect
	frames  int
	painted int

	background geom.Color

	dirty        bool
	presenting   atomic.Bool
	missed       atomic.Bool
	paintCostUs  atomic.Int64
	suppressPost atomic.Bool
	needsFull    atomic.Bool

	// 在飞缓冲（-1 = 无）；合成器 release 前不得复用。
	inflight int32
}

func newPresenter(w *Window) *Presenter {
	return &Presenter{win: w, inflight: -1}
}

// SetResizePresent 记录 resize 过渡语义（X11 v1 同款：仅精确模式）。
func (p *Presenter) SetResizePresent(stretch bool, bg geom.Color) {
	p.mu.Lock()
	p.background = bg
	p.mu.Unlock()
}

// SetSuppressPost 控制 present 是否还唤醒（渲染在主线程时）。
func (p *Presenter) SetSuppressPost(v bool) { p.suppressPost.Store(v) }

// ensureSegment 保证段尺寸 = 当前客户区（configure 变化时重建）。
func (p *Presenter) ensureSegment(w, h int) error {
	if p.seg != nil && p.seg.W == w && p.seg.H == h {
		return nil
	}
	if p.seg != nil {
		p.seg.Close()
		p.seg = nil
		p.inflight = -1
	}
	seg, err := p.win.app.shm.NewSegment(w, h)
	if err != nil {
		return err
	}
	seg.Buffers[0].onRelease = p.onBufferRelease
	seg.Buffers[1].onRelease = p.onBufferRelease
	p.seg = seg
	return nil
}

// Submit 记录一帧（帧线程）：BGRA32→XRGB 脏区转换 + 唤醒。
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
	if traceWL {
		tracef("submit frames=%d damage=%v suppress=%v seg=%v", p.frames, damage, p.suppressPost.Load(), p.seg != nil)
	}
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
		if traceWL { tracef("present: skip not-presenting") }
		return
	}
	p.mu.RLock()
	dirty := p.dirty
	damage := p.damage
	w, h := p.sw, p.sh
	staged := p.staged
	p.mu.RUnlock()
	if p.seg == nil && w > 0 && h > 0 {
		if err := p.ensureSegment(w, h); err != nil {
			tracef("present: ensureSegment 失败: %v", err)
		}
	}
	if !dirty || w <= 0 || h <= 0 || p.seg == nil {
		p.presenting.Store(false)
		return
	}
	// 选择任一已释放缓冲；两块都被合成器持有才等待 release。
	// （sway/wlroots 在缓冲被新提交替换前不释放——单缓冲串行会死锁。）
	buf := -1
	for i := 0; i < 2; i++ {
		if p.seg.Buffers[i].Released() {
			buf = i
			break
		}
	}
	if buf < 0 {
		tracef("present: both-buffers-busy, wait release")
		p.presenting.Store(false)
		return
	}
	region := damage
	if p.needsFull.Swap(false) || region.IsEmpty() {
		region = geom.RectXYWH(0, 0, float32(w), float32(h))
	}
	began := time.Now()
	p.upload(buf, staged, w, h, region)
	p.paintCostUs.Store(int64(time.Since(began)))
	p.seg.Buffers[buf].ResetReleased()
	p.win.surface.Attach(p.seg.Buffers[buf], 0, 0)
	p.win.surface.DamageBuffer(int32(region.Min.X), int32(region.Min.Y),
		int32(region.W()), int32(region.H()))
	p.win.surface.Commit()
	if traceWL { tracef("present: committed buf=%d region=%v", buf, region) }
	p.inflight = int32(buf)
	p.mu.Lock()
	p.dirty = false
	p.painted++
	p.mu.Unlock()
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

// onBufferRelease 合成器归还缓冲：有积压脏帧则唤醒 UI 线程继续提交。
func (p *Presenter) onBufferRelease() {
	p.mu.RLock()
	dirty := p.dirty
	p.mu.RUnlock()
	if dirty {
		if p.presenting.CompareAndSwap(false, true) {
			p.win.app.wake()
		}
	}
}

// RepaintNow 立即提交最近脏区（PresentOnMain 路径）。
func (p *Presenter) RepaintNow() {
	p.presenting.Store(true)
	p.presentIfNeeded()
}

// Present 同步呈现（渲染在主线程时由渲染方调用）。
func (p *Presenter) Present() { p.RepaintNow() }

// Paint 立即整帧重放（PresentNow/自检）。
func (p *Presenter) Paint() bool {
	p.mu.RLock()
	has := p.staged != nil && p.seg != nil
	p.mu.RUnlock()
	if !has {
		return false
	}
	free := false
	for i := 0; i < 2; i++ {
		if p.seg.Buffers[i].Released() {
			free = true
			break
		}
	}
	if !free {
		return false
	}
	p.needsFull.Store(true)
	p.dirty = true
	p.RepaintNow()
	return true
}

// upload 把 staged 的脏区写进指定后缓冲帧。
func (p *Presenter) upload(buf int, staged []byte, w, h int, region geom.Rect) {
	if staged == nil || p.seg == nil || region.IsEmpty() {
		return
	}
	frame := p.seg.Frame(buf)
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
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for y := y0; y < y1; y++ {
		row := y * dstride
		copy(frame[row+x0*4:row+x1*4], staged[row+x0*4:row+x1*4])
	}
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

// Close 释放共享段。
func (p *Presenter) Close() {
	if p.seg != nil {
		p.seg.Close()
		p.seg = nil
	}
	p.mu.Lock()
	p.staged = nil
	p.dirty = false
	p.mu.Unlock()
}

var _ platform.Presenter = (*Presenter)(nil)
