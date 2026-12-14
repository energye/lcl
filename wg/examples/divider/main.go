package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func main() {
	launcher.Main(meta())
}

// meta 组装文档页描述（main 与像素诊断测试共用）。
func meta() doc.Meta {
	return doc.Meta{
		ID: "divider", Title: "Divider 分隔线", Group: doc.GroupBasic,
		What: []string{
			"用一条线分隔内容区块或行内操作（antd Divider 5.29.3 语义）",
			"水平形态块级通栏（fillWidth），裸线上下外边距 24；size 档位 small 8 / middle 16 / large（=默认）24",
			"带文字：16/500 标题 + 1em 内距；orientation start/end 按剩余宽 5%/95% 分割，orientationMargin 以像素指定标题距近端距离（近端线段归零、近端内距归零）",
			"plain 把标题降为正文样式（14/400，1em 内距随字号=14）；variant/dashed 提供虚线（3 实/2 空）与点线（1/1）",
			"竖直形态 1px × 0.9em、横向外边距 8（官方行内基线居中，wg 置于 Row 用 CrossCenter 等价）",
			"1px 线吸附设备像素行（Hairline）：分数坐标不再把细线 AA 拆成两行，浅色线清晰不发虚；Color 覆盖线色（官方 customize-style 的 borderColor 定制，wg 无 CSS/全局 token 入口）",
			"未支持（N/A）：富 ReactNode 标题（仅字符串）、className/style/rootClassName/prefixCls（wg 无 CSS 类与 DOM 样式体系；线色由 Color 覆盖，borderWidth 等其余 style 定制无对应）、全局 token 覆盖（margin/marginLG/lineWidth/colorSplit）、RTL",
		},
		Demos: []doc.Demo{
			{Title: "水平分隔线", Note: "官方 horizontal：默认实线（上下 24）与 dashed 虚线（Chrome 边框 3 实/2 空）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "上方内容：分隔线把不同区块分开，间距由 Divider 自身外边距提供。"))
					col.Add((&widgets.Divider{}).Build(c))
					col.Add(dividerPara(c, "下方内容：默认 separator 是 1px colorSplit 实线。"))
					col.Add((&widgets.Divider{Dashed: true}).Build(c))
					col.Add(dividerPara(c, "虚线形态（antd dashed，等效 variant=dashed）。"))
					return dividerSurface(c, col)
				})
			}},
			{Title: "带文字分隔线", Note: "官方 with-text：center 等分；start/end 默认 5%/95%（作用于剩余宽）；orientationMargin=0 贴边、=50 距边 50px（近端内距归零）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					m50, m0 := float32(50), float32(0)
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "带文字：上面的段落。"))
					col.Add((&widgets.Divider{Text: "居中标题"}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "左侧标题", Orientation: widgets.DividerOrientationStart}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "右侧标题", Orientation: widgets.DividerOrientationEnd}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{
						Text: "左标题 orientationMargin=0", Orientation: widgets.DividerOrientationStart,
						OrientationMargin: &m0,
					}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{
						Text: "右标题 orientationMargin=50", Orientation: widgets.DividerOrientationEnd,
						OrientationMargin: &m50,
					}).Build(c))
					col.Add(dividerPara(c, "下面的段落。"))
					return dividerSurface(c, col)
				})
			}},
			{Title: "间距尺寸", Note: "官方 size：small=8 / middle=16 / large（不生成类名，回退默认 24）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "small 分隔线上方。"))
					col.Add((&widgets.Divider{Size: widgets.DividerSizeSmall}).Build(c))
					col.Add(dividerPara(c, "small 分隔线下方（middle 上方）。"))
					col.Add((&widgets.Divider{Size: widgets.DividerSizeMiddle}).Build(c))
					col.Add(dividerPara(c, "middle 分隔线下方（large 上方）。"))
					col.Add((&widgets.Divider{Size: widgets.DividerSizeLarge}).Build(c))
					col.Add(dividerPara(c, "large：与默认同形（24）。"))
					return dividerSurface(c, col)
				})
			}},
			{Title: "文字非标题样式", Note: "官方 plain：标题降为正文 14/400，1em 内距随字号=14；orientation 仍生效", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "上面的段落。"))
					col.Add((&widgets.Divider{Text: "正文标题", Plain: true}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "左侧正文", Plain: true, Orientation: widgets.DividerOrientationStart}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "右侧正文", Plain: true, Orientation: widgets.DividerOrientationEnd}).Build(c))
					col.Add(dividerPara(c, "下面的段落。"))
					return dividerSurface(c, col)
				})
			}},
			{Title: "竖直分隔线", Note: "官方 vertical：1px × 0.9em（14px→12.6）、左右外边距 8；行内文本链用 Row+CrossCenter 表达", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					th := c.ThemeOr()
					row := scene.Flex(scene.Horizontal, 0)
					row.SetCrossAlign(scene.CrossCenter)
					row.Add((&widgets.Label{Text: "竖直示例文本"}).Build(c))
					row.Add((&widgets.Divider{Vertical: true}).Build(c))
					link := func(s string) *scene.Node {
						return (&widgets.Label{Text: s, Color: th.Color.Primary}).Build(c)
					}
					row.Add(link("链接一"))
					row.Add((&widgets.Divider{Vertical: true}).Build(c))
					row.Add(link("链接二"))
					row.Add((&widgets.Divider{Vertical: true, Dashed: true}).Build(c))
					row.Add(link("虚线竖线"))
					return dividerSurface(c, row)
				})
			}},
			{Title: "线型变体", Note: "官方 variant：solid / dotted（1 实/1 空）/ dashed（3 实/2 空）；variant 非 solid 时优先于 dashed 开关", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "上面的段落。"))
					col.Add((&widgets.Divider{Text: "实线 Solid"}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "点线 Dotted", Variant: widgets.DividerVariantDotted}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "虚线 Dashed", Variant: widgets.DividerVariantDashed, Dashed: true}).Build(c))
					col.Add(dividerPara(c, "下面的段落。"))
					return dividerSurface(c, col)
				})
			}},
			{Title: "组件 token", Note: "antd ComponentToken 三件：TextPaddingInline(默认 1em)/OrientationMargin(默认 0.05)/VerticalMarginInline(默认 8)；全局 token 覆盖无对应（N/A）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					tk := &widgets.DividerTokens{TextPaddingInline: 16, OrientationMargin: 0.2, VerticalMarginInline: 16}
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "上面的段落。"))
					col.Add((&widgets.Divider{Text: "居中标题", Tokens: tk}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "左侧标题", Orientation: widgets.DividerOrientationStart, Tokens: tk}).Build(c))
					col.Add(dividerPara(c, "中间的段落。"))
					col.Add((&widgets.Divider{Text: "右侧标题", Orientation: widgets.DividerOrientationEnd, Tokens: tk}).Build(c))
					col.Add(dividerPara(c, "orientationMargin 0.2：近端线段占剩余宽 20%（默认 5%）。"))
					return dividerSurface(c, col)
				})
			}},
			{Title: "自定义线色", Note: "antd customize-style 的线色定制（wg 以 Color 字段表达；style 仍 N/A）：官方绿 #7CB305 实线/虚线/标题/竖线 + 主色/危险色", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					green := geom.RGBA(0x7C, 0xB3, 0x05)
					th := c.ThemeOr()
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(dividerPara(c, "上面的段落。"))
					col.Add((&widgets.Divider{Color: green}).Build(c))
					col.Add(dividerPara(c, "官方绿 #7CB305 实线。"))
					col.Add((&widgets.Divider{Color: green, Dashed: true}).Build(c))
					col.Add(dividerPara(c, "绿色虚线。"))
					col.Add((&widgets.Divider{Color: green, Text: "绿色标题"}).Build(c))
					col.Add(dividerPara(c, "绿色带文字标题。"))
					row := scene.Flex(scene.Horizontal, 0)
					row.SetCrossAlign(scene.CrossCenter)
					lab := func(s string) { row.Add((&widgets.Label{Text: s}).Build(c)) }
					lab("绿色")
					row.Add((&widgets.Divider{Vertical: true, Color: green}).Build(c))
					lab("主色")
					row.Add((&widgets.Divider{Vertical: true, Color: th.Color.Primary}).Build(c))
					lab("危险")
					row.Add((&widgets.Divider{Vertical: true, Color: th.Color.Danger}).Build(c))
					lab("结束")
					col.Add(row)
					col.Add((&widgets.Divider{Color: th.Color.Primary}).Build(c))
					col.Add(dividerPara(c, "主色 #1677FF 实线。"))
					col.Add((&widgets.Divider{Color: th.Color.Danger}).Build(c))
					col.Add(dividerPara(c, "危险色 #FF4D4F 实线。"))
					return dividerSurface(c, col)
				})
			}},
		},
		API: []doc.APIRow{
			{Name: "Text", Type: "string", Desc: "标题（antd children；仅字符串，富 Node N/A；竖直形态不渲染）"},
			{Name: "Vertical", Type: "bool", Default: "false", Desc: "竖直分隔线（antd type=\"vertical\"）：1×0.9em + 横向外边距 8"},
			{Name: "Orientation", Type: "DividerOrientation", Default: "Center", Desc: "标题位置 center/start/end（antd left/right 旧别名同值）"},
			{Name: "OrientationMargin", Type: "*float32", Default: "nil（token 0.05）", Desc: "标题距近端像素（antd orientationMargin 数值形态）；仅 start/end；近端线段与内距归零"},
			{Name: "Plain", Type: "bool", Default: "false", Desc: "标题降为正文样式 14/400（内距 1em 随字号=14）"},
			{Name: "Variant", Type: "DividerVariant", Default: "Solid", Desc: "线型 solid/dashed(3/2)/dotted(1/1)；非 solid 优先于 Dashed"},
			{Name: "Dashed", Type: "bool", Default: "false", Desc: "虚线开关（antd legacy dashed）"},
			{Name: "Size", Type: "DividerSize", Default: "Unset", Desc: "水平间距 small 8 / middle 16 / Unset·Large 默认（裸线 24、带文字 16）"},
			{Name: "Color", Type: "geom.Color", Default: "Color.Split", Desc: "线色覆盖（antd customize-style 的 borderColor 定制；零值=主题 Split）；1px 线吸附设备像素行"},
			{Name: "Tokens", Type: "*DividerTokens", Default: "nil", Desc: "组件 token：TextPaddingInline/OrientationMargin/VerticalMarginInline"},
			{Name: "className / style / rootClassName / prefixCls", Type: "N/A", Default: "—", Desc: "wg 无 CSS 类/DOM 样式体系；borderWidth 等其余样式定制无对应（线色已由 Color 覆盖）"},
		},
	}
}

// dividerSurface 把演示内容放进白色内容面：antd 文档页即白底，舞台的
// #FAFAFA 会让 colorSplit 细线与背景混（真窗复验反馈）。
func dividerSurface(ctx *ui.BuildContext, content *scene.Node) *scene.Node {
	th := ctx.ThemeOr()
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(content)
	return box
}

// dividerPara 是演示段落（官方 demo 的 <p> 占位，定宽 560 便于通栏断言）。
func dividerPara(ctx *ui.BuildContext, s string) *scene.Node {
	return (&widgets.Label{Text: s, MaxWidth: 560}).Build(ctx)
}
