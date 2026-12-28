// Package widgets 的 P2 展示型组件。
//
// 这一组都是"纯呈现"组件：读主题 token、把 props 折成 scene 节点，
// 不持有像素、不碰 lcl。需要交互的组件挂 Handler，图形（Spin 等）
// 走 CustomPaintNode + render.Canvas——这是 C17 允许的录制通道。
package widgets

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Card ───────────────────────────────────────────────────────────

// Card 是一张带标题、封面与可选底部操作区的卡片。
//
// 对齐 antd 5.29.3 Card（components/card）：外层描边/阴影 + 分段结构
// head→cover→body→actions，各段自带内距（正文 24、头部 0 24、操作区
// 12 上下），分隔线一律 colorBorderSecondary（wg 键 Color.Split）。
type Card struct {
	Title   ui.Widget
	Content ui.Widget
	Footer  ui.Widget
	// Cover 封面区（antd Card.cover）：位于头部之后、正文之前，**全面宽**
	// 无内边距（官方 `> * width:100%`）；描边形态下左右（及无头部时顶部）
	// 出血 1px 覆盖卡片边框（官方 margin:-1px）。
	Cover ui.Widget
	// Actions 操作区（antd Card actions）：正文之后，顶部通栏 1px 分隔线、
	// 逐项等分（官方 li width 100/n%）、项间 1px 竖线、项内容居中，
	// 行高 46（li margin 12 0 + 行盒 22）。悬停变主色依赖官方 CSS 继承，
	// 任意 widget 无法统一着色——由操作项组件自管（对齐卡如实标注）。
	Actions []ui.Widget
	// Padding 正文段内边距（antd body padding，官方默认 24）。
	Padding geom.Insets
	// Elevated 投影（antd variant="borderless" 等价：无边框 + 阴影；
	// 默认 false = outlined：1px colorBorderSecondary 边框、无阴影）。
	Elevated bool
}

// NewCard 创建卡片（默认 outlined：描边无阴影，与官方默认一致）。
func NewCard(content ui.Widget) *Card { return &Card{Content: content} }

// cardBorderDeflate 是描边形态下分段内容相对卡片外缘的 1px 让位
// （官方 border-box：内容盒在边框内侧）。
const cardBorderDeflate = float32(1)

// Build 实现 ui.Widget。
func (c Card) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	pad := c.Padding
	if pad == (geom.Insets{}) {
		pad = geom.InLTRB(th.Space.XXL, th.Space.XXL, th.Space.XXL, th.Space.XXL)
	}
	spec := scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Radius: th.Radius.LG,
	}
	if c.Elevated {
		// 官方 boxShadowTertiary 三层；引擎单层阴影，取 Elevation[0] 近似。
		if e := th.ElevationAt(0); e.Color.A > 0 {
			spec.Shadow = &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
		}
	} else {
		spec.Border = scene.Stroke(th.Color.Split, 1)
	}
	col := scene.Flex(scene.Vertical, 0)
	col.SetCrossAlign(scene.CrossStretch)
	col.SetFillWidth(true)
	if c.Title != nil {
		col.Add(c.buildHead(ctx, th))
	}
	if c.Cover != nil {
		cover := buildChild(ctx, c.Cover)
		// 官方 cover 左右 -1 出血（覆盖侧边框）；无头部时顶部也 -1
		//（覆盖顶边框，圆角由封面内容自身承担——见对齐卡已知差异）。
		var m geom.Insets
		if !c.Elevated {
			m.Left, m.Right = -cardBorderDeflate, -cardBorderDeflate
			if c.Title == nil {
				m.Top = -cardBorderDeflate
			}
		}
		cover.SetMargin(m)
		cover.SetHit(scene.HitSpec{Label: "card-cover"}) // 被动定位锚
		col.Add(cover)
	}
	body := scene.Box(scene.BoxSpec{})
	body.SetPadding(pad)
	bcol := scene.Flex(scene.Vertical, th.Space.MD)
	bcol.SetCrossAlign(scene.CrossStretch)
	if c.Content != nil {
		bcol.Add(buildChild(ctx, c.Content))
	}
	if c.Footer != nil {
		bcol.Add(buildChild(ctx, c.Footer))
	}
	body.Add(bcol)
	body.SetHit(scene.HitSpec{Label: "card-body"})
	col.Add(body)
	if len(c.Actions) > 0 {
		col.Add(c.buildActions(ctx, th))
	}
	n := scene.Box(spec, col)
	if !c.Elevated {
		// 官方 border-box：分段从边框内侧起算（正文内距 24 → 距外缘 25）。
		n.SetPadding(geom.InLTRB(cardBorderDeflate, cardBorderDeflate, cardBorderDeflate, cardBorderDeflate))
	}
	// 定位锚（自动化测试选择器；DeferToChild 不参与命中，不影响交互）。
	n.SetHit(scene.HitSpec{Label: "card"})
	return n
}

// buildHead 构建头部段：标题行（min-height 55、内距 0 24、垂直居中）+ 通栏
// 1px 底边 = 官方 headerHeight 56；header marginBottom -1（官方消缝，
// 后续段与底边线重叠 1px）。
func (c Card) buildHead(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	row := scene.Flex(scene.Horizontal, 0)
	row.SetCrossAlign(scene.CrossCenter)
	row.SetFillWidth(true)
	row.SetMinSize(0, 55)
	row.SetPadding(geom.InLTRB(th.Space.XXL, 0, th.Space.XXL, 0))
	row.Add(buildChild(ctx, c.Title))
	head := scene.Flex(scene.Vertical, 0)
	head.SetCrossAlign(scene.CrossStretch)
	head.Add(row)
	divider := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetHeight(1)
	divider.SetHit(scene.HitSpec{Label: "card-divider"}) // 被动定位锚
	head.Add(divider)
	head.SetMargin(geom.InLTRB(0, 0, 0, -1))
	head.SetHit(scene.HitSpec{Label: "card-head"})
	return head
}

// buildActions 构建操作区：bg=Surface 底角圆角 + 顶部通栏 1px 分隔线 +
// 高 46 行（官方 ul 47 = border 1 + li 22 + margin 12×2）；逐项等分，
// 项间 1px 竖线（22 高），项内容居中、光标 Pointer。
func (c Card) buildActions(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	box := scene.Box(scene.BoxSpec{
		Fill:    scene.Solid(th.Color.Surface),
		Corners: &scene.Corners{BR: th.Radius.LG, BL: th.Radius.LG},
	})
	col := scene.Flex(scene.Vertical, 0)
	col.SetCrossAlign(scene.CrossStretch)
	col.SetFillWidth(true)
	divider := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetHeight(1)
	divider.SetHit(scene.HitSpec{Label: "card-actions-divider"}) // 被动定位锚
	col.Add(divider)
	row := scene.Flex(scene.Horizontal, 0)
	row.SetCrossAlign(scene.CrossCenter)
	row.SetMinSize(0, 46)
	for i, act := range c.Actions {
		if i > 0 {
			sep := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(1, 22)
			sep.SetHit(scene.HitSpec{Label: "card-action-sep"}) // 被动定位锚
			row.Add(sep)
		}
		item := scene.Box(scene.BoxSpec{})
		item.SetFlex(1, scene.FlexTight)
		item.SetAlign(scene.Center)
		item.Add(buildChild(ctx, act))
		item.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "card-action-item", Cursor: scene.CursorPointer})
		row.Add(item)
	}
	col.Add(row)
	box.Add(col)
	box.SetHit(scene.HitSpec{Label: "card-actions"})
	return box
}

// ── Badge / Tag ────────────────────────────────────────────────────

// Badge 是角标（小圆点或数字），常作为其它组件的装饰子组件。
type Badge struct {
	Text      string
	Count     int
	Dot       bool
	Color     geom.Color
	TextColor geom.Color
	// Status 语义色（antd Badge.status）：Success 绿 / Processing 主色 /
	// Error 红。显式 Color 优先于 Status。
	Status BadgeStatus
	// Child 被包裹组件（antd Badge 核心用法）：角标叠加在其右上角
	// （Stack 布局，角标偏移 (childW-6, -6) 出血）。nil 时独立渲染。
	Child ui.Widget
	// OverflowCount 显示上限（antd overflowCount，默认 99）：超过显示
	// "N+"。Count>上限时钳制。
	OverflowCount int
}

// BadgeStatus 是徽标语义（antd Badge.status）。
type BadgeStatus uint8

const (
	// BadgeStatusDefault 无语义（Danger 红底，与 Count/Text 一致）。
	BadgeStatusDefault BadgeStatus = iota
	// BadgeStatusSuccess 成功绿。
	BadgeStatusSuccess
	// BadgeStatusProcessing 处理中主色。
	BadgeStatusProcessing
	// BadgeStatusError 错误红（与默认同色，显式声明用）。
	BadgeStatusError
)

// statusFill 折算 Status 语义底色（Color 显式时优先）。
func (b Badge) statusFill(th *theme.Data) geom.Color {
	if b.Color != (geom.Color{}) {
		return b.Color
	}
	switch b.Status {
	case BadgeStatusSuccess:
		return th.Color.Success
	case BadgeStatusProcessing:
		return th.Color.Primary
	case BadgeStatusError:
		return th.Color.Danger
	}
	return th.Color.Danger // Default：红底与 Count/Text 默认一致
}

// Build 实现 ui.Widget。
func (b Badge) Build(ctx *ui.BuildContext) *scene.Node {
	badge := b.badgeNode(ctx)
	if b.Child == nil {
		return badge
	}
	// 包裹形态（antd Badge 核心用法）：Stack = Child + 角标叠右上角。
	//
	// 定位前必须先测量：Build 期节点尚未 Layout，Size() 恒为 0——直接
	// 读会把容器退化成 16×16 兜底、角标落点偏到盒中点（真窗实证：头像
	// 包裹在容器内错位、圆点/数字位置全错）。Layout(Unbounded) 取自然
	// 尺寸后再定位，子节点随后按 Stack 约束重排，无副作用。
	child := buildChild(ctx, b.Child)
	child.Layout(scene.Unbounded())
	badge.Layout(scene.Unbounded())
	cw, ch := child.Size().W, child.Size().H
	bw, bh := badge.Size().W, badge.Size().H
	stack := scene.Stack().SetSize2(cw, ch)
	child.SetPositionKeepSize(true)
	child.SetStackPosition(geom.Pt(0, 0))
	stack.Add(child)
	badge.SetPositionKeepSize(true)
	// antd 5.29.3：absolute; top:0; right:0; transform: translate(50%,-50%)
	// ——角标中心落在子元素右上角。
	badge.SetStackPosition(geom.Pt(cw-bw/2, -bh/2))
	stack.Add(badge)
	stack.SetHit(scene.HitSpec{Label: "badge-wrap", Behavior: scene.HitDeferToChild})
	return stack
}

// badgeNode 构建角标本体（Dot 圆点 / 文本条）。
func (b Badge) badgeNode(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	fill := b.statusFill(th)
	if b.Dot {
		dot := scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Radius: th.Radius.Pill}).SetSize2(8, 8)
		dot.SetHit(scene.HitSpec{Label: "badge"})
		return dot
	}
	label := b.Text
	if label == "" && b.Count > 0 {
		// antd overflowCount 语义：超过上限显示 "N+"（默认 99）。
		limit := b.OverflowCount
		if limit <= 0 {
			limit = 99
		}
		if b.Count > limit {
			label = fmt.Sprintf("%d+", limit)
		} else {
			label = fmt.Sprintf("%d", b.Count)
		}
	}
	font := ui.FontOf(th, th.Font.SizeXS)
	layout := text.LayoutText(label, font, text.Options{})
	w := layout.Size.W + th.Space.MD
	h := layout.Size.H + th.Space.XS*2
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Radius: h / 2}).SetSize2(w, h)
	fg := b.TextColor
	if fg == (geom.Color{}) {
		fg = th.Color.OnDanger
	}
	t := scene.Text(scene.TextSpec{Src: label, Layout: layout, Color: fg})
	t.SetMargin(geom.InLTRB(th.Space.SM, (h-layout.Size.H)/2, 0, 0))
	n.Add(t)
	n.SetHit(scene.HitSpec{Label: "badge"})
	return n
}

// Tag 是标签（浅底圆角文字）。指针接收器：closable/checkable 需要跨
// Build 持有手势与选中态（值接收器的字段写入不落回源实例）。
type Tag struct {
	controlBase
	Text  string
	Color geom.Color // 零值时取主题默认灰底
	// Closable 可关闭：右侧 × 图标（复用 Icon 组件 close 图元），
	// 点击触发 OnClose（antd closable）。
	Closable bool
	// Checkable 可选中：点击切换选中态（选中=主色实底+白字，
	// antd checkable 选中态）；未选保持默认灰底。OnCheck 回调切换值。
	Checkable bool
	Checked   bool
	// Preset 预设色名（antd color 预设值）："success"/"error"/
	// "warning"/"processing"/"default"；设置后按语义色渲染（浅底+
	// 同色文字+淡描边），Preset 解析优先于显式 Color。
	Preset  string
	OnClose func()
	OnCheck func(bool)
}

// presetColor 把预设色名解析为语义色（零值=未匹配）。
func presetColor(th *theme.Data, name string) geom.Color {
	switch name {
	case "success":
		return th.Color.Success
	case "error":
		return th.Color.Danger
	case "warning":
		return th.Color.Warning
	case "processing":
		return th.Color.Primary
	}
	return geom.Color{}
}

