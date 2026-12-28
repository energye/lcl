package composite

import (
	"math"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// drawLayer 把一个层画进 dst；dstOrigin 是 dst 的 (0,0) 像素在全局设备
// 空间中的整数像素坐标（根帧缓冲为 (0,0)，离屏组层为其缓冲原点）。
// 层内容按 l.absOrigin（全局 DIP 原点）换算后落在 dst 局部坐标——**保留
// 亚像素相位**，离屏组不再把整层吸到整数像素（否则 opacity 子节点会相对
// 非离屏兄弟偏移最多 1px，组合按钮/相邻控件边缘出现错位亮线）。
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
func (c *Compositor) drawLayer(l *Layer, dst *raster.Backing, dstOrigin geom.Point, clip geom.Rect, alpha float32, opaqueDest bool) {
	if l == nil {
		return
	}
	switch l.kind {
	case LayerPicture:
		// 段整体不相交即整层跳过：动画帧的伤害是单个小矩形，其余子树
		// （复用缓存段）只做一次包围盒判定，不再逐指令回放。
		// 包围盒在段内坐标里（DIP），按全局 DIP 原点换算到设备空间后
		// 再平移到 dst 局部坐标。
		gb := c.layerDeviceRect(l, l.bounds).Offset(-dstOrigin.X, -dstOrigin.Y)
		if !gb.Intersects(clip) {
			c.st.layerSkip++
			return
		}
		tx := l.absOrigin.X*c.scale - dstOrigin.X
		ty := l.absOrigin.Y*c.scale - dstOrigin.Y
		st := c.drawPicture(dst, l.picture, tx, ty, clip, alpha, opaqueDest)
		c.st.ops += st.Ops
		c.st.degraded += st.Degraded
	case LayerGroup:
		// 继承裁剪（滚动视口等非开层裁剪的累计交集，层局部 DIP 空间）在
		// 合成时生效：它不烘进层内容，所以无论层是否命中缓存，视口都在
		// 这里收口。裁剪是物理像素，比较前换算到全局设备空间再平移到
		// dst 局部坐标。
		if l.inheritClipValid {
			ic := c.layerDeviceRect(l, l.inheritClip).Offset(-dstOrigin.X, -dstOrigin.Y)
			clip = clip.Intersect(ic)
			if clip.IsEmpty() {
				c.st.layerSkip++
				return
			}
		}
		if !l.offscreen {
			for _, ch := range l.children {
				c.drawLayer(ch, dst, dstOrigin, clip, alpha*l.opacity, opaqueDest)
			}
			return
		}
		c.drawGroup(l, dst, dstOrigin, clip)
	}
}

// layerDeviceRect 把层局部空间矩形换算到全局设备空间（乘 S）。
func (c *Compositor) layerDeviceRect(l *Layer, local geom.Rect) geom.Rect {
	r := local.Offset(l.absOrigin.X, l.absOrigin.Y)
	if c.scale == 1 || r.IsEmpty() {
		return r
	}
	s := c.scale
	return geom.RectLTRB(r.Min.X*s, r.Min.Y*s, r.Max.X*s, r.Max.Y*s)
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

// orderedTextReady 返回可按指令流顺序回放文字的后端与文字通道。
// 未同时具备两种可选能力时返回 false，调用方回退到“形状后统一文字二遍”。
func (c *Compositor) orderedTextReady() (raster.OrderedTextBackend, OrderedTextPainter, bool) {
	if c.text == nil || c.backend == nil {
		return nil, nil, false
	}
	ob, ok := c.backend.(raster.OrderedTextBackend)
	if !ok {
		return nil, nil, false
	}
	tp, ok := c.text.(OrderedTextPainter)
	if !ok {
		return nil, nil, false
	}
	return ob, tp, true
}

// drawOrdered 让后端在指令流遇到 OpDrawText 时按顺序回调文字，
// 保持文字与形状的 painter's order；返回形状统计与文字耗时。
func (c *Compositor) drawOrdered(ob raster.OrderedTextBackend, tp OrderedTextPainter, dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, dx, dy int, opaqueDest bool) (raster.Stats, time.Duration) {
	var lines int
	var textDur time.Duration
	cb := func(dst *raster.Backing, dl *render.DisplayList, cmd render.Command, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int {
		t := time.Now()
		n := tp.PaintCommand(dst, dl, cmd, clip, opaqueDest, scale, dx, dy)
		textDur += time.Since(t)
		lines += n
		return n
	}
	var st raster.Stats
	if c.scale == 1 {
		st = ob.DrawOrdered(dst, dl, clip, opaqueDest, cb)
	} else {
		st = ob.DrawScaledOrdered(dst, dl, clip, c.scale, dx, dy, opaqueDest, cb)
	}
	c.st.textLines += lines
	c.st.textTime += textDur
	return st, textDur
}

// drawPicture 回放一段指令（形状走光栅后端，文字走 textdraw）。
// dx/dy 是层局部 DIP 坐标到 dst 局部设备像素的平移（可带亚像素小数）。
//
// 文字由 textdraw 以普通预乘混合直接画进 dst（字形掩版来自平台后端），
// 因此参与组透明度/裁剪蒙版/滤镜/缓存，不需要任何降级或补画。
//
// opaqueDest 与 alpha 任一不满足"全不透明落点"时，文字必须走灰度 AA：
// 半透明指令（ScaleAlpha）同样会让 LCD 子像素通道在预乘合成里失真。
func (c *Compositor) drawPicture(dst *raster.Backing, dl *render.DisplayList, dx, dy float32, clip geom.Rect, alpha float32, opaqueDest bool) raster.Stats {
	if dl == nil || dl.Empty() || dst == nil {
		return raster.Stats{}
	}
	opaqueText := opaqueDest && alpha >= 0.999
	if alpha < 0.999 {
		dl = dl.ScaleAlpha(alpha)
	}
	dxI, dyI := 0, 0
	if c.scale == 1 {
		// S=1：落点偏移先并入 DIP 指令表——Draw 与文字通道必须共用同一个
		// 偏移视图（文字通道不认 dx/dy 参数）。小数偏移保留亚像素相位。
		if dx != 0 || dy != 0 {
			dl = dl.OffsetBy(dx, dy)
		}
	} else {
		// S≠1：把设备像素平移拆成整数部分（DrawScaled 的 dx/dy）与小数
		// 部分（先按 frac/S 并入 DIP 指令表，缩放后正好是设备小数像素）。
		dxI = int(math.Floor(float64(dx)))
		dyI = int(math.Floor(float64(dy)))
		fx, fy := dx-float32(dxI), dy-float32(dyI)
		if fx != 0 || fy != 0 {
			dl = dl.OffsetBy(fx/c.scale, fy/c.scale)
		}
	}
	tRaster := time.Now()
	if ob, tp, ok := c.orderedTextReady(); ok {
		st, textDur := c.drawOrdered(ob, tp, dst, dl, clip, dxI, dyI, opaqueText)
		if elapsed := time.Since(tRaster); elapsed > textDur {
			c.st.rasterTime += elapsed - textDur
		}
		return st
	}
	st := c.drawCommands(dst, dl, clip, dxI, dyI)
	c.st.rasterTime += time.Since(tRaster)
	if dl.HasText() && c.text != nil {
		tText := time.Now()
		c.st.textLines += c.paintText(dst, dl, clip, opaqueText, dxI, dyI)
		c.st.textTime += time.Since(tText)
	} else if dl.HasText() {
		c.st.textSkipped = true
	}
	return st
}

// drawGroup 把需要离屏的组渲染到一块缓冲里再整体混合。
//
// 离屏缓冲对齐**全局设备像素网格**：原点 = floor(内容全局设备包围盒左上)-pad；
// 子层按全局设备坐标减缓冲原点落入缓冲（保留亚像素相位），混合时贴回全局
// 整数像素位置。整数坐标下与旧路径逐位一致；小数坐标下与直接绘制（非离屏
// 兄弟）保持同一像素相位，不再因离屏把整层吸附到整数像素而错位。
func (c *Compositor) drawGroup(l *Layer, dst *raster.Backing, dstOrigin geom.Point, clip geom.Rect) {
	s := c.scale
	minX := (l.absOrigin.X + l.bounds.Min.X) * s
	minY := (l.absOrigin.Y + l.bounds.Min.Y) * s
	maxX := (l.absOrigin.X + l.bounds.Max.X) * s
	maxY := (l.absOrigin.Y + l.bounds.Max.Y) * s
	bx := int(math.Floor(float64(minX)))
	by := int(math.Floor(float64(minY)))
	bw := int(math.Ceil(float64(maxX))) - bx
	bh := int(math.Ceil(float64(maxY))) - by
	if bw <= 0 || bh <= 0 {
		return
	}
	// 滤镜（阴影/发光/模糊）需要向外扩，否则会被离屏缓冲切掉边缘。
	padDip := filterPad(l)
	pad := 0
	if padDip > 0 {
		pad = int(math.Ceil(float64(padDip)*float64(s) - 1e-6))
	}
	bx -= pad
	by -= pad
	w, h := bw+pad*2, bh+pad*2
	dx := bx - int(dstOrigin.X)
	dy := by - int(dstOrigin.Y)

	// 脏区外整层跳过：这是 damage 的第二个杠杆（第一个是清屏面积）。
	if !geom.RectXYWH(float32(dx), float32(dy), float32(w), float32(h)).Intersects(clip) {
		c.st.layerSkip++
		return
	}

	phaseX := minX - float32(math.Floor(float64(minX)))
	phaseY := minY - float32(math.Floor(float64(minY)))
	key := CacheKey{ID: l.node.ID(), Version: l.version, W: int32(w), H: int32(h),
		PhaseX: phaseX, PhaseY: phaseY}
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

	bufOrigin := geom.Pt(float32(bx), float32(by))
	for _, ch := range l.children {
		// 子层把自己的全局设备坐标换算到本离屏缓冲局部坐标；不再对层
		// origin 取整——亚像素相位原样保留。
		// 离屏缓冲从透明 Clear 起步：文字默认不能用 LCD 子像素。
		// 例外=层内容全不透明（l.opaqueContent：节点以不透明纯色铺满整层，
		// 如白底浮层面板）——文字落点的 alpha=255，LCD 与灰度路径在预乘
		// 合成里逐像素等价，保留 ClearType 锐度（Chromium contents_opaque）。
		c.drawLayer(ch, target, bufOrigin, target.Bounds(), 1, l.opaqueContent)
	}

	// 层局部原点 (0,0) 落在缓冲内的设备像素坐标（含 pad 与亚像素相位）。
	nodeOff := geom.Pt(l.absOrigin.X*s-float32(bx), l.absOrigin.Y*s-float32(by))
	if pad > 0 {
		applyFiltersAt(l, content, off, s, nodeOff)
		c.cache.Release(content)
	}

	var mask []uint8
	if l.clip != ClipNone && l.clip != ClipRect {
		mask = buildMaskAtScale(l, w, h, geom.Pt(-nodeOff.X, -nodeOff.Y), s)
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
