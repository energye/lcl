//go:build linux

package wayland

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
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
	mu          sync.Mutex
	conn        *Conn
	reg         *Registry
	comp        *Compositor
	shm         *Shm
	xdg         *XdgWMBase
	seat        *Seat
	tiMgr       *TextInputManager // zwp_text_input_manager_v3（缺失时 nil=旧 D-Bus 通道）
	tiIM        *nativeIM
	decMgr      *XdgDecorationManager // zxdg_decoration_manager_v1（GNOME 缺失→CSD）
	cursorMgr   *CursorShapeManager   // wp_cursor_shape_manager_v1（缺失→Xcursor 回退）
	dataMgr     *DataDeviceManager    // wl_data_device_manager（剪贴板）
	dataDev     *DataDevice
	clip        *Clipboard
	lastSerial  uint32                  // 最近一次输入 serial（set_selection 必需）
	fscaleMgr   *FractionalScaleManager // wp_fractional_scale_manager_v1
	viewporter  *Viewporter             // wp_viewporter
	activation  *ActivationManager      // xdg_activation_v1
	outputs     map[uint32]*Output      // 多输出（scale 跟踪）
	outputByID  map[uint32]*Output      // wl_output 对象 id → Output（surface.enter）
	ptr         *Pointer
	kbd         *Keyboard
	main        *Window
	windows     map[uint32]*Window // surface id → 窗口（Start 后登记）
	pointerWin  *Window
	keyboardWin *Window
	keymapStr   string // wl_keyboard.keymap（seat 级；无窗时缓存，供新窗 binder 使用）
	wakeR       uintptr
	wakeW       uintptr
	quit        bool
	uiTID       uintptr

	// 指针光标状态（UI 线程）。
	ptrSerial      uint32
	cursorKind     cursorKind
	cursorKindSet  bool
	cursorShapeDev *CursorShapeDevice
	cursorSurf     *Surface
	cursorSegs     map[string]*ShmSegment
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
	var decMgr *XdgDecorationManager
	if g, ok := reg.Globals["zxdg_decoration_manager_v1"]; ok {
		decMgr = reg.NewXdgDecorationManager(g)
	}
	var cursorMgr *CursorShapeManager
	if g, ok := reg.Globals["wp_cursor_shape_manager_v1"]; ok {
		cursorMgr = reg.NewCursorShapeManager(g)
	}
	var dataMgr *DataDeviceManager
	if g, ok := reg.Globals["wl_data_device_manager"]; ok {
		dataMgr = reg.NewDataDeviceManager(g)
	}
	var fscaleMgr *FractionalScaleManager
	if g, ok := reg.Globals["wp_fractional_scale_manager_v1"]; ok {
		fscaleMgr = reg.NewFractionalScaleManager(g)
	}
	var viewporter *Viewporter
	if g, ok := reg.Globals["wp_viewporter"]; ok {
		viewporter = reg.NewViewporter(g)
	}
	var activation *ActivationManager
	if g, ok := reg.Globals["xdg_activation_v1"]; ok {
		activation = reg.NewActivationManager(g)
	}
	a.outputs = map[uint32]*Output{}
	a.outputByID = map[uint32]*Output{}
	for _, g := range reg.List {
		if g.Interface == "wl_output" {
			o := reg.NewOutput(g)
			a.outputs[g.Name] = o
			a.outputByID[o.id] = o
		}
	}
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_NONBLOCK|syscall.O_CLOEXEC); err != nil {
		c.Close()
		return err
	}
	a.conn, a.reg, a.comp, a.shm, a.xdg, a.seat = c, reg, comp, shm, xdg, seat
	a.tiMgr = tiMgr
	a.decMgr = decMgr
	a.cursorMgr = cursorMgr
	a.dataMgr = dataMgr
	a.fscaleMgr = fscaleMgr
	a.viewporter = viewporter
	a.activation = activation
	if dataMgr != nil {
		a.dataDev = dataMgr.GetDataDevice(seat)
		a.dataDev.app = a
	}
	a.clip = newClipboard(a)
	a.cursorSegs = map[string]*ShmSegment{}
	a.windows = map[uint32]*Window{}
	a.wakeR, a.wakeW = uintptr(p[0]), uintptr(p[1])
	// 第二趟 roundtrip 收集 wl_output.mode/scale 与 seat capabilities
	// （首窗创建前 DeviceScale 必须已知）。
	if err := c.Roundtrip(); err != nil {
		c.Close()
		return err
	}
	for _, o := range a.outputs {
		o.OnChanged = func(*Output) { a.applyOutputScale() }
	}
	return nil
}

