package widgets

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func flexBuild(t *testing.T, f Flex, w, h float32) *scene.Node {
	t.Helper()
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: w, H: h}))
	return n
}

func flexNear(t *testing.T, got, want float32, what string) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.05 {
		t.Fatalf("%s = %.2f, want %.2f", what, got, want)
	}
}

func boxes(n int, w, h float32) []ui.Widget {
	out := make([]ui.Widget, n)
	for i := range out {
		out[i] = Spacer{Width: w, Height: h}
	}
	return out
}

func TestFlexDefaultJustifyAlign(t *testing.T) {
	// default align=stretch: auto cross size child stretches to container height.
	f := Flex{Width: 600, Height: 120, Children: []ui.Widget{
		Label{Text: "A"}, Spacer{Width: 40, Height: 20},
	}}
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 600, H: 120}))
	ch := n.Children()
	flexNear(t, ch[0].Bounds().Min.X, 0, "default justify start x")
	flexNear(t, ch[0].Size().H, 120, "default align stretch auto height")
	flexNear(t, ch[1].Size().H, 20, "fixed cross stays 20")
	flexNear(t, ch[1].Bounds().Min.Y, 0, "fixed cross at cross-start")
	flexNear(t, ch[1].Bounds().Min.X, ch[0].Size().W, "no gap by default")
}

func TestFlexJustifyValues(t *testing.T) {
	cases := []struct {
		j     FlexJustify
		first float32
	}{
		{FlexJustifyNormal, 0},
		{FlexJustifyFlexStart, 0},
		{FlexJustifyStart, 0},
		{FlexJustifyStretch, 0},
		{FlexJustifyLeft, 0},
		{FlexJustifyCenter, 210},
		{FlexJustifyFlexEnd, 420},
		{FlexJustifyEnd, 420},
		{FlexJustifyRight, 420},
	}
	for _, tc := range cases {
		f := Flex{Width: 600, Height: 40, Justify: tc.j, Children: boxes(3, 60, 30)}
		n := f.Build(testCtx())
		n.Layout(scene.TightConstraints(geom.Size{W: 600, H: 40}))
		flexNear(t, n.Children()[0].Bounds().Min.X, tc.first, "justify first x")
		flexNear(t, n.Children()[1].Bounds().Min.X, tc.first+60, "justify second x")
	}
	// space-* with 3x60 in 600 (free 420).
	f := Flex{Width: 600, Height: 40, Justify: FlexJustifySpaceBetween, Children: boxes(3, 60, 30)}
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 600, H: 40}))
	xs := []float32{0, 270, 540}
	for i, ch := range n.Children() {
		flexNear(t, ch.Bounds().Min.X, xs[i], "space-between")
	}
	f = Flex{Width: 600, Height: 40, Justify: FlexJustifySpaceAround, Children: boxes(3, 60, 30)}
	n = f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 600, H: 40}))
	xs = []float32{70, 270, 470}
	for i, ch := range n.Children() {
		flexNear(t, ch.Bounds().Min.X, xs[i], "space-around")
	}
	f = Flex{Width: 600, Height: 40, Justify: FlexJustifySpaceEvenly, Children: boxes(3, 60, 30)}
	n = f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 600, H: 40}))
	xs = []float32{105, 270, 435}
	for i, ch := range n.Children() {
		flexNear(t, ch.Bounds().Min.X, xs[i], "space-evenly")
	}
	// vertical left/right both start (measured browser behavior).
	for _, j := range []FlexJustify{FlexJustifyLeft, FlexJustifyRight} {
		v := Flex{Vertical: true, Width: 200, Height: 300, Justify: j, Children: boxes(2, 40, 30)}
		vn := v.Build(testCtx())
		vn.Layout(scene.TightConstraints(geom.Size{W: 200, H: 300}))
		flexNear(t, vn.Children()[1].Bounds().Min.Y, 30, "vertical left/right start")
	}
}

