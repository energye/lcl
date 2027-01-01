package widgets

// ── Image 图片（antd 6.7.5 对齐）────────────────────────────────────
//
// 基准：antd 6.7.5 components/image/{index.tsx,PreviewGroup.tsx,Progress.tsx,
// hooks/*,style/*} + @rc-component/image@1.10.1；UMD 实测见
// .cache/antd-image/umd/out.json 与 wg/tasks/image-antd-parity/plan.md。
//
// 结构：Image（缩略图 + hover cover + progress/placeholder 占位 + 预览）
// 与 ImageGroup（antd Image.PreviewGroup）共用 previewSession（image_preview.go）。
// 真实位图：Src 为宿主注入 image.Image；wg 不做网络/文件 IO，render 包提供
// DecodeImage/LoadImageFile 供宿主解码真实 PNG/JPEG/GIF。

import (
	"image"
	"math"
	"reflect"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ImageCoverPlacement 是自定义 cover 遮罩位置（antd CoverConfig.placement）。
type ImageCoverPlacement uint8

const (
	// ImageCoverCenter 居中全铺（默认）。
	ImageCoverCenter ImageCoverPlacement = iota
	// ImageCoverTop 顶部条（高度随内容）。
	ImageCoverTop
	// ImageCoverBottom 底部条（高度随内容）。
	ImageCoverBottom
)

// ImageTransform 是预览图变换状态（antd TransformType）。
type ImageTransform struct {
	X      float32
	Y      float32
	Rotate float32 // 角度（顺时针）
	Scale  float32
	FlipX  bool
	FlipY  bool
}

// ImageTransformAction 是变换动作（antd TransformAction）。
type ImageTransformAction string

const (
	ImageActionFlipY       ImageTransformAction = "flipY"
	ImageActionFlipX       ImageTransformAction = "flipX"
	ImageActionRotateLeft  ImageTransformAction = "rotateLeft"
	ImageActionRotateRight ImageTransformAction = "rotateRight"
	ImageActionZoomIn      ImageTransformAction = "zoomIn"
	ImageActionZoomOut     ImageTransformAction = "zoomOut"
	ImageActionClose       ImageTransformAction = "close"
	ImageActionPrev        ImageTransformAction = "prev"
	ImageActionNext        ImageTransformAction = "next"
	ImageActionWheel       ImageTransformAction = "wheel"
	ImageActionDoubleClick ImageTransformAction = "doubleClick"
	ImageActionMove        ImageTransformAction = "move"
	ImageActionDragRebound ImageTransformAction = "dragRebound"
	ImageActionTouchZoom   ImageTransformAction = "touchZoom"
	ImageActionReset       ImageTransformAction = "reset"
)

// ImageMask 是预览遮罩配置（antd PreviewType.mask）。
type ImageMask struct {
	// Enabled 是否显示遮罩（nil = true；等价 mask={enabled}）。
	Enabled *bool
	// Blur 背景模糊（antd mask.blur → CSS backdrop-filter: blur(4px)；
	// 经引擎 OpBackdropBlur 对遮罩下的已绘制背景做高斯模糊）。
	Blur bool
	// Closable 点击遮罩是否关闭预览（nil = true；等价 mask={closable}）。
	Closable *bool
}

func (m *ImageMask) enabled() bool {
	if m == nil || m.Enabled == nil {
		return true
	}
	return *m.Enabled
}

func (m *ImageMask) closable() bool {
	if m == nil || m.Closable == nil {
		return true
	}
	return *m.Closable
}

// ImageProgressConfig 是进度占位配置（antd ImageProgressConfig）。
type ImageProgressConfig struct {
	// Percent 进度值（nil = 仅水墨动画，无进度条/百分比）。
	Percent *float32
	// Render 自定义进度内容（antd render(progress, percent)）：progress 是
	// 默认进度条 Widget（无 percent 时为 nil）；返回 nil 表示无内容。
	Render func(progress ui.Widget, percent int) ui.Widget
}

// ImagePlaceholder 是占位配置（antd PlaceholderType）：
//   - Progress 非 nil：{ progress: boolean | ImageProgressConfig } 形态，
//     恒渲染进度占位（Progress=&ImageProgressConfig{} 等价 progress:true）；
//   - Node 非 nil：自定义占位节点形态（等价 ReactNode）。
type ImagePlaceholder struct {
	Node     ui.Widget
	Progress *ImageProgressConfig
}

// ImageInfo 是预览图信息（antd ImgInfo）。
type ImageInfo struct {
	Src    image.Image
	Alt    string
	Width  float32
	Height float32
}

// ImageToolbarIcons 是自定义工具栏可用的默认图标/按钮 Widget。
type ImageToolbarIcons struct {
	PrevIcon        ui.Widget
	NextIcon        ui.Widget
	FlipYIcon       ui.Widget
	FlipXIcon       ui.Widget
	RotateLeftIcon  ui.Widget
	RotateRightIcon ui.Widget
	ZoomOutIcon     ui.Widget
	ZoomInIcon      ui.Widget
}

// ImageToolbarActions 是自定义工具栏可调用的动作（antd ToolbarRenderInfoType.actions）。
type ImageToolbarActions struct {
	OnActive      func(offset int)
	OnFlipY       func()
	OnFlipX       func()
	OnRotateLeft  func()
	OnRotateRight func()
	OnZoomOut     func()
	OnZoomIn      func()
	OnReset       func()
	OnClose       func()
}

// ImageToolbarInfo 是 actionsRender/toolbarRender 的第二个参数
// （antd ToolbarRenderInfoType）。
type ImageToolbarInfo struct {
	Icons     ImageToolbarIcons
	Actions   ImageToolbarActions
	Transform ImageTransform
	Current   int // 0-based 当前索引（单图为 0）
	Total     int
	Image     ImageInfo
}

// ImageRenderInfo 是 imageRender 的第二个参数。
type ImageRenderInfo struct {
	Transform ImageTransform
	Image     ImageInfo
	Current   int // 0-based；单图为 0
}

// ImagePreview 是预览配置（antd PreviewType / PreviewGroupType 并集）。
// 单图与 ImageGroup 共用：current/onChange/countRender/onOpenChange 的
// current 对单图恒为 0。
type ImagePreview struct {
	// Open 受控打开状态（antd preview.open）；nil = 非受控。
	Open *bool
	// Visible 已弃用别名（antd preview.visible）；Open 为空时生效。
	Visible *bool
	// OnOpenChange 打开状态变化回调（antd onOpenChange）。
	OnOpenChange func(open bool, current int)
	// OnVisibleChange 已弃用别名（antd onVisibleChange）。
	OnVisibleChange func(visible, prevVisible bool, current int)
	// Current 受控当前图索引（antd PreviewGroupType.current）；nil = 非受控。
	Current *int
	// OnChange 切图回调（antd PreviewGroupType.onChange）。
	OnChange func(current, prev int)
	// CountRender 自定义计数文本（antd countRender(current,total)，current 为 1-based）。
	CountRender func(current, total int) string
	// CloseIcon 自定义关闭图标名（默认 "close"）。
	CloseIcon string
	// HideClose 隐藏关闭按钮（antd closeIcon={false}|null）。
	HideClose bool
	// Cover 自定义缩略图遮罩内容（antd preview.cover ReactNode/coverNode）。
	Cover ui.Widget
	// CoverPlacement 自定义遮罩位置（默认 center）。
	CoverPlacement ImageCoverPlacement
	// HideCover 隐藏缩略图遮罩（antd cover={false}）。
	HideCover bool
	// ActionsRender 自定义工具栏渲染（antd actionsRender）。
	ActionsRender func(original ui.Widget, info ImageToolbarInfo) ui.Widget
	// ToolbarRender 已弃用别名（antd toolbarRender）；ActionsRender 为空时生效。
	ToolbarRender func(original ui.Widget, info ImageToolbarInfo) ui.Widget
	// ImageRender 自定义预览内容（antd imageRender）。
	ImageRender func(original ui.Widget, info ImageRenderInfo) ui.Widget
	// Mask 预览遮罩配置（antd mask，nil = enabled+closable）。
	Mask *ImageMask
	// FocusTrap 预览打开时是否捕获焦点（nil = true）。
	FocusTrap *bool
	// MinScale/MaxScale 缩放范围（0 = 默认 1/50）。
	MinScale float32
	MaxScale float32
	// ScaleStep 每步放大倍率增量（0 = 默认 0.5，即 1 + step 倍）。
	ScaleStep float32
	// Movable 预览图大于视口时是否可拖拽（nil = true）。
	Movable *bool
	// Wheel 是否启用滚轮缩放（nil = true）。
	Wheel *bool
	// OnTransform 变换变化回调。
	OnTransform func(transform ImageTransform, action ImageTransformAction)
}

func (p *ImagePreview) focusTrap() bool {
	if p == nil || p.FocusTrap == nil {
		return true
	}
	return *p.FocusTrap
}

func (p *ImagePreview) movable() bool {
	if p == nil || p.Movable == nil {
		return true
	}
	return *p.Movable
}

func (p *ImagePreview) wheel() bool {
	if p == nil || p.Wheel == nil {
		return true
	}
	return *p.Wheel
}

func (p *ImagePreview) scaleStep() float32 {
	if p == nil || p.ScaleStep <= 0 {
		return 0.5
	}
	return p.ScaleStep
}

func (p *ImagePreview) minScale() float32 {
	if p == nil || p.MinScale <= 0 {
		return 1
	}
	return p.MinScale
}

func (p *ImagePreview) maxScale() float32 {
	if p == nil || p.MaxScale <= 0 {
		return 50
	}
	return p.MaxScale
}

// desiredOpen 返回受控打开目标（Open 优先，其次 Visible）。
func (p *ImagePreview) desiredOpen() (bool, bool) {
	if p == nil {
		return false, false
	}
	if p.Open != nil {
		return *p.Open, true
	}
	if p.Visible != nil {
		return *p.Visible, true
	}
	return false, false
}

// ImageTokens 是 Image 组件级 token（antd ComponentToken 子集）。
// zIndexPopup 由 wg 层带 BandModal 决定（无逐浮层数值，同 Drawer 先例）。
type ImageTokens struct {
	// PreviewOperationSize 预览操作图标尺寸（默认 18 = fontSizeIcon*1.5）。
	PreviewOperationSize float32
	// PreviewOperationColor 预览操作图标/文字色（默认 white .65）。
	PreviewOperationColor geom.Color
	// PreviewOperationHoverColor 悬停色（默认 white .85）。
	PreviewOperationHoverColor geom.Color
	// PreviewOperationColorDisabled 禁用色（默认 white .25）。
	PreviewOperationColorDisabled geom.Color
	// ProgressAnimationDuration 占位水墨动画基础时长（默认 3s）。
	ProgressAnimationDuration time.Duration
}

// 默认预览操作色（antd 6.7.5 prepareComponentToken 实测）。
var (
	imageOpColorDefault    = geom.RGBAa(255, 255, 255, 166) // rgba(255,255,255,.65)
	imageOpHoverDefault    = geom.RGBAa(255, 255, 255, 217) // rgba(255,255,255,.85)
	imageOpDisabledDefault = geom.RGBAa(255, 255, 255, 64)  // rgba(255,255,255,.25)
	imageOpBgDefault       = geom.RGBAa(0, 0, 0, 26)        // rgba(0,0,0,.1)
	imageOpBgHoverDefault  = geom.RGBAa(0, 0, 0, 51)        // rgba(0,0,0,.2)
	imageCoverScrimDefault = geom.RGBAa(0, 0, 0, 77)        // rgba(0,0,0,.3)
	imageMaskDefault       = geom.RGBAa(0, 0, 0, 115)       // rgba(0,0,0,.45)
)

type imageTokenValues struct {
	opSize     float32
	opColor    geom.Color
	opHover    geom.Color
	opDisabled geom.Color
	animDur    time.Duration
}

func resolveImageTokens(t *ImageTokens) imageTokenValues {
	out := imageTokenValues{
		opSize:     18,
		opColor:    imageOpColorDefault,
		opHover:    imageOpHoverDefault,
		opDisabled: imageOpDisabledDefault,
		animDur:    3 * time.Second,
	}
	if t == nil {
		return out
	}
	if t.PreviewOperationSize > 0 {
		out.opSize = t.PreviewOperationSize
	}
	if t.PreviewOperationColor != (geom.Color{}) {
		out.opColor = t.PreviewOperationColor
	}
	if t.PreviewOperationHoverColor != (geom.Color{}) {
		out.opHover = t.PreviewOperationHoverColor
	}
	if t.PreviewOperationColorDisabled != (geom.Color{}) {
		out.opDisabled = t.PreviewOperationColorDisabled
	}
	if t.ProgressAnimationDuration > 0 {
		out.animDur = t.ProgressAnimationDuration
	}
	return out
}

// Image 是图片组件（antd Image）。
type Image struct {
	controlBase
	// Src 位图源（nil = 加载失败）。
	Src image.Image
	// Fallback 加载失败容错图（antd fallback；Src 无效时显示）。
	Fallback image.Image
	// PreviewSrc 自定义预览图（antd preview.src；nil 复用 Src）。
	PreviewSrc image.Image
	// Alt 图像描述（antd alt）。
	Alt string
	// Width/Height 显示尺寸（0 = 按位图自然尺寸/比例推算）。
	Width  float32
	Height float32
	// Radius 圆角（wg 扩展；antd 默认无圆角，零值 0）。
	Radius float32
	// NoPreview 禁用预览（antd preview={false}）。
	NoPreview bool
	// Preview 预览配置（nil = 默认启用）；NoPreview 优先。
	Preview *ImagePreview
	// Placeholder 占位配置（antd placeholder）。
	Placeholder *ImagePlaceholder
	// Loading 加载态（wg 扩展：宿主注入已解码位图时表达加载中；
	// 配合 Placeholder.Node 在 Src 非 nil 时显示占位遮罩）。
	Loading bool
	// OnError 加载错误回调（antd onError；Src 为 nil 时每次进入错误态触发一次）。
	OnError func()
	// Tokens 组件级 token（antd ComponentToken）。
	Tokens *ImageTokens
	// HitLabel 自定义缩略图命中标签（wg 扩展；空 = "image"）。
	HitLabel string

	showCtx      *ui.BuildContext
	sess         *previewSession
	errNotified  bool
	thumbRefSrc  image.Image
	thumbRef     *render.ImageRef
	thumbRefW    int
	thumbRefH    int
	thumbRefFull bool
}

// NewImage 创建图片组件（默认预览开启；Src=nil 为加载失败态）。
func NewImage(src image.Image, w, h float32) *Image {
	return &Image{Src: src, Width: w, Height: h}
}

func (im *Image) hitBase() string {
	if im.HitLabel != "" {
		return im.HitLabel
	}
	return "image"
}

// Build 实现 ui.Widget。
func (im *Image) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(im)
	th := ctx.ThemeOr()
	im.showCtx = ctx

	// 受控预览（preview.open / visible）在布局落定后同步浮层。
	if im.Preview != nil {
		if _, controlled := im.Preview.desiredOpen(); controlled && ctx.AfterLayout != nil {
			ctx.AfterLayout(im, im.syncControlledOpen)
		}
	}

	// 1) { progress: ... } 恒渲染进度占位（与 src 无关）。
	if im.Placeholder != nil && im.Placeholder.Progress != nil {
		w, h := im.displayDimensions(nil)
		node := im.buildProgressWrapper(ctx, th, w, h, nil, im.Placeholder.Progress)
		node.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: im.hitBase(), Cursor: scene.CursorDefault})
		return node
	}
	// 2) 自定义占位节点 + 无 src → 进度占位壳 + 自定义内容。
	if im.Placeholder != nil && im.Placeholder.Node != nil && im.Src == nil {
		w, h := im.displayDimensions(nil)
		node := im.buildProgressWrapper(ctx, th, w, h, im.Placeholder.Node, nil)
		node.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: im.hitBase(), Cursor: scene.CursorDefault})
		return node
	}

	// 3) 普通图 / fallback / broken / 加载中自定义占位遮罩。
	if im.Src == nil {
		im.noteError(ctx)
	}
	displaySrc := im.Src
	if displaySrc == nil {
		displaySrc = im.Fallback
	}
	return im.buildThumbNode(ctx, th, !im.NoPreview, im.hitBase(), nil)
}

