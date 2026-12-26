// Package widgets 的 P1 基础与布局组件。
//
// 组件只做三件事：读主题 token、 newNode、把子节点递进来。
// 布局交给 scene 的约束系统，命中交给 input，像素交给 render——
// 组件里出现自己算坐标或自己填颜色的代码就是设计走样。
package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// buildChild 把可选的子组件变成节点。
func buildChild(ctx *ui.BuildContext, w ui.Widget) *scene.Node {
	if w == nil {
		return nil
	}
	return ctx.Build(w)
}

func buildChildren(ctx *ui.BuildContext, ws []ui.Widget) []*scene.Node {
	out := make([]*scene.Node, 0, len(ws))
	for _, w := range ws {
		if n := buildChild(ctx, w); n != nil {
			out = append(out, n)
		}
	}
	return out
}

// ── Divider ────────────────────────────────────────────────────────

// DividerOrientation 是带文字分隔线的标题位置（antd orientation；
// 官方旧别名 left/right 与 start/end 同值）。
type DividerOrientation uint8

const (
	// DividerOrientationCenter 标题居中（antd 默认）。
	DividerOrientationCenter DividerOrientation = iota
	// DividerOrientationStart 标题靠前（LTR 左侧）。
	DividerOrientationStart
	// DividerOrientationEnd 标题靠后（LTR 右侧）。
	DividerOrientationEnd
)

// DividerVariant 是分隔线线型（antd 5.20 variant）。
type DividerVariant uint8

const (
	// DividerVariantSolid 实线（默认）。
	DividerVariantSolid DividerVariant = iota
	// DividerVariantDashed 虚线（Chrome 1px 边框节奏 3 实/2 空）。
	DividerVariantDashed
	// DividerVariantDotted 点线（1 实/1 空）。
	DividerVariantDotted
)

// DividerSize 是水平分隔线的间距档位（antd 5.25 size）。
// Unset 与 Large 同形（官方 large 不生成类名，回退默认间距）。
type DividerSize uint8

const (
	// DividerSizeUnset 未设（默认间距）。
	DividerSizeUnset DividerSize = iota
	// DividerSizeSmall 8px。
	DividerSizeSmall
	// DividerSizeMiddle 16px。
	DividerSizeMiddle
	// DividerSizeLarge 与 Unset 同形（官方不生成类名）。
	DividerSizeLarge
)

// DividerTokens 是组件级 token 覆盖（antd Divider ComponentToken）。
type DividerTokens struct {
	// TextPaddingInline 是带文字标题的横向内距；0 = antd 默认 1em
	// （随标题字号：常规 16、plain 14）。
	TextPaddingInline float32
	// OrientationMargin 是 start/end 标题与最近边缘的距离占比；0 = 官方
	// 默认 0.05。官方语义：剩余宽（去掉标题后）按该占比分给近端线段。
	OrientationMargin float32
	// VerticalMarginInline 是竖直分隔线横向外边距；0 = 主题 Space.MD（8）。
	VerticalMarginInline float32
}

// dividerLineHeight 是 antd lineHeight token（22/14）的本地复算：标题行高
// 25.14（16px）/ 22（plain 14px），不改进全局主题行高。
const dividerLineHeight = 22.0 / 14.0

