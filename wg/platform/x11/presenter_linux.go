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
	viewable     atomic.Bool
	exposed      atomic.Bool

	// 服务端 pixmap 双缓冲：帧先写入离屏 pixmap（可校验），完整后用
	// 单次 CopyArea 原子上屏；杜绝 XWayland 早期按块丢图导致的半帧/块状。
	// 容量池（Qt backingstore 语义）：pmCapW/H 为 2 的幂容量，拖动 resize
	// 在容量内只换逻辑尺寸、不重建 pixmap（每步 CreatePixmap 会让
	// Xwayland 重建 GL 纹理，接近满屏拖动触发 GL_OUT_OF_MEMORY 崩溃）。
	pm       uint32
	pmCapW   int
	pmCapH   int
	pmW      int
	pmH      int
	pmReady  bool // pixmap 内容 = staged 全帧
	winReady bool // 窗口已从 pixmap 完整拷贝（启动/空闲时读回验证）

	// 交互 resize：verifyNext 只在启动/重新可见/空闲复核时为真；拖动中
	// 只做 PutImage+CopyArea（XWayland GetImage 单次 ~2MB 往返，拖动中
	// 每帧读回会把消息线程钉住 40ms+，内容完全不跟手）。replay 表示本次
	// 是 Configure 的旧帧过渡重放（1:1，不校验）。
	verifyNext bool
	replay     bool
	resizeGen  uint64
	closed     bool

	// 定时器由 Presenter 持有并可取消（Close 后不再回调/唤醒）。
	timerMu      sync.Mutex
	timers       map[*time.Timer]struct{}
	timerStopped atomic.Bool
}

func newPresenter(w *Window) *Presenter {
	// GC 延迟到窗口可见后再建；共享段同样在首帧按需创建。
	// 首帧上屏必须读回校验（XWayland 早期按块丢图）。
	return &Presenter{win: w, verifyNext: true}
}

// ensureGC 在窗口可见后创建 GC（幂等）。
func (p *Presenter) ensureGC() bool {
	if p.gc != 0 {
		return true
	}
	gc := p.win.conn().NewXID()
	if err := p.win.conn().CreateGC(gc, p.win.wid); err != nil {
		trace("presenter: CreateGC 失败: %v", err)
		return false
	}
	p.gc = gc
	return true
}

// SetResizePresent 设置过渡帧语义（X11 v1 仅精确模式；stretch 记录未用）。
// 窗口背景固定为 None：X11/XWayland 在 resize/map 时不得自动刷屏，
// 内容完全由 pixmap 双缓冲 CopyArea 提供（成熟框架自绘窗口同语义）。
func (p *Presenter) SetResizePresent(stretch bool, bg geom.Color) {
	p.mu.Lock()
	p.stretchResize, p.background = stretch, bg
	p.mu.Unlock()
	p.applyBackground()
}

// applyBackground 关闭服务器自动背景清屏（CWBackPixmap=None）。
func (p *Presenter) applyBackground() {
	if p.win == nil {
		return
	}
	_ = p.win.conn().ChangeWindowAttributes(p.win.wid, 0x0001 /*CWBackPixmap*/, 0)
}

// SetViewable 更新窗口可见状态（MapNotify/UnmapNotify）。
//
// 不可见期间禁止 ShmPutImage（服务器会丢弃），脏区保留，可见后整帧重放。
func (p *Presenter) SetViewable(on bool) {
	p.viewable.Store(on)
	// MapNotify 只代表已 map；X11 标准上屏时机是 Expose（窗口真正可见）。
	// 在 Expose 前禁止 ShmPutImage/PutImage，否则 XWayland 会按请求块
	// 随机丢弃（整窗空白/半空白，直到 resize/滚动）。
	p.exposed.Store(false)
	if on {
		p.mu.Lock()
		p.winReady = false  // 重新 map/Expose 后需要从 pixmap 整体重放
		p.verifyNext = true // 重新可见后首帧读回校验（早期丢图环境）
		p.mu.Unlock()
	}
	trace("presenter: SetViewable %v", on)
	if on {
		p.needsFull.Store(true)
		// 首帧可能在上屏前被抑制（render-on-main 路径 presenting=false）：
		// 可见后立即把缓存帧整帧重放，再请求一帧新鲜内容。
		p.RepaintNow()
		if b := p.win.binder.Load(); b != nil {
			// 强制一次整屏重绘：首次 ShmAttach 与该帧同批时，XWayland 可能
			// 丢弃首个整帧（后续脏区正常）；整屏帧重发一次即完整。
			if s, ok := b.sink.(platform.FullRepaintSink); ok {
				s.RequestFullRepaint()
			} else {
				b.sink.RequestFrame()
			}
		}
	}
}

