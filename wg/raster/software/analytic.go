package software

// 解析形状（SDF）覆盖率光栅：圆/椭圆/圆环/圆弧/圆角矩形/扇环不再折线
// 近似——按签名距离逐像素解析求覆盖率（0..255），任意半径、任意 DPI
// 都是数学上的圆（用户真窗报障"圆有锯齿/凸起/缺口"的通用根修，
// 2026-12-16）。不满足条件（渐变/虚线/椭圆扇等）返回 ok=false，
// 回退既有展平管线，行为不变。

import (
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// 与 render.Path 的解析种类编号对齐（analyticView.Kind）。
const (
	anaEllipses = 1
	anaRRect    = 2
	anaArc      = 3
	anaSector   = 4
)

type analyticCtx struct {
	inv   geom.Matrix // 设备 → 局部（像素中心反查）
	scale float32     // 局部 → 设备 距离缩放（均匀缩放精确）
	axis  bool        // inv 为轴对齐（B=C=0）：走无矩阵乘快路径
	pixR  float32     // 局部像素半径（0.75/scale）
}

func newAnalyticCtx(m geom.Matrix) analyticCtx {
	inv, ok := m.Invert()
	if !ok {
		inv = geom.Identity
	}
	sc := maxf(m.ScaleFactor(), 0.01)
	return analyticCtx{inv: inv, scale: sc, axis: inv.B == 0 && inv.C == 0, pixR: 0.75 / sc}
}

func (c *analyticCtx) cov(localDist float32) float32 {
	d := localDist * c.scale
	if d <= -0.5 {
		return 1
	}
	if d >= 0.5 {
		return 0
	}
	return 0.5 - d
}

// ellipseDist 返回椭圆的近似有符号距离（正圆为精确）。
func ellipseDist(cx, cy, rx, ry, x, y float32) float32 {
	dx, dy := x-cx, y-cy
	if rx <= 0 || ry <= 0 {
		return 1e9
	}
	if rx == ry {
		return sqrt32(dx*dx+dy*dy) - rx
	}
	k := float32(math.Hypot(float64(dx/rx), float64(dy/ry)))
	if k == 0 {
		return -minf(rx, ry)
	}
	g := float32(math.Hypot(float64(dx/(rx*rx)), float64(dy/(ry*ry))))
	if g == 0 {
		g = 1 / minf(rx, ry)
	}
	return (k - 1) * k / g
}

// rrectDist 返回圆角矩形的有符号距离（分角半径已夹紧）。
func rrectDist(r geom.Rect, radii [4]float32, x, y float32) float32 {
	cx, cy := (r.Min.X+r.Max.X)*0.5, (r.Min.Y+r.Max.Y)*0.5
	hw, hh := r.W()*0.5, r.H()*0.5
	qx, qy := x-cx, y-cy
	rad := radii[0]
	switch {
	case qx > 0 && qy <= 0:
		rad = radii[1]
	case qx > 0 && qy > 0:
		rad = radii[2]
	case qx <= 0 && qy > 0:
		rad = radii[3]
	}
	ax, ay := float32(math.Abs(float64(qx))), float32(math.Abs(float64(qy)))
	bx, by := ax-(hw-rad), ay-(hh-rad)
	ox, oy := maxf(bx, 0), maxf(by, 0)
	out := sqrt32(ox*ox + oy*oy)
	in := minf(maxf(bx, by), 0)
	return out + in - rad
}

// pixLocal 是像素中心对应的局部坐标与"像素局部半径"（超采样边界判据）。
func (c *analyticCtx) pixLocal(px, py int) (lx, ly, pixR float32) {
	if c.axis {
		return c.inv.A*(float32(px)+0.5) + c.inv.E, c.inv.D*(float32(py)+0.5) + c.inv.F, c.pixR
	}
	p := c.inv.MapPoint(geom.Pt(float32(px)+0.5, float32(py)+0.5))
	return p.X, p.Y, c.pixR
}

// rasterAnalytic 按覆盖率函数把形状混合进 dst（乘活动裁剪蒙版）。
func rasterAnalytic(dst *raster.Backing, paint *render.Paint, clip geom.Rect, bbox geom.Rect, ctx analyticCtx, msk *clipMask, cov func(lx, ly float32) float32) raster.Stats {
	var st raster.Stats
	base := paint.Color.PremulBGRA()
	sa := base >> 24
	if sa == 0 {
		return st
	}
	sr := (base >> 16) & 0xFF
	sg := (base >> 8) & 0xFF
	sb := base & 0xFF
	opaque := paint.IsOpaque()
	r := bbox.Intersect(clip).Intersect(dst.Bounds())
	if r.IsEmpty() {
		return st
	}
	x0 := clampInt(int(floorf(r.Min.X)), 0, dst.W())
	x1 := clampInt(int(ceilf(r.Max.X)), 0, dst.W())
	y0 := clampInt(int(floorf(r.Min.Y)), 0, dst.H())
	y1 := clampInt(int(ceilf(r.Max.Y)), 0, dst.H())
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		for x := x0; x < x1; x++ {
			cf := float32(1)
			if msk != nil {
				mc := msk.coverage(x, y)
				if mc == 0 {
					continue
				}
				cf = float32(mc) / 255
			}
			lx, ly, _ := ctx.pixLocal(x, y)
			cf *= cov(lx, ly)
			if cf <= 0 {
				continue
			}
			if cf >= 0.999 {
				if sa == 255 && opaque {
					row[x] = base
				} else {
					row[x] = blendPremul(row[x], sr, sg, sb, sa)
				}
			} else {
				pr, pg, pb, pa := premulCoverage(sr, sg, sb, sa, cf)
				if pa == 0 {
					continue
				}
				row[x] = blendPremul(row[x], pr, pg, pb, pa)
			}
			st.Pixels++
		}
		st.Spans++
	}
	return st
}