// Build 实现 ui.Widget。
//
// antd Tag 两态：**默认**（无 color）= 灰底 colorFillQuaternary + colorBorder
// 描边 + colorText 文字；**彩色**（显式 Color 或 Preset 预设色）= 浅底
// （基色 40% 透明）+ 同色文字 + 基色淡描边。checkable 选中态=主色实底+
// 白字；closable=右侧 × 图标。
func (t *Tag) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	base := t.Color
	if t.Preset != "" {
		base = presetColor(th, t.Preset)
	}
	textColor, fillColor, borderColor := th.Color.Text, th.Color.SurfaceSunken, th.Color.Border
	if base != (geom.Color{}) {
		textColor = base
		fillColor = base.WithAlpha(40)
		borderColor = base.WithAlpha(80)
	}
	// checkable 选中态：antd 主色实底+白字。
	selected := t.Checkable && t.Checked
	if selected {
		textColor, fillColor = th.Color.OnPrimary, th.Color.Primary
		borderColor = th.Color.Primary
	}
	font := ui.FontOf(th, th.Font.SizeSM)
	layout := text.LayoutText(t.Text, font, text.Options{})
	// antd Tag 度量：padding 0 7px（左右各 7）、line-height 20、含 1px 边框
	// 总高 22。此前水平内边距只有 Space.MD=8（左右各 4）、高 = 行高+4≈18，
	// 比 antd 小一圈——绿底可见面积偏小，换到更密的雅黑中文后"活跃"两字
	// 几乎占满整框（--audit 绿底占比 0.256 < 0.30）。对齐 antd 后内边距与
	// 高度都到位，绿底占比回到 0.31+。
	const tagPadX = 7
	const tagHeight = 22
	contentW := layout.Size.W + tagPadX*2
	if t.Closable {
		contentW += 16 // × 命中热区（右缘 16px）
	}
	h := float32(tagHeight)
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(fillColor), Border: scene.Stroke(borderColor, 1), Radius: th.Radius.SM}).SetSize2(contentW, h)
	label := scene.Text(scene.TextSpec{Src: t.Text, Layout: layout, Color: textColor})
	label.SetMargin(geom.InLTRB(tagPadX, (h-layout.Size.H)/2, 0, 0))
	n.Add(label)
	var closeIcon *scene.Node
	if t.Closable {
		// × 是右缘 16px 宽的**独立命中热区**（antd 的 × 点击区；与
		// input-clear / select-tag-x 同款子节点模式）。旧方案"根节点单手势
		// 按坐标分流"会让框体也挂指针处理器、却无法表达 body/× 两种光标；
		// 独立热区同时给出正确的点击范围与 CursorPointer。
		closeIcon = scene.Box(scene.BoxSpec{}).SetSize2(16, h)
		closeIcon.SetPositionKeepSize(true)
		closeIcon.SetStackPosition(geom.Pt(contentW-16, 0))
		closeIcon.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "tag-close", Cursor: scene.CursorPointer})
		ix := ctx.Build((&Icon{Name: "close", Size: 12, Color: th.Color.TextFaint}))
		ix.SetPositionKeepSize(true)
		ix.SetStackPosition(geom.Pt(2, (h-12)/2))
		closeIcon.Add(ix)
		n.Add(closeIcon)
	}
	// 命中：整框 HitOpaque；checkable 的根节点接管点击切换，closable 的 ×
	// 是独立子节点（关闭不冒泡到根）。光标：checkable → Pointer；
	// 仅 closable 的框体 → 显式箭头（交互容器，但 body 本身不可点）。
	rootCursor := scene.CursorArrow
	if t.Checkable {
		rootCursor = scene.CursorPointer
	}
	n.SetHit(scene.HitSpec{Label: "tag", Behavior: scene.HitOpaque, Cursor: rootCursor})
	if closeIcon != nil && ctx.Input != nil {
		onClose := t.OnClose
		ctx.Input.Set(closeIcon, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			if onClose != nil {
				onClose()
			}
			return true
		}})
	}
	if t.Checkable {
		// 走标准 attach 接线：InvalidateRoot 帧请求 + ctlKey 钉实例身份
		// （缺 ctlKey 时重建被 hover 差分误判为悬停迁移，事件路由不稳定）。
		hnd := t.tapHandler(ctx, false, func() {
			t.Checked = !t.Checked
			t.MarkDirty()
			if t.OnCheck != nil {
				t.OnCheck(t.Checked)
			}
		})
		t.attach(ctx, n, hnd, false)
	}
	return n
}

// ── Avatar ─────────────────────────────────────────────────────────

// AvatarSize 是预设尺寸档（antd Avatar size="small"|"default"|"large"）。
//
// 与数值 Size 的区别不只是大小而是字号语义（antd 5.29.3 双通道，
// 5x.ant.design 计算样式实测）：命名尺寸文字恒 14px、图标 14/18/24px；
// 数值尺寸文字固定 18px、图标 size/2。
type AvatarSize uint8

const (
	// AvatarSizeUnset 未设：按数值 Size 或 Group 上下文，最后默认 32。
	AvatarSizeUnset AvatarSize = iota
	// AvatarSizeSmall 小号 24（antd controlHeightSM）。
	AvatarSizeSmall
	// AvatarSizeDefault 默认 32（antd controlHeight）。
	AvatarSizeDefault
	// AvatarSizeLarge 大号 40（antd controlHeightLG）。
	AvatarSizeLarge
)

// avatarSizePx 返回预设档直径（antd containerSize/SM/LG）。
func avatarSizePx(p AvatarSize) float32 {
	switch p {
	case AvatarSizeSmall:
		return 24
	case AvatarSizeLarge:
		return 40
	}
	return 32
}

// AvatarShape 是头像形状（antd shape）。
type AvatarShape uint8

const (
	// AvatarShapeUnset 未设：继承 Group，最后圆形。
	AvatarShapeUnset AvatarShape = iota
	// AvatarShapeCircle 圆形（半径 50%）。
	AvatarShapeCircle
	// AvatarShapeSquare 方形（圆角按尺寸档 6/8/4）。
	AvatarShapeSquare
)

// avatarCtxKey 是 AvatarGroup 向子头像下传上下文的 Inherited 键
// （antd AvatarContext 等价：组尺寸/形状与"是否在组内"）。
type avatarCtxKey struct{}

// avatarCtx 是组上下文值。
type avatarCtx struct {
	size    float32 // 数值尺寸（>0 生效）
	preset  AvatarSize
	shape   AvatarShape
	inGroup bool // 组内头像画 1px colorBorderBg 边框（重叠分隔环）
}

// avatarCtxFrom 读取当前 Build 作用域内的组上下文。
func avatarCtxFrom(ctx *ui.BuildContext) (avatarCtx, bool) {
	if ctx == nil || ctx.Inherited == nil {
		return avatarCtx{}, false
	}
	v, ok := ctx.Inherited(avatarCtxKey{}).(avatarCtx)
	return v, ok
}

// Avatar 是圆形/方形头像：文字、图标或图片（antd Avatar）。
type Avatar struct {
	controlBase
	// Text 头像文字（antd children）：**完整渲染**，超宽时按 Gap 等比
	// 缩小（antd transform: scale() 语义），不做首字符截断。
	Text string
	// Size 数值直径（antd size={number}）；0 时按 SizePreset/组上下文/
	// 默认 32 解析。
	Size float32
	// SizePreset 预设尺寸档（antd size="small"|"default"|"large"）。
	SizePreset AvatarSize
	// Shape 形状（antd shape，默认圆形）。
	Shape AvatarShape
	// Gap 文字距左右边界（antd gap，默认 4）：文字宽于 size-2×Gap 时
	// 缩放让位，始终保留 Gap 边距。
	Gap float32
	// Color 底色（零值 = colorTextPlaceholder 灰 #BFBFBF）。
	Color geom.Color
	// TextColor 文字/图标色（零值 = colorTextLightSolid 白；antd 不随
	// 自定义底色自动反色——浅底深字请显式设置）。
	TextColor geom.Color
	// Icon 图标头像（antd icon）：Icon 组件组合复用，优先于 Text。
	Icon string
	// Src 图片头像（antd src）：宿主解码后的位图（引擎无文件 IO）。
	// 非空时优先于 Icon/Text；按 Shape 裁剪。alt/srcSet/crossOrigin/
	// onError 等 DOM 语义 N/A（错误回退由宿主解码方负责）。
	Src image.Image
	// OnClick 点击回调（antd onClick；canvas 无 DOM 光标/焦点语义）。
	OnClick func()
}

// effSize 解析生效尺寸与尺寸类别（自身数值 > 自身预设 > 组上下文 >
// 默认 32；antd customSize ?? avatarCtx?.size ?? 'default'）。
func (a *Avatar) effSize(actx avatarCtx, grouped bool) (px float32, preset AvatarSize, named bool) {
	switch {
	case a.Size > 0:
		return a.Size, AvatarSizeUnset, false
	case a.SizePreset != AvatarSizeUnset:
		return avatarSizePx(a.SizePreset), a.SizePreset, true
	case grouped && actx.size > 0:
		return actx.size, AvatarSizeUnset, false
	case grouped && actx.preset != AvatarSizeUnset:
		return avatarSizePx(actx.preset), actx.preset, true
	}
	return 32, AvatarSizeDefault, true
}

// Build 实现 ui.Widget。
//
// 颜色/字号/缩放按 antd 5.29.3（Avatar.tsx + style/index.ts）：
// 底色 colorTextPlaceholder、字色 colorTextLightSolid；命名尺寸文字 14、
// 数值尺寸文字 18；图标 14/18/24 或 size/2。
func (a *Avatar) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	actx, grouped := avatarCtxFrom(ctx)
	px, preset, named := a.effSize(actx, grouped)

	shape := a.Shape
	if shape == AvatarShapeUnset {
		shape = AvatarShapeCircle
		if grouped && actx.shape != AvatarShapeUnset {
			shape = actx.shape
		}
	}
	fill := a.Color
	if fill == (geom.Color{}) {
		fill = th.Color.TextPlaceholder // avatarBg = colorTextPlaceholder
	}
	fg := a.TextColor
	if fg == (geom.Color{}) {
		fg = th.Color.OnPrimary // avatarColor = colorTextLightSolid
	}
	// 方形圆角：命名尺寸 sm/lg 走 4/8，default 与数值尺寸走 6
	// （antd 只有 -sm/-lg class 覆盖圆角，数值尺寸恒 borderRadius）。
	radius := th.Radius.Base
	if shape == AvatarShapeCircle {
		radius = px / 2
	} else if named {
		switch preset {
		case AvatarSizeSmall:
			radius = th.Radius.SM
		case AvatarSizeLarge:
			radius = th.Radius.LG
		}
	}

	var n *scene.Node
	if a.Src != nil {
		// 图片头像：按形状裁剪 + antd border-box 语义（1px 透明边框 →
		// 图片内容盒内缩 1px）；组内再画 1px colorBorderBg 环带。
		ref := render.ImageFrom(a.Src)
		border := float32(0)
		if grouped && actx.inGroup {
			border = 1
		}
		bc := th.Color.Surface
		n = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			cv.Save()
			if shape == AvatarShapeCircle {
				cv.ClipPath(render.NewPath().AddCircle(px/2, px/2, px/2))
			} else {
				cv.ClipRRect(geom.RectXYWH(0, 0, px, px), radius)
			}
			cv.DrawImage(ref, geom.RectXYWH(1, 1, px-2, px-2), render.ImageBilinear)
			cv.Restore()
			if border > 0 {
				if shape == AvatarShapeCircle {
					cv.StrokePath(render.NewPath().AddCircle(px/2, px/2, px/2-border/2),
						render.Stroke(bc, border))
				} else {
					cv.StrokePath(render.NewPath().AddRRect(
						geom.RectXYWH(border/2, border/2, px-border, px-border), radius-border/2),
						render.Stroke(bc, border))
				}
			}
		}).SetSize2(px, px)
	} else {
		spec := scene.BoxSpec{Fill: scene.Solid(fill), Radius: radius}
		if grouped && actx.inGroup {
			spec.Border = scene.Stroke(th.Color.Surface, 1) // colorBorderBg 分隔环
		}
		n = scene.Box(spec).SetSize2(px, px)
		switch {
		case a.Icon != "":
			// 图标尺寸：命名 14/18/24，数值 size/2（antd JSX 双通道）。
			iconPx := px / 2
			if named {
				switch preset {
				case AvatarSizeSmall:
					iconPx = th.Font.SizeBase // 14
				case AvatarSizeLarge:
					iconPx = th.Font.SizeTitle // 24（fontSizeHeading3）
				default:
					iconPx = float32(math.Round(float64((th.Font.SizeLG + th.Font.SizeXL) / 2))) // 18
				}
			}
			ic := ctx.Build((&Icon{Name: a.Icon, Size: iconPx, Color: fg}))
			ic.SetMargin(geom.InLTRB((px-iconPx)/2, (px-iconPx)/2, 0, 0))
			n.Add(ic)
		case a.Text != "":
			// 文字字号：命名 14，数值 18（antd 对数值尺寸固定 18）。
			fontSize := th.Font.SizeBase
			if !named {
				fontSize = 18
			}
			font := ui.FontOf(th, fontSize)
			layout := text.LayoutText(a.Text, font, text.Options{})
			w, h := layout.Size.W, layout.Size.H
			gap := a.Gap
			if gap <= 0 {
				gap = 4
			}
			// antd setScaleParam：(size-2×gap)/文字宽，始终完整显示文本。
			scale := float32(1)
			if gap*2 < px && w > 0 && w > px-2*gap {
				scale = (px - 2*gap) / w
			}
			t := scene.Text(scene.TextSpec{
				Src: a.Text, Layout: layout, Color: fg,
				// 排版宽度钉死自然宽：父级有界约束不得触发按盒宽重排换行
				//（超宽缩放由 Transform 承担，antd overflow:hidden 不换行）。
				MaxWidth: w, LayoutW: w, LayoutFont: font,
			})
			mx, my := (px-w)/2, (px-h)/2
			if scale < 1 {
				tr := scene.Transform(geom.ScaleUniform(scale), t)
				tr.SetMargin(geom.InLTRB(mx, my, 0, 0))
				n.Add(tr)
			} else {
				t.SetMargin(geom.InLTRB(mx, my, 0, 0))
				n.Add(t)
			}
		}
	}
	// 头像自身可命中（antd 是普通元素）：Tooltip/Group 尾项挂的
	// Enter/Click 依赖命中路径到节点，DeferToChild 会让处理器永不触发。
	// 光标语义：交互但保持系统箭头（antd 头像无 cursor:pointer）。
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "avatar", Cursor: scene.CursorArrow})
	if a.OnClick != nil {
		h := a.tapHandlerPassive(ctx, false, a.OnClick)
		a.attach(ctx, n, h, false)
	}
	return n
}

// AvatarPopoverTrigger 是组尾项浮层的触发方式（antd max.popover.trigger）。
type AvatarPopoverTrigger uint8

const (
	// AvatarPopoverHover 悬停触发（antd 默认；离开延迟 100ms，进入浮层保持）。
	AvatarPopoverHover AvatarPopoverTrigger = iota
	// AvatarPopoverClick 点击触发（再次点击或外部点击关闭）。
	AvatarPopoverClick
)

// AvatarPopoverPlacement 是组尾项浮层方位（antd max.popover.placement 子集）。
type AvatarPopoverPlacement uint8

const (
	// AvatarPopoverTop 上方居中（antd 默认）。
	AvatarPopoverTop AvatarPopoverPlacement = iota
	// AvatarPopoverBottom 下方居中。
	AvatarPopoverBottom
)

// AvatarGroup 是头像组（antd Avatar.Group）：相邻头像重叠 8px，组内
// 头像带 1px colorBorderBg 边框作分隔环；max 截断为 "+N" 尾项，悬停/
// 点击尾项浮层展示被隐藏成员。
type AvatarGroup struct {
	// Children 组内头像（antd children：可包 Tooltip/链接等组合组件）。
	Children []ui.Widget
	// Size / SizePreset 组内默认尺寸（子头像自身未设时生效；antd
	// AvatarContext size 等价）。
	Size       float32
	SizePreset AvatarSize
	// Shape 组内默认形状（子头像自身未设时生效）。
	Shape AvatarShape
	// Max 最多显示个数（antd max.count）：超出合并为 "+N" 尾项；0=全部。
	Max int
	// MaxColor / MaxTextColor 尾项底/字色（antd max.style 的 canvas 子集）。
	MaxColor, MaxTextColor geom.Color
	// MaxPopoverTrigger 尾项浮层触发（antd max.popover.trigger，默认 hover）。
	MaxPopoverTrigger AvatarPopoverTrigger
	// MaxPopoverPlacement 尾项浮层方位（默认上方居中）。
	MaxPopoverPlacement AvatarPopoverPlacement

	handle    overlay.Handle
	hideTimer *time.Timer
}

