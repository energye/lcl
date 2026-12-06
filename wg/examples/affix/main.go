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
var (
	topVal    = float32(100)
	bottomVal = float32(100)
	topStatus = "未固定"
	botStatus = "未固定"

	topAffix = widgets.NewAffix(fixedBox("affix-top-content", "Affix top · 滚过阈值钉在顶部"))
	botAffix = widgets.NewAffix(fixedBox("affix-bottom-content", "Affix bottom · 阈值内吸底"))

	topBtn = &widgets.Button{Text: "offsetTop +10", Size: ui.SizeSmall, OnClick: func() {
		topVal += 10
		topAffix.MarkDirty()
	}}
	botBtn = &widgets.Button{Text: "offsetBottom +10", Size: ui.SizeSmall, OnClick: func() {
		bottomVal += 10
		botAffix.MarkDirty()
	}}

	// 滚动容器（target 等价形态）：内层 Scroll 作为 Affix 的视口。
	innerVal    = float32(10)
	innerOffset = float32(0)
	innerStatus = "未固定"
	innerHeight = float32(120)
	innerScroll = &widgets.Scroll{Axis: scene.Vertical, Width: 280, Height: 120}
	innerAffix  = widgets.NewAffix(fixedBox("affix-inner-content", "容器内固钉"))

	inner300Btn = &widgets.Button{Text: "容器滚到 300", Type: widgets.TypePrimary, Size: ui.SizeSmall, OnClick: func() {
		innerOffset = 300
		innerScroll.Offset = innerOffset
		innerAffix.MarkDirty()
	}}
	inner400Btn = &widgets.Button{Text: "容器滚到 400", Size: ui.SizeSmall, OnClick: func() {
		innerOffset = 400
		innerScroll.Offset = innerOffset
		innerAffix.MarkDirty()
	}}
	innerTopBtn = &widgets.Button{Text: "容器回顶", Size: ui.SizeSmall, OnClick: func() {
		innerOffset = 0
		innerScroll.Offset = innerOffset
		innerAffix.MarkDirty()
	}}
	innerSizeBtn = &widgets.Button{Text: "容器高 +40", Size: ui.SizeSmall, OnClick: func() {
		if innerHeight < 180 {
			innerHeight += 40
		} else {
			innerHeight = 120
		}
		innerScroll.Height = innerHeight
		innerAffix.MarkDirty()
	}}
)

// fixedBox 是固定高度 24 的内容块（spec 垂直锚定断言需要稳定高度）。
func fixedBox(label, text string) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		b := scene.Box(scene.BoxSpec{}).SetSize2(300, 24)
		lb := widgets.Label{Text: text}.Build(ctx)
		lb.SetMargin(geom.InLTRB(8, 2, 0, 0))
		b.Add(lb)
		b.SetHit(scene.HitSpec{Label: label})
		return b
	})
}

func init() {
	topAffix.OffsetTop = &topVal
	topAffix.OnAffixChange = func(v bool) { topStatus = statusText(v) }
	botAffix.OffsetBottom = &bottomVal
	botAffix.OnAffixChange = func(v bool) { botStatus = statusText(v) }

	innerAffix.OffsetTop = &innerVal
	innerAffix.OnAffixChange = func(v bool) { innerStatus = statusText(v) }
	innerScroll.Child = doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 0)
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(200, 200))
		col.Add(innerAffix.Build(ctx))
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(200, 600))
		return col
	})
}

func statusText(v bool) string {
	if v {
		return "已固定"
	}
	return "未固定"
}

// basicPage 是页面滚动演示：长页 + 上下两个固钉（官方 basic 形态）。
func basicPage(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 8)
	col.Add(statusLabel(ctx, "affix-status-top", fmt.Sprintf("offsetTop = %.0f · 状态：%s", topVal, topStatus)))
	row := scene.Flex(scene.Horizontal, 8)
	row.Add(topBtn.Build(ctx))
	col.Add(row)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 520)) // 让 Affix top 初始在首屏内、阈值外
	topNode := topAffix.Build(ctx)
	col.Add(topNode)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 420))

	col.Add(statusLabel(ctx, "affix-status-bottom", fmt.Sprintf("offsetBottom = %.0f · 状态：%s", bottomVal, botStatus)))
	col.Add(botBtn.Build(ctx))
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 360))
	col.Add(botAffix.Build(ctx))
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 600))
	return col
}

// targetPage 是滚动容器演示：内层 Scroll 承载 800px 内容（官方 target 形态）。
func targetPage(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 8)
	col.Add(statusLabel(ctx, "affix-inner-status",
		fmt.Sprintf("容器 offset = %.0f · 状态：%s", innerOffset, innerStatus)))
	row := scene.Flex(scene.Horizontal, 8)
	row.Add(inner300Btn.Build(ctx))
	row.Add(inner400Btn.Build(ctx))
	row.Add(innerTopBtn.Build(ctx))
	row.Add(innerSizeBtn.Build(ctx))
	col.Add(row)
	scroll := innerScroll.Build(ctx)
	scroll.SetHit(scene.HitSpec{Label: "affix-inner-scroll"})
	col.Add(scroll)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 80))
	return col
}

func statusLabel(ctx *ui.BuildContext, label, text string) *scene.Node {
	n := (&widgets.Label{Text: text}).Build(ctx)
	n.SetHit(scene.HitSpec{Label: label})
	return n
}

func main() {
	launcher.Main(doc.Meta{
		ID: "affix", Title: "Affix 固钉", Group: doc.GroupControl,
		What: []string{
			"真实固定：滚动越过阈值后子内容钉在滚动视口（原位留等高占位），滚回自动还原",
			"视口 = 最近的 Scroll 祖先：页面滚动即 antd window，嵌套 Scroll 即 antd target 容器",
			"offsetTop/offsetBottom 为可选阈值（指针语义）：双 nil 顶部按 0，只设底部时顶部不判定",
			"OnAffixChange 翻转回调；按钮调阈值/容器内滚动验证实时重定位",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "页面滚动：滚过上方间隔后 Affix top 钉在距顶 100px；Affix bottom 初始吸底，滚过内容后还原", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(basicPage)
			}},
			{Title: "滚动容器", Note: "内层 Scroll 作为视口（antd target 形态）：容器内滚动后固钉钉在容器顶部 +10px", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(targetPage)
			}},
		},
		API: []doc.APIRow{
			{Name: "NewAffix", Type: "func(child ui.Widget) *Affix", Desc: "构造"},
			{Name: "OffsetTop", Type: "*float32", Desc: "顶部阈值（nil：双 nil 时按 0，否则不参与顶部判定）"},
			{Name: "OffsetBottom", Type: "*float32", Desc: "底部阈值（nil 不参与吸底判定）"},
			{Name: "OnAffixChange", Type: "func(affixed bool)", Desc: "固定态翻转回调"},
			{Name: "Affixed", Type: "func() bool", Desc: "当前固定态查询"},
		},
	})
}