// onConfigure 客户区尺寸变化时的过渡处理。
//
// 有 _NET_WM_SYNC_REQUEST 的 WM（Mutter/XWayland）：不做旧帧 replay——
// WM 会冻结合成器窗口更新直到客户端 ack 新尺寸帧，帧首完整新帧直接上屏
// 即可，避免“旧尺寸内容 + 未定义新区”的可见中间态（大窗撕裂源）。
// 无 sync 的 WM：保持旧帧 1:1 replay 过渡（intersection），下一整帧覆盖。
func (p *Presenter) onConfigure() {
	syncMode := p.win.hasSyncRequest()
	p.mu.Lock()
	p.winReady = false // 尺寸已变：旧窗口内容不再视为已确认
	p.replay = !syncMode
	p.resizeGen++
	gen := p.resizeGen
	p.mu.Unlock()
	// 拖动空闲约 180ms 后补一帧整屏重画（不读回），把拖动期间的局部
	// 丢图/边条一次性覆盖；拖动过程中绝不阻塞消息线程。
	p.afterFunc(180*time.Millisecond, func() {
		if p.win == nil {
			return
		}
		p.win.Post(func() { p.requestIdleFullFrame(gen) })
	})
	if syncMode {
		return
	}
	p.mu.RLock()
	w, h := p.sw, p.sh
	has := p.staged != nil
	p.mu.RUnlock()
	if !has || w <= 0 || h <= 0 {
		if b := p.win.binder.Load(); b != nil {
			b.sink.RequestFrame()
		}
		return
	}
	if !p.upload(geom.RectXYWH(0, 0, float32(w), float32(h))) {
		if b := p.win.binder.Load(); b != nil {
			b.sink.RequestFrame()
		}
	}
}

