package widgets

// ── Anchor 锚点导航（antd 5.29.3 对齐）────────────────────────────
//
// 官方语义（components/anchor）：
//   - items {href,title,children}：垂直方向支持嵌套，horizontal 忽略 children；
//   - 滚动监听：最近容器的视口内，区块顶 <= (targetOffset ?? offsetTop) + bounds
//     的候选中取 top 最大者；无候选 = 无高亮；
//   - 点击：先 onClick，再置高亮（getCurrentAnchor 决定显示），最后真实滚动
//     （450ms easeInOutCubic；动画期暂停滚动高亮同步）；
//   - affix 默认 true：整个 Anchor 用 Affix 包住（offsetTop 同时是高亮阈值）；
//   - 视觉：左轨 2px colorSplit、标题行 22px、link 内距 4/16（嵌套 2/16）、
//     active 主色 + 垂直墨条（2×标题高）/水平墨条（2px 贴底）。
//
// wg 落地：容器 = 最近 Scroll 祖先（BuildContext.Scroll）；区块几何由宿主经
// SectionTop(href) 提供（DOM getElementById 的等价，返回根坐标 y）。

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// AnchorItem 是锚项（antd AnchorItem：key 仅供 React 列表，wg 用 Href 作身份）。
type AnchorItem struct {
	// Href 是锚标识（官方 "#section" 形式）。
	Href string
	// Title 是显示文本。
	Title string
	// Children 是嵌套锚项（仅垂直方向；horizontal 忽略，同官方警告语义）。
	Children []AnchorItem
}

// AnchorDirection 是锚点方向（antd direction）。
type AnchorDirection uint8

const (
	// AnchorVertical 竖排（默认，带左轨与墨条）。
	AnchorVertical AnchorDirection = iota
	// AnchorHorizontal 横排（底部墨条与分割线）。
	AnchorHorizontal
)

// Anchor 是锚点导航。
type Anchor struct {
	controlBase
	Items     []AnchorItem
	Direction AnchorDirection
	// Affix 是否把整个 Anchor 包进 Affix（nil 同官方默认 true）。
	Affix *bool
	// OffsetTop 顶部阈值：既用于 Affix 固钉，也用于滚动高亮判定（0 默认）。
	OffsetTop float32
	// TargetOffset 是点击滚动的目标偏移；nil 时等于 OffsetTop（官方 undefined 语义）。
	TargetOffset *float32
	// Bounds 是高亮判定的提前量（官方默认 5；<=0 时按 5）。
	Bounds float32
	// ShowInkInFixed 对应官方 showInkInFixed；5.29.3 的 CSS 选择器笔误使其
	// 实际不生效（ink 恒显示），wg 复刻实测行为。
	ShowInkInFixed bool
	// GetCurrentAnchor 自定义显示高亮（参数是滚动/点击算出的 href；
	// OnChange 仍回报算出的 href，与官方注释一致）。
	GetCurrentAnchor func(activeHref string) string
	// OnChange 高亮变化回调（滚动监听与点击置高亮都会触发；同值不回调）。
	OnChange func(href string)
	// OnClick 锚项点击回调（先于滚动；与官方一致，回调不能阻止滚动）。
	OnClick func(href string)
	// SectionTop 返回区块顶边在根坐标系的 y（DOM getBoundingClientRect
	// 等价；布局落定后调用）。ok=false 表示区块不存在：不参与高亮与滚动。
	SectionTop func(href string) (top float32, ok bool)
	// Label 是内部命中标签前缀（默认 "anchor"；多实例测试/诊断用）。
	Label string

	// ── 运行时状态 ────────────────────────────────────────────────
	scope  ui.ScrollScope
	req    func()
	setAn  func(any, bool)
	ticker func(any, func(time.Duration))

	computed  string // 官方 activeLink（滚动/点击计算值）
	displayed string // GetCurrentAnchor 之后（高亮/ink 显示值）
	lastOff   float32
	inited    bool

	animating bool
	animFrom  float32
	animTo    float32
	animStart time.Duration // 帧时钟起点（首个动画帧锚定，Ticker 语义）
	animDur   time.Duration
	// animPending 表示起点待首个动画帧锚定（事件到首帧的延迟不产生跳变）。
	animPending bool
	// timeNow 是动画帧时钟（Build 时绑定 ui.Now(ctx)；nil 退回包级时基）。
	timeNow func() time.Duration

	affix   *Affix
	bodyRev int
	root    *scene.Node
	rail    *scene.Node
	ink     *scene.Node
	line    *scene.Node
	titles  []anchorTitleRef
	// lastInk 是 ink 相对父级内容原点的上次矩形（相同则不重复移动，
	// 保住纯滚动 blit）；lastRailH/lastLineW 同理。
	lastInk   geom.Rect
	lastRailH float32
	lastLineW float32
}

