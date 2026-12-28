package doc

import (
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// pageTargets 是最近一次构建的页面锚点节点（demo 卡 / API 表）。
//
// Anchor 示例需要把 items.href 映射到真实页面节点（官方 static demo 的
// "#api" 指向本页 API 表）。wg 没有 DOM id，这里用"最后构建节点"的注册表
// 作为等价通道：SectionTop 在布局落定后读取，节点随每轮重建更新。
var pageTargets = map[string]*scene.Node{}

// AnchorTarget 返回页面锚点节点的最近一次构建结果，key 形如
// "<页面ID>/demo/<demo 标题>" 或 "<页面ID>/api"。
func AnchorTarget(key string) (*scene.Node, bool) {
	n, ok := pageTargets[key]
	return n, ok
}

func clearAnchorTargets(pageID string) {
	prefix := pageID + "/"
	for k := range pageTargets {
		if strings.HasPrefix(k, prefix) {
			delete(pageTargets, k)
		}
	}
}

// 页面内边距（滚动内容内部，随内容滚动；滚动视口本身铺满窗口，
// 滚动条贴窗口右缘/底部状态条上方，不再被外层留白推离边缘）。
const (
	pagePadX      = float32(40)
	pagePadTop    = float32(24)
	pagePadBottom = float32(32)
)

// contentWidth 按视口算版心宽：随窗口自适应（无上限，最大化铺满；
// 最小 640 保窄窗可读，不足时滚动视口出横向滚动条）。
// 必须用 ViewportSize()（登记视口依赖）而不是直接读 ctx.Viewport：
// 前者才会让容器在 resize 时重建本页。
func contentWidth(ctx *ui.BuildContext) float32 {
	w := ctx.ViewportSize().W - 2*pagePadX
	if w < 640 {
		w = 640
	}
	return w
}

// pageCanvas 是文档页画布底色：对齐 antd 官网文档页（浅色 body/内容区
// #FFFFFF 白底；暗色沿用主题窗口底 colorBgLayout=#000）。
func pageCanvas(th *theme.Data) geom.Color {
	if th == nil {
		th = theme.Default()
	}
	if th.Color.Background.R < 128 { // 暗色
		return th.Color.Background
	}
	return th.Color.Surface
}

// page 是文档页渲染器：把 Meta 渲染成"说明 → 演示块 → API 表"三段式页面。
type page struct {
	ui.Base
	meta Meta
	// pane 是窗体级双轴滚动视口。实例挂在 page 上跨重建持有：
	// resize 重建本页时滚动位置不丢。
	pane *widgets.Scroll
}

// Page 把 Meta 包装成可挂载的文档页 Widget。
func Page(m Meta) ui.Widget { return &page{meta: m} }

// Build 实现 ui.Widget。
//
// 页面内容超出视口时出纵/横滚动条（widgets.Scroll 的 Both 模式，滚轮/
// 拖滑块/点轨道翻页都可用）；版心宽随视口自适应（resize 时容器重建根
// widget，本方法拿到新的 Viewport 自动重排）。
func (p *page) Build(ctx *ui.BuildContext) *scene.Node {
	w := contentWidth(ctx)
	// ViewportSize()（不是直接读 ctx.Viewport）才会登记视口依赖，
	// resize 时容器才重建本页。
	vp := ctx.ViewportSize()
	// 窗体级双轴滚动：铺满整个内容区（HUD 包装层已扣除状态条高度），
	// 滚动条贴窗口边缘；页面内边距放在滚动内容内部，随内容一起滚动。
	// 内容列必须在 pane 的滚动作用域内构建（延迟到 pane.Build 的
	// buildChild）：依赖滚动视口的组件（Affix 等）要在 Build 期读到
	// ctx.Scroll，先建后包会让它们整页惰性。
	if p.pane == nil {
		p.pane = &widgets.Scroll{Axis: scene.Both}
	}
	p.pane.Child = Node(func(c *ui.BuildContext) *scene.Node { return p.buildContent(c, w) })
	p.pane.Width = vp.W
	p.pane.Height = vp.H
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(pageCanvas(ctx.ThemeOr()))}, ctx.Build(p.pane))
	root.SetFillWidth(true)
	return root
}