// ── 按行解析跨度快路径（大面性能：内区整行铺色，仅边界列算 SDF）──────

// blendFull 整行铺设满覆盖率像素（与既有 fillRect 快路径同口径）。
func blendFull(row []uint32, x0, x1 int, base, sr, sg, sb, sa uint32, opaque bool) {
	if x0 >= x1 {
		return
	}
	if sa == 255 && opaque {
		for x := x0; x < x1; x++ {
			row[x] = base
		}
		return
	}
	for x := x0; x < x1; x++ {
		row[x] = blendPremul(row[x], sr, sg, sb, sa)
	}
}

// mappedBounds 返回局部 bounds 经 m 映射后的设备盒（外扩 padDev）。
func mappedBounds(bounds geom.Rect, m geom.Matrix, padDev float32) geom.Rect {
	b := m.MapRect(bounds)
	if padDev > 0 {
		b = b.Expand(padDev)
	}
	return b
}

// fillPathAnalytic 尝试解析填充；ok=false 表示不适用（回退展平管线）。
func (b *Backend) fillPathAnalytic(dst *raster.Backing, path *render.Path, m geom.Matrix, paint *render.Paint, clip geom.Rect) (raster.Stats, bool) {
	a := path.Analytic()
	if a == nil || paint == nil || paint.Shader != nil {
		return raster.Stats{}, false
	}
	ctx := newAnalyticCtx(m)
	var cov func(lx, ly float32) float32
	switch a.Kind() {
	case anaEllipses:
		es := a.Ellipses()
		switch len(es) {
		case 1:
			e := es[0]
			cov = func(lx, ly float32) float32 {
				return ctx.cov(ellipseDist(e.CX, e.CY, e.RX, e.RY, lx, ly))
			}
		case 2:
			// 常用环（EvenOdd 挖洞 / 现状 NonZero 同渲染）：外圆 − 内圆。
			outer, inner := es[0], es[1]
			if es[1].RX > es[0].RX {
				outer, inner = es[1], es[0]
			}
			cov = func(lx, ly float32) float32 {
				co := ctx.cov(ellipseDist(outer.CX, outer.CY, outer.RX, outer.RY, lx, ly))
				ci := ctx.cov(ellipseDist(inner.CX, inner.CY, inner.RX, inner.RY, lx, ly))
				if co <= ci {
					return 0
				}
				return co - ci
			}
		default:
			return raster.Stats{}, false
		}
	case anaRRect:
		r := a.Rect()
		radii := a.Radii()
		if b.mask == nil {
			if st, ok := rasterRRectAnalytic(dst, paint, clip, r, radii, m, false, 0); ok {
				return st, true
			}
		}
		cov = func(lx, ly float32) float32 {
			return ctx.cov(rrectDist(r, radii, lx, ly))
		}
	case anaSector:
		cx, cy, rxo, ryo, rxi, ryi, a0, da := a.Arc()
		if absf(rxo-ryo) > 1e-3 || absf(rxi-ryi) > 1e-3 {
			return raster.Stats{}, false // 椭圆扇暂走展平
		}
		cov = sectorCov(ctx, cx, cy, rxo, rxi, a0, da)
	default:
		return raster.Stats{}, false
	}
	bounds := mappedBounds(path.Bounds(), m, 2)
	st := rasterAnalytic(dst, paint, clip, bounds, ctx, b.mask, cov)
	return st, true
}

