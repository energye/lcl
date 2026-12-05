package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/ui"
)

// T1 编辑与导航矩阵：插入/换行/删除/控制字符/导航/折叠/目标列/OnChanged 契约。
// 事件全部经 Dispatcher 注入（KeyDown/KeyUp/KeyRepeat），不 sleep、不依赖真实键盘。

func taKey(r *controlRig, code input.KeyCode, mods input.Modifiers) {
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: code, Mods: mods})
}

func taKind(r *controlRig, kind input.KeyKind, code input.KeyCode, mods input.Modifiers) {
	r.disp.Key(&input.KeyEvent{Kind: kind, Code: code, Mods: mods})
}

func taType(r *controlRig, s string, mods input.Modifiers) {
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: s, Mods: mods})
}

func taCaret(ta *TextArea, off int32) {
	ta.Editor().SetSelection(input.RangeAt(off))
}

// taInvariants 校验边界不变量：0<=Focus<=Len、LineCount=\n 数+1（空文档 1 行）。
func taInvariants(t *testing.T, ta *TextArea) {
	t.Helper()
	e := ta.Editor()
	if n := e.Len(); e.FocusPosition() < 0 || e.FocusPosition() > n {
		t.Fatalf("FocusPosition=%d 越界 [0,%d]", e.FocusPosition(), n)
	}
	if want := int32(strings.Count(e.Value().Text, "\n")) + 1; e.LineCount() != want {
		t.Fatalf("LineCount=%d，期望换行数+1=%d", e.LineCount(), want)
	}
	if e.LineCount() < 1 {
		t.Fatalf("LineCount=%d 应至少 1 行", e.LineCount())
	}
}

// TestTextAreaEditInsertMatrix 插入位置矩阵与选区替换、多字符整段输入、
// 增补平面（emoji 按 rune）与 AltGr 文本不被快捷键吞。
func TestTextAreaEditInsertMatrix(t *testing.T) {
	cases := []struct {
		name      string
		doc       string
		caret     int32
		typ       string
		want      string
		wantCaret int32
	}{
		{"空文档", "", 0, "a", "a", 1},
		{"文首", "abc", 0, "X", "Xabc", 1},
		{"文中", "abc", 1, "X", "aXbc", 2},
		{"文末", "abc", 3, "X", "abcX", 4},
		{"行首", "ab\ncd\nef", 3, "X", "ab\nXcd\nef", 4},
		{"行中", "ab\ncd\nef", 4, "X", "ab\ncXd\nef", 5},
		{"行尾", "ab\ncd\nef", 5, "X", "ab\ncdX\nef", 6},
		{"最后空行", "ab\ncd\n", 6, "X", "ab\ncd\nX", 7},
		{"多字符整段", "ab", 2, "XYZ", "abXYZ", 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, ta := mountTA(t, c.doc)
			e := ta.Editor()
			r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
			taCaret(ta, c.caret)
			taType(r, c.typ, 0)
			if got := e.Value().Text; got != c.want {
				t.Fatalf("文本 %q，期望 %q", got, c.want)
			}
			if got := e.FocusPosition(); got != c.wantCaret {
				t.Fatalf("插入符 %d，期望 %d", got, c.wantCaret)
			}
			taInvariants(t, ta)
			assertLineNodesSync(t, ta)
		})
	}

	// 有选区时键入替换选区。
	r, ta := mountTA(t, "abc\ndef")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	e.SetSelection(input.RangeOf(1, 5)) // "bc\nd"
	taType(r, "Y", 0)
	if got := e.Value().Text; got != "aYef" {
		t.Fatalf("选区替换 %q，期望 %q", got, "aYef")
	}
	if got := e.FocusPosition(); got != 2 {
		t.Fatalf("选区替换后插入符 %d，期望 2", got)
	}
	taInvariants(t, ta)

	// 增补平面：emoji 是 1 个 rune，导航按 rune 步进。
	r2, ta2 := mountTA(t, "")
	e2 := ta2.Editor()
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	taType(r2, "😀", 0)
	if e2.Len() != 1 || e2.FocusPosition() != 1 {
		t.Fatalf("emoji 插入 Len=%d pos=%d，期望 1/1", e2.Len(), e2.FocusPosition())
	}
	taKey(r2, input.CodeLeft, 0)
	if e2.FocusPosition() != 0 {
		t.Fatalf("emoji 左移后插入符 %d，期望 0", e2.FocusPosition())
	}
	taInvariants(t, ta2)

	// AltGr（Ctrl+Alt）携带文本：以文本为准，不被 Ctrl 快捷键分支吞掉。
	r3, ta3 := mountTA(t, "")
	e3 := ta3.Editor()
	r3.click(ta3.padX+1, ta3.padY+ta3.lineH*0.5)
	taType(r3, "é", input.ModControl|input.ModAlt)
	if got := e3.Value().Text; got != "é" {
		t.Fatalf("AltGr 文本 %q，期望 %q", got, "é")
	}
}

