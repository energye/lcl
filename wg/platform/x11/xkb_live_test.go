//go:build linux

package x11

// 真机 XKB 集成测试（VM/Xvfb 内运行）：
//
//	DISPLAY=:99 WG_X11_INTEGRATION=1 ./x11.test -test.run TestXKBKeymapLive -test.v
//
// 校验 XKB UseExtension/GetMap 的 wire 解析与类型/级别选择（锁文件格式
// 错误的典型后果：所有键位 keysym=0 或 CapsLock/AltGr 全错）。

import (
	"os"
	"testing"
)

func TestXKBKeymapLive(t *testing.T) {
	if os.Getenv("WG_X11_INTEGRATION") == "" {
		t.Skip("需要真实 X 服务器：WG_X11_INTEGRATION=1 DISPLAY=:99")
	}
	c, err := Dial(displayFromEnv())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	if err := c.InitXKB(); err != nil {
		t.Fatalf("InitXKB: %v", err)
	}
	m, err := c.xkbGetMap()
	if err != nil {
		t.Fatalf("xkbGetMap: %v", err)
	}
	if len(m.types) == 0 || len(m.keys) == 0 {
		t.Fatalf("XKB map 为空: types=%d keys=%d", len(m.types), len(m.keys))
	}
	// keycode 38 = 美式 'a'（evdev KEY_A 24 + 8 = 32? X core 38）。
	// 用实际存在的键扫描找 'a' 的键码，避免布局差异。
	code := uint8(0)
	for kc := range m.keys {
		if m.keySym(kc, 0, 0) == 0x61 { // 'a'
			code = kc
			break
		}
	}
	if code == 0 {
		t.Fatalf("未找到 'a' keysym（布局非拉丁或解析错误）")
	}
	if ks := m.keySym(code, 0, 0); ks != 0x61 {
		t.Fatalf("'a' 无修饰 keysym=%#x", ks)
	}
	if ks := m.keySym(code, 0x1, 0); ks != 0x41 {
		t.Fatalf("Shift+'a' keysym=%#x（期望 'A'）", ks)
	}
	if ks := m.keySym(code, 0x2, 0); ks != 0x41 {
		t.Fatalf("CapsLock+'a' keysym=%#x（期望 'A'）", ks)
	}
	// 多组布局（如 us,ru）：group1 首个 keysym 必须可取且与 group0 不同。
	if k := m.keys[code]; k != nil && k.numGroups() >= 2 && len(k.syms) >= 2*k.width {
		g1 := m.keySym(code, 0, 1)
		if g1 == 0 || g1 == 0x61 {
			t.Fatalf("group1 keysym=%#x（多组布局组选择错误）", g1)
		}
		t.Logf("group1 keysym=%#x", g1)
	}
	t.Logf("XKB ok: types=%d keys=%d a=%d", len(m.types), len(m.keys), code)
	for _, kc := range []uint8{38, 43, 59} {
		if k := m.keys[kc]; k != nil {
			t.Logf("keycode %d: width=%d groups=%d syms=%x", kc, k.width, k.numGroups(), k.syms)
		} else {
			t.Logf("keycode %d: <nil>", kc)
		}
	}
}
