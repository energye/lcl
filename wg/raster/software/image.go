package software

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// ── 位图绘制 ────────────────────────────────────────────────────────
//
// ImageRef 与 Backing 同为**预乘 BGRA**，所以采样后可以直接走 blendPremul，
// 不需要来回反预乘——这也是当初统一像素格式的收益。
//
// 三档采样：
//   - Nearest：取最近像素（图标放大、像素画）。
//   - Bilinear：源空间双线性（默认，缩小时仍会欠采样）。
//   - Mipmap：没有金字塔；对缩小超过 2 倍的情况用 2×2 盒式预滤近似，
//     把采样足迹摊到 2×2 源像素上，抑制缩小闪烁。这是近似实现，
//     不是真正的 mip 链（文档与 Caps 里如实标注）。
//
// drawImageCommand 分派位图绘制：
//   - 轴对齐正向矩阵（平移/正缩放）走历史快路径；
//   - 翻转/90°旋转等轴分离矩阵走逐列预计算的双线性快路径
//     （固定点权重、无逐像素 floor/clamp/闭包；与逆矩阵路径误差 ≤1 色阶）；
//   - 任意旋转/斜切按逆矩阵精确采样。

func (b *Backend) drawImageCommand(dst *raster.Backing, img *render.ImageRef, cmd render.Command, clip geom.Rect) raster.Stats {
	m := cmd.Matrix
	if cmd.LocalRect.IsEmpty() || (m.B == 0 && m.C == 0 && m.A > 0 && m.D > 0) {
		return b.drawImage(dst, img, cmd.Rect, cmd.Quality, clip)
	}
	if cmd.Quality == render.ImageBilinear {
		if fm, axis, swap := snapImageAxisMatrix(m); axis || swap {
			return b.drawImageAffineFast(dst, img, cmd, clip, fm, swap)
		}
	}
	return b.drawImageTransformed(dst, img, cmd, clip)
}

// snapImageAxisMatrix 识别轴对齐（含翻转）或轴交换（90°/270°旋转）矩阵，
// 并把浮点残差（sin/cos 的 1e-7 级噪声）吸附为精确 0，使翻转/90°旋转
// 也能走可分离的双线性快路径。返回吸附后的矩阵、是否为轴向/交换。
func snapImageAxisMatrix(m geom.Matrix) (geom.Matrix, bool, bool) {
	abs := func(v float32) float32 {
		if v < 0 {
			return -v
		}
		return v
	}
	scale := abs(m.A)
	for _, v := range []float32{abs(m.B), abs(m.C), abs(m.D)} {
		if v > scale {
			scale = v
		}
	}
	if scale < 1 {
		scale = 1
	}
	eps := scale * 1e-5
	if abs(m.B) <= eps && abs(m.C) <= eps && abs(m.A) > eps && abs(m.D) > eps {
		m.B, m.C = 0, 0
		return m, true, false
	}
	if abs(m.A) <= eps && abs(m.D) <= eps && abs(m.B) > eps && abs(m.C) > eps {
		m.A, m.D = 0, 0
		return m, false, true
	}
	return m, false, false
}

// imageDrawBounds 求目标矩形 ∩ 裁剪 ∩ dst，并返回取整后的半开像素区间。
func imageDrawBounds(dst *raster.Backing, drawRect, clip geom.Rect) (int, int, int, int, bool) {
	r := drawRect.Intersect(clip).Intersect(dst.Bounds()).RoundOut()
	if r.IsEmpty() {
		return 0, 0, 0, 0, false
	}
	x0, y0 := int(r.Min.X), int(r.Min.Y)
	x1, y1 := int(r.Max.X), int(r.Max.Y)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > dst.W() {
		x1 = dst.W()
	}
	if y1 > dst.H() {
		y1 = dst.H()
	}
	if x0 >= x1 || y0 >= y1 {
		return 0, 0, 0, 0, false
	}
	return x0, y0, x1, y1, true
}

