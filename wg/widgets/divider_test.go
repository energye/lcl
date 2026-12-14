package widgets

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// dividerStack 把若干组件竖排进定宽列并布局，返回各子节点（相对列内坐标）。
func dividerStack(t *testing.T, w float32, ws ...ui.Widget) []*scene.Node {
	t.Helper()
	ctx := testCtx()
	col := scene.Flex(scene.Vertical, 0)
	for _, x := range ws {
		col.Add(x.Build(ctx))
	}
	col.SetWidth(w)
	col.Layout(scene.NewConstraints(w, w, 0, 2000))
	return col.Children()
}

func divNear(t *testing.T, got, want, tol float32, what string) {
	t.Helper()
	if math.Abs(float64(got-want)) > float64(tol) {
		t.Fatalf("%s = %.4f，期望 %.4f±%.4f", what, got, want, tol)
	}
}

func TestDividerBareMargins(t *testing.T) {
	above, below := Spacer{Width: 10, Height: 10}, Spacer{Width: 10, Height: 10}
	cases := []struct {
		name string
		d    *Divider
		want float32
	}{
		{"default", &Divider{}, 24},
		{"small", &Divider{Size: DividerSizeSmall}, 8},
		{"middle", &Divider{Size: DividerSizeMiddle}, 16},
		{"large", &Divider{Size: DividerSizeLarge}, 24}, // 官方 large 不生成类名
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := dividerStack(t, 600, above, tc.d, below)
			line := n[1]
			if line.Size().W != 600 {
				t.Fatalf("通栏宽 = %v，应 600", line.Size().W)
			}
			divNear(t, line.Size().H, 1, 0.001, "线高")
			divNear(t, line.Bounds().Min.Y-n[0].Bounds().Max.Y, tc.want, 0.01, "上边距")
			divNear(t, n[2].Bounds().Min.Y-line.Bounds().Max.Y, tc.want, 0.01, "下边距")
		})
	}
}

func TestDividerWithTextCenter(t *testing.T) {
	above, below := Spacer{Width: 10, Height: 10}, Spacer{Width: 10, Height: 10}
	d := &Divider{Text: "分 组"}
	n := dividerStack(t, 600, above, d, below)
	root := n[1]
	divNear(t, root.Size().W, 600, 0.01, "根宽")
	wantH := float32(16) * dividerLineHeight
	divNear(t, root.Size().H, wantH, 0.01, "根高（16×22/14）")
	divNear(t, root.Bounds().Min.Y-n[0].Bounds().Max.Y, 16, 0.01, "上边距 16")

	ch := root.Children()
	if len(ch) != 3 {
		t.Fatalf("带文字子节点 = %d，应 3（线段/标题/线段）", len(ch))
	}
	left, span, right := ch[0], ch[1], ch[2]
	lay := text.LayoutText("分 组", text.DefaultFont(16).WithWeight(text.Medium), text.Options{LineHeight: dividerLineHeight})
	divNear(t, span.Size().W, lay.Size.W+32, 0.01, "标题盒宽（文本+1em×2）")
	divNear(t, left.Size().W, right.Size().W, 0.01, "center 两段等宽")
	divNear(t, left.Size().W, (600-span.Size().W)/2, 0.01, "段宽=剩余宽一半")
	divNear(t, span.Bounds().Min.X, left.Size().W, 0.01, "标题起点")
	// 线段 translateY(50%) quirk：1px 线顶边 = 容器垂直中线。
	divNear(t, left.Bounds().Min.Y, root.Size().H/2, 0.01, "左段顶=中线")
	divNear(t, left.Size().H, 1, 0.001, "线段高 1")
	txt := span.Children()[0].Text()
	if txt == nil || txt.LayoutFont.Weight != text.Medium {
		t.Fatalf("标题字重应为 Medium(500)")
	}
	if txt.Color != testCtx().ThemeOr().Color.Text {
		t.Fatalf("标题色应为 Color.Text")
	}
}

