package widgets

import (
	"sync"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── 反馈浮层：Modal / Drawer / Notification / Popconfirm ──────────
//
// 它们都是**控制器**而非静态 Widget：调用 Show 时向 overlay.Host 登记
// 一条 Entry，浮层的定位/关闭/z 序/遮罩/焦点域全部交给浮层体系。
// 内容节点用 BuildContext 的 theme 构建，保持零 lcl。

// feedbackHost 保存显示所需的 overlay 上下文。
type feedbackHost struct {
	host *overlay.Host
	th   *theme.Data
}

func captureHost(ctx *ui.BuildContext) feedbackHost {
	return feedbackHost{host: ctx.Overlay, th: ctx.ThemeOr()}
}

// ── Modal ─────────────────────────────────────────────────────────

// ModalKind 是模态框预设类型（antd Modal.info/success/warning/error）。
type ModalKind uint8

const (
	// ModalNormal 普通确认对话框（确定/取消，无图标）。
	ModalNormal ModalKind = iota
	// ModalInfo 信息提示（蓝圆+i）。
	ModalInfo
	// ModalSuccess 成功（绿圆+勾）。
	ModalSuccess
	// ModalWarning 警告（黄圆+叹号）。
	ModalWarning
	// ModalError 错误（红圆+×）。
	ModalError
)

// Modal 是模态对话框。Content 为自定义内容，按钮为确定/取消。
// Kind 非 ModalNormal 时渲染预设确认形态：状态图标圆底 + 标题/内容 +
// 单"知道了"按钮（footer 按钮为 Button 组件）。
type Modal struct {
	Title     string
	Content   ui.Widget
	Confirm   string
	Cancel    string
	Width     float32
	OnConfirm func()
	OnCancel  func()
	// Kind 预设类型（默认 ModalNormal 保持普通形态）。
	Kind ModalKind
	// OKText 预设按钮文字（默认"知道了"）。
	OKText string
	// Footer 自定义底部内容（antd footer ReactNode 对应）：非空时替换
	// 默认按钮组（普通形态的 确定/取消 与预设形态的单 OK 均适用）；
	// 关闭由调用方在按钮回调里调 Close。
	Footer ui.Widget
	// FooterNull 显式隐藏 footer（antd footer={null} 对应；优先级
	// 高于 Footer 与默认按钮组）。
	FooterNull bool
	// Loading 加载中（antd loading，5.18.0）：内容区替换为骨架屏
	// （4 行 active 呼吸），且 footer 整体隐藏（含自定义 Footer）。
	Loading bool

	handle overlay.Handle
	fb     feedbackHost
}

// NewModal 创建模态框。
func NewModal(title string, content ui.Widget) *Modal {
	return &Modal{Title: title, Content: content, Confirm: "确定", Cancel: "取消", Width: 400}
}

// NewModalPreset 创建预设确认框（antd Modal.info/success/warning/error）：
// 状态图标+标题+内容+单 OK 按钮（组合 Modal/Button/Icon，零新绘制通道）。
func NewModalPreset(kind ModalKind, title string, content ui.Widget, onOk func()) *Modal {
	return &Modal{Title: title, Content: content, Kind: kind, Width: 416, OnConfirm: onOk}
}

// Show 显示模态框。无 overlay 宿主时安全 no-op。
func (m *Modal) Show(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Overlay == nil || m.handle != 0 {
		return
	}
	m.fb = captureHost(ctx)
	title, confirm, cancel := m.Title, m.Confirm, m.Cancel
	content := m.Content
	w := m.Width
	if w <= 0 {
		w = 400
	}
	preset := m.Kind != ModalNormal
	if preset {
		// antd 预设确认框：单 OK 按钮（OKText > "知道了"），无 Cancel，
		// 无标题分隔线。
		cancel = ""
		confirm = m.OKText
		if confirm == "" {
			confirm = "知道了"
		}
	}
	onConfirm, onCancel := m.OnConfirm, m.OnCancel
	m.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandModal,
		Anchor:    overlay.Anchor{Kind: overlay.AnchorNone},
		Placement: overlay.PlacementCenter,
		// 高度 0 = 由内容决定（Overlay 对 Center 放置取内容自然尺寸），
		// 固定 220 会在内容多时截断（antd 对话框高度自适应）。
		Size:      geom.Size{W: w},
		Modal:     true,
		TrapFocus: true,
		Dismiss:   overlay.DismissEsc,
		Tag:       "modal",
		OnClose:   func() { m.handle = 0 },
		Build: func() *scene.Node {
			th := ctx.ThemeOr() // 活读：主题变更重建走新色
			col := scene.Flex(scene.Vertical, th.Space.MD).SetWidth(w)
			col.SetBox(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Border: scene.Stroke(th.Color.BorderStrong, 1),
				Radius: th.Radius.LG,
			})
			col.SetPadding(geom.InLTRB(th.Space.LG, th.Space.LG, th.Space.LG, th.Space.LG))
			col.SetHit(scene.HitSpec{Label: "modal-panel"}) // 暗色采样锚
			if preset {
				if m.Loading {
					if title != "" {
						tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeLG), text.Options{})
						tt := scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text})
						tt.SetHit(scene.HitSpec{Label: "modal-title"})
						col.Add(tt)
						col.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).
							SetHeight(1).SetFlex(1, scene.FlexTight))
					}
					col.Add(loadingSkeleton(ctx, th, w))
				} else {
					// 预设确认形态：状态图标圆底 + 右列（标题+内容）。
					col.Add(presetBody(ctx, th, m.Kind, title, content))
				}
			} else {
				// 标题 + 分隔线（antd 对话框标题区有 hairline 分隔；loading
				// 时标题不受影响，仍渲染——antd title 与 body 独立）。
				if title != "" {
					tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeLG), text.Options{})
					tt := scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text})
					tt.SetHit(scene.HitSpec{Label: "modal-title"}) // 被动锚：标题断言用
					col.Add(tt)
					col.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).
						SetHeight(1).SetFlex(1, scene.FlexTight))
				}
				if m.Loading {
					col.Add(loadingSkeleton(ctx, th, w))
				} else if content != nil {
					col.Add(buildChild(ctx, content))
				}
			}
			// footer 四态：Loading 隐藏 > FooterNull 显式隐藏 > Footer 自定义
			// > 默认按钮组（antd loading / footer={null} / footer={node} / 默认）。
			switch {
			case m.Loading:
				// loading 时 footer 整体隐藏（含自定义 footer）。
			case m.FooterNull:
				// 无底部区。
			case m.Footer != nil:
				col.Add(buildChild(ctx, m.Footer))
			default:
				// 按钮行右对齐（antd footer 按钮靠右）。
				row := scene.Flex(scene.Horizontal, th.Space.SM)
				row.SetMainAlign(scene.MainEnd)
				row.SetCrossAlign(scene.CrossCenter)
				if cancel != "" {
					row.Add(modalButton(ctx, cancel, false, th, func() {
						m.close()
						if onCancel != nil {
							onCancel()
						}
					}))
				}
				if confirm != "" {
					row.Add(modalButton(ctx, confirm, true, th, func() {
						m.close()
						if onConfirm != nil {
							onConfirm()
						}
					}))
				}
				col.Add(row)
			}
			return col
		},
	})
}