// TestTextAreaEditEnterMatrix D3 契约：Enter/Shift+Enter/Ctrl+Enter 最终都落
// "\n"，KeyDown 不插文本（换行走 Text="\r"/"\n" 字符管线），无提交通道。
func TestTextAreaEditEnterMatrix(t *testing.T) {
	cases := []struct {
		name  string
		doc   string
		caret int32
		text  string
		mods  input.Modifiers
		want  string
	}{
		{"空文档", "", 0, "\r", 0, "\n"},
		{"文首", "aa", 0, "\r", 0, "\naa"},
		{"文中", "aa", 1, "\r", 0, "a\na"},
		{"文末", "aa", 2, "\r", 0, "aa\n"},
		{"空行", "aa\n\nbb", 3, "\r", 0, "aa\n\n\nbb"},
		{"最后空行", "aa\n", 3, "\r", 0, "aa\n\n"},
		{"Shift+Enter", "aa", 1, "\r", input.ModShift, "a\na"},
		{"Ctrl+Enter(WM_CHAR=LF)", "aa", 1, "\n", input.ModControl, "a\na"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, ta := mountTA(t, c.doc)
			e := ta.Editor()
			r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
			taCaret(ta, c.caret)
			actions := 0
			e.OnAction = func(input.Action) { actions++ }
			// KeyDown Enter（含 Shift/Ctrl 变体）不得插文本、不得发语义动作。
			taKey(r, input.CodeEnter, c.mods)
			if got := e.Value().Text; got != c.doc {
				t.Fatalf("KeyDown Enter 改动了文本: %q", got)
			}
			if actions != 0 {
				t.Fatalf("KeyDown Enter 触发了 %d 次语义动作（不应有提交通道）", actions)
			}
			// 字符管线换行。
			taType(r, c.text, c.mods)
			if got := e.Value().Text; got != c.want {
				t.Fatalf("换行后文本 %q，期望 %q", got, c.want)
			}
			if actions != 0 {
				t.Fatalf("字符管线换行触发了语义动作 %d 次", actions)
			}
			line := e.LineOf(e.FocusPosition())
			if want := int32(strings.Count(c.want, "\n")) + 1; line >= want {
				t.Fatalf("插入符行 %d 越界（共 %d 行）", line, want)
			}
			if col := e.FocusPosition() - e.LineStart(line); col != 0 {
				t.Fatalf("换行后插入符应在行首: 行 %d 列 %d", line, col)
			}
			taInvariants(t, ta)
			assertLineNodesSync(t, ta)
		})
	}
}

// TestTextAreaEditDeleteMatrix Backspace/Delete 边界、空行、跨行合并与无操作。
func TestTextAreaEditDeleteMatrix(t *testing.T) {
	r, ta := mountTA(t, "ab\ncd")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)

	// 文首 Backspace / 文末 Delete：无操作。
	taCaret(ta, 0)
	taKey(r, input.CodeBackspace, 0)
	if got := e.Value().Text; got != "ab\ncd" || e.FocusPosition() != 0 {
		t.Fatalf("文首退格应无操作: %q pos=%d", got, e.FocusPosition())
	}
	taCaret(ta, e.Len())
	taKey(r, input.CodeDelete, 0)
	if got := e.Value().Text; got != "ab\ncd" || e.FocusPosition() != e.Len() {
		t.Fatalf("文末删除应无操作: %q", got)
	}

	// 行首 Backspace：并入上一行，插入符落合并点。
	taCaret(ta, e.LineStart(1))
	taKey(r, input.CodeBackspace, 0)
	if got := e.Value().Text; got != "abcd" {
		t.Fatalf("行首退格合并 %q", got)
	}
	if got := e.FocusPosition(); got != 2 {
		t.Fatalf("合并点插入符 %d，期望 2", got)
	}
	taInvariants(t, ta)
	assertLineNodesSync(t, ta)

	// 行尾 Delete：并入下一行，插入符不动。
	e.Undo()
	taCaret(ta, e.LineEnd(0))
	taKey(r, input.CodeDelete, 0)
	if got := e.Value().Text; got != "abcd" {
		t.Fatalf("行尾删除合并 %q", got)
	}
	if got := e.FocusPosition(); got != 2 {
		t.Fatalf("行尾删除后插入符 %d，期望 2", got)
	}
	e.Undo()

	// 空行：Backspace 合并空行，Delete 吞掉换行。
	r2, ta2 := mountTA(t, "ab\n\ncd")
	e2 := ta2.Editor()
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	taCaret(ta2, e2.LineStart(1))
	taKey(r2, input.CodeBackspace, 0)
	if got := e2.Value().Text; got != "ab\ncd" || e2.FocusPosition() != 2 {
		t.Fatalf("空行退格合并 %q pos=%d", got, e2.FocusPosition())
	}
	e2.Undo()
	taCaret(ta2, e2.LineStart(1))
	taKey(r2, input.CodeDelete, 0)
	if got := e2.Value().Text; got != "ab\ncd" || e2.FocusPosition() != 3 {
		t.Fatalf("空行删除换行 %q pos=%d", got, e2.FocusPosition())
	}
	taInvariants(t, ta2)

	// 空文档：两个删除键都无操作且不 panic。
	r3, ta3 := mountTA(t, "")
	e3 := ta3.Editor()
	r3.click(ta3.padX+1, ta3.padY+ta3.lineH*0.5)
	taKey(r3, input.CodeBackspace, 0)
	taKey(r3, input.CodeDelete, 0)
	if e3.Value().Text != "" || e3.LineCount() != 1 || e3.FocusPosition() != 0 {
		t.Fatalf("空文档删除: %q lines=%d pos=%d", e3.Value().Text, e3.LineCount(), e3.FocusPosition())
	}
}

