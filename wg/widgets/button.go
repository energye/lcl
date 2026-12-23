package widgets

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Button（对齐 antd v5.29.3）──────────────────────────────────────
//
// antd：<Button type="primary|default|dashed|text|link" danger size shape
//	loading block icon iconPosition autoInsertSpace ghost onClick>
//
// 视觉对齐点（2026-12-08 官方 UMD DOM/token 实测）：主色三态、hover 转
// 主色的描边、text 按钮 0.04 填充底、link 主色文字、danger 系全套交互态
// （outlined hover 边框 colorErrorBorderHover、text hover/active 底色
// colorErrorBg/colorErrorBgActive 且 active 前景保持 hover 色——官方 quirk）、
// 三类 2px 实心底边投影（default rgba(0,0,0,.02) / primary rgba(5,145,255,.1)
// / danger rgba(255,38,5,.06)；text/link/ghost/disabled 无）、禁用专色不降
// 透明度、paddingInline 15（small 7）、两字中文自动插入一个空格（5.29.3
// string 子节点实测无 letter-spacing）、loading 旋转指示。
// 未实现（如实标注）：href 跳转、color×variant、Button.Group、Wave 波纹、
// hover 颜色过渡、:focus-visible 焦点环。

// ButtonType 是按钮类型（antd Button.type）。
type ButtonType uint8

const (
	// TypeDefault 默认按钮（灰底描边）。
	TypeDefault ButtonType = iota
	// TypePrimary 主按钮（主色实心）。
	TypePrimary
	// TypeDashed 虚线按钮。
	TypeDashed
	// TypeText 文字按钮。
	TypeText
	// TypeLink 链接按钮。
	TypeLink
)

// ButtonShape 是按钮形状（antd Button.shape）。
type ButtonShape uint8

const (
	// ShapeDefault 默认圆角。
	ShapeDefault ButtonShape = iota
	// ShapeCircle 圆形（图标按钮常用）。
	ShapeCircle
	// ShapeRound 胶囊形。
	ShapeRound
)

// Button 是按钮。点击与 Enter/Space 走同一个 OnClick。
type Button struct {
	controlBase
	Text    string
	Type    ButtonType
	Size    ui.Size
	Shape   ButtonShape
	Danger  bool // 危险按钮（语义色整体切到 Danger 系）
	Loading bool // 加载中：显示旋转指示并忽略点击
	// LoadingDelay 延迟显示旋转指示（antd loading={{delay}}，毫秒）。
	// >0 时展示前的延迟窗内仍可点击（官方 innerLoading 语义）。
	LoadingDelay time.Duration
	// LoadingIcon 自定义 loading 图标（antd loading={{icon}}）；nil 用内置
	// 旋转指示。图标颜色跟随按钮前景。
	LoadingIcon *Icon
	Block       bool // 宽度占满父级交叉轴
	Disabled    bool
	// HitLabel 自定义命中标签（空 = "button"）。工具条类复合入口用专属
	// 标签（如 zoom-btn）避免被审计启发式当作普通按钮逐个点击。
	HitLabel string
	// Ghost 透明背景（antd background-ghost）：文字/边框按类型取色，
	// 背景恒透明；text/link 变体不允许（忽略，同 antd warn 后不生效）。
	Ghost bool
	// IconPosition 图标位于文字之前（默认）或之后（antd iconPosition）。
	IconPosition ButtonIconPosition
	Icon         *Icon // 图标（Loading 时被旋转指示替代）
	// AutoInsertSpace 两字中文自动插入空格（antd autoInsertSpace）。
	// nil = 默认开启；显式 false 关闭（官方 chinese-space demo）。
	AutoInsertSpace *bool
	OnClick         func()

	wave waveState

	loadAt time.Time
	loadTm *time.Timer

	// 悬停原地刷新所需的当帧快照（见 refreshHoverVisual）。
	visTheme   *theme.Data
	visLoading bool
	labelNode  *scene.Node
	visIcon    *Icon
	iconNode   *scene.Node
}

// ButtonIconPosition 是图标位置（antd Button.iconPosition）。
type ButtonIconPosition uint8