func (m *Modal) close() {
	if m.handle != 0 && m.fb.host != nil {
		m.fb.host.Close(m.handle)
	}
	m.handle = 0
}

// Close 关闭模态框。
func (m *Modal) Close() { m.close() }

// IsOpen 返回是否正在显示。
func (m *Modal) IsOpen() bool { return m.handle != 0 }

// modalButton 构造模态框 footer 按钮：**复用 Button 组件**（Flutter 标准
// 哲学——AlertDialog.actions 就是调用方传 TextButton，框架不自绘按钮；
// 自绘盒钮只有 OnTap，hover/按压反馈全部缺失）。primary 走 TypePrimary，
// 其余 TypeDefault。
func modalButton(ctx *ui.BuildContext, label string, primary bool, th *theme.Data, onClick func()) *scene.Node {
	b := &Button{Text: label, OnClick: onClick}
	if primary {
		b.Type = TypePrimary
	}
	return b.Build(ctx)
}

// loadingSkeleton 构造 antd Modal loading 的骨架屏正文：title={false}、
// paragraph rows 4、active 呼吸（墙钟驱动，1.4s/圈），宽度取正文内容宽
// （w 减左右内边距）。
func loadingSkeleton(ctx *ui.BuildContext, th *theme.Data, w float32) *scene.Node {
	bodyW := w - 2*th.Space.LG
	if bodyW <= 0 {
		bodyW = w
	}
	return (&Skeleton{Rows: 4, Width: bodyW, Animated: true}).Build(ctx)
}

// presetBody 构建预设确认框内容区：状态图标圆底（Stack：语义色 32×32 圆
// Box + 白图形 Icon 居中——antd 实底圆白图形）+ 右列（标题+内容）。
// 图标圆底加 modal-preset-icon 被动定位锚供断言采样。
func presetBody(ctx *ui.BuildContext, th *theme.Data, kind ModalKind, title string, content ui.Widget) *scene.Node {
	fill := th.Color.Primary
	name := "info-body"
	switch kind {
	case ModalSuccess:
		fill, name = th.Color.Success, "check"
	case ModalWarning:
		fill, name = th.Color.Warning, "exclamation"
	case ModalError:
		fill, name = th.Color.Danger, "close"
	}
	row := scene.Flex(scene.Horizontal, th.Space.MD).SetCrossAlign(scene.CrossStart)
	disc := scene.Stack().SetSize2(32, 32)
	disc.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Radius: th.Radius.Pill}).SetSize2(32, 32))
	ic := (&Icon{Name: name, Size: 18, Color: th.Color.OnPrimary}).Build(ctx)
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(7, 7)) // (32-18)/2 居中
	disc.Add(ic)
	disc.SetHit(scene.HitSpec{Label: "modal-preset-icon"})
	row.Add(disc)
	colR := scene.Flex(scene.Vertical, th.Space.SM)
	if title != "" {
		tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeLG), text.Options{})
		colR.Add(scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text}))
	}
	if content != nil {
		colR.Add(buildChild(ctx, content))
	}
	row.Add(colR)
	return row
}

// ── Alert ─────────────────────────────────────────────────────────

// AlertType 是提示语义（antd Alert.type）。
type AlertType uint8

const (
	// AlertAuto 未指定类型（antd type undefined）：默认 info；banner 时 warning。
	AlertAuto AlertType = iota
	// AlertInfo 信息（主色）。
	AlertInfo
	// AlertSuccess 成功（绿）。
	AlertSuccess
	// AlertWarning 警告（黄）。
	AlertWarning
	// AlertError 错误（红）。
	AlertError
)

// alertPadVDesc 是带描述时的垂直内距 20（antd paddingMD；wg Space 标尺无 20）。
const alertPadVDesc float32 = 20

