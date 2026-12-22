package widgets

import (
	"sync"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Drawer ────────────────────────────────────────────────────────
//
// antd 5.29.3 Drawer：四向贴边面板 + 遮罩；结构为 header（16×24 内距、
// 底部 1px Split、24×24 图标关闭钮、title 16/24/600、extra）/ body
// （24 内距、纵向滚动、loading 换 5 行骨架屏）/ footer（8×16 内距、顶部
// 1px Split，可 Tokens 覆盖）。尺寸默认 378（size large 736），显式
// Width/Height 优先于 Size。

// DrawerPlacement 是抽屉弹出的边（antd placement；零值=Right 同官方默认）。
type DrawerPlacement uint8

const (
	// DrawerRight 右侧滑出（antd 默认 placement=right）。
	DrawerRight DrawerPlacement = iota
	// DrawerLeft 左侧滑出。
	DrawerLeft
	// DrawerTop 顶部滑出。
	DrawerTop
	// DrawerBottom 底部滑出。
	DrawerBottom
)

// DrawerSize 是预设尺寸（antd size='default'|'large'：378/736）。
type DrawerSize uint8

const (
	// DrawerSizeDefault 默认 378。
	DrawerSizeDefault DrawerSize = iota
	// DrawerSizeLarge 736。
	DrawerSizeLarge
)

func (s DrawerSize) extent() float32 {
	if s == DrawerSizeLarge {
		return drawerLargeExtent
	}
	return drawerDefaultExtent
}

// DrawerClosePlacement 是关闭按钮位置（antd closable.placement）。
type DrawerClosePlacement uint8

const (
	// DrawerCloseStart 标题左侧（antd 默认 start）。
	DrawerCloseStart DrawerClosePlacement = iota
	// DrawerCloseEnd 标题行末右侧。
	DrawerCloseEnd
)

// DrawerTokens 是 Drawer 组件级 token（antd ComponentToken 子集）。
//
// zIndexPopup 在 wg 由浮层层带（theme.BandModal）决定，无逐浮层 zIndex。
type DrawerTokens struct {
	// FooterPaddingBlock 是 footer 纵向内距（默认 paddingXS=8）。
	FooterPaddingBlock *float32
	// FooterPaddingInline 是 footer 横向内距（默认 padding=16）。
	FooterPaddingInline *float32
}

// drawerFixedExtent 是默认尺寸常量（378/736）。
const (
	drawerDefaultExtent float32 = 378
	drawerLargeExtent   float32 = 736
	drawerHeaderPadV    float32 = 16
	drawerHeaderPadH    float32 = 24
	drawerBodyPad       float32 = 24
	drawerFooterPadV    float32 = 8
	drawerFooterPadH    float32 = 16
	drawerCloseSize     float32 = 24
	drawerCloseIconSize float32 = 16
	drawerPushDistance  float32 = 180
)

// Drawer 是抽屉浮层。
type Drawer struct {
	Title   string
	Content ui.Widget
	// Placement 是弹出方位，零值 = DrawerRight（antd 默认 right）。
	Placement DrawerPlacement
	// Width/Height 显式尺寸（左右用 Width、上下用 Height），优先于 Size。
	Width  float32
	Height float32
	// Size 预设尺寸（378/736）；Width/Height 显式值时被覆盖。
	Size DrawerSize
	// Footer 自定义底部内容（antd footer ReactNode）；nil 时无 footer。
	Footer ui.Widget
	// FooterNull 显式隐藏 footer（antd footer={null}），优先于 Footer。
	FooterNull bool
	// Extra 标题行右侧操作区（antd extra）。
	Extra ui.Widget
	// Closable 是否显示关闭按钮（antd closable，nil=true）。
	Closable *bool
	// CloseIcon 自定义关闭图标名（默认 "close"）。
	CloseIcon string
	// CloseDisabled 禁用关闭按钮（antd closable.disabled）。
	CloseDisabled bool
	// ClosePlacement 关闭按钮位置（antd closable.placement，默认 start）。
	ClosePlacement DrawerClosePlacement
	// Loading 加载中：body 替换为 5 行 active 骨架屏（title/footer 保留）。
	Loading bool
	// Mask 是否显示遮罩（antd mask，nil=true）。
	Mask *bool
	// MaskClosable 点击遮罩是否关闭（antd maskClosable，nil=true）。
	MaskClosable *bool
	// Keyboard 是否支持 Esc 关闭（antd keyboard，nil=true）。
	Keyboard *bool
	// AutoFocus 打开时是否自动进入焦点域迁移焦点（antd autoFocus，nil=true）。
	AutoFocus *bool
	// AfterOpenChange 打开/关闭完成回调（无动效下即时触发）。
	AfterOpenChange func(open bool)
	// Push 多层抽屉推动（antd push，nil=true；false 关闭）。
	Push *bool
	// PushDistance 推动距离（<=0 取 antd 默认 180）。
	PushDistance float32
	// Tokens 组件级 token（footer 内距）。
	Tokens  *DrawerTokens
	OnClose func()

	handle overlay.Handle
	fb     feedbackHost

	closingProgrammatic bool
	closeCtl            controlBase
	closeIconColor      geom.Color
	bodyOffset          float32
	refreshCtx          *ui.BuildContext
	refreshQueued       bool

	pushedParent *Drawer
	pushedBy     *Drawer
}

var (
	drawerStackMu sync.Mutex
	drawerStack   []*Drawer
)

// NewDrawer 创建抽屉（默认 placement=right、size=default 378）。
func NewDrawer(title string, content ui.Widget) *Drawer {
	return &Drawer{Title: title, Content: content, Placement: DrawerRight}
}

func drawerBool(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

// resolveSize 按视口与字段解析面板尺寸（antd：显式 width/height 优先于
// size；size 同时作用于宽高；左右通栏视口高，上下通栏视口宽且贴边）。
func (d *Drawer) resolveSize(vp geom.Rect) geom.Size {
	extent := d.Size.extent()
	vpH, vpW := float32(400), float32(400)
	if !vp.IsEmpty() {
		vpH, vpW = vp.H(), vp.W()
	}
	if d.Placement == DrawerTop || d.Placement == DrawerBottom {
		h := d.Height
		if h <= 0 {
			h = extent
		}
		return geom.Size{W: vpW, H: h}
	}
	w := d.Width
	if w <= 0 {
		w = extent
	}
	if vpW > 0 && w > vpW {
		w = vpW
	}
	return geom.Size{W: w, H: vpH}
}

func (d *Drawer) currentSize() geom.Size {
	var vp geom.Rect
	if d.fb.host != nil {
		vp = d.fb.host.ViewportRect()
	}
	return d.resolveSize(vp)
}

func (d *Drawer) closableEnabled() bool {
	return drawerBool(d.Closable, true)
}

// Show 显示抽屉。无 overlay 宿主或已打开时安全 no-op。
func (d *Drawer) Show(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Overlay == nil || d.handle != 0 {
		return
	}
	d.fb = captureHost(ctx)
	d.refreshCtx = ctx
	d.refreshQueued = false
	d.closingProgrammatic = false
	d.closeCtl.hover = false
	d.closeCtl.pressed = false
	d.closeCtl.node = nil
	d.closeCtl.onHoverVisual = nil

	size := d.resolveSize(d.fb.host.ViewportRect())
	placement := map[DrawerPlacement]overlay.Placement{
		DrawerRight:  overlay.PlacementRightStart,
		DrawerLeft:   overlay.PlacementLeftStart,
		DrawerTop:    overlay.PlacementTopStart,
		DrawerBottom: overlay.PlacementBottomStart,
	}[d.Placement]
	mask := drawerBool(d.Mask, true)
	maskClosable := drawerBool(d.MaskClosable, true)
	keyboard := drawerBool(d.Keyboard, true)
	autoFocus := drawerBool(d.AutoFocus, true)
	dismiss := overlay.Dismiss(0)
	if keyboard {
		dismiss |= overlay.DismissEsc
	}
	if mask && maskClosable {
		dismiss |= overlay.DismissOutsideClick
	}
	d.handle = ctx.Overlay.Show(overlay.Entry{
		Band:        theme.BandModal,
		Anchor:      overlay.Anchor{Kind: overlay.AnchorNone},
		Placement:   placement,
		Size:        size,
		Modal:       true,
		NoMask:      !mask,
		TrapFocus:   true,
		NoAutoFocus: !autoFocus,
		Dismiss:     dismiss,
		Tag:         "drawer",
		OnClose:     d.onEntryClosed,
		Build: func() *scene.Node {
			return d.buildPanel(ctx)
		},
	})
	if d.handle == 0 {
		return
	}
	d.registerDrawer()
	if d.AfterOpenChange != nil {
		d.AfterOpenChange(true)
	}
}

func (d *Drawer) onEntryClosed() {
	prog := d.closingProgrammatic
	d.closingProgrammatic = false
	d.refreshQueued = false
	d.refreshCtx = nil
	d.handle = 0
	d.unregisterDrawer()
	if !prog {
		if cb := d.OnClose; cb != nil {
			cb()
		}
	}
	if cb := d.AfterOpenChange; cb != nil {
		cb(false)
	}
}

// Close 关闭抽屉（程序关闭不触发 OnClose，与 React 受控 open=false 同义）。
func (d *Drawer) Close() {
	if d.handle == 0 {
		return
	}
	if d.fb.host == nil {
		d.handle = 0
		return
	}
	d.closingProgrammatic = true
	if !d.fb.host.Close(d.handle) {
		d.closingProgrammatic = false
		d.handle = 0
	}
}

// IsOpen 返回是否正在显示。
func (d *Drawer) IsOpen() bool { return d.handle != 0 }

// Refresh 在打开态按当前字段重渲染内容（对应 React props 更新重渲染；
// Loading 切换等场景用）。
func (d *Drawer) Refresh() {
	if d.handle == 0 || d.fb.host == nil {
		return
	}
	d.fb.host.SetSize(d.handle, d.currentSize())
	d.fb.host.Refresh(d.handle)
}

// requestOverlayRefresh 是浮层内容子树的失效重建入口（对应 React
// children 状态变化 rerender）：Input 聚焦/按钮 hover 等经 childCtx 标脏时
// 延迟一帧重建 Drawer 内容，不整页重建（避免抢事件分发与无谓根重建）。
func (d *Drawer) requestOverlayRefresh() {
	if d.handle == 0 || d.refreshQueued {
		return
	}
	d.refreshQueued = true
	run := func() {
		d.refreshQueued = false
		if d.handle != 0 && d.fb.host != nil {
			d.fb.host.Refresh(d.handle)
		}
	}
	if d.refreshCtx != nil && d.refreshCtx.PostUI != nil {
		d.refreshCtx.PostUI(run)
	} else {
		run()
	}
}

// childCtx 返回浮层内容子树的构建上下文：内部控件 MarkDirty 走内容重建，
// 其余字段（Focus/Input/TextInput/ReportCaret/PostUI 等）沿用宿主。
func (d *Drawer) childCtx(ctx *ui.BuildContext) *ui.BuildContext {
	if ctx == nil {
		return nil
	}
	c := *ctx
	c.InvalidateRoot = d.requestOverlayRefresh
	return &c
}

// requestUserClose 是关闭钮/内部触发路径：经 Entry.OnClose 回调 OnClose。
func (d *Drawer) requestUserClose() {
	if d.handle == 0 || d.fb.host == nil {
		return
	}
	d.fb.host.Close(d.handle)
}

// ── push（多层抽屉推动）────────────────────────────────────────────

func drawerPushOffset(p DrawerPlacement, dist float32) geom.Point {
	switch p {
	case DrawerLeft:
		return geom.Pt(dist, 0)
	case DrawerTop:
		return geom.Pt(0, dist)
	case DrawerBottom:
		// placeViewport 的 Bottom 用 -offset.Y，正值=向上平移。
		return geom.Pt(0, dist)
	default: // DrawerRight
		return geom.Pt(-dist, 0)
	}
}

func (d *Drawer) registerDrawer() {
	drawerStackMu.Lock()
	var parent *Drawer
	if n := len(drawerStack); n > 0 {
		parent = drawerStack[n-1]
	}
	drawerStack = append(drawerStack, d)
	drawerStackMu.Unlock()
	if parent == nil || parent == d || parent.handle == 0 || parent.fb.host == nil {
		return
	}
	if !drawerBool(parent.Push, true) {
		return
	}
	dist := parent.PushDistance
	if dist <= 0 {
		dist = drawerPushDistance
	}
	parent.fb.host.SetOffset(parent.handle, drawerPushOffset(parent.Placement, dist))
	parent.pushedBy = d
	d.pushedParent = parent
}

func (d *Drawer) unregisterDrawer() {
	drawerStackMu.Lock()
	for i, x := range drawerStack {
		if x == d {
			drawerStack = append(drawerStack[:i], drawerStack[i+1:]...)
			break
		}
	}
	parent := d.pushedParent
	d.pushedParent = nil
	drawerStackMu.Unlock()
	if parent != nil && parent.pushedBy == d {
		parent.pushedBy = nil
		if parent.handle != 0 && parent.fb.host != nil {
			parent.fb.host.SetOffset(parent.handle, geom.Point{})
		}
	}
	d.pushedBy = nil
}

// ── 内容构建 ──────────────────────────────────────────────────────

// drawerShadowExtent 是单层渐变阴影的外扩范围（DIP）；对应 antd
// boxShadowDrawer* 三层投影的可见包络（软件光栅不跑离屏卷积，逐帧成本
// 常数级；见对齐卡的已知近似说明）。
const drawerShadowExtent float32 = 36

// drawerShadowNode 构造面板内侧边缘的柔和阴影（仅在面板外沿可见：
// 左右向在左/右侧竖条，上下向在下/上侧横条）。
func drawerShadowNode(p DrawerPlacement, w, h float32) *scene.Node {
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		const steps = 72
		for i := 0; i < steps; i++ {
			d := float32(i) * (drawerShadowExtent / steps)
			t := d / drawerShadowExtent
			a := 0.18 * (1 - t) * (1 - t)
			if a < 0.004 {
				break
			}
			col := geom.RGBAa(0, 0, 0, uint8(a*255+0.5))
			band := drawerShadowExtent / steps
			switch p {
			case DrawerLeft:
				cv.FillRect(geom.RectXYWH(sz.W+d, 0, band+0.2, sz.H), render.Fill(col))
			case DrawerTop:
				cv.FillRect(geom.RectXYWH(0, sz.H+d, sz.W, band+0.2), render.Fill(col))
			case DrawerBottom:
				cv.FillRect(geom.RectXYWH(0, -(d+band+0.2), sz.W, band+0.2), render.Fill(col))
			default: // DrawerRight
				cv.FillRect(geom.RectXYWH(-(d+band+0.2), 0, band+0.2, sz.H), render.Fill(col))
			}
		}
	}).SetSize2(w, h)
	n.SetPaintOverscan(drawerShadowExtent + 1)
	n.SetHit(scene.HitSpec{Label: "drawer-shadow"})
	return n
}

