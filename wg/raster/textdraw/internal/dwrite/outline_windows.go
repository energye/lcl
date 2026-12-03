//go:build windows

package dwrite

// outline_windows.go：轮廓回退光栅（掩版回退链最后一级）。
//
// 平台纹理两档都为空（Skia 注释中的空 bounds 场景）时，用
// IDWriteFontFace::GetGlyphRunOutline 取轮廓，自行做覆盖率光栅。
// 与 Skia 的 path 回退同层：只在平台掩版不可得时兜底，正常字形不走这里。
// 栅格化是 4×纵向超采样 + 横向解析覆盖的扫描线填充（非零/奇偶填充）。

import (
	"fmt"
	"math"
	"os"
	"syscall"
	"unsafe"
)

// ── IDWriteGeometrySink（D2D1 简化几何 sink 同布局） ────────────────────

const fillModeWinding = 1

type point2f struct{ X, Y float32 }

// bezierSegment 对应 D2D1_BEZIER_SEGMENT（point1/2/3，24 字节，无 P0）。
type bezierSegment struct{ P1, P2, P3 point2f }

// pathSink 收集扁平化后的轮廓（设备像素，y 向下）。
type pathSink struct {
	vtbl *pathSinkVtbl

	refs     int32
	fillMode uint32
	contours [][]point2f
	cur      []point2f
	// xf 把 GetGlyphRunOutline 输出（em 单位、y 向上）映射到设备像素。
	xf matrix
}

type pathSinkVtbl struct {
	QueryInterface, AddRef, Release           uintptr
	SetFillMode, SetSegmentFlags, BeginFigure uintptr
	AddLines, AddBeziers, EndFigure, Close    uintptr
}

func (s *pathSink) mapPoint(p point2f) point2f {
	// DWRITE_MATRIX：x' = m11*x + m21*y + dx；y' = m12*x + m22*y + dy。
	// 几何 sink 的坐标系与 D2D 一致（y 向下，基线为原点），无需翻转。
	x := s.xf.m11*p.X + s.xf.m21*p.Y + s.xf.dx
	y := s.xf.m12*p.X + s.xf.m22*p.Y
	return point2f{X: x, Y: y}
}

var sinkVtbl = &pathSinkVtbl{
	QueryInterface:  syscall.NewCallback(sinkQI),
	AddRef:          syscall.NewCallback(sinkAddRef),
	Release:         syscall.NewCallback(sinkRelease),
	SetFillMode:     syscall.NewCallback(sinkSetFillMode),
	SetSegmentFlags: syscall.NewCallback(sinkSetSegmentFlags),
	BeginFigure:     syscall.NewCallback(sinkBeginFigure),
	AddLines:        syscall.NewCallback(sinkAddLines),
	AddBeziers:      syscall.NewCallback(sinkAddBeziers),
	EndFigure:       syscall.NewCallback(sinkEndFigure),
	Close:           syscall.NewCallback(sinkClose),
}

func sinkOf(this uintptr) *pathSink { return (*pathSink)(ptrFromUintptr(this)) }

func ptrFromUintptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func sinkQI(this, riid, ppv uintptr) uintptr {
	if ppv == 0 {
		return 0x80070057
	}
	// 对外只有一个接口（IUnknown / IDWriteGeometrySink / ID2D1SimplifiedGeometrySink
	// 共用同一 vtable）：任何 IID 都返回自身，避免平台层 QI 失败后静默跳过回调。
	s := sinkOf(this)
	s.refs++
	*(*uintptr)(ptrFromUintptr(ppv)) = this
	return 0
}

func sinkAddRef(this uintptr) uintptr {
	s := sinkOf(this)
	s.refs++
	return uintptr(s.refs)
}

func sinkRelease(this uintptr) uintptr {
	s := sinkOf(this)
	s.refs--
	return uintptr(s.refs)
}

func sinkSetFillMode(this, mode uintptr) uintptr {
	sinkOf(this).fillMode = uint32(mode)
	return 0
}

func sinkSetSegmentFlags(uintptr, uintptr) uintptr { return 0 }

