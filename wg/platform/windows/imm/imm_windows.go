//go:build windows

package imm

import (
	"fmt"
	"math"
	"os"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

const (
	wmImeStartComposition = 0x010D
	wmImeEndComposition   = 0x010E
	wmImeComposition      = 0x010F
	wmImeSetContext       = 0x0281

	wmMove       = 0x0003
	wmSize       = 0x0005
	wmDpiChanged = 0x02E0

	gcsCompReadStr = 0x0001
	gcsCompStr     = 0x0008
	gcsResultStr   = 0x0800

	cfsPoint         = 0x0002
	cfsForcePosition = 0x0020
	cfsCandidatePos  = 0x0040
	cfsExclude       = 0x0080
)

var (
	imm32 = syscall.NewLazyDLL("imm32.dll")

	procImmGetContext            = imm32.NewProc("ImmGetContext")
	procImmReleaseContext        = imm32.NewProc("ImmReleaseContext")
	procImmGetCompositionStringW = imm32.NewProc("ImmGetCompositionStringW")
	procImmSetCompositionWindow  = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow    = imm32.NewProc("ImmSetCandidateWindow")
	procImmAssociateContext      = imm32.NewProc("ImmAssociateContext")
)

// assocIME 关联/摘除窗口的输入法上下文（测试可替换）。
// ImmAssociateContext(hwnd, 0) 返回旧 HIMC；传回旧值即恢复。
var assocIME = func(hwnd, himc uintptr) uintptr {
	r, _, _ := procImmAssociateContext.Call(hwnd, himc)
	return r
}

type point struct{ X, Y int32 }

type rect32 struct{ Left, Top, Right, Bottom int32 }

type compositionForm struct {
	style      uint32
	currentPos point
	area       rect32
}

type candidateForm struct {
	index      uint32
	style      uint32
	currentPos point
	area       rect32
}

// Method 是 IMM32 后端。
type Method struct {
	mu       sync.Mutex
	host     textinput.Host
	bindings map[uintptr]*binding
	started  bool
}

// New 返回 textinput.Method（引擎按接口持有）。
func New() textinput.Method { return NewMethod() }

// NewMethod 返回具体类型（测试用）。
func NewMethod() *Method { return &Method{bindings: map[uintptr]*binding{}} }

// Start 实现 textinput.Method。
func (m *Method) Start(host textinput.Host) error {
	m.mu.Lock()
	m.host, m.started = host, true
	m.mu.Unlock()
	return nil
}

// Prewarm 复用包级启动期预激活（幂等；首窗创建前调用有效）。
// Prewarm 方法级为空：启动期预激活走 windows.Prewarm（首窗创建之前，
// R0 时机契约），由宿主程序在 lcl.Init 前调用。
func (m *Method) Prewarm() error { return nil }

// Attach 实现 textinput.Method。
func (m *Method) Attach(winID uintptr) (textinput.Binding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.bindings[winID]; b != nil {
		return b, nil
	}
	b := &binding{m: m, winID: winID}
	if m.bindings == nil {
		m.bindings = map[uintptr]*binding{}
	}
	m.bindings[winID] = b
	return b, nil
}

// Stop 实现 textinput.Method。
func (m *Method) Stop() {
	m.mu.Lock()
	m.bindings = map[uintptr]*binding{}
	m.started = false
	m.mu.Unlock()
}

func (m *Method) binding(winID uintptr) *binding {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bindings[winID]
}

func (m *Method) scale(winID uintptr) float32 {
	m.mu.Lock()
	h := m.host
	m.mu.Unlock()
	if h == nil {
		return 1
	}
	if s := h.Scale(winID); s > 0 {
		return s
	}
	return 1
}

// HandleMessage 实现 textinput.MessageHandler（返回 false：IME 消息必须继续给 DefWindowProc）。
// Composing 实现 textinput.CompositionState。
func (m *Method) Composing(winID uintptr) bool {
	b := m.binding(winID)
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.comp.active
}

func (m *Method) HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool {
	b := m.binding(winID)
	if b == nil {
		return false
	}
	switch msg {
	case wmImeStartComposition:
		b.start()
	case wmImeComposition:
		b.composition(uint32(lParam))
	case wmImeEndComposition:
		b.end()
	case wmImeSetContext:
		b.reposition(true)
	case wmMove, wmSize, wmDpiChanged:
		// 窗口移动/改尺寸/DPI 变化：组合窗/候选窗按客户区坐标摆位，
		// 不重发会停在旧屏幕位置（候选窗跨屏不跟随）。
		b.reposition(true)
	}
	return false
}

// HandleMessageAfterDefault 实现 textinput.PostMessageHandler。
//
// 组合窗/候选窗必须在 DefWindowProc 之后重摆：默认处理会重置 IME 窗口位置
// （canvas_ime 的实测结论）。
func (m *Method) HandleMessageAfterDefault(winID uintptr, msg uint32, wParam, lParam uintptr) {
	b := m.binding(winID)
	if b == nil {
		return
	}
	switch msg {
	case wmImeStartComposition, wmImeSetContext:
		b.reposition(true)
	case wmImeComposition:
		b.reposition(false)
	}
}

// binding 是单窗口的 IMM 会话。
//
// 锁口径：mu 只保护组合状态且**绝不跨 Client 调用持有**——
// 组合回调会同步触发 Client 编辑（SetComposingRegion → 控件刷新 → 会话
// SetCaret 重入本绑定），持有 mu 再进 SetCaret 会自死锁（Win7 真机
// `all goroutines asleep` 栈实证）。caret/lastPx 仅 UI 线程访问，
// SetCaret/reposition 因此天然可重入。
type binding struct {
	m     *Method
	winID uintptr

	mu     sync.Mutex
	client textinput.Client
	typ    textinput.InputType
	comp   compState

	caret    geom.Rect // DIP，仅 UI 线程
	caretOK  bool
	lastPx   geom.Rect
	lastPxOK bool

	// 密码（敏感类型）IME 禁用状态：imeOff 时已把窗口 HIMC 摘除，
	// savedHimc 是摘除前的旧句柄（恢复用）。
	imeOff    bool
	savedHimc uintptr
}

type compState struct {
	active   bool
	first    bool
	text     string
	start    int32
	replaced string
}

func (b *binding) snapshot() (textinput.Client, textinput.InputType) {
	b.mu.Lock()
	c, t := b.client, b.typ
	b.mu.Unlock()
	return c, t
}

// Focus 实现 textinput.Binding。
//
// 密码等敏感类型按契约禁用 IME：ImmAssociateContext(hwnd,0) 摘除输入法
// 上下文（按键直通引擎、不再组合/弹候选）；切回普通类型或失焦时还原
// 旧 HIMC。仅忽略组合串是不够的——Win7 原生 IME 仍会吞键并以中文上屏。
func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	b.mu.Lock()
	b.client, b.typ = c, t
	b.comp = compState{}
	b.mu.Unlock()
	if t.Sensitive() {
		b.imeDisable()
	} else {
		b.imeRestore()
	}
	return nil
}

