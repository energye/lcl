//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	framepkg "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 布局协议单遍化的 §6A 探针（layout-single-pass T6）：
//   - 深 fill 链（12 层 × 4 实例）：布局计数 ≤2×nodes；点选重建帧 ≤8ms；
//     最大化帧 ≤16ms（headless 口径）。
//   - Calendar Width=0 填充路径与定宽路径点选帧同阶（≤2× + 2ms，且 ≤16ms）。

// probeFillChain 构造深 fillWidth 链（与 examples/layout 压测卡同形）。
func probeFillChain(ctx *ui.BuildContext) *scene.Node {
	cur := (&widgets.Label{Text: "31"}).Build(ctx)
	const depth = 12
	for i := 0; i < depth; i++ {
		var n *scene.Node
		switch i % 4 {
		case 0:
			n = scene.Flex(scene.Horizontal, 0).SetHeight(116)
		case 1:
			n = scene.Flex(scene.Vertical, 0).SetPadding(geom.InLTRB(8, 0, 8, 0))
		case 2:
			n = scene.Flex(scene.Vertical, 0)
		default:
			n = scene.Flex(scene.Horizontal, 0).SetHeight(24)
		}
		n.Add(cur)
		cur = n.SetFillWidth(true)
	}
	return cur
}

// layoutStressPage 是压测页：4 实例深 fill 链 + 点选整页重建按钮。
type layoutStressPage struct {
	ui.Base
	btn    *widgets.Button
	clicks int
}

func (p *layoutStressPage) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	if p.btn == nil {
		p.btn = &widgets.Button{Size: ui.SizeSmall}
	}
	p.btn.Text = "点选整页重建"
	p.btn.OnClick = func() {
		p.clicks++
		p.btn.MarkDirty()
	}
	col := scene.Flex(scene.Vertical, 12)
	col.SetHit(scene.HitSpec{Label: "layout-stress"})
	col.Add((&widgets.Label{Text: "深 fill 链压测"}).Build(ctx))
	row := scene.Flex(scene.Horizontal, 12)
	for i := 0; i < 4; i++ {
		stage := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.SurfaceSunken),
			Border: scene.Stroke(th.Color.Border, 1),
			Radius: th.Radius.Base,
		})
		stage.SetWidth(210)
		stage.SetPadding(geom.InLTRB(8, 8, 8, 8))
		stage.SetHit(scene.HitSpec{Label: "layout-stress-stage"})
		stage.Add(probeFillChain(ctx))
		row.Add(stage)
	}
	col.Add(row)
	btnWrap := scene.Flex(scene.Horizontal, 0)
	btnWrap.Add(p.btn.Build(ctx))
	btnWrap.SetHit(scene.HitSpec{Label: "layout-stress-btn"})
	col.Add(btnWrap)
	root := scene.Box(scene.BoxSpec{}, col)
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	root.SetHit(scene.HitSpec{Label: "layout-stress-root"})
	return root
}

func layoutProbeFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func layoutProbeClick(c *wg.Container, n *scene.Node) time.Duration {
	b := n.BoundsInRoot()
	pt := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	t0 := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Buttons: input.ButtonLeft,
		ClickCount: 1, Time: time.Now()})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		panic(err)
	}
	return time.Since(t0)
}

