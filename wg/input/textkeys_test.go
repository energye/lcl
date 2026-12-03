package input

import "testing"

// TextKeyHandler 是 C28 的唯一落点。这里的单测不重复 diag 的链路断言，
// 只守"映射表本身"：一旦有人把 Tab 接成插制表符、把 Ctrl+A 接成插 'a'，
// 这里会直接红，不用等整条门禁。

func newKeyEditor(multi bool) (*TextEditor, *TextKeyHandler) {
	e := NewTextEditor(multi)
	return e, NewTextKeyHandler(e)
}

func TestKeyHandlerTextGoesToEditor(t *testing.T) {
	e, h := newKeyEditor(false)
	if !h.Handle(&KeyEvent{Text: "中"}) || e.Value().Text != "中" {
		t.Fatalf("文本未进入编辑模型: %q", e.Value().Text)
	}
}

func TestKeyHandlerControlCharsNeverEnterText(t *testing.T) {
	e, h := newKeyEditor(false)
	for _, s := range []string{"\b", "\t", "\r", "\x01"} {
		if !h.Handle(&KeyEvent{Text: s}) {
			t.Fatalf("%q 未被消费", s)
		}
	}
	if e.Value().Text != "" {
		t.Fatalf("控制字符进入了文本: %q", e.Value().Text)
	}
}

func TestKeyHandlerCtrlASelectsAll(t *testing.T) {
	e, h := newKeyEditor(false)
	e.SetValue(EditingValue{Text: "abcde", Selection: RangeAt(2)})
	if !h.Handle(&KeyEvent{Code: CodeA, Mods: ModControl}) {
		t.Fatal("Ctrl+A 未消费")
	}
	if r := e.Value().Selection; r.Start != 0 || r.End != 5 {
		t.Fatalf("选区 = %+v", r)
	}
	if e.Value().Text != "abcde" {
		t.Fatalf("Ctrl+A 改写了文本: %q", e.Value().Text)
	}
}

func TestKeyHandlerCtrlAltStaysSemantic(t *testing.T) {
	e, h := newKeyEditor(false)
	if h.Handle(&KeyEvent{Code: CodeS, Mods: ModAlt}) {
		t.Fatal("未实现的 Alt 组合不该被悄悄消费")
	}
	if e.Value().Text != "" {
		t.Fatal("快捷键污染了文本")
	}
}

func TestKeyHandlerBackspaceDeletesRune(t *testing.T) {
	e, h := newKeyEditor(false)
	e.SetValue(EditingValue{Text: "你中", Selection: RangeAt(2)})
	h.Handle(&KeyEvent{Code: CodeBackspace})
	if e.Value().Text != "你" {
		t.Fatalf("退格结果 = %q", e.Value().Text)
	}
}

func TestKeyHandlerEnterIsActionNotText(t *testing.T) {
	e, h := newKeyEditor(false)
	var got []Action
	e.OnAction = func(a Action) { got = append(got, a) }
	h.Handle(&KeyEvent{Code: CodeEnter})
	if e.Value().Text != "" {
		t.Fatalf("单行回车插入了文本: %q", e.Value().Text)
	}
	if len(got) != 1 || got[0] != ActionDone {
		t.Fatalf("动作 = %v", got)
	}
}

func TestKeyHandlerTabIsFocusNotText(t *testing.T) {
	e, h := newKeyEditor(true)
	var got []Action
	e.OnAction = func(a Action) { got = append(got, a) }
	h.Handle(&KeyEvent{Code: CodeTab})
	if e.Value().Text != "" {
		t.Fatalf("多行框的 Tab 也不该写字: %q", e.Value().Text)
	}
	if len(got) != 1 || got[0] != ActionNext {
		t.Fatalf("动作 = %v", got)
	}
}

func TestKeyHandlerOnActionCanTakeOver(t *testing.T) {
	e, h := newKeyEditor(true)
	h.OnAction = func(a Action, _ *KeyEvent) bool { return true } // 外层已处理
	var got []Action
	e.OnAction = func(a Action) { got = append(got, a) }
	h.Handle(&KeyEvent{Code: CodeEnter})
	if e.Value().Text != "" || len(got) != 0 {
		t.Fatalf("外层接管后仍执行了默认动作: %q %v", e.Value().Text, got)
	}
}

func TestKeyHandlerCtrlWordMovement(t *testing.T) {
	e, h := newKeyEditor(false)
	// "你好 world" 共 8 个 rune：末尾光标是 8，词 w 的起点是 3。
	e.SetValue(EditingValue{Text: "你好 world", Selection: RangeAt(8)})
	h.Handle(&KeyEvent{Code: CodeLeft, Mods: ModControl})
	if c := e.Value().Cursor(); c != 3 {
		t.Fatalf("Ctrl+← 光标 = %d，应为 3", c)
	}
	h.Handle(&KeyEvent{Code: CodeRight, Mods: ModControl})
	if c := e.Value().Cursor(); c != 8 {
		t.Fatalf("Ctrl+→ 光标 = %d，应为 8", c)
	}
}

