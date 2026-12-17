//go:build linux

package wayland

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux"
	"github.com/energye/lcl/wg/textinput"
)

// ── Wayland 窗口壳（platform.Window/App 实现） ─────────────────────
//
// 与 X11 壳同构：Conn 由 UI 线程独占；帧线程只经唤醒管道投递；事件循环
// select{wl fd, pipe}；Binder/Presenter 复用同一数据面语义。差异：窗口
// 尺寸由合成器 configure 决定（ack 后我们跟随），无客户端反读（像素证据
// = 合成器 grim + 自身上传缓冲），按下隐式 grab（无显式捕获）。

// App 实现 platform.App。
type App struct {
	mu    sync.Mutex
	conn  *Conn
	reg   *Registry
	comp  *Compositor
	shm   *Shm
	xdg   *XdgWMBase
	seat  *Seat
	tiMgr *TextInputManager // zwp_text_input_manager_v3（缺失时 nil=旧 D-Bus 通道）
	tiIM  *nativeIM
	ptr   *Pointer
	kbd   *Keyboard
	main  *Window
	wakeR uintptr
	wakeW uintptr
	quit  bool
	uiTID uintptr
}

// NewApp 创建 Wayland 应用。
func NewApp() *App {
	runtime.LockOSThread()
	return &App{uiTID: CurrentThreadID()}
}

func (a *App) ensure() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn != nil {
		return nil
	}
	c, err := Dial()
	if err != nil {
		return err
	}
	reg, err := c.GetRegistry(nil)
	if err != nil {
		c.Close()
		return err
	}
	if err := c.Roundtrip(); err != nil {
		c.Close()
		return err
	}
	for _, need := range []string{"wl_shm", "wl_compositor", "xdg_wm_base", "wl_seat"} {
		if _, ok := reg.Globals[need]; !ok {
			c.Close()
			return fmt.Errorf("wayland: 合成器缺少 %s", need)
		}
	}
	comp := reg.NewCompositor(reg.Globals["wl_compositor"])
	shm := reg.NewShm(reg.Globals["wl_shm"])
	xdg := reg.NewXdgWMBase(reg.Globals["xdg_wm_base"])
	seat := reg.NewSeat(reg.Globals["wl_seat"])
	seat.OnCapabilities = func(caps uint32) { a.setupSeatLocked(caps) }
	var tiMgr *TextInputManager
	if g, ok := reg.Globals["zwp_text_input_manager_v3"]; ok {
		tiMgr = reg.NewTextInputManager(g)
	}
	if g, ok := reg.Globals["wl_output"]; ok {
		reg.NewOutput(g)
	}
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_NONBLOCK|syscall.O_CLOEXEC); err != nil {
		c.Close()
		return err
	}
	a.conn, a.reg, a.comp, a.shm, a.xdg, a.seat = c, reg, comp, shm, xdg, seat
	a.tiMgr = tiMgr
	a.wakeR, a.wakeW = uintptr(p[0]), uintptr(p[1])
	return nil
}

// setupSeatLocked 按 seat 能力创建指针/键盘并接到主窗 binder。
func (a *App) setupSeatLocked(caps uint32) {
	if caps&SeatCapPointer != 0 && a.ptr == nil {
		p := a.seat.GetPointer()
		a.ptr = p
		p.OnEnter = func(serial uint32, sx, sy float32) {
			if b := a.mainBinder(); b != nil {
				b.pointerEnter(sx, sy)
			}
		}
		p.OnLeave = func() {
			if b := a.mainBinder(); b != nil {
				b.pointerLeave()
			}
		}
		p.OnMotion = func(sx, sy float32) {
			if b := a.mainBinder(); b != nil {
				b.pointerMotion(sx, sy)
			}
		}
		p.OnButton = func(serial, tm, button uint32, pressed bool) {
			if button == btnLeft || button == btnMiddle || button == btnRight {
				if b := a.mainBinder(); b != nil {
					b.pointerButton(pressed)
				}
			}
		}
		p.OnAxis = func(tm, axis uint32, value float32) {
			if axis != 0 { // 只取纵向
				return
			}
			if b := a.mainBinder(); b != nil {
				b.pointerAxis(value)
			}
		}
	}
	if caps&SeatCapKeyboard != 0 && a.kbd == nil {
		k := a.seat.GetKeyboard()
		a.kbd = k
		k.OnKeymap = func(format uint32, fd int, size uint32) {
			if b := a.mainBinder(); b != nil {
				b.keymap(fd, size)
				return
			}
			syscall.Close(fd)
		}
		k.OnModifiers = func(serial, depressed, latched, locked, group uint32) {
			if b := a.mainBinder(); b != nil {
				b.modifiers(depressed, latched, locked, group)
			}
		}
		k.OnKey = func(serial, tm, key, state uint32) {
			if b := a.mainBinder(); b != nil {
				b.key(key, state)
			}
		}
	}
}

