package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var (
	status = widgets.NewButton("未点击")
	crumb  = &widgets.Breadcrumb{Items: []string{"首页", "应用中心", "应用列表", "当前应用"}}

	sepStatus = widgets.NewButton("未点击")
	sepCrumb  = &widgets.Breadcrumb{
		Items:     []string{"工作台", "项目空间", "构建中心", "部署详情"},
		Separator: ">", // antd separator demo
	}

	// crumbMenu 独立实例（demo 卡级联索引互不干扰；各卡锚文本互不共享，
	// 避免 text 锚撞车——TreeSelect dpDis 卡同纪律）。末项也挂菜单——
	// antd 允许（当前页同样可做下拉触发，只是没有尾随分隔符）。
	menuStatus = widgets.NewButton("菜单未点击")
	crumbMenu  = &widgets.Breadcrumb{
		Items: []string{"控制台", "权限配置", "路由管理"},
		Menus: [][]string{
			{"General", "Layout", "Navigation"},
			nil,
			{"Layer", "Frame", "Animation"},
		},
	}

	// wrapCrumb 放在 240 宽容器内演示 flex-wrap（antd ol 默认换行）。
	wrapCrumb = &widgets.Breadcrumb{
		Items: []string{"首页", "资源管理", "渲染引擎", "文本引擎", "布局系统", "动画系统"},
	}

	// iconCrumb 是官方 withIcon demo 直译：纯图标链接 / 图标+文本链接 /
	// 纯文本当前页；图标 14px 继承字色。
	iconStatus = widgets.NewButton("未点击")
	iconCrumb  = &widgets.Breadcrumb{
		Items: []string{"", "Application List", "Application"},
		Icons: []string{"home", "user"},
	}
)

func init() {
	crumb.OnClick = func(i int) {
		status.Text = "点击了：" + crumb.Items[i]
		status.MarkDirty()
	}
	sepCrumb.OnClick = func(i int) {
		sepStatus.Text = "点击了：" + sepCrumb.Items[i]
		sepStatus.MarkDirty()
	}
	iconCrumb.OnClick = func(i int) {
		name := iconCrumb.Items[i]
		if name == "" && i < len(iconCrumb.Icons) {
			name = iconCrumb.Icons[i]
		}
		iconStatus.Text = "点击了：" + name
		iconStatus.MarkDirty()
	}
	crumbMenu.OnMenuClick = func(itemIndex int, label string) {
		menuStatus.Text = "菜单：" + crumbMenu.Items[itemIndex] + " / " + label
		menuStatus.MarkDirty()
	}
	crumbMenu.OnClick = func(i int) {
		if i < len(crumbMenu.Menus) && len(crumbMenu.Menus[i]) > 0 {
			return
		}
		menuStatus.Text = "点击了：" + crumbMenu.Items[i]
		menuStatus.MarkDirty()
	}
}

func main() {
	launcher.Main(doc.Meta{
		ID: "breadcrumb", Title: "Breadcrumb 面包屑", Group: doc.GroupDisplay,
		What: []string{
			"层级路径导航：最后一项为当前页（深色不可点），其余项可点击回调",
			"默认分隔符 /，Separator 可自定义（antd separator）",
			"下拉菜单（items.menu）：带菜单的项渲染 down 图标，悬停 150ms 或点击弹出 BandPopup 浮层（离开 100ms 关闭、Esc/外点关闭），子项 down 即执行回调",
			"前置图标（items.icon）：Icons 并行数组，14px 继承字色、与文本间距 4（官方 withIcon demo）",
			"窄容器自动换行（antd ol flex-wrap）",
		},
		Demos: []doc.Demo{
			{Title: "基本路径", Note: "点击非末项回显（默认分隔符 /）", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(crumb.Build(ctx))
				col.Add(status.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "自定义分隔符", Note: `separator=">"（官方 separator demo）`, Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(sepCrumb.Build(ctx))
				col.Add(sepStatus.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "下拉菜单", Note: "悬停或点击带菜单项（控制台/路由管理）弹出下拉，子项点击回显", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(crumbMenu.Build(ctx))
				col.Add(menuStatus.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "带图标", Note: "图标在文字前（官方 withIcon demo），纯图标链接可点击", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(iconCrumb.Build(ctx))
				col.Add(iconStatus.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "换行", Note: "240 宽容器内自动换行（flex-wrap）", Build: func(ctx *ui.BuildContext) ui.Widget {
				box := scene.Box(scene.BoxSpec{})
				box.SetWidth(240)
				box.Add(wrapCrumb.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return box })
			}},
		},
		API: []doc.APIRow{
			{Name: "Items", Type: "[]string", Desc: "路径项，最后一项为当前页"},
			{Name: "OnClick", Type: "func(int)", Desc: "点击回调（参数为项下标）"},
			{Name: "Menus", Type: "[][]string", Desc: "按项下标挂下拉菜单（antd items.menu）；空=无菜单"},
			{Name: "OnMenuClick", Type: "func(itemIndex int, label string)", Desc: "下拉子项点击回调"},
			{Name: "Icons", Type: "[]string", Desc: "按项下标挂前置图标（antd items.icon）；空=无图标"},
			{Name: "Separator", Type: "string", Desc: `分隔符（antd separator；空="/"）`},
		},
	})
}
