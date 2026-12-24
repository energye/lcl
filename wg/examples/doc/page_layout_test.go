package doc

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func layoutFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func layoutFindHorizontalBar(c *wg.Container) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "scrollbar" {
			b := n.BoundsInRoot()
			if b.W() > b.H() {
				out = n
			}
		}
		return true
	})
	return out
}

func layoutMeta(fixedW float32) Meta {
	return Meta{
		ID: "layout-probe", Title: "Layout Probe", Group: GroupFeedback,
		What: []string{"layout probe"},
		Demos: []Demo{{Title: "demo", Note: "note", Build: func(*ui.BuildContext) ui.Widget {
			return Node(func(*ui.BuildContext) *scene.Node {
				n := scene.Box(scene.BoxSpec{}).SetSize2(320, 40)
				if fixedW > 0 {
					n.SetSize2(fixedW, 40)
				}
				n.SetHitLabel("layout-demo")
				return n
			})
		}}},
	}
}

func TestPageFillsViewportAndFollowsResize(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 800)
	c.MountWidget(Page(layoutMeta(0)))
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	pane := layoutFind(c, "scroll-both")
	if pane == nil {
		t.Fatal("未找到页面滚动视口 scroll-both")
	}
	if got := pane.BoundsInRoot(); got != geom.RectXYWH(0, 0, 1100, 800) {
		t.Fatalf("页面滚动视口未铺满窗口: %v，期望 (0,0)-(1100,800)", got)
	}
	card := layoutFind(c, "demo-card")
	if card == nil {
		t.Fatal("未找到 demo-card")
	}
	if w := card.BoundsInRoot().W(); w != 1020 {
		t.Fatalf("默认窗口卡片宽=%v，期望版心宽 1020", w)
	}

	c.Resize(1500, 900)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := layoutFind(c, "scroll-both").BoundsInRoot(); got != geom.RectXYWH(0, 0, 1500, 900) {
		t.Fatalf("resize 后视口未跟随: %v", got)
	}
	if w := layoutFind(c, "demo-card").BoundsInRoot().W(); w != 1420 {
		t.Fatalf("窗口放大后卡片宽=%v，期望版心宽 1420", w)
	}

	c.Resize(650, 700)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := layoutFind(c, "scroll-both").BoundsInRoot(); got != geom.RectXYWH(0, 0, 650, 700) {
		t.Fatalf("缩小后视口未跟随: %v", got)
	}
	card = layoutFind(c, "demo-card")
	if w := card.BoundsInRoot().W(); w != 640 {
		t.Fatalf("窄窗卡片宽=%v，期望最小版心宽 640", w)
	}
	bar := layoutFindHorizontalBar(c)
	if bar == nil {
		t.Fatal("窄窗固定最小版心宽应出现横向滚动条")
	}
	b := bar.BoundsInRoot()
	if b.Max.X > 650 || b.Max.X < 646 || b.Max.Y > 700 || b.Max.Y < 690 {
		t.Fatalf("横向滚动条未贴窗口右下边缘: %v", b)
	}
}

func TestPageHorizontalScrollForFixedWideDemo(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(900, 700)
	c.MountWidget(Page(layoutMeta(1200)))
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	demo := layoutFind(c, "layout-demo")
	if demo == nil {
		t.Fatal("未找到固定宽 demo")
	}
	if demo.BoundsInRoot().W() != 1200 {
		t.Fatalf("固定宽 demo 被压窄: %v", demo.BoundsInRoot())
	}
	bar := layoutFindHorizontalBar(c)
	if bar == nil {
		t.Fatal("固定宽内容超出视口应出现横向滚动条，而不是静默裁切")
	}
	if b := bar.BoundsInRoot(); b.Max.X > 900 || b.Max.X < 896 {
		t.Fatalf("横向滚动条未贴右缘: %v", b)
	}
}
