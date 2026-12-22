//go:build linux

package wayland

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/wayland/chrome"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/textinput"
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

	// 缩放：staged 为物理像素（surface 逻辑 × scale）；CSD 标题条高度
	// 也按 scale 放大（titleH 保持 DIP，绘制时换算）。
	scale  float32
	surfW  int // surface 逻辑宽
	surfH  int // surface 逻辑高
	csdDIP int // 标题条 DIP 高度
	// vpActive 表示当前用 wp_viewport 映射（分数缩放）；整数倍必须
	// 停用 viewport，让合成器在 configure 后自动拉伸旧缓冲。
	vpActive bool

	damage  geom.Rect
	frames  int
	painted int

	// 每缓冲自上次上传以来累计的脏区：双缓冲交替复用时，若只上传
	// “本帧脏区”，落后一帧的缓冲会缺失中间变更 → 整页/局部闪一帧
	//（用户实测：操作后全闪、重复几次才稳、再操作又闪）。
	pending [2]geom.Rect

	background geom.Color

	// CSD 标题栏（GNOME 无服务端装饰）：surface = 标题条 + 引擎内容。
	// Submit 时把引擎帧写入 y=titleH 起，标题条由壳绘制。
	titleH      int
	title       string
	maximized   bool
	chromeDirty bool

	// CSD 视觉状态快照（活动/按钮悬停/按下/tiled/fullscreen）。
	chromeState chrome.Snapshot

	// 客户端候选面板（fcitx ClientSideInputPanel）。
	candVisible   bool
	cand          textinput.CandidatePopup
	candHover     int
	candRect      geom.Rect
	candPrevRect  geom.Rect
	candNextRect  geom.Rect
	candPrevOK    bool
	candNextOK    bool
	candItemRects []geom.Rect

	dirty        bool
	presenting   atomic.Bool
	missed       atomic.Bool
	paintCostUs  atomic.Int64
	suppressPost atomic.Bool
	needsFull    atomic.Bool

	// 在飞缓冲（-1 = 无）；合成器 release 前不得复用。
	inflight int32

	// 合成器帧节拍（Qt Wayland waitForFrameSync 同语义）：每次 buffer 提交
	// 后请求 wl_surface.frame，回调到达前不允许下一帧渲染/提交。超时兜底
	// 防隐藏表面（最小化/遮挡）永远收不到回调导致帧泵停摆。
	frameWait  bool
	frameSince time.Time
	frameReq   *FrameRequest

	closed bool // Close 后禁止提交/唤醒/帧回调重排
}

func newPresenter(w *Window) *Presenter {
	return &Presenter{win: w, inflight: -1}
}

// SetResizePresent 记录 resize 过渡语义（X11 v1 同款：仅精确模式）。
func (p *Presenter) SetResizePresent(stretch bool, bg geom.Color) {
	p.mu.Lock()
	if p.background != bg {
		p.chromeDirty = true // 标题栏底色跟随主题
	}
	p.background = bg
	p.mu.Unlock()
}

// SetChrome 启用客户端标题栏（titleH=0 表示服务端装饰/无装饰）。
func (p *Presenter) SetChrome(titleH int, title string) {
	p.mu.Lock()
	p.titleH, p.title = titleH, title
	p.chromeDirty = titleH > 0
	p.mu.Unlock()
}

// SetViewport 记录 DeviceScale 与 surface 逻辑尺寸（commit 时下发
// set_buffer_scale / wp_viewport 映射）。
func (p *Presenter) SetViewport(scale float32, surfW, surfH, csdDIP int) {
	if scale <= 0 {
		scale = 1
	}
	p.mu.Lock()
	p.scale, p.surfW, p.surfH, p.csdDIP = scale, surfW, surfH, csdDIP
	p.mu.Unlock()
}

// OnConfigure 记录新的 surface 逻辑尺寸（不提交：xdg_surface.configure
// 只是尺寸账本，合成器帧节拍下由下一帧正常提交新尺寸 buffer）。
func (p *Presenter) OnConfigure(scale float32, surfW, surfH, csdDIP int) {
	p.SetViewport(scale, surfW, surfH, csdDIP)
}

