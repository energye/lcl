//go:build linux

package x11

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux"
	"github.com/energye/lcl/wg/platform/x11/proto"
)

// ── X11 窗口壳（platform.Window/App 实现） ─────────────────────────
//
// 线程模型：Conn 由 UI 线程独占（Run 所在 goroutine）。帧线程只通过
// pipe 唤醒（present 投递），事件循环 select{X fd, pipe}。
// 与 Windows 壳同构：Binder 复用 host.Router/Normalizer 的数据面，
// Presenter 保留 staged/damage/闭环 presenting/missed/inputBreath 语义。

// App 实现 platform.App。
type App struct {
	mu        sync.Mutex
	conn      *Conn
	main      *Window
	windows   map[uint32]*Window
	scale     float32
	ew        *ewmhAtoms
	wakeR     uintptr // 自唤醒 pipe（present/invoke 投递）
	wakeW     uintptr
	quit      bool
	keymap    map[uint8][]uint32
	xkb       *xkbMap
	clipboard *Clipboard
	uiTID     uintptr
}

// NewApp 创建 X11 应用（调用 DISPLAY 由 NewWindow 惰性建连）。
func NewApp() *App {
	runtime.LockOSThread() // UI 线程=调用线程（后续 IME 亲和）
	return &App{uiTID: CurrentThreadID()}
}

func (a *App) ensure() error {
	a.mu.Lock()
	ready := a.conn != nil
	a.mu.Unlock()
	if ready {
		return nil
	}
	c, err := Dial(displayFromEnv())
	if err != nil {
		return err
	}
	// MIT-SHM 可用则启用（不可用时呈现走核心 PutImage 回退；X11 壳
	// 不得因扩展缺失拒绝启动——Xvfb/远程 X 均可能无 SHM）。
	if err := c.InitSHM(); err != nil {
		trace("MIT-SHM 不可用，使用 PutImage 回退: %v", err)
	}
	km, err := c.GetKeyboardMapping()
	if err != nil {
		c.Close()
		return err
	}
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_NONBLOCK|syscall.O_CLOEXEC); err != nil {
		c.Close()
		return err
	}
	a.mu.Lock()
	a.conn, a.keymap, a.wakeR, a.wakeW = c, km, uintptr(p[0]), uintptr(p[1])
	a.windows = map[uint32]*Window{}
	a.mu.Unlock()
	a.initEWMH(c)
	a.scale = a.readXftDPI()
	a.watchRootChanges(c)
	a.initXKB(c)
	return nil
}

func displayFromEnv() string {
	if d, ok := syscall.Getenv("DISPLAY"); ok && d != "" {
		return d
	}
	return ":0"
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
	c := a.conn
	wid := c.NewXID()
	mask := uint32(MaskExposure | MaskStructureNoti | MaskKeyPress | MaskKeyRelease |
		MaskButtonPress | MaskButtonRelease | MaskPointerMotion | MaskEnterWindow |
		MaskLeaveWindow | MaskFocusChange | MaskPropertyChg)
	// 初始位置：按主屏居中（GTK/Qt 默认语义；多屏由 WM 调整）。
	sx, sy := int16(0), int16(0)
	if c.Setup().WidthPx > uint16(spec.Width) && spec.Width > 0 {
		sx = int16((int(c.Setup().WidthPx) - int(spec.Width)) / 2)
	}
	if c.Setup().HeightPx > uint16(spec.Height) && spec.Height > 0 {
		sy = int16((int(c.Setup().HeightPx) - int(spec.Height)) / 2)
	}
	if err := c.CreateWindow(wid, c.Setup().Root, sx, sy, uint16(spec.Width), uint16(spec.Height), mask, 0x101010); err != nil {
		return nil, err
	}
	w := &Window{app: a, spec: spec, wid: wid, scale: a.scale,
		client: geom.Sz(float32(spec.Width), float32(spec.Height))}
	// 标题与关窗协议。
	w.setTitleAtoms()
	a.mu.Lock()
	a.windows[wid] = w
	if a.main == nil {
		a.main = w
	}
	a.mu.Unlock()
	return w, nil
}