func TestDividerOrientation(t *testing.T) {
	textW := text.LayoutText("左标题", text.DefaultFont(16).WithWeight(text.Medium), text.Options{LineHeight: dividerLineHeight}).Size.W
	spanW := textW + 32

	t.Run("start默认5%", func(t *testing.T) {
		root := dividerStack(t, 600, &Divider{Text: "左标题", Orientation: DividerOrientationStart})[0]
		left, span := root.Children()[0], root.Children()[1]
		divNear(t, left.Size().W, (600-spanW)*0.05, 0.02, "近端段=剩余宽 5%")
		divNear(t, span.Bounds().Min.X, left.Size().W, 0.01, "标题紧跟近端段")
	})
	t.Run("end默认5%", func(t *testing.T) {
		root := dividerStack(t, 600, &Divider{Text: "左标题", Orientation: DividerOrientationEnd})[0]
		left, right := root.Children()[0], root.Children()[2]
		divNear(t, right.Size().W, (600-spanW)*0.05, 0.02, "远端段=剩余宽 5%")
		divNear(t, left.Size().W+right.Size().W+spanW, 600, 0.02, "三段合计=根宽")
	})
	t.Run("start margin0", func(t *testing.T) {
		m := float32(0)
		root := dividerStack(t, 600, &Divider{Text: "左标题", Orientation: DividerOrientationStart, OrientationMargin: &m})[0]
		left, span := root.Children()[0], root.Children()[1]
		divNear(t, left.Size().W, 0, 0.001, "近端段归零")
		divNear(t, span.Bounds().Min.X, 0, 0.001, "标题贴根左缘")
		divNear(t, span.Size().W, textW+16, 0.01, "近端 padding 归零、远端保留 16")
	})
	t.Run("start margin50", func(t *testing.T) {
		m := float32(50)
		root := dividerStack(t, 600, &Divider{Text: "左标题", Orientation: DividerOrientationStart, OrientationMargin: &m})[0]
		span := root.Children()[1]
		divNear(t, span.Bounds().Min.X, 50, 0.01, "标题距左缘 50")
		divNear(t, span.Size().W, textW+16, 0.01, "近端 padding 0、远端 16")
	})
	t.Run("end margin50", func(t *testing.T) {
		m := float32(50)
		root := dividerStack(t, 600, &Divider{Text: "左标题", Orientation: DividerOrientationEnd, OrientationMargin: &m})[0]
		right, span := root.Children()[2], root.Children()[1]
		divNear(t, right.Size().W, 0, 0.001, "远端段归零")
		divNear(t, span.Bounds().Min.X+span.Size().W, 550, 0.01, "标题右缘=根右-50")
		divNear(t, span.Size().W, textW+16, 0.01, "近端 padding 0、远端 16")
	})
	t.Run("center忽略margin", func(t *testing.T) {
		m := float32(50)
		root := dividerStack(t, 600, &Divider{Text: "左标题", Orientation: DividerOrientationCenter, OrientationMargin: &m})[0]
		left, span, right := root.Children()[0], root.Children()[1], root.Children()[2]
		divNear(t, left.Size().W, right.Size().W, 0.01, "center 仍等分")
		divNear(t, span.Size().W, textW+32, 0.01, "center 保持两侧 1em 内距")
	})
}

func TestDividerPlain(t *testing.T) {
	root := dividerStack(t, 600, &Divider{Text: "正文", Plain: true})[0]
	divNear(t, root.Size().H, 22, 0.01, "plain 行高 22")
	span := root.Children()[1]
	lay := text.LayoutText("正文", text.DefaultFont(14).WithWeight(text.Normal), text.Options{LineHeight: dividerLineHeight})
	divNear(t, span.Size().W, lay.Size.W+28, 0.01, "plain 内距 1em=14×2")
	if w := span.Children()[0].Text().LayoutFont.Weight; w != text.Normal {
		t.Fatalf("plain 字重 = %v，应 Normal(400)", w)
	}
}

func TestDividerSizeWithText(t *testing.T) {
	cases := []struct {
		size DividerSize
		want float32
	}{
		{DividerSizeSmall, 8},
		{DividerSizeMiddle, 16},
		{DividerSizeLarge, 16}, // 带文字默认 16，large 不覆盖
		{DividerSizeUnset, 16},
	}
	for _, tc := range cases {
		above := Spacer{Width: 10, Height: 10}
		n := dividerStack(t, 600, above, &Divider{Text: "标题", Size: tc.size})
		divNear(t, n[1].Bounds().Min.Y-n[0].Bounds().Max.Y, tc.want, 0.01, "带文字档位边距")
	}
}

