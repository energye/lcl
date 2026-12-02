//go:build windows

package host

import (
	"syscall"
	"time"
	"unsafe"

	"github.com/energye/lcl/lcl"
	"github.com/energye/lcl/types"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
)

// ── LCL 事件绑定 ────────────────────────────────────────────────────
//
// 这一层只做平台动作，不含任何决策：
//   - 接管 SetOnWndProc 并把消息交给 Router；
//   - 注册 TrackMouseEvent（否则永远收不到 WM_MOUSELEAVE）；
//   - 维护 OS 级捕获（SetCapture）：不设捕获的话"拖出窗口"就收不到移动，
//     逻辑层的指针捕获再正确也没用——事件根本没进来（C26 的前提）；
//   - GetKeyState 取修饰键（wParam 里的修饰位只在鼠标消息里有）。
//
// 所有判断都在 Router/Normalizer 里，因此无窗口自检能覆盖行为，
// 这层剩下的风险只有"平台 API 用错"。

var (
	user32 = syscall.NewLazyDLL("user32.dll")

	procGetMessageTime  = user32.NewProc("GetMessageTime")
	procGetKeyState     = user32.NewProc("GetKeyState")
	procSetCapture      = user32.NewProc("SetCapture")
	procReleaseCapture  = user32.NewProc("ReleaseCapture")
	procTrackMouseEvent = user32.NewProc("TrackMouseEvent")
	procClientToScreen  = user32.NewProc("ClientToScreen")
	procScreenToClient  = user32.NewProc("ScreenToClient")
	procGetDC           = user32.NewProc("GetDC")
	procReleaseDC       = user32.NewProc("ReleaseDC")
	procInvalidateRect  = user32.NewProc("InvalidateRect")
	procPostMessage     = user32.NewProc("PostMessageW")
	procGetUpdateRect   = user32.NewProc("GetUpdateRect")
)

// clientUpdateRect 返回窗口当前无效区（客户区像素坐标；空 = 无）。
func clientUpdateRect(hwnd uintptr) geom.Rect {
	var r winRect
	ok, _, _ := procGetUpdateRect.Call(hwnd, uintptr(unsafe.Pointer(&r)), 0)
	if ok == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return geom.Rect{}
	}
	return geom.RectXYWH(float32(r.Left), float32(r.Top),
		float32(r.Right-r.Left), float32(r.Bottom-r.Top))
}

// wmRequestPresent 是私有呈现消息（WM_APP 区间）。
//
// 为什么必须：GetMessage 的取消息顺序是 sent > posted > 硬件输入 >
// WM_PAINT。帧泵在 goroutine 里合成，靠 InvalidateRect 等 WM_PAINT 会在
// 拖动/连续鼠标消息下被饿死（内容不跟窗）。posted 消息在模态尺寸循环里
// 也会被及时派发（showcase 的实证做法）。
const wmRequestPresent = 0x8000 + 0x21

// wmRequestRender 是私有"整帧渲染"消息（P0：组合移到主线程）。
//
// 帧时钟（定时器 goroutine）只投递它并等待完成：布局/录制/合成/呈现全部
// 在窗口主线程执行，与输入分发同线程——彻底消除"输入命中 vs 帧线程布局"
// 的穿线竞态（showcase 的帧槽模型）。
const wmRequestRender = 0x8000 + 0x23

// PostPresent 请求主线程尽快呈现（在帧泵 goroutine 调用；Presenter 自带
// 合并标记，一条消息对应最新像素）。
func PostPresent(hwnd uintptr) {
	if hwnd != 0 {
		procPostMessage.Call(hwnd, wmRequestPresent, 0, 0)
	}
}

// PostRender 请求主线程执行一帧渲染；返回是否投递成功。
func PostRender(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procPostMessage.Call(hwnd, wmRequestRender, 0, 0)
	return r != 0
}

