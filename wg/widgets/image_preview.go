package widgets

// ── Image 预览会话（单图 / ImageGroup 共用）─────────────────────────
//
// antd 6.7.5 + @rc-component/image@1.10.1 语义：
//   - 全屏预览（mask/body/img/close/switch/footer/actions）；wg 用 BandModal
//     全视口内容 + 自绘遮罩（支持 mask=false/closable；Modal NoMask 由内容根
//     铺满视口阻断穿透）。
//   - 变换：缩放（按钮/滚轮/双击，围绕中心或指针）/旋转 ±90/翻转/复位/拖拽回弹；
//     OnTransform 回调。
//   - 组：线性切图（边界禁用不循环）、←→ 键盘、Current 受控、OnChange、
//     CountRender（1-based current）、OnOpenChange(open,current)、items 相册。
//   - 几何：UMD 实测（plan.md §0）：close 42×42 top/right 12；switch 42×42
//     left/right 12 垂直居中；footer bottom 32 居中 gap16；actions pill
//     padding 0/24 gap12 半径 100；按钮尺寸 = previewOperationSize + 24。

import (
	"fmt"
	"image"
	"math"
	"sync/atomic"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// previewOwner 是 Image / ImageGroup 暴露给会话的只读配置面。
type previewOwner interface {
	previewConfig() *ImagePreview
	previewItems() []*Image
	previewTokens() *ImageTokens
	previewFallback() image.Image
	isGroupPreview() bool
}

type previewSession struct {
	owner    previewOwner
	handle   overlay.Handle
	open     bool
	showCtx  *ui.BuildContext
	panelCtx *ui.BuildContext

	cur           int
	keepOpenIndex bool

	transform  ImageTransform
	moving     bool
	dragStart  geom.Point
	dragStartT ImageTransform
	dragMoved  bool

	hoverLabel string
	focusNode  *input.FocusNode
	rootNode   *scene.Node
	imgNode    *scene.Node

	vp          geom.Rect
	rootOrigin  geom.Point
	baseX       float32
	baseY       float32
	drawW       float32
	drawH       float32
	customImage bool

	// 当前预览项的位图引用缓存（配合 render 共享缓存；切换项/关闭时
	// 丢弃，使相册模式不会把浏览过的所有大图留在内存里）。
	refItem *Image
	refSrc  image.Image
	ref     *render.ImageRef

	// 预览内容拆成 static mask + body/chrome 子槽位：交互（hover/缩放/
	// 旋转/切图）只重建对应子槽位；根槽位仅在打开/视口变化/主题变化时
	// 重建（同时换 blurKey，令背景模糊缓存失效重算）。
	bodyCtx   *ui.BuildContext
	chromeCtx *ui.BuildContext
	blurKey   uint64
	// 当前 chrome 槽位的按钮状态机：hover/禁用切换只改可见层与 HitSpec，
	// 不重建 chrome/根槽（避免整屏重绘与 blur 重算）。
	chromeButtons map[string]*chromeButtonState

	silentClose bool
	resizing    bool
}

// chromeButtonState 保存一个预览按钮的可见层（normal/hover/disabled）。
type chromeButtonState struct {
	node     *scene.Node
	normal   *scene.Node
	hover    *scene.Node
	disabled *scene.Node
	isOff    bool
}

func (s *previewSession) showChromeButton(st *chromeButtonState, hovered bool) {
	if st == nil {
		return
	}
	var show *scene.Node
	switch {
	case st.isOff:
		show = st.disabled
	case hovered:
		show = st.hover
	default:
		show = st.normal
	}
	if st.normal != nil {
		st.normal.SetVisible(show == st.normal)
	}
	if st.hover != nil {
		st.hover.SetVisible(show == st.hover)
	}
	if st.disabled != nil {
		st.disabled.SetVisible(show == st.disabled)
	}
}

func (s *previewSession) registerChromeButton(label string, st *chromeButtonState) {
	if s.chromeButtons == nil {
		s.chromeButtons = make(map[string]*chromeButtonState, 8)
	}
	s.chromeButtons[label] = st
	s.showChromeButton(st, s.hoverLabel == label)
}

func (s *previewSession) setHoverLabel(label string) {
	if s.hoverLabel == label {
		return
	}
	old := s.hoverLabel
	s.hoverLabel = label
	s.showChromeButton(s.chromeButtons[old], false)
	s.showChromeButton(s.chromeButtons[label], true)
	s.requestFrame()
}

// updateActionDisabled 只更新默认工具条 zoomOut/zoomIn 按钮的禁用态（原地
// 切换可见层），避免每次缩放/复位重建 chrome 槽位。
func (s *previewSession) updateActionDisabled() {
	cfg := s.cfg()
	minS, maxS := float32(1), float32(50)
	if cfg != nil {
		minS, maxS = cfg.minScale(), cfg.maxScale()
	}
	scale := s.transform.Scale
	if scale <= 0 {
		scale = 1
	}
	updates := []struct {
		label string
		off   bool
	}{
		{"image-zoom-out", scale <= minS},
		{"image-zoom-in", scale == maxS},
	}
	for _, u := range updates {
		st := s.chromeButtons[u.label]
		if st == nil || st.isOff == u.off {
			continue
		}
		st.isOff = u.off
		hs := st.node.HitSpec()
		hs.Disabled = u.off
		if u.off {
			hs.Cursor = scene.CursorNotAllowed
		} else {
			hs.Cursor = scene.CursorPointer
		}
		st.node.SetHit(hs)
		s.showChromeButton(st, s.hoverLabel == u.label)
	}
}

var previewBlurKeySeq atomic.Uint64

func nextPreviewBlurKey() uint64 { return previewBlurKeySeq.Add(1) }

func newPreviewSession(owner previewOwner) *previewSession {
	return &previewSession{
		owner:     owner,
		transform: ImageTransform{Scale: 1},
	}
}

func (s *previewSession) cfg() *ImagePreview {
	if s == nil || s.owner == nil {
		return nil
	}
	return s.owner.previewConfig()
}

func (s *previewSession) items() []*Image {
	if s == nil || s.owner == nil {
		return nil
	}
	return s.owner.previewItems()
}

func (p *ImagePreview) maskEnabled() bool {
	if p == nil || p.Mask == nil {
		return true
	}
	return p.Mask.enabled()
}

func (p *ImagePreview) maskClosable() bool {
	if p == nil || p.Mask == nil {
		return true
	}
	return p.Mask.closable()
}

func (p *ImagePreview) actionsRenderer() func(ui.Widget, ImageToolbarInfo) ui.Widget {
	if p == nil {
		return nil
	}
	if p.ActionsRender != nil {
		return p.ActionsRender
	}
	return p.ToolbarRender
}

// isOpen 报告预览浮层是否打开。
func (s *previewSession) isOpen() bool { return s != nil && s.open && s.handle != 0 }

// currentIndex 返回当前显示索引（受控 Current 优先，越界钳制）。
func (s *previewSession) currentIndex() int {
	items := s.items()
	n := len(items)
	if n <= 0 {
		return 0
	}
	idx := s.cur
	if cfg := s.cfg(); cfg != nil && cfg.Current != nil {
		idx = *cfg.Current
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	return idx
}

// show 打开预览；fromClick=true 表示来自缩略图点击（触发 OnOpenChange 并
// 保留点击索引），false 表示程序化/受控打开（不回调，组重置到 0）。
func (s *previewSession) show(ctx *ui.BuildContext, startIdx int, fromClick bool) {
	if s == nil || s.open {
		return
	}
	if ctx == nil {
		ctx = s.showCtx
	}
	if ctx == nil || ctx.Overlay == nil {
		return
	}
	s.showCtx = ctx
	items := s.items()
	if s.owner.isGroupPreview() {
		if fromClick {
			n := len(items)
			if startIdx < 0 || startIdx >= n {
				startIdx = 0
			}
			s.cur = startIdx
			s.keepOpenIndex = true
		} else if !s.keepOpenIndex {
			if cfg := s.cfg(); cfg == nil || cfg.Current == nil {
				s.cur = 0
			}
		}
	} else {
		s.cur = 0
	}
	// 受控 open/visible：只有受控值为 true 才真正显示；false 时点击仅回调
	// onOpenChange(true)（antd useControlledState 语义）。
	if desired, controlled := s.cfg().desiredOpen(); controlled {
		if !desired {
			if fromClick {
				s.notifyOpen(true)
			}
			return
		}
		fromClick = false
	}
	s.transform = ImageTransform{Scale: 1}
	s.moving = false
	s.hoverLabel = ""
	s.vp = geom.Rect{}

	// 视口取浮层宿主的**实时**视口（不能用 Build 期快照：窗口最大化/
	// 调整大小后 Build 视口可能过期，预览居中后会上下留空）。
	vpRect := geom.Rect{}
	liveVP := false
	if ctx.Overlay != nil {
		vpRect = ctx.Overlay.ViewportRect()
		liveVP = !vpRect.IsEmpty()
	}
	if !liveVP {
		sz := ctx.ViewportSize()
		if sz.W <= 0 || sz.H <= 0 {
			sz = geom.Sz(800, 600)
		}
		vpRect = geom.RectXYWH(0, 0, sz.W, sz.H)
	}
	vp := geom.RectXYWH(0, 0, vpRect.W(), vpRect.H())
	s.vp = vp
	cfg := s.cfg()
	ft := true
	if cfg != nil {
		ft = cfg.focusTrap()
	}
	s.handle = ctx.Overlay.Show(overlay.Entry{
		Band:           theme.BandModal,
		Anchor:         overlay.Anchor{Kind: overlay.AnchorNone},
		Placement:      overlay.PlacementCenter,
		Size:           vp.Size(),
		Modal:          true,
		NoMask:         true,
		TrapFocus:      true,
		FocusEscapable: !ft,
		Dismiss:        overlay.DismissEsc,
		Tag:            "image-preview",
		OnClose:        s.handleOverlayClosed,
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			s.panelCtx = sc
			return s.buildContent(sc, s.vp)
		},
	})
	if s.handle == 0 {
		s.open = false
		s.panelCtx = nil
		return
	}
	s.open = true
	if fromClick {
		s.notifyOpen(true)
	}
}

// handleOverlayClosed 由浮层宿主在任一关闭路径调用。
func (s *previewSession) handleOverlayClosed() {
	s.handle = 0
	s.open = false
	s.panelCtx = nil
	s.moving = false
	s.keepOpenIndex = false
	s.hoverLabel = ""
	s.refItem = nil
	s.refSrc = nil
	s.ref = nil
	s.bodyCtx = nil
	s.chromeCtx = nil
	s.chromeButtons = nil
	s.blurKey = 0
	s.resetTransform(ImageActionClose, false)
	silent := s.silentClose
	s.silentClose = false
	if !silent {
		s.notifyOpen(false)
	}
}

// closeFromUI 用户路径关闭（关闭钮/遮罩/键盘/回调）：触发 OnOpenChange(false)。
func (s *previewSession) closeFromUI() {
	if s == nil || s.handle == 0 {
		return
	}
	s.silentClose = false
	if s.showCtx != nil && s.showCtx.Overlay != nil {
		s.showCtx.Overlay.Close(s.handle)
		return
	}
	s.handleOverlayClosed()
}

// closeSilent 程序化/受控同步关闭：不触发 OnOpenChange。
func (s *previewSession) closeSilent() {
	if s == nil || s.handle == 0 {
		s.open = false
		return
	}
	s.silentClose = true
	if s.showCtx != nil && s.showCtx.Overlay != nil {
		s.showCtx.Overlay.Close(s.handle)
		if s.silentClose {
			s.handleOverlayClosed()
		}
		return
	}
	s.handleOverlayClosed()
}

func (s *previewSession) notifyOpen(open bool) {
	cfg := s.cfg()
	if cfg == nil {
		return
	}
	cur := s.currentIndex()
	if cfg.OnOpenChange != nil {
		cfg.OnOpenChange(open, cur)
		return
	}
	if cfg.OnVisibleChange != nil {
		cfg.OnVisibleChange(open, !open, cur)
	}
}

func (s *previewSession) fireTransform(t ImageTransform, action ImageTransformAction) {
	cfg := s.cfg()
	if cfg != nil && cfg.OnTransform != nil {
		cfg.OnTransform(t, action)
	}
}

func (s *previewSession) requestFrame() {
	if s.panelCtx != nil && s.panelCtx.RequestFrame != nil {
		s.panelCtx.RequestFrame()
		return
	}
	if s.showCtx != nil && s.showCtx.RequestFrame != nil {
		s.showCtx.RequestFrame()
	}
}

// refresh 重建预览根内容（浮层整体刷新：视口/主题等；常规交互走
// refreshBody/refreshChrome 局部槽位）。
func (s *previewSession) refresh() {
	if s == nil || s.handle == 0 {
		return
	}
	if s.panelCtx != nil && s.panelCtx.InSlot() {
		s.panelCtx.RefreshSlot()
		s.requestFrame()
		return
	}
	if s.showCtx != nil && s.showCtx.Overlay != nil {
		if !s.showCtx.Overlay.Refresh(s.handle) {
			s.requestFrame()
		}
		return
	}
	s.requestFrame()
}

// refreshBody 只重建预览图区域（切图/自定义 imageRender/拖拽回弹等）。
func (s *previewSession) refreshBody() {
	if s == nil || s.handle == 0 {
		return
	}
	if s.bodyCtx != nil && s.bodyCtx.InSlot() {
		s.bodyCtx.RefreshSlot()
		s.requestFrame()
		return
	}
	s.refresh()
}

// refreshChrome 只重建按钮/工具条/footer（hover/缩放旋转等状态变化），
// 不动静态遮罩与图片主体，避免整层重绘/重复背景模糊。
func (s *previewSession) refreshChrome() {
	if s == nil || s.handle == 0 {
		return
	}
	if s.chromeCtx != nil && s.chromeCtx.InSlot() {
		s.chromeCtx.RefreshSlot()
		s.requestFrame()
		return
	}
	s.refresh()
}

// ── 变换 ───────────────────────────────────────────────────────────

func imageTransformMatrix(t ImageTransform) geom.Matrix {
	scale := t.Scale
	if scale <= 0 {
		scale = 1
	}
	sx, sy := scale, scale
	if t.FlipX {
		sx = -sx
	}
	if t.FlipY {
		sy = -sy
	}
	rad := t.Rotate * (math.Pi / 180)
	m := geom.Translate(t.X, t.Y).Concat(geom.Scale(sx, sy)).Concat(geom.Rotate(rad))
	return m
}

// setTransform 应用变换并触发 OnTransform；refresh 控制是否刷新工具条
// （引擎默认图直接更新节点变换；自定义 imageRender 另刷新 body 槽）。
func (s *previewSession) setTransform(t ImageTransform, action ImageTransformAction, refresh bool) {
	if s.transform == t {
		return
	}
	s.transform = t
	if s.imgNode != nil {
		s.imgNode.SetTransform(imageTransformMatrix(t))
	}
	s.requestFrame()
	if s.customImage {
		s.refreshBody()
	}
	if refresh {
		cfg := s.cfg()
		if cfg != nil && cfg.actionsRenderer() != nil {
			s.refreshChrome()
		} else {
			s.updateActionDisabled()
		}
	}
	s.fireTransform(t, action)
}

// resetTransform 复位变换（仅当确实变化时触发 OnTransform，同 rc-image）。
func (s *previewSession) resetTransform(action ImageTransformAction, refresh bool) {
	initial := ImageTransform{Scale: 1}
	if s.transform == initial {
		return
	}
	s.setTransform(initial, action, refresh)
}

func (s *previewSession) toRoot(p geom.Point) geom.Point {
	return geom.Pt(p.X-s.rootOrigin.X, p.Y-s.rootOrigin.Y)
}

// dispatchZoomChange 按 rc-image useImageTransform.dispatchZoomChange 缩放。
func (s *previewSession) dispatchZoomChange(ratio float32, action ImageTransformAction, center *geom.Point) {
	old := s.transform
	if old.Scale <= 0 {
		old.Scale = 1
	}
	cfg := s.cfg()
	minS, maxS := float32(1), float32(50)
	if cfg != nil {
		minS, maxS = cfg.minScale(), cfg.maxScale()
	}
	newRatio := ratio
	newScale := old.Scale * ratio
	if newScale > maxS {
		newScale = maxS
		newRatio = maxS / old.Scale
	} else if newScale < minS {
		newScale = minS
		newRatio = minS / old.Scale
	}
	cx, cy := float32(0), float32(0)
	if center != nil {
		cx, cy = center.X, center.Y
	} else {
		cx, cy = s.vp.W()/2, s.vp.H()/2
	}
	diff := newRatio - 1
	diffImgX := diff * s.drawW * 0.5
	diffImgY := diff * s.drawH * 0.5
	diffOffsetX := diff * (cx - old.X - s.baseX)
	diffOffsetY := diff * (cy - old.Y - s.baseY)
	newX := old.X - (diffOffsetX - diffImgX)
	newY := old.Y - (diffOffsetY - diffImgY)
	if ratio < 1 && newScale == 1 {
		if s.drawW*newScale <= s.vp.W() && s.drawH*newScale <= s.vp.H() {
			newX, newY = 0, 0
		}
	}
	t := old
	t.X, t.Y, t.Scale = newX, newY, newScale
	s.setTransform(t, action, true)
}

func (s *previewSession) zoomIn() {
	step := float32(0.5)
	if cfg := s.cfg(); cfg != nil {
		step = cfg.scaleStep()
	}
	s.dispatchZoomChange(1+step, ImageActionZoomIn, nil)
}

func (s *previewSession) zoomOut() {
	step := float32(0.5)
	minS := float32(1)
	if cfg := s.cfg(); cfg != nil {
		step = cfg.scaleStep()
		minS = cfg.minScale()
	}
	if s.transform.Scale <= minS {
		return
	}
	ratio := 1 / (1 + step)
	s.dispatchZoomChange(ratio, ImageActionZoomOut, nil)
}

func (s *previewSession) rotate(dir int) {
	step := float32(90) * float32(dir)
	t := s.transform
	t.Rotate += step
	action := ImageActionRotateRight
	if dir < 0 {
		action = ImageActionRotateLeft
	}
	s.setTransform(t, action, true)
}

func (s *previewSession) flip(axisX bool) {
	t := s.transform
	if axisX {
		t.FlipX = !t.FlipX
		s.setTransform(t, ImageActionFlipX, true)
		return
	}
	t.FlipY = !t.FlipY
	s.setTransform(t, ImageActionFlipY, true)
}

func (s *previewSession) reset() {
	s.resetTransform(ImageActionReset, true)
}

func (s *previewSession) handleDoubleClick(pos geom.Point) {
	t := s.transform
	if t.Scale != 1 {
		t.X, t.Y, t.Scale = 0, 0, 1
		s.setTransform(t, ImageActionDoubleClick, true)
		return
	}
	step := float32(0.5)
	if cfg := s.cfg(); cfg != nil {
		step = cfg.scaleStep()
	}
	s.dispatchZoomChange(1+step, ImageActionDoubleClick, &pos)
}

// step 线性切图（不循环；边界 no-op）；组专用。
func (s *previewSession) step(delta int) {
	if s == nil || !s.owner.isGroupPreview() {
		return
	}
	items := s.items()
	n := len(items)
	if n < 2 {
		return
	}
	prev := s.currentIndex()
	next := prev + delta
	if next < 0 || next >= n {
		return
	}
	action := ImageActionNext
	if delta < 0 {
		action = ImageActionPrev
	}
	s.cur = next
	s.resetTransform(action, false)
	if cfg := s.cfg(); cfg != nil && cfg.OnChange != nil {
		cfg.OnChange(next, prev)
	}
	s.refreshBody()
	s.refreshChrome()
}

// ── 拖拽/滚轮回弹 ──────────────────────────────────────────────────

func imageFixPoint(start, width, clientWidth float32) (float32, bool) {
	startAddWidth := start + width
	offsetStart := (width - clientWidth) / 2
	if width > clientWidth {
		if start > 0 {
			return offsetStart, true
		}
		if start < 0 && startAddWidth < clientWidth {
			return -offsetStart, true
		}
	} else if start < 0 || startAddWidth > clientWidth {
		if start < 0 {
			return offsetStart, true
		}
		return -offsetStart, true
	}
	return 0, false
}

// imageRebound 按 rc-image getFixScaleEleTransPosition 计算拖拽回弹后的变换。
func (s *previewSession) reboundTransform() (ImageTransform, bool) {
	t := s.transform
	scale := t.Scale
	if scale <= 0 {
		scale = 1
	}
	vw, vh := s.drawW*scale, s.drawH*scale
	rot := math.Mod(math.Abs(float64(t.Rotate)), 180)
	isRotate := rot > 0.0001
	if isRotate {
		vw, vh = vh, vw
	}
	vpW, vpH := s.vp.W(), s.vp.H()
	cx := vpW/2 + t.X
	cy := vpH/2 + t.Y
	left := cx - vw/2
	top := cy - vh/2
	out := t
	changed := false
	if vw <= vpW && vh <= vpH {
		if out.X != 0 || out.Y != 0 {
			out.X, out.Y = 0, 0
			changed = true
		}
		return out, changed
	}
	if x, ok := imageFixPoint(left, vw, vpW); ok {
		if out.X != x {
			out.X = x
			changed = true
		}
	}
	if y, ok := imageFixPoint(top, vh, vpH); ok {
		if out.Y != y {
			out.Y = y
			changed = true
		}
	}
	return out, changed
}

func (s *previewSession) setImageCursor(grabbing bool) {
	if s.imgNode == nil {
		return
	}
	hs := s.imgNode.HitSpec()
	if hs.Cursor == scene.CursorDefault {
		return
	}
	hs.Cursor = scene.CursorMove
	s.imgNode.SetHit(hs)
}

func (s *previewSession) onImageWheel(ev *input.WheelEvent) bool {
	if s == nil || s.handle == 0 || ev == nil || ev.Delta.Y == 0 {
		return false
	}
	if cfg := s.cfg(); cfg != nil && !cfg.wheel() {
		return false
	}
	cfg := s.cfg()
	step := float32(0.5)
	if cfg != nil {
		step = cfg.scaleStep()
	}
	scaleRatio := float32(math.Abs(float64(ev.Delta.Y / 100)))
	if scaleRatio > 1 {
		scaleRatio = 1
	}
	ratio := 1 + scaleRatio*step
	if ev.Delta.Y > 0 {
		ratio = 1 / ratio
	}
	pos := s.toRoot(ev.Pos)
	s.dispatchZoomChange(ratio, ImageActionWheel, &pos)
	return true
}

func (s *previewSession) onImagePointer(ev *input.PointerEvent) bool {
	if s == nil || s.handle == 0 || ev == nil {
		return false
	}
	switch ev.Kind {
	case input.PointerDown:
		if !ev.Buttons.Has(input.ButtonLeft) {
			return false
		}
		if ev.ClickCount == 2 {
			s.handleDoubleClick(s.toRoot(ev.PosRoot))
			return true
		}
		if cfg := s.cfg(); cfg != nil && !cfg.movable() {
			return true
		}
		s.moving = true
		s.dragMoved = false
		s.dragStart = s.toRoot(ev.PosRoot)
		s.dragStartT = s.transform
		s.setImageCursor(true)
		return true
	case input.PointerMove:
		if !s.moving {
			return false
		}
		p := s.toRoot(ev.PosRoot)
		dx := p.X - s.dragStart.X
		dy := p.Y - s.dragStart.Y
		if dx != 0 || dy != 0 {
			s.dragMoved = true
		}
		t := s.dragStartT
		t.X += dx
		t.Y += dy
		if t != s.transform {
			s.transform = t
			if s.imgNode != nil {
				s.imgNode.SetTransform(imageTransformMatrix(t))
			}
			s.requestFrame()
			if s.customImage {
				s.refreshBody()
			}
			s.fireTransform(t, ImageActionMove)
		}
		return true
	case input.PointerUp, input.PointerCancel:
		if !s.moving {
			return false
		}
		s.moving = false
		s.setImageCursor(false)
		if s.dragMoved && ev.Kind == input.PointerUp {
			if fixed, changed := s.reboundTransform(); changed {
				s.setTransform(fixed, ImageActionDragRebound, true)
				return true
			}
		}
		s.refreshChrome()
		return true
	}
	return false
}

func (s *previewSession) onRootKey(ev *input.KeyEvent) bool {
	if ev == nil || ev.Kind == input.KeyUp {
		return false
	}
	switch ev.Code {
	case input.CodeLeft:
		if s.owner.isGroupPreview() && len(s.items()) > 1 {
			s.step(-1)
			return true
		}
	case input.CodeRight:
		if s.owner.isGroupPreview() && len(s.items()) > 1 {
			s.step(1)
			return true
		}
	case input.CodeEscape:
		s.closeFromUI()
		return true
	}
	return false
}

// ── 内容构建 ───────────────────────────────────────────────────────

func (s *previewSession) imageRef(item *Image, src image.Image) *render.ImageRef {
	if src == nil {
		return nil
	}
	if s.ref != nil && s.refItem == item && sameImage(s.refSrc, src) {
		return s.ref
	}
	ref := item.cachedThumbRef(src)
	if ref == nil {
		ref = render.SharedImageFrom(src)
	}
	s.refItem = item
	s.refSrc = src
	s.ref = ref
	return ref
}

func (s *previewSession) imageInfo(item *Image, src image.Image) ImageInfo {
	info := ImageInfo{Src: src}
	if item != nil {
		info.Alt = item.Alt
		info.Width = item.Width
		info.Height = item.Height
	}
	return info
}

func (s *previewSession) attachPreviewFocus(ctx *ui.BuildContext, root *scene.Node) {
	if ctx == nil || ctx.Focus == nil {
		return
	}
	if s.focusNode == nil {
		s.focusNode = input.NewFocusNode(true)
	}
	old := s.focusNode.Node
	s.focusNode.Node = root
	if r := ctx.Focus.Root(); r != nil && s.focusNode.Parent == nil {
		r.AddChild(s.focusNode)
	}
	if s.focusNode.Focused() && old != root && ctx.Input != nil {
		ctx.Input.ReplaceFocus(root)
	}
}

// buttonSize 返回预览按钮边长（padding 12×2 + 图标尺寸）。
func previewBtnSize(tok imageTokenValues) float32 { return tok.opSize + 24 }

// buildCircleButton 构建圆形操作钮（关闭/切换）：42×42 圆底，hover 加深。
// normal/hover/disabled 为预置可见层，hover/禁用状态切换原地改可见性，
// 不重建槽位。
func (s *previewSession) buildCircleButton(ctx *ui.BuildContext, tok imageTokenValues,
	label, iconName string, disabled bool, onClick func()) *scene.Node {

	btnSize := previewBtnSize(tok)
	btn := scene.Stack()
	btn.SetSize2(btnSize, btnSize)
	cur := scene.CursorPointer
	if disabled {
		cur = scene.CursorNotAllowed
	}
	btn.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cur, Disabled: disabled})
	mkLayer := func(bg, iconColor geom.Color) *scene.Node {
		lay := scene.Stack()
		lay.SetSize2(btnSize, btnSize)
		if bg.A > 0 {
			lay.SetBox(scene.BoxSpec{Fill: scene.Solid(bg), Radius: btnSize / 2})
		}
		lay.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild})
		ic := (&Icon{Name: iconName, Size: tok.opSize, Color: iconColor}).Build(ctx)
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt((btnSize-tok.opSize)/2, (btnSize-tok.opSize)/2))
		lay.Add(ic)
		return lay
	}
	st := &chromeButtonState{node: btn, isOff: disabled}
	st.normal = mkLayer(imageOpBgDefault, geom.RGBA(255, 255, 255))
	st.hover = mkLayer(imageOpBgHoverDefault, geom.RGBA(255, 255, 255))
	st.disabled = mkLayer(geom.Color{}, tok.opDisabled)
	btn.Add(st.normal, st.hover, st.disabled)
	if ctx.Input != nil {
		ctx.Input.Set(btn, input.Handler{
			Enter: func(*input.PointerEvent) {
				if !st.isOff {
					s.setHoverLabel(label)
				}
			},
			Leave: func(*input.PointerEvent) {
				if s.hoverLabel == label {
					s.setHoverLabel("")
				}
			},
			Pointer: func(ev *input.PointerEvent) bool {
				if ev != nil && ev.Down() {
					if !st.isOff && onClick != nil {
						onClick()
					}
					return true
				}
				return false
			},
		})
	}
	s.registerChromeButton(label, st)
	return btn
}