// TestTextAreaKeyUpAndRepeat KeyUp 不二次执行；KeyRepeat 每次只执行一步。
func TestTextAreaKeyUpAndRepeat(t *testing.T) {
	r, ta := mountTA(t, "abc\ndef")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	taCaret(ta, 1)
	for _, code := range []input.KeyCode{
		input.CodeLeft, input.CodeRight, input.CodeBackspace, input.CodeDelete,
		input.CodeHome, input.CodeEnd, input.CodeUp, input.CodeDown,
		input.CodePageUp, input.CodePageDown,
	} {
		taKind(r, input.KeyUp, code, 0)
	}
	if got := e.Value().Text; got != "abc\ndef" {
		t.Fatalf("KeyUp 改动了文本: %q", got)
	}
	if got := e.FocusPosition(); got != 1 {
		t.Fatalf("KeyUp 移动了插入符: %d", got)
	}

	// 长按重复：每个 KeyRepeat 恰好一步。
	taCaret(ta, 0)
	taKind(r, input.KeyRepeat, input.CodeRight, 0)
	taKind(r, input.KeyRepeat, input.CodeRight, 0)
	if got := e.FocusPosition(); got != 2 {
		t.Fatalf("两次 KeyRepeat 右移后 %d，期望 2", got)
	}
	taKind(r, input.KeyRepeat, input.CodeBackspace, 0)
	taKind(r, input.KeyRepeat, input.CodeBackspace, 0)
	if got := e.FocusPosition(); got != 0 {
		t.Fatalf("两次 KeyRepeat 退格后 %d，期望 0", got)
	}
	if got := e.Value().Text; got != "c\ndef" {
		t.Fatalf("重复退格后文本 %q", got)
	}
}

// TestTextAreaKeyFilterMatrix 控制字符过滤与多行 \r/\n 归一。
func TestTextAreaKeyFilterMatrix(t *testing.T) {
	r, ta := mountTA(t, "ab")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	taCaret(ta, 2)
	// NUL/BEL/ESC 一律过滤，不改文本也不移动插入符。
	for _, s := range []string{"\x00", "\x07", "\x1b"} {
		taType(r, s, 0)
	}
	if got := e.Value().Text; got != "ab" || e.FocusPosition() != 2 {
		t.Fatalf("控制字符进入了文本: %q pos=%d", got, e.FocusPosition())
	}
	// \r 归一为 \n；\n 原样。
	taType(r, "\r", 0)
	taType(r, "\n", 0)
	if got := e.Value().Text; got != "ab\n\n" {
		t.Fatalf("\\r/\\n 归一 %q", got)
	}
	// 混合输入中的 \r 逐个归一为 \n。
	r2, ta2 := mountTA(t, "")
	e2 := ta2.Editor()
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	taType(r2, "a\rb\nc", 0)
	if got := e2.Value().Text; got != "a\nb\nc" {
		t.Fatalf("混合换行归一 %q", got)
	}
	if e2.LineCount() != 3 {
		t.Fatalf("行数 %d，期望 3", e2.LineCount())
	}
	// CRLF 双换行属 T3 GAP-CRLF-PASTE，此处不锁定。
}

