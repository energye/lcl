package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Collapse 视觉像素用例（BGRA32 预乘小端）：根描边/底色、表头 fillAlter、
// 内容白底与顶线、项间线、根圆角与末项底角。

type collapseVisualPage struct {
	ui.Base
	w   ui.Widget
	pos geom.Point
}

func (p *collapseVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	n := p.w.Build(ctx)
	n.SetStackPosition(p.pos).SetPositionKeepSize(true)
	st.Add(n)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(theme.Default().Color.Background)}, st)
	root.SetSize2(760, 400)
	return root
}

func collapseSnapshot(t *testing.T, w ui.Widget, pos geom.Point) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(760, 400)
	c.MountWidget(&collapseVisualPage{w: w, pos: pos})
	frame(t, c)
	return c.Snapshot()
}

// collapseFixedWidth 定宽包装（演示卡宽度由文档页拉伸；像素用例钉 400）。
type collapseFixedWidth struct {
	c ui.Widget
	w float32
}

func (p *collapseFixedWidth) Build(ctx *ui.BuildContext) *scene.Node {
	n := p.c.Build(ctx)
	n.SetWidth(p.w)
	return n
}

func TestCollapseVisualRootAndContent(t *testing.T) {
	th := theme.Default()
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}},
		CollapsePanel{Title: "面板二", Content: Spacer{Width: 30, Height: 10}},
		CollapsePanel{Title: "面板三", Content: Spacer{Width: 30, Height: 10}},
	)
	c.ActiveKeys = []int{0, 2}
	img := collapseSnapshot(t, &collapseFixedWidth{c: c, w: 400}, geom.Pt(20, 20))

	bg := avColor(th.Color.Background)
	fill := avColor(th.Color.SurfaceSunken)
	surface := avColor(th.Color.Surface)
	border := avColor(th.Color.Border)

	// 根圆角外透页背景；顶边描边实色。
	if got := avPix(img, 20, 20); got != bg {
		t.Fatalf("圆角外像素 = %08X，应页背景 %08X", got, bg)
	}
	if got := avPix(img, 20+100, 20); got != border {
		t.Fatalf("根顶边像素 = %08X，应 Border %08X", got, border)
	}
	// 表头区 = colorFillAlter（SurfaceSunken）。
	if got := avPix(img, 20+100, 20+10); got != fill {
		t.Fatalf("表头底色 = %08X，应 SurfaceSunken %08X", got, fill)
	}
	// 内容区白底 + 1px 顶线（几何尾数为 0，直接命中 y=47）。
	if got := avPix(img, 20+100, 20+47); got != border {
		t.Fatalf("内容顶线像素 = %08X，应 Border %08X", got, border)
	}
	if got := avPix(img, 20+100, 20+50); got != surface {
		t.Fatalf("内容底色 = %08X，应 Surface %08X", got, surface)
	}
	// 项间分隔线（panel0 内容 43 → 线在根 y=90）。
	if got := avPix(img, 20+100, 20+90); got != border {
		t.Fatalf("项间线像素 = %08X，应 Border %08X", got, border)
	}
	// 末项内容底角 8：根圆角外透页背景；底部中点为白底（底角分角圆角
	// 由 TestCollapseLastContentCorners 做结构断言——像素层面与根边框
	// 圆弧的 AA 重叠、不具区分度）。
	rootBottom := 20 + 228 // 2 内距 + 46+43+1 + 46+1 + 46+43
	if got := avPix(img, 20+1, rootBottom-2); got != bg {
		t.Fatalf("根左下圆角外 = %08X，应页背景 %08X", got, bg)
	}
	if got := avPix(img, 20+150, rootBottom-2); got != surface {
		t.Fatalf("末项内容底边中点 = %08X，应 Surface %08X", got, surface)
	}
}

