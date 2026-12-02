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
	wmKeyDown    = 0x0100
	wmSysKeyDown = 0x0104

	wmImeStartComposition = 0x010D
	wmImeEndComposition   = 0x010E
	wmImeComposition      = 0x010F
	wmImeSetContext       = 0x0281

	gcsCompReadStr = 0x0001
	gcsCompStr     = 0x0008
	gcsCursorPos   = 0x0080
	gcsResultStr   = 0x0800

	cfsPoint         = 0x0002
	cfsForcePosition = 0x0020
	cfsCandidatePos  = 0x0040
)

var (
	imm32 = syscall.NewLazyDLL("imm32.dll")

	procImmGetContext            = imm32.NewProc("ImmGetContext")
	procImmReleaseContext        = imm32.NewProc("ImmReleaseContext")
	procImmGetCompositionStringW = imm32.NewProc("ImmGetCompositionStringW")
	procImmSetCompositionWindow  = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow    = imm32.NewProc("ImmSetCandidateWindow")
)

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
func (m *Method) Prewarm() error { return textinput.Prewarm() }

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
func (m *Method) HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool {
	b := m.binding(winID)
	if b == nil {
		return false
	}
	switch msg {
	case wmKeyDown, wmSysKeyDown:
		b.clearSuppressed()
	case wmImeStartComposition:
		b.start()
	case wmImeComposition:
		b.composition(uint32(lParam))
	case wmImeEndComposition:
		b.end()
	case wmImeSetContext:
		b.reposition(true)
	}
	return false
}

// HandleMessageAfterDefault 实现 textinput.PostMessageHandler。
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

// TakeCommitChar 实现 textinput.CommitCharSuppressor。
func (m *Method) TakeCommitChar(winID uintptr, code uint16) bool {
	if b := m.binding(winID); b != nil {
		return b.takeCommitChar(code)
	}
	return false
}

// ClearSuppressed 实现 textinput.CommitCharSuppressor。
func (m *Method) ClearSuppressed(winID uintptr) {
	if b := m.binding(winID); b != nil {
		b.clearSuppressed()
	}
}

// binding 是单窗口的 IMM 会话。
type binding struct {
	m     *Method
	winID uintptr

	mu       sync.Mutex
	client   textinput.Client
	typ      textinput.InputType
	caret    geom.Rect // DIP
	caretOK  bool
	lastPx   geom.Rect
	lastPxOK bool
	comp     compState
	suppress []uint16
}

type compState struct {
	active   bool
	first    bool
	text     string
	start    int32
	cursor   int32
	replaced string
}

// Focus 实现 textinput.Binding。
func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	b.mu.Lock()
	b.client, b.typ = c, t
	b.comp = compState{}
	b.mu.Unlock()
	return nil
}

// Blur 实现 textinput.Binding（取消，不提交；组合串由 Service 负责取消）。
func (b *binding) Blur() {
	b.mu.Lock()
	b.comp = compState{}
	b.suppress = nil
	b.mu.Unlock()
}

// SetCaret 实现 textinput.Binding（DIP → 像素后摆位）。
func (b *binding) SetCaret(r geom.Rect) {
	b.mu.Lock()
	b.caret, b.caretOK = r, true
	b.mu.Unlock()
	b.reposition(false)
}

// Detach 实现 textinput.Binding。
func (b *binding) Detach() {
	b.mu.Lock()
	b.client = nil
	b.comp = compState{}
	b.suppress = nil
	b.mu.Unlock()
}

// ── 组合状态机（与旧 IMEBridge 语义对齐） ─────────────────────────────

func (b *binding) start() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client == nil || b.typ.Sensitive() {
		return
	}
	v := b.client.Value()
	b.comp = compState{active: true, first: true, start: v.Selection.Start}
	b.suppress = nil // 新组合开始：旧的补发序列结束
	tracef("start %d", v.Selection.Start)
}

func (b *binding) composition(flags uint32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client == nil || b.typ.Sensitive() {
		return
	}
	h := context(b.winID)
	if h == 0 {
		return
	}
	defer release(b.winID, h)
	if flags&gcsResultStr != 0 {
		if s := compString(h, gcsResultStr); s != "" {
			b.commitLocked(s)
		}
	}
	if flags&(gcsCompStr|gcsCompReadStr) != 0 {
		b.updateLocked(compString(h, gcsCompStr), cursorPos(h))
	}
}

