package textinput_test

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// fakeClient 是测试用的最小 Client（行为对齐 TextEditor 的组合语义）。
type fakeClient struct {
	v       textinput.EditValue
	actions []textinput.Action
	rect    geom.Rect
}

func newClient(text string) *fakeClient {
	c := &fakeClient{}
	c.v.Text = text
	c.v.Selection = textinput.RangeAt(int32(len([]rune(text))))
	return c
}

func (c *fakeClient) Value() textinput.EditValue { return c.v }

func (c *fakeClient) InsertText(s string) {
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

func (c *fakeClient) DeleteBackward() { c.deleteSpan(-1) }
func (c *fakeClient) DeleteForward()  { c.deleteSpan(1) }

func (c *fakeClient) deleteSpan(delta int32) {
	runes := []rune(c.v.Text)
	sel := c.v.Selection.Clamp(int32(len(runes)))
	if !sel.IsEmpty() {
		out := append(append([]rune{}, runes[:sel.Start]...), runes[sel.End:]...)
		c.v.Text = string(out)
		c.v.Selection = textinput.RangeAt(sel.Start)
		c.v.Composing = textinput.TextRange{}
		return
	}
	target := c.v.Cursor() + delta
	if target < 0 || target > int32(len(runes)) || target == c.v.Cursor() {
		return
	}
	lo := target
	if delta > 0 {
		lo = c.v.Cursor()
	}
	out := append(append([]rune{}, runes[:lo]...), runes[lo+1:]...)
	c.v.Text = string(out)
	c.v.Selection = textinput.RangeAt(lo)
	c.v.Composing = textinput.TextRange{}
}

func (c *fakeClient) SetComposingRegion(r textinput.TextRange, s string, style textinput.CompositionStyle) {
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

func (c *fakeClient) CommitComposing(result string) {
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

func (c *fakeClient) CancelComposing() {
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

func (c *fakeClient) PerformAction(a textinput.Action) { c.actions = append(c.actions, a) }
func (c *fakeClient) CursorRect() geom.Rect            { return c.rect }

func TestServiceLifecycle(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	if err := s.Prewarm(); err != nil {
		t.Fatalf("prewarm: %v", err)
	}
	if !m.Started() || m.PrewarmCount() != 1 {
		t.Fatalf("started=%v prewarms=%d", m.Started(), m.PrewarmCount())
	}
	sess, err := s.Attach(1)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	same, err := s.Attach(1)
	if err != nil || same != sess {
		t.Fatalf("attach 幂等失败: %v %p %p", err, same, sess)
	}
	s.Shutdown()
	if !m.Stopped() {
		t.Fatal("Stop 未调用")
	}
	if !m.Binding(1).Detached() {
		t.Fatal("Detach 未调用")
	}
}

func TestComposeCommit(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(1)
	c := newClient("")
	if err := sess.Focus(c, textinput.InputText); err != nil {
		t.Fatalf("focus: %v", err)
	}
	m.Binding(1).Compose("nihao")
	if got := c.Value().ComposingText(); got != "nihao" {
		t.Fatalf("组合串 = %q", got)
	}
	m.Binding(1).Commit("你好")
	if c.Value().Text != "你好" || !c.Value().Composing.IsEmpty() {
		t.Fatalf("提交后 text=%q composing=%v", c.Value().Text, c.Value().Composing)
	}
}

func TestBlurCancelsComposition(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(1)
	c := newClient("")
	sess.Focus(c, textinput.InputText)
	m.Binding(1).Compose("ni")
	sess.Blur()
	if !c.Value().Composing.IsEmpty() || c.Value().Text != "" {
		t.Fatalf("失焦未取消组合: text=%q composing=%v", c.Value().Text, c.Value().Composing)
	}
	if s.FocusedClient() != nil {
		t.Fatal("服务仍有聚焦 Client")
	}
}

func TestFocusSwitchCancelsOld(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(1)
	a := newClient("")
	b := newClient("")
	sess.Focus(a, textinput.InputText)
	m.Binding(1).Compose("ni")
	sess.Focus(b, textinput.InputText)
	if !a.Value().Composing.IsEmpty() || a.Value().Text != "" {
		t.Fatalf("旧 Client 组合未取消: %q %v", a.Value().Text, a.Value().Composing)
	}
	if !m.Binding(1).Focused() || m.Binding(1).Type() != textinput.InputText {
		t.Fatal("新 Client 未接管")
	}
}

func TestCrossWindowFocus(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	s1, _ := s.Attach(1)
	s2, _ := s.Attach(2)
	a := newClient("")
	b := newClient("")
	s1.Focus(a, textinput.InputText)
	m.Binding(1).Compose("ni")
	s2.Focus(b, textinput.InputText)
	if !a.Value().Composing.IsEmpty() {
		t.Fatal("跨窗切换未取消旧组合")
	}
	if s.FocusedClient() != textinput.Client(b) {
		t.Fatal("服务聚焦未切到新 Client")
	}
	if m.Binding(1).Focused() || !m.Binding(2).Focused() {
		t.Fatal("窗口绑定焦点状态不一致")
	}
}

func TestPasswordDisablesComposition(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(1)
	c := newClient("")
	sess.Focus(c, textinput.InputPassword)
	if m.Binding(1).Type() != textinput.InputPassword {
		t.Fatal("输入类型未传到后端")
	}
	m.Binding(1).Compose("ni")
	if !c.Value().Composing.IsEmpty() {
		t.Fatal("密码框不应产生组合")
	}
}

func TestSetCaret(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(7)
	sess.SetCaret(geom.RectXYWH(10, 20, 2, 16))
	if got := m.Binding(7).Caret(); got != geom.RectXYWH(10, 20, 2, 16) {
		t.Fatalf("caret = %v", got)
	}
}

func TestRefreshCaret(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(8)
	sess.SetCaret(geom.RectXYWH(1, 2, 2, 16))
	sess.RefreshCaret()
	if got := m.Binding(8).RefreshCount(); got != 1 {
		t.Fatalf("RefreshCaret 次数 = %d，期望 1", got)
	}
	s.Detach(8)
	sess.RefreshCaret() // dead session 不得再发
	if got := m.Binding(8).RefreshCount(); got != 1 {
		t.Fatalf("已注销仍重发 caret: %d", got)
	}
}

func TestHandleMessageRouting(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	if s.HandleMessage(1, 0x0100, 65, 0) {
		t.Fatal("默认不应消费")
	}
	m.ConsumeMessages(true)
	if !s.HandleMessage(1, 0x0100, 65, 0) {
		t.Fatal("应消费")
	}
	if m.MessageCount() != 2 {
		t.Fatalf("消息计数 = %d", m.MessageCount())
	}
}

func TestDetachCancelsAndRejects(t *testing.T) {
	m := textinput.NewFakeMethod()
	s := textinput.NewService(nil, m)
	sess, _ := s.Attach(1)
	c := newClient("")
	sess.Focus(c, textinput.InputText)
	m.Binding(1).Compose("ni")
	sess.Detach()
	if !c.Value().Composing.IsEmpty() {
		t.Fatal("Detach 未取消组合")
	}
	if !m.Binding(1).Detached() {
		t.Fatal("绑定未释放")
	}
	if err := sess.Focus(c, textinput.InputText); err != textinput.ErrDetached {
		t.Fatalf("Detach 后 Focus err = %v", err)
	}
}
