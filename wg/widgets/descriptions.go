package widgets

// ── Descriptions 描述列表（antd 5.29.3 对齐重写）──────────────────
//
// 官方结构：header(title/extra) + view(table)。行由 useRow 分组：
// span 累计到 column 换行（超出截断）、span='filled' 断行、未满行末项
// 拉伸补满。无边框 table-layout:fixed 等列（label+冒号+content 单格
// Flex）；带边框 table-layout:auto 两格（label 底色格 + content 格），
// 外框/网格线 colorSplit、外圆角 8；行高一律内容驱动（换行/多行/
// Widget 自然撑高）。竖排 = 每逻辑行两物理行（label 行 + content 行）。
//
// 已知近似（见 alignment-cards/descriptions.md）：bordered 列宽按
// CSS 2.1 min/max 求解（极端收缩区间与 Chrome 非逐像素一致）；
// Widget 内容不参与列宽求解；响应式 span 对象与 styles/classNames
// 不支持；Item.Extra 是 wg 扩展（官方无 item 级 extra）。

import (
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// DescriptionItem 是描述项（antd items 项）。
type DescriptionItem struct {
	Label   string
	Content string
	// Widget 内容 Widget（antd children 任意节点；非空时优先于
	// Content 文本）。
	Widget ui.Widget
	// Span 跨列数（antd span：该项占的 column 格数，>=1；默认 1）。
	// 行尾超出 column 时截断（官方同语义）。
	Span int
	// Filled 等价 antd span='filled'：把当前项压入本行后立即断行，
	// 行尾拉伸让该项（或本行末项）补满剩余列。
	Filled bool
	// SpanScreens 响应式 span（antd span: Record<Breakpoint,number>）：
	// 键 "xs"/"sm"/"md"/"lg"/"xl"/"xxl"；Span>0 时优先。官方
	// matchScreen 语义：从当前视口断点向下找第一个已定义的键；
	// 全未命中按 1。
	SpanScreens map[string]int
	// Extra 操作区（wg 扩展：官方无 item 级 extra，该项 content
	// 右侧追加 Widget）。
	Extra ui.Widget
}

// DescriptionsSize 是描述列表尺寸（antd size）。
type DescriptionsSize uint8

const (
	// DescSizeDefault 默认档（bordered 内距 16/24；plain 行底距 16）。
	DescSizeDefault DescriptionsSize = iota
	// DescSizeMiddle 中号（bordered 12/24；plain 行底距 12）。
	DescSizeMiddle
	// DescSizeSmall 小号（bordered 8/16；plain 行底距 8）。
	DescSizeSmall
)

// descLineRatio 是 antd 正文行盒比（14 × 1.5714 = 22px）。
const descLineRatio = 22.0 / 14.0

// descTitleMarginBottom 是标题区底距（antd fontSizeSM×lineHeightSM=20）。
const descTitleMarginBottom = 20

// DescriptionsTokens 是组件级 token 覆盖（antd Descriptions
// ComponentToken，对应 ConfigProvider theme.components.Descriptions）。
// nil 字段 = 主题/尺寸默认；extraColor 无对应（Extra 是任意 Widget，
// 颜色由控件自理，与官方"任意节点由宿主着色"的边界一致）。
type DescriptionsTokens struct {
	// LabelBg bordered label 底色（官方默认 colorFillAlter）。
	LabelBg *geom.Color
	// LabelColor 无边框 label 字色（官方默认 colorTextTertiary）；
	// bordered 官方固定 colorTextSecondary，不受此 token 影响。
	LabelColor *geom.Color
	// TitleColor 标题字色（官方默认 colorText）。
	TitleColor *geom.Color
	// TitleMarginBottom 标题区底距（官方默认 20=fontSizeSM×lineHeightSM）。
	TitleMarginBottom *float32
	// ItemPaddingBottom 无边框行底距（默认档；middle/small 按官方尺寸
	// 规则优先，与官方 middle/small 覆盖在 base 之后的顺序一致）。
	ItemPaddingBottom *float32
	// ItemPaddingEnd 无边框行内右距（非行末格；官方默认 padding=16）。
	ItemPaddingEnd *float32
	// ColonMarginRight 冒号右距（官方默认 marginXS=8）。
	ColonMarginRight *float32
	// ColonMarginLeft 冒号左距（官方默认 marginXXS/2=2）。
	ColonMarginLeft *float32
	// ContentColor content 字色（官方默认 colorText，两种形态共用）。
	ContentColor *geom.Color
}

// Descriptions 是描述列表。
type Descriptions struct {
	ui.Base
	Title   string
	Items   []DescriptionItem
	Columns int // 每行组数（antd column；<=0 时按视口断点取默认）
	// ColumnScreens column 响应式覆盖（antd column:
	// Record<Breakpoint,number>）：键 "xs".."xxl"，叠加在官方默认映射
	// （md+→3、sm→2、xs→1）之上；Columns>0 时优先。
	ColumnScreens map[string]int
	// Tokens 组件级 token 覆盖（antd ConfigProvider
	// components.Descriptions）。
	Tokens   *DescriptionsTokens
	Bordered bool
	// Vertical 竖排布局（antd layout="vertical"）：每逻辑行物化为
	// label 行 + content 行，仍按 column 分列。
	Vertical bool
	// Size 尺寸（默认/中/小三档；改内距，行高随内容）。
	Size DescriptionsSize
	// Extra 全局操作区（antd extra：标题行右侧 Widget）。
	Extra ui.Widget
	// Width 总宽（官方 width:100%；wg 由容器驱动，默认 560）。
	Width float32
	// Colon 冒号开关（antd colon，默认 true）：仅无边框形态显示；
	// 带边框（含竖排带边框）官方隐藏冒号。nil = 默认显示。
	Colon *bool
}

// NewDescriptions 创建描述列表（Columns 零值 = 官方响应式默认列）。
func NewDescriptions(items []DescriptionItem) *Descriptions {
	return &Descriptions{Items: items}
}

// descColonOn 解析冒号开关（antd colon 默认 true）。
func (d *Descriptions) descColonOn() bool {
	return d.Colon == nil || *d.Colon
}

// descBands 是 antd 断点下限（responsiveMap：xs<576、sm≥576、md≥768、
// lg≥992、xl≥1200、xxl≥1600），由大到小。
var descBands = []struct {
	Key string
	Min float32
}{
	{"xxl", 1600}, {"xl", 1200}, {"lg", 992}, {"md", 768}, {"sm", 576}, {"xs", 0},
}

// descBand 返回视口宽所在的断点键（antd 最大命中断点）。
func descBand(w float32) string {
	for _, b := range descBands {
		if w >= b.Min {
			return b.Key
		}
	}
	return "xs"
}

// descScreenValue 在断点覆盖表里取值（antd matchScreen：从当前断点向
// 下找第一个已定义的键；未命中 ok=false）。
func descScreenValue(m map[string]int, w float32) (int, bool) {
	if len(m) == 0 {
		return 0, false
	}
	for _, b := range descBands {
		if w < b.Min {
			continue
		}
		if v, ok := m[b.Key]; ok {
			return v, true
		}
	}
	return 0, false
}

// descCols 返回生效 column：显式值、断点覆盖或官方响应式默认
// （DEFAULT_COLUMN_MAP：≥768→3、≥576→2、其余 1，按视口宽）。
func (d *Descriptions) descCols(w float32) int {
	if d.Columns > 0 {
		return d.Columns
	}
	band := descBand(w)
	if v, ok := d.ColumnScreens[band]; ok && v > 0 {
		return v
	}
	switch band {
	case "xs":
		return 1
	case "sm":
		return 2
	default:
		return 3
	}
}

// descStyle 是本轮生效的样式值（主题默认 + 尺寸 + 组件 token 覆盖）。
type descStyle struct {
	titleMB     float32
	padY, padX  float32 // bordered 内距
	plainBottom float32 // plain 行底距（非末行）
	plainEnd    float32 // plain 行内右距（非行末格）
	colonL      float32
	colonR      float32
	labelBg     geom.Color // bordered label 底
	labelPlain  geom.Color // plain label 字
	labelMark   geom.Color // bordered label 字（固定 colorTextSecondary）
	content     geom.Color
	title       geom.Color
}

// descStyleOf 折算样式：尺寸决定内距（官方 16/24·12/24·8/16；plain
// 底距 16/12/8），token 覆盖官方 prepareComponentToken 的 9 项可表达值。
func (d *Descriptions) descStyleOf(th *theme.Data) descStyle {
	st := descStyle{
		titleMB: descTitleMarginBottom, plainEnd: th.Space.XL,
		colonL: th.Space.XS, colonR: th.Space.MD,
		labelBg: th.Color.FillAlter, labelPlain: th.Color.TextDescription,
		labelMark: th.Color.TextMuted, content: th.Color.Text, title: th.Color.Text,
	}
	switch d.Size {
	case DescSizeMiddle:
		st.padY, st.padX, st.plainBottom = th.Space.LG, th.Space.XXL, th.Space.LG
	case DescSizeSmall:
		st.padY, st.padX, st.plainBottom = th.Space.MD, th.Space.XL, th.Space.MD
	default:
		st.padY, st.padX, st.plainBottom = th.Space.XL, th.Space.XXL, th.Space.XL
	}
	if t := d.Tokens; t != nil {
		if t.LabelBg != nil {
			st.labelBg = *t.LabelBg
		}
		if t.LabelColor != nil {
			st.labelPlain = *t.LabelColor
		}
		if t.TitleColor != nil {
			st.title = *t.TitleColor
		}
		if t.TitleMarginBottom != nil {
			st.titleMB = *t.TitleMarginBottom
		}
		// 官方 middle/small 规则在 base 之后：尺寸档优先于
		// itemPaddingBottom token，只有默认档吃 token。
		if t.ItemPaddingBottom != nil && d.Size == DescSizeDefault {
			st.plainBottom = *t.ItemPaddingBottom
		}
		if t.ItemPaddingEnd != nil {
			st.plainEnd = *t.ItemPaddingEnd
		}
		if t.ColonMarginLeft != nil {
			st.colonL = *t.ColonMarginLeft
		}
		if t.ColonMarginRight != nil {
			st.colonR = *t.ColonMarginRight
		}
		if t.ContentColor != nil {
			st.content = *t.ContentColor
		}
	}
	return st
}

// descItems 解析响应式 span（Span 显式优先；官方 matchScreen 语义），
// 无覆盖时直接返回原切片。
func (d *Descriptions) descItems(vw float32) []DescriptionItem {
	need := false
	for i := range d.Items {
		if d.Items[i].Span <= 0 && len(d.Items[i].SpanScreens) > 0 {
			need = true
			break
		}
	}
	if !need {
		return d.Items
	}
	items := make([]DescriptionItem, len(d.Items))
	copy(items, d.Items)
	for i := range items {
		if items[i].Span <= 0 {
			if v, ok := descScreenValue(items[i].SpanScreens, vw); ok {
				items[i].Span = v
			}
		}
	}
	return items
}

// Build 实现 ui.Widget。
func (d *Descriptions) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(d)
	th := ctx.ThemeOr()
	font := ui.FontOf(th, th.Font.SizeBase)
	vw := ctx.ViewportSize().W
	cols := d.descCols(vw)
	items := d.descItems(vw)
	st := d.descStyleOf(th)
	w := d.Width
	if w <= 0 {
		w = 560
	}

	col := scene.Flex(scene.Vertical, st.titleMB)
	col.SetWidth(w)
	col.SetHit(scene.HitSpec{Label: "descriptions"})

	if d.Title != "" || d.Extra != nil {
		col.Add(d.buildHeader(ctx, th, st, w))
	}
	if len(items) == 0 {
		return col
	}
	rows := descGroupRows(items, cols)
	if d.Vertical {
		col.Add(d.buildVertical(ctx, th, st, font, items, rows, cols, w))
	} else {
		col.Add(d.buildHorizontal(ctx, th, st, font, items, rows, cols, w))
	}
	return col
}

