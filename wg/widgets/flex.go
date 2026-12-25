package widgets

import (
	"math"
	"strconv"
	"strings"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// FlexWrap 对应 antd Flex.wrap（CSS flex-wrap）。
type FlexWrap uint8

const (
	// FlexWrapOff 不换行（antd wrap=false / "nowrap" / 缺省）。
	FlexWrapOff FlexWrap = iota
	// FlexWrapOn 换行（antd wrap=true / "wrap"）。
	FlexWrapOn
	// FlexWrapReverse 反向换行（antd wrap="wrap-reverse"）。
	FlexWrapReverse
)

// FlexJustify 对应 antd Flex.justify（CSS justify-content；零值 normal）。
type FlexJustify uint8

const (
	FlexJustifyNormal FlexJustify = iota
	FlexJustifyFlexStart
	FlexJustifyFlexEnd
	FlexJustifyStart
	FlexJustifyEnd
	FlexJustifyCenter
	FlexJustifySpaceBetween
	FlexJustifySpaceAround
	FlexJustifySpaceEvenly
	FlexJustifyStretch
	FlexJustifyLeft
	FlexJustifyRight
)

// FlexAlign 对应 antd Flex.align（CSS align-items；零值 normal）。
type FlexAlign uint8

const (
	FlexAlignNormal FlexAlign = iota
	FlexAlignStretch
	FlexAlignFlexStart
	FlexAlignFlexEnd
	FlexAlignStart
	FlexAlignEnd
	FlexAlignCenter
	FlexAlignBaseline
	FlexAlignSelfStart
	FlexAlignSelfEnd
)

// FlexGap 对应 antd Flex.gap：small|middle|large 预设，或自定义 CSS gap
// （DIP px 单值/双值，例如 "12px"、"10px 20px"）。
type FlexGap string

const (
	FlexGapSmall  FlexGap = "small"
	FlexGapMiddle FlexGap = "middle"
	FlexGapLarge  FlexGap = "large"
)

// FlexGapPx 把数值间距转成 FlexGap（antd gap={number}）。
func FlexGapPx(px float32) FlexGap {
	return FlexGap(strconv.FormatFloat(float64(px), 'f', -1, 32) + "px")
}

// Flex 是 antd Flex 组件（弹性布局容器）。
type Flex struct {
	// Vertical 主轴垂直（flex-direction:column）。
	Vertical bool
	// Wrap 换行模式。
	Wrap FlexWrap
	// Justify 主轴对齐（CSS justify-content）。
	Justify FlexJustify
	// Align 交叉轴对齐（CSS align-items）；缺省 normal 等价 stretch。
	Align FlexAlign
	// Flex 是 CSS flex 简写（如 "1"、"auto"、"none"、"1 1 auto"、
	// "0 0 120px"），作用于本容器作为父 flex 子项时的主轴分配。
	Flex string
	// Gap 元素间隙（预设或自定义 px；换行时同时作用于行/列间隙）。
	Gap FlexGap
	// Children 子元素（antd ReactNode children；富节点由 widget 组合表达）。
	Children []ui.Widget
	// Width/Height 是 wg 布局扩展（antd 经 style 设置）：0 表示自动。
	Width, Height float32
	// FillWidth 覆盖块级宽度默认：nil = 未设（无固定宽且未设 Flex 时铺满
	// 父内容宽，等价块级 Flex）；显式 true/false 强制覆盖。
	FillWidth *bool
}

func parseFlexGapLength(tok string) (float32, bool) {
	s := strings.ToLower(strings.TrimSpace(tok))
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "px") {
		s = strings.TrimSpace(strings.TrimSuffix(s, "px"))
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return float32(v), true
}

// flexGaps 解析 gap 为 row-gap / column-gap（DIP）。
func flexGaps(th *theme.Data, g FlexGap) (row, col float32) {
	s := strings.TrimSpace(string(g))
	switch s {
	case "":
		return 0, 0
	case "small":
		return th.Space.MD, th.Space.MD
	case "middle":
		return th.Space.XL, th.Space.XL
	case "large":
		return th.Space.XXL, th.Space.XXL
	}
	fields := strings.Fields(s)
	switch len(fields) {
	case 1:
		if v, ok := parseFlexGapLength(fields[0]); ok {
			return v, v
		}
	case 2:
		r, ok1 := parseFlexGapLength(fields[0])
		c, ok2 := parseFlexGapLength(fields[1])
		if ok1 && ok2 {
			return r, c
		}
	}
	return 0, 0
}

func flexMainAlign(j FlexJustify, axis scene.Axis) scene.MainAlign {
	switch j {
	case FlexJustifyFlexEnd, FlexJustifyEnd:
		return scene.MainEnd
	case FlexJustifyRight:
		if axis == scene.Horizontal {
			return scene.MainEnd
		}
		return scene.MainStart
	case FlexJustifyCenter:
		return scene.MainCenter
	case FlexJustifySpaceBetween:
		return scene.MainSpaceBetween
	case FlexJustifySpaceAround:
		return scene.MainSpaceAround
	case FlexJustifySpaceEvenly:
		return scene.MainSpaceEvenly
	default:
		return scene.MainStart
	}
}

func flexCrossAlign(a FlexAlign, axis scene.Axis) scene.CrossAlign {
	switch a {
	case FlexAlignFlexEnd, FlexAlignEnd, FlexAlignSelfEnd:
		return scene.CrossEnd
	case FlexAlignCenter:
		return scene.CrossCenter
	case FlexAlignBaseline:
		if axis == scene.Horizontal {
			return scene.CrossBaseline
		}
		return scene.CrossStart
	case FlexAlignFlexStart, FlexAlignStart, FlexAlignSelfStart:
		return scene.CrossStart
	default:
		return scene.CrossStretch
	}
}

func parseFlexBasis(tok string) (scene.FlexBasisMode, float32, bool) {
	s := strings.ToLower(strings.TrimSpace(tok))
	if s == "" {
		return scene.FlexBasisAuto, 0, false
	}
	if s == "auto" || s == "content" {
		return scene.FlexBasisAuto, 0, true
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return scene.FlexBasisAuto, 0, false
		}
		return scene.FlexBasisPercent, float32(v / 100), true
	}
	if v, ok := parseFlexGapLength(s); ok {
		return scene.FlexBasisPx, v, true
	}
	return scene.FlexBasisAuto, 0, false
}

