package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 官方 demo 映射（antd 5.29.3 components/descriptions/demo）：
// basic/border/vertical/vertical-border/size/block/text/padding → 本页
// 9 卡（扩展卡为 wg 补充：Colon 开关 + Item.Extra）；responsive（断点
// 对象）/style（styles 语义）/jsx（children 写法）/component-token 记
// 不支持，见 alignment-cards/descriptions.md。
var (
	descBasic = func() *widgets.Descriptions {
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "姓名", Content: "周毛毛"},
			{Label: "电话", Content: "1810000000"},
			{Label: "居住地", Content: "浙江杭州"},
			{Label: "备注", Content: "无"},
			{Label: "联系地址", Content: "浙江省杭州市西湖区文三路 18 号"},
		})
		d.Title = "用户信息"
		d.Columns = 3
		d.Width = 900
		return d
	}()

	descBorder = func() *widgets.Descriptions {
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "产品", Content: "云数据库"},
			{Label: "计费方式", Content: "预付费"},
			{Label: "自动续费", Content: "是"},
			{Label: "订单时间", Content: "2018-04-24 18:00:00"},
			{Label: "使用时间", Content: "2019-04-24 18:00:00", Span: 2},
			{Label: "状态", Content: "运行中", Span: 3},
			{Label: "协商金额", Content: "¥80.00"},
			{Label: "折扣", Content: "¥20.00"},
			{Label: "官方收据", Content: "¥60.00"},
			{Label: "配置信息", Content: "数据盘类型: MongoDB\n数据库版本: 3.4\n套餐: dds.mongo.mid"},
		})
		d.Title = "用户信息"
		d.Columns = 3
		d.Bordered = true
		d.Width = 900
		return d
	}()

	descVertical = func() *widgets.Descriptions {
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "用户名", Content: "周林"},
			{Label: "手机号", Content: "1820000000"},
			{Label: "城市", Content: "宁波"},
			{Label: "地址", Content: "宁波市海曙区中山东路 1 号", Span: 2},
			{Label: "说明", Content: "暂无"},
		})
		d.Title = "用户信息"
		d.Columns = 3
		d.Vertical = true
		d.Width = 900
		return d
	}()

	descVerticalBorder = func() *widgets.Descriptions {
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "货物", Content: "云数据库 V2"},
			{Label: "支付", Content: "后付费"},
			{Label: "续期", Content: "否"},
			{Label: "下单时间", Content: "2020-01-01 10:00:00"},
			{Label: "使用时段", Content: "2021-01-01 10:00:00", Span: 2},
			{Label: "运行状态", Content: "已停止", Span: 3},
			{Label: "渠道金额", Content: "¥90.00"},
			{Label: "优惠", Content: "¥30.00"},
			{Label: "凭证", Content: "¥70.00"},
			{Label: "明细", Content: "磁盘: SSD\n版本: 4.0\n套餐: 高可用"},
		})
		d.Title = "用户信息"
		d.Columns = 3
		d.Vertical = true
		d.Bordered = true
		d.Width = 900
		return d
	}()

	descSizeBordered = &widgets.Descriptions{
		Items: []widgets.DescriptionItem{
			{Label: "商品", Content: "云数据库"},
			{Label: "套餐", Content: "预付费"},
			{Label: "时长", Content: "18:00:00"},
			{Label: "单价", Content: "¥80.00"},
			{Label: "折扣", Content: "¥20.00"},
			{Label: "总价", Content: "¥60.00"},
		},
		Title:    "自定义尺寸",
		Columns:  3,
		Bordered: true,
		Width:    900,
	}
	descSizePlain = &widgets.Descriptions{
		Items: []widgets.DescriptionItem{
			{Label: "商品", Content: "云数据库"},
			{Label: "套餐", Content: "预付费"},
			{Label: "时长", Content: "18:00:00"},
			{Label: "单价", Content: "¥80.00"},
		},
		Title:   "自定义尺寸",
		Columns: 3,
		Width:   900,
	}
	descSizeVal = "default"
	// noteSize 展示当前档位（官方 Radio.Group 切换 size 的等价形态）。
	noteSize      = "当前档位：default"
	noteSizeLabel = doc.NewStatusLabel("", noteSize)
	descSizeGroup = &widgets.RadioGroup{
		Options: []string{"default", "middle", "small"},
		Value:   "default",
	}
	descExtDemoInst = &extDemoState{}

	descBlock = func() *widgets.Descriptions {
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "账号", Content: "周毛毛Z"},
			{Label: "角色", Content: "管理员", Filled: true},
			{Label: "简介", Content: "暂无简介", Filled: true},
			{Label: "备注", Content: "首行尾项 span 补满"},
		})
		d.Title = "整行"
		d.Columns = 3
		d.Bordered = true
		d.Width = 900
		return d
	}()

	descText = func() *widgets.Descriptions {
		noBar := false
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "姓名", Content: "胡彦文"},
			{Label: "电话", Content: "1830000000"},
			{Label: "居住地", Content: "温州"},
			{Label: "参数", Content: "数据盘类型: MongoDB\n数据库版本: 3.4\n套餐: dds.mongo.mid\n存储空间: 10 GB\n副本集: 3\n地域: 华东 1"},
			{Label: "用户表", Span: 2, Widget: &widgets.Table{
				Columns: []widgets.TableColumn{
					{Title: "姓名", Width: 120},
					{Title: "年龄", Width: 80},
					{Title: "住址", Width: 200},
				},
				Rows: [][]any{
					{"胡彦斌", 32, "西湖区湖底公园1号"},
					{"胡彦祖", 42, "西湖区湖底公园1号"},
				},
				Width: 400, Height: 96, RowHeight: 28, HeaderH: 30,
				RowLabel: "desc-table", ShowScrollbar: &noBar,
			}},
		})
		d.Title = "复杂文本"
		d.Columns = 3
		d.Width = 900
		return d
	}()

	descPaddingH = func() *widgets.Descriptions {
		items := make([]widgets.DescriptionItem, 0, 6)
		for i := 0; i < 6; i++ {
			items = append(items, widgets.DescriptionItem{
				Label: "long", Content: "loooooooooooooooooooooooooooooooooooooooooooooooong",
			})
		}
		d := widgets.NewDescriptions(items)
		d.Title = "用户信息"
		d.Columns = 2
		d.Width = 600
		return d
	}()

	descPaddingV = func() *widgets.Descriptions {
		items := make([]widgets.DescriptionItem, 0, 6)
		for i := 0; i < 6; i++ {
			items = append(items, widgets.DescriptionItem{
				Label: "long", Content: "loooooooooooooooooooooooooooooooooooooooooooooooong-v",
			})
		}
		d := widgets.NewDescriptions(items)
		d.Title = "用户信息"
		d.Columns = 2
		d.Vertical = true
		d.Width = 600
		return d
	}()

	// 扩展卡：Item.Extra 的真实操作闭环（编辑 → 多行编辑框预填 → 保存回写）。
	descExtEditing = false
	descExtNote    = "跨列备注（无冒号）"
	descExtArea    = func() *widgets.TextArea {
		ta := &widgets.TextArea{Placeholder: "输入备注"}
		ta.Width, ta.Height = 320, 88
		ta.VScrollbar, ta.HScrollbar = widgets.ScrollbarNever, widgets.ScrollbarNever
		return ta
	}()
	descExtEditBtn = widgets.NewButton("编辑")
	descExtSaveBtn = widgets.NewButton("保存")

	// 官方 responsive demo：column/span 断点对象（antd Record<Breakpoint,int>）。
	// 审计视口 1080 → lg：column 覆盖为 2，折扣/官方 span=1，配置清单
	// span 3 行尾截断为 2，硬件信息整行 2。
	descResponsive = func() *widgets.Descriptions {
		spanFull := map[string]int{"xs": 1, "sm": 2, "md": 3, "lg": 3, "xl": 2, "xxl": 2}
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "云商品", Content: "Cloud Database"},
			{Label: "云套餐", Content: "Prepaid"},
			{Label: "云时长", Content: "18:00:00"},
			{Label: "云单价", Content: "$80.00"},
			{Label: "云折扣", Content: "$20.00", SpanScreens: map[string]int{"xl": 2, "xxl": 2}},
			{Label: "云官方", Content: "$60.00", SpanScreens: map[string]int{"xl": 2, "xxl": 2}},
			{Label: "配置清单", Content: "磁盘: MongoDB\n版本: 3.4\n套餐: dds.mongo.mid", SpanScreens: spanFull},
			{Label: "硬件信息", Content: "CPU: 6 核 3.5 GHz\n存储: 10 GB\n副本: 3\n地域: 华东 1", SpanScreens: spanFull},
		})
		d.Title = "响应式"
		d.ColumnScreens = map[string]int{"xs": 1, "sm": 2, "md": 3, "lg": 2, "xl": 4, "xxl": 4}
		d.Bordered = true
		d.Width = 900
		return d
	}()

	// 官方 component-token demo：组件级 token 覆盖。
	descTokenBorder = func() *widgets.Descriptions {
		red, green, blue := geom.RGBA(255, 0, 0), geom.RGBA(0, 128, 0), geom.RGBA(0, 0, 255)
		f := func(v float32) *float32 { return &v }
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "红底", Content: "labelBg 红色"},
			{Label: "绿字", Content: "contentColor 绿色"},
			{Label: "边距", Content: "titleMarginBottom 2 / itemPadding 8"},
		})
		d.Title = "组件 Token"
		d.Columns = 3
		d.Bordered = true
		d.Width = 900
		d.Tokens = &widgets.DescriptionsTokens{
			LabelBg: &red, TitleColor: &red, TitleMarginBottom: f(2),
			ItemPaddingBottom: f(8), ItemPaddingEnd: f(8),
			ColonMarginLeft: f(20), ColonMarginRight: f(10), ContentColor: &green,
		}
		d.Extra = widgets.Label{Text: "extra color: blue（控件自理）", Size: 14, Color: blue}
		return d
	}()

	descTokenPlain = func() *widgets.Descriptions {
		red := geom.RGBA(255, 0, 0)
		f := func(v float32) *float32 { return &v }
		d := widgets.NewDescriptions([]widgets.DescriptionItem{
			{Label: "红字", Content: "labelColor 红色（仅无边框）"},
			{Label: "行距", Content: "itemPaddingBottom 8"},
			{Label: "补一", Content: "占位"},
			{Label: "补二", Content: "占位"},
		})
		d.Title = "组件 Token（无边框）"
		d.Columns = 2
		d.Width = 900
		d.Tokens = &widgets.DescriptionsTokens{
			LabelColor: &red, ItemPaddingBottom: f(8), ItemPaddingEnd: f(8),
			ColonMarginLeft: f(20), ColonMarginRight: f(10),
		}
		return d
	}()
)