// TestTextAreaKeyCtrlTabContract OPEN-CTRL-TAB 结论：锁现状——Ctrl+Tab 与
// Tab 一致做焦点遍历，不向文本插入 \t（标签页切换属应用层快捷键）。
func TestTextAreaKeyCtrlTabContract(t *testing.T) {
	r := newControlRig()
	a := NewInput("")
	a.Width, a.Height = 300, 36
	ta := NewTextArea("")
	ta.Width, ta.Height = 300, 120
	b := NewInput("")
	b.Width, b.Height = 300, 36
	r.mount(&tabFocusPage{kids: []ui.Widget{a, ta, b}})
	if !r.fm.Focus(ta.focus) || !ta.focus.Focused() {
		t.Fatal("多行框未能聚焦")
	}
	taKey(r, input.CodeTab, input.ModControl)
	if r.fm.Current() != b.focus {
		t.Fatal("Ctrl+Tab 应按现状做焦点遍历")
	}
	if strings.Contains(ta.Editor().Value().Text, "\t") {
		t.Fatal("Ctrl+Tab 不应插入制表符")
	}
	taKey(r, input.CodeTab, input.ModControl|input.ModShift)
	if r.fm.Current() != ta.focus {
		t.Fatal("Ctrl+Shift+Tab 应反向焦点遍历")
	}
}

