package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/input"
)

// FuzzTextArea 随机编辑/导航/选区/剪贴板/IME/撤销/滚轮/重建，校验
// 文本/行数/选区/组合/滚动/缓存不变量且不崩溃（T9）。

// taFuzzInvariants 校验编辑模型与滚动几何的边界不变量（step<0 表示收尾段）。
func taFuzzInvariants(t *testing.T, ta *TextArea, step int) {
	t.Helper()
	fail := func(format string, args ...any) {
		p := append([]any{step}, args...)
		t.Fatalf("step=%d: "+format, p...)
	}
	e := ta.Editor()
	n := e.Len()
	text := e.Value().Text
	if pos := e.FocusPosition(); pos < 0 || pos > n {
		fail("FocusPosition=%d 越界 [0,%d] text=%q sel=%v", pos, n, text, e.Selection())
	}
	if want := int32(strings.Count(text, "\n")) + 1; e.LineCount() != want {
		fail("LineCount=%d，期望 %d", e.LineCount(), want)
	}
	if sel := e.Selection(); sel.Start < 0 || sel.End < sel.Start || sel.End > n {
		fail("选区非法 %v (Len=%d)", sel, n)
	}
	if comp := e.Composing(); comp.Start < 0 || comp.End < comp.Start || comp.End > n {
		fail("组合区非法 %v (Len=%d)", comp, n)
	}
	if ta.scrollPx < -0.5 || ta.scrollPx > maxScrollPx(ta)+0.5 {
		fail("scrollPx=%v 越界 [0,%v]", ta.scrollPx, maxScrollPx(ta))
	}
	if ta.hOff < -0.5 || ta.hOff > maxHOff(ta)+0.5 {
		fail("hOff=%v 越界 [0,%v]", ta.hOff, maxHOff(ta))
	}
}

// TestTextAreaComposeRelocationUndo 组合区间迁移/合并后提交：单步撤销必须
// 恢复迁移前全文（被合并间隙的文字不能丢），选区/插入符不越界。
// 回归：T9 FuzzTextArea seed#2 发现（FocusPosition=10 越界 [0,9] + 丢字）。
func TestTextAreaComposeRelocationUndo(t *testing.T) {
	r, ta := mountTA(t, "abcdefghij")
	e := ta.Editor()
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(10))
	e.SetComposingRegion(0, 0, "ni") // "niabcdefghij"，组合 [0,2)
	e.SetComposingRegion(8, 8, "ni") // 迁移/合并：替换 [0,8)，间隙原文并入撤销基线
	if e.Composing() != input.RangeOf(0, 2) {
		t.Fatalf("迁移后组合区间 %v", e.Composing())
	}
	e.CommitComposingWith("中")
	e.Undo()
	if got := e.Value().Text; got != "abcdefghij" {
		t.Fatalf("撤销组合迁移后文本 %q，期望 %q", got, "abcdefghij")
	}
	if e.FocusPosition() > e.Len() {
		t.Fatalf("撤销后插入符 %d 越界 len=%d", e.FocusPosition(), e.Len())
	}
	if sel := e.Selection(); sel.End > e.Len() {
		t.Fatalf("撤销后选区 %v 越界 len=%d", sel, e.Len())
	}
	e.Redo()
	if e.FocusPosition() > e.Len() || !e.Composing().IsEmpty() {
		t.Fatalf("重做后越界: pos=%d len=%d comp=%v", e.FocusPosition(), e.Len(), e.Composing())
	}
}

func FuzzTextArea(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	f.Add([]byte{16, 32, 48, 64, 80, 96, 112, 128, 144, 160, 176, 192, 208, 224, 240, 255})
	f.Add([]byte("hello\r\nworld\t中文"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1200 {
			data = data[:1200]
		}
		r := newControlRig()
		ta := NewTextArea("")
		ta.Width, ta.Height = 360, 140
		ta.Value = "seed\ntext\n"
		r.mount(ta)
		e := ta.Editor()
		e.Clipboard = input.NewMemoryClipboard()
		e.Clipboard.WriteText("clip\nboard")
		focusTA(r, ta)
		navKeys := []input.KeyCode{input.CodeLeft, input.CodeRight, input.CodeUp,
			input.CodeDown, input.CodeBackspace, input.CodeDelete, input.CodeHome,
			input.CodeEnd, input.CodePageUp, input.CodePageDown}
		for i, v := range data {
			switch int(v) % 16 {
			case 0:
				taType(r, string(rune('a'+rune(v)%26)), 0)
			case 1:
				taType(r, "\r", 0)
			case 2:
				taKey(r, navKeys[int(v)%len(navKeys)], 0)
			case 3:
				taKey(r, input.CodeA, input.ModControl)
			case 4:
				taKey(r, input.CodeC, input.ModControl)
			case 5:
				taKey(r, input.CodeV, input.ModControl)
			case 6:
				taKey(r, input.CodeX, input.ModControl)
			case 7:
				taKey(r, input.CodeZ, input.ModControl)
			case 8:
				taKey(r, input.CodeY, input.ModControl)
			case 9:
				taWheel(r, 0, float32(int(v)-128), 0)
			case 10:
				taWheel(r, float32(int(v)-128), 0, 0)
			case 11:
				e.SetSelection(input.RangeOf(0, int32(v)%(e.Len()+1)))
			case 12:
				start := int32(v) % (e.Len() + 1)
				e.SetComposingRegion(start, start, "ni")
			case 13:
				e.CommitComposingWith("你")
			case 14:
				e.CancelComposing()
			case 15:
				if v%2 == 0 {
					e.Undo()
				} else {
					e.Redo()
				}
			}
			if e.Len() > 4000 {
				e.SelectAll()
				e.DeleteBackward()
			}
			taFuzzInvariants(t, ta, i)
			if i%97 == 96 {
				taRebuild(r, ta)
				taFuzzInvariants(t, ta, i)
			}
		}
		// 收尾：撤销/重做到底 + 滚轮突发，仍满足不变量与行池上限。
		for e.Undo() {
		}
		for e.Redo() {
		}
		for i := 0; i < 20; i++ {
			taWheel(r, 0, 60, 0)
		}
		taFuzzInvariants(t, ta, -1)
		if n := ta.CachedLines(); n > 700 {
			t.Fatalf("行池失控: %d", n)
		}
	})
}