func (d *Drawer) buildPanel(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	size := d.currentSize()
	w, h := size.W, size.H
	cctx := d.childCtx(ctx)

	closable := d.closableEnabled()
	var header, footer *scene.Node
	var headerH, footerH float32
	if d.Title != "" || closable {
		header = d.buildHeader(cctx, th, w, closable)
		header.Layout(scene.NewConstraints(w, w, 0, scene.Inf))
		headerH = header.Size().H
	}
	if d.Footer != nil && !d.FooterNull {
		footer = d.buildFooter(cctx, th, w)
		footer.Layout(scene.NewConstraints(w, w, 0, scene.Inf))
		footerH = footer.Size().H
	}
	bodyH := h - headerH - footerH
	if bodyH < 0 {
		bodyH = 0
	}
	body := d.buildBody(cctx, th, w, bodyH)

	root := scene.Stack().SetSize2(w, h)
	root.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Elevated)})
	root.SetPaintOverscan(drawerShadowExtent + 1)
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "drawer-panel"})
	shadow := drawerShadowNode(d.Placement, w, h)
	shadow.SetPositionKeepSize(true)
	shadow.SetStackPosition(geom.Pt(0, 0))
	root.Add(shadow)
	if header != nil {
		header.SetPositionKeepSize(true)
		header.SetStackPosition(geom.Pt(0, 0))
		root.Add(header)
	}
	body.SetPositionKeepSize(true)
	body.SetStackPosition(geom.Pt(0, headerH))
	root.Add(body)
	if footer != nil {
		footer.SetPositionKeepSize(true)
		footer.SetStackPosition(geom.Pt(0, h-footerH))
		root.Add(footer)
	}
	return root
}