func sinkBeginFigure(this, pt, begin uintptr) uintptr {
	// D2D1_POINT_2F 按值传递（8 字节结构体走整数寄存器）：拆 float 对。
	x := math.Float32frombits(uint32(pt))
	y := math.Float32frombits(uint32(pt >> 32))
	s := sinkOf(this)
	s.cur = append(s.cur[:0], s.mapPoint(point2f{X: x, Y: y}))
	return 0
}

func sinkAddLines(this, pts, count uintptr) uintptr {
	s := sinkOf(this)
	n := int(uint32(count))
	arr := unsafe.Slice((*point2f)(ptrFromUintptr(pts)), n)
	for _, p := range arr {
		s.cur = append(s.cur, s.mapPoint(p))
	}
	return 0
}

func sinkAddBeziers(this, segs, count uintptr) uintptr {
	s := sinkOf(this)
	n := int(uint32(count))
	arr := unsafe.Slice((*bezierSegment)(ptrFromUintptr(segs)), n)
	for _, b := range arr {
		p0 := s.cur[len(s.cur)-1]
		p1, p2, p3 := s.mapPoint(b.P1), s.mapPoint(b.P2), s.mapPoint(b.P3)
		// 控制多边形长度决定细分段数（2..24），长曲线不塌角、短曲线不多算。
		l := dist(p0, p1) + dist(p1, p2) + dist(p2, p3)
		steps := int(math.Ceil(float64(l) / 2))
		if steps < 2 {
			steps = 2
		}
		if steps > 24 {
			steps = 24
		}
		for i := 1; i <= steps; i++ {
			t := float32(i) / float32(steps)
			mt := 1 - t
			x := mt*mt*mt*p0.X + 3*mt*mt*t*p1.X + 3*mt*t*t*p2.X + t*t*t*p3.X
			y := mt*mt*mt*p0.Y + 3*mt*mt*t*p1.Y + 3*mt*t*t*p2.Y + t*t*t*p3.Y
			s.cur = append(s.cur, point2f{X: x, Y: y})
		}
	}
	return 0
}

func dist(a, b point2f) float32 { return float32(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))) }

func sinkEndFigure(this, end uintptr) uintptr {
	s := sinkOf(this)
	if len(s.cur) >= 2 {
		s.contours = append(s.contours, append([]point2f(nil), s.cur...))
	}
	s.cur = s.cur[:0]
	return 0
}

func sinkClose(uintptr) uintptr { return 0 }

// ── 覆盖率光栅（4× 纵向超采样 + 横向解析覆盖） ─────────────────────────

const subSamples = 4

