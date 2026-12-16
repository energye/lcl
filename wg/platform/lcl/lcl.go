package lclhost

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/energye/lcl/lcl"
	"github.com/energye/lcl/types"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
)

// ErrNoForm 表示壳没有绑定窗体，无法接管消息（非 Windows stub 同语义）。
var ErrNoForm = errors.New("wg/platform/lcl: 窗体未绑定，无法接管消息")

// App 是 LCL 运行时的进程级应用（消息循环持有者）。
//
// 多窗口 = 一个 App 下多个 Window：主窗 Container.Run 进入唯一消息循环
// （lcl.Application.Run），副窗先 Start 再 MountWidget。LCL 的窗体由应用
// 自己创建（lcl.Application.NewForm + lclhost.Wrap）——NewWindow 留给
// 原生壳（P1 起），这里返回 ErrUnsupported。
type App struct{}

// NewApp 返回 LCL 应用句柄（进程内无状态）。
func NewApp() *App { return &App{} }

// NewWindow 实现 platform.App。LCL 壳要求应用自建窗体并 Wrap——见包文档。
func (*App) NewWindow(platform.Spec) (platform.Window, error) {
	return nil, platform.ErrUnsupported
}

// Run 实现 platform.App：进入 LCL 的唯一消息循环，阻塞至主窗关闭或 Quit。
func (*App) Run() error {
	lcl.Application.Run()
	return nil
}

// Quit 实现 platform.App。
func (*App) Quit() {
	lcl.Application.Terminate()
}

// Window 把 lcl.IEngForm 包装成 platform.Window（LCL 壳）。
//
// 职责：客户区/缩放账本、消息接管（Binder）、画布提交点（Presenter）、
// OS 级捕获/光标。LCL 专属的 form/canvas 绑定不进 platform 接口。
type Window struct {
	form     lcl.IEngForm
	app      *App
	services platform.Services

	mu     sync.Mutex
	client geom.Size
	scale  float32

	// canvasHost 是真正承载像素的无 HWND 控件（TCustomGraphicControl）。
	//
	// 为什么需要它：直接对窗口 DC 调 GDI（GetDC + StretchDIBits）在 DWM
	// 重定向表面上会间歇性失败；LCL 的 TGraphicControl 本身没有句柄，
	// 它的 Canvas 只在 OnPaint 内有效，把像素提交放在这里既稳定又符合
	// "无句柄画布"的设计前提（见 examples/wg/showcase 的实证）。
	canvasHost  lcl.ICustomGraphicControl
	canvasPaint func()

	binder    atomic.Pointer[Binder]
	presenter *Presenter
	hwnd      uintptr
	started   bool
}

// Wrap 把应用创建的 LCL 窗体包装为 platform.Window。
//
// form 为 nil 时得到未绑定窗口（Start 返回 ErrNoForm）——headless 场景
// 请用 platform/headless，不要依赖这条路径。
func Wrap(form lcl.IEngForm) *Window {
	w := &Window{form: form, scale: 1, services: newServices()}
	if form != nil {
		w.client = geom.Sz(float32(form.ClientWidth()), float32(form.ClientHeight()))
		if s := form.GetCanvasScaleFactor(); s > 0 {
			w.scale = float32(s)
		}
		w.hwnd = uintptr(form.Handle())
	}
	return w
}

// Form 返回绑定的窗体（LCL 专属入口，引擎核心不得使用）。
func (w *Window) Form() lcl.IEngForm { return w.form }

// ClientSize 实现 platform.Window（客户区物理像素）。
func (w *Window) ClientSize() geom.Size {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client
}

// clientSize 是 ClientSize 的内部形态（Presenter 校验帧尺寸用）。
func (w *Window) clientSize() geom.Size { return w.ClientSize() }

// Scale 实现 platform.Window（96 DPI = 1）。
func (w *Window) Scale() float32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.scale <= 0 {
		return 1
	}
	return w.scale
}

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

// setScale 更新缩放账本（DPI 变化在消息线程调用）。
func (w *Window) setScale(scale float32) {
	if !(scale > 0) {
		return
	}
	w.mu.Lock()
	w.scale = scale
	w.mu.Unlock()
}

// Show 实现 platform.Window。
func (w *Window) Show() {
	if w.form != nil {
		w.form.Show()
	}
}

// Close 实现 platform.Window（程序主动关闭；用户关闭走 OnClose 回调）。
func (w *Window) Close() {
	if w.form != nil {
		w.form.Close()
	}
}

// Focus 实现 platform.Window。
func (w *Window) Focus() {
	if w.form != nil {
		w.form.SetFocus()
	}
}

// SetTitle 实现 platform.Window。
func (w *Window) SetTitle(title string) {
	if w.form != nil {
		w.form.SetCaption(title)
	}
}

// Interactive 实现 platform.Window：LCL 壳有消息循环与 UI 线程。
func (w *Window) Interactive() bool { return w.form != nil }

