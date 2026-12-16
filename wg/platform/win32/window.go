//go:build windows

package win32

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
)

// ── 原生 Win32 窗口壳 ───────────────────────────────────────────────
//
// 与 platform/lcl 的 LCL 壳平级：同一套 platform.Window 契约、同一套
// engine（Container/Router/Normalizer/Presenter 模型），直调 user32。
// LCL 专属的 form/canvas 绑定在这里不存在——绘制走 BeginPaint 的 HDC。

// 额外消息常量（Router 常量未导出的部分）。
const (
	wmClose      = 0x0010
	wmDestroy    = 0x0002
	wmSetCursor  = 0x0020
	wmEraseBkgnd = 0x0014
)

// windowRegistry 把 HWND 关联到 Go 窗口对象（syscall 回调没有闭包上下文）。
//
// 用全局 map 而不是 GWLP_USERDATA 存 Go 指针：回调期间对象生命周期由
// 注册表保证（窗口销毁时 Delete），避免把 Go 指针暴露给 Win32 存储。
var windowRegistry sync.Map

// wndProc 是窗口类回调（syscall.NewCallback 注册，仅一份）。
func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if v, ok := windowRegistry.Load(hwnd); ok {
		if w, ok := v.(*Window); ok {
			return w.dispatch(msg, wParam, lParam)
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// Window 是原生 Win32 窗口（platform.Window 实现）。
type Window struct {
	hwnd     uintptr
	app      *App
	services platform.Services
	spec     platform.Spec

	mu     sync.Mutex
	client geom.Size
	scale  float32
	shown  bool

	hooks     platform.StartHooks
	started   bool
	binder    atomic.Pointer[Binder]
	presenter *Presenter
}

// dispatch 是消息总入口：IME 预处理 → Router → 捕获/光标 → DefWindowProc
// → IME 默认处理后置（顺序与 platform/lcl 的 Binder.WndProc 完全一致）。
func (w *Window) dispatch(msg uint32, wParam, lParam uintptr) uintptr {
	def := func() uintptr {
		r, _, _ := procDefWindowProcW.Call(w.hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case wmClose:
		if w.hooks.OnClose != nil {
			w.hooks.OnClose()
		}
		procDestroyWindow.Call(w.hwnd)
		return 0
	case wmDestroy:
		windowRegistry.Delete(w.hwnd)
		if w.app != nil && w.app.isMain(w) {
			procPostQuitMessage.Call(0)
		}
		return 0
	}
	b := w.binder.Load()
	if b == nil {
		return def()
	}
	switch msg {
	case wmEraseBkgnd:
		// C3：吃掉 ERASEBKGND（不让系统先刷背景再整块覆盖）。
		return 1
	case wmSetCursor:
		if uint32(lParam&0xFFFF) == htClient {
			b.applyCursor()
			return 1
		}
		return def()
	case 0x000F: // WM_PAINT
		b.handlePaint()
		return 0
	}
	return b.handle(msg, wParam, lParam, def)
}

// handlePaint 处理 WM_PAINT：先按 Router 语义请求一帧并吞掉消息，
// 再在 BeginPaint 的 HDC 上提交最近缓存帧（原生 rcPaint 语义）。
func (b *Binder) handlePaint() {
	b.router.Handle(hostMessage(0x000F))
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(b.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc != 0 {
		if b.presenter != nil {
			b.presenter.PaintTo(hdc, rectOf(ps.rcPaint))
		}
		procEndPaint.Call(b.hwnd, uintptr(unsafe.Pointer(&ps)))
	}
}

// rectOf 把 Win32 RECT 转 geom.Rect。
func rectOf(r winRect) geom.Rect {
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return geom.Rect{}
	}
	return geom.RectXYWH(float32(r.Left), float32(r.Top), float32(r.Right-r.Left), float32(r.Bottom-r.Top))
}

// ClientSize 实现 platform.Window。
func (w *Window) ClientSize() geom.Size {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client
}

func (w *Window) clientSize() geom.Size { return w.ClientSize() }

// setClientSize 更新客户区账本（WM_SIZE 在消息线程调用）。
func (w *Window) setClientSize(cw, ch int) {
	if cw < 0 {
		cw = 0
	}
	if ch < 0 {
		ch = 0
	}
	w.mu.Lock()
	w.client = geom.Sz(float32(cw), float32(ch))
	w.mu.Unlock()
}

// Scale 实现 platform.Window（96 DPI = 1）。
func (w *Window) Scale() float32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.scale <= 0 {
		return 1
	}
	return w.scale
}

// setScale 更新缩放账本（DPI 变化在消息线程调用）。
func (w *Window) setScale(scale float32) {
	if !(scale > 0) {
		return
	}
	w.mu.Lock()
	w.scale = scale
	w.mu.Unlock()
}

// Interactive 实现 platform.Window。
func (w *Window) Interactive() bool { return true }

// Start 实现 platform.Window：装配 Binder（Router/Normalizer/Invoke 队列）、
// IME 会话（同一 platform/windows 服务）与 DIB 呈现器。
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
	if m := w.services.TextInput(); m != nil {
		if err := b.EnableTextInput(m); err != nil {
			fmt.Fprintf(os.Stderr, "wg: 文本输入服务启动失败: %v\n", err)
		}
	}
	b.SetRender(hooks.Render)

	p := newPresenter(w.hwnd, w.clientSize)
	p.SetRepaint(w.Repaint)
	p.SetResizePresent(hooks.Stretch, hooks.Background)
	p.SetPost(w.postPresent)
	b.SetPresenter(p)
	w.presenter = p
	w.binder.Store(b)

	// 客户区重同步：窗口可能在 Start 之前就已最大化/被系统改尺寸（Show 先于
	// Start 时 WM_SIZE 没有 binder 可通知），引擎账本以 Start 时刻的真实
	// 客户区为准（与 LCL 壳 form 初始化同口径）。
	var cr winRect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&cr)))
	cw, ch := int(cr.Right-cr.Left), int(cr.Bottom-cr.Top)
	w.mu.Lock()
	cur := w.client
	w.mu.Unlock()
	if cw > 0 && ch > 0 && (int(cur.W) != cw || int(cur.H) != ch) {
		w.setClientSize(cw, ch)
		if hooks.ClientSizeChanged != nil {
			hooks.ClientSizeChanged(cw, ch)
		}
		if rs, ok := sink.(platform.ResizeSink); ok {
			rs.ResizeRequest(cw, ch)
		}
	}
	return nil
}

