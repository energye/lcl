package input

import "testing"

// m1Editor 造编辑器并注入内存剪贴板（M1 编辑命令/剪贴板测试）。
func m1Editor(multiline bool) (*TextEditor, Clipboard) {
	clip := NewMemoryClipboard()
	e := NewTextEditor(multiline)
	e.Clipboard = clip
	return e, clip
}

func TestRedoStack(t *testing.T) {
	e, _ := m1Editor(false)
	e.InsertText("ab")
	e.InsertText("c")
	if !e.Undo() {
		t.Fatal("undo 应成功")
	}
	if got := e.Value().Text; got != "ab" {
		t.Fatalf("undo 后 text=%q", got)
	}
	if !e.Redo() {
		t.Fatal("redo 应成功")
	}
	if got := e.Value().Text; got != "abc" {
		t.Fatalf("redo 后 text=%q", got)
	}
	// 新编辑必须清空重做栈（标准编辑语义）。
	e.Undo()
	e.InsertText("x")
	if e.Redo() {
		t.Fatal("新编辑后 redo 应失效")
	}
	if got := e.Value().Text; got != "abx" {
		t.Fatalf("text=%q", got)
	}
	if e.stats.Redos == 0 || e.stats.Undos < 2 {
		t.Fatalf("stats undos=%d redos=%d", e.stats.Undos, e.stats.Redos)
	}
}

func TestCopyCutPaste(t *testing.T) {
	e, clip := m1Editor(false)
	e.InsertText("hello world")
	e.SetSelection(RangeOf(0, 5))
	if !e.Copy() {
		t.Fatal("copy 应成功")
	}
	if txt, _ := clip.ReadText(); txt != "hello" {
		t.Fatalf("剪贴板=%q", txt)
	}
	if got := e.Value().Text; got != "hello world" {
		t.Fatalf("copy 不应改文本: %q", got)
	}
	if !e.Cut() {
		t.Fatal("cut 应成功")
	}
	if got := e.Value().Text; got != " world" {
		t.Fatalf("cut 后 text=%q", got)
	}
	if txt, _ := clip.ReadText(); txt != "hello" {
		t.Fatalf("cut 写入剪贴板=%q", txt)
	}
	if !e.Undo() || e.Value().Text != "hello world" {
		t.Fatal("cut 应可撤销")
	}
	// 无选区：copy/cut 不动作。
	e.SetSelection(RangeAt(0))
	if e.Copy() || e.Cut() {
		t.Fatal("无选区不应复制/剪切")
	}
	// 粘贴替换选区。
	e.SetSelection(RangeOf(6, 11)) // "world"
	if !e.Paste() {
		t.Fatal("paste 应成功")
	}
	if got := e.Value().Text; got != "hello hello" {
		t.Fatalf("paste 替换选区后 text=%q", got)
	}
}

func TestPasteFiltersNewline(t *testing.T) {
	e, clip := m1Editor(false)
	clip.WriteText("a\nb")
	e.Paste()
	if got := e.Value().Text; got != "ab" {
		t.Fatalf("单行粘贴应滤掉换行: %q", got)
	}
	em, clipm := m1Editor(true)
	clipm.WriteText("a\nb")
	em.Paste()
	if got := em.Value().Text; got != "a\nb" {
		t.Fatalf("多行粘贴应保留换行: %q", got)
	}
}

func TestSelectWordAndLine(t *testing.T) {
	e, _ := m1Editor(false)
	e.InsertText("你好 world")
	e.SetSelection(RangeAt(0))
	e.SelectWordAt(7) // "world" 起点
	if got := e.Value().SelectedText(); got != "world" {
		t.Fatalf("选词=%q", got)
	}
	e.SelectWordAt(0)
	if got := e.Value().SelectedText(); got != "你好" {
		t.Fatalf("中文选词=%q", got)
	}

	em, _ := m1Editor(true)
	em.SetValue(EditingValue{Text: "ab\ncd\nef", Selection: RangeAt(4)})
	em.SelectLineAt(4)
	if got := em.Value().SelectedText(); got != "cd" {
		t.Fatalf("选行=%q", got)
	}
}

func TestExtendSelection(t *testing.T) {
	e, _ := m1Editor(false)
	e.InsertText("foo bar")
	e.SetSelection(RangeAt(7))
	e.ExtendWord(-1)
	if e.Anchor() != 7 || e.Value().Selection != RangeOf(4, 7) {
		t.Fatalf("按词扩展 anchor=%d sel=%v", e.Anchor(), e.Value().Selection)
	}
	e.ExtendHome()
	if e.Value().Selection != RangeOf(0, 7) {
		t.Fatalf("扩到行首 sel=%v", e.Value().Selection)
	}
	// 扩展后输入替换整个选区。
	e.InsertText("X")
	if got := e.Value().Text; got != "X" {
		t.Fatalf("替换扩展选区 text=%q", got)
	}
	// 方向翻转：anchor 固定、focus 越过 anchor 后再折回。
	e2, _ := m1Editor(false)
	e2.InsertText("abcd")
	e2.SetSelection(RangeAt(2))
	e2.ExtendCursor(-1)
	e2.ExtendCursor(-1) // focus=0 → sel {0,2}
	if e2.Value().Selection != RangeOf(0, 2) {
		t.Fatalf("向左扩展 sel=%v", e2.Value().Selection)
	}
	e2.ExtendCursor(1) // focus=1 → sel {1,2}（方向回折）
	if e2.Value().Selection != RangeOf(1, 2) || e2.Anchor() != 2 {
		t.Fatalf("方向回折 sel=%v anchor=%d", e2.Value().Selection, e2.Anchor())
	}
	// 插入符/IME 光标必须跟焦点端（反向选择时不是 Selection.End）。
	if e2.FocusPosition() != 1 {
		t.Fatalf("focus=%d", e2.FocusPosition())
	}
}