// buildActionButton 构建底部工具条操作钮（无底，仅悬停变字色）。
func (s *previewSession) buildActionButton(ctx *ui.BuildContext, tok imageTokenValues,
	label, iconName string, iconRotate float32, disabled bool, onClick func()) *scene.Node {

	btnSize := previewBtnSize(tok)
	btn := scene.Stack()
	btn.SetSize2(btnSize, btnSize)
	cur := scene.CursorPointer
	if disabled {
		cur = scene.CursorNotAllowed
	}
	btn.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cur, Disabled: disabled})
	mkLayer := func(iconColor geom.Color) *scene.Node {
		lay := scene.Stack()
		lay.SetSize2(btnSize, btnSize)
		lay.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild})
		ic := (&Icon{Name: iconName, Size: tok.opSize, Color: iconColor, Rotate: iconRotate}).Build(ctx)
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt((btnSize-tok.opSize)/2, (btnSize-tok.opSize)/2))
		lay.Add(ic)
		return lay
	}
	st := &chromeButtonState{node: btn, isOff: disabled}
	st.normal = mkLayer(tok.opColor)
	st.hover = mkLayer(tok.opHover)
	st.disabled = mkLayer(tok.opDisabled)
	btn.Add(st.normal, st.hover, st.disabled)
	if ctx.Input != nil {
		ctx.Input.Set(btn, input.Handler{
			Enter: func(*input.PointerEvent) {
				if !st.isOff {
					s.setHoverLabel(label)
				}
			},
			Leave: func(*input.PointerEvent) {
				if s.hoverLabel == label {
					s.setHoverLabel("")
				}
			},
			Pointer: func(ev *input.PointerEvent) bool {
				if ev != nil && ev.Down() {
					if !st.isOff && onClick != nil {
						onClick()
					}
					return true
				}
				return false
			},
		})
	}
	s.registerChromeButton(label, st)
	return btn
}