// Divider 是分隔线（antd 5.29.3 语义）。
//
// 水平形态是块级通栏（fillWidth：父级内容宽有界时铺满）；带文字时
// 线-标题-线，标题按 Orientation 分割剩余宽（center 等分、start/end
// 默认 5%/95%，显式 OrientationMargin 时近端线段归零并把间距交给标题）。
// 竖直形态 1px × 0.9em，横向外边距 8；置于 Row 中由使用方 CrossCenter。
type Divider struct {
	ui.Base
	// Vertical 为真时竖直（antd type="vertical"），默认水平。
	Vertical bool
	// Text 是带文字分隔线的标题（antd children；仅字符串，富 Node N/A；
	// 竖直形态不渲染，官方同语义）。
	Text string
	// Orientation 是标题位置；仅水平带文字生效。
	Orientation DividerOrientation
	// OrientationMargin 是标题与最近边缘的像素距离（antd orientationMargin
	// 数值形态）；nil = 未设（走 token 0.05 分割），仅 start/end 生效。
	OrientationMargin *float32
	// Plain 把标题改为普通文本样式（14/400，替代标题 16/500）。
	Plain bool
	// Variant 是线型；非 solid 时优先于 Dashed（官方 CSS 后序覆盖）。
	Variant DividerVariant
	// Dashed 为真时虚线（antd legacy dashed）。
	Dashed bool
	// Size 是水平间距档位：small 8 / middle 16 / Unset·Large 默认
	// （裸线 24、带文字 16）。
	Size DividerSize
	// Color 是线色覆盖；零值 = 主题 Color.Split。antd 通过 style
	// borderColor / 全局 colorSplit 定制线色（customize-style demo），
	// wg 无 CSS 与全局 token 入口，用本字段表达同一需求。
	Color geom.Color
	// Tokens 组件级 token 覆盖。
	Tokens *DividerTokens
}

// NewDivider 创建水平分隔线。
func NewDivider() *Divider { return &Divider{} }

// dividerPaint 把线型解析成描边画笔（Chrome 实测节奏：dashed 3/2、
// dotted 1/1；实线无 Dash）。
func dividerPaint(v DividerVariant, dashed bool, color geom.Color) render.Paint {
	p := render.Stroke(color, 1)
	style := DividerVariantSolid
	if v != DividerVariantSolid {
		style = v
	} else if dashed {
		style = DividerVariantDashed
	}
	switch style {
	case DividerVariantDashed:
		p = render.Dashed(color, 1, 3, 2)
	case DividerVariantDotted:
		p = render.Dashed(color, 1, 1, 1)
	}
	return p
}

// dividerLineNode 返回一条 1px 分隔线节点（主轴由父级约束/权重决定）。
// SetHairline：1px 线吸附设备像素行——分数坐标不吸附会被 AA 拆成两行各半，
// 浅色线与背景混、边缘发虚（与引擎 1px 边框同款语义）。
//
// 厚度契约（WPF SnapsToDevicePixels 厚度半边）：布局盒保持 1 DIP（antd
// 1px 语义，几何断言按 DIP），**绘制**按 scene.HairlineSize(1,S) 折算为
// 物理厚度 max(1,round(S)) 整像素行——线从盒顶（已吸附整像素）向下画满
// tDev 行；S=1 时与旧描边路径逐像素一致。
func dividerLineNode(horizontal bool, paint render.Paint, scale float32) *scene.Node {
	thickDP := scene.HairlineSize(1, scale)
	var n *scene.Node
	if len(paint.Dash) == 0 {
		fill := paint
		fill.Style = render.StyleFill
		fill.StrokeWidth = 0
		n = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			if horizontal {
				cv.FillRect(geom.RectXYWH(0, 0, sz.W, thickDP), fill)
			} else {
				cv.FillRect(geom.RectXYWH(0, 0, thickDP, sz.H), fill)
			}
		})
	} else {
		paint.StrokeWidth = thickDP
		n = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			if horizontal {
				cv.DrawLine(0, thickDP/2, sz.W, thickDP/2, paint)
			} else {
				cv.DrawLine(thickDP/2, 0, thickDP/2, sz.H, paint)
			}
		})
	}
	if horizontal {
		n.SetHeight(1)
	} else {
		n.SetWidth(1)
	}
	n.SetHairline(true)
	n.SetHit(scene.HitSpec{Label: "divider-line"})
	return n
}