// TestTextAreaNavMatrix ←/→、Ctrl+词移、Shift 扩选、Home/End、Ctrl+Home/End、
// Up/Down 跨行与首尾 clamp、空行与空文档。
func TestTextAreaNavMatrix(t *testing.T) {
	r, ta := mountTA(t, "alpha\nbeta\ngamma")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)

	// ←/→ 逐 rune 与文首/文末 clamp。
	taCaret(ta, 0)
	taKey(r, input.CodeLeft, 0)
	if e.FocusPosition() != 0 {
		t.Fatalf("文首左移后 %d", e.FocusPosition())
	}
	taKey(r, input.CodeRight, 0)
	taKey(r, input.CodeRight, 0)
	if e.FocusPosition() != 2 {
		t.Fatalf("两次右移后 %d，期望 2", e.FocusPosition())
	}
	// 行尾 Right 跨到下一行行首。
	taCaret(ta, e.LineEnd(0))
	taKey(r, input.CodeRight, 0)
	if got := e.FocusPosition(); got != e.LineStart(1) {
		t.Fatalf("行尾右移应到下一行行首: %d vs %d", got, e.LineStart(1))
	}

	// Ctrl+←/→ 按词（换行按空白处理）。
	taCaret(ta, 0)
	taKey(r, input.CodeRight, input.ModControl)
	taKey(r, input.CodeRight, input.ModControl)
	if got := e.FocusPosition(); got != 10 {
		t.Fatalf("两次 Ctrl+右 后 %d，期望 10", got)
	}
	taKey(r, input.CodeLeft, input.ModControl)
	if got := e.FocusPosition(); got != 6 {
		t.Fatalf("Ctrl+左 后 %d，期望 6", got)
	}
	taKey(r, input.CodeLeft, input.ModControl)
	if got := e.FocusPosition(); got != 0 {
		t.Fatalf("第二次 Ctrl+左 后 %d，期望 0", got)
	}

	// Shift+→ 扩选，anchor 不动。
	taCaret(ta, 2)
	taKey(r, input.CodeRight, input.ModShift)
	taKey(r, input.CodeRight, input.ModShift)
	if sel := e.Selection(); sel != input.RangeOf(2, 4) {
		t.Fatalf("Shift+右 选区 %v", sel)
	}
	// Shift+Ctrl+→ 按词扩选。
	taCaret(ta, 0)
	taKey(r, input.CodeRight, input.ModControl|input.ModShift)
	if sel := e.Selection(); sel != input.RangeOf(0, 5) {
		t.Fatalf("Ctrl+Shift+右 选区 %v", sel)
	}
	// Shift+Home / Shift+End。
	taCaret(ta, 2)
	taKey(r, input.CodeHome, input.ModShift)
	if sel := e.Selection(); sel != input.RangeOf(0, 2) {
		t.Fatalf("Shift+Home 选区 %v", sel)
	}
	taCaret(ta, 2)
	taKey(r, input.CodeEnd, input.ModShift)
	if sel := e.Selection(); sel != input.RangeOf(2, 5) {
		t.Fatalf("Shift+End 选区 %v", sel)
	}

	// Home/End 行内；Ctrl+Home/End 文档首尾；Shift+Ctrl+End 扩到文末。
	taCaret(ta, 7)
	taKey(r, input.CodeHome, 0)
	if got := e.FocusPosition(); got != e.LineStart(1) {
		t.Fatalf("Home 后 %d，期望行首 %d", got, e.LineStart(1))
	}
	taKey(r, input.CodeEnd, 0)
	if got := e.FocusPosition(); got != e.LineEnd(1) {
		t.Fatalf("End 后 %d，期望行尾 %d", got, e.LineEnd(1))
	}
	taKey(r, input.CodeEnd, input.ModControl)
	if got := e.FocusPosition(); got != e.Len() {
		t.Fatalf("Ctrl+End 后 %d，期望 %d", got, e.Len())
	}
	taKey(r, input.CodeHome, input.ModControl)
	if got := e.FocusPosition(); got != 0 {
		t.Fatalf("Ctrl+Home 后 %d", got)
	}
	taKey(r, input.CodeEnd, input.ModControl|input.ModShift)
	if sel := e.Selection(); sel != input.RangeOf(0, e.Len()) {
		t.Fatalf("Ctrl+Shift+End 选区 %v", sel)
	}

	// Up/Down 跨行：首行 Up clamp，末行 Down clamp。
	r2, ta2 := mountTA(t, "abcdef\nabcdef\nabcdef")
	e2 := ta2.Editor()
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	taCaret(ta2, 0)
	taKey(r2, input.CodeUp, 0)
	if line := e2.LineOf(e2.FocusPosition()); line != 0 {
		t.Fatalf("首行 Up 后行 %d", line)
	}
	taKey(r2, input.CodeDown, 0)
	if line := e2.LineOf(e2.FocusPosition()); line != 1 {
		t.Fatalf("Down 后行 %d", line)
	}
	taKey(r2, input.CodeDown, 0)
	taKey(r2, input.CodeDown, 0)
	if line := e2.LineOf(e2.FocusPosition()); line != 2 {
		t.Fatalf("末行 Down 后行 %d", line)
	}

	// 短行 clamp：长行第 6 列 Down 到短行落行尾。
	r3, ta3 := mountTA(t, "abcdefgh\nxy\nabcdefgh")
	e3 := ta3.Editor()
	r3.click(ta3.padX+1, ta3.padY+ta3.lineH*0.5)
	taCaret(ta3, 6)
	taKey(r3, input.CodeDown, 0)
	if got := e3.FocusPosition(); got != e3.LineStart(1)+2 {
		t.Fatalf("短行 clamp 后 %d，期望 %d", got, e3.LineStart(1)+2)
	}

	// 空行导航不 panic、列归 0。
	r4, ta4 := mountTA(t, "ab\n\ncd")
	e4 := ta4.Editor()
	r4.click(ta4.padX+1, ta4.padY+ta4.lineH*0.5)
	taCaret(ta4, 1)
	taKey(r4, input.CodeDown, 0)
	if line := e4.LineOf(e4.FocusPosition()); line != 1 {
		t.Fatalf("空行 Down 后行 %d", line)
	}
	if col := e4.FocusPosition() - e4.LineStart(1); col != 0 {
		t.Fatalf("空行插入符列 %d", col)
	}
	taKey(r4, input.CodeDown, 0)
	if line := e4.LineOf(e4.FocusPosition()); line != 2 {
		t.Fatalf("空行再 Down 后行 %d", line)
	}

	// 空文档：导航键全部无操作。
	r5, ta5 := mountTA(t, "")
	e5 := ta5.Editor()
	r5.click(ta5.padX+1, ta5.padY+ta5.lineH*0.5)
	for _, k := range []input.KeyCode{input.CodeUp, input.CodeDown, input.CodePageUp,
		input.CodePageDown, input.CodeHome, input.CodeEnd, input.CodeLeft, input.CodeRight} {
		taKey(r5, k, 0)
	}
	if e5.FocusPosition() != 0 || e5.LineCount() != 1 || e5.Value().Text != "" {
		t.Fatalf("空文档导航: pos=%d lines=%d text=%q", e5.FocusPosition(), e5.LineCount(), e5.Value().Text)
	}
	taInvariants(t, ta5)
}