// alertPalette 折算 Alert 类型的底色/边框色/图标色/默认图标名。
func alertPalette(th *theme.Data, typ AlertType) (bg, border, fg geom.Color, icon string) {
	switch typ {
	case AlertSuccess:
		return th.Color.SuccessBg, th.Color.SuccessBorder, th.Color.Success, "check-circle"
	case AlertWarning:
		return th.Color.WarningBg, th.Color.WarningBorder, th.Color.Warning, "warning-circle"
	case AlertError:
		return th.Color.DangerBg, th.Color.DangerBorder, th.Color.Danger, "close-circle"
	default:
		return th.Color.InfoBg, th.Color.InfoBorder, th.Color.Info, "info-circle"
	}
}

// Alert 是静态提示（antd Alert）：语义底/边框 + 图标（showIcon）+
// message/description + action + 可关闭（closable，关闭动画）。
// 内容全部组合复用 Icon/Label/Button。
type Alert struct {
	controlBase
	// Type 提示语义；零值 AlertAuto = 未指定（antd type undefined）：
	// 默认 info，banner 时 warning。
	Type AlertType
	// Message 主文案（antd message）。
	Message string
	// Description 辅助性文字（antd description）；非空时切到带描述布局
	// （20×24 内距、message 16、图标 24、顶对齐）。
	Description string
	// ShowIcon 是否显示图标；nil = 未指定（antd showIcon undefined）：
	// banner 默认 true，否则 false。
	ShowIcon *bool
	// Banner 顶部公告形态（antd banner）：无边框/无圆角、默认 warning。
	Banner bool
	// Icon 自定义图标名（antd icon），空 = 类型默认图标；仅 showIcon 生效。
	Icon string
	// Closable 可关闭（antd closable）；CloseText/CloseIcon 非空同样可关闭。
	Closable bool
	// CloseIcon 自定义关闭图标名（antd closable.closeIcon），空 = "close"。
	CloseIcon string
	// CloseText 关闭文字（antd 已废弃 closeText，保留等价能力）；优先于图标。
	CloseText string
	// Action 自定义操作项（antd action）：内容之后、关闭之前，左距 8。
	Action ui.Widget
	// OnClose 点击关闭时立即回调一次（antd onClose）。
	OnClose func()
	// AfterClose 关闭动画结束回调一次（antd afterClose）。
	AfterClose func()
	// Width 提示条宽度。antd 块级宽度来自父级；wg 无 CSS 块流，
	// 由调用方给宽度（<=0 取 420）。
	Width float32

	showCtx    *ui.BuildContext
	closed     bool
	closing    bool
	lastH      float32
	animPadH   float32
	animPadV   float32
	closeAnim  *ui.Controller
	closeTimer *time.Timer
}

// closable 汇总可关闭条件（antd：closable || closeText || closeIcon）。
func (a *Alert) closable() bool {
	return a.Closable || a.CloseText != "" || a.CloseIcon != ""
}

// startClose 开始关闭：立即 OnClose，300ms（motionDurationSlow）高度
// 折叠+渐隐，曲线 motionEaseInOutCirc（官方 alert 离场 transition），
// 结束 AfterClose。
func (a *Alert) startClose() {
	if a.closing || a.closed || a.showCtx == nil {
		return
	}
	ctx := a.showCtx
	th := ctx.ThemeOr()
	a.closing = true
	a.lastH = 0
	if a.node != nil {
		a.lastH = a.node.Size().H
		a.node.SetClip(&scene.ClipSpec{}) // 折叠期裁剪溢出（antd overflow:hidden）
	}
	a.animPadH, a.animPadV = th.Space.LG, th.Space.MD
	if a.Description != "" {
		a.animPadH, a.animPadV = th.Space.XXL, alertPadVDesc
	}
	if a.closeAnim == nil {
		a.closeAnim = ui.NewController(0, th.Motion.EaseInOutCirc)
	}
	a.closeAnim.SetDuration(ctx.Motion(th.Motion.Slow))
	a.closeAnim.SetCurve(th.Motion.EaseInOutCirc)
	a.closeAnim.SetValue(0)
	a.closeAnim.Forward(ui.Now(ctx))
	if a.OnClose != nil {
		a.OnClose()
	}
	if !a.closeAnim.Animating() {
		// 减少动效/时长 0：无中间帧，同帧落终态（antd 时长归零语义）。
		a.finishClose()
		return
	}
	uiTimer(ctx, &a.closeTimer, 16*time.Millisecond, a.tickClose)
}

// tickClose 推进关闭动画一帧（UI 线程；16ms 续帧）。
//
// 动画期**原地改节点**（高度/上下内距/透明度 + 请求一帧），不做根重建：
// 100 实例场景下每帧整页 Build 会吃掉十几毫秒（探针实测 P95 16.9ms 超
// §6A 预算）；原地改属性只重排/重画，不重建整棵树。
func (a *Alert) tickClose() {
	if !a.closing {
		return
	}
	if a.closeAnim == nil || !a.closeAnim.Step(ui.Now(a.showCtx)) {
		a.finishClose()
		return
	}
	p := a.closeAnim.Value()
	if a.node != nil {
		a.node.SetPadding(geom.InLTRB(a.animPadH, a.animPadV*(1-p), a.animPadH, a.animPadV*(1-p)))
		a.node.SetHeight(a.lastH * (1 - p))
		a.node.SetOpacity(1 - p)
	}
	if a.showCtx != nil && a.showCtx.RequestFrame != nil {
		a.showCtx.RequestFrame()
	}
	uiTimer(a.showCtx, &a.closeTimer, 16*time.Millisecond, a.tickClose)
}