// frameSyncTimeout 是等待合成器帧回调的上限（Qt waitForFrameSync 同样有
// 定时器兜底）：超过即放行下一帧，避免隐藏/最小化表面冻死帧泵。
const frameSyncTimeout = 100 * time.Millisecond

// FrameReady 报告合成器是否已准备好接收下一帧（上一帧回调已到或超时）。
func (p *Presenter) FrameReady() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.closed || !p.frameWait || time.Since(p.frameSince) >= frameSyncTimeout
}

// requestCompositorFrame 在提交后挂下一次 wl_surface.frame 回调。
func (p *Presenter) requestCompositorFrame() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.frameWait = true
	p.frameSince = time.Now()
	p.mu.Unlock()
	req := p.win.surface.Frame(func() { p.onCompositorFrame() })
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		req.Cancel()
		return
	}
	p.frameReq = req
	p.mu.Unlock()
}

// onCompositorFrame 合成器帧回调：解除节拍闸门并唤醒 UI 线程继续
// 渲染/呈现（等回调期间 renderPending/dirty 一直保留）。
func (p *Presenter) onCompositorFrame() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.frameWait = false
	p.frameReq = nil
	dirty := p.dirty
	p.mu.Unlock()
	if dirty {
		p.presenting.CompareAndSwap(false, true)
	}
	p.win.app.wake()
}

// SetTitle 更新标题栏文字（窗口标题可变）。
func (p *Presenter) SetTitle(title string) {
	p.mu.Lock()
	changed := p.title != title
	if changed {
		p.title = title
		p.chromeDirty = p.titleH > 0
	}
	p.mu.Unlock()
	if changed {
		p.requestChromeRepaint()
	}
}

// SetCandidates 更新客户端候选面板快照（UI 线程）。
func (p *Presenter) SetCandidates(popup textinput.CandidatePopup) {
	visible := len(popup.Items) > 0 || popup.AuxUp != "" || popup.AuxDown != ""
	p.mu.Lock()
	p.cand = popup
	p.cand.Items = append([]textinput.CandidateItem(nil), popup.Items...)
	p.candVisible = visible
	p.candHover = -1
	p.candRect = geom.Rect{}
	p.candPrevRect, p.candNextRect = geom.Rect{}, geom.Rect{}
	p.candPrevOK, p.candNextOK = popup.HasPrev, popup.HasNext
	p.candItemRects = p.candItemRects[:0]
	p.mu.Unlock()
}

// HideCandidates 关闭候选面板。
func (p *Presenter) HideCandidates() { p.SetCandidates(textinput.CandidatePopup{}) }

// CandidateHit 返回候选面板命中动作：0 无、1 候选、2 上一页、3 下一页。
func (p *Presenter) CandidateHit(x, y float32) (int, int) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.candVisible || p.candRect.IsEmpty() {
		return 0, 0
	}
	if p.candPrevOK && !p.candPrevRect.IsEmpty() && x >= p.candPrevRect.Min.X && x < p.candPrevRect.Max.X &&
		y >= p.candPrevRect.Min.Y && y < p.candPrevRect.Max.Y {
		return 2, 0
	}
	if p.candNextOK && !p.candNextRect.IsEmpty() && x >= p.candNextRect.Min.X && x < p.candNextRect.Max.X &&
		y >= p.candNextRect.Min.Y && y < p.candNextRect.Max.Y {
		return 3, 0
	}
	for i, r := range p.candItemRects {
		if x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y {
			return 1, i
		}
	}
	if x >= p.candRect.Min.X && x < p.candRect.Max.X && y >= p.candRect.Min.Y && y < p.candRect.Max.Y {
		return 4, 0 // 面板空白：消费点击，不落到下方控件
	}
	return 0, 0
}

// SetCandidateHover 设置悬停候选（-1=无）；返回是否变化。
func (p *Presenter) SetCandidateHover(idx int) bool {
	p.mu.Lock()
	if p.candHover == idx {
		p.mu.Unlock()
		return false
	}
	p.candHover = idx
	p.mu.Unlock()
	return true
}

// CandVisible 报告候选面板是否可见。
func (p *Presenter) CandVisible() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.candVisible
}
func (p *Presenter) SetMaximizedState(max bool) {
	p.mu.Lock()
	changed := p.maximized != max
	if changed {
		p.maximized = max
		p.chromeDirty = p.titleH > 0
	}
	p.mu.Unlock()
	if changed {
		p.requestChromeRepaint()
	}
}

