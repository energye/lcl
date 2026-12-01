// Package textdraw 是引擎文字通道：把 DisplayList 里的文字指令用
// 字形图集绘制到 32bpp 预乘缓冲。
//
// 字形轮廓来自 typesetting 的 font.Face（字体单位），像素由
// raster/software 的 AA 填充器生成覆盖率蒙版；图集按
// (face, gid, 像素尺寸) 做 LRU。文字因此是普通像素混合，天然参与
// 离屏合成、组透明度与变换（07-TEXT-ENGINE.md 契约 C6/C24）。
package textdraw

import (
	"container/list"
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/software"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
	tsot "github.com/energye/lcl/wg/third_party/go-text/typesetting/font/opentype"
)

// glyphKey 是图集键：同一 face 的同一字形在不同像素尺寸/线性变换下是
// 不同蒙版（旋转/斜切文字走独立条目，轴对齐 UI 只有一个条目）。
type glyphKey struct {
	face *tsfont.Face
	gid  uint32
	// size 是像素尺寸 ×4（亚像素尺寸分桶，避免字号抖动导致反复光栅）。
	size int32
	// mat 是 cmd.Matrix 的线性部分 ×1024（A,B,C,D）。
	mat [4]int32
	// frac 是笔位亚像素分桶（0..3，1/4 像素）：无 hinting 时靠亚像素
	// 定位保持字距与笔画粗细一致（Skia/Flutter 的桌面文本口径）。
	frac int8
}

type glyphEntry struct {
	key        glyphKey
	mask       []uint8 // 覆盖率（灰度 1ch / LCD 3ch 交错）
	rgb        bool    // true 表示 mask 为 R,G,B 三通道（ClearType 式）
	w, h       int
	xoff, yoff int // 墨迹左上相对笔位置（设备像素）
	empty      bool
	bytes      int64
}

type atlas struct {
	budget int64
	bytes  int64
	hits   int
	misses int
	lru    *list.List
	m      map[glyphKey]*list.Element
}

func newAtlas(budget int64) *atlas {
	if budget <= 0 {
		budget = 8 << 20
	}
	return &atlas{budget: budget, lru: list.New(), m: make(map[glyphKey]*list.Element, 256)}
}

func (a *atlas) get(k glyphKey) *glyphEntry {
	if el, ok := a.m[k]; ok {
		a.lru.MoveToFront(el)
		a.hits++
		return el.Value.(*glyphEntry)
	}
	a.misses++
	return nil
}

func (a *atlas) put(e *glyphEntry) {
	if el, ok := a.m[e.key]; ok {
		a.bytes -= el.Value.(*glyphEntry).bytes
		el.Value = e
		a.bytes += e.bytes
		a.lru.MoveToFront(el)
	} else {
		a.m[e.key] = a.lru.PushFront(e)
		a.bytes += e.bytes
	}
	for a.bytes > a.budget && a.lru.Len() > 1 {
		back := a.lru.Back()
		old := back.Value.(*glyphEntry)
		a.lru.Remove(back)
		delete(a.m, old.key)
		a.bytes -= old.bytes
	}
}

func (a *atlas) stats() (int, int, int64) { return a.hits, a.misses, a.bytes }

// Painter 实现 composite.TextPainter。
//
// 每个 Container 持有一个实例（与旧 gdi.Painter 同粒度），
// 因此内部状态（图集、蒙版缓冲）不需要加锁。
type Painter struct {
	be    *software.Backend
	mask  *raster.Backing
	atlas *atlas
}

// New 创建引擎文字通道。
func New() *Painter {
	return &Painter{
		be:    software.New(software.Options{}),
		atlas: newAtlas(0),
	}
}

// TextCacheStats 返回图集命中/未命中与占用字节（诊断与门禁用）。
func (p *Painter) TextCacheStats() (hits, misses int, bytes int64) {
	return p.atlas.stats()
}

