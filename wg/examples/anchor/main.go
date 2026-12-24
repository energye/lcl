package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// buildFunc 让普通函数作为 ui.Widget 传给 Scroll.Child。
type buildFunc func(*ui.BuildContext) *scene.Node

func (f buildFunc) Build(ctx *ui.BuildContext) *scene.Node { return f(ctx) }

func orNone(s string) string {
	if s == "" {
		return "无"
	}
	return s
}

// ── 基本（demo 内自滚动，官方 basic 形态）────────────────────────

var (
	basicSections = map[string]*scene.Node{}
	basicLast     string
	basicScroll   = &widgets.Scroll{Axis: scene.Vertical, Width: 560, Height: 260}
	basicAnchor   = widgets.NewAnchor(
		widgets.AnchorItem{Href: "#part-1", Title: "Part 1"},
		widgets.AnchorItem{Href: "#part-2", Title: "Part 2"},
		widgets.AnchorItem{Href: "#part-3", Title: "Part 3"},
	)
)

// ── 横向（demo 内自滚动，锚点在右栏）────────────────────────────

var (
	hSections = map[string]*scene.Node{}
	hScroll   = &widgets.Scroll{Axis: scene.Vertical, Width: 560, Height: 200}
	hAnchor   = widgets.NewAnchor(
		widgets.AnchorItem{Href: "#part-1", Title: "Part 1"},
		widgets.AnchorItem{Href: "#part-2", Title: "Part 2"},
		widgets.AnchorItem{Href: "#part-3", Title: "Part 3"},
	)
)

// ── 静态嵌套（页面级，affix=false，指向真实页面节点）────────────

var (
	nAnchor = widgets.NewAnchor(
		widgets.AnchorItem{Href: "#anchor-demo-basic", Title: "Basic demo"},
		widgets.AnchorItem{Href: "#anchor-demo-static", Title: "Static demo"},
		widgets.AnchorItem{Href: "#api", Title: "API", Children: []widgets.AnchorItem{
			{Href: "#anchor-props", Title: "Anchor Props"},
			{Href: "#link-props", Title: "Link Props"},
		}},
	)
)

// ── 自定义高亮 + targetOffset（demo 内自滚动，锚点在右栏）────────

const cTargetOffset = float32(24)

var (
	cSections = map[string]*scene.Node{}
	cScroll   = &widgets.Scroll{Axis: scene.Vertical, Width: 560, Height: 200}
	cAnchor   = widgets.NewAnchor(
		widgets.AnchorItem{Href: "#c-1", Title: "Part 1"},
		widgets.AnchorItem{Href: "#c-2", Title: "Part 2"},
		widgets.AnchorItem{Href: "#c-3", Title: "Part 3"},
	)
	cForce    bool
	cLast     string
	cComputed string
)

var (
	basicStatusLabel = doc.NewStatusLabel("anchor-basic-status", "")
	hStatusLabel     = doc.NewStatusLabel("anchor-h-status", "")
	nStatusLabel     = doc.NewStatusLabel("anchor-n-status", "")
	cStatusLabel     = doc.NewStatusLabel("anchor-c-status", "")
)

func updateBasicStatus() {
	basicStatusLabel.SetText(fmt.Sprintf("显示：%s · onChange：%s",
		orNone(basicAnchor.ActiveHref()), orNone(basicLast)))
}

func updateHStatus() {
	hStatusLabel.SetText(fmt.Sprintf("显示：%s · 容器 offset = %.0f",
		orNone(hAnchor.ActiveHref()), hScroll.Offset))
}

func updateNStatus() {
	nStatusLabel.SetText("显示：" + orNone(nAnchor.ActiveHref()))
}

func cDisplayHref() string {
	if cForce {
		return "#c-3"
	}
	return cComputed
}

func updateCStatus() {
	cStatusLabel.SetText(fmt.Sprintf("显示：%s · onChange：%s · 容器 offset = %.0f",
		orNone(cDisplayHref()), orNone(cLast), cScroll.Offset))
}

