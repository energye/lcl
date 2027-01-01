package widgets

// ── ImageGroup（antd Image.PreviewGroup）────────────────────────────
//
// 语义（antd 6.7.5 PreviewGroup + @rc-component/image 1.10.1）：
//   - Thumbs 为缩略图行（wg 布局扩展 Gap）；可预览项集合：Items 非空用
//     Items（相册模式），否则用 Thumbs 中未禁用预览者（preview=false 排除）；
//   - 点击缩略图打开组预览并定位到对应项；左右切换/键盘 ←→ 为**线性**
//     切换（边界按钮禁用、不循环）；Current 可受控；
//   - 底部进度 current+1 / total（CountRender 可定制，current 为 1-based）；
//   - OnChange(current,prev)、OnOpenChange(open,current)、ImageRender/ActionsRender
//     与单图共用 previewSession；
//   - Fallback / Tokens 作用于组预览。

import (
	"image"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// ImageGroup 是多图预览组（antd Image.PreviewGroup）。
type ImageGroup struct {
	controlBase
	// Thumbs 缩略图（每项是已配置的 Image；点击统一打开组预览）。
	Thumbs []*Image
	// Gap 缩略图间距（wg 布局扩展；<=0 取主题 Space.MD=8）。
	Gap float32
	// Items 预览项列表（antd PreviewGroup.items；非空时预览以此为准，
	// 缩略图仅作入口，用于相册模式）。
	Items []*Image
	// Fallback 组预览加载失败容错图（antd PreviewGroup.fallback）。
	Fallback image.Image
	// Preview 组预览配置（antd PreviewGroup.preview）。
	Preview *ImagePreview
	// NoPreview 禁用组预览（antd preview=false；覆盖所有缩略图）。
	NoPreview bool
	// Tokens 组件级 token（作用于组预览）。
	Tokens *ImageTokens
	// HitLabel 自定义命中标签前缀（wg 扩展；空 = "image-group"，
	// 缩略图为前缀 + "-thumb"）。
	HitLabel string

	showCtx      *ui.BuildContext
	sess         *previewSession
	previewCache []*Image
}

// NewImageGroup 创建多图预览组。
func NewImageGroup(thumbs ...*Image) *ImageGroup {
	return &ImageGroup{Thumbs: thumbs, Gap: 8}
}

// previewOwner 实现。
func (g *ImageGroup) previewConfig() *ImagePreview { return g.Preview }

// rebuildPreviewCache 生成当前预览项列表快照（Build 时刷新；预览会话/
// 切图复用同一快照，避免每个缩略图重复分配列表）。
func (g *ImageGroup) rebuildPreviewCache() []*Image {
	if len(g.Items) > 0 {
		out := make([]*Image, 0, len(g.Items))
		for _, it := range g.Items {
			if it != nil {
				out = append(out, it)
			}
		}
		g.previewCache = out
		return out
	}
	out := make([]*Image, 0, len(g.Thumbs))
	for _, t := range g.Thumbs {
		if t != nil && !t.NoPreview {
			out = append(out, t)
		}
	}
	g.previewCache = out
	return out
}

func (g *ImageGroup) previewItems() []*Image {
	if g.previewCache == nil {
		return g.rebuildPreviewCache()
	}
	return g.previewCache
}
func (g *ImageGroup) previewTokens() *ImageTokens { return g.Tokens }
func (g *ImageGroup) previewFallback() image.Image {
	return g.Fallback
}
func (g *ImageGroup) isGroupPreview() bool { return true }

// hitBase 返回组根标签（默认 image-group）；缩略图为 base+"-thumb"。
func (g *ImageGroup) hitBase() string {
	if g.HitLabel != "" {
		return g.HitLabel
	}
	return "image-group"
}

// Current 返回预览当前索引（诊断/断言用）。
func (g *ImageGroup) Current() int {
	if g.sess != nil {
		return g.sess.currentIndex()
	}
	return 0
}

// Build 实现 ui.Widget：并排缩略图。
func (g *ImageGroup) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(g)
	th := ctx.ThemeOr()
	g.showCtx = ctx
	if g.Preview != nil {
		if _, controlled := g.Preview.desiredOpen(); controlled && ctx.AfterLayout != nil {
			ctx.AfterLayout(g, g.syncControlledOpen)
		}
	}
	gap := g.Gap
	if gap <= 0 {
		gap = th.Space.MD
	}
	row := scene.Flex(scene.Horizontal, gap)
	row.SetCrossAlign(scene.CrossCenter)
	items := g.rebuildPreviewCache()
	idxByPtr := make(map[*Image]int, len(items))
	for i, it := range items {
		if _, exists := idxByPtr[it]; !exists {
			idxByPtr[it] = i
		}
	}
	for _, t := range g.Thumbs {
		if t == nil {
			continue
		}
		canPreview := !g.NoPreview && !t.NoPreview
		var tap func()
		if canPreview {
			idx, ok := idxByPtr[t]
			if !ok {
				idx = g.previewIndexIn(t, items)
			}
			tap = func() { g.openPreviewAt(ctx, idx) }
		}
		n := t.buildThumbNode(ctx, th, canPreview, g.hitBase()+"-thumb", tap)
		row.Add(n)
	}
	row.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: g.hitBase()})
	return row
}

