//go:build windows

package imm

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

type testClient struct {
	v textinput.EditValue
}

func newTestClient(text string, caret int32) *testClient {
	c := &testClient{}
	c.v.Text = text
	c.v.Selection = textinput.RangeAt(caret)
	return c
}

func (c *testClient) Value() textinput.EditValue { return c.v }
func (c *testClient) InsertText(s string) {
	runes := []rune(c.v.Text)
	sel := c.v.Selection.Clamp(int32(len(runes)))
	ins := []rune(s)
	out := make([]rune, 0, len(runes)+len(ins))
	out = append(out, runes[:sel.Start]...)
	out = append(out, ins...)
	out = append(out, runes[sel.End:]...)
	c.v.Text = string(out)
	c.v.Selection = textinput.RangeAt(sel.Start + int32(len(ins)))
	c.v.Composing = textinput.TextRange{}
}
func (c *testClient) DeleteBackward() {}
func (c *testClient) DeleteForward()  {}
func (c *testClient) SetComposingRegion(r textinput.TextRange, s string, _ textinput.CompositionStyle) {
	runes := []rune(c.v.Text)
	r = textinput.RangeOf(r.Start, r.End).Clamp(int32(len(runes)))
	ins := []rune(s)
	out := make([]rune, 0, len(runes)-int(r.Len())+len(ins))
	out = append(out, runes[:r.Start]...)
	out = append(out, ins...)
	out = append(out, runes[r.End:]...)
	c.v.Text = string(out)
	c.v.Composing = textinput.RangeOf(r.Start, r.Start+int32(len(ins)))
	c.v.Selection = textinput.RangeAt(r.Start + int32(len(ins)))
}
func (c *testClient) CommitComposing(result string) {
	if c.v.Composing.IsEmpty() {
		c.InsertText(result)
		return
	}
	r := c.v.Composing.Clamp(c.v.Len())
	runes := []rune(c.v.Text)
	ins := []rune(result)
	out := make([]rune, 0, len(runes)-int(r.Len())+len(ins))
	out = append(out, runes[:r.Start]...)
	out = append(out, ins...)
	out = append(out, runes[r.End:]...)
	c.v.Text = string(out)
	c.v.Composing = textinput.TextRange{}
	c.v.Selection = textinput.RangeAt(r.Start + int32(len(ins)))
}
func (c *testClient) CancelComposing() {
	r := c.v.Composing.Clamp(c.v.Len())
	if r.IsEmpty() {
		return
	}
	runes := []rune(c.v.Text)
	out := append(append([]rune{}, runes[:r.Start]...), runes[r.End:]...)
	c.v.Text = string(out)
	c.v.Composing = textinput.TextRange{}
	c.v.Selection = textinput.RangeAt(r.Start)
}
func (c *testClient) PerformAction(textinput.Action) {}
func (c *testClient) CursorRect() geom.Rect          { return geom.ZeroRect }

func newBinding(t *testing.T) *binding {
	t.Helper()
	m := NewMethod()
	if err := m.Start(nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	bi, err := m.Attach(1)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	return bi.(*binding)
}

func feedUpdate(b *binding, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.updateLocked(text, runeLen(text))
}

func TestComposeCommitSequence(t *testing.T) {
	b := newBinding(t)
	c := newTestClient("", 0)
	b.Focus(c, textinput.InputText)
	b.start()
	feedUpdate(b, "ni")
	if got := c.v.ComposingText(); got != "ni" {
		t.Fatalf("composing = %q", got)
	}
	feedUpdate(b, "nihao")
	if c.v.Text != "nihao" {
		t.Fatalf("text = %q", c.v.Text)
	}
	b.mu.Lock()
	b.commitLocked("你好")
	b.mu.Unlock()
	if c.v.Text != "你好" || !c.v.Composing.IsEmpty() {
		t.Fatalf("commit text=%q composing=%v", c.v.Text, c.v.Composing)
	}
	if !b.takeCommitChar('你') || !b.takeCommitChar('好') {
		t.Fatal("补发抑制队列未命中")
	}
	if b.takeCommitChar('x') {
		t.Fatal("空队列不应命中")
	}
}

func TestCancelRestoresSelection(t *testing.T) {
	b := newBinding(t)
	c := newTestClient("ab", 0)
	c.v.Selection = textinput.RangeOf(0, 2)
	b.Focus(c, textinput.InputText)
	b.start()
	feedUpdate(b, "ni")
	if c.v.Text != "ni" {
		t.Fatalf("组合应替换选区，text=%q", c.v.Text)
	}
	b.end()
	if c.v.Text != "ab" || !c.v.Composing.IsEmpty() {
		t.Fatalf("取消后应还原选区文本，text=%q", c.v.Text)
	}
}

func TestEndWithoutTextIsNoop(t *testing.T) {
	b := newBinding(t)
	c := newTestClient("x", 1)
	b.Focus(c, textinput.InputText)
	b.start()
	b.end()
	if c.v.Text != "x" {
		t.Fatalf("无组合文本时 end 不应改文本: %q", c.v.Text)
	}
}

func TestPasswordIgnoresComposition(t *testing.T) {
	b := newBinding(t)
	c := newTestClient("", 0)
	b.Focus(c, textinput.InputPassword)
	b.start()
	feedUpdate(b, "ni")
	if !c.v.Composing.IsEmpty() {
		t.Fatal("密码框不应产生组合")
	}
}