// anchorTitleRef 记录锚项标题节点（ink 几何与命中来源）。
type anchorTitleRef struct {
	href string
	node *scene.Node
}

// antdAnchorLineHeight 是 antd 标题行高（fontSize 14 × lineHeight 1.5714 = 22）。
const (
	antdAnchorTitleH  = float32(22)
	antdAnchorLineMul = 22.0 / 14.0
	antdAnchorScroll  = 450 * time.Millisecond
)

// NewAnchor 创建锚点导航。
func NewAnchor(items ...AnchorItem) *Anchor {
	return &Anchor{Items: items, Bounds: 5}
}

// ActiveHref 返回当前显示高亮（GetCurrentAnchor 之后的 href；wg 扩展）。
func (a *Anchor) ActiveHref() string { return a.displayed }

// anchorBody 把 Anchor 本体包成 Affix 的子组件（避免 Build 递归）。
type anchorBody struct {
	a   *Anchor
	rev int
}

func (b anchorBody) Build(ctx *ui.BuildContext) *scene.Node { return b.a.buildBody(ctx) }

func (a *Anchor) affixOn() bool { return a.Affix == nil || *a.Affix }

func (a *Anchor) bounds() float32 {
	if a.Bounds > 0 {
		return a.Bounds
	}
	return 5
}

// offsetBase 是官方 base：targetOffset 已设则用它，否则 offsetTop||0。
func (a *Anchor) offsetBase() float32 {
	if a.TargetOffset != nil {
		return *a.TargetOffset
	}
	return a.OffsetTop
}

func (a *Anchor) label(suffix string) string {
	base := a.Label
	if base == "" {
		base = "anchor"
	}
	return base + suffix
}

// Build 实现 ui.Widget。
func (a *Anchor) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(a)
	a.scope = ctx.Scroll
	a.req = ctx.RequestFrame
	a.setAn = ctx.SetAnimating
	a.ticker = ctx.Ticker
	a.timeNow = func() time.Duration { return ui.Now(ctx) }
	a.animDur = ctx.Motion(antdAnchorScroll)
	if a.ticker != nil {
		// 节点级通道：滑动动画逐帧推进 ScrollTo（滚动视口自身伤害，保层
		// 缓存）；仅在动画期间登记，落终值注销。重建后此处续登记（未续
		// 登记的会被容器按代清理）。
		if a.animating {
			a.ticker(a, a.tickFrame)
		} else {
			a.ticker(a, nil)
		}
	} else if a.setAn != nil {
		// 旧宿主（无 Ticker）：粗通道兜底（每轮重建续声明）。
		a.setAn(a, a.animating)
	}
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(a, a.settle)
	}
	// getCurrentAnchor 每轮重建重算（官方 effect 语义：函数变化/内部状态变化
	// 可即时换显示高亮；OnChange 仍只回报计算值）。
	a.displayed = a.computed
	if a.GetCurrentAnchor != nil {
		a.displayed = a.GetCurrentAnchor(a.computed)
	}
	if a.affixOn() && a.scope != nil {
		if a.affix == nil {
			a.affix = &Affix{Child: anchorBody{a: a}}
		}
		a.bodyRev++
		a.affix.Child = anchorBody{a: a, rev: a.bodyRev}
		a.affix.OffsetTop = &a.OffsetTop
		if d, ok := interface{}(a.affix).(interface{ SetDirtyOnly() }); ok {
			d.SetDirtyOnly()
		}
		return ctx.Build(a.affix)
	}
	// 无滚动祖先时惰性：不做高亮监听（官方 window 恒存在，wg 无页面滚动）。
	return a.buildBody(ctx)
}

// buildBody 构建锚点本体（可能被 Affix 在流内或固定层调用）。
func (a *Anchor) buildBody(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	a.titles = a.titles[:0]
	if a.Direction == AnchorHorizontal {
		return a.buildHorizontal(ctx, th)
	}
	return a.buildVertical(ctx, th)
}

