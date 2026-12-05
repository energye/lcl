package widgets

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// T3 剪贴板与撤销/重做矩阵：Copy/Cut/Paste 边界、换行归一（LF/CRLF/CR）、
// 粘贴落点/截断/滚动、撤销栈（单步/连续/清空/64 上限）、回调契约、
// 只读与组合期门控、长行完整复制、大粘贴上限。事件注入，不 sleep。

// taFailClipboard 模拟平台剪贴板不可用（读取失败）。
type taFailClipboard struct{}

func (taFailClipboard) ReadText() (string, bool) { return "", false }
func (taFailClipboard) WriteText(string)         {}

// taClipKeys 计算（不改变剪贴板）的快捷键盘点。
func taClipKeys(r *controlRig, code input.KeyCode, mods input.Modifiers) {
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: code, Mods: mods})
}

// TestTextAreaClipboardMatrix Copy/Cut/Paste：无选区、有选区、跨行、
// 空剪贴板、读取失败、无撤销项边界。
func TestTextAreaClipboardMatrix(t *testing.T) {
	r, ta := mountTA(t, "ab\ncd\nef")
	e := ta.Editor()
	clip := input.NewMemoryClipboard()
	e.Clipboard = clip
	focusTA(r, ta)

	// 无选区 Copy/Cut：返回 false，不写剪贴板、不产生撤销项。
	clip.WriteText("keep")
	if e.Copy() {
		t.Fatal("无选区复制应返回 false")
	}
	if txt, _ := clip.ReadText(); txt != "keep" {
		t.Fatalf("无选区复制改写了剪贴板: %q", txt)
	}
	if e.Cut() {
		t.Fatal("无选区剪切应返回 false")
	}
	if e.Undo() {
		t.Fatal("无选区剪切不应产生撤销项")
	}

	// 有选区复制（跨行）：Ctrl+C 走真实按键路径。
	e.SetSelection(input.RangeOf(0, 5)) // "ab\ncd"
	taClipKeys(r, input.CodeC, input.ModControl)
	if txt, _ := clip.ReadText(); txt != "ab\ncd" {
		t.Fatalf("跨行复制 %q", txt)
	}
	if e.Stats().Copies != 1 {
		t.Fatalf("复制次数 %d", e.Stats().Copies)
	}
	if e.Value().Text != "ab\ncd\nef" || e.Selection() != input.RangeOf(0, 5) {
		t.Fatalf("复制不应改动文本/选区: text=%q sel=%v focus=%d", e.Value().Text, e.Selection(), e.FocusPosition())
	}

	// 跨行剪切：Ctrl+X 删除 + 行合并；单步 Ctrl+Z 恢复文本与选区。
	taClipKeys(r, input.CodeX, input.ModControl)
	if got := e.Value().Text; got != "\nef" {
		t.Fatalf("跨行剪切后 %q", got)
	}
	if got := e.LineCount(); got != 2 {
		t.Fatalf("剪切后行数 %d", got)
	}
	taClipKeys(r, input.CodeZ, input.ModControl)
	if got := e.Value().Text; got != "ab\ncd\nef" {
		t.Fatalf("撤销剪切 %q", got)
	}
	if sel := e.Selection(); sel != input.RangeOf(0, 5) {
		t.Fatalf("撤销剪切应恢复选区: %v", sel)
	}

	// 空剪贴板：粘贴 false 且无操作。
	clip.WriteText("")
	if e.CanPaste() {
		t.Fatal("空剪贴板 CanPaste 应为 false")
	}
	before := e.Value().Text
	taClipKeys(r, input.CodeV, input.ModControl)
	if e.Value().Text != before {
		t.Fatalf("空剪贴板粘贴改动了文本: %q", e.Value().Text)
	}

	// 读取失败：Paste 返回 false 且不崩溃；Copy 不 panic。
	e.Clipboard = taFailClipboard{}
	if e.Paste() {
		t.Fatal("剪贴板读取失败时粘贴应返回 false")
	}
	if !e.Copy() {
		t.Fatal("读取失败不影响复制（写通道）语义")
	}
	if e.Value().Text != before {
		t.Fatalf("失败粘贴改动了文本: %q", e.Value().Text)
	}

	// 连续粘贴 → 连续撤销/重做（每次粘贴一条撤销项）。
	e.Clipboard = clip
	e.SetSelection(input.RangeAt(0))
	clip.WriteText("P")
	taClipKeys(r, input.CodeV, input.ModControl)
	e.SetSelection(input.RangeAt(e.Len()))
	clip.WriteText("Q")
	taClipKeys(r, input.CodeV, input.ModControl)
	if got := e.Value().Text; got != "Pab\ncd\nefQ" {
		t.Fatalf("连续粘贴 %q", got)
	}
	taClipKeys(r, input.CodeZ, input.ModControl)
	taClipKeys(r, input.CodeZ, input.ModControl)
	if got := e.Value().Text; got != "ab\ncd\nef" {
		t.Fatalf("连续撤销两次 %q", got)
	}
	taClipKeys(r, input.CodeY, input.ModControl)
	taClipKeys(r, input.CodeY, input.ModControl)
	if got := e.Value().Text; got != "Pab\ncd\nefQ" {
		t.Fatalf("连续重做两次 %q", got)
	}

	// emoji/增补平面复制粘贴往返（按 rune 原样）。
	e.SetValue(input.EditingValue{Text: "😀中"})
	e.SelectAll()
	taClipKeys(r, input.CodeC, input.ModControl)
	e.SetSelection(input.RangeAt(e.Len()))
	taClipKeys(r, input.CodeV, input.ModControl)
	if got := e.Value().Text; got != "😀中😀中" {
		t.Fatalf("emoji 复制粘贴往返 %q", got)
	}
}

