package scene

// fillWidth 在纵向 Flex 的**权重子项**上同样生效（CSS width:100%）：
// 此前权重子测量丢了钉宽，fillWidth+flex 的包装层会收缩到内容自然宽
//（app 缩放工具条的 body 787≠2880 实证：内容区半宽、命中全偏）。

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

func TestLayoutFlexFillWidthWeighted(t *testing.T) {
	root := Flex(Vertical, 0)
	root.SetSize2(400, 300)

	// 非权重 fillWidth 子（工具条形态，固定高 40）。
	bar := Box(BoxSpec{})
	bar.SetFillWidth(true)
	bar.SetHeight(40)
	root.Add(bar)

	// 权重 fillWidth 子（内容 body 形态）：必须铺满 400 宽 + 剩余高。
	body := Box(BoxSpec{})
	body.SetFillWidth(true)
	body.SetFlex(1, FlexTight)
	inner := Box(BoxSpec{})
	inner.SetSize2(100, 40)
	body.Add(inner)
	root.Add(body)

	root.Layout(TightConstraints(geom.Sz(400, 300)))

	if got := body.Size().W; got != 400 {
		t.Fatalf("fillWidth+flex 子宽 %v，期望 400（权重子漏钉宽回归）", got)
	}
	if body.Size().H <= 0 || body.Size().H >= 300 {
		t.Fatalf("flex 子高 %v，期望剩余高度 (0,300)", body.Size().H)
	}
	if got := body.Size().H; got != 260 {
		t.Fatalf("flex 子高 %v，期望 300-40=260", got)
	}
	if got := bar.Size().W; got != 400 {
		t.Fatalf("非权重 fillWidth 子宽 %v，期望 400", got)
	}
}