// Build 实现 ui.Widget。
func (d *Divider) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	var tk DividerTokens
	if d.Tokens != nil {
		tk = *d.Tokens
	}
	lineColor := d.Color
	if lineColor == (geom.Color{}) {
		lineColor = th.Color.Split
	}
	paint := dividerPaint(d.Variant, d.Dashed, lineColor)
	lineScale := ctx.Media.Scale

	if d.Vertical {
		h := 0.9 * th.Font.SizeBase
		mx := tk.VerticalMarginInline
		if mx <= 0 {
			mx = th.Space.MD // 8
		}
		line := dividerLineNode(false, paint, lineScale)
		line.SetHeight(h)
		line.SetMargin(geom.InLTRB(mx, 0, mx, 0))
		line.SetHit(scene.HitSpec{Label: "divider"})
		return line
	}

	withText := d.Text != ""
	mt := th.Space.XXL // 裸线 24（antd marginLG）
	if withText {
		mt = th.Space.XL // 带文字 16（antd margin）
	}
	switch d.Size {
	case DividerSizeSmall:
		mt = th.Space.MD // 8
	case DividerSizeMiddle:
		mt = th.Space.XL // 16
	}

	if !withText {
		line := dividerLineNode(true, paint, lineScale)
		line.SetFillWidth(true)
		line.SetMargin(geom.InLTRB(0, mt, 0, mt))
		line.SetHit(scene.HitSpec{Label: "divider"})
		return line
	}

	// 标题样式：plain = 14/400，常规 = 16/500（antd colorTextHeading /
	// fontSizeLG / fontWeight 500）。
	size := th.Font.SizeLG
	weight := text.Medium
	if d.Plain {
		size = th.Font.SizeBase
		weight = text.Normal
	}
	font := text.DefaultFont(size).WithWeight(weight)
	layout := text.LayoutText(d.Text, font, text.Options{LineHeight: dividerLineHeight})

	pad := tk.TextPaddingInline
	if pad <= 0 {
		pad = size // 1em
	}
	startPad, endPad := pad, pad
	var startMargin, endMargin float32

	ratio := float32(0.05)
	if tk.OrientationMargin > 0 {
		ratio = tk.OrientationMargin
	}
	leftW, rightW := float32(1), float32(1)
	switch d.Orientation {
	case DividerOrientationStart:
		leftW, rightW = ratio, 1-ratio
	case DividerOrientationEnd:
		leftW, rightW = 1-ratio, ratio
	}
	// 显式 orientationMargin：近端线段归零、间距交给标题 margin，近端
	// padding 归零（官方 no-default-orientation-margin-* 语义）。
	if d.OrientationMargin != nil && d.Orientation != DividerOrientationCenter {
		switch d.Orientation {
		case DividerOrientationStart:
			leftW, rightW = 0, 1
			startMargin, startPad = *d.OrientationMargin, 0
		case DividerOrientationEnd:
			leftW, rightW = 1, 0
			endMargin, endPad = *d.OrientationMargin, 0
		}
	}

	row := scene.Flex(scene.Horizontal, 0)
	row.SetCrossAlign(scene.CrossCenter)
	row.SetFillWidth(true)
	row.SetMargin(geom.InLTRB(0, mt, 0, mt))

	left := dividerLineNode(true, paint, lineScale)
	// 线段 top margin 1 复刻官方 translateY(50%)：1px 线顶边=容器中线。
	left.SetMargin(geom.InLTRB(0, 1, 0, 0))
	if leftW > 0 {
		left.SetFlex(leftW, scene.FlexTight)
	}

	span := scene.Box(scene.BoxSpec{})
	span.SetPadding(geom.InLTRB(startPad, 0, endPad, 0))
	if startMargin != 0 || endMargin != 0 {
		span.SetMargin(geom.InLTRB(startMargin, 0, endMargin, 0))
	}
	span.Add(scene.Text(scene.TextSpec{Src: d.Text, Layout: layout, Color: th.Color.Text, LayoutFont: font}))
	span.SetHit(scene.HitSpec{Label: "divider-text"})

	right := dividerLineNode(true, paint, lineScale)
	right.SetMargin(geom.InLTRB(0, 1, 0, 0))
	if rightW > 0 {
		right.SetFlex(rightW, scene.FlexTight)
	}

	row.Add(left, span, right)
	row.SetHit(scene.HitSpec{Label: "divider"})
	return row
}

// ── Spacer / SizedBox ──────────────────────────────────────────────

// Spacer 占据固定空间，不绘制任何东西。
type Spacer struct {
	Width, Height float32
}

// Build 实现 ui.Widget。
func (s Spacer) Build(*ui.BuildContext) *scene.Node {
	return scene.Empty().SetSize2(s.Width, s.Height)
}

