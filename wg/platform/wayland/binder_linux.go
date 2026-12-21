//go:build linux

package wayland

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/host"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
)

// CurrentThreadID 返回当前 OS 线程 ID（UI 线程判定）。
func CurrentThreadID() uintptr {
	id, _, errno := syscall.Syscall(syscall.SYS_GETTID, 0, 0, 0)
	if errno != 0 {
		return 0
	}
	return id
}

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

// Binder 把 Wayland 输入事件接到引擎（Router/Normalizer 原样复用）。
type Binder struct {
	win    *Window
	norm   *host.Normalizer
	router *host.Router
	sink   platform.EventSink
	xkb    *XKB

	presenter  *Presenter
	render     func()
	resizeHook func(w, h int)

	renderPending atomic.Bool

	// 平滑滚动累计（wl axis 以 ~10/15 为单位，RawWheel 以 120/档）。
	axisAcc  float32
	axisAccH float32

	// 按键重复检测（合成器重复发 state=1）与死键 Compose。
	pressedKeys map[uint32]bool
	compose     *linux.Compose

	uiTID    uintptr
	invokeMu sync.Mutex
	invokeQ  []func()

	// 平台化输入会话（IBus；Wayland 无屏幕原点能力，候选摆位标缺口）。
	ti *linux.TextInputSession
}

func newBinder(w *Window, sink platform.EventSink) *Binder {
	text.SetPlatformInputs(text.PlatformInputs{
		UIFamily: w.Services().SystemUIFont(),
		DPIScale: w.Scale(),
	})
	text.Prewarm()
	norm := host.NewNormalizer(host.NewDPI(w.Scale()))
	r := host.NewRouter(norm, routerSink{sink})
	b := &Binder{win: w, norm: norm, router: r, sink: sink, uiTID: CurrentThreadID(),
		pressedKeys: map[uint32]bool{}, compose: linux.NewCompose()}
	r.OnResize = func(cw, ch int) {
		if b.resizeHook != nil {
			b.resizeHook(cw, ch)
		}
	}
	r.OnDPI = func(d host.DPI) {
		text.SetDPIScale(d.Scale())
		b.norm.SetDPI(d)
		if ds, ok := b.sink.(platform.DPISink); ok {
			ds.DPIChanged(d.Scale())
		}
	}
	return b
}

// attachTextInput 装配 IBus 输入会话并交给容器（Start 建出 wl_surface
// 后调用：会话身份用 surface 对象号，与窗口一一对应）。
func (b *Binder) attachTextInput() {
	m := b.win.Services().TextInput()
	if m == nil || b.win.surface == nil {
		return
	}
	h := linux.TextInputHost{
		ScaleFn: b.win.Scale,
		FrameFn: func() { b.sink.RequestFrame() },
		ChromeFn: func() (int, int) {
			return 0, b.win.csdOffsetY()
		},
		UIFn:       b.InvokeAsync,
		KeyFn:      b.forwardKey,
		CandFn:     b.win.showCandidates,
		ClientSide: true,
		Display:    "wayland:" + os.Getenv("WAYLAND_DISPLAY"),
	}
	ts, err := linux.AttachTextInput(uintptr(b.win.surface.id), m, h)
	if err != nil {
		tracef("textinput attach: %v", err)
		return
	}
	b.ti = ts
	if nim, ok := m.(*nativeIM); ok {
		nim.SetCaretOffset(uintptr(b.win.surface.id), int32(b.win.csdOffsetY()))
	}
	if s, ok := b.sink.(platform.TextInputSink); ok {
		s.SetTextInputSession(ts.Session())
	}
}

// disableTextInput 关窗清理。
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

func (b *Binder) setResizeHook(fn func(w, h int)) { b.resizeHook = fn }
func (b *Binder) SetPresenter(p *Presenter)       { b.presenter = p }
func (b *Binder) SetRender(fn func())             { b.render = fn }

// onResize 把客户区变化转给引擎节流调度器。
func (b *Binder) onResize(w, h int) {
	if rs, ok := b.sink.(platform.ResizeSink); ok {
		rs.ResizeRequest(w, h)
	}
}

func (b *Binder) setInputScale(scale float32)    { b.norm.SetDPI(host.NewDPI(scale)) }
func (b *Binder) PointerPos() (geom.Point, bool) { return b.norm.LastPos() }
func (b *Binder) OnUIThread() bool               { return CurrentThreadID() == b.uiTID }