// Build 实现 ui.Widget。
func (g *AvatarGroup) Build(ctx *ui.BuildContext) *scene.Node {
	// 组作用域：克隆 BuildContext 局部包装 Inherited（容器级 SetInherited
	// 不动——只有本子树看见组上下文，等价 antd AvatarContext.Provider）。
	gctx := *ctx
	prev := ctx.Inherited
	groupVal := avatarCtx{size: g.Size, preset: g.SizePreset, shape: g.Shape, inGroup: true}
	gctx.Inherited = func(key any) any {
		if _, ok := key.(avatarCtxKey); ok {
			return groupVal
		}
		if prev != nil {
			return prev(key)
		}
		return nil
	}
	row := scene.Flex(scene.Horizontal, 0)
	n := len(g.Children)
	showN := n
	var hidden []ui.Widget
	if g.Max > 0 && g.Max < n {
		showN = g.Max
		hidden = g.Children[g.Max:]
	}
	shown := 0
	for i := 0; i < showN; i++ {
		cn := buildChild(&gctx, g.Children[i])
		if cn == nil {
			continue
		}
		if shown > 0 {
			// antd '> *:not(:first-child)' margin-inline-start: -8
			// （groupOverlapping = -marginXS）。
			cn.SetMargin(geom.InLTRB(-8, 0, 0, 0))
		}
		shown++
		row.Add(cn)
	}
	if len(hidden) > 0 {
		tail := &Avatar{Text: fmt.Sprintf("+%d", len(hidden)), Color: g.MaxColor, TextColor: g.MaxTextColor}
		tn := gctx.Build(tail)
		if shown > 0 {
			tn.SetMargin(geom.InLTRB(-8, 0, 0, 0))
		}
		row.Add(tn)
		g.wireTail(&gctx, tn, hidden)
	}
	row.SetHit(scene.HitSpec{Label: "avatar-group"})
	return row
}

// wireTail 给尾项挂浮层触发（antd max.popover：hover 默认 / click）。
func (g *AvatarGroup) wireTail(ctx *ui.BuildContext, tail *scene.Node, hidden []ui.Widget) {
	if ctx.Input == nil || tail == nil {
		return
	}
	h := input.Handler{}
	if old, ok := ctx.Input.Handler(tail); ok {
		h = old
	}
	switch g.MaxPopoverTrigger {
	case AvatarPopoverClick:
		oldPointer := h.Pointer
		h.Pointer = func(ev *input.PointerEvent) bool {
			if ev.Down() {
				if g.handle != 0 {
					g.hide(ctx)
				} else {
					g.show(ctx, tail, hidden)
				}
				return true
			}
			if oldPointer != nil {
				return oldPointer(ev)
			}
			return false
		}
	default:
		oldEnter, oldLeave := h.Enter, h.Leave
		h.Enter = func(e *input.PointerEvent) {
			g.cancelHide()
			g.show(ctx, tail, hidden)
			if oldEnter != nil {
				oldEnter(e)
			}
		}
		h.Leave = func(e *input.PointerEvent) {
			if oldLeave != nil {
				oldLeave(e)
			}
			g.scheduleHide(ctx)
		}
	}
	ctx.Input.Set(tail, h)
}

// cancelHide 取消延迟隐藏。
func (g *AvatarGroup) cancelHide() {
	if g.hideTimer != nil {
		g.hideTimer.Stop()
		g.hideTimer = nil
	}
}

// scheduleHide 排定离开延迟隐藏（antd mouseLeaveDelay 0.1s；指针在延迟
// 窗口内进入浮层则取消——Dropdown 同款机制）。
func (g *AvatarGroup) scheduleHide(ctx *ui.BuildContext) {
	if g.MaxPopoverTrigger != AvatarPopoverHover {
		return
	}
	uiTimer(ctx, &g.hideTimer, 100*time.Millisecond, func() { g.hide(ctx) })
}

// show 显示尾项浮层：被隐藏成员行（间距 4、不带组边框、继承组尺寸/形状）。
func (g *AvatarGroup) show(ctx *ui.BuildContext, anchor *scene.Node, hidden []ui.Widget) {
	if ctx == nil || ctx.Overlay == nil || g.handle != 0 || anchor == nil || len(hidden) == 0 {
		return
	}
	th := ctx.ThemeOr()
	// 浮层在官方是 portal（group DOM 之外）：成员不画组边框，但 AvatarContext
	// 仍下传尺寸/形状。
	hctx := *ctx
	prev := ctx.Inherited
	inner := avatarCtx{size: g.Size, preset: g.SizePreset, shape: g.Shape}
	hctx.Inherited = func(key any) any {
		if _, ok := key.(avatarCtxKey); ok {
			return inner
		}
		if prev != nil {
			return prev(key)
		}
		return nil
	}
	buildRow := func(register bool) *scene.Node {
		th := ctx.ThemeOr()
		row := scene.Flex(scene.Horizontal, th.Space.SM) // groupSpace = marginXXS = 4
		row.SetKey(fmt.Sprintf("avatargroup|%p|hidden-row", g))
		for _, w := range hidden {
			row.Add(buildChild(&hctx, w))
		}
		if register && ctx.Input != nil {
			ctx.Input.Set(row, input.Handler{
				Enter: func(*input.PointerEvent) { g.cancelHide() },
				Leave: func(*input.PointerEvent) { g.scheduleHide(ctx) },
			})
		}
		return row
	}
	// 宽度量测用不注册 handler 的探针行（废弃行不会留下事件登记）。
	probe := buildRow(false)
	probe.Layout(scene.Unbounded())
	width := probe.Size().W + th.Space.LG*2 // antd popover inner padding 12
	if width < 177 {                        // antd Popover min-width
		width = 177
	}
	// build 活读主题：宿主 SetTheme 广播时重产出全新卡片。
	build := func(oc any) *scene.Node {
		ctx := ui.OverlayCtx(oc, ctx)
		hctx = *ctx
		hctx.Inherited = func(key any) any {
			if _, ok := key.(avatarCtxKey); ok {
				return inner
			}
			if prev != nil {
				return prev(key)
			}
			return nil
		}
		th := ctx.ThemeOr()
		row := buildRow(true)
		card := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Radius: th.Radius.LG,
			Shadow: func() *scene.ShadowSpec {
				if len(th.Elevation) > 1 {
					e := th.Elevation[1]
					return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
				}
				return nil
			}(),
		}, row)
		card.SetPadding(geom.InLTRB(th.Space.LG, th.Space.LG, th.Space.LG, th.Space.LG))
		card.SetWidth(width)
		card.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "avatar-group-popover"})
		return card
	}
	placement := overlay.PlacementTop
	if g.MaxPopoverPlacement == AvatarPopoverBottom {
		placement = overlay.PlacementBottom
	}
	dismiss := overlay.Dismiss(0) // hover：只由 Enter/Leave 管，不参与点击路由
	if g.MaxPopoverTrigger == AvatarPopoverClick {
		// 锚点（尾项）点击交给自身 handler 做 toggle，不算"外部点击"。
		dismiss = overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor
	}
	g.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: placement,
		Size:      geom.Size{W: width, H: 0},
		Dismiss:   dismiss,
		Tag:       "avatar-group-popover",
		OnClose:   func() { g.handle = 0 },
		BuildCtx:  build,
	})
}

// hide 关闭尾项浮层。
func (g *AvatarGroup) hide(ctx *ui.BuildContext) {
	g.cancelHide()
	if ctx == nil || ctx.Overlay == nil || g.handle == 0 {
		return
	}
	ctx.Overlay.Close(g.handle) // OnClose 复位句柄
}

// IsOpen 返回尾项浮层是否打开。
func (g *AvatarGroup) IsOpen() bool { return g.handle != 0 }

// ── Empty / Skeleton / Spin ────────────────────────────────────────

// emptyLineHeight 是 antd lineHeight token（22/14）的本地复算。
const emptyLineHeight = 22.0 / 14.0

// EmptyImage 是 Empty 的内置插图（antd Empty.PRESENTED_IMAGE_DEFAULT/SIMPLE）。
type EmptyImage uint8

const (
	// EmptyImageDefault 默认插图（184×152 矢量，图区高 100）。
	EmptyImageDefault EmptyImage = iota
	// EmptyImageSimple 精简插图（64×41 矢量，图区高 40；根加 margin-block 32）。
	EmptyImageSimple
)

// Empty 是空状态占位（antd 5.29.3 Empty）：插图 + 描述 + 可选底部内容。
type Empty struct {
	// Image 内置插图形态（零值 EmptyImageDefault）。
	Image EmptyImage
	// Src 自定义图片位图（antd image 自定义地址；wg 无网络/文件 IO，由宿主
	// 注入解码位图，与 Image.Src 同约定）；非 nil 时覆盖内置插图。
	Src image.Image
	// ImageHeight 图区高度覆盖（antd imageStyle / styles.image 的 height）；
	// <=0 取默认：默认图 100 / simple 图 40。
	ImageHeight float32
	// Description 描述文案（antd description）：nil 用默认「暂无数据」；
	// 指向空串不渲染（等价 description={false}/null/""）；非空为自定义文案。
	Description *string
	// Child 底部附加内容（antd children，如 Button）：描述下方，顶距 16。
	Child ui.Widget
	// Width 根内容宽（wg 布局扩展；antd 块级宽度来自父级）：<=0 有界父级
	// 铺满、无界父级按内容收缩；>0 固定内容宽（不含左右 8 外边距）。
	Width float32
}

// emptyDescriptionText 解析描述三态：nil=默认文案；空白串=不渲染。
func emptyDescriptionText(e Empty) (string, bool) {
	if e.Description == nil {
		return "暂无数据", true
	}
	t := *e.Description
	if strings.TrimSpace(t) == "" {
		return "", false
	}
	return t, true
}

// Build 实现 ui.Widget。
func (e Empty) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	simple := e.Src == nil && e.Image == EmptyImageSimple
	imageH := float32(100)
	if simple {
		imageH = 40
	}
	if e.ImageHeight > 0 {
		imageH = e.ImageHeight
	}
	// 外层透明盒：水平 padding 8 对应 .ant-empty margin-inline:8px；
	// simple（官方 .ant-empty-normal）根 margin-block 32。
	outer := scene.Box(scene.BoxSpec{})
	outer.SetPadding(geom.InLTRB(8, 0, 8, 0))
	if simple {
		outer.SetMargin(geom.InLTRB(0, 32, 0, 32))
	}
	if e.Width > 0 {
		outer.SetWidth(e.Width + 16)
	} else {
		outer.SetFillWidth(true)
	}
	root := scene.Flex(scene.Vertical, 0)
	root.SetFillWidth(true)
	root.Add(e.buildImageNode(th, simple, imageH))
	if desc, ok := emptyDescriptionText(e); ok {
		font := ui.FontOf(th, th.Font.SizeBase)
		lay := text.LayoutText(desc, font, text.Options{
			Align:      text.AlignCenter,
			LineHeight: emptyLineHeight,
		})
		dn := scene.Text(scene.TextSpec{
			Src: desc, Layout: lay, Color: th.Color.TextDescription,
			LayoutFont: font,
		})
		dn.SetFillWidth(true)
		dn.SetMargin(geom.InLTRB(0, 8, 0, 0))
		dn.SetHit(scene.HitSpec{Label: "empty-description"})
		root.Add(dn)
	}
	if e.Child != nil {
		if cn := buildChild(ctx, e.Child); cn != nil {
			foot := scene.Flex(scene.Horizontal, 0)
			foot.SetFillWidth(true)
			foot.SetMainAlign(scene.MainCenter)
			foot.SetMargin(geom.InLTRB(0, 16, 0, 0))
			foot.Add(cn)
			foot.SetHit(scene.HitSpec{Label: "empty-footer"})
			root.Add(foot)
		}
	}
	root.SetHit(scene.HitSpec{Label: "empty"})
	outer.Add(root)
	return outer
}

// Skeleton 是加载骨架。
//
// 基础形态：n 条灰色圆角条，最后一条较短（Rows/Width/Height）。
// 组合形态（antd 默认骨架，Avatar/Title 任一开启时启用）：圆形头像 +
// 标题条 + 段落条组水平排布（组合复用同一条形图元，无新绘制通道）。
type Skeleton struct {
	Rows   int
	Width  float32
	Height float32
	// Avatar 头像条（32×32 圆，组合形态开关之一）。
	Avatar bool
	// Title 标题条（宽 40%，组合形态开关之一）。
	Title bool
	// Phase 呼吸相位 0..1（透明度调制 0.45..1），由调用方推进；Animated=true
	// 时相位按墙钟自动推进（1.4s/圈，antd active 呼吸节奏）并声明组件级
	// 动画——外部不必推帧。
	Phase    float32
	Animated bool
}

// skeletonBase 是 Skeleton 呼吸动画的墙钟起点。
var skeletonBase = time.Now()