// Show 实现 platform.Window（最大化按 Spec.Maximized）。
func (w *Window) Show() {
	sw := swShow
	w.mu.Lock()
	if w.spec.Maximized {
		sw = swShowMaximized
	}
	w.shown = true
	w.mu.Unlock()
	procShowWindow.Call(w.hwnd, uintptr(sw))
	procUpdateWindow.Call(w.hwnd)
}

// Close 实现 platform.Window（程序主动关闭；用户关闭走 WM_CLOSE→OnClose）。
func (w *Window) Close() {
	procDestroyWindow.Call(w.hwnd)
}

// Focus 实现 platform.Window。
func (w *Window) Focus() {
	procSetForegroundWin.Call(w.hwnd)
	procSetFocus.Call(w.hwnd)
}

// SetTitle 实现 platform.Window。
func (w *Window) SetTitle(title string) {
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	procSetWindowTextW.Call(w.hwnd, uintptr(unsafe.Pointer(ptr)))
}

// OnUIThread 实现 platform.Window。
func (w *Window) OnUIThread() bool {
	if b := w.binder.Load(); b != nil {
		return b.OnUIThread()
	}
	return true
}

// InvokeSync 实现 platform.Window。
func (w *Window) InvokeSync(fn func()) {
	if b := w.binder.Load(); b != nil {
		b.InvokeSync(fn)
		return
	}
	if fn != nil {
		fn()
	}
}

// Post 实现 platform.Window。
func (w *Window) Post(fn func()) {
	if b := w.binder.Load(); b != nil {
		b.InvokeAsync(fn)
		return
	}
	if fn != nil {
		fn()
	}
}

// PostRender 实现 platform.Window。
func (w *Window) PostRender() bool {
	if b := w.binder.Load(); b != nil {
		return b.postRender()
	}
	return false
}

// SetCursor 实现 platform.Window。
func (w *Window) SetCursor(c platform.Cursor) {
	if b := w.binder.Load(); b != nil {
		b.SetCursor(c)
	}
}

// PointerPos 实现 platform.Window。
func (w *Window) PointerPos() (geom.Point, bool) {
	if b := w.binder.Load(); b != nil {
		return b.PointerPos()
	}
	return geom.Point{}, false
}

// SetInputScale 实现 platform.Window。
func (w *Window) SetInputScale(scale float32) {
	if b := w.binder.Load(); b != nil {
		b.setInputScale(scale)
	}
}

// Capture 实现 platform.Window（OS 级指针捕获）。
func (w *Window) Capture(on bool) {
	if b := w.binder.Load(); b != nil {
		b.setCapture(on)
		return
	}
	if on {
		procSetCapture.Call(w.hwnd)
	} else {
		procReleaseCapture.Call()
	}
}

// Invalidate 实现 platform.Window（系统无效区语义，像素坐标）。
func (w *Window) Invalidate(r geom.Rect) {
	if w.hwnd == 0 || r.IsEmpty() {
		return
	}
	wr := winRect{Left: int32(r.Min.X), Top: int32(r.Min.Y), Right: int32(r.Max.X), Bottom: int32(r.Max.Y)}
	procInvalidateRect.Call(w.hwnd, uintptr(unsafe.Pointer(&wr)), 0)
}

// Repaint 请求窗口重绘并同步提交（Invalidate + Update → 立即 WM_PAINT）。
func (w *Window) Repaint() {
	procInvalidateRect.Call(w.hwnd, 0, 0)
	procUpdateWindow.Call(w.hwnd)
}

// postPresent 请求主线程尽快呈现（闭环槽在 Presenter 内部）。
func (w *Window) postPresent() {
	postMessage(w.hwnd, wmRequestPresent)
}

// Presenter 实现 platform.Window。
func (w *Window) Presenter() platform.Presenter {
	if w.presenter == nil {
		return nil
	}
	return w.presenter
}

// App 实现 platform.Window。
func (w *Window) App() platform.App { return w.app }

// Services 实现 platform.Window。
func (w *Window) Services() platform.Services { return w.services }

// WindowPixelStats 实现 platform.PixelProbe：采样真实窗口客户区像素。
func (w *Window) WindowPixelStats(step int) (nonWhite, sampled, cw, ch int, ok bool) {
	return windowPixelStats(w.hwnd, step)
}

// 编译期接口断言。
var (
	_ platform.Window     = (*Window)(nil)
	_ platform.PixelProbe = (*Window)(nil)
	_ platform.Presenter  = (*Presenter)(nil)
)
