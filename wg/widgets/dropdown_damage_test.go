package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ddHeavyPage 带大量无关节点（模拟真实重页）的测试根组件；记录根 Build
// 次数，用来证明悬停/弹层交互没有触发整树重建。
type ddHeavyPage struct {
	ui.Base
	ctx    *ui.BuildContext
	child  ui.Widget
	x, y   float32
	builds int
}

func (p *ddHeavyPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	p.ctx = ctx
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(250, 250, 250))}).SetSize2(800, 600)
	for i := 0; i < 600; i++ {
		b := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(235, 235, 235))}).SetSize2(20, 10)
		b.SetPositionKeepSize(true)
		b.SetStackPosition(geom.Pt(float32((i%40)*20), float32((i/40)*10)))
		root.Add(b)
	}
	n := ctx.Build(p.child)
	n.SetPositionKeepSize(true)
	n.SetStackPosition(geom.Pt(p.x, p.y))
	root.Add(n)
	return root
}

// TestDropdownInteractionLocalDamage 锁定交互帧只重画局部：
//   - 触发按钮 hover 原地刷视觉，不重建根组件，伤害不超过按钮阴影区；
//   - 打开/关闭菜单只脏浮层矩形（含阴影/箭头），不得整屏 Invalidate；
//   - 菜单项 hover 只脏行区域；关闭后底层像素原样恢复。
func TestDropdownInteractionLocalDamage(t *testing.T) {
	th := theme.Light()
	trigger := NewButton("Trigger")
	trigger.Type = TypePrimary
	d := NewDropdown(trigger,
		&MenuItem{Key: "a", Label: "Item One"},
		&MenuItem{Key: "b", Label: "Item Two"},
	)
	d.Trigger = []DropdownTrigger{DropdownClick}
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(800, 600)
	p := &ddHeavyPage{child: d, x: 80, y: 80}
	c.MountWidget(p)
	frame(t, c)
	frame(t, c)
	if p.builds != 1 {
		t.Fatalf("初始根 Build 次数=%d，期望 1", p.builds)
	}
	before := c.Snapshot()

	btn := ddFind(c, "button")
	if btn == nil {
		t.Fatal("缺少触发按钮")
	}
	// ① 按钮 hover：原地刷新（节点身份不变、根不重建、伤害局部）。
	ddMove(c, btn.BoundsInRoot().Center())
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if p.builds != 1 {
		t.Fatalf("按钮 hover 触发了整树重建：builds=%d", p.builds)
	}
	btn = ddFind(c, "button")
	if btn == nil {
		t.Fatal("hover 后缺少触发按钮")
	}
	if !st.Presented || st.DamageArea <= 0 || st.DamageArea > 20000 {
		t.Fatalf("按钮 hover 伤害不局部：presented=%v damage=%v area=%.0f", st.Presented, st.Damage, st.DamageArea)
	}
	if btn.Box() == nil || btn.Box().Fill.Color != th.Color.PrimaryHover {
		t.Fatalf("按钮 hover 底色未切换：%+v", btn.Box())
	}
	ddMove(c, geom.Pt(700, 550))
	st, _ = c.FrameOnce()
	if p.builds != 1 || !st.Presented || st.DamageArea > 20000 {
		t.Fatalf("按钮 hover 移出帧异常：builds=%d presented=%v area=%.0f", p.builds, st.Presented, st.DamageArea)
	}

	// ② 打开菜单：局部伤害，不得整屏。
	d.Show(p.ctx)
	st, _ = c.FrameOnce()
	if c.Overlay().Count() != 1 {
		t.Fatalf("Show 后浮层数=%d，期望 1", c.Overlay().Count())
	}
	if p.builds != 1 {
		t.Fatalf("Show 触发整树重建：builds=%d", p.builds)
	}
	if !st.Presented || st.DamageArea <= 0 || st.DamageArea > 120000 {
		t.Fatalf("菜单 Show 未局部重画：presented=%v damage=%v area=%.0f", st.Presented, st.Damage, st.DamageArea)
	}
	if st.Damage.Max.X >= 400 || st.Damage.Max.Y >= 400 {
		t.Fatalf("菜单 Show 伤害扩散到整屏：%v", st.Damage)
	}

	// ③ 菜单项 hover：仅行区域，不重建根。
	row := ddRowByText(c.Overlay().Root(), "Item One")
	if row == nil {
		t.Fatal("找不到菜单项")
	}
	ddMove(c, row.BoundsInRoot().Center())
	st, _ = c.FrameOnce()
	if p.builds != 1 {
		t.Fatalf("菜单项 hover 触发整树重建：builds=%d", p.builds)
	}
	if !st.Presented || st.DamageArea <= 0 || st.DamageArea > 60000 {
		t.Fatalf("菜单项 hover 伤害不局部：presented=%v damage=%v area=%.0f", st.Presented, st.Damage, st.DamageArea)
	}
	row = ddRowByText(c.Overlay().Root(), "Item One")
	if row.Box() == nil || row.Box().Fill.Color != th.Color.FillHover {
		t.Fatalf("菜单项 hover 未切换悬停底：%+v", row.Box())
	}

	// ④ 关闭：局部重画并恢复底层像素。
	ddMove(c, geom.Pt(700, 550))
	frame(t, c)
	d.Close()
	st, _ = c.FrameOnce()
	if c.Overlay().Count() != 0 {
		t.Fatalf("Close 后浮层数=%d，期望 0", c.Overlay().Count())
	}
	if p.builds != 1 {
		t.Fatalf("Close 触发整树重建：builds=%d", p.builds)
	}
	if !st.Presented || st.DamageArea <= 0 || st.DamageArea > 120000 {
		t.Fatalf("菜单 Close 未局部重画：presented=%v damage=%v area=%.0f", st.Presented, st.Damage, st.DamageArea)
	}
	after := c.Snapshot()
	for _, pt := range []geom.Point{{X: 100, Y: 130}, {X: 150, Y: 150}, {X: 165, Y: 180}} {
		r0, g0, b0 := pxRGB(before, int(pt.X), int(pt.Y))
		r1, g1, b1 := pxRGB(after, int(pt.X), int(pt.Y))
		if r0 != r1 || g0 != g1 || b0 != b1 {
			t.Fatalf("关闭后 (%v) 底层像素未恢复：before=(%d,%d,%d) after=(%d,%d,%d)", pt, r0, g0, b0, r1, g1, b1)
		}
	}
}
