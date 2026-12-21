//go:build linux

package x11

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

func (a *App) connThreadID() uintptr {
	// App.Run 锁定 OS 线程；NewApp 时记录的线程即 UI 线程。
	return a.uiTID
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

// Binder 把 X11 事件接到输入链路（Router/Normalizer 原样复用数据面）。
type Binder struct {
	win    *Window
	norm   *host.Normalizer
	router *host.Router
	sink   platform.EventSink
	wid    uint32

	presenter  *Presenter
	render     func()
	resizeHook func(w, h int)

	renderPending atomic.Bool
	captured      bool
	lastCur       platform.Cursor
	cursorSet     bool
	cursors       map[platform.Cursor]uint32

	uiTID    uintptr
	invokeMu sync.Mutex
	invokeQ  []func()

	// 窗口屏幕原点缓存（X11 Conn 属 UI 线程：IME worker 的候选定位
	// 只能读缓存，绝不能在后台发 TranslateCoordinates——会与呈现请求
	// 交叉回复序号导致窗口空白/卡死）。
	originMu sync.Mutex
	originX  int
	originY  int
	originOK bool

	// 平台化输入会话（IBus；每窗一个）。
	ti *linux.TextInputSession

	// 键盘重复/组合：pressedKeys 记录物理按下（XKB detectable auto-repeat
	// 开启后服务器只发重复 KeyPress，不再发 release+press 对）；compose 是
	// 死键/组合序列表（libxkbcommon，与 GTK3/Qt5 同源）。
	pressedKeys map[uint8]bool
	compose     *linux.Compose
}

func newBinder(w *Window, sink platform.EventSink) *Binder {
	text.SetPlatformInputs(text.PlatformInputs{
		UIFamily: w.Services().SystemUIFont(),
		DPIScale: w.Scale(),
	})
	text.Prewarm()
	norm := host.NewNormalizer(host.NewDPI(w.Scale()))
	r := host.NewRouter(norm, routerSink{sink})
	b := &Binder{win: w, norm: norm, router: r, sink: sink, wid: w.wid,
		uiTID: CurrentThreadID(), cursors: map[platform.Cursor]uint32{},
		pressedKeys: map[uint8]bool{}, compose: linux.NewCompose()}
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
	b.initCursors()
	b.attachTextInput()
	return b
}

// attachTextInput 装配 IBus 输入会话并交给容器。
func (b *Binder) attachTextInput() {
	m := b.win.Services().TextInput()
	if m == nil {
		return
	}
	b.refreshOrigin()
	host := linux.TextInputHost{
		ScaleFn: b.win.Scale,
		FrameFn: func() { b.sink.RequestFrame() },
		UIFn:    b.InvokeAsync,
		KeyFn:   b.forwardKey,
		Display: "x11:" + os.Getenv("DISPLAY"),
		OriginFn: func() (int, int, bool) {
			return b.cachedOrigin()
		},
	}
	ts, err := linux.AttachTextInput(uintptr(b.wid), m, host)
	if err != nil {
		trace("textinput attach: %v", err)
		return
	}
	b.ti = ts
	if s, ok := b.sink.(platform.TextInputSink); ok {
		s.SetTextInputSession(ts.Session())
	}
}

// refreshOrigin 在 UI 线程刷新窗口屏幕原点缓存（Configure/Map/Focus）。
func (b *Binder) refreshOrigin() {
	if !b.OnUIThread() {
		b.win.InvokeSync(b.refreshOrigin)
		return
	}
	x, y, ok := b.win.conn().WindowOrigin(b.wid)
	changed := false
	b.originMu.Lock()
	if ok {
		changed = !b.originOK || b.originX != x || b.originY != y
		b.originX, b.originY, b.originOK = x, y, true
	}
	b.originMu.Unlock()
	// 窗口移动/缩放后屏幕原点变化：重发 IME caret，候选窗跟随窗口。
	if changed && b.ti != nil {
		if sess := b.ti.Session(); sess != nil {
			sess.RefreshCaret()
		}
	}
}

// cachedOrigin 返回缓存的窗口屏幕原点（IME worker 安全读取）。
func (b *Binder) cachedOrigin() (int, int, bool) {
	b.originMu.Lock()
	defer b.originMu.Unlock()
	return b.originX, b.originY, b.originOK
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

// updateScale 应用整进程 DPI 变化（Xft.dpi → 引擎 DPISink）。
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

// initCursors 打开 cursor 字体并建立标准光标（XC_* 字形）。
func (b *Binder) initCursors() {
	c := b.win.conn()
	font := c.NewXID()
	if err := c.OpenFont(font, "cursor"); err != nil {
		return
	}
	// XC 字形编号（cursorfont.h）：left_ptr=68 hand2=60 xterm=152 crosshair=34
	// fleur=52 sb_h_double_arrow=108 sb_v_double_arrow=116 X_cursor=153
	shapes := map[platform.Cursor]uint16{
		platform.CursorDefault:    68,
		platform.CursorArrow:      68,
		platform.CursorPointer:    60,
		platform.CursorText:       152,
		platform.CursorCrosshair:  34,
		platform.CursorMove:       52,
		platform.CursorResizeEW:   108,
		platform.CursorResizeNS:   116,
		platform.CursorNotAllowed: 153,
	}
	for cur, glyph := range shapes {
		xid := c.NewXID()
		maskFont, maskChar := font, uint16(glyph+1)
		if maskChar >= 154 {
			// cursorfont 只有 154 个字形（XC_num_glyphs），X_cursor(153)
			// 的 mask 字形越界（BadValue）→ mask=None（实心字形）。
			maskFont, maskChar = 0, 0
		}
		if err := c.CreateGlyphCursor(xid, font, maskFont, glyph, maskChar, 0, 0xFFFFFF); err != nil {
			continue
		}
		b.cursors[cur] = xid
	}
}

// SetCursor 应用语义光标（变化才下发；CWCursor=0x4000）。
func (b *Binder) SetCursor(c platform.Cursor) {
	if b.cursorSet && b.lastCur == c {
		return
	}
	b.lastCur = c
	b.cursorSet = true
	xid, ok := b.cursors[c]
	if !ok {
		xid = b.cursors[platform.CursorDefault]
	}
	if xid != 0 {
		b.win.conn().ChangeWindowAttributes(b.wid, 0x4000, xid)
	}
}

// setCapture 设置/释放 X 指针捕获（XGrabPointer）。
func (b *Binder) setCapture(on bool) {
	if on == b.captured {
		return
	}
	if on {
		mask := uint16(MaskButtonPress | MaskButtonRelease | MaskPointerMotion | MaskEnterWindow | MaskLeaveWindow)
		b.win.conn().GrabPointer(b.wid, mask, false, 0)
	} else {
		b.win.conn().UngrabPointer()
	}
	b.captured = on
}

// mods 把 X 修饰位转为引擎修饰符（Shift1/Control4/Mod1(Alt)8/Mod4(Meta)0x40）。
func (b *Binder) mods(state uint16) input.Modifiers {
	return host.ModsFrom(state&0x1 != 0, state&0x4 != 0, state&0x8 != 0) |
		metaMod(state&0x40 != 0)
}

func metaMod(on bool) input.Modifiers {
	if on {
		return input.ModMeta
	}
	return 0
}

// handleEvent 把 X 事件解码为 RawEvent 并走 Normalizer。
func (b *Binder) handleEvent(ev Event) {
	mods := b.mods(ev.State)
	t := time.UnixMilli(int64(ev.Time))
	if ev.Time == 0 {
		t = time.Now()
	}
	emit := func(raws ...host.RawEvent) {
		for _, raw := range raws {
			if raw.Time.IsZero() {
				raw.Time = t
			}
			raw.Mods = mods
			b.emit(b.norm.Normalize(raw)...)
		}
	}
	switch ev.Type {
	case EvMotionNotify:
		var btns input.Buttons
		if ev.State&0x100 != 0 {
			btns |= input.ButtonLeft
		}
		if ev.State&0x200 != 0 {
			btns |= input.ButtonMiddle
		}
		if ev.State&0x400 != 0 {
			btns |= input.ButtonRight
		}
		emit(host.RawEvent{Kind: host.RawMove, X: int32(ev.EventX), Y: int32(ev.EventY), Buttons: btns})
	case EvButtonPress, EvButtonRelease:
		switch ev.Button {
		case 1, 2, 3:
			btn := 0
			if ev.Button == 2 {
				btn = 2
			} else if ev.Button == 3 {
				btn = 1
			}
			kind := host.RawDown
			if ev.Type == EvButtonRelease {
				kind = host.RawUp
			}
			emit(host.RawEvent{Kind: kind, X: int32(ev.EventX), Y: int32(ev.EventY), Button: btn})
			// OS 级捕获：按下抓、全抬放。
			if kind == host.RawDown {
				b.setCapture(true)
			} else if b.norm.Buttons() == 0 {
				b.setCapture(false)
			}
		case 4, 5, 6, 7:
			if ev.Type == EvButtonPress {
				switch ev.Button {
				case 4, 5:
					wheel := int32(120)
					if ev.Button == 5 {
						wheel = -120
					}
					emit(host.RawEvent{Kind: host.RawWheel, X: int32(ev.EventX), Y: int32(ev.EventY), Wheel: wheel})
				case 6, 7:
					// X 核心协议水平滚轮：6=左、7=右（GDK 同映射）。
					wx := int32(-120)
					if ev.Button == 7 {
						wx = 120
					}
					emit(host.RawEvent{Kind: host.RawWheel, X: int32(ev.EventX), Y: int32(ev.EventY), WheelX: wx})
				}
			}
		}
	case EvEnterNotify:
		emit(host.RawEvent{Kind: host.RawMove, X: int32(ev.EventX), Y: int32(ev.EventY)})
	case EvLeaveNotify:
		emit(host.RawEvent{Kind: host.RawLeave})
	case EvKeyPress, EvKeyRelease:
		if os.Getenv("WG_X11_KEY_TRACE") != "" {
			fmt.Fprintf(os.Stderr, "x11key: code=%d state=%#x type=%d\n", ev.Keycode, ev.State, ev.Type)
		}
		if b.ti != nil {
			ks := b.keySym(ev.Keycode, ev.State)
			in := textinput.KeyInput{KeyVal: ks, KeyCode: uint32(ev.Keycode), State: ibusState(ev.State), Down: ev.Type == EvKeyPress}
			if b.ti.Service().FilterKey(uintptr(b.wid), in) {
				return
			}
		}
		raw := host.RawEvent{}
		if ev.Type == EvKeyPress {
			raw.Kind = host.RawKeyDown
			// 可检测重复（XkbPerClientFlags）：同一物理键的连续 KeyPress
			// 即系统重复，归一化为 KeyRepeat 而不是新的 KeyDown。
			raw.Repeat = b.pressedKeys[ev.Keycode]
			b.pressedKeys[ev.Keycode] = true
		} else {
			raw.Kind = host.RawKeyUp
			delete(b.pressedKeys, ev.Keycode)
		}
		key, txt := b.keyOf(ev.Keycode, ev.State, ev.Type == EvKeyPress)
		if os.Getenv("WG_X11_KEY_TRACE") != "" {
			fmt.Fprintf(os.Stderr, "x11key: keycode=%d ks=%#x key=%d text=%q\n", ev.Keycode, b.rawKeysym(ev.Keycode, ev.State), key, txt)
		}
		raw.Key = key
		emit(raw)
		// 可打印字符走 RawChar 管线（Normalizer.char 产带 Text 的按键事件）。
		if ev.Type == EvKeyPress && txt != "" {
			emit(host.RawEvent{Kind: host.RawChar, Key: key, Text: txt})
		}
	case EvFocusOut:
		// 窗口失活只取消组合并释放捕获，保留引擎焦点：
		// 成熟框架语义=窗口回焦后原地继续输入（清焦点会让整个窗口
		// 像“卡死”，输入法源切换 Super+Space 的 FocusOut 即触发）。
		b.setCapture(false)
		if b.compose != nil {
			b.compose.Reset()
		}
		b.pressedKeys = map[uint8]bool{}
		if b.ti != nil {
			if svc := b.ti.Service(); svc != nil {
				svc.ResetComposition()
			}
		}
	}
}

func (b *Binder) emit(evs ...input.Event) {
	consumed := false
	for _, ev := range evs {
		if b.sink.PushEvent(ev) {
			consumed = true
		}
	}
	if consumed {
		b.sink.RequestFrame()
	}
}

// forwardKey 把输入法未消费的按键送回引擎键链（异步 IME 的
// ForwardKeyEvent 等价路径；不得再次进入 IME 过滤）。
func (b *Binder) forwardKey(in textinput.KeyInput) {
	keycode := uint8(in.KeyCode)
	var state uint16
	if in.State&(1<<0) != 0 {
		state |= 0x1 // Shift
	}
	if in.State&(1<<1) != 0 {
		state |= 0x2 // Lock
	}
	if in.State&(1<<2) != 0 {
		state |= 0x4 // Control
	}
	if in.State&(1<<3) != 0 {
		state |= 0x8 // Mod1
	}
	if in.State&(1<<6) != 0 {
		state |= 0x40 // Mod4
	}
	kind := host.RawKeyUp
	if in.Down {
		kind = host.RawKeyDown
	}
	key, txt := b.keyOf(keycode, state, in.Down)
	mods := b.mods(state)
	t := time.Now()
	raws := []host.RawEvent{{Kind: kind, Key: key, Time: t, Mods: mods}}
	if in.Down && txt != "" {
		raws = append(raws, host.RawEvent{Kind: host.RawChar, Key: key, Text: txt, Time: t, Mods: mods})
	}
	for _, raw := range raws {
		b.emit(b.norm.Normalize(raw)...)
	}
}

// keySym 返回 (keycode,state,组) 的 X keysym（XKB 类型/级别；无 XKB 时
// 回退核心映射 level 0/1）。
func (b *Binder) keySym(keycode uint8, state uint16) uint32 {
	return b.rawKeysym(keycode, state)
}

// rawKeysym 按 XKB 键映射取 keysym（组 = 核心 state 位 13-14）。
func (b *Binder) rawKeysym(keycode uint8, state uint16) uint32 {
	a := b.win.app
	group := int((state >> 13) & 0x3)
	a.mu.Lock()
	xm := a.xkb
	syms := a.keymap[keycode]
	a.mu.Unlock()
	if xm != nil {
		if ks := xm.keySym(keycode, state, group); ks != 0 {
			return ks
		}
	}
	if len(syms) == 0 {
		return 0
	}
	idx := 0
	if state&0x1 != 0 && len(syms) > 1 {
		idx = 1
	}
	ks := syms[idx]
	if ks == 0 {
		ks = syms[0]
	}
	// 核心映射回退的 CapsLock 语义（XKB ALPHABETIC 同效果）：Lock 把
	// 小写字母提升为大写；Shift+Lock 仍为大写。
	if state&0x2 != 0 && ks >= 'a' && ks <= 'z' {
		ks -= 'a' - 'A'
	}
	return ks
}

// ibusState 把 X11 修饰位映射到 IBusModifierType。
func ibusState(state uint16) uint32 {
	var st uint32
	if state&0x1 != 0 {
		st |= 1 << 0 // Shift
	}
	if state&0x4 != 0 {
		st |= 1 << 2 // Control
	}
	if state&0x8 != 0 {
		st |= 1 << 3 // Mod1
	}
	if state&0x40 != 0 {
		st |= 1 << 6 // Mod4
	}
	if state&0x2 != 0 {
		st |= 1 << 1 // Lock
	}
	return st
}

// keyOf 把 (keycode,state) 映射为语义键码与可打印文本。
//
// 文本来源：XKB 类型/级别 keysym → libxkbcommon Compose（死键）→ UTF-8；
// Ctrl/Alt 组合只产语义键码不产文本（快捷键语义，Normalizer 同口径）。
func (b *Binder) keyOf(keycode uint8, state uint16, press bool) (input.KeyCode, string) {
	ks := b.rawKeysym(keycode, state)
	if ks == 0 {
		return input.CodeUnknown, ""
	}
	if code, ok := keysymCode(ks); ok {
		return code, ""
	}
	if !press {
		return input.CodeUnknown, ""
	}
	if b.compose != nil && (b.compose.Active() || isComposeKey(ks)) {
		switch st, txt := b.compose.Feed(ks); st {
		case linux.ComposeComposing:
			return input.CodeUnknown, ""
		case linux.ComposeComposed:
			if state&0x4 != 0 || state&0x8 != 0 {
				return input.CodeUnknown, ""
			}
			return input.CodeUnknown, txt
		}
	}
	txt := linux.KeysymText(ks)
	if txt == "" {
		return input.CodeUnknown, ""
	}
	if state&0x4 != 0 || state&0x8 != 0 { // Ctrl/Alt 组合不产文本
		return asciiKeyCode(ks), ""
	}
	return input.CodeUnknown, txt
}

// isComposeKey 判断死键/Multi_key（只有这些键进入 compose 状态机；
// 普通字符先喂 compose 会被“某序列前缀”误吞，GTK 同样只对死键处理）。
func isComposeKey(ks uint32) bool {
	return (ks >= 0xfe50 && ks <= 0xfe93) || ks == 0xff20
}

// asciiKeyCode 把 US 布局键位映射为语义键码（Ctrl 快捷键用；普通文本
// 走 RawChar 管线）。
func asciiKeyCode(ks uint32) input.KeyCode {
	switch {
	case ks >= 'a' && ks <= 'z':
		return input.CodeA + input.KeyCode(ks-'a')
	case ks >= 'A' && ks <= 'Z':
		return input.CodeA + input.KeyCode(ks-'A')
	case ks >= '0' && ks <= '9':
		return input.Code0 + input.KeyCode(ks-'0')
	}
	switch ks {
	case ' ':
		return input.CodeSpace
	case '-':
		return input.CodeMinus
	case '=':
		return input.CodeEqual
	case '[':
		return input.CodeBracketLeft
	case ']':
		return input.CodeBracketRight
	case '\\':
		return input.CodeBackslash
	case ';':
		return input.CodeSemicolon
	case '\'':
		return input.CodeQuote
	case ',':
		return input.CodeComma
	case '.':
		return input.CodePeriod
	case '/':
		return input.CodeSlash
	case '`':
		return input.CodeBackquote
	}
	return input.CodeUnknown
}

// keysymCode 常见功能键 keysym → 语义键码。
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
	if ks >= 0xffb0 && ks <= 0xffb9 { // KP_0..KP_9
		return input.Code0 + input.KeyCode(ks-0xffb0), true
	}
	switch ks {
	case 0xffab:
		return input.CodeNumpadAdd, true
	case 0xffad:
		return input.CodeNumpadSub, true
	case 0xffaa:
		return input.CodeNumpadMul, true
	case 0xffaf:
		return input.CodeNumpadDiv, true
	case 0xffae:
		return input.CodeNumpadDecimal, true
	}
	return input.CodeUnknown, false
}
