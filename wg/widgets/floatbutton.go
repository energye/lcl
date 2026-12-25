package widgets

// ── FloatButton（antd 5.29.3 对齐）──────────────────────────────────
//
// 官方语义（components/float-button/FloatButton.tsx + style/index.ts）：
//   - 40×40 圆形（radius 50%）/ 方形（radius 8、min-height 40）；position:fixed
//     inset-inline-end 24 / bottom 48；默认底 colorBgElevated、主色底
//     colorPrimary；hover body 底 colorFillContent / colorPrimaryHover；
//   - content 内距 2/4、min-height 40；图标 18；描述 12/16 限宽 32 换行；
//   - icon/description 都无时默认 FileTextOutlined；无按压态；disabled 仅
//     阻止点击（无样式变化）；
//   - badge（count/dot）按 antd Badge 几何覆写定位；tooltip 委托 Tooltip。
//
// wg 落地：视口固定 = 最近 Scroll 视口（Scroll 固定层贴边项 FixedItem.Pin，
// 见 scroll_fixed.go）；无 Scroll 祖先退化为流内静态（Affix 同口径）。

import (
	"fmt"
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// FloatButtonType 是悬浮按钮类型（antd FloatButton.type，默认 default）。
type FloatButtonType uint8

const (
	// FloatDefault 默认白底（dark 抬升面底）深图标。
	FloatDefault FloatButtonType = iota
	// FloatPrimary 主色实底白图标/白描述。
	FloatPrimary
)

// FloatButtonShape 是悬浮按钮形状（antd FloatButton.shape，默认 circle）。
type FloatButtonShape uint8

const (
	// FloatShapeCircle 圆形（radius 50%）。
	FloatShapeCircle FloatButtonShape = iota
	// FloatShapeSquare 方形（radius 8，高度随描述增长）。
	FloatShapeSquare
)

// FloatButtonTooltipPlacement 是 tooltip 方位（antd Tooltip placement 子集）。
type FloatButtonTooltipPlacement uint8

const (
	// FloatTooltipTop 上方（antd Tooltip 默认）。
	FloatTooltipTop FloatButtonTooltipPlacement = iota
	// FloatTooltipLeft 左侧。
	FloatTooltipLeft
	// FloatTooltipRight 右侧。
	FloatTooltipRight
	// FloatTooltipBottom 下方。
	FloatTooltipBottom
)

func (p FloatButtonTooltipPlacement) overlayPlacement() overlay.Placement {
	switch p {
	case FloatTooltipLeft:
		return overlay.PlacementLeftStart
	case FloatTooltipRight:
		return overlay.PlacementRightStart
	case FloatTooltipBottom:
		return overlay.PlacementBottom
	default:
		return overlay.PlacementTop
	}
}

// FloatButtonBadge 是悬浮按钮角标（antd BadgeProps 子集：count/dot/
// overflowCount/color/showZero/offset/size；status/text/title/children 被
// 官方类型排除，富 Node/CSS 类 N/A）。
type FloatButtonBadge struct {
	Count         int
	Dot           bool
	OverflowCount int        // <=0 按官方默认 99
	Color         geom.Color // 零值取 colorError（Danger）
	ShowZero      bool
	Offset        geom.Point // [x,y] 平移（antd Badge offset）
	Small         bool       // antd size="small"（14 高）
}

// FloatButton 是悬浮按钮（antd FloatButton）。
type FloatButton struct {
	controlBase
	// Icon 图标名（内置 Icon 集）。空值：无 Description 时默认 "file-text"，
	// 有 Description 时不渲染图标（与官方 icon/description 条件一致）。
	Icon string
	// Content 副文案（antd 6.7.5 新字段；非空优先于 Description）。
	Content string
	// Description 副文案（12/16、限宽 32 换行；富 Node N/A；6.7.5 起官方
	// 标记 deprecated，仍兼容）。
	Description string
	Type        FloatButtonType
	Shape       FloatButtonShape
	// Tooltip 悬停提示文本（antd tooltip 的 title 文本形态）。
	Tooltip          string
	TooltipPlacement FloatButtonTooltipPlacement
	TooltipColor     geom.Color
	// Badge 角标；nil 不包裹（对应官方未传 badge）。
	Badge *FloatButtonBadge
	// Disabled 吞掉点击（官方无 disabled 样式，cursor 仍 pointer）。
	Disabled bool
	OnClick  func()
	// InsetEnd / InsetBottom 距视口右缘/下缘内缩（对应官方 style 的
	// insetInlineEnd / bottom；nil = 24 / 48；可负）。
	InsetEnd    *float32
	InsetBottom *float32
	// HitLabel 自定义命中标签（wg 扩展，诊断/自动化用；空 = "float-button"，
	// 角标标签 = 标签+"-badge"）。
	HitLabel string

	wave waveState
	tip  *Tooltip
}

func floatContent(content, description string) string {
	if content != "" {
		return content
	}
	return description
}

func floatMax(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func floatInsetEnd(p *float32) float32 {
	if p != nil {
		return *p
	}
	return 24
}

func floatInsetBottom(p *float32) float32 {
	if p != nil {
		return *p
	}
	return 48
}

// floatShadow 返回 antd boxShadowSecondary 的单层近似（Elevation[1]）。
func floatShadow(th *theme.Data) *scene.ShadowSpec {
	if len(th.Elevation) > 1 {
		e := th.Elevation[1]
		return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
	}
	return nil
}

// floatOpts 是组内/触发器复用的构建选项（由 FloatButtonGroup 传入）。
type floatOpts struct {
	shape        FloatButtonShape
	label        string
	groupItem    bool
	panel        bool
	groupTrigger bool
	first        bool
	last         bool
	horizontal   bool
	onClick      func()
	disabled     bool
}

// floatVisual 是节点构建的纯视觉描述（FloatButton / BackTop 共用）。
type floatVisual struct {
	icon         string
	description  string
	typ          FloatButtonType
	shape        FloatButtonShape
	badge        *FloatButtonBadge
	label        string
	hover        bool
	active       bool
	groupItem    bool
	panel        bool
	groupTrigger bool
	first        bool
	last         bool
	horizontal   bool
	// wave 非 nil 时叠加 antd Button 同款点击波纹；waveOwner 为 Ticker 身份
	// （默认 &wave 自身，避免与控件其它 Ticker 冲突），waveDirty 到点重建。
	wave      *waveState
	waveOwner any
	waveDirty func()
	// showProgress 为 true 时用 2px 环形进度条替代描边（BackTop
	// showProgress）；progress 指向实时进度值（0..1，绘制期解引用，滚动
	// 帧可在不重建的情况下刷新）。
	showProgress bool
	progress     *float32
}

// Build 实现 ui.Widget。
func (f *FloatButton) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(f)
	n := f.buildButton(ctx, floatOpts{shape: f.Shape, label: f.hitLabel()})
	if ctx.Scroll != nil {
		ctx.Scroll.RegisterFixed(ui.FixedItem{
			Content: n, Key: f,
			Pin: &ui.PinSpec{InsetEnd: floatInsetEnd(f.InsetEnd), InsetBottom: floatInsetBottom(f.InsetBottom)},
		})
		return scene.Empty() // position:fixed 不占文档流
	}
	return n
}

func (f *FloatButton) hitLabel() string {
	if f.HitLabel != "" {
		return f.HitLabel
	}
	return "float-button"
}

func (f *FloatButton) buildButton(ctx *ui.BuildContext, opts floatOpts) *scene.Node {
	shape := opts.shape
	label := opts.label
	if label == "" {
		label = f.hitLabel()
	}
	disabled := f.Disabled || opts.disabled
	onTap := opts.onClick
	if onTap == nil {
		onTap = f.OnClick
	}
	n := buildFloatButtonNode(ctx, floatVisual{
		icon:         f.Icon,
		description:  floatContent(f.Content, f.Description),
		typ:          f.Type,
		shape:        shape,
		badge:        f.Badge,
		label:        label,
		hover:        f.hover && !disabled,
		active:       f.pressed && !disabled,
		groupItem:    opts.groupItem,
		panel:        opts.panel,
		groupTrigger: opts.groupTrigger,
		first:        opts.first,
		last:         opts.last,
		horizontal:   opts.horizontal,
		wave:         &f.wave,
		waveOwner:    &f.wave,
		waveDirty:    f.MarkDirty,
	})
	h := f.tapHandlerPressed(ctx, false, func() {
		if disabled {
			return
		}
		if f.wave.press(ctx.ThemeOr(), false) {
			f.MarkDirty()
		}
		if onTap != nil {
			onTap()
		}
	})
	f.attach(ctx, n, h, false)
	if f.Tooltip != "" {
		if f.tip == nil {
			f.tip = &Tooltip{}
		}
		f.tip.Text = f.Tooltip
		f.tip.Placement = f.TooltipPlacement.overlayPlacement()
		f.tip.Color = f.TooltipColor
		f.tip.wrapNode(ctx, n)
	}
	floatBindBadgeHandlers(ctx, n, label)
	return n
}

// floatBindBadgeHandlers 把按钮已登记的处理器（含 Tooltip 合并后的）复制到
// 角标节点：角标命中标签独立且可溢出按钮根盒，点击/悬停角标仍触发按钮。
func floatBindBadgeHandlers(ctx *ui.BuildContext, root *scene.Node, label string) {
	if ctx == nil || ctx.Input == nil || root == nil {
		return
	}
	h, ok := ctx.Input.Handler(root)
	if !ok {
		return
	}
	badgeLabel := label + "-badge"
	for _, ch := range root.Children() {
		if ch.HitSpec().Label == badgeLabel {
			ctx.Input.Set(ch, h)
		}
	}
}

// buildFloatButtonNode 构建按钮节点（root Stack：底/圆角/阴影 + body +
// content + 角标），不注册处理器/固定项。
func buildFloatButtonNode(ctx *ui.BuildContext, v floatVisual) *scene.Node {
	th := ctx.ThemeOr()
	// antd 6.7.5：FloatButton 内部是 Button（size=large），默认 1px 描边；
	// default hover/active 改描边+前景主色（底色不变），primary hover/active
	// 底色转 PrimaryHover/PrimaryActive（与 Button 组件同一套 token）。
	baseBg := th.Color.Elevated
	bodyBg := baseBg
	fg := th.Color.Text
	borderCol := th.Color.Border
	if v.typ == FloatPrimary {
		baseBg = th.Color.Primary
		bodyBg = baseBg
		fg = th.Color.OnDark
		borderCol = th.Color.Primary
	}
	if v.hover {
		if v.typ == FloatPrimary {
			bodyBg = th.Color.PrimaryHover
			baseBg = bodyBg
			borderCol = th.Color.PrimaryHover
		} else {
			borderCol = th.Color.PrimaryHover
			fg = th.Color.PrimaryHover
		}
	}
	if v.active {
		if v.typ == FloatPrimary {
			bodyBg = th.Color.PrimaryActive
			baseBg = bodyBg
			borderCol = th.Color.PrimaryActive
		} else {
			borderCol = th.Color.PrimaryActive
			fg = th.Color.PrimaryActive
		}
	}

	// ── 内容（icon + description）按 UMD 实测几何定位 ──────────────
	iconName := v.icon
	hasDesc := v.description != ""
	hasIcon := true
	if iconName == "" {
		if hasDesc {
			hasIcon = false
		} else {
			iconName = "file-text"
		}
	}
	const iconSize = float32(18)
	const maxDescW = float32(32) // 按钮宽 40 − content 左右 padding 4×2
	var iconNode, descNode *scene.Node
	var descW, descH float32
	if hasIcon {
		iconNode = (&Icon{Name: iconName, Size: iconSize, Color: fg}).Build(ctx)
	}
	if hasDesc {
		font := ui.FontOf(th, th.Font.SizeSM) // 12
		lineMul := float32(16.0 / 12.0)
		nat := text.LayoutText(v.description, font, text.Options{LineHeight: lineMul})
		descW, descH = nat.Size.W, nat.Size.H
		layout := nat
		if descW > maxDescW {
			descW = maxDescW
			layout = text.LayoutText(v.description, font, text.Options{
				MaxWidth: maxDescW, Align: text.AlignCenter, LineHeight: lineMul,
			})
			descH = layout.Size.H
		}
		descNode = scene.Text(scene.TextSpec{
			Src: v.description, Layout: layout, Color: fg,
			LayoutFont: font, MaxWidth: func() float32 {
				if nat.Size.W > maxDescW {
					return maxDescW
				}
				return 0
			}(),
		})
		descNode.SetSize2(descW, descH)
	}
	const padH, padV = float32(4), float32(2)
	contentW := padH * 2
	if hasIcon {
		contentW = floatMax(contentW, iconSize+padH*2)
	}
	if hasDesc {
		contentW = floatMax(contentW, descW+padH*2)
	}
	contentH := padV * 2
	if hasIcon {
		contentH += iconSize
	}
	if hasDesc {
		contentH += descH
	}
	if contentH < 40 {
		contentH = 40
	}
	content := scene.Stack().SetSize2(contentW, contentH)
	switch {
	case hasIcon && hasDesc:
		free := contentH - (padV*2 + iconSize + descH)
		if free < 0 {
			free = 0
		}
		iconY := padV + free/2
		descY := iconY + iconSize + free/2
		iconNode.SetPositionKeepSize(true).SetStackPosition(geom.Pt((contentW-iconSize)/2, iconY))
		descNode.SetPositionKeepSize(true).SetStackPosition(geom.Pt((contentW-descW)/2, descY))
		content.Add(iconNode, descNode)
	case hasIcon:
		free := contentH - (padV*2 + iconSize)
		if free < 0 {
			free = 0
		}
		iconNode.SetPositionKeepSize(true).SetStackPosition(geom.Pt((contentW-iconSize)/2, padV+free/2))
		content.Add(iconNode)
	case hasDesc:
		free := contentH - (padV*2 + descH)
		if free < 0 {
			free = 0
		}
		descNode.SetPositionKeepSize(true).SetStackPosition(geom.Pt((contentW-descW)/2, padV+free/2))
		content.Add(descNode)
	}

	// ── body / root 尺寸与样式 ─────────────────────────────────────
	radius := float32(20) // circle 50%
	if v.shape == FloatShapeSquare {
		radius = th.Radius.LG // 8
	}
	bodyW, bodyH := float32(40), float32(40)
	bodyRadius := radius
	switch {
	case v.panel:
		bodyW, bodyH = 32, 32
		bodyRadius = th.Radius.SM // 4
	case v.groupTrigger:
		bodyW, bodyH = 40, 40
	case v.groupItem:
		bodyW, bodyH = 40, 40
	default:
		if v.shape == FloatShapeSquare {
			bodyH = floatMax(40, contentH)
		}
	}
	body := scene.Flex(scene.Horizontal, 0)
	body.SetMainAlign(scene.MainCenter)
	body.SetCrossAlign(scene.CrossCenter)
	body.SetSize2(bodyW, bodyH)
	bodyBox := scene.BoxSpec{Fill: scene.Solid(bodyBg), Radius: bodyRadius}
	// 非面板按钮 1px 描边（showProgress 时由 2px 进度环替代，边框透明）。
	if !v.panel && !v.showProgress {
		bodyBox.Border = scene.Stroke(borderCol, 1)
	}
	body.SetBox(bodyBox)
	body.Add(content)

	rootW, rootH := bodyW, bodyH
	if v.panel {
		rootW, rootH = 40, 40
		if !v.last && !v.horizontal {
			rootH = 41
		}
		if !v.last && v.horizontal {
			rootW = 41
		}
	}
	box := scene.BoxSpec{Fill: scene.Solid(baseBg), Radius: radius}
	if v.panel {
		box.Radius = 0
		var c scene.Corners
		if !v.horizontal {
			if v.first {
				c.TL, c.TR = th.Radius.LG, th.Radius.LG
			}
			if v.last {
				c.BL, c.BR = th.Radius.LG, th.Radius.LG
			}
		} else {
			if v.first {
				c.TL, c.BL = th.Radius.LG, th.Radius.LG
			}
			if v.last {
				c.TR, c.BR = th.Radius.LG, th.Radius.LG
			}
		}
		box.Corners = &c
	} else if sh := floatShadow(th); sh != nil {
		box.Shadow = sh
	}
	root := scene.Stack().SetSize2(rootW, rootH)
	root.SetBox(box)
	body.SetPositionKeepSize(true)
	if v.panel {
		body.SetStackPosition(geom.Pt(4, 4))
		root.Add(body)
		if !v.last {
			sep := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)})
			if v.horizontal {
				sep.SetSize2(1, 40)
				sep.SetPositionKeepSize(true).SetStackPosition(geom.Pt(40, 0))
			} else {
				sep.SetSize2(40, 1)
				sep.SetPositionKeepSize(true).SetStackPosition(geom.Pt(0, 40))
			}
			root.Add(sep)
		}
	} else {
		body.SetStackPosition(geom.Pt(0, 0))
		root.Add(body)
	}
	if v.showProgress && !v.panel && v.progress != nil {
		root.Add(floatProgressNode(th, rootW, rootH, radius, v.progress, v.label+"-progress"))
	}
	if v.wave != nil {
		// antd getTargetWaveColor：描边色优先 > 底色 > 主色；progress 描边透明。
		st := ui.Style{Border: borderCol, BorderWidth: 1, Background: bodyBg}
		if v.panel || v.showProgress {
			st.BorderWidth = 0
		}
		waveRadius := radius
		if v.panel {
			waveRadius = 0
		}
		owner := v.waveOwner
		if owner == nil {
			owner = v.wave
		}
		if wn, _ := v.wave.build(ctx, owner, v.waveDirty, geom.Sz(rootW, rootH), 0, waveRadius, waveColorOf(st, th)); wn != nil {
			root.Add(wn)
		}
	}
	if v.badge != nil {
		addFloatBadge(th, root, v.badge, v.shape, v.panel, v.label+"-badge")
	}
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: v.label, Cursor: scene.CursorPointer})
	return root
}

