package software

import (
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
)

// ── 背景模糊（CSS backdrop-filter: blur）────────────────────────────
//
// OpBackdropBlur 在指令流位置对**已绘制到 dst 的背景**做三次 box 高斯近似
// （与 composite 组滤镜同算法）：截取目标区域外扩 3σ 的像素副本做卷积，
// 再按目标区域（可选圆角/当前裁剪蒙版）写回。外扩采样避免目标边缘色渗，
// 区域外像素不变；跟随指令流顺序因此能保留 painter's order。

func backdropBoxesForGauss(sigma float32) [3]int {
	var out [3]int
	if sigma <= 0 {
		return out
	}
	const n = 3
	wIdeal := math.Sqrt((12 * float64(sigma) * float64(sigma) / float64(n)) + 1)
	wl := int(math.Floor(wIdeal))
	if wl%2 == 0 {
		wl--
	}
	lw := wl
	if lw < 1 {
		lw = 1
	}
	wu := wl + 2
	mIdeal := (12*float64(sigma)*float64(sigma) - float64(n*lw*lw) - float64(4*n*lw) - float64(3*n)) / float64(-4*lw-4)
	m := int(math.Round(mIdeal))
	for i := 0; i < n; i++ {
		if i < m {
			out[i] = lw
		} else {
			out[i] = wu
		}
	}
	return out
}

func backdropBlurBacking(b *raster.Backing, sigma float32) {
	if b == nil || sigma <= 0.3 {
		return
	}
	w, h := b.W(), b.H()
	if w <= 1 || h <= 1 {
		return
	}
	tmp := make([]uint32, w*h)
	src := b.Pix()
	for _, r := range backdropBoxesForGauss(sigma) {
		if r < 1 {
			continue
		}
		backdropBoxH(src, tmp, w, h, r)
		backdropBoxV(tmp, src, w, h, r)
	}
}

func backdropBoxH(src, dst []uint32, w, h, r int) {
	if r < 1 || w < 1 || h < 1 {
		copy(dst, src)
		return
	}
	scale := 1 / float32(2*r+1)
	for y := 0; y < h; y++ {
		row := src[y*w : (y+1)*w]
		out := dst[y*w : (y+1)*w]
		var sa, sr, sg, sb uint32
		for i := -r; i <= r; i++ {
			p := row[clampCoord(i, w)]
			sa += p >> 24
			sr += (p >> 16) & 0xFF
			sg += (p >> 8) & 0xFF
			sb += p & 0xFF
		}
		for x := 0; x < w; x++ {
			out[x] = backdropPack(sr, sg, sb, sa, scale)
			in := row[clampCoord(x+r+1, w)]
			old := row[clampCoord(x-r, w)]
			sa += in>>24 - old>>24
			sr += (in>>16)&0xFF - (old>>16)&0xFF
			sg += (in>>8)&0xFF - (old>>8)&0xFF
			sb += in&0xFF - old&0xFF
		}
	}
}

func backdropBoxV(src, dst []uint32, w, h, r int) {
	if r < 1 || w < 1 || h < 1 {
		copy(dst, src)
		return
	}
	scale := 1 / float32(2*r+1)
	for x := 0; x < w; x++ {
		var sa, sr, sg, sb uint32
		for i := -r; i <= r; i++ {
			p := src[clampCoord(i, h)*w+x]
			sa += p >> 24
			sr += (p >> 16) & 0xFF
			sg += (p >> 8) & 0xFF
			sb += p & 0xFF
		}
		for y := 0; y < h; y++ {
			dst[y*w+x] = backdropPack(sr, sg, sb, sa, scale)
			in := src[clampCoord(y+r+1, h)*w+x]
			old := src[clampCoord(y-r, h)*w+x]
			sa += in>>24 - old>>24
			sr += (in>>16)&0xFF - (old>>16)&0xFF
			sg += (in>>8)&0xFF - (old>>8)&0xFF
			sb += in&0xFF - old&0xFF
		}
	}
}

func backdropPack(r, g, b, a uint32, scale float32) uint32 {
	pa := uint32(float32(a)*scale + 0.5)
	if pa > 255 {
		pa = 255
	}
	if pa == 0 {
		return 0
	}
	pr := uint32(float32(r)*scale + 0.5)
	pg := uint32(float32(g)*scale + 0.5)
	pb := uint32(float32(b)*scale + 0.5)
	if pr > pa {
		pr = pa
	}
	if pg > pa {
		pg = pa
	}
	if pb > pa {
		pb = pa
	}
	return pa<<24 | pr<<16 | pg<<8 | pb
}

