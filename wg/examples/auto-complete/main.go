package main

import (
	"strings"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 展示实例包级持有：demo 闭包内新建会让输入/焦点/弹层状态随重建丢失。
var (
	// 基本使用（官方 basic）：options 由 onSearch 驱动——缺省不过滤，
	// 每键生成「文本 / 文本×2 / 文本×3」三条建议。
	acBasic = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete(nil)
		ac.Width = 240
		ac.Placeholder = "input here"
		ac.OnSearch = func(text string) {
			if text == "" {
				ac.Options = nil
				return
			}
			ac.Options = []widgets.AutoCompleteOption{
				{Label: text, Value: text},
				{Label: text + text, Value: text + text},
				{Label: strings.Repeat(text, 3), Value: strings.Repeat(text, 3)},
			}
		}
		return ac
	}()

	// 不区分大小写（官方 non-case-sensitive）：静态选项 + 默认过滤
	// filterOption=true（AutoCompleteFilterContains，按 Value contains）。
	acFilter = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
		ac.Width = 240
		ac.Placeholder = "try to type `b`"
		ac.FilterOption = widgets.AutoCompleteFilterContains
		return ac
	}()

	// 键盘操作：↑↓ 高亮 + Enter 选中；↑ 从无高亮起始 = 倒数第二项
	// （官方 quirk）；Backfill 打开时输入框随高亮临时回填。
	acKeys = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete([]string{"软件光栅化", "GDI 混合", "无句柄画布", "DisplayList"})
		ac.Width = 240
		ac.Placeholder = "点击后按 ↑/↓/Enter"
		return ac
	}()

	// 可清除（官方 allowclear 形态）：有值 + AllowClear。
	acClear = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete([]string{"软件光栅化", "GDI 混合"})
		ac.Width = 240
		ac.Value = "软件光栅化"
		ac.AllowClear = true
		return ac
	}()

	// 自定义选项（官方 options）：onSearch 按输入生成邮箱候选（label=value）。
	acOptions = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete(nil)
		ac.Width = 240
		ac.Placeholder = "input here"
		ac.OnSearch = func(text string) {
			if text == "" || strings.Contains(text, "@") {
				ac.Options = nil
				return
			}
			opts := make([]widgets.AutoCompleteOption, 0, 3)
			for _, d := range []string{"gmail.com", "163.com", "qq.com"} {
				v := text + "@" + d
				opts = append(opts, widgets.AutoCompleteOption{Label: v, Value: v})
			}
			ac.Options = opts
		}
		return ac
	}()

	// 查询模式 - 确定类目（官方 certain-category 形态）：分组选项 +
	// 弹层比输入框宽（popupMatchSelectWidth=500）+ 输入框后图标搜索按钮
	// （Input.Search 默认图标按钮的组合等价；富 label 的图标/链接不支持）。
	acCategory = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete(nil)
		ac.Width = 210
		ac.PopupWidth = 500
		ac.Placeholder = "input here"
		ac.Options = []widgets.AutoCompleteOption{
			{Label: "AntDesign", Value: "AntDesign", Group: "Libraries"},
			{Label: "AntDesign UI", Value: "AntDesign UI", Group: "Libraries"},
			{Label: "AntDesign UI FAQ", Value: "AntDesign UI FAQ", Group: "Solutions"},
			{Label: "AntDesign FAQ", Value: "AntDesign FAQ", Group: "Solutions"},
			{Label: "AntDesign design language", Value: "AntDesign design language", Group: "Articles"},
		}
		return ac
	}()
	acCategoryBtn = &widgets.Button{Size: ui.SizeMedium, Icon: &widgets.Icon{Name: "search"}}

	acDis = func() *widgets.AutoComplete {
		ac := widgets.NewAutoComplete([]string{"软件光栅化", "GDI 混合"})
		ac.Width = 240
		ac.Disabled = true
		return ac
	}()
)

func init() {
	// 搜索按钮（antd enterButton 语义）：按当前文本启用 contains 过滤、
	// 让已开浮层按新结果重排，并把焦点归还输入框（官方 Input.Search
	// 点按钮后焦点回到输入框）。
	acCategoryBtn.OnClick = func() {
		acCategory.FilterOption = widgets.AutoCompleteFilterContains
		acCategory.MarkDirty()
		acCategory.Focus()
	}
}