// Build 实现 ui.Widget。
func (s Skeleton) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	rows := s.Rows
	if rows <= 0 {
		rows = 3
	}
	w, h := s.Width, s.Height
	if w <= 0 {
		w = 240
	}
	if h <= 0 {
		h = 12
	}
	phase := s.Phase
	if s.Animated {
		const breathePeriod = 1400 * time.Millisecond
		phase = float32(time.Since(skeletonBase)%breathePeriod) / float32(breathePeriod)
	}
	// antd active 呼吸：透明度在 1 与 0.45 间摆动（正弦半周期）。
	//
	// Animated 时**相位必须在渲染闭包内按墙钟实时算**：此前在 Build 里算
	// 一次、烘焙进节点 opacity 属性——帧泵虽每拍标脏重录，但记录的属性
	// 是常量，画面零变化（--audit animate 模板实测逐帧差恒 0.000，"呼吸态"
	// 实为死动画）。现在呼吸条是 CustomPaintNode，相位在闭包里算，并由
	// 构建末尾的 nodeTicker 逐帧只标这些条节点脏（伤害=骨架矩形、保层
	// 缓存、滚出视口零呈现）。
	// 非 Animated：保留 Phase 外驱（调用方每帧改 Phase 并标脏）。
	var breatheBars []*scene.Node
	bar := func(bw, bh float32, round float32) *scene.Node {
		if !s.Animated {
			b := scene.Box(scene.BoxSpec{
				// SurfaceActive(#F0F0F0)：SurfaceSunken 与演示舞台同色，灰条会隐形。
				Fill: scene.Solid(th.Color.SurfaceActive), Radius: round,
			}).SetSize2(bw, bh)
			return b
		}
		// 渲染时实时相位：闭包每次录制重执行，alpha 随墙钟摆动。
		// Fill 走几何颜色带 alpha（FillHover 等已验证该通道），
		// 填充路径 AddRRect 保证圆角与 Box 形态一致。
		cp := render.NewPath().AddRRect(geom.RectXYWH(0, 0, bw, bh), round)
		n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			const breathePeriod = 1400 * time.Millisecond
			p := float32(time.Since(skeletonBase)%breathePeriod) / float32(breathePeriod)
			op := 1.0 - 0.55*(0.5-0.5*cos32(p*2*3.14159265))
			col := th.Color.SurfaceActive
			cv.FillPath(cp, render.Fill(geom.RGBAa(col.R, col.G, col.B, uint8(op*255))))
		}).SetSize2(bw, bh)
		breatheBars = append(breatheBars, n)
		return n
	}
	// 外驱模式（非 Animated）：Phase 由调用方推进，opacity 烘焙进节点属性。
	opacity := 1.0
	if phase > 0 {
		opacity = 1.0 - 0.55*(0.5-0.5*cos32(phase*2*3.14159265))
	}
	// 组合形态（Avatar/Title 任一开启）：antd 默认骨架布局。
	if s.Avatar || s.Title {
		root := scene.Flex(scene.Horizontal, th.Space.MD).SetCrossAlign(scene.CrossCenter)
		// Animated 时各条内部实时 alpha，root 不再叠加（否则二次相乘变暗）。
		if !s.Animated {
			root.SetOpacity(float32(opacity))
		}
		if s.Avatar {
			av := bar(32, 32, th.Radius.Pill)
			// 被动定位锚：头像圆独立采样（几何/颜色断言）。
			av.SetHit(scene.HitSpec{Label: "skeleton-avatar"})
			root.Add(av)
		}
		col := scene.Flex(scene.Vertical, th.Space.SM)
		if s.Title {
			t := bar(w*0.4, 16, th.Radius.SM)
			t.SetHit(scene.HitSpec{Label: "skeleton-title"}) // 被动定位锚
			col.Add(t)
		}
		for i := 0; i < rows; i++ {
			rw := w
			if i == rows-1 {
				rw = w * 0.6
			}
			col.Add(bar(rw, h, th.Radius.SM))
		}
		root.Add(col)
		root.SetHit(scene.HitSpec{Label: "skeleton"})
		if s.Animated && len(breatheBars) > 0 {
			nodeTicker(ctx, root, breatheBars)
		}
		return root
	}
	n := scene.Flex(scene.Vertical, th.Space.MD)
	if !s.Animated {
		n.SetOpacity(float32(opacity))
	}
	for i := 0; i < rows; i++ {
		rw := w
		if i == rows-1 {
			rw = w * 0.6
		}
		n.Add(bar(rw, h, th.Radius.SM))
	}
	n.SetHit(scene.HitSpec{Label: "skeleton"})
	if s.Animated && len(breatheBars) > 0 {
		nodeTicker(ctx, n, breatheBars)
	}
	return n
}

func cos32(v float32) float64 { return math.Cos(float64(v)) }

// Spin 是加载指示器（环形缺口；缺口位置由 Phase 决定，外部动画驱动）。
//
// Tip 非空时进入**容器包裹形态**（antd Spin tip）：指示器下方显示 Tip
// 文案（TextMuted），整体垂直居中排布。
type Spin struct {
	Size  float32
	Phase float32 // 0..1
	// Spin 自动旋转：相位在录制闭包内按墙钟计算（800ms/圈），并声明
	// 组件级动画（容器 60Hz 标脏重录）——外部不需要自己推帧。
	Spin bool
	// Tip 加载文案（非空时容器包裹形态：指示器+文案纵排）。
	Tip string
}

// spinBase 是 Spin 自动旋转的墙钟起点（与 icon.Spin 同约定）。
var spinBase = time.Now()

// Build 实现 ui.Widget。
func (s Spin) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	size := s.Size
	if size <= 0 {
		size = 20
	}
	n := scene.CustomPaintNode(func(c render.Canvas, sz geom.Size) {
		phase := s.Phase
		if s.Spin {
			const spinPeriod = 800 * time.Millisecond
			phase = float32(time.Since(spinBase)%spinPeriod) / float32(spinPeriod)
			if spinFrozen { // WG_FREEZE_SPIN=1（A/B 像素 oracle 确定性，见 icon.go）
				phase = 0
			}
		}
		p := render.NewPath()
		p.AddArc(geom.RectXYWH(2, 2, sz.W-4, sz.H-4), phase*6.2831853, 4.7)
		c.StrokePath(p, render.Stroke(th.Color.Primary, 2).WithCap(render.CapRound))
	})
	n.SetSize2(size, size)
	// 被动定位锚：指示器几何/色断言用。
	n.SetHit(scene.HitSpec{Label: "spin"})
	// 旋转动画：Ticker 逐帧只标本环节点脏（伤害=环矩形、保层缓存；
	// 滚出视口零标脏零呈现）；旧宿主退回粗通道兜底。
	if s.Spin {
		nodeTicker(ctx, n, []*scene.Node{n})
	}
	if s.Tip != "" {
		// 容器包裹形态（antd Spin tip）：指示器下方显示文案。
		col := scene.Flex(scene.Vertical, th.Space.SM).SetCrossAlign(scene.CrossCenter)
		col.Add(n)
		tl := text.LayoutText(s.Tip, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tip := scene.Text(scene.TextSpec{Src: s.Tip, Layout: tl, Color: th.Color.TextMuted})
		tip.SetHit(scene.HitSpec{Label: "spin-tip"}) // 被动锚：tip 文案断言用
		col.Add(tip)
		return col
	}
	return n
}

// ── Steps ───────────────────────────────────────────────────────────

// Steps 是步骤条。Current 为当前步（0 基），之前的步骤显示对勾。
type Steps struct {
	Labels  []string
	Current int
	// ErrorStep 错误步下标（-1 无，antd status="error"）：该步圆点转红、
	// 符号转 ×（优先于 Current 推导的状态）。
	ErrorStep int
	// Vertical 垂直方向（antd direction="vertical"）：步骤纵向排布，
	// 连接线转竖直，标签在圆点右侧。
	Vertical bool
	// Icons 每步自定义图标名（antd items[].icon——Icon 组件组合复用；
	// 空=默认数字/对勾/×）。设置后该步容器 32×32（antd customIconSize），
	// 状态色随状态：process 主色实底+白 icon、finish 主色边框白底+
	// 主色 icon（icon 即内容不叠对勾）、wait 灰边灰 icon、error 红。
	Icons []string
}

// NewSteps 创建步骤条（ErrorStep=-1 无错误步）。
func NewSteps(labels []string, current int) *Steps {
	return &Steps{Labels: labels, Current: current, ErrorStep: -1}
}

// stepIcon 构建一步的图标节点：默认 20×20 圆点（数字/✓/×），有自定义
// 图标时 32×32（antd customIconSize）——process 主色实底白 icon、finish
// 白底主色边框主色 icon、wait 灰边灰 icon、error 红底白 icon。
func (s Steps) stepIcon(ctx *ui.BuildContext, th *theme.Data, i int) *scene.Node {
	wait := i > s.Current
	errorStep := i == s.ErrorStep
	if icon := s.iconOf(i); icon != "" {
		fill := geom.Color{}
		var border geom.Color
		ic := th.Color.TextMuted
		switch {
		case errorStep:
			fill, ic = th.Color.Danger, th.Color.OnDanger
		case i < s.Current:
			border, ic = th.Color.Primary, th.Color.Primary
		case i == s.Current:
			fill, ic = th.Color.Primary, th.Color.OnPrimary
		default:
			border = th.Color.BorderStrong
		}
		n := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(fill),
			Border: scene.Stroke(border, 1),
			Radius: 16,
		}).SetSize2(32, 32)
		if wait && !errorStep && border == (geom.Color{}) {
			n = scene.Box(scene.BoxSpec{Border: scene.Stroke(th.Color.BorderStrong, 2), Radius: 16}).SetSize2(32, 32)
		}
		n.SetHit(scene.HitSpec{Label: "steps-circle"})
		in := ctx.Build((&Icon{Name: icon, Size: 16, Color: ic}))
		in.SetPositionKeepSize(true)
		in.SetStackPosition(geom.Pt(8, 8))
		n.Add(in)
		return n
	}
	fill, fg := th.Color.SurfaceActive, th.Color.TextMuted
	if errorStep {
		fill, fg = th.Color.Danger, th.Color.OnDanger
	} else if !wait {
		fill, fg = th.Color.Primary, th.Color.OnPrimary
	}
	// antd .ant-steps-item-icon 统一 32×32、字号 16px——数字圆与图标圆同尺寸。
	// 此前数字圆只有 20×20，比图标圆小一圈且与 antd 不符：20px 圆里 11px
	// 数字占满中心，换到更宽的雅黑后中心几乎无留白（--audit 空心圆 Surface
	// 占比 0.222 < 0.35）。对齐 antd 后圆够大、数字四周有留白。
	const iconSize = 32
	const iconRadius = 16
	circle := scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Radius: iconRadius}).SetSize2(iconSize, iconSize)
	if wait && !errorStep {
		circle = scene.Box(scene.BoxSpec{Border: scene.Stroke(th.Color.BorderStrong, 2), Radius: iconRadius}).SetSize2(iconSize, iconSize)
	}
	circle.SetHit(scene.HitSpec{Label: "steps-circle"}) // 被动锚：步骤圆点断言
	cap := fmt.Sprintf("%d", i+1)
	if errorStep {
		cap = "×"
	} else if i < s.Current {
		cap = "✓"
	}
	fl := text.LayoutText(cap, ui.FontOf(th, th.Font.SizeLG), text.Options{})
	ct := scene.Text(scene.TextSpec{Src: cap, Layout: fl, Color: fg})
	ct.SetMargin(geom.InLTRB((iconSize-fl.Size.W)/2, (iconSize-fl.Size.H)/2, 0, 0))
	circle.Add(ct)
	return circle
}

// iconOf 取第 i 步的自定义图标名（越界/未设返回空）。
func (s Steps) iconOf(i int) string {
	if i < len(s.Icons) && s.Icons[i] != "" {
		return s.Icons[i]
	}
	return ""
}

// Build 实现 ui.Widget。
func (s Steps) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	if s.Vertical {
		return s.buildVertical(ctx, th)
	}
	// antd 步骤条：圆点一行、步骤间有连接线（已完成段主色、待办段灰），
	// 标签在圆点下方居中。
	n := scene.Flex(scene.Horizontal, 0)
	n.SetCrossAlign(scene.CrossStart)
	for i, label := range s.Labels {
		step := scene.Flex(scene.Vertical, th.Space.XS)
		step.SetCrossAlign(scene.CrossCenter)
		step.Add(s.stepIcon(ctx, th, i))
		step.Add(scene.Text(scene.TextSpec{Src: label, Layout: text.LayoutText(label, ui.FontOf(th, th.Font.SizeLG), text.Options{}), Color: th.Color.Text}))
		n.Add(step)
		if i < len(s.Labels)-1 {
			line := th.Color.Border
			if i < s.Current {
				line = th.Color.Primary
			}
			// 连接线垂直居中于 32px 圆心：y = 16-1 = 15。
			n.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(line), Radius: 1}).
				SetSize2(40, 2).SetMargin(geom.InLTRB(4, 15, 4, 0)))
		}
	}
	n.SetHit(scene.HitSpec{Label: "steps"})
	return n
}

// buildVertical 构建垂直步骤条：步骤纵向排布，连接线竖直（已完成段
// 主色），标签在圆点右侧同行（antd direction="vertical"）。
func (s Steps) buildVertical(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	n := scene.Flex(scene.Vertical, 0)
	for i, label := range s.Labels {
		row := scene.Flex(scene.Horizontal, th.Space.SM)
		row.Add(s.stepIcon(ctx, th, i))
		row.Add(scene.Text(scene.TextSpec{Src: label, Layout: text.LayoutText(label, ui.FontOf(th, th.Font.SizeLG), text.Options{}), Color: th.Color.Text}))
		n.Add(row)
		if i < len(s.Labels)-1 {
			line := th.Color.Border
			if i < s.Current {
				line = th.Color.Primary
			}
			// 竖直连接线：缩进到 32px 圆点中轴（16-1），高 40。
			n.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(line), Radius: 1}).
				SetSize2(2, 40).SetMargin(geom.InLTRB(15, 2, 0, 2)))
		}
	}
	n.SetHit(scene.HitSpec{Label: "steps"})
	return n
}

// ── Segmented ──────────────────────────────────────────────────────

// Segmented 是分段选择器。选中段用 Primary 底色。
type Segmented struct {
	controlBase
	Options  []string
	Selected int
	OnChange func(int)
	// Block 撑满父级宽度：各段等分（antd block）。
	Block bool
	// Icons 与 Options 对齐的图标名（antd options item icon；空=无图标）。
	Icons []string
	// OptionIcons 与 Options 对齐的自定义图标控件（antd options icon
	// 为 ReactNode，非仅内置图标名；非空项优先于 Icons 同名项）。
	OptionIcons []ui.Widget
	// Width 轨道宽（Block=true 时必设——父列默认不拉伸交叉轴）。
	Width float32
	// HitLabel 自定义命中标签前缀（空 = "segment"/"segmented"）。
	// 嵌入文档壳等复合组件时设成专属标签，避免被自动化审计按通用
	// 分段控件枚举、与既有 spec 的 label+index 锚点撞车（Checkbox 同款）。
	HitLabel string

	// items 跨重建持有：分段项的 hover 态与手势实例必须稳定。
	items []*segmentItem
}

// NewSegmented 创建分段选择器。
func NewSegmented(options ...string) *Segmented { return &Segmented{Options: options} }

// Build 实现 ui.Widget。
func (s *Segmented) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(s)
	th := ctx.ThemeOr()
	if len(s.items) != len(s.Options) {
		s.items = make([]*segmentItem, len(s.Options))
		for i := range s.items {
			s.items[i] = &segmentItem{index: i, parent: s}
		}
	}
	children := make([]*scene.Node, 0, len(s.Options))
	for i, opt := range s.Options {
		it := s.items[i]
		it.label = opt
		it.icon = ""
		it.iconWidget = nil
		if i < len(s.Icons) {
			it.icon = s.Icons[i]
		}
		if i < len(s.OptionIcons) {
			it.iconWidget = s.OptionIcons[i]
		}
		// 选中态由父级同步到子项状态（子项是独立 Slot，属性变化需标脏
		// 才会重建，否则切换选中后滑块留在旧段）。
		if want := i == s.Selected; it.selected != want {
			it.selected = want
			it.MarkDirty()
		}
		children = append(children, ctx.Build(it))
	}
	row := scene.Flex(scene.Horizontal, 0, children...)
	// 轨道用 SurfaceActive（#F0F0F0，与 antd 分段容器一致）——
	// SurfaceSunken(#FAFAFA) 与演示舞台同色，轨道会隐形。
	n := scene.Box(scene.BoxSpec{
		Fill: scene.Solid(th.Color.SurfaceActive), Radius: th.Radius.Base,
	}, row)
	n.SetPadding(geom.InLTRB(2, 2, 2, 2))
	// Block：轨道/行/段全部**显式等分宽**（Width/段数）。flex 等分
	// （FlexTight+FlexLoose 组合）在本布局通道下实测把轨道压成 4px、
	// 段全部 (0,0,0,0)——显式逐段 SetWidth 是零歧义通道。
	if s.Block && s.Width > 0 {
		n.SetWidth(s.Width)
		row.SetWidth(s.Width - 4)
		seg := (s.Width - 4) / float32(len(children))
		for _, ch := range children {
			ch.SetWidth(seg)
		}
	}
	// 被动定位锚（HitDeferToChild 不影响交互）：容器轨道色断言用。
	trackLabel := "segmented"
	if s.HitLabel != "" {
		trackLabel = s.HitLabel + "-track"
	}
	n.SetHit(scene.HitSpec{Label: trackLabel})
	s.node = n
	return n
}

