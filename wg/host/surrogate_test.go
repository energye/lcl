package host

import "testing"

// TestWmCharSurrogatePairing WM_CHAR 以 UTF-16 码元投递：代理对必须拼成
// 一个增补平面 rune；孤立代理以替换符落定；未配对高代理在下一条消息前清理。
func TestWmCharSurrogatePairing(t *testing.T) {
	r := &Router{}
	if ev := r.decode(Message{Msg: wmChar, WParam: 0xD834}); len(ev) != 0 {
		t.Fatalf("高代理不应单独出事件: %+v", ev)
	}
	ev := r.decode(Message{Msg: wmChar, WParam: 0xDD1E})
	if len(ev) != 1 || ev[0].Kind != RawChar || ev[0].Text != "𝄞" {
		t.Fatalf("代理对拼接失败: %+v", ev)
	}
	// 孤立低代理。
	ev = r.decode(Message{Msg: wmChar, WParam: 0xDC00})
	if len(ev) != 1 || ev[0].Text != "\uFFFD" {
		t.Fatalf("孤立低代理应替换: %+v", ev)
	}
	// 高代理后跟普通字符：先落替换，再出本字符。
	_ = r.decode(Message{Msg: wmChar, WParam: 0xD800})
	ev = r.decode(Message{Msg: wmChar, WParam: 'a'})
	if len(ev) != 2 || ev[0].Text != "\uFFFD" || ev[1].Text != "a" {
		t.Fatalf("未配对高代理清理失败: %+v", ev)
	}
	// 高代理后跟按键消息同样清理。
	_ = r.decode(Message{Msg: wmChar, WParam: 0xD800})
	ev = r.decode(Message{Msg: wmKeyDown, WParam: 0x41})
	if len(ev) != 2 || ev[0].Kind != RawChar || ev[1].Kind != RawKeyDown {
		t.Fatalf("按键前未清理高代理: %+v", ev)
	}
}