func (d *Drawer) buildHeader(ctx *ui.BuildContext, th *theme.Data, w float32, closable bool) *scene.Node {
	closeEnd := d.ClosePlacement == DrawerCloseEnd
	var closeNode *scene.Node
	var closeStartW, closeEndW float32
	if closable {
		closeNode = d.buildCloseButton(ctx, th)
		if closeEnd {
			closeEndW = drawerCloseSize + th.Space.MD
		} else {
			closeStartW = drawerCloseSize + th.Space.MD
		}
	}
	var extraNode *scene.Node
	var extraW float32
	if d.Extra != nil {
		if en := buildChild(ctx, d.Extra); en != nil {
			en.Layout(scene.Unbounded())
			extraNode = en
			extraW = en.Size().W
		}
	}
	innerW := w - 2*drawerHeaderPadH
	if innerW < 0 {
		innerW = 0
	}
	titleW := innerW - closeStartW - extraW - closeEndW
	if titleW < 0 {
		titleW = 0
	}
	var titleNode *scene.Node
	if d.Title != "" {
		font := ui.FontOf(th, th.Font.SizeLG).WithWeight(text.SemiBold)
		opts := text.Options{LineHeight: th.Font.LineHeight}
		if titleW > 0 {
			opts.MaxWidth = titleW
		}
		tl := text.LayoutText(d.Title, font, opts)
		titleNode = scene.Text(scene.TextSpec{
			Src: d.Title, Layout: tl, Color: th.Color.Text,
			MaxWidth: titleW, LayoutFont: font, LayoutW: titleW,
		})
		titleNode.SetHit(scene.HitSpec{Label: "drawer-title"})
		titleNode.SetFlex(1, scene.FlexTight)
	}

	row := scene.Flex(scene.Horizontal, 0).SetWidth(w).
		SetPadding(geom.InLTRB(drawerHeaderPadH, drawerHeaderPadV, drawerHeaderPadH, drawerHeaderPadV)).
		SetCrossAlign(scene.CrossCenter)
	if closable && !closeEnd && closeNode != nil {
		closeNode.SetMargin(geom.InLTRB(0, 0, th.Space.MD, 0))
		row.Add(closeNode)
	}
	if titleNode != nil {
		row.Add(titleNode)
	} else {
		row.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
	}
	if extraNode != nil {
		ex := scene.Box(scene.BoxSpec{}, extraNode)
		ex.SetHit(scene.HitSpec{Label: "drawer-extra"})
		row.Add(ex)
	}
	if closable && closeEnd && closeNode != nil {
		closeNode.SetMargin(geom.InLTRB(th.Space.MD, 0, 0, 0))
		row.Add(closeNode)
	}

	line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(w, 1)
	line.SetHairline(true)
	line.SetHit(scene.HitSpec{Label: "drawer-header-line"})
	outer := scene.Flex(scene.Vertical, 0).SetWidth(w)
	outer.Add(row)
	outer.Add(line)
	outer.SetHit(scene.HitSpec{Label: "drawer-header"})
	return outer
}