// buildContent 构建页面正文（在 pane 滚动作用域内调用）。
func (p *page) buildContent(ctx *ui.BuildContext, w float32) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 16)
	// 最小宽=版心宽（随窗口自适应）；固定宽内容超出时允许自然宽撑开，
	// 由外层 Scroll Both 量到真实内容宽并出横向滚动条（不是静默裁切）。
	col.SetMinSize(w, 0)
	clearAnchorTargets(p.meta.ID)

	// ① 标题区：主题切换页头（标题 + 浅/暗 + 预设主色）+ 分组脚注。
	col.Add(themeHeader(ctx, p.meta.Title, w))
	col.Add(ctx.Build(widgets.Label{
		Text:  "分组 " + p.meta.Group + " · 目录 examples/" + p.meta.ID,
		Size:  th.Font.SizeSM,
		Color: th.Color.TextFaint,
	}))

	// ② 是什么/何时使用。
	if len(p.meta.What) > 0 {
		col.Add(sectionTitle(ctx, "何时使用"))
		for _, line := range p.meta.What {
			col.Add(ctx.Build(widgets.Label{
				Text:     "· " + line,
				MaxWidth: w - 32,
				Color:    th.Color.Text,
			}))
		}
	}

	// ③ 演示块×N：每块 = 标题 + 效果说明 + 可交互 demo 舞台。
	if len(p.meta.Demos) > 0 {
		col.Add(sectionTitle(ctx, "使用演示"))
		for i := range p.meta.Demos {
			card := p.demoCard(ctx, p.meta.Demos[i])
			card.SetHitLabel("demo-card")
			pageTargets[p.meta.ID+"/demo/"+p.meta.Demos[i].Title] = card
			col.Add(card)
		}
	}

	// ④ API 属性表。
	if len(p.meta.API) > 0 {
		col.Add(sectionTitle(ctx, "API"))
		tbl := apiTable(ctx, p.meta.API)
		tbl.SetHitLabel("api-table")
		pageTargets[p.meta.ID+"/api"] = tbl
		col.Add(tbl)
	}
	// 页面内边距放进滚动内容：滚动条贴窗口边缘，内容本身保留版心留白。
	pad := scene.Box(scene.BoxSpec{})
	pad.SetPadding(geom.InLTRB(pagePadX, pagePadTop, pagePadX, pagePadBottom))
	pad.Add(col)
	return pad
}

// sectionTitle 是段落标题。
func sectionTitle(ctx *ui.BuildContext, text string) *scene.Node {
	th := ctx.ThemeOr()
	return ctx.Build(widgets.Label{Text: text, Size: th.Font.SizeXL})
}

// demoSlot 为单个演示分配独立子槽位：Demo.Build 在槽位上下文里执行，
// 交互/状态变化只重建该演示 Slot，不触发页面根壳。
type demoSlot struct{ d Demo }

func (s demoSlot) Build(ctx *ui.BuildContext) *scene.Node {
	if s.d.Build == nil {
		return nil
	}
	w := s.d.Build(ctx)
	if w == nil {
		return nil
	}
	if nw, ok := w.(nodeWidget); ok {
		return nw.Build(ctx)
	}
	return ctx.Build(w)
}

// demoCard 渲染一个演示块。舞台底色对齐 antd 官网 code-box-demo
// （浅色 #FFFFFF / 暗色容器底色 Surface），外围由描边与页面区分。
//
// 注意：Demo.Build 在每次页面重建时都会重新执行（产出全新节点树）。
// 需要跨重建保状态的 demo（输入焦点/文本、开关勾选……）必须把控件
// 实例持有在闭包外（包级变量或页结构体字段），闭包内只做
// ctx.Build(instance) —— 这是 scroll 示例展示的既定模式。
// StageWidth 返回演示舞台内容宽（块级 demo 组件定宽布局用：等于卡片
// 内容宽 = 版心宽 − 卡片内距 32 − 舞台内距 32；边框不计入内容宽）。
func StageWidth(ctx *ui.BuildContext) float32 {
	return contentWidth(ctx) - 64
}

func (p *page) demoCard(ctx *ui.BuildContext, d Demo) *scene.Node {
	w := contentWidth(ctx)
	th := ctx.ThemeOr()
	head := scene.Flex(scene.Vertical, 4)
	head.Add(ctx.Build(widgets.Label{Text: d.Title, Size: th.Font.SizeLG}))
	if d.Note != "" {
		head.Add(ctx.Build(widgets.Label{
			Text:     d.Note,
			MaxWidth: w - 48,
			Size:     th.Font.SizeSM,
			Color:    th.Color.TextMuted,
		}))
	}

	// 舞台：内嵌 demo 的浅底容器。demo 为 nil 时只出说明（纯文字演示位）。
	stage := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.Base,
	})
	stage.SetPadding(geom.InLTRB(16, 16, 16, 16))
	if d.Build != nil {
		row := scene.Flex(scene.Horizontal, 12)
		row.SetCrossAlign(scene.CrossCenter)
		row.SetFillWidth(true)
		row.Add(ctx.Build(demoSlot{d: d}))
		stage.Add(row)
	}

	card := scene.Flex(scene.Vertical, 12)
	// 卡片内容随版心拉伸（标题/说明/舞台铺满卡片宽，窗口 resize 重排）。
	card.SetCrossAlign(scene.CrossStretch)
	// 卡片外盒带 16×2 内边距：内列最小宽 = 版心宽 − 32，外盒恰为版心宽
	//（固定宽 demo 超出时内列自然宽撑开，外盒随之加宽并触发页面横滚）。
	card.SetMinSize(w-32, 0)
	card.Add(head)
	card.Add(stage)
	box := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.LG,
	}, card)
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	return box
}

