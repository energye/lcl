package input

import (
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