// segmentItem 是单个分段（内部组件）。
type segmentItem struct {
	controlBase
	index      int
	label      string
	icon       string    // 非空=左侧图标（组合复用 Icon）
	iconWidget ui.Widget // 非空=左侧自定义图标控件（优先于 icon）
	selected   bool      // 父级同步的选中态（跨 Slot 局部重建保持）
	parent     *Segmented
}

func (s *segmentItem) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	selected := s.selected
	// antd Segmented：灰轨道上的选中项是**白色滑块**（带轻投影）+ 深色
	// 文字，不是主色实心块；未选项 hover 轻微加深（colorFill 系反馈）。
	fill := geom.Color{}
	fg := th.Color.Text
	shadow := (*scene.ShadowSpec)(nil)
	if selected {
		fill = th.Color.Surface
		shadow = &scene.ShadowSpec{Dx: 0, Dy: 1, Blur: 3, Color: th.Color.Shadow}
	} else if s.hover {
		fill = th.Color.FillHover
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	layout := text.LayoutText(s.label, font, text.Options{})
	iconW, iconH := float32(14), float32(14)
	var customIcon *scene.Node
	if s.iconWidget != nil {
		customIcon = ctx.Build(s.iconWidget)
		isz := builtNodeSize(customIcon)
		if isz.W > 0 {
			iconW = isz.W
		}
		if isz.H > 0 {
			iconH = isz.H
		}
	}
	hasIcon := s.icon != "" || customIcon != nil
	iconGap := float32(0)
	if hasIcon {
		iconGap = th.Space.LG / 2 // antd margin-sm/2：图标与文字间距
	}
	contentW := layout.Size.W
	if hasIcon {
		contentW += iconW + iconGap
	}
	// 水平内距对称（旧实现 label 固定 margin-left，图标项文字会压在图标上）。
	w := contentW + th.Space.LG
	const h = float32(26)
	if s.parent != nil && s.parent.Block && s.parent.Width > 0 && len(s.parent.Options) > 0 {
		if bw := (s.parent.Width - 4) / float32(len(s.parent.Options)); bw > 0 {
			w = bw
		}
	}
	left := (w - contentW) / 2
	if left < 0 {
		left = 0
	}
	item := scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Radius: th.Radius.SM, Shadow: shadow}).SetSize2(w, h)
	x := left
	if customIcon != nil {
		customIcon.SetMargin(geom.InLTRB(x, (h-iconH)/2, 0, 0))
		item.Add(customIcon)
		x += iconW + iconGap
	} else if s.icon != "" {
		ic := ctx.Build((&Icon{Name: s.icon, Size: 14, Color: fg}))
		ic.SetMargin(geom.InLTRB(x, (h-14)/2, 0, 0))
		item.Add(ic)
		x += iconW + iconGap
	}
	// 文本盒固定为自然宽：Box 有界约束下不设 MaxWidth/LayoutW 会把文本节点
	// 拉成整项宽（旧实现与图标重叠且无法真正居中/测量内容宽）。
	label := scene.Text(scene.TextSpec{
		Src: s.label, Layout: layout, Color: fg,
		MaxWidth: layout.Size.W, LayoutW: layout.Size.W, LayoutFont: font,
	})
	label.SetMargin(geom.InLTRB(x, (h-layout.Size.H)/2, 0, 0))
	item.Add(label)
	itemLabel := "segment"
	if s.parent.HitLabel != "" {
		itemLabel = s.parent.HitLabel
	}
	item.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: itemLabel, Cursor: scene.CursorPointer})
	parent, index := s.parent, s.index
	hnd := s.tapHandler(ctx, false, func() {
		if parent.Selected == index {
			return
		}
		parent.Selected = index
		parent.MarkDirty()
		if parent.OnChange != nil {
			parent.OnChange(index)
		}
		parent.formNotifyChange()
	})
	s.attach(ctx, item, hnd, false)
	return item
}

// ── Pagination ─────────────────────────────────────────────────────

// Pagination 是分页器。Page 从 1 开始。
// Total 语义随 PageSize 变化：PageSize<=0 时 Total 即总页数（简单模式）；
// PageSize>0 时按 antd 语义解释为总条目数，总页数=ceil(Total/PageSize)。
type Pagination struct {
	controlBase
	Page  int
	Total int
	// PageSize 每页条数（antd pageSize）。>0 时 Total 是总条目数。
	PageSize int
	// ShowTotal 显示"共 X 条"文字（需 PageSize>0 才有意义）。
	ShowTotal bool
	// ShowSizeChanger 显示"X 条/页"切换器（需 PageSize>0）。
	ShowSizeChanger bool
	// ShowQuickJumper 显示"跳至 X 页"快速跳页输入框（回车提交，超范围钳制）。
	ShowQuickJumper bool
	// Simple 简易形态（antd simple）：「{当前}/{总页}」+ 跳页输入，
	// 不渲染页码按钮行。
	Simple   bool
	OnChange func(int)
	// OnPageSize 每页条数变化回调（切换后 Page 已钳制到新总页数范围）。
	OnPageSize func(int)

	// buttons 跨重建持有：页码按钮的 hover 态与手势实例必须稳定——
	// Build 内新建实例会让 hover 高亮随重建丢失（--audit 实测）。
	buttons []*pageButton
	// sizer/jumper 同理跨重建持有（内嵌子组件实例池）。
	sizer  *Select
	jumper *Input
}

// sizeChangerOptions 是每页条数三档（与 antd 常用档位对齐）。
var sizeChangerOptions = []string{"10 条/页", "20 条/页", "50 条/页"}

// NewPagination 创建分页器。
func NewPagination(page, total int) *Pagination {
	if page < 1 {
		page = 1
	}
	return &Pagination{Page: page, Total: total}
}

// totalPages 返回总页数：PageSize>0 时按条目数换算，否则 Total 即页数。
func (p *Pagination) totalPages() int {
	if p.PageSize > 0 {
		n := (p.Total + p.PageSize - 1) / p.PageSize
		if n < 1 {
			n = 1
		}
		return n
	}
	if p.Total < 1 {
		return 1
	}
	return p.Total
}

// SetPage 跳页（钳制到 [1,总页数]），触发 OnChange。
func (p *Pagination) SetPage(n int) {
	if n < 1 {
		n = 1
	}
	if max := p.totalPages(); n > max {
		n = max
	}
	if p.Page == n {
		return
	}
	p.Page = n
	p.MarkDirty()
	if p.OnChange != nil {
		p.OnChange(n)
	}
}

// setPageSize 切换每页条数并钳制当前页，触发 OnPageSize。
func (p *Pagination) setPageSize(size int) {
	if size < 1 || size == p.PageSize {
		return
	}
	p.PageSize = size
	if max := p.totalPages(); p.Page > max {
		p.Page = max
	}
	p.MarkDirty()
	if p.OnPageSize != nil {
		p.OnPageSize(size)
	}
}

// Build 实现 ui.Widget。
func (p *Pagination) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(p)
	th := ctx.ThemeOr()
	// Simple 分流必须在 buildPages 之前：页码行实例池的构建成本与
	// "附加件全关"早退分支都会吞掉它（实测 simple 卡渲染成页码行）。
	if p.Simple {
		return p.buildSimple(ctx, th)
	}
	row := p.buildPages(ctx, th)

	// 附加件全关：保持单行页码（与旧版完全一致，索引锚不位移）。
	if !p.ShowTotal && !p.ShowSizeChanger && !p.ShowQuickJumper {
		p.node = row
		return row
	}
	wrap := scene.Flex(scene.Horizontal, th.Space.MD).SetAlign(scene.Center)
	if p.ShowTotal && p.PageSize > 0 {
		total := fmt.Sprintf("共 %d 条", p.Total)
		l := text.LayoutText(total, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		t := scene.Text(scene.TextSpec{Src: total, Layout: l, Color: th.Color.Text})
		// 被动定位锚：total 文字无 hit，文本断言无法定位（breadcrumb 先例）。
		t.SetHit(scene.HitSpec{Label: "page-total"})
		wrap.Add(t)
	}
	wrap.Add(row)
	if p.ShowSizeChanger && p.PageSize > 0 {
		wrap.Add(p.buildSizer(ctx, th))
	}
	if p.ShowQuickJumper {
		wrap.Add(p.buildJumper(ctx, th))
	}
	p.node = wrap
	return wrap
}

// buildSimple 构建简易形态：「{当前}/{总页}」文本 + 跳页输入
// （antd simple——不渲染页码按钮行）。
func (p *Pagination) buildSimple(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	if p.jumper == nil {
		// HitLabel 独立：多卡页面同名锚撞车（第 4 次教训）——
		// simple 与 quick-jumper 两卡各有 jumper。
		p.jumper = &Input{Placeholder: "", Width: 48, Height: 26, HitLabel: "page-jumper-simple"}
	}
	p.jumper.OnSubmit = func(v string) {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			p.SetPage(n)
		}
	}
	wrap := scene.Flex(scene.Horizontal, th.Space.SM).SetAlign(scene.Center)
	cur := fmt.Sprintf("%d", p.Page)
	l := text.LayoutText(cur, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	ct := scene.Text(scene.TextSpec{Src: cur, Layout: l, Color: th.Color.Primary})
	ct.SetHit(scene.HitSpec{Label: "page-current"}) // 被动定位锚
	wrap.Add(ct)
	total := fmt.Sprintf("/ %d", p.totalPages())
	l2 := text.LayoutText(total, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	wrap.Add(scene.Text(scene.TextSpec{Src: total, Layout: l2, Color: th.Color.Text}))
	wrap.Add(ctx.Build(p.jumper))
	p.node = wrap
	return wrap
}

// buildPages 构建页码行（±2 窗口 + 实例池）。
func (p *Pagination) buildPages(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	pages := p.visiblePages()
	// 实例池与可见页对齐：页码窗口滑动时增删实例（保留旧实例的 hover 态）。
	if len(p.buttons) != len(pages) {
		p.buttons = make([]*pageButton, len(pages))
		for i := range p.buttons {
			p.buttons[i] = &pageButton{parent: p}
		}
	}
	row := scene.Flex(scene.Horizontal, th.Space.XS)
	for i, cell := range pages {
		b := p.buttons[i]
		if cell.ellipsis != 0 {
			// 省略号单元格：文本 "…"，点击跳 ±5 页（antd ellipsis 快捷跳转）。
			b.ellipsis, b.page, b.current, b.label = cell.ellipsis, 0, false, "…"
		} else {
			b.ellipsis, b.page, b.current, b.label = 0, cell.page, cell.page == p.Page, fmt.Sprintf("%d", cell.page)
		}
		row.Add(ctx.Build(b))
	}
	return row
}

// buildSizer 构建每页条数切换器（Select 内嵌实例，跨重建持有）。
func (p *Pagination) buildSizer(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	if p.sizer == nil {
		p.sizer = &Select{Width: 88, MaxHeight: 240, Placeholder: ""}
		p.sizer.Options = append([]string{}, sizeChangerOptions...)
	}
	// Selected 与 PageSize 同步（外部直改 PageSize 也要反映，不触发回调）。
	sel := -1
	for i, size := range []int{10, 20, 50} {
		if size == p.PageSize {
			sel = i
			break
		}
	}
	p.sizer.Selected = sel
	p.sizer.OnChange = func(i int) {
		if i < 0 || i >= len(sizeChangerOptions) {
			return
		}
		p.setPageSize([]int{10, 20, 50}[i])
	}
	return ctx.Build(p.sizer)
}

// buildJumper 构建快速跳页："跳至 [input] 页"，回车提交（超范围钳制）。
func (p *Pagination) buildJumper(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	inner := scene.Flex(scene.Horizontal, th.Space.XS).SetAlign(scene.Center)
	jump := "跳至"
	l := text.LayoutText(jump, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	hint := scene.Text(scene.TextSpec{Src: jump, Layout: l, Color: th.Color.Text})
	hint.SetHit(scene.HitSpec{Label: "page-jump-hint"}) // 被动定位锚
	inner.Add(hint)
	if p.jumper == nil {
		p.jumper = &Input{Placeholder: "", Width: 48, Height: 26, HitLabel: "page-jumper"}
	}
	p.jumper.OnSubmit = func(v string) {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			p.SetPage(n)
		}
	}
	inner.Add(ctx.Build(p.jumper))
	to := "页"
	l2 := text.LayoutText(to, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	inner.Add(scene.Text(scene.TextSpec{Src: to, Layout: l2, Color: th.Color.Text}))
	return inner
}

// pageCell 是页码行的一个单元格：页码或省略号。
type pageCell struct {
	page int
	// ellipsis 非 0 = 省略号单元格（点击跳 |ellipsis| 页：+5/-5）。
	ellipsis int
}

// visiblePages 折算页码单元格序列（antd ellipsis 语义）：
// 首页 1 与末页 total 恒显示；当前页 ±2 窗口；窗口与首/末之间有间隙
// 时插省略号（点击跳 ±5）。页数 ≤7 全显无省略。
func (p *Pagination) visiblePages() []pageCell {
	total := p.totalPages()
	if total < 1 {
		return []pageCell{{page: 1}}
	}
	if total <= 7 {
		out := make([]pageCell, 0, total)
		for i := 1; i <= total; i++ {
			out = append(out, pageCell{page: i})
		}
		return out
	}
	out := []pageCell{{page: 1}}
	lo, hi := p.Page-2, p.Page+2
	if lo < 2 {
		lo = 2
	}
	if hi > total-1 {
		hi = total - 1
	}
	if lo > 2 {
		out = append(out, pageCell{ellipsis: -5})
	}
	for i := lo; i <= hi; i++ {
		out = append(out, pageCell{page: i})
	}
	if hi < total-1 {
		out = append(out, pageCell{ellipsis: 5})
	}
	out = append(out, pageCell{page: total})
	return out
}

// pageButton 是单个页码按钮（内部组件）。
type pageButton struct {
	controlBase
	page     int
	current  bool
	label    string
	ellipsis int // 非 0=省略号单元格（点击跳 |ellipsis| 页）
	parent   *Pagination
}

func (b *pageButton) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	fill := geom.Color{}
	fg := th.Color.Text
	// antd：未选页 hover 显示浅灰底（colorFillTertiary 系）；当前页主色实底+白字。
	if b.current {
		fill, fg = th.Color.Primary, th.Color.OnPrimary
	} else if b.hover {
		fill = th.Color.FillHover
	}
	layout := text.LayoutText(b.label, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	w := layout.Size.W + th.Space.MD
	if w < 26 {
		w = 26
	}
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Radius: th.Radius.SM}).SetSize2(w, 26)
	t := scene.Text(scene.TextSpec{Src: b.label, Layout: layout, Color: fg})
	t.SetMargin(geom.InLTRB((w-layout.Size.W)/2, (26-layout.Size.H)/2, 0, 0))
	n.Add(t)
	if b.ellipsis != 0 {
		// 省略号单元格：独立锚（page-ellipsis），点击跳 ±5。
		n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "page-ellipsis", Cursor: scene.CursorPointer})
		parent, jump := b.parent, b.ellipsis
		hnd := b.tapHandler(ctx, false, func() {
			parent.SetPage(parent.Page + jump)
		})
		b.attach(ctx, n, hnd, false)
		return n
	}
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "page", Cursor: scene.CursorPointer})
	parent, page := b.parent, b.page
	hnd := b.tapHandler(ctx, false, func() {
		parent.SetPage(page)
	})
	b.attach(ctx, n, hnd, false)
	return n
}

