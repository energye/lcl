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

// demoImage 程序生成 64×64 渐变位图（图片头像 Src 演示——引擎无文件
// IO，Src 由宿主注入；程序生成等价于宿主解码结果）。
func demoImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8(80 + x*2),
				G: uint8(100 + y),
				B: uint8(200 - x),
				A: 255,
			})
		}
	}
	return img
}

// dyn 是「自动调整字符大小」demo 的包级状态（官方 dynamic demo：文本/
// 颜色/gap 三组循环，按钮驱动）。
var dyn = struct {
	users  []string
	colors []geom.Color
	gaps   []float32
	user   int
	gap    int
}{
	users:  []string{"U", "Lucy", "Tom", "Edward"},
	colors: []geom.Color{geom.RGBA(245, 106, 0), geom.RGBA(114, 101, 230), geom.RGBA(255, 191, 0), geom.RGBA(0, 162, 174)},
	gaps:   []float32{4, 3, 2, 1},
}

func main() {
	launcher.Main(meta())
}

// meta 组装文档页描述（main 与调试测试共用）。
func meta() doc.Meta {
	return doc.Meta{
		ID: "avatar", Title: "Avatar 头像", Group: doc.GroupDisplay,
		What: []string{
			"圆形/方形头像：文字（完整渲染，超宽按 gap 等比缩小）、图标、图片三形态（Src>Icon>Text 优先级）",
			"尺寸双通道（antd 5.29.3）：数值 size（文字 18px/图标 size÷2）与预设 small=24 / default=32 / large=40（文字 14px/图标 14·18·24）",
			"默认色 = colorTextPlaceholder 灰底 #BFBFBF + colorTextLightSolid 白字；Color/TextColor 显式覆盖（不自动反色）",
			"Avatar.Group：相邻 -8 重叠 + 1px 白色分隔环；size/shape 上下文下传；Max 截断为「+N」尾项，悬停/点击尾项浮层展示隐藏成员",
			"未支持（如实标注）：响应式 size 对象（wg 无 useBreakpoint，按 Viewport 自选 Size）、alt/srcSet/onError 等 DOM 属性（Src 为宿主解码位图）",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "官方 basic：图标头像 5 档尺寸（64 / large / default / small / 14）× 圆/方两行", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					col := scene.Flex(scene.Vertical, 16)
					for _, shape := range []widgets.AvatarShape{widgets.AvatarShapeCircle, widgets.AvatarShapeSquare} {
						row := scene.Flex(scene.Horizontal, 16)
						for _, a := range []*widgets.Avatar{
							{Icon: "user", Size: 64},
							{Icon: "user", SizePreset: widgets.AvatarSizeLarge},
							{Icon: "user"},
							{Icon: "user", SizePreset: widgets.AvatarSizeSmall},
							{Icon: "user", Size: 14},
						} {
							a.Shape = shape
							row.Add(c.Build(a))
						}
						col.Add(row)
					}
					return col
				})
			}},
			{Title: "类型", Note: "官方 type：图标 / 文字 U / 数值 40「USER」（18px+缩放）/ 图片 ×2 / 自定义浅底深字 / 自定义绿底图标", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					row := scene.Flex(scene.Horizontal, 16)
					for _, a := range []*widgets.Avatar{
						{Icon: "user"},
						{Text: "U"},
						{Text: "USER", Size: 40},
						{Src: demoImage()},
						{Src: demoImage()},
						{Text: "U", Color: geom.RGBA(253, 227, 207), TextColor: geom.RGBA(245, 106, 0)},
						{Icon: "user", Color: geom.RGBA(135, 208, 104)},
					} {
						row.Add(c.Build(a))
					}
					return row
				})
			}},
			{Title: "自动调整字符大小", Note: "官方 dynamic：large 40 头像 + 两按钮循环切换用户/颜色与 gap（文字始终完整、按 gap 缩放；短文本在 40px 内无需缩放——gap 效果切到 Edward 可见，antd 同语义）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					row := scene.Flex(scene.Horizontal, 16).SetCrossAlign(scene.CrossCenter)
					av := &widgets.Avatar{
						Text:       dyn.users[dyn.user],
						SizePreset: widgets.AvatarSizeLarge,
						Color:      dyn.colors[dyn.user],
						Gap:        dyn.gaps[dyn.gap],
					}
					row.Add(c.Build(av))
					sync := func() {
						av.Text = dyn.users[dyn.user]
						av.Color = dyn.colors[dyn.user]
						av.Gap = dyn.gaps[dyn.gap]
						av.MarkDirty()
					}
					row.Add(c.Build(&widgets.Button{Text: "ChangeUser", Size: ui.SizeSmall, OnClick: func() {
						dyn.user = (dyn.user + 1) % len(dyn.users)
						sync()
					}}))
					row.Add(c.Build(&widgets.Button{Text: "changeGap", Size: ui.SizeSmall, OnClick: func() {
						dyn.gap = (dyn.gap + 1) % len(dyn.gaps)
						sync()
					}}))
					return row
				})
			}},
			{Title: "带徽标的头像", Note: "官方 badge：Badge 数字/圆点包裹方形图标头像（角标右上角出血）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					row := scene.Flex(scene.Horizontal, 24)
					row.Add(c.Build(&widgets.Badge{Count: 1, Child: &widgets.Avatar{Icon: "user", Shape: widgets.AvatarShapeSquare}}))
					row.Add(c.Build(&widgets.Badge{Dot: true, Child: &widgets.Avatar{Icon: "user", Shape: widgets.AvatarShapeSquare}}))
					return row
				})
			}},
			{Title: "Avatar.Group", Note: "官方 group：基础组（图片/K/工具提示图标/蓝色图标）、max 截断+尾项样式、large 尺寸、点击浮层、方形组", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					items := func() []ui.Widget {
						return []ui.Widget{
							&widgets.Avatar{Src: demoImage()},
							&widgets.Avatar{Text: "K", Color: geom.RGBA(245, 106, 0)},
							&widgets.Tooltip{
								Child: &widgets.Avatar{Icon: "user", Color: geom.RGBA(135, 208, 104)},
								Text:  "Ant User",
							},
							&widgets.Avatar{Icon: "team", Color: geom.RGBA(22, 119, 255)},
						}
					}
					col := scene.Flex(scene.Vertical, 24)
					col.Add(c.Build(&widgets.AvatarGroup{Children: items()}))
					col.Add(c.Build(&widgets.AvatarGroup{
						Children:     items(),
						Max:          2,
						MaxColor:     geom.RGBA(253, 227, 207),
						MaxTextColor: geom.RGBA(245, 106, 0),
					}))
					col.Add(c.Build(&widgets.AvatarGroup{
						Children:     items(),
						SizePreset:   widgets.AvatarSizeLarge,
						Max:          2,
						MaxColor:     geom.RGBA(253, 227, 207),
						MaxTextColor: geom.RGBA(245, 106, 0),
					}))
					col.Add(c.Build(&widgets.AvatarGroup{
						Children:          items(),
						SizePreset:        widgets.AvatarSizeLarge,
						Max:               2,
						MaxColor:          geom.RGBA(253, 227, 207),
						MaxTextColor:      geom.RGBA(245, 106, 0),
						MaxPopoverTrigger: widgets.AvatarPopoverClick,
					}))
					col.Add(c.Build(&widgets.AvatarGroup{
						Shape: widgets.AvatarShapeSquare,
						Children: []ui.Widget{
							&widgets.Avatar{Text: "A", Color: geom.RGBA(253, 227, 207), TextColor: geom.RGBA(245, 106, 0)},
							&widgets.Avatar{Text: "K", Color: geom.RGBA(245, 106, 0)},
							&widgets.Avatar{Icon: "user", Color: geom.RGBA(135, 208, 104)},
							&widgets.Avatar{Icon: "team", Color: geom.RGBA(22, 119, 255)},
						},
					}))
					return col
				})
			}},
		},
		API: []doc.APIRow{
			{Name: "Text", Type: "string", Desc: "头像文字（antd children：完整渲染，超宽按 Gap 缩放，不截首字符）"},
			{Name: "Size", Type: "float32", Default: "0（未设）", Desc: "数值直径（antd size={number}）：文字 18px、图标 size÷2"},
			{Name: "SizePreset", Type: "AvatarSize", Default: "AvatarSizeUnset", Desc: "预设尺寸（antd size=\"small\"|\"default\"|\"large\"）：24/32/40，文字 14px、图标 14/18/24"},
			{Name: "Shape", Type: "AvatarShape", Default: "AvatarShapeUnset（圆）", Desc: "形状：圆形（50%）/方形（圆角 6/8/4，数值恒 6）"},
			{Name: "Gap", Type: "float32", Default: "4", Desc: "文字距左右边界（antd gap）：超宽时缩放让位"},
			{Name: "Color", Type: "geom.Color", Default: "TextPlaceholder #BFBFBF", Desc: "底色（colorTextPlaceholder；不自动反色）"},
			{Name: "TextColor", Type: "geom.Color", Default: "OnPrimary #FFF", Desc: "文字/图标色（colorTextLightSolid）"},
			{Name: "Icon", Type: "string", Desc: "图标名（Icon 组合复用，优先于 Text）"},
			{Name: "Src", Type: "image.Image", Desc: "图片头像（宿主解码位图，优先于 Icon/Text；按 Shape 裁剪）"},
			{Name: "OnClick", Type: "func()", Desc: "点击回调（antd onClick）"},
			{Name: "AvatarGroup", Type: "struct{Children []ui.Widget; Size; SizePreset; Shape; Max; MaxColor; MaxTextColor; MaxPopoverTrigger; MaxPopoverPlacement}", Desc: "头像组：-8 重叠+1px 白色分隔环+上下文继承+Max 尾项+隐藏成员浮层（hover 100ms/click）"},
		},
	}
}