const (
	// IconStart 图标在文字前（默认）。
	IconStart ButtonIconPosition = iota
	// IconEnd 图标在文字后。
	IconEnd
)

// isTwoCNChars 判定恰为两个汉字（antd two-chinese-chars 规则）。
func isTwoCNChars(s string) bool {
	r := []rune(s)
	if len(r) != 2 {
		return false
	}
	for _, c := range r {
		if c < 0x4E00 || c > 0x9FA5 {
			return false
		}
	}
	return true
}

// NewButton 创建默认按钮。
func NewButton(text string) *Button { return &Button{Text: text, Size: ui.SizeMedium} }

// buttonSpinBase 供 ControlGroup/auxiliary 逻辑复用
var buttonSpinBase = time.Now()

// variantOf 把 antd type 映射到样式系统的 Variant。
func (b *Button) variantOf() ui.Variant {
	switch b.Type {
	case TypePrimary:
		return ui.VariantSolid
	case TypeDashed:
		return ui.VariantDashed
	case TypeText:
		return ui.VariantGhost
	case TypeLink:
		return ui.VariantLink
	}
	return ui.VariantOutline
}

// autoSpace 报告是否启用两字中文自动空格（antd autoInsertSpace 默认 true）。
func (b *Button) autoSpace() bool {
	return b.AutoInsertSpace == nil || *b.AutoInsertSpace
}

// loadingNow 报告当前是否处于"旋转指示已显示"的加载态。
//
// antd loading.delay：delay>0 时展示延迟、延迟窗内点击仍有效；本函数是
// 点击/键盘/动画的唯一判定源（Build 侧负责到点标脏重建）。
func (b *Button) loadingNow() bool {
	if !b.Loading {
		return false
	}
	if b.LoadingDelay <= 0 {
		return true
	}
	return !b.loadAt.IsZero() && time.Since(b.loadAt) >= b.LoadingDelay
}

// loadingView 结算延迟显示并在需要时排定到点重建，返回本次渲染是否显示
// 旋转指示（UI 线程定时器，见 uiTimer）。
func (b *Button) loadingView(ctx *ui.BuildContext) bool {
	if !b.Loading {
		b.loadAt = time.Time{}
		if b.loadTm != nil {
			b.loadTm.Stop()
			b.loadTm = nil
		}
		return false
	}
	if b.LoadingDelay <= 0 {
		return true
	}
	if b.loadAt.IsZero() {
		b.loadAt = time.Now()
		uiTimer(ctx, &b.loadTm, b.LoadingDelay, b.MarkDirty)
	}
	return time.Since(b.loadAt) >= b.LoadingDelay
}

// dangerize 把解析后的配色整体切到 Danger 系（antd color=danger 语义）。
// 规则照 5.29.3：禁用优先（全灰）；实心=solid 只换底；描边/虚线 hover
// 前景 colorErrorHover、边框 colorErrorBorderHover、底保持白；text hover/
// active 带 colorErrorBg/colorErrorBgActive 底且 active 前景保持 hover 色
// （官方 quirk）；link 只换前景。
func (b *Button) dangerize(th *theme.Data, st ui.Style, v ui.Variant, s ui.Status) ui.Style {
	c := th.Color
	if s == ui.StatusDisabled {
		return st
	}
	switch v {
	case ui.VariantSolid:
		st.Background, st.Foreground, st.Border = c.Danger, c.OnDanger, c.Danger
		switch s {
		case ui.StatusHover:
			st.Background = c.DangerHover
		case ui.StatusActive:
			st.Background = c.DangerActive
		}
	case ui.VariantOutline, ui.VariantDashed:
		st.Foreground, st.Border = c.Danger, c.Danger
		switch s {
		case ui.StatusHover:
			st.Foreground, st.Border = c.DangerHover, c.DangerBorderHover
		case ui.StatusActive:
			st.Foreground, st.Border = c.DangerActive, c.DangerActive
		}
	case ui.VariantGhost: // antd type=text
		st.Foreground = c.Danger
		switch s {
		case ui.StatusHover:
			st.Foreground, st.Background = c.DangerHover, c.DangerBg
		case ui.StatusActive:
			st.Foreground, st.Background = c.DangerHover, c.DangerBgActive
		}
	case ui.VariantLink:
		st.Foreground = c.Danger
		switch s {
		case ui.StatusHover:
			st.Foreground = c.DangerHover
		case ui.StatusActive:
			st.Foreground = c.DangerActive
		}
	}
	return st
}