// ── Breadcrumb ─────────────────────────────────────────────────────

// antd 5.29.3 面包屑盒模型（style/index.ts 计算样式）：
// 行盒 = fontSize 14 × lineHeight 1.5714 = 22；链接 padding 0 4（paddingXXS）、
// margin-inline -4（marginXXS）、radius 4（borderRadiusSM）；分隔符
// margin-inline 8（marginXS）；overlay-link 的 down 图标 12（fontSizeIcon）
// 且与文本间距 4（marginXXS）。
const (
	antdBreadcrumbLineMul    = 22.0 / 14.0
	antdBreadcrumbItemH      = float32(22)
	antdBreadcrumbPadX       = float32(4)
	antdBreadcrumbSepMargin  = float32(8)
	antdBreadcrumbEnterDelay = 150 * time.Millisecond // Dropdown mouseEnterDelay 0.15s
	antdBreadcrumbLeaveDelay = 100 * time.Millisecond // Dropdown mouseLeaveDelay 0.1s
)

// Breadcrumb 是面包屑导航。最后一项为当前页（高亮且不可点）。
//
// 对齐 antd 5.29.3：默认分隔符 "/"（Separator 可自定义）；非末项且
// （OnClick 或 menu）为链接语义——hover 前景 colorText + 底
// colorBgTextHover + 4 圆角（antd `<a class="ant-breadcrumb-link">` /
// `-overlay-link`）；菜单为 hover 触发（进入 150ms / 离开 100ms，
// 同 Dropdown 默认 trigger），Esc/外点关闭，末项允许菜单。
type Breadcrumb struct {
	Items   []string
	OnClick func(int)
	// OnMenuClick 下拉菜单子项点击回调（参数=面包屑项下标+子项 label）。
	OnMenuClick func(itemIndex int, label string)
	// Menus 按项下标挂下拉菜单（antd items[].menu）：非空时该项渲染
	// down 图标（12px，继承当前文字色）并成为 overlay-link（hover 触发
	// 开层）。
	Menus [][]string
	// Icons 按项下标挂前置图标（antd items[].icon——官方 withIcon demo
	// 直译）：wg 图标名（Icon 组件集），14px（iconFontSize）继承当前
	// 文字色、与文本间距 4；标题留空=纯图标项。
	Icons []string
	// Separator 自定义分隔符（antd separator，默认 "/"；空=默认）。
	Separator string

	node  *scene.Node
	items []*crumbItem // 跨重建持稳（hover/手势实例不能每帧新建）
	// handles 浮层句柄（同一时刻至多一个；OnClose 清记录）。
	handles map[int]overlay.Handle
	openIdx int // 已开面板项下标（-1=无）
	showIdx int // 待开项下标（-1=无）
	ready   bool
	// menuHover 菜单项悬停下标（-1=无）；悬停视觉由 Build 状态驱动。
	menuHover int
	showTimer *time.Timer
	hideTimer *time.Timer
}

// Node 返回最近一次构建出的场景节点。
func (b *Breadcrumb) Node() *scene.Node { return b.node }

// menuOf 取第 i 项的菜单项列表（越界/未设返回 nil）。
func (b *Breadcrumb) menuOf(i int) []string {
	if i >= 0 && i < len(b.Menus) {
		return b.Menus[i]
	}
	return nil
}

// iconOf 取第 i 项的前置图标名（越界/未设返回空）。
func (b *Breadcrumb) iconOf(i int) string {
	if i >= 0 && i < len(b.Icons) {
		return b.Icons[i]
	}
	return ""
}

// separator 返回生效的分隔符（空=antd 默认 "/"）。
func (b *Breadcrumb) separator() string {
	if b.Separator != "" {
		return b.Separator
	}
	return "/"
}

// stopTimer 取消并清空定时器槽。
func stopTimer(slot **time.Timer) {
	if *slot != nil {
		(*slot).Stop()
		*slot = nil
	}
}

// closeMenu 关闭全部已开菜单面板并清空计时。
func (b *Breadcrumb) closeMenu(ctx *ui.BuildContext) {
	stopTimer(&b.showTimer)
	stopTimer(&b.hideTimer)
	b.showIdx = -1
	if ctx != nil && ctx.Overlay != nil {
		for _, h := range b.handles {
			if h != 0 {
				ctx.Overlay.Close(h)
			}
		}
	}
	b.handles = nil
	b.openIdx = -1
}

// hoverMenu 是带菜单项的 Enter：取消延迟隐藏，150ms（antd
// mouseEnterDelay）后开层；已展示本项则保持。
func (b *Breadcrumb) hoverMenu(ctx *ui.BuildContext, c *crumbItem) {
	stopTimer(&b.hideTimer)
	if b.openIdx == c.index || b.showIdx == c.index {
		return
	}
	stopTimer(&b.showTimer)
	idx := c.index
	b.showIdx = idx
	uiTimer(ctx, &b.showTimer, antdBreadcrumbEnterDelay, func() {
		b.showIdx = -1
		if idx != c.index || b.openIdx == idx || len(b.menuOf(idx)) == 0 {
			return
		}
		b.showMenu(ctx, c)
	})
}

// toggleMenu 是带菜单项的点击开合（wg 补充语义：antd hover trigger 下
// 点击触发区经弹层外 mousedown 关闭；wg 让点击在关闭态直接开层）。
// 面板开着时 down 已被弹层吞掉，不会走到这里——天然只做"开"。
func (b *Breadcrumb) toggleMenu(ctx *ui.BuildContext, c *crumbItem) {
	stopTimer(&b.showTimer)
	b.showIdx = -1
	if b.openIdx == c.index {
		b.closeMenu(ctx)
		return
	}
	b.showMenu(ctx, c)
}

// leaveMenu 是带菜单项的 Leave：未开层则取消待开；已开层 100ms
// （antd mouseLeaveDelay）后关——进入面板会取消。
func (b *Breadcrumb) leaveMenu(ctx *ui.BuildContext, c *crumbItem) {
	if b.showIdx == c.index {
		stopTimer(&b.showTimer)
		b.showIdx = -1
	}
	if b.openIdx == c.index {
		uiTimer(ctx, &b.hideTimer, antdBreadcrumbLeaveDelay, func() { b.closeMenu(ctx) })
	}
}

// cancelHide 在指针进入面板时取消延迟关闭（rc-trigger 弹层保持语义）。
func (b *Breadcrumb) cancelHide() { stopTimer(&b.hideTimer) }

// scheduleHide 在指针离开面板后延迟关闭。
func (b *Breadcrumb) scheduleHide(ctx *ui.BuildContext) {
	uiTimer(ctx, &b.hideTimer, antdBreadcrumbLeaveDelay, func() { b.closeMenu(ctx) })
}

// showMenu 弹出第 i 项的下拉菜单浮层（antd Dropdown 菜单同款形态与
// 度量：面板内距 4 / 圆角 8 / 次级阴影；行高 32（22 行盒 + 上下 5）、
// 横内距 12、圆角 4、hover FillHover 底）。
func (b *Breadcrumb) showMenu(ctx *ui.BuildContext, c *crumbItem) {
	if ctx == nil || ctx.Overlay == nil {
		return
	}
	menu := b.menuOf(c.index)
	anchor := c.Node()
	if len(menu) == 0 || anchor == nil {
		return
	}
	th := ctx.ThemeOr()
	// 切换分支：关掉旧面板（antd 每项独立 Dropdown，视觉上等同切换）。
	b.closeMenu(ctx)
	font := ui.FontOf(th, th.Font.SizeBase)
	layouts := make([]*text.Layout, len(menu))
	maxW := float32(0)
	for i, label := range menu {
		layouts[i] = text.LayoutText(label, font, text.Options{MaxLines: 1})
		if w := layouts[i].Size.W + 24; w > maxW {
			maxW = w
		}
	}
	lead := (32 - antdBreadcrumbItemH) / 2
	idx := c.index
	b.openIdx = idx
	b.menuHover = -1
	b.handles = map[int]overlay.Handle{
		idx: ctx.Overlay.Show(overlay.Entry{
			Band:      theme.BandPopup,
			Anchor:    overlay.NodeAnchor(anchor),
			Placement: overlay.PlacementBottomStart,
			Size:      geom.Size{W: maxW + 8, H: 0}, // 高自适应（+面板 4×2 内距）
			Dismiss:   overlay.DismissOutsideClick | overlay.DismissEsc,
			Tag:       "breadcrumb-menu",
			OnClose: func() {
				stopTimer(&b.showTimer)
				stopTimer(&b.hideTimer)
				b.menuHover = -1
				if b.handles != nil {
					delete(b.handles, idx)
				}
				if b.openIdx == idx {
					b.openIdx = -1
				}
			},
			// 槽位上下文：菜单项悬停/主题变更只重建浮层 Slot。
			BuildCtx: func(oc any) *scene.Node {
				sc := ui.OverlayCtx(oc, ctx)
				th := sc.ThemeOr()
				font := ui.FontOf(th, th.Font.SizeBase)
				col := scene.Flex(scene.Vertical, 0)
				col.SetBox(scene.BoxSpec{
					Fill:   scene.Solid(th.Color.Surface),
					Radius: th.Radius.LG,
					Shadow: func() *scene.ShadowSpec {
						if len(th.Elevation) > 1 {
							e := th.Elevation[1]
							return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
						}
						return nil
					}(),
				})
				col.SetPadding(geom.InLTRB(4, 4, 4, 4))
				col.SetKey(fmt.Sprintf("breadcrumb|%p|menu-panel", b))
				for i, label := range menu {
					i, lbl, layout := i, label, layouts[i]
					rowBox := scene.BoxSpec{Radius: th.Radius.SM}
					if i == b.menuHover {
						rowBox.Fill = scene.Solid(th.Color.FillHover)
					}
					row := scene.Box(rowBox).SetSize2(maxW, 32)
					row.SetKey(fmt.Sprintf("breadcrumb|%p|menu|%d|%d", b, idx, i))
					row.SetPadding(geom.InLTRB(12, 0, 12, 0))
					tn := scene.Text(scene.TextSpec{Src: lbl, Layout: layout, Color: th.Color.Text, MaxLines: 1, LayoutFont: font})
					tn.SetMargin(geom.InLTRB(0, lead+(antdBreadcrumbItemH-layout.Size.H)/2, 0, 0))
					row.Add(tn)
					row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "breadcrumb-menu-item", Cursor: scene.CursorPointer})
					if sc.Input != nil {
						// down 即执行（浮层 tap 配对在延迟隐藏时序下不可靠——
						// Dropdown 同款结论）：关面板 → OnMenuClick。
						sc.Input.Set(row, input.Handler{
							Pointer: func(ev *input.PointerEvent) bool {
								if !ev.Down() {
									return false
								}
								b.closeMenu(sc)
								if b.OnMenuClick != nil {
									b.OnMenuClick(idx, lbl)
								}
								return true
							},
							Enter: func(*input.PointerEvent) {
								b.cancelHide()
								if b.menuHover != i {
									b.menuHover = i
									sc.RefreshSlot()
								}
							},
							Leave: func(*input.PointerEvent) {
								if b.menuHover == i {
									b.menuHover = -1
									sc.RefreshSlot()
								}
								b.scheduleHide(sc)
							},
						})
					}
					col.Add(row)
				}
				// 面板级 Enter/Leave：指针停在 4px 内距（行外）也保持/延迟关闭。
				if sc.Input != nil {
					sc.Input.Set(col, input.Handler{
						Enter: func(*input.PointerEvent) { b.cancelHide() },
						Leave: func(*input.PointerEvent) { b.scheduleHide(sc) },
					})
				}
				return col
			},
		}),
	}
}

// crumbItem 是单个面包屑项（内部组件）。
type crumbItem struct {
	controlBase
	bc    *Breadcrumb
	index int
	label string
}

