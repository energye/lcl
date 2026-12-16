package software

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// 描边实现策略：stroke-to-fill（把描边转成多边形再按填充规则画）。
//
// 为什么不做"沿扫描线求带符号距离"的解析描边：
//   - 解析描边对自交、尖角、虚线的处理非常复杂（需要距离场与平局规则）；
//   - stroke-to-fill 复用同一条填充路径，AA 质量与填充完全一致；
//   - 组合出的多边形用 nonzero 规则求并，天然处理"线段重叠"。
//
// 代价是拐角处多边形会重叠，靠 nonzero 规则合并——所以每个多边形都必须
// 保证方向一致（统一成逆时针），否则环绕数会抵消出空洞。
// 这就是 appendPoly 里那道 signedArea 检查的原因，删掉它会导致
// "斜线交叉处出现透明缝"。

// strokeBuf 是描边多边形的扁平缓冲。
//
// 所有多边形的点首尾相接存于 pts，polyOffs 记录每个多边形的起始下标。
// 用扁平缓冲而不是 [][]geom.Point，是为了消掉"每个线段/拐角一个小切片"
// 的分配：一个圆角卡片描边有几十个拐角，24 个卡片每帧上千次分配，
// 是帧分配的绝对大头（GC 压力直接体现为 P95 帧尖刺）。缓冲跨帧复用，
// 稳态零分配。
type strokeBuf struct {
	pts      []geom.Point
	polyOffs []int
}

func (b *strokeBuf) reset() {
	b.pts = b.pts[:0]
	b.polyOffs = b.polyOffs[:0]
}

// count 返回已生成的多边形数。
func (b *strokeBuf) count() int { return len(b.polyOffs) }

// poly 返回第 i 个多边形（pts 的子切片，只读）。
func (b *strokeBuf) poly(i int) []geom.Point {
	start := b.polyOffs[i]
	end := len(b.pts)
	if i+1 < len(b.polyOffs) {
		end = b.polyOffs[i+1]
	}
	return b.pts[start:end]
}

// begin 开始一个新多边形。
func (b *strokeBuf) begin() { b.polyOffs = append(b.polyOffs, len(b.pts)) }

// end 结束当前多边形：不足 3 点丢弃，否则统一成逆时针（正面积）。
// 方向必须一致——nonzero 填充下反向多边形会把环绕数抵消成空洞。
func (b *strokeBuf) end() {
	start := b.polyOffs[len(b.polyOffs)-1]
	poly := b.pts[start:]
	if len(poly) < 3 {
		b.pts = b.pts[:start]
		b.polyOffs = b.polyOffs[:len(b.polyOffs)-1]
		return
	}
	if signedArea(poly) < 0 {
		for i, j := 0, len(poly)-1; i < j; i, j = i+1, j-1 {
			poly[i], poly[j] = poly[j], poly[i]
		}
	}
}

func (b *strokeBuf) quad(p0, p1, p2, p3 geom.Point) {
	b.begin()
	b.pts = append(b.pts, p0, p1, p2, p3)
	b.end()
}

func (b *strokeBuf) tri(p0, p1, p2 geom.Point) {
	b.begin()
	b.pts = append(b.pts, p0, p1, p2)
	b.end()
}

// circle 追加正多边形近似的圆。
func (b *strokeBuf) circle(c geom.Point, r float32, segs int) {
	if segs < 6 {
		segs = 6
	}
	b.begin()
	for i := 0; i < segs; i++ {
		ang := 6.283185307179586 * float32(i) / float32(segs)
		b.pts = append(b.pts, geom.Pt(c.X+r*cosf(ang), c.Y+r*sinf(ang)))
	}
	b.end()
}