func main() {
	launcher.Main(doc.Meta{
		ID: "auto-complete", Title: "AutoComplete 自动完成", Group: doc.GroupControl,
		What: []string{
			"按 antd combobox 语义对齐：可自由输入的文本框 + 建议浮层",
			"缺省不过滤（由 OnSearch 驱动选项）；FilterOption 可设默认 contains 或自定义",
			"点击开层、↑↓ 高亮（↑ 首跳倒数第二为官方行为）、Enter/Tab 选中、Esc/外点关闭",
			"过滤结果为空且未设 NotFoundContent 时不显示浮层（官方 FAQ）",
			"未实现：children 自定义输入组件、popupRender、受控 open、富 label 渲染（图标/链接）",
		},
		Demos: []doc.Demo{
			{Title: "基本使用", Note: "options 由 onSearch 生成（官方 basic）：键入「光」出现 光/光光/光光光 三条，点第二条回填「光光」", Build: func(ctx *ui.BuildContext) ui.Widget {
				return acBasic
			}},
			{Title: "不区分大小写", Note: "FilterOption=AutoCompleteFilterContains（官方 non-case-sensitive）：键入 b 仅剩 Burns Bay Road，选中回填 Value", Build: func(ctx *ui.BuildContext) ui.Widget {
				return acFilter
			}},
			{Title: "键盘操作", Note: "点击开层后 ↓↓Enter 选中第二条；↑ 从无高亮起始高亮倒数第二项（rc-select 官方行为）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return acKeys
			}},
			{Title: "可清除", Note: "AllowClear：清除图标清空文本（onClear → onChange(\"\") → onSearch(\"\")），不开层", Build: func(ctx *ui.BuildContext) ui.Widget {
				return acClear
			}},
			{Title: "自定义选项", Note: "onSearch 按输入生成邮箱候选（官方 options）：键入 a 出 a@gmail.com / a@163.com / a@qq.com，点第二条回填", Build: func(ctx *ui.BuildContext) ui.Widget {
				return acOptions
			}},
			{Title: "查询模式 - 确定类目", Note: "分组选项（antd options 嵌套组）+ 弹层宽 500（popupMatchSelectWidth 数值）+ 输入框后搜索按钮（标准 Button 同高 32、图标 search；点击按 contains 过滤并回焦输入框，官方 Input.Search 行为；官方该 demo 用 large，页内统一标准尺寸）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return &widgets.Row{Gap: 0, Children: []ui.Widget{acCategory, acCategoryBtn}}
			}},
			{Title: "禁用态", Note: "Disabled 后不弹建议、不可聚焦", Build: func(ctx *ui.BuildContext) ui.Widget {
				return acDis
			}},
		},
		API: []doc.APIRow{
			{Name: "NewAutoComplete", Type: "func(suggestions []string) *AutoComplete", Desc: "构造（快捷生成 label=value 选项）"},
			{Name: "Options", Type: "[]AutoCompleteOption", Desc: "选项（Label 显示/Value 提交/Group 分组/Disabled 禁用）"},
			{Name: "FilterOption", Type: "func(input string, opt AutoCompleteOption) bool", Desc: "过滤器；nil=不过滤（antd combobox 缺省）"},
			{Name: "AutoCompleteFilterContains", Type: "func(input string, opt AutoCompleteOption) bool", Desc: "antd filterOption=true 默认过滤（Value 大小写不敏感 contains）"},
			{Name: "Value", Type: "string", Desc: "当前文本/提交值"},
			{Name: "Width", Type: "float32", Default: "240", Desc: "输入框宽（浮层同宽）"},
			{Name: "Placeholder", Type: "string", Desc: "占位文字"},
			{Name: "Disabled", Type: "bool", Default: "false", Desc: "禁用态"},
			{Name: "PopupWidth", Type: "float32", Default: "0", Desc: "浮层宽（antd popupMatchSelectWidth 数值；0=跟随输入框）"},
			{Name: "NotFoundContent", Type: "string", Desc: "空结果文案；空=不显示浮层（官方 FAQ）"},
			{Name: "AllowClear", Type: "bool", Default: "false", Desc: "显示清除图标"},
			{Name: "Size", Type: "ui.Size", Desc: "控件尺寸（透传 Input）"},
			{Name: "Variant", Type: "InputVariant", Desc: "形态（透传 Input）"},
			{Name: "Status", Type: "InputStatus", Desc: "校验状态（透传 Input）"},
			{Name: "DefaultActiveFirstOption", Type: "bool", Default: "false", Desc: "开层默认高亮第一项（combobox 缺省 false）"},
			{Name: "Backfill", Type: "bool", Default: "false", Desc: "键盘移动时临时回填高亮项"},
			{Name: "OnChanged", Type: "func(string)", Desc: "键入/选中/清除（值变才回调）"},
			{Name: "OnSearch", Type: "func(string)", Desc: "键入/清除（选中不触发）"},
			{Name: "OnSelect", Type: "func(string, AutoCompleteOption)", Desc: "选中（总是触发）"},
			{Name: "OnClear", Type: "func()", Desc: "清除回调"},
			{Name: "OnOpenChange", Type: "func(bool)", Desc: "浮层开合翻转回调"},
			{Name: "IsOpen", Type: "func() bool", Desc: "浮层逻辑开状态"},
			{Name: "Focus", Type: "func()", Desc: "聚焦输入框（antd 方法 focus()；blur() 未实现）"},
		},
	})
}