// section 构建一个带标签的固定高区块（几何断言锚点）。
func section(ctx *ui.BuildContext, label, text string, w, h float32, col theme.ColorTokens) *scene.Node {
	b := scene.Box(scene.BoxSpec{Fill: scene.Solid(col.SurfaceSunken)})
	b.SetSize2(w, h)
	b.SetHit(scene.HitSpec{Label: label})
	lb := ctx.Build((&widgets.Label{Text: text, Color: col.TextMuted}))
	lb.SetMargin(geom.InLTRB(10, 8, 0, 0))
	b.Add(lb)
	return b
}

func status(ctx *ui.BuildContext, label, text string) *scene.Node {
	n := ctx.Build((&widgets.Label{Text: text}))
	n.SetHit(scene.HitSpec{Label: label})
	return n
}

// splitCol 构建"左侧区块列 + 右侧锚点列"的自滚动内容（锚点独立栏，
// 钉住时只覆盖右栏，不与滚动区块文字重叠）。
func splitCol(ctx *ui.BuildContext, leftW, rightW float32,
	header, footer float32, hrefs []string, anchor *widgets.Anchor,
	sections map[string]*scene.Node, secLabel func(i int) string, col theme.ColorTokens) *scene.Node {
	left := scene.Flex(scene.Vertical, 0)
	if header > 0 {
		left.Add(scene.Box(scene.BoxSpec{}).SetSize2(leftW, header))
	}
	for i, href := range hrefs {
		b := section(ctx, secLabel(i+1), fmt.Sprintf("Part %d", i+1), leftW, 200, col)
		sections[href] = b
		left.Add(b)
	}
	if footer > 0 {
		left.Add(scene.Box(scene.BoxSpec{}).SetSize2(leftW, footer))
	}
	right := scene.Flex(scene.Vertical, 0)
	right.SetWidth(rightW)
	right.Add(ctx.Build(anchor))
	row := scene.Flex(scene.Horizontal, 0)
	row.Add(left)
	row.Add(right)
	return row
}

// basicContent 是基本 demo 的滚动内容：左区块列 + 右锚点列。
func basicContent(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	basicSections = map[string]*scene.Node{}
	left := scene.Flex(scene.Vertical, 0)
	for i, href := range []string{"#part-1", "#part-2", "#part-3"} {
		b := section(ctx, fmt.Sprintf("anchor-basic-sec-%d", i+1), fmt.Sprintf("Part %d", i+1),
			380, 260, th.Color)
		basicSections[href] = b
		left.Add(b)
	}
	right := scene.Flex(scene.Vertical, 0)
	right.SetWidth(180)
	right.Add(ctx.Build(basicAnchor))
	row := scene.Flex(scene.Horizontal, 0)
	row.Add(left)
	row.Add(right)
	return row
}

// hContent 是横向 demo 的滚动内容：左区块列 + 右横向锚点列。
func hContent(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	hSections = map[string]*scene.Node{}
	return splitCol(ctx, 340, 200, 0, 40,
		[]string{"#part-1", "#part-2", "#part-3"}, hAnchor, hSections,
		func(i int) string { return fmt.Sprintf("anchor-h-sec-%d", i) }, th.Color)
}

// cContent 是自定义高亮/targetOffset demo 的滚动内容：左区块列（顶部
// 40px 余量供 targetOffset=24 回滚到首区块）+ 右锚点列。
func cContent(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	cSections = map[string]*scene.Node{}
	return splitCol(ctx, 340, 200, 40, 0,
		[]string{"#c-1", "#c-2", "#c-3"}, cAnchor, cSections,
		func(i int) string { return fmt.Sprintf("anchor-c-sec-%d", i) }, th.Color)
}