// Run 实现 platform.App：事件循环（X fd + 唤醒 pipe）。
func (a *App) Run() (err error) {
	defer func() {
		if err != nil {
			// 连接丢失/协议错误必须有持久原因（用户现场只看 stderr 日志）；
			// Xwayland GL OOM/崩溃在环境侧，应用侧至少记录清晰的退出原因。
			fmt.Fprintf(os.Stderr, "x11: 事件循环退出（连接丢失/协议错误）: %v\n", err)
		}
	}()
	if err = a.ensure(); err != nil {
		return err
	}
	c := a.conn
	xfd, err := c.FD()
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
		// roundTrip 等回复期间读到的事件排在 evq 里，而 fd 上未必还有未读
		// 字节（select 不会再报可读）——必须每拍先清 evq 积压再进 select，
		// 否则 MapNotify/Expose/Enter 会滞留到下一次真实输入才被派发。
		if err := a.drainEvents(c); err != nil {
			return err
		}
		rfds, n, err := selectTwo(xfd, a.wakeR, -1)
		if err != nil {
			return err
		}
		if traceX11 {
			trace("select n=%d x=%v wake=%v", n, rfds[0], rfds[1])
		}
		if n == 0 {
			continue
		}
		if rfds[0] {
			if err := a.drainEvents(c); err != nil {
				return err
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
			wins := make([]*Window, 0, len(a.windows))
			for _, w := range a.windows {
				wins = append(wins, w)
			}
			a.mu.Unlock()
			for _, w := range wins {
				trace("wake")
				w.presentIfNeeded()
			}
		}
	}
}

// drainEvents 派发当前可读的 X 事件与 evq 积压（最多一批，避免饿死 pipe）。
//
// 每次循环"可读才整包读"：WaitReadable(0) 遇 evq 非空或 fd 可读立即返回，
// 否则退出批次；无主回复只消费一包后继续，绝不阻塞等待下一包。
// 异步 X 错误（no-reply 请求失败）只记录不致命——Xlib 同语义（错误上抛
// 处理器，连接继续；把异步错误当致命会让一次滚轮坏帧杀掉整个窗口）。
func (a *App) drainEvents(c *Conn) error {
	for i := 0; i < 128; i++ {
		if err := c.WaitReadable(0); err != nil {
			return nil
		}
		ev, err := c.ReadEvent()
		if err == ErrStrayReply {
			trace("stray reply consumed")
			continue
		}
		if err != nil {
			if errors.Is(err, ErrXError) {
				c.asyncErr = err
				trace("async x error: %v", err)
				continue
			}
			return err
		}
		trace("event type=%d begin", ev.Type)
		a.dispatch(ev)
		trace("event type=%d end", ev.Type)
	}
	return nil
}

// dispatch 把事件路由到目标窗口（根窗口级事件先处理）。
func (a *App) dispatch(ev Event) {
	if ev.Type == EvExtension {
		// XKB MapNotify：键盘布局/映射变化，整表重载。
		if ev.Code == a.conn.xkbEventBase && ev.Detail == 1 {
			a.reloadKeymap()
		}
		return
	}
	if a.handleRootEvent(ev) {
		return
	}
	if a.clipboard != nil && a.clipboard.handleEvent(ev) {
		return // 外发 INCR 的 PropertyNotify（requestor 窗口）
	}
	if ev.Type == EvMappingNotify {
		a.reloadKeymap()
		return
	}
	wid := eventWindow(ev)
	a.mu.Lock()
	win := a.windows[wid]
	if win == nil && (ev.Type == EvKeyPress || ev.Type == EvKeyRelease) {
		// 键盘事件目标=焦点窗口；事件窗口缺失时兜底主窗（不丢键）。
		win = a.main
	}
	a.mu.Unlock()
	if win == nil {
		return
	}
	win.handleEvent(ev)
}

func eventWindow(ev Event) uint32 {
	if ev.EventWin != 0 {
		return ev.EventWin
	}
	return ev.Root
}

// Quit 实现 platform.App（Post 投递到 UI 线程后调用）。
func (a *App) Quit() {
	a.mu.Lock()
	a.quit = true
	r := a.wakeW
	a.mu.Unlock()
	if r != 0 {
		one := []byte{1}
		syscall.Write(int(r), one)
	}
}