func parseFlexNumber(tok string) (float32, bool) {
	s := strings.TrimSpace(tok)
	if s == "" || strings.HasSuffix(strings.ToLower(s), "px") || strings.HasSuffix(s, "%") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return float32(v), true
}

// parseFlexShorthand 解析 antd Flex `flex` CSS 简写（grow shrink basis）。
func parseFlexShorthand(s string) (scene.FlexItemStyle, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return scene.FlexItemStyle{}, false
	}
	switch strings.ToLower(s) {
	case "none":
		return scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisAuto}, true
	case "auto":
		return scene.FlexItemStyle{Grow: 1, Shrink: 1, Basis: scene.FlexBasisAuto}, true
	case "initial":
		return scene.FlexItemStyle{Grow: 0, Shrink: 1, Basis: scene.FlexBasisAuto}, true
	}
	fields := strings.Fields(s)
	switch len(fields) {
	case 1:
		if v, ok := parseFlexNumber(fields[0]); ok {
			return scene.FlexItemStyle{Grow: v, Shrink: 1, Basis: scene.FlexBasisPx}, true
		}
		if m, v, ok := parseFlexBasis(fields[0]); ok {
			return scene.FlexItemStyle{Grow: 1, Shrink: 1, Basis: m, BasisValue: v}, true
		}
	case 2:
		if g, ok := parseFlexNumber(fields[0]); ok {
			if sh, ok2 := parseFlexNumber(fields[1]); ok2 {
				return scene.FlexItemStyle{Grow: g, Shrink: sh, Basis: scene.FlexBasisPx}, true
			}
			if m, v, ok2 := parseFlexBasis(fields[1]); ok2 {
				return scene.FlexItemStyle{Grow: g, Shrink: 1, Basis: m, BasisValue: v}, true
			}
		}
	case 3:
		g, ok1 := parseFlexNumber(fields[0])
		sh, ok2 := parseFlexNumber(fields[1])
		m, v, ok3 := parseFlexBasis(fields[2])
		if ok1 && ok2 && ok3 {
			return scene.FlexItemStyle{Grow: g, Shrink: sh, Basis: m, BasisValue: v}, true
		}
	}
	return scene.FlexItemStyle{}, false
}

// Build implements ui.Widget.
func (f Flex) Build(ctx *ui.BuildContext) *scene.Node {
	nodes := buildChildren(ctx, f.Children)
	if len(nodes) == 0 {
		// antd `.ant-flex:empty { display:none }`：不占位、不参与父 stretch。
		n := scene.Empty().SetSize2(0, 0)
		n.SetHit(scene.HitSpec{Label: "flex"})
		return n
	}
	th := ctx.ThemeOr()
	axis := scene.Horizontal
	if f.Vertical {
		axis = scene.Vertical
	}
	rowGap, colGap := flexGaps(th, f.Gap)
	mainGap, runGap := colGap, rowGap
	if axis == scene.Vertical {
		mainGap, runGap = rowGap, colGap
	}
	var n *scene.Node
	if f.Wrap == FlexWrapOff {
		n = scene.Flex(axis, mainGap, nodes...)
	} else {
		n = scene.Wrap(axis, mainGap, runGap, nodes...)
		if f.Wrap == FlexWrapReverse {
			n.SetWrapReverse(true)
		}
	}
	n.SetCSSFlexContainer(true)
	n.SetMainAlign(flexMainAlign(f.Justify, axis))
	n.SetCrossAlign(flexCrossAlign(f.Align, axis))
	if f.Width > 0 {
		n.SetWidth(f.Width)
	}
	if f.Height > 0 {
		n.SetHeight(f.Height)
	}
	itemStyle, hasFlex := parseFlexShorthand(f.Flex)
	fill := f.Width <= 0 && !hasFlex
	if f.FillWidth != nil {
		fill = *f.FillWidth
	}
	if fill {
		n.SetFillWidth(true)
	}
	if hasFlex {
		n.SetFlexItemStyle(itemStyle)
	}
	n.SetHit(scene.HitSpec{Label: "flex"})
	return n
}