func (a *App) mainBinder() *Binder {
	a.mu.Lock()
	w := a.main
	a.mu.Unlock()
	if w == nil {
		return nil
	}
	return w.binder.Load()
}

// NewWindow 实现 platform.App。
func (a *App) NewWindow(spec platform.Spec) (platform.Window, error) {
	if err := a.ensure(); err != nil {
		return nil, err
	}
	if spec.Width <= 0 {
		spec.Width = 1080
	}
	if spec.Height <= 0 {
		spec.Height = 720
	}
	w := &Window{app: a, spec: spec, scale: 1,
		client: geom.Sz(float32(spec.Width), float32(spec.Height))}
	a.mu.Lock()
	if a.main == nil {
		a.main = w
	}
	a.mu.Unlock()
	return w, nil
}

// Run 实现 platform.App：事件循环（wl fd + 唤醒 pipe）。
func (a *App) Run() error {
	if err := a.ensure(); err != nil {
		return err
	}
	fd, err := a.conn.FD()
	if err != nil {
		return err
	}
	for {
		a.mu.Lock()
		quit := a.quit
		a.mu.Unlock()
		if quit {
			return nil
		}
		// 内存缓冲里的完整消息优先派发（Roundtrip 返回时可能残留，
		// 此时 fd 不再可读——只靠 select 会永久错过）。
		if err := a.drainBuffered(); err != nil {
			return err
		}
		rfds, n, err := selectTwo(fd, a.wakeR, -1)
		if err != nil {
			return err
		}
		if traceWL {
			tracef("select n=%d wl=%v wake=%v", n, rfds[0], rfds[1])
		}
		if n == 0 {
			continue
		}
		if rfds[0] {
			// 可读才派发（最多一批）；协议错误致命。
			for i := 0; i < 128; i++ {
				if !a.conn.HasBuffered() && !fdReadable(fd) {
					break
				}
				if err := a.conn.DispatchOne(); err != nil {
					return err
				}
			}
		}
		if rfds[1] {
			var buf [64]byte
			for {
				if _, err := syscall.Read(int(a.wakeR), buf[:]); err != nil {
					break
				}
			}
			a.mu.Lock()
			win := a.main
			a.mu.Unlock()
			if win != nil {
				win.presentIfNeeded()
			}
		}
	}
}

// drainBuffered 派发内存缓冲里的完整消息。
func (a *App) drainBuffered() error {
	for i := 0; i < 128 && a.conn.HasBuffered(); i++ {
		if err := a.conn.DispatchOne(); err != nil {
			return err
		}
	}
	return nil
}

// Quit 实现 platform.App。
func (a *App) Quit() {
	a.mu.Lock()
	a.quit = true
	r := a.wakeW
	a.mu.Unlock()
	if r != 0 {
		syscall.Write(int(r), []byte{1})
	}
}

// wake 唤醒事件循环（present/invoke 投递）。
func (a *App) wake() {
	a.mu.Lock()
	w := a.wakeW
	a.mu.Unlock()
	if w != 0 {
		syscall.Write(int(w), []byte{1})
	}
}

func (a *App) connThreadID() uintptr { return a.uiTID }

