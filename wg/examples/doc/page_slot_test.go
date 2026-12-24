package doc

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type slotProbeChild struct {
	ui.Base
	builds int
}

func (c *slotProbeChild) Build(ctx *ui.BuildContext) *scene.Node {
	c.builds++
	ctx.BindState(c)
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(40, 110, 220))}).SetSize2(32, 18)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "slot-probe"})
	return n
}

type slotWrapPage struct {
	ui.Base
	builds int
	child  ui.Widget
}

func (w *slotWrapPage) Build(ctx *ui.BuildContext) *scene.Node {
	w.builds++
	return ctx.Build(w.child)
}

// TestPageDemoSlotLocalDirty 文档页每个 Demo 独立子槽位：
// Demo 内子组件状态变化只重建该子 Slot，Demo.Build 与页面根壳不重建；
// 预构建（Demo.Build 内 ctx.Build）同样落到该 Demo 槽位。
func TestPageDemoSlotLocalDirty(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 640)

	child := &slotProbeChild{}
	childBuilds := 0
	eager := &slotProbeChild{}
	eagerDemoBuilds := 0
	meta := Meta{
		ID: "slot-probe", Title: "T",
		Demos: []Demo{
			{Title: "direct", Build: func(ctx *ui.BuildContext) ui.Widget {
				childBuilds++
				return child
			}},
			{Title: "eager", Build: func(ctx *ui.BuildContext) ui.Widget {
				eagerDemoBuilds++
				row := scene.Flex(scene.Horizontal, 0)
				row.Add(ctx.Build(eager))
				return Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
		},
	}
	wrap := &slotWrapPage{child: Page(meta)}
	c.MountWidget(wrap)
	frame := func() {
		t.Helper()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		frame()
	}
	if wrap.builds != 1 || childBuilds != 1 || eagerDemoBuilds != 1 || child.builds != 1 || eager.builds != 1 {
		t.Fatalf("首帧构建次数: wrap=%d direct demo=%d child=%d eager demo=%d eager=%d",
			wrap.builds, childBuilds, child.builds, eagerDemoBuilds, eager.builds)
	}

	// 直接返回子组件的 Demo：子组件状态变化只重建子 Slot。
	child.MarkDirty()
	frame()
	if wrap.builds != 1 || childBuilds != 1 || eagerDemoBuilds != 1 {
		t.Fatalf("子组件状态变化不应重建 Demo/页面壳: wrap=%d direct=%d eagerDemo=%d",
			wrap.builds, childBuilds, eagerDemoBuilds)
	}
	if child.builds != 2 || eager.builds != 1 {
		t.Fatalf("子组件应局部重建一次: child=%d eager=%d", child.builds, eager.builds)
	}

	// 预构建 Demo 内 ctx.Build 的子组件：同样只重建自身 Slot。
	eager.MarkDirty()
	frame()
	if wrap.builds != 1 || childBuilds != 1 || eagerDemoBuilds != 1 {
		t.Fatalf("预构建子组件状态变化不应重建 Demo/页面壳: wrap=%d direct=%d eagerDemo=%d",
			wrap.builds, childBuilds, eagerDemoBuilds)
	}
	if child.builds != 2 || eager.builds != 2 {
		t.Fatalf("预构建子组件应局部重建一次: child=%d eager=%d", child.builds, eager.builds)
	}
}