// SetChromeState 更新标题栏交互/窗口状态（活动、悬停/按下按钮、tiled、全屏）。
func (p *Presenter) SetChromeState(active bool, hover, press csdButtonKind, tiled, fullscreen bool) {
	p.mu.Lock()
	next := chrome.Snapshot{
		Active: active, Hover: hover, Press: press,
		Tiled: tiled, Fullscreen: fullscreen, Maximized: p.maximized,
	}
	changed := p.chromeState.Active != next.Active ||
		p.chromeState.Hover != next.Hover || p.chromeState.Press != next.Press ||
		p.chromeState.Tiled != next.Tiled || p.chromeState.Fullscreen != next.Fullscreen
	if changed {
		p.chromeState = next
		p.chromeDirty = p.titleH > 0
	}
	p.mu.Unlock()
	if changed {
		p.requestChromeRepaint()
	}
}

// requestChromeRepaint 只重绘标题栏并呈现缓存帧（引擎无像素脏区时，
// hover/按下态也必须立即上屏；标题栏属于壳的合成层，不能依赖 Submit）。
func (p *Presenter) requestChromeRepaint() {
	p.mu.Lock()
	if p.staged == nil || p.titleH <= 0 {
		p.mu.Unlock()
		return
	}
	p.chromeDirty = true
	p.mu.Unlock()
	if p.presenting.CompareAndSwap(false, true) {
		p.win.app.wake()
	}
}

// drawChromeLocked 在当前 staged 上重画标题栏（调用方持 p.mu）。
// 返回本次标题条伤害区。
func (p *Presenter) drawChromeLocked() geom.Rect {
	if p.staged == nil || p.titleH <= 0 || !p.chromeDirty || p.sw <= 0 {
		return geom.Rect{}
	}
	titleH := int(float32(p.titleH)*p.scale + 0.5)
	if titleH <= 0 {
		return geom.Rect{}
	}
	bar := csdBarColor(p.background)
	fg := csdFgColor(bar)
	if !p.chromeState.Active {
		bar = csdInactiveBar(bar, p.background)
		fg = geom.RGBA(150, 150, 150)
	}
	p.win.drawCSD(p.staged, p.sw, titleH, bar, fg, p.title, p.maximized, p.chromeState.Hover, p.chromeState.Press)
	p.chromeDirty = false
	return geom.RectXYWH(0, 0, float32(p.sw), float32(titleH))
}

// prepareChrome 在呈现前补齐标题栏重绘（纯 chrome 帧没有引擎 Submit）。
func (p *Presenter) prepareChrome() {
	p.mu.Lock()
	if p.chromeDirty {
		if r := p.drawChromeLocked(); !r.IsEmpty() {
			addPendingDamage(&p.pending, r)
			p.dirty = true
		}
	}
	p.mu.Unlock()
}

// SetSuppressPost 控制 present 是否还唤醒（渲染在主线程时）。
func (p *Presenter) SetSuppressPost(v bool) { p.suppressPost.Store(v) }

