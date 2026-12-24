package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Empty 像素用例：官方插图路径/颜色/缩放盒、暗色 0.65、simple 主题合成色、
// 描述文字色与盒内居中（含多行逐行居中）。

type emptyVisItem struct {
	e    Empty
	x, y float32
	w    float32 // 根内容宽（不含左右 8 外边距）
}

type emptyVisualPage struct {
	ui.Base
	items []emptyVisItem
	built []*scene.Node
}

func (p *emptyVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	p.built = p.built[:0]
	for _, it := range p.items {
		e := it.e
		e.Width = it.w
		n := e.Build(ctx)
		n.SetStackPosition(geom.Pt(it.x, it.y)).SetPositionKeepSize(true)
		st.Add(n)
		p.built = append(p.built, n)
	}
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface)}, st)
	root.SetSize2(600, 600)
	return root
}

func emptySnapshot(t *testing.T, th *theme.Data, items ...emptyVisItem) (rasterBacking, *emptyVisualPage) {
	t.Helper()
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(600, 600)
	page := &emptyVisualPage{items: items}
	c.MountWidget(page)
	frame(t, c)
	return c.Snapshot(), page
}

func emptyRGB(px uint32) (int, int, int) {
	return int((px >> 16) & 0xff), int((px >> 8) & 0xff), int(px & 0xff)
}

func emptyAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// emptyCountNear 统计 rect 内与目标色逐通道差 ≤ tol 的像素数。
func emptyCountNear(img rasterBacking, r geom.Rect, want [3]int, tol int) int {
	x0, y0 := int(r.Min.X), int(r.Min.Y)
	x1, y1 := int(r.Max.X+0.999), int(r.Max.Y+0.999)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > img.W() {
		x1 = img.W()
	}
	if y1 > img.H() {
		y1 = img.H()
	}
	n := 0
	for y := y0; y < y1; y++ {
		row := img.Row(y)
		for x := x0; x < x1; x++ {
			rr, gg, bb := emptyRGB(row[x])
			if emptyAbs(rr-want[0]) <= tol && emptyAbs(gg-want[1]) <= tol && emptyAbs(bb-want[2]) <= tol {
				n++
			}
		}
	}
	return n
}

// emptyInkBBox 返回 rect 内相对背景色差 > tol 的像素包围盒（无墨迹返回空矩形）。
func emptyInkBBox(img rasterBacking, r geom.Rect, bg [3]int, tol int) geom.Rect {
	x0, y0 := int(r.Min.X), int(r.Min.Y)
	x1, y1 := int(r.Max.X+0.999), int(r.Max.Y+0.999)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > img.W() {
		x1 = img.W()
	}
	if y1 > img.H() {
		y1 = img.H()
	}
	box := geom.Rect{Min: geom.Pt(1e9, 1e9), Max: geom.Pt(-1e9, -1e9)}
	found := false
	for y := y0; y < y1; y++ {
		row := img.Row(y)
		for x := x0; x < x1; x++ {
			rr, gg, bb := emptyRGB(row[x])
			if emptyAbs(rr-bg[0]) > tol || emptyAbs(gg-bg[1]) > tol || emptyAbs(bb-bg[2]) > tol {
				found = true
				if float32(x) < box.Min.X {
					box.Min.X = float32(x)
				}
				if float32(x) > box.Max.X {
					box.Max.X = float32(x)
				}
				if float32(y) < box.Min.Y {
					box.Min.Y = float32(y)
				}
				if float32(y) > box.Max.Y {
					box.Max.Y = float32(y)
				}
			}
		}
	}
	if !found {
		return geom.ZeroRect
	}
	box.Max.X++
	box.Max.Y++
	return box
}

