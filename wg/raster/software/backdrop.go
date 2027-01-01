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
//
// 性能：
//   - 卷积用 16 位定点倒数乘加（无需逐像素浮点转换），scratch 复用；
//   - 带 BlurKey 的指令缓存外扩模糊缓冲：同一键的后续局部重绘（hover/
//     scale/rotate/切图）直接写回缓存像素，不再重算整屏卷积；调用方在
//     背景或尺寸变化时换键（预览会话在每次打开/视口变化时递增键）。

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

func backdropPackMul(r, g, b, a, mul uint32) uint32 {
	pa := (a*mul + 32768) >> 16
	if pa > 255 {
		pa = 255
	}
	if pa == 0 {
		return 0
	}
	pr := (r*mul + 32768) >> 16
	pg := (g*mul + 32768) >> 16
	pb := (b*mul + 32768) >> 16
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

func backdropBoxH(src, dst []uint32, w, h, r int) {
	if r < 1 || w < 1 || h < 1 {
		copy(dst, src)
		return
	}
	d := uint32(2*r + 1)
	mul := uint32(((1 << 16) + d/2) / d)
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
			out[x] = backdropPackMul(sr, sg, sb, sa, mul)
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
	d := uint32(2*r + 1)
	mul := uint32(((1 << 16) + d/2) / d)
	// 列块处理：一次横跨 16 列（64B = 一行缓存行），把逐列跨行访问的
	// 每像素一条缓存行降为每行一条缓存行（1080p V 通道 61%→大幅下降）。
	const block = 16
	var sa, sr, sg, sb [block]uint32
	for x0 := 0; x0 < w; x0 += block {
		bw := w - x0
		if bw > block {
			bw = block
		}
		for j := 0; j < bw; j++ {
			sa[j], sr[j], sg[j], sb[j] = 0, 0, 0, 0
		}
		for i := -r; i <= r; i++ {
			row := src[clampCoord(i, h)*w+x0:]
			for j := 0; j < bw; j++ {
				p := row[j]
				sa[j] += p >> 24
				sr[j] += (p >> 16) & 0xFF
				sg[j] += (p >> 8) & 0xFF
				sb[j] += p & 0xFF
			}
		}
		for y := 0; y < h; y++ {
			out := dst[y*w+x0:]
			for j := 0; j < bw; j++ {
				out[j] = backdropPackMul(sr[j], sg[j], sb[j], sa[j], mul)
			}
			inRow := src[clampCoord(y+r+1, h)*w+x0:]
			oldRow := src[clampCoord(y-r, h)*w+x0:]
			for j := 0; j < bw; j++ {
				in := inRow[j]
				old := oldRow[j]
				sa[j] += in>>24 - old>>24
				sr[j] += (in>>16)&0xFF - (old>>16)&0xFF
				sg[j] += (in>>8)&0xFF - (old>>8)&0xFF
				sb[j] += in&0xFF - old&0xFF
			}
		}
	}
}

// backdropBlurInPlace 对 buf 做三次 box 近似高斯，tmp 为同尺寸暂存。
func backdropBlurInPlace(buf, tmp []uint32, w, h int, sigma float32) {
	if sigma <= 0.3 || w <= 1 || h <= 1 {
		return
	}
	for _, r := range backdropBoxesForGauss(sigma) {
		if r < 1 {
			continue
		}
		backdropBoxH(buf, tmp, w, h, r)
		backdropBoxV(tmp, buf, w, h, r)
	}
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

// backdropBlurEntry 缓存一次整屏（rect∩dst）外扩裁剪的模糊结果。
type backdropBlurEntry struct {
	key        uint64
	dstW, dstH int
	rect       geom.Rect
	radius     float32
	sigma      float32
	ex0, ey0   int
	ew, eh     int
	pix        []uint32 // 外扩区域（含 3σ margin）的模糊像素
	used       uint64
}

const (
	backdropCacheMaxEntries = 2
	backdropCacheMaxBytes   = 64 << 20
)

// blurCrop 截取 [x0,x1)×[y0,y1) 外扩 3σ 缓冲并卷积，返回缓冲与原点。
func blurCrop(dst *raster.Backing, x0, y0, x1, y1 int, sigma float32) (pix []uint32, ex0, ey0, ew, eh int, ok bool) {
	margin := int(math.Ceil(float64(sigma)*3)) + 2
	ex0, ey0 = x0-margin, y0-margin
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
	ew, eh = ex1-ex0, ey1-ey0
	if ew <= 0 || eh <= 0 {
		return nil, 0, 0, 0, 0, false
	}
	pix = make([]uint32, ew*eh)
	for y := 0; y < eh; y++ {
		copy(pix[y*ew:(y+1)*ew], dst.Row(ey0 + y)[ex0:ex1])
	}
	tmp := make([]uint32, ew*eh)
	backdropBlurInPlace(pix, tmp, ew, eh, sigma)
	return pix, ex0, ey0, ew, eh, true
}

func (b *Backend) lookupBlurCache(key uint64, dstW, dstH int, rect geom.Rect, radius, sigma float32) *backdropBlurEntry {
	if b.blurCache == nil {
		return nil
	}
	e := b.blurCache[key]
	if e == nil || e.dstW != dstW || e.dstH != dstH || e.radius != radius ||
		e.sigma != sigma || e.rect != rect {
		return nil
	}
	b.blurCacheSeq++
	e.used = b.blurCacheSeq
	return e
}

func (b *Backend) storeBlurCache(key uint64, e *backdropBlurEntry) {
	if b.blurCache == nil {
		b.blurCache = make(map[uint64]*backdropBlurEntry, backdropCacheMaxEntries)
	}
	if old := b.blurCache[key]; old != nil {
		b.blurCacheBytes -= len(old.pix) * 4
	}
	b.blurCacheSeq++
	e.key = key
	e.used = b.blurCacheSeq
	b.blurCache[key] = e
	b.blurCacheBytes += len(e.pix) * 4
	for len(b.blurCache) > 1 && (len(b.blurCache) > backdropCacheMaxEntries || b.blurCacheBytes > backdropCacheMaxBytes) {
		var oldestKey uint64
		var oldest *backdropBlurEntry
		for k, v := range b.blurCache {
			if v == e {
				continue
			}
			if oldest == nil || v.used < oldest.used {
				oldest, oldestKey = v, k
			}
		}
		if oldest == nil {
			break
		}
		delete(b.blurCache, oldestKey)
		b.blurCacheBytes -= len(oldest.pix) * 4
	}
}

func (b *Backend) applyBlurEntry(dst *raster.Backing, e *backdropBlurEntry,
	rect geom.Rect, radius float32, clip geom.Rect, st *raster.Stats) raster.Stats {
	r := rect.Intersect(clip).Intersect(dst.Bounds())
	if r.IsEmpty() {
		return *st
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
		return *st
	}
	fastCopy := radius <= 0.01 && b.mask == nil
	if fastCopy {
		for y := y0; y < y1; y++ {
			src := e.pix[(y-e.ey0)*e.ew+(x0-e.ex0) : (y-e.ey0)*e.ew+(x1-e.ex0)]
			copy(dst.Row(y)[x0:x1], src)
			st.Pixels += x1 - x0
			st.Spans++
		}
		return *st
	}
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		brow := e.pix[(y-e.ey0)*e.ew+(x0-e.ex0) : (y-e.ey0)*e.ew+(x1-e.ex0)]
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
			row[x] = backdropLerpPremul(row[x], brow[x-x0], cov)
			st.Pixels++
		}
		st.Spans++
	}
	return *st
}

