package widgets

// ── FloatButton.BackTop（antd 5.29.3 对齐）───────────────────────────
//
// 官方语义（BackTop.tsx）：
//   - visibilityHeight 默认 400：滚动偏移 >= 阈值才显示（0 恒显）；
//   - 显隐 ant-fade 0.2s linear opacity（leave pointer-events none）；
//   - 点击 scrollTo(0, {duration=450})（easeInOutCubic）后调用 onClick；
//   - target 默认 window（wg = 最近 Scroll 祖先），可显式指定容器；
//   - 默认图标 VerticalAlignTopOutlined；其余同 FloatButton。
//
// wg 落地：显隐由 AfterLayout 钩子每帧读取滚动偏移翻转（节点原地淡入淡出）；
// 点击滚动由 Ticker 帧时钟推进（ReduceMotion 归零直落）；固定定位复用
// Scroll 固定层贴边项（FixedItem.Pin）。

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// FloatButtonBackTop 是回到顶部悬浮按钮（antd FloatButton.BackTop）。
type FloatButtonBackTop struct {
	controlBase
	// VisibilityHeight 滚动高度达到此值才显示（nil = 官方默认 400；
	// 指向 0 = 恒显）。
	VisibilityHeight *float32
	// Duration 回到顶部动画时长（0 = 官方默认 450ms；负值视同 0 瞬时）。
	Duration time.Duration
	// Target 监听的滚动容器（nil = 最近 Scroll 祖先，等价官方 window）。
	Target  *Scroll
	OnClick func()
	// ShowProgress 在按钮边缘显示当前滚动进度（antd 6.6.0+ showProgress；
	// 0turn..1turn conic 进度环，2px 边框区）。
	ShowProgress bool

	// 共用 FloatButton 字段。
	Type             FloatButtonType
	Shape            FloatButtonShape
	Icon             string
	Content          string
	Description      string
	Tooltip          string
	TooltipPlacement FloatButtonTooltipPlacement
	TooltipColor     geom.Color
	Badge            *FloatButtonBadge
	Disabled         bool
	InsetEnd         *float32
	InsetBottom      *float32
	// HitLabel 自定义命中标签（wg 扩展；空 = "back-top"）。
	HitLabel string

	tip  *Tooltip
	wave waveState

	scope       ui.ScrollScope
	visible     bool
	inited      bool
	motion      func(time.Duration) time.Duration
	req         func()
	ticker      func(any, func(time.Duration))
	ring        *scene.Node
	progressP   float32
	fadeDur     time.Duration
	fadeAnim    bool
	fadePending bool
	fadeStart   time.Duration
	fadeFrom    float32
	fadeTo      float32
	fadeP       float32

	scrollAnim    bool
	scrollPending bool
	scrollStart   time.Duration
	scrollFrom    float32
	scrollToY     float32
	scrollDur     time.Duration
}

func (b *FloatButtonBackTop) threshold() float32 {
	if b.VisibilityHeight != nil {
		return *b.VisibilityHeight
	}
	return 400
}

func (b *FloatButtonBackTop) offset() float32 {
	if b.Target != nil {
		return b.Target.Offset
	}
	if b.scope != nil {
		return b.scope.ScrollOffset()
	}
	return 0
}

func (b *FloatButtonBackTop) scrollTo(off float32) {
	if b.Target != nil {
		b.Target.ScrollTo(off)
		return
	}
	if b.scope != nil {
		b.scope.ScrollTo(off)
	}
}

// maxScroll 返回目标滚动容器的最大偏移（Scroll.Build 最近一轮结果）。
func (b *FloatButtonBackTop) maxScroll() float32 {
	if b.Target != nil {
		if v, _ := b.Target.Bar(); v != nil {
			return v.Max
		}
		return 0
	}
	if b.scope != nil {
		return b.scope.ScrollMax()
	}
	return 0
}

