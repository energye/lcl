package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type growContent struct {
	ui.Base
	h float32
}

func (g *growContent) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(g)
	return scene.Box(scene.BoxSpec{}).SetSize2(300, g.h)
}

func (g *growContent) Grow(h float32) {
	g.h = h
	g.MarkDirty()
}

type scrollExtentPage struct {
	ui.Base
	sc *Scroll
	gc *growContent
}

func (p *scrollExtentPage) Build(ctx *ui.BuildContext) *scene.Node {
	return ctx.Build(p.sc)
}

// 内容在 Scroll 根组件不重建的情况下增高（子槽位局部重建）后，滚轮/滚动条
// 量程必须按布局后的实时内容刷新；否则滚轮被 Build 期旧 max 钳住，滚不到
// 新增内容（Form 示例页动态卡增高后末尾卡片不可达根因）。
func TestScrollWheelReachesGrownContent(t *testing.T) {
	for _, axis := range []scene.Axis{scene.Vertical, scene.Both} {
		gc := &growContent{h: 200}
		sc := &Scroll{Axis: axis, Width: 300, Height: 100, Child: gc}
		c := wg.NewHeadless(wg.DefaultOptions())
		c.Resize(340, 160)
		c.MountWidget(&scrollExtentPage{sc: sc, gc: gc})
		frame(t, c)
		// 初始：内容 200，视口 100，max=100。
		for i := 0; i < 10; i++ {
			c.PushEvent(&input.WheelEvent{Pos: geom.Pt(150, 50), Delta: geom.Pt(0, 100), Time: time.Now()})
			frame(t, c)
		}
		if got := sc.Offset; got < 99 {
			t.Fatalf("axis=%v 初始滚轮未到 max: off=%.0f", axis, got)
		}
		// 内容增高到 700（子槽位局部重建，Scroll 根不重建）。
		gc.Grow(700)
		frame(t, c)
		frame(t, c)
		for i := 0; i < 10; i++ {
			c.PushEvent(&input.WheelEvent{Pos: geom.Pt(150, 50), Delta: geom.Pt(0, 100), Time: time.Now()})
			frame(t, c)
		}
		if got, want := sc.Offset, float32(600); got < want-1 {
			t.Fatalf("axis=%v 内容增高后滚轮被旧量程卡住: off=%.0f want=%.0f", axis, got, want)
		}
		if axis == scene.Both {
			barV, _ := sc.Bar()
			if barV == nil || barV.Max < 599 {
				t.Fatalf("纵向滚动条 Max 未刷新: %+v", barV)
			}
		} else if sc.bar == nil || sc.bar.Max < 599 {
			t.Fatalf("滚动条 Max 未刷新: %+v", sc.bar)
		}
		c.Close()
	}
}