// previewIndexIn 返回缩略图在给定预览项列表中的索引（相册模式按源匹配，
// 否则按指针相等；未匹配回退 0，与 rc-image onPreviewFromImage 一致）。
func (g *ImageGroup) previewIndexIn(thumb *Image, items []*Image) int {
	for i, it := range items {
		if it == thumb {
			return i
		}
	}
	if len(g.Items) > 0 && thumb != nil {
		ts := imagePreviewSrc(thumb)
		if ts != nil {
			for i, it := range items {
				if sameImage(imagePreviewSrc(it), ts) {
					return i
				}
			}
		}
	}
	return 0
}

// openPreviewAt 打开组预览并定位到 idx（点击缩略图路径）。
func (g *ImageGroup) openPreviewAt(ctx *ui.BuildContext, idx int) {
	if g.NoPreview {
		return
	}
	if ctx != nil {
		g.showCtx = ctx
	}
	g.rebuildPreviewCache()
	s := g.ensureSession()
	if s.isOpen() {
		return
	}
	s.show(ctx, idx, true)
}

func (g *ImageGroup) ensureSession() *previewSession {
	if g.sess == nil {
		g.sess = newPreviewSession(g)
	}
	return g.sess
}

// Show 程序化打开组预览（等价受控 open=true；索引按受控 Current 或 0）。
func (g *ImageGroup) Show(ctx *ui.BuildContext) {
	if g.NoPreview {
		return
	}
	if ctx != nil {
		g.showCtx = ctx
	}
	g.rebuildPreviewCache()
	s := g.ensureSession()
	if !s.isOpen() {
		s.show(g.showCtx, 0, false)
	}
}

// Close 程序化关闭组预览（静默）。
func (g *ImageGroup) Close() {
	if g.sess != nil {
		g.sess.closeSilent()
	}
}

// IsOpen 组预览是否打开。
func (g *ImageGroup) IsOpen() bool { return g.sess != nil && g.sess.isOpen() }

// syncControlledOpen 受控 open 与组预览浮层同步（AfterLayout）。
func (g *ImageGroup) syncControlledOpen() {
	if g.NoPreview || g.Preview == nil {
		return
	}
	want, ok := g.Preview.desiredOpen()
	if !ok {
		return
	}
	s := g.ensureSession()
	if want && !s.isOpen() {
		s.show(g.showCtx, 0, false)
		return
	}
	if !want && s.isOpen() {
		s.closeSilent()
	}
}