// TestTextAreaNavPageMatrix PageUp/PageDown 一屏步进、首尾 clamp、Shift+Page 扩展。
func TestTextAreaNavPageMatrix(t *testing.T) {
	r, ta := mountTA(t, manyLines(40))
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	rows := ta.rowsVisible
	taCaret(ta, 0)
	taKey(r, input.CodePageDown, 0)
	if line := e.LineOf(e.FocusPosition()); line != rows {
		t.Fatalf("PageDown 后行 %d，期望 %d", line, rows)
	}
	taKey(r, input.CodePageUp, 0)
	if line := e.LineOf(e.FocusPosition()); line != 0 {
		t.Fatalf("PageUp 后行 %d", line)
	}

	// Shift+PageDown 扩选一屏，Shift+PageUp 收回到锚点。
	taCaret(ta, 0)
	taKey(r, input.CodePageDown, input.ModShift)
	sel := e.Selection()
	if sel.Start != 0 || e.LineOf(sel.End) != rows {
		t.Fatalf("Shift+PageDown 选区 %v（行 %d）", sel, e.LineOf(sel.End))
	}
	taKey(r, input.CodePageUp, input.ModShift)
	if sel := e.Selection(); !sel.IsEmpty() || e.FocusPosition() != 0 {
		t.Fatalf("Shift+PageUp 应收回到锚点: %v pos=%d", sel, e.FocusPosition())
	}

	// 底部 clamp：末行 PageDown 不再前进，PageUp 回退一屏。
	last := e.LineCount() - 1
	taCaret(ta, e.LineStart(last))
	taKey(r, input.CodePageDown, 0)
	if line := e.LineOf(e.FocusPosition()); line != last {
		t.Fatalf("末行 PageDown 后行 %d，期望 %d", line, last)
	}
	taKey(r, input.CodePageUp, 0)
	if line := e.LineOf(e.FocusPosition()); line != last-rows {
		t.Fatalf("末行 PageUp 后行 %d，期望 %d", line, last-rows)
	}
	taInvariants(t, ta)
}

// TestTextAreaNavCollapseDirection 有选区时普通方向键折叠（GAP-ARROW-COLLAPSE）：
// 左/上折起点，右/下折终点；折叠本身不额外跨行。
func TestTextAreaNavCollapseDirection(t *testing.T) {
	r, ta := mountTA(t, "abcdef\nabcdef")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)

	// 左：折到选区起点。
	e.SetSelection(input.RangeOf(2, 5))
	taKey(r, input.CodeLeft, 0)
	if e.FocusPosition() != 2 || !e.Selection().IsEmpty() {
		t.Fatalf("左折点 %d sel=%v，期望 2/空", e.FocusPosition(), e.Selection())
	}
	// 右：折到选区终点（不得越过 End+1）。
	e.SetSelection(input.RangeOf(2, 5))
	taKey(r, input.CodeRight, 0)
	if e.FocusPosition() != 5 || !e.Selection().IsEmpty() {
		t.Fatalf("右折点 %d sel=%v，期望 5/空", e.FocusPosition(), e.Selection())
	}
	// 反向选区（Shift+左造成 focus<anchor）：右折终点仍为区间 End。
	taCaret(ta, 5)
	taKey(r, input.CodeLeft, input.ModShift) // sel [4,5]，anchor=5
	taKey(r, input.CodeRight, 0)
	if e.FocusPosition() != 5 || !e.Selection().IsEmpty() {
		t.Fatalf("反向右折点 %d sel=%v，期望 5/空", e.FocusPosition(), e.Selection())
	}
	// 上：折到选区起点，不额外换行。
	e.SetSelection(input.RangeOf(2, 5))
	taKey(r, input.CodeUp, 0)
	if e.FocusPosition() != 2 || e.LineOf(e.FocusPosition()) != 0 {
		t.Fatalf("上折点 %d 行 %d，期望 2/0", e.FocusPosition(), e.LineOf(e.FocusPosition()))
	}
	// 下：折到选区终点，不额外换行。
	e.SetSelection(input.RangeOf(2, 5))
	taKey(r, input.CodeDown, 0)
	if e.FocusPosition() != 5 || e.LineOf(e.FocusPosition()) != 0 {
		t.Fatalf("下折点 %d 行 %d，期望 5/0", e.FocusPosition(), e.LineOf(e.FocusPosition()))
	}
	// 跨行选区：上折起点、下折终点。
	e.SetSelection(input.RangeOf(3, 9))
	taKey(r, input.CodeUp, 0)
	if e.FocusPosition() != 3 {
		t.Fatalf("跨行上折 %d，期望 3", e.FocusPosition())
	}
	e.SetSelection(input.RangeOf(3, 9))
	taKey(r, input.CodeDown, 0)
	if e.FocusPosition() != 9 {
		t.Fatalf("跨行下折 %d，期望 9", e.FocusPosition())
	}
}

