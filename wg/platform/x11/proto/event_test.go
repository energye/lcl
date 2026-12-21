package proto

import (
	"encoding/binary"
	"testing"
)

func le32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
func le16(b []byte, off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }

// TestParseClientMessageSyncRequest 锁定 EWMH _NET_WM_SYNC_REQUEST 布局：
// WM_PROTOCOLS + data[0]=syncAtom、data[1]=timestamp、data[2..3]=counter。
func TestParseClientMessageSyncRequest(t *testing.T) {
	b := make([]byte, 32)
	b[0] = EvClientMessage
	b[1] = 32 // format
	le16(b, 2, 7)
	le32(b, 4, 0x1234)  // window
	le32(b, 8, 256)     // WM_PROTOCOLS atom
	le32(b, 12, 281)    // data[0] sync atom
	le32(b, 16, 114794) // data[1] timestamp
	le32(b, 20, 240)    // data[2] counter low
	le32(b, 24, 0)      // data[3] high
	le32(b, 28, 0)      // data[4] extended flag

	ev := Parse(b)
	if ev.Type != EvClientMessage || ev.EventWin != 0x1234 || ev.MsgType != 256 || ev.Format != 32 {
		t.Fatalf("ClientMessage 公共字段错误: %+v", ev)
	}
	if ev.Data != [5]uint32{281, 114794, 240, 0, 0} {
		t.Fatalf("ClientMessage data 错误: %v", ev.Data)
	}
	got, ok := SyncRequestCounter(ev, 256, 281)
	if !ok || got != 240 {
		t.Fatalf("sync 目标错误: got=%d ok=%v", got, ok)
	}
	if _, ok := SyncRequestCounter(ev, 256, 282); ok {
		t.Fatal("非 sync atom 不应命中")
	}
	if _, ok := SyncRequestCounter(ev, 257, 281); ok {
		t.Fatal("非 WM_PROTOCOLS 不应命中")
	}

	le32(b, 24, 1) // high
	ev = Parse(b)
	got, ok = SyncRequestCounter(ev, 256, 281)
	if !ok || got != (uint64(1)<<32|240) {
		t.Fatalf("64 位 counter 目标错误: got=%#x ok=%v", got, ok)
	}
}

func TestParseConfigureNotify(t *testing.T) {
	b := make([]byte, 32)
	b[0] = EvConfigureNotify
	le32(b, 4, 0xabc)
	le16(b, 20, 800)
	le16(b, 22, 600)
	ev := Parse(b)
	if ev.Type != EvConfigureNotify || ev.EventWin != 0xabc || ev.Width != 800 || ev.Height != 600 {
		t.Fatalf("ConfigureNotify 字段错误: %+v", ev)
	}
}

func TestParsePropertyNotify(t *testing.T) {
	b := make([]byte, 32)
	b[0] = EvPropertyNotify
	le32(b, 4, 0x77)
	le32(b, 8, 39) // atom
	le32(b, 12, 99)
	b[16] = 1 // delete
	ev := Parse(b)
	if ev.EventWin != 0x77 || ev.Selection != 39 || ev.Time != 99 || ev.PropertyState != 1 {
		t.Fatalf("PropertyNotify 字段错误: %+v", ev)
	}
}

func TestParseKeyPressUsesDetailAsKeycode(t *testing.T) {
	b := make([]byte, 32)
	b[0] = EvKeyPress
	b[1] = 38 // keycode 在 detail
	le32(b, 4, 1000)
	le32(b, 8, 0x200)
	le32(b, 12, 0x201)
	le16(b, 20, 10)
	le16(b, 22, 20)
	le16(b, 24, 30)
	le16(b, 26, 40)
	le16(b, 28, 0x5)
	b[30] = 1
	ev := Parse(b)
	if ev.Keycode != 38 || ev.Button != 38 || ev.State != 0x5 ||
		ev.RootX != 10 || ev.RootY != 20 || ev.EventX != 30 || ev.EventY != 40 {
		t.Fatalf("KeyPress 字段错误: %+v", ev)
	}
}

func TestParseMasksSendEventBit(t *testing.T) {
	b := make([]byte, 32)
	b[0] = EvSelectionNotify | 0x80
	ev := Parse(b)
	if ev.Type != EvSelectionNotify {
		t.Fatalf("send_event 位应被掩掉: type=%d", ev.Type)
	}
}