// backdropBlur 执行一次 OpBackdropBlur。
func (b *Backend) backdropBlur(dst *raster.Backing, rect geom.Rect, radius, sigma float32, clip geom.Rect, key uint64) raster.Stats {
	var st raster.Stats
	if dst == nil || sigma <= 0 {
		return st
	}
	if key != 0 {
		if e := b.lookupBlurCache(key, dst.W(), dst.H(), rect, radius, sigma); e != nil {
			return b.applyBlurEntry(dst, e, rect, radius, clip, &st)
		}
		full := rect.Intersect(dst.Bounds())
		if !full.IsEmpty() {
			fx0 := clampInt(int(math.Floor(float64(full.Min.X))), 0, dst.W())
			fy0 := clampInt(int(math.Floor(float64(full.Min.Y))), 0, dst.H())
			fx1 := clampInt(int(math.Ceil(float64(full.Max.X))), 0, dst.W())
			fy1 := clampInt(int(math.Ceil(float64(full.Max.Y))), 0, dst.H())
			clipFull := clip.IsEmpty() || (clip.Min.X <= float32(fx0) && clip.Min.Y <= float32(fy0) &&
				clip.Max.X >= float32(fx1) && clip.Max.Y >= float32(fy1))
			if fx0 < fx1 && fy0 < fy1 && clipFull {
				if pix, ex0, ey0, ew, eh, ok := blurCrop(dst, fx0, fy0, fx1, fy1, sigma); ok {
					e := &backdropBlurEntry{
						key: key, dstW: dst.W(), dstH: dst.H(), rect: rect, radius: radius, sigma: sigma,
						ex0: ex0, ey0: ey0, ew: ew, eh: eh, pix: pix,
					}
					b.storeBlurCache(key, e)
					return b.applyBlurEntry(dst, e, rect, radius, clip, &st)
				}
			}
		}
	}
	// 无缓存键（或首帧为局部裁剪无法安全缓存）：实时卷积当前可见区域。
	r := rect.Intersect(clip).Intersect(dst.Bounds())
	if r.IsEmpty() {
		return st
	}
	x0 := clampInt(int(math.Floor(float64(r.Min.X))), 0, dst.W())
	y0 := clampInt(int(math.Floor(float64(r.Min.Y))), 0, dst.H())
	x1 := clampInt(int(math.Ceil(float64(r.Max.X))), 0, dst.W())
	y1 := clampInt(int(math.Ceil(float64(r.Max.Y))), 0, dst.H())
	if x0 >= x1 || y0 >= y1 {
		return st
	}
	pix, ex0, ey0, ew, eh, ok := blurCrop(dst, x0, y0, x1, y1, sigma)
	if !ok {
		st.Degraded++
		return st
	}
	_ = ew
	_ = eh
	if radius <= 0.01 && b.mask == nil {
		for y := y0; y < y1; y++ {
			src := pix[(y-ey0)*ew+(x0-ex0) : (y-ey0)*ew+(x1-ex0)]
			copy(dst.Row(y)[x0:x1], src)
			st.Pixels += x1 - x0
			st.Spans++
		}
		return st
	}
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		brow := pix[(y-ey0)*ew+(x0-ex0) : (y-ey0)*ew+(x1-ex0)]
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
			row[x] = backdropLerpPremul(row[x], brow[x-x0], cov)
			st.Pixels++
		}
		st.Spans++
	}
	return st
}