// SizedBox 给子组件一个固定尺寸。
type SizedBox struct {
	Width, Height float32
	Child         ui.Widget
}

// Build 实现 ui.Widget。
func (s SizedBox) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{})
	n.SetSize2(s.Width, s.Height)
	if child := buildChild(ctx, s.Child); child != nil {
		n.Add(child)
	}
	return n
}

// ── Padding ────────────────────────────────────────────────────────

// Padding 在子组件四周加内边距。
//
// 用 Box 而不是"手动 SetPosition(child, l, t)"：padding 必须参与
// intrinsic 尺寸计算，否则父级 Flex 会把带 padding 的子项当成没有边距。
type Padding struct {
	Insets geom.Insets
	Child  ui.Widget
}

// Build 实现 ui.Widget。
func (p Padding) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{})
	n.SetPadding(p.Insets)
	if child := buildChild(ctx, p.Child); child != nil {
		n.Add(child)
	}
	return n
}

// ── Row / Column ───────────────────────────────────────────────────

// Row 水平排列子组件。
type Row struct {
	Gap        float32
	Children   []ui.Widget
	MainAlign  scene.MainAlign
	CrossAlign scene.CrossAlign
}

// Build 实现 ui.Widget。
func (r Row) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Flex(scene.Horizontal, r.Gap, buildChildren(ctx, r.Children)...)
	n.SetMainAlign(r.MainAlign).SetCrossAlign(r.CrossAlign)
	return n
}

// Column 垂直排列子组件。
type Column struct {
	Gap        float32
	Children   []ui.Widget
	MainAlign  scene.MainAlign
	CrossAlign scene.CrossAlign
}

// Build 实现 ui.Widget。
func (c Column) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Flex(scene.Vertical, c.Gap, buildChildren(ctx, c.Children)...)
	n.SetMainAlign(c.MainAlign).SetCrossAlign(c.CrossAlign)
	return n
}

// ── Label ──────────────────────────────────────────────────────────

// Label 是一段静态文本。
type Label struct {
	Text string
	// Size <=0 时用主题 SizeBase。
	Size float32
	// Weight 字重（antd fontWeightStrong 等值组件表达）；零值 = Normal。
	Weight   text.Weight
	Color    geom.Color
	MaxWidth float32
	MaxLines int
	Ellipsis string
}

// Build 实现 ui.Widget。
func (l Label) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	size := l.Size
	if size <= 0 {
		size = th.Font.SizeBase
	}
	color := l.Color
	if color == (geom.Color{}) {
		color = th.Color.Text
	}
	font := text.DefaultFont(size)
	if l.Weight != 0 {
		font = font.WithWeight(l.Weight)
	}
	layout := text.LayoutText(l.Text, font, text.Options{
		MaxWidth: l.MaxWidth, MaxLines: l.MaxLines, Ellipsis: l.Ellipsis,
		LineHeight: th.Font.LineHeight,
	})
	tn := scene.Text(scene.TextSpec{
		Src: l.Text, Layout: layout, Color: color,
		LayoutFont: font, LayoutW: l.MaxWidth,
	})
	tn.SetHit(scene.HitSpec{Label: "label"})
	return tn
}

// ── TextView（可原地更新的文本） ────────────────────────────────────

// TextView 是可在原地更新文本的静态文本。
//
// Label 是值对象：改文本只能整页重建，每键回显会把整页 Build 一遍。
// TextView 持有场景节点，SetText 只改文本节点并标绘制脏（不重排），
// 适合输入回显、计数、状态文案这类高频变化。
//
// Width>0 时外层是固定宽框（超出省略）：原地更新成立的前提是"文本变化
// 不影响父级布局"。需要随内容伸缩的文本请用 Label。
type TextView struct {
	ui.Base
	Text     string
	Size     float32
	Color    geom.Color
	Width    float32 // >0 固定宽，超出省略
	Height   float32
	MaxLines int
	Ellipsis string

	node *scene.Node
	box  *scene.Node
	req  func()
	font text.Font
	opts text.Options
	// color 是 Build 时解析后的颜色（零值 Color 落主题 Text）。
	color geom.Color
}

// NewTextView 创建可原地更新的文本。
func NewTextView(s string) *TextView { return &TextView{Text: s} }