// finishClose 落到关闭终态并回调 AfterClose 一次。
func (a *Alert) finishClose() {
	if a.closed {
		return
	}
	a.closing = false
	a.closed = true
	a.MarkDirty()
	if a.AfterClose != nil {
		a.AfterClose()
	}
}

// Build 实现 ui.Widget。
func (a *Alert) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	a.showCtx = ctx
	typ := a.Type
	if typ == AlertAuto {
		typ = AlertInfo
		if a.Banner {
			typ = AlertWarning
		}
	}
	bg, border, fg, defIcon := alertPalette(th, typ)

	// 已关闭：antd 卸载后不再占布局（0 高空盒，保留可定位身份）。
	if a.closed {
		n := scene.Box(scene.BoxSpec{}).SetHeight(0)
		n.SetHit(scene.HitSpec{Label: "alert-closed"})
		a.node = n
		return n
	}

	w := a.Width
	if w <= 0 {
		w = 420
	}
	withDesc := a.Description != ""
	padV, padH := th.Space.MD, th.Space.LG
	iconSize, iconGap := float32(14), th.Space.MD
	msgSize := th.Font.SizeBase
	if withDesc {
		padV, padH = alertPadVDesc, th.Space.XXL
		iconSize, iconGap = 24, th.Space.LG
		msgSize = th.Font.SizeLG
	}
	var progress float32
	if a.closing && a.closeAnim != nil {
		progress = a.closeAnim.Value()
		padV *= 1 - progress
	}

	// 预构建图标/操作/关闭，量出自然宽度后再定内容列宽（内容列必须按
	// 固定宽排版：横向 Flex 的自然高度不计 flex 子项，内容列不能靠 flex
	// 撑宽——这是引擎既有约束，Scroll.buildBoth 同款预测量手法）。
	var iconNode, actionNode, closeNode *scene.Node
	closeColor := th.Color.Icon
	if a.hover {
		closeColor = th.Color.IconHover
	}
	showIcon := a.Banner
	if a.ShowIcon != nil {
		showIcon = *a.ShowIcon
	}
	if showIcon {
		name := a.Icon
		if name == "" {
			name = defIcon
		}
		iconNode = (&Icon{Name: name, Size: iconSize, Color: fg}).Build(ctx)
		iconNode.SetMargin(geom.InLTRB(0, 0, iconGap, 0))
		iconNode.SetHit(scene.HitSpec{Label: "alert-icon"})
	}
	var actionW float32
	if a.Action != nil {
		if an := buildChild(ctx, a.Action); an != nil {
			actionW = an.Layout(scene.Unbounded()).W + th.Space.MD // + 左距 8
			wrap := scene.Box(scene.BoxSpec{}, an)
			wrap.SetMargin(geom.InLTRB(th.Space.MD, 0, 0, 0))
			wrap.SetHit(scene.HitSpec{Label: "alert-action"})
			actionNode = wrap
		}
	}
	isClosable := a.closable()
	var closeW float32
	if isClosable {
		if a.CloseText != "" {
			// 先量自然宽并钉成 MaxWidth：关闭文字在行内不得被可用宽拉满。
			cl := text.LayoutText(a.CloseText, ui.FontOf(th, th.Font.SizeSM), text.Options{
				LineHeight: th.Font.LineHeight,
			})
			closeNode = (&Label{Text: a.CloseText, MaxWidth: cl.Size.W, Size: th.Font.SizeSM, Color: closeColor}).Build(ctx)
		} else {
			name := a.CloseIcon
			if name == "" {
				name = "close"
			}
			closeNode = (&Icon{Name: name, Size: 12, Color: closeColor}).Build(ctx)
		}
		closeW = closeNode.Layout(scene.Unbounded()).W + th.Space.MD // + 左距 8
		closeNode.SetMargin(geom.InLTRB(th.Space.MD, 0, 0, 0))
		closeNode.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "alert-close", Cursor: scene.CursorPointer})
	}
	contentW := w - 2*padH - actionW - closeW
	if iconNode != nil {
		contentW -= iconSize + iconGap
	}
	if contentW < 1 {
		contentW = 1
	}

	row := scene.Flex(scene.Horizontal, 0).SetWidth(w)
	row.SetPadding(geom.InLTRB(padH, padV, padH, padV))
	if a.Banner {
		// 顶部公告：无边框/无圆角（antd banner）。
		row.SetBox(scene.BoxSpec{Fill: scene.Solid(bg)})
	} else {
		row.SetBox(scene.BoxSpec{
			Fill:   scene.Solid(bg),
			Border: scene.Stroke(border, 1),
			Radius: th.Radius.LG,
		})
	}
	if withDesc {
		row.SetCrossAlign(scene.CrossStart)
	} else {
		row.SetCrossAlign(scene.CrossCenter)
	}
	row.SetHit(scene.HitSpec{Label: "alert"})
	if iconNode != nil {
		row.Add(iconNode)
	}

	// 内容列：按 contentW 固定宽排版（message 16+8 间距 / description 14）。
	content := scene.Flex(scene.Vertical, 0).SetWidth(contentW)
	if a.Message != "" {
		m := (&Label{Text: a.Message, MaxWidth: contentW, Size: msgSize, Color: th.Color.Text}).Build(ctx)
		m.SetHit(scene.HitSpec{Label: "alert-message"})
		if withDesc {
			m.SetMargin(geom.InLTRB(0, 0, 0, th.Space.MD))
		}
		content.Add(m)
	}
	if withDesc {
		d := (&Label{Text: a.Description, MaxWidth: contentW, Size: th.Font.SizeBase, Color: th.Color.Text}).Build(ctx)
		d.SetHit(scene.HitSpec{Label: "alert-description"})
		content.Add(d)
	}
	row.Add(content)

	if actionNode != nil {
		row.Add(actionNode)
	}
	if closeNode != nil {
		row.Add(closeNode)
		// 关闭手势：tap 关闭 + Enter/Leave hover 差分换色（controlBase 接线，
		// 重建请求走 InvalidateRoot；不另开定时器）。
		if ctx.Input != nil {
			h := a.tapHandler(ctx, false, a.startClose)
			a.attach(ctx, closeNode, h, false)
		}
	}

	if a.closing {
		// 折叠动画：固定高度 + 裁剪溢出 + 透明度渐隐（antd max-height/opacity）。
		row.SetHeight(a.lastH * (1 - progress))
		row.SetClip(&scene.ClipSpec{})
		if progress > 0 {
			row.SetOpacity(1 - progress)
		}
	}
	a.node = row
	return row
}