// extEditor 把多行编辑框上提 4px：TextArea 首行文字在 padY(6) + 行内居中
// 处起笔，比 label 行盒低约 5px；上提后首行与 label 文本视感对齐（dem
// 编辑态专用，非引擎语义）。
type extEditor struct{}

func (extEditor) Build(ctx *ui.BuildContext) *scene.Node {
	n := ctx.Build(descExtArea)
	n.SetMargin(geom.InLTRB(0, -4, 0, 0))
	return n
}

type extDemoState struct {
	ui.Base
}

func (e *extDemoState) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(e)
	return ctx.Build(e.buildDescriptions())
}

func (e *extDemoState) buildDescriptions() *widgets.Descriptions {
	note := widgets.DescriptionItem{Label: "备注", Content: descExtNote, Extra: descExtEditBtn}
	if descExtEditing {
		note = widgets.DescriptionItem{Label: "备注", Widget: extEditor{}, Extra: descExtSaveBtn}
	}
	off := false
	d := widgets.NewDescriptions([]widgets.DescriptionItem{
		{Label: "运维状态", Widget: &widgets.Tag{Text: "活跃", Color: geom.RGBA(82, 196, 26)}},
		note,
	})
	d.Title = "扩展（wg）"
	d.Columns = 1
	d.Width = 560
	d.Colon = &off
	return d
}