// Blur 实现 textinput.Binding（取消，不提交；组合串由 Service 负责取消）。
func (b *binding) Blur() {
	// 失焦/失活先提交当前预编辑（与 TSF 同一语义）。
	if c, _ := b.snapshot(); c != nil {
		textinput.CommitCompositionIfAny(c)
	}
	b.mu.Lock()
	b.comp = compState{}
	b.mu.Unlock()
	b.imeRestore()
}

// imeDisable 摘除窗口输入法上下文（敏感类型聚焦）。
func (b *binding) imeDisable() {
	b.mu.Lock()
	if b.imeOff {
		b.mu.Unlock()
		return
	}
	b.imeOff = true
	b.mu.Unlock()
	prev := assocIME(b.winID, 0)
	b.mu.Lock()
	b.savedHimc = prev
	b.mu.Unlock()
	tracef("sensitive ime_off prev=%x", prev)
}

// imeRestore 还原输入法上下文（敏感类型离开时）。
func (b *binding) imeRestore() {
	b.mu.Lock()
	off, saved := b.imeOff, b.savedHimc
	b.imeOff, b.savedHimc = false, 0
	b.mu.Unlock()
	if !off {
		return
	}
	assocIME(b.winID, saved)
	tracef("ime_restore himc=%x", saved)
}