// ── Drawer ────────────────────────────────────────────────────────

// DrawerEdge 是抽屉弹出的边。
type DrawerEdge uint8

const (
	DrawerLeft DrawerEdge = iota
	DrawerRight
	DrawerTop
	DrawerBottom
)

// Drawer 是抽屉浮层。
type Drawer struct {
	Title   string
	Content ui.Widget
	Edge    DrawerEdge
	Width   float32
	// PresetSize 预设宽度（antd Drawer width 预设：378 默认 / 736 宽），
	// 覆盖 Width（>0 时生效；antd size="default"|"large" 对应）。
	PresetSize float32
	// Footer 自定义底部内容（antd footer ReactNode 对应）；nil 时默认无 footer。
	Footer ui.Widget
	// FooterNull 显式隐藏 footer（antd footer={null} 对应，优先于 Footer）。
	FooterNull bool
	OnClose    func()

	handle overlay.Handle
	fb     feedbackHost
}

// Drawer 预设宽度（antd size 语义）。
const (
	// DrawerSizeDefault 默认宽 378。
	DrawerSizeDefault float32 = 378
	// DrawerSizeLarge 宽 736。
	DrawerSizeLarge float32 = 736
)

// NewDrawer 创建抽屉。
func NewDrawer(title string, content ui.Widget) *Drawer {
	return &Drawer{Title: title, Content: content, Edge: DrawerLeft, Width: DrawerSizeDefault}
}

// Show 显示抽屉。
func (d *Drawer) Show(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Overlay == nil || d.handle != 0 {
		return
	}
	d.fb = captureHost(ctx)
	placement := map[DrawerEdge]overlay.Placement{
		DrawerLeft: overlay.PlacementLeftStart, DrawerRight: overlay.PlacementRightStart,
		DrawerTop: overlay.PlacementTopStart, DrawerBottom: overlay.PlacementBottomStart,
	}[d.Edge]
	w := d.Width
	if d.PresetSize > 0 {
		w = d.PresetSize // antd size 预设优先（378/736）
	}
	if w <= 0 {
		w = DrawerSizeDefault
	}
	title, content := d.Title, d.Content
	footer, footerNull := d.Footer, d.FooterNull
	onClose := d.OnClose
	// 通栏尺寸（antd Drawer 全高/全宽）：左右抽屉高=视口高，上下抽屉宽=
	// 视口宽。ViewportRect 未就绪（零矩形）时退回默认 400。
	vp := d.fb.host.ViewportRect()
	vpH, vpW := float32(400), float32(400)
	if !vp.IsEmpty() {
		vpH, vpW = vp.H(), vp.W()
	}
	size := geom.Size{W: w, H: vpH}
	if d.Edge == DrawerTop || d.Edge == DrawerBottom {
		size = geom.Size{W: vpW, H: 400}
	}
	d.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandModal,
		Anchor:    overlay.Anchor{Kind: overlay.AnchorNone},
		Placement: placement,
		Size:      size,
		Modal:     true,
		TrapFocus: true,
		Dismiss:   overlay.DismissEsc | overlay.DismissOutsideClick,
		Tag:       "drawer",
		OnClose:   func() { d.handle = 0 },
		Build: func() *scene.Node {
			th := ctx.ThemeOr() // 活读：主题变更重建走新色
			colH := size.H
			col := scene.Flex(scene.Vertical, th.Space.MD).SetWidth(size.W).SetHeight(colH)
			col.SetBox(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Border: scene.Stroke(th.Color.Border, 1),
			})
			col.SetHit(scene.HitSpec{Label: "drawer-panel"})
			col.SetPadding(geom.InLTRB(th.Space.LG, th.Space.LG, th.Space.LG, th.Space.LG))
			if title != "" {
				tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeLG), text.Options{})
				dt := scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text})
				dt.SetHit(scene.HitSpec{Label: "drawer-title"}) // 被动锚：标题文本断言用
				col.Add(dt)
			}
			if content != nil {
				col.Add(buildChild(ctx, content))
			}
			closeBtn := modalButton(ctx, "关闭", false, th, func() {
				d.close()
				if onClose != nil {
					onClose()
				}
			})
			closeBtn.SetStackPosition(geom.Pt(size.W-90, 8)).SetPositionKeepSize(true)
			col.Add(closeBtn)
			if !footerNull && footer != nil {
				contentW := size.W - 2*th.Space.LG
				if contentW <= 0 {
					contentW = size.W
				}
				col.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
				footerBox := scene.Flex(scene.Vertical, 0).SetWidth(contentW)
				footerBox.SetHit(scene.HitSpec{Label: "drawer-footer"})
				footerBox.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).SetSize2(contentW, 1))
				footerRow := scene.Flex(scene.Horizontal, th.Space.SM).SetWidth(contentW)
				footerRow.SetPadding(geom.InLTRB(th.Space.SM, th.Space.MD, th.Space.SM, th.Space.MD))
				footerRow.Add(buildChild(ctx, footer))
				footerBox.Add(footerRow)
				col.Add(footerBox)
			}
			return col
		},
	})
}