// buildVertical 构建竖排：左轨 2px + 内容列（左内距 2）+ ink。
func (a *Anchor) buildVertical(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	content := scene.Flex(scene.Vertical, 0)
	for _, it := range a.Items {
		content.Add(a.buildLink(ctx, th, it, false))
	}
	box := scene.Box(scene.BoxSpec{}, content)
	box.SetPadding(geom.InLTRB(2, 0, 0, 0))

	root := scene.Stack()
	root.SetHit(scene.HitSpec{Label: a.label("")})
	root.Add(box)

	rail := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)})
	rail.SetSize2(2, 0)
	rail.SetPositionKeepSize(true)
	rail.SetStackPosition(geom.Pt(0, 0))
	rail.SetHit(scene.HitSpec{Label: a.label("-rail")})

	ink := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary)})
	ink.SetSize2(2, 0)
	ink.SetPositionKeepSize(true)
	ink.SetStackPosition(geom.Pt(0, 0))
	ink.SetVisible(false)
	ink.SetHit(scene.HitSpec{Label: a.label("-ink")})

	root.Add(rail)
	root.Add(ink)
	a.root, a.rail, a.ink, a.line = root, rail, ink, nil
	// 新节点换代：尺寸/落位备忘失效（否则沿用旧值跳过首次落位）。
	a.lastRailH, a.lastLineW, a.lastInk = -1, -1, geom.Rect{}
	return root
}

// buildLink 构建竖排单个锚项（含嵌套 children）。
func (a *Anchor) buildLink(ctx *ui.BuildContext, th *theme.Data, it AnchorItem, nested bool) *scene.Node {
	row := scene.Flex(scene.Vertical, 0)
	if nested {
		row.SetPadding(geom.InLTRB(16, 2, 0, 2))
	} else {
		row.SetPadding(geom.InLTRB(16, 4, 0, 4))
	}
	title := a.buildTitle(ctx, th, it, false)
	row.Add(title)
	if len(it.Children) > 0 {
		title.SetMargin(geom.InLTRB(0, 0, 0, 3)) // 有子项的标题 margin-bottom 3
		for _, ch := range it.Children {
			row.Add(a.buildLink(ctx, th, ch, true))
		}
	}
	return row
}

// buildHorizontal 构建横排：隐藏滚动条的横向视口 + 底部 1px 分割线。
func (a *Anchor) buildHorizontal(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	row := scene.Flex(scene.Horizontal, 0)
	row.Add(scene.Box(scene.BoxSpec{}).SetSize2(2, antdAnchorTitleH+8)) // 官方 .ant-anchor 左内距 2px
	for i, it := range a.Items {                                        // 官方 horizontal 不支持 children
		cell := scene.Box(scene.BoxSpec{}, a.buildTitle(ctx, th, it, true))
		if i == 0 {
			cell.SetPadding(geom.InLTRB(0, 4, 0, 4))
		} else {
			cell.SetPadding(geom.InLTRB(16, 4, 0, 4))
		}
		row.Add(cell)
	}
	layer := scene.Stack()
	layer.Add(row)
	ink := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary)})
	ink.SetSize2(0, 2)
	ink.SetPositionKeepSize(true)
	ink.SetStackPosition(geom.Pt(0, antdAnchorTitleH+4+4-2))
	ink.SetVisible(false)
	ink.SetHit(scene.HitSpec{Label: a.label("-ink")})
	layer.Add(ink)

	view := scene.Scroll(scene.Horizontal, layer)
	view.SetHeight(antdAnchorTitleH + 8)
	view.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: a.label("-hscroll")})
	if ctx.Input != nil {
		ctx.Input.Set(view, input.Handler{Wheel: func(ev *input.WheelEvent) bool {
			if ev.Delta.X == 0 {
				return false
			}
			view.SetScrollOffset(view.ScrollOffset() + ev.Delta.X)
			if ctx.RequestFrame != nil {
				ctx.RequestFrame()
			}
			return true
		}})
	}

	root := scene.Stack()
	root.SetHit(scene.HitSpec{Label: a.label("")})
	root.Add(view)
	line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)})
	line.SetSize2(0, 1)
	line.SetPositionKeepSize(true)
	line.SetStackPosition(geom.Pt(0, 0))
	line.SetHit(scene.HitSpec{Label: a.label("-line")})
	root.Add(line)

	a.root, a.rail, a.ink, a.line = root, nil, ink, line
	a.lastRailH, a.lastLineW, a.lastInk = -1, -1, geom.Rect{}
	return root
}