// strokePathAnalytic 尝试解析描边；ok=false 回退展平管线。
func (b *Backend) strokePathAnalytic(dst *raster.Backing, path *render.Path, m geom.Matrix, paint *render.Paint, clip geom.Rect) (raster.Stats, bool) {
	a := path.Analytic()
	if a == nil || paint == nil || paint.Shader != nil || len(paint.Dash) > 0 {
		return raster.Stats{}, false
	}
	// 半透明描边（Wave 光晕等叠加效果）保持既有展平管线：解析覆盖率
	// 针对不透明几何描边；半透明叠加在既有路径/混合口径下逐像素契约稳定。
	if paint.Color.A != 255 {
		return raster.Stats{}, false
	}
	w := paint.StrokeWidthOr()
	if w <= 0 {
		return raster.Stats{}, false
	}
	ctx := newAnalyticCtx(m)
	hw := w * 0.5
	var cov func(lx, ly float32) float32
	pad := hw + 1
	switch a.Kind() {
	case anaEllipses:
		es := a.Ellipses()
		if len(es) != 1 {
			return raster.Stats{}, false
		}
		e := es[0]
		cov = func(lx, ly float32) float32 {
			d := ellipseDist(e.CX, e.CY, e.RX, e.RY, lx, ly)
			return ctx.cov(absf(d) - hw)
		}
		if b.mask == nil && e.RX == e.RY {
			if st, ok := rasterAnnulusAnalytic(dst, paint, clip, ctx, m, e.CX, e.CY, e.RX, hw, cov); ok {
				return st, true
			}
		}
	case anaRRect:
		r := a.Rect()
		radii := a.Radii()
		if b.mask == nil {
			if st, ok := rasterRRectAnalytic(dst, paint, clip, r, radii, m, true, hw); ok {
				return st, true
			}
		}
		cov = func(lx, ly float32) float32 {
			return ctx.cov(absf(rrectDist(r, radii, lx, ly)) - hw)
		}
	case anaArc:
		cx, cy, rxo, ryo, _, _, a0, da := a.Arc()
		if absf(rxo-ryo) > 1e-3 {
			return raster.Stats{}, false
		}
		cov = arcStrokeCov(ctx, cx, cy, rxo, hw, a0, da, paint.Cap)
		if b.mask == nil {
			if st, ok := rasterAnnulusAnalytic(dst, paint, clip, ctx, m, cx, cy, rxo, hw, cov); ok {
				return st, true
			}
		}
		pad += hw
	default:
		return raster.Stats{}, false
	}
	bounds := mappedBounds(path.Bounds(), m, pad*ctx.scale+2)
	st := rasterAnalytic(dst, paint, clip, bounds, ctx, b.mask, cov)
	return st, true
}

// wedge 是圆心角楔的预计算（起止单位向量），用叉积判角内/到切界
// 距离——替代逐像素 atan2（100 圆环场景的主成本）。
type wedge struct {
	sx, sy, ex, ey float32
	da, ad         float32
	full           bool
}

func newWedge(a0, da float32) wedge {
	ad := absf(da)
	return wedge{sx: cosf(a0), sy: sinf(a0), ex: cosf(a0 + da), ey: sinf(a0 + da),
		da: da, ad: ad, full: ad >= 2*math.Pi-1e-4}
}

// inside 报告相对圆心向量 (dx,dy) 的角是否在楔内。
func (w wedge) inside(dx, dy float32) bool {
	if w.full {
		return true
	}
	csp := w.sx*dy - w.sy*dx // cross(s, p)
	cpe := dx*w.ey - dy*w.ex // cross(p, e)
	if w.ad <= math.Pi {
		if w.da > 0 {
			return csp >= 0 && cpe >= 0
		}
		return csp <= 0 && cpe <= 0
	}
	cep := w.ex*dy - w.ey*dx // cross(e, p)
	cps := dx*w.sy - dy*w.sx // cross(p, s)
	if w.da > 0 {
		return !(cep >= 0 && cps >= 0)
	}
	return !(cep <= 0 && cps <= 0)
}

// cutDist 返回到两条径向切界的横向距离（叉积绝对值 = r·sinδ）。
func (w wedge) cutDist(dx, dy float32) float32 {
	a := absf(w.sx*dy - w.sy*dx)
	b := absf(dx*w.ey - dy*w.ex)
	if a < b {
		return a
	}
	return b
}