func (d *Drawer) close() {
	if d.handle != 0 && d.fb.host != nil {
		d.fb.host.Close(d.handle)
	}
	d.handle = 0
}

// Close 关闭抽屉。
func (d *Drawer) Close() { d.close() }

// IsOpen 返回是否正在显示。
func (d *Drawer) IsOpen() bool { return d.handle != 0 }

// ── Notification ─────────────────────────────────────────────────

// Notification 是右上角通知（超时自动消失）。
type Notification struct {
	Title    string
	Body     string
	Duration time.Duration
	// Type 语义图标（antd notification type：info/success/warning/
	// error——复用 Message 的 messagePalette 语义色+图标；零值无图标）。
	Type   MessageType
	handle overlay.Handle
	fb     feedbackHost
}

// NewNotification 创建通知。
func NewNotification(title, body string) *Notification {
	return &Notification{Title: title, Body: body, Duration: 3 * time.Second}
}

// Show 显示通知。
func (n *Notification) Show(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Overlay == nil || n.handle != 0 {
		return
	}
	n.fb = captureHost(ctx)
	title, body, dur := n.Title, n.Body, n.Duration
	if dur <= 0 {
		dur = 3 * time.Second
	}
	n.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandToast,
		Anchor:    overlay.Anchor{Kind: overlay.AnchorNone},
		Placement: overlay.PlacementTopEnd,
		// 高度 0 = 按内容自适应（正文长不被截断，[引擎] 浮层高度自适应）。
		Size:     geom.Size{W: 280},
		Dismiss:  overlay.DismissTimeout | overlay.DismissOutsideClick,
		Duration: dur,
		Tag:      "notification",
		OnClose:  func() { n.handle = 0 },
		Build: func() *scene.Node {
			th := ctx.ThemeOr() // 活读：主题变更重建走新色
			title := title
			col := scene.Flex(scene.Vertical, 4).SetWidth(280)
			col.SetBox(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Border: scene.Stroke(th.Color.Border, 1), Radius: th.Radius.Base,
			})
			col.SetPadding(geom.InLTRB(12, 10, 12, 10))
			col.SetHit(scene.HitSpec{Label: "notification-panel"}) // 暗色采样锚
			// Type 语义图标（antd notification 图标在标题左侧；零值=
			// 无图标纯文本形态；loading 旋转同 Message）。
			if n.Type != 0 {
				if fg, icon, spin := messagePalette(th, n.Type); icon != "" {
					row := scene.Flex(scene.Horizontal, th.Space.SM).SetCrossAlign(scene.CrossCenter)
					ic := &Icon{Name: icon, Size: 18, Color: fg, Spin: spin}
					row.Add(ic.Build(ctx))
					if title != "" {
						tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeBase), text.Options{})
						row.Add(scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text}))
					}
					col.Add(row)
					title = "" // 标题已并入图标行
				}
			} else if title != "" {
				tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeBase), text.Options{})
				col.Add(scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text}))
			}
			if body != "" {
				bl := text.LayoutText(body, ui.FontOf(th, th.Font.SizeBase), text.Options{})
				col.Add(scene.Text(scene.TextSpec{Src: body, Layout: bl, Color: th.Color.TextMuted}))
			}
			return col
		},
	})
}

// Close 关闭通知。
func (n *Notification) Close() {
	if n.handle != 0 && n.fb.host != nil {
		n.fb.host.Close(n.handle)
	}
	n.handle = 0
}

// IsOpen 返回是否正在显示。
func (n *Notification) IsOpen() bool { return n.handle != 0 }

// ── Message ───────────────────────────────────────────────────────

// MessageType 是全局消息语义（antd message.type）。
type MessageType uint8

const (
	// MessageInfo 信息（主色图标）。
	MessageInfo MessageType = iota
	// MessageSuccess 成功（绿图标）。
	MessageSuccess
	// MessageWarning 警告（黄图标）。
	MessageWarning
	// MessageError 错误（红图标）。
	MessageError
	// MessageLoading 加载（旋转指示，主色）。
	MessageLoading
)

// messagePalette 折算 Message 类型的图标色/图标名（Loading 用 Spin）。
func messagePalette(th *theme.Data, typ MessageType) (fg geom.Color, icon string, spin bool) {
	switch typ {
	case MessageSuccess:
		return th.Color.Success, "check-circle", false
	case MessageWarning:
		return th.Color.Warning, "warning-circle", false
	case MessageError:
		return th.Color.Danger, "close-circle", false
	case MessageLoading:
		return th.Color.Primary, "loading", true
	default:
		return th.Color.Primary, "info-circle", false
	}
}

