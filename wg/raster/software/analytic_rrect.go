package software

// 解析圆角矩形（SDF）按行扫描光栅：圆角矩形是卡片/按钮/输入框/滑块的
// 大头（每帧大面积），逐像素求 SDF 代价过高。本文件按行解析左右边界：
// 内区整行铺色，仅边界 1 列（填充）/线宽带内（边框）求精确 SDF 覆盖率。
// 任意半径、任意 DPI 都是数学圆角（与 analytic.go 的裁剪/圆环同口径）。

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
	var hwDev, pad float32
	if stroke {
		hwDev = hwLocal * ((m.A + m.D) * 0.5)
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
	sx, sy := m.A, m.D
	for i := range radii {
		rad[i] = radii[i] * ((sx + sy) * 0.5)
	}
	inv, ok := m.Invert()
	if !ok {
		return st, false
	}
	distAt := func(x, y int) float32 {
		p := inv.MapPoint(geom.Pt(float32(x)+0.5, float32(y)+0.5))
		return rrectDist(rect, radii, p.X, p.Y) * ((sx + sy) * 0.5)
	}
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
		blendCov := func(x int, distDev, scroll float32) bool {
			if x < xLo || x >= xHi {
				return false
			}
			cf := (0.5 - distDev) * covY * scroll
			if cf <= 0 {
				return false
			}
			if cf > 1 {
				cf = 1
			}
			a := uint32(cf*float32(ap.sa) + 0.5)
			if a == 0 {
				return false
			}
			row[x] = blendPremul(row[x], ap.sr*a/255, ap.sg*a/255, ap.sb*a/255, a)
			return true
		}
		fullCov := func(x int) {
			if x < xLo || x >= xHi || x >= len(row) || x < 0 {
				return
			}
			a := uint32(covY*float32(ap.sa) + 0.5)
			if a == 0 {
				return
			}
			if a >= ap.sa && ap.sa == 255 && ap.opaque {
				row[x] = ap.base
				return
			}
			row[x] = blendPremul(row[x], ap.sr*a/255, ap.sg*a/255, ap.sb*a/255, a)
		}
		left, right := rrRowBounds(de, rad, fy)
		if stroke {
			// 边框带：左右两列带 + 上下横带，全部用 SDF 精确覆盖率。
			// 外/内边界必须按「半径 ± hw 的解析弧」求交：外弧在某行的
			// 横向延展是 sqrt((rad+hw)²−dy²)，不是 fill 边界平移 hw
			// （后者的斜率近似在弧形顶部会漏掉整个外沿半带）。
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
			if inTopBottom {
				for x := maxi(xl0, 0); x < xr1 && x < dst.W(); x++ {
					if blendCov(x, absf(distAt(x, y))-hwDev, 1) {
						st.Pixels++
					}
				}
			} else {
				for x := maxi(xl0, 0); x < xl1 && x < dst.W(); x++ {
					if blendCov(x, absf(distAt(x, y))-hwDev, 1) {
						st.Pixels++
					}
				}
				for x := maxi(xr0, 0); x < xr1 && x < dst.W(); x++ {
					if blendCov(x, absf(distAt(x, y))-hwDev, 1) {
						st.Pixels++
					}
				}
			}
			st.Spans++
			continue
		}
		// 填充：边界列 SDF + 内区整行。
		lf := int(floorf(left))
		rf := int(floorf(right))
		xStart := lf
		if left != float32(lf) { // 亚像素左边界：边界列单独求覆盖率
			if blendCov(lf, distAt(lf, y), 1) {
				st.Pixels++
			}
			xStart = lf + 1
		}
		xEnd := rf
		if right != float32(rf) { // 亚像素右边界：rf 为部分覆盖列
			if blendCov(rf, distAt(rf, y), 1) {
				st.Pixels++
			}
		}
		xs, xe := clampInt(xStart, 0, dst.W()), clampInt(xEnd, 0, dst.W())
		if xs < maxi(xLo, 0) {
			xs = maxi(xLo, 0)
		}
		if xe > mini(xHi, dst.W()) {
			xe = mini(xHi, dst.W())
		}
		if covY >= 0.999 {
			blendFull(row, xs, xe, ap.base, ap.sr, ap.sg, ap.sb, ap.sa, ap.opaque)
		} else {
			for x := xs; x < xe; x++ {
				fullCov(x)
				st.Pixels++
			}
		}
		st.Spans++
	}
	return st, true
}