// trackMouseEvent 是 TRACKMOUSEEVENT。
type trackMouseEvent struct {
	size      uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

const tmeLeave = 0x00000002

// Binder 把 LCL 窗体接到输入链路。
type Binder struct {
	host   *Host
	norm   *Normalizer
	router *Router
	form   lcl.IEngForm
	sink   EventSink
	hwnd   uintptr
	ime    *IMEBridge
	// 平台化输入服务（迁移开关；nil = 旧 IMM 平台层）。
	tiSvc    *textinput.Service
	tiSess   *textinput.Session
	tiThread uintptr
	// presenter 在 WM_PAINT 中把缓存帧提交到窗口 DC（呈现链路最后一公里）。
	presenter *Presenter
	// render 由容器注入：收到 wmRequestRender 时在主线程执行一帧
	// （布局+录制+合成+呈现，与输入同线程）。
	render func()

	installed bool
	tracking  bool
	captured  bool
	lastCur   scene.Cursor
	cursorSet bool

	// imeCaret 是最近一次上报的 IME 光标矩形（客户区坐标）。
	// 组合窗/候选窗在 DefWindowProc 里会被重置，必须在默认处理之后用
	// 这份快照重新摆位（与 canvas_ime 的 PositionIME 同一套路）。
	imeCaret   geom.Rect
	imeCaretOK bool
	// imeCaretSet 是最近一次真正下发平台的矩形（客户区像素）：组合期
	// 同一光标的重复消息只摆位一次——每条 3 次 IMM 跨线程往返实测
	// 1–6.7ms，重复下发是组合期卡顿主因。
	imeCaretSet   geom.Rect
	imeCaretSetOK bool
}

// NewBinder 创建绑定器。
func NewBinder(h *Host, sink EventSink) *Binder {
	// 平台对文字子系统的输入：UI 字体族名 + DPI（第三参数缓存目录由
	// text 取默认）。见 07-TEXT-ENGINE.md T4。
	text.SetPlatformInputs(text.PlatformInputs{
		UIFamily: SystemUIFont(),
		DPIScale: h.Scale(),
	})
	text.Prewarm()
	norm := NewNormalizer(NewDPI(h.Scale()))
	r := NewRouter(norm, sink)
	b := &Binder{host: h, norm: norm, router: r, form: h.Form(), sink: sink}
	r.SetScreenToClient(b.screenToClient)
	// 只记录客户区尺寸；Surface 几何由容器在 c.mu 下应用（见 Host.SetClientSize）。
	r.OnResize = func(w, hgt int) { b.host.SetClientSize(w, hgt) }
	r.OnDPI = func(d DPI) {
		text.SetDPIScale(d.Scale())
		b.norm.SetDPI(d)
		if ds, ok := b.sink.(DPISink); ok {
			// 容器路径：c.mu 下重排 + 重建 + 全根失效（见 Container.DPIChanged）。
			ds.DPIChanged(d.Scale())
			return
		}
		b.host.SetScale(d.Scale())
	}
	b.ime = NewIMEBridge(nil)
	if b.form != nil {
		b.hwnd = uintptr(b.form.Handle())
		r.SetIME(newPlatformIME(b.hwnd, b.ime), b.ime)
	}
	return b
}

// Router 返回消息路由。
func (b *Binder) Router() *Router { return b.router }

// IME 返回桥实例；容器把当前聚焦输入框的 TextEditor 交给它。
func (b *Binder) IME() *IMEBridge { return b.ime }

// SetIMEBridge 替换桥实例（容器持有长期实例，Binder 只在安装时借用）。
func (b *Binder) SetIMEBridge(br *IMEBridge) {
	if br == nil {
		return
	}
	b.ime = br
	if b.form != nil {
		b.router.SetIME(newPlatformIME(b.hwnd, br), br)
	}
}

// SetPresenter 绑定呈现器：WM_PAINT 时由它把缓存帧提交到窗口 DC。
func (b *Binder) SetPresenter(p *Presenter) { b.presenter = p }

// SetRender 绑定主线程渲染回调（wmRequestRender 的处理器）。
func (b *Binder) SetRender(fn func()) { b.render = fn }

// Normalizer 返回归一化器。
func (b *Binder) Normalizer() *Normalizer { return b.norm }

// Install 接管窗体消息。
func (b *Binder) Install() error {
	if b.form == nil {
		return ErrNoForm
	}
	if b.installed {
		return nil
	}
	b.form.SetOnWndProc(b.WndProc)
	b.installed = true
	// 输入法上下文：越早越好（Install 时窗口已获句柄；拿不到会在
	// WM_SETFOCUS 再补）。
	b.router.AttachIME()
	return nil
}

// Uninstall 释放接管资源。
//
// 刻意不调用 SetOnWndProc(nil)：Uninstall 发生在 Application.Run 返回之后，
// 此时窗口可能已被 Terminate 销毁，回调对象也已失效；再经 FFI 清空事件会
// 触发访问违例（真窗 --shot 退出时实测 0xc0000005）。进程即将退出，LCL
// 会随窗口一起回收回调，注销没有收益只有风险。
func (b *Binder) Uninstall() {
	if b.form == nil || !b.installed {
		return
	}
	b.router.DetachIME()
	b.disableTextInput()
	if b.captured {
		procReleaseCapture.Call()
		b.captured = false
	}
	b.installed = false
}

// SetIMECaret 把组合窗/候选窗摆到光标处（rect 是场景 DIP 坐标）。
//
// 仅当矩形真的变化时才下发平台：每次 SetIMECaret 是 ImmGetContext +
// ImmSetCompositionWindow + ImmSetCandidateWindow 三次 IMM 跨线程往返，
// 组合期每键 2–3 条 WM_IME_COMPOSITION 携带同一光标，重复下发实测
// 1–6.7ms/次，是中文组合输入卡顿的主因。最终位置不变——下发只在
// 光标变化的那一拍发生。
func (b *Binder) SetIMECaret(rect geom.Rect) {
	b.imeCaret, b.imeCaretOK = rect, true
	px := b.imeCaretPixels(rect)
	if b.imeCaretSetOK && b.imeCaretSet == px {
		return
	}
	b.imeCaretSet, b.imeCaretSetOK = px, true
	b.router.SetIMECaret(px)
}

// repostIMECaret 在 DefWindowProc 重置 IME 窗口位置后强制重新摆位。
//
// 不能走 SetIMECaret 的变化去重：WM_IME_STARTCOMPOSITION / WM_IME_SETCONTEXT
// 的默认处理会把组合窗/候选窗挪回默认位置，即使光标没动也必须压回去。
func (b *Binder) repostIMECaret() {
	if !b.imeCaretOK {
		return
	}
	px := b.imeCaretPixels(b.imeCaret)
	b.imeCaretSet, b.imeCaretSetOK = px, true
	b.router.SetIMECaret(px)
}

// imeCaretPixels 把场景 DIP 矩形换算成客户区像素。
//
// IMM 的 COMPOSITIONFORM / CANDIDATEFORM 只认客户区**像素**；场景坐标
// 是 DIP，96 DPI 下两者恰好相等，非 100% 缩放时不换算组合窗/候选窗
// 会整体错位（Windows IME 语义与 Chromium IMEInputHandler 一致：
// 上报前先做 DIP→px）。
func (b *Binder) imeCaretPixels(rect geom.Rect) geom.Rect {
	if b.host == nil {
		return rect
	}
	return imeCaretToPixels(rect, b.host.Scale())
}

// imeCaretToPixels 是 DIP→客户区像素的纯换算（可单测）。
func imeCaretToPixels(rect geom.Rect, scale float32) geom.Rect {
	if scale == 0 || scale == 1 {
		return rect
	}
	return geom.RectXYWH(rect.Min.X*scale, rect.Min.Y*scale, rect.W()*scale, rect.H()*scale)
}

// WndProc 是接管后的窗口过程。
//
// 导出是为了让宿主自己做消息循环时也能直接调（例如嵌到别的框架里）。
func (b *Binder) WndProc(msg *types.TLMessage) {
	if msg == nil || b.form == nil {
		return
	}
	m := Message{
		Msg:    uint32(msg.Msg),
		WParam: uintptr(msg.WParam),
		LParam: uintptr(msg.LParam),
		Time:   messageTime(),
	}

	// 私有渲染消息：在主线程执行整帧（布局/录制/合成/呈现）。这是帧的
	// 唯一渲染入口；帧时钟只投递并等待完成（单 outstanding）。
	if m.Msg == wmRequestRender {
		if b.render != nil {
			b.render()
		}
		msg.Result = 0
		return
	}

	// 私有呈现消息：闭环呈现（画完才允许投下一帧，慢帧后留输入空档）。
	if m.Msg == wmRequestPresent {
		if b.presenter != nil {
			b.presenter.PresentDone()
		}
		msg.Result = 0
		return
	}

	// 修饰键用 GetKeyState 取，而不是靠 wParam 猜：键盘消息的 wParam
	// 不含修饰位，鼠标消息的修饰位又可能与真实状态不同步。
	b.router.SetMods(b.currentMods())

	// 平台化输入服务（迁移期）：IME 消息交给后端处理并继续 DefWindowProc；
	// 提交结果串后的系统补发 WM_CHAR 由后端抑制队列吞掉。
	if b.tiSvc != nil {
		switch m.Msg {
		case wmChar, wmSysChar:
			if b.tiSvc.TakeCommitChar(b.hwnd, uint16(m.WParam)) {
				msg.Result = 0
				return
			}
		case wmKeyDown, wmSysKeyDown:
			b.tiSvc.ClearSuppressed(b.hwnd)
			b.tiSvc.HandleMessage(b.hwnd, m.Msg, m.WParam, m.LParam)
		case wmActivate, wmSetFocus, wmKillFocus,
			wmIMEStartComposition, wmIMEComposition, wmIMEEndComposition, wmIMESetContext:
			b.tiSvc.HandleMessage(b.hwnd, m.Msg, m.WParam, m.LParam)
		}
	}

	consumed := b.router.Handle(m)

	// WM_PAINT：Router 只请求一帧并吞掉消息（不让 LCL 画背景）。
	// 真正的像素提交在这里完成 —— 把上一帧缓存的 Backing 贴到窗口 DC。
	// 必须在主线程同步执行：GDI DC 只在消息处理期间稳定。
	if m.Msg == wmPaint && b.presenter != nil {
		b.presenter.PaintOnMessage(clientUpdateRect(b.hwnd))
	}

	// OS 级捕获：按下时抓住，全部抬起时释放。逻辑捕获（Dispatcher）
	// 决定"谁收事件"，OS 捕获决定"事件能不能到窗口"。
	switch m.Msg {
	case wmLButtonDown, wmRButtonDown, wmMButtonDown,
		wmLButtonDblClk, wmRButtonDblClk, wmMButtonDblClk:
		if !b.captured {
			procSetCapture.Call(b.hwnd)
			b.captured = true
		}
	case wmLButtonUp, wmRButtonUp, wmMButtonUp:
		if b.captured && b.norm.Buttons() == 0 {
			procReleaseCapture.Call()
			b.captured = false
		}
	case wmMouseMove:
		// 只需注册一次；注册后系统在指针离开客户区时发 WM_MOUSELEAVE，
		// 之后自动失效（要再注册），所以 tracking 标记在 Leave 时清掉。
		if !b.tracking {
			b.trackLeave()
		}
	case wmMouseLeave:
		b.tracking = false
	}

	if !consumed {
		b.form.InheritedWndProc(msg)
	}
	// 组合窗/候选窗必须在默认处理之后重新摆位：DefWindowProc 处理
	// WM_IME_STARTCOMPOSITION / WM_IME_SETCONTEXT 时会重设 IME 窗口位置，
	// 默认位置就是"候选框跑到窗口角落"的来源（canvas_ime 的实测结论）。
	// WM_IME_COMPOSITION 的默认处理不动窗口位置，按光标变化去重即可
	// （组合期每键 2–3 条消息都重摆位是卡顿主因）。
	if b.tiSvc != nil {
		switch m.Msg {
		case wmIMEStartComposition, wmIMEComposition, wmIMEEndComposition, wmIMESetContext:
			b.tiSvc.HandleMessageAfterDefault(b.hwnd, m.Msg, m.WParam, m.LParam)
		}
	} else {
		switch m.Msg {
		case wmIMEStartComposition, wmIMESetContext:
			b.repostIMECaret()
		case wmIMEComposition:
			if b.imeCaretOK {
				b.SetIMECaret(b.imeCaret)
			}
		}
	}
}

// trackLeave 注册离开通知。
func (b *Binder) trackLeave() {
	tme := trackMouseEvent{
		size:  uint32(unsafe.Sizeof(trackMouseEvent{})) - 4, // cbSize 不含自身字段
		flags: tmeLeave,
		hwnd:  b.hwnd,
	}
	// TrackMouseEvent 的 cbSize 是结构体大小（含 dwHoverTime）。
	tme.size = uint32(unsafe.Sizeof(trackMouseEvent{}))
	if r, _, _ := procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme))); r != 0 {
		b.tracking = true
	}
}