// shadowOf 返回 antd 按钮投影（box-shadow `0 2px 0 <色>`：dy=2、0 模糊、
// 0 spread 的实心底边）；text/link/ghost/disabled 无投影。
func (b *Button) shadowOf(th *theme.Data, v ui.Variant, s ui.Status) *scene.ShadowSpec {
	if s == ui.StatusDisabled || v == ui.VariantGhost || v == ui.VariantLink {
		return nil
	}
	if b.Ghost {
		return nil
	}
	col := th.Color.ControlTmpOutline // default（含 dashed）
	switch {
	case b.Danger:
		col = th.Color.ErrorOutline
	case v == ui.VariantSolid:
		col = th.Color.ControlOutline
	}
	return &scene.ShadowSpec{Dy: 2, Color: col}
}

// styleFor 结算当前状态下的按钮样式（Build 与悬停原地刷新共用）。
func (b *Button) styleFor(th *theme.Data, loading bool) (ui.Style, ui.Variant, ui.Status) {
	v := b.variantOf()
	// antd loading 不是禁用态：保持类型色，仅 opacity 0.65 + 忽略点击
	//（延迟窗内 innerLoading 未生效，点击仍有效）。
	st := ui.StyleOf(th, v, b.Size, b.states(b.Disabled))
	status := st2status(b.states(b.Disabled))
	if b.Danger {
		st = b.dangerize(th, st, v, status)
	}
	if loading {
		st.Opacity = 0.65
	}
	// antd ghost：背景恒透明；text/link 变体忽略 ghost。禁用专色来自
	// antd ghost 分支（colorTextDisabled/colorBorder），loading 不参与。
	if b.Ghost && v != ui.VariantGhost && v != ui.VariantLink {
		st.Background = geom.Color{}
		switch {
		case b.Disabled:
			st.Foreground, st.Border = th.Color.BorderStrong, th.Color.Border
		case b.Danger:
			st.Foreground, st.Border = th.Color.Danger, th.Color.Danger
			switch status {
			case ui.StatusHover:
				st.Foreground, st.Border = th.Color.DangerHover, th.Color.DangerHover
			case ui.StatusActive:
				st.Foreground, st.Border = th.Color.DangerActive, th.Color.DangerActive
			}
		case v == ui.VariantSolid:
			st.Foreground, st.Border = th.Color.Primary, th.Color.Primary
			switch status {
			case ui.StatusHover:
				st.Foreground, st.Border = th.Color.PrimaryHover, th.Color.PrimaryHover
			case ui.StatusActive:
				st.Foreground, st.Border = th.Color.PrimaryActive, th.Color.PrimaryActive
			}
		default:
			// default ghost：文字/边框 = colorBgContainer（Surface 白），无 hover 变化。
			st.Foreground, st.Border = th.Color.Surface, th.Color.Surface
		}
	}
	return st, v, status
}

// refreshHoverVisual 原地刷新悬停视觉（不触发根组件重建/整页重绘）。
// 保留 Dropdown.Button 组合按钮在节点上写入的分角圆角。
func (b *Button) refreshHoverVisual(node *scene.Node) {
	if node == nil || b.visTheme == nil {
		b.MarkDirty()
		return
	}
	th := b.visTheme
	st, v, status := b.styleFor(th, b.visLoading)
	spec := scene.BoxSpec{Fill: scene.Solid(st.Background), Radius: st.Radius}
	h := ui.MetricsFor(th, b.Size).Height
	switch b.Shape {
	case ShapeCircle, ShapeRound:
		spec.Radius = h / 2
	}
	if st.BorderWidth > 0 {
		if st.Dashed {
			spec.Border = render.Dashed(st.Border, st.BorderWidth, 5, 3)
		} else {
			spec.Border = scene.Stroke(st.Border, st.BorderWidth)
		}
	}
	spec.Shadow = b.shadowOf(th, v, status)
	if old := node.Box(); old != nil {
		spec.Corners = old.Corners
	}
	node.SetBox(spec)
	if b.labelNode != nil {
		if old := b.labelNode.Text(); old != nil {
			ts := *old
			ts.Color = st.Foreground
			b.labelNode.SetTextPaint(ts)
		}
	}
	if b.visIcon != nil {
		b.visIcon.Color = st.Foreground
		if b.iconNode != nil {
			b.iconNode.MarkNeedsPaint()
		}
	}
}