// TestKeyHandlerKeyUpDoesNotEdit 锁定"按下/抬起只执行一次编辑动作"。
//
// 真窗里 WM_KEYDOWN 与 WM_KEYUP 都会分发到焦点节点；旧实现不区分 Kind，
// 方向键一次移动两格、Backspace 一次删两字。
func TestKeyHandlerKeyUpDoesNotEdit(t *testing.T) {
	e, h := newKeyEditor(false)
	e.SetValue(EditingValue{Text: "abc", Selection: RangeAt(3)})
	if !h.Handle(&KeyEvent{Kind: KeyUp, Code: CodeLeft}) {
		t.Fatal("抬起事件应消费，但不应执行编辑")
	}
	if got := e.Value().Selection.End; got != 3 {
		t.Fatalf("KeyUp 左移了光标：%d", got)
	}
	h.Handle(&KeyEvent{Kind: KeyUp, Code: CodeBackspace})
	if got := e.Value().Text; got != "abc" {
		t.Fatalf("KeyUp Backspace 删除了文本：%q", got)
	}
	h.Handle(&KeyEvent{Kind: KeyDown, Code: CodeLeft})
	if got := e.Value().Selection.End; got != 2 {
		t.Fatalf("KeyDown 左移应一格：%d", got)
	}
}

// keyEv 造按键（M1：选择扩展/剪贴板/撤销键位）。
func keyEv(k KeyKind, c KeyCode, m Modifiers) *KeyEvent {
	return &KeyEvent{Kind: k, Code: c, Mods: m}
}

func TestShiftExtendsSelection(t *testing.T) {
	e := NewTextEditor(false)
	e.InsertText("abcd")
	e.SetSelection(RangeAt(2))
	h := NewTextKeyHandler(e)
	if !h.Handle(keyEv(KeyDown, CodeRight, ModShift)) {
		t.Fatal("Shift+Right 应被消费")
	}
	if e.Value().Selection != RangeOf(2, 3) || e.Value().Text != "abcd" {
		t.Fatalf("Shift+Right sel=%v text=%q", e.Value().Selection, e.Value().Text)
	}
	h.Handle(keyEv(KeyDown, CodeRight, ModShift))
	h.Handle(keyEv(KeyDown, CodeLeft, ModShift|ModControl)) // 按词向左
	if e.Value().Text != "abcd" {
		t.Fatalf("扩展选择不应改文本: %q", e.Value().Text)
	}
	if e.Value().Selection.IsEmpty() {
		t.Fatal("扩展后应有选区")
	}
	// Shift+Home 扩到首。
	h.Handle(keyEv(KeyDown, CodeHome, ModShift))
	if e.Value().Selection.Start != 0 {
		t.Fatalf("Shift+Home sel=%v", e.Value().Selection)
	}
}

func TestUndoRedoKeys(t *testing.T) {
	e := NewTextEditor(false)
	h := NewTextKeyHandler(e)
	h.Handle(&KeyEvent{Kind: KeyDown, Text: "a"})
	h.Handle(&KeyEvent{Kind: KeyDown, Text: "b"})
	if e.Value().Text != "ab" {
		t.Fatalf("text=%q", e.Value().Text)
	}
	h.Handle(keyEv(KeyDown, CodeZ, ModControl))
	if e.Value().Text != "a" {
		t.Fatalf("Ctrl+Z 后 text=%q", e.Value().Text)
	}
	h.Handle(keyEv(KeyDown, CodeY, ModControl))
	if e.Value().Text != "ab" {
		t.Fatalf("Ctrl+Y 后 text=%q", e.Value().Text)
	}
	h.Handle(keyEv(KeyDown, CodeZ, ModControl))
	h.Handle(keyEv(KeyDown, CodeZ, ModControl|ModShift)) // Shift+Z 重做
	if e.Value().Text != "ab" {
		t.Fatalf("Ctrl+Shift+Z 后 text=%q", e.Value().Text)
	}
}

func TestClipboardKeys(t *testing.T) {
	e := NewTextEditor(false)
	clip := NewMemoryClipboard()
	e.Clipboard = clip
	h := NewTextKeyHandler(e)
	h.Handle(&KeyEvent{Kind: KeyDown, Text: "hello"})
	h.Handle(keyEv(KeyDown, CodeA, ModControl))
	h.Handle(keyEv(KeyDown, CodeC, ModControl))
	if txt, _ := clip.ReadText(); txt != "hello" {
		t.Fatalf("Ctrl+C 剪贴板=%q", txt)
	}
	h.Handle(keyEv(KeyDown, CodeX, ModControl))
	if e.Value().Text != "" {
		t.Fatalf("Ctrl+X 后 text=%q", e.Value().Text)
	}
	h.Handle(keyEv(KeyDown, CodeV, ModControl))
	if e.Value().Text != "hello" {
		t.Fatalf("Ctrl+V 后 text=%q", e.Value().Text)
	}
}

// Ctrl+方向仍走编辑语义（按词移动），不得被快捷键层拦截。
func TestCtrlArrowStillWordMove(t *testing.T) {
	e := NewTextEditor(false)
	e.InsertText("ab cd")
	e.SetSelection(RangeAt(5))
	h := NewTextKeyHandler(e)
	h.Handle(keyEv(KeyDown, CodeLeft, ModControl))
	if e.Value().Selection != RangeAt(3) {
		t.Fatalf("Ctrl+Left sel=%v", e.Value().Selection)
	}
	if !e.Value().Selection.IsEmpty() != false {
		t.Fatalf("普通移动不应产生选区: %v", e.Value().Selection)
	}
}
