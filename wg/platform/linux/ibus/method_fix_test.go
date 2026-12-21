//go:build linux

package ibus

// 本轮反馈修复的契约单测（不依赖真实 IME）：
// 候选/辅助文本必须交给系统面板（不设客户端自渲染能力位）；
// Ctrl+Space 触发器消费语义；键盘引擎判定。

import (
	"testing"

	"github.com/energye/lcl/wg/textinput"
)

// TestCapabilitiesRouteCandidatesToPanel 候选/辅助/属性必须由 IBus 面板
// 渲染：能力位与 GTK3/Qt 对齐，只含 PREEDIT(1<<0)|FOCUS(1<<3)|
// SURROUNDING(1<<5)；带 AUXILIARY(1<<1)/LOOKUP(1<<2)/PROPERTY(1<<4)
// 时 daemon 只把信号发给客户端（候选窗消失、顶栏中英/输入法指示不同步）。
func TestCapabilitiesRouteCandidatesToPanel(t *testing.T) {
	want := uint32(1<<0 | 1<<3 | 1<<5)
	if capAll != want {
		t.Fatalf("capAll=%#x，期望 %#x（GTK3/Qt 同口径）", capAll, want)
	}
	for _, bit := range []uint32{1 << 1, 1 << 2, 1 << 4} {
		if capAll&bit != 0 {
			t.Fatalf("capAll 含客户端自渲染能力位 %#x（面板将收不到候选/属性）", bit)
		}
	}
}

// TestHostIsWaylandUsesHostDisplay 锁定 X11 壳在 GNOME 会话（环境里同时
// 有 WAYLAND_DISPLAY）下不得误走 Wayland 光标坐标。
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

// TestIBusAttrClauses preedit 下划线属性→组合分段（rune 偏移）。
func TestIBusAttrClauses(t *testing.T) {
	attr := func(typ, val, beg, end uint32) []any {
		return []any{"IBusAttribute", []any{}, typ, val, beg, end}
	}
	attrs := []any{
		attr(1, 1, 0, 2), // 细线 0..2
		attr(1, 2, 2, 4), // 双线 2..4
		attr(1, 0, 4, 6), // 无下划线跳过
		attr(2, 1, 0, 6), // 前景色忽略
	}
	cl := ibusAttrClauses(attrs)
	if len(cl) != 2 {
		t.Fatalf("clauses=%d，期望 2", len(cl))
	}
	if cl[0].Kind != textinput.ClauseInput || cl[0].Range.Start != 0 || cl[0].Range.End != 2 {
		t.Fatalf("clause0=%+v", cl[0])
	}
	if cl[1].Kind != textinput.ClauseTarget || cl[1].Range.Start != 2 || cl[1].Range.End != 4 {
		t.Fatalf("clause1=%+v", cl[1])
	}
	// IBusText 属性列表外层：('IBusText', a{sv}, text, ('IBusAttrList', a{sv}, av))
	v := []any{"IBusText", []any{}, "nihao", []any{"IBusAttrList", []any{}, attrs}}
	text, got := ibusTextAttrs(v)
	if text != "nihao" || len(got) != len(attrs) {
		t.Fatalf("ibusTextAttrs=%q/%d", text, len(got))
	}
}

// TestConsumeTrigger Ctrl+Space 按下/抬起都消费；普通空格与
// Alt/Super 组合不拦截（留给系统输入源切换）。
func TestConsumeTrigger(t *testing.T) {
	m := New() // 无连接：triggerToggle 安全 no-op，只测判定/状态
	down := textinput.KeyInput{KeyVal: keySpace, State: modControl, Down: true}
	if !m.consumeTrigger(&down) {
		t.Fatalf("Ctrl+Space down 未消费")
	}
	if !m.triggerDown {
		t.Fatalf("triggerDown 未置位")
	}
	up := textinput.KeyInput{KeyVal: keySpace, State: modControl | modReleased, Down: false}
	if !m.consumeTrigger(&up) {
		t.Fatalf("Ctrl+Space up 未消费")
	}
	if m.triggerDown {
		t.Fatalf("triggerDown 未复位")
	}
	plain := textinput.KeyInput{KeyVal: keySpace, Down: true}
	if m.consumeTrigger(&plain) {
		t.Fatalf("普通空格被误消费")
	}
	alt := textinput.KeyInput{KeyVal: keySpace, State: modControl | modMod1, Down: true}
	if m.consumeTrigger(&alt) {
		t.Fatalf("Alt+Ctrl+Space 被误消费（应留给系统）")
	}
	super := textinput.KeyInput{KeyVal: keySpace, State: modControl | modMod4, Down: true}
	if m.consumeTrigger(&super) {
		t.Fatalf("Super+Ctrl+Space 被误消费（应留给系统）")
	}
}

// TestIsKeyboardEngine 键盘布局引擎与 IME 引擎判定。
func TestIsKeyboardEngine(t *testing.T) {
	for _, name := range []string{"", "xkb:us::eng", "xkb:cn::zh", "keyboard-us"} {
		if !isKeyboardEngine(name) {
			t.Fatalf("%q 应为键盘引擎", name)
		}
	}
	for _, name := range []string{"libpinyin", "pinyin", "table:wubi"} {
		if isKeyboardEngine(name) {
			t.Fatalf("%q 不应为键盘引擎", name)
		}
	}
}