// SetText 原地换文本：只标绘制脏并请求一帧，不触发整页重建。
func (v *TextView) SetText(s string) {
	v.Text = s
	if v.node == nil {
		return
	}
	lay := text.LayoutText(s, v.font, v.opts)
	v.node.SetTextPaint(scene.TextSpec{Src: s, Layout: lay, Color: v.color})
	// 旧字形可能比新文本宽：标外层框（连带子树）重绘。
	if v.box != nil {
		v.box.MarkNeedsPaint()
	}
	if v.req != nil {
		v.req()
	}
}

// Build 实现 ui.Widget。
func (v *TextView) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	size := v.Size
	if size <= 0 {
		size = th.Font.SizeBase
	}
	color := v.Color
	if color == (geom.Color{}) {
		color = th.Color.Text
	}
	ell := v.Ellipsis
	if ell == "" {
		ell = "…"
	}
	font := text.DefaultFont(size)
	opts := text.Options{MaxWidth: v.Width, MaxLines: v.MaxLines, Ellipsis: ell}
	lay := text.LayoutText(v.Text, font, opts)
	t := scene.Text(scene.TextSpec{
		Src: v.Text, Layout: lay, Color: color, LayoutFont: font, LayoutW: v.Width,
	})
	box := scene.Box(scene.BoxSpec{})
	if v.Width > 0 {
		box.SetWidth(v.Width)
	}
	if v.Height > 0 {
		box.SetHeight(v.Height)
	}
	box.Add(t)
	// 定位锚：与 Label 同名（text/geometry 断言按 label 锚定位）。
	// TextView 此前无锚，审计 text 断言永远定位不到（实测）。
	box.SetHit(scene.HitSpec{Label: "label"})
	v.node, v.box, v.req = t, box, ctx.RequestFrame
	v.font, v.opts, v.color = font, opts, color
	return box
}

// ── Scroll ─────────────────────────────────────────────────────────

// Scroll 是带滚动条的滚动视口。宽高 <=0 时由父级约束决定（放进 Flex 要设 flex）。
//
// Axis = Horizontal/Vertical 是单轴滚动；Both 是双轴模式：纵向与横向各自
// 滚动，两条滚动条都钉在视口边缘（不随内容平移），内容宽 =
// max(视口宽, 内容自然宽)——窄视口不把内容压窄，由横向视口裁剪。
//
// Offset（纵向，单轴横向时即横向）/OffsetX（横向，仅 Both）跨重建保留；
// ShowScrollbar = nil 时内容溢出才显示滚动条。
type Scroll struct {
	controlBase
	Axis          scene.Axis
	Child         ui.Widget
	Width, Height float32
	// ShowScrollbar：nil = 内容溢出时自动显示；true 始终显示；false 永不显示。
	ShowScrollbar *bool
	// BarThickness 滚动条粗细（0 = 8）。
	BarThickness float32
	// Offset 是纵向滚动偏移（跨重建保留）；单轴横向模式下是横向偏移。
	Offset float32
	// OffsetX 是横向滚动偏移（仅 Both 模式，跨重建保留）。
	OffsetX float32
	// OnScroll 是偏移变更回调（滚轮/拖条/ScrollTo 统一漏斗之后调用）。
	// 供虚拟列表在滚动时重排可视窗口；回调内不要同步再调 ScrollTo
	// （同值早退，不会递归）。回调在 UI 线程同步执行。
	OnScroll func(offset float32)

	view  *scene.Node
	viewX *scene.Node
	bar   *Scrollbar
	barX  *Scrollbar
	// fixedItems 是本轮 Build 子内容期间登记的视口固定项（结算见 T2）。
	fixedItems []ui.FixedItem
	// fixedLayer 是固定项的绘制层（内容之上、滚动条之下）；无固定内容时为 nil。
	fixedLayer *scene.Node
	// scopedChild/stackNode 记录最近构建的子内容根与滚动栈（子槽位局部
	// 重建后按需把固定内容同步进固定层）。
	scopedChild *scene.Node
	stackNode   *scene.Node
	// fixedX/fixedPos 保存固定项的锚点与上次落位（跨重建以 Key 绑定）：
	// 官方 fixed 无 left（水平不跟随）；落位不变时不重复搬移，保住滚动 blit。
	fixedX   map[any]float32
	fixedPos map[any]geom.Point
	// req 是 Build 期的帧请求（ScrollTo 在事件/布局钩子里同步生效后申请下一帧）。
	req func()
}

