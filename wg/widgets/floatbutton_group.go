package widgets

// ── FloatButton.Group（antd 5.29.3 对齐）────────────────────────────
//
// 官方语义（FloatButtonGroup.tsx + style/index.ts + style/keyframes.ts）：
//   - 非菜单（trigger 未设）：circle 纵排 gap 16；square 统一面板（group
//     radius 8 + boxShadowSecondary；子项 padding 4 / body 32×32 radius 4 /
//     首末外角 8 / 非末项 1px colorSplit 分隔线）；
//   - 菜单（trigger=click/hover）：根只含 trigger（open 换 closeIcon）；wrap
//     绝对定位在 trigger 外侧（间距 16，偏移 56）；0.3s easeInOutCirc 位移
//     40 + opacity 0↔1（leave pointer-events none）；click 外点关闭（组内
//     不关、事件穿透），hover 进入/离开（wrap 伪元素桥接 16px 间隙）；
//   - open 受控 + onOpenChange；onClick 仅菜单模式；shape 上下文覆盖子项。

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// FloatButtonGroupTrigger 是菜单模式触发方式（antd trigger；零值非菜单）。
type FloatButtonGroupTrigger uint8

const (
	// FloatGroupTriggerNone 非菜单模式（直接渲染子按钮）。
	FloatGroupTriggerNone FloatButtonGroupTrigger = iota
	// FloatGroupTriggerClick 点击触发开合。
	FloatGroupTriggerClick
	// FloatGroupTriggerHover 悬停触发开合。
	FloatGroupTriggerHover
)

// FloatButtonGroupPlacement 是菜单弹出方位（antd placement，默认 top）。
type FloatButtonGroupPlacement uint8

const (
	// FloatGroupPlacementTop 上方（默认）。
	FloatGroupPlacementTop FloatButtonGroupPlacement = iota
	// FloatGroupPlacementLeft 左侧。
	FloatGroupPlacementLeft
	// FloatGroupPlacementRight 右侧。
	FloatGroupPlacementRight
	// FloatGroupPlacementBottom 下方。
	FloatGroupPlacementBottom
)

// floatGroupItem 是支持按组上下文构建的菜单/组子项（FloatButton / BackTop）。
type floatGroupItem interface {
	buildGroupItem(ctx *ui.BuildContext, g *FloatButtonGroup, idx, total int, inWrap bool) *scene.Node
}

// FloatButtonGroup 是悬浮按钮组（antd FloatButton.Group）。
type FloatButtonGroup struct {
	controlBase
	// Children 子按钮（antd children；富 Node 以 widget 组合）。
	Children []ui.Widget
	// Shape 组形状（默认 circle）；覆盖所有子项自身 Shape。
	Shape FloatButtonShape
	// Trigger 菜单模式触发方式（零值非菜单）。
	Trigger FloatButtonGroupTrigger
	// Open 受控展开（nil = 非受控）。
	Open *bool
	// CloseIcon 展开态触发按钮图标名（默认 "close"）。
	CloseIcon string
	// Placement 菜单弹出方位（默认 top）。
	Placement FloatButtonGroupPlacement
	// OnOpenChange 展开收起回调（需配合 Trigger）。
	OnOpenChange func(open bool)
	// OnClick 触发按钮点击回调（仅菜单模式有效）。
	OnClick func()

	// 触发按钮共用 FloatButton 字段（菜单模式渲染）。
	Type             FloatButtonType
	Icon             string
	Content          string
	Description      string
	Tooltip          string
	TooltipPlacement FloatButtonTooltipPlacement
	TooltipColor     geom.Color
	Badge            *FloatButtonBadge
	Disabled         bool
	// InsetEnd / InsetBottom 同 FloatButton（nil = 24 / 48）。
	InsetEnd    *float32
	InsetBottom *float32
	// HitLabel 自定义命中标签前缀（wg 扩展；空 = "float-button-group"，
	// 触发按钮/菜单 wrap 分别加 -trigger / -wrap）。
	HitLabel string

	triggerFB *FloatButton

	open        bool
	inited      bool
	lastDesired bool
	closing     bool
	animating   bool
	animEnter   bool
	animPending bool
	animStart   time.Duration
	animP       float32
	animDur     time.Duration
	ease        theme.Curve
	ticker      func(any, func(time.Duration))

	wrap          *scene.Node
	wrapBase      geom.Point
	wrapDir       geom.Point
	catcher       overlay.Handle
	catcherAnchor *scene.Node
}

