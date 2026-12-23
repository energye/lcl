package software

// 解析圆角矩形（SDF）按行扫描光栅：圆角矩形是卡片/按钮/输入框/滑块的
// 大头（每帧大面积），逐像素求 SDF 代价过高。本文件按行解析左右边界：
// 内区整行铺色，仅圆角带与边沿求覆盖率。
//
// 圆角带不能用"行中心左右边界 + 整行铺色"：圆角弧在近水平/近垂直处
// 一行内的覆盖率沿 x/y 连续变化（圆角底部一行会从弧顶平滑衰减），
// 行中心离散化会把圆角画成直角/长横线（按钮底投影右下圆角实证）。
// 因此圆角盒内像素走四分之一圆-矩形交集的**解析面积覆盖率**（等比
// 缩放）；仅弧线邻域求解析式、中心距边 >0.75px 快判满/空，非等比缩放
// 或多圆角盒重叠时才退回 8×8 子采样兜底——任意半径/DPI 的数学圆角与
// 整屏重绘性能同时成立。

import (
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// rrRowBounds 返回设备空间某一行的左右解析边界（含圆角收窄）。
func rrRowBounds(d geom.Rect, rad [4]float32, fy float32) (left, right float32) {
	cx0, cy0 := d.Min.X+rad[0], d.Min.Y+rad[0] // 左上圆心
	cx1, cy1 := d.Max.X-rad[1], d.Min.Y+rad[1] // 右上圆心
	cx2, cy2 := d.Max.X-rad[2], d.Max.Y-rad[2] // 右下圆心
	cx3, cy3 := d.Min.X+rad[3], d.Max.Y-rad[3] // 左下圆心
	left, right = d.Min.X, d.Max.X
	if fy < cy0 && rad[0] > 0 {
		dy := cy0 - fy
		if dy < rad[0] {
			left = cx0 - sqrt32(rad[0]*rad[0]-dy*dy)
		}
	} else if fy > cy3 && rad[3] > 0 {
		dy := fy - cy3
		if dy < rad[3] {
			left = cx3 - sqrt32(rad[3]*rad[3]-dy*dy)
		}
	}
	if fy < cy1 && rad[1] > 0 {
		dy := cy1 - fy
		if dy < rad[1] {
			right = cx1 + sqrt32(rad[1]*rad[1]-dy*dy)
		}
	} else if fy > cy2 && rad[2] > 0 {
		dy := fy - cy2
		if dy < rad[2] {
			right = cx2 + sqrt32(rad[2]*rad[2]-dy*dy)
		}
	}
	return
}

func sqrt32(v float32) float32 {
	if v <= 0 {
		return 0
	}
	return float32(math.Sqrt(float64(v)))
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mini(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type anaPaint struct {
	base       uint32
	sr, sg, sb uint32
	sa         uint32
	opaque     bool
}

func newAnaPaint(p *render.Paint) anaPaint {
	base := p.Color.PremulBGRA()
	return anaPaint{base: base, sa: base >> 24,
		sr: (base >> 16) & 0xFF, sg: (base >> 8) & 0xFF, sb: base & 0xFF,
		opaque: p.IsOpaque()}
}

// diskRectArea 返回矩形 [u0,u1]×[v0,v1] 与四分之一圆 u,v≥0、u²+v²≤R²
// 的交集面积（解析积分）。
func diskRectArea(u0, u1, v0, v1, R float64) float64 {
	if R <= 0 {
		return 0
	}
	a := math.Max(u0, 0)
	b := u1
	c := math.Max(v0, 0)
	d := v1
	if b <= a || d <= c || a >= R || c >= R {
		return 0
	}
	hi := math.Min(b, math.Sqrt(R*R-c*c))
	if hi <= a {
		return 0
	}
	area := 0.0
	start := a
	if d < R {
		uc := math.Sqrt(R*R - d*d)
		if uc > start {
			e := math.Min(hi, uc)
			area += (d - c) * (e - start)
			start = e
		}
	}
	if start < hi {
		prim := func(u float64) float64 {
			if u > R {
				u = R
			}
			q := math.Sqrt(math.Max(R*R-u*u, 0))
			return 0.5 * (u*q + R*R*math.Asin(u/R))
		}
		area += prim(hi) - prim(start) - c*(hi-start)
	}
	if area < 0 {
		return 0
	}
	return area
}

// cornerUV 把像素 [x,x+1]×[y,y+1] 映射到圆角象限坐标（u/v 向外为正）。
func cornerUV(x, y int, corner int, cx, cy float64) (u0, u1, v0, v1 float64) {
	xa, xb := float64(x), float64(x+1)
	ya, yb := float64(y), float64(y+1)
	switch corner {
	case 0: // TL
		return cx - xb, cx - xa, cy - yb, cy - ya
	case 1: // TR
		return xa - cx, xb - cx, cy - yb, cy - ya
	case 2: // BR
		return xa - cx, xb - cx, ya - cy, yb - cy
	default: // BL
		return cx - xb, cx - xa, ya - cy, yb - cy
	}
}

// cornerFillCov 返回设备像素 [x,x+1]×[y,y+1]（先交 clip）在圆角矩形
// 单个圆角（tl/tr/br/bl = 0..3，设备半径 R）下的精确面积覆盖率。
// 像素可跨圆心/分数边：P∩矩形 − 象限区 + 象限圆面积。
func cornerFillCov(x, y int, corner int, rect geom.Rect, R float32, clip geom.Rect) float32 {
	fx0, fx1 := float64(x), float64(x+1)
	fy0, fy1 := float64(y), float64(y+1)
	r := float64(R)
	cx0, cy0 := float64(rect.Min.X)+r, float64(rect.Min.Y)+r
	cx1, cy1 := float64(rect.Max.X)-r, float64(rect.Max.Y)-r
	cx, cy := cx1, cy1
	switch corner {
	case 0:
		cx, cy = cx0, cy0
	case 1:
		cx, cy = cx1, cy0
	case 3:
		cx, cy = cx0, cy1
	}
	u0, u1, v0, v1 := cornerUV(x, y, corner, cx, cy)
	inside := fx0 >= float64(rect.Min.X) && fx1 <= float64(rect.Max.X) &&
		fy0 >= float64(rect.Min.Y) && fy1 <= float64(rect.Max.Y) &&
		fx0 >= float64(clip.Min.X) && fx1 <= float64(clip.Max.X) &&
		fy0 >= float64(clip.Min.Y) && fy1 <= float64(clip.Max.Y)
	if inside && r > 0 && u0 >= 0 && v0 >= 0 {
		cov := diskRectArea(u0, u1, v0, v1, r)
		if cov <= 0 {
			return 0
		}
		if cov >= 1 {
			return 1
		}
		return float32(cov)
	}
	xa := math.Max(fx0, float64(clip.Min.X))
	xb := math.Min(fx1, float64(clip.Max.X))
	ya := math.Max(fy0, float64(clip.Min.Y))
	yb := math.Min(fy1, float64(clip.Max.Y))
	xa = math.Max(xa, float64(rect.Min.X))
	xb = math.Min(xb, float64(rect.Max.X))
	ya = math.Max(ya, float64(rect.Min.Y))
	yb = math.Min(yb, float64(rect.Max.Y))
	if xb <= xa || yb <= ya {
		return 0
	}
	total := (xb - xa) * (yb - ya)
	if r <= 0 {
		return float32(total)
	}
	switch corner {
	case 0: // TL
		u0, u1 = cx0-xb, cx0-xa
		v0, v1 = cy0-yb, cy0-ya
	case 1: // TR
		u0, u1 = xa-cx1, xb-cx1
		v0, v1 = cy0-yb, cy0-ya
	case 2: // BR
		u0, u1 = xa-cx1, xb-cx1
		v0, v1 = ya-cy1, yb-cy1
	default: // BL
		u0, u1 = cx0-xb, cx0-xa
		v0, v1 = ya-cy1, yb-cy1
	}
	qL, qR := math.Max(u0, 0), u1
	qB, qT := math.Max(v0, 0), v1
	qArea := 0.0
	if qR > qL && qT > qB {
		qArea = (qR - qL) * (qT - qB)
	}
	cov := total - qArea + diskRectArea(u0, u1, v0, v1, r)
	if cov <= 0 {
		return 0
	}
	if cov >= 1 {
		return 1
	}
	return float32(cov)
}

// rrectSubCov 以 8×8 子采样求圆角带内单像素覆盖率（非等比缩放或多
// 圆角盒重叠时的兜底；常规轴对齐等比缩放走解析面积）。
// 样本需同时位于有效裁剪域内：shapes 由 SDF 判定，clip 处理分数裁剪边。
func rrectSubCov(x, y int, inv geom.Matrix, rect geom.Rect, radii [4]float32,
	scale float32, clip geom.Rect, stroke bool, hwDev float32) float32 {
	const n = 8
	const invN = 1.0 / float32(n)
	hits := 0
	for j := 0; j < n; j++ {
		sy := float32(y) + (float32(j)+0.5)*invN
		if sy < clip.Min.Y || sy >= clip.Max.Y {
			continue
		}
		for i := 0; i < n; i++ {
			sx := float32(x) + (float32(i)+0.5)*invN
			if sx < clip.Min.X || sx >= clip.Max.X {
				continue
			}
			p := inv.MapPoint(geom.Pt(sx, sy))
			d := rrectDist(rect, radii, p.X, p.Y) * scale
			if stroke {
				d = absf(d) - hwDev
			}
			if d <= 0 {
				hits++
			}
		}
	}
	return float32(hits) / float32(n*n)
}

// rasterRRectAnalytic 是圆角矩形填充/边框的按行解析光栅。
// stroke=false 为填充；stroke=true 时按线宽 hw（设备）画边框带。
func rasterRRectAnalytic(dst *raster.Backing, paint *render.Paint, clip geom.Rect,
	rect geom.Rect, radii [4]float32, m geom.Matrix, stroke bool, hwLocal float32) (raster.Stats, bool) {
	var st raster.Stats
	if m.B != 0 || m.C != 0 || m.A <= 0 || m.D <= 0 {
		return st, false // 旋转/镜像走通用每像素路径
	}
	ap := newAnaPaint(paint)
	if ap.sa == 0 {
		return st, true
	}
	de := geom.RectLTRB(m.A*rect.Min.X+m.E, m.D*rect.Min.Y+m.F, m.A*rect.Max.X+m.E, m.D*rect.Max.Y+m.F)
	distScale := (m.A + m.D) * 0.5
	var hwDev, pad float32
	if stroke {
		hwDev = hwLocal * distScale
		pad = hwDev + 1
	}
	d := de.Expand(pad).Intersect(clip).Intersect(dst.Bounds())
	if d.IsEmpty() {
		return st, true
	}
	// 半开裁剪域（像素列区间 [xLo,xHi)）：clip 右边/下边为排他界。
	xLo := int(floorf(d.Min.X))
	xHi := int(d.Max.X)
	if float32(xHi) < d.Max.X {
		xHi++
	}
	yLo := int(floorf(d.Min.Y))
	yHi := int(d.Max.Y)
	if float32(yHi) < d.Max.Y {
		yHi++
	}
	var rad [4]float32
	for i := range rad {
		rad[i] = radii[i] * distScale
	}
	inv, ok := m.Invert()
	if !ok {
		return st, false
	}
	distAt := func(x, y int) float32 {
		p := inv.MapPoint(geom.Pt(float32(x)+0.5, float32(y)+0.5))
		return rrectDist(rect, radii, p.X, p.Y) * distScale
	}
	// 四个圆角盒（设备空间）：盒内像素走子采样面积覆盖率。
	var boxes [4]geom.Rect
	if rad[0] > 0 {
		boxes[0] = geom.RectLTRB(de.Min.X, de.Min.Y, de.Min.X+rad[0], de.Min.Y+rad[0])
	}
	if rad[1] > 0 {
		boxes[1] = geom.RectLTRB(de.Max.X-rad[1], de.Min.Y, de.Max.X, de.Min.Y+rad[1])
	}
	if rad[2] > 0 {
		boxes[2] = geom.RectLTRB(de.Max.X-rad[2], de.Max.Y-rad[2], de.Max.X, de.Max.Y)
	}
	if rad[3] > 0 {
		boxes[3] = geom.RectLTRB(de.Min.X, de.Max.Y-rad[3], de.Min.X+rad[3], de.Max.Y)
	}
	strokeBoxes := boxes
	if stroke && hwDev > 0 {
		for i := range strokeBoxes {
			if !strokeBoxes[i].IsEmpty() {
				strokeBoxes[i] = strokeBoxes[i].Expand(hwDev)
			}
		}
	}
	const centerClear = float32(0.75) // 中心 SDF 距边 > 半个像素对角线：整像素必在/必外
	uniformScale := absf(m.A-m.D) <= 1e-4*maxf(m.A, m.D)
	clipCuts := func(x, y int) bool {
		return float32(x) < clip.Min.X || float32(x+1) > clip.Max.X ||
			float32(y) < clip.Min.Y || float32(y+1) > clip.Max.Y
	}
	clipFrac := clip.Min.X != float32(int(clip.Min.X)) || clip.Max.X != float32(int(clip.Max.X)) ||
		clip.Min.Y != float32(int(clip.Min.Y)) || clip.Max.Y != float32(int(clip.Max.Y))
	// 设备空间圆角圆心（等比缩放时与 SDF 圆心一致）。
	var centers [4]geom.Point
	if rad[0] > 0 {
		centers[0] = geom.Pt(de.Min.X+rad[0], de.Min.Y+rad[0])
	}
	if rad[1] > 0 {
		centers[1] = geom.Pt(de.Max.X-rad[1], de.Min.Y+rad[1])
	}
	if rad[2] > 0 {
		centers[2] = geom.Pt(de.Max.X-rad[2], de.Max.Y-rad[2])
	}
	if rad[3] > 0 {
		centers[3] = geom.Pt(de.Min.X+rad[3], de.Max.Y-rad[3])
	}
	// cornerSDF 直接按设备圆心/圆角算角内像素中心的边界距离（等比缩放，
	// 免 matrix 反查/通用圆角 SDF）。
	cornerSDF := func(x, y, ci int) float32 {
		px, py := float32(x)+0.5, float32(y)+0.5
		inDist := minf(minf(px-de.Min.X, de.Max.X-px), minf(py-de.Min.Y, de.Max.Y-py))
		var ox, oy float32
		switch ci {
		case 0:
			ox, oy = centers[0].X-px, centers[0].Y-py
		case 1:
			ox, oy = px-centers[1].X, centers[1].Y-py
		case 2:
			ox, oy = px-centers[2].X, py-centers[2].Y
		default:
			ox, oy = centers[3].X-px, py-centers[3].Y
		}
		if ox > 0 && oy > 0 {
			return sqrt32(ox*ox+oy*oy) - rad[ci]
		}
		return -inDist
	}
	fillCornerCov := func(x, y, ci int) float32 {
		if !uniformScale || ci < 0 {
			return rrectSubCov(x, y, inv, rect, radii, distScale, clip, false, 0)
		}
		d0 := cornerSDF(x, y, ci)
		if !clipFrac || !clipCuts(x, y) {
			if d0 <= -centerClear {
				return 1
			}
			if d0 >= centerClear {
				return 0
			}
		}
		return cornerFillCov(x, y, ci, de, rad[ci], clip)
	}
	strokeCornerCov := func(x, y, ci int) float32 {
		if !uniformScale || ci < 0 {
			return rrectSubCov(x, y, inv, rect, radii, distScale, clip, true, hwDev)
		}
		d0 := absf(cornerSDF(x, y, ci)) - hwDev
		if !clipFrac || !clipCuts(x, y) {
			if d0 <= -centerClear {
				return 1
			}
			if d0 >= centerClear {
				return 0
			}
		}
		outer := de.Expand(hwDev)
		ri := rad[ci] - hwDev
		if ri > 0 {
			fx0, fx1 := float32(x), float32(x+1)
			fy0, fy1 := float32(y), float32(y+1)
			if fx0 >= outer.Min.X && fx1 <= outer.Max.X &&
				fy0 >= outer.Min.Y && fy1 <= outer.Max.Y &&
				fx0 >= clip.Min.X && fx1 <= clip.Max.X &&
				fy0 >= clip.Min.Y && fy1 <= clip.Max.Y {
				c := centers[ci]
				u0, u1, v0, v1 := cornerUV(x, y, ci, float64(c.X), float64(c.Y))
				if u0 >= 0 && v0 >= 0 {
					covO := diskRectArea(u0, u1, v0, v1, float64(rad[ci]+hwDev))
					covI := diskRectArea(u0, u1, v0, v1, float64(ri))
					cf := covO - covI
					if cf <= 0 {
						return 0
					}
					if cf >= 1 {
						return 1
					}
					return float32(cf)
				}
			}
		}
		covO := cornerFillCov(x, y, ci, outer, rad[ci]+hwDev, clip)
		var covI float32
		inner := de.Expand(-hwDev)
		if inner.W() > 0 && inner.H() > 0 {
			if ri < 0 {
				ri = 0
			}
			covI = cornerFillCov(x, y, ci, inner, ri, clip)
		}
		cf := covO - covI
		if cf <= 0 {
			return 0
		}
		if cf >= 1 {
			return 1
		}
		return cf
	}
	blendRowCov := func(row []uint32, x int, cf float32) bool {
		if cf <= 0 {
			return false
		}
		if cf > 1 {
			cf = 1
		}
		if cf >= 0.999 {
			if ap.sa == 255 && ap.opaque {
				row[x] = ap.base
				return true
			}
			row[x] = blendPremul(row[x], ap.sr, ap.sg, ap.sb, ap.sa)
			return true
		}
		pr, pg, pb, pa := premulCoverage(ap.sr, ap.sg, ap.sb, ap.sa, cf)
		if pa == 0 {
			return false
		}
		row[x] = blendPremul(row[x], pr, pg, pb, pa)
		return true
	}
	// fill 段：非圆角带内整行按 covY + 水平精确覆盖铺色。
	emitFillRun := func(row []uint32, xa, xb int, covY float32) {
		if xa >= xb {
			return
		}
		full0 := int(ceilf(de.Min.X))
		full1 := int(floorf(de.Max.X))
		lEnd := mini(xb, maxi(xa, full0))
		for x := xa; x < lEnd; x++ {
			cf := covY * coverageAxis(float32(x), de.Min.X, de.Max.X)
			if blendRowCov(row, x, cf) {
				st.Pixels++
			}
		}
		b0 := maxi(xa, full0)
		b1 := mini(xb, full1)
		if b0 < b1 {
			if covY >= 0.999 {
				blendFull(row, b0, b1, ap.base, ap.sr, ap.sg, ap.sb, ap.sa, ap.opaque)
				st.Pixels += b1 - b0
			} else {
				for x := b0; x < b1; x++ {
					if blendRowCov(row, x, covY) {
						st.Pixels++
					}
				}
			}
		}
		rStart := maxi(lEnd, maxi(xa, mini(xb, full1)))
		for x := rStart; x < xb; x++ {
			cf := covY * coverageAxis(float32(x), de.Min.X, de.Max.X)
			if blendRowCov(row, x, cf) {
				st.Pixels++
			}
		}
	}
	type xspan struct{ a, b, ci int }
	var spans [4]xspan
	y0 := int(floorf(d.Min.Y))
	y1 := int(ceilf(d.Max.Y))
	for y := y0; y < y1; y++ {
		if y < 0 || y >= dst.H() || y < yLo || y >= yHi {
			continue
		}
		row := dst.Row(y)
		fy := float32(y) + 0.5
		if fy < d.Min.Y-0.5 || fy >= d.Max.Y+0.5 {
			continue
		}
		// 垂直方向覆盖率（上下分数边为部分覆盖行）。
		covY := minf(fy+0.5, d.Max.Y) - maxf(fy-0.5, d.Min.Y)
		if covY < 0 {
			covY = 0
		}
		if covY > 1 {
			covY = 1
		}
		if covY == 0 {
			continue
		}
		if stroke {
			// 边框带：左右两列带 + 上下横带；圆角盒内子采样，直线边 SDF。
			var xo, xi [4]float32
			for i := range rad {
				xo[i] = rad[i] + hwDev
				xi[i] = rad[i] - hwDev
				if xi[i] < 0 {
					xi[i] = 0
				}
			}
			oL, oR := rrRowBounds(de.Expand(hwDev), xo, fy)
			iL, iR := rrRowBounds(de.Expand(-hwDev), xi, fy)
			xl0 := int(floorf(oL)) - 1
			xl1 := int(ceilf(iL)) + 1
			xr0 := int(floorf(iR)) - 1
			xr1 := int(ceilf(oR)) + 1
			inTopBottom := fy < de.Min.Y+2*hwDev || fy >= de.Max.Y-2*hwDev
			type cspan struct{ a, b, ci int }
			var cspans [4]cspan
			ncs := 0
			for i := range strokeBoxes {
				b := strokeBoxes[i]
				if b.IsEmpty() || float32(y+1) <= b.Min.Y || float32(y) >= b.Max.Y {
					continue
				}
				cspans[ncs] = cspan{int(floorf(b.Min.X)), int(ceilf(b.Max.X)), i}
				ncs++
			}
			if ncs > 1 {
				for i := 1; i < ncs; i++ {
					cur := cspans[i]
					j := i - 1
					for j >= 0 && cspans[j].a > cur.a {
						cspans[j+1] = cspans[j]
						j--
					}
					cspans[j+1] = cur
				}
				w := 1
				for i := 1; i < ncs; i++ {
					if cspans[i].a < cspans[w-1].b {
						if cspans[i].ci != cspans[w-1].ci {
							cspans[w-1].ci = -1
						}
						if cspans[i].b > cspans[w-1].b {
							cspans[w-1].b = cspans[i].b
						}
					} else {
						cspans[w] = cspans[i]
						w++
					}
				}
				ncs = w
			}
			strokePx := func(x int) {
				if x < xLo || x >= xHi || x < 0 || x >= len(row) || x >= dst.W() {
					return
				}
				var cf float32
				ci := -2
				for j := 0; j < ncs; j++ {
					if x >= cspans[j].a && x < cspans[j].b {
						ci = cspans[j].ci
						break
					}
				}
				if ci != -2 {
					if ci >= 0 {
						cf = strokeCornerCov(x, y, ci)
					} else {
						cf = rrectSubCov(x, y, inv, rect, radii, distScale, clip, true, hwDev)
					}
				} else {
					d0 := absf(distAt(x, y)) - hwDev
					cf = (0.5 - d0) * covY
				}
				if blendRowCov(row, x, cf) {
					st.Pixels++
				}
			}
			if inTopBottom {
				for x := maxi(xl0, 0); x < xr1 && x < dst.W(); x++ {
					strokePx(x)
				}
			} else {
				for x := maxi(xl0, 0); x < xl1 && x < dst.W(); x++ {
					strokePx(x)
				}
				for x := maxi(xr0, 0); x < xr1 && x < dst.W(); x++ {
					strokePx(x)
				}
			}
			st.Spans++
			continue
		}
		// 填充：先收集本行相交的圆角像素列区间（合并去重）。
		ns := 0
		for i := range boxes {
			b := boxes[i]
			if b.IsEmpty() || fy+0.5 <= b.Min.Y || fy-0.5 >= b.Max.Y {
				continue
			}
			a := int(floorf(b.Min.X))
			bb := int(ceilf(b.Max.X))
			spans[ns] = xspan{a, bb, i}
			ns++
		}
		if ns > 1 {
			for i := 1; i < ns; i++ {
				cur := spans[i]
				j := i - 1
				for j >= 0 && spans[j].a > cur.a {
					spans[j+1] = spans[j]
					j--
				}
				spans[j+1] = cur
			}
			w := 1
			for i := 1; i < ns; i++ {
				if spans[i].a < spans[w-1].b {
					if spans[i].ci != spans[w-1].ci {
						spans[w-1].ci = -1
					}
					if spans[i].b > spans[w-1].b {
						spans[w-1].b = spans[i].b
					}
				} else {
					spans[w] = spans[i]
					w++
				}
			}
			ns = w
		}
		xa := maxi(int(floorf(de.Min.X)), xLo)
		xb := mini(int(ceilf(de.Max.X)), xHi)
		if xa < 0 {
			xa = 0
		}
		if xb > dst.W() {
			xb = dst.W()
		}
		if xa >= xb {
			continue
		}
		if ns == 0 {
			emitFillRun(row, xa, xb, covY)
			st.Spans++
			continue
		}
		cursor := xa
		for i := 0; i < ns; i++ {
			sa := maxi(spans[i].a, xa)
			sb := mini(spans[i].b, xb)
			if sb <= sa {
				continue
			}
			if sa > cursor {
				emitFillRun(row, cursor, mini(sa, xb), covY)
			}
			if sa < cursor {
				sa = cursor
			}
			for x := sa; x < sb; x++ {
				var cf float32
				if spans[i].ci >= 0 {
					cf = fillCornerCov(x, y, spans[i].ci)
				} else {
					cf = rrectSubCov(x, y, inv, rect, radii, distScale, clip, false, 0)
				}
				if blendRowCov(row, x, cf) {
					st.Pixels++
				}
			}
			if sb > cursor {
				cursor = sb
			}
		}
		if cursor < xb {
			emitFillRun(row, cursor, xb, covY)
		}
		st.Spans++
	}
	return st, true
}