func extDemo(ctx *ui.BuildContext) ui.Widget {
	return descExtDemoInst
}

func tokenDemo(ctx *ui.BuildContext) ui.Widget {
	return widgets.Column{Gap: 16, Children: []ui.Widget{descTokenBorder, descTokenPlain}}
}

func init() {
	descExtEditBtn.OnClick = func() {
		descExtEditing = true
		text := []rune(descExtNote)
		descExtArea.Editor().SetValue(input.EditingValue{
			Text: descExtNote, Selection: input.RangeAt(int32(len(text))),
		})
		descExtDemoInst.MarkDirty()
	}
	descExtSaveBtn.OnClick = func() {
		descExtNote = descExtArea.Value
		descExtEditing = false
		descExtDemoInst.MarkDirty()
	}
	descSizeGroup.OnChange = func(s string) {
		descSizeVal = s
		descSizeGroup.Value = s
		noteSize = "当前档位：" + s
		noteSizeLabel.SetText(noteSize)
		applySize := func(d *widgets.Descriptions) {
			switch s {
			case "middle":
				d.Size = widgets.DescSizeMiddle
			case "small":
				d.Size = widgets.DescSizeSmall
			default:
				d.Size = widgets.DescSizeDefault
			}
			d.MarkDirty()
		}
		applySize(descSizeBordered)
		applySize(descSizePlain)
	}
}

func sizeDemo(ctx *ui.BuildContext) ui.Widget {
	return widgets.Column{Gap: 16, Children: []ui.Widget{
		widgets.Row{Gap: 12, Children: []ui.Widget{
			descSizeGroup,
			noteSizeLabel,
		}},
		descSizeBordered,
		descSizePlain,
	}}
}

func main() {
	launcher.Main(meta())
}