// selectTwo 等两个 fd；timeout<0 无限阻塞。
func selectTwo(fd1, fd2 uintptr, timeout time.Duration) ([2]bool, int, error) {
	var rfds syscall.FdSet
	set := func(fd uintptr) error {
		i := int(fd / 64)
		if i >= len(rfds.Bits) {
			return fmt.Errorf("wayland: fd 超出 select 范围")
		}
		rfds.Bits[i] |= 1 << (fd % 64)
		return nil
	}
	if err := set(fd1); err != nil {
		return [2]bool{}, 0, err
	}
	if fd2 != 0 {
		if err := set(fd2); err != nil {
			return [2]bool{}, 0, err
		}
	}
	var tv *syscall.Timeval
	if timeout >= 0 {
		t := syscall.NsecToTimeval(timeout.Nanoseconds())
		tv = &t
	}
	n, err := syscall.Select(maxfd(fd1, fd2)+1, &rfds, nil, nil, tv)
	if err == syscall.EINTR {
		return [2]bool{}, 0, nil
	}
	if err != nil {
		return [2]bool{}, 0, err
	}
	has := func(fd uintptr) bool { return rfds.Bits[fd/64]&(1<<(fd%64)) != 0 }
	return [2]bool{has(fd1), fd2 != 0 && has(fd2)}, n, nil
}

func maxfd(a, b uintptr) int {
	if b > a {
		return int(b)
	}
	return int(a)
}

// fdReadable 非阻塞判断 fd 是否可读。
func fdReadable(fd uintptr) bool {
	var rfds syscall.FdSet
	i := int(fd / 64)
	if i >= len(rfds.Bits) {
		return false
	}
	rfds.Bits[i] |= 1 << (fd % 64)
	zero := syscall.Timeval{}
	n, err := syscall.Select(int(fd)+1, &rfds, nil, nil, &zero)
	return err == nil && n > 0
}

// ── Window ─────────────────────────────────────────────────────────

// Window 实现 platform.Window。
type Window struct {
	app     *App
	spec    platform.Spec
	mu      sync.Mutex
	scale   float32
	client  geom.Size
	hooks   platform.StartHooks
	started bool

	surface   *Surface
	xs        *XdgSurface
	toplevel  *XdgToplevel
	presenter *Presenter
	binder    atomic.Pointer[Binder]

	configured bool
	closed     bool
}

func (w *Window) conn() *Conn { return w.app.conn }

// ClientSize 实现 platform.Window。
func (w *Window) ClientSize() geom.Size {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client
}

func (w *Window) setClientSize(cw, ch int) {
	w.mu.Lock()
	w.client = geom.Sz(float32(cw), float32(ch))
	w.mu.Unlock()
}

// Scale 实现 platform.Window（wl_output scale=1 固定；分数缩放下一轮）。
func (w *Window) Scale() float32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.scale <= 0 {
		return 1
	}
	return w.scale
}

// Interactive 实现 platform.Window。
func (w *Window) Interactive() bool { return true }

// nativeTextInput 返回进程级 text-input-v3 Method（协议可用且未强制
// legacy 时；否则 nil 表示沿用 D-Bus 后端）。
func (a *App) nativeTextInput() *nativeIM {
	if os.Getenv("WG_IME_LEGACY") != "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tiMgr == nil {
		return nil
	}
	if a.tiIM == nil {
		a.tiIM = newNativeIM(a)
	}
	return a.tiIM
}

// waylandServices 同构：linux 平台服务；输入通道按协议可用性选择。
type waylandServices struct {
	linux.Services
	w *Window
}

// TextInput 实现 platform.Services：text-input-v3 优先（合成器通道），
// 协议缺失或 WG_IME_LEGACY=1 时回落 linux D-Bus 后端（IBus/fcitx5）。
func (s waylandServices) TextInput() textinput.Method {
	if s.w != nil && s.w.app != nil {
		if m := s.w.app.nativeTextInput(); m != nil {
			return m
		}
	}
	return s.Services.TextInput()
}

func (w *Window) Services() platform.Services { return waylandServices{linux.Services{}, w} }