// Build 实现 ui.Widget。
func (c *crumbItem) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	last := c.index == len(c.bc.Items)-1
	hasMenu := len(c.bc.menuOf(c.index)) > 0
	clickable := !last && c.bc.OnClick != nil

	font := ui.FontOf(th, th.Font.SizeBase)
	layout := text.LayoutText(c.label, font, text.Options{MaxLines: 1})
	// antd 22px 行盒 = 内容自然高 + 半行距上移。引擎的行盒把字形从行盒
	// **顶部**排起（不加半行距），直接用 22 行高 Layout 会让字形比 antd
	// 高约 2px（末项/分隔符实测偏上）；统一用自然布局 + 半行距偏移。
	// 纯图标项（标题空）内容高 = 图标 14。
	contentH := layout.Size.H
	if c.label == "" {
		contentH = 14
	}
	lead := (antdBreadcrumbItemH - contentH) / 2
	if lead < 0 {
		lead = 0
	}

	// 色阶：itemColor=colorTextDescription（0.45）→ 末项 colorText（0.88）；
	// 链接/overlay-link hover 前景 colorText。
	fg := th.Color.TextDescription
	if last {
		fg = th.Color.Text
	}
	if (hasMenu || clickable) && c.hover {
		fg = th.Color.Text
	}

	// 内容行：图标 + 文本 +（菜单）down 图标，间距 4（antd
	// `.anticon + span` margin-inline-start 4 / overlay-link 图标 4；
	// 图标 14 = iconFontSize）。整体半行距下移，盒内垂直居中。
	content := scene.Flex(scene.Horizontal, antdBreadcrumbPadX).SetCrossAlign(scene.CrossCenter)
	content.SetMargin(geom.InLTRB(0, lead, 0, 0))
	if iconName := c.bc.iconOf(c.index); iconName != "" {
		ic := ctx.Build((&Icon{Name: iconName, Size: 14, Color: fg}))
		ic.SetHit(scene.HitSpec{Label: "breadcrumb-icon"})
		content.Add(ic)
	}
	if c.label != "" {
		content.Add(scene.Text(scene.TextSpec{Src: c.label, Layout: layout, Color: fg, MaxLines: 1, LayoutFont: font}))
	}
	if hasMenu {
		content.Add(ctx.Build((&Icon{Name: "down", Size: 12, Color: fg})))
	}

	if hasMenu || clickable {
		// ant-breadcrumb-link（`<a>`）/ overlay-link：22 高、padding 0 4、
		// margin-inline -4、radius 4；hover 底 colorBgTextHover。
		spec := scene.BoxSpec{Radius: th.Radius.SM}
		if c.hover {
			spec.Fill = scene.Solid(th.Color.BgTextHover)
		}
		box := scene.Box(spec)
		box.SetHeight(antdBreadcrumbItemH)
		box.SetPadding(geom.InLTRB(antdBreadcrumbPadX, 0, antdBreadcrumbPadX, 0))
		box.SetMargin(geom.InLTRB(-antdBreadcrumbPadX, 0, -antdBreadcrumbPadX, 0))
		box.Add(content)
		box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "breadcrumb", Cursor: scene.CursorPointer})
		idx := c.index
		h := c.tapHandler(ctx, false, func() {
			switch {
			case hasMenu:
				// 悬停为主触发（antd 默认）；点击亦可开合（用户诉求补充）。
				c.bc.toggleMenu(ctx, c)
			case c.bc.OnClick != nil:
				c.bc.OnClick(idx)
			}
		})
		if hasMenu {
			prevEnter, prevLeave := h.Enter, h.Leave
			h.Enter = func(e *input.PointerEvent) {
				prevEnter(e)
				c.bc.hoverMenu(ctx, c)
			}
			h.Leave = func(e *input.PointerEvent) {
				prevLeave(e)
				c.bc.leaveMenu(ctx, c)
			}
		}
		c.attach(ctx, box, h, false)
		return box
	}
	// 纯文本项（span 语义）：22 盒、无内距/外边距/悬停；被动定位锚
	// （末项当前页同样走这里）。
	box := scene.Box(scene.BoxSpec{})
	box.SetHeight(antdBreadcrumbItemH)
	box.Add(content)
	box.SetHit(scene.HitSpec{Label: "breadcrumb-item"})
	return box
}

// Build 实现 ui.Widget。
func (b *Breadcrumb) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	if !b.ready {
		b.openIdx, b.showIdx = -1, -1
		b.ready = true
	}
	if len(b.items) != len(b.Items) {
		b.items = make([]*crumbItem, len(b.Items))
		for i := range b.items {
			b.items[i] = &crumbItem{bc: b, index: i}
		}
	}
	for i, it := range b.items {
		it.label = b.Items[i]
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	sepText := b.separator()
	sepLayout := text.LayoutText(sepText, font, text.Options{MaxLines: 1})
	sepLead := (antdBreadcrumbItemH - sepLayout.Size.H) / 2
	if sepLead < 0 {
		sepLead = 0
	}
	// antd `ol { display:flex; flex-wrap: wrap }`：scene.Wrap 换行语义。
	row := scene.Wrap(scene.Horizontal, 0, 0)
	for i, it := range b.items {
		if i > 0 {
			// 分隔符：22 行盒（自然布局 + 半行距），margin-inline 8。
			sepBox := scene.Box(scene.BoxSpec{})
			sepBox.SetHeight(antdBreadcrumbItemH)
			sepBox.SetMargin(geom.InLTRB(antdBreadcrumbSepMargin, 0, antdBreadcrumbSepMargin, 0))
			sep := scene.Text(scene.TextSpec{Src: sepText, Layout: sepLayout, Color: th.Color.TextDescription, MaxLines: 1, LayoutFont: font})
			sep.SetMargin(geom.InLTRB(0, sepLead, 0, 0))
			sepBox.Add(sep)
			sepBox.SetHit(scene.HitSpec{Label: "breadcrumb-separator"})
			row.Add(sepBox)
		}
		row.Add(ctx.Build(it))
	}
	b.node = row
	return row
}

// ── Collapse ───────────────────────────────────────────────────────

// antd 5.29.3 源码/UMD 实测常量（components/collapse/style/index.ts）：
// 行高种子 1.5714（表头行盒 = 字号×1.5714）、箭头 12（fontSizeIcon）、
// 图标右距 12（marginSM）、面板圆角 8（borderRadiusLG）。
const (
	collapseLineMul       = float32(1.5714285714285714)
	collapseArrowSize     = float32(12)
	collapseIconPadEnd    = float32(12)
	collapseBorderDeflate = float32(1)
)

// CollapseSize 是面板尺寸档（antd size，默认 middle）。
type CollapseSize uint8

const (
	// CollapseSizeMiddle 默认档：表头 46、内容内距 16。
	CollapseSizeMiddle CollapseSize = iota
	// CollapseSizeSmall 小档：表头 38、内容内距 12。
	CollapseSizeSmall
	// CollapseSizeLarge 大档：表头 57.14（16 字 ×1.5714 行盒）、内容内距 24。
	CollapseSizeLarge
)

// CollapseCollapsible 是可折叠触发区域（antd collapsible）。
type CollapseCollapsible uint8

const (
	// CollapseCollapsibleDefault 整行表头可点（antd 默认）。
	CollapseCollapsibleDefault CollapseCollapsible = iota
	// CollapseCollapsibleHeader 仅标题与图标可点。
	CollapseCollapsibleHeader
	// CollapseCollapsibleIcon 仅图标可点。
	CollapseCollapsibleIcon
	// CollapseCollapsibleDisabled 禁用：色 25%、not-allowed、不可聚焦。
	CollapseCollapsibleDisabled
)

// CollapseIconPosition 是展开图标位置（antd expandIconPosition）。
type CollapseIconPosition uint8

const (
	// CollapseIconStart 图标在标题前（antd 默认）。
	CollapseIconStart CollapseIconPosition = iota
	// CollapseIconEnd 图标在末尾（标题/extra 之后）。
	CollapseIconEnd
)

// CollapsePanel 是折叠面板的一项。
type CollapsePanel struct {
	Title   string
	Content ui.Widget
	// Extra 自定义渲染右上角内容（antd extra）；点击不切换面板由内容
	// 组件的命中消费决定（自身带 handler 的控件会先消费指针）。
	Extra ui.Widget
	// ShowArrow 是否展示箭头（antd showArrow，nil=是）。
	ShowArrow *bool
	// Collapsible 覆盖组的可折叠触发区域（antd item collapsible，nil=继承）。
	Collapsible *CollapseCollapsible
}

// Collapse 是折叠面板组（antd Collapse 语义）。
//
// 对齐 antd 5.29.3（rc-collapse 3.9）：默认可多开（Accordion=false 才是
// 官网默认），activeKey 数组序 = 激活先后；根容器 fillAlter 底 + 1px 描边
// + 圆角 8，项间 1px 分隔线；表头 12/16 内距 + 22 行盒 = 46，箭头 12×12
// 展开旋转 90°；内容白底 + 1px 顶线 + 16 内距。
type Collapse struct {
	controlBase
	Panels []CollapsePanel
	// Accordion 手风琴模式（antd accordion）：独占单开，点击已展开项全部
	// 收起。默认 false = 多开（antd 默认）。
	Accordion bool
	// ActiveKeys 当前展开面板下标；数组顺序 = 激活先后（antd activeKey
	// 数组序；初始值即 antd defaultActiveKey）。antd 受控 activeKey 的
	// "外部回写"在 wg 命令式模型中合并为直接改该字段。
	ActiveKeys []int
	// OnChange 切换后回调最新的展开下标数组（副本；全收为空）。
	OnChange func(keys []int)
	// Size 面板尺寸档（antd size，默认 CollapseSizeMiddle）。
	Size CollapseSize
	// Borderless 无根描边（antd bordered=false）：项间仍保留 1px 线，
	// 内容区透明、无顶线、内距 4/16/16。
	Borderless bool
	// Ghost 幽灵形态（antd ghost）：根透明无边框、项无线、内容透明、
	// 内容内距 12/16。
	Ghost bool
	// Carded 是 wg 扩展：每项独立 fillAlter 圆角卡片 + 24 间距（官方
	// custom demo 的 per-item style 等价：marginBottom 24 / colorFillAlter
	// / borderRadiusLG / 无根底），常与 Borderless 搭配。
	Carded bool
	// ExpandIconPosition 展开图标位置（antd expandIconPosition）。
	ExpandIconPosition CollapseIconPosition
	// ExpandIcon 自定义展开图标（antd expandIcon）：接收展开态返回图标
	// 组件；nil 用内置 right 箭头（带 0.3s 旋转）。自定义图标不做旋转
	// 过渡（由函数按状态自绘）。
	ExpandIcon func(open bool) ui.Widget
	// Collapsible 组级可折叠触发区域（antd collapsible，默认整行表头）。
	Collapsible CollapseCollapsible

	items []*collapseItem // 跨 Build 持有（焦点链与动画状态稳定）
}

// NewCollapse 创建折叠面板组（默认多开、全部收起）。
func NewCollapse(panels ...CollapsePanel) *Collapse {
	c := &Collapse{Panels: panels}
	c.syncItems()
	return c
}

// isOpen 判断面板是否展开。
func (c *Collapse) isOpen(i int) bool {
	for _, k := range c.ActiveKeys {
		if k == i {
			return true
		}
	}
	return false
}

// toggle 切换面板 i（表头点击与 Enter 共用）。
func (c *Collapse) toggle(i int) {
	if c.Accordion {
		if len(c.ActiveKeys) == 1 && c.ActiveKeys[0] == i {
			c.ActiveKeys = []int{}
		} else {
			c.ActiveKeys = []int{i}
		}
	} else {
		next := make([]int, 0, len(c.ActiveKeys)+1)
		removed := false
		for _, k := range c.ActiveKeys {
			if k == i {
				removed = true
				continue
			}
			next = append(next, k)
		}
		if !removed {
			next = append(next, i)
		}
		c.ActiveKeys = next
	}
	c.MarkDirty()
	if c.OnChange != nil {
		c.OnChange(append([]int(nil), c.ActiveKeys...))
	}
}

// collapsibleOf 解析面板的可折叠触发区域（item 覆盖组）。
func (c *Collapse) collapsibleOf(p CollapsePanel) CollapseCollapsible {
	if p.Collapsible != nil {
		return *p.Collapsible
	}
	return c.Collapsible
}

// bordered 表示根描边形态（ghost 恒无）。
func (c *Collapse) bordered() bool { return !c.Borderless && !c.Ghost }

// collapseMetrics 是尺寸档解析后的表头/内容度量（antd 5.29.3 实测）。
type collapseMetrics struct {
	font, line                float32
	padV, padLeft, padRight   float32
	iconBoxH, iconMarginStart float32
	content                   geom.Insets // L,T,R,B
}

// metricsOf 解析当前尺寸档的度量；变体内容内距按官方生成序覆盖尺寸档。
func (c *Collapse) metricsOf(th *theme.Data) collapseMetrics {
	m := collapseMetrics{
		font: th.Font.SizeBase, line: th.Font.SizeBase * collapseLineMul,
		padV: 12, padLeft: 16, padRight: 16,
		iconBoxH: 22, iconMarginStart: 0,
		content: geom.InLTRB(16, 16, 16, 16),
	}
	switch c.Size {
	case CollapseSizeSmall:
		// 官方 small：padding 8 12 + paddingInlineStart 8；icon 左移 4。
		m.padV, m.padLeft, m.padRight = 8, 8, 12
		m.iconMarginStart = 4
		m.content = geom.InLTRB(12, 12, 12, 12)
	case CollapseSizeLarge:
		// 官方 large：项字 16、表头行高按 unitless 1.5714×16=25.14（高
		// 57.14）；padding 16 24 + 起始 16；icon 高 24、左移 8；内容 24。
		m.font, m.line = th.Font.SizeLG, th.Font.SizeLG*collapseLineMul
		m.padV, m.padLeft, m.padRight = 16, 16, 24
		m.iconBoxH, m.iconMarginStart = 24, 8
		m.content = geom.InLTRB(24, 24, 24, 24)
	}
	// 变体内距覆盖（官方 borderless/ghost 规则生成在尺寸档之后）。
	if c.Ghost {
		m.content = geom.InLTRB(16, 12, 16, 12)
	} else if c.Borderless || c.Carded {
		m.content = geom.InLTRB(16, 4, 16, 16)
	}
	return m
}

// syncItems 保证内部项与 Panels 对齐（只增不减：焦点节点按控件身份
// 稳定，Panels 变短时多余项不再构建，不重建焦点链）。
func (c *Collapse) syncItems() {
	for len(c.items) < len(c.Panels) {
		c.items = append(c.items, &collapseItem{index: len(c.items), parent: c})
	}
}

// anyAnimating 报告是否有面板处于展开/收起动画。
func (c *Collapse) anyAnimating() bool {
	for _, it := range c.items {
		if it.openCtrl != nil && (it.openCtrl.Animating() || it.arrowCtrl.Animating()) {
			return true
		}
	}
	return false
}

// tick 推进展开/收起动画（Ticker 通道：布局前执行，逐帧只改节点属性）。
func (c *Collapse) tick(ctx *ui.BuildContext, now time.Duration) {
	moving := false
	for i, it := range c.items {
		if it.openCtrl == nil {
			continue
		}
		if it.openCtrl.Animating() {
			it.openCtrl.Step(now)
			p := it.openCtrl.Value()
			if it.wrap != nil {
				// 高度只改外层裁剪盒；内容盒高度随内容（嵌套子面板增长时
				// 目标高度用实测高兜底，不让动画期裁掉新长出的部分）。
				target := it.natural
				if it.content != nil && it.content.Size().H > target {
					target = it.content.Size().H
				}
				if it.openCtrl.Animating() {
					it.wrap.SetHeight(collapseAnimHeight(target, p))
				} else {
					it.wrap.SetHeightAuto() // 落定：恢复随内容
				}
			}
			if it.openCtrl.Animating() {
				moving = true
			} else if p <= 0 && !c.isOpen(i) {
				c.MarkDirty() // 收起落定：重建移除内容区
			}
		}
		if it.arrowCtrl.Animating() {
			it.arrowCtrl.Step(now)
			if it.arrowNode != nil {
				it.arrowNode.SetTransform(geom.Rotate(it.arrowCtrl.Value() * float32(math.Pi) / 2))
			}
			if it.arrowCtrl.Animating() {
				moving = true
			}
		}
	}
	if !moving && ctx != nil && ctx.Ticker != nil {
		ctx.Ticker(c, nil)
	}
}

