package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

const flexDemoW = float32(600)

var (
	basicVertical bool
	basicRadio    = &widgets.RadioGroup{Options: []string{"horizontal", "vertical"}, Value: "horizontal"}

	alignJustify    = "flex-start"
	alignAlign      = "flex-start"
	alignJustifySeg = widgets.NewSegmented("flex-start", "center", "flex-end", "space-between", "space-around", "space-evenly")
	alignAlignSeg   = widgets.NewSegmented("flex-start", "center", "flex-end")
	alignButtons    []*widgets.Button

	gapChoice  = "small"
	gapRadio   = &widgets.RadioGroup{Options: []string{"small", "middle", "large", "customize"}, Value: "small"}
	gapSlider  = widgets.NewSlider(0, 100, 0)
	gapButtons []*widgets.Button

	wrapButtons []*widgets.Button
	comboBtn    = widgets.NewButton("Get Started")
)

func init() {
	basicRadio.OnChange = func(v string) {
		basicVertical = v == "vertical"
		basicDemo.MarkDirty()
	}

	alignJustifySeg.Selected = 0
	alignJustifySeg.HitLabel = "align-just"
	alignJustifySeg.OnChange = func(i int) {
		alignJustify = alignJustifySeg.Options[i]
		alignDemo.MarkDirty()
	}
	alignAlignSeg.Selected = 0
	alignAlignSeg.HitLabel = "align-align"
	alignAlignSeg.OnChange = func(i int) {
		alignAlign = alignAlignSeg.Options[i]
		alignDemo.MarkDirty()
	}
	for i := 0; i < 4; i++ {
		b := widgets.NewButton("Primary")
		b.Type = widgets.TypePrimary
		b.HitLabel = "flex-align-btn"
		alignButtons = append(alignButtons, b)
	}

	gapRadio.OnChange = func(v string) {
		gapChoice = v
		gapDemo.MarkDirty()
	}
	gapSlider.Width = flexDemoW
	gapSlider.Step = 1
	gapSlider.OnChange = func(v float32) { gapDemo.MarkDirty() }
	for _, bt := range []widgets.ButtonType{widgets.TypePrimary, widgets.TypeDefault, widgets.TypeDashed, widgets.TypeLink} {
		text := "Primary"
		switch bt {
		case widgets.TypeDefault:
			text = "Default"
		case widgets.TypeDashed:
			text = "Dashed"
		case widgets.TypeLink:
			text = "Link"
		}
		b := widgets.NewButton(text)
		b.Type = bt
		b.HitLabel = "flex-gap-btn"
		gapButtons = append(gapButtons, b)
	}

	for i := 0; i < 24; i++ {
		b := widgets.NewButton("Button")
		b.Type = widgets.TypePrimary
		b.HitLabel = "flex-wrap-btn"
		wrapButtons = append(wrapButtons, b)
	}
	comboBtn.Type = widgets.TypePrimary
	comboBtn.HitLabel = "flex-combo-btn"
}

func boolPtr(v bool) *bool { return &v }

// flexDemoWidget 是状态化 demo 外壳：控件状态变化时重建整个 demo 子树
// （Flex 结构随状态改变，不能只重绘控件自身）。
type flexDemoWidget struct {
	ui.Base
	build func(*ui.BuildContext) ui.Widget
}

func (d *flexDemoWidget) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(d)
	return ctx.Build(d.build(ctx))
}

var (
	basicDemo = &flexDemoWidget{build: buildBasicDemo}
	alignDemo = &flexDemoWidget{build: buildAlignDemo}
	gapDemo   = &flexDemoWidget{build: buildGapDemo}
)

func buildBasicDemo(ctx *ui.BuildContext) ui.Widget {
	return adaptiveFrame(func(w float32) ui.Widget {
		black := geom.RGBA(0x16, 0x77, 0xff)
		half := geom.RGBAa(0x16, 0x77, 0xff, 0xbf)
		blocks := make([]ui.Widget, 4)
		for i := 0; i < 4; i++ {
			c := black
			if i%2 == 1 {
				c = half
			}
			blocks[i] = colorBlock("flex-basic-block", c, w/4, 54)
		}
		inner := labelFlex("flex-basic-inner", widgets.Flex{
			Vertical:  basicVertical,
			FillWidth: boolPtr(false),
			Children:  blocks,
		})
		return labelFlex("flex-basic", widgets.Flex{
			Vertical: true,
			Gap:      widgets.FlexGapMiddle,
			Width:    w,
			Children: []ui.Widget{basicRadio, inner},
		})
	})
}

func buildAlignDemo(ctx *ui.BuildContext) ui.Widget {
	return adaptiveFrame(func(w float32) ui.Widget {
		box := alignBox{
			label: "flex-align-box",
			f: widgets.Flex{
				Width:    w,
				Height:   120,
				Justify:  justifyFrom(alignJustify),
				Align:    alignFrom(alignAlign),
				Children: widgetButtons(alignButtons),
			},
		}
		return labelFlex("flex-align", widgets.Flex{
			Vertical: true,
			Gap:      widgets.FlexGapMiddle,
			Width:    w,
			Align:    widgets.FlexAlignFlexStart,
			Children: []ui.Widget{
				widgets.Label{Text: "Select justify :"},
				alignJustifySeg,
				widgets.Label{Text: "Select align :"},
				alignAlignSeg,
				box,
			},
		})
	})
}