// Start 实现 platform.Window：建 surface/xdg 对象、装配 Binder/Presenter，
// 首次空提交触发 configure（尺寸以合成器后续 configure 为准）。
func (w *Window) Start(sink platform.EventSink, hooks platform.StartHooks) error {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return nil
	}
	w.started = true
	w.hooks = hooks
	w.mu.Unlock()

	b := newBinder(w, sink)
	b.setResizeHook(hooks.ClientSizeChanged)
	b.SetRender(hooks.Render)

	surf := w.app.comp.CreateSurface()
	xs := w.app.xdg.GetXdgSurface(surf)
	top := xs.GetToplevel()
	top.SetTitle(w.spec.Title)
	top.SetAppID(appID())
	// 固定尺寸语义 = Win32/LCL 的精确客户区：min=max=目标（浮动窗由
	// 合成器 clamp 到该尺寸；平铺模式下合成器仍可能覆盖）。
	top.SetMinSize(w.spec.Width, w.spec.Height)
	top.SetMaxSize(w.spec.Width, w.spec.Height)
	top.OnClose = func() {
		if b := w.binder.Load(); b != nil {
			b.disableTextInput()
		}
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		if w.hooks.OnClose != nil {
			w.hooks.OnClose()
		}
		w.app.Quit()
	}
	top.OnConfigure = func(cw, ch int) {
		if cw > 0 && ch > 0 {
			w.applyConfigure(cw, ch)
		}
	}
	xs.OnConfigure = func(serial uint32) {
		xs.AckConfigure(serial)
		w.applyConfigureSize(&w.spec)
	}
	w.surface, w.xs, w.toplevel = surf, xs, top
	b.attachTextInput()

	p := newPresenter(w)
	p.SetResizePresent(hooks.Stretch, hooks.Background)
	b.SetPresenter(p)
	w.presenter = p
	w.binder.Store(b)

	// 初始空提交 → 合成器回 configure。
	surf.Commit()
	if err := w.app.conn.Sync(); err != nil {
		return err
	}
	// 等初始 configure（协议要求提交 buffer 前必须先 configure）。
	// sway/wlroots headless 的事务由输出帧驱动，新客户端首个 toplevel 的
	// 初始 configure 偶发延迟到合成器下一次活动（外部 kick，如任意
	// swaymsg/IPC 或其它客户端提交）——验收脚本用周期 IPC 驱动（08 §9）。
	deadline := time.Now().Add(3 * time.Second)
	for !w.isConfigured() && time.Now().Before(deadline) {
		if w.app.conn.HasBuffered() {
			if err := w.app.conn.DispatchOne(); err != nil {
				return err
			}
			continue
		}
		fd, _ := w.app.conn.FD()
		if fdReadable(fd) {
			if err := w.app.conn.DispatchOne(); err != nil {
				return err
			}
		} else {
			time.Sleep(2 * time.Millisecond)
		}
	}
	tracef("start: done configured=%v size=%v", w.isConfigured(), w.ClientSize())
	return nil
}

func (w *Window) isConfigured() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.configured
}

// applyConfigureSize 在 xdg_surface.configure 时把已知 toplevel 尺寸落地。
func (w *Window) applyConfigureSize(spec *platform.Spec) {
	w.mu.Lock()
	w.configured = true
	w.mu.Unlock()
	if w.toplevel != nil && w.toplevel.Width > 0 && w.toplevel.Height > 0 {
		w.applyConfigure(w.toplevel.Width, w.toplevel.Height)
	}
}

// applyConfigure 应用合成器尺寸：重建段 + 通知引擎。
func (w *Window) applyConfigure(cw, ch int) {
	old := w.ClientSize()
	changed := int(old.W) != cw || int(old.H) != ch
	w.setClientSize(cw, ch)
	if w.presenter != nil {
		if err := w.presenter.ensureSegment(cw, ch); err != nil {
			tracef("configure: ensureSegment %dx%d 失败: %v", cw, ch, err)
			return
		}
		w.presenter.needsFull.Store(true)
	} else {
		tracef("configure: presenter 尚未装配，段延后")
	}
	if changed {
		if w.hooks.ClientSizeChanged != nil {
			w.hooks.ClientSizeChanged(cw, ch)
		}
		if b := w.binder.Load(); b != nil {
			b.onResize(cw, ch)
		}
	}
}

// Show 实现 platform.Window（Wayland 首提交即映射，无需额外动作）。
func (w *Window) Show() {}

// Close 实现 platform.Window。
func (w *Window) Close() {
	if b := w.binder.Load(); b != nil {
		b.disableTextInput()
	}
	w.mu.Lock()
	closed := w.closed
	w.closed = true
	w.mu.Unlock()
	if !closed && w.surface != nil {
		w.surface.Destroy()
	}
}