// mixBilinear 计算 4 个预乘通道值的双线性混合（8 位定点权重 0..256）。
//
// 用差分形式 p0*256+(p1-p0)*w，每通道 3 次乘法（原 4 次浮点/整数
// 乘加）；相比 float32 混合误差 ≤1 色阶。
func mixBilinear(p00, p10, p01, p11, tx, ty uint32) uint32 {
	a00 := int32(p00)
	a10 := int32(p10)
	a01 := int32(p01)
	a11 := int32(p11)
	wx := int32(tx)
	top := (a00 << 8) + (a10-a00)*wx
	bot := (a01 << 8) + (a11-a01)*wx
	return uint32(((top << 8) + (bot-top)*int32(ty) + 32768) >> 16)
}

func fixedWeight(frac float32) uint32 {
	if frac <= 0 {
		return 0
	}
	w := uint32(frac*256 + 0.5)
	if w > 256 {
		return 256
	}
	return w
}

// drawImageBilinearFast 是轴分离（direct / 翻转 / 90°旋转）双线性快路径。
//
// inv/lr/sx/sy 把设备像素中心映射到 LocalRect 内的源坐标系；当 bound 为
// false（drawImage 直接拉伸）时不做 LocalRect 边界裁剪。逐列缓存源索引/
// 权重，逐行只计算 y，再按四像素整数插值。swap=true 表示 90°/270° 旋转：
// u 随 y 变化、v 随 x 变化（列缓存保存源 y，行标量保存源 x）。
func (b *Backend) drawImageBilinearFast(dst *raster.Backing, img *render.ImageRef,
	x0, y0, x1, y1 int, inv geom.Matrix, lr geom.Rect, sx, sy float32,
	swap, bound bool) raster.Stats {

	var st raster.Stats
	n := x1 - x0
	if n <= 0 || y1 <= y0 {
		return st
	}
	if cap(b.imgIdx0) < n {
		b.imgIdx0 = make([]int32, n)
	} else {
		b.imgIdx0 = b.imgIdx0[:n]
	}
	if cap(b.imgIdx1) < n {
		b.imgIdx1 = make([]int32, n)
	} else {
		b.imgIdx1 = b.imgIdx1[:n]
	}
	if cap(b.imgW) < n {
		b.imgW = make([]uint32, n)
	} else {
		b.imgW = b.imgW[:n]
	}
	if cap(b.imgOK) < n {
		b.imgOK = make([]bool, n)
	} else {
		b.imgOK = b.imgOK[:n]
	}
	colDim := img.W
	if swap {
		colDim = img.H
	}
	for i := 0; i < n; i++ {
		xc := float32(x0+i) + 0.5
		var local, coord float32
		ok := true
		if !swap {
			local = inv.A*xc + inv.E
			if bound && (local < lr.Min.X || local >= lr.Max.X) {
				ok = false
			}
			coord = (local-lr.Min.X)*sx - 0.5
		} else {
			local = inv.B*xc + inv.F
			if bound && (local < lr.Min.Y || local >= lr.Max.Y) {
				ok = false
			}
			coord = (local-lr.Min.Y)*sy - 0.5
		}
		fx := floorf(coord)
		ix := int(fx)
		b.imgIdx0[i] = int32(clampCoord(ix, colDim))
		b.imgIdx1[i] = int32(clampCoord(ix+1, colDim))
		b.imgW[i] = fixedWeight(coord - fx)
		b.imgOK[i] = ok
	}
	rowDim := img.H
	if swap {
		rowDim = img.W
	}
	stride := img.Stride
	pix := img.Pix
	for y := y0; y < y1; y++ {
		yc := float32(y) + 0.5
		var local, coord float32
		rowOK := true
		if !swap {
			local = inv.D*yc + inv.F
			if bound && (local < lr.Min.Y || local >= lr.Max.Y) {
				rowOK = false
			}
			coord = (local-lr.Min.Y)*sy - 0.5
		} else {
			local = inv.C*yc + inv.E
			if bound && (local < lr.Min.X || local >= lr.Max.X) {
				rowOK = false
			}
			coord = (local-lr.Min.X)*sx - 0.5
		}
		if !rowOK {
			st.Spans++
			continue
		}
		fy := floorf(coord)
		iy := int(fy)
		r0 := clampCoord(iy, rowDim)
		r1 := clampCoord(iy+1, rowDim)
		rowW := fixedWeight(coord - fy)
		row := dst.Row(y)
		if !swap {
			row0 := pix[r0*stride:]
			row1 := pix[r1*stride:]
			for i := 0; i < n; i++ {
				if !b.imgOK[i] {
					continue
				}
				c0 := int(b.imgIdx0[i])
				c1 := int(b.imgIdx1[i])
				p00 := row0[c0]
				p10 := row0[c1]
				p01 := row1[c0]
				p11 := row1[c1]
				tx, ty := b.imgW[i], rowW
				cr := mixBilinear((p00>>16)&0xFF, (p10>>16)&0xFF, (p01>>16)&0xFF, (p11>>16)&0xFF, tx, ty)
				cg := mixBilinear((p00>>8)&0xFF, (p10>>8)&0xFF, (p01>>8)&0xFF, (p11>>8)&0xFF, tx, ty)
				cb := mixBilinear(p00&0xFF, p10&0xFF, p01&0xFF, p11&0xFF, tx, ty)
				var ca uint32
				if ((p00 & p10 & p01 & p11) >> 24) == 0xFF {
					ca = 255
				} else {
					ca = mixBilinear(p00>>24, p10>>24, p01>>24, p11>>24, tx, ty)
				}
				if ca == 0 {
					continue
				}
				x := x0 + i
				if b.mask != nil {
					ma := maskCoverage(b.mask, x, y)
					if ma == 0 {
						continue
					}
					if ma != 255 {
						cr, cg, cb, ca = cr*ma/255, cg*ma/255, cb*ma/255, ca*ma/255
						if ca == 0 {
							continue
						}
					}
				}
				if ca >= 255 {
					row[x] = 0xFF000000 | cr<<16 | cg<<8 | cb
				} else {
					row[x] = blendPremul(row[x], cr, cg, cb, ca)
				}
				st.Pixels++
			}
		} else {
			xs0, xs1 := r0, r1
			for i := 0; i < n; i++ {
				if !b.imgOK[i] {
					continue
				}
				ys0 := int(b.imgIdx0[i])
				ys1 := int(b.imgIdx1[i])
				yOff0 := ys0 * stride
				yOff1 := ys1 * stride
				p00 := pix[yOff0+xs0]
				p10 := pix[yOff0+xs1]
				p01 := pix[yOff1+xs0]
				p11 := pix[yOff1+xs1]
				tx, ty := rowW, b.imgW[i]
				cr := mixBilinear((p00>>16)&0xFF, (p10>>16)&0xFF, (p01>>16)&0xFF, (p11>>16)&0xFF, tx, ty)
				cg := mixBilinear((p00>>8)&0xFF, (p10>>8)&0xFF, (p01>>8)&0xFF, (p11>>8)&0xFF, tx, ty)
				cb := mixBilinear(p00&0xFF, p10&0xFF, p01&0xFF, p11&0xFF, tx, ty)
				var ca uint32
				if ((p00 & p10 & p01 & p11) >> 24) == 0xFF {
					ca = 255
				} else {
					ca = mixBilinear(p00>>24, p10>>24, p01>>24, p11>>24, tx, ty)
				}
				if ca == 0 {
					continue
				}
				x := x0 + i
				if b.mask != nil {
					ma := maskCoverage(b.mask, x, y)
					if ma == 0 {
						continue
					}
					if ma != 255 {
						cr, cg, cb, ca = cr*ma/255, cg*ma/255, cb*ma/255, ca*ma/255
						if ca == 0 {
							continue
						}
					}
				}
				if ca >= 255 {
					row[x] = 0xFF000000 | cr<<16 | cg<<8 | cb
				} else {
					row[x] = blendPremul(row[x], cr, cg, cb, ca)
				}
				st.Pixels++
			}
		}
		st.Spans++
	}
	return st
}