// buildTitle 构建标题（22px 行盒；竖排填充宽度并单行裁剪，横排自然宽）。
func (a *Anchor) buildTitle(ctx *ui.BuildContext, th *theme.Data, it AnchorItem, horizontal bool) *scene.Node {
	font := text.DefaultFont(th.Font.SizeBase)
	color := th.Color.Text
	if a.displayed == it.Href {
		color = th.Color.Primary
	}
	var tn *scene.Node
	var box *scene.Node
	if horizontal {
		lay := text.LayoutText(it.Title, font, text.Options{LineHeight: antdAnchorLineMul, MaxLines: 1})
		tn = scene.Text(scene.TextSpec{Src: it.Title, Layout: lay, Color: color, MaxLines: 1, LayoutFont: font})
		box = scene.Box(scene.BoxSpec{}, tn)
		box.SetHeight(antdAnchorTitleH)
	} else {
		// 文本节点在受限宽度下会按字体默认行高重排（TextSpec 暂不携带
		// LineHeight），用 22px 行盒 + 半行距上移复刻 antd 的 22px 行盒。
		base := text.LayoutText(it.Title, font, text.Options{MaxLines: 1})
		lead := (antdAnchorTitleH - base.Size.H) / 2
		if lead < 0 {
			lead = 0
		}
		tn = scene.Text(scene.TextSpec{Src: it.Title, Layout: base, Color: color, MaxLines: 1, LayoutFont: font})
		clip := scene.Clip(scene.ClipSpec{}, tn)
		box = scene.Box(scene.BoxSpec{}, clip)
		box.SetHeight(antdAnchorTitleH)
		box.SetPadding(geom.InLTRB(0, lead, 0, 0))
	}
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: a.label("-item"), Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		href := it.Href
		g := &ui.GestureDetector{OnTap: func(geom.Point) { a.activate(href) }}
		ctx.Input.Set(box, g.Handler())
	}
	a.titles = append(a.titles, anchorTitleRef{href: it.Href, node: box})
	return box
}

// settle 是布局落定结算（每帧）：动画步进 / 滚动越过高亮 / ink 几何。
func (a *Anchor) settle() {
	if a.scope == nil || a.root == nil {
		return
	}
	if a.animating {
		a.stepScroll()
		a.lastOff = a.scope.ScrollOffset()
		a.updateInk()
		return
	}
	off := a.scope.ScrollOffset()
	if !a.inited || off != a.lastOff {
		a.inited = true
		a.lastOff = off
		a.syncActive()
	}
	a.updateInk()
}

// stepScroll 按帧时钟推进点击滚动（450ms easeInOutCubic，官方硬编码
// 时长——不是 motion token）。
func (a *Anchor) stepScroll() {
	if a.animPending {
		a.animStart = a.now() // 首个动画帧锚定起点
		a.animPending = false
	}
	t := float32(1)
	if a.animDur > 0 {
		t = float32(a.now()-a.animStart) / float32(a.animDur)
	}
	if t >= 1 {
		t = 1
	}
	y := a.animFrom + (a.animTo-a.animFrom)*anchorEaseInOutCubic(t)
	a.scope.ScrollTo(y)
	if t >= 1 {
		a.animating = false
		if a.ticker != nil {
			a.ticker(a, nil)
		} else if a.setAn != nil {
			a.setAn(a, false)
		}
		// 动画落终值后重建一次：宿主状态文案（offset 等）与高亮同帧一致。
		a.MarkDirty()
	}
}

// anchorEaseInOutCubic 是官方 `_util/easings.ts` 的 easeInOutCubic：
// t<1/2 → 4t³；否则 1-(-2t+2)³/2。官方 Anchor 的 scrollTo 用它，
// 不是 motion token 曲线（区别于 theme.EaseInOut = motionEaseInOut）。
func anchorEaseInOutCubic(t float32) float32 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

// now 返回动画帧时钟读数（Build 绑定的帧快照；未挂载时退回包级时基）。
func (a *Anchor) now() time.Duration {
	if a.timeNow != nil {
		return a.timeNow()
	}
	return ui.Now(nil)
}