func TestDividerVariant(t *testing.T) {
	if p := dividerPaint(DividerVariantSolid, false, geom.RGBA(0, 0, 0)); len(p.Dash) != 0 {
		t.Fatalf("solid 不应带 dash：%v", p.Dash)
	}
	if p := dividerPaint(DividerVariantSolid, true, geom.RGBA(0, 0, 0)); len(p.Dash) != 2 || p.Dash[0] != 3 || p.Dash[1] != 2 {
		t.Fatalf("dashed 节奏 = %v，应 [3 2]（Chrome 实测）", p.Dash)
	}
	if p := dividerPaint(DividerVariantDotted, false, geom.RGBA(0, 0, 0)); len(p.Dash) != 2 || p.Dash[0] != 1 || p.Dash[1] != 1 {
		t.Fatalf("dotted 节奏 = %v，应 [1 1]", p.Dash)
	}
	// variant 非 solid 时优先于 dashed（官方 CSS 后序覆盖）。
	if p := dividerPaint(DividerVariantDotted, true, geom.RGBA(0, 0, 0)); len(p.Dash) != 2 || p.Dash[0] != 1 {
		t.Fatalf("dotted+dashed 应为 dotted：%v", p.Dash)
	}
}

func TestDividerVertical(t *testing.T) {
	ctx := testCtx()
	row := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossCenter)
	row.Add(Spacer{Width: 20, Height: 10}.Build(ctx))
	row.Add((&Divider{Vertical: true}).Build(ctx))
	row.Add(Spacer{Width: 20, Height: 10}.Build(ctx))
	row.Layout(scene.NewConstraints(0, 400, 0, 100))
	ch := row.Children()
	line := ch[1]
	divNear(t, line.Size().W, 1, 0.001, "竖线宽 1")
	divNear(t, line.Size().H, 0.9*14, 0.01, "竖线高 0.9em=12.6")
	divNear(t, line.Bounds().Min.X-ch[0].Bounds().Max.X, 8, 0.01, "左外边距 8")
	divNear(t, ch[2].Bounds().Min.X-line.Bounds().Max.X, 8, 0.01, "右外边距 8")

	// 竖直形态不渲染 children（官方同语义）。
	withText := dividerStack(t, 600, &Divider{Vertical: true, Text: "忽略"})[0]
	if len(withText.Children()) != 0 {
		t.Fatalf("竖直带文字不应渲染标题，子节点 %d", len(withText.Children()))
	}
}

func TestDividerTokens(t *testing.T) {
	tk := &DividerTokens{TextPaddingInline: 20, OrientationMargin: 0.2, VerticalMarginInline: 16}
	root := dividerStack(t, 600, &Divider{Text: "标题", Orientation: DividerOrientationStart, Tokens: tk})[0]
	left, span := root.Children()[0], root.Children()[1]
	lay := text.LayoutText("标题", text.DefaultFont(16).WithWeight(text.Medium), text.Options{LineHeight: dividerLineHeight})
	divNear(t, span.Size().W, lay.Size.W+40, 0.01, "组件 token 内距 20×2")
	divNear(t, left.Size().W, (600-span.Size().W)*0.2, 0.02, "组件 token 分割比 0.2")

	ctx := testCtx()
	row := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossCenter)
	row.Add(Spacer{Width: 10, Height: 10}.Build(ctx))
	row.Add((&Divider{Vertical: true, Tokens: tk}).Build(ctx))
	row.Add(Spacer{Width: 10, Height: 10}.Build(ctx))
	row.Layout(scene.NewConstraints(0, 400, 0, 100))
	divNear(t, row.Children()[1].Bounds().Min.X-row.Children()[0].Bounds().Max.X, 16, 0.01, "竖线 token 外距 16")
}

func TestDividerFillWidthUnbounded(t *testing.T) {
	// 父级无界时 fillWidth 退化为自然宽（裸线 0），与全库 fillWidth 契约一致。
	line := (&Divider{}).Build(testCtx())
	line.Layout(scene.Unbounded())
	if line.Size().W != 0 {
		t.Fatalf("无界父级裸线宽 = %v，应 0", line.Size().W)
	}
}