func TestFlexAlignValues(t *testing.T) {
	fixed := func() []ui.Widget {
		return []ui.Widget{
			Spacer{Width: 40, Height: 20},
			Spacer{Width: 40, Height: 80},
		}
	}
	cases := []struct {
		a      FlexAlign
		second float32
	}{
		{FlexAlignNormal, 0},
		{FlexAlignStretch, 0},
		{FlexAlignFlexStart, 0},
		{FlexAlignStart, 0},
		{FlexAlignSelfStart, 0},
		{FlexAlignCenter, 20},
		{FlexAlignFlexEnd, 40},
		{FlexAlignEnd, 40},
		{FlexAlignSelfEnd, 40},
	}
	for _, tc := range cases {
		f := Flex{Width: 400, Height: 120, Align: tc.a, Children: fixed()}
		n := f.Build(testCtx())
		n.Layout(scene.TightConstraints(geom.Size{W: 400, H: 120}))
		flexNear(t, n.Children()[1].Bounds().Min.Y, tc.second, "align y")
	}
	// vertical: align start/center/end/stretch horizontal.
	vf := func(a FlexAlign) *scene.Node {
		f := Flex{Vertical: true, Width: 600, Height: 120, Align: a, Children: []ui.Widget{
			Label{Text: "A"}, Label{Text: "BB"},
		}}
		n := f.Build(testCtx())
		n.Layout(scene.TightConstraints(geom.Size{W: 600, H: 120}))
		return n
	}
	flexNear(t, vf(FlexAlignFlexStart).Children()[0].Bounds().Min.X, 0, "v align start")
	flexNear(t, vf(FlexAlignFlexEnd).Children()[1].Bounds().Max.X, 600, "v align end right")
	vn := vf(FlexAlignStretch)
	flexNear(t, vn.Children()[0].Size().W, 600, "v align stretch width")
}

func TestFlexBaseline(t *testing.T) {
	f := Flex{Width: 400, Height: 120, Align: FlexAlignBaseline, Children: []ui.Widget{
		Label{Text: "A", Size: 12},
		Label{Text: "B", Size: 24},
		Label{Text: "C", Size: 36},
	}}
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 400, H: 120}))
	var base float32
	for i, ch := range n.Children() {
		txt := ch.Text()
		if txt == nil || txt.Layout == nil {
			t.Fatalf("child %d is not text", i)
		}
		b := ch.Bounds().Min.Y + txt.Layout.Lines[0].Baseline
		if i == 0 {
			base = b
		} else {
			flexNear(t, b, base, "baseline equal")
		}
	}
}

func TestFlexGapPresetsAndCustom(t *testing.T) {
	for _, tc := range []struct {
		g    FlexGap
		want float32
	}{
		{FlexGapSmall, 8}, {FlexGapMiddle, 16}, {FlexGapLarge, 24},
		{FlexGapPx(12), 12}, {"medium", 0},
	} {
		f := Flex{Width: 400, Height: 40, Gap: tc.g, Children: boxes(3, 40, 20)}
		n := f.Build(testCtx())
		n.Layout(scene.TightConstraints(geom.Size{W: 400, H: 40}))
		ch := n.Children()
		flexNear(t, ch[1].Bounds().Min.X-ch[0].Bounds().Max.X, tc.want, "gap "+string(tc.g))
	}
	// pair: row 10 / column 20.
	f := Flex{Width: 240, Wrap: FlexWrapOn, Gap: "10px 20px", Children: boxes(5, 100, 30)}
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 240, H: 100}))
	ch := n.Children()
	flexNear(t, ch[1].Bounds().Min.X-ch[0].Bounds().Max.X, 20, "column gap")
	flexNear(t, ch[2].Bounds().Min.Y-ch[0].Bounds().Max.Y, 10, "row gap")
}

func TestFlexWrapAndReverse(t *testing.T) {
	f := Flex{Width: 240, Wrap: FlexWrapOn, Children: boxes(5, 100, 30)}
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 240, H: 90}))
	ch := n.Children()
	wantY := []float32{0, 0, 30, 30, 60}
	for i := range ch {
		flexNear(t, ch[i].Bounds().Min.Y, wantY[i], "wrap y")
	}
	f.Wrap = FlexWrapReverse
	n = f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 240, H: 90}))
	ch = n.Children()
	wantY = []float32{60, 60, 30, 30, 0}
	for i := range ch {
		flexNear(t, ch[i].Bounds().Min.Y, wantY[i], "wrap-reverse y")
	}
	// nowrap explicitly keeps single line; CSS default shrink=1 compresses 3x100 into 240 (80 each).
	f = Flex{Width: 240, Wrap: FlexWrapOff, Children: boxes(3, 100, 30)}
	n = f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 240, H: 30}))
	flexNear(t, n.Children()[2].Bounds().Min.X, 160, "nowrap shrink x")
	flexNear(t, n.Children()[0].Size().W, 80, "nowrap shrink w")
}

