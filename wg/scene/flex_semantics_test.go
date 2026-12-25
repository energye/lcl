package scene

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

func textLayout(s string) *text.Layout {
	return text.LayoutText(s, text.DefaultFont(14), text.Options{})
}

func nearF(t *testing.T, got, want float32, what string) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.05 {
		t.Fatalf("%s = %.3f, want %.3f", what, got, want)
	}
}

func fixedBox(w, h float32) *Node {
	return Box(BoxSpec{}).SetSize2(w, h)
}

func TestWrapJustifyPerLine(t *testing.T) {
	// 240 wide, items 100x30, gap 16, 5 items => lines [2,2,1].
	cases := []struct {
		name string
		al   MainAlign
		want []float32
	}{
		{"start", MainStart, []float32{0, 116, 0, 116, 0}},
		{"center", MainCenter, []float32{12, 128, 12, 128, 70}},
		{"end", MainEnd, []float32{24, 140, 24, 140, 140}},
		{"between", MainSpaceBetween, []float32{0, 140, 0, 140, 0}},
		{"around", MainSpaceAround, []float32{6, 134, 6, 134, 70}},
		{"evenly", MainSpaceEvenly, []float32{8, 132, 8, 132, 70}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nodes := make([]*Node, 5)
			for i := range nodes {
				nodes[i] = fixedBox(100, 30)
			}
			w := Wrap(Horizontal, 16, 16, nodes...)
			w.SetWidth(240)
			w.SetMainAlign(tc.al)
			w.Layout(NewConstraints(0, 240, 0, 1000))
			for i, n := range nodes {
				nearF(t, n.Bounds().Min.X, tc.want[i], tc.name+"/x")
				line := i / 2
				if i == 4 {
					line = 2
				}
				nearF(t, n.Bounds().Min.Y, float32(line)*46, tc.name+"/y")
			}
		})
	}
}

func TestSpaceAroundNoGap(t *testing.T) {
	nodes := []*Node{fixedBox(60, 30), fixedBox(60, 30), fixedBox(60, 30)}
	row := Flex(Horizontal, 0, nodes...)
	row.SetSize2(600, 120)
	row.SetMainAlign(MainSpaceAround)
	row.Layout(TightConstraints(geom.Sz(600, 120)))
	want := []float32{70, 270, 470}
	for i, n := range nodes {
		nearF(t, n.Bounds().Min.X, want[i], "space-around x")
	}
}

func TestWrapAlignContentStretchAndStretchItems(t *testing.T) {
	f1, auto, f2, f3 := fixedBox(100, 30), Box(BoxSpec{}), fixedBox(100, 60), fixedBox(100, 50)
	auto.SetWidth(100)
	txt := Text(TextSpec{Src: "A", Layout: textLayout("A")})
	auto.Add(txt)
	w := Wrap(Horizontal, 0, 0, f1, auto, f2, f3)
	w.SetWidth(240)
	w.SetHeight(200)
	w.SetCrossAlign(CrossStretch)
	w.Layout(TightConstraints(geom.Sz(240, 200)))
	nearF(t, f1.Size().H, 30, "fixed height unchanged")
	nearF(t, auto.Size().H, 85, "auto stretches to line slot")
	nearF(t, auto.Bounds().Min.Y, 0, "auto line start")
	nearF(t, f2.Bounds().Min.Y, 85, "line2 slot start")
	nearF(t, f3.Bounds().Min.Y, 85, "line2 item start")
	nearF(t, f3.Size().H, 50, "fixed f3 unchanged")
}