// postRender 请求 UI 线程执行一帧（唤醒事件循环）。
func (b *Binder) postRender() bool {
	b.renderPending.Store(true)
	b.win.app.wake()
	return true
}

// InvokeSync 在 UI 线程同步执行（已在则内联；跨线程排队并唤醒）。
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
	b.win.app.wake()
	<-done
}

// InvokeAsync 异步投递。
func (b *Binder) InvokeAsync(fn func()) {
	if fn == nil {
		return
	}
	if b.OnUIThread() {
		fn()
		return
	}
	b.invokeMu.Lock()
	b.invokeQ = append(b.invokeQ, fn)
	b.invokeMu.Unlock()
	b.win.app.wake()
}

// drainInvoke 排空 UI 线程队列。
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

// SetCursor 把引擎语义光标落到 wl_pointer（shape 协议/Xcursor 回退）。
func (b *Binder) SetCursor(c platform.Cursor) {
	if traceWL {
		tracef("binder: SetCursor %d", c)
	}
	if b.win != nil {
		b.win.applyClientCursor(cursorKindOf(c))
	}
}

// setCapture：Wayland 按下由合成器隐式 grab，无需显式捕获。
func (b *Binder) setCapture(on bool) {}

func (b *Binder) mods() input.Modifiers {
	shift, ctrl, alt, meta := false, false, false, false
	if b.xkb != nil {
		shift, ctrl, alt, meta = b.xkb.Shift(), b.xkb.Ctrl(), b.xkb.Alt(), b.xkb.Super()
	}
	return host.ModsFrom(shift, ctrl, alt) | metaMod(meta)
}

func metaMod(on bool) input.Modifiers {
	if on {
		return input.ModMeta
	}
	return 0
}

// emit 推事件到引擎（有消费则请求一帧）。
func (b *Binder) emit(raws ...host.RawEvent) {
	now := time.Now()
	mods := b.mods()
	consumed := false
	for _, raw := range raws {
		raw.Time = now
		raw.Mods = mods
		for _, ev := range b.norm.Normalize(raw) {
			if b.sink.PushEvent(ev) {
				consumed = true
			}
		}
	}
	if consumed {
		b.sink.RequestFrame()
	}
}

// ── wl_pointer 回调 ─────────────────────────────────────────────────

const (
	btnLeft   = 0x110
	btnRight  = 0x111
	btnMiddle = 0x112
)

func (b *Binder) pointerEnter(sx, sy float32) {
	b.emit(host.RawEvent{Kind: host.RawMove, X: int32(sx), Y: int32(sy)})
}

func (b *Binder) pointerLeave() {
	b.emit(host.RawEvent{Kind: host.RawLeave})
}

func (b *Binder) pointerMotion(sx, sy float32) {
	b.emit(host.RawEvent{Kind: host.RawMove, X: int32(sx), Y: int32(sy)})
}

func (b *Binder) pointerButton(pressed bool) {
	p, ok := b.norm.LastPos()
	if !ok {
		return
	}
	kind := host.RawDown
	if !pressed {
		kind = host.RawUp
	}
	b.emit(host.RawEvent{Kind: kind, X: int32(p.X), Y: int32(p.Y), Button: 0})
}

func (b *Binder) inputAxis(value float32, horizontal bool) {
	p, ok := b.norm.LastPos()
	if !ok {
		return
	}
	// 平滑滚动累计到 120/档（libinput 一格 ≈ 15），横纵各自累计。
	if horizontal {
		b.axisAccH += value
		const notch = 15
		if b.axisAccH >= notch || b.axisAccH <= -notch {
			n := int32(b.axisAccH / notch)
			b.axisAccH -= float32(n * notch)
			b.emit(host.RawEvent{Kind: host.RawWheel, X: int32(p.X), Y: int32(p.Y), WheelX: n * 120})
		}
		return
	}
	b.axisAcc += value
	const notch = 15
	if b.axisAcc >= notch || b.axisAcc <= -notch {
		n := int32(b.axisAcc / notch)
		b.axisAcc -= float32(n * notch)
		b.emit(host.RawEvent{Kind: host.RawWheel, X: int32(p.X), Y: int32(p.Y), Wheel: -n * 120})
	}
}