// noteError 进入错误态时触发 OnError 一次。
func (im *Image) noteError(ctx *ui.BuildContext) {
	if im.Src != nil {
		im.errNotified = false
		return
	}
	if im.OnError != nil && !im.errNotified {
		im.errNotified = true
		fn := im.OnError
		uiPost(ctx, fn)
	}
}

// displayDimensions 计算缩略图显示尺寸（antd：width/height 显式优先，
// 单边按位图比例，均无则自然尺寸；无位图且无显式尺寸时按 200×150 兜底）。
func (im *Image) displayDimensions(src image.Image) (float32, float32) {
	var natW, natH float32
	if src != nil {
		b := src.Bounds()
		natW, natH = float32(b.Dx()), float32(b.Dy())
	}
	w, h := im.Width, im.Height
	switch {
	case w > 0 && h > 0:
	case w > 0 && natW > 0 && natH > 0:
		h = w * natH / natW
	case h > 0 && natW > 0 && natH > 0:
		w = h * natW / natH
	case w > 0:
		h = 150
	case h > 0:
		w = 200
	case natW > 0 && natH > 0:
		w, h = natW, natH
	default:
		w, h = 200, 150
	}
	return w, h
}

// sameImage 判断两个 image.Image 是否同一值（动态类型可比较时）。
func sameImage(a, b image.Image) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb || !ta.Comparable() {
		return false
	}
	return a == b
}