// Build 实现 ui.Widget。
func (c *Collapse) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	th := ctx.ThemeOr()
	c.syncItems()
	bordered := c.bordered()
	spec := scene.BoxSpec{}
	switch {
	case c.Ghost:
		// 官方 ghost：根透明无边框。
	case c.Carded:
		// 官方 custom demo 的根 style：colorBgContainer（白）。
		spec.Fill = scene.Solid(th.Color.Surface)
		if bordered {
			spec.Border = scene.Stroke(th.Color.Border, 1)
			spec.Radius = th.Radius.LG
		}
	default:
		// colorFillAlter 等价（borderless 仍保留根底）。
		spec.Fill = scene.Solid(th.Color.SurfaceSunken)
		if bordered {
			spec.Border = scene.Stroke(th.Color.Border, 1)
			spec.Radius = th.Radius.LG
		}
	}
	root := scene.Box(spec)
	// 官方块级宽度：默认撑满父级内容宽（antd 无 width 时 auto=100%）。
	root.SetFillWidth(true)
	if bordered {
		// 官方 border-box：项/内容从描边内侧起算（同 Card 手法）。
		root.SetPadding(geom.InLTRB(collapseBorderDeflate, collapseBorderDeflate, collapseBorderDeflate, collapseBorderDeflate))
	}
	col := scene.Flex(scene.Vertical, 0)
	col.SetCrossAlign(scene.CrossStretch)
	col.SetFillWidth(true)
	m := c.metricsOf(th)
	for i := range c.Panels {
		col.Add(c.items[i].Build(ctx, th, m))
	}
	root.Add(col)
	root.SetHit(scene.HitSpec{Label: "collapse-root"})
	c.node = root
	if c.anyAnimating() && ctx.Ticker != nil {
		ctx.Ticker(c, func(now time.Duration) { c.tick(ctx, now) })
	}
	return root
}

// collapseItem 是单个折叠项（内部组件；跨 Build 持有动画/焦点状态）。
type collapseItem struct {
	controlBase
	index  int
	parent *Collapse

	openCtrl  *ui.Controller
	arrowCtrl *ui.Controller
	wrap      *scene.Node // 外层裁剪盒（动效期改它，内容盒高度随内容静止）
	content   *scene.Node // 内容盒（自然高，始终不透明绘制）
	arrowNode *scene.Node // 箭头 Transform 节点
	natural   float32     // 内容自然高度（Build 期按组宽实测）
	inited    bool
	iconTap   *ui.GestureDetector // collapsible=header 的图标次通道
}

// groupWidth 返回面板内容可用宽（根宽减描边让位）；未知返回 0。
func (ci *collapseItem) groupWidth() float32 {
	if ci.parent == nil || ci.parent.node == nil {
		return 0
	}
	w := ci.parent.node.Size().W
	if ci.parent.bordered() {
		w -= 2 * collapseBorderDeflate
	}
	if w <= 0 {
		return 0
	}
	return w
}

// wireToggle 把切换处理器挂到节点（主通道：可聚焦 + Enter）。
func (ci *collapseItem) wireToggle(ctx *ui.BuildContext, node *scene.Node, canFocus bool) {
	parent, index := ci.parent, ci.index
	hnd := ci.tapHandlerPassive(ctx, false, func() { parent.toggle(index) })
	hnd.Key = func(e *input.KeyEvent) bool {
		if e.Kind == input.KeyUp {
			return false
		}
		if e.Code == input.CodeEnter {
			parent.toggle(index)
			return true
		}
		if ctx.Focus != nil {
			return ctx.Focus.HandleKey(e)
		}
		return false
	}
	ci.attach(ctx, node, hnd, canFocus)
}

// wireIconTap 挂图标次通道（collapsible=header：图标也可点，不占焦点）。
func (ci *collapseItem) wireIconTap(ctx *ui.BuildContext, node *scene.Node) {
	if ctx == nil || ctx.Input == nil || node == nil {
		return
	}
	if ci.iconTap == nil {
		ci.iconTap = &ui.GestureDetector{}
	}
	g := ci.iconTap
	parent, index := ci.parent, ci.index
	g.OnTap = func(geom.Point) { parent.toggle(index) }
	ctx.Input.Set(node, g.Handler())
}

// Build 构建单个折叠项。
func (ci *collapseItem) Build(ctx *ui.BuildContext, th *theme.Data, m collapseMetrics) *scene.Node {
	c := ci.parent
	panel := c.Panels[ci.index]
	target := c.isOpen(ci.index)
	mode := c.collapsibleOf(panel)
	disabled := mode == CollapseCollapsibleDisabled

	// 时长：无帧驱动（独立单测）或 ReduceMotion 时直达终态。
	dur, arrowDur := ctx.Motion(th.Motion.Mid), ctx.Motion(th.Motion.Slow)
	if ctx.Ticker == nil {
		dur, arrowDur = 0, 0
	}
	if ci.openCtrl == nil {
		ci.openCtrl = ui.NewController(dur, th.Motion.EaseInOut)
		ci.arrowCtrl = ui.NewController(arrowDur, th.Motion.EaseInOut)
	}
	ci.openCtrl.SetDuration(dur).SetCurve(th.Motion.EaseInOut)
	ci.arrowCtrl.SetDuration(arrowDur).SetCurve(th.Motion.EaseInOut)
	tv := float32(0)
	if target {
		tv = 1
	}
	now := ui.Now(ctx)
	if !ci.inited {
		ci.inited = true
		ci.openCtrl.SetValue(tv) // 初始展开不做出现动画（motionAppear=false）
		ci.arrowCtrl.SetValue(tv)
	} else {
		ci.openCtrl.To(tv, now)
		ci.arrowCtrl.To(tv, now)
	}
	p := ci.openCtrl.Value()

	titleColor, arrowColor := th.Color.Text, th.Color.Text
	if disabled {
		titleColor, arrowColor = th.Color.TextPlaceholder, th.Color.TextPlaceholder
	}

	// 表头：icon 盒（右距 12）+ 标题（flex auto、antd 行盒）+ extra。
	// 标题排版宽钉死自然宽：引擎的受限宽重排会丢显式行高选项（行盒回退
	// 字体默认），钉死可保证行盒与表头高稳定（Avatar 同款手法）。
	font := ui.FontOf(th, m.font)
	titleLayout := text.LayoutText(panel.Title, font, text.Options{
		LineHeight: m.line / m.font, MaxLines: 1,
	})
	title := scene.Text(scene.TextSpec{
		Src: panel.Title, Layout: titleLayout, Color: titleColor,
		MaxLines: 1, LayoutFont: font, MaxWidth: titleLayout.Size.W, LayoutW: titleLayout.Size.W,
	})
	// 标题 flex 1 增长（antd header-text flex:auto）：把 extra/末尾图标
	// 顶到右侧；排版宽已钉死自然宽，节点拉伸不触发重排。
	title.SetFlex(1, scene.FlexTight)
	titleHit := scene.HitSpec{Label: "collapse-title"}
	if mode == CollapseCollapsibleHeader {
		titleHit = scene.HitSpec{Behavior: scene.HitOpaque, Label: "collapse-title", Cursor: scene.CursorPointer}
	}
	title.SetHit(titleHit)

	showArrow := panel.ShowArrow == nil || *panel.ShowArrow
	var iconBox *scene.Node
	if showArrow {
		iconBox = scene.Box(scene.BoxSpec{})
		iconBox.SetHeight(m.iconBoxH)
		iconBox.SetAlign(scene.CenterLeft)
		iconBox.SetMargin(geom.InLTRB(m.iconMarginStart, 0, 0, 0))
		if c.ExpandIconPosition == CollapseIconEnd {
			// 官方 icon-position-end：pad-right 0 / pad-left 12（marginSM）。
			iconBox.SetPadding(geom.InLTRB(collapseIconPadEnd, 0, 0, 0))
		} else {
			iconBox.SetPadding(geom.InLTRB(0, 0, collapseIconPadEnd, 0))
		}
		if c.ExpandIcon != nil {
			if n := buildChild(ctx, c.ExpandIcon(target)); n != nil {
				n.SetHitLabel("collapse-arrow")
				iconBox.Add(n)
			}
			ci.arrowNode = nil
		} else {
			icon := ctx.Build((&Icon{Name: "right", Size: collapseArrowSize, Color: arrowColor}))
			arrow := scene.Transform(geom.Rotate(ci.arrowCtrl.Value()*float32(math.Pi)/2), icon)
			arrow.SetTransformOrigin(scene.Center)
			arrow.SetHit(scene.HitSpec{Label: "collapse-arrow"})
			ci.arrowNode = arrow
			iconBox.Add(arrow)
		}
		if mode == CollapseCollapsibleHeader || mode == CollapseCollapsibleIcon {
			iconBox.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "collapse-expand-icon", Cursor: scene.CursorPointer})
		} else {
			iconBox.SetHit(scene.HitSpec{Label: "collapse-expand-icon"})
		}
	}

	var extra *scene.Node
	if panel.Extra != nil {
		extra = scene.Box(scene.BoxSpec{})
		if n := buildChild(ctx, panel.Extra); n != nil {
			extra.Add(n)
		}
		extra.SetHit(scene.HitSpec{Label: "collapse-extra"})
	}

	var kids []*scene.Node
	if c.ExpandIconPosition == CollapseIconEnd {
		kids = append(kids, title)
		if extra != nil {
			kids = append(kids, extra)
		}
		if iconBox != nil {
			kids = append(kids, iconBox)
		}
	} else {
		if iconBox != nil {
			kids = append(kids, iconBox)
		}
		kids = append(kids, title)
		if extra != nil {
			kids = append(kids, extra)
		}
	}
	header := scene.Flex(scene.Horizontal, 0, kids...)
	header.SetCrossAlign(scene.CrossStart)
	header.SetPadding(geom.InLTRB(m.padLeft, m.padV, m.padRight, m.padV))
	headerCursor := scene.CursorPointer
	switch mode {
	case CollapseCollapsibleHeader, CollapseCollapsibleIcon:
		headerCursor = scene.CursorArrow // 官方：表头本身默认光标
	case CollapseCollapsibleDisabled:
		headerCursor = scene.CursorNotAllowed
	}
	header.SetHit(scene.HitSpec{
		Behavior: scene.HitOpaque, Label: "collapse",
		Cursor: headerCursor, Disabled: disabled,
	})

	switch mode {
	case CollapseCollapsibleDisabled:
		// 禁用：不可点、不可聚焦（官方 tabindex=-1 / not-allowed / 色 .25）。
	case CollapseCollapsibleIcon:
		ci.wireToggle(ctx, iconBox, true)
	case CollapseCollapsibleHeader:
		ci.wireToggle(ctx, title, true) // 标题主通道（可聚焦 + Enter）
		ci.wireIconTap(ctx, iconBox)    // 图标次通道
	default:
		ci.wireToggle(ctx, header, true)
	}

	inner := scene.Flex(scene.Vertical, 0)
	inner.SetCrossAlign(scene.CrossStretch)
	inner.SetFillWidth(true)
	inner.Add(header)
	if target || p > 0 {
		inner.Add(ci.buildContent(ctx, th, m, ci.index == len(c.Panels)-1, p))
	}
	if !c.Ghost && !c.Carded && ci.index < len(c.Panels)-1 {
		divider := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).SetHeight(1)
		divider.SetHit(scene.HitSpec{Label: "collapse-divider"})
		inner.Add(divider)
	}
	if c.Carded {
		// 官方 custom demo per-item style 等价：fillAlter 圆角卡片 + 24 间距。
		card := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceSunken), Radius: th.Radius.LG})
		card.Add(inner)
		card.SetMargin(geom.InLTRB(0, 0, 0, 24))
		card.SetHit(scene.HitSpec{Label: "collapse-panel"})
		return card
	}
	inner.SetHit(scene.HitSpec{Label: "collapse-panel"})
	return inner
}

// collapseAnimHeight 返回动效期的裁剪盒高度。
//
// 动画中间帧量化到整数 DIP：相邻内容按整像素平移，满足"刚性平移 blit"
// 的整数位移前提（与文本基线整像素吸附的成熟渲染语义一致）；落定帧用
// 精确自然高，保证静止布局与内容一致。
func collapseAnimHeight(natural, p float32) float32 {
	if p >= 1 {
		return natural
	}
	return float32(math.Round(float64(natural * p)))
}

// buildContent 构建内容区：默认白底 + 1px 顶线 + 尺寸档内距；变体透明
// 无顶线（borderless/ghost/carded 内距按官方生成序覆盖）。
//
// 动效结构：内容盒**保持自然高、始终不透明**，外层裁剪盒承担高度动画与
// 裁剪（CSS height-only collapse 语义）。内容不做透明度渐变是刻意的：
// 组透明度会迫使文字进透明离屏层，按成熟框架语义改用灰度 AA——动效期
// 字形与静止态 ClearType 不一致（变细/变粗，真窗反馈）。裁剪动画则让文字
// 像素在整个动效期间与静止态逐像素一致。
func (ci *collapseItem) buildContent(ctx *ui.BuildContext, th *theme.Data, m collapseMetrics, last bool, p float32) *scene.Node {
	c := ci.parent
	panel := c.Panels[ci.index]
	flat := c.Ghost || c.Borderless || c.Carded
	spec := scene.BoxSpec{}
	if !flat {
		spec.Fill = scene.Solid(th.Color.Surface)
		if last {
			spec.Corners = &scene.Corners{BL: th.Radius.LG, BR: th.Radius.LG}
		}
	}
	box := scene.Box(spec)
	var kids []*scene.Node
	if !flat {
		line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).SetHeight(1)
		line.SetHit(scene.HitSpec{Label: "collapse-content-line"})
		kids = append(kids, line)
	}
	inner := scene.Box(scene.BoxSpec{})
	inner.SetPadding(m.content)
	inner.SetFillWidth(true)
	if panel.Content != nil {
		if cn := buildChild(ctx, panel.Content); cn != nil {
			cn.SetFillWidth(true)
			inner.Add(cn)
		}
	}
	kids = append(kids, inner)
	vcol := scene.Flex(scene.Vertical, 0, kids...)
	vcol.SetCrossAlign(scene.CrossStretch)
	vcol.SetFillWidth(true)
	box.Add(vcol)
	box.SetFillWidth(true)
	w := ci.groupWidth()
	if w > 0 {
		// 宽钉死、高随内容：静止态后代尺寸变化（嵌套面板展开）时父内容
		// 盒必须沿布局链自动增长；动画期外层的裁剪盒才固定高度。
		box.SetWidth(w)
		box.Layout(scene.NewConstraints(w, w, 0, scene.Inf))
		ci.natural = box.Size().H
	}
	if ci.natural > 0 {
		// 绝对定位 + keepSize：内容盒按自身（无界）约束测量，不被裁剪盒
		// 的动画高度压缩。
		box.SetPositionKeepSize(true)
		box.SetStackPosition(geom.Pt(0, 0))
	}
	box.SetHit(scene.HitSpec{Label: "collapse-content"})

	wrap := scene.Box(scene.BoxSpec{})
	wrap.SetFillWidth(true)
	wrap.SetClip(&scene.ClipSpec{})
	wrap.Add(box)
	if ci.natural > 0 {
		if p >= 1 {
			// 静止：高度随内容（antd 内容区自由撑开；嵌套子面板展开时
			// 父级无需重建即可跟着长高）。
			wrap.SetHeightAuto()
		} else {
			wrap.SetHeight(collapseAnimHeight(ci.natural, p))
		}
	}
	ci.wrap = wrap
	ci.content = box
	return wrap
}