// Start 实现 platform.Window：装配消息接管、呈现链路与输入法会话。
//
// 顺序与旧 Container.Start 一致：文本输入平台参数 → Binder（Router/
// Normalizer/Invoke 队列）→ 输入法 → 呈现器 + 无句柄画布控件 → OnClose
// → Install（SetOnWndProc）。任何一步失败都回滚呈现器。
func (w *Window) Start(sink platform.EventSink, hooks platform.StartHooks) error {
	if w.form == nil {
		return ErrNoForm
	}
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return nil
	}
	w.started = true
	w.mu.Unlock()

	b := newBinder(w, sink)
	b.setResizeHook(hooks.ClientSizeChanged)
	// 平台化输入服务（默认 TSF（10+）/IMM（6.x））。
	if m := w.services.TextInput(); m != nil {
		if err := b.EnableTextInput(m); err != nil {
			fmt.Fprintf(os.Stderr, "wg: 文本输入服务启动失败: %v\n", err)
		}
	}
	b.SetRender(hooks.Render)

	// 呈现链路：真窗需要一个 Presenter 把合成出的 Backing 画到窗口上。
	// 像素提交走 LCL 无句柄控件的 OnPaint（见 bindCanvas），不直接写窗口
	// DC —— 后者在 DWM 重定向表面上会间歇性失败。
	p := NewPresenter(w.hwnd, w.clientSize)
	p.SetCanvas(func() lcl.ICanvas {
		if cc := w.canvasHost; cc != nil {
			return cc.Canvas()
		}
		return nil
	})
	p.SetRepaint(w.Repaint)
	// 过渡帧语义：默认精确（内容 1:1 + 背景填边），整窗缩放需显式开启。
	p.SetResizePresent(hooks.Stretch, hooks.Background)
	// 帧泵在 goroutine 里合成完就 post 一条高优先级呈现消息（posted 优先
	// 于硬件输入与 WM_PAINT，拖动 resize 时不会被饿死）。
	p.SetPost(w.postPresent)
	w.canvasPaint = func() { p.Paint() }
	if err := w.bindCanvas(); err != nil {
		fmt.Fprintf(os.Stderr, "wg: 画布控件绑定失败: %v\n", err)
	}
	b.SetPresenter(p)
	w.presenter = p
	// 本窗关闭：停帧泵 + 释放呈现位图。OnClose 是主线程回调，此时 LCL
	// 仍完整可用（主窗 Run 返回后的整体退出走进程回收，不经此路径）。
	w.form.SetOnClose(func(sender lcl.IObject, action *types.TCloseAction) {
		if hooks.OnClose != nil {
			hooks.OnClose()
		}
	})

	if err := b.Install(); err != nil {
		p.Close()
		w.presenter = nil
		w.mu.Lock()
		w.started = false
		w.mu.Unlock()
		return err
	}
	w.binder.Store(b)
	return nil
}

// bindCanvas 在窗体上创建无 HWND 的画布控件，并把 OnPaint 接到呈现器。
//
// 必须在窗体句柄存在后调用（RunOnMainThreadAsync 里）。它替代"裸 GDI 写
// 窗口 DC"：像素提交发生在控件自己的 OnPaint 内，Canvas 在那时保证有效。
func (w *Window) bindCanvas() error {
	if w.form == nil {
		return ErrNoForm
	}
	if w.canvasHost != nil {
		return nil
	}
	c := lcl.NewCustomGraphicControl(w.form)
	if c == nil || !c.IsValid() {
		return ErrNoForm
	}
	c.SetAlign(types.AlClient)
	c.SetParent(w.form)
	c.SetParentBackground(false)
	c.SetControlStyle(c.ControlStyle().Include(types.CsOpaque))
	c.SetOnPaint(func(sender lcl.IObject) {
		if w.canvasPaint == nil {
			return
		}
		if cv := c.Canvas(); cv != nil && cv.IsValid() {
			w.canvasPaint()
			_ = cv // Presenter 自己取 Canvas，这里只触发提交
		}
	})
	w.canvasHost = c
	return nil
}

// Repaint 请求画布控件重绘（下一轮 OnPaint 会提交最新帧）。
func (w *Window) Repaint() {
	if w.canvasHost != nil {
		w.canvasHost.Repaint()
	}
}

// postPresent 请求主线程尽快呈现（帧泵 goroutine 调用；Presenter 自带
// 合并标记，一条消息对应最新像素）。
func (w *Window) postPresent() {
	postMessage(w.hwnd, wmRequestPresent)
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
	}
}

// Invalidate 实现 platform.Window（系统无效区语义，像素坐标）。
func (w *Window) Invalidate(r geom.Rect) {
	if w.hwnd == 0 || r.IsEmpty() {
		return
	}
	wr := winRect{
		Left: int32(r.Min.X), Top: int32(r.Min.Y),
		Right: int32(r.Max.X), Bottom: int32(r.Max.Y),
	}
	invalidateRect(w.hwnd, &wr)
}

// Presenter 实现 platform.Window。
func (w *Window) Presenter() platform.Presenter {
	if w.presenter == nil {
		return nil
	}
	return w.presenter
}

// App 实现 platform.Window。
func (w *Window) App() platform.App {
	if w.app == nil {
		w.app = NewApp()
	}
	return w.app
}

// Services 实现 platform.Window。
func (w *Window) Services() platform.Services { return w.services }

// WindowPixelStats 实现 platform.PixelProbe：采样真实窗口客户区像素。
func (w *Window) WindowPixelStats(step int) (nonWhite, sampled, cw, ch int, ok bool) {
	return WindowPixelStats(w.hwnd, step)
}

// 编译期接口断言。
var (
	_ platform.Window     = (*Window)(nil)
	_ platform.PixelProbe = (*Window)(nil)
	_ platform.App        = (*App)(nil)
	_ platform.Presenter  = (*Presenter)(nil)
)