// floatProgressNode 绘制 antd 6.7.5 `.progress` 的 2px 环形进度条：
// conic-gradient 从 12 点顺时针填充 colorPrimary，余量 colorBorderSecondary
// （≈ Split）；圆走解析环扇（AddArcBand），方/圆角方走圆角环 + 楔形裁剪。
// progress 指向实时值（0..1），滚动帧 AfterLayout 更新后 MarkNeedsPaint 即
// 可同帧重绘，不必重建节点。
func floatProgressNode(th *theme.Data, w, h, radius float32, progress *float32, hitLabel string) *scene.Node {
	const ringW = float32(2) // antd lineWidthBold
	node := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		p := float32(0)
		if progress != nil {
			p = *progress
		}
		if p < 0 {
			p = 0
		}
		if p > 1 {
			p = 1
		}
		track := th.Color.Split // colorBorderSecondary（明暗同值）
		primary := th.Color.Primary
		if radius >= w/2-0.01 { // 圆：解析环扇
			cx, cy := w/2, h/2
			rOut := w / 2
			rIn := rOut - ringW
			if rIn < 0 {
				rIn = 0
			}
			cv.FillPath(render.NewPath().AddArcBand(cx, cy, rOut, rOut, rIn, rIn, 0, float32(2*math.Pi)), render.Fill(track))
			if p > 0 {
				sweep := float32(2*math.Pi) * p
				cv.FillPath(render.NewPath().AddArcBand(cx, cy, rOut, rOut, rIn, rIn, -float32(math.Pi)/2, sweep), render.Fill(primary))
			}
			return
		}
		outer := geom.RectXYWH(0, 0, w, h)
		innerR := radius - ringW
		if innerR < 0 {
			innerR = 0
		}
		inner := geom.RectXYWH(ringW, ringW, w-2*ringW, h-2*ringW)
		donut := render.NewPath().AddRRect(outer, radius).AddRRect(inner, innerR)
		cv.FillPath(donut, render.Fill(track).WithFillRule(render.EvenOdd))
		if p <= 0 {
			return
		}
		if p >= 1 {
			cv.FillPath(donut, render.Fill(primary).WithFillRule(render.EvenOdd))
			return
		}
		cx, cy := w/2, h/2
		rr := float32(math.Hypot(float64(w/2), float64(h/2))) + 2
		wedge := render.NewPath().AddSector(cx, cy, rr, rr, -float32(math.Pi)/2, float32(2*math.Pi)*p)
		cv.Save()
		cv.ClipPath(wedge)
		cv.FillPath(donut, render.Fill(primary).WithFillRule(render.EvenOdd))
		cv.Restore()
	}).SetSize2(w, h)
	node.SetHit(scene.HitSpec{Label: hitLabel})
	return node
}