func (g *FloatButtonGroup) hitBase() string {
	if g.HitLabel != "" {
		return g.HitLabel
	}
	return "float-button-group"
}

func (g *FloatButtonGroup) desiredOpen() bool {
	if g.Open != nil {
		return *g.Open
	}
	return g.open
}

func (g *FloatButtonGroup) triggerOpen(next bool) {
	cur := g.desiredOpen()
	if cur == next {
		return
	}
	if g.Open == nil {
		g.open = next
	}
	if g.OnOpenChange != nil {
		g.OnOpenChange(next)
	}
	g.MarkDirty()
}

func (g *FloatButtonGroup) onTriggerClick() {
	if g.Trigger == FloatGroupTriggerClick {
		g.triggerOpen(!g.desiredOpen())
	}
	if g.OnClick != nil {
		g.OnClick()
	}
}

func (g *FloatButtonGroup) startAnim(enter bool) {
	if g.animDur <= 0 {
		g.animating = false
		g.closing = false
		g.animP = 1
		return
	}
	g.animating = true
	g.animEnter = enter
	g.animPending = true
	if enter {
		g.animP = 0
		g.closing = false
	} else {
		g.animP = 1
		g.closing = true
	}
}

func (g *FloatButtonGroup) tickAnim(now time.Duration) {
	if !g.animating {
		if g.ticker != nil {
			g.ticker(g, nil)
		}
		return
	}
	if g.animPending {
		g.animStart = now
		g.animPending = false
	}
	t := float32(1)
	if g.animDur > 0 {
		t = float32(now-g.animStart) / float32(g.animDur)
	}
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	e := t
	if g.ease != nil {
		e = g.ease(t)
	}
	p := e
	if !g.animEnter {
		p = 1 - e
	}
	g.animP = p
	if g.wrap != nil {
		g.wrap.SetOpacity(p)
		g.wrap.SetStackPositionPaint(geom.Pt(
			g.wrapBase.X+g.wrapDir.X*(1-p)*40,
			g.wrapBase.Y+g.wrapDir.Y*(1-p)*40,
		))
	}
	if t >= 1 {
		g.animating = false
		if !g.animEnter {
			g.closing = false
		}
		if g.ticker != nil {
			g.ticker(g, nil)
		}
		g.MarkDirty()
	}
}

// Build 实现 ui.Widget。
func (g *FloatButtonGroup) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(g)
	g.ticker = ctx.Ticker
	th := ctx.ThemeOr()
	g.animDur = ctx.Motion(th.Motion.Slow)
	if g.animating && g.animDur <= 0 {
		g.animating = false
		g.closing = false
		g.animP = 1
	}
	g.ease = th.Motion.EaseInOutCirc
	if g.ease == nil {
		g.ease = theme.EaseInOutCirc
	}
	desired := g.desiredOpen()
	if !g.inited {
		g.inited = true
		g.lastDesired = desired
		if desired {
			g.startAnim(true)
		}
	} else if desired != g.lastDesired {
		g.lastDesired = desired
		g.startAnim(desired)
	}

	if g.Trigger == FloatGroupTriggerNone {
		return g.buildStatic(ctx, th)
	}
	return g.buildMenu(ctx, th, desired)
}

// buildStatic 是非菜单模式：直接渲染子按钮列。
func (g *FloatButtonGroup) buildStatic(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	gap := float32(0)
	if g.Shape == FloatShapeCircle {
		gap = 16
	}
	root := scene.Flex(scene.Vertical, gap)
	root.SetMainAlign(scene.MainCenter)
	root.SetCrossAlign(scene.CrossCenter)
	for _, n := range g.buildChildren(ctx, false) {
		root.Add(n)
	}
	if g.Shape == FloatShapeSquare {
		box := scene.BoxSpec{Radius: th.Radius.LG}
		box.Shadow = floatShadow(th)
		root.SetBox(box)
	}
	root.SetHit(scene.HitSpec{Label: g.hitBase()})
	g.attach(ctx, root, input.Handler{}, false)
	return g.pin(ctx, root)
}

