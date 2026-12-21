package input

import (
	"github.com/energye/lcl/wg/geom"
	"testing"

	"github.com/energye/lcl/wg/textinput"
)

func TestTextInputAdapterComposeCommit(t *testing.T) {
	e := NewTextEditor(false)
	c := TextInputClientOf(e)
	if c == nil {
		t.Fatal("adapter nil")
	}
	c.InsertText("ab")
	c.SetComposingRegion(textinput.RangeOf(2, 2), "nihao", textinput.UnderlineStyle)
	if got := c.Value().ComposingText(); got != "nihao" {
		t.Fatalf("组合串 = %q", got)
	}
	c.CommitComposing("你好")
	v := c.Value()
	if v.Text != "ab你好" || !v.Composing.IsEmpty() {
		t.Fatalf("提交后 text=%q composing=%v", v.Text, v.Composing)
	}
}

func TestTextInputAdapterCommitWithoutComposing(t *testing.T) {
	e := NewTextEditor(false)
	e.SetValue(EditingValue{Text: "ab", Selection: RangeAt(1)})
	c := TextInputClientOf(e)
	c.CommitComposing("X")
	if got := c.Value().Text; got != "aXb" {
		t.Fatalf("无组合提交应插入到光标处，得到 %q", got)
	}
}

func TestTextInputAdapterCancel(t *testing.T) {
	e := NewTextEditor(false)
	c := TextInputClientOf(e)
	c.SetComposingRegion(textinput.RangeOf(0, 0), "ni", textinput.UnderlineStyle)
	c.CancelComposing()
	v := c.Value()
	if v.Text != "" || !v.Composing.IsEmpty() {
		t.Fatalf("取消后 text=%q composing=%v", v.Text, v.Composing)
	}
}

// TestAdapterComposingClauses 平台样式分段（相对组合起点）映射为
// 编辑器绝对区间。
func TestAdapterComposingClauses(t *testing.T) {
	e := NewTextEditor(false)
	e.InsertText("xy")
	c := TextInputClientOf(e)
	c.SetComposingRegion(textinput.RangeOf(0, 0), "nihao", textinput.CompositionStyle{
		Underline: true,
		Clauses: []textinput.CompositionClause{
			{Range: textinput.RangeOf(0, 2), Kind: textinput.ClauseConverted},
			{Range: textinput.RangeOf(2, 5), Kind: textinput.ClauseTarget},
		},
	})
	got := e.ComposingClauses()
	if len(got) != 2 {
		t.Fatalf("分段 %d 条", len(got))
	}
	if got[0].Range != RangeOf(0, 2) || got[0].Kind != CompClauseConverted {
		t.Fatalf("段0 %+v", got[0])
	}
	if got[1].Range != RangeOf(2, 5) || got[1].Kind != CompClauseTarget {
		t.Fatalf("段1 %+v", got[1])
	}
}

// TestAdapterSurroundingText 可选能力：±100 rune 窗口与相对选区。
func TestAdapterSurroundingText(t *testing.T) {
	e := NewTextEditor(false)
	var sb = make([]rune, 300)
	for i := range sb {
		sb[i] = 'a'
	}
	e.SetValue(EditingValue{Text: string(sb), Selection: RangeOf(150, 160)})
	c := TextInputClientOf(e)
	txt, sel, ok := c.(textinput.SurroundingTextProvider).SurroundingText()
	if !ok {
		t.Fatal("应提供 surrounding text")
	}
	if got := len([]rune(txt)); got != 200 {
		t.Fatalf("窗口 rune 数 %d，期望 200", got)
	}
	// caret=选区末端 160 → 窗口 [60,260)，选区相对 [90,100)。
	if sel.Start != 90 || sel.End != 100 {
		t.Fatalf("相对选区 %v，期望 90..100", sel)
	}
}

// TestAdapterSurroundingDirection 方向化 cursor/anchor（Shift 反向选区）。
func TestAdapterSurroundingDirection(t *testing.T) {
	e := NewTextEditor(false)
	var sb = make([]rune, 300)
	for i := range sb {
		sb[i] = 'a'
	}
	e.SetValue(EditingValue{Text: string(sb), Selection: RangeOf(150, 160)})
	e.SetSelection(RangeOf(160, 160))
	e.ExtendTo(140) // anchor=160、focus=140（反向选择）
	c := TextInputClientOf(e)
	txt, cursor, anchor, ok := c.(textinput.SurroundingSelectionProvider).SurroundingSelection()
	if !ok {
		t.Fatal("应提供方向化 surrounding")
	}
	if len([]rune(txt)) != 200 {
		t.Fatalf("窗口 rune 数 %d", len([]rune(txt)))
	}
	// caret=focus=140 → 窗口 [40,240)，cursor=100、anchor=120。
	if cursor != 100 || anchor != 120 {
		t.Fatalf("cursor/anchor=%d/%d，期望 100/120", cursor, anchor)
	}
}

// TestAdapterPointToACP 点映射能力：控件安装回调时换算，未安装返回 false。
func TestAdapterPointToACP(t *testing.T) {
	e := NewTextEditor(true)
	c := TextInputClientOf(e).(textinput.PointToACPProvider)
	if _, ok := c.PointToACP(10, 10); ok {
		t.Fatal("未安装映射不应成功")
	}
	e.HitTestACP = func(p geom.Point) (int32, bool) { return int32(p.X), p.X >= 0 }
	if got, ok := c.PointToACP(7, 9); !ok || got != 7 {
		t.Fatalf("映射结果 %d %v", got, ok)
	}
	if _, ok := c.PointToACP(-1, 0); ok {
		t.Fatal("负坐标应按控件回调拒绝")
	}
}