// thumbImageRef 取缩略图位图缓存（避免每次重建逐像素转换）。
//
// 源分辨率远超显示尺寸时按显示物理像素缓存降采样 ImageRef（4K 缩略图
// 从 ~33MB 降到百 KB 级，且不再为缩略图转换全图）；源与显示尺寸接近时
// 复用 render 共享全分辨率引用，保持与历史一致的像素输出。
func (im *Image) thumbImageRef(ctx *ui.BuildContext, src image.Image, w, h float32) *render.ImageRef {
	if src == nil {
		return nil
	}
	scale := float32(1)
	if ctx != nil && ctx.Media.Scale > 0 {
		scale = ctx.Media.Scale
	}
	tw := int(math.Ceil(float64(w * scale)))
	th := int(math.Ceil(float64(h * scale)))
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	if im.thumbRef != nil && sameImage(im.thumbRefSrc, src) {
		if im.thumbRefFull || (im.thumbRefW == tw && im.thumbRefH == th) {
			return im.thumbRef
		}
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw > 0 && sh > 0 && (sw > tw*3 || sh > th*3) {
		if ref := render.SharedDownscaleImage(src, tw, th); ref != nil {
			im.thumbRef, im.thumbRefSrc = ref, src
			im.thumbRefW, im.thumbRefH, im.thumbRefFull = tw, th, false
			return ref
		}
	}
	im.thumbRef = render.SharedImageFrom(src)
	im.thumbRefSrc = src
	im.thumbRefW, im.thumbRefH, im.thumbRefFull = 0, 0, true
	return im.thumbRef
}

// cachedThumbRef 返回可复用于预览的全分辨率引用（降采样缩略图不参与，
// 避免预览清晰度下降；预览按需取共享全图引用并在关闭时释放）。
func (im *Image) cachedThumbRef(src image.Image) *render.ImageRef {
	if im == nil || src == nil || im.thumbRef == nil || !im.thumbRefFull {
		return nil
	}
	if sameImage(im.thumbRefSrc, src) {
		return im.thumbRef
	}
	return nil
}

// previewConfig/previewItems/... 实现 previewOwner（供 previewSession 使用）。
func (im *Image) previewConfig() *ImagePreview { return im.Preview }
func (im *Image) previewItems() []*Image       { return []*Image{im} }
func (im *Image) previewTokens() *ImageTokens  { return im.Tokens }
func (im *Image) previewFallback() image.Image {
	return im.Fallback
}
func (im *Image) isGroupPreview() bool { return false }

func imagePreviewSrc(im *Image) image.Image {
	if im == nil {
		return nil
	}
	if im.PreviewSrc != nil {
		return im.PreviewSrc
	}
	return im.Src
}

// togglePreview 点击缩略图切换预览（打开/关闭）。
func (im *Image) togglePreview(ctx *ui.BuildContext) {
	if im.NoPreview {
		return
	}
	s := im.ensureSession()
	if s.isOpen() {
		s.closeFromUI()
		return
	}
	s.show(ctx, 0, true)
}

// buildThumbNode 构建缩略图根节点（Image 与 ImageGroup 共用）。
// groupTap 非 nil 时由 ImageGroup 接管点击（打开组预览）；hitLabel 是根锚标签。
func (im *Image) buildThumbNode(ctx *ui.BuildContext, th *theme.Data, canPreview bool, hitLabel string, groupTap func()) *scene.Node {
	displaySrc := im.Src
	if displaySrc == nil {
		displaySrc = im.Fallback
	}
	w, h := im.displayDimensions(displaySrc)
	root := scene.Stack()
	root.SetSize2(w, h)

	ref := im.thumbImageRef(ctx, displaySrc, w, h)

	if ref != nil {
		r := im.Radius
		imgNode := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			cv.Save()
			if r > 0 {
				cv.ClipRRect(geom.RectXYWH(0, 0, sz.W, sz.H), r)
			}
			cv.DrawImage(ref, geom.RectXYWH(0, 0, sz.W, sz.H), render.ImageBilinear)
			cv.Restore()
		}).SetSize2(w, h)
		root.Add(imgNode)
	} else {
		// 加载失败且无 fallback：浏览器 broken img 的 wg 中性等价
		// （灰底 + alt 文本或图片图标；官方容错路径走 Fallback）。
		broken := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceSunken)})
		broken.SetSize2(w, h)
		broken.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: im.hitBase() + "-broken"})
		if im.Alt != "" {
			lay := text.LayoutText(im.Alt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
			tv := scene.Text(scene.TextSpec{Src: im.Alt, Layout: lay, Color: th.Color.TextFaint,
				MaxWidth: lay.Size.W, LayoutFont: ui.FontOf(th, th.Font.SizeBase), LayoutW: lay.Size.W})
			tv.SetPositionKeepSize(true)
			tv.SetStackPosition(geom.Pt((w-lay.Size.W)/2, (h-lay.Size.H)/2))
			broken.Add(tv)
		} else {
			ic := (&Icon{Name: "picture", Size: 24, Color: th.Color.TextFaint}).Build(ctx)
			ic.SetPositionKeepSize(true)
			ic.SetStackPosition(geom.Pt((w-24)/2, (h-24)/2))
			broken.Add(ic)
		}
		root.Add(broken)
	}

	// 加载中自定义占位遮罩（antd .ant-image-placeholder：绝对覆盖层）。
	if im.Loading && im.Placeholder != nil && im.Placeholder.Node != nil && im.Src != nil {
		overlay := scene.Flex(scene.Horizontal, 0)
		overlay.SetSize2(w, h)
		overlay.SetMainAlign(scene.MainCenter)
		overlay.SetCrossAlign(scene.CrossCenter)
		if ch := buildChild(ctx, im.Placeholder.Node); ch != nil {
			overlay.Add(ch)
		}
		overlay.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: im.hitBase() + "-placeholder"})
		root.Add(overlay)
	}

	// hover cover（antd cover !== false && canPreview；默认空蒙层）。
	var cfg *ImagePreview
	if im.Preview != nil {
		cfg = im.Preview
	}
	hideCover := cfg != nil && cfg.HideCover
	coverVisible := canPreview && !hideCover
	coverCursor := scene.CursorDefault
	if coverVisible {
		coverCursor = scene.CursorPointer
	}
	if coverVisible {
		var coverWidget ui.Widget
		placement := ImageCoverCenter
		if cfg != nil {
			coverWidget = cfg.Cover
			placement = cfg.CoverPlacement
		}
		cover := im.buildCoverNode(ctx, w, h, coverWidget, placement, im.hitBase()+"-cover")
		if im.hover {
			cover.SetOpacity(1)
		} else {
			cover.SetOpacity(0)
		}
		root.Add(cover)
	}

	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: coverCursor})

	hd := input.Handler{}
	if canPreview {
		action := groupTap
		if action == nil {
			action = func() { im.togglePreview(ctx) }
		}
		hd = im.tapHandler(ctx, false, action)
	}
	im.attach(ctx, root, hd, false)
	return root
}