// buildMenu 是菜单模式：trigger + 可选 wrap（绝对定位）+ 16px 桥接热区 +
// 外点 catcher 并集锚。
func (g *FloatButtonGroup) buildMenu(ctx *ui.BuildContext, th *theme.Data, desired bool) *scene.Node {
	tr := g.triggerFB
	if tr == nil {
		tr = &FloatButton{}
		g.triggerFB = tr
	}
	tr.Icon = g.Icon
	if tr.Icon == "" {
		tr.Icon = "file-text"
	}
	if desired {
		tr.Icon = g.CloseIcon
		if tr.Icon == "" {
			tr.Icon = "close"
		}
	}
	tr.Content = g.Content
	tr.Description = g.Description
	tr.Type = g.Type
	tr.Shape = g.Shape
	tr.Tooltip = g.Tooltip
	tr.TooltipPlacement = g.TooltipPlacement
	tr.TooltipColor = g.TooltipColor
	tr.Badge = g.Badge
	tr.Disabled = g.Disabled
	triggerNode := tr.buildButton(ctx, floatOpts{
		shape: g.Shape, label: g.hitBase() + "-trigger", groupTrigger: true,
		onClick: g.onTriggerClick, disabled: g.Disabled,
	})

	root := scene.Stack()
	root.SetHit(scene.HitSpec{Label: g.hitBase()})
	root.Add(triggerNode)

	showWrap := desired || g.closing
	var anchor *scene.Node
	g.wrap = nil
	if showWrap {
		axis := scene.Vertical
		gap := float32(0)
		if g.Shape == FloatShapeCircle {
			gap = 16
		}
		if g.Placement == FloatGroupPlacementLeft || g.Placement == FloatGroupPlacementRight {
			axis = scene.Horizontal
		}
		wrap := scene.Flex(axis, gap)
		wrap.SetMainAlign(scene.MainCenter)
		wrap.SetCrossAlign(scene.CrossCenter)
		for _, n := range g.buildChildren(ctx, true) {
			wrap.Add(n)
		}
		if g.Shape == FloatShapeSquare {
			box := scene.BoxSpec{Radius: th.Radius.LG}
			box.Shadow = floatShadow(th)
			wrap.SetBox(box)
		}
		wrap.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: g.hitBase() + "-wrap"})
		wrap.Layout(scene.Unbounded())
		ws := wrap.Size()
		var base, dir geom.Point
		switch g.Placement {
		case FloatGroupPlacementBottom:
			base = geom.Pt((40-ws.W)/2, 56)
			dir = geom.Pt(0, -1)
		case FloatGroupPlacementLeft:
			base = geom.Pt(-16-ws.W, (40-ws.H)/2)
			dir = geom.Pt(1, 0)
		case FloatGroupPlacementRight:
			base = geom.Pt(56, (40-ws.H)/2)
			dir = geom.Pt(-1, 0)
		default:
			base = geom.Pt((40-ws.W)/2, -16-ws.H)
			dir = geom.Pt(0, 1)
		}
		g.wrapBase, g.wrapDir = base, dir
		p := float32(1)
		if g.animating {
			p = g.animP
		}
		wrap.SetOpacity(p)
		wrap.SetPositionKeepSize(true)
		wrap.SetStackPosition(geom.Pt(base.X+dir.X*(1-p)*40, base.Y+dir.Y*(1-p)*40))
		if g.closing {
			wrap.SetEnabled(false) // leave pointer-events:none
		}
		root.Add(wrap)
		g.wrap = wrap

		// 16px 桥接热区（antd wrap::after）：保持 hover 路径不断、吞掉间隙点击。
		var bridge *scene.Node
		switch g.Placement {
		case FloatGroupPlacementBottom:
			bridge = scene.Box(scene.BoxSpec{}).SetSize2(ws.W, 16)
			bridge.SetPositionKeepSize(true).SetStackPosition(geom.Pt(base.X, 40))
		case FloatGroupPlacementLeft:
			bridge = scene.Box(scene.BoxSpec{}).SetSize2(16, ws.H)
			bridge.SetPositionKeepSize(true).SetStackPosition(geom.Pt(-16, base.Y))
		case FloatGroupPlacementRight:
			bridge = scene.Box(scene.BoxSpec{}).SetSize2(16, ws.H)
			bridge.SetPositionKeepSize(true).SetStackPosition(geom.Pt(40, base.Y))
		default:
			bridge = scene.Box(scene.BoxSpec{}).SetSize2(ws.W, 16)
			bridge.SetPositionKeepSize(true).SetStackPosition(geom.Pt(base.X, -16))
		}
		bridge.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: g.hitBase() + "-bridge"})
		root.Add(bridge)

		// 外点 catcher 锚：trigger + wrap + bridge 的并集矩形（隐藏节点）。
		minX, minY := float32(0), float32(0)
		maxX, maxY := float32(40), float32(40)
		union := func(x, y, w, h float32) {
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x+w > maxX {
				maxX = x + w
			}
			if y+h > maxY {
				maxY = y + h
			}
		}
		union(base.X, base.Y, ws.W, ws.H)
		if g.Placement == FloatGroupPlacementLeft || g.Placement == FloatGroupPlacementRight {
			union(40, base.Y, 16, ws.H)
			if g.Placement == FloatGroupPlacementLeft {
				union(-16, base.Y, 16, ws.H)
			}
		} else {
			union(base.X, 40, ws.W, 16)
			if g.Placement == FloatGroupPlacementTop {
				union(base.X, -16, ws.W, 16)
			}
		}
		anchor = scene.Box(scene.BoxSpec{}).SetSize2(maxX-minX, maxY-minY)
		anchor.SetPositionKeepSize(true).SetStackPosition(geom.Pt(minX, minY))
		anchor.SetHit(scene.HitSpec{Label: g.hitBase() + "-anchor"})
		root.Add(anchor)

		if g.animating && g.ticker != nil {
			g.ticker(g, g.tickAnim)
		}
	}

	h := input.Handler{}
	if g.Trigger == FloatGroupTriggerHover {
		h.Enter = func(*input.PointerEvent) { g.triggerOpen(true) }
		h.Leave = func(*input.PointerEvent) { g.triggerOpen(false) }
	}
	g.attach(ctx, root, h, false)

	// click 模式外点关闭：零尺寸 overlay 条目 + 并集锚（外点关闭后事件穿透）。
	if g.Trigger == FloatGroupTriggerClick && desired && !g.closing {
		if ctx.Overlay != nil && anchor != nil {
			if g.catcher != 0 && g.catcherAnchor != nil && g.catcherAnchor != anchor {
				ctx.Overlay.RetargetAnchors(g.catcherAnchor, anchor)
			}
			g.catcherAnchor = anchor
			if g.catcher == 0 {
				g.catcher = ctx.Overlay.Show(overlay.Entry{
					Band:      theme.BandPopup,
					Anchor:    overlay.NodeAnchor(anchor),
					Placement: overlay.PlacementTopStart,
					Size:      geom.Size{},
					Dismiss:   overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor | overlay.DismissAnchorGone,
					Tag:       "float-button-group-catcher",
					OnClose: func() {
						g.catcher = 0
						g.triggerOpen(false)
					},
					Build: func() *scene.Node { return scene.Empty() },
				})
			}
		}
	} else if g.catcher != 0 && ctx.Overlay != nil {
		ctx.Overlay.Close(g.catcher)
		g.catcher = 0
		g.catcherAnchor = nil
	}
	return g.pin(ctx, root)
}