// currentMods 由 GetKeyState 读取修饰键。
func (b *Binder) currentMods() input.Modifiers {
	sh, _, _ := procGetKeyState.Call(vkShift)
	ct, _, _ := procGetKeyState.Call(vkControl)
	al, _, _ := procGetKeyState.Call(vkMenu)
	return modsFrom(sh&vkStateDown != 0, ct&vkStateDown != 0, al&vkStateDown != 0)
}

// SetCursor 设置窗口光标（只在变化时调用，避免每帧 FFI，§B9）。
//
// 目标必须是**鼠标下的 canvas 子控件**而不是 Form：LCL 的 Form 光标不会
// 下传给覆盖全客户区的子控件（真窗 GetCursorInfo 实测：Form.SetCursor
// 后仍是箭头，canvasHost.SetCursor 立即变手形）。画布未绑定时退回 Form。
func (b *Binder) SetCursor(c scene.Cursor) {
	if (b.cursorSet && b.lastCur == c) || (b.form == nil && b.host == nil) {
		return
	}
	b.lastCur = c
	b.cursorSet = true
	tc := cursorOf(c)
	if b.host != nil {
		if cc := b.host.CanvasControl(); cc != nil {
			cc.SetCursor(tc)
			return
		}
	}
	if b.form != nil {
		b.form.SetCursor(tc)
	}
}