func TestEmptyVisualDefaultLight(t *testing.T) {
	th := theme.Light()
	img, page := emptySnapshot(t, th, emptyVisItem{e: Empty{}, x: 40, y: 20, w: 284})
	outer := page.built[0]
	root := emptyNode(outer, "empty")
	imgNode := emptyNode(outer, "empty-image")
	ib := imgNode.BoundsInRoot()
	rootB := root.BoundsInRoot()
	// 默认图区 284×100；svg 盒 184×100 居中，viewBox 内实际墨迹 x∈[24,184]
	// （左侧留白 24），按 meet 缩放后墨迹宽 = 160×100/152 = 105.26。
	ink := emptyInkBBox(img, ib, [3]int{255, 255, 255}, 4)
	if ink.IsEmpty() {
		t.Fatalf("默认插图无墨迹")
	}
	if !emptyNear(ink.H(), 100, 1.5) {
		t.Fatalf("默认插图墨迹高 = %.1f，应≈100", ink.H())
	}
	if !emptyNear(ink.W(), 160*100.0/152.0, 2.5) {
		t.Fatalf("默认插图墨迹宽 = %.1f，应≈105.3", ink.W())
	}
	// 墨迹相对图区中心的偏移 = (24..184 中心 104 − viewBox 中心 92) × scale = +7.89。
	if !emptyNear(ink.Center().X-ib.Center().X, 12*100.0/152.0, 1.5) {
		t.Fatalf("默认插图中心偏移 = %.1f，应≈+7.9", ink.Center().X-ib.Center().X)
	}
	if !emptyNear(ink.Min.Y, ib.Min.Y, 1.5) {
		t.Fatalf("默认插图顶 = %.1f，图区顶 %.1f", ink.Min.Y, ib.Min.Y)
	}
	// 颜色：路径 #AEB8C2 / #DCE0E6 / #F5F5F7 与地面椭圆 #F5F5F7 α.8 合成。
	if n := emptyCountNear(img, ib, [3]int{174, 184, 194}, 1); n < 60 {
		t.Fatalf("默认图 #AEB8C2 像素 %d，应 ≥60", n)
	}
	if n := emptyCountNear(img, ib, [3]int{220, 224, 230}, 1); n < 300 {
		t.Fatalf("默认图 #DCE0E6 像素 %d，应 ≥300", n)
	}
	if n := emptyCountNear(img, ib, [3]int{245, 245, 247}, 1); n < 100 {
		t.Fatalf("默认图 #F5F5F7 像素 %d，应 ≥100", n)
	}
	if n := emptyCountNear(img, ib, [3]int{247, 247, 249}, 1); n < 20 {
		t.Fatalf("默认图椭圆 #F5F5F7@.8 合成像素 %d，应 ≥20", n)
	}
	// 描述文字 #8C8C8C 居中。
	desc := emptyNode(outer, "empty-description")
	db := desc.BoundsInRoot()
	inkD := emptyInkBBox(img, db, [3]int{255, 255, 255}, 20)
	if inkD.IsEmpty() {
		t.Fatalf("描述无墨迹")
	}
	if !emptyNear(inkD.Center().X, db.Center().X, 1.5) {
		t.Fatalf("描述首行中心 = %.1f，盒中心 %.1f（未盒内居中）", inkD.Center().X, db.Center().X)
	}
	if !emptyNear(db.Center().X, rootB.Center().X, 0.5) {
		t.Fatalf("描述盒中心 %.1f ≠ 根中心 %.1f", db.Center().X, rootB.Center().X)
	}
	if n := emptyCountNear(img, db, [3]int{140, 140, 140}, 40); n < 15 {
		t.Fatalf("描述 TextDescription 核心像素 %d，应 ≥15", n)
	}
}

func TestEmptyVisualSimpleLight(t *testing.T) {
	th := theme.Light()
	img, page := emptySnapshot(t, th, emptyVisItem{e: Empty{Image: EmptyImageSimple}, x: 40, y: 20, w: 284})
	outer := page.built[0]
	ib := emptyNode(outer, "empty-image").BoundsInRoot()
	ink := emptyInkBBox(img, ib, [3]int{255, 255, 255}, 2)
	if ink.IsEmpty() {
		t.Fatalf("simple 图无墨迹")
	}
	if !emptyNear(ink.W(), 62.44, 2.0) || !emptyNear(ink.H(), 40, 1.5) {
		t.Fatalf("simple 墨迹 = %.1f×%.1f，应≈62.4×40", ink.W(), ink.H())
	}
	if !emptyNear(ink.Center().X, ib.Center().X, 1.5) {
		t.Fatalf("simple 墨迹中心 %.1f ≠ 图区中心 %.1f", ink.Center().X, ib.Center().X)
	}
	if n := emptyCountNear(img, ib, [3]int{245, 245, 245}, 1); n < 100 {
		t.Fatalf("simple 阴影 #F5F5F5 像素 %d，应 ≥100", n)
	}
	if n := emptyCountNear(img, ib, [3]int{250, 250, 250}, 1); n < 100 {
		t.Fatalf("simple 内容 #FAFAFA 像素 %d，应 ≥100", n)
	}
	// 1px 描边 #D9D9D9（缩放后亚像素，取近色计数）。
	borderPx := 0
	for y := int(ib.Min.Y); y < int(ib.Max.Y+0.999); y++ {
		row := img.Row(y)
		for x := int(ib.Min.X); x < int(ib.Max.X+0.999); x++ {
			rr, gg, bb := emptyRGB(row[x])
			if rr >= 210 && rr <= 228 && gg >= 210 && gg <= 228 && bb >= 210 && bb <= 228 {
				borderPx++
			}
		}
	}
	if borderPx < 20 {
		t.Fatalf("simple 描边 #D9D9D9 附近像素 %d，应 ≥20", borderPx)
	}
}

