package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Card 视觉像素用例（BGRA32 预乘小端）：描边 #F0F0F0 实色 1px、
// 圆角外透页背景、头/actions 通栏分隔线、borderless 无描边。

type cardVisualPage struct {
	ui.Base
	cards []ui.Widget
	pos   []geom.Point
}

func (p *cardVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	for i, w := range p.cards {
		n := w.Build(ctx)
		n.SetStackPosition(p.pos[i]).SetPositionKeepSize(true)
		st.Add(n)
	}
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(theme.Default().Color.Background)}, st)
	root.SetSize2(760, 400)
	return root
}

func cardSnapshot(t *testing.T, cards []ui.Widget, pos []geom.Point) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(760, 400)
	c.MountWidget(&cardVisualPage{cards: cards, pos: pos})
	frame(t, c)
	return c.Snapshot()
}

func TestCardVisualBorderAndDividers(t *testing.T) {
	th := theme.Default()
	c := NewCard(&Label{Text: "正文"})
	c.Title = Label{Text: "标题"}
	c.Actions = []ui.Widget{&Label{Text: "收藏"}, &Label{Text: "编辑"}, &Label{Text: "分享"}}
	card := cardWidthWidgetOf(c, 300)
	img := cardSnapshot(t, []ui.Widget{card}, []geom.Point{geom.Pt(20, 20)})

	bg := avColor(th.Color.Background)
	surface := avColor(th.Color.Surface)
	border := avColor(th.Color.Split)
	if got := avPix(img, 20+100, 20); got != border {
		t.Fatalf("顶边框像素 = %08X，应 Split %08X", got, border)
	}
	if got := avPix(img, 20, 20); got != bg {
		t.Fatalf("圆角外像素 = %08X，应页背景 %08X", got, bg)
	}
	if got := avPix(img, 20+30, 20+2); got != surface {
		t.Fatalf("边框内像素 = %08X，应 Surface %08X", got, surface)
	}
	if got := avPix(img, 20+150, 20+56); got != border {
		t.Fatalf("头部分隔线像素 = %08X，应 Split %08X（1+55）", got, border)
	}
	// actions 顶线位置受正文行盒小数尾数影响（可能落在两像素间），
	// 扫描 y±3 找近 Split 像素。
	if !cardScanNear(img, 20+60, 20+260, 20+122, 20+128, th.Color.Split, 8) {
		t.Fatalf("actions 顶线未找到（y≈125 一带无 Split 色）")
	}
}

// cardScanNear 在区域内扫描是否有通道差 ≤tol 的像素（近色命中）。
func cardScanNear(img rasterBacking, x0, x1, y0, y1 int, want geom.Color, tol int) bool {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			p := avPix(img, x, y)
			dr := int(p>>16&0xFF) - int(want.R)
			dg := int(p>>8&0xFF) - int(want.G)
			db := int(p&0xFF) - int(want.B)
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			if dr <= tol && dg <= tol && db <= tol {
				return true
			}
		}
	}
	return false
}

func TestCardVisualBorderless(t *testing.T) {
	th := theme.Default()
	c := NewCard(&Label{Text: "正文"})
	c.Title = Label{Text: "标题"}
	c.Elevated = true
	card := cardWidthWidgetOf(c, 300)
	img := cardSnapshot(t, []ui.Widget{card}, []geom.Point{geom.Pt(20, 20)})

	// 无描边：顶缘像素是卡片白底（不是 Split 线）。
	if got := avPix(img, 20+150, 20); got != avColor(th.Color.Surface) {
		t.Fatalf("borderless 顶缘像素 = %08X，应 Surface %08X（无描边）", got, avColor(th.Color.Surface))
	}
	// 阴影：边缘外 2px 有可见压暗（Elevation[0] 单层近似）。
	bg := avColor(th.Color.Background)
	got := avPix(img, 20+150, 20-2)
	if got == bg {
		t.Fatalf("borderless 阴影缺失（边缘外像素仍为页背景 %08X）", got)
	}
}

// cardWidthWidget 定宽包装：演示/像素用例复现官方 style={{width}} 形态。
type cardWidthWidget struct {
	c ui.Widget
	w float32
}

func (p *cardWidthWidget) Build(ctx *ui.BuildContext) *scene.Node {
	n := p.c.Build(ctx)
	n.SetWidth(p.w)
	return n
}

func cardWidthWidgetOf(c ui.Widget, w float32) ui.Widget { return &cardWidthWidget{c: c, w: w} }