// drawImageAffineFast 处理翻转/90°旋转的双线性快路径。
func (b *Backend) drawImageAffineFast(dst *raster.Backing, img *render.ImageRef, cmd render.Command, clip geom.Rect, m geom.Matrix, swap bool) raster.Stats {
	var st raster.Stats
	lr := cmd.LocalRect
	if dst == nil || img == nil || img.W <= 0 || img.H <= 0 || len(img.Pix) == 0 || lr.W() <= 0 || lr.H() <= 0 {
		st.Degraded++
		return st
	}
	inv, ok := m.Invert()
	if !ok {
		st.Degraded++
		return st
	}
	x0, y0, x1, y1, ok := imageDrawBounds(dst, cmd.Rect, clip)
	if !ok {
		return st
	}
	sx := float32(img.W) / lr.W()
	sy := float32(img.H) / lr.H()
	return b.drawImageBilinearFast(dst, img, x0, y0, x1, y1, inv, lr, sx, sy, swap, true)
}

// drawImageTransformed 以完整仿射矩阵把位图绘制到 dst（逆映射逐像素采样）。
//
// 像素中心经 Matrix 逆变换回到本地目标矩形 LocalRect，再换算源像素坐标；
// 源采样/裁剪蒙版/预乘混色与轴对齐路径一致。LocalRect 外丢弃（旋转/翻转
// 后包围盒四角不产生拉边像素）。
func (b *Backend) drawImageTransformed(dst *raster.Backing, img *render.ImageRef, cmd render.Command, clip geom.Rect) raster.Stats {
	var st raster.Stats
	lr := cmd.LocalRect
	if dst == nil || img == nil || img.W <= 0 || img.H <= 0 || len(img.Pix) == 0 || lr.W() <= 0 || lr.H() <= 0 {
		st.Degraded++
		return st
	}
	inv, ok := cmd.Matrix.Invert()
	if !ok {
		st.Degraded++
		return st
	}
	x0, y0, x1, y1, ok := imageDrawBounds(dst, cmd.Rect, clip)
	if !ok {
		return st
	}
	sx := float32(img.W) / lr.W()
	sy := float32(img.H) / lr.H()
	invScale := inv.ScaleFactor()
	prefilter := cmd.Quality == render.ImageMipmap && (sx*invScale > 2 || sy*invScale > 2)
	if cmd.Quality == render.ImageBilinear {
		stride := img.Stride
		pix := img.Pix
		for y := y0; y < y1; y++ {
			row := dst.Row(y)
			yc := float32(y) + 0.5
			cy := inv.C * yc
			dy := inv.D * yc
			for x := x0; x < x1; x++ {
				xc := float32(x) + 0.5
				lpX := inv.A*xc + cy + inv.E
				lpY := inv.B*xc + dy + inv.F
				if lpX < lr.Min.X || lpX >= lr.Max.X || lpY < lr.Min.Y || lpY >= lr.Max.Y {
					continue
				}
				u := (lpX-lr.Min.X)*sx - 0.5
				v := (lpY-lr.Min.Y)*sy - 0.5
				fx := floorf(u)
				fy := floorf(v)
				ix, iy := int(fx), int(fy)
				c0 := clampCoord(ix, img.W)
				c1 := clampCoord(ix+1, img.W)
				r0 := clampCoord(iy, img.H)
				r1 := clampCoord(iy+1, img.H)
				row0 := pix[r0*stride:]
				row1 := pix[r1*stride:]
				p00 := row0[c0]
				p10 := row0[c1]
				p01 := row1[c0]
				p11 := row1[c1]
				tx := fixedWeight(u - fx)
				ty := fixedWeight(v - fy)
				cr := mixBilinear((p00>>16)&0xFF, (p10>>16)&0xFF, (p01>>16)&0xFF, (p11>>16)&0xFF, tx, ty)
				cg := mixBilinear((p00>>8)&0xFF, (p10>>8)&0xFF, (p01>>8)&0xFF, (p11>>8)&0xFF, tx, ty)
				cb := mixBilinear(p00&0xFF, p10&0xFF, p01&0xFF, p11&0xFF, tx, ty)
				var ca uint32
				if ((p00 & p10 & p01 & p11) >> 24) == 0xFF {
					ca = 255
				} else {
					ca = mixBilinear(p00>>24, p10>>24, p01>>24, p11>>24, tx, ty)
				}
				if ca == 0 {
					continue
				}
				if b.mask != nil {
					ma := maskCoverage(b.mask, x, y)
					if ma == 0 {
						continue
					}
					if ma != 255 {
						cr, cg, cb, ca = cr*ma/255, cg*ma/255, cb*ma/255, ca*ma/255
						if ca == 0 {
							continue
						}
					}
				}
				if ca >= 255 {
					row[x] = 0xFF000000 | cr<<16 | cg<<8 | cb
				} else {
					row[x] = blendPremul(row[x], cr, cg, cb, ca)
				}
				st.Pixels++
			}
			st.Spans++
		}
		return st
	}
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		yc := float32(y) + 0.5
		cy := inv.C * yc
		dy := inv.D * yc
		for x := x0; x < x1; x++ {
			xc := float32(x) + 0.5
			lpX := inv.A*xc + cy + inv.E
			lpY := inv.B*xc + dy + inv.F
			if lpX < lr.Min.X || lpX >= lr.Max.X || lpY < lr.Min.Y || lpY >= lr.Max.Y {
				continue
			}
			u := (lpX-lr.Min.X)*sx - 0.5
			v := (lpY-lr.Min.Y)*sy - 0.5
			var cr, cg, cb, ca uint32
			if cmd.Quality == render.ImageNearest {
				cr, cg, cb, ca = samplePremul(img, int(u+0.5), int(v+0.5))
			} else if prefilter {
				cr, cg, cb, ca = sampleBox2(img, u, v)
			} else {
				cr, cg, cb, ca = sampleBilinear(img, u, v)
			}
			if ca == 0 {
				continue
			}
			if b.mask != nil {
				ma := maskCoverage(b.mask, x, y)
				if ma == 0 {
					continue
				}
				if ma != 255 {
					cr, cg, cb, ca = cr*ma/255, cg*ma/255, cb*ma/255, ca*ma/255
					if ca == 0 {
						continue
					}
				}
			}
			if ca >= 255 {
				row[x] = 0xFF000000 | cr<<16 | cg<<8 | cb
			} else {
				row[x] = blendPremul(row[x], cr, cg, cb, ca)
			}
			st.Pixels++
		}
		st.Spans++
	}
	return st
}