// TestTextAreaPasteShrinkHidesStaleLines 全选多行后粘贴一行：模型缩短后，
// 行数之外的缓存节点必须隐藏（真窗反馈 textarea-paste-shrink-residue：
// 历史全选行视觉残留、不可编辑；拖拽选区后渲染/选区区域错乱）。
func TestTextAreaPasteShrinkHidesStaleLines(t *testing.T) {
	r, ta := mountTA(t, manyLines(13)) // 14 行，纵向溢出
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	long := strings.Repeat("粘贴长行abcdef0123456789;", 20) // 1 行长文本
	e.Clipboard.WriteText(long)
	focusTA(r, ta)
	taClipKeys(r, input.CodeA, input.ModControl)
	taClipKeys(r, input.CodeV, input.ModControl)
	if e.LineCount() != 1 || e.Value().Text != long {
		t.Fatalf("全选粘贴模型: lines=%d len=%d", e.LineCount(), e.Len())
	}
	total := e.LineCount()
	// 新行数之外的缓存行不得可见（旧文本残留的直接判据）。
	for line, n := range ta.nodes {
		if line >= total && n.Visible() {
			src := ""
			if spec := n.Text(); spec != nil {
				src = spec.Src
			}
			t.Fatalf("行 %d 超过新行数 %d 仍可见（残留旧文本 %q）", line, total, src)
		}
	}
	// 可见节点的选区映射必须落在其显示文本内（拖拽选择不错位）。
	e.SetSelection(input.RangeOf(0, 5))
	for line, n := range ta.nodes {
		if !n.Visible() || n.Text() == nil {
			continue
		}
		spec := n.Text()
		if spec.SelEnd > int32(len([]rune(spec.Src))) {
			t.Fatalf("行 %d 选区映射越界: sel=[%d,%d) src=%d rune",
				line, spec.SelStart, spec.SelEnd, len([]rune(spec.Src)))
		}
	}
	// 拖拽选择：新文本内正反向拖选，选区内容与模型一致（先把横向滚回行首）。
	taClipKeys(r, input.CodeHome, input.ModControl)
	if ta.hOff != 0 {
		t.Fatalf("Home 后横向应归零: %v", ta.hOff)
	}
	taDrag(r, geom.Pt(ta.padX+2, taLineY(ta, 0)), geom.Pt(ta.padX+120, taLineY(ta, 0)))
	if got := selectedText(e); got == "" || !strings.HasPrefix(long, got) {
		t.Fatalf("拖拽选择内容 %q 不在新文本内", got)
	}
	// 再粘贴回多行：能正确重新铺满可见行（隐藏节点可复用重画）。
	clip2 := input.NewMemoryClipboard()
	clip2.WriteText("L1\nL2\nL3")
	e.Clipboard = clip2
	e.SelectAll()
	taClipKeys(r, input.CodeV, input.ModControl)
	if e.LineCount() != 3 {
		t.Fatalf("二次粘贴行数 %d", e.LineCount())
	}
	for line := int32(0); line < 3; line++ {
		n := ta.nodes[line]
		if n == nil || !n.Visible() || n.Text() == nil || n.Text().Src != e.LineText(line) {
			t.Fatalf("二次粘贴行 %d 渲染错误", line)
		}
	}
}