func init() {
	basicAnchor.SectionTop = func(href string) (float32, bool) {
		n := basicSections[href]
		if n == nil {
			return 0, false
		}
		return n.BoundsInRoot().Min.Y, true
	}
	basicAnchor.Label = "anchor-basic"
	basicAnchor.OnChange = func(href string) {
		basicLast = href
		updateBasicStatus()
	}
	basicScroll.Child = buildFunc(basicContent)

	hAnchor.Direction = widgets.AnchorHorizontal
	hAnchor.Label = "anchor-h"
	hAnchor.SectionTop = func(href string) (float32, bool) {
		n := hSections[href]
		if n == nil {
			return 0, false
		}
		return n.BoundsInRoot().Min.Y, true
	}
	hAnchor.OnChange = func(href string) { updateHStatus() }
	hScroll.Child = buildFunc(hContent)

	// 静态嵌套：页面级锚点，href 指向真实页面节点（demo 卡 / API 表）。
	nAnchor.Affix = boolPtr(false)
	nAnchor.Label = "anchor-n"
	nAnchor.SectionTop = func(href string) (float32, bool) {
		key := "anchor/api"
		switch href {
		case "#anchor-demo-basic":
			key = "anchor/demo/基本"
		case "#anchor-demo-static":
			key = "anchor/demo/静态嵌套"
		}
		n, ok := doc.AnchorTarget(key)
		if !ok {
			return 0, false
		}
		return n.BoundsInRoot().Min.Y, true
	}

	cAnchor.Label = "anchor-c"
	cAnchor.TargetOffset = floatPtr(cTargetOffset)
	cAnchor.GetCurrentAnchor = func(active string) string {
		cComputed = active
		if cForce {
			return "#c-3"
		}
		return active
	}
	cAnchor.SectionTop = func(href string) (float32, bool) {
		n := cSections[href]
		if n == nil {
			return 0, false
		}
		return n.BoundsInRoot().Min.Y, true
	}
	cAnchor.OnChange = func(href string) {
		cLast = href
		updateCStatus()
	}
	cScroll.Child = buildFunc(cContent)
	nAnchor.OnChange = func(href string) { updateNStatus() }
	updateBasicStatus()
	updateHStatus()
	updateNStatus()
	updateCStatus()
}

func boolPtr(v bool) *bool        { return &v }
func floatPtr(v float32) *float32 { return &v }

// offsetBtn 是驱动容器真实滚动偏移的按钮。
type offsetBtn struct{ b *widgets.Button }

func newOffsetBtn(text string, sc *widgets.Scroll, to float32) *offsetBtn {
	return &offsetBtn{b: &widgets.Button{Text: text, Size: ui.SizeSmall, OnClick: func() {
		sc.Offset = to
		sc.MarkDirty()
		updateHStatus()
		updateCStatus()
	}}}
}

func (o *offsetBtn) node(ctx *ui.BuildContext) *scene.Node {
	n := ctx.Build(o.b)
	n.SetHitLabel("button") // 保留 Button 的 HitOpaque/处理器
	return n
}

var (
	hBtn200 = newOffsetBtn("滚到 200", hScroll, 200)
	hBtn0   = newOffsetBtn("回顶", hScroll, 0)

	forceBtn = &widgets.Button{Text: "强制高亮 Part 3", Size: ui.SizeSmall, OnClick: func() {
		cForce = !cForce
		cAnchor.MarkDirty()
		updateCStatus()
	}}
)

func btnRow(ctx *ui.BuildContext, btns ...*offsetBtn) *scene.Node {
	row := scene.Flex(scene.Horizontal, 8)
	for _, b := range btns {
		row.Add(b.node(ctx))
	}
	return row
}

// basicDemo：状态 + demo 内自滚动区（点击/滚轮只动 demo，不动文档页）。
func basicDemo(ctx *ui.BuildContext) *scene.Node {
	// 状态文案由实时状态派生（高亮/偏移变化后刷新；文本未变时 SetText 早退）。
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(basicStatusLabel, updateBasicStatus)
	}
	sc := ctx.Build(basicScroll)
	sc.SetHitLabel("anchor-basic-scroll")
	col := scene.Flex(scene.Vertical, 8)
	col.Add(ctx.Build(basicStatusLabel))
	col.Add(sc)
	return col
}

func hDemo(ctx *ui.BuildContext) *scene.Node {
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(hStatusLabel, updateHStatus)
	}
	sc := ctx.Build(hScroll)
	sc.SetHitLabel("anchor-h-scroll")
	col := scene.Flex(scene.Vertical, 8)
	col.Add(ctx.Build(hStatusLabel))
	col.Add(btnRow(ctx, hBtn200, hBtn0))
	col.Add(sc)
	return col
}