func (g *FloatButtonGroup) buildChildren(ctx *ui.BuildContext, inWrap bool) []*scene.Node {
	total := len(g.Children)
	out := make([]*scene.Node, 0, total)
	for i, ch := range g.Children {
		if ch == nil {
			continue
		}
		var n *scene.Node
		if it, ok := ch.(floatGroupItem); ok {
			n = it.buildGroupItem(ctx, g, i, total, inWrap)
		} else {
			n = buildChild(ctx, ch)
		}
		if n != nil {
			out = append(out, n)
		}
	}
	return out
}

func (g *FloatButtonGroup) pin(ctx *ui.BuildContext, root *scene.Node) *scene.Node {
	if ctx.Scroll != nil {
		ctx.Scroll.RegisterFixed(ui.FixedItem{
			Content: root, Key: g,
			Pin: &ui.PinSpec{InsetEnd: floatInsetEnd(g.InsetEnd), InsetBottom: floatInsetBottom(g.InsetBottom)},
		})
		return scene.Empty()
	}
	return root
}

// buildGroupItem 让 FloatButton 作为组/菜单子项按组形状与面板样式构建。
func (f *FloatButton) buildGroupItem(ctx *ui.BuildContext, g *FloatButtonGroup, idx, total int, inWrap bool) *scene.Node {
	horizontal := inWrap && (g.Placement == FloatGroupPlacementLeft || g.Placement == FloatGroupPlacementRight)
	return f.buildButton(ctx, floatOpts{
		shape: g.Shape, label: f.hitLabel(), groupItem: true,
		panel: g.Shape == FloatShapeSquare,
		first: idx == 0, last: idx == total-1, horizontal: horizontal,
	})
}
