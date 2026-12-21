//go:build linux

package wayland

// zwp_text_input_v3 协议对象与帧状态机单测（不依赖真实合成器）：
// 请求编解码逐字段断言 + done 前缓冲/跨帧/回滚/重复序列号幂等。

import (
	"encoding/binary"
	"fmt"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// newTestConn 用 unix socketpair 构造可读回线上字节的 Conn。
func newTestConn(t *testing.T) (*Conn, net.Conn) {
	t.Helper()
	dir := t.TempDir()
	sock := filepath.Join(dir, "wl.sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	ch := make(chan *net.UnixConn, 1)
	go func() {
		c, err := ln.AcceptUnix()
		if err == nil {
			ch <- c
		}
	}()
	cli, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	var peer *net.UnixConn
	select {
	case peer = <-ch:
	case <-time.After(3 * time.Second):
		t.Fatalf("accept timeout")
	}
	t.Cleanup(func() { cli.Close(); peer.Close() })
	conn := &Conn{c: cli, idNext: 2, objs: map[uint32]any{}}
	conn.objs[1] = &Object{conn: conn, id: 1}
	return conn, peer
}

// readWireMsg 读一条完整线上消息（头 8 字节 + 体）。
func readWireMsg(t *testing.T, c net.Conn) []byte {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	head := make([]byte, 8)
	if _, err := readFull(c, head); err != nil {
		t.Fatalf("读消息头: %v", err)
	}
	size := int(binary.LittleEndian.Uint16(head[6:]))
	if size < 8 || size%4 != 0 {
		t.Fatalf("消息 size 非法: %d", size)
	}
	body := make([]byte, size-8)
	if _, err := readFull(c, body); err != nil {
		t.Fatalf("读消息体: %v", err)
	}
	return append(head, body...)
}

func readFull(c net.Conn, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		m, err := c.Read(b[n:])
		if err != nil {
			return n, err
		}
		n += m
	}
	return n, nil
}

// expectWire 断言 obj/op/size + 精确参数体（体字节逐字比较）。
func expectWire(t *testing.T, raw []byte, obj uint32, op uint16, args ...byte) {
	t.Helper()
	if len(raw) < 8 {
		t.Fatalf("短消息 %d", len(raw))
	}
	gotObj := binary.LittleEndian.Uint32(raw[0:])
	gotOp := binary.LittleEndian.Uint16(raw[4:])
	gotSize := binary.LittleEndian.Uint16(raw[6:])
	if gotObj != obj || gotOp != op || int(gotSize) != len(raw) {
		t.Fatalf("消息头 obj=%d op=%d size=%d，期望 obj=%d op=%d size=%d",
			gotObj, gotOp, gotSize, obj, op, len(raw))
	}
	if len(raw)-8 != len(args) {
		t.Fatalf("参数长度 %d，期望 %d（raw=% x args=% x）", len(raw)-8, len(args), raw[8:], args)
	}
	for i, b := range args {
		if raw[8+i] != b {
			t.Fatalf("参数第 %d 字节 = %02x，期望 %02x（raw=% x）", i, raw[8+i], b, raw)
		}
	}
}

func u32b(v uint32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return b[:]
}

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// TestTextInputV3Requests 逐请求断言 opcode 与参数编码（协议 XML 声明序）。
func TestTextInputV3Requests(t *testing.T) {
	conn, peer := newTestConn(t)
	mgr := &TextInputManager{Object{conn: conn, id: 8}}

	ti := mgr.GetTextInput(7)
	if ti.ID() != 2 {
		t.Fatalf("text_input id=%d，期望 2", ti.ID())
	}
	expectWire(t, readWireMsg(t, peer), 8, 1, cat(u32b(2), u32b(7))...)

	ti.SetSurroundingText("ab", 1, 2)
	expectWire(t, readWireMsg(t, peer), 2, 3,
		cat(u32b(3), []byte{'a', 'b', 0, 0}, u32b(1), u32b(2))...)

	ti.SetTextChangeCause(0)
	expectWire(t, readWireMsg(t, peer), 2, 4, u32b(0)...)

	ti.SetContentType(0x200, 3)
	expectWire(t, readWireMsg(t, peer), 2, 5, cat(u32b(0x200), u32b(3))...)

	ti.SetCursorRectangle(10, 20, 30, 40)
	expectWire(t, readWireMsg(t, peer), 2, 6,
		cat(u32b(10), u32b(20), u32b(30), u32b(40))...)

	ti.Commit()
	expectWire(t, readWireMsg(t, peer), 2, 7)

	ti.Enable()
	expectWire(t, readWireMsg(t, peer), 2, 1)

	ti.Disable()
	expectWire(t, readWireMsg(t, peer), 2, 2)

	ti.Destroy()
	expectWire(t, readWireMsg(t, peer), 2, 0)
	if _, ok := conn.objs[2]; ok {
		t.Fatalf("Destroy 后对象仍在 objs")
	}
}

// TestTextInputV3EventDecode 事件解码（含 allow-null 字符串与 done serial）。
func TestTextInputV3EventDecode(t *testing.T) {
	ti := &TextInputV3{}
	var (
		preText       string
		beg, end      int32
		commitText    string
		before, after uint32
		doneSerial    uint32
	)
	ti.OnPreeditString = func(s string, b, e int32) { preText, beg, end = s, b, e }
	ti.OnCommitString = func(s string) { commitText = s }
	ti.OnDeleteSurrounding = func(b, a uint32) { before, after = b, a }
	ti.OnDone = func(s uint32) { doneSerial = s }

	// preedit_string("ni", 0, 2)
	ti.handle(&Msg{Op: 2, args: cat(u32b(3), []byte{'n', 'i', 0, 0}, u32b(0), u32b(2))})
	if preText != "ni" || beg != 0 || end != 2 {
		t.Fatalf("preedit 解码 = %q %d %d", preText, beg, end)
	}
	// commit_string(null)
	ti.handle(&Msg{Op: 3, args: u32b(0)})
	if commitText != "" {
		t.Fatalf("null commit=%q", commitText)
	}
	// delete_surrounding_text(1, 2)
	ti.handle(&Msg{Op: 4, args: cat(u32b(1), u32b(2))})
	if before != 1 || after != 2 {
		t.Fatalf("delete 解码 = %d %d", before, after)
	}
	// done(9)
	ti.handle(&Msg{Op: 5, args: u32b(9)})
	if doneSerial != 9 {
		t.Fatalf("done serial=%d", doneSerial)
	}
}

// frameClient 是最小编辑模型（语义对齐 textinput 服务测试 fakeClient）。
type frameClient struct {
	v textinput.EditValue
}

func newFrameClient(text string) *frameClient {
	c := &frameClient{}
	c.v.Text = text
	c.v.Selection = textinput.RangeAt(int32(len([]rune(text))))
	return c
}

func (c *frameClient) Value() textinput.EditValue { return c.v }

func (c *frameClient) InsertText(s string) {
	runes := []rune(c.v.Text)
	sel := c.v.Selection.Clamp(int32(len(runes)))
	ins := []rune(s)
	out := append(append(append([]rune{}, runes[:sel.Start]...), ins...), runes[sel.End:]...)
	c.v.Text = string(out)
	c.v.Selection = textinput.RangeAt(sel.Start + int32(len(ins)))
	c.v.Composing = textinput.TextRange{}
}

func (c *frameClient) DeleteBackward() {}
func (c *frameClient) DeleteForward()  {}

func (c *frameClient) SetComposingRegion(r textinput.TextRange, s string, _ textinput.CompositionStyle) {
	runes := []rune(c.v.Text)
	r = textinput.RangeOf(r.Start, r.End).Clamp(int32(len(runes)))
	ins := []rune(s)
	out := append(append(append([]rune{}, runes[:r.Start]...), ins...), runes[r.End:]...)
	c.v.Text = string(out)
	c.v.Composing = textinput.RangeOf(r.Start, r.Start+int32(len(ins)))
	c.v.Selection = textinput.RangeAt(r.Start + int32(len(ins)))
}

func (c *frameClient) CommitComposing(result string) {
	r := c.v.Composing.Clamp(c.v.Len())
	runes := []rune(c.v.Text)
	ins := []rune(result)
	out := append(append(append([]rune{}, runes[:r.Start]...), ins...), runes[r.End:]...)
	c.v.Text = string(out)
	c.v.Composing = textinput.TextRange{}
	c.v.Selection = textinput.RangeAt(r.Start + int32(len(ins)))
}

func (c *frameClient) CancelComposing() {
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

func (c *frameClient) PerformAction(textinput.Action) {}
func (c *frameClient) CursorRect() geom.Rect          { return geom.Rect{} }

// newTestBinding 构造不触网的 binding（ti=nil，事件方法直驱）。
func newTestBinding(c textinput.Client) *nativeBinding {
	m := &nativeIM{bindings: map[uintptr]*nativeBinding{}}
	b := &nativeBinding{m: m, surface: 11, client: c}
	m.bindings[11] = b
	return b
}

// TestNativeBindingFrameGating done 前不应用、done 一次性应用、跨帧独立。
func TestNativeBindingFrameGating(t *testing.T) {
	c := newFrameClient("")
	b := newTestBinding(c)

	b.onPreedit("ni hao", 0, 6)
	if c.v.Text != "" || !c.v.Composing.IsEmpty() {
		t.Fatalf("done 前已应用: text=%q comp=%v", c.v.Text, c.v.Composing)
	}
	b.onDone(1)
	if c.v.Text != "ni hao" || c.v.Composing.IsEmpty() {
		t.Fatalf("done 未应用 preedit: text=%q comp=%v", c.v.Text, c.v.Composing)
	}

	b.onCommit("你好")
	b.onDone(2)
	if c.v.Text != "你好" || !c.v.Composing.IsEmpty() {
		t.Fatalf("commit 帧 = %q comp=%v", c.v.Text, c.v.Composing)
	}

	// 跨帧：新一轮 preedit 只影响新组合区间
	b.onPreedit("p", 0, 1)
	b.onDone(3)
	if c.v.Composing.IsEmpty() || c.v.Text != "你好p" {
		t.Fatalf("跨帧 preedit = %q comp=%v", c.v.Text, c.v.Composing)
	}
	b.onPreedit("q", 0, 1)
	b.onDone(4)
	if c.v.Text != "你好q" {
		t.Fatalf("第二帧 preedit = %q", c.v.Text)
	}
}

// TestNativeBindingRollback leave 丢弃未应用的待定帧（回滚）。
func TestNativeBindingRollback(t *testing.T) {
	c := newFrameClient("ab")
	b := newTestBinding(c)
	b.onPreedit("x", 0, 1)
	b.onCommit("Y")
	b.onDelete(1, 1)
	b.onLeave()
	b.onDone(1)
	if c.v.Text != "ab" || !c.v.Composing.IsEmpty() {
		t.Fatalf("leave 后仍应用: text=%q comp=%v", c.v.Text, c.v.Composing)
	}
}

// TestNativeBindingSerialRepeats serial 重复/回退均照常应用（GTK 语义：
// 应用侧未提交时输入法连续提交会重复同一 serial，不能丢帧）。
func TestNativeBindingSerialRepeats(t *testing.T) {
	c := newFrameClient("")
	b := newTestBinding(c)
	b.onCommit("A")
	b.onDone(3)
	if c.v.Text != "A" || b.doneSerial != 3 {
		t.Fatalf("首帧 = %q serial=%d", c.v.Text, b.doneSerial)
	}
	b.onCommit("B")
	b.onDone(3) // 同 serial：仍是合法帧
	if c.v.Text != "AB" || b.doneSerial != 3 {
		t.Fatalf("重复 serial 被丢: %q serial=%d", c.v.Text, b.doneSerial)
	}
	b.onCommit("C")
	b.onDone(2) // 回退 serial：照常应用
	if c.v.Text != "ABC" || b.doneSerial != 2 {
		t.Fatalf("回退 serial 被丢: %q serial=%d", c.v.Text, b.doneSerial)
	}
}

// delFrameClient 记录删除调用（验证 done 帧内删除先于提交）。
type delFrameClient struct {
	*frameClient
	calls []string
}

func (c *delFrameClient) DeleteSurroundingText(offset int, size uint) {
	c.calls = append(c.calls, fmt.Sprintf("%d/%d", offset, size))
}

// TestNativeBindingDeleteBeforeCommit done 帧顺序：删除→提交。
func TestNativeBindingDeleteBeforeCommit(t *testing.T) {
	dc := &delFrameClient{frameClient: newFrameClient("")}
	b := newTestBinding(dc)
	b.onDelete(2, 3)
	b.onCommit("K")
	b.onDone(1)
	if len(dc.calls) != 2 {
		t.Fatalf("删除调用数 = %d，期望 2", len(dc.calls))
	}
	if dc.v.Text != "K" {
		t.Fatalf("提交 = %q", dc.v.Text)
	}
}

// TestNativeBindingDeleteCJK 协议删除长度是 UTF-8 字节，客户端是 rune。
func TestNativeBindingDeleteCJK(t *testing.T) {
	dc := &delFrameClient{frameClient: newFrameClient("")}
	b := newTestBinding(dc)
	b.surroundText = "你好"
	b.surroundCursor = 1
	b.surroundOK = true
	b.onDelete(3, 3) // 光标前 3 字节=1 字，光标后 3 字节=1 字
	b.onDone(1)
	if len(dc.calls) != 2 || dc.calls[0] != "-1/1" || dc.calls[1] != "0/1" {
		t.Fatalf("CJK 删除调用=%v，期望 [-1/1 0/1]", dc.calls)
	}
}

// TestByteRuneConversion 协议字节偏移与 rune 偏移换算。
func TestByteRuneConversion(t *testing.T) {
	s := "你好"
	cases := map[int]int{0: 0, 3: 1, 6: 2, -1: 0, 99: 2}
	for off, want := range cases {
		if got := byteToRune(s, off); got != want {
			t.Fatalf("byteToRune(%q,%d)=%d，期望 %d", s, off, got, want)
		}
	}
	rcases := map[int]uint32{0: 0, 1: 3, 2: 6, -1: 0, 99: 6}
	for off, want := range rcases {
		if got := runeToByte(s, off); got != want {
			t.Fatalf("runeToByte(%q,%d)=%d，期望 %d", s, off, got, want)
		}
	}
}