func (b *Backend) drawImage(dst *raster.Backing, img *render.ImageRef, dstRect geom.Rect,
	q render.ImageQuality, clip geom.Rect) raster.Stats {
	var st raster.Stats
	if dst == nil || img == nil || img.W <= 0 || img.H <= 0 || len(img.Pix) == 0 {
		st.Degraded++
		return st
	}
	x0, y0, x1, y1, ok := imageDrawBounds(dst, dstRect, clip)
	if !ok {
		return st
	}
	sx := float32(img.W) / dstRect.W()
	sy := float32(img.H) / dstRect.H()
	if q == render.ImageBilinear {
		return b.drawImageBilinearFast(dst, img, x0, y0, x1, y1,
			geom.Identity, dstRect, sx, sy, false, false)
	}

	prefilter := q == render.ImageMipmap && (sx > 2 || sy > 2)
	for y := y0; y < y1; y++ {
		v := (float32(y)+0.5-dstRect.Min.Y)*sy - 0.5
		row := dst.Row(y)
		for x := x0; x < x1; x++ {
			u := (float32(x)+0.5-dstRect.Min.X)*sx - 0.5
			var cr, cg, cb, ca uint32
			if q == render.ImageNearest {
				cr, cg, cb, ca = samplePremul(img, int(u+0.5), int(v+0.5))
			} else if prefilter {
				cr, cg, cb, ca = sampleBox2(img, u, v)
			} else {
				cr, cg, cb, ca = sampleBilinear(img, u, v)
			}
			if ca == 0 {
				continue
			}
			if b.mask != nil {
				ma := maskCoverage(b.mask, x, y)
				if ma == 0 {
					continue
				}
				if ma != 255 {
					cr, cg, cb, ca = cr*ma/255, cg*ma/255, cb*ma/255, ca*ma/255
					if ca == 0 {
						continue
					}
				}
			}
			if ca >= 255 {
				row[x] = 0xFF000000 | cr<<16 | cg<<8 | cb
			} else {
				row[x] = blendPremul(row[x], cr, cg, cb, ca)
			}
			st.Pixels++
		}
		st.Spans++
	}
	return st
}

