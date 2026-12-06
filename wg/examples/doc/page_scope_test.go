package doc

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// TestPageDemoBuildHasScrollScope 文档页的 Demo 必须在页面 Scroll 作用域
// 内构建（ctx.Scroll != nil），否则依赖滚动视口的组件（Affix）整页惰性。
func TestPageDemoBuildHasScrollScope(t *testing.T) {
	var scopeSeen bool
	zero := float32(0)
	aff := widgets.NewAffix(&widgets.Label{Text: "pin"})
	aff.OffsetBottom = &zero
	meta := Meta{
		ID: "scope-probe", Title: "T",
		Demos: []Demo{{Title: "d", Build: func(ctx *ui.BuildContext) ui.Widget {
			scopeSeen = ctx.Scroll != nil
			return Node(func(ctx *ui.BuildContext) *scene.Node {
				col := scene.Flex(scene.Vertical, 0)
				col.Add(scene.Box(scene.BoxSpec{}).SetSize2(20, 800))
				col.Add(aff.Build(ctx))
				col.Add(scene.Box(scene.BoxSpec{}).SetSize2(20, 800))
				return col
			})
		}}},
	}
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(900, 700)
	c.MountWidget(Page(meta))
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if !scopeSeen {
		t.Fatal("Demo Build 未获得滚动作用域（ctx.Scroll=nil）")
	}
	if !aff.Affixed() {
		t.Fatal("Affix 在 doc 页面组合中未生效")
	}
}

// demoProbe 记录最近一次构建的节点（固定内容的几何证据）。
type demoProbe struct{ node *scene.Node }

func (p *demoProbe) Build(*ui.BuildContext) *scene.Node {
	p.node = scene.Box(scene.BoxSpec{}).SetSize2(100, 24)
	return p.node
}

// TestPageAffixPinsWhileScrolling 文档页真实滚轮滚动后，Affix 必须钉在
// 页面滚动视口内（几何数值判定，非“看起来像”）。
func TestPageAffixPinsWhileScrolling(t *testing.T) {
	top := float32(100)
	probe := &demoProbe{}
	aff := widgets.NewAffix(probe)
	aff.OffsetTop = &top
	meta := Meta{
		ID: "pin-probe", Title: "T",
		Demos: []Demo{{Title: "d", Build: func(ctx *ui.BuildContext) ui.Widget {
			return Node(func(ctx *ui.BuildContext) *scene.Node {
				col := scene.Flex(scene.Vertical, 0)
				col.Add(scene.Box(scene.BoxSpec{}).SetSize2(20, 800))
				col.Add(aff.Build(ctx))
				col.Add(scene.Box(scene.BoxSpec{}).SetSize2(20, 800))
				return col
			})
		}}},
	}
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(900, 700)
	c.MountWidget(Page(meta))
	frame := func() {
		t.Helper()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		frame()
	}
	if aff.Affixed() {
		t.Fatal("未滚动前不应固定")
	}
	// 真实滚轮路径：页面 Scroll 消费滚轮并 RequestFrame。
	for i := 0; i < 12 && !aff.Affixed(); i++ {
		c.PushEvent(&input.WheelEvent{Pos: geom.Pt(400, 300), Delta: geom.Pt(0, 120), Time: time.Now()})
		frame()
	}
	if !aff.Affixed() {
		t.Fatal("滚过阈值后 Affix 未固定")
	}
	frame() // 翻转后的结构切换帧
	var vp geom.Rect
	c.Scene().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "scroll-both" {
			vp = n.BoundsInRoot()
			return false
		}
		return true
	})
	if vp.W() <= 0 {
		t.Fatal("未找到页面滚动视口")
	}
	if probe.node == nil {
		t.Fatal("固定内容未构建")
	}
	y := probe.node.BoundsInRoot().Min.Y
	if d := y - (vp.Min.Y + 100); d > 0.5 || d < -0.5 {
		t.Fatalf("固定内容 y = %v，应视口顶+100 = %v", y, vp.Min.Y+100)
	}
	// 继续滚动：钉住位置不漂移。
	for i := 0; i < 4; i++ {
		c.PushEvent(&input.WheelEvent{Pos: geom.Pt(400, 300), Delta: geom.Pt(0, 120), Time: time.Now()})
		frame()
	}
	if got := probe.node.BoundsInRoot().Min.Y; got != y {
		t.Fatalf("滚动中固定内容漂移: %v → %v", y, got)
	}
}