func TestFlexEmptyChildren(t *testing.T) {
	f := Flex{Width: 100, Height: 50}
	n := f.Build(testCtx())
	flexNear(t, n.Size().W, 0, "empty width")
	flexNear(t, n.Size().H, 0, "empty height")
	if n.HitSpec().Label != "flex" {
		t.Fatalf("empty hit label = %q", n.HitSpec().Label)
	}
}

func TestFlexShorthand(t *testing.T) {
	child := func(val string, natural float32) *Flex {
		return &Flex{Flex: val, Children: []ui.Widget{Spacer{Width: natural, Height: 20}}}
	}
	run := func(val string, natural float32) float32 {
		ch := child(val, natural)
		f := Flex{Width: 400, Height: 30, Gap: FlexGapSmall, Children: []ui.Widget{
			Spacer{Width: 80, Height: 30}, ch, Spacer{Width: 80, Height: 30},
		}}
		n := f.Build(testCtx())
		n.Layout(scene.TightConstraints(geom.Size{W: 400, H: 30}))
		return n.Children()[1].Size().W
	}
	flexNear(t, run("1", 39), 224, "flex 1")
	flexNear(t, run("auto", 39), 224, "flex auto")
	flexNear(t, run("1 1 auto", 39), 224, "flex 1 1 auto")
	flexNear(t, run("none", 39), 39, "flex none")
	flexNear(t, run("0 0 120px", 39), 120, "flex basis px")
	flexNear(t, run("0 0 50%", 39), 200, "flex basis percent")
	// growth distribution with auto basis among flexible siblings.
	a := &Flex{Flex: "1 1 auto", Children: []ui.Widget{Spacer{Width: 50, Height: 20}}}
	b := &Flex{Flex: "2 1 auto", Children: []ui.Widget{Spacer{Width: 20, Height: 20}}}
	f := Flex{Width: 400, Height: 20, Children: []ui.Widget{Spacer{Width: 80, Height: 20}, a, b}}
	n := f.Build(testCtx())
	n.Layout(scene.TightConstraints(geom.Size{W: 400, H: 20}))
	flexNear(t, n.Children()[1].Size().W, 133.33, "auto grow 1")
	flexNear(t, n.Children()[2].Size().W, 186.67, "auto grow 2")
}

func TestFlexBlockWidthDefaultAndOverride(t *testing.T) {
	mk := func(f *Flex) *scene.Node {
		inner := f.Build(testCtx())
		col := scene.Flex(scene.Vertical, 0, inner)
		col.SetWidth(400)
		col.Layout(scene.TightConstraints(geom.Size{W: 400, H: 200}))
		return col.Children()[0]
	}
	block := mk(&Flex{Children: []ui.Widget{Spacer{Width: 40, Height: 20}}})
	flexNear(t, block.Size().W, 400, "default block width fills parent")
	noFill := mk(&Flex{FillWidth: boolPtr(false), Children: []ui.Widget{Spacer{Width: 40, Height: 20}}})
	flexNear(t, noFill.Size().W, 40, "FillWidth=false shrinks to content")
}

func TestFlexShorthandParser(t *testing.T) {
	cases := []struct {
		in     string
		grow   float32
		shrink float32
		mode   scene.FlexBasisMode
		basis  float32
		ok     bool
	}{
		{"1", 1, 1, scene.FlexBasisPx, 0, true},
		{"none", 0, 0, scene.FlexBasisAuto, 0, true},
		{"auto", 1, 1, scene.FlexBasisAuto, 0, true},
		{"1 1 auto", 1, 1, scene.FlexBasisAuto, 0, true},
		{"0 0 120px", 0, 0, scene.FlexBasisPx, 120, true},
		{"2 3 25%", 2, 3, scene.FlexBasisPercent, 0.25, true},
		{"1 30px", 1, 1, scene.FlexBasisPx, 30, true},
	}
	for _, tc := range cases {
		st, ok := parseFlexShorthand(tc.in)
		if ok != tc.ok || st.Grow != tc.grow || st.Shrink != tc.shrink || st.Basis != tc.mode || math.Abs(float64(st.BasisValue-tc.basis)) > 1e-4 {
			t.Fatalf("parse %q = %+v ok=%v", tc.in, st, ok)
		}
	}
	if _, ok := parseFlexShorthand("bogus"); ok {
		t.Fatal("bogus should be invalid")
	}
}
