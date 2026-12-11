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

// 官方 demo 内容（basic/autoplay/fade/arrows 共用）：480×160、#364D79
// 底、白色 16.38/500 数字居中；高度 160 = 官方 h3 内容高。
const (
	slideW float32 = 480
	slideH float32 = 160
)

func slide(n string) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		box := scene.Box(scene.BoxSpec{
			Fill: scene.Solid(geom.RGBA(54, 77, 121)),
		}).SetSize2(slideW, slideH)
		box.SetAlign(scene.Center) // 垂直居中（文本在 480 宽布局内水平居中）
		// 官方 h3 text-align:center；引擎 Text 在受宽父级会按父宽排版且
		// 行起点为 0（Align 以自然宽为基准），这里把节点宽钉为自然宽，
		// 再由 Box 居中（= 官方居中 h3，demo 局部，不改通用 Label API）。
		font := text.DefaultFont(16.38).WithWeight(text.Medium)
		layout := text.LayoutText(n, font, text.Options{
			LineHeight: ctx.ThemeOr().Font.LineHeight,
		})
		tn := scene.Text(scene.TextSpec{
			Src: n, Layout: layout, Color: geom.RGBA(255, 255, 255),
			LayoutFont: font, LayoutW: layout.Size.W,
		})
		tn.SetWidth(layout.Size.W)
		box.Add(tn)
		return box
	})
}

func slides() []ui.Widget {
	return []ui.Widget{slide("1"), slide("2"), slide("3"), slide("4")}
}

// 实例必须包级持有（教训⑨）。
var (
	// 基本：autoplay 关闭，审计确定性。
	crBasic = newCarousel(false, false, 0)
	// 自动切换：官方 autoplay（autoplaySpeed 3000）。
	crAuto = newCarousel(false, false, 3000)
	// 渐显：effect="fade"。
	crFade = newCarousel(false, true, 0)
	// 切换箭头：arrows（5.17.0）。
	crArrows = newCarousel(true, false, 0)
)

func newCarousel(arrows, fade bool, autoplay int) *widgets.Carousel {
	c := widgets.NewCarousel(slides())
	c.Width, c.Height = slideW, slideH
	c.Arrows, c.Fade, c.Autoplay = arrows, fade, autoplay
	return c
}

func main() {
	launcher.Main(doc.Meta{
		ID: "carousel", Title: "Carousel 走马灯", Group: doc.GroupData,
		What: []string{
			"**圆点覆盖层**：16×3 白条、间距 8、底距 12、激活 24（官方 token）；非激活 0.2 / hover 0.75，宽度 0.3s ease 迁移",
			"**Autoplay** 官方 autoplaySpeed（3000+50ms 调度）、悬停整卡暂停、手动切页重置；**Arrows** 16×16 白色 chevron（0.4→1）",
			"**Fade** 500ms 双向交叉淡入淡出；未实现：scrollx 轨道滑动动画 / dotPosition / vertical / draggable",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "点击底部圆点切换（官方 16×3 白条、激活 24、底距 12）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return crBasic
			}},
			{Title: "自动切换", Note: "Autoplay=3000（官方 autoplaySpeed；悬停暂停）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return crAuto
			}},
			{Title: "渐显", Note: "Fade 双向交叉淡入淡出 500ms（官方 effect=\"fade\"）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return crFade
			}},
			{Title: "切换箭头", Note: "Arrows 16×16 白色 chevron，距边 8、垂直居中、悬停透明度 0.4→1", Build: func(ctx *ui.BuildContext) ui.Widget {
				return crArrows
			}},
		},
		API: []doc.APIRow{
			{Name: "NewCarousel", Type: "func(slides []ui.Widget) *Carousel", Desc: "构造（页 Widget 列表）"},
			{Name: "Slides", Type: "[]ui.Widget", Desc: "每页内容（官方 children）"},
			{Name: "Autoplay", Type: "int", Default: "0（关）", Desc: "自动轮播间隔毫秒（官方 autoplay + autoplaySpeed）；实际调度 +50ms、悬停暂停"},
			{Name: "Arrows", Type: "bool", Default: "false", Desc: "左右切换箭头（官方 arrows，5.17.0）"},
			{Name: "Fade", Type: "bool", Default: "false", Desc: "交叉淡入淡出（官方 effect=\"fade\"）"},
			{Name: "Width / Height", Type: "float32", Default: "480 / 180", Desc: "页尺寸（wg 扩展；官方高度由内容决定）"},
			{Name: "Next() / Prev()", Type: "func()", Desc: "循环切上/下一页（官方 next/prev）"},
			{Name: "GoTo(i int)", Type: "func(i int)", Desc: "切到第 i 页（官方 goTo）"},
			{Name: "Current()", Type: "func() int", Desc: "当前页索引（诊断/断言）"},
		},
	})
}