// strokePolygons 把折线集转成描边多边形集（局部坐标，未变换），写入扁平缓冲。
//
// tolDev 是调用方（strokePath）使用的**设备展平容差**：simplify 的允许
// 偏差不得超过它，否则曲率点被抽掉、环/弧显折线（旧实现的 hw/8 口径）。
func strokePolygons(polys []render.Polyline, paint *render.Paint, tolDev float32, b *strokeBuf) {
	width := paint.StrokeWidthOr()
	if width <= 0 {
		return
	}
	hw := width * 0.5
	dash := paint.Dash
	if len(dash) > 0 {
		polys = applyDash(polys, dash, paint.DashPhase)
	}
	for _, pl := range polys {
		// simplify 允许偏差 = min(设备容差, hw/8)：只会比旧口径更严——
		// 细线（旧 hw/8 < 0.25）保持逐点级精度（边框/勾角像素级断言依赖），
		// 粗环收紧到 0.25px 不再折线化。
		eps := tolDev
		if e := hw / 8; e < eps {
			eps = e
		}
		strokeOne(simplify(pl, eps), hw, paint.Cap, paint.Join, paint.MiterLimit, b)
	}
}

// simplify 共线抽稀：把与前后点连线偏差小于 eps 的点丢弃（Collins-Ramer
// 风格的单遍近似）。贝塞尔展平（尤其弧）产出大量近共线微段——描边多边形
// 每点展开成内外两条边，点数直接决定填充扫描的活跃边表规模（O(点数×行数)）。
//
// eps 必须 = **设备展平容差**（~0.25px）：只去真共线点，曲率点保留；
// 视觉偏差恒在填充容差内，环/弧不因抽稀而折线化。旧实现按 hw/8（线宽
// 越粗抽得越狠，8px 环允许 0.5px → 内外沿台阶，用户真窗报障）。
func simplify(pl render.Polyline, eps float32) render.Polyline {
	pts := pl.Pts
	if len(pts) < 3 {
		return pl
	}
	if eps <= 0.05 {
		eps = 0.25
	}
	out := pts[:1]
	for i := 1; i < len(pts)-1; i++ {
		a, b, c := out[len(out)-1], pts[i], pts[i+1]
		// 点 b 到 a→c 连线的距离（叉积/底边长）。
		ab := geom.Pt(b.X-a.X, b.Y-a.Y)
		ac := geom.Pt(c.X-a.X, c.Y-a.Y)
		l := ac.Len()
		if l < 1e-5 {
			continue // a≈c：b 必共线
		}
		dev := absf(ab.X*ac.Y-ab.Y*ac.X) / l
		if dev > eps {
			out = append(out, b)
		}
	}
	out = append(out, pts[len(pts)-1])
	pl.Pts = out
	return pl
}

// strokeOne 处理单条折线，结果写入扁平缓冲 b。
func strokeOne(pl render.Polyline, hw float32, capStyle render.Cap, join render.Join, miterLimit float32, b *strokeBuf) {
	pts := pl.Pts
	// 去掉连续重复点，避免零长度线段产生 NaN 方向
	pts = dedup(pts)
	n := len(pts)
	if n == 0 {
		return
	}
	if n == 1 {
		// 退化成一个点：圆头/方头画点，平头不画
		if capStyle == render.CapRound {
			b.circle(pts[0], hw, 12)
		}
		return
	}
	if miterLimit <= 0 {
		miterLimit = 4
	}

	// 线段
	segCount := n - 1
	if pl.Closed && n > 2 {
		segCount = n
	}
	for i := 0; i < segCount; i++ {
		a := pts[i]
		bpt := pts[(i+1)%n]
		appendSegment(b, a, bpt, hw)
	}

	// 拐角
	joins := n - 2
	if pl.Closed && n > 2 {
		joins = n
	}
	for i := 0; i < joins; i++ {
		prev := pts[i%n]
		cur := pts[(i+1)%n]
		next := pts[(i+2)%n]
		if pl.Closed && n == 2 {
			break
		}
		appendJoin(b, prev, cur, next, hw, join, miterLimit)
	}

	// 端帽（闭合折线没有端帽）
	if !pl.Closed {
		appendCap(b, pts[0], pts[1], hw, capStyle, true)
		appendCap(b, pts[n-1], pts[n-2], hw, capStyle, false)
	}
}