// requestIdleFullFrame 在最近一次 Configure 后空闲时请求一帧整屏重画。
// 不在此处做 GetImage 读回：拖动结束后同步读回整窗（XWayland ~40ms）
// 会让松手瞬间明显一顿；稳态窗口已热，重新完整写入+CopyArea 足够兜底。
func (p *Presenter) requestIdleFullFrame(gen uint64) {
	p.mu.Lock()
	if p.closed || p.resizeGen != gen {
		p.mu.Unlock()
		return
	}
	p.verifyNext = false
	p.needsFull.Store(true)
	p.mu.Unlock()
	if b := p.win.binder.Load(); b != nil {
		if s, ok := b.sink.(platform.FullRepaintSink); ok {
			s.RequestFullRepaint()
		} else {
			b.sink.RequestFrame()
		}
	}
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
	if p.closed {
		p.mu.Unlock()
		return
	}
	resized := p.staged == nil || p.sw != w || p.sh != h
	if resized {
		need := w * 4 * h
		if p.staged == nil || len(p.staged) < need || len(p.staged) >= 2*need {
			p.staged = make([]byte, need)
		} else {
			p.staged = p.staged[:need]
		}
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
	if resized {
		// 容量复用后旧像素按新 stride 无意义：整帧重写（与引擎 resize
		// 整屏失效同语义），避免后续局部上传带出旧行内容。
		x0, y0, x1, y1 = 0, 0, w, h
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
	full := p.staged
	p.mu.Unlock()
	if traceX11 {
		// 诊断：统计非主题底色像素，区分“提交了空帧”与“上屏失败”。
		ink := 0
		for i := 0; i+2 < len(full); i += 4 {
			if full[i] != 0xF5 || full[i+1] != 0xF5 || full[i+2] != 0xF5 {
				ink++
			}
		}
		trace("submit frames=%d damage=%v suppress=%v ink=%d", p.frames, damage, p.suppressPost.Load(), ink)
	} else {
		trace("submit frames=%d damage=%v suppress=%v", p.frames, damage, p.suppressPost.Load())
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
		return
	}
	if !p.viewable.Load() || !p.exposed.Load() {
		p.presenting.Store(false)
		return
	}
	p.mu.RLock()
	dirty := p.dirty
	damage := p.damage
	w, h := p.sw, p.sh
	p.mu.RUnlock()
	trace("presentIfNeeded dirty=%v damage=%v", dirty, damage)
	if dirty && w > 0 && h > 0 {
		region := damage
		if p.needsFull.Swap(false) || region.IsEmpty() {
			region = geom.RectXYWH(0, 0, float32(w), float32(h))
		}
		began := time.Now()
		ok := p.upload(region)
		p.paintCostUs.Store(int64(time.Since(began)))
		if ok {
			p.mu.Lock()
			p.dirty = false
			p.painted++
			p.mu.Unlock()
		} else {
			// 失败保留脏区并短延迟重试（服务器未就绪/段失败）。
			p.needsFull.Store(true)
			p.afterFunc(10*time.Millisecond, p.postMissed)
		}
	}
	p.presenting.Store(false)
	if p.missed.Swap(false) {
		if p.paintCostUs.Load() > int64(frameBudget) {
			p.afterFunc(inputBreath, p.postMissed)
		} else {
			p.postMissed()
		}
	}
}

// afterFunc 是由 Presenter 持有的可取消定时器（Close 时统一 Stop）。
func (p *Presenter) afterFunc(d time.Duration, fn func()) {
	if p.timerStopped.Load() {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		p.timerMu.Lock()
		delete(p.timers, t)
		p.timerMu.Unlock()
		if p.timerStopped.Load() {
			return
		}
		fn()
	})
	p.timerMu.Lock()
	if p.timerStopped.Load() {
		p.timerMu.Unlock()
		t.Stop()
		return
	}
	if p.timers == nil {
		p.timers = map[*time.Timer]struct{}{}
	}
	p.timers[t] = struct{}{}
	p.timerMu.Unlock()
}

func (p *Presenter) stopTimers() {
	p.timerStopped.Store(true)
	p.timerMu.Lock()
	for t := range p.timers {
		t.Stop()
	}
	p.timers = nil
	p.timerMu.Unlock()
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

// onExpose 处理 Expose：有缓存帧立即整帧重放（系统要求重绘区域）。
func (p *Presenter) onExpose() {
	p.viewable.Store(true)
	p.exposed.Store(true)
	p.mu.RLock()
	w, h := p.sw, p.sh
	has := p.staged != nil
	p.mu.RUnlock()
	if has && w > 0 && h > 0 {
		p.needsFull.Store(true)
		if p.upload(geom.RectXYWH(0, 0, float32(w), float32(h))) {
			p.mu.Lock()
			p.painted++
			p.mu.Unlock()
			return
		}
	}
	if b := p.win.binder.Load(); b != nil {
		b.sink.RequestFrame()
	}
}

// RepaintNow 立即提交最近脏区（PresentOnMain 路径）。
func (p *Presenter) RepaintNow() {
	if !p.viewable.Load() {
		return
	}
	p.mu.RLock()
	dirty := p.dirty
	damage := p.damage
	w, h := p.sw, p.sh
	p.mu.RUnlock()
	trace("repaintNow dirty=%v damage=%v w=%d h=%d", dirty, damage, w, h)
	if !dirty || w == 0 || h == 0 {
		return
	}
	if damage.IsEmpty() {
		damage = geom.RectXYWH(0, 0, float32(w), float32(h))
	}
	began := time.Now()
	ok := p.upload(damage)
	p.paintCostUs.Store(int64(time.Since(began)))
	if !ok {
		p.needsFull.Store(true)
		p.afterFunc(10*time.Millisecond, p.postMissed)
		return
	}
	p.mu.Lock()
	p.dirty = false
	p.painted++
	p.mu.Unlock()
}

// Present 同步呈现（渲染在主线程时由渲染方调用）。
func (p *Presenter) Present() { p.RepaintNow() }

// Paint 立即整帧重放（PresentNow/自检）。
func (p *Presenter) Paint() bool {
	if !p.viewable.Load() {
		return false
	}
	p.mu.RLock()
	has := p.staged != nil
	w, h := p.sw, p.sh
	p.mu.RUnlock()
	if !has {
		return false
	}
	if !p.upload(geom.RectXYWH(0, 0, float32(w), float32(h))) {
		return false
	}
	p.mu.Lock()
	p.painted++
	p.mu.Unlock()
	return true
}

// segmentFor 返回容量至少 need 字节的共享段；沿用 Qt backingstore 的
// 容量策略：新需求超过当前容量才重建，容量 ≥ 2×需求时才收缩（避免
// 拖动中每步重建段 → Xwayland 每步重建纹理，GL OOM 的放大源）。
// created 表示本次新建了段：XWayland 对新段的早期 SHM 帧会静默丢弃，
// 调用方首帧改走核心 PutImage 回退。
func (p *Presenter) segmentFor(need int) (seg *ShmSegment, created bool) {
	p.mu.Lock()
	seg = p.seg
	p.mu.Unlock()
	if seg != nil && seg.Size() >= need && seg.Size() < 2*need {
		return seg, false
	}
	conn := p.win.conn()
	if conn == nil {
		return nil, false
	}
	size := nextPow2(need + 64)
	grown, err := conn.NewShmSegment(size)
	if err != nil {
		trace("presenter: SHM 段重建失败 need=%d: %v", need, err)
		return nil, false
	}
	p.mu.Lock()
	old := p.seg
	p.seg = grown
	p.mu.Unlock()
	oldSize := 0
	if old != nil {
		oldSize = old.Size()
		old.Release()
	}
	trace("presenter: SHM 段重建 need=%d old=%d new=%d", need, oldSize, size)
	return grown, true
}

// nextPow2 返回 ≥n 的 2 的幂（容量池步进，减少重建次数）。
func nextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

// upload 双缓冲上屏：staged → 离屏 pixmap（校验完整）→ 单次 CopyArea 到窗口。
// 返回 false 表示未完整上屏（调用方保留脏区，10ms 后就绪重试）。
func (p *Presenter) upload(region geom.Rect) bool {
	if !p.viewable.Load() || !p.exposed.Load() {
		trace("presenter: upload skipped（未 Expose/不可见）")
		return false
	}
	p.mu.RLock()
	w, h := p.sw, p.sh
	staged := p.staged
	p.mu.RUnlock()
	if staged == nil || w <= 0 || h <= 0 {
		trace("presenter: upload skipped staged=%v %dx%d", staged != nil, w, h)
		return false
	}
	if !p.ensureGC() {
		return false
	}
	if !p.ensurePixmap(w, h) {
		return false
	}
	p.mu.RLock()
	pm := p.pm
	pmReady := p.pmReady
	winReady := p.winReady
	verify := p.verifyNext
	replay := p.replay
	p.mu.RUnlock()
	if pm == 0 {
		return false
	}
	conn := p.win.conn()

	// Configure 过渡帧：旧帧 1:1 CopyArea 立即上屏（不读回）。窗口已由
	// WM 变大/变小，旧 pixmap 仍完整；新尺寸整帧随后由引擎覆盖。
	if replay {
		p.mu.Lock()
		p.replay = false
		p.mu.Unlock()
	}
	if replay && pmReady {
		if err := conn.CopyArea(pm, p.win.wid, p.gc, 0, 0, 0, 0, uint16(w), uint16(h)); err != nil {
			trace("presenter: replay CopyArea 失败: %v", err)
			return false
		}
		trace("presenter: resize 过渡帧（无读回）")
		return true
	}

	// 新 pixmap/新窗口：只做整帧提交。首帧把 staged 分块 PutImage 写进
	// 离屏 pixmap（对用户不可见），读回校验完整后才 CopyArea 上屏。
	if !pmReady {
		region = geom.RectXYWH(0, 0, float32(w), float32(h))
	}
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
		trace("presenter: upload 参数越界 x0=%d x1=%d y0=%d y1=%d", x0, x1, y0, y1)
		return false
	}
	if !pmReady {
		// 整帧优先走 SHM→pixmap（单请求，服务端直接读共享段）；无 SHM
		// 或建段失败才回退核心 PutImage。拖动中每步都换尺寸 = 每帧
		// 整帧上传，核心 PutImage 走 socket 拷贝实测把帧耗时推到 30ms+。
		if !p.shmToPixmap(pm, geom.RectXYWH(0, 0, float32(w), float32(h)), staged, w, h) {
			if err := conn.PutImageRegion(pm, p.gc, staged, w, h, 0, 0, w, h); err != nil {
				trace("presenter: pixmap PutImage 失败: %v", err)
				return false
			}
		}
		if verify {
			diff, ok := p.drawableDiff(pm, staged, w, h)
			if !ok || diff != 0 {
				trace("presenter: pixmap 读回不一致 diff=%d ok=%v（重试）", diff, ok)
				return false
			}
			trace("presenter: pixmap 整帧校验通过")
		}
		p.mu.Lock()
		p.pmReady = true
		p.mu.Unlock()
	} else if winReady {
		// 正常帧：脏区先 SHM 写 pixmap（不进屏幕），失败回退 PutImage 到 pixmap。
		if !p.shmToPixmap(pm, region, staged, w, h) {
			if err := conn.PutImageRegion(pm, p.gc, staged, w, h, x0, y0, x1, y1); err != nil {
				trace("presenter: 脏区 PutImage 失败: %v", err)
				return false
			}
		}
	}

	cx0, cy0, cx1, cy1 := x0, y0, x1, y1
	if !winReady {
		cx0, cy0, cx1, cy1 = 0, 0, w, h
	}
	if err := conn.CopyArea(pm, p.win.wid, p.gc, int16(cx0), int16(cy0), int16(cx0), int16(cy0), uint16(cx1-cx0), uint16(cy1-cy0)); err != nil {
		trace("presenter: CopyArea 失败: %v", err)
		return false
	}
	if !winReady {
		if !verify {
			// 交互 resize：完整帧原子拷贝即视为已上屏；读回校验推迟到
			// 拖动空闲后的 requestVerifyIfIdle 一次完成。
			p.mu.Lock()
			p.winReady = true
			p.replay = false
			p.mu.Unlock()
			p.win.ackSyncPresented(w, h)
			trace("presenter: 双缓冲上屏（拖动路径，无读回）")
			return true
		}
		// 启动/重新可见/空闲复核：CopyArea 也是 XWayland 早期可能丢的
		// 请求，读回校验，不一致则保留 dirty 重试。
		diff, ok := p.drawableDiff(p.win.wid, staged, w, h)
		if ok && diff == 0 {
			p.mu.Lock()
			p.winReady = true
			p.verifyNext = false
			p.mu.Unlock()
			p.win.ackSyncPresented(w, h)
			trace("presenter: 双缓冲上屏校验通过")
			return true
		}
		trace("presenter: 窗口读回不一致 diff=%d ok=%v（重试）", diff, ok)
		return false
	}
	p.win.ackSyncPresented(w, h)
	return true
}

// ensurePixmap 保证存在容量足够（2 的幂）的 depth 离屏 pixmap。
// 新尺寸在容量内只更新逻辑尺寸并标记需整帧重写；超出容量或容量过大
// （≥2×新尺寸）才重建——对齐 Qt qxcbbackingstore 的段复用阈值。
func (p *Presenter) ensurePixmap(w, h int) bool {
	p.mu.Lock()
	if p.pm != 0 && p.pmCapW >= w && p.pmCapH >= h && !(p.pmCapW >= 2*w && p.pmCapH >= 2*h) {
		if p.pmW != w || p.pmH != h {
			p.pmW, p.pmH = w, h
			p.pmReady, p.winReady = false, false
		}
		p.mu.Unlock()
		return true
	}
	old := p.pm
	p.mu.Unlock()
	conn := p.win.conn()
	if old != 0 {
		_ = conn.FreePixmap(old)
	}
	depth := uint8(conn.setup.RootDepth)
	capW, capH := nextPow2(w), nextPow2(h)
	pid := conn.NewXID()
	if err := conn.CreatePixmap(pid, p.win.wid, uint16(capW), uint16(capH), depth); err != nil {
		trace("presenter: CreatePixmap 失败: %v", err)
		return false
	}
	p.mu.Lock()
	p.pm, p.pmCapW, p.pmCapH = pid, capW, capH
	p.pmW, p.pmH = w, h
	p.pmReady, p.winReady = false, false
	p.mu.Unlock()
	trace("presenter: 离屏 pixmap=%d 容量=%dx%d 逻辑=%dx%d depth=%d", pid, capW, capH, w, h, depth)
	return true
}

// shmToPixmap 用 SHM 把 staged 脏区写入离屏 pixmap（单请求，不直接可见）。
func (p *Presenter) shmToPixmap(dst uint32, region geom.Rect, staged []byte, w, h int) bool {
	seg, created := p.segmentFor(w * 4 * h)
	if seg == nil {
		return false
	}
	if created {
		if err := p.win.conn().Sync(); err != nil {
			trace("presenter: new segment sync 失败: %v", err)
			return false
		}
	}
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
	if x0 >= x1 || y0 >= y1 || len(seg.Bytes()) < w*4*h {
		return false
	}
	buf := seg.Bytes()
	dstride := w * 4
	for y := y0; y < y1; y++ {
		row := y * dstride
		copy(buf[row+x0*4:row+x1*4], staged[row+x0*4:row+x1*4])
	}
	// offset=0（整图容量按 w×h 校验，子区走 srcX/srcY）。
	if err := p.win.conn().ShmPutImage(seg, dst, p.gc, uint16(w), uint16(h),
		int16(x0), int16(y0), uint16(x1-x0), uint16(y1-y0),
		int16(x0), int16(y0), uint8(p.win.conn().setup.RootDepth), 0); err != nil {
		trace("presenter: ShmPutImage(pixmap) 失败: %v", err)
		return false
	}
	return true
}

// frameDiff 读回窗口与 staged 全帧比对。
func (p *Presenter) frameDiff(staged []byte, w, h int) (int, bool) {
	return p.drawableDiff(p.win.wid, staged, w, h)
}

// drawableDiff 读回任意 drawable（窗口/pixmap）与 staged 全帧比对（BGRX）。
func (p *Presenter) drawableDiff(drawable uint32, staged []byte, w, h int) (int, bool) {
	if staged == nil || len(staged) < w*4*h || w <= 0 || h <= 0 {
		return 0, false
	}
	img, err := p.win.conn().GetImage(drawable, 0, 0, uint16(w), uint16(h))
	if err != nil {
		trace("verify: GetImage 失败: %v", err)
		return 0, false
	}
	bpl := (w*int(p.win.conn().setup.BPP) + 31) / 32 * 4
	if len(img) < bpl*h {
		return 0, false
	}
	diff := 0
	for y := 0; y < h; y++ {
		si := y * bpl
		oi := y * w * 4
		for x := 0; x < w; x++ {
			if img[si+x*4] != staged[oi+x*4] || img[si+x*4+1] != staged[oi+x*4+1] || img[si+x*4+2] != staged[oi+x*4+2] {
				diff++
			}
		}
	}
	return diff, true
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
// Close 释放 GC/pixmap/SHM 段（幂等；同时取消所有定时器）。
func (p *Presenter) Close() {
	p.stopTimers()
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	gc := p.gc
	seg := p.seg
	pm := p.pm
	p.gc, p.seg, p.pm = 0, nil, 0
	p.staged = nil
	p.dirty = false
	p.mu.Unlock()
	if gc != 0 && p.win != nil {
		_ = p.win.conn().FreeGC(gc)
	}
	if pm != 0 {
		_ = p.win.conn().FreePixmap(pm)
	}
	if seg != nil {
		seg.Release()
	}
}

var _ platform.Presenter = (*Presenter)(nil)