// Build 实现 ui.Widget。
func (s *Scroll) Build(ctx *ui.BuildContext) *scene.Node {
	s.req = ctx.RequestFrame
	if s.Axis == scene.Both {
		return s.buildBoth(ctx)
	}
	vertical := s.Axis == scene.Vertical
	w, h := s.Width, s.Height
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}

	child := s.buildScopedChild(ctx)
	view := scene.Scroll(s.Axis, child)
	if w > 0 && h > 0 {
		view.SetSize2(w, h)
	}
	// 视口自身必须可命中：滚轮/空白区域的事件要经过这条路径；
	// 纯布局节点与文本默认不参与命中，不设它滚轮就永远收不到。
	view.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "scroll"})

	// 预测量内容尺寸（与 placeScroll 相同约束）：滚动条比例与偏移钳制要用。
	cs := scene.Unbounded()
	switch {
	case vertical && w > 0:
		cs = scene.NewConstraints(w, w, 0, scene.Inf)
	case !vertical && h > 0:
		cs = scene.NewConstraints(0, scene.Inf, h, h)
	}
	child.Layout(cs)
	content := child.Size()
	viewport, max := h, content.H-h
	if !vertical {
		viewport, max = w, content.W-w
	}
	if max < 0 {
		max = 0
	}
	if s.Offset < 0 {
		s.Offset = 0
	}
	if s.Offset > max {
		s.Offset = max
	}
	view.SetScrollOffset(s.Offset) // 布局后会按真实内容再钳一次

	thick := s.BarThickness
	if thick <= 0 {
		thick = scrollbarThickness
	}
	if s.bar == nil {
		s.bar = &Scrollbar{Axis: s.Axis}
	}
	bar := s.bar
	bar.Axis = s.Axis
	bar.Thickness = thick
	bar.Max = max
	bar.Viewport = viewport
	bar.Value = s.Offset
	if vertical {
		bar.Length = h - 2*scrollbarInset
	} else {
		bar.Length = w - 2*scrollbarInset
	}
	bar.OnChange = func(v float32) {
		s.Offset = v
		if s.view != nil {
			s.view.SetScrollOffset(v)
		}
		s.notifyScroll()
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
	}

	// 滚轮：按轴滚动；到边界返回 false，让外层滚动接手（嵌套滚动）。
	scrollBy := func(dy float32) bool {
		next := s.Offset + dy
		if next < 0 {
			next = 0
		}
		if next > bar.Max {
			next = bar.Max
		}
		if next == s.Offset {
			return false
		}
		s.Offset = next
		if s.view != nil {
			s.view.SetScrollOffset(next)
		}
		if s.bar != nil {
			// 高频滚动用 paint-only 挪滑块：SetValue（布局）会阻断滚动 blit。
			s.bar.SetValuePaint(next)
		}
		s.notifyScroll()
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
		return true
	}

	show := max > 0
	if s.ShowScrollbar != nil {
		show = *s.ShowScrollbar
	}
	s.view = view
	if !show && len(s.fixedItems) == 0 {
		s.fixedLayer = nil
		s.registerLayoutHook(ctx)
		if ctx.Input != nil {
			ctx.Input.Set(view, input.Handler{Wheel: func(ev *input.WheelEvent) bool {
				step := ev.Delta.Y
				if !vertical {
					step = ev.Delta.X
				}
				if step == 0 {
					return false
				}
				return scrollBy(step)
			}})
		}
		return view
	}

	stack := scene.Stack()
	if w > 0 && h > 0 {
		stack.SetSize2(w, h)
	}
	s.stackNode = stack
	view.SetPositionKeepSize(true)
	view.SetStackPosition(geom.Pt(0, 0))
	stack.Add(view)
	if layer := s.buildFixedLayer(); layer != nil {
		stack.Add(layer)
	}

	// 滚动条节点按显隐决定是否构建：固定层存在（show=false）时曾无条件
	// 挂入 barNode，示例舞台右侧出现"假滚动条"（FloatButton 真窗反馈）。
	if show {
		barNode := ctx.Build(bar)
		barNode.SetPositionKeepSize(true)
		barNode.SetScrollBar(true) // 纯滚动帧判定：滑块移动不算"其它脏源"
		if vertical {
			barNode.SetStackPosition(geom.Pt(w-thick-scrollbarInset, scrollbarInset))
		} else {
			barNode.SetStackPosition(geom.Pt(scrollbarInset, h-thick-scrollbarInset))
		}
		stack.Add(barNode)
	}

	if ctx.Input != nil {
		ctx.Input.Set(stack, input.Handler{Wheel: func(ev *input.WheelEvent) bool {
			step := ev.Delta.Y
			if !vertical {
				step = ev.Delta.X
			}
			if step == 0 {
				return false
			}
			return scrollBy(step)
		}})
	}
	s.registerLayoutHook(ctx)
	return stack
}