// appendSegment 追加一条线段对应的四边形。
func appendSegment(b *strokeBuf, a, bpt geom.Point, hw float32) {
	d := bpt.Sub(a)
	l := d.Len()
	if l == 0 {
		return
	}
	d = d.Mul(1 / l)
	nrm := geom.Pt(-d.Y*hw, d.X*hw)
	b.quad(a.Add(nrm), bpt.Add(nrm), bpt.Sub(nrm), a.Sub(nrm))
}

// appendJoin 追加拐角补丁。
//
// 两侧都补：内侧虽然被线段四边形盖住，但多补一个三角形不会有副作用
// （nonzero 下重叠区域环绕数更大，仍然是填充），却省掉了"判断哪一侧是外侧"
// 这个容易出符号错误的分支。
func appendJoin(b *strokeBuf, prev, cur, next geom.Point, hw float32, join render.Join, miterLimit float32) {
	d0 := cur.Sub(prev)
	d1 := next.Sub(cur)
	l0, l1 := d0.Len(), d1.Len()
	// 近共线顶点跳过 join：两侧法向量几乎相等时 join 补丁是退化的细长
	// 三角形（面积 ≈ hw·|sinθ|·hw），nonzero 填充下完全被两侧线段四边形
	// 覆盖。弧线展平的 1377 顶点里绝大多数近共线——跳过后描边多边形
	// 点数 16540 → ~5600（progress 进度弧 fill 53ms → ~18ms）。
	// 阈值 cos≈0.99999（θ<0.45°）：视觉零差异。
	if l0 > 1e-5 && l1 > 1e-5 {
		cosTheta := (d0.X*d1.X + d0.Y*d1.Y) / (l0 * l1)
		if cosTheta > 0.99999 {
			return
		}
	}
	if l0 == 0 || l1 == 0 {
		return
	}
	d0 = d0.Mul(1 / l0)
	d1 = d1.Mul(1 / l1)

	if join == render.JoinRound {
		// 圆角：一个圆覆盖面两侧的所有缺口
		b.circle(cur, hw, circleSegs(hw))
		return
	}

	n0 := geom.Pt(-d0.Y*hw, d0.X*hw)
	n1 := geom.Pt(-d1.Y*hw, d1.X*hw)
	for _, s := range []float32{1, -1} {
		a := cur.Add(n0.Mul(s))
		bp := cur.Add(n1.Mul(s))
		if join == render.JoinMiter {
			if p, ok := lineIntersect(a, d0, bp, d1); ok {
				if p.Sub(cur).Len() <= miterLimit*hw {
					b.quad(a, p, bp, cur)
					continue
				}
			}
		}
		// 斜切兜底
		b.tri(cur, a, bp)
	}
}

// appendCap 追加端帽。atStart 表示这是起点帽（方向取反向）。
func appendCap(b *strokeBuf, end, inner geom.Point, hw float32, capStyle render.Cap, atStart bool) {
	switch capStyle {
	case render.CapRound:
		b.circle(end, hw, circleSegs(hw))
	case render.CapSquare:
		d := end.Sub(inner)
		l := d.Len()
		if l == 0 {
			return
		}
		d = d.Mul(1 / l)
		if atStart {
			d = d.Mul(-1) // 起点帽向外延伸
		}
		nrm := geom.Pt(-d.Y*hw, d.X*hw)
		b.quad(end.Add(nrm), end.Add(nrm).Add(d.Mul(hw)),
			end.Sub(nrm).Add(d.Mul(hw)), end.Sub(nrm))
	default: // CapButt
	}
}