// Build 实现 ui.Widget。
func (b *Button) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	loading := b.loadingView(ctx)
	st, v, status := b.styleFor(th, loading)
	b.visTheme, b.visLoading = th, loading
	b.labelNode, b.visIcon, b.iconNode = nil, nil, nil
	m := ui.MetricsFor(th, b.Size)
	font := ui.FontOf(th, m.Font)

	// 两字中文（antd two-chinese-chars 实测）：string 单子节点、无 icon、
	// 非 text/link、autoInsertSpace 开 → 两字之间插入 1 个 ASCII 空格；
	// 5.29.3 真实 DOM 的 letter-spacing 为 normal（0.34em 规则因 textContent
	// 已含空格永不触发，官方 quirk），wg 不做字距。
	needInserted := b.Icon == nil && v != ui.VariantGhost && v != ui.VariantLink
	label := b.Text
	if needInserted && b.autoSpace() && isTwoCNChars(b.Text) {
		r := []rune(b.Text)
		label = string(r[0]) + " " + string(r[1])
	}
	layout := text.LayoutText(label, font, text.Options{})
	textW := layout.Size.W

	// 内容宽度：图标(或 loading) + 间距 + 文本。antd：图标 1em（=contentFontSize），
	// iconGap = marginXS(8) 所有尺寸一致。
	var iconW float32
	if loading || b.Icon != nil {
		iconW = m.Font
	}
	gap := float32(0)
	if iconW > 0 && b.Text != "" {
		gap = th.Space.MD
	}
	innerW := iconW + gap + textW
	// antd icon-only：无文字且带图标时宽 = 控件高（含 1px 边框盒）。
	iconOnly := b.Text == "" && iconW > 0
	h := m.Height
	// 所有类型含 1px 边框盒（text/link 为透明边框，仍占位——官方实测）。
	const bw = float32(1)
	var w float32
	switch {
	case iconOnly:
		w = h
	case b.Shape == ShapeCircle:
		// antd circle：padding-inline 0、min-width = 控件高。
		w = innerW + 2*bw
		if w < h {
			w = h
		}
	default:
		w = innerW + m.Padding.Min.X + m.Padding.Max.X + 2*bw
	}
	spec := scene.BoxSpec{Fill: scene.Solid(st.Background), Radius: st.Radius}
	switch b.Shape {
	case ShapeCircle, ShapeRound:
		spec.Radius = h / 2
	}
	if st.BorderWidth > 0 {
		if st.Dashed {
			spec.Border = render.Dashed(st.Border, st.BorderWidth, 5, 3)
		} else {
			spec.Border = scene.Stroke(st.Border, st.BorderWidth)
		}
	}
	spec.Shadow = b.shadowOf(th, v, status)
	n := scene.Box(spec)
	if b.Block {
		// antd block：width:100%（与父级主轴方向无关；flex 权重在纵向
		// 容器里分配高度，会把按钮压成 0 高——用 fillWidth 表达宽度语义）。
		n.SetFillWidth(true)
	} else {
		n.SetWidth(w)
	}
	n.SetHeight(h)
	n.SetOpacity(st.Opacity)
	// 内容区 = 边框内 + 水平内距；内容行由布局居中（见下），垂直居中
	// 由 Box 对齐负责（内容行高 = 行高，不占满按钮高）。
	padX := m.Padding.Min.X
	if iconOnly || b.Shape == ShapeCircle {
		padX = 0 // antd：icon-only 与 circle 的 padding-inline 为 0
	}
	n.SetPadding(geom.InLTRB(bw+padX, 0, bw+padX, 0))
	n.SetAlign(scene.Center)
	hitLabel := "button"
	if b.HitLabel != "" {
		hitLabel = b.HitLabel
	}
	hit := scene.HitSpec{
		Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorPointer,
		Disabled: b.Disabled,
	}
	if loading && !b.Disabled {
		// antd -loading：cursor default（显式箭头声明，交互自检认可）。
		hit.Cursor = scene.CursorArrow
	}
	n.SetHit(hit)

	// 内容行：图标 + 文字交给布局居中（antd inline-flex justify-content:
	// center + gap）。居中必须发生在**布局时**——Block/被拉伸后的最终宽
	// 由布局给出，Build 时按自然宽手算偏移会让文字贴左（真窗复验 bug）。
	content := scene.Flex(scene.Horizontal, gap)
	content.SetMainAlign(scene.MainCenter)
	content.SetCrossAlign(scene.CrossCenter)
	content.SetFillWidth(true)
	addIcon := func() {
		if iconW == 0 {
			return
		}
		ic := b.iconFor(ctx, loading, st.Foreground)
		in := ic.Build(ctx)
		b.visIcon, b.iconNode = ic, in
		content.Add(in)
	}
	addLabel := func() {
		if label == "" {
			return
		}
		lab := scene.Text(scene.TextSpec{Src: label, Layout: layout, Color: st.Foreground})
		lab.SetHit(scene.HitSpec{Label: "button-label"}) // 定位锚（DeferToChild）
		b.labelNode = lab
		content.Add(lab)
	}
	if b.IconPosition == IconEnd && iconW > 0 && label != "" {
		addLabel()
		addIcon()
	} else {
		addIcon()
		addLabel()
	}
	n.Add(content)
	// Wave 波纹（antd：text/link 不包 Wave；loading/禁用由 activate 拦截）。
	if wn, _ := b.wave.build(ctx, b, b.MarkDirty, geom.Sz(w, h), bw+padX, spec.Radius, waveColorOf(st, th)); wn != nil {
		n.Add(wn)
	}

	activate := func() {
		if b.Disabled || b.loadingNow() {
			return
		}
		if v != ui.VariantGhost && v != ui.VariantLink && b.wave.press(th, false) {
			b.MarkDirty()
		}
		if b.OnClick != nil {
			b.OnClick()
		}
	}
	h2 := b.tapHandlerPressed(ctx, b.Disabled || loading, activate)
	h2.Key = func(e *input.KeyEvent) bool {
		if e.Kind == input.KeyUp || b.Disabled || b.loadingNow() {
			return false
		}
		if e.Code == input.CodeEnter || e.Code == input.CodeSpace {
			activate()
			return true
		}
		if ctx.Focus != nil {
			return ctx.Focus.HandleKey(e)
		}
		return false
	}
	b.attach(ctx, n, h2, !b.Disabled)
	b.setHoverVisual(func(node *scene.Node, hover bool) {
		b.refreshHoverVisual(node)
	})

	// Loading 旋转由 Icon 自持（见 icon.go：Icon{Spin} 内建节点级 Ticker，
	// 逐帧只标图标自身脏、被裁剪出视口零标脏）；Button 不再声明任何
	// 整窗动画通道——自定义 LoadingIcon 是否旋转由它自己的 Spin 决定
	//（antd loading={{icon}} 同语义）。
	return n
}

// iconFor 返回图标：Loading 时用自定义/内置旋转指示，否则用户图标；
// 颜色一律取当帧解析后的前景（antd currentColor 语义）。
func (b *Button) iconFor(ctx *ui.BuildContext, loading bool, fg geom.Color) *Icon {
	m := ui.MetricsFor(ctx.ThemeOr(), b.Size)
	if loading {
		if b.LoadingIcon != nil {
			ic := *b.LoadingIcon
			if ic.Size <= 0 {
				ic.Size = m.Font
			}
			ic.Color = fg
			return &ic
		}
		return &Icon{Name: "loading", Size: m.Font, Color: fg, Spin: true}
	}
	ic := *b.Icon
	if ic.Size <= 0 {
		ic.Size = m.Font
	}
	ic.Color = fg
	return &ic
}

// st2status 把状态位集折成单值（避免在外部重复优先级逻辑）。
func st2status(s ui.StateSet) ui.Status { return s.Status() }