// buildHeader 构建标题区：title 16/24/600 + spacer + extra 右对齐，
// header 底距由样式（默认 20，token 可覆盖）。
func (d *Descriptions) buildHeader(ctx *ui.BuildContext, th *theme.Data, st descStyle, w float32) *scene.Node {
	row := scene.Flex(scene.Horizontal, 0)
	row.SetWidth(w)
	row.SetCrossAlign(scene.CrossCenter)
	if d.Title != "" {
		f := ui.FontOf(th, th.Font.SizeLG).WithWeight(text.SemiBold)
		tl := text.LayoutText(d.Title, f, text.Options{LineHeight: th.Font.LineHeight})
		title := scene.Text(scene.TextSpec{Src: d.Title, Layout: tl, Color: st.title})
		title.SetHit(scene.HitSpec{Label: "descriptions-title"})
		row.Add(title)
	}
	if d.Extra != nil {
		row.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
		ew := scene.Box(scene.BoxSpec{})
		ew.SetHit(scene.HitSpec{Label: "desc-extra"})
		ew.Add(ctx.Build(d.Extra))
		row.Add(ew)
	}
	return row
}

// descTextNode 构建 14px 桌面正文文本节点（行盒 22，antd 同值）。
//
// 文本外面包一层横向 Flex：Flex 主轴的 flex-0 子项拿到无界约束，文本
// 始终按 maxW 预算排版且不被窄格二次折行（行高倍数由引擎重排通道保留，
// 见 scene.desiredText 的反推逻辑）。
func descTextNode(src string, f text.Font, color geom.Color, maxW float32) *scene.Node {
	l := text.LayoutText(src, f, text.Options{MaxWidth: maxW, LineHeight: descLineRatio})
	t := scene.Text(scene.TextSpec{Src: src, Layout: l, Color: color})
	row := scene.Flex(scene.Horizontal, 0)
	row.Add(t)
	return row
}