// TestProbeLayoutFillChainStress 深 fill 链计数与点选/最大化帧预算。
func TestProbeLayoutFillChainStress(t *testing.T) {
	const vw, vh = 1080, 1100
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c.SetClock(clk)
	page := &layoutStressPage{}

	scene.ResetLayoutStats()
	scene.SetLayoutCountEnabled(true)
	t0 := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(t0)
	scene.SetLayoutCountEnabled(false)
	st := scene.LayoutStatsSnapshot()
	nodes := c.Scene().Count()
	if st.Computes > uint64(2*nodes) {
		t.Fatalf("挂载帧布局计数 %d > 2×nodes=%d（byKind %v）", st.Computes, 2*nodes, st.ByKind)
	}
	if mountCost > 80*time.Millisecond {
		t.Fatalf("压测页挂载首帧 %v，阈值 80ms", mountCost)
	}
	clk.Advance()

	// 点选整页重建：click → 重建 + 全页布局，≤8ms（best-of-5）。
	var clickBest time.Duration
	for i := 0; i < 5; i++ {
		btn := layoutProbeFind(c, "layout-stress-btn")
		if btn == nil {
			t.Fatal("重建按钮不存在")
		}
		d := layoutProbeClick(c, btn)
		if clickBest == 0 || d < clickBest {
			clickBest = d
		}
		clk.Advance()
	}
	if page.clicks == 0 {
		t.Fatal("点选未触发重建")
	}
	if clickBest > 8*time.Millisecond {
		t.Fatalf("点选重建帧 best=%v，阈值 8ms", clickBest)
	}

	// 点选帧计数同口径。
	btn := layoutProbeFind(c, "layout-stress-btn")
	scene.ResetLayoutStats()
	scene.SetLayoutCountEnabled(true)
	d := layoutProbeClick(c, btn)
	scene.SetLayoutCountEnabled(false)
	st = scene.LayoutStatsSnapshot()
	nodes = c.Scene().Count()
	if st.Computes > uint64(2*nodes) {
		t.Fatalf("点选帧布局计数 %d > 2×nodes=%d", st.Computes, 2*nodes)
	}
	t.Logf("mount=%v click=%v(计数 %d/%d) byKind=%v", mountCost, d, st.Computes, nodes, st.ByKind)
	clk.Advance()

	// 最大化：resize 到 1920×1080 → 首帧 ≤16ms（best-of-2 防单拍调度噪声）。
	var maxBest time.Duration
	for i := 0; i < 2; i++ {
		c.Resize(1920, 1080)
		t0 = time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		d := time.Since(t0)
		if maxBest == 0 || d < maxBest {
			maxBest = d
		}
		clk.Advance()
		c.Resize(vw, vh)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}
	if maxBest > 16*time.Millisecond {
		t.Fatalf("最大化帧 best=%v，阈值 16ms", maxBest)
	}
	t.Logf("maximize=%v", maxBest)
}

// TestProbeLayoutCalendarFillPath：Calendar Width=0 填充路径与定宽路径的
// 点选帧同阶（≤2×定宽 + 2ms，且各自 ≤16ms）。
func TestProbeLayoutCalendarFillPath(t *testing.T) {
	build := func(width float32) (*wg.Container, *layoutCalPage) {
		c := wg.NewHeadless(wg.DefaultOptions())
		c.Resize(1080, 1100)
		clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
		c.SetClock(clk)
		page := &layoutCalPage{width: width}
		c.MountWidget(page)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		return c, page
	}
	click := func(c *wg.Container) time.Duration {
		cell := calendarFindCell(c, "15")
		if cell == nil {
			t.Fatal("日期格 15 不存在")
		}
		return calendarClick(c, cell)
	}
	best := func(c *wg.Container) time.Duration {
		var out time.Duration
		for i := 0; i < 3; i++ {
			d := click(c)
			if out == 0 || d < out {
				out = d
			}
		}
		return out
	}

	cFix, _ := build(700)
	defer cFix.Close()
	fixCost := best(cFix)

	cFill, page := build(0)
	defer cFill.Close()
	fillCost := best(cFill)
	if page.cal.Width != 0 {
		t.Fatal("填充路径日历 Width 应为 0")
	}

	if fixCost > 16*time.Millisecond || fillCost > 16*time.Millisecond {
		t.Fatalf("Calendar 点选帧超预算：定宽 best=%v 填充 best=%v（阈值 16ms）", fixCost, fillCost)
	}
	if fillCost > 2*fixCost+2*time.Millisecond {
		t.Fatalf("填充路径点选 best=%v 未与定宽 best=%v 同阶（阈值 2×+2ms）", fillCost, fixCost)
	}
	t.Logf("calendar click: fixed=%v fill=%v", fixCost, fillCost)
}

// layoutCalPage 是单日历页（定宽或填充形态），供填充路径对照。
type layoutCalPage struct {
	ui.Base
	width float32
	cal   *widgets.Calendar
}

func (p *layoutCalPage) Build(ctx *ui.BuildContext) *scene.Node {
	if p.cal == nil {
		p.cal = widgets.NewCalendar()
		p.cal.Width = p.width
		p.cal.Now = calendarProbeNow
		p.cal.Value = calendarProbeNow()
	}
	stage := scene.Box(scene.BoxSpec{})
	stage.SetWidth(700)
	stage.SetPadding(geom.InLTRB(16, 16, 16, 16))
	stage.Add(p.cal.Build(ctx))
	root := scene.Box(scene.BoxSpec{}, stage)
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}