// buildActions 构建底部工具条（默认 6 钮 / actionsRender / toolbarRender）。
func (s *previewSession) buildActions(ctx *ui.BuildContext, th *theme.Data, tok imageTokenValues,
	cfg *ImagePreview, items []*Image, cur int, item *Image, src image.Image,
	showSwitch bool, total int) *scene.Node {

	scale := s.transform.Scale
	if scale <= 0 {
		scale = 1
	}
	minS, maxS := float32(1), float32(50)
	if cfg != nil {
		minS, maxS = cfg.minScale(), cfg.maxScale()
	}
	zoomOutDisabled := scale <= minS
	zoomInDisabled := scale == maxS

	defaultNode := func() *scene.Node {
		flipY := s.buildActionButton(ctx, tok, "image-flip-y", "swap", 90, false, func() { s.flip(false) })
		flipX := s.buildActionButton(ctx, tok, "image-flip-x", "swap", 0, false, func() { s.flip(true) })
		rotLeft := s.buildActionButton(ctx, tok, "image-rotate-left", "rotate-left", 0, false, func() { s.rotate(-1) })
		rotRight := s.buildActionButton(ctx, tok, "image-rotate-right", "rotate-right", 0, false, func() { s.rotate(1) })
		zOut := s.buildActionButton(ctx, tok, "image-zoom-out", "zoom-out", 0, zoomOutDisabled, func() { s.zoomOut() })
		zIn := s.buildActionButton(ctx, tok, "image-zoom-in", "zoom-in", 0, zoomInDisabled, func() { s.zoomIn() })
		pill := scene.Flex(scene.Horizontal, 12)
		pill.SetPadding(geom.InLTRB(24, 0, 24, 0))
		pill.SetCrossAlign(scene.CrossCenter)
		pill.SetMainAlign(scene.MainStart)
		pill.SetBox(scene.BoxSpec{Fill: scene.Solid(imageOpBgDefault), Radius: 100})
		pill.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-actions", Cursor: scene.CursorDefault})
		pill.Add(flipY, flipX, rotLeft, rotRight, zOut, zIn)
		return pill
	}

	renderer := cfg.actionsRenderer()
	if renderer == nil {
		return defaultNode()
	}

	// 自定义工具栏：原始节点（默认工具条）+ info（icons/actions/transform/...）
	actions := ImageToolbarActions{
		OnActive:      func(offset int) { s.step(offset) },
		OnFlipY:       func() { s.flip(false) },
		OnFlipX:       func() { s.flip(true) },
		OnRotateLeft:  func() { s.rotate(-1) },
		OnRotateRight: func() { s.rotate(1) },
		OnZoomOut:     func() { s.zoomOut() },
		OnZoomIn:      func() { s.zoomIn() },
		OnReset:       func() { s.reset() },
		OnClose:       func() { s.closeFromUI() },
	}
	iconWidget := func(label, icon string, rotate float32, disabled bool, fn func()) ui.Widget {
		return imageWidgetFunc(func(c *ui.BuildContext) *scene.Node {
			return s.buildActionButton(c, tok, label, icon, rotate, disabled, fn)
		})
	}
	icons := ImageToolbarIcons{
		FlipYIcon:       iconWidget("image-action-flip-y", "swap", 90, false, actions.OnFlipY),
		FlipXIcon:       iconWidget("image-action-flip-x", "swap", 0, false, actions.OnFlipX),
		RotateLeftIcon:  iconWidget("image-action-rotate-left", "rotate-left", 0, false, actions.OnRotateLeft),
		RotateRightIcon: iconWidget("image-action-rotate-right", "rotate-right", 0, false, actions.OnRotateRight),
		ZoomOutIcon:     iconWidget("image-action-zoom-out", "zoom-out", 0, zoomOutDisabled, actions.OnZoomOut),
		ZoomInIcon:      iconWidget("image-action-zoom-in", "zoom-in", 0, zoomInDisabled, actions.OnZoomIn),
	}
	if showSwitch && total > 1 {
		prevDisabled := cur <= 0
		nextDisabled := cur >= total-1
		icons.PrevIcon = imageWidgetFunc(func(c *ui.BuildContext) *scene.Node {
			return s.buildCircleButton(c, tok, "image-action-prev", "left", prevDisabled, func() { s.step(-1) })
		})
		icons.NextIcon = imageWidgetFunc(func(c *ui.BuildContext) *scene.Node {
			return s.buildCircleButton(c, tok, "image-action-next", "right", nextDisabled, func() { s.step(1) })
		})
	}
	originalNodeFn := func(c *ui.BuildContext) *scene.Node {
		flipY := s.buildActionButton(c, tok, "image-flip-y", "swap", 90, false, func() { s.flip(false) })
		flipX := s.buildActionButton(c, tok, "image-flip-x", "swap", 0, false, func() { s.flip(true) })
		rotLeft := s.buildActionButton(c, tok, "image-rotate-left", "rotate-left", 0, false, func() { s.rotate(-1) })
		rotRight := s.buildActionButton(c, tok, "image-rotate-right", "rotate-right", 0, false, func() { s.rotate(1) })
		zOut := s.buildActionButton(c, tok, "image-zoom-out", "zoom-out", 0, zoomOutDisabled, func() { s.zoomOut() })
		zIn := s.buildActionButton(c, tok, "image-zoom-in", "zoom-in", 0, zoomInDisabled, func() { s.zoomIn() })
		pill := scene.Flex(scene.Horizontal, 12)
		pill.SetPadding(geom.InLTRB(24, 0, 24, 0))
		pill.SetCrossAlign(scene.CrossCenter)
		pill.SetMainAlign(scene.MainStart)
		pill.SetBox(scene.BoxSpec{Fill: scene.Solid(imageOpBgDefault), Radius: 100})
		pill.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-actions", Cursor: scene.CursorDefault})
		pill.Add(flipY, flipX, rotLeft, rotRight, zOut, zIn)
		return pill
	}
	original := imageWidgetFunc(originalNodeFn)
	info := ImageToolbarInfo{
		Icons:     icons,
		Actions:   actions,
		Transform: s.transform,
		Current:   cur,
		Total:     total,
		Image:     s.imageInfo(item, src),
	}
	w := renderer(original, info)
	if w == nil {
		return nil
	}
	return buildChild(ctx, w)
}

