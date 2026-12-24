package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Breadcrumb 像素视觉用例：hover 底 colorBgTextHover/前景 colorText、
// 4px 圆角、暗色合成（BGRA32 预乘小端，avPix/avColor 复用 avatar 用例）。

// bcVisualPage 把面包屑绝对定位在 (8,8)。
type bcVisualPage struct {
	ui.Base
	bc ui.Widget
}

func (p *bcVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	n := p.bc.Build(ctx)
	n.SetStackPosition(geom.Pt(8, 8)).SetPositionKeepSize(true)
	st.Add(n)
	return st
}

func bcSnapshot(t *testing.T, th *theme.Data, bc ui.Widget) *wg.Container {
	t.Helper()
	opts := wg.DefaultOptions()
	if th != nil {
		opts.Theme = th
	}
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(400, 100)
	c.MountWidget(&bcVisualPage{bc: bc})
	frame(t, c)
	return c
}

func bcHover(t *testing.T, c *wg.Container, p geom.Point) {
	t.Helper()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	frame(t, c)
}

// TestBreadcrumbVisualHover 悬停：盒底 colorBgTextHover（白底实色
// #F0F0F0 = 0.06 黑，非 FillHover 的 #F5F5F5）、4px 圆角外透底、
// 前景 colorText、离出还原。
func bcFirstItemNode(bc *Breadcrumb) *scene.Node {
	n := bc.Node().Children()[0]
	for n.Kind() == scene.KindSlot && len(n.Children()) == 1 {
		n = n.Children()[0]
	}
	return n
}

