package main

import (
	"strings"
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform/windows"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// iconListDemo 对齐 ant.design/components/icon 的「图标列表」交互：
//   - 顶部 Segmented（全部 / 线框风格 / 实底风格 / 双色风格）+
//     Input（占位「在此搜索 498 个图标，点击图标可复制代码」、可清除/搜索图标）、
//     键盘输入实时过滤（按官方基名/组件名子串）；
//   - 官方 6 分类（方向性/提示建议性/编辑类/数据类/品牌和标识/网站通用图标），
//     标题 + 官方 CSS 6 列等分网格（容器宽随窗口自适应，gap 16；项 100 高、
//     图标 36px 上下 margin 8px、等宽组件名 12px 居中）；
//   - hover 项：底色主色（TwoTone 为 #8ecafe）、前景白、图标放大 1.3（0.3s
//     ease-in-out 过渡）、名称同步变色；
//   - 点击项：写宿主剪贴板 `<ComponentName />`，100px 项上铺满主色覆层显示
//     居中的「Copied!」（2s 后恢复；同一时刻只有最近点击项显示）。
const (
	iconListFallbackW = float32(900)
	iconListColumns   = 6
	iconListGap       = float32(16)
	iconListItemH     = float32(100)
	iconListIconSize  = float32(36)
	iconListIconGapY  = float32(8) // 官方 .anticon margin: var(--ant-margin-xs) 0（8px）
	iconListCopyReset = 2 * time.Second
	iconListBarPad    = float32(8)
)

var iconListStickyTop = float32(0)

type iconList struct {
	ui.Base
	theme     int // 0=全部 1=Outlined 2=Filled 3=TwoTone
	query     string
	copied    string        // 最近点击的官方组件名（显示 Copied!）
	copyStart time.Duration // Copied! 覆层起始帧时钟（0=等下一帧锚定）
	width     float32       // 当前容器宽（由文档舞台随窗口自适应）

	seg     *widgets.Segmented
	search  *widgets.Input
	toolbar *iconListToolbar
	affix   *widgets.Affix
	tiles   map[string]*iconListTile
}

// iconListToolbar 是工具栏（Segmented + 搜索框）的稳定 ui.Widget 句柄，
// 供 Affix 在流内/固定态复用它。
type iconListToolbar struct{ g *iconList }

func (t *iconListToolbar) Build(ctx *ui.BuildContext) *scene.Node {
	if t == nil || t.g == nil {
		return scene.Empty()
	}
	return t.g.buildBar(ctx)
}

// measureNodeWidth 在 Build 期量自然宽：先剥掉透明 Slot 包装，再按无界约束
// 单测一次（Segmented 根 Box 无固定宽，IntrinsicSize 在布局前为 0）。
func measureNodeWidth(n *scene.Node) float32 {
	for n != nil && n.Kind() == scene.KindSlot {
		ch := n.Children()
		if len(ch) != 1 {
			break
		}
		n = ch[0]
	}
	if n == nil {
		return 0
	}
	return n.Layout(scene.Unbounded()).W
}

// 官方 Segmented 风格图标（docs 内联自定义 SVG，非图标集成员；全部选项用
// 官方 AppstoreOutlined）。
var (
	iconFilterOutlinedShape = &widgets.IconShape{
		ViewBox: geom.RectXYWH(0, 0, 1024, 1024),
		Paths: []widgets.IconPath{
			{D: `M864 64H160C107 64 64 107 64 160v704c0 53 43 96 96 96h704c53 0 96-43 96-96V160c0-53-43-96-96-96z m-12 800H172c-6.6 0-12-5.4-12-12V172c0-6.6 5.4-12 12-12h680c6.6 0 12 5.4 12 12v680c0 6.6-5.4 12-12 12z`},
		},
	}
	iconFilterFilledShape = &widgets.IconShape{
		ViewBox: geom.RectXYWH(0, 0, 1024, 1024),
		Paths: []widgets.IconPath{
			{D: `M864 64H160C107 64 64 107 64 160v704c0 53 43 96 96 96h704c53 0 96-43 96-96V160c0-53-43-96-96-96z`},
		},
	}
	iconFilterTwoToneShape = &widgets.IconShape{
		ViewBox: geom.RectXYWH(0, 0, 1024, 1024),
		Paths: []widgets.IconPath{
			{D: `M16 512c0 273.932 222.066 496 496 496s496-222.068 496-496S785.932 16 512 16 16 238.066 16 512z m496 368V144c203.41 0 368 164.622 368 368 0 203.41-164.622 368-368 368z`},
		},
	}
)

var iconListDemo = newIconList()

func newIconList() *iconList {
	g := &iconList{
		seg: &widgets.Segmented{
			Options: []string{"全部", "线框风格", "实底风格", "双色风格"},
			Icons:   []string{"appstore"},
			OptionIcons: []ui.Widget{
				nil,
				&widgets.Icon{Custom: iconFilterOutlinedShape, Size: 14},
				&widgets.Icon{Custom: iconFilterFilledShape, Size: 14},
				&widgets.Icon{Custom: iconFilterTwoToneShape, Size: 14},
			},
			HitLabel: "gallery-filter",
		},
		search: &widgets.Input{HitLabel: "gallery-search"},
		tiles:  map[string]*iconListTile{},
	}
	return g
}

func (g *iconList) itemWidth() float32 {
	w := g.width
	if w <= 0 {
		w = iconListFallbackW
	}
	tw := (w - iconListGap*float32(iconListColumns-1)) / iconListColumns
	// 向下取整到整 DIP：避免 6×小数宽 + 5×gap 因浮点舍入超出容器 1ulp
	// 导致 Wrap 每行只排 5 项（实测 1100 宽列表高度多出一整行）。
	if tw > 0 {
		tw = float32(int(tw))
	}
	if tw < 48 {
		tw = 48
	}
	return tw
}

func (g *iconList) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(g)
	th := ctx.ThemeOr()

	// 容器宽跟随文档舞台（card 内容宽 = 版心 − 64），窗口 resize 时页面重建
	// 本组件并下发新宽；官方 CSS 网格 repeat(6,minmax(0,1fr)) 等分 6 列。
	w := doc.StageWidth(ctx)
	if w <= 0 {
		w = iconListFallbackW
	}
	if g.width != w {
		g.width = w
		for _, t := range g.tiles {
			t.MarkDirty()
		}
	}

	col := scene.Flex(scene.Vertical, 0).SetWidth(w)
	if g.toolbar == nil {
		g.toolbar = &iconListToolbar{g: g}
	}
	if g.affix == nil {
		g.affix = &widgets.Affix{Child: g.toolbar, OffsetTop: &iconListStickyTop}
	}
	// 工具栏 sticky 限定在图标列表容器内（滚出列表后随容器离开视口）。
	g.affix.Bound = col
	col.Add(ctx.Build(g.affix))

	q := strings.ToLower(strings.TrimSpace(g.query))
	for _, grp := range iconListGroups {
		var visible []*iconListTile
		for _, ref := range grp.Refs {
			if !iconListThemeMatch(g.theme, ref.Theme) {
				continue
			}
			comp := iconComponentName(ref)
			if q != "" &&
				!strings.Contains(strings.ToLower(ref.Name), q) &&
				!strings.Contains(strings.ToLower(comp), q) {
				continue
			}
			visible = append(visible, g.tile(ref, comp))
		}
		if len(visible) == 0 {
			continue
		}
		headFont := ui.FontOf(th, 16).WithWeight(text.SemiBold)
		headLayout := text.LayoutText(grp.Title, headFont, text.Options{
			LineHeight: th.Font.LineHeight,
		})
		head := scene.Text(scene.TextSpec{
			Src: grp.Title, Layout: headLayout, Color: th.Color.Text, LayoutFont: headFont,
		})
		head.SetHit(scene.HitSpec{Label: "gallery-category"})
		head.SetMargin(geom.InLTRB(0, 20, 0, 8))
		col.Add(head)
		grid := scene.Wrap(scene.Horizontal, iconListGap, iconListGap).SetWidth(w)
		for _, t := range visible {
			grid.Add(ctx.Build(t))
		}
		col.Add(grid)
	}
	if len(col.Children()) == 1 {
		empty := ctx.Build(&widgets.Label{
			Text: "未找到匹配的图标", Size: 14, Color: th.Color.TextDescription,
		})
		empty.SetMargin(geom.InLTRB(0, 24, 0, 8))
		col.Add(empty)
	}
	// Copied! 覆层 2s 复位走帧时钟 Ticker（headless 审计无消息循环下也随
	// 帧泵推进；不依赖后台 goroutine + PostUI 队列）。
	if g.copied != "" && ctx.Ticker != nil {
		tickctx := ctx
		tickctx.Ticker(g, func(now time.Duration) {
			if g.copyStart == 0 {
				g.copyStart = now
				return
			}
			if now-g.copyStart < iconListCopyReset {
				return
			}
			g.copyStart = 0
			comp := g.copied
			g.copied = ""
			if t := g.tiles[comp]; t != nil {
				t.MarkDirty()
			}
			if tickctx.Ticker != nil {
				tickctx.Ticker(g, nil)
			}
		})
	}
	return col
}

