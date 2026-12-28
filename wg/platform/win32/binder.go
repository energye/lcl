//go:build windows

package win32

import (
	"sync"
	"time"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/host"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/windows"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
)

// ── Win32 事件绑定 ─────────────────────────────────────────────────
//
// 与 platform/lcl 的 Binder 同构：只做平台动作、不含决策——
// Router/Normalizer 原样复用，因此无窗口自检覆盖的行为在这里完全一致。

// routerSink 把 platform.EventSink 适配为 host 事件出口。
//
// 可选接口（PlatformEventSink/ResizeSink/FocusSink）按需转发；底层未实现
// 时保持"未被断言"的旧语义（调用不产生副作用）。
type routerSink struct{ s platform.EventSink }

func (a routerSink) PushEvent(ev input.Event) bool { return a.s.PushEvent(ev) }
func (a routerSink) RequestFrame()                 { a.s.RequestFrame() }
func (a routerSink) PushPlatformEvent(ev input.Event) bool {
	if ps, ok := a.s.(platform.PlatformEventSink); ok {
		return ps.PushPlatformEvent(ev)
	}
	return a.s.PushEvent(ev)
}
func (a routerSink) ResizeRequest(w, h int) {
	if rs, ok := a.s.(platform.ResizeSink); ok {
		rs.ResizeRequest(w, h)
	}
}
func (a routerSink) BlurFocus() {
	if fs, ok := a.s.(platform.FocusSink); ok {
		fs.BlurFocus()
	}
}

// Binder 把原生窗口接到输入链路（Router/Normalizer/IME/呈现）。
type Binder struct {
	win    *Window
	norm   *host.Normalizer
	router *host.Router
	sink   platform.EventSink
	hwnd   uintptr

	// 平台化输入会话（每 UI 线程一个服务，经线程池共享；每窗一个会话）。
	ti *windows.TextInputSession
	// presenter 在 WM_PAINT 中把缓存帧提交到窗口 DC。
	presenter *Presenter
	// render 由容器注入：收到 wmRequestRender 时在主线程执行一帧。
	render func()

	// resizeHook 把客户区变化转发给引擎宿主账本（壳 Start 注入）。
	resizeHook func(w, h int)

	tracking  bool
	captured  bool
	lastCur   platform.Cursor
	cursorSet bool

	// UI 线程回调搬运（audit/自检的后台注入 → UI 线程）。
	uiTID    uintptr
	invokeMu sync.Mutex
	invokeQ  []func()
}

// newBinder 创建绑定器（与 LCL 壳同序：文字平台参数 → Normalizer/Router）。
func newBinder(w *Window, sink platform.EventSink) *Binder {
	text.SetPlatformInputs(text.PlatformInputs{
		UIFamily: w.services.SystemUIFont(),
		DPIScale: w.Scale(),
	})
	text.Prewarm()
	norm := host.NewNormalizer(host.NewDPI(w.Scale()))
	r := host.NewRouter(norm, routerSink{sink})
	b := &Binder{win: w, norm: norm, router: r, sink: sink,
		hwnd: w.hwnd, uiTID: CurrentThreadID()}
	r.SetScreenToClient(b.screenToClient)
	// 客户区尺寸账本：消息线程即时更新（引擎宿主与壳各记一份）。
	r.OnResize = func(cw, ch int) {
		b.win.setClientSize(cw, ch)
		if b.resizeHook != nil {
			b.resizeHook(cw, ch)
		}
	}
	r.OnDPI = func(d host.DPI) {
		text.SetDPIScale(d.Scale())
		b.norm.SetDPI(d)
		b.win.setScale(d.Scale())
		if ds, ok := b.sink.(platform.DPISink); ok {
			ds.DPIChanged(d.Scale())
		}
	}
	return b
}

// setResizeHook 由壳在 Start 时注入（把尺寸转发给引擎宿主账本）。
func (b *Binder) setResizeHook(fn func(w, h int)) { b.resizeHook = fn }

// Router 返回消息路由。
func (b *Binder) Router() *host.Router { return b.router }

// SetPresenter 绑定呈现器。
func (b *Binder) SetPresenter(p *Presenter) { b.presenter = p }