// TestTextAreaPasteNewlineNormalize 多行粘贴换行归一：LF/CR 保留为 \n，
// CRLF 归一为单个 \n（GAP-CRLF-PASTE）；末尾换行保留；单行框拒绝换行。
func TestTextAreaPasteNewlineNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"LF", "a\nb", "a\nb"},
		{"CR", "a\rb", "a\nb"},
		{"CRLF", "a\r\nb", "a\nb"},
		{"混合", "a\r\nb\rc\nd", "a\nb\nc\nd"},
		{"末尾换行", "a\n", "a\n"},
		{"末尾CRLF", "a\r\n", "a\n"},
		{"连续换行", "a\r\n\r\nb", "a\n\nb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, ta := mountTA(t, "")
			e := ta.Editor()
			e.Clipboard = input.NewMemoryClipboard()
			e.Clipboard.WriteText(c.in)
			focusTA(r, ta)
			taClipKeys(r, input.CodeV, input.ModControl)
			if got := e.Value().Text; got != c.want {
				t.Fatalf("粘贴 %q -> %q，期望 %q", c.in, got, c.want)
			}
			if want := int32(strings.Count(c.want, "\n")) + 1; e.LineCount() != want {
				t.Fatalf("行数 %d，期望 %d", e.LineCount(), want)
			}
		})
	}
	// 单行框：换行（含 CRLF）全部拒绝。
	for _, s := range []string{"a\nb", "a\r\nb", "a\rb"} {
		e := input.NewTextEditor(false)
		e.Clipboard = input.NewMemoryClipboard()
		e.Clipboard.WriteText(s)
		e.Paste()
		if got := e.Value().Text; got != "ab" {
			t.Fatalf("单行粘贴 %q -> %q，期望 %q", s, got, "ab")
		}
	}
}

// TestTextAreaPasteCaretAndScroll 粘贴替换选区/插入插入符处/落点在末尾/
// 大内容后滚动到底。
func TestTextAreaPasteCaretAndScroll(t *testing.T) {
	// 替换选区。
	r, ta := mountTA(t, "ab")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.Clipboard.WriteText("Z")
	focusTA(r, ta)
	e.SetSelection(input.RangeOf(0, 1))
	taClipKeys(r, input.CodeV, input.ModControl)
	if e.Value().Text != "Zb" || e.FocusPosition() != 1 {
		t.Fatalf("替换选区粘贴 %q pos=%d", e.Value().Text, e.FocusPosition())
	}
	// 行中插入多行：插入符落在插入内容末尾。
	r2, ta2 := mountTA(t, "ab")
	e2 := ta2.Editor()
	e2.Clipboard = input.NewMemoryClipboard()
	e2.Clipboard.WriteText("X\nY")
	focusTA(r2, ta2)
	e2.SetSelection(input.RangeAt(1))
	taClipKeys(r2, input.CodeV, input.ModControl)
	if got := e2.Value().Text; got != "aX\nYb" {
		t.Fatalf("行中粘贴 %q", got)
	}
	if line, col := e2.LineOf(e2.FocusPosition()), e2.FocusPosition()-e2.LineStart(1); line != 1 || col != 1 {
		t.Fatalf("粘贴后插入符行 %d 列 %d，期望 1/1", line, col)
	}
	// 末尾粘贴：插入符到末尾、视口滚动到底。
	r3, ta3 := mountTA(t, manyLines(30))
	e3 := ta3.Editor()
	e3.Clipboard = input.NewMemoryClipboard()
	tail := strings.Repeat("tail\n", 10)
	e3.Clipboard.WriteText(tail)
	focusTA(r3, ta3)
	taClipKeys(r3, input.CodeEnd, input.ModControl)
	taClipKeys(r3, input.CodeV, input.ModControl)
	if e3.FocusPosition() != e3.Len() {
		t.Fatalf("末尾粘贴插入符 %d/%d", e3.FocusPosition(), e3.Len())
	}
	if ta3.scrollPx != maxScrollPx(ta3) {
		t.Fatalf("末尾粘贴未滚动到底: %v/%v", ta3.scrollPx, maxScrollPx(ta3))
	}
}