// buildBar 构建工具栏（Segmented 过滤 + 搜索框）；宽度精确贴合容器：
// searchW = 容器宽 - 实测 Segmented 宽 - 间距，避免固定估算造成搜索框溢出。
func (g *iconList) buildBar(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	w := g.width
	if w <= 0 {
		w = iconListFallbackW
	}
	g.seg.Selected = g.theme
	g.seg.OnChange = func(i int) {
		if g.theme == i {
			return
		}
		g.theme = i
		g.resetHover()
		g.MarkDirty()
	}
	segNode := ctx.Build(g.seg)
	segW := measureNodeWidth(segNode)
	if segW <= 0 {
		segW = 260
	}
	searchW := w - segW - iconListGap
	if searchW < 120 {
		searchW = 120
	}
	g.search.Placeholder = "在此搜索 498 个图标，点击图标可复制代码"
	g.search.Size = ui.SizeLarge
	g.search.Variant = widgets.InputFilled
	g.search.AllowClear = true
	g.search.Suffix = &widgets.Icon{Name: "search", Size: 16, Color: th.Color.TextPlaceholder}
	g.search.Width = searchW
	g.search.Value = g.query
	g.search.OnChanged = func(s string) {
		if g.query == s {
			return
		}
		g.query = s
		g.MarkDirty()
	}
	g.search.OnClear = func() {
		if g.query == "" {
			return
		}
		g.query = ""
		g.MarkDirty()
	}
	searchNode := ctx.Build(g.search)

	// 白底（sticky 悬浮在列表上方时遮住滚过的内容）。
	bar := scene.Flex(scene.Horizontal, iconListGap).SetWidth(w).
		SetCrossAlign(scene.CrossCenter)
	bar.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	bar.SetPadding(geom.InLTRB(0, 0, 0, iconListBarPad))
	// HitOpaque：工具栏白底遮住滚动内容时同时阻断指针穿透（防悬停/点击
	// 落到后面被遮住的图标项触发重绘穿透到标签前）。
	bar.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "gallery-bar"})
	bar.Add(segNode)
	bar.Add(searchNode)
	return bar
}