func backdropLerpPremul(a, b uint32, t float32) uint32 {
	if t >= 1 {
		return b
	}
	if t <= 0 {
		return a
	}
	it := 1 - t
	mix := func(x, y uint32) uint32 {
		return uint32(float32((x>>24)&0xFF)*it+float32((y>>24)&0xFF)*t+0.5)<<24 |
			uint32(float32((x>>16)&0xFF)*it+float32((y>>16)&0xFF)*t+0.5)<<16 |
			uint32(float32((x>>8)&0xFF)*it+float32((y>>8)&0xFF)*t+0.5)<<8 |
			uint32(float32(x&0xFF)*it+float32(y&0xFF)*t+0.5)
	}
	return mix(a, b)
}

// roundedCoverage 返回像素中心对圆角矩形的覆盖率（0..1，1px AA 近似）。
func roundedCoverage(rc geom.Rect, radius float32, x, y int) float32 {
	px, py := float32(x)+0.5, float32(y)+0.5
	if radius <= 0.01 {
		if px < rc.Min.X || px > rc.Max.X || py < rc.Min.Y || py > rc.Max.Y {
			return 0
		}
		return 1
	}
	r := radius
	maxR := rc.W() * 0.5
	if v := rc.H() * 0.5; v < maxR {
		maxR = v
	}
	if r > maxR {
		r = maxR
	}
	cx, cy := (rc.Min.X+rc.Max.X)*0.5, (rc.Min.Y+rc.Max.Y)*0.5
	qx := float32(math.Abs(float64(px-cx))) - (rc.W()*0.5 - r)
	qy := float32(math.Abs(float64(py-cy))) - (rc.H()*0.5 - r)
	ax, ay := qx, qy
	if ax < 0 {
		ax = 0
	}
	if ay < 0 {
		ay = 0
	}
	inside := math.Hypot(float64(ax), float64(ay))
	if qx > 0 && qy > 0 {
		inside -= float64(r)
	} else {
		minv := qx
		if qy > minv {
			minv = qy
		}
		inside = float64(minv) - float64(r)
	}
	cov := float32(0.5 - inside)
	if cov < 0 {
		return 0
	}
	if cov > 1 {
		return 1
	}
	return cov
}

// backdropBlur 执行一次 OpBackdropBlur。
func (b *Backend) backdropBlur(dst *raster.Backing, rect geom.Rect, radius, sigma float32, clip geom.Rect) raster.Stats {
	var st raster.Stats
	if dst == nil || sigma <= 0 {
		return st
	}
	r := rect.Intersect(clip).Intersect(dst.Bounds())
	if r.IsEmpty() {
		return st
	}
	x0 := int(math.Floor(float64(r.Min.X)))
	y0 := int(math.Floor(float64(r.Min.Y)))
	x1 := int(math.Ceil(float64(r.Max.X)))
	y1 := int(math.Ceil(float64(r.Max.Y)))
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
		return st
	}
	margin := int(math.Ceil(float64(sigma)*3)) + 2
	ex0, ey0 := x0-margin, y0-margin
	ex1, ey1 := x1+margin, y1+margin
	if ex0 < 0 {
		ex0 = 0
	}
	if ey0 < 0 {
		ey0 = 0
	}
	if ex1 > dst.W() {
		ex1 = dst.W()
	}
	if ey1 > dst.H() {
		ey1 = dst.H()
	}
	ew, eh := ex1-ex0, ey1-ey0
	if ew <= 0 || eh <= 0 {
		return st
	}
	tmp := raster.NewBacking(ew, eh)
	if tmp == nil {
		st.Degraded++
		return st
	}
	for y := 0; y < eh; y++ {
		copy(tmp.Row(y)[:ew], dst.Row(ey0 + y)[ex0:ex1])
	}
	backdropBlurBacking(tmp, sigma)
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		trow := tmp.Row(y - ey0)
		for x := x0; x < x1; x++ {
			cov := float32(1)
			if radius > 0.01 {
				cov *= roundedCoverage(rect, radius, x, y)
			}
			if b.mask != nil {
				cov *= float32(maskCoverage(b.mask, x, y)) / 255
			}
			if cov <= 0 {
				continue
			}
			row[x] = backdropLerpPremul(row[x], trow[x-ex0], cov)
			st.Pixels++
		}
		st.Spans++
	}
	return st
}

var _ = backdropPack