// progressValue 返回官方 useScroll.getScrollProgress 同口径的进度 0..1。
func (b *FloatButtonBackTop) progressValue() float32 {
	if !b.ShowProgress {
		return 0
	}
	max := b.maxScroll()
	if max <= 0 {
		return 0
	}
	p := b.offset() / max
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// settleProgress 在布局落定后同步进度并标脏进度环绘制（同帧重绘）。
func (b *FloatButtonBackTop) settleProgress() {
	if !b.ShowProgress {
		return
	}
	p := b.progressValue()
	if p == b.progressP {
		return
	}
	b.progressP = p
	if b.ring != nil {
		b.ring.MarkNeedsPaint()
	}
}

func fbNodeByLabel(n *scene.Node, label string) *scene.Node {
	var out *scene.Node
	if n == nil {
		return nil
	}
	n.Walk(func(x *scene.Node) bool {
		if out == nil && x.HitSpec().Label == label {
			out = x
			return false
		}
		return out == nil
	})
	return out
}

func (b *FloatButtonBackTop) duration() time.Duration {
	d := b.Duration
	if d <= 0 {
		d = 450 * time.Millisecond
	}
	return d
}

// Build 实现 ui.Widget。
func (b *FloatButtonBackTop) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(b)
	b.scope = ctx.Scroll
	b.req = ctx.RequestFrame
	b.ticker = ctx.Ticker
	b.motion = ctx.Motion
	th := ctx.ThemeOr()
	b.fadeDur = ctx.Motion(th.Motion.Mid)

	want := b.offset() >= b.threshold()
	if !b.inited {
		b.inited = true
		b.visible = want
		if want {
			b.startFadeTo(1)
		}
	} else if want != b.visible {
		b.visible = want
		if want {
			b.startFadeTo(1)
		} else {
			b.startFadeTo(0)
		}
	}
	b.progressP = b.progressValue()
	n := b.buildNode(ctx, floatOpts{shape: b.Shape, label: b.hitLabel()})
	if b.fadeAnim {
		n.SetVisible(true)
		n.SetOpacity(b.fadeP)
		n.SetEnabled(b.fadeTo > 0)
	} else if !b.visible {
		n.SetVisible(false)
	} else {
		n.SetVisible(true)
		n.SetOpacity(1)
	}
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(b, b.settle)
	}
	if (b.fadeAnim || b.scrollAnim) && b.ticker != nil {
		b.ticker(b, b.tick)
	}
	if ctx.Scroll != nil {
		ctx.Scroll.RegisterFixed(ui.FixedItem{
			Content: n, Key: b,
			Pin: &ui.PinSpec{InsetEnd: floatInsetEnd(b.InsetEnd), InsetBottom: floatInsetBottom(b.InsetBottom)},
		})
		return scene.Empty()
	}
	return n
}

func (b *FloatButtonBackTop) hitLabel() string {
	if b.HitLabel != "" {
		return b.HitLabel
	}
	return "back-top"
}

func (b *FloatButtonBackTop) buildNode(ctx *ui.BuildContext, opts floatOpts) *scene.Node {
	icon := b.Icon
	if icon == "" {
		icon = "vertical-align-top"
	}
	label := opts.label
	if label == "" {
		label = b.hitLabel()
	}
	n := buildFloatButtonNode(ctx, floatVisual{
		icon: icon, description: floatContent(b.Content, b.Description), typ: b.Type, shape: opts.shape,
		badge: b.Badge, label: label,
		hover: b.hover && !b.Disabled, active: b.pressed && !b.Disabled,
		groupItem: opts.groupItem, panel: opts.panel,
		first: opts.first, last: opts.last, horizontal: opts.horizontal,
		wave: &b.wave, waveOwner: &b.wave, waveDirty: b.MarkDirty,
		showProgress: b.ShowProgress, progress: &b.progressP,
	})
	h := b.tapHandlerPressed(ctx, false, func() {
		if b.Disabled {
			return
		}
		if b.wave.press(ctx.ThemeOr(), false) {
			b.MarkDirty()
		}
		b.click()
	})
	b.attach(ctx, n, h, false)
	b.ring = nil
	if b.ShowProgress {
		b.ring = fbNodeByLabel(n, label+"-progress")
	}
	if b.Tooltip != "" {
		if b.tip == nil {
			b.tip = &Tooltip{}
		}
		b.tip.Text = b.Tooltip
		b.tip.Placement = b.TooltipPlacement.overlayPlacement()
		b.tip.Color = b.TooltipColor
		b.tip.wrapNode(ctx, n)
	}
	floatBindBadgeHandlers(ctx, n, label)
	return n
}

func (b *FloatButtonBackTop) startFadeTo(to float32) {
	from := float32(1)
	if !b.visible {
		from = 0
	}
	b.fadeFrom, b.fadeTo, b.fadeP = from, to, from
	if b.fadeDur <= 0 {
		b.fadeAnim = false
		b.applyFade(to)
		return
	}
	b.fadeAnim = true
	b.fadePending = true
	if b.node != nil {
		b.node.SetVisible(true)
		b.node.SetEnabled(to > 0)
		b.node.SetOpacity(from)
	}
	if b.ticker != nil {
		b.ticker(b, b.tick)
	}
	if b.req != nil {
		b.req()
	}
}

