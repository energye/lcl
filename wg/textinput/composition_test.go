package textinput

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// compClient 是 CommitCompositionIfAny 的最小测试客户端。
type compClient struct {
	text      string
	sel, comp TextRange
	committed string
}

func (c *compClient) Value() EditValue {
	return EditValue{Text: c.text, Selection: c.sel, Composing: c.comp}
}
func (c *compClient) InsertText(s string) { c.text += s }
func (c *compClient) DeleteBackward()     {}
func (c *compClient) DeleteForward()      {}
func (c *compClient) SetComposingRegion(r TextRange, s string, _ CompositionStyle) {
	c.comp = RangeOf(r.Start, r.Start+int32(len([]rune(s))))
}
func (c *compClient) CommitComposing(s string) { c.committed = s; c.comp = TextRange{} }
func (c *compClient) CancelComposing()         { c.comp = TextRange{} }
func (c *compClient) PerformAction(Action)     {}
func (c *compClient) CursorRect() geom.Rect    { return geom.Rect{} }
func (c *compClient) SelectionState() (TextRange, TextRange) {
	return c.sel, c.comp
}
func (c *compClient) RuneLen() int32 { return int32(len([]rune(c.text))) }
func (c *compClient) SliceRunes(a, b int32) string {
	rs := []rune(c.text)
	r := RangeOf(a, b).Clamp(int32(len(rs)))
	return string(rs[r.Start:r.End])
}

// TestCommitCompositionIfAny 失焦提交：组合串落定、无组合时不提交。
func TestCommitCompositionIfAny(t *testing.T) {
	c := &compClient{text: "nihaox", comp: RangeOf(0, 5)}
	CommitCompositionIfAny(c)
	if c.committed != "nihao" {
		t.Fatalf("提交文本 %q", c.committed)
	}
	if !c.comp.IsEmpty() {
		t.Fatal("组合区间未清空")
	}
	c2 := &compClient{text: "abc"}
	CommitCompositionIfAny(c2)
	if c2.committed != "" {
		t.Fatalf("无组合不应提交: %q", c2.committed)
	}
}