// PaintText 在 dst 上绘制 dl 中的文字指令，只处理与 clip 相交的部分。
// 返回实际绘制（有墨迹）的行数。
func (p *Painter) PaintText(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect) int {
	if dst == nil || dl == nil || !dl.HasText() {
		return 0
	}
	drawn := 0
	dpi := text.DPIScale()
	if !(dpi > 0) {
		dpi = 1
	}
	for _, cmd := range dl.Commands() {
		if cmd.Op != render.OpDrawText {
			continue
		}
		item := dl.Text(cmd.Text)
		if item == nil || item.Layout.Empty() {
			continue
		}
		area := cmd.Rect.Intersect(clip)
		if area.IsEmpty() {
			continue
		}
		l := item.Layout
		sizePx := l.Font.Size * dpi
		base := item.Color.PremulBGRA()
		sa := base >> 24
		sr := (base >> 16) & 0xFF
		sg := (base >> 8) & 0xFF
		sb := base & 0xFF

		for i, line := range l.Lines {
			if len(line.Glyphs) == 0 && line.Text == "" {
				continue
			}
			x0 := item.Origin.X + cmd.Matrix.A*l.LineX(i) + cmd.Matrix.C*line.Baseline
			y0 := item.Origin.Y + cmd.Matrix.B*l.LineX(i) + cmd.Matrix.D*line.Baseline
			drew := false
			for _, g := range line.Glyphs {
				if g.Face == nil {
					continue
				}
				// 布局内偏移 (g.X, baseline+g.Y) 经矩阵线性部分映射到设备空间；
				// Origin 已完成原点映射（recorder 的 C24 口径）。
				lx := g.X
				ly := line.Baseline + g.Y
				dx := item.Origin.X + cmd.Matrix.A*lx + cmd.Matrix.C*ly
				dy := item.Origin.Y + cmd.Matrix.B*lx + cmd.Matrix.D*ly
				// 笔位按 1/4 像素分桶（LCD/轮廓光栅都支持亚像素笔位）。
				baseX := math.Floor(float64(dx))
				frac := int8(math.Round((float64(dx) - baseX) * 4))
				if frac >= 4 {
					baseX++
					frac = 0
				}
				e := p.glyph(g.Face, g.GID, sizePx, cmd.Matrix, frac)
				if e == nil || e.empty {
					continue
				}
				gx := int(baseX) + e.xoff
				gy := int(math.Floor(float64(dy)+0.5)) + e.yoff
				if e.rgb {
					p.blendLCD(dst, e, gx, gy, area, sr, sg, sb, sa)
				} else {
					p.blend(dst, e, gx, gy, area, sr, sg, sb, sa)
				}
				drew = true
			}
			if l.Font.Underline && line.Text != "" {
				// 下划线只在轴对齐（平移/缩放）下绘制；旋转/斜切的
				// 下划线属于后续能力（不影响文字本体变换）。
				if cmd.Matrix.B == 0 && cmd.Matrix.C == 0 {
					scale := cmd.Matrix.A
					if scale <= 0 {
						scale = 1
					}
					p.underline(dst, x0, y0, line.Width*scale, sizePx*scale, area, sr, sg, sb, sa)
					drew = true
				}
			}
			if drew {
				drawn++
			}
		}
	}
	return drawn
}