// TestTextAreaPasteMaxLength 粘贴按 MaxLength 截断：插入符在截断末尾、
// 单步撤销/重做恢复；已满时粘贴被拒绝且不产生撤销项。
func TestTextAreaPasteMaxLength(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	ta.MaxLength = 8
	ta.Value = "abc"
	r.mount(ta)
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.Clipboard.WriteText("0123456789")
	focusTA(r, ta)
	taClipKeys(r, input.CodeEnd, input.ModControl) // 插入符到末尾
	taClipKeys(r, input.CodeV, input.ModControl)
	if got := e.Value().Text; got != "abc01234" {
		t.Fatalf("MaxLength 截断粘贴 %q", got)
	}
	if e.FocusPosition() != 8 {
		t.Fatalf("截断后插入符 %d，期望 8", e.FocusPosition())
	}
	taClipKeys(r, input.CodeZ, input.ModControl)
	if got := e.Value().Text; got != "abc" {
		t.Fatalf("撤销截断粘贴 %q", got)
	}
	taClipKeys(r, input.CodeY, input.ModControl)
	if got := e.Value().Text; got != "abc01234" {
		t.Fatalf("重做截断粘贴 %q", got)
	}

	// 已满：粘贴被拒绝（无插入），且没有产生撤销项。
	r2 := newControlRig()
	ta2 := NewTextArea("")
	ta2.Width, ta2.Height = 360, 160
	ta2.MaxLength = 5
	ta2.Value = "abcde"
	r2.mount(ta2)
	e2 := ta2.Editor()
	e2.Clipboard = input.NewMemoryClipboard()
	e2.Clipboard.WriteText("xy")
	focusTA(r2, ta2)
	taClipKeys(r2, input.CodeV, input.ModControl)
	if got := e2.Value().Text; got != "abcde" {
		t.Fatalf("满额粘贴改动了文本: %q", got)
	}
	if e2.Undo() {
		t.Fatal("满额粘贴不应产生撤销项")
	}
}