// inputAxis120 处理 axis_value120（高精度；正=右/下）。
func (b *Binder) inputAxis120(value120 int32, horizontal bool) {
	p, ok := b.norm.LastPos()
	if !ok {
		return
	}
	if horizontal {
		b.emit(host.RawEvent{Kind: host.RawWheel, X: int32(p.X), Y: int32(p.Y), WheelX: value120})
		return
	}
	b.emit(host.RawEvent{Kind: host.RawWheel, X: int32(p.X), Y: int32(p.Y), Wheel: -value120})
}

// keyboardFocus 处理 wl_keyboard enter/leave（窗口级键盘焦点）。
func (b *Binder) keyboardFocus(active bool) {
	if os.Getenv("WG_WL_KEY_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "wlkey: focus active=%v\n", active)
	}
	if !active {
		if b.compose != nil {
			b.compose.Reset()
		}
		b.pressedKeys = map[uint32]bool{}
	}
	if b.ti == nil {
		b.win.setActive(active)
		return
	}
	if svc := b.ti.Service(); svc != nil {
		svc.WindowKeyboard(uintptr(b.win.surface.id), active)
	}
	b.win.setActive(active)
}

// ── wl_keyboard 回调 ────────────────────────────────────────────────

func (b *Binder) keymap(fd int, size uint32) {
	str, err := ReadKeymapFD(fd, size)
	if err != nil || str == "" {
		return
	}
	if x, err := NewXKB(str); err == nil {
		b.xkb = x
		b.pressedKeys = map[uint32]bool{}
	}
}

// setKeymap 安装 seat 级 xkb keymap（新窗/无焦点期到达时由 App 调）。
func (b *Binder) setKeymap(str string) {
	if str == "" {
		return
	}
	if x, err := NewXKB(str); err == nil {
		b.xkb = x
		b.pressedKeys = map[uint32]bool{}
	}
}

// updateScale 应用 DeviceScale 变化（引擎 DPISink/文本 DPI）。
func (b *Binder) updateScale(scale float32) {
	if scale <= 0 {
		scale = 1
	}
	text.SetDPIScale(scale)
	b.norm.SetDPI(host.NewDPI(scale))
	if ds, ok := b.sink.(platform.DPISink); ok {
		ds.DPIChanged(scale)
	}
}

func (b *Binder) modifiers(depressed, latched, locked, group uint32) {
	if os.Getenv("WG_WL_KEY_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "wlkey: modifiers depressed=%#x latched=%#x locked=%#x group=%d\n",
			depressed, latched, locked, group)
	}
	if b.xkb != nil {
		b.xkb.UpdateMask(depressed, latched, locked, group)
	}
}

func (b *Binder) key(keycode, state uint32) {
	if os.Getenv("WG_WL_KEY_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "wlkey: key code=%d state=%d xkb=%v\n", keycode, state, b.xkb != nil)
	}
	pressed := state == 1
	repeat := false
	if pressed {
		repeat = b.pressedKeys[keycode]
		b.pressedKeys[keycode] = true
	} else {
		delete(b.pressedKeys, keycode)
	}
	if b.ti != nil && b.xkb != nil {
		ks := b.xkb.KeySym(keycode)
		st := ibusState(b.xkb.Shift(), b.xkb.Ctrl(), b.xkb.Alt(), b.xkb.Super())
		in := textinput.KeyInput{KeyVal: ks, KeyCode: keycode + xkbKeycodeOffset, State: st, Down: pressed}
		consumed := b.ti.Service().FilterKey(uintptr(b.win.surface.id), in)
		if os.Getenv("WG_WL_KEY_TRACE") != "" {
			fmt.Fprintf(os.Stderr, "wlkey: key code=%d ks=%#x st=%#x down=%v consumed=%v\n",
				keycode, ks, st, pressed, consumed)
		}
		if consumed {
			return
		}
	}
	kind := host.RawKeyUp
	if pressed {
		kind = host.RawKeyDown
	}
	var ks uint32
	var txt string
	if b.xkb != nil {
		ks = b.xkb.KeySym(keycode)
		if pressed {
			txt = b.keyText(ks, keycode)
		}
	}
	code, _ := keysymCode(ks)
	if pressed && txt != "" && b.xkb != nil && !b.xkb.Ctrl() && !b.xkb.Alt() {
		b.emit(host.RawEvent{Kind: kind, Key: code, Repeat: repeat},
			host.RawEvent{Kind: host.RawChar, Key: code, Text: txt})
		return
	}
	b.emit(host.RawEvent{Kind: kind, Key: code, Repeat: repeat})
}