// glyph 取（或光栅化）一个字形蒙版。
func (p *Painter) glyph(face *tsfont.Face, gid uint32, sizePx float32, m geom.Matrix, frac int8) *glyphEntry {
	if sizePx < 1 {
		sizePx = 1
	}
	key := glyphKey{
		face: face, gid: gid,
		size: int32(sizePx*4 + 0.5),
		frac: frac,
		mat: [4]int32{
			int32(math.Round(float64(m.A) * 1024)),
			int32(math.Round(float64(m.B) * 1024)),
			int32(math.Round(float64(m.C) * 1024)),
			int32(math.Round(float64(m.D) * 1024)),
		},
	}
	if e := p.atlas.get(key); e != nil {
		return e
	}
	// TTF/TTC 轴对齐：先走 ClearType 式 LCD 光栅（native 观感）；失败再试
	// TrueType hinting 灰度；最后回退轮廓光栅。hinting/变换仅在轴对齐等比
	// 缩放下成立。
	if m.B == 0 && m.C == 0 && m.A > 0 && m.A == m.D {
		if mask, w, h, xo, yo, ok := renderLCDMask(face, gid, sizePx*m.A, frac); ok {
			e := &glyphEntry{
				key: key, mask: mask, rgb: true, w: w, h: h,
				xoff: xo, yoff: yo, bytes: int64(len(mask)) + 64,
			}
			p.atlas.put(e)
			return e
		}
		if mask, w, h, xo, yo, ok := renderHintedMask(face, gid, sizePx*m.A, frac); ok {
			e := &glyphEntry{
				key: key, mask: mask, w: w, h: h,
				xoff: xo, yoff: yo, bytes: int64(len(mask)) + 64,
			}
			p.atlas.put(e)
			return e
		}
	}
	outline, ok := text.GlyphOutline(face, gid)
	if !ok || len(outline.Segments) == 0 {
		e := &glyphEntry{key: key, empty: true, bytes: 64}
		p.atlas.put(e)
		return e
	}
	upem := face.Upem()
	if upem == 0 {
		e := &glyphEntry{key: key, empty: true, bytes: 64}
		p.atlas.put(e)
		return e
	}
	s := float64(sizePx) / float64(upem)
	path := render.NewPath()
	open := false
	for i := range outline.Segments {
		seg := &outline.Segments[i]
		switch seg.Op {
		case tsot.SegmentOpMoveTo:
			if open {
				path.Close()
			}
			x, y := glyphPt(seg.Args[0], s, m)
			path.MoveTo(x, y)
			open = true
		case tsot.SegmentOpLineTo:
			x, y := glyphPt(seg.Args[0], s, m)
			path.LineTo(x, y)
		case tsot.SegmentOpQuadTo:
			cx, cy := glyphPt(seg.Args[0], s, m)
			x, y := glyphPt(seg.Args[1], s, m)
			path.QuadTo(cx, cy, x, y)
		case tsot.SegmentOpCubeTo:
			c1x, c1y := glyphPt(seg.Args[0], s, m)
			c2x, c2y := glyphPt(seg.Args[1], s, m)
			x, y := glyphPt(seg.Args[2], s, m)
			path.CubicTo(c1x, c1y, c2x, c2y, x, y)
		}
	}
	if open {
		path.Close()
	}
	// 亚像素水平偏移（1/4 像素分桶）参与轮廓与墨迹包围盒。
	if frac != 0 {
		path = path.Transform(geom.Translate(float32(frac)/4, 0))
	}
	bounds := path.Bounds()
	// 两侧各留 2px 余量给 AA 边缘。
	x0 := int(math.Floor(float64(bounds.Min.X))) - 2
	y0 := int(math.Floor(float64(bounds.Min.Y))) - 2
	x1 := int(math.Ceil(float64(bounds.Max.X))) + 2
	y1 := int(math.Ceil(float64(bounds.Max.Y))) + 2
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		e := &glyphEntry{key: key, empty: true, bytes: 64}
		p.atlas.put(e)
		return e
	}
	path = path.Transform(geom.Translate(float32(-x0), float32(-y0)))
	if p.mask == nil || p.mask.W() < w || p.mask.H() < h {
		mw, mh := w, h
		if p.mask != nil {
			if p.mask.W() > mw {
				mw = p.mask.W()
			}
			if p.mask.H() > mh {
				mh = p.mask.H()
			}
		}
		p.mask = raster.NewBacking(mw, mh)
		if p.mask == nil {
			e := &glyphEntry{key: key, empty: true, bytes: 64}
			p.atlas.put(e)
			return e
		}
	}
	p.mask.Fill(geom.Color{})
	p.be.Mask(p.mask, path, geom.Identity, geom.RectXYWH(0, 0, float32(w), float32(h)))
	mask := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		row := p.mask.Row(y)
		for x := 0; x < w; x++ {
			// 轮廓回退路径在此应用 gamma/死区（hinted 路径用 native 原始覆盖率）。
			mask[y*w+x] = coverageLUT[uint8(row[x]>>24)]
		}
	}
	e := &glyphEntry{
		key: key, mask: mask, w: w, h: h,
		xoff: x0, yoff: y0, bytes: int64(len(mask)) + 64,
	}
	p.atlas.put(e)
	return e
}