// nDemo：页面级锚点（affix=false），链接指向本页 demo 卡与 API 表。
func nDemo(ctx *ui.BuildContext) *scene.Node {
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(nStatusLabel, updateNStatus)
	}
	an := ctx.Build(nAnchor)
	col := scene.Flex(scene.Vertical, 8)
	col.Add(ctx.Build(nStatusLabel))
	col.Add(an)
	return col
}

func cDemo(ctx *ui.BuildContext) *scene.Node {
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(cStatusLabel, updateCStatus)
	}
	sc := ctx.Build(cScroll)
	sc.SetHitLabel("anchor-c-scroll")
	col := scene.Flex(scene.Vertical, 8)
	col.Add(ctx.Build(cStatusLabel))
	row := scene.Flex(scene.Horizontal, 8)
	row.Add(ctx.Build(forceBtn))
	col.Add(row)
	col.Add(sc)
	return col
}

func main() {
	launcher.Main(doc.Meta{
		ID: "anchor", Title: "Anchor 锚点", Group: doc.GroupControl,
		What: []string{
			"页面锚点导航：滚动到区块即高亮（最近 Scroll 祖先即官方 window/target 容器）",
			"点击锚项真实滚动：450ms easeInOutCubic，目标 = 区块顶 - targetOffset（默认 offsetTop）",
			"affix 默认 true：整个 Anchor 自动固钉；items 支持垂直嵌套，horizontal 忽略 children",
			"SectionTop 是 DOM getElementById 的等价：返回区块根坐标 y（布局落定后读取）",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "demo 内自滚动 + 默认 Affix（右栏）：点击 Part 3 滚到区块顶；页面本身不动", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(basicDemo)
			}},
			{Title: "横向", Note: "滚动容器内横排锚点（右栏）：底部墨条随高亮平移；按钮/点击驱动容器真实滚动", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(hDemo)
			}},
			{Title: "静态嵌套", Note: "affix=false：API 定位到本页下方 API 表，Basic demo/Static demo 定位到对应 demo 卡（缩进 16/级）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(nDemo)
			}},
			{Title: "自定义高亮与 targetOffset", Note: "targetOffset=24：点击后区块顶距容器顶 24；强制高亮只改显示不改 onChange", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(cDemo)
			}},
		},
		API: []doc.APIRow{
			{Name: "NewAnchor", Type: "func(items ...AnchorItem) *Anchor", Desc: "构造"},
			{Name: "Items", Type: "[]AnchorItem{Href, Title, Children}", Desc: "锚项（Children 仅垂直；horizontal 忽略）"},
			{Name: "Direction", Type: "AnchorDirection", Default: "AnchorVertical", Desc: "竖排/横排"},
			{Name: "Affix", Type: "*bool", Default: "nil=true", Desc: "是否整体包进 Affix（官方 affix 默认 true）"},
			{Name: "OffsetTop / TargetOffset", Type: "float32 / *float32", Desc: "高亮与固钉阈值 / 点击滚动偏移（nil=OffsetTop）"},
			{Name: "Bounds", Type: "float32", Default: "5", Desc: "高亮判定提前量"},
			{Name: "GetCurrentAnchor", Type: "func(activeHref string) string", Desc: "自定义显示高亮（OnChange 仍回报计算值）"},
			{Name: "OnChange / OnClick", Type: "func(href string)", Desc: "高亮变化 / 点击回调（OnClick 先于滚动）"},
			{Name: "SectionTop", Type: "func(href string) (float32, bool)", Desc: "区块根坐标 y（DOM getElementById 等价）"},
			{Name: "ShowInkInFixed / Label", Type: "bool / string", Desc: "官方属性（5.29.3 实测恒显示）/ 命中标签前缀"},
			{Name: "ActiveHref", Type: "func() string", Desc: "当前显示高亮查询（wg 扩展）"},
		},
	})
}