// Message 是全局消息提示（antd message）：顶部居中白底圆角浮层，
// 语义色图标 + 文本，DismissTimeout 自动消失（默认 3s）。
// 与 Alert 的区别：Message 是**浮层**（不占布局、自动消失、白底），
// Alert 是**文档流内的静态块**（彩底、常驻）。
type Message struct {
	Type     MessageType
	Text     string
	Duration time.Duration

	handle overlay.Handle
	fb     feedbackHost
}

// NewMessage 创建全局消息。
func NewMessage(typ MessageType, text string) *Message {
	return &Message{Type: typ, Text: text}
}

// msgItem 是一条在屏消息（堆叠定位用）。
type msgItem struct {
	handle overlay.Handle
	height float32
	gap    float32
}

// 消息堆叠：同一宿主（窗口）内的多条消息纵向排队、各自超时逐个消失
// （antd message 多条堆叠语义）。此前是单例——重复 Show 关前一条，且
// 不同实例各自顶部居中重叠成一团（实测两按钮多次点击叠在一起）。
var (
	msgMu     sync.Mutex
	msgByHost = map[*overlay.Host][]*msgItem{}
)

// msgReposition 按入栈顺序纵向重排某宿主的全部消息（首条贴顶，后续逐条
// 下移 height+gap）。返回仍有效的条目（宿主已关闭的条目自动剔除）。
func msgReposition(host *overlay.Host) {
	items := msgByHost[host]
	kept := items[:0]
	y := float32(0)
	for _, it := range items {
		if host.SetOffset(it.handle, geom.Pt(0, y)) {
			kept = append(kept, it)
			y += it.height + it.gap
		}
	}
	if len(kept) == 0 {
		delete(msgByHost, host)
	} else {
		msgByHost[host] = kept
	}
}

// msgRemove 从堆叠中移除某条并重排其余（OnClose 时调用）。
func msgRemove(host *overlay.Host, handle overlay.Handle) {
	items := msgByHost[host]
	kept := items[:0]
	for _, it := range items {
		if it.handle != handle {
			kept = append(kept, it)
		}
	}
	msgByHost[host] = kept
	msgReposition(host)
}

// Show 显示消息（顶部居中，多条纵向堆叠、各自超时消失）。
func (m *Message) Show(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Overlay == nil {
		return
	}
	m.fb = captureHost(ctx)
	host := m.fb.host
	th := m.fb.th
	content, dur := m.Text, m.Duration
	if dur <= 0 {
		dur = 3 * time.Second
	}
	// 行高估算（图标 16 与文本取大 + 上下 padding），用于堆叠间距。
	tl := text.LayoutText(content, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	contentH := tl.Size.H
	if contentH < 16 {
		contentH = 16
	}
	rowH := contentH + 2*th.Space.SM
	var handle overlay.Handle
	handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandToast,
		Anchor:    overlay.Anchor{Kind: overlay.AnchorNone},
		Placement: overlay.PlacementTop,
		// 白底圆角 + 阴影（antd message 是白底浮层，与 Alert 彩底区分）。
		Size:     geom.Size{W: 0}, // 宽度按内容自适应
		Dismiss:  overlay.DismissTimeout,
		Duration: dur,
		Tag:      "message",
		OnClose: func() {
			msgMu.Lock()
			msgRemove(host, handle)
			msgMu.Unlock()
			m.handle = 0
		},
		Build: func() *scene.Node {
			th := ctx.ThemeOr() // 活读：主题变更重建走新色
			fg, icon, spin := messagePalette(th, m.Type)
			row := scene.Flex(scene.Horizontal, th.Space.SM).SetCrossAlign(scene.CrossCenter)
			row.SetBox(scene.BoxSpec{
				Fill: scene.Solid(th.Color.Surface),
				Shadow: func() *scene.ShadowSpec {
					if len(th.Elevation) > 0 {
						e := th.Elevation[0]
						return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
					}
					return nil
				}(),
				Radius: th.Radius.Base,
			})
			row.SetPadding(geom.InLTRB(th.Space.MD, th.Space.SM, th.Space.MD, th.Space.SM))
			ic := (&Icon{Name: icon, Size: 16, Color: fg, Spin: spin}).Build(ctx)
			row.Add(ic)
			row.Add(scene.Text(scene.TextSpec{Src: content, Layout: tl, Color: th.Color.Text}))
			row.SetHit(scene.HitSpec{Label: "message"})
			return row
		},
	})
	m.handle = handle
	msgMu.Lock()
	msgByHost[host] = append(msgByHost[host], &msgItem{handle: handle, height: rowH, gap: th.Space.MD})
	msgReposition(host)
	msgMu.Unlock()
}

// Close 立即关闭消息。
func (m *Message) Close() {
	if m.handle != 0 && m.fb.host != nil {
		m.fb.host.Close(m.handle)
	}
	m.handle = 0
}

// IsOpen 返回是否正在显示。
func (m *Message) IsOpen() bool { return m.handle != 0 }

// ── Result ────────────────────────────────────────────────────────

// ResultStatus 是结果页语义（antd Result.status）。
type ResultStatus uint8

const (
	// ResultSuccess 成功（绿大图标）。
	ResultSuccess ResultStatus = iota
	// ResultError 错误（红）。
	ResultError
	// ResultWarning 警告（黄）。
	ResultWarning
	// ResultInfo 信息（主色）。
	ResultInfo
)