// glyphPt 把字体单位坐标（Y 向上）映射到设备像素：先按字号缩放、
// Y 翻转为屏幕方向，再应用命令矩阵的线性部分（平移由笔位置承担）。
func glyphPt(pt tsfont.SegmentPoint, s float64, m geom.Matrix) (float32, float32) {
	u := float64(pt.X) * s
	v := float64(pt.Y) * s
	x := float64(m.A)*u + float64(m.C)*(-v)
	y := float64(m.B)*u + float64(m.D)*(-v)
	return float32(x), float32(y)
}

// blend 把一个蒙版按颜色混合进 dst。
// blendLCD 把 ClearType 式三通道蒙版按逐通道覆盖率混合进 dst。
//
// 每个通道源/目标各自按该通道覆盖率插值；alpha 取三通道最大值（与
// 预乘不变式一致）。这是 native 次像素渲染的合成口径。
func (p *Painter) blendLCD(dst *raster.Backing, e *glyphEntry, left, top int, clip geom.Rect, sr, sg, sb, sa uint32) {
	for row := 0; row < e.h; row++ {
		dy := top + row
		if dy < 0 || dy >= dst.H() || float32(dy) < clip.Min.Y || float32(dy) >= clip.Max.Y {
			continue
		}
		drow := dst.Row(dy)
		mo := row * e.w * 3
		c0, c1 := 0, e.w
		if min := int(clip.Min.X) - left; min > c0 {
			c0 = min
		}
		if max := int(math.Ceil(float64(clip.Max.X))) - left; max < c1 {
			c1 = max
		}
		if c0 < 0 {
			c0 = 0
		}
		if c1 > e.w {
			c1 = e.w
		}
		for col := c0; col < c1; col++ {
			o := mo + col*3
			cr, cg, cb := uint32(e.mask[o]), uint32(e.mask[o+1]), uint32(e.mask[o+2])
			if cr == 0 && cg == 0 && cb == 0 {
				continue
			}
			dx := left + col
			if dx < 0 || dx >= dst.W() {
				continue
			}
			ar := sa * cr / 255
			ag := sa * cg / 255
			ab := sa * cb / 255
			dp := drow[dx]
			da := dp >> 24
			dr := (dp >> 16) & 0xFF
			dg := (dp >> 8) & 0xFF
			db := dp & 0xFF
			or := sr*cr/255 + dr*(255-ar)/255
			og := sg*cg/255 + dg*(255-ag)/255
			ob := sb*cb/255 + db*(255-ab)/255
			amax := ar
			if ag > amax {
				amax = ag
			}
			if ab > amax {
				amax = ab
			}
			oa := amax + da*(255-amax)/255
			if or > oa {
				or = oa
			}
			if og > oa {
				og = oa
			}
			if ob > oa {
				ob = oa
			}
			drow[dx] = oa<<24 | or<<16 | og<<8 | ob
		}
	}
}

func (p *Painter) blend(dst *raster.Backing, e *glyphEntry, left, top int, clip geom.Rect, sr, sg, sb, sa uint32) {
	for row := 0; row < e.h; row++ {
		dy := top + row
		if dy < 0 || dy >= dst.H() || float32(dy) < clip.Min.Y || float32(dy) >= clip.Max.Y {
			continue
		}
		drow := dst.Row(dy)
		mo := row * e.w
		// 行内列裁剪：只遍历与 clip 相交的列。
		c0, c1 := 0, e.w
		if min := int(clip.Min.X) - left; min > c0 {
			c0 = min
		}
		if max := int(math.Ceil(float64(clip.Max.X))) - left; max < c1 {
			c1 = max
		}
		if c0 < 0 {
			c0 = 0
		}
		if c1 > e.w {
			c1 = e.w
		}
		for col := c0; col < c1; col++ {
			mv := e.mask[mo+col]
			if mv == 0 {
				continue
			}
			dx := left + col
			if dx < 0 || dx >= dst.W() {
				continue
			}
			drow[dx] = blendCoverage(drow[dx], mv, sr, sg, sb, sa)
		}
	}
}