// TestTextAreaNavDesiredColumn 目标列记忆（D4）：长行第 N 列 ↓ 短行 ↓ 长行
// 不漂移；Home 等水平操作后目标列重置。
func TestTextAreaNavDesiredColumn(t *testing.T) {
	const doc = "0123456789ABCDEFGHIJ\nshort\n0123456789ABCDEFGHIJ"
	r, ta := mountTA(t, doc)
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	taCaret(ta, 10) // 第 0 行第 10 列

	taKey(r, input.CodeDown, 0)
	if line, col := e.LineOf(e.FocusPosition()), e.FocusPosition()-e.LineStart(1); line != 1 || col != 5 {
		t.Fatalf("长→短: 行 %d 列 %d，期望 1/5", line, col)
	}
	taKey(r, input.CodeDown, 0)
	if line, col := e.LineOf(e.FocusPosition()), e.FocusPosition()-e.LineStart(2); line != 2 || col != 10 {
		t.Fatalf("短→长应回目标列: 行 %d 列 %d，期望 2/10", line, col)
	}
	// 反向：长 → 短 → 长。
	taKey(r, input.CodeUp, 0)
	if line, col := e.LineOf(e.FocusPosition()), e.FocusPosition()-e.LineStart(1); line != 1 || col != 5 {
		t.Fatalf("反向上移: 行 %d 列 %d，期望 1/5", line, col)
	}
	taKey(r, input.CodeUp, 0)
	if line, col := e.LineOf(e.FocusPosition()), e.FocusPosition()-e.LineStart(0); line != 0 || col != 10 {
		t.Fatalf("反向上移应回目标列: 行 %d 列 %d，期望 0/10", line, col)
	}
	// Home 属于水平导航：目标列重置，后续纵向移动按当前列（0）走。
	taKey(r, input.CodeHome, 0)
	taKey(r, input.CodeDown, 0)
	taKey(r, input.CodeDown, 0)
	if line, col := e.LineOf(e.FocusPosition()), e.FocusPosition()-e.LineStart(2); line != 2 || col != 0 {
		t.Fatalf("Home 后目标列应重置: 行 %d 列 %d，期望 2/0", line, col)
	}
}

// TestTextAreaEditCtrlWordDelete Ctrl+Backspace/Delete 按词删除（GAP-CTRL-BACKSPACE），
// 一次词删除一步撤销；有选区时删除选区；行首/行尾退化为跨行合并。
func TestTextAreaEditCtrlWordDelete(t *testing.T) {
	r, ta := mountTA(t, "foo bar baz")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	taCaret(ta, e.Len())
	taKey(r, input.CodeBackspace, input.ModControl)
	if got := e.Value().Text; got != "foo bar " {
		t.Fatalf("Ctrl+退格一次 %q，期望 %q", got, "foo bar ")
	}
	taKey(r, input.CodeBackspace, input.ModControl)
	if got := e.Value().Text; got != "foo " {
		t.Fatalf("Ctrl+退格两次 %q，期望 %q", got, "foo ")
	}
	taKey(r, input.CodeBackspace, input.ModControl)
	if got := e.Value().Text; got != "" {
		t.Fatalf("Ctrl+退格三次 %q，期望空", got)
	}
	taKey(r, input.CodeBackspace, input.ModControl)
	if got := e.Value().Text; got != "" {
		t.Fatalf("文首 Ctrl+退格应无操作: %q", got)
	}
	// 一次词删除 = 一步撤销。
	e.SetValue(input.EditingValue{Text: "foo bar"})
	taCaret(ta, e.Len())
	taKey(r, input.CodeBackspace, input.ModControl)
	taKey(r, input.CodeZ, input.ModControl)
	if got := e.Value().Text; got != "foo bar" {
		t.Fatalf("词删除撤销后 %q，期望 %q", got, "foo bar")
	}

	// Ctrl+Delete 向前按词删除。
	e.SetValue(input.EditingValue{Text: "foo bar baz"})
	taKey(r, input.CodeDelete, input.ModControl)
	if got := e.Value().Text; got != " bar baz" {
		t.Fatalf("Ctrl+Delete 一次 %q", got)
	}
	taKey(r, input.CodeDelete, input.ModControl)
	if got := e.Value().Text; got != " baz" {
		t.Fatalf("Ctrl+Delete 两次 %q", got)
	}
	taKey(r, input.CodeDelete, input.ModControl)
	if got := e.Value().Text; got != "" {
		t.Fatalf("Ctrl+Delete 三次 %q", got)
	}
	taKey(r, input.CodeDelete, input.ModControl)
	if got := e.Value().Text; got != "" {
		t.Fatalf("文末 Ctrl+Delete 应无操作: %q", got)
	}

	// 有选区时删除选区（不扩到词）。
	e.SetValue(input.EditingValue{Text: "abcd"})
	e.SetSelection(input.RangeOf(1, 3))
	taKey(r, input.CodeBackspace, input.ModControl)
	if got := e.Value().Text; got != "ad" || e.FocusPosition() != 1 {
		t.Fatalf("选区 Ctrl+退格 %q pos=%d", got, e.FocusPosition())
	}

	// 行首 Ctrl+Backspace 合并上一行；行尾 Ctrl+Delete 合并下一行。
	r2, ta2 := mountTA(t, "ab\ncd")
	e2 := ta2.Editor()
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	taCaret(ta2, e2.LineStart(1))
	taKey(r2, input.CodeBackspace, input.ModControl)
	if got := e2.Value().Text; got != "abcd" || e2.FocusPosition() != 2 {
		t.Fatalf("行首 Ctrl+退格合并 %q pos=%d", got, e2.FocusPosition())
	}
	e2.Undo()
	taCaret(ta2, e2.LineEnd(0))
	taKey(r2, input.CodeDelete, input.ModControl)
	if got := e2.Value().Text; got != "abcd" || e2.FocusPosition() != 2 {
		t.Fatalf("行尾 Ctrl+Delete 合并 %q pos=%d", got, e2.FocusPosition())
	}
	taInvariants(t, ta2)
}