func (b *binding) updateLocked(text string, cursor int32) {
	if b.client == nil || b.typ.Sensitive() {
		return
	}
	c := b.client
	v := c.Value()
	b.suppress = nil // 组合更新开始：上一次上屏的补发序列结束
	if !b.comp.active {
		b.comp = compState{active: true, first: true, start: v.Selection.Start}
	}
	start := b.comp.start
	end := start + runeLen(b.comp.text)
	if b.comp.first && b.comp.text == "" {
		if !v.Selection.IsEmpty() {
			sel := v.Selection.Clamp(v.Len())
			start, end = sel.Start, sel.End
			runes := []rune(v.Text)
			b.comp.replaced = string(runes[sel.Start:sel.End])
		}
	}
	r := textinput.RangeOf(start, end).Clamp(v.Len())
	c.SetComposingRegion(r, text, textinput.UnderlineStyle)
	nv := c.Value()
	b.comp.active = true
	b.comp.first = false
	b.comp.text = text
	b.comp.cursor = cursor
	b.comp.start = nv.Composing.Start
	tracef("update %q -> %q", text, nv.Text)
}

func (b *binding) commitLocked(text string) {
	if b.client == nil || b.typ.Sensitive() {
		return
	}
	c := b.client
	c.CommitComposing(text)
	b.setSuppressed(text)
	b.comp = compState{}
	tracef("commit %q -> %q", text, c.Value().Text)
}

func (b *binding) end() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client == nil {
		return
	}
	if b.comp.active {
		if b.comp.text != "" {
			b.client.CancelComposing()
		}
		if b.comp.replaced != "" {
			b.client.InsertText(b.comp.replaced)
		}
		tracef("end -> %q", b.client.Value().Text)
	}
	b.comp = compState{}
}

// ── WM_CHAR 补发抑制 ────────────────────────────────────────────────

func (b *binding) setSuppressed(s string) {
	b.suppress = utf16.Encode([]rune(s))
}

func (b *binding) takeCommitChar(code uint16) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.suppress) == 0 {
		return false
	}
	if b.suppress[0] == code {
		b.suppress = b.suppress[1:]
		tracef("suppress %04X", code)
		return true
	}
	tracef("suppress_miss %04X", code)
	b.suppress = nil
	return false
}

func (b *binding) clearSuppressed() {
	b.mu.Lock()
	b.suppress = nil
	b.mu.Unlock()
}

// ── 组合窗/候选窗摆位（DefWindowProc 之后压制） ─────────────────────

func (b *binding) reposition(force bool) {
	b.mu.Lock()
	c := b.client
	caret, ok := b.caret, b.caretOK
	scale := b.m.scale(b.winID)
	px := caret
	if scale != 1 {
		px = geom.RectXYWH(caret.Min.X*scale, caret.Min.Y*scale, caret.W()*scale, caret.H()*scale)
	}
	if !force && b.lastPxOK && b.lastPx == px {
		b.mu.Unlock()
		return
	}
	b.lastPx, b.lastPxOK = px, true
	b.mu.Unlock()
	if c == nil || !ok {
		return
	}
	h := context(b.winID)
	if h == 0 {
		return
	}
	defer release(b.winID, h)
	pt := point{X: int32(math.Round(float64(px.Min.X))), Y: int32(math.Round(float64(px.Min.Y)))}
	cf := compositionForm{
		style:      cfsPoint | cfsForcePosition,
		currentPos: pt,
		area:       rect32{Left: pt.X, Top: pt.Y, Right: pt.X + 200, Bottom: pt.Y + 28},
	}
	procImmSetCompositionWindow.Call(h, uintptr(unsafe.Pointer(&cf)))
	candPos := point{X: pt.X, Y: pt.Y + 20}
	cand := candidateForm{
		style:      cfsCandidatePos,
		currentPos: candPos,
		area:       rect32{Left: candPos.X, Top: candPos.Y, Right: candPos.X + 320, Bottom: candPos.Y + 160},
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

func cursorPos(h uintptr) int32 {
	n, _, _ := procImmGetCompositionStringW.Call(h, gcsCursorPos, 0, 0)
	return int32(n)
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
