package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
)

func dpClickNode(c *wg.Container, p geom.Point) {
	now := time.Now()
	for _, k := range []input.PointerKind{input.PointerEnter, input.PointerHover, input.PointerDown, input.PointerUp} {
		c.PushEvent(&input.PointerEvent{Kind: k, Pointer: input.MousePointer, Device: input.DeviceMouse,
			Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	}
}

// TestDatePickerRangeTimeConfirm 确定按钮官方语义（rc-picker 4.11.3
// Footer/triggerPartConfirm，UMD 实测）：活动端非空即可用（空另一端不算
// 无效）；仅一端时点确定切到空端并保持面板、不提交；两端齐才升序提交关闭。
func TestDatePickerRangeTimeConfirm(t *testing.T) {
	d := NewDatePicker()
	d.Range = true
	d.ShowTime = true
	d.Value, d.Value2 = time.Time{}, time.Time{}
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	var v1, v2 time.Time
	d.OnChangeRange = func(a, b time.Time) { v1, v2 = a, b }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)

	find := func(label, text string) *scene.Node {
		var out *scene.Node
		c.Scene().Walk(func(n *scene.Node) bool {
			if out == nil && n.HitSpec().Label == label && (text == "" || dpTestText(n) == text) {
				out = n
			}
			return true
		})
		return out
	}
	click := func(n *scene.Node) {
		if n == nil {
			t.Fatal("点击目标不存在")
		}
		dpClickNode(c, n.BoundsInRoot().Center())
		frame(t, c)
		frame(t, c)
	}

	// 开面板：活动端（起）为空 → 确定禁用。
	ok := find("date-footer-ok", "")
	if ok == nil {
		t.Fatal("开面板初始未找到确定按钮")
	}
	if !ok.HitSpec().Disabled {
		t.Fatal("开面板初始确定应禁用（活动端空）")
	}
	// 选起点：活动端非空 → 确定可用（官方不看另一端）。
	click(find("date-cell", "5"))
	if ok := find("date-footer-ok", ""); ok == nil || ok.HitSpec().Disabled {
		t.Fatal("选起点后确定应可用（官方只看活动端）")
	}
	// 点确定：另一端为空 → 切到止端保持面板，不提交。
	click(find("date-footer-ok", ""))
	if d.activeEnd != 1 {
		t.Fatalf("仅一端时确定应切到止端，activeEnd=%d", d.activeEnd)
	}
	if !d.panelOpen {
		t.Fatal("仅一端时确定不应关面板")
	}
	if !v1.IsZero() || !v2.IsZero() {
		t.Fatalf("仅一端时确定不应提交，got (%v, %v)", v1, v2)
	}
	// 止端活动且为空 → 确定回到禁用（Footer 活动端语义）。
	if ok := find("date-footer-ok", ""); ok == nil || !ok.HitSpec().Disabled {
		t.Fatal("切到空止端后确定应禁用")
	}
	// 选止点 → 确定可用 → 提交升序并关闭。
	click(find("date-cell", "12"))
	if ok := find("date-footer-ok", ""); ok == nil || ok.HitSpec().Disabled {
		t.Fatal("选止点后确定应可用")
	}
	click(find("date-footer-ok", ""))
	if d.panelOpen {
		t.Fatal("两端齐后确定应关闭面板")
	}
	want1 := time.Date(2026, 11, 5, 9, 0, 0, 0, time.Local)
	want2 := time.Date(2026, 11, 12, 9, 0, 0, 0, time.Local)
	if !v1.Equal(want1) || !v2.Equal(want2) {
		t.Fatalf("提交区间=(%v, %v)，want (%v, %v)", v1, v2, want1, want2)
	}
}