// buildCoverNode 构建缩略图 cover 遮罩节点（背景 rgba(0,0,0,.3) + 自定义内容）。
func (im *Image) buildCoverNode(ctx *ui.BuildContext, w, h float32, cover ui.Widget, placement ImageCoverPlacement, coverLabel string) *scene.Node {
	fill := scene.BoxSpec{Fill: scene.Solid(imageCoverScrimDefault)}
	switch placement {
	case ImageCoverTop, ImageCoverBottom:
		bar := scene.Flex(scene.Horizontal, 0)
		bar.SetWidth(w)
		bar.SetMainAlign(scene.MainCenter)
		bar.SetCrossAlign(scene.CrossCenter)
		bar.SetBox(fill)
		bar.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: coverLabel})
		if ch := buildChild(ctx, cover); ch != nil {
			bar.Add(ch)
		}
		outer := scene.Flex(scene.Vertical, 0)
		outer.SetSize2(w, h)
		outer.SetCrossAlign(scene.CrossCenter)
		if placement == ImageCoverTop {
			outer.SetMainAlign(scene.MainStart)
		} else {
			outer.SetMainAlign(scene.MainEnd)
		}
		outer.Add(bar)
		return outer
	default:
		box := scene.Flex(scene.Horizontal, 0)
		box.SetSize2(w, h)
		box.SetMainAlign(scene.MainCenter)
		box.SetCrossAlign(scene.CrossCenter)
		box.SetBox(fill)
		box.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: coverLabel})
		if ch := buildChild(ctx, cover); ch != nil {
			box.Add(ch)
		}
		return box
	}
}

