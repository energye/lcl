//go:build linux

package x11

// XKB 键映射选择单测（不依赖 X 服务器）：类型/级别/组解析按 XKB
// KeyTypes + KeySyms 语义。
import "testing"

func TestXKBKeySymLevels(t *testing.T) {
	// 两类型：0=ONE_LEVEL，1=ALPHABETIC（Shift/Lock→level1）。
	m := &xkbMap{
		types: make([]xkbKeyType, 2),
		keys:  map[uint8]*xkbKeySym{},
	}
	m.types[0] = xkbKeyType{mods: 0}
	m.types[1] = xkbKeyType{mods: 0x3, entries: []xkbTypeEntry{
		{mask: 0, level: 0},
		{mask: 0x1, level: 1},
		{mask: 0x2, level: 1},
		{mask: 0x3, level: 1},
	}}
	m.keys[38] = &xkbKeySym{ktIndex: [4]uint8{1, 0, 0, 0}, groupInfo: 0, width: 2,
		syms: []uint32{'a', 'A'}}
	if got := m.keySym(38, 0, 0); got != 'a' {
		t.Fatalf("无修饰=%#x", got)
	}
	if got := m.keySym(38, 0x1, 0); got != 'A' {
		t.Fatalf("Shift=%#x", got)
	}
	if got := m.keySym(38, 0x2, 0); got != 'A' {
		t.Fatalf("CapsLock=%#x", got)
	}
	// 第二组（俄文等）：groupInfo bit0=1 表示 2 组；ktIndex[1] 指向 ONE_LEVEL。
	m.keys[38].groupInfo = 1
	m.keys[38].ktIndex[1] = 0
	m.keys[38].width = 2
	m.keys[38].syms = []uint32{'a', 'A', 0x06c6, 0x06c6}
	if got := m.keySym(38, 0, 1); got != 0x06c6 {
		t.Fatalf("group1=%#x", got)
	}
	// 无键/空表必须返回 0 而不是 panic。
	if got := m.keySym(99, 0, 0); got != 0 {
		t.Fatalf("未知键=%#x", got)
	}
	if got := (*xkbMap)(nil).keySym(38, 0, 0); got != 0 {
		t.Fatalf("nil map=%#x", got)
	}
}