// clampCoord 把源坐标夹到 [0, n-1]（边缘延展）。
func clampCoord(v, n int) int {
	if v < 0 {
		return 0
	}
	if v >= n {
		return n - 1
	}
	return v
}

// samplePremul 取单个源像素（预乘 BGRA）。
func samplePremul(img *render.ImageRef, x, y int) (r, g, b, a uint32) {
	x = clampCoord(x, img.W)
	y = clampCoord(y, img.H)
	p := img.Pix[y*img.Stride+x]
	return (p >> 16) & 0xFF, (p >> 8) & 0xFF, p & 0xFF, p >> 24
}

// sampleBilinear 在源空间做双线性插值（float 精确参考实现；热路径已改用
// 逐列预计算 + 8 位定点插值，此函数保留作单测参考）。
func sampleBilinear(img *render.ImageRef, u, v float32) (r, g, b, a uint32) {
	fx := floorf(u)
	fy := floorf(v)
	tx := u - fx
	ty := v - fy
	ix, iy := int(fx), int(fy)

	r00, g00, b00, a00 := samplePremul(img, ix, iy)
	r10, g10, b10, a10 := samplePremul(img, ix+1, iy)
	r01, g01, b01, a01 := samplePremul(img, ix, iy+1)
	r11, g11, b11, a11 := samplePremul(img, ix+1, iy+1)

	mix := func(p00, p10, p01, p11 uint32) uint32 {
		top := float32(p00)*(1-tx) + float32(p10)*tx
		bot := float32(p01)*(1-tx) + float32(p11)*tx
		return uint32(top*(1-ty) + bot*ty + 0.5)
	}
	return mix(r00, r10, r01, r11), mix(g00, g10, g01, g11),
		mix(b00, b10, b01, b11), mix(a00, a10, a01, a11)
}