func TestBreadcrumbVisualHover(t *testing.T) {
	th := theme.Default()
	bc := &Breadcrumb{Items: []string{"首页", "资源管理", "渲染引擎"}, OnClick: func(int) {}}
	c := bcSnapshot(t, nil, bc)
	img := c.Snapshot()

	boxNode := bcFirstItemNode(bc)
	box := boxNode.BoundsInRoot()
	// 未悬停：盒区为页面底（主题 colorBgLayout #F5F5F5），无底色。
	if got := avPix(img, int(box.Min.X)+2, int(box.Min.Y)+3); got != avColor(th.Color.Background) {
		t.Fatalf("悬停前盒底 = %08X，应页面底 %08X", got, avColor(th.Color.Background))
	}
	center := geom.Pt((box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2)
	bcHover(t, c, center)

	if !bc.items[0].hover {
		t.Fatal("悬停后 hover 未置位")
	}
	img = c.Snapshot()
	boxNode = bcFirstItemNode(bc)
	// antd colorBgTextHover = rgba(0,0,0,.06) 叠页面底 245 合成 = #E6E6E6。
	// 精确面积覆盖率下单像素量化可为 254/255，颜色身份按 ±1 级断言。
	nearGray := func(got uint32, want uint8) bool {
		for i := 0; i < 3; i++ {
			d := int((got >> (8 * i)) & 0xFF)
			if d-int(want) > 1 || int(want)-d > 1 {
				return false
			}
		}
		return true
	}
	if got := avPix(img, int(box.Min.X)+2, int(box.Min.Y)+3); !nearGray(got, 230) {
		t.Fatalf("悬停盒底 = %08X，应 #E6E6E6（colorBgTextHover 0.06，±1）", got)
	}
	// 4px 圆角：盒右上角最内像素在弧外（离弧心 (Max.X-4, Min.Y+4)
	// 距离 >4）近白透底；直边中段为悬停底。
	corner := avPix(img, int(box.Max.X)-1, int(box.Min.Y))
	if r, g, b := corner&0xFF, (corner>>8)&0xFF, (corner>>16)&0xFF; r < 240 || g < 240 || b < 240 {
		t.Fatalf("圆角外 = %08X，应接近页面底透出（radius 4）", corner)
	}
	if got := avPix(img, int(box.Max.X)-1, int(box.Min.Y)+11); !nearGray(got, 230) {
		t.Fatalf("直边中段 = %08X，应悬停底 #E6E6E6（±1）", got)
	}
	// 前景色：hover 转 colorText。
	if got := boxNode.Children()[0].Children()[0].Text().Color; got != th.Color.Text {
		t.Fatalf("悬停前景 = %v，应 Text", got)
	}

	// 移出还原。
	bcHover(t, c, geom.Pt(390, 90))
	if bc.items[0].hover {
		t.Fatal("移出后 hover 未清除")
	}
	if got := bcFirstItemNode(bc).Children()[0].Children()[0].Text().Color; got != th.Color.TextDescription {
		t.Fatalf("还原前景 = %v，应 TextDescription", got)
	}
}

// TestBreadcrumbVisualDark 暗色：hover 底按 rgba(255,255,255,.12)
// 与页面底合成（#141414 等价 ≈ #303030）。
func TestBreadcrumbVisualDark(t *testing.T) {
	dark := theme.Dark()
	bc := &Breadcrumb{Items: []string{"首页", "资源管理", "渲染引擎"}, OnClick: func(int) {}}
	c := bcSnapshot(t, dark, bc)
	boxNode := bcFirstItemNode(bc)
	box := boxNode.BoundsInRoot()
	img := c.Snapshot()
	bg := avPix(img, 390, 90) // 页面底采样（避免假设具体底色）
	bcHover(t, c, geom.Pt((box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2))
	img = c.Snapshot()
	boxNode = bcFirstItemNode(bc)
	got := avPix(img, int(box.Min.X)+2, int(box.Min.Y)+3)
	// 合成：src(255,255,255,31/255) over bg。
	a := float64(dark.Color.BgTextHover.A) / 255
	bgB := float64(bg & 0xFF)
	bgG := float64((bg >> 8) & 0xFF)
	bgR := float64((bg >> 16) & 0xFF)
	wantB := uint8(255*a + bgB*(1-a))
	wantG := uint8(255*a + bgG*(1-a))
	wantR := uint8(255*a + bgR*(1-a))
	want := uint32(255)<<24 | uint32(wantR)<<16 | uint32(wantG)<<8 | uint32(wantB)
	diff := func(x, y uint32) int {
		d := int(x&0xFF) - int(y&0xFF)
		if d < 0 {
			d = -d
		}
		return d
	}
	if diff(got, want) > 1 || diff(got>>8, want>>8) > 1 || diff(got>>16, want>>16) > 1 {
		t.Fatalf("暗色悬停盒底 = %08X，应合成 %08X（bg %08X）", got, want, bg)
	}
	if got := boxNode.Children()[0].Children()[0].Text().Color; got != dark.Color.Text {
		t.Fatalf("暗色悬停前景 = %v，应 Text", got)
	}
}

// TestBreadcrumbVisualMenuHover 菜单项悬停：overlay-link 盒底
// colorBgTextHover + down 图标继承前景色（12px）。
func TestBreadcrumbVisualMenuHover(t *testing.T) {
	th := theme.Default()
	bc := &Breadcrumb{
		Items: []string{"控制台", "应用中心", "路由管理"},
		Menus: [][]string{{"General", "Layout"}, nil, nil},
	}
	c := bcSnapshot(t, nil, bc)
	wrap := bcFirstItemNode(bc)
	p := geom.Pt(wrap.BoundsInRoot().Min.X+4, wrap.BoundsInRoot().Min.Y+11)
	bcHover(t, c, p)
	wrap = bcFirstItemNode(bc)
	img := c.Snapshot()
	box := wrap.BoundsInRoot()
	// 盒内非文字/图标区采样（padX 左侧 2px）。
	if got := avPix(img, int(box.Min.X)+1, int(box.Min.Y)+3); got != avColor(geom.RGBA(230, 230, 230)) {
		t.Fatalf("菜单项悬停底 = %08X，应 #E6E6E6（BgTextHover .06 叠页面底 245）", got)
	}
	if got := wrap.Children()[0].Children()[0].Text().Color; got != th.Color.Text {
		t.Fatalf("菜单项悬停前景 = %v，应 Text", got)
	}
	if icon := wrap.Children()[0].Children()[1]; icon.Bounds().W() != 12 || icon.Bounds().H() != 12 {
		t.Fatalf("down 图标 = %.0fx%.0f，应 12x12", icon.Bounds().W(), icon.Bounds().H())
	}
}
