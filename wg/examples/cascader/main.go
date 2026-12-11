package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 实例必须包级持有：Build 闭包内新建实例会在每次根重建时状态归零
// （教训⑨变体，TimePicker 轮实证）。
var (
	cdBase    = widgets.NewCascader()
	cdDefault = widgets.NewCascader()
	cdSearch  = widgets.NewCascader()
	cdMulti   = widgets.NewCascader()
	cdMSearch = widgets.NewCascader()
	cdFold    = widgets.NewCascader()
	cdLog     = ""
	cdMLog    = ""
)

func init() {
	// 官方 demo 数据（antd components/cascader/demo/basic.tsx；
	// Xia Sha 的 disabled 属性本组件暂不支持，省略该项）。
	opts := []*widgets.CascaderOption{
		{Value: "zhejiang", Label: "Zhejiang", Children: []*widgets.CascaderOption{
			{Value: "hangzhou", Label: "Hangzhou", Children: []*widgets.CascaderOption{
				{Value: "xihu", Label: "West Lake"},
			}},
		}},
		{Value: "jiangsu", Label: "Jiangsu", Children: []*widgets.CascaderOption{
			{Value: "nanjing", Label: "Nanjing", Children: []*widgets.CascaderOption{
				{Value: "zhonghuamen", Label: "Zhong Hua Men"},
			}},
		}},
	}
	cdBase.Options = opts
	cdBase.Placeholder = "Please select"
	cdDefault.Options = opts
	cdDefault.Placeholder = "Please select"
	cdDefault.Value = []string{"zhejiang", "hangzhou", "xihu"}
	cdSearch.Options = opts
	cdSearch.Placeholder = "Please select"
	cdSearch.ShowSearch = true
	cdSearch.OnSearch = func(s string) {
		cdLog = "search:" + s
	}

	// 官方多选 demo 数据（Light 20 项 / Bamboo 三层；disableCheckbox 暂不支持）。
	multiOpts := []*widgets.CascaderOption{
		{Value: "light", Label: "Light", Children: func() []*widgets.CascaderOption {
			out := make([]*widgets.CascaderOption, 0, 20)
			for i := 0; i < 20; i++ {
				out = append(out, &widgets.CascaderOption{
					Value: fmt.Sprintf("n%d", i),
					Label: fmt.Sprintf("Number %d", i),
				})
			}
			return out
		}()},
		{Value: "bamboo", Label: "Bamboo", Children: []*widgets.CascaderOption{
			{Value: "little", Label: "Little", Children: []*widgets.CascaderOption{
				{Value: "fish", Label: "Toy Fish"},
				{Value: "cards", Label: "Toy Cards"},
				{Value: "bird", Label: "Toy Bird"},
			}},
		}},
	}
	cdMulti.Options = multiOpts
	cdMulti.Placeholder = "Please select"
	cdMulti.Multiple = true
	cdMulti.OnValuesChange = func(paths [][]string) {
		cdMLog = fmt.Sprintf("values:%d", len(paths))
	}
	// 多选+搜索组合（antd rc-select multiple+showSearch：tag 流+行内输入）。
	cdMSearch.Options = multiOpts
	cdMSearch.Placeholder = "Please select"
	cdMSearch.Multiple = true
	cdMSearch.ShowSearch = true
	// 折叠演示（官方 maxTagCount="responsive"）：初值 3 条路径，单行放不下的
	// 折叠为 "+ N ..."。
	cdFold.Options = multiOpts
	cdFold.Placeholder = "Please select"
	cdFold.Multiple = true
	cdFold.MaxTagCountResponsive = true
}