// ── 横向（默认布局）────────────────────────────────────────────────

func (d *Descriptions) buildHorizontal(ctx *ui.BuildContext, th *theme.Data, st descStyle, font text.Font,
	items []DescriptionItem, rows [][]descSpanItem, cols int, w float32) *scene.Node {

	if d.Bordered {
		return d.buildBordered(ctx, th, st, font, items, rows, cols, w, false)
	}
	// 无边框：table-layout:fixed 等列；格 pad 顶/左 1、右 plainEnd
	//（行末 0）、底 plainBottom（末行 0）；label+冒号+content 单格 Flex。
	view := scene.Flex(scene.Vertical, 0)
	view.SetWidth(w)
	colonShown := d.descColonOn()
	colonW := text.Measure(":", font).W
	for ri, row := range rows {
		lastRow := ri == len(rows)-1
		line := scene.Flex(scene.Horizontal, 0)
		line.SetWidth(w)
		line.SetCrossAlign(scene.CrossStretch)
		var x float32
		for ci, s := range row {
			it := &items[s.Index]
			lastCell := ci == len(row)-1
			cw := w * float32(s.Span) / float32(cols)
			if lastCell {
				cw = w - x
			}
			x += cw
			rightPad := st.plainEnd
			if lastCell {
				rightPad = 0
			}
			bottom := st.plainBottom
			if lastRow {
				bottom = 0
			}
			inner := cw - 1 - rightPad // UA 顶/左 1px 内距照录
			cell := scene.Box(scene.BoxSpec{})
			cell.SetWidth(cw)
			cell.SetPadding(geom.InLTRB(1, 1, rightPad, bottom))
			cell.SetHit(scene.HitSpec{Label: "desc-label"})
			cellRow := scene.Flex(scene.Horizontal, 0)
			cellRow.SetFillWidth(true)
			var labelW, reserved float32
			if it.Label != "" {
				// 标签不换行（官方 flex 子项在等列下按可用宽收缩；中文短
				// 标签实测单行），budget 保留 content 至少 1em。
				ll := text.LayoutText(it.Label, font, text.Options{LineHeight: descLineRatio, MaxWidth: inner - th.Font.SizeBase})
				labelW = ll.Size.W
				cellRow.Add(descTextNode(it.Label, font, st.labelPlain, inner-th.Font.SizeBase))
				reserved = st.colonL + st.colonR // 冒号左距 + content 前右距
				// 官方 item-no-colon 只把 ::after 字形置空，左距与右距仍在：
				// 冒号关也保留占位。
				var cn *scene.Node
				if colonShown {
					reserved += colonW
					cn = descTextNode(":", font, st.labelPlain, 0)
				} else {
					cn = scene.Box(scene.BoxSpec{})
				}
				cn.SetMargin(geom.InLTRB(st.colonL, 0, 0, 0))
				cellRow.Add(cn)
			}
			contentAvail := inner - labelW - reserved
			if contentAvail < th.Font.SizeBase {
				contentAvail = th.Font.SizeBase
			}
			body := scene.Box(scene.BoxSpec{})
			body.SetFlex(1, scene.FlexTight)
			body.SetHit(scene.HitSpec{Label: "desc-value"})
			if it.Label != "" {
				body.SetMargin(geom.InLTRB(st.colonR, 0, 0, 0))
			}
			if it.Widget != nil {
				body.Add(ctx.Build(it.Widget))
			} else if it.Content != "" {
				body.Add(descTextNode(it.Content, font, st.content, contentAvail))
			}
			cellRow.Add(body)
			if it.Extra != nil {
				ew := scene.Box(scene.BoxSpec{})
				ew.SetHit(scene.HitSpec{Label: "desc-extra"})
				ew.SetMargin(geom.InLTRB(th.Space.MD, 0, 0, 0))
				ew.Add(ctx.Build(it.Extra))
				cellRow.Add(ew)
			}
			cell.Add(cellRow)
			line.Add(cell)
		}
		view.Add(line)
	}
	return view
}