// SetRender 绑定主线程渲染回调（wmRequestRender 的处理器）。
func (b *Binder) SetRender(fn func()) { b.render = fn }

// Normalizer 返回归一化器。
func (b *Binder) Normalizer() *host.Normalizer { return b.norm }

// setInputScale 更新指针归一化缩放（帧内同步 DIP 基准）。
func (b *Binder) setInputScale(scale float32) {
	b.norm.SetDPI(host.NewDPI(scale))
}

// OnUIThread 表示当前 goroutine 是否是窗口 UI 线程。
func (b *Binder) OnUIThread() bool { return CurrentThreadID() == b.uiTID }

// handle 是消息总处理（DispatchMessage → WndProc → 这里）：
// IME 预处理 → Router → 捕获/光标 → DefWindowProc → IME 默认处理后置。
func (b *Binder) handle(msg uint32, wParam, lParam uintptr, def func() uintptr) uintptr {
	// 私有渲染消息：在主线程执行整帧（唯一渲染入口，单 outstanding）。
	if msg == wmRequestRender {
		if b.render != nil {
			b.render()
		}
		return 0
	}
	// 私有呈现消息：闭环呈现（画完才允许投下一帧）。
	if msg == wmRequestPresent {
		if b.presenter != nil {
			b.presenter.PresentDone()
		}
		return 0
	}
	// 私有 UI 线程回调：排空后台投递的分发闭包（审计合成事件等）。
	if msg == wmRequestInvoke {
		b.drainInvoke()
		return 0
	}

	m := host.Message{Msg: msg, WParam: wParam, LParam: lParam, Time: messageTime()}
	// 原生 WM_MOUSEWHEEL 的 lParam 是**屏幕**坐标（LCL 壳内部已换算）；
	// 这里按 Router 的客户区约定做同样换算，后续解码完全一致。
	if msg == host.WMMouseWheel {
		x := int32(int16(uint16(lParam & 0xFFFF)))
		y := int32(int16(uint16((lParam >> 16) & 0xFFFF)))
		cx, cy := b.screenToClient(x, y)
		m.LParam = uintptr(uint16(cx)) | uintptr(uint16(cy))<<16
	}

	b.router.SetMods(b.currentMods())

	// 平台化输入服务：IME 消息交给后端处理并继续 DefWindowProc；
	// 提交结果串后的系统补发 WM_CHAR 由后端抑制队列吞掉。
	if b.ti != nil {
		switch msg {
		case host.WMChar, host.WMSysChar:
			if b.ti.Service().TakeCommitChar(b.hwnd, uint16(m.WParam)) {
				return 0
			}
		case host.WMKeyDown, host.WMSysKeyDown:
			b.ti.Service().ClearSuppressed(b.hwnd)
			b.ti.Service().HandleMessage(b.hwnd, msg, wParam, lParam)
		case host.WMActivate, host.WMSetFocus, host.WMKillFocus,
			host.WMIMEStartComposition, host.WMIMEComposition, host.WMIMEEndComposition, host.WMIMESetContext,
			host.WMMove, host.WMSize, host.WMDpiChanged:
			// 窗口移动/改尺寸/DPI 变化：IMM 组合窗/候选窗按客户区坐标摆位。
			b.ti.Service().HandleMessage(b.hwnd, msg, wParam, lParam)
		}
	}

	consumed := false
	if b.ti != nil &&
		(msg == host.WMKeyDown || msg == host.WMSysKeyDown || msg == host.WMKeyUp || msg == host.WMSysKeyUp) &&
		b.ti.Service().Composing(b.hwnd) {
		// 组合期按键归输入法：不向控件/快捷键派发。
		consumed = true
	} else {
		consumed = b.router.Handle(m)
	}

	// OS 级捕获：按下时抓住，全部抬起时释放（与 LCL 壳同语义）。
	switch msg {
	case host.WMLButtonDown, host.WMRButtonDown, host.WMMButtonDown,
		host.WMLButtonDblClk, host.WMRButtonDblClk, host.WMMButtonDblClk:
		if !b.captured {
			procSetCapture.Call(b.hwnd)
			b.captured = true
		}
	case host.WMLButtonUp, host.WMRButtonUp, host.WMMButtonUp:
		if b.captured && b.norm.Buttons() == 0 {
			procReleaseCapture.Call()
			b.captured = false
		}
	case host.WMMouseMove:
		if !b.tracking {
			b.trackLeave()
		}
	case host.WMMouseLeave:
		b.tracking = false
	}

	res := uintptr(0)
	if !consumed {
		res = def()
	}

	// 组合窗/候选窗必须在默认处理之后重新摆位（DefWindowProc 会重设位置）。
	if b.ti != nil {
		switch msg {
		case host.WMIMEStartComposition, host.WMIMEComposition, host.WMIMEEndComposition, host.WMIMESetContext:
			b.ti.Service().HandleMessageAfterDefault(b.hwnd, msg, wParam, lParam)
		}
	}

	// DPI 变更：应用系统建议的窗口矩形（缩放记录已在 Router.OnDPI 更新）。
	// lParam 是系统在消息期间提供的 RECT*；用仓库惯例的双跳转换（vet 安全）。
	if msg == host.WMDpiChanged && lParam != 0 {
		r := (*winRect)(ptrFromUintptr(lParam))
		procSetWindowPos.Call(b.hwnd, 0,
			uintptr(uint32(r.Left)), uintptr(uint32(r.Top)),
			uintptr(uint32(r.Right-r.Left)), uintptr(uint32(r.Bottom-r.Top)),
			swpNoZOrder|swpNoActivate)
	}
	// 窗口移动可能把原在显示器外的区域移入可视区：立即把客户区标脏，
	// 由 Presenter 从完整 staged 帧补齐（否则 DWM 保留未绘制黑块）。
	if msg == host.WMMove && b.hwnd != 0 && b.presenter != nil {
		procInvalidateRect.Call(b.hwnd, 0, 0)
	}
	return res
}