// TestTextAreaEditChangedContract 编辑触发一次 OnChanged 且值完整；导航/点击/
// 滚轮/选区变化不触发。Value 在编辑时同步。
func TestTextAreaEditChangedContract(t *testing.T) {
	r, ta := mountTA(t, manyLines(30))
	var calls []string
	ta.OnChanged = func(s string) { calls = append(calls, s) }
	e := ta.Editor()

	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	for _, k := range []input.KeyCode{input.CodeDown, input.CodeUp, input.CodePageDown,
		input.CodePageUp, input.CodeHome, input.CodeEnd, input.CodeRight, input.CodeLeft} {
		taKey(r, k, 0)
	}
	taKey(r, input.CodeRight, input.ModShift) // 选区变化
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(10, 10)})
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(10, 10)})
	if len(calls) != 0 {
		t.Fatalf("导航/滚动/选区变化触发了 OnChanged %d 次: %q", len(calls), calls)
	}

	taType(r, "x", 0)
	if len(calls) != 1 || calls[0] != e.Value().Text || ta.Value != e.Value().Text {
		t.Fatalf("键入应触发一次且值完整: calls=%q value=%q", calls, ta.Value)
	}
	taType(r, "\r", 0)
	if len(calls) != 2 || calls[1] != e.Value().Text {
		t.Fatalf("回车应再触发一次: %d 次", len(calls))
	}
	taKey(r, input.CodeBackspace, 0)
	if len(calls) != 3 || calls[2] != e.Value().Text {
		t.Fatalf("退格应再触发一次: %d 次", len(calls))
	}
	taKey(r, input.CodeBackspace, input.ModControl)
	if len(calls) != 4 || calls[3] != e.Value().Text {
		t.Fatalf("词删除应再触发一次: %d 次", len(calls))
	}
}

// TestTextAreaBoundaryInvariants 编辑/导航脚本后不变量恒成立（0<=Focus<=Len、
// LineCount=\n 数+1、空文档 1 行）。
func TestTextAreaBoundaryInvariants(t *testing.T) {
	r, ta := mountTA(t, "one\ntwo\nthree")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	steps := []func(){
		func() { taKey(r, input.CodeEnd, input.ModControl) },
		func() { taKey(r, input.CodeLeft, 0) },
		func() { taKey(r, input.CodeBackspace, 0) },
		func() { taType(r, "\r", 0) },
		func() { taType(r, "abc", 0) },
		func() { taKey(r, input.CodeDown, 0) },
		func() { taKey(r, input.CodePageDown, 0) },
		func() { taKey(r, input.CodeHome, 0) },
		func() { taKey(r, input.CodeDelete, 0) },
		func() { taKey(r, input.CodeUp, 0) },
		func() { taKey(r, input.CodeA, input.ModControl) },
		func() { taType(r, "", input.ModControl) },
		func() { taType(r, "😀", 0) },
		func() { taKey(r, input.CodeBackspace, 0) },
		func() { taKey(r, input.CodeZ, input.ModControl) },
		func() { taKey(r, input.CodeZ, input.ModControl|input.ModShift) },
	}
	for i, step := range steps {
		step()
		if e.FocusPosition() < 0 || e.FocusPosition() > e.Len() {
			t.Fatalf("第 %d 步后 FocusPosition=%d 越界 [0,%d]", i, e.FocusPosition(), e.Len())
		}
		if want := int32(strings.Count(e.Value().Text, "\n")) + 1; e.LineCount() != want {
			t.Fatalf("第 %d 步后 LineCount=%d，期望 %d", i, e.LineCount(), want)
		}
	}
	if e.LineCount() < 1 {
		t.Fatalf("LineCount=%d 应至少 1", e.LineCount())
	}
	assertLineNodesSync(t, ta)
}