// sampleBox2 对 2×2 源像素做盒式平均（mipmap 的廉价近似）。
func sampleBox2(img *render.ImageRef, u, v float32) (r, g, b, a uint32) {
	ix, iy := int(floorf(u)), int(floorf(v))
	r00, g00, b00, a00 := samplePremul(img, ix, iy)
	r10, g10, b10, a10 := samplePremul(img, ix+1, iy)
	r01, g01, b01, a01 := samplePremul(img, ix, iy+1)
	r11, g11, b11, a11 := samplePremul(img, ix+1, iy+1)
	return (r00 + r10 + r01 + r11 + 2) / 4,
		(g00 + g10 + g01 + g11 + 2) / 4,
		(b00 + b10 + b01 + b11 + 2) / 4,
		(a00 + a10 + a01 + a11 + 2) / 4
}

// rrectMask 返回圆角矩形裁剪蒙版（按（矩形, scissor）缓存）。
//
// 圆角裁剪是逐帧高频操作（进度填充/卡片圆角裁剪）：键命中时直接复用
// 覆盖率像素，不再重建。缓存满了整体清空（蒙版都是小盒，代价可控）。
func (b *Backend) rrectMask(rc geom.Rect, radius float32, clip geom.Rect) *clipMask {
	clipKey := clip
	if !clip.IsEmpty() && !rc.IsEmpty() && clip.ContainsRect(rc) {
		// 圆角矩形完整落在 scissor 内：蒙版与 scissor 无关，用规范键命中
		// （滚动页里同一个药丸跨帧跨 scissor 也能复用）。空 scissor 不参与
		// 规范化——否则空盒蒙版会被正常帧命中（填充整块消失）。
		clipKey = geom.ZeroRect
	}
	key := maskKey{rect: rc, clip: clipKey, radius: radius}
	if b.maskCache != nil {
		if m := b.maskCache[key]; m != nil {
			return m
		}
	}
	b.maskPath.Reset().AddRRect(rc, radius)
	m := b.buildPathMask(&b.maskPath, geom.Identity, clip)
	if m.w <= 0 || m.h <= 0 {
		return m // 空蒙版不缓存（degenerate 帧不得污染规范键）
	}
	if b.maskCache == nil || len(b.maskCache) >= maskCacheMax || b.maskCacheBytes+len(m.pix) > 8<<20 {
		b.maskCache = make(map[maskKey]*clipMask, maskCacheMax)
		b.maskCacheBytes = 0
	}
	b.maskCache[key] = m
	b.maskCacheBytes += len(m.pix)
	return m
}