// cursorOf 把场景光标映射到 LCL 的 TCursor。
//
// 注意值域：LCL 的 TCursor 用**负数系统光标枚举**（crHandPoint=-21…），
// 正数会被当作 Screen.Cursors 的自定义槽位——传 Win32 的 IDC_HAND(32649)
// 会得到无效光标（实测 HCURSOR=0/回退箭头）。两者不是同一套常量。
func cursorOf(c scene.Cursor) types.TCursor {
	switch c {
	case scene.CursorPointer:
		return types.CrHandPoint
	case scene.CursorText:
		return types.CrIBeam
	case scene.CursorCrosshair:
		return types.CrCross
	case scene.CursorMove:
		return types.CrSizeAll
	case scene.CursorResizeEW:
		return types.CrSizeWE
	case scene.CursorResizeNS:
		return types.CrSizeNS
	case scene.CursorNotAllowed:
		return types.CrNo
	case scene.CursorArrow:
		return types.CrArrow
	}
	return types.CrDefault
}

// PointerPos 返回最近一次指针位置（根空间 DIP）与有效性。
// 容器在每帧结束后据此重算光标：浮层弹出/节点删除/resize 等场景变化
// 不需要鼠标移动也应该刷新光标（Win32 WM_SETCURSOR 语义）。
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

// messageTime 返回当前消息的原生时间戳。
//
// 必须在 WndProc 内调用（消息队列里才有效）；取不到时回落到 0，
// Normalizer 会把它当"无时间戳"处理而不是当成 1970 年。
func messageTime() time.Time {
	ms, _, _ := procGetMessageTime.Call()
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(int32(ms)))
}
