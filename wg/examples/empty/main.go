package main

import (
	"image"
	"image/color"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// customEmptyImg 是自定义图片位图（官方 image 自定义地址；wg 无网络/文件 IO，
// 由宿主注入解码位图——与 widgets.Image.Src 同约定）。
var customEmptyImg = func() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			dx, dy := x-60, y-30
			c := color.NRGBA{R: 22, G: 119, B: 255, A: 255}
			if dx*dx+dy*dy <= 18*18 {
				c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}()

// createBtn 包级持有：Button 有 hover/按压状态，闭包内新建会随重建丢失。
var createBtn = widgets.NewButton("立即创建")

func main() {
	launcher.Main(doc.Meta{
		ID: "empty", Title: "Empty 空状态", Group: doc.GroupDisplay,
		What: []string{
			"数据为空时的占位（antd Empty 5.29.3 语义）：官方 184×152 默认插图 / 64×41 simple 插图（矢量路径，暗色 0.65 透明度）",
			"描述默认「暂无数据」（colorTextDescription 14/22 居中换行）；Description 指向空串等价 description={false} 隐藏",
			"根布局：块级铺满父级（左右 margin-inline 8）；simple 额外 margin-block 32；图区高 100/40（ImageHeight 覆盖）；描述距图 8、footer 距描述 16",
			"children 底部内容（如 Button）水平居中；自定义图片由宿主注入 image.Image（wg 无网络/文件 IO），ImageHeight 对应 styles.image.height",
			"未支持（N/A）：富 ReactNode image/description/children、className/rootClassName/prefixCls/style/classNames/styles 其余 CSS 样式、ConfigProvider renderEmpty、ant-empty-small 调用侧类",
		},
		Demos: []doc.Demo{
			{Title: "基本用法", Note: "默认插图 + 默认描述「暂无数据」；根左右外边距 8，高 130", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(c.Build(&widgets.Empty{}))
					col.SetHit(scene.HitSpec{Label: "empty-demo"})
					return emptySurface(c, col)
				})
			}},
			{Title: "选择图片", Note: "PRESENTED_IMAGE_SIMPLE（64×41 → 墨迹 62.4×40）+ margin-block 32；根高 70", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(c.Build(&widgets.Empty{Image: widgets.EmptyImageSimple}))
					col.SetHit(scene.HitSpec{Label: "empty-demo"})
					return emptySurface(c, col)
				})
			}},
			{Title: "自定义", Note: "Src 自定义位图 + ImageHeight 60（styles.image.height）+ 自定义文案 + children 按钮（顶距 16）", Build: func(ctx *ui.BuildContext) ui.Widget {
				desc := "自定义描述内容"
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(c.Build(&widgets.Empty{
						Src:         customEmptyImg,
						ImageHeight: 60,
						Description: &desc,
						Child:       createBtn,
					}))
					col.SetHit(scene.HitSpec{Label: "empty-demo"})
					return emptySurface(c, col)
				})
			}},
			{Title: "无描述", Note: "description={false}：隐藏描述，只保留默认插图（根高 100）", Build: func(ctx *ui.BuildContext) ui.Widget {
				none := ""
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 0)
					col.SetWidth(560)
					col.Add(c.Build(&widgets.Empty{Description: &none}))
					col.SetHit(scene.HitSpec{Label: "empty-demo"})
					return emptySurface(c, col)
				})
			}},
		},
		API: []doc.APIRow{
			{Name: "Image", Type: "EmptyImage", Default: "EmptyImageDefault", Desc: "内置插图：EmptyImageDefault（184×152）/ EmptyImageSimple（64×41）；对应 PRESENTED_IMAGE_DEFAULT/SIMPLE"},
			{Name: "Src", Type: "image.Image", Default: "nil", Desc: "自定义图片位图（antd image 自定义地址；wg 无网络/文件 IO，宿主注入，与 Image.Src 同约定）"},
			{Name: "ImageHeight", Type: "float32", Default: "0", Desc: "图区高度覆盖（antd imageStyle / styles.image 的 height）；0=默认 100/40"},
			{Name: "Description", Type: "*string", Default: "nil", Desc: "描述：nil=默认「暂无数据」；指向空串不渲染（description={false}/null/\"\"）；非空为自定义文案"},
			{Name: "Child", Type: "ui.Widget", Default: "nil", Desc: "底部附加内容（antd children）；顶距 16、水平居中"},
			{Name: "Width", Type: "float32", Default: "0", Desc: "根内容宽（wg 布局扩展）：0 有界父级铺满/无界收缩；>0 固定宽（不含左右 8 外边距）"},
			{Name: "PRESENTED_IMAGE_*", Type: "常量", Default: "—", Desc: "antd Empty.PRESENTED_IMAGE_DEFAULT/SIMPLE → EmptyImageDefault / EmptyImageSimple"},
			{Name: "image / description / children (ReactNode)", Type: "N/A", Default: "—", Desc: "富 Node：wg 以 EmptyImage/Src、*string、ui.Widget 表达"},
			{Name: "className / rootClassName / prefixCls / style / classNames / styles", Type: "N/A", Default: "—", Desc: "wg 无 CSS 类/DOM 样式体系（styles.image.height 由 ImageHeight 覆盖）"},
			{Name: "ConfigProvider renderEmpty", Type: "N/A", Default: "—", Desc: "wg ConfigProvider 仅主题（已知差异）"},
		},
	})
}

func emptySurface(ctx *ui.BuildContext, content *scene.Node) *scene.Node {
	th := ctx.ThemeOr()
	// 舞台表面铺满演示内容宽（antd 文档页白底全宽语境），内部 560 定宽
	// 示例列水平居中——组件在窗口里居中，几何断言仍按固定 560/544 成立。
	row := scene.Flex(scene.Horizontal, 0)
	row.SetFillWidth(true)
	row.SetMainAlign(scene.MainCenter)
	row.Add(content)
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	box.SetWidth(doc.StageWidth(ctx))
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(row)
	return box
}
