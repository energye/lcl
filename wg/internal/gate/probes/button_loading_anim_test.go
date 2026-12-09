//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	framepkg "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// TestProbeButtonLoadingAnim 验证 Button loading 旋转走 Ticker 节点级
// 通道：动画帧伤害≈图标矩形（≤1.5× 包围盒）、保层缓存；图标被滚动
// 视口裁剪时动画帧零伤害零呈现（CPU 不随视口/可见性浪费）。
func TestProbeButtonLoadingAnim(t *testing.T) {
	// ① 可见：单 loading 按钮，10 帧动画 tick。
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 260)
	clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c.SetClock(clk)
	btn := &widgets.Button{Text: "加载中", Type: widgets.TypePrimary, Loading: true}
	page := &loadingVisiblePage{btn: btn}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()

	var maxArea float32
	var p95DS []time.Duration
	iconArea := page.iconW * page.iconH
	for i := 0; i < 10; i++ {
		t0 := time.Now()
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		p95DS = append(p95DS, time.Since(t0))
		if !st.Presented {
			t.Fatalf("动画帧 %d 未呈现（应只有图标伤害区重画）", i)
		}
		if a := st.DamageArea; a > maxArea {
			maxArea = a
		}
	}
	if maxArea > iconArea*1.5 {
		t.Fatalf("动画帧伤害面积 %.0f 超过图标包围盒 1.5×（%.0f；图标 %.0f×%.0f）",
			maxArea, iconArea*1.5, page.iconW, page.iconH)
	}
	t.Logf("visible: icon=%.0f×%.0f area=%.1f maxDamage=%.0f p95=%v",
		page.iconW, page.iconH, iconArea, maxArea, framepkg.Percentile(p95DS, 95))
	// ② 滚出视口：按钮在 120 高视口下方，动画帧应零伤害（不呈现）。
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(420, 260)
	clk2 := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c2.SetClock(clk2)
	btn2 := &widgets.Button{Text: "加载中", Type: widgets.TypePrimary, Loading: true}
	page2 := &loadingScrollPage{btn: btn2}
	c2.MountWidget(page2)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk2.Advance()
	presented := 0
	for i := 0; i < 10; i++ {
		st, err := c2.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk2.Advance()
		if st.Presented {
			presented++
		}
	}
	if presented != 0 {
		t.Fatalf("按钮被滚出视口后动画帧仍有 %d 帧呈现（应零伤害零呈现）", presented)
	}
	t.Logf("offscreen: presented=0/10")
}

type loadingVisiblePage struct {
	ui.Base
	btn          *widgets.Button
	iconW, iconH float32
}

func (p *loadingVisiblePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.iconW = ui.MetricsFor(ctx.ThemeOr(), p.btn.Size).Font
	p.iconH = p.iconW
	// Ticker 回调里需要节点；用 ClickLabel 锚点即可找到图标节点。
	col := scene.Flex(scene.Vertical, 12)
	n := p.btn.Build(ctx)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "loading-button", Cursor: scene.CursorPointer})
	col.Add(n)
	root := scene.Box(scene.BoxSpec{}, col)
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}

type loadingScrollPage struct {
	ui.Base
	btn *widgets.Button
}

func (p *loadingScrollPage) Build(ctx *ui.BuildContext) *scene.Node {
	// 视口 120 高；按钮放在 300px 高的空白下方 → 初始即被裁剪。
	spacer := scene.Box(scene.BoxSpec{}).SetHeight(300)
	col := scene.Flex(scene.Vertical, 12)
	col.Add(spacer)
	col.Add(p.btn.Build(ctx))
	scr := &widgets.Scroll{Axis: scene.Vertical, Width: 380, Height: 120}
	scr.Child = nodeWidget{n: col}
	root := scene.Box(scene.BoxSpec{}, scr.Build(ctx))
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}