// drawerGlyphIcon 绘制可动态改色的内置图标（close 图标 hover 换色用）。
func drawerGlyphIcon(name string, size float32, color *geom.Color) *scene.Node {
	if name == "" {
		name = "close"
	}
	def := iconPainters[name]
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		if def.stroke == nil && def.fill == nil {
			cv.FillRect(geom.RectXYWH(0, 0, sz.W, sz.H), render.Fill(geom.RGBA(250, 173, 20)))
			return
		}
		k := sz.W / 24
		m := geom.Scale(k, k)
		c := *color
		if def.stroke != nil {
			p := render.NewPath()
			def.stroke(iconBrush{p})
			p = p.Transform(m)
			cv.StrokePath(p, render.Stroke(c, 2*k).WithCap(render.CapRound).WithJoin(render.JoinRound))
		}
		if def.fill != nil {
			p := render.NewPath()
			def.fill(iconBrush{p})
			p = p.Transform(m)
			cv.FillPath(p, render.Fill(c))
		}
	}).SetSize2(size, size)
	n.SetHit(scene.HitSpec{Label: "drawer-close-icon"})
	return n
}

func (d *Drawer) buildCloseButton(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	btn := scene.Stack().SetSize2(drawerCloseSize, drawerCloseSize)
	btn.SetBox(scene.BoxSpec{Radius: th.Radius.SM})
	baseCol := th.Color.Icon
	if d.CloseDisabled {
		baseCol = th.Color.Icon
	}
	d.closeIconColor = baseCol
	icon := drawerGlyphIcon(d.CloseIcon, drawerCloseIconSize, &d.closeIconColor)
	icon.SetPositionKeepSize(true)
	icon.SetStackPosition(geom.Pt((drawerCloseSize-drawerCloseIconSize)/2, (drawerCloseSize-drawerCloseIconSize)/2))
	btn.Add(icon)
	btn.SetHit(scene.HitSpec{
		Behavior: scene.HitOpaque, Label: "drawer-close",
		Cursor: scene.CursorPointer, Disabled: d.CloseDisabled,
	})
	if d.CloseDisabled {
		return btn
	}
	h := d.closeCtl.tapHandler(ctx, false, func() { d.requestUserClose() })
	d.closeCtl.setHoverVisual(func(node *scene.Node, hover bool) {
		if hover {
			d.closeIconColor = th.Color.IconHover
			node.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.BgTextHover), Radius: th.Radius.SM})
		} else {
			d.closeIconColor = th.Color.Icon
			node.SetBox(scene.BoxSpec{Radius: th.Radius.SM})
		}
		icon.MarkNeedsPaint()
	})
	d.closeCtl.attach(ctx, btn, h, true)
	return btn
}