// buildContent 构建全视口预览内容。
// syncViewport 视口变化（窗口最大化/调整大小）时同步浮层尺寸与内容：
// 更新 Entry.Size 重新居中定位，并重建内容按新视口铺满遮罩/按钮/footer。
func (s *previewSession) syncViewport() {
	if s == nil || s.handle == 0 || s.showCtx == nil || s.showCtx.Overlay == nil || s.resizing {
		return
	}
	vr := s.showCtx.Overlay.ViewportRect()
	if vr.IsEmpty() || vr.W() <= 0 || vr.H() <= 0 {
		return
	}
	w, h := vr.W(), vr.H()
	if s.vp.W() == w && s.vp.H() == h {
		return
	}
	s.resizing = true
	defer func() { s.resizing = false }()
	s.vp = geom.RectXYWH(0, 0, w, h)
	ov := s.showCtx.Overlay
	ov.SetSize(s.handle, geom.Size{W: w, H: h})
	ov.Refresh(s.handle)
}

func (s *previewSession) buildContent(ctx *ui.BuildContext, vp geom.Rect) *scene.Node {
	s.panelCtx = ctx
	s.vp = vp
	s.rootOrigin = geom.Pt(0, 0)
	s.bodyCtx = nil
	s.chromeCtx = nil
	// 根槽重建（打开/视口变化/主题/全量 Refresh）时换键：背景模糊缓存
	// 失效重算；body/chrome 局部刷新沿用同一键命中缓存。
	s.blurKey = nextPreviewBlurKey()
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(s, s.syncViewport)
	}
	cfg := s.cfg()

	root := scene.Stack()
	root.SetSize2(vp.W(), vp.H())

	maskEnabled := cfg.maskEnabled()
	maskClosable := cfg.maskClosable()
	if maskEnabled {
		mask := scene.Box(scene.BoxSpec{Fill: scene.Solid(imageMaskDefault)})
		mask.SetSize2(vp.W(), vp.H())
		if cfg != nil && cfg.Mask != nil && cfg.Mask.Blur {
			mask.SetBackdropBlurCached(4, s.blurKey) // antd .ant-image-preview-mask-blur backdrop-filter: blur(4px)
		}
		mask.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-preview-mask"})
		if ctx.Input != nil {
			ctx.Input.Set(mask, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if ev != nil && ev.Down() && maskClosable {
					s.closeFromUI()
				}
				return true
			}})
		}
		root.Add(mask)
	}

	bodyNode := ctx.Build(previewBodyWidget{s: s, epoch: s.blurKey})
	if bodyNode != nil {
		bodyNode.SetPositionKeepSize(true)
		bodyNode.SetStackPosition(geom.Pt(0, 0))
		root.Add(bodyNode)
	}
	chromeNode := ctx.Build(previewChromeWidget{s: s, epoch: s.blurKey})
	if chromeNode != nil {
		chromeNode.SetPositionKeepSize(true)
		chromeNode.SetStackPosition(geom.Pt(0, 0))
		root.Add(chromeNode)
	}

	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-preview", Cursor: scene.CursorDefault})
	if ctx.Input != nil {
		ctx.Input.Set(root, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool { return true },
			Key:     s.onRootKey,
		})
	}
	s.attachPreviewFocus(ctx, root)
	s.rootNode = root
	return root
}