// outlineMask 取轮廓并光栅化。返回掩版原点相对基线笔位（设备像素）。
//
// 注意：DWrite 的 GetGlyphRunOutline 在本进程首次调用时可能返回 S_OK 但
// 不触发任何回调（惰性字形数据准备），第二次起正常；无回调时重试。
func (p *Provider) outlineMask(face unsafe.Pointer, gid uint16, emSize float32, xf matrix) (mask []uint8, w, h, xoff, yoff int, ok bool) {
	var sink *pathSink
	var hr uintptr
	for attempt := 0; attempt < 4; attempt++ {
		sink = &pathSink{vtbl: sinkVtbl, refs: 1, xf: xf}
		var adv float32
		var off glyphOffset
		hr = comCall(face, vtGetGlyphRunOutline,
			f32bits(emSize),
			uintptr(unsafe.Pointer(&gid)),
			uintptr(unsafe.Pointer(&adv)), // advances
			uintptr(unsafe.Pointer(&off)), // offsets
			1,                             // glyphCount
			0,                             // sideways
			0,                             // rtl
			uintptr(unsafe.Pointer(sink)))
		if hr == 0 && len(sink.contours) > 0 {
			break
		}
	}
	if hr != 0 || len(sink.contours) == 0 {
		if os.Getenv("WG_DWRITE_TRACE") != "" {
			fmt.Fprintf(os.Stderr, "wg/dwrite: outline gid=%d hr=0x%X no-contours\n", gid, uint32(hr))
		}
		return nil, 0, 0, 0, 0, false
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, c := range sink.contours {
		for _, pt := range c {
			minX = math.Min(minX, float64(pt.X))
			maxX = math.Max(maxX, float64(pt.X))
			minY = math.Min(minY, float64(pt.Y))
			maxY = math.Max(maxY, float64(pt.Y))
		}
	}
	if os.Getenv("WG_DWRITE_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "wg/dwrite: outline gid=%d contours=%d bounds=[%.2f %.2f %.2f %.2f]\n",
			gid, len(sink.contours), minX, minY, maxX, maxY)
	}
	// 空轮廓 / 无墨迹（空格类）直接报空，交由 painter 当空字形缓存。
	if !(maxX > minX) || !(maxY > minY) {
		return nil, 0, 0, 0, 0, false
	}
	x0, y0 := int(math.Floor(minX)), int(math.Floor(minY))
	x1, y1 := int(math.Ceil(maxX)), int(math.Ceil(maxY))
	w, h = x1-x0, y1-y0
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, 0, 0, 0, 0, false
	}
	acc := make([]uint32, w*h)
	fillWinding := sink.fillMode == fillModeWinding
	var xs []float32
	var dirs []int32
	// 每条边预计算（contours 已闭合）。
	type edge struct{ x0, y0, x1, y1 float32 }
	var edges []edge
	for _, c := range sink.contours {
		for i := 0; i < len(c); i++ {
			a, b := c[i], c[(i+1)%len(c)]
			if a.Y == b.Y {
				continue
			}
			edges = append(edges, edge{a.X, a.Y, b.X, b.Y})
		}
	}
	for row := 0; row < h; row++ {
		for s := 0; s < subSamples; s++ {
			sy := float32(y0) + float32(row) + (float32(s)+0.5)/subSamples
			xs = xs[:0]
			dirs = dirs[:0]
			for _, e := range edges {
				if (e.y0 <= sy && e.y1 > sy) || (e.y1 <= sy && e.y0 > sy) {
					t := (sy - e.y0) / (e.y1 - e.y0)
					xs = append(xs, e.x0+t*(e.x1-e.x0))
					if e.y1 > e.y0 {
						dirs = append(dirs, 1)
					} else {
						dirs = append(dirs, -1)
					}
				}
			}
			if len(xs) < 2 {
				continue
			}
			// 按 x 排序（边数很小，插入排序足够）。
			for i := 1; i < len(xs); i++ {
				for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
					xs[j], xs[j-1] = xs[j-1], xs[j]
					dirs[j], dirs[j-1] = dirs[j-1], dirs[j]
				}
			}
			winding := int32(0)
			for i := 0; i < len(xs)-1; i++ {
				winding += dirs[i]
				inside := winding != 0
				if !fillWinding {
					inside = winding%2 != 0
				}
				if !inside {
					continue
				}
				addSpan(acc, w, h, row, xs[i], xs[i+1], x0)
			}
		}
	}
	// 归一化：每像素最多 subSamples 层覆盖。
	mask = make([]uint8, w*h)
	const maxAcc = subSamples * 255
	for i, v := range acc {
		if v > maxAcc {
			v = maxAcc
		}
		mask[i] = uint8(v * 255 / maxAcc)
	}
	return mask, w, h, x0, y0, true
}

// addSpan 把 [xa,xb) 的横向解析覆盖累进第 row 行。
func addSpan(acc []uint32, w, h, row int, xa, xb float32, xOrigin int) {
	if xb <= xa {
		return
	}
	l := xa - float32(xOrigin)
	r := xb - float32(xOrigin)
	i0 := int(math.Floor(float64(l)))
	i1 := int(math.Ceil(float64(r)))
	if i0 < 0 {
		i0 = 0
	}
	if i1 > w {
		i1 = w
	}
	base := row * w
	for i := i0; i < i1 && i < w; i++ {
		left := math.Max(float64(l), float64(i))
		right := math.Min(float64(r), float64(i+1))
		if right <= left {
			continue
		}
		// 每子扫描线权重 1/subSamples：覆盖比例 × 255/subSamples。
		acc[base+i] += uint32(math.Round((right - left) * 255 / subSamples))
	}
}
