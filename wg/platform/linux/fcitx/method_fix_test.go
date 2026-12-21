//go:build linux

package fcitx

// Ctrl+Space 局部触发器契约（GNOME Wayland 无 fcitx 全局抓键）：
// 按下/抬起都消费；普通空格与 Alt/Super 组合放行。

import (
	"testing"

	"github.com/energye/lcl/wg/textinput"
)

// TestHostIsWaylandUsesHostDisplay 锁定 X11 壳在 GNOME 会话下不得误走
// Wayland 光标坐标。
func TestHostIsWaylandUsesHostDisplay(t *testing.T) {
	h := displayHost{d: "x11::0"}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if hostIsWayland(h, 1) {
		t.Fatalf("HostDisplay=x11 被环境变量误判为 Wayland")
	}
	h.d = "wayland:wayland-0"
	if !hostIsWayland(h, 1) {
		t.Fatalf("HostDisplay=wayland 未判定为 Wayland")
	}
}

type displayHost struct{ d string }

func (displayHost) Scale(uintptr) float32 { return 1 }
func (displayHost) RequestFrame()         {}
func (h displayHost) HostDisplay(uintptr) string {
	return h.d
}

func TestConsumeTriggerCtrlSpace(t *testing.T) {
	m := New() // 无连接：Toggle 快速失败，只测判定/状态
	down := textinput.KeyInput{KeyVal: keySpaceVal, State: ibusModControl, Down: true}
	if !m.consumeTrigger(&down) {
		t.Fatalf("Ctrl+Space down 未消费")
	}
	if !m.triggerDown {
		t.Fatalf("triggerDown 未置位")
	}
	up := textinput.KeyInput{KeyVal: keySpaceVal, State: ibusModControl | (1 << 30), Down: false}
	if !m.consumeTrigger(&up) {
		t.Fatalf("Ctrl+Space up 未消费")
	}
	if m.triggerDown {
		t.Fatalf("triggerDown 未复位")
	}
	if m.consumeTrigger(&textinput.KeyInput{KeyVal: keySpaceVal, Down: true}) {
		t.Fatalf("普通空格被误消费")
	}
	if m.consumeTrigger(&textinput.KeyInput{KeyVal: keySpaceVal, State: ibusModControl | ibusModMod1, Down: true}) {
		t.Fatalf("Alt+Ctrl+Space 被误消费")
	}
	if m.consumeTrigger(&textinput.KeyInput{KeyVal: keySpaceVal, State: ibusModControl | ibusModMod4, Down: true}) {
		t.Fatalf("Super+Ctrl+Space 被误消费")
	}
}
