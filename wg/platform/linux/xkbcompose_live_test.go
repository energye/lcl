//go:build linux

package linux

// libxkbcommon Compose/KeysymText 真机测试（VM 内执行；系统自带
// libxkbcommon 与 X11 locale 数据）。
import "testing"

func TestComposeDeadKey(t *testing.T) {
	c := NewCompose()
	if c == nil {
		t.Skip("libxkbcommon compose 不可用")
	}
	// dead_acute + e → é（en_US.UTF-8 标准序列）。
	if st, _ := c.Feed(0xfe51); st != ComposeComposing {
		t.Fatalf("dead_acute 未进入组合状态: %d", st)
	}
	st, txt := c.Feed('e')
	if st != ComposeComposed || txt != "é" {
		t.Fatalf("compose 结果 st=%d txt=%q", st, txt)
	}
	// 普通字符不做组合前缀时直接 NOTHING。
	if st, _ := c.Feed('h'); st != ComposeNothing {
		t.Fatalf("普通 h 状态=%d（不应进入组合）", st)
	}
}

func TestKeysymTextTrimNUL(t *testing.T) {
	if got := KeysymText('h'); got != "h" {
		t.Fatalf("KeysymText('h')=%q", got)
	}
	if got := KeysymText(0x01000000 | 0x4f60); got != "你" {
		t.Fatalf("Unicode keysym=%q", got)
	}
}