func TestEmptyVisualDark(t *testing.T) {
	th := theme.Dark()
	img, page := emptySnapshot(t, th,
		emptyVisItem{e: Empty{}, x: 40, y: 20, w: 284},
		emptyVisItem{e: Empty{Image: EmptyImageSimple}, x: 40, y: 200, w: 284},
	)
	bg := [3]int{20, 20, 20}
	// 默认图：暗色整图 opacity .65 与 #141414 合成。
	dOuter := page.built[0]
	dib := emptyNode(dOuter, "empty-image").BoundsInRoot()
	if n := emptyCountNear(img, dib, [3]int{120, 127, 133}, 2); n < 60 {
		t.Fatalf("暗色默认图 #AEB8C2×.65 合成像素 %d，应 ≥60", n)
	}
	if n := emptyCountNear(img, dib, [3]int{150, 153, 157}, 2); n < 300 {
		t.Fatalf("暗色默认图 #DCE0E6×.65 合成像素 %d，应 ≥300", n)
	}
	if n := emptyCountNear(img, dib, [3]int{174, 184, 194}, 1); n != 0 {
		t.Fatalf("暗色默认图出现未降透明度原色像素 %d（opacity .65 未生效）", n)
	}
	// simple：暗色边 #3E3E3E / 影 #272727 / 内容 #1D1D1D。
	sOuter := page.built[1]
	sib := emptyNode(sOuter, "empty-image").BoundsInRoot()
	if n := emptyCountNear(img, sib, [3]int{39, 39, 39}, 1); n < 100 {
		t.Fatalf("暗色 simple 阴影 #272727 像素 %d，应 ≥100", n)
	}
	if n := emptyCountNear(img, sib, [3]int{29, 29, 29}, 1); n < 100 {
		t.Fatalf("暗色 simple 内容 #1D1D1D 像素 %d，应 ≥100", n)
	}
	borderPx := 0
	for y := int(sib.Min.Y); y < int(sib.Max.Y+0.999); y++ {
		row := img.Row(y)
		for x := int(sib.Min.X); x < int(sib.Max.X+0.999); x++ {
			rr, gg, bb := emptyRGB(row[x])
			if emptyAbs(rr-bg[0]) > 25 && rr >= 50 && rr <= 74 && emptyAbs(gg-rr) <= 2 && emptyAbs(bb-rr) <= 2 {
				borderPx++
			}
		}
	}
	if borderPx < 20 {
		t.Fatalf("暗色 simple 描边 #3E3E3E 附近像素 %d，应 ≥20", borderPx)
	}
}

func TestEmptyVisualMultilineCentered(t *testing.T) {
	th := theme.Light()
	line1 := "短一行"
	line2 := "再长一些的一行"
	desc := line1 + "\n" + line2
	img, page := emptySnapshot(t, th, emptyVisItem{e: Empty{Description: &desc, Width: 284}, x: 40, y: 20, w: 284})
	outer := page.built[0]
	dn := emptyNode(outer, "empty-description")
	db := dn.BoundsInRoot()
	if !emptyNear(db.H(), 44, 0.01) {
		t.Fatalf("两行描述高 = %.1f，应 44", db.H())
	}
	bg := [3]int{255, 255, 255}
	for i, name := range []string{"第一行", "第二行"} {
		band := geom.RectXYWH(db.Min.X, db.Min.Y+float32(i)*22, db.W(), 22)
		ink := emptyInkBBox(img, band, bg, 20)
		if ink.IsEmpty() {
			t.Fatalf("%s 无墨迹", name)
		}
		if !emptyNear(ink.Center().X, db.Center().X, 1.5) {
			t.Fatalf("%s 中心 = %.1f，盒中心 %.1f（逐行居中失效）", name, ink.Center().X, db.Center().X)
		}
		// 两行宽度不同：短行墨迹宽 < 长行墨迹宽。
		if i == 0 {
			continue
		}
	}
	b1 := emptyInkBBox(img, geom.RectXYWH(db.Min.X, db.Min.Y, db.W(), 22), bg, 20)
	b2 := emptyInkBBox(img, geom.RectXYWH(db.Min.X, db.Min.Y+22, db.W(), 22), bg, 20)
	if b1.W() >= b2.W() {
		t.Fatalf("行宽应不同（短 %.1f vs 长 %.1f）", b1.W(), b2.W())
	}
}