// keyText 返回按键文本：死键/组合序列优先（libxkbcommon compose），
// 否则用 xkb state 的 UTF-8 结果。
func (b *Binder) keyText(keysym, keycode uint32) string {
	if b.compose != nil && (b.compose.Active() || isComposeKey(keysym)) {
		switch st, txt := b.compose.Feed(keysym); st {
		case linux.ComposeComposing:
			return ""
		case linux.ComposeComposed:
			return txt
		}
	}
	if b.xkb != nil {
		return b.xkb.KeyText(keycode)
	}
	return ""
}

// isComposeKey 判断死键/Multi_key（普通字符不进入 compose 状态机）。
func isComposeKey(ks uint32) bool {
	return (ks >= 0xfe50 && ks <= 0xfe93) || ks == 0xff20
}

// forwardKey 把输入法未消费的按键送回引擎键链（异步 IME 的
// ForwardKeyEvent 等价路径；不得再次进入 IME 过滤）。
func (b *Binder) forwardKey(in textinput.KeyInput) {
	if b.xkb == nil {
		return
	}
	keycode := in.KeyCode
	if keycode >= xkbKeycodeOffset {
		keycode -= xkbKeycodeOffset
	}
	kind := host.RawKeyUp
	if in.Down {
		kind = host.RawKeyDown
	}
	var txt string
	if in.Down {
		txt = b.xkb.KeyText(keycode)
	}
	code, _ := keysymCode(in.KeyVal)
	ctrl := in.State&(1<<2) != 0
	alt := in.State&(1<<3) != 0
	if in.Down && txt != "" && !ctrl && !alt {
		b.emit(host.RawEvent{Kind: kind, Key: code},
			host.RawEvent{Kind: host.RawChar, Key: code, Text: txt})
		return
	}
	b.emit(host.RawEvent{Kind: kind, Key: code})
}
func ibusState(shift, ctrl, alt, meta bool) uint32 {
	var st uint32
	if shift {
		st |= 1 << 0
	}
	if ctrl {
		st |= 1 << 2
	}
	if alt {
		st |= 1 << 3
	}
	if meta {
		st |= 1 << 6
	}
	return st
}

// keysymCode 常见 keysym → 语义键码（与 x11 壳同表；纯 Go 内核键映射）。
func keysymCode(ks uint32) (input.KeyCode, bool) {
	switch ks {
	case 0xff0d, 0xff8d:
		return input.CodeEnter, true
	case 0xff08:
		return input.CodeBackspace, true
	case 0xff09, 0xfe20:
		return input.CodeTab, true
	case 0xff1b:
		return input.CodeEscape, true
	case 0xff51:
		return input.CodeLeft, true
	case 0xff52:
		return input.CodeUp, true
	case 0xff53:
		return input.CodeRight, true
	case 0xff54:
		return input.CodeDown, true
	case 0xff50:
		return input.CodeHome, true
	case 0xff57:
		return input.CodeEnd, true
	case 0xff55:
		return input.CodePageUp, true
	case 0xff56:
		return input.CodePageDown, true
	case 0xff63:
		return input.CodeInsert, true
	case 0xffff:
		return input.CodeDelete, true
	case 0xffe1, 0xffe2:
		return input.CodeShift, true
	case 0xffe3, 0xffe4:
		return input.CodeControl, true
	case 0xffe9, 0xffea, 0xff7e:
		return input.CodeAlt, true
	case 0xffeb, 0xffec, 0xffe7, 0xffe8:
		return input.CodeMeta, true
	case 0xffe5:
		return input.CodeCapsLock, true
	}
	if ks >= 0xffbe && ks <= 0xffc9 { // F1..F12
		return input.CodeF1 + input.KeyCode(ks-0xffbe), true
	}
	if ks >= 'a' && ks <= 'z' {
		return input.CodeA + input.KeyCode(ks-'a'), true
	}
	if ks >= 'A' && ks <= 'Z' {
		return input.CodeA + input.KeyCode(ks-'A'), true
	}
	return input.CodeUnknown, false
}