// underline 在基线下画 1px 下划线（颜色同文字）。
func (p *Painter) underline(dst *raster.Backing, x, baseline, width, size float32, clip geom.Rect, sr, sg, sb, sa uint32) {
	th := size * 0.07
	if th < 1 {
		th = 1
	}
	y := int(math.Floor(float64(baseline+size*0.10) + 0.5))
	thick := int(math.Ceil(float64(th)))
	for row := 0; row < thick; row++ {
		dy := y + row
		if dy < 0 || dy >= dst.H() || float32(dy) < clip.Min.Y || float32(dy) >= clip.Max.Y {
			continue
		}
		drow := dst.Row(dy)
		x0 := int(math.Floor(float64(x) + 0.5))
		x1 := int(math.Floor(float64(x+width) + 0.5))
		if x0 < int(clip.Min.X) {
			x0 = int(clip.Min.X)
		}
		if x1 > int(math.Ceil(float64(clip.Max.X))) {
			x1 = int(math.Ceil(float64(clip.Max.X)))
		}
		for dx := x0; dx < x1; dx++ {
			if dx < 0 || dx >= dst.W() {
				continue
			}
			drow[dx] = blendCoverage(drow[dx], 255, sr, sg, sb, sa)
		}
	}
}

// coverageLUT 是字形覆盖率的 gamma 校正（0.72，平滑曲线）。
//
// 灰度 AA 直通覆盖率会让小字号笔画偏细偏淡；native ClearType 带 gamma，
// 这里用连续 gamma 逼近其视觉重量。**不做阈值/hard window**——那会把 AA
// 淡边裁成二值，产生锯齿与生硬笔画（本轮回归教训）。只丢弃 <8% 的不可见
// 淡边（<20/255 的叠色，视觉无感），避免无意义的覆盖率扩散。
// coverageLUT 仅用于**轮廓回退路径**（CFF/注册字体/旋转斜切）：平滑
// gamma 0.90 + 5% 不可见淡边死区。TTF/TTC 轴对齐走 TrueType hinting
// 原始覆盖率（native 观感），不经过本表。禁止 hard window——会把 AA
// 淡边裁成二值，产生锯齿与生硬笔画。
var coverageLUT = func() [256]uint8 {
	const gamma = 0.90
	const toe = 0.05
	var l [256]uint8
	for i := 0; i < 256; i++ {
		c := float64(i) / 255
		if c < toe {
			l[i] = 0
			continue
		}
		l[i] = uint8(255*math.Pow(c, gamma) + 0.5)
	}
	return l
}()

// blendCoverage 把预乘颜色按覆盖率 mv 做 source-over 混合。
func blendCoverage(dst uint32, mv uint8, sr, sg, sb, sa uint32) uint32 {
	if mv == 0 {
		return dst
	}
	m := uint32(mv)
	as := sa * m / 255
	if as == 0 {
		return dst
	}
	rs := sr * m / 255
	gs := sg * m / 255
	bs := sb * m / 255
	da := dst >> 24
	inv := 255 - as
	oa := as + da*inv/255
	or := rs + ((dst>>16)&0xFF)*inv/255
	og := gs + ((dst>>8)&0xFF)*inv/255
	ob := bs + (dst&0xFF)*inv/255
	if or > oa {
		or = oa
	}
	if og > oa {
		og = oa
	}
	if ob > oa {
		ob = oa
	}
	return oa<<24 | or<<16 | og<<8 | ob
}