func main() {
	launcher.Main(doc.Meta{
		ID: "cascader", Title: "Cascader 级联选择", Group: doc.GroupControl,
		What: []string{
			"触发框 184×32（Select 同源：内距 11、占位 .25、箭头 12 右 11；悬停边框主色 hover、展开主色边框+2px 主色环）",
			"面板内容自适应多列：列 min 111/高 180/内距 4、非末列 1px 分隔；条目 32 高 hover 浅底、活动路径 #E6F4FF+加粗（不是主色文字）",
			"单选打开时活动路径=当前值路径；点父级展开列、点叶子选中关面板；清除钮 hover 显示",
			"**多选**：行点父级只展开、叶子/复选框 toggle；父子勾选传导（半选态）、回填 SHOW_PARENT；tag × 删整枝",
			"**showSearch** 搜索：默认路径 label 子串过滤（limit 50），结果行完整路径、命中段红字高亮",
			"**多选+搜索**：tag 流+行内输入；搜索结果带复选框（框选只勾选、行选设活动路径）；勾选/值序按官方 conductCheck（先后顺序）",
			"**多选折叠**：MaxTagCountResponsive（官方 maxTagCount=responsive）按宽度单行折叠 + N ...；MaxTagCount 数值为固定上限",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "逐级点选：Zhejiang → Hangzhou → West Lake；触发框显示完整路径", Build: func(ctx *ui.BuildContext) ui.Widget {
				return cdBase
			}},
			{Title: "默认值", Note: "Value=zhejiang/hangzhou/xihu：打开面板自动展开到值路径", Build: func(ctx *ui.BuildContext) ui.Widget {
				return cdDefault
			}},
			{Title: "搜索", Note: "showSearch：输入按路径过滤（只列叶子），命中红字高亮", Build: func(ctx *ui.BuildContext) ui.Widget {
				return cdSearch
			}},
			{Title: "多选", Note: "Multiple：行点父级展开、叶子勾选；父子传导与半选；tag 显示末级 label（× 删整枝）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return cdMulti
			}},
			{Title: "多选搜索", Note: "Multiple+ShowSearch 组合：tag 流+行内输入；搜索结果带复选框，行点设活动路径、框点只勾选", Build: func(ctx *ui.BuildContext) ui.Widget {
				return cdMSearch
			}},
			{Title: "多选折叠", Note: "MaxTagCountResponsive（官方 maxTagCount=\"responsive\"）：勾选多个子项后按宽度单行折叠为 \"+ N ...\"；MaxTagCount 数值为固定上限", Build: func(ctx *ui.BuildContext) ui.Widget {
				return cdFold
			}},
		},
		API: []doc.APIRow{
			{Name: "NewCascader", Type: "func() *Cascader", Desc: "构造（默认占位\"请选择\"）"},
			{Name: "Options", Type: "[]*CascaderOption", Desc: "级联数据（Value/Label/Children）"},
			{Name: "Value", Type: "[]string", Desc: "选中路径（叶子链的 Value 链）"},
			{Name: "OnChange", Type: "func(path []string)", Desc: "选择完成回调（清除时回调空切片）"},
			{Name: "Multiple / Values", Type: "bool / [][]string", Desc: "多选开关 / 值集合（父路径代表全子孙；SHOW_PARENT 回填）"},
			{Name: "MaxTagCount / MaxTagCountResponsive", Type: "int / bool", Default: "0 / false", Desc: "tag 上限或按宽度折叠（antd maxTagCount 数值/responsive），超出折叠 \"+ N ...\""},
			{Name: "OnValuesChange", Type: "func(paths [][]string)", Desc: "多选值变化回调（勾选/取消/tag × 均触发）"},
			{Name: "Placeholder", Type: "string", Default: "请选择", Desc: "占位文本"},
			{Name: "Width", Type: "float32", Default: "184", Desc: "触发框宽度（antd controlWidth）"},
			{Name: "ShowSearch", Type: "bool", Default: "false", Desc: "搜索框（触发框变输入框，按路径过滤）"},
			{Name: "Filter / OnSearch", Type: "func(inputValue, path) bool / func(search)", Desc: "自定义过滤 / 搜索回调"},
			{Name: "Show / Close / IsOpen", Type: "func(...)", Desc: "程序化开关面板 / 状态查询"},
		},
	})
}
