package launcher

// app 顶部主题切换契约：Segmented 浅/深（专属标签 theme-mode），点击走
// Container.SetTheme 整窗换肤（与文档页 themeHeader 同语义：FromSeed
// 保 seed、只改明暗；浮层广播/窗口底跟随由引擎处理）。

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// themeProbePage 记录最近一次 Build 的主题底色（换肤后应变为新主题）。
type themeProbePage struct {
	ui.Base
	bg geom.Color
}

func (p *themeProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	if th := ctx.ThemeOr(); th != nil {
		p.bg = th.Color.Background
	}
	col := scene.Flex(scene.Vertical, 0)
	box := scene.Box(scene.BoxSpec{})
	box.SetSize2(120, 60)
	col.Add(box)
	return col
}

// isDarkBG 按背景亮度判定暗色主题（FromSeed 派生的暗色 Name 仍是
// "seed"，不能用 Name=="dark" 判断）。
func isDarkBG(c geom.Color) bool { return c.R < 128 }

func TestZoomBarThemeSwitch(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 400)
	page := &themeProbePage{}
	c.MountWidget(wrapAppWithZoom(c, page))
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	light := page.bg
	if light == (geom.Color{}) || isDarkBG(light) {
		t.Fatalf("初始主题底色=%v，应为浅色", light)
	}

	// theme-mode 标签命中两个分段项（HitOpaque）。
	items := func() []*scene.Node {
		var out []*scene.Node
		c.Walk(func(n *scene.Node) bool {
			h := n.HitSpec()
			if h.Label == "theme-mode" && h.Behavior == scene.HitOpaque {
				out = append(out, n)
			}
			return true
		})
		return out
	}
	click := func(n *scene.Node) {
		p := n.BoundsInRoot().Center()
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now.Add(10 * time.Millisecond)})
	}

	// 深色：第二段 → 整窗换肤（组件树按新主题重建）。
	its := items()
	if len(its) != 2 {
		t.Fatalf("theme-mode 分段项=%d，期望 2", len(its))
	}
	click(its[1])
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	dark := page.bg
	if !isDarkBG(dark) || dark == light {
		t.Fatalf("点击深色后主题底色=%v（初始 %v），应变为暗色", dark, light)
	}
	// 切回浅色：第一段。
	its = items()
	click(its[0])
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if back := page.bg; back != light {
		t.Fatalf("切回浅色后主题底色=%v，应回到初始 %v", back, light)
	}
	// 工具栏仍在（换肤后包装未丢）。
	if n := len(items()); n != 2 {
		t.Fatalf("换肤后 theme-mode 分段项=%d，期望 2", n)
	}
}
