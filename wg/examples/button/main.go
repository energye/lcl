package main

import (
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 有状态演示：实例放包级变量，跨 Build 保住交互状态。
// 样式展示按钮同样要包级持有——demo 闭包每次重建都会执行，闭包内
// widget.NewButton 会换新实例，hover/pressed 态随重建丢失（--audit 实测
// "按下无反馈、hover 闪烁"）。闭包内只做实例的 Build。
var (
	clicked  = widgets.NewButton("点我")
	loading  = widgets.NewButton("加载 2 秒")
	spinning bool

	typesRow    []*widgets.Button
	dangerRow   []*widgets.Button
	shapeRow    []*widgets.Button
	blockBtn    *widgets.Button
	disabledRow []*widgets.Button
	ghostRow    []*widgets.Button
	iconRow     []*widgets.Button

	// 官方 chinese-space / loading 对象 / danger+disabled 形态。
	cnTight      *widgets.Button
	cnSpaced     *widgets.Button
	cnText       *widgets.Button
	loadingCust  *widgets.Button
	loadingDelay *widgets.Button
	loadingCN    *widgets.Button
	dangerDisRow []*widgets.Button
)

// boolPtr 取地址（AutoInsertSpace 是 antd undefined 语义：nil=默认 true）。
func boolPtr(v bool) *bool { return &v }

// btn 构造一个展示按钮（样式通过 fn 就地设置）。
func btn(text string, fn func(*widgets.Button)) *widgets.Button {
	b := widgets.NewButton(text)
	if fn != nil {
		fn(b)
	}
	return b
}

func init() {
	clicked.OnClick = func() {
		clicked.Text = "已点击"
		clicked.MarkDirty()
	}
	loading.OnClick = func() {
		if spinning {
			return
		}
		spinning = true
		loading.Loading = true
		loading.MarkDirty()
		time.AfterFunc(2*time.Second, func() {
			spinning = false
			loading.Loading = false
			loading.MarkDirty()
		})
	}

	typesRow = []*widgets.Button{
		btn("Primary", func(b *widgets.Button) { b.Type = widgets.TypePrimary }),
		btn("Default", nil),
		btn("Dashed", func(b *widgets.Button) { b.Type = widgets.TypeDashed }),
		btn("Text", func(b *widgets.Button) { b.Type = widgets.TypeText }),
		btn("Link", func(b *widgets.Button) { b.Type = widgets.TypeLink }),
	}
	dangerRow = []*widgets.Button{
		btn("Danger Primary", func(b *widgets.Button) { b.Type, b.Danger = widgets.TypePrimary, true }),
		btn("Danger Default", func(b *widgets.Button) { b.Danger = true }),
		btn("Danger Text", func(b *widgets.Button) { b.Type, b.Danger = widgets.TypeText, true }),
	}
	shapeRow = []*widgets.Button{
		btn("Search", func(b *widgets.Button) {
			b.Type = widgets.TypePrimary
			b.Icon = widgets.NewIcon("search")
		}),
		btn("", func(b *widgets.Button) {
			b.Type = widgets.TypePrimary
			b.Shape = widgets.ShapeCircle
			b.Icon = widgets.NewIcon("plus")
		}),
		btn("胶囊", func(b *widgets.Button) { b.Shape = widgets.ShapeRound }),
		btn("Small", func(b *widgets.Button) { b.Size = ui.SizeSmall }),
		btn("Large", func(b *widgets.Button) { b.Size = ui.SizeLarge }),
	}
	blockBtn = btn("Block 占满", func(b *widgets.Button) { b.Block = true })
	disabledRow = []*widgets.Button{
		btn("禁用主按钮", func(b *widgets.Button) { b.Type, b.Disabled = widgets.TypePrimary, true }),
		btn("禁用默认", func(b *widgets.Button) { b.Disabled = true }),
	}
	ghostRow = []*widgets.Button{
		btn("Ghost Primary", func(b *widgets.Button) { b.Type, b.Ghost = widgets.TypePrimary, true }),
		btn("Ghost Default", func(b *widgets.Button) { b.Ghost = true }),
		btn("Ghost Danger", func(b *widgets.Button) { b.Danger, b.Ghost = true, true }),
		btn("Ghost Disabled", func(b *widgets.Button) { b.Disabled, b.Ghost = true, true }),
	}
	iconRow = []*widgets.Button{
		btn("搜索", func(b *widgets.Button) { b.Icon = widgets.NewIcon("search") }),
		btn("下载", func(b *widgets.Button) {
			b.Icon, b.IconPosition = widgets.NewIcon("download"), widgets.IconEnd
		}),
		btn("", func(b *widgets.Button) { b.Icon = widgets.NewIcon("plus") }),
		// 官方 icon-position demo：circle 文本钮（padding 0、minWidth=控件高）。
		btn("A", func(b *widgets.Button) { b.Shape = widgets.ShapeCircle }),
	}

	// 官方 chinese-space：autoInsertSpace 关/开；text 变体不插空格。
	cnTight = btn("确定", func(b *widgets.Button) {
		b.Type, b.AutoInsertSpace = widgets.TypePrimary, boolPtr(false)
	})
	cnSpaced = btn("确定", func(b *widgets.Button) { b.Type = widgets.TypePrimary })
	cnText = btn("确定", func(b *widgets.Button) { b.Type = widgets.TypeText })

	// 官方 loading 对象形态：loading={{icon}} / loading={{delay}}。
	loadingCust = btn("同步", func(b *widgets.Button) {
		b.Type, b.Loading = widgets.TypePrimary, true
		b.LoadingIcon = &widgets.Icon{Name: "redo", Spin: true}
	})
	loadingDelay = btn("延迟加载", func(b *widgets.Button) {
		b.Type, b.Loading, b.LoadingDelay = widgets.TypePrimary, true, time.Second
	})
	loadingCN = btn("确定", func(b *widgets.Button) {
		b.Type, b.Loading = widgets.TypePrimary, true
	})

	// danger+disabled：禁用优先（官方 :disabled 覆盖 color=danger）。
	dangerDisRow = []*widgets.Button{
		btn("危险禁用主", func(b *widgets.Button) {
			b.Type, b.Danger, b.Disabled = widgets.TypePrimary, true, true
		}),
		btn("危险禁用虚线", func(b *widgets.Button) {
			b.Type, b.Danger, b.Disabled = widgets.TypeDashed, true, true
		}),
		btn("危险禁用文字", func(b *widgets.Button) {
			b.Type, b.Danger, b.Disabled = widgets.TypeText, true, true
		}),
	}
}

func main() {
	launcher.Main(doc.Meta{
		ID: "button", Title: "Button 按钮", Group: doc.GroupControl,
		What: []string{
			"触发一个即时操作的按钮；点击走 GestureDetector → Tap → OnClick",
			"type 对齐 antd 5.29.3：primary / default / dashed / text / link 五种；default/primary/danger 带官方 2px 实心底边投影",
			"danger 危险语义全套交互态（描边 hover 边框 colorErrorBorderHover、text hover/active 底色、禁用优先）、loading 旋转指示（可 delay/自定义图标）、block 占满、shape 圆形/胶囊",
			"两字中文 autoInsertSpace 自动插入空格（官方实测）、icon 颜色随状态、paddingInline 15（small 7）、控件高 24/32/40、large 圆角 8",
			"点击反馈：antd Wave 6px 光晕（text/link 除外；主题 NoWave 可关，等价 ConfigProvider wave.disabled）",
			"未实现（如实标注）：href 跳转、color×variant、Button.Group、hover 过渡、焦点环",
		},
		Demos: []doc.Demo{
			{Title: "五种 type", Note: "primary / default / dashed / text / link", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				for _, b := range typesRow {
					row.Add(ctx.Build(b))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "danger 危险按钮", Note: "实心/描边/文字三种 danger 配色", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				for _, b := range dangerRow {
					row.Add(ctx.Build(b))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "点击与加载", Note: "点「点我」回显；点「加载 2 秒」看 loading 旋转与点击抑制", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				row.Add(ctx.Build(clicked))
				row.Add(ctx.Build(loading))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "图标 / 形状 / 尺寸 / block", Note: "icon 前置；circle 圆形；round 胶囊；small/large 垂直居中；block 占满父宽", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				row := scene.Flex(scene.Horizontal, 10).SetCrossAlign(scene.CrossCenter)
				for _, b := range shapeRow {
					row.Add(ctx.Build(b))
				}
				col.Add(row)
				col.Add(ctx.Build(blockBtn))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "禁用", Note: "antd 禁用专色（不降透明度）：bg #FAFAFA、文字 #BFBFBF", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				for _, b := range disabledRow {
					row.Add(ctx.Build(b))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "ghost 透明按钮", Note: "深底上背景透明，文字/边框按类型取色；text/link 不支持 ghost", Build: func(ctx *ui.BuildContext) ui.Widget {
				dark := scene.Box(scene.BoxSpec{
					Fill:   scene.Solid(geom.RGBA(0, 21, 41)),
					Radius: ctx.ThemeOr().Radius.Base,
				})
				dark.SetPadding(geom.InLTRB(16, 16, 16, 16))
				row := scene.Flex(scene.Horizontal, 10)
				for _, b := range ghostRow {
					row.Add(ctx.Build(b))
				}
				dark.Add(row)
				return doc.Node(func(*ui.BuildContext) *scene.Node { return dark })
			}},
			{Title: "图标位置与纯图标", Note: "iconPosition=end 图标在右；无文字纯图标按钮宽=控件高", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				for _, b := range iconRow {
					row.Add(ctx.Build(b))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "两字中文自动空格", Note: "autoInsertSpace 默认在两字间插入一个空格（官方实测 string 子节点无 letter-spacing）；可关闭；text 变体不插", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				row.Add(ctx.Build(cnTight))
				row.Add(ctx.Build(cnSpaced))
				row.Add(ctx.Build(cnText))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "加载延迟与自定义图标", Note: "loading 对象形态：自定义图标 loading.icon / 延迟 1s loading.delay；加载中两字中文仍插空格", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				row.Add(ctx.Build(loadingCust))
				row.Add(ctx.Build(loadingDelay))
				row.Add(ctx.Build(loadingCN))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "危险禁用", Note: "danger+disabled：禁用优先，全形态走禁用专色（官方 :disabled 覆盖 color=danger）", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 10)
				for _, b := range dangerDisRow {
					row.Add(ctx.Build(b))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
		},
		API: []doc.APIRow{
			{Name: "Type", Type: "widgets.ButtonType", Default: "TypeDefault", Desc: "primary/default/dashed/text/link（antd Button.type）"},
			{Name: "Text", Type: "string", Desc: "按钮文字，改后需 MarkDirty"},
			{Name: "Size", Type: "ui.Size", Default: "SizeMedium(32px)", Desc: "Small 24 / Medium 32 / Large 40 控件高度"},
			{Name: "Shape", Type: "widgets.ButtonShape", Default: "ShapeDefault", Desc: "default/circle/round"},
			{Name: "Danger", Type: "bool", Default: "false", Desc: "危险语义：实心=Error 实底，描边/文字=Error 前景（禁用优先于 danger）"},
			{Name: "Loading", Type: "bool", Default: "false", Desc: "加载中：旋转指示（opacity 0.65）、忽略点击"},
			{Name: "LoadingDelay", Type: "time.Duration", Default: "0", Desc: "延迟显示旋转指示（antd loading.delay）；延迟窗内点击仍有效"},
			{Name: "LoadingIcon", Type: "*widgets.Icon", Desc: "自定义 loading 图标（antd loading.icon），颜色随前景"},
			{Name: "AutoInsertSpace", Type: "*bool", Default: "nil(=true)", Desc: "两字中文自动插入空格（antd autoInsertSpace）；text/link/带图标不插"},
			{Name: "Block", Type: "bool", Default: "false", Desc: "宽度占满父级交叉轴"},
			{Name: "Icon", Type: "*widgets.Icon", Desc: "前置图标（Loading 时被旋转指示替代）"},
			{Name: "Disabled", Type: "bool", Default: "false", Desc: "禁用态（antd disabled 专色）"},
			{Name: "OnClick", Type: "func()", Desc: "点击回调；Enter/Space 同触发"},
			{Name: "MarkDirty", Type: "func()", Desc: "状态改变后请求重建"},
		},
	})
}