func meta() doc.Meta {
	return doc.Meta{
		ID: "descriptions", Title: "Descriptions 描述列表", Group: doc.GroupData,
		What: []string{
			"表格网格：行分组（span 累计换行、行尾截断、**行尾末项拉伸补满**、Filled 断行）",
			"双形态：Bordered（外框 colorSplit + 容器底 Surface + label 底 colorFillAlter + 三档内距 16/24·12/24·8/16）/ 无边框（等列 + 冒号 2/8 间距 + 行底距 16/12/8）",
			"布局：Vertical 竖排（label 行 + content 行、仍按 column 分列）/ Size 三档 / Item.Span(+SpanScreens) / Item.Filled / Colon 开关",
			"响应式：Columns 缺省按视口断点，ColumnScreens/SpanScreens 断点覆盖（antd Record<Breakpoint,int>）",
			"组件 Token：DescriptionsTokens 覆盖官方 prepareComponentToken 9 项可表达值；行高内容驱动、标题 16/600、Extra 右对齐",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "无边框：等列 + label 灰字冒号 + 行底距 16（官方 basic）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descBasic
			}},
			{Title: "带边框", Note: "label 底色格 + 网格線 + 外圆角；span 跨列 + 多行内容（官方 border）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descBorder
			}},
			{Title: "垂直", Note: "layout=vertical：label 行在上、content 行在下，仍按 column 分列（官方 vertical）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descVertical
			}},
			{Title: "垂直带边框", Note: "垂直 + bordered（官方 vertical-border）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descVerticalBorder
			}},
			{Title: "自定义尺寸", Note: "Radio 切换 size（bordered 内距 16/24·12/24·8/16；plain 行底距 16/12/8）", Build: sizeDemo},
			{Title: "整行", Note: "span='filled'（Filled=true）断行并补满整行（官方 block）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descBlock
			}},
			{Title: "复杂文本", Note: "多行内容 + Table Widget 作为 content（官方 text）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descText
			}},
			{Title: "间距", Note: "定宽 600 下长文本换行：横排与竖排行高随内容（官方 padding）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 24, Children: []ui.Widget{descPaddingH, descPaddingV}}
			}},
			{Title: "响应式", Note: "ColumnScreens / SpanScreens 断点对象（官方 responsive；视口 1080→lg：column=2、span 行尾截断）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return descResponsive
			}},
			{Title: "组件 Token", Note: "DescriptionsTokens 覆盖 labelBg/titleColor/titleMarginBottom/itemPadding*/colonMargin*/contentColor（官方 component-token）", Build: tokenDemo},
			{Title: "扩展（wg）", Note: "Colon=false + Item.Extra：编辑→输入→保存 真实闭环（官方无对应；wg 扩展）", Build: extDemo},
		},
		API: []doc.APIRow{
			{Name: "NewDescriptions", Type: "func(items []DescriptionItem) *Descriptions", Desc: "构造"},
			{Name: "Title / Extra", Type: "string / ui.Widget", Desc: "标题（16/24/600）/ 全局操作区（右对齐）"},
			{Name: "Items", Type: "[]DescriptionItem{Label,Content,Widget,Span,SpanScreens,Filled,Extra}", Desc: "描述项"},
			{Name: "Columns / ColumnScreens", Type: "int / map[string]int", Default: "响应式", Desc: "每行组数；<=0 按视口默认（md+→3、sm→2、xs→1），Screens 断点覆盖（xs..xxl）"},
			{Name: "Bordered", Type: "bool", Default: "false", Desc: "边框形态（外框+网格线+容器底+label 底色格）"},
			{Name: "Vertical", Type: "bool", Default: "false", Desc: "竖排（label 行 + content 行，按 column 分列）"},
			{Name: "Size", Type: "DescriptionsSize", Default: "Default", Desc: "bordered 内距 16/24·12/24·8/16；plain 行底距 16/12/8"},
			{Name: "Colon", Type: "*bool", Default: "true", Desc: "冒号开关（仅无边框显示；bordered 官方隐藏）"},
			{Name: "Item.Span / Filled", Type: "int / bool", Default: "1 / false", Desc: "跨列数（列尾截断+行尾拉伸）/ Filled=span='filled' 断行补满"},
			{Name: "Item.SpanScreens", Type: "map[string]int", Desc: "响应式 span（xs..xxl；Span>0 优先；官方 matchScreen 语义）"},
			{Name: "Item.Widget", Type: "ui.Widget", Desc: "content 任意控件（不参与列宽求解）"},
			{Name: "Tokens / Item.Extra / Width", Type: "*DescriptionsTokens / ui.Widget / float32", Default: "- / - / 560", Desc: "组件 token（labelBg/titleColor/titleMarginBottom/itemPadding*/colonMargin*/contentColor）/ wg 扩展项操作区 / 总宽"},
		},
	}
}