// imageWidgetFunc 把构建闭包适配成 ui.Widget（预览回调的惰性原始/图标节点）。
type imageWidgetFunc func(*ui.BuildContext) *scene.Node

func (f imageWidgetFunc) Build(ctx *ui.BuildContext) *scene.Node { return f(ctx) }

// syncControlledOpen 受控 open/visible 与浮层状态同步（AfterLayout）。
func (im *Image) syncControlledOpen() {
	if im.NoPreview || im.Preview == nil {
		return
	}
	want, ok := im.Preview.desiredOpen()
	if !ok {
		return
	}
	s := im.ensureSession()
	if want && !s.isOpen() {
		s.show(im.showCtx, 0, false)
		return
	}
	if !want && s.isOpen() {
		s.closeSilent()
	}
}

func (im *Image) ensureSession() *previewSession {
	if im.sess == nil {
		im.sess = newPreviewSession(im)
	}
	return im.sess
}

// Show 程序化打开预览（宿主/测试入口；等价受控 open=true）。
func (im *Image) Show(ctx *ui.BuildContext) {
	if im.NoPreview {
		return
	}
	if ctx != nil {
		im.showCtx = ctx
	}
	s := im.ensureSession()
	if !s.isOpen() {
		s.show(im.showCtx, 0, false)
	}
}

// IsOpen 预览是否打开。
func (im *Image) IsOpen() bool { return im.sess != nil && im.sess.isOpen() }

// Close 程序化关闭预览（静默，不触发 OnOpenChange）。
func (im *Image) Close() {
	if im.sess != nil {
		im.sess.closeSilent()
	}
}
