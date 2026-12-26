package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// TestWrapCSSPreservesBasisOnCrossStretch 回归：CSS flex 换行容器在交叉轴
// stretch 阶段重排子项时必须保留主轴 flex-basis/flex-grow 结果（此前被
// 0..Inf 重置，Form 的 labelCol/wrapperCol 百分比列宽全部塌回自然宽）。
func TestWrapCSSPreservesBasisOnCrossStretch(t *testing.T) {
	row := Wrap(Horizontal, 0, 0)
	row.SetCrossAlign(CrossStretch)
	row.SetCSSFlexContainer(true)
	row.SetFillWidth(true)
	a := Box(BoxSpec{}).SetSize2(30, 10)
	a.SetFlexItemStyle(FlexItemStyle{Grow: 0, Shrink: 0, Basis: FlexBasisPercent, BasisValue: 0.25})
	b := Box(BoxSpec{})
	b.SetFlexItemStyle(FlexItemStyle{Grow: 0, Shrink: 0, Basis: FlexBasisPercent, BasisValue: 0.5})
	c := Box(BoxSpec{})
	c.SetFlexItemStyle(FlexItemStyle{Grow: 1, Shrink: 1, Basis: FlexBasisPx, BasisValue: 0})
	row.Add(a, b, c)
	sz := row.Layout(TightConstraints(geom.Size{W: 600, H: 32}))
	if sz != geom.Sz(600, 32) {
		t.Fatalf("row size=%v want 600x32", sz)
	}
	ch := row.Children()
	if ch[0].Size().W != 150 {
		t.Fatalf("basis 25%% item w=%v want 150", ch[0].Size().W)
	}
	if ch[1].Size().W != 300 || ch[1].Size().H != 32 {
		t.Fatalf("basis 50%% item size=%v want 300x32", ch[1].Size())
	}
	// grow=1/basis=0 吃掉剩余 150 并拉伸到交叉轴高 32。
	if ch[2].Size().W != 150 || ch[2].Size().H != 32 {
		t.Fatalf("grow item size=%v want 150x32", ch[2].Size())
	}
	if ch[1].Bounds().Min.X != 150 {
		t.Fatalf("item1 x=%v want 150", ch[1].Bounds().Min.X)
	}
}

// TestWrapCSSWrapRunsWithPercentBasis 百分比 basis 超行宽时逐项换行成独立行。
func TestWrapCSSWrapRunsWithPercentBasis(t *testing.T) {
	row := Wrap(Horizontal, 0, 0)
	row.SetCrossAlign(CrossStretch)
	row.SetCSSFlexContainer(true)
	row.SetFillWidth(true)
	a := Box(BoxSpec{})
	a.SetFlexItemStyle(FlexItemStyle{Grow: 0, Shrink: 0, Basis: FlexBasisPercent, BasisValue: 1})
	b := Box(BoxSpec{})
	b.SetFlexItemStyle(FlexItemStyle{Grow: 0, Shrink: 0, Basis: FlexBasisPercent, BasisValue: 1})
	row.Add(a, b)
	sz := row.Layout(TightConstraints(geom.Size{W: 500, H: 100}))
	if sz.H != 100 {
		t.Fatalf("row h=%v", sz.H)
	}
	if a.Size().W != 500 || b.Size().W != 500 {
		t.Fatalf("full-row items=%v / %v want width 500", a.Size(), b.Size())
	}
	if b.Bounds().Min.Y < a.Bounds().Max.Y-0.5 {
		t.Fatalf("second item must stack below: a=%v b=%v", a.Bounds(), b.Bounds())
	}
}