// ptrFromUintptr 把 Win32 返回的整数指针转回指针（vet 安全的惯例写法，
// 与 platform/windows 剪贴板实现同款）。
func ptrFromUintptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// trackLeave 注册离开通知（只需一次，Leave 后系统自动失效）。
func (b *Binder) trackLeave() {
	tme := trackMouseEvent{
		size:  uint32(unsafe.Sizeof(trackMouseEvent{})),
		flags: tmeLeave,
		hwnd:  b.hwnd,
	}
	if r, _, _ := procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme))); r != 0 {
		b.tracking = true
	}
}

// currentMods 由 GetKeyState 读取修饰键。
func (b *Binder) currentMods() input.Modifiers {
	sh, _, _ := procGetKeyState.Call(host.VKShift)
	ct, _, _ := procGetKeyState.Call(host.VKControl)
	al, _, _ := procGetKeyState.Call(host.VKMenu)
	return host.ModsFrom(sh&host.VKStateDown != 0, ct&host.VKStateDown != 0, al&host.VKStateDown != 0)
}

// SetCursor 设置窗口光标（只在变化时调用，避免每帧 FFI）。
func (b *Binder) SetCursor(c platform.Cursor) {
	if b.cursorSet && b.lastCur == c {
		return
	}
	b.lastCur = c
	b.cursorSet = true
	b.applyCursor()
}

// applyCursor 把最近一次语义光标落到窗口（WM_SETCURSOR 也走这里）。
func (b *Binder) applyCursor() {
	h, _, _ := procLoadCursorW.Call(0, uintptr(cursorID(b.lastCur)))
	if h != 0 {
		procSetCursor.Call(h)
	}
}

// cursorID 把 platform.Cursor 映射为系统光标 ID（IDC_*）。
func cursorID(c platform.Cursor) uintptr {
	switch c {
	case platform.CursorPointer:
		return idcHand
	case platform.CursorText:
		return idcIBeam
	case platform.CursorCrosshair:
		return idcCross
	case platform.CursorMove:
		return idcSizeAll
	case platform.CursorResizeEW:
		return idcSizeWE
	case platform.CursorResizeNS:
		return idcSizeNS
	case platform.CursorNotAllowed:
		return idcNo
	}
	return idcArrow
}