// sectorCov 返回扇/环扇覆盖率：角内用径向解析式，角边界/近圆心像素
// 走 8×8 超采样（角边界只占周长小部分，成本可控且末端平滑）。
func sectorCov(ctx analyticCtx, cx, cy, rOut, rIn, a0, da float32) func(lx, ly float32) float32 {
	w := newWedge(a0, da)
	member := func(lx, ly float32) bool {
		dx, dy := lx-cx, ly-cy
		r := sqrt32(dx*dx + dy*dy)
		if r > rOut || r < rIn {
			return false
		}
		return w.inside(dx, dy)
	}
	pixR := ctx.pixR
	thr := pixR * 1.5
	return func(lx, ly float32) float32 {
		dx, dy := lx-cx, ly-cy
		r := sqrt32(dx*dx + dy*dy)
		if r > rOut+pixR || (rIn > 0 && r < rIn-pixR) {
			return 0
		}
		if r < pixR*2 || (!w.full && w.cutDist(dx, dy) < thr) {
			return superCov(lx, ly, pixR, member)
		}
		if !w.inside(dx, dy) {
			return 0
		}
		dRad := r - rOut
		if rIn > 0 {
			dRad = maxf(rIn-r, dRad)
		}
		return ctx.cov(dRad)
	}
}

// arcStrokeCov 返回圆弧描边覆盖率（圆）：径向解析 + 端点按 Cap 归属，
// 切界/Cap 邻域像素超采样。
func arcStrokeCov(ctx analyticCtx, cx, cy, r0, hw, a0, da float32, cap render.Cap) func(lx, ly float32) float32 {
	w := newWedge(a0, da)
	// 端点几何每弧预算一次（切界/Cap 邻域的 member 每样本都会用到）。
	// tx,ty 统一存**向外切向**（背离弧段方向）：起点端取弧方向的逆向。
	type arcEnd struct{ ex, ey, nx, ny, tx, ty float32 }
	dir := float32(1)
	if da < 0 {
		dir = -1
	}
	mkEnd := func(e, outward float32) arcEnd {
		nx, ny := cosf(e), sinf(e)
		// 弧方向（θ 增大方向）单位切向 = (−ny·dir, nx·dir)。
		tx, ty := -ny*dir*outward, nx*dir*outward
		return arcEnd{ex: cx + nx*r0, ey: cy + ny*r0, nx: nx, ny: ny, tx: tx, ty: ty}
	}
	end0, end1 := mkEnd(a0, -1), mkEnd(a0+da, 1)
	capTest := func(en arcEnd, lx, ly, dx, dy float32) bool {
		pr := dx*en.nx + dy*en.ny // 径向投影
		pt := dx*en.tx + dy*en.ty // 沿外切向
		switch cap {
		case render.CapRound:
			ex, ey := lx-en.ex, ly-en.ey
			return ex*ex+ey*ey <= hw*hw
		case render.CapSquare:
			return absf(pr-r0) <= hw && pt >= 0 && pt <= hw
		default: // CapButt：止于切界线，角外不延伸
			return false
		}
	}
	member := func(lx, ly float32) bool {
		dx, dy := lx-cx, ly-cy
		r := sqrt32(dx*dx + dy*dy)
		if w.inside(dx, dy) {
			return absf(r-r0) <= hw
		}
		if capTest(end0, lx, ly, dx, dy) {
			return true
		}
		return capTest(end1, lx, ly, dx, dy)
	}
	closedRing := w.full
	pixR := ctx.pixR
	thr := pixR * 1.5
	return func(lx, ly float32) float32 {
		dx, dy := lx-cx, ly-cy
		r := sqrt32(dx*dx + dy*dy)
		if closedRing {
			return ctx.cov(absf(r-r0) - hw)
		}
		// 远离环带（含 Cap 径向余量）恒 0。
		if absf(r-r0) > hw+pixR*2 {
			return 0
		}
		if w.cutDist(dx, dy) < thr { // 切界邻域（横向距离 <1.125px）：超采样精确混合
			return superCov(lx, ly, pixR, member)
		}
		if w.inside(dx, dy) {
			return ctx.cov(absf(r-r0) - hw)
		}
		// 角外：仅端点 Cap 邻域可能非零（Square/Round 沿切向伸出
		// hw，距端点不超过 sqrt(2)·hw）。Butt 止于切界，无此区域。
		if cap == render.CapButt {
			return 0
		}
		lim := hw*2 + pixR*2
		lim2 := lim * lim
		for _, en := range [2]arcEnd{end0, end1} {
			ex, ey := lx-en.ex, ly-en.ey
			if ex*ex+ey*ey <= lim2 {
				return superCov(lx, ly, pixR, member)
			}
		}
		return 0
	}
}