// apiTable 把 APIRow 渲染成 widgets.Table（参数/类型/默认值/说明）。
func apiTable(ctx *ui.BuildContext, rows []APIRow) *scene.Node {
	w := contentWidth(ctx)
	cols := []widgets.TableColumn{
		{Title: "参数", Mode: widgets.ColumnFixed, Width: 150},
		{Title: "类型 / 签名", Mode: widgets.ColumnFixed, Width: 220},
		{Title: "默认值", Mode: widgets.ColumnFixed, Width: 110},
		{Title: "说明", Mode: widgets.ColumnFlex, Flex: 1, Min: 260},
	}
	data := make([][]any, 0, len(rows))
	for _, r := range rows {
		def := r.Default
		if def == "" {
			def = "—" // 空单元格也保持可读（"无默认值"）
		}
		data = append(data, []any{r.Name, r.Type, def, r.Desc})
	}
	t := widgets.NewTable(cols, data)
	t.Width = w
	t.RowLabel = "api-row" // 纯展示行：审计/自动化不按交互元素断言
	// 视口高按行数算：表头 32 + 行高 30×N，上下限兜底。
	t.Height = 32 + 30*float32(len(rows)) + 8
	if t.Height < 96 {
		t.Height = 96
	}
	if t.Height > 420 {
		t.Height = 420 // 更长的表在表格内部滚动
	}
	return ctx.Build(t)
}

// ── 主题切换页头 ──────────────────────────────────────────────────────

// 默认预设主色（antd blue #1677FF，与内置主题 seed 一致）。
var defaultSeed = geom.RGBA(0x16, 0x77, 0xFF)

// themeState 是文档壳的主题状态（跨页面重建持有）。
var themeState struct {
	dark bool
	seed geom.Color
}

// SetThemeState 设置文档壳初始主题状态（launcher --theme 用；须在挂载前调用）。
func SetThemeState(dark bool, seed geom.Color) {
	themeState.dark = dark
	themeState.seed = seed
}

// ThemeState 返回当前文档壳主题状态（审计门禁断言用）。
func ThemeState() (dark bool, seed geom.Color) {
	seed = themeState.seed
	if seed == (geom.Color{}) {
		seed = defaultSeed
	}
	return themeState.dark, seed
}

// currentTheme 由文档壳状态派生主题快照（antd seed 派生）。
func currentTheme() *theme.Data {
	dark, seed := ThemeState()
	return theme.FromSeed(seed, dark)
}

// InitialTheme 返回文档壳当前状态对应的初始主题（launcher --theme 用）。
func InitialTheme() *theme.Data { return currentTheme() }

// themeHeader 构建页头：标题 + 浅/暗 Segmented + 预设主色块行。
//
// 交互语义（antd ConfigProvider 重载等价）：点击即 SetTheme 整窗换肤；
// 浅/暗切换保留当前主色 seed，色块切换保留当前明暗。
func themeHeader(ctx *ui.BuildContext, title string, w float32) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 8)
	col.SetMinSize(w, 0)

	row := scene.Flex(scene.Horizontal, 12)
	row.SetCrossAlign(scene.CrossCenter)
	row.Add(ctx.Build(widgets.Label{Text: title, Size: th.Font.SizeTitle}))
	row.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight).SetHeight(1))
	seg := widgets.NewSegmented("浅色", "深色")
	seg.HitLabel = "theme-mode" // 专属标签：不参与审计通用分段枚举/spec 索引
	if themeState.dark {
		seg.Selected = 1
	}
	seg.OnChange = func(i int) {
		themeState.dark = i == 1
		applyTheme(ctx)
	}
	row.Add(ctx.Build(seg))
	col.Add(row)

	// 预设主色块行（右对齐）。
	chips := scene.Flex(scene.Horizontal, 10)
	chips.SetCrossAlign(scene.CrossCenter)
	chips.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight).SetHeight(1))
	_, cur := ThemeState()
	for _, pc := range theme.Presets {
		seed := pc.Seed
		sw := &widgets.ColorSwatch{
			Color:    seed,
			Size:     18,
			Selected: seed == cur,
			Label:    "theme-preset:" + pc.Name,
		}
		sw.OnClick = func() {
			themeState.seed = seed
			applyTheme(ctx)
		}
		chips.Add(ctx.Build(sw))
	}
	col.Add(chips)
	return col
}

// applyTheme 把文档壳状态落成容器主题（整树重建；浮层由宿主广播跟随）。
func applyTheme(ctx *ui.BuildContext) {
	if ctx.SetTheme == nil {
		return
	}
	ctx.SetTheme(currentTheme())
}