// buildPathMask 把一条裁剪路径光栅化成盒式覆盖率蒙版（0..255）。
//
// 为什么复用 filler：路径裁剪的覆盖率语义必须和填充完全一致（同样的
// 子扫描线与填充规则），否则"填出来的形状"和"裁出来的形状"会在边缘
// 差半像素，表现为一圈毛边。这里渲染到一张**包围盒大小**的临时缓冲
// 再取 alpha——蒙版只覆盖包围盒（盒式寻址），不再整帧分配；暂存缓冲
// 按尺寸复用（逐帧圆角裁剪：小进度药丸每帧都要裁一次）。
func (b *Backend) buildPathMask(p *render.Path, m geom.Matrix, clip geom.Rect) *clipMask {
	if p == nil {
		return nil
	}
	box := m.MapRect(p.Bounds()).Intersect(clip).RoundOut()
	if box.IsEmpty() {
		// 完全在裁剪外：返回空蒙版（等价于什么都不画）。
		return &clipMask{}
	}
	bw, bh := int(box.W()), int(box.H())
	if bw <= 0 || bh <= 0 {
		return &clipMask{}
	}
	tmp := b.maskTmp
	if tmp == nil || tmp.W() != bw || tmp.H() != bh {
		tmp = raster.NewBacking(bw, bh)
		if tmp == nil {
			return &clipMask{}
		}
		b.maskTmp = tmp
	} else {
		tmp.Clear()
	}
	b.maskFill.reset()
	if b.maskFill.wmul == 0 {
		b.maskFill.wmul = 1 // 零值 Backend（测试直构）的覆盖率采样权重
	}
	b.maskFill.aa = true
	b.maskFill.mask = nil
	// 路径先按矩阵映射，再平移到包围盒局部坐标。
	m2 := geom.Translate(-box.Min.X, -box.Min.Y).Concat(m)
	polys := p.Flatten(b.tol, nil)
	for _, pl := range polys {
		b.maskFill.addPolyline(b.transform(pl.Pts, m2))
	}
	paint := render.Fill(geom.RGBA(255, 255, 255))
	b.maskFill.fill(tmp, geom.RectXYWH(0, 0, float32(bw), float32(bh)), render.NonZero, &paint, geom.Identity)

	out := make([]uint8, bw*bh)
	src := tmp.Pix()
	for i := range out {
		out[i] = uint8(src[i] >> 24)
	}
	return &clipMask{pix: out, x: int(box.Min.X), y: int(box.Min.Y), w: bw, h: bh}
}