type previewBodyWidget struct {
	s     *previewSession
	epoch uint64
}

func (w previewBodyWidget) Build(ctx *ui.BuildContext) *scene.Node {
	w.s.bodyCtx = ctx
	return w.s.buildBody(ctx, w.s.vp)
}

type previewChromeWidget struct {
	s     *previewSession
	epoch uint64
}

func (w previewChromeWidget) Build(ctx *ui.BuildContext) *scene.Node {
	w.s.chromeCtx = ctx
	return w.s.buildChrome(ctx, w.s.vp)
}

// buildBody 构建预览图主体（独立子槽位：变换/切图只重建这一部分，
// 静态遮罩与其背景模糊缓存不被重建）。
func (s *previewSession) buildBody(ctx *ui.BuildContext, vp geom.Rect) *scene.Node {
	cfg := s.cfg()
	items := s.items()
	n := len(items)
	cur := s.currentIndex()
	var item *Image
	if n > 0 {
		item = items[cur]
	}
	var src image.Image
	if item != nil {
		src = imagePreviewSrc(item)
	}
	fallback := s.owner.previewFallback()
	if fallback == nil && item != nil {
		fallback = item.Fallback
	}
	refSrc := src
	if refSrc == nil {
		refSrc = fallback
	}
	ref := s.imageRef(item, refSrc)

	natW, natH := float32(200), float32(150)
	if refSrc != nil {
		b := refSrc.Bounds()
		natW, natH = float32(b.Dx()), float32(b.Dy())
		if natW <= 0 || natH <= 0 {
			natW, natH = 200, 150
		}
	} else if item != nil {
		natW, natH = item.displayDimensions(nil)
	}
	maxW := vp.W()
	maxH := vp.H() * 0.7
	fit := float32(1)
	if natW > 0 && maxW > 0 && natW > maxW {
		fit = maxW / natW
	}
	if natH > 0 && maxH > 0 && natH > maxH {
		if f := maxH / natH; f < fit {
			fit = f
		}
	}
	drawW, drawH := natW*fit, natH*fit
	baseX := (vp.W() - drawW) / 2
	baseY := (vp.H() - drawH) / 2
	s.drawW, s.drawH, s.baseX, s.baseY = drawW, drawH, baseX, baseY
	if s.transform.Scale <= 0 {
		s.transform.Scale = 1
	}

	body := scene.Stack()
	body.SetSize2(vp.W(), vp.H())
	body.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: "image-preview-body"})

	imgNode := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		if ref != nil {
			cv.DrawImage(ref, geom.RectXYWH(0, 0, sz.W, sz.H), render.ImageBilinear)
		}
	}).SetSize2(drawW, drawH)
	imgNode.SetPositionKeepSize(true)
	imgNode.SetStackPosition(geom.Pt(baseX, baseY))
	imgNode.SetTransform(imageTransformMatrix(s.transform))
	movable := cfg.movable()
	imgCursor := scene.CursorDefault
	if movable {
		imgCursor = scene.CursorMove
	}
	imgNode.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-preview-img", Cursor: imgCursor})
	s.imgNode = imgNode
	s.customImage = false

	var bodyChild *scene.Node
	if cfg != nil && cfg.ImageRender != nil {
		info := ImageRenderInfo{Transform: s.transform, Image: s.imageInfo(item, src), Current: cur}
		if !s.owner.isGroupPreview() {
			info.Current = 0
		}
		original := nodeAsWidget(imgNode)
		if w := cfg.ImageRender(original, info); w != nil {
			cn := ctx.Build(w)
			if cn == imgNode {
				bodyChild = imgNode
			} else if cn != nil {
				s.customImage = true
				wrap := scene.Flex(scene.Horizontal, 0)
				wrap.SetSize2(vp.W(), vp.H())
				wrap.SetMainAlign(scene.MainCenter)
				wrap.SetCrossAlign(scene.CrossCenter)
				wrap.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild})
				wrap.Add(cn)
				bodyChild = wrap
			} else {
				s.customImage = true
			}
		} else {
			s.customImage = true
		}
	} else {
		bodyChild = imgNode
	}
	if bodyChild != nil {
		body.Add(bodyChild)
	}
	if ctx.Input != nil && (bodyChild == imgNode || (bodyChild != nil && nodeContains(bodyChild, imgNode))) {
		ctx.Input.Set(imgNode, input.Handler{
			Pointer: s.onImagePointer,
			Wheel:   s.onImageWheel,
		})
	}
	return body
}