// ensureSegment 保证段尺寸 = 当前客户区（configure 变化时重建）。
func (p *Presenter) ensureSegment(w, h int) error {
	if p.seg != nil && p.seg.W == w && p.seg.H == h {
		return nil
	}
	// 同池容量内只重建 wl_buffer（页已热），拖动 resize 不再每步
	// create_temp+ftruncate+mmap（实测每次 5–7ms，帧尾全部超预算）。
	if p.seg != nil && p.seg.CanFit(w, h) {
		if p.seg.Reconfigure(w, h) {
			p.seg.Buffers[0].onRelease = p.onBufferRelease
			p.seg.Buffers[1].onRelease = p.onBufferRelease
			p.inflight = -1
			full := geom.RectXYWH(0, 0, float32(w), float32(h))
			p.mu.Lock()
			p.pending[0], p.pending[1] = full, full
			p.mu.Unlock()
			if traceWL {
				tracef("resize: shm reconfigure %dx%d (cap %dx%d)", w, h, p.seg.CapW, p.seg.CapH)
			}
			return nil
		}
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
	full := geom.RectXYWH(0, 0, float32(w), float32(h))
	p.mu.Lock()
	p.pending[0], p.pending[1] = full, full
	p.mu.Unlock()
	return nil
}

// addPendingDamage 把一帧脏区累计到两块缓冲（各自自上次上传以来的并集）。
func addPendingDamage(p *[2]geom.Rect, d geom.Rect) {
	for i := 0; i < 2; i++ {
		p[i] = p[i].Union(d)
	}
}

// claimPendingDamage 取走某缓冲的累计脏区并复位；full 或空脏区=整帧。
func claimPendingDamage(p *[2]geom.Rect, buf int, full bool, w, h int) geom.Rect {
	r := p[buf]
	p[buf] = geom.Rect{}
	if full || r.IsEmpty() {
		return geom.RectXYWH(0, 0, float32(w), float32(h))
	}
	return r
}

// Submit 记录一帧（帧线程）：BGRA32→XRGB 脏区转换 + 唤醒。
// CSD 标题栏启用时，引擎帧写入 staged 的 y=titleH 起（surface 布局）。
func (p *Presenter) Submit(b *raster.Backing, damage geom.Rect) {
	if b == nil {
		return
	}
	cw, ch := b.W(), b.H()
	if cw <= 0 || ch <= 0 {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	titleDip := p.titleH
	scale := p.scale
	if scale <= 0 {
		scale = 1
	}
	titleH := int(float32(titleDip)*scale + 0.5)
	w, h := cw, ch+titleH
	resized := false
	if p.staged == nil || p.sw != w || p.sh != h {
		need := w * 4 * h
		if p.staged == nil || len(p.staged) < need || len(p.staged) >= 2*need {
			p.staged = make([]byte, need)
		} else {
			p.staged = p.staged[:need]
		}
		p.sw, p.sh = w, h
		resized = true
		if titleH > 0 {
			p.chromeDirty = true
		}
	}
	x0, y0, x1, y1 := 0, 0, cw, ch
	drect := geom.RectXYWH(0, float32(titleH), float32(cw), float32(ch))
	if !damage.IsEmpty() {
		r := damage.Intersect(b.Bounds())
		if r.IsEmpty() {
			p.mu.Unlock()
			return
		}
		x0, y0 = int(r.Min.X), int(r.Min.Y)
		x1, y1 = int(r.Max.X), int(r.Max.Y)
		drect = geom.RectXYWH(float32(x0), float32(y0+titleH), float32(x1-x0), float32(y1-y0))
	}
	if resized {
		// 容量复用后旧像素按新 stride 无意义：整帧重写。
		x0, y0, x1, y1 = 0, 0, cw, ch
		drect = geom.RectXYWH(0, float32(titleH), float32(cw), float32(ch))
	}
	src := b.Bytes()
	sstride := b.Stride()
	dstride := w * 4
	for y := y0; y < y1; y++ {
		srow := y * sstride
		drow := (y + titleH) * dstride
		for x := x0; x < x1; x++ {
			s := srow + x*4
			d := drow + x*4
			p.staged[d+0] = src[s+0]
			p.staged[d+1] = src[s+1]
			p.staged[d+2] = src[s+2]
			p.staged[d+3] = 0xFF
		}
	}
	if cr := p.drawChromeLocked(); !cr.IsEmpty() {
		drect = drect.Union(cr)
	}
	if p.candVisible {
		lay := p.win.drawCandidates(p.staged, w, h, p.cand, p.candHover, p.titleH, p.background)
		p.candRect = lay.rect
		p.candPrevRect, p.candNextRect = lay.prev, lay.next
		p.candItemRects = append(p.candItemRects[:0], lay.items...)
		if !lay.rect.IsEmpty() {
			drect = drect.Union(lay.rect)
		}
	} else {
		p.candRect = geom.Rect{}
		p.candPrevRect, p.candNextRect = geom.Rect{}, geom.Rect{}
		p.candItemRects = p.candItemRects[:0]
	}
	p.damage = damage
	if resized {
		full := geom.RectXYWH(0, 0, float32(w), float32(h))
		p.pending[0], p.pending[1] = full, full
	} else {
		addPendingDamage(&p.pending, drect)
	}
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

// presentIfNeeded 在 UI 线程提交缓存帧（每缓冲累计脏区；needsFull 时整帧）。
func (p *Presenter) presentIfNeeded() {
	if !p.presenting.Load() {
		if traceWL {
			tracef("present: skip not-presenting")
		}
		return
	}
	p.prepareChrome()
	p.mu.RLock()
	dirty := p.dirty
	w, h := p.sw, p.sh
	staged := p.staged
	scale, surfW, surfH := p.scale, p.surfW, p.surfH
	p.mu.RUnlock()
	if scale <= 0 {
		scale = 1
	}
	if p.seg == nil && w > 0 && h > 0 {
		if err := p.ensureSegment(w, h); err != nil {
			tracef("present: ensureSegment 失败: %v", err)
		}
	}
	// configure 已把段建到新尺寸但新帧尚未 Submit（staged 仍旧尺寸）：
	// 跳过本次，等引擎重绘后的 Submit 再呈现，避免跨尺寸拷贝。
	if !dirty || w <= 0 || h <= 0 || p.seg == nil || p.seg.W != w || p.seg.H != h {
		p.presenting.Store(false)
		return
	}
	// 合成器帧节拍：上一帧回调未到（且未超时）时不提交下一帧，
	// 每合成器帧最多一帧（Qt waitForFrameSync 同语义）。
	if !p.FrameReady() {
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
	// 上传该缓冲自上次上传以来的全部累计脏区（仅本帧脏区会让另一块
	// 落后一帧的缓冲缺失中间变更→闪帧）。
	full := p.needsFull.Swap(false)
	p.mu.Lock()
	region := claimPendingDamage(&p.pending, buf, full, w, h)
	p.mu.Unlock()
	began := time.Now()
	p.upload(buf, staged, w, h, region)
	p.paintCostUs.Store(int64(time.Since(began)))
	p.seg.Buffers[buf].ResetReleased()
	// 缩放映射：有 viewport 时 buffer_scale=1 + source/destination 映射
	// （分数缩放标准）；无 viewport 时整数倍走 set_buffer_scale。
	wm := p.win
	wm.mu.Lock()
	vp := wm.viewport
	wm.mu.Unlock()
	intScale := float32(int(scale+0.5)) == scale
	if vp != nil && !intScale && surfW > 0 && surfH > 0 {
		vp.SetSource(0, 0, float32(w), float32(h))
		vp.SetDestination(int32(surfW), int32(surfH))
		p.win.surface.SetBufferScale(1)
		p.vpActive = true
	} else {
		if p.vpActive && vp != nil {
			// 分数→整数：清掉 viewport 映射，避免旧 destination 继续钉缓冲。
			vp.SetSource(-1, -1, -1, -1)
			vp.SetDestination(-1, -1)
			p.vpActive = false
		}
		if scale >= 2 {
			p.win.surface.SetBufferScale(int32(scale))
		} else {
			p.win.surface.SetBufferScale(1)
		}
	}
	p.win.surface.Attach(p.seg.Buffers[buf], 0, 0)
	p.win.surface.DamageBuffer(int32(region.Min.X), int32(region.Min.Y),
		int32(region.W()), int32(region.H()))
	// frame 请求必须先于 commit 发出：回调绑定“下一次提交”，提交后再请求
	// 会等不到本次帧（直到超时兜底），节拍直接失效。
	p.requestCompositorFrame()
	p.win.surface.Commit()
	if traceWL {
		tracef("present: committed buf=%d region=%v", buf, region)
	}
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
	p.mu.RLock()
	closed := p.closed
	p.mu.RUnlock()
	if closed || !p.presenting.CompareAndSwap(false, true) {
		return
	}
	p.win.app.wake()
}

// onBufferRelease 合成器归还缓冲：有积压脏帧则唤醒 UI 线程继续提交。
func (p *Presenter) onBufferRelease() {
	p.mu.RLock()
	dirty, closed := p.dirty, p.closed
	p.mu.RUnlock()
	if closed {
		return
	}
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

// Close 释放共享段与未完成帧回调。
func (p *Presenter) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	req := p.frameReq
	p.frameReq = nil
	p.frameWait = false
	seg := p.seg
	p.seg = nil
	p.staged = nil
	p.dirty = false
	p.mu.Unlock()
	if req != nil {
		req.Cancel()
	}
	if seg != nil {
		seg.Close()
	}
}

var _ platform.Presenter = (*Presenter)(nil)