func iconListThemeMatch(filter int, th widgets.IconTheme) bool {
	switch filter {
	case 1:
		return th == widgets.IconOutlined
	case 2:
		return th == widgets.IconFilled
	case 3:
		return th == widgets.IconTwoTone
	}
	return true
}

func iconListHitLabel(th widgets.IconTheme) string {
	switch th {
	case widgets.IconFilled:
		return "icon-filled"
	case widgets.IconTwoTone:
		return "icon-twotone"
	default:
		return "icon-outlined"
	}
}

func (g *iconList) tile(ref widgets.IconRef, comp string) *iconListTile {
	if t := g.tiles[comp]; t != nil {
		return t
	}
	t := &iconListTile{
		ref:    ref,
		comp:   comp,
		label:  iconListHitLabel(ref.Theme),
		parent: g,
	}
	g.tiles[comp] = t
	return t
}

func (g *iconList) resetHover() {
	for _, t := range g.tiles {
		if t.ctrl != nil {
			t.ctrl.Stop()
			t.ctrl.SetValue(0)
			t.MarkDirty()
		}
	}
}

// iconListTile 是「图标列表」的单个 100px 项（hover 过渡 + 点击复制 + Copied! 覆层）。
type iconListTile struct {
	ui.Base
	ref    widgets.IconRef
	comp   string
	label  string
	parent *iconList
	ctrl   *ui.Controller
}

func (t *iconListTile) tileWidth() float32 {
	if t.parent != nil {
		return t.parent.itemWidth()
	}
	return 136
}