func (b *FloatButtonBackTop) applyFade(p float32) {
	b.fadeP = p
	if b.node == nil {
		return
	}
	if p <= 0 && b.fadeTo == 0 {
		b.node.SetOpacity(0)
		b.node.SetVisible(false)
		b.node.SetEnabled(true)
		return
	}
	b.node.SetVisible(true)
	b.node.SetOpacity(p)
}

// settle 是 AfterLayout 钩子：每帧读取滚动偏移翻转显隐并刷新进度环。
func (b *FloatButtonBackTop) settle() {
	b.settleProgress()
	want := b.offset() >= b.threshold()
	if want == b.visible {
		return
	}
	b.visible = want
	if want {
		b.startFadeTo(1)
	} else {
		b.startFadeTo(0)
	}
}

func (b *FloatButtonBackTop) click() {
	if b.Disabled {
		return
	}
	from := b.offset()
	dur := b.duration()
	if b.motion != nil {
		dur = b.motion(dur)
	}
	if dur <= 0 || from == 0 {
		b.scrollTo(0)
	} else {
		b.scrollFrom, b.scrollToY, b.scrollDur = from, 0, dur
		b.scrollAnim = true
		b.scrollPending = true
		if b.ticker != nil {
			b.ticker(b, b.tick)
		}
		if b.req != nil {
			b.req()
		}
	}
	if b.OnClick != nil {
		b.OnClick()
	}
}

func (b *FloatButtonBackTop) tick(now time.Duration) {
	if b.scrollAnim {
		if b.scrollPending {
			b.scrollStart = now
			b.scrollPending = false
		}
		t := float32(1)
		if b.scrollDur > 0 {
			t = float32(now-b.scrollStart) / float32(b.scrollDur)
		}
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		y := b.scrollFrom + (b.scrollToY-b.scrollFrom)*anchorEaseInOutCubic(t)
		b.scrollTo(y)
		if t >= 1 {
			b.scrollAnim = false
			b.scrollTo(b.scrollToY)
		}
	}
	if b.fadeAnim {
		if b.fadePending {
			b.fadeStart = now
			b.fadePending = false
		}
		t := float32(1)
		if b.fadeDur > 0 {
			t = float32(now-b.fadeStart) / float32(b.fadeDur)
		}
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		p := b.fadeFrom + (b.fadeTo-b.fadeFrom)*t
		b.fadeP = p
		if b.node != nil {
			if p <= 0 && b.fadeTo == 0 {
				b.node.SetOpacity(0)
				b.node.SetVisible(false)
			} else {
				b.node.SetVisible(true)
				b.node.SetOpacity(p)
			}
		}
		if t >= 1 {
			b.fadeAnim = false
			b.applyFade(b.fadeTo)
		}
	}
	if !b.scrollAnim && !b.fadeAnim && b.ticker != nil {
		b.ticker(b, nil)
	}
}

// buildGroupItem 让 BackTop 作为组/菜单子项渲染（可见时按面板样式构建；
// 隐藏时返回 nil 由组重排——与官方 CSSMotion 不渲染 DOM 等价）。
func (b *FloatButtonBackTop) buildGroupItem(ctx *ui.BuildContext, g *FloatButtonGroup, idx, total int, inWrap bool) *scene.Node {
	b.scope = ctx.Scroll
	b.ticker = ctx.Ticker
	b.motion = ctx.Motion
	b.inited = true
	want := b.offset() >= b.threshold()
	b.visible = want
	if !want {
		return nil
	}
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(b, b.settleGroup)
	}
	horizontal := inWrap && (g.Placement == FloatGroupPlacementLeft || g.Placement == FloatGroupPlacementRight)
	b.progressP = b.progressValue()
	return b.buildNode(ctx, floatOpts{
		shape: g.Shape, label: b.hitLabel(), groupItem: true,
		panel: g.Shape == FloatShapeSquare,
		first: idx == 0, last: idx == total-1, horizontal: horizontal,
	})
}

func (b *FloatButtonBackTop) settleGroup() {
	b.settleProgress()
	want := b.offset() >= b.threshold()
	if want != b.visible {
		b.visible = want
		b.MarkDirty()
	}
}
