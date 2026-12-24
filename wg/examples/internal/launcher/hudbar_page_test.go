package launcher

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func TestHudDocPageFillsAboveBar(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1000, 700)
	meta := doc.Meta{
		ID: "hud-page-probe", Title: "HUD Page Probe", Group: doc.GroupFeedback,
		What: []string{"fill probe"},
		Demos: []doc.Demo{{Title: "demo", Note: "note", Build: func(*ui.BuildContext) ui.Widget {
			return doc.Node(func(*ui.BuildContext) *scene.Node { return scene.Box(scene.BoxSpec{}).SetSize2(320, 40) })
		}}},
	}
	c.MountWidget(wrapWithHud(c, doc.Page(meta)))
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var pane, hud *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "scroll-both" && pane == nil {
			pane = n
		}
		if n.HitSpec().Label == "route-hud" && hud == nil {
			hud = n
		}
		return pane == nil || hud == nil
	})
	if pane == nil {
		t.Fatal("未找到页面滚动视口")
	}
	if hud == nil {
		t.Fatal("未找到状态条 route-hud")
	}
	if got, want := pane.BoundsInRoot(), geom.RectXYWH(0, 0, 1000, 700-hudBarHeight); got != want {
		t.Fatalf("页面滚动视口=%v，期望铺满状态条上方 %v", got, want)
	}
	if got, want := hud.BoundsInRoot(), geom.RectXYWH(0, 700-hudBarHeight, 1000, hudBarHeight); got != want {
		t.Fatalf("状态条=%v，期望贴满窗口底部 %v", got, want)
	}
}