// addFloatBadge 按 antd Badge + FloatButton 覆写几何叠加角标。
func addFloatBadge(th *theme.Data, root *scene.Node, b *FloatButtonBadge, shape FloatButtonShape, panel bool, hitLabel string) {
	if b == nil {
		return
	}
	// 角标容器 = 按钮内容盒：普通按钮 (0,0,40,rootH)；方组面板 (4,4,32,32)。
	boxX, boxY, boxW := float32(0), float32(0), float32(40)
	if panel {
		boxX, boxY, boxW = 4, 4, 32
	}
	bg := th.Color.Danger
	if b.Color != (geom.Color{}) {
		bg = b.Color
	}
	ring := &scene.ShadowSpec{Spread: 1, Color: th.Color.Surface}
	if b.Dot {
		off := float32(5.857864376269049)
		if shape == FloatShapeSquare {
			off = 2.3431457505076194
		}
		// 基础 transform translate(50%,-50%)：圆心在距上/右 off 处。
		x := boxX + boxW - off - 3 + b.Offset.X
		y := boxY + off - 3 + b.Offset.Y
		dot := scene.Box(scene.BoxSpec{Fill: scene.Solid(bg), Radius: 3, Shadow: ring}).SetSize2(6, 6)
		dot.SetPositionKeepSize(true).SetStackPosition(geom.Pt(x, y))
		dot.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorPointer})
		root.Add(dot)
		return
	}
	textLabel, show := floatBadgeLabel(b)
	if !show {
		return
	}
	h := float32(20)
	minW := float32(20)
	if b.Small {
		h, minW = 14, 14
	}
	font := ui.FontOf(th, th.Font.SizeSM)
	layout := text.LayoutText(textLabel, font, text.Options{LineHeight: h / 12.0})
	padX := float32(0)
	if len([]rune(textLabel)) > 1 {
		padX = 8
	}
	w := layout.Size.W + padX*2
	if w < minW {
		w = minW
	}
	node := scene.Stack().SetSize2(w, h)
	node.SetBox(scene.BoxSpec{Fill: scene.Solid(bg), Radius: h / 2, Shadow: ring})
	txt := scene.Text(scene.TextSpec{Src: textLabel, Layout: layout, Color: th.Color.OnDanger})
	txt.SetPositionKeepSize(true).SetStackPosition(geom.Pt((w-layout.Size.W)/2, 0))
	node.Add(txt)
	end, top := float32(-6), float32(-6)
	if panel {
		end, top = -10, -10
	}
	x := boxX + boxW - end - w + b.Offset.X
	y := boxY + top + b.Offset.Y
	node.SetPositionKeepSize(true).SetStackPosition(geom.Pt(x, y))
	node.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorPointer})
	root.Add(node)
}

func floatBadgeLabel(b *FloatButtonBadge) (string, bool) {
	if b == nil || b.Dot {
		return "", false
	}
	limit := b.OverflowCount
	if limit <= 0 {
		limit = 99
	}
	switch {
	case b.Count > limit:
		return fmt.Sprintf("%d+", limit), true
	case b.Count > 0:
		return fmt.Sprintf("%d", b.Count), true
	case b.Count == 0 && b.ShowZero:
		return "0", true
	}
	return "", false
}