// setupSeatLocked 按 seat 能力创建指针/键盘，事件按 surface 路由到对应窗口。
func (a *App) setupSeatLocked(caps uint32) {
	if caps&SeatCapPointer != 0 && a.ptr == nil {
		p := a.seat.GetPointer()
		a.ptr = p
		p.OnEnter = func(serial, surface uint32, sx, sy float32) {
			a.mu.Lock()
			a.ptrSerial = serial
			a.lastSerial = serial
			kind, set := a.cursorKind, a.cursorKindSet
			a.pointerWin = a.windowForSurfaceLocked(surface)
			w := a.pointerWin
			a.mu.Unlock()
			if set {
				a.applyCursorKind(kind, serial)
			}
			if w != nil {
				w.inputEnter(sx, sy)
			}
		}
		p.OnLeave = func(surface uint32) {
			a.mu.Lock()
			a.ptrSerial = 0
			w := a.pointerWin
			a.pointerWin = nil
			a.mu.Unlock()
			if w != nil {
				w.inputLeave()
			}
		}
		p.OnMotion = func(sx, sy float32) {
			if w := a.pointerWindow(); w != nil {
				w.inputMotion(sx, sy)
			}
		}
		p.OnButton = func(serial, tm, button uint32, pressed bool) {
			if button == btnLeft || button == btnMiddle || button == btnRight {
				a.mu.Lock()
				a.lastSerial = serial
				a.mu.Unlock()
				if w := a.pointerWindow(); w != nil {
					w.inputButton(serial, button, pressed)
				}
			}
		}
		p.OnAxis = func(tm, axis uint32, value float32) {
			if w := a.pointerWindow(); w != nil {
				w.inputAxis(value, axis == 1)
			}
		}
		p.OnAxis120 = func(axis int, value120 int32) {
			if w := a.pointerWindow(); w != nil {
				w.inputAxis120(value120, axis == 1)
			}
		}
	}
	if caps&SeatCapKeyboard != 0 && a.kbd == nil {
		k := a.seat.GetKeyboard()
		a.kbd = k
		k.OnEnter = func(serial, surface uint32) {
			a.mu.Lock()
			a.lastSerial = serial
			a.keyboardWin = a.windowForSurfaceLocked(surface)
			w := a.keyboardWin
			ks := a.keymapStr
			a.mu.Unlock()
			if w != nil {
				if b := w.binder.Load(); b != nil {
					if ks != "" {
						b.setKeymap(ks)
					}
					b.keyboardFocus(true)
				}
			}
		}
		k.OnLeave = func(surface uint32) {
			a.mu.Lock()
			w := a.keyboardWin
			a.keyboardWin = nil
			a.mu.Unlock()
			if w != nil {
				if b := w.binder.Load(); b != nil {
					b.keyboardFocus(false)
				}
			}
		}
		k.OnKeymap = func(format uint32, fd int, size uint32) {
			str, err := ReadKeymapFD(fd, size)
			if err != nil || str == "" {
				if traceWL {
					tracef("seat: keymap 读取失败 err=%v size=%d", err, size)
				}
				return
			}
			a.mu.Lock()
			a.keymapStr = str
			a.mu.Unlock()
			if traceWL {
				tracef("seat: keymap %d bytes", len(str))
			}
			if b := a.keyboardBinder(); b != nil {
				b.setKeymap(str)
			}
		}
		k.OnModifiers = func(serial, depressed, latched, locked, group uint32) {
			if b := a.keyboardBinder(); b != nil {
				b.modifiers(depressed, latched, locked, group)
			}
		}
		k.OnKey = func(serial, tm, key, state uint32) {
			a.mu.Lock()
			a.lastSerial = serial
			a.mu.Unlock()
			if b := a.keyboardBinder(); b != nil {
				b.key(key, state)
			}
		}
	}
}