func buildGapDemo(ctx *ui.BuildContext) ui.Widget {
	return adaptiveFrame(func(w float32) ui.Widget {
		gapSlider.Width = w
		children := []ui.Widget{gapRadio}
		if gapChoice == "customize" {
			children = append(children, gapSlider)
		}
		children = append(children, labelFlex("flex-gap-row", widgets.Flex{
			Gap:      gapFrom(gapChoice, gapSlider.Value),
			Width:    w,
			Children: widgetButtons(gapButtons),
		}))
		return labelFlex("flex-gap", widgets.Flex{
			Vertical: true,
			Gap:      widgets.FlexGapMiddle,
			Width:    w,
			Children: children,
		})
	})
}

type flexW struct {
	label string
	f     widgets.Flex
}

func (w flexW) Build(ctx *ui.BuildContext) *scene.Node {
	n := w.f.Build(ctx)
	if w.label != "" {
		n.SetHitLabel(w.label)
	}
	return n
}

func labelFlex(label string, f widgets.Flex) ui.Widget {
	return flexW{label: label, f: f}
}

// alignBox 复刻官方 demo 的 style={boxStyle}（宽 100%、高 120、圆角 6、
// 1px #40a9ff 边框）；wg 的 CSS style 层 N/A，以盒属性 + 1px 内距表达。
type alignBox struct {
	label string
	f     widgets.Flex
}

func (a alignBox) Build(ctx *ui.BuildContext) *scene.Node {
	n := a.f.Build(ctx)
	n.SetBox(scene.BoxSpec{
		Border: scene.Stroke(geom.RGBA(0x40, 0xa9, 0xff), 1),
		Radius: 6,
	})
	n.SetPadding(geom.InLTRB(1, 1, 1, 1))
	if a.label != "" {
		n.SetHitLabel(a.label)
	}
	return n
}

// paddedFlex 表达官方 style={{padding:32}} 的嵌套 Flex。
type paddedFlex struct {
	label string
	pad   float32
	f     widgets.Flex
}

func (p paddedFlex) Build(ctx *ui.BuildContext) *scene.Node {
	n := p.f.Build(ctx)
	n.SetPadding(geom.InLTRB(p.pad, p.pad, p.pad, p.pad))
	if p.label != "" {
		n.SetHitLabel(p.label)
	}
	return n
}

func colorBlock(label string, c geom.Color, w, h float32) ui.Widget {
	return doc.Node(func(*ui.BuildContext) *scene.Node {
		n := scene.Box(scene.BoxSpec{Fill: scene.Solid(c)}).SetSize2(w, h)
		n.SetHit(scene.HitSpec{Label: label})
		return n
	})
}

func demoFrame(width float32, build func(w float32) ui.Widget) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		box := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Radius: th.Radius.Base,
		})
		box.SetWidth(width + 32)
		box.SetPadding(geom.InLTRB(16, 16, 16, 16))
		box.Add(ctx.Build(build(width)))
		return box
	})
}

// adaptiveFrame 返回跟随视口宽度自适应的演示容器（官方 Flex demo 的
// width:100% 语义）：读 doc.StageWidth（登记 ViewportSize 依赖），窗口
// 缩放后重排/重新换行；固定尺寸 demo（组合使用 620 卡片）仍用 demoFrame。
func adaptiveFrame(build func(w float32) ui.Widget) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		frameW := doc.StageWidth(ctx)
		if frameW < 152 {
			frameW = 152
		}
		innerW := frameW - 32
		box := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Radius: th.Radius.Base,
		})
		box.SetWidth(frameW)
		box.SetPadding(geom.InLTRB(16, 16, 16, 16))
		box.Add(ctx.Build(build(innerW)))
		return box
	})
}

func justifyFrom(s string) widgets.FlexJustify {
	switch s {
	case "center":
		return widgets.FlexJustifyCenter
	case "flex-end":
		return widgets.FlexJustifyFlexEnd
	case "space-between":
		return widgets.FlexJustifySpaceBetween
	case "space-around":
		return widgets.FlexJustifySpaceAround
	case "space-evenly":
		return widgets.FlexJustifySpaceEvenly
	default:
		return widgets.FlexJustifyFlexStart
	}
}

func alignFrom(s string) widgets.FlexAlign {
	switch s {
	case "center":
		return widgets.FlexAlignCenter
	case "flex-end":
		return widgets.FlexAlignFlexEnd
	default:
		return widgets.FlexAlignFlexStart
	}
}

func gapFrom(choice string, custom float32) widgets.FlexGap {
	switch choice {
	case "middle":
		return widgets.FlexGapMiddle
	case "large":
		return widgets.FlexGapLarge
	case "customize":
		return widgets.FlexGapPx(custom)
	default:
		return widgets.FlexGapSmall
	}
}

func widgetButtons(bs []*widgets.Button) []ui.Widget {
	out := make([]ui.Widget, len(bs))
	for i := range bs {
		out[i] = bs[i]
	}
	return out
}