// SetCaret 实现 textinput.Binding（DIP → 像素后摆位）。
//
// 可能从组合回调内重入（Client 同步编辑 → 会话推送光标）：
// 不持锁、只写 UI 线程字段再重摆，天然可重入。
func (b *binding) SetCaret(r geom.Rect) {
	b.caret, b.caretOK = r, true
	b.reposition(false)
}

// Detach 实现 textinput.Binding。
func (b *binding) Detach() {
	b.mu.Lock()
	b.client = nil
	b.comp = compState{}
	b.mu.Unlock()
	b.imeRestore()
}

// ── 组合状态机（与 canvas_ime 语义一致；回调外调 Client） ─────────────

func (b *binding) start() {
	c, typ := b.snapshot()
	if c == nil || typ.Sensitive() {
		return
	}
	v := c.Value()
	b.mu.Lock()
	b.comp = compState{active: true, first: true, start: v.Selection.Start}
	b.mu.Unlock()
	tracef("start %d", v.Selection.Start)
}

func (b *binding) composition(flags uint32) {
	h := context(b.winID)
	if h == 0 {
		return
	}
	defer release(b.winID, h)
	// 上屏语义与 canvas_ime（Win7 验证过的基线）一致：结果串**只观测**
	// 不插入——文本由系统随后补发的 WM_CHAR 流落到编辑模型。自己提交结果
	// 再抑制 WM_CHAR 在 Win7 的原生 IME 上会出现"提交一次 + 补发再插一次"
	// （真机表现："nihao" → "你好你好"）；且结果串与组合串可能同帧到达，
	// 同帧的 COMPSTR 必须跳过，否则结果后又把预编辑塞回去。
	if flags&gcsResultStr != 0 {
		b.result(compString(h, gcsResultStr))
		return
	}
	if flags&(gcsCompStr|gcsCompReadStr) != 0 {
		b.update(compString(h, gcsCompStr))
	}
}

func (b *binding) update(text string) {
	c, typ := b.snapshot()
	if c == nil || typ.Sensitive() {
		return
	}
	b.mu.Lock()
	comp := b.comp
	b.mu.Unlock()
	v := c.Value()
	if !comp.active {
		comp = compState{active: true, first: true, start: v.Selection.Start}
	}
	start := comp.start
	end := start + runeLen(comp.text)
	if comp.first && comp.text == "" {
		if !v.Selection.IsEmpty() {
			sel := v.Selection.Clamp(v.Len())
			start, end = sel.Start, sel.End
			runes := []rune(v.Text)
			comp.replaced = string(runes[sel.Start:sel.End])
		}
	}
	r := textinput.RangeOf(start, end).Clamp(v.Len())
	c.SetComposingRegion(r, text, textinput.UnderlineStyle) // 可能重入 SetCaret（见 binding 注释）
	nv := c.Value()
	b.mu.Lock()
	b.comp = compState{
		active:   true,
		first:    false,
		text:     text,
		start:    nv.Composing.Start,
		replaced: comp.replaced,
	}
	b.mu.Unlock()
	tracef("update %q -> %q", text, nv.Text)
}

// result 处理结果串：撤掉预编辑、复位组合状态（文本由系统 WM_CHAR 上屏）。
func (b *binding) result(s string) {
	c, typ := b.snapshot()
	b.mu.Lock()
	comp := b.comp
	b.comp = compState{}
	b.mu.Unlock()
	if c == nil || typ.Sensitive() {
		return
	}
	if comp.active {
		// 预编辑是临时文本，撤掉等系统字符落定；选区替换由结果字符完成，
		// 不还原被替换内容（与提交语义一致）。
		c.CancelComposing()
	}
	tracef("result %q (由系统 WM_CHAR 上屏)", s)
}