// syncActive 按官方公式重算高亮（滚动偏移变化/首帧时）。
func (a *Anchor) syncActive() {
	vp := a.scope.ViewportBoundsInRoot()
	base := a.offsetBase() + a.bounds()
	best := ""
	bestTop := float32(-1e30)
	for _, t := range a.titles {
		if a.SectionTop == nil {
			break
		}
		top, ok := a.SectionTop(t.href)
		if !ok {
			continue
		}
		rel := top - vp.Min.Y
		if rel <= base && rel > bestTop {
			bestTop, best = rel, t.href
		}
	}
	a.setActive(best)
}

// setActive 更新计算高亮（显示值经 GetCurrentAnchor）并回调一次。
func (a *Anchor) setActive(href string) {
	if a.computed == href {
		return
	}
	a.computed = href
	disp := href
	if a.GetCurrentAnchor != nil {
		disp = a.GetCurrentAnchor(href)
	}
	a.displayed = disp
	if a.OnChange != nil {
		a.OnChange(href)
	}
	a.MarkDirty()
}

// activate 是锚项点击：OnClick → 置高亮 → 真实滚动（官方顺序）。
func (a *Anchor) activate(href string) {
	if a.OnClick != nil {
		a.OnClick(href)
	}
	a.setActive(href)
	if a.scope == nil || a.SectionTop == nil {
		return
	}
	top, ok := a.SectionTop(href)
	if !ok {
		return
	}
	vp := a.scope.ViewportBoundsInRoot()
	to := a.scope.ScrollOffset() + (top - vp.Min.Y) - a.offsetBase()
	a.startScroll(to)
}

// startScroll 启动点击滚动（ReduceMotion 时直落）。
func (a *Anchor) startScroll(to float32) {
	if a.animDur <= 0 {
		a.scope.ScrollTo(to)
		a.lastOff = a.scope.ScrollOffset()
		return
	}
	from := a.scope.ScrollOffset()
	if from == to {
		return
	}
	a.animFrom, a.animTo = from, to
	a.animPending = true
	a.animating = true
	if a.ticker != nil {
		a.ticker(a, a.tickFrame) // 逐帧推进（节点级通道）
	} else if a.setAn != nil {
		a.setAn(a, true)
	}
	if a.req != nil {
		a.req()
	}
}

// tickFrame 是 Ticker 逐帧回调：推进点击滚动动画。
func (a *Anchor) tickFrame(time.Duration) { a.stepScroll() }

// updateInk 按标题几何落位 ink/轨/底线（paint-only；局部矩形不变即跳过）。
func (a *Anchor) updateInk() {
	if a.ink == nil || a.root == nil {
		return
	}
	rs := a.root.Size()
	if a.rail != nil && a.lastRailH != rs.H {
		a.lastRailH = rs.H
		a.rail.SetFixedSizePaint(2, rs.H)
	}
	if a.line != nil {
		if a.lastLineW != rs.W || a.lastRailH != rs.H {
			a.lastLineW, a.lastRailH = rs.W, rs.H
			a.line.SetFixedSizePaint(rs.W, 1)
			a.line.SetStackPositionPaint(geom.Pt(0, rs.H-1))
		}
	}
	var title *scene.Node
	for _, t := range a.titles {
		if t.href == a.displayed {
			title = t.node
			break
		}
	}
	if title == nil {
		a.ink.SetVisible(false)
		return
	}
	var local geom.Rect
	if a.line != nil {
		// 横排：ink 在滚动内容层内，用内容层原点换算局部坐标。
		origin := a.ink.Parent().AbsOrigin()
		b := title.BoundsInRoot()
		local = geom.RectXYWH(b.Min.X-origin.X, rs.H-2, b.W(), 2)
	} else {
		// 竖排：ink 是 2px 竖条，贴标题顶、高=标题行盒。
		origin := a.ink.Parent().AbsOrigin()
		b := title.BoundsInRoot()
		local = geom.RectXYWH(0, b.Min.Y-origin.Y, 2, b.H())
	}
	if local == a.lastInk && a.ink.Visible() {
		return
	}
	a.lastInk = local
	a.ink.SetFixedSizePaint(local.W(), local.H())
	a.ink.SetStackPositionPaint(geom.Pt(local.Min.X, local.Min.Y))
	a.ink.SetVisible(true)
}