func (t *iconListTile) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(t)
	th := ctx.ThemeOr()
	if t.ctrl == nil {
		// 官方 CSS `transition: all 300ms ease-in-out`（CSS 关键字曲线）。
		t.ctrl = ui.NewController(th.Motion.Slow, theme.CubicBezier(0.42, 0, 0.58, 1))
	}
	tw := t.tileWidth()
	copied := t.parent != nil && t.parent.copied == t.comp
	tile := scene.Flex(scene.Vertical, 0).
		SetWidth(tw).SetHeight(iconListItemH).
		SetCrossAlign(scene.CrossCenter).SetMainAlign(scene.MainCenter)
	tile.SetHit(scene.HitSpec{
		Behavior: scene.HitOpaque, Label: t.label, Cursor: scene.CursorPointer,
	})
	// 跨重建稳定身份：hover 差分按 Key 认"同一控件换节点"，避免逐帧重建
	// 被误判成 Enter/Leave 反复重置过渡动画。
	tile.SetKey("icon-list-tile:" + t.comp)
	if copied {
		// 官方 ::after：铺满 100px 项的主色覆层，Copied! 横纵居中（line-height:100px）。
		tile.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary), Radius: th.Radius.SM})
		font := ui.FontOf(th, 14)
		lay := text.LayoutText("Copied!", font, text.Options{
			MaxWidth: tw, Align: text.AlignCenter, LineHeight: th.Font.LineHeight,
		})
		txt := scene.Text(scene.TextSpec{
			Src: "Copied!", Layout: lay, Color: th.Color.OnPrimary,
			MaxWidth: tw, LayoutW: tw, LayoutFont: font,
		})
		txt.SetHit(scene.HitSpec{Label: "icon-copied"})
		tile.Add(txt)
		t.attachInput(ctx, tile)
		return tile
	}

	p := t.ctrl.Value()
	hoverBg := th.Color.Primary
	if t.ref.Theme == widgets.IconTwoTone {
		hoverBg = geom.Hex(0x8ecafe) // 官方 .TwoTone:hover background-color
	}
	fg := geom.Hex(0x555555).Lerp(geom.Hex(0xffffff), p)
	bg := hoverBg.WithAlpha(uint8(p*255 + 0.5))
	tile.SetBox(scene.BoxSpec{Fill: scene.Solid(bg), Radius: th.Radius.SM})

	ic := ctx.Build(&widgets.Icon{
		Name: t.ref.Name, Theme: t.ref.Theme, Size: iconListIconSize,
		Color: fg, HitLabel: "icon-glyph",
	})
	ic.SetMargin(geom.InLTRB(0, iconListIconGapY, 0, iconListIconGapY))
	if p > 0 {
		s := 1 + 0.3*p // 官方 hover .anticon scale(1.3)
		ic.SetTransform(geom.Scale(s, s))
	}
	tile.Add(ic)

	// 官方组件名：等宽字体、居中、单行；节点盒宽 = 可用宽（居中排版而非左齐）。
	font := ui.FontOf(th, 12).WithFamily("Consolas")
	nameMaxW := tw - 8
	if nameMaxW < 24 {
		nameMaxW = 24
	}
	lay := text.LayoutText(t.comp, font, text.Options{
		MaxWidth: nameMaxW, MaxLines: 1, Ellipsis: "…", Align: text.AlignCenter,
		LineHeight: th.Font.LineHeight,
	})
	nameNode := scene.Text(scene.TextSpec{
		Src: t.comp, Layout: lay, Color: fg,
		MaxWidth: nameMaxW, MaxLines: 1, Ellipsis: "…", LayoutW: nameMaxW, LayoutFont: font,
	})
	nameNode.SetHit(scene.HitSpec{Label: "icon-name"})
	tile.Add(nameNode)

	t.attachInput(ctx, tile)
	if t.ctrl.Animating() && ctx.Ticker != nil {
		ctrl := t.ctrl
		tkctx := ctx
		tkctx.Ticker(t, func(now time.Duration) {
			ctrl.Step(now)
			t.MarkDirty()
			if !ctrl.Animating() && tkctx.Ticker != nil {
				tkctx.Ticker(t, nil)
			}
		})
	}
	return tile
}

func (t *iconListTile) attachInput(ctx *ui.BuildContext, node *scene.Node) {
	if ctx == nil || ctx.Input == nil {
		return
	}
	ctx.Input.Set(node, input.Handler{
		Enter: func(*input.PointerEvent) { t.setHover(ctx, true) },
		Leave: func(*input.PointerEvent) { t.setHover(ctx, false) },
		Pointer: func(ev *input.PointerEvent) bool {
			if ev != nil && ev.Up() {
				t.click()
				return true
			}
			return false
		},
	})
}

func (t *iconListTile) setHover(ctx *ui.BuildContext, on bool) {
	if t.ctrl == nil {
		return
	}
	now := ui.Now(ctx)
	if on {
		t.ctrl.Forward(now)
	} else {
		t.ctrl.Reverse(now)
	}
	t.MarkDirty()
}

func (t *iconListTile) click() {
	g := t.parent
	if g == nil {
		return
	}
	// 占位「点击图标可复制代码」：复制组件 JSX 代码到宿主剪贴板。
	windows.NewClipboard().WriteText("<" + t.comp + " />")
	prev := g.copied
	g.copied = t.comp
	if prev != "" && prev != t.comp {
		if pt := g.tiles[prev]; pt != nil {
			pt.MarkDirty()
		}
	}
	g.copyStart = 0 // 重新点击从下一帧重新计 2s
	t.MarkDirty()
	if g.copied == t.comp {
		g.MarkDirty()
	}
}