// buildChrome 构建关闭/切换按钮、footer 工具条与进度（独立子槽位：
// hover/缩放状态变化只重建这一部分，不触发整屏遮罩重绘）。
func (s *previewSession) buildChrome(ctx *ui.BuildContext, vp geom.Rect) *scene.Node {
	th := ctx.ThemeOr()
	cfg := s.cfg()
	items := s.items()
	n := len(items)
	cur := s.currentIndex()
	var item *Image
	if n > 0 {
		item = items[cur]
	}
	tok := resolveImageTokens(s.owner.previewTokens())
	var src image.Image
	if item != nil {
		src = imagePreviewSrc(item)
	}

	chrome := scene.Stack()
	chrome.SetSize2(vp.W(), vp.H())
	chrome.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: "image-preview-chrome"})
	s.chromeButtons = make(map[string]*chromeButtonState, 8)

	btnSize := previewBtnSize(tok)
	if cfg == nil || !cfg.HideClose {
		closeName := "close"
		if cfg != nil && cfg.CloseIcon != "" {
			closeName = cfg.CloseIcon
		}
		closeBtn := s.buildCircleButton(ctx, tok, "image-close", closeName, false, func() { s.closeFromUI() })
		closeBtn.SetPositionKeepSize(true)
		closeBtn.SetStackPosition(geom.Pt(vp.W()-12-btnSize, 12))
		chrome.Add(closeBtn)
	}

	showSwitch := s.owner.isGroupPreview() && n > 1
	if showSwitch {
		prevDisabled := cur <= 0
		nextDisabled := cur >= n-1
		prev := s.buildCircleButton(ctx, tok, "image-prev", "left", prevDisabled, func() { s.step(-1) })
		prev.SetPositionKeepSize(true)
		prev.SetStackPosition(geom.Pt(12, (vp.H()-btnSize)/2))
		chrome.Add(prev)
		next := s.buildCircleButton(ctx, tok, "image-next", "right", nextDisabled, func() { s.step(1) })
		next.SetPositionKeepSize(true)
		next.SetStackPosition(geom.Pt(vp.W()-12-btnSize, (vp.H()-btnSize)/2))
		chrome.Add(next)
	}

	// footer（组才显示进度文本；单图仅工具条）。
	var progressNode *scene.Node
	if s.owner.isGroupPreview() && n >= 1 {
		txt := fmt.Sprintf("%d / %d", cur+1, n)
		if cfg != nil && cfg.CountRender != nil {
			txt = cfg.CountRender(cur+1, n)
		}
		progressNode = imageTextNode(txt, ui.FontOf(th, th.Font.SizeBase), tok.opColor, "image-progress")
	}
	actionsNode := s.buildActions(ctx, th, tok, cfg, items, cur, item, src, showSwitch, n)
	if progressNode != nil || actionsNode != nil {
		pw, ph := float32(0), float32(0)
		if progressNode != nil {
			progressNode.Layout(scene.LooseConstraints(geom.Sz(vp.W(), vp.H())))
			pw, ph = progressNode.Size().W, progressNode.Size().H
		}
		aw, ah := float32(0), float32(0)
		if actionsNode != nil {
			if actionsNode.Size().W <= 0 || actionsNode.Size().H <= 0 {
				actionsNode.Layout(scene.LooseConstraints(geom.Sz(vp.W(), vp.H())))
			}
			aw, ah = actionsNode.Size().W, actionsNode.Size().H
		}
		fw := aw
		if pw > fw {
			fw = pw
		}
		fh := ah
		if progressNode != nil && actionsNode != nil {
			fh = ph + 16 + ah
		} else if progressNode != nil {
			fh = ph
		}
		footer := scene.Flex(scene.Vertical, 16)
		footer.SetSize2(fw, fh)
		footer.SetMainAlign(scene.MainStart)
		footer.SetCrossAlign(scene.CrossCenter)
		footer.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-preview-footer", Cursor: scene.CursorDefault})
		if progressNode != nil {
			footer.Add(progressNode)
		}
		if actionsNode != nil {
			footer.Add(actionsNode)
		}
		footer.SetPositionKeepSize(true)
		footer.SetStackPosition(geom.Pt((vp.W()-fw)/2, vp.H()-32-fh))
		chrome.Add(footer)
	}
	return chrome
}

// nodeContains 报告 target 是否在 root 子树内（含 root 自身）。
func nodeContains(root, target *scene.Node) bool {
	if root == nil || target == nil {
		return false
	}
	for n := target; n != nil; n = n.Parent() {
		if n == root {
			return true
		}
	}
	return false
}