// setCapture 设置/释放 OS 级指针捕获。
func (b *Binder) setCapture(on bool) {
	if b.hwnd == 0 || b.captured == on {
		return
	}
	if on {
		procSetCapture.Call(b.hwnd)
	} else {
		procReleaseCapture.Call()
	}
	b.captured = on
}

// PointerPos 返回最近一次指针位置（根空间 DIP）与有效性。
func (b *Binder) PointerPos() (geom.Point, bool) { return b.norm.LastPos() }

// screenToClient 把屏幕坐标换成客户区坐标（滚轮消息用）。
func (b *Binder) screenToClient(x, y int32) (int32, int32) {
	if b.hwnd == 0 {
		return x, y
	}
	pt := struct{ X, Y int32 }{x, y}
	procScreenToClient.Call(b.hwnd, uintptr(unsafe.Pointer(&pt)))
	return pt.X, pt.Y
}

// InvokeSync 在 UI 线程同步执行 fn（已在 UI 线程则内联执行）。
func (b *Binder) InvokeSync(fn func()) {
	if fn == nil {
		return
	}
	if b.OnUIThread() {
		fn()
		return
	}
	done := make(chan struct{})
	b.invokeMu.Lock()
	b.invokeQ = append(b.invokeQ, func() { fn(); close(done) })
	b.invokeMu.Unlock()
	if !postMessage(b.hwnd, wmRequestInvoke) {
		// 窗口已销毁等极端情况：内联排空（不悬挂）。
		b.drainInvoke()
	}
	<-done
}

// InvokeAsync 把回调异步投递到 UI 线程（窗口已销毁时丢弃）。
//
// 即使在 UI 线程调用也走队列：Post 的契约是异步，内联执行会让定时器/
// uiPost 回调重入当前消息处理（甚至帧内持容器锁时的构建回调），与后续
// 容器/浮层状态交叉造成偶发卡死。队列在 wmRequestInvoke 的 drainInvoke
// 中统一排空。
func (b *Binder) InvokeAsync(fn func()) {
	if fn == nil {
		return
	}
	b.invokeMu.Lock()
	b.invokeQ = append(b.invokeQ, fn)
	b.invokeMu.Unlock()
	postMessage(b.hwnd, wmRequestInvoke)
}

// drainInvoke 在 UI 线程排空待执行回调。
func (b *Binder) drainInvoke() {
	for {
		b.invokeMu.Lock()
		if len(b.invokeQ) == 0 {
			b.invokeMu.Unlock()
			return
		}
		f := b.invokeQ[0]
		b.invokeQ = b.invokeQ[1:]
		b.invokeMu.Unlock()
		f()
	}
}

// postRender 请求主线程执行一帧渲染；返回是否投递成功。
func (b *Binder) postRender() bool {
	return postMessage(b.hwnd, wmRequestRender)
}

// messageTime 返回当前消息的原生时间戳（必须在消息处理内调用）。
func messageTime() time.Time {
	ms, _, _ := procGetMessageTime.Call()
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(int32(ms)))
}

// hostMessage 构造一条不带原生时间戳的消息（壳内部触发的 Router 调用）。
func hostMessage(msg uint32) host.Message {
	return host.Message{Msg: msg, Time: time.Now()}
}

// ── 平台化输入会话 ──────────────────────────────────────────────────

// EnableTextInput 启用平台化输入服务（同一 platform/windows 服务池）。
func (b *Binder) EnableTextInput(m textinput.Method) error {
	if m == nil || b.hwnd == 0 {
		return nil
	}
	ti, err := windows.AttachTextInput(b.hwnd, m, b.win.Scale)
	if err != nil {
		return err
	}
	b.ti = ti
	if ti != nil {
		if s, ok := b.sink.(platform.TextInputSink); ok {
			s.SetTextInputSession(ti.Session())
		}
	}
	return nil
}

// disableTextInput 注销窗口会话并归还线程服务引用。
func (b *Binder) disableTextInput() {
	if b.ti == nil {
		return
	}
	b.ti.Close()
	b.ti = nil
	if s, ok := b.sink.(platform.TextInputSink); ok {
		s.SetTextInputSession(nil)
	}
}