// signedArea 返回多边形有符号面积（逆时针为正，y 向下的坐标系里符号相反，
// 但这里只用来判方向是否一致，绝对值不重要）。
func signedArea(pts []geom.Point) float32 {
	a := float32(0)
	for i := 0; i < len(pts); i++ {
		p := pts[i]
		q := pts[(i+1)%len(pts)]
		a += p.X*q.Y - q.X*p.Y
	}
	return a * 0.5
}

// lineIntersect 求两条直线交点（p + t*d 形式）。
func lineIntersect(p, dp, q, dq geom.Point) (geom.Point, bool) {
	den := dp.X*dq.Y - dp.Y*dq.X
	if absf(den) < 1e-6 {
		return geom.Point{}, false
	}
	t := ((q.X-p.X)*dq.Y - (q.Y-p.Y)*dq.X) / den
	return p.Add(dp.Mul(t)), true
}

// applyDash 按虚线模式切分折线。
func applyDash(polys []render.Polyline, dash []float32, phase float32) []render.Polyline {
	// 只支持偶数长度模式（实/空成对）；奇数长度按"重复一遍"补全（SVG 语义）
	if len(dash) == 0 {
		return polys
	}
	pattern := dash
	if len(pattern)%2 == 1 {
		cp := make([]float32, 0, len(pattern)*2)
		cp = append(cp, pattern...)
		cp = append(cp, pattern...)
		pattern = cp
	}
	total := float32(0)
	for _, v := range pattern {
		if v <= 0 {
			return polys // 非法模式，退化成实线
		}
		total += v
	}
	if total <= 0 {
		return polys
	}
	// 相位归一到 [0,total)
	ph := phase
	for ph < 0 {
		ph += total
	}
	for ph >= total {
		ph -= total
	}

	var out []render.Polyline
	for _, pl := range polys {
		pts := pl.Pts
		if len(pts) < 2 {
			continue
		}
		// 沿路径累计长度，按模式取实段
		idx := 0
		remain := pattern[0]
		on := true
		// 消耗相位
		for ph > 0 {
			if ph >= remain {
				ph -= remain
				idx = (idx + 1) % len(pattern)
				remain = pattern[idx]
				on = !on
				continue
			}
			remain -= ph
			ph = 0
		}
		cur := []geom.Point{pts[0]}
		for i := 1; i < len(pts); i++ {
			a, b := pts[i-1], pts[i]
			segLen := b.Sub(a).Len()
			travelled := float32(0)
			for travelled < segLen {
				step := remain
				if step > segLen-travelled {
					step = segLen - travelled
				}
				travelled += step
				remain -= step
				pt := a.Add(b.Sub(a).Mul(travelled / segLen))
				if on {
					cur = append(cur, pt)
				}
				if remain <= 0 {
					if on && len(cur) >= 2 {
						out = append(out, render.Polyline{Pts: cur})
					}
					cur = []geom.Point{pt}
					idx = (idx + 1) % len(pattern)
					remain = pattern[idx]
					on = !on
				}
			}
		}
		if on && len(cur) >= 2 {
			out = append(out, render.Polyline{Pts: cur})
		}
	}
	return out
}

// dedup 去掉连续重复点。
func dedup(pts []geom.Point) []geom.Point {
	if len(pts) < 2 {
		return pts
	}
	out := pts[:1]
	for _, p := range pts[1:] {
		last := out[len(out)-1]
		if absf(p.X-last.X) > 1e-5 || absf(p.Y-last.Y) > 1e-5 {
			out = append(out, p)
		}
	}
	// 闭合折线首尾重合时去掉尾点（避免零长度段）
	if len(out) > 2 {
		first := out[0]
		last := out[len(out)-1]
		if absf(first.X-last.X) <= 1e-5 && absf(first.Y-last.Y) <= 1e-5 {
			out = out[:len(out)-1]
		}
	}
	return out
}

// circleSegs 按半径决定圆的分段数：半径越大越细，避免大圆看出棱角。
func circleSegs(r float32) int {
	n := int(r * 6)
	if n < 8 {
		n = 8
	}
	if n > 48 {
		n = 48
	}
	return n
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
