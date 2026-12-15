package composite

import (
	"math"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// drawLayer 把一个层画进 dst，ox/oy 是本层局部原点在 dst 中的**物理像素**位置
// （层自身坐标系仍是 DIP：bounds/origin/指令均为 DIP，绘制出口统一乘 S）。
//
// alpha 是"尚未施加到内容上的整体不透明度"：
//   - 走离屏的层自己处理透明度（混合时乘），所以给子层传 1；
//   - 扁平化的层（含文字的降级层、根层）把 alpha 乘给子层，
//     由 drawPicture 逐指令缩放——近似但不会丢内容。
//
// opaqueDest 表示 dst 在文字落点背后是否全不透明：根帧缓冲为 true，
// 离屏组层（Clear 后透明）为 false，文字通道据此选择 LCD/灰度 AA。
//
// 这条区分很重要：如果两处都乘，透明度会被平方（0.5 变 0.25）。
func (c *Compositor) drawLayer(l *Layer, dst *raster.Backing, ox, oy int, clip geom.Rect, alpha float32, opaqueDest bool) {
	if l == nil {
		return
	}
	switch l.kind {
	case LayerPicture:
		// 段整体不相交即整层跳过：动画帧的伤害是单个小矩形，其余子树
		// （复用缓存段）只做一次包围盒判定，不再逐指令回放。
		// 包围盒在段内坐标里（DIP），按当前累计设备原点换算到 dst 空间。
		if !c.scaleRect(l.bounds).Offset(float32(ox), float32(oy)).Intersects(clip) {
			c.st.layerSkip++
			return
		}
		st := c.drawPicture(dst, l.picture, ox, oy, clip, alpha, opaqueDest)
		c.st.ops += st.Ops
		c.st.degraded += st.Degraded
	case LayerGroup:
		// 继承裁剪（滚动视口等非开层裁剪的累计交集，层局部 DIP 空间）在
		// 合成时生效：它不烘进层内容，所以无论层是否命中缓存，视口都在
		// 这里收口。裁剪是物理像素，比较前把 DIP 裁剪 ×S 再平移到设备原点。
		if l.inheritClipValid {
			clip = clip.Intersect(c.scaleRect(l.inheritClip).Offset(float32(ox), float32(oy)))
			if clip.IsEmpty() {
				c.st.layerSkip++
				return
			}
		}
		if !l.offscreen {
			for _, ch := range l.children {
				c.drawLayer(ch, dst, ox+c.roundDevice(ch.origin.X), oy+c.roundDevice(ch.origin.Y), clip, alpha*l.opacity, opaqueDest)
			}
			return
		}
		c.drawGroup(l, dst, ox, oy, clip)
	}
}

// drawCommands 把 DIP 录制的指令表回放到 dst（落点 = 设备偏移 dx,dy）。
//
// S=1 且无偏移时与旧路径逐位一致；S≠1 交给后端的 DrawScaled（device =
// Translate(dx,dy)∘Scale(S)）。后端不支持缩放时诚实计降级（C22）。
func (c *Compositor) drawCommands(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, dx, dy int) raster.Stats {
	if dl == nil || dl.Empty() || dst == nil {
		return raster.Stats{}
	}
	if c.scale == 1 {
		if dx != 0 || dy != 0 {
			dl = dl.OffsetBy(float32(dx), float32(dy))
		}
		return c.backend.Draw(dst, dl, clip)
	}
	if sb, ok := c.backend.(raster.ScaledBackend); ok {
		return sb.DrawScaled(dst, dl, clip, c.scale, dx, dy)
	}
	st := c.backend.Draw(dst, dl, clip)
	st.Degraded += dl.Len()
	return st
}

// paintText 回放文字通道（与 drawCommands 同一落点约定）。
//
// S=1 时沿用旧通道（dl 已按 DIP 偏移）；S≠1 走 PaintTextScaled，未实现
// 该能力的通道跳过文字并置 TextSkipped（诚实上报，不画错位字）。
func (c *Compositor) paintText(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool, dx, dy int) int {
	if c.text == nil {
		c.st.textSkipped = true
		return 0
	}
	if c.scale == 1 {
		return c.text.PaintText(dst, dl, clip, opaqueDest)
	}
	if sp, ok := c.text.(ScaledTextPainter); ok {
		return sp.PaintTextScaled(dst, dl, clip, opaqueDest, c.scale, dx, dy)
	}
	c.st.textSkipped = true
	return 0
}

// drawPicture 回放一段指令（形状走光栅后端，文字走 textdraw）。
//
// 文字由 textdraw 以普通预乘混合直接画进 dst（字形掩版来自平台后端），
// 因此参与组透明度/裁剪蒙版/滤镜/缓存，不需要任何降级或补画。
//
// opaqueDest 与 alpha 任一不满足"全不透明落点"时，文字必须走灰度 AA：
// 半透明指令（ScaleAlpha）同样会让 LCD 子像素通道在预乘合成里失真。
func (c *Compositor) drawPicture(dst *raster.Backing, dl *render.DisplayList, dx, dy int, clip geom.Rect, alpha float32, opaqueDest bool) raster.Stats {
	if dl == nil || dl.Empty() || dst == nil {
		return raster.Stats{}
	}
	opaqueText := opaqueDest && alpha >= 0.999
	if alpha < 0.999 {
		dl = dl.ScaleAlpha(alpha)
	}
	// S=1：落点偏移先并入 DIP 指令表——Draw 与文字通道必须共用同一个
	// 偏移视图（旧路径语义；文字通道不认 dx/dy 参数）。S≠1 不预偏移：
	// dx/dy 作为设备平移显式传给 DrawScaled/PaintTextScaled。
	if c.scale == 1 && (dx != 0 || dy != 0) {
		dl = dl.OffsetBy(float32(dx), float32(dy))
		dx, dy = 0, 0
	}
	tRaster := time.Now()
	st := c.drawCommands(dst, dl, clip, dx, dy)
	c.st.rasterTime += time.Since(tRaster)
	if dl.HasText() && c.text != nil {
		tText := time.Now()
		c.st.textLines += c.paintText(dst, dl, clip, opaqueText, dx, dy)
		c.st.textTime += time.Since(tText)
	} else if dl.HasText() {
		c.st.textSkipped = true
	}
	return st
}

// drawGroup 把需要离屏的组渲染到一块缓冲里再整体混合。
//
// 一切落点与尺寸都是物理像素：bounds（DIP）经 RoundOut 后 ×S 取 ceil 作为
// 离屏尺寸，子层原点按设备空间取整后再相对缓冲原点。S=1 时数值与旧路径
// 逐位一致（ceil(W-ε)=W、round(v*1)=roundf(v)）。
func (c *Compositor) drawGroup(l *Layer, dst *raster.Backing, ox, oy int, clip geom.Rect) {
	s := c.scale
	rb := l.bounds.RoundOut()
	bw, bh := int(math.Ceil(float64(rb.W())*float64(s)-1e-6)), int(math.Ceil(float64(rb.H())*float64(s)-1e-6))
	if bw <= 0 || bh <= 0 {
		return
	}
	// 滤镜（阴影/发光/模糊）需要向外扩，否则会被离屏缓冲切掉边缘。
	padDip := filterPad(l)
	pad := 0
	if padDip > 0 {
		pad = int(math.Ceil(float64(padDip)*float64(s) - 1e-6))
	}
	w, h := bw+pad*2, bh+pad*2
	// base 是离屏缓冲原点对应的层局部坐标（DIP）与设备偏移。
	baseDip := rb.Min.Add(geom.Pt(-float32(padDip), -float32(padDip)))
	baseDev := geom.Pt(float32(c.roundDevice(baseDip.X)), float32(c.roundDevice(baseDip.Y)))
	dx := ox + int(baseDev.X)
	dy := oy + int(baseDev.Y)

	// 脏区外整层跳过：这是 damage 的第二个杠杆（第一个是清屏面积）。
	if !geom.RectXYWH(float32(dx), float32(dy), float32(w), float32(h)).Intersects(clip) {
		c.st.layerSkip++
		return
	}

	key := CacheKey{ID: l.node.ID(), Version: l.version, W: int32(w), H: int32(h)}
	if c.cacheOn && l.cacheable && c.cache != nil {
		if e := c.cache.Lookup(key); e != nil {
			l.cached = true
			c.st.layerHits++
			c.st.blended += blendBacking(dst, e.backing, dx, dy, l.opacity, e.mask, clip)
			return
		}
	}

	off := c.cache.Lease(w, h)
	if off == nil {
		return
	}
	off.Clear()

	// 有滤镜时先把内容画进独立缓冲，滤镜处理完再压进 off：
	// 这样"模糊只作用于内容"、"阴影不被二次模糊"两件事能同时成立。
	target := off
	content := off
	if pad > 0 {
		content = c.cache.Lease(w, h)
		if content == nil {
			c.cache.Release(off)
			return
		}
		content.Clear()
		target = content
	}

	for _, ch := range l.children {
		// 子层的 origin 在**本层局部空间（DIP）**，离屏的 (0,0) 是 base，
		// 所以"子层设备原点 - base 设备原点"才是离屏像素坐标。
		cx := c.roundDevice(ch.origin.X) - int(baseDev.X)
		cy := c.roundDevice(ch.origin.Y) - int(baseDev.Y)
		// 离屏缓冲从透明 Clear 起步：文字默认不能用 LCD 子像素。
		// 例外=层内容全不透明（l.opaqueContent：节点以不透明纯色铺满整层，
		// 如白底浮层面板）——文字落点的 alpha=255，LCD 与灰度路径在预乘
		// 合成里逐像素等价，保留 ClearType 锐度（Chromium contents_opaque）。
		c.drawLayer(ch, target, cx, cy, target.Bounds(), 1, l.opaqueContent)
	}

	if pad > 0 {
		applyFiltersAt(l, pad, content, off, s)
		c.cache.Release(content)
	}

	var mask []uint8
	if l.clip != ClipNone && l.clip != ClipRect {
		mask = buildMaskAtScale(l, w, h, baseDev, s)
	}
	c.st.layerRaster++
	c.st.blended += blendBacking(dst, off, dx, dy, l.opacity, mask, clip)

	if c.cacheOn && l.cacheable && c.cache != nil {
		c.cache.Store(key, off, mask)
	} else {
		c.cache.Release(off)
	}
}

// roundf 四舍五入到整数像素。
//
// 为什么允许四舍五入而不是保留亚像素：离屏缓冲只能落在整数像素上，
// 非整数的落点要么插值（软件后端没做）要么错半像素。层内容本身
// 在层局部空间里已经是亚像素精度，整体落点取整后视觉上是"整层移动"，
// 这和 Skia 对 raster cache 的处理一致（缓存层按整像素贴图）。
func roundf(v float32) int {
	if v >= 0 {
		return int(v + 0.5)
	}
	return int(v - 0.5)
}
