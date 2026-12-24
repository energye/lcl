package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 实例必须包级持有（教训⑨）。
var ly = &widgets.Layout{
	Header:  &widgets.Label{Text: "顶栏 · 应用标题"},
	Sider:   &widgets.Label{Text: "导航\n菜单"},
	Content: &widgets.Label{Text: "主内容区——Layout 为语义化布局包装（Sider/Header/Content/Footer 分区锚）"},
	Footer:  &widgets.Label{Text: "底栏 · 版权信息"},
	Width:   640, Height: 320,
}

// 深 fill 链压测卡：4 实例 × 12 层 fillWidth 嵌套（历史指数重排形态），
// 点选按钮触发整页重建——§6A「布局计数/点选帧」探针的示例真窗体。
var (
	stressClicks int
	stressBtn    = &widgets.Button{Text: "点选整页重建", Size: ui.SizeSmall}
)

// stressFillChain 构造深 fillWidth 链：横向行 / 纵向列 / 带内距盒 / 值行
// 四类容器循环交替，每层 SetFillWidth；叶子为 Label 文本。
func stressFillChain(ctx *ui.BuildContext) *scene.Node {
	cur := ctx.Build((&widgets.Label{Text: "31"}))
	const depth = 12
	for i := 0; i < depth; i++ {
		var n *scene.Node
		switch i % 4 {
		case 0:
			n = scene.Flex(scene.Horizontal, 0).SetHeight(116)
		case 1:
			n = scene.Flex(scene.Vertical, 0).SetPadding(geom.InLTRB(8, 0, 8, 0))
		case 2:
			n = scene.Flex(scene.Vertical, 0)
		default:
			n = scene.Flex(scene.Horizontal, 0).SetHeight(24)
		}
		n.Add(cur)
		cur = n.SetFillWidth(true)
	}
	return cur
}

type stressDemo struct{ ui.Base }

func (s *stressDemo) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	stressBtn.OnClick = func() {
		stressClicks++
		stressBtn.Text = fmt.Sprintf("点选整页重建 #%d", stressClicks)
		stressBtn.MarkDirty()
	}
	col := scene.Flex(scene.Vertical, 12)
	col.SetHit(scene.HitSpec{Label: "layout-stress"})
	row := scene.Flex(scene.Horizontal, 12)
	for i := 0; i < 4; i++ {
		stage := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.SurfaceSunken),
			Border: scene.Stroke(th.Color.Border, 1),
			Radius: th.Radius.Base,
		})
		stage.SetWidth(210)
		stage.SetPadding(geom.InLTRB(8, 8, 8, 8))
		stage.SetHit(scene.HitSpec{Label: "layout-stress-stage"})
		stage.Add(stressFillChain(ctx))
		row.Add(stage)
	}
	col.Add(row)
	btnWrap := scene.Flex(scene.Horizontal, 0)
	btnWrap.Add(ctx.Build(stressBtn))
	btnWrap.SetHit(scene.HitSpec{Label: "layout-stress-btn"})
	col.Add(btnWrap)
	return col
}

func main() {
	launcher.Main(doc.Meta{
		ID: "layout", Title: "Layout 布局容器", Group: doc.GroupControl,
		What: []string{
			"语义化布局包装：**Flex Vertical [Header, Flex Horizontal [Sider, Content], Footer]**——各子区语义锚（layout-sider/header/content/footer）",
			"antd 默认尺寸：Header 64 / Sider 200 / Footer 48；Sider 灰底近似（dark token 未做，如实标注）",
			"未实现：Sider 折叠动画/collapsedWidth/breakpoint/trigger/theme=dark",
		},
		Demos: []doc.Demo{
			{Title: "经典布局", Note: "Header 64 + Sider 200 + Content + Footer 48（总 640×320）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return ly
			}},
			{Title: "深 fill 链压测", Note: "4 实例 × 12 层 fillWidth 嵌套（历史指数重排形态）；按钮点选触发整页重建（§6A 布局计数/点选帧口径）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return &stressDemo{}
			}},
		},
		API: []doc.APIRow{
			{Name: "NewLayout", Type: "func(content ui.Widget) *Layout", Desc: "构造（主内容）"},
			{Name: "Header / Sider / Content / Footer", Type: "ui.Widget", Desc: "四区内容（语义锚 layout-header 等）"},
			{Name: "SiderWidth", Type: "float32", Default: "200", Desc: "侧边栏宽"},
			{Name: "HeaderHeight / FooterHeight", Type: "float32", Default: "64 / 48", Desc: "顶/底栏高"},
			{Name: "Width / Height", Type: "float32", Desc: "总尺寸（Height<=0 自适应）"},
		},
	})
}