func (b *binding) end() {
	c, _ := b.snapshot()
	b.mu.Lock()
	comp := b.comp
	b.comp = compState{}
	b.mu.Unlock()
	if c == nil || !comp.active {
		return
	}
	if comp.text != "" {
		c.CancelComposing()
	}
	if comp.replaced != "" {
		c.InsertText(comp.replaced)
	}
	tracef("end -> %q", c.Value().Text)
}

// ── 组合窗/候选窗摆位（DefWindowProc 之后压制） ─────────────────────
//
// 坐标是窗口客户区像素（ImmSet* 的约定）。候选窗放在光标矩形正下方并
// 用 CFS_EXCLUDE 排除光标行，跨屏跟随依赖 WM_MOVE/DPI 变化的重发。
func (b *binding) reposition(force bool) {
	c, _ := b.snapshot()
	caret, ok := b.caret, b.caretOK
	scale := b.m.scale(b.winID)
	px := caret
	if scale != 1 {
		px = geom.RectXYWH(caret.Min.X*scale, caret.Min.Y*scale, caret.W()*scale, caret.H()*scale)
	}
	if !force && b.lastPxOK && b.lastPx == px {
		return
	}
	b.lastPx, b.lastPxOK = px, true
	if c == nil || !ok {
		return
	}
	h := context(b.winID)
	if h == 0 {
		return
	}
	defer release(b.winID, h)
	pt := point{X: int32(math.Round(float64(px.Min.X))), Y: int32(math.Round(float64(px.Min.Y)))}
	caretPx := rect32{
		Left:   int32(math.Floor(float64(px.Min.X))),
		Top:    int32(math.Floor(float64(px.Min.Y))),
		Right:  int32(math.Ceil(float64(px.Max.X))),
		Bottom: int32(math.Ceil(float64(px.Max.Y))),
	}
	if caretPx.Right <= caretPx.Left {
		caretPx.Right = caretPx.Left + 2
	}
	if caretPx.Bottom <= caretPx.Top {
		caretPx.Bottom = caretPx.Top + 16
	}
	cf := compositionForm{
		style:      cfsPoint | cfsForcePosition,
		currentPos: pt,
		area:       caretPx,
	}
	procImmSetCompositionWindow.Call(h, uintptr(unsafe.Pointer(&cf)))
	candPos := point{X: pt.X, Y: caretPx.Bottom + 2}
	cand := candidateForm{
		style:      cfsCandidatePos | cfsExclude,
		currentPos: candPos,
		area:       caretPx,
	}
	procImmSetCandidateWindow.Call(h, uintptr(unsafe.Pointer(&cand)))
}

// ── 平台读取 ────────────────────────────────────────────────────────

func context(hwnd uintptr) uintptr {
	h, _, _ := procImmGetContext.Call(hwnd)
	return h
}

func release(hwnd, h uintptr) {
	if h != 0 {
		procImmReleaseContext.Call(hwnd, h)
	}
}

func runeLen(s string) int32 { return int32(utf8.RuneCountInString(s)) }

func compString(h uintptr, flag uint32) string {
	n, _, _ := procImmGetCompositionStringW.Call(h, uintptr(flag), 0, 0)
	if int32(n) <= 0 {
		return ""
	}
	units := make([]uint16, int(n)/2)
	p, _, _ := procImmGetCompositionStringW.Call(h, uintptr(flag), uintptr(unsafe.Pointer(&units[0])), n)
	if int32(p) <= 0 {
		return ""
	}
	return string(utf16.Decode(units[:int(p)/2]))
}

// ── 诊断（WG_TEXTINPUT_TRACE=文件路径） ─────────────────────────────

var (
	traceOnce sync.Once
	traceFile *os.File
)

func tracef(format string, args ...any) {
	traceOnce.Do(func() {
		p := os.Getenv("WG_TEXTINPUT_TRACE")
		if p == "" {
			return
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
		if err == nil {
			traceFile = f
		}
	})
	if traceFile == nil {
		return
	}
	fmt.Fprintf(traceFile, "%d ", time.Now().UnixMicro())
	fmt.Fprintf(traceFile, format, args...)
	fmt.Fprintln(traceFile)
}