// TestTextAreaUndoRedoMatrix 撤销/重做：单步/连续、redo 新编辑清空、
// Ctrl+Z/Y/Shift+Z、64 上限、SetValue 清空历史、选区/行数/量程恢复、
// OnChanged 每次撤销/重做恰好一次且值完整、KeyUp 不二次执行。
func TestTextAreaUndoRedoMatrix(t *testing.T) {
	r, ta := mountTA(t, "")
	e := ta.Editor()
	focusTA(r, ta)
	var calls []string
	ta.OnChanged = func(s string) { calls = append(calls, s) }

	// 三次键入 → 单步撤销/重做。
	taType(r, "a", 0)
	taType(r, "b", 0)
	taType(r, "c", 0)
	if len(calls) != 3 {
		t.Fatalf("键入回调 %d 次", len(calls))
	}
	taClipKeys(r, input.CodeZ, input.ModControl)
	if got := e.Value().Text; got != "ab" {
		t.Fatalf("单步撤销 %q", got)
	}
	if len(calls) != 4 || calls[3] != "ab" {
		t.Fatalf("撤销回调 %d 次 last=%q", len(calls), calls[len(calls)-1])
	}
	taClipKeys(r, input.CodeZ, input.ModControl)
	taClipKeys(r, input.CodeZ, input.ModControl)
	if got := e.Value().Text; got != "" {
		t.Fatalf("连续撤销 %q", got)
	}
	if e.Undo() {
		t.Fatal("栈底继续撤销应返回 false")
	}
	taClipKeys(r, input.CodeY, input.ModControl)
	if got := e.Value().Text; got != "a" {
		t.Fatalf("重做 %q", got)
	}
	taClipKeys(r, input.CodeZ, input.ModControl|input.ModShift)
	if got := e.Value().Text; got != "ab" {
		t.Fatalf("Ctrl+Shift+Z 重做 %q", got)
	}
	// KeyUp 不二次执行。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyUp, Code: input.CodeZ, Mods: input.ModControl})
	if got := e.Value().Text; got != "ab" {
		t.Fatalf("KeyUp 触发了撤销: %q", got)
	}
	// redo 在新编辑后清空。
	taClipKeys(r, input.CodeZ, input.ModControl) // "a"
	taType(r, "x", 0)
	taClipKeys(r, input.CodeY, input.ModControl)
	if got := e.Value().Text; got != "ax" {
		t.Fatalf("新编辑后 redo 未清空: %q", got)
	}

	// SetValue 清空历史。
	e.SetValue(input.EditingValue{Text: "z"})
	if e.Undo() || e.Redo() {
		t.Fatal("SetValue 后历史未清空")
	}

	// 64 上限：70 次插入只保留最近 64 条。
	e2 := input.NewTextEditor(true)
	for i := 0; i < 70; i++ {
		e2.InsertText("a")
	}
	n := 0
	for e2.Undo() {
		n++
	}
	if n != 64 {
		t.Fatalf("撤销深度 %d，期望 64", n)
	}
	if got := e2.Len(); got != 6 {
		t.Fatalf("64 上限撤销后长度 %d，期望 6", got)
	}

	// 撤销恢复行数/滚动量程/可见性；插入符随末尾内容可见。
	r3, ta3 := mountAt(t, manyLines(20), 360, 100)
	e3 := ta3.Editor()
	focusTA(r3, ta3)
	taClipKeys(r3, input.CodeA, input.ModControl)
	taClipKeys(r3, input.CodeDelete, 0)
	if e3.LineCount() != 1 || ta3.sb.Visible() {
		t.Fatalf("全选删除后 lines=%d sb=%v", e3.LineCount(), ta3.sb.Visible())
	}
	taClipKeys(r3, input.CodeZ, input.ModControl)
	if got := e3.LineCount(); got != 21 {
		t.Fatalf("撤销后行数 %d，期望 21", got)
	}
	ta3.refresh()
	if !ta3.sb.Visible() || ta3.scroller.Max != maxScrollPx(ta3) {
		t.Fatalf("撤销后量程/滚动条未恢复: max=%v want=%v vis=%v",
			ta3.scroller.Max, maxScrollPx(ta3), ta3.sb.Visible())
	}
	if ta3.scrollPx != maxScrollPx(ta3) {
		t.Fatalf("撤销后插入符（末尾）未滚入视口: %v/%v", ta3.scrollPx, maxScrollPx(ta3))
	}

	// 撤销恢复选区与插入符（选区替换的逆操作）。
	r4, ta4 := mountTA(t, "hello world")
	e4 := ta4.Editor()
	focusTA(r4, ta4)
	e4.SetSelection(input.RangeOf(0, 5))
	taType(r4, "X", 0)
	if e4.Value().Text != "X world" {
		t.Fatalf("选区替换 %q", e4.Value().Text)
	}
	taClipKeys(r4, input.CodeZ, input.ModControl)
	if e4.Value().Text != "hello world" {
		t.Fatalf("撤销选区替换 %q", e4.Value().Text)
	}
	if sel := e4.Selection(); sel != input.RangeOf(0, 5) || e4.FocusPosition() != 5 {
		t.Fatalf("撤销后选区 %v focus=%d", sel, e4.FocusPosition())
	}
}