// Bar 返回纵向/横向滚动条实例（Both 模式下各自独立；未创建时为 nil）。
// 诊断与测试用：Max/Value 反映当前溢出量与偏移。
func (s *Scroll) Bar() (vertical, horizontal *Scrollbar) { return s.bar, s.barX }

// notifyScroll 在偏移真正变化后通知虚拟列表等订阅方。
func (s *Scroll) notifyScroll() {
	if s.OnScroll != nil {
		s.OnScroll(s.Offset)
	}
}

// ScrollTo 把纵向偏移设到 offset 并立即生效（钳制到当前量程）。
//
// 与滚轮/拖条同一条 SetScrollOffset 路径：只重摆滚动内容、滑块 paint-only，
// 不产生布局脏（纯滚动 blit 不受影响）。供滚动作用域（Anchor 等）驱动。
func (s *Scroll) ScrollTo(offset float32) {
	max := float32(0)
	if s.bar != nil {
		max = s.bar.Max
	}
	if offset < 0 {
		offset = 0
	}
	if offset > max {
		offset = max
	}
	if offset == s.Offset {
		return
	}
	s.Offset = offset
	if s.view != nil {
		s.view.SetScrollOffset(offset)
	}
	s.notifyScroll()
	if s.bar != nil {
		s.bar.SetValuePaint(offset)
	}
	if s.req != nil {
		s.req()
	}
}