// superCov 以 8×8 子采样估算成员函数覆盖率（仅边界像素使用）。
func superCov(lx, ly, pixR float32, member func(lx, ly float32) bool) float32 {
	const n = 8
	step := 2 * pixR / n
	hits := 0
	x0 := lx - pixR + step*0.5
	y0 := ly - pixR + step*0.5
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			if member(x0+float32(i)*step, y0+float32(j)*step) {
				hits++
			}
		}
	}
	return float32(hits) / (n * n)
}

// rasterAnnulusAnalytic 圆/圆弧描边的按行带扫描：每行只扫「环带 ∩ 行」
// 的 1–2 个窄区间（内洞与带外像素不进循环）。轴对齐矩阵限定，其余
// 回退逐像素解析。
func rasterAnnulusAnalytic(dst *raster.Backing, paint *render.Paint, clip geom.Rect,
	ctx analyticCtx, m geom.Matrix, cx, cy, r0, hw float32,
	cov func(lx, ly float32) float32) (raster.Stats, bool) {
	var st raster.Stats
	if m.B != 0 || m.C != 0 || m.A <= 0 || m.D <= 0 {
		return st, false
	}
	ap := newAnaPaint(paint)
	if ap.sa == 0 {
		return st, true
	}
	pixR := ctx.pixR
	lim := r0 + hw + 2*pixR
	r := geom.RectLTRB(m.A*(cx-lim)+m.E, m.D*(cy-lim)+m.F,
		m.A*(cx+lim)+m.E, m.D*(cy+lim)+m.F).Intersect(clip).Intersect(dst.Bounds())
	if r.IsEmpty() {
		return st, true
	}
	xLo := clampInt(int(floorf(r.Min.X)), 0, dst.W())
	xHi := clampInt(int(ceilf(r.Max.X)), 0, dst.W())
	y0 := clampInt(int(floorf(r.Min.Y)), 0, dst.H())
	y1 := clampInt(int(ceilf(r.Max.Y)), 0, dst.H())
	inr := r0 - hw - 2*pixR
	for y := y0; y < y1; y++ {
		fy := (float32(y) + 0.5 - m.F) / m.D
		dy := fy - cy
		if absf(dy) > lim {
			continue
		}
		outer := sqrt32(lim*lim - dy*dy)
		var ix0, ix1, ix2, ix3 float32
		two := false
		if inr > 0 && absf(dy) < inr {
			inner := sqrt32(inr*inr - dy*dy)
			ix0, ix1 = cx-outer, cx-inner
			ix2, ix3 = cx+inner, cx+outer
			two = true
		} else {
			ix0, ix1 = cx-outer, cx+outer
		}
		row := dst.Row(y)
		scan := func(lx0, lx1 float32) {
			x0 := clampInt(int(floorf(m.A*lx0+m.E)), xLo, xHi)
			x1 := clampInt(int(ceilf(m.A*lx1+m.E)), xLo, xHi)
			for x := x0; x < x1; x++ {
				lx := (float32(x) + 0.5 - m.E) / m.A
				cf := cov(lx, fy)
				if cf <= 0 {
					continue
				}
				if cf >= 0.999 {
					if ap.sa == 255 && ap.opaque {
						row[x] = ap.base
					} else {
						row[x] = blendPremul(row[x], ap.sr, ap.sg, ap.sb, ap.sa)
					}
				} else {
					pr, pg, pb, pa := premulCoverage(ap.sr, ap.sg, ap.sb, ap.sa, cf)
					if pa == 0 {
						continue
					}
					row[x] = blendPremul(row[x], pr, pg, pb, pa)
				}
				st.Pixels++
			}
		}
		scan(ix0, ix1)
		if two {
			scan(ix2, ix3)
		}
		st.Spans++
	}
	return st, true
}

// premulCoverage 把已预乘的源色按覆盖率 cf(0..1) 缩放。
// 半透明源色（sa<255）的预乘通道已经含一次 alpha，这里只能再乘覆盖率；
// 不能再乘 cf*sa/255（会把颜色二次压暗成灰/黑边——浮层投影/半透明描边
// 在分数像素边上的错误着色即此）。sa==255 保持原整数运算逐位不变。
func premulCoverage(sr, sg, sb, sa uint32, cf float32) (uint32, uint32, uint32, uint32) {
	a := uint32(cf*float32(sa) + 0.5)
	if a == 0 {
		return 0, 0, 0, 0
	}
	if sa == 255 {
		return sr * a / 255, sg * a / 255, sb * a / 255, a
	}
	return uint32(float32(sr)*cf + 0.5), uint32(float32(sg)*cf + 0.5), uint32(float32(sb)*cf + 0.5), a
}