// Focus 实现 platform.Window（焦点由合成器策略决定）。
func (w *Window) Focus() {}

// SetTitle 实现 platform.Window。
func (w *Window) SetTitle(title string) {
	w.spec.Title = title
	if w.toplevel != nil {
		w.toplevel.SetTitle(title)
	}
}

// OnUIThread 实现 platform.Window。
func (w *Window) OnUIThread() bool { return CurrentThreadID() == w.app.connThreadID() }

// InvokeSync / Post / PostRender：经 binder 队列（UI 线程=事件循环线程）。
func (w *Window) InvokeSync(fn func()) {
	if b := w.binder.Load(); b != nil {
		b.InvokeSync(fn)
		return
	}
	if fn != nil {
		fn()
	}
}

func (w *Window) Post(fn func()) {
	if b := w.binder.Load(); b != nil {
		b.InvokeAsync(fn)
		return
	}
	if fn != nil {
		fn()
	}
}

func (w *Window) PostRender() bool {
	if b := w.binder.Load(); b != nil {
		return b.postRender()
	}
	return false
}

func (w *Window) SetCursor(c platform.Cursor) {
	if b := w.binder.Load(); b != nil {
		b.SetCursor(c)
	}
}

func (w *Window) PointerPos() (geom.Point, bool) {
	if b := w.binder.Load(); b != nil {
		return b.PointerPos()
	}
	return geom.Point{}, false
}

func (w *Window) SetInputScale(scale float32) {
	if b := w.binder.Load(); b != nil {
		b.setInputScale(scale)
	}
}

func (w *Window) Capture(on bool) {
	if b := w.binder.Load(); b != nil {
		b.setCapture(on)
	}
}

func (w *Window) Invalidate(r geom.Rect) {
	if p := w.presenter; p != nil {
		p.RepaintNow()
	}
}

func (w *Window) Repaint() {
	if p := w.presenter; p != nil {
		p.RepaintNow()
	}
}

func (w *Window) Presenter() platform.Presenter {
	if w.presenter == nil {
		return nil
	}
	return w.presenter
}

func (w *Window) App() platform.App { return w.app }

// WindowPixelStats 实现 platform.PixelProbe：Wayland 无客户端反读，采样
// **自身上传缓冲**（内容证据；上屏证据由合成器侧 grim 截图承担）。
func (w *Window) WindowPixelStats(step int) (nonWhite, sampled, cw, ch int, ok bool) {
	if step < 1 {
		step = 8
	}
	p := w.presenter
	if p == nil {
		return 0, 0, 0, 0, false
	}
	p.mu.RLock()
	staged := p.staged
	cw, ch = p.sw, p.sh
	p.mu.RUnlock()
	if staged == nil || cw <= 0 || ch <= 0 {
		return 0, 0, cw, ch, false
	}
	for y := 0; y < ch; y += step {
		for x := 0; x < cw; x += step {
			o := (y*cw + x) * 4
			sampled++
			if staged[o] != 255 || staged[o+1] != 255 || staged[o+2] != 255 {
				nonWhite++
			}
		}
	}
	return nonWhite, sampled, cw, ch, true
}

var _ platform.PixelProbe = (*Window)(nil)

// presentIfNeeded 事件循环 pipe 唤醒路径。
func (w *Window) presentIfNeeded() {
	if b := w.binder.Load(); b != nil {
		b.drainInvoke()
		pending := b.renderPending.Swap(false)
		if traceWL {
			tracef("wake: renderPending=%v hasRender=%v", pending, b.render != nil)
		}
		if pending && b.render != nil {
			b.render()
		}
	}
	if p := w.presenter; p != nil {
		p.presentIfNeeded()
	}
}

// 编译期断言。
var _ platform.Window = (*Window)(nil)
var _ platform.App = (*App)(nil)

// 环境探测辅助（供默认工厂）。
func haveWayland() bool { return os.Getenv("WAYLAND_DISPLAY") != "" }

// appID 返回 xdg_toplevel app_id（WG_WL_APPID 可覆盖，默认 wg-window）。
func appID() string {
	if v := os.Getenv("WG_WL_APPID"); v != "" {
		return v
	}
	return "wg-window"
}
