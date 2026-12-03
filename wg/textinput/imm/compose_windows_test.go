//go:build windows

package imm

import (
	"testing"
	"time"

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
	b.update(text)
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
	// 结果串只观测：撤掉预编辑，不插入文本（上屏由系统 WM_CHAR 落定，
	// 与 canvas_ime 基线一致；自己提交会与补发字符叠加成"你好你好"）。
	b.result("你好")
	if c.v.Text != "" || !c.v.Composing.IsEmpty() {
		t.Fatalf("result 后预编辑应撤掉且不插入文本: text=%q composing=%v", c.v.Text, c.v.Composing)
	}
	c.InsertText("你好") // 模拟系统补发的 WM_CHAR
	if c.v.Text != "你好" {
		t.Fatalf("字符上屏后 text=%q", c.v.Text)
	}
	// 重复的结果串不得再产生任何文本（Win7 可能同会话重发）。
	b.result("你好")
	if c.v.Text != "你好" {
		t.Fatalf("重复 result 污染文本: %q", c.v.Text)
	}
	b.end()
	if c.v.Text != "你好" {
		t.Fatalf("end 后 text=%q", c.v.Text)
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

// reentrantClient 在组合/提交回调里模拟容器行为：Client 编辑会同步触发
// 会话 SetCaret（Win7 死锁栈的真实成因）。
type reentrantClient struct {
	*testClient
	onCompose func()
	onCommit  func()
}

func (c *reentrantClient) SetComposingRegion(r textinput.TextRange, s string, style textinput.CompositionStyle) {
	c.testClient.SetComposingRegion(r, s, style)
	if c.onCompose != nil {
		c.onCompose()
	}
}

func (c *reentrantClient) CancelComposing() {
	c.testClient.CancelComposing()
	if c.onCommit != nil {
		c.onCommit()
	}
}

// TestSetCaretReentrantDuringComposition 守住 Win7 死锁回归：组合回调内
// 重入 SetCaret 不得自死锁（binding 不得跨 Client 调用持锁）。
func TestSetCaretReentrantDuringComposition(t *testing.T) {
	b := newBinding(t)
	rc := &reentrantClient{testClient: newTestClient("", 0)}
	rc.onCompose = func() { b.SetCaret(geom.RectXYWH(0, 0, 2, 16)) }
	rc.onCommit = func() { b.SetCaret(geom.RectXYWH(8, 0, 2, 16)) }
	b.Focus(rc, textinput.InputText)
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.start()
		b.update("ni")
		b.update("nihao")
		b.result("你好") // 撤预编辑（CancelComposing 回调内重入 SetCaret）
		rc.InsertText("你好")
		b.end()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("组合回调内重入 SetCaret 死锁")
	}
	if rc.v.Text != "你好" || !rc.v.Composing.IsEmpty() {
		t.Fatalf("文本=%q composing=%v", rc.v.Text, rc.v.Composing)
	}
}

// TestSensitiveDisablesIME 守住契约：密码聚焦摘除窗口 HIMC
// （ImmAssociateContext(hwnd,0)），失焦还原旧 HIMC；普通聚焦不重复调用。
func TestSensitiveDisablesIME(t *testing.T) {
	b := newBinding(t)
	var assoc [][2]uintptr
	oldFn := assocIME
	assocIME = func(hwnd, himc uintptr) uintptr {
		assoc = append(assoc, [2]uintptr{hwnd, himc})
		if himc == 0 {
			return 0xABC // 模拟旧 HIMC
		}
		return 0
	}
	defer func() { assocIME = oldFn }()

	c := newTestClient("", 0)
	if err := b.Focus(c, textinput.InputPassword); err != nil {
		t.Fatal(err)
	}
	if len(assoc) != 1 || assoc[0][1] != 0 {
		t.Fatalf("密码聚焦应摘除 IME 上下文: %v", assoc)
	}
	if err := b.Focus(c, textinput.InputPassword); err != nil {
		t.Fatal(err)
	}
	if len(assoc) != 1 {
		t.Fatalf("重复密码聚焦不应重复摘除: %v", assoc)
	}
	b.Blur()
	if len(assoc) != 2 || assoc[1][1] != 0xABC {
		t.Fatalf("失焦应恢复旧 HIMC: %v", assoc)
	}
	if err := b.Focus(c, textinput.InputText); err != nil {
		t.Fatal(err)
	}
	if len(assoc) != 2 {
		t.Fatalf("普通聚焦无需关联调用: %v", assoc)
	}
}