// ── 竖排 ───────────────────────────────────────────────────────────

func (d *Descriptions) buildVertical(ctx *ui.BuildContext, th *theme.Data, st descStyle, font text.Font,
	items []DescriptionItem, rows [][]descSpanItem, cols int, w float32) *scene.Node {

	if d.Bordered {
		return d.buildBordered(ctx, th, st, font, items, rows, cols, w, true)
	}
	// 无边框竖排：每逻辑行两物理行（label 行 th + content 行 td），
	// 冒号可见（官方竖排无边框同样渲染 ::after ":"）。
	view := scene.Flex(scene.Vertical, 0)
	view.SetWidth(w)
	colonShown := d.descColonOn()
	colonW := text.Measure(":", font).W
	for ri, row := range rows {
		lastRow := ri == len(rows)-1
		for pass := 0; pass < 2; pass++ {
			line := scene.Flex(scene.Horizontal, 0)
			line.SetWidth(w)
			line.SetCrossAlign(scene.CrossStretch)
			var x float32
			for ci, s := range row {
				it := &items[s.Index]
				lastCell := ci == len(row)-1
				cw := w * float32(s.Span) / float32(cols)
				if lastCell {
					cw = w - x
				}
				x += cw
				rightPad := st.plainEnd
				if lastCell {
					rightPad = 0
				}
				bottom := st.plainBottom
				if pass == 1 && lastRow {
					bottom = 0
				}
				inner := cw - 1 - rightPad
				cell := scene.Box(scene.BoxSpec{})
				cell.SetWidth(cw)
				cell.SetPadding(geom.InLTRB(1, 1, rightPad, bottom))
				if pass == 0 {
					cell.SetHit(scene.HitSpec{Label: "desc-label"})
					r := scene.Flex(scene.Horizontal, 0)
					if it.Label != "" {
						budget := inner - st.colonL - st.colonR
						if colonShown {
							budget -= colonW
						}
						lt := descTextNode(it.Label, font, st.labelPlain, budget)
						r.Add(lt)
						if colonShown {
							cn := descTextNode(":", font, st.labelPlain, 0)
							cn.SetMargin(geom.InLTRB(st.colonL, 0, 0, 0))
							r.Add(cn)
						}
					}
					cell.Add(r)
				} else {
					cell.SetHit(scene.HitSpec{Label: "desc-value"})
					if it.Widget != nil {
						cell.Add(ctx.Build(it.Widget))
					} else if it.Content != "" {
						cell.Add(descTextNode(it.Content, font, st.content, inner))
					}
					if it.Extra != nil {
						ew := scene.Box(scene.BoxSpec{})
						ew.SetHit(scene.HitSpec{Label: "desc-extra"})
						ew.SetMargin(geom.InLTRB(0, th.Space.SM, 0, 0))
						ew.Add(ctx.Build(it.Extra))
						cell.Add(ew)
					}
				}
				line.Add(cell)
			}
			view.Add(line)
		}
	}
	return view
}