func TestWrapReverseAutoAndFixed(t *testing.T) {
	mk := func() []*Node {
		out := make([]*Node, 5)
		for i := range out {
			out[i] = fixedBox(100, 30)
		}
		return out
	}
	nodes := mk()
	w := Wrap(Horizontal, 0, 0, nodes...)
	w.SetWidth(240)
	w.SetWrapReverse(true)
	w.Layout(NewConstraints(0, 240, 0, 1000))
	// expected total h 90, line0 bottom, line1 middle, line2 top.
	nearF(t, w.Size().H, 90, "reverse auto height")
	nearF(t, nodes[0].Bounds().Min.Y, 60, "line0 y")
	nearF(t, nodes[2].Bounds().Min.Y, 30, "line1 y")
	nearF(t, nodes[4].Bounds().Min.Y, 0, "line2 y")

	nodes = mk()
	w = Wrap(Horizontal, 0, 0, nodes...)
	w.SetWidth(240)
	w.SetWrapReverse(true)
	w.SetCrossAlign(CrossStart)
	w.Layout(TightConstraints(geom.Sz(240, 200)))
	// slots 66.667; line0 at bottom slot, start=bottom => item bottom aligned.
	nearF(t, nodes[0].Bounds().Min.Y, 200-30, "reverse fixed start y")
	nearF(t, nodes[2].Bounds().Min.Y, 200-66.67-30, "reverse fixed line1 y")
}

func TestVerticalWrapAndReverse(t *testing.T) {
	mk := func() []*Node {
		out := make([]*Node, 5)
		for i := range out {
			out[i] = fixedBox(60, 50)
		}
		return out
	}
	nodes := mk()
	w := Wrap(Vertical, 0, 0, nodes...)
	w.SetWidth(320)
	w.SetHeight(120)
	w.Layout(TightConstraints(geom.Sz(320, 120)))
	// Columns: 3 cols slot width 106.667; each column 2 items.
	nearF(t, nodes[0].Bounds().Min.X, 0, "col0 x")
	nearF(t, nodes[2].Bounds().Min.X, 106.67, "col1 x")
	nearF(t, nodes[4].Bounds().Min.X, 213.33, "col2 x")
	nearF(t, nodes[1].Bounds().Min.Y, 50, "col0 item2 y")

	nodes = mk()
	w = Wrap(Vertical, 0, 0, nodes...)
	w.SetWidth(320)
	w.SetHeight(120)
	w.SetWrapReverse(true)
	w.Layout(TightConstraints(geom.Sz(320, 120)))
	nearF(t, nodes[0].Bounds().Min.X, 320-60, "reverse col0 x")
	nearF(t, nodes[2].Bounds().Min.X, 320-106.67-60, "reverse col1 x")
}

func TestFlexBaselineAlign(t *testing.T) {
	a := Text(TextSpec{Src: "A", Layout: textLayout("A")})
	b := Text(TextSpec{Src: "B", Layout: textLayout("B")})
	row := Flex(Horizontal, 0, a, b)
	row.SetSize2(200, 100)
	row.SetCrossAlign(CrossBaseline)
	row.Layout(TightConstraints(geom.Sz(200, 100)))
	nearF(t, a.Bounds().Min.Y, 0, "baseline first")
	ba := nodeFirstBaseline(a)
	bb := nodeFirstBaseline(b)
	nearF(t, a.Bounds().Min.Y+ba, b.Bounds().Min.Y+bb, "baselines equal")
}