// resultPalette 折算 Result 状态的大图标/颜色。
func resultPalette(th *theme.Data, st ResultStatus) (fg geom.Color, icon string) {
	switch st {
	case ResultSuccess:
		return th.Color.Success, "check-circle"
	case ResultError:
		return th.Color.Danger, "close-circle"
	case ResultWarning:
		return th.Color.Warning, "warning-circle"
	default:
		return th.Color.Primary, "info-circle"
	}
}

// Result 是结果页（antd Result）：大图标 + 标题/副标题 + 操作区
// （Extra 按钮，组合复用 Button）。整列居中排布。
type Result struct {
	Status   ResultStatus
	Title    string
	SubTitle string
	// Extra 操作区（antd Result.extra）：通常放 Button（组合复用）。
	Extra []ui.Widget
	Width float32
}

// Build 实现 ui.Widget。
func (r *Result) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	fg, icon := resultPalette(th, r.Status)
	w := r.Width
	if w <= 0 {
		w = 420
	}
	col := scene.Flex(scene.Vertical, th.Space.SM).SetWidth(w).SetCrossAlign(scene.CrossCenter)
	col.SetHit(scene.HitSpec{Label: "result"})
	// 大图标：语义色圆底（Alert 语义色 fg 直接染色，直径 72）。
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(fg.WithAlpha(48)), Radius: 36}).SetSize2(72, 72)
	ic := (&Icon{Name: icon, Size: 40, Color: fg}).Build(ctx)
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(16, 16))
	n.Add(ic)
	n.SetHit(scene.HitSpec{Label: "result-icon"})
	col.Add(n)
	if r.Title != "" {
		col.Add((&Label{Text: r.Title, Size: th.Font.SizeLG, Color: th.Color.Text}).Build(ctx))
	}
	if r.SubTitle != "" {
		col.Add((&Label{Text: r.SubTitle, Size: th.Font.SizeBase, Color: th.Color.TextMuted}).Build(ctx))
	}
	if len(r.Extra) > 0 {
		row := scene.Flex(scene.Horizontal, th.Space.SM)
		row.SetMainAlign(scene.MainCenter)
		for _, x := range r.Extra {
			row.Add(buildChild(ctx, x))
		}
		col.Add(row)
	}
	return col
}

// ── Popconfirm ───────────────────────────────────────────────────

// Popconfirm 是锚定在控件旁的确认气泡。
type Popconfirm struct {
	controlBase
	Title     string
	Content   ui.Widget
	Child     ui.Widget
	Placement overlay.Placement
	Confirm   string
	Cancel    string
	OnConfirm func()
	OnCancel  func()

	handle overlay.Handle
	fb     feedbackHost
	taps   []*ui.GestureDetector
}

// NewPopconfirm 创建确认气泡。
func NewPopconfirm(title string, child ui.Widget) *Popconfirm {
	return &Popconfirm{
		Title: title, Child: child, Placement: overlay.PlacementTop,
		Confirm: "确定", Cancel: "取消",
	}
}

// Build 实现 ui.Widget：Child 点击时弹出气泡。
func (p *Popconfirm) Build(ctx *ui.BuildContext) *scene.Node {
	if p.Child == nil {
		return scene.Box(scene.BoxSpec{})
	}
	anchor := buildChild(ctx, p.Child)
	g := &ui.GestureDetector{OnTap: func(geom.Point) { p.show(ctx, anchor) }}
	p.taps = append(p.taps[:0], g)
	if ctx.Input != nil {
		ctx.Input.Set(anchor, g.Handler())
	}
	p.node = anchor
	return anchor
}

func (p *Popconfirm) show(ctx *ui.BuildContext, anchor *scene.Node) {
	if ctx == nil || ctx.Overlay == nil || p.handle != 0 {
		return
	}
	p.fb = captureHost(ctx)
	title, confirm, cancel := p.Title, p.Confirm, p.Cancel
	content := p.Content
	onConfirm, onCancel := p.OnConfirm, p.OnCancel
	p.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: p.Placement,
		Size:      geom.Size{W: 240, H: 110},
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissEsc,
		Tag:       "popconfirm",
		OnClose:   func() { p.handle = 0 },
		Build: func() *scene.Node {
			th := ctx.ThemeOr() // 活读：主题变更重建走新色
			col := scene.Flex(scene.Vertical, th.Space.SM).SetWidth(240)
			col.SetBox(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Border: scene.Stroke(th.Color.Border, 1), Radius: th.Radius.Base,
			})
			col.SetPadding(geom.InLTRB(12, 10, 12, 10))
			if title != "" {
				tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeBase), text.Options{})
				col.Add(scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text}))
			}
			if content != nil {
				col.Add(buildChild(ctx, content))
			}
			row := scene.Flex(scene.Horizontal, th.Space.SM)
			if cancel != "" {
				row.Add(modalButton(ctx, cancel, false, th, func() {
					p.close()
					if onCancel != nil {
						onCancel()
					}
				}))
			}
			if confirm != "" {
				row.Add(modalButton(ctx, confirm, true, th, func() {
					p.close()
					if onConfirm != nil {
						onConfirm()
					}
				}))
			}
			col.Add(row)
			return col
		},
	})
}

func (p *Popconfirm) close() {
	if p.handle != 0 && p.fb.host != nil {
		p.fb.host.Close(p.handle)
	}
	p.handle = 0
}

// Close 关闭气泡。
func (p *Popconfirm) Close() { p.close() }

// IsOpen 返回是否正在显示。
func (p *Popconfirm) IsOpen() bool { return p.handle != 0 }