// TestCollapseVisualBorderless 简洁风格：无根描边、内容透明、项间线保留。
func TestCollapseVisualBorderless(t *testing.T) {
	th := theme.Default()
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Label{Text: "正文"}},
		CollapsePanel{Title: "面板二", Content: Label{Text: "正文"}},
	)
	c.Borderless = true
	c.ActiveKeys = []int{0}
	img := collapseSnapshot(t, &collapseFixedWidth{c: c, w: 400}, geom.Pt(20, 20))

	fill := avColor(th.Color.SurfaceSunken)
	rb := c.Node().BoundsInRoot()
	if got := avPix(img, int(rb.Min.X)+100, int(rb.Min.Y)); got != fill {
		t.Fatalf("borderless 顶缘像素 = %08X，应根底色 %08X（无描边）", got, fill)
	}
	content := findLabel(c.Node(), "collapse-content")
	cb := content.BoundsInRoot()
	if got := avPix(img, int(cb.Center().X), int(cb.Max.Y)-3); got != fill {
		t.Fatalf("borderless 内容区像素 = %08X，应根底色 %08X（透明）", got, fill)
	}
	divider := findLabel(c.Node(), "collapse-divider")
	if divider == nil {
		t.Fatal("borderless 应保留项间线")
	}
	db := divider.BoundsInRoot()
	cx, cy := int(db.Center().X), int(db.Center().Y)
	if !cardScanNear(img, cx, cx, cy-2, cy+2, th.Color.Border, 8) {
		t.Fatalf("borderless 项间线未找到（y≈%d 无 Border 近色）", cy)
	}
}

// TestCollapseVisualGhost 幽灵：根透明、项间无线。
func TestCollapseVisualGhost(t *testing.T) {
	th := theme.Default()
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Label{Text: "正文"}},
		CollapsePanel{Title: "面板二", Content: Label{Text: "正文"}},
	)
	c.Ghost = true
	c.ActiveKeys = []int{0}
	img := collapseSnapshot(t, &collapseFixedWidth{c: c, w: 400}, geom.Pt(20, 20))

	bg := avColor(th.Color.Background)
	rb := c.Node().BoundsInRoot()
	if got := avPix(img, int(rb.Min.X)+100, int(rb.Min.Y)); got != bg {
		t.Fatalf("ghost 顶缘像素 = %08X，应透出页背景 %08X", got, bg)
	}
	content := findLabel(c.Node(), "collapse-content")
	cb := content.BoundsInRoot()
	if got := avPix(img, int(cb.Center().X), int(cb.Max.Y)-3); got != bg {
		t.Fatalf("ghost 内容区像素 = %08X，应透出页背景 %08X", got, bg)
	}
	if hasLabel(c.Node(), "collapse-divider") {
		t.Fatal("ghost 不应有项间线")
	}
}

// TestCollapseVisualCarded 自定义面板：白根 + fillAlter 圆角卡片 + 24 间距。
func TestCollapseVisualCarded(t *testing.T) {
	th := theme.Default()
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Label{Text: "正文"}},
		CollapsePanel{Title: "面板二", Content: Label{Text: "正文"}},
	)
	c.Carded = true
	c.Borderless = true
	c.ActiveKeys = []int{0}
	img := collapseSnapshot(t, &collapseFixedWidth{c: c, w: 400}, geom.Pt(20, 20))

	surface := avColor(th.Color.Surface)
	fill := avColor(th.Color.SurfaceSunken)
	rb := c.Node().BoundsInRoot()
	// 根顶即第一张卡片（无上间距），卡片底 = fillAlter。
	if got := avPix(img, int(rb.Min.X)+100, int(rb.Min.Y)); got != fill {
		t.Fatalf("carded 根顶像素 = %08X，应首卡片 fillAlter %08X", got, fill)
	}
	var cards []*scene.Node
	collectLabels(c.Node(), "collapse-panel", &cards)
	if len(cards) != 2 {
		t.Fatalf("carded 卡片数 = %d，应 2", len(cards))
	}
	c0 := cards[0].BoundsInRoot()
	if got := avPix(img, int(c0.Min.X)+100, int(c0.Min.Y)+10); got != fill {
		t.Fatalf("carded 卡片像素 = %08X，应 fillAlter %08X", got, fill)
	}
	gapY := (int(c0.Max.Y) + int(cards[1].BoundsInRoot().Min.Y)) / 2
	if got := avPix(img, int(c0.Min.X)+100, gapY); got != surface {
		t.Fatalf("carded 卡片间距像素 = %08X，应白根 %08X", got, surface)
	}
}