// ── 带边框（横排/竖排共用网格）──────────────────────────────────────

func (d *Descriptions) buildBordered(ctx *ui.BuildContext, th *theme.Data, st descStyle, font text.Font,
	items []DescriptionItem, rows [][]descSpanItem, cols int, w float32, vertical bool) *scene.Node {
	padY, padX := st.padY, st.padX

	iw := w - 2 // 外框 border-box 内侧
	m := cols
	if !vertical {
		m = 2 * cols
	}
	var cells []descColCell
	if vertical {
		for _, row := range rows {
			g := 0
			for _, s := range row {
				it := &items[s.Index]
				lmin, lmax := descCellDemand(it.Label, font, padX)
				cmin, cmax := descCellDemand(it.Content, font, padX)
				cells = append(cells,
					descColCell{Start: g, Span: s.Span, Min: lmin, Max: lmax},
					descColCell{Start: g, Span: s.Span, Min: cmin, Max: cmax})
				g += s.Span
			}
		}
	} else {
		for _, row := range rows {
			g := 0
			for _, s := range row {
				it := &items[s.Index]
				lmin, lmax := descCellDemand(it.Label, font, padX)
				cmin, cmax := descCellDemand(it.Content, font, padX)
				cells = append(cells,
					descColCell{Start: 2 * g, Span: 1, Min: lmin, Max: lmax},
					descColCell{Start: 2*g + 1, Span: 2*s.Span - 1, Min: cmin, Max: cmax})
				g += s.Span
			}
		}
	}
	colW := descSolveColumns(m, cells, iw-float32(m-1))
	cellW := func(start, span int) float32 {
		var v float32
		for k := 0; k < span; k++ {
			v += colW[start+k]
		}
		return v + float32(span-1) // 吸收内部 1px 分隔线
	}

	sep := func() *scene.Node {
		return scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetWidth(1)
	}
	labelSpec := func(tl, bl bool) scene.BoxSpec {
		s := scene.BoxSpec{Fill: scene.Solid(st.labelBg)}
		if tl || bl {
			c := &scene.Corners{}
			if tl {
				c.TL = th.Radius.LG - 1 // 外框 1px 内侧圆角
			}
			if bl {
				c.BL = th.Radius.LG - 1
			}
			s.Corners = c
		}
		return s
	}
	labelText := func(src string, cellWidth float32) *scene.Node {
		maxW := cellWidth - 2*padX
		if maxW < th.Font.SizeBase {
			maxW = th.Font.SizeBase
		}
		return descTextNode(src, font, st.labelMark, maxW)
	}
	contentInto := func(cell *scene.Node, it *DescriptionItem, cellWidth float32) {
		if it.Widget != nil {
			cell.Add(ctx.Build(it.Widget))
		} else if it.Content != "" {
			maxW := cellWidth - 2*padX
			if maxW < th.Font.SizeBase {
				maxW = th.Font.SizeBase
			}
			cell.Add(descTextNode(it.Content, font, st.content, maxW))
		}
		if it.Extra != nil {
			ew := scene.Box(scene.BoxSpec{})
			ew.SetHit(scene.HitSpec{Label: "desc-extra"})
			ew.SetMargin(geom.InLTRB(0, th.Space.SM, 0, 0))
			ew.Add(ctx.Build(it.Extra))
			cell.Add(ew)
		}
	}

	view := scene.Flex(scene.Vertical, 0)
	view.SetWidth(iw)
	rowIndex := 0
	totalRows := len(rows)
	if vertical {
		totalRows = 2 * len(rows)
	}
	addRow := func(cellNodes []*scene.Node, last bool) {
		line := scene.Flex(scene.Horizontal, 0)
		line.SetWidth(iw)
		line.SetCrossAlign(scene.CrossStretch)
		for i, c := range cellNodes {
			line.Add(c)
			if i < len(cellNodes)-1 {
				line.Add(sep())
			}
		}
		view.Add(line)
		if !last {
			view.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(iw, 1))
		}
	}
	if vertical {
		for ri, row := range rows {
			for pass := 0; pass < 2; pass++ {
				var cellNodes []*scene.Node
				g := 0
				for _, s := range row {
					it := &items[s.Index]
					cw := cellW(g, s.Span)
					var cell *scene.Node
					if pass == 0 {
						cell = scene.Box(labelSpec(ri == 0 && g == 0, false))
						cell.SetHit(scene.HitSpec{Label: "desc-label"})
						if it.Label != "" {
							cell.Add(labelText(it.Label, cw))
						}
					} else {
						cell = scene.Box(scene.BoxSpec{})
						cell.SetHit(scene.HitSpec{Label: "desc-value"})
						contentInto(cell, it, cw)
					}
					cell.SetWidth(cw)
					cell.SetPadding(geom.InLTRB(padX, padY, padX, padY))
					cellNodes = append(cellNodes, cell)
					g += s.Span
				}
				rowIndex++
				addRow(cellNodes, rowIndex == totalRows)
			}
		}
	} else {
		for ri, row := range rows {
			var cellNodes []*scene.Node
			g := 0
			for _, s := range row {
				it := &items[s.Index]
				lw := cellW(2*g, 1)
				cw := cellW(2*g+1, 2*s.Span-1)
				lc := scene.Box(labelSpec(ri == 0 && g == 0, ri == len(rows)-1 && g == 0))
				lc.SetWidth(lw)
				lc.SetPadding(geom.InLTRB(padX, padY, padX, padY))
				lc.SetHit(scene.HitSpec{Label: "desc-label"})
				if it.Label != "" {
					lc.Add(labelText(it.Label, lw))
				}
				cc := scene.Box(scene.BoxSpec{})
				cc.SetWidth(cw)
				cc.SetPadding(geom.InLTRB(padX, padY, padX, padY))
				cc.SetHit(scene.HitSpec{Label: "desc-value"})
				contentInto(cc, it, cw)
				cellNodes = append(cellNodes, lc, cc)
				g += s.Span
			}
			addRow(cellNodes, ri == len(rows)-1)
		}
	}

	// 内容区给不透明容器底（官方 docs 容器即白/暗容器）：content 格
	// 才与 label 底（colorFillAlter 叠在容器上）形成官方表头/内容双色；
	// 否则在非白舞台上两者趋同。
	box := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Split, 1),
		Radius: th.Radius.LG,
	}, view)
	box.SetWidth(w)
	box.SetPadding(geom.InLTRB(1, 1, 1, 1))
	box.SetHit(scene.HitSpec{Label: "descriptions-view"})
	return box
}

// descCellDemand 估算单元格 min/max 宽（文字 min=最长不可断段、
// max=单行；空内容/Widget 记 0——Widget 不参与列宽求解，文档标注）。
func descCellDemand(s string, font text.Font, padX float32) (min, max float32) {
	if s == "" {
		return 0, 0
	}
	return descMinContent(s, font) + 2*padX,
		text.LayoutText(s, font, text.Options{}).Size.W + 2*padX
}

// descMinContent 估算 min-content 宽：西文按最长词、CJK 按单字
// （浏览器 min-content 语义的近似）。
func descMinContent(s string, f text.Font) float32 {
	var min float32
	for _, tok := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		var w float32
		cjk := false
		for _, r := range tok {
			if r >= 0x2E80 {
				cjk = true
				break
			}
		}
		if cjk {
			w = text.LayoutText(tok, f, text.Options{MaxWidth: 1}).Size.W
		} else {
			w = text.Measure(tok, f).W
		}
		if w > min {
			min = w
		}
	}
	return min
}