// wake 唤醒事件循环（present 投递）。
func (a *App) wake() {
	a.mu.Lock()
	w := a.wakeW
	a.mu.Unlock()
	if w != 0 {
		one := []byte{1}
		syscall.Write(int(w), one)
	}
}

// selectTwo 等两个 fd（xfd 与 pipe），返回可读集合；timeout < 0 无限阻塞。
//
// 无限阻塞是安全的：所有跨线程动作（present 投递/Invoke/Quit）都先写唤醒
// 管道再返回，不存在"需要超时轮询才能发现"的状态。
func selectTwo(fd1, fd2 uintptr, timeout time.Duration) ([2]bool, int, error) {
	var rfds syscall.FdSet
	set := func(fd uintptr) error {
		i := int(fd / 64)
		if i >= len(rfds.Bits) {
			return fmt.Errorf("x11: fd 超出 select 范围")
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

// ── Window ─────────────────────────────────────────────────────────

// Window 实现 platform.Window。
type Window struct {
	app       *App
	spec      platform.Spec
	wid       uint32
	scale     float32
	mu        sync.Mutex
	client    geom.Size
	hooks     platform.StartHooks
	started   bool
	binder    atomic.Pointer[Binder]
	presenter *Presenter

	// EWMH _NET_WM_SYNC_REQUEST：WM 在 resize 时等待客户端完成重绘再
	// 上屏；避免拖拽 resize 出现内容↔背景交替闪烁。
	syncCounter     uint32
	syncAtom        uint32
	syncPending     uint64
	syncHave        bool
	wmProtocolsAtom uint32

	// configure 合并（GTK next_layout 语义）：ConfigureNotify 只更新几何
	// 账本，引擎 Relayout 在本帧首统一应用；拖动中多条 configure 只落
	// 最新尺寸（WM 的 sync counter 在整帧上屏后 ack）。
	resizeDirty bool
	resizeW     int
	resizeH     int

	state platform.WindowState // 最近一次请求的窗口状态
}

func (w *Window) conn() *Conn { return w.app.conn }

// ClientSize 实现 platform.Window。
func (w *Window) ClientSize() geom.Size {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client
}

func (w *Window) clientSize() geom.Size { return w.ClientSize() }

func (w *Window) setClientSize(cw, ch int) {
	w.mu.Lock()
	w.client = geom.Sz(float32(cw), float32(ch))
	w.mu.Unlock()
}

// Scale 实现 platform.Window（Xvfb -dpi 96 / 桌面 96 → 1）。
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

// Start 实现 platform.Window：装配 Binder 与 SHM Presenter，并映射窗口。
func (w *Window) Start(sink platform.EventSink, hooks platform.StartHooks) error {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return nil
	}
	w.started = true
	w.hooks = hooks
	w.mu.Unlock()
	trace("start: binder")
	b := newBinder(w, sink)
	b.setResizeHook(hooks.ClientSizeChanged)
	b.SetRender(hooks.Render)
	trace("start: presenter")
	// 共享段延迟到窗口可见后的首帧创建（XWayland 对 Map 前创建的 SHM
	// 段偶发 attach 失败 → 内容空白；Xvfb 从无此问题）。
	p := newPresenter(w)
	p.SetResizePresent(hooks.Stretch, hooks.Background)
	b.SetPresenter(p)
	w.presenter = p
	w.binder.Store(b)
	// 关窗协议 + 映射（Expose 后壳才提交像素）。
	trace("start: wm protocols")
	w.installWMProtocols()
	w.installSyncCounter()
	w.applyWindowProps()
	trace("start: map")
	if err := w.conn().MapWindow(w.wid); err != nil {
		return err
	}
	if w.spec.Minimized {
		w.SetWindowState(platform.WindowStateMinimized)
	}
	return nil
}

// trace 输出壳内调试信息（WG_X11_TRACE 开启）。
func trace(format string, args ...any) {
	if traceX11 {
		fmt.Fprintf(os.Stderr, "x11 shell: "+format+"\n", args...)
	}
}

// setTitleAtoms 设置 _NET_WM_NAME/ WM_NAME（UTF8）。
func (w *Window) setTitleAtoms() {
	c := w.conn()
	if aNetWmName, err := c.InternAtom("_NET_WM_NAME", false); err == nil {
		if utf8s, err := c.InternAtom("UTF8_STRING", false); err == nil {
			c.ChangeProperty(w.wid, aNetWmName, utf8s, 8, []byte(w.spec.Title))
		}
	}
	if aWmName, err := c.InternAtom("WM_NAME", false); err == nil {
		c.ChangeProperty(w.wid, aWmName, 39 /*XA_STRING*/, 8, []byte(w.spec.Title))
	}
}

// installWMProtocols 注册 WM_DELETE_WINDOW（客户端消息关窗）。
func (w *Window) installWMProtocols() {
	c := w.conn()
	proto, err1 := c.InternAtom("WM_PROTOCOLS", false)
	del, err2 := c.InternAtom("WM_DELETE_WINDOW", false)
	if err1 != nil || err2 != nil {
		return
	}
	w.mu.Lock()
	w.wmProtocolsAtom = proto
	w.mu.Unlock()
	buf := make([]byte, 4)
	buf[0] = byte(del)
	buf[1] = byte(del >> 8)
	buf[2] = byte(del >> 16)
	buf[3] = byte(del >> 24)
	c.ChangeProperty(w.wid, proto, 4 /*XA_ATOM*/, 32, buf)
}

// installSyncCounter 注册 EWMH _NET_WM_SYNC_REQUEST 同步计数器。
func (w *Window) installSyncCounter() {
	c := w.conn()
	if err := c.InitSync(); err != nil {
		trace("sync counter 不可用: %v", err)
		return
	}
	counter := c.NewXID()
	if err := c.SyncCreateCounter(counter, 0); err != nil {
		trace("sync counter 创建失败: %v", err)
		return
	}
	atom, err := c.InternAtom("_NET_WM_SYNC_REQUEST_COUNTER", false)
	if err != nil || atom == 0 {
		_ = c.SyncDestroyCounter(counter)
		return
	}
	var data [4]byte
	data[0] = byte(counter)
	data[1] = byte(counter >> 8)
	data[2] = byte(counter >> 16)
	data[3] = byte(counter >> 24)
	if err := c.ChangeProperty(w.wid, atom, 6 /*XA_CARDINAL*/, 32, data[:]); err != nil {
		_ = c.SyncDestroyCounter(counter)
		return
	}
	syncAtom, _ := c.InternAtom("_NET_WM_SYNC_REQUEST", false)
	w.mu.Lock()
	w.syncCounter, w.syncAtom = counter, syncAtom
	w.mu.Unlock()
	trace("sync counter=%d atom=%d", counter, syncAtom)
}

// hasSyncRequest 报告窗口是否注册了可用的 _NET_WM_SYNC_REQUEST 计数器。
func (w *Window) hasSyncRequest() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.syncCounter != 0 && w.syncAtom != 0
}

// ackSyncPresented 在新尺寸整帧完整上屏后确认 WM 的 sync 请求。
func (w *Window) ackSyncPresented(fw, fh int) {
	cs := w.ClientSize()
	if int(cs.W) != fw || int(cs.H) != fh {
		return
	}
	w.mu.Lock()
	counter, atom := w.syncCounter, w.syncAtom
	target, have := w.syncPending, w.syncHave
	w.syncPending, w.syncHave = 0, false
	w.mu.Unlock()
	if counter == 0 || atom == 0 || !have {
		return
	}
	if err := w.conn().SyncSetCounter(counter, target); err != nil {
		trace("sync set counter 失败: %v", err)
		return
	}
	trace("sync ack %d (size %dx%d)", target, fw, fh)
	if syncTrace {
		fmt.Fprintf(os.Stderr, "x11 sync: ack %d %dx%d\n", target, fw, fh)
	}
}

// Show 实现 platform.Window（Start 已 Map；此处把窗口抬到最前）。
func (w *Window) Show() {
	_ = w.conn().MapWindow(w.wid)
	_ = w.conn().RaiseWindow(w.wid)
}

// Close 实现 platform.Window。
func (w *Window) Close() {
	if b := w.binder.Load(); b != nil {
		b.disableTextInput()
	}
	w.mu.Lock()
	counter := w.syncCounter
	w.syncCounter = 0
	w.mu.Unlock()
	isMain := false
	w.app.mu.Lock()
	if w.app.windows != nil {
		delete(w.app.windows, w.wid)
	}
	if w.app.main == w {
		w.app.main = nil
		isMain = true
	}
	w.app.mu.Unlock()
	_ = w.conn().DestroyWindow(w.wid)
	if counter != 0 {
		_ = w.conn().SyncDestroyCounter(counter)
	}
	if isMain {
		w.app.Quit()
	}
}

// Focus 实现 platform.Window（EWMH 激活请求，焦点窃取防护下的标准路径）。
func (w *Window) Focus() { w.requestActivate() }

// SetTitle 实现 platform.Window。
func (w *Window) SetTitle(title string) {
	w.spec.Title = title
	w.setTitleAtoms()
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

// x11Services 在 linux 平台服务之上接入 X11 剪贴板（同一个 Conn）。
type x11Services struct {
	linux.Services
	w *Window
}

// Clipboard 实现 Services 覆盖：返回绑定本壳 Conn 的 X selections 实现。
func (s x11Services) Clipboard() input.Clipboard {
	if s.w.app == nil || s.w.app.conn == nil {
		return nil
	}
	return s.w.app.clipboardImpl()
}

func (w *Window) Services() platform.Services { return x11Services{linux.Services{}, w} }

// WindowPixelStats 实现 platform.PixelProbe：GetImage 回读本窗客户区。
//
// Conn 属 UI 线程：跨线程调用经 InvokeSync 搬到事件循环执行
// （事件循环的唤醒路径会 drainInvoke）。
func (w *Window) WindowPixelStats(step int) (nonWhite, sampled, cw, ch int, ok bool) {
	if step < 1 {
		step = 8
	}
	cs := w.ClientSize()
	cw, ch = int(cs.W), int(cs.H)
	if cw <= 0 || ch <= 0 {
		return 0, 0, cw, ch, false
	}
	collect := func() {
		img, err := w.conn().GetImage(w.wid, 0, 0, uint16(cw), uint16(ch))
		if err != nil {
			return
		}
		ok = true
		for y := 0; y < ch; y += step {
			for x := 0; x < cw; x += step {
				o := (y*cw + x) * 4
				sampled++
				if img[o] != 255 || img[o+1] != 255 || img[o+2] != 255 {
					nonWhite++
				}
			}
		}
	}
	if w.OnUIThread() {
		collect()
	} else {
		w.InvokeSync(collect)
	}
	return
}

var _ platform.PixelProbe = (*Window)(nil)

// handleEvent 是窗口事件入口（UI 线程）。
func (w *Window) handleEvent(ev Event) {
	switch ev.Type {
	case EvMapNotify:
		if w.presenter != nil {
			w.presenter.SetViewable(true)
		}
		if b := w.binder.Load(); b != nil {
			b.refreshOrigin()
		}
	case EvUnmapNotify:
		if w.presenter != nil {
			w.presenter.SetViewable(false)
		}
	case EvDestroyNotify:
		w.app.mu.Lock()
		if w.app.windows != nil {
			delete(w.app.windows, w.wid)
		}
		if w.app.main == w {
			w.app.main = nil
		}
		w.app.mu.Unlock()
	case EvExpose:
		if w.presenter != nil {
			w.presenter.onExpose()
		}
	case EvConfigureNotify:
		if b := w.binder.Load(); b != nil {
			// 窗口移动同样改屏幕原点（候选绝对坐标依赖）；尺寸不变也要刷。
			b.refreshOrigin()
		}
		cw, ch := int(ev.Width), int(ev.Height)
		if cw > 0 && ch > 0 {
			old := w.ClientSize()
			w.setClientSize(cw, ch)
			if int(old.W) != cw || int(old.H) != ch {
				// 过渡帧：旧内容 1:1 重放 + 窗口底主题色填边（先于引擎
				// 重排帧，拖动 resize 不闪黑）。
				if w.presenter != nil {
					w.presenter.onConfigure()
				}
				if w.hooks.ClientSizeChanged != nil {
					w.hooks.ClientSizeChanged(cw, ch)
				}
				// 引擎 Relayout 推迟到本帧首（多条 Configure 合并为一次）。
				w.mu.Lock()
				w.resizeDirty = true
				w.resizeW, w.resizeH = cw, ch
				w.mu.Unlock()
				if b := w.binder.Load(); b != nil {
					b.sink.RequestFrame()
				}
			}
		}
	case EvFocusIn:
		// XWayland 在焦点切换时可能清空客户区背景（重定向/合成路径），
		// 重新请求整帧可避免“首显/失焦回来变空白”。
		if b := w.binder.Load(); b != nil {
			b.refreshOrigin()
		}
		if w.presenter != nil {
			w.presenter.needsFull.Store(true)
			if b := w.binder.Load(); b != nil {
				b.sink.RequestFrame()
			}
		}
		if b := w.binder.Load(); b != nil {
			b.handleEvent(ev)
		}
	case EvClientMessage:
		c := w.conn()
		w.mu.Lock()
		syncAtom, protoAtom := w.syncAtom, w.wmProtocolsAtom
		w.mu.Unlock()
		trace("client message type=%d data=%v", ev.MsgType, ev.Data[:5])
		// EWMH _NET_WM_SYNC_REQUEST 的字段布局与 counter 语义在
		// platform/x11/proto（纯解码，表驱动单测覆盖）。
		if syncAtom != 0 && protoAtom != 0 {
			if target, ok := proto.SyncRequestCounter(ev, protoAtom, syncAtom); ok {
				w.mu.Lock()
				w.syncPending, w.syncHave = target, true
				w.mu.Unlock()
				trace("sync request %d", target)
				if syncTrace {
					fmt.Fprintf(os.Stderr, "x11 sync: request %d\n", target)
				}
				return
			}
		}
		del, _ := c.InternAtom("WM_DELETE_WINDOW", false)
		if ev.MsgType == mustAtom(c, "WM_PROTOCOLS") && ev.Data[0] == del {
			if b := w.binder.Load(); b != nil {
				b.disableTextInput()
			}
			if w.hooks.OnClose != nil {
				w.hooks.OnClose()
			}
			// 副窗关闭只销毁本窗；主窗关闭才退出消息循环（Win32 同语义）。
			isMain := false
			w.app.mu.Lock()
			if w.app.windows != nil {
				delete(w.app.windows, w.wid)
			}
			if w.app.main == w {
				w.app.main = nil
				isMain = true
			}
			w.app.mu.Unlock()
			w.mu.Lock()
			counter := w.syncCounter
			w.syncCounter = 0
			w.mu.Unlock()
			_ = c.DestroyWindow(w.wid)
			if counter != 0 {
				_ = c.SyncDestroyCounter(counter)
			}
			if isMain {
				w.app.Quit()
			}
		}
	case EvSelectionRequest:
		if cb := w.app.clipboard; cb != nil {
			cb.serveSelectionRequest(ev)
		}
	case EvSelectionClear:
		if cb := w.app.clipboard; cb != nil {
			cb.onSelectionClear(ev)
		}
	default:
		if b := w.binder.Load(); b != nil {
			b.handleEvent(ev)
		}
	}
}

func mustAtom(c *Conn, name string) uint32 {
	a, err := c.InternAtom(name, false)
	if err != nil {
		return 0
	}
	return a
}

// flushPendingResize 把 ConfigureNotify 期间累积的最新客户区尺寸交给
// 引擎（GTK next_layout 语义：事件只记几何，帧首统一 Relayout）。
func (w *Window) flushPendingResize(b *Binder) {
	w.mu.Lock()
	if !w.resizeDirty {
		w.mu.Unlock()
		return
	}
	cw, ch := w.resizeW, w.resizeH
	w.resizeDirty = false
	w.mu.Unlock()
	b.onResize(cw, ch)
}

// presentIfNeeded 在事件循环里提交缓存帧（pipe 唤醒路径）。
func (w *Window) presentIfNeeded() {
	if b := w.binder.Load(); b != nil {
		b.drainInvoke()
		if b.renderPending.Swap(false) && b.render != nil {
			w.flushPendingResize(b)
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