func (d *Drawer) buildBody(ctx *ui.BuildContext, th *theme.Data, w, h float32) *scene.Node {
	innerW := w - 2*drawerBodyPad
	if innerW < 0 {
		innerW = 0
	}
	content := scene.Box(scene.BoxSpec{}).SetWidth(w).
		SetPadding(geom.InLTRB(drawerBodyPad, drawerBodyPad, drawerBodyPad, drawerBodyPad))
	if d.Loading {
		sk := (&Skeleton{Rows: 5, Width: innerW, Animated: true}).Build(ctx)
		skWrap := scene.Box(scene.BoxSpec{}, sk)
		skWrap.SetWidth(innerW)
		skWrap.SetHit(scene.HitSpec{Label: "drawer-body-skeleton"})
		content.Add(skWrap)
	} else if d.Content != nil {
		content.Add(buildChild(ctx, d.Content))
	}
	scroll := &Scroll{
		Axis:   scene.Vertical,
		Width:  w,
		Height: h,
		Child:  nodeFn(func(*ui.BuildContext) *scene.Node { return content }),
		Offset: d.bodyOffset,
		OnScroll: func(off float32) {
			d.bodyOffset = off
		},
	}
	scrollNode := scroll.Build(ctx)
	body := scene.Box(scene.BoxSpec{}, scrollNode).SetSize2(w, h)
	body.SetHit(scene.HitSpec{Label: "drawer-body"})
	return body
}

func (d *Drawer) buildFooter(ctx *ui.BuildContext, th *theme.Data, w float32) *scene.Node {
	line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(w, 1)
	line.SetHairline(true)
	line.SetHit(scene.HitSpec{Label: "drawer-footer-line"})
	padV, padH := drawerFooterPadV, drawerFooterPadH
	if d.Tokens != nil {
		if d.Tokens.FooterPaddingBlock != nil {
			padV = *d.Tokens.FooterPaddingBlock
		}
		if d.Tokens.FooterPaddingInline != nil {
			padH = *d.Tokens.FooterPaddingInline
		}
	}
	row := scene.Flex(scene.Vertical, 0).SetWidth(w).
		SetPadding(geom.InLTRB(padH, padV, padH, padV))
	if fn := buildChild(ctx, d.Footer); fn != nil {
		row.Add(fn)
	}
	outer := scene.Flex(scene.Vertical, 0).SetWidth(w)
	outer.Add(line)
	outer.Add(row)
	outer.SetHit(scene.HitSpec{Label: "drawer-footer"})
	return outer
}