// buildBoth 双轴滚动：横向视口在外、纵向视口在内（scene.Scroll 是单轴的，
// 两轴 = 嵌套），两条滚动条是 Stack 兄弟节点、钉在视口边缘——不随内容
// 平移，横向滚动时纵向条不会跟着滑出视野。
//
// 内容宽撑到 max(视口宽, 自然宽)：纵向视口的紧约束是"内容宽=视口宽"，
// 窄视口下会把内容压窄；先按自然宽把纵向视口撑宽，横向裁剪交给外层。
func (s *Scroll) buildBoth(ctx *ui.BuildContext) *scene.Node {
	w, h := s.Width, s.Height
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}

	child := s.buildScopedChild(ctx)
	// 预测量：全无界拿自然宽 → 内容宽 = max(视口宽, 自然宽)，再按内容宽
	// 紧约束测内容高（与 placeScroll 的纵向约束一致，条的比例才对得上）。
	nat := child.Layout(scene.Unbounded())
	contentW := nat.W
	if w > contentW {
		contentW = w
	}
	child.Layout(scene.NewConstraints(contentW, contentW, 0, scene.Inf))
	content := child.Size()

	viewV := scene.Scroll(scene.Vertical, child)
	if contentW > 0 {
		viewV.SetWidth(contentW)
	}
	if h > 0 {
		viewV.SetHeight(h)
	}
	viewV.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "scroll-both-v"})
	viewH := scene.Scroll(scene.Horizontal, viewV)
	if w > 0 {
		viewH.SetWidth(w)
	}
	if h > 0 {
		viewH.SetHeight(h)
	}
	viewH.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "scroll-both"})

	viewport, maxV := h, content.H-h
	if maxV < 0 {
		maxV = 0
	}
	maxH := contentW - w
	if maxH < 0 {
		maxH = 0
	}
	if s.Offset < 0 {
		s.Offset = 0
	}
	if s.OffsetX < 0 {
		s.OffsetX = 0
	}
	viewV.SetScrollOffset(s.Offset) // 布局后会按真实内容再钳一次
	viewH.SetScrollOffset(s.OffsetX)

	thick := s.BarThickness
	if thick <= 0 {
		thick = scrollbarThickness
	}
	if s.bar == nil {
		s.bar = &Scrollbar{Axis: scene.Vertical}
	}
	if s.barX == nil {
		s.barX = &Scrollbar{Axis: scene.Horizontal}
	}
	barV, barH := s.bar, s.barX
	barV.Thickness = thick
	barV.Max = maxV
	barV.Viewport = viewport
	barV.Value = s.Offset
	barV.Length = h - 2*scrollbarInset
	barV.OnChange = func(v float32) {
		s.Offset = v
		if s.view != nil {
			s.view.SetScrollOffset(v)
		}
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
	}
	barH.Thickness = thick
	barH.Max = maxH
	barH.Viewport = w
	barH.Value = s.OffsetX
	barH.Length = w - 2*scrollbarInset
	barH.OnChange = func(v float32) {
		s.OffsetX = v
		if s.viewX != nil {
			s.viewX.SetScrollOffset(v)
		}
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
	}
	s.view, s.viewX = viewV, viewH

	stack := scene.Stack()
	if w > 0 && h > 0 {
		stack.SetSize2(w, h)
	}
	s.stackNode = stack
	viewH.SetPositionKeepSize(true)
	viewH.SetStackPosition(geom.Pt(0, 0))
	stack.Add(viewH)
	if layer := s.buildFixedLayer(); layer != nil {
		stack.Add(layer)
	}

	// 条按轴各自决定显隐（ShowScrollbar 作用于两轴）。
	build := func(bar *Scrollbar, max, length float32, pos geom.Point) {
		if !showBar(s.ShowScrollbar, max) || length <= 0 {
			return
		}
		node := ctx.Build(bar)
		node.SetPositionKeepSize(true)
		node.SetScrollBar(true) // 纯滚动帧判定：滑块移动不算"其它脏源"
		node.SetStackPosition(pos)
		stack.Add(node)
	}
	build(barV, maxV, barV.Length, geom.Pt(w-thick-scrollbarInset, scrollbarInset))
	build(barH, maxH, barH.Length, geom.Pt(scrollbarInset, h-thick-scrollbarInset))

	if ctx.Input != nil {
		ctx.Input.Set(stack, input.Handler{Wheel: func(ev *input.WheelEvent) bool {
			consumed := false
			// 任一轴动了就算消费；两轴都到边界才交给外层滚动。量程读
			// bar.Max（布局后 syncExtents 刷新），不能用 Build 期闭包快照。
			if ev.Delta.Y != 0 && scrollClamped(&s.Offset, ev.Delta.Y, barV.Max) {
				viewV.SetScrollOffset(s.Offset)
				barV.SetValue(s.Offset)
				consumed = true
			}
			if ev.Delta.X != 0 && scrollClamped(&s.OffsetX, ev.Delta.X, barH.Max) {
				viewH.SetScrollOffset(s.OffsetX)
				barH.SetValue(s.OffsetX)
				consumed = true
			}
			if consumed && ctx.RequestFrame != nil {
				ctx.RequestFrame()
			}
			return consumed
		}})
	}
	s.registerLayoutHook(ctx)
	return stack
}

// showBar 单轴显隐判定：nil = 溢出才显示。
func showBar(flag *bool, max float32) bool {
	if flag != nil {
		return *flag
	}
	return max > 0
}

// scrollClamped 把 *v 加 dy 后钳到 [0,max]，有变化才返回 true。
func scrollClamped(v *float32, dy, max float32) bool {
	next := *v + dy
	if next < 0 {
		next = 0
	}
	if next > max {
		next = max
	}
	if next == *v {
		return false
	}
	*v = next
	return true
}