func TestCSSFlexGrowShrinkBasis(t *testing.T) {
	// grow 1 basis 0 + fixed siblings + gap 8 => 400 - 80 - 80 - 16 = 224.
	left, mid, right := fixedBox(80, 30), fixedBox(0, 30), fixedBox(80, 30)
	mid.SetFlexItemStyle(FlexItemStyle{Grow: 1, Shrink: 1, Basis: FlexBasisPx})
	row := Flex(Horizontal, 8, left, mid, right)
	row.SetCSSFlexContainer(true)
	row.Layout(TightConstraints(geom.Sz(400, 30)))
	nearF(t, mid.Size().W, 224, "grow remaining")

	// basis auto: natural base measured then grow.
	a, b := Box(BoxSpec{}), Box(BoxSpec{})
	a.Add(fixedBox(50, 20))
	b.Add(fixedBox(20, 20))
	a.SetFlexItemStyle(FlexItemStyle{Grow: 1, Shrink: 1, Basis: FlexBasisAuto})
	b.SetFlexItemStyle(FlexItemStyle{Grow: 2, Shrink: 1, Basis: FlexBasisAuto})
	fixed := fixedBox(80, 20)
	row = Flex(Horizontal, 0, fixed, a, b)
	row.SetCSSFlexContainer(true)
	row.Layout(TightConstraints(geom.Sz(400, 20)))
	// bases 80+50+20=150, free 250: a += 83.33, b += 166.67.
	nearF(t, a.Size().W, 133.33, "auto basis grow1")
	nearF(t, b.Size().W, 186.67, "auto basis grow2")

	// fixed basis 120px and percent 50%.
	fx := fixedBox(0, 20)
	fx.SetFlexItemStyle(FlexItemStyle{Shrink: 1, Basis: FlexBasisPx, BasisValue: 120})
	pct := fixedBox(0, 20)
	pct.SetFlexItemStyle(FlexItemStyle{Shrink: 1, Basis: FlexBasisPercent, BasisValue: 0.5})
	row = Flex(Horizontal, 0, fx, pct)
	row.SetCSSFlexContainer(true)
	row.Layout(TightConstraints(geom.Sz(400, 20)))
	nearF(t, fx.Size().W, 120, "fixed basis")
	nearF(t, pct.Size().W, 200, "percent basis")

	// shrink: 2 auto items 80 each in 100 => 50 each.
	s1, s2 := fixedBox(80, 20), fixedBox(80, 20)
	row = Flex(Horizontal, 0, s1, s2)
	row.SetCSSFlexContainer(true)
	row.Layout(TightConstraints(geom.Sz(100, 20)))
	nearF(t, s1.Size().W, 50, "shrink1")
	nearF(t, s2.Size().W, 50, "shrink2")
}

func TestCSSWrapGrowBasisShrink(t *testing.T) {
	fixed := fixedBox(100, 30)
	flexItem := Box(BoxSpec{}).SetHeight(30)
	flexItem.SetFlexItemStyle(FlexItemStyle{Grow: 1, Shrink: 1, Basis: FlexBasisPx})
	w := Wrap(Horizontal, 0, 0, fixed, flexItem)
	w.SetCSSFlexContainer(true)
	w.SetWidth(300)
	w.Layout(NewConstraints(0, 300, 0, 400))
	nearF(t, w.Size().H, 30, "grow wrap height")
	nearF(t, flexItem.Size().W, 200, "grow wrap width")
	nearF(t, flexItem.Bounds().Min.X, 100, "grow wrap x")

	// flex-basis 250px + fixed 100 in 300 => b alone on line 2, auto height 60.
	a := fixedBox(100, 30)
	b := Box(BoxSpec{}).SetHeight(30)
	b.SetFlexItemStyle(FlexItemStyle{Shrink: 1, Basis: FlexBasisPx, BasisValue: 250})
	w2 := Wrap(Horizontal, 0, 0, a, b)
	w2.SetCSSFlexContainer(true)
	w2.SetWidth(300)
	w2.Layout(NewConstraints(0, 300, 0, 400))
	nearF(t, w2.Size().H, 60, "basis wrap height")
	nearF(t, b.Size().W, 250, "basis wrap width")
	nearF(t, b.Bounds().Min.Y, 30, "basis wrap line2 y")

	// default CSS shrink in wrap: single 300 item in 200 shrinks to 200.
	c := fixedBox(300, 30)
	w3 := Wrap(Horizontal, 0, 0, c)
	w3.SetCSSFlexContainer(true)
	w3.SetWidth(200)
	w3.Layout(NewConstraints(0, 200, 0, 400))
	nearF(t, c.Size().W, 200, "wrap shrink single item")
}