// windowForSurfaceLocked 按 surface id 查窗口（调用方持有 a.mu）。
func (a *App) windowForSurfaceLocked(surface uint32) *Window {
	for _, w := range a.windows {
		if w.surface != nil && w.surface.id == surface {
			return w
		}
	}
	return nil
}

func (a *App) pointerWindow() *Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pointerWin
}

func (a *App) keyboardBinder() *Binder {
	a.mu.Lock()
	w := a.keyboardWin
	a.mu.Unlock()
	if w == nil {
		return nil
	}
	return w.binder.Load()
}

// mainBinder 返回主窗 binder（旧调用点兜底）。
func (a *App) mainBinder() *Binder {
	a.mu.Lock()
	w := a.main
	a.mu.Unlock()
	if w == nil {
		return nil
	}
	return w.binder.Load()
}

// mainWindow 返回主窗。
func (a *App) mainWindow() *Window {
	a.mu.Lock()
	w := a.main
	a.mu.Unlock()
	return w
}

// keymapSnapshot 返回最近一次 seat keymap（新窗 binder 装配用）。
func (a *App) keymapSnapshot() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.keymapStr
}

// anyWindow 返回任意存活窗口（剪贴板线程转发兜底）。
func (a *App) anyWindow() *Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.main != nil {
		return a.main
	}
	for _, w := range a.windows {
		return w
	}
	return nil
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
func (a *App) Run() (err error) {
	defer func() {
		a.releaseCursor()
		if err != nil {
			fmt.Fprintf(os.Stderr, "wayland: 事件循环退出（合成器连接丢失/协议错误）: %v\n", err)
		}
	}()
	if err = a.ensure(); err != nil {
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
					if de := a.conn.DisplayError(); de != nil {
						return de
					}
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
			wins := make([]*Window, 0, len(a.windows))
			for _, w := range a.windows {
				wins = append(wins, w)
			}
			a.mu.Unlock()
			for _, w := range wins {
				w.presentIfNeeded()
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

	// 客户端自绘装饰（GNOME 无服务端装饰；sway 走 server_side 时 csdH=0）。
	csdH        int
	deco        *XdgToplevelDecoration
	frac        *FractionalScale
	viewport    *Viewport
	output      *Output // surface.enter 所在输出（多屏缩放）
	surfaceW    int
	surfaceH    int
	ptrX, ptrY  float32
	ptrInClient bool
	// clientCursor 是引擎最近一次语义光标（离开 CSD 边缘后恢复用）；
	// edgeHover 表示当前指针在缩放边缘上（引擎光标不得覆盖方向光标）。
	clientCursor cursorKind
	edgeHover    bool
	moveArmed    bool
	moveSerial   uint32
	moveStartX   float32
	moveStartY   float32
	lastClick    time.Time
	lastClickX   float32
	lastClickY   float32

	// CSD 状态机（活动/按钮悬停/按下/tiled/fullscreen）。
	active      bool
	hoverBtn    csdButtonKind
	pressBtn    csdButtonKind
	pressSerial uint32
	tiled       bool
	fullscreen  bool
	candPressed bool

	configured bool
	closed     bool
	// objDestroyed 保证协议子对象（toplevel/xdg_surface/frac/viewport/
	// decoration/surface）只销毁一次（应用关闭/合成器 closed 两路径）。
	objDestroyed bool

	// configure 合并（GTK next_layout 语义）：事件只更新几何账本，引擎
	// Relayout 在本帧首统一应用；拖动中多条 configure 只落最新尺寸。
	resizeDirty bool
	resizeW     int
	resizeH     int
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

// Scale 实现 platform.Window（DeviceScale：整数 wl_output 或 fractional）。
func (w *Window) Scale() float32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.scale <= 0 {
		return 1
	}
	return w.scale
}

// updateScale 应用 DeviceScale 变化：重建物理段、刷新引擎 DPI 与整帧。
func (w *Window) updateScale(s float32) {
	if s <= 0 {
		return
	}
	w.mu.Lock()
	if w.scale == s {
		w.mu.Unlock()
		return
	}
	w.scale = s
	cw, ch, csd := w.surfaceW, w.surfaceH, w.csdH
	w.mu.Unlock()
	tracef("scale: %.3f (surface=%dx%d)", s, cw, ch)
	if b := w.binder.Load(); b != nil {
		b.updateScale(s)
	}
	if w.presenter != nil && cw > 0 && ch > 0 {
		_ = w.presenter.ensureSegment(int(float32(cw)*s+0.5), int(float32(ch)*s+0.5))
		w.presenter.OnConfigure(s, cw, ch, csd)
		w.presenter.needsFull.Store(true)
	}
	if cw > 0 && ch > 0 {
		ew := int(float32(cw)*s + 0.5)
		eh := int(float32(ch-csd)*s + 0.5)
		w.setClientSize(ew, eh)
		if w.hooks.ClientSizeChanged != nil {
			w.hooks.ClientSizeChanged(ew, eh)
		}
		if b := w.binder.Load(); b != nil {
			b.onResize(ew, eh)
			b.sink.RequestFrame()
		}
	}
}

// outputScale 返回当前最大输出整数缩放（无输出时 1）。
func (a *App) outputScale() float32 {
	a.mu.Lock()
	defer a.mu.Unlock()
	max := 1
	for _, o := range a.outputs {
		if o.Scale > max {
			max = o.Scale
		}
	}
	return float32(max)
}

// applyOutputScale 在 wl_output.scale 变化时更新无 fractional 的窗口
// （每窗按所在输出；尚未 enter 输出的窗口按最大 scale 兜底）。
func (a *App) applyOutputScale() {
	a.mu.Lock()
	type item struct {
		w *Window
		s float32
	}
	items := make([]item, 0, len(a.windows))
	maxS := a.maxOutputScaleLocked()
	for _, w := range a.windows {
		if w.frac != nil {
			continue
		}
		w.mu.Lock()
		o := w.output
		w.mu.Unlock()
		s := maxS
		if o != nil && o.Scale > 0 {
			s = float32(o.Scale)
		}
		items = append(items, item{w, s})
	}
	a.mu.Unlock()
	for _, it := range items {
		it.w.updateScale(it.s)
	}
}

func (a *App) maxOutputScaleLocked() float32 {
	max := 1
	for _, o := range a.outputs {
		if o.Scale > max {
			max = o.Scale
		}
	}
	return float32(max)
}

// Interactive 实现 platform.Window。
func (w *Window) Interactive() bool { return true }

// nativeTextInput 返回进程级 text-input-v3 Method（协议可用且会话未显式
// 选择输入法模块时；否则 nil 表示沿用 linux.Services.TextInput() 的选择）。
//
// 成熟框架语义：GTK_IM_MODULE/QT_IM_MODULE/XMODIFIERS 是应用的输入法
// 模块选择（GNOME 会话设为 ibus；fcitx 用户设 fcitx）。显式模块优先于
// 合成器协议——GNOME 42 的 mutter text-input-v3 与 shell IBus 的桥接
// 在 daemon 重启/输入源切换后不可靠，直接 D-Bus 后端才是该会话的
// 成熟路径；sway 等未设置显式模块时仍走 text-input-v3。
// 显式 WG_IME=fcitx|ibus|none 或 WG_IME_LEGACY=1 一律 D-Bus。
func (a *App) nativeTextInput() *nativeIM {
	if os.Getenv("WG_IME_LEGACY") != "" || os.Getenv("WG_IME") != "" {
		return nil
	}
	if explicitIMModule() {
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

// explicitIMModule 判断会话是否显式指定了 D-Bus 输入法模块。
// 只对 GNOME 生效：sway 等会话可能从父会话继承 GTK_IM_MODULE，仍应
// 优先合成器 text-input-v3（R5 场景）。
func explicitIMModule() bool {
	desk := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	if !strings.Contains(desk, "gnome") {
		return false
	}
	for _, k := range []string{"GTK_IM_MODULE", "QT_IM_MODULE"} {
		switch strings.ToLower(os.Getenv(k)) {
		case "ibus", "fcitx", "fcitx5":
			return true
		}
	}
	x := strings.ToLower(os.Getenv("XMODIFIERS"))
	return strings.Contains(x, "@im=ibus") || strings.Contains(x, "@im=fcitx")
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

// Clipboard 实现 Services 覆盖：wl_data_device 文本剪贴板。
func (s waylandServices) Clipboard() input.Clipboard {
	if s.w == nil || s.w.app == nil {
		return nil
	}
	return s.w.app.clip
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
	surf.OnOutputEnter = func(id uint32) {
		w.app.mu.Lock()
		o := w.app.outputByID[id]
		w.app.mu.Unlock()
		if o == nil {
			return
		}
		w.mu.Lock()
		w.output = o
		w.mu.Unlock()
		if w.frac == nil {
			w.updateScale(float32(o.Scale))
		}
	}
	xs := w.app.xdg.GetXdgSurface(surf)
	top := xs.GetToplevel()
	top.SetTitle(w.spec.Title)
	top.SetAppID(appID())
	// 尺寸约束（仅当调用方声明；0 表示不约束，避免误把窗口判成不可缩放）。
	if w.spec.MinWidth > 0 || w.spec.MinHeight > 0 {
		top.SetMinSize(w.spec.MinWidth, w.spec.MinHeight)
	}
	if w.spec.MaxWidth > 0 || w.spec.MaxHeight > 0 {
		top.SetMaxSize(w.spec.MaxWidth, w.spec.MaxHeight)
	}
	// 装饰协商：合成器支持 zxdg_decoration（sway/wlroots）→ server_side；
	// GNOME/mutter 不支持 → 客户端自绘标题栏（csdH=30）。
	csdH := csdTitleH
	var deco *XdgToplevelDecoration
	if w.app.decMgr != nil {
		deco = w.app.decMgr.GetToplevelDecoration(top)
		deco.win = w
		deco.SetMode(2) // server_side
		csdH = 0
	}
	w.mu.Lock()
	w.csdH, w.deco = csdH, deco
	w.scale = w.app.outputScale()
	w.mu.Unlock()
	// 初始尺寸=首帧缓冲尺寸（xdg-shell 无“设定初始尺寸”请求）。
	maximizeSent := false
	top.OnClose = func() {
		if b := w.binder.Load(); b != nil {
			b.disableTextInput()
		}
		w.destroyProtocolObjects()
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		if w.hooks.OnClose != nil {
			w.hooks.OnClose()
		}
		isMain := false
		w.app.mu.Lock()
		if w.app.windows != nil {
			delete(w.app.windows, w.surface.id)
		}
		if w.app.main == w {
			w.app.main = nil
			isMain = true
		}
		w.app.mu.Unlock()
		if isMain {
			w.app.Quit()
		}
	}
	top.OnConfigure = func(cw, ch int) {
		if !maximizeSent && w.spec.Maximized {
			maximizeSent = true
			top.SetMaximized()
		}
		if cw > 0 && ch > 0 {
			w.applyConfigure(cw, ch)
		}
	}
	xs.OnConfigure = func(serial uint32) {
		xs.AckConfigure(serial)
		w.applyConfigureSize(&w.spec)
	}
	w.surface, w.xs, w.toplevel = surf, xs, top
	w.app.mu.Lock()
	w.app.windows[surf.id] = w
	w.app.mu.Unlock()
	// 分数缩放对象（GNOME 43+/KWin/sway 支持）：preferred_scale 事件为准；
	// 无该扩展时按 wl_output.scale 整数倍。
	if w.app.fscaleMgr != nil {
		fs := w.app.fscaleMgr.GetFractionalScale(surf)
		fs.OnPreferred = func(scale120 int) {
			if scale120 > 0 {
				w.updateScale(float32(scale120) / 120.0)
			}
		}
		w.mu.Lock()
		w.frac = fs
		w.mu.Unlock()
	}
	if w.app.viewporter != nil {
		vp := w.app.viewporter.GetViewport(surf)
		w.mu.Lock()
		w.viewport = vp
		w.mu.Unlock()
	}
	b.attachTextInput()
	if ks := w.app.keymapSnapshot(); ks != "" {
		b.setKeymap(ks)
	}

	p := newPresenter(w)
	p.SetChrome(w.csdH, w.chromeTitle())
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
	if w.spec.Fullscreen && w.toplevel != nil {
		w.toplevel.SetFullscreen(0)
	}
	if w.spec.Minimized && w.toplevel != nil {
		w.toplevel.SetMinimized()
	}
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
// cw/ch 是 surface 逻辑尺寸（DIP）；客户区物理像素 = 逻辑 × DeviceScale。
func (w *Window) applyConfigure(cw, ch int) {
	w.mu.Lock()
	csd := w.csdH
	s := w.scale
	if s <= 0 {
		s = 1
	}
	w.surfaceW, w.surfaceH = cw, ch
	if w.toplevel != nil {
		w.active = w.toplevel.Activated || w.active
		w.tiled = w.toplevel.Tiled
		w.fullscreen = w.toplevel.Fullscreen
	}
	w.mu.Unlock()
	w.syncChromeState()
	ewDIP, ehDIP := cw, ch-csd
	if ewDIP < 1 {
		ewDIP = 1
	}
	if ehDIP < 1 {
		ehDIP = 1
	}
	ew := int(float32(ewDIP)*s + 0.5)
	eh := int(float32(ehDIP)*s + 0.5)
	old := w.ClientSize()
	changed := int(old.W) != ew || int(old.H) != eh
	w.setClientSize(ew, eh)
	// CSD 窗口几何=整个 surface（含自绘标题栏）；mutter 的边缘 resize
	// 以 window geometry 为命中依据。
	if w.xs != nil {
		w.xs.SetWindowGeometry(0, 0, int32(cw), int32(ch))
	}
	tracef("configure: surface=%dx%d client=%dx%d csd=%d scale=%.2f changed=%v", cw, ch, ew, eh, csd, s, changed)
	if w.presenter != nil {
		if err := w.presenter.ensureSegment(int(float32(cw)*s+0.5), int(float32(ch)*s+0.5)); err != nil {
			tracef("configure: ensureSegment %dx%d 失败: %v", cw, ch, err)
			return
		}
		w.presenter.OnConfigure(s, cw, ch, csd)
		w.presenter.needsFull.Store(true)
	} else {
		tracef("configure: presenter 尚未装配，段延后")
	}
	if changed {
		// 客户区账本同步（fireResize 以 host.ClientSize 为准），但引擎
		// Relayout 推迟到本帧首：拖动中多条 configure 合并为一次。
		if w.hooks.ClientSizeChanged != nil {
			w.hooks.ClientSizeChanged(ew, eh)
		}
		w.mu.Lock()
		w.resizeDirty = true
		w.resizeW, w.resizeH = ew, eh
		w.mu.Unlock()
		if b := w.binder.Load(); b != nil {
			b.sink.RequestFrame()
		}
	}
	if w.presenter != nil && w.toplevel != nil {
		w.presenter.SetMaximizedState(w.toplevel.Maximized)
	}
}

// Show 实现 platform.Window（Wayland 首提交即映射，无需额外动作）。
func (w *Window) Show() {}

// destroyProtocolObjects 按 wayland 协议顺序销毁本窗子对象：
// decoration → toplevel → xdg_surface → fractional/viewport → surface。
// 幂等（应用 Close 与合成器 closed 两路径）。
func (w *Window) destroyProtocolObjects() {
	w.mu.Lock()
	if w.objDestroyed {
		w.mu.Unlock()
		return
	}
	w.objDestroyed = true
	deco, top, xs, frac, vp, surf := w.deco, w.toplevel, w.xs, w.frac, w.viewport, w.surface
	w.mu.Unlock()
	if deco != nil {
		deco.Destroy()
	}
	if top != nil {
		top.Destroy()
	}
	if xs != nil {
		xs.Destroy()
	}
	if frac != nil {
		frac.Destroy()
	}
	if vp != nil {
		vp.Destroy()
	}
	if surf != nil {
		surf.Destroy()
	}
}

// Close 实现 platform.Window。
func (w *Window) Close() {
	if b := w.binder.Load(); b != nil {
		b.disableTextInput()
	}
	w.mu.Lock()
	closed := w.closed
	w.closed = true
	surf := w.surface
	w.mu.Unlock()
	if !closed {
		w.destroyProtocolObjects()
	}
	isMain := false
	w.app.mu.Lock()
	if w.app.windows != nil && surf != nil {
		delete(w.app.windows, surf.id)
	}
	if w.app.main == w {
		w.app.main = nil
		isMain = true
	}
	w.app.mu.Unlock()
	if isMain {
		w.app.Quit()
	}
}

// Focus 实现 platform.Window：xdg_activation 请求合成器激活。
func (w *Window) Focus() {
	if w.app.activation == nil {
		return
	}
	w.app.mu.Lock()
	serial := w.app.lastSerial
	w.app.mu.Unlock()
	w.app.activation.Activate(w, serial)
}

// applyDecorationMode 回读 zxdg_decoration.configure：
// 合成器声明 client_side 时启用 CSD；server_side 时去掉标题条。
func (w *Window) applyDecorationMode(mode uint32) {
	w.mu.Lock()
	old := w.csdH
	wanted := 0
	if mode == 1 {
		wanted = csdTitleH
	}
	if old == wanted || w.surfaceW <= 0 {
		w.mu.Unlock()
		return
	}
	w.csdH = wanted
	cw, ch := w.surfaceW, w.surfaceH
	w.mu.Unlock()
	if w.presenter != nil {
		w.presenter.SetChrome(wanted, w.chromeTitle())
		w.presenter.needsFull.Store(true)
	}
	// 标题条占位改变客户区：按 surface 尺寸重新落地。
	w.applyConfigure(cw, ch)
	if b := w.binder.Load(); b != nil {
		b.sink.RequestFrame()
	}
}

// SetWindowState 实现 platform.WindowStateController。
func (w *Window) SetWindowState(st platform.WindowState) {
	if !w.OnUIThread() {
		w.InvokeSync(func() { w.SetWindowState(st) })
		return
	}
	top := w.toplevel
	if top == nil {
		return
	}
	switch st {
	case platform.WindowStateMaximized:
		top.UnsetFullscreen()
		top.SetMaximized()
	case platform.WindowStateMinimized:
		top.SetMinimized()
	case platform.WindowStateFullscreen:
		top.UnsetMaximized()
		top.SetFullscreen(0)
	default:
		top.UnsetMaximized()
		top.UnsetFullscreen()
	}
}

// SetAlwaysOnTop 实现 platform.TopmostController。
//
// Wayland 无 always-on-top 协议（GTK gtk_window_set_keep_above 同为
// no-op）；窗口层级归合成器策略，应用不得绕过。
func (w *Window) SetAlwaysOnTop(on bool) {}

// SetTitle 实现 platform.Window。
func (w *Window) SetTitle(title string) {
	w.spec.Title = title
	if w.toplevel != nil {
		w.toplevel.SetTitle(title)
	}
	if w.presenter != nil {
		w.presenter.SetTitle(w.chromeTitle())
	}
}

// chromeTitle 返回标题栏显示文字（无标题时回落 app_id）。
func (w *Window) chromeTitle() string {
	if w.spec.Title != "" {
		return w.spec.Title
	}
	return appID()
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

// flushPendingResize 把 configure 期间累积的最新客户区尺寸交给引擎
// （GTK next_layout 语义：事件只记几何，帧首统一 Relayout）。
func (w *Window) flushPendingResize(b *Binder) {
	w.mu.Lock()
	if !w.resizeDirty {
		w.mu.Unlock()
		return
	}
	ew, eh := w.resizeW, w.resizeH
	w.resizeDirty = false
	w.mu.Unlock()
	b.onResize(ew, eh)
}

// presentIfNeeded 事件循环 pipe 唤醒路径。
func (w *Window) presentIfNeeded() {
	if b := w.binder.Load(); b != nil {
		b.drainInvoke()
		pending := b.renderPending.Swap(false)
		if pending && b.render != nil {
			if p := w.presenter; p != nil && !p.FrameReady() {
				// 合成器帧回调未到：保留渲染请求，回调到达后再派发
				//（Qt Wayland waitForFrameSync 同语义）。
				b.renderPending.Store(true)
			} else {
				w.flushPendingResize(b)
				b.render()
			}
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