// TestTextAreaUndoGates 只读与组合期：Copy 可用，Cut/Paste/Undo/Redo 拒绝；
// 组合期间编辑权归 IME，撤销/粘贴不改模型。
func TestTextAreaUndoGates(t *testing.T) {
	// 只读。
	r := newControlRig()
	ta := NewTextArea("")
	ta.ReadOnly = true
	ta.Value = "one\ntwo"
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	focusTA(r, ta)
	e.SetSelection(input.RangeOf(0, 3))
	taClipKeys(r, input.CodeC, input.ModControl)
	if txt, _ := e.Clipboard.ReadText(); txt != "one" {
		t.Fatalf("只读复制 %q", txt)
	}
	for _, k := range []input.KeyCode{input.CodeX, input.CodeV, input.CodeZ, input.CodeY} {
		taClipKeys(r, k, input.ModControl)
	}
	if got := e.Value().Text; got != "one\ntwo" {
		t.Fatalf("只读被编辑命令修改: %q", got)
	}
	if e.Undo() || e.Redo() || e.Cut() || e.Paste() {
		t.Fatal("只读下编辑命令应全部返回 false")
	}

	// 组合期：IME 拥有编辑权。
	r2, ta2 := mountTA(t, "abc")
	e2 := ta2.Editor()
	e2.Clipboard = input.NewMemoryClipboard()
	e2.Clipboard.WriteText("ghost")
	focusTA(r2, ta2)
	e2.SetSelection(input.RangeAt(3))
	e2.SetComposingRegion(0, 0, "ni")
	before := e2.Value().Text
	for _, k := range []input.KeyCode{input.CodeZ, input.CodeY, input.CodeV, input.CodeX} {
		taClipKeys(r2, k, input.ModControl)
	}
	if got := e2.Value().Text; got != before {
		t.Fatalf("组合期命令改动了文本: %q -> %q", before, got)
	}
	if e2.Composing().IsEmpty() {
		t.Fatal("组合区间被命令清掉")
	}
	if e2.Undo() || e2.Redo() || e2.Paste() || e2.Cut() {
		t.Fatal("组合期编辑命令应全部返回 false")
	}
	e2.CancelComposing()
}

// TestTextAreaCopyLongLine 长行水平滚动后复制完整选区（不是窗口片段）。
func TestTextAreaCopyLongLine(t *testing.T) {
	line := longLine()
	r, ta := mountTA(t, line)
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	focusTA(r, ta)
	taClipKeys(r, input.CodeEnd, input.ModControl) // 插入符到文末、横向滚到行尾
	if ta.hOff <= 0 {
		t.Fatalf("长行应已横向滚动: hOff=%v", ta.hOff)
	}
	e.SetSelection(input.RangeOf(100, 200)) // 覆盖滚动前的窗口外区间
	taClipKeys(r, input.CodeC, input.ModControl)
	want := string([]rune(line)[100:200])
	if txt, _ := e.Clipboard.ReadText(); txt != want {
		t.Fatalf("长行复制应为完整选区文本: got %d runes want %d", len([]rune(txt)), len([]rune(want)))
	}
}

// TestTextAreaPasteLargeCaps 大粘贴（2 万行）有明确上限：耗时、行数、
// 行池、单步撤销。
func TestTextAreaPasteLargeCaps(t *testing.T) {
	r, ta := mountTA(t, "")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	var sb strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&sb, "第 %05d 行 内容\n", i+1)
	}
	e.Clipboard.WriteText(sb.String())
	focusTA(r, ta)
	begin := time.Now()
	taClipKeys(r, input.CodeV, input.ModControl)
	if d := time.Since(begin); d > 2*time.Second {
		t.Fatalf("2 万行粘贴耗时 %v", d)
	}
	if got := e.LineCount(); got != 20001 {
		t.Fatalf("粘贴后行数 %d", got)
	}
	if e.FocusPosition() != e.Len() {
		t.Fatalf("插入符应在末尾: %d/%d", e.FocusPosition(), e.Len())
	}
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("粘贴后未滚动到底: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("大粘贴后行池失控: %d", n)
	}
	taClipKeys(r, input.CodeZ, input.ModControl)
	if e.LineCount() != 1 || e.Len() != 0 {
		t.Fatalf("单步撤销未恢复空文档: lines=%d len=%d", e.LineCount(), e.Len())
	}
}
