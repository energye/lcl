package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// cardTitle 是官方头部标题形态（antd headerFontSize 16 / fontWeightStrong 600；
// wg 值组件模型下字号字重由标题组件自带，卡片不强制）。
func cardTitle(ctx *ui.BuildContext, s string) ui.Widget {
	return &widgets.Label{Text: s, Size: ctx.ThemeOr().Font.SizeLG, Weight: text.SemiBold}
}

// fixedW 复现官方 demo 的 style={{width}}：卡片定宽，分段按内容自适应。
func fixedW(w float32, c ui.Widget) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		n := c.Build(ctx)
		n.SetWidth(w)
		return n
	})
}

func main() {
	launcher.Main(doc.Meta{
		ID: "card", Title: "Card 卡片", Group: doc.GroupDisplay,
		What: []string{
			"内容容器，按 antd 5.29.3 分段：头部（56 高、通栏 1px 底边）/ 封面 / 正文（内距 24）/ actions",
			"默认 outlined：1px colorBorderSecondary 描边、无阴影；Elevated=投影（antd variant=borderless 等价，阴影为引擎单层近似）",
			"对齐范围为现有 API：Title/Content/Footer/Cover/Actions/Padding/Elevated；extra/size/hoverable/Card.Meta/Grid/tabs/loading 未实现（见对齐卡）",
		},
		Demos: []doc.Demo{
			{Title: "三段式卡片", Note: "官方 basic 形态：头部（min 56、标题 16/600）+ 正文（内距 24）+ 底部（wg 扩展，官方无 footer prop）", Build: func(ctx *ui.BuildContext) ui.Widget {
				card := widgets.NewCard(&widgets.Label{Text: "卡片正文 · 内容由 ui.Widget 组合"})
				card.Title = cardTitle(ctx, "卡片标题")
				card.Footer = &widgets.Label{Text: "底部区域"}
				return fixedW(300, card)
			}},
			{Title: "actions 操作区", Note: "官方 actions：正文后通栏 1px 线、逐项等分、项间竖分隔（高 22）、行高 47（1 线 + 12+22+12）；文字 .45 由操作项组件自带", Build: func(ctx *ui.BuildContext) ui.Widget {
				card := widgets.NewCard(&widgets.Label{Text: "带操作区的卡片"})
				card.Title = cardTitle(ctx, "actions 卡片")
				th := ctx.ThemeOr()
				card.Actions = []ui.Widget{
					&widgets.Label{Text: "收藏", Color: th.Color.TextDescription},
					&widgets.Label{Text: "编辑", Color: th.Color.TextDescription},
					&widgets.Label{Text: "分享", Color: th.Color.TextDescription},
				}
				return fixedW(300, card)
			}},
			{Title: "cover 封面卡片", Note: "cover 位于头部之后、正文之前，全面宽无内距；描边形态左右（无头部时含顶部）出血 1px 覆盖边框", Build: func(ctx *ui.BuildContext) ui.Widget {
				card := widgets.NewCard(&widgets.Label{Text: "封面下方是标题与正文"})
				card.Title = cardTitle(ctx, "cover 卡片")
				card.Cover = doc.Node(func(c *ui.BuildContext) *scene.Node {
					row := scene.Flex(scene.Horizontal, 0).SetHeight(120).SetCrossAlign(scene.CrossCenter).SetMainAlign(scene.MainCenter)
					row.Add((&widgets.Avatar{Icon: "user", Size: 64}).Build(c))
					return row
				})
				return fixedW(240, card)
			}},
			{Title: "无边框卡片", Note: "Elevated=true：无描边 + 阴影（antd variant=borderless 等价；官方 boxShadowTertiary 三层，wg 单层近似）", Build: func(ctx *ui.BuildContext) ui.Widget {
				card := widgets.NewCard(&widgets.Label{Text: "仅阴影无描边（variant=borderless 等价）"})
				card.Title = cardTitle(ctx, "无边框卡片")
				card.Elevated = true
				return fixedW(300, card)
			}},
			{Title: "简单卡片", Note: "官方 simple 形态：仅内容，无头部（正文内距 24）", Build: func(ctx *ui.BuildContext) ui.Widget {
				card := widgets.NewCard(&widgets.Label{Text: "纯内容卡片：无标题、无头部分隔线（官方 simple demo 等价）"})
				return fixedW(300, card)
			}},
			{Title: "多列卡片", Note: "官方 in-column 形态：三列等分 + 16 间距的无边框卡片（Row/Col 组合等价；演示行定宽 900 便于几何断言）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					th := c.ThemeOr()
					row := scene.Flex(scene.Horizontal, th.Space.XL)
					row.SetWidth(900)
					for _, name := range []string{"卡片一", "卡片二", "卡片三"} {
						card := widgets.NewCard(&widgets.Label{Text: "内容 · " + name})
						card.Title = cardTitle(c, name)
						card.Elevated = true
						n := card.Build(c)
						n.SetFlex(1, scene.FlexTight)
						row.Add(n)
					}
					return row
				})
			}},
		},
		API: []doc.APIRow{
			{Name: "NewCard", Type: "func(content ui.Widget) *Card", Default: "outlined", Desc: "构造（默认描边无阴影，与官方默认一致）"},
			{Name: "Title", Type: "ui.Widget", Desc: "头部标题（头段 min 56、内距 0 24；字号字重由标题组件自带，官方 16/600）"},
			{Name: "Content", Type: "ui.Widget", Desc: "正文区（内距 Padding）"},
			{Name: "Footer", Type: "ui.Widget", Desc: "底部区（正文段内追加；wg 扩展，官方无 footer prop）"},
			{Name: "Cover", Type: "ui.Widget", Desc: "封面区（头下/正文上，全面宽；内容勿设固定宽度）"},
			{Name: "Actions", Type: "[]ui.Widget", Desc: "操作区（通栏顶线、逐项等分、竖分隔、行高 47；悬停主色由内容组件自管）"},
			{Name: "Padding", Type: "geom.Insets", Default: "Space.XXL(24)", Desc: "正文内距（antd body padding）"},
			{Name: "Elevated", Type: "bool", Default: "false", Desc: "投影=无描边+阴影（antd variant=borderless 等价；阴影单层近似）"},
		},
	})
}
