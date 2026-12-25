package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func main() {
	launcher.Main(meta())
}

func meta() doc.Meta {
	return doc.Meta{
		ID: "flex", Title: "Flex 弹性布局", Group: doc.GroupLayout,
		What: []string{
			"antd Flex 5.29.3 语义：vertical、wrap（nowrap/wrap/wrap-reverse/bool）、justify 全 12 值、align 全 10 值（含 baseline/self-*）、flex CSS 简写、gap（small=8/middle=16/large=24 或自定义 px）",
			"默认 justify=normal 等价 start；默认 align=normal 等价 stretch；空子项 display:none（0×0）；块级宽度铺满父级",
			"多行换行：每行独立 justify/交叉对齐、align-items stretch 拉满本行槽、默认 align-content stretch 均分多余交叉空间、wrap-reverse 反向行序/列序",
			"嵌套与 flex 简写：grow/shrink/basis（auto/px/%/content）按 CSS 主轴算法分配；注意 wg 父级非 Flex 块流语境可用 FillWidth=false 收缩为内容宽",
			"未支持（N/A）：component DOM 元素/自定义组件类型、CSS 类/DOM 属性（className/rootClassName/prefixCls/style/classNames/restProps/RTL）、富 ReactNode",
		},
		Demos: []doc.Demo{
			{Title: "基本布局", Note: "Radio 切换 horizontal / vertical；4 个子块宽 25%、高 54", Build: func(ctx *ui.BuildContext) ui.Widget {
				return basicDemo
			}},
			{Title: "对齐方式", Note: "Segmented 切换 justify 与 align；盒高 120、圆角 6、1px #40a9ff 边框", Build: func(ctx *ui.BuildContext) ui.Widget {
				return alignDemo
			}},
			{Title: "设置间隙", Note: "small 8 / middle 16 / large 24 / customize（Slider 0–100 自定义 px）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return gapDemo
			}},
			{Title: "自动换行", Note: "wrap + gap=small（8）；24 个 Primary Button 随窗口宽度自动换行", Build: func(ctx *ui.BuildContext) ui.Widget {
				return adaptiveFrame(func(w float32) ui.Widget {
					return labelFlex("flex-wrap", widgets.Flex{
						Wrap:     widgets.FlexWrapOn,
						Gap:      widgets.FlexGapSmall,
						Width:    w,
						Children: widgetButtons(wrapButtons),
					})
				})
			}},
			{Title: "组合使用", Note: "嵌套 Flex：外层 space-between + 右侧 vertical/flex-end/space-between padding32；图片以本地占位块表达（wg 无网络 IO）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return demoFrame(620, func(w float32) ui.Widget {
					th := ctx.ThemeOr()
					media := doc.Node(func(*ui.BuildContext) *scene.Node {
						n := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceActive)}).SetSize2(273, 300)
						n.SetHit(scene.HitSpec{Label: "flex-combo-media"})
						return n
					})
					title := widgets.Label{
						Text:     "“antd is an enterprise-class UI design language and React UI library.”",
						Size:     24,
						Weight:   text.SemiBold,
						MaxWidth: 281,
					}
					info := paddedFlex{
						label: "flex-combo-info",
						pad:   32,
						f: widgets.Flex{
							Vertical:  true,
							Align:     widgets.FlexAlignFlexEnd,
							Justify:   widgets.FlexJustifySpaceBetween,
							Width:     345,
							FillWidth: boolPtr(false),
							Children:  []ui.Widget{title, comboBtn},
						},
					}
					row := labelFlex("flex-combo-row", widgets.Flex{
						Width:     w - 2,
						Justify:   widgets.FlexJustifySpaceBetween,
						FillWidth: boolPtr(false),
						Children:  []ui.Widget{media, info},
					})
					card := scene.Box(scene.BoxSpec{
						Fill:   scene.Solid(th.Color.Surface),
						Border: scene.Stroke(th.Color.Split, 1),
						Radius: th.Radius.LG,
					})
					card.SetWidth(w)
					card.SetPadding(geom.InLTRB(1, 1, 1, 1))
					card.Add(ctx.Build(row))
					card.SetHit(scene.HitSpec{Label: "flex-combo-card"})
					return doc.Node(func(*ui.BuildContext) *scene.Node { return card })
				})
			}},
		},
		API: []doc.APIRow{
			{Name: "Vertical", Type: "bool", Default: "false", Desc: "vertical：主轴垂直（flex-direction:column）"},
			{Name: "Wrap", Type: "widgets.FlexWrap", Default: "FlexWrapOff", Desc: "Off(nowrap/false) / On(wrap/true) / Reverse(wrap-reverse)"},
			{Name: "Justify", Type: "widgets.FlexJustify", Default: "Normal", Desc: "12 值：normal/flex-start/flex-end/start/end/center/space-between/space-around/space-evenly/stretch/left/right"},
			{Name: "Align", Type: "widgets.FlexAlign", Default: "Normal(→stretch)", Desc: "10 值：normal/stretch/flex-start/flex-end/start/end/center/baseline/self-start/self-end"},
			{Name: "Flex", Type: "string", Default: "\"\"", Desc: "CSS flex 简写（1/auto/none/grow shrink basis；px/%/auto/content）"},
			{Name: "Gap", Type: "widgets.FlexGap", Default: "\"\"", Desc: "small=8/middle=16/large=24；自定义 px 单值或 \"row column\" 双值"},
			{Name: "Children", Type: "[]ui.Widget", Desc: "子元素（antd children；空则 display:none）"},
			{Name: "Width / Height", Type: "float32", Default: "0", Desc: "wg 布局扩展（对应 style 的宽/高）：0=自动"},
			{Name: "FillWidth", Type: "*bool", Default: "nil", Desc: "wg 扩展：nil=块级铺满（无固定宽且未设 Flex）/显式覆盖"},
			{Name: "FlexGapPx", Type: "func(float32) FlexGap", Desc: "数值间距转 FlexGap（antd gap={number}）"},
			{Name: "component / CSS 类 / DOM / 富 Node", Type: "N/A", Desc: "DOM 标签/组件类型、className/style/classNames/restProps、ReactNode children、RTL"},
		},
	}
}
