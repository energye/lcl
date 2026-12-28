// Package textdraw 是引擎文字通道：把 DisplayList 里的文字指令用
// 平台字形掩版绘制到 32bpp 预乘缓冲。
//
// 字形像素来自平台后端（textdraw.MaskProvider；Windows 为 DirectWrite，
// 与 Skia 的 SkScalerContext_DW 同构）；引擎负责 Skia 同款预混合、
// LCD 打包、1/4px 亚像素定位与图集 LRU。文字因此是普通像素混合，天然
// 参与离屏合成、组透明度与变换（07-TEXT-ENGINE.md 契约 C6/C24）。
package textdraw

import (
	"container/list"
	"math"
	"sort"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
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
	// frac 是笔位亚像素分桶（0..3，1/4 像素）：平台掩版按 Skia 的
	// 1/4px 量化生成，保持字距与笔画粗细一致。
	frac int8
	// gray 表示灰度 AA 掩版（目标非不透明时使用）：LCD 子像素掩版在
	// 透明离屏层上按逐通道最大覆盖率取 alpha，半透明合成会发深发粗。
	gray bool
}

type glyphEntry struct {
	key        glyphKey
	mask       []uint8 // 覆盖率（灰度 1ch / LCD 3ch 交错 / 彩色 BGRA 4ch）
	rgb        bool    // true 表示 mask 为 R,G,B 三通道（ClearType 式）
	color      bool    // true 表示 mask 为 BGRA 预乘彩色位图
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
	atlas *atlas

	pbKeys []preblendKey
	pbVals []preblendTables
}

// New 创建引擎文字通道。
func New() *Painter {
	return &Painter{atlas: newAtlas(0)}
}

// Warmup 预热平台字形后端（首帧前调用，移出首帧计时）。
func Warmup() {
	prov := activeMaskProvider()
	if prov == nil {
		return
	}
	lay := text.LayoutText("Aa中 123", text.DefaultFont(14), text.Options{})
	for _, line := range lay.Lines {
		for _, g := range line.Glyphs {
			if g.Face == nil {
				continue
			}
			file, index, ok := text.FaceLocation(g.Face)
			if !ok {
				continue
			}
			prov.GlyphMask(file, index, g.GID, 14, [4]float32{1, 0, 0, 1}, 0, false)
			return
		}
	}
}

// TextCacheStats 返回图集命中/未命中与占用字节（诊断与门禁用）。
func (p *Painter) TextCacheStats() (hits, misses int, bytes int64) {
	return p.atlas.stats()
}

// PaintText 在 dst 上绘制 dl 中的文字指令，只处理与 clip 相交的部分。
// opaqueDest=false 表示目标背后不是全不透明像素（透明离屏层/半透明
// 合成）：按成熟框架语义改用灰度 AA，禁止子像素通道进入预乘合成。
// 返回实际绘制（有墨迹）的行数。
func (p *Painter) PaintText(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool) int {
	return p.paint(dst, dl, clip, opaqueDest, 1, 0, 0)
}

// PaintTextScaled 在设备缩放 S 下回放 DIP 录制的文字指令（实现
// composite.ScaledTextPainter）：clip 为物理像素，device =
// Translate(dx,dy)∘Scale(S)∘DIP。
//
// 防双缩放（本通道最易错的一条）：字号只乘一次——sizePx = Font.Size×S
// 成为**物理**字号；字形掩版按 sizePx×DIP 矩阵线性部分栅格（此时 DIP
// 矩阵不含 S），位置映射才用 ×S 后的线性部分。S=1 时逐位等价旧路径。
func (p *Painter) PaintTextScaled(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int {
	if scale <= 0 {
		scale = 1
	}
	return p.paint(dst, dl, clip, opaqueDest, scale, dx, dy)
}

func (p *Painter) paint(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int {
	if dst == nil || dl == nil || !dl.HasText() {
		return 0
	}
	drawn := 0
	for _, cmd := range dl.Commands() {
		if cmd.Op != render.OpDrawText {
			continue
		}
		drawn += p.paintCmd(dst, dl, cmd, clip, opaqueDest, scale, dx, dy)
	}
	return drawn
}

// PaintCommand 按指令流顺序绘制单条 OpDrawText 指令（供
// raster.OrderedTextFunc 回调，保持文字与形状的 painter's order）。
func (p *Painter) PaintCommand(dst *raster.Backing, dl *render.DisplayList, cmd render.Command, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int {
	if dst == nil || dl == nil || cmd.Op != render.OpDrawText {
		return 0
	}
	if scale <= 0 {
		scale = 1
	}
	return p.paintCmd(dst, dl, cmd, clip, opaqueDest, scale, dx, dy)
}

func (p *Painter) paintCmd(dst *raster.Backing, dl *render.DisplayList, cmd render.Command, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int {
	scaled := scale != 1 || dx != 0 || dy != 0
	// 字号缩放源：录制已乘 S 的路径用 S 替换平台 dpi（zoom 模拟时平台
	// dpi=1 而 S=zoom——不替换文字不放大；真实窗口 S==dpi，行为一致）。
	pxScale := text.DPIScale()
	if !(pxScale > 0) {
		pxScale = 1
	}
	if scaled {
		pxScale = scale
	}
	dev := geom.Matrix{}
	if scaled {
		dev = geom.Translate(float32(dx), float32(dy)).Concat(geom.ScaleUniform(scale))
	}
	drawn := 0
	item := dl.Text(cmd.Text)
	if item == nil || item.Layout.Empty() {
		return 0
	}
	area := cmd.Rect
	if scaled {
		area = dev.MapRectSubpixel(area)
	}
	area = area.Intersect(clip)
	if area.IsEmpty() {
		return 0
	}
	l := item.Layout
	sizePx := l.Font.Size * pxScale
	base := item.Color.PremulBGRA()
	sa := base >> 24
	sr := (base >> 16) & 0xFF
	sg := (base >> 8) & 0xFF
	sb := base & 0xFF
	pre := p.preblendFor(sr, sg, sb, sa)

	// 位置用设备线性部分（缩放模式下 ×S），字形栅格仍用 DIP 矩阵。
	ax, bx, cx, dyy := cmd.Matrix.A, cmd.Matrix.B, cmd.Matrix.C, cmd.Matrix.D
	ox, oy := item.Origin.X, item.Origin.Y
	if scaled {
		ax, bx, cx, dyy = ax*scale, bx*scale, cx*scale, dyy*scale
		ox, oy = ox*scale+float32(dx), oy*scale+float32(dy)
	}
	axis := bx == 0 && cx == 0 && ax > 0 && ax == dyy
	for i, line := range l.Lines {
		if len(line.Glyphs) == 0 && line.Text == "" {
			continue
		}
		lineDX := l.LineX(i)
		x0 := ox + ax*lineDX + cx*line.Baseline
		y0 := oy + bx*lineDX + dyy*line.Baseline
		drew := false
		// 轴对齐时只回放与脏区相交的字形：长行（数千字符）逐字形查缓存
		// ×多个脏矩形是 O(行宽×脏矩形数) 的隐形大项（拖滑块 107ms 实证）。
		gs := line.Glyphs
		lo, hi := 0, len(gs)
		if axis && len(gs) > 0 {
			margin := sizePx * ax
			xLine := ox + lineDX*ax
			lo = sort.Search(len(gs), func(k int) bool { return gs[k].X*ax >= area.Min.X-xLine-margin })
			hi = sort.Search(len(gs), func(k int) bool { return gs[k].X*ax > area.Max.X-xLine+margin })
		}
		for _, g := range gs[lo:hi] {
			if g.Face == nil {
				continue
			}
			// 布局内偏移 (行偏移+g.X, baseline+g.Y) 经矩阵线性部分映射到设备
			// 空间；Origin 已完成原点映射（recorder 的 C24 口径）。
			lx := lineDX + g.X
			ly := line.Baseline + g.Y
			gx := ox + ax*lx + cx*ly
			gy := oy + bx*lx + dyy*ly
			// 笔位按 1/4 像素分桶（LCD/轮廓光栅都支持亚像素笔位）。
			baseX := math.Floor(float64(gx))
			frac := int8(math.Round((float64(gx) - baseX) * 4))
			if frac >= 4 {
				baseX++
				frac = 0
			}
			e := p.glyph(g.Face, g.GID, sizePx, cmd.Matrix, frac, !opaqueDest)
			if e == nil || e.empty {
				continue
			}
			px := int(baseX) + e.xoff
			py := int(math.Floor(float64(gy)+0.5)) + e.yoff
			if e.rgb {
				p.blendLCD(dst, e, px, py, area, sr, sg, sb, sa, pre)
			} else if e.color {
				p.blendColor(dst, e, px, py, area, sa)
			} else {
				p.blend(dst, e, px, py, area, sr, sg, sb, sa, pre.lum)
			}
			drew = true
		}
		if l.Font.Underline && line.Text != "" {
			// 下划线只在轴对齐（平移/缩放）下绘制；旋转/斜切的
			// 下划线属于后续能力（不影响文字本体变换）。
			if cmd.Matrix.B == 0 && cmd.Matrix.C == 0 {
				aPos := cmd.Matrix.A
				if aPos <= 0 {
					aPos = 1
				}
				sMul := float32(1)
				if scaled {
					sMul = scale
				}
				ux, uw := x0, line.Width*aPos*sMul
				if axis {
					// 只画与脏区相交的那段（长行下划线整段遍历同为大项）。
					if ux+uw < area.Min.X || ux > area.Max.X {
						uw = 0
					} else {
						l := ux
						if l < area.Min.X {
							l = area.Min.X
						}
						rr := ux + uw
						if rr > area.Max.X {
							rr = area.Max.X
						}
						ux, uw = l, rr-l
					}
				}
				if uw > 0 {
					p.underline(dst, ux, y0, uw, sizePx*aPos, area, sr, sg, sb, sa)
					drew = true
				}
			}
		}
		if drew {
			drawn++
		}
	}
	return drawn
}

// glyph 从平台后端取（或缓存）一个字形蒙版。
//
// 字形像素由平台提供（Windows：DirectWrite），与 Skia 的
// SkScalerContext_DW 同构；轴对齐且目标不透明走 ClearType 三通道，
// 旋转/斜切与透明目标走灰度 AA。
func (p *Painter) glyph(face *tsfont.Face, gid uint32, sizePx float32, m geom.Matrix, frac int8, gray bool) *glyphEntry {
	if sizePx < 1 {
		sizePx = 1
	}
	key := glyphKey{
		face: face, gid: gid,
		size: int32(sizePx*4 + 0.5),
		frac: frac,
		gray: gray,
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
	empty := func() *glyphEntry {
		e := &glyphEntry{key: key, empty: true, bytes: 64}
		p.atlas.put(e)
		return e
	}
	prov := activeMaskProvider()
	if prov == nil {
		return empty()
	}
	file, index, ok := text.FaceLocation(face)
	if !ok {
		return empty()
	}
	axis := m.B == 0 && m.C == 0 && m.A > 0 && m.A == m.D
	em := sizePx
	mat := [4]float32{1, 0, 0, 1}
	if axis {
		em = sizePx * m.A
	} else {
		// 旋转/斜切：均匀缩放并入字号，矩阵只保留方向；掩版转灰度。
		sc := float32(math.Hypot(float64(m.A), float64(m.B)))
		if sc <= 0 {
			sc = 1
		}
		em = sizePx * sc
		mat = [4]float32{m.A / sc, m.B / sc, m.C / sc, m.D / sc}
	}
	mask, w, h, xo, yo, lcd, ok := prov.GlyphMask(file, index, gid, em, mat, frac, gray)
	if !ok || w <= 0 || h <= 0 {
		// 彩色位图（CBDT/Noto Color Emoji）：灰度后端不支持，转彩色通道。
		if cp, isColor := prov.(ColorGlyphMaskProvider); isColor {
			if pix, cw, ch, cxo, cyo, cok := cp.ColorGlyphMask(file, index, gid, em, mat, frac); cok && cw > 0 && ch > 0 {
				e := &glyphEntry{
					key: key, mask: pix, color: true, w: cw, h: ch,
					xoff: cxo, yoff: cyo, bytes: int64(len(pix)) + 64,
				}
				p.atlas.put(e)
				return e
			}
		}
		return empty()
	}
	if lcd {
		if len(mask) != w*h*3 {
			return empty()
		}
	} else if len(mask) != w*h {
		return empty()
	}
	if (gray || !axis) && lcd {
		// 灰度通道（透明目标/旋转斜切）不收子像素：与 Skia RGBToA8
		// 一致，取三子像素覆盖率均值。
		grayMask := make([]uint8, w*h)
		for i := 0; i < w*h; i++ {
			grayMask[i] = uint8((int(mask[i*3]) + int(mask[i*3+1]) + int(mask[i*3+2])) / 3)
		}
		mask = grayMask
		lcd = false
	}
	e := &glyphEntry{
		key: key, mask: mask, rgb: lcd, w: w, h: h,
		xoff: xo, yoff: yo, bytes: int64(len(mask)) + 64,
	}
	p.atlas.put(e)
	return e
}

// blendColor 把 BGRA 预乘彩色位图（emoji）混合进 dst。
func (p *Painter) blendColor(dst *raster.Backing, e *glyphEntry, left, top int, clip geom.Rect, sa uint32) {
	for row := 0; row < e.h; row++ {
		dy := top + row
		if dy < 0 || dy >= dst.H() || float32(dy) < clip.Min.Y || float32(dy) >= clip.Max.Y {
			continue
		}
		drow := dst.Row(dy)
		mo := row * e.w * 4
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
			o := mo + col*4
			a := uint32(e.mask[o+3]) * sa / 255
			if a == 0 {
				continue
			}
			dx := left + col
			if dx < 0 || dx >= dst.W() {
				continue
			}
			sb := uint32(e.mask[o+0]) * sa / 255
			sg := uint32(e.mask[o+1]) * sa / 255
			sr := uint32(e.mask[o+2]) * sa / 255
			dp := drow[dx]
			da := dp >> 24
			dr := (dp >> 16) & 0xFF
			dg := (dp >> 8) & 0xFF
			db := dp & 0xFF
			or := sr + dr*(255-a)/255
			og := sg + dg*(255-a)/255
			ob := sb + db*(255-a)/255
			oa := a + da*(255-a)/255
			drow[dx] = oa<<24 | or<<16 | og<<8 | ob
		}
	}
}

// blend 把一个蒙版按颜色混合进 dst。
// blendLCD 把 ClearType 式三通道蒙版按逐通道覆盖率混合进 dst。
//
// 每个通道源/目标各自按该通道覆盖率插值；alpha 取三通道最大值（与
// 预乘不变式一致）。这是 native 次像素渲染的合成口径。
func (p *Painter) blendLCD(dst *raster.Backing, e *glyphEntry, left, top int, clip geom.Rect, sr, sg, sb, sa uint32, pre preblendTables) {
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
			cr := uint32(pre.r[e.mask[o]])
			cg := uint32(pre.g[e.mask[o+1]])
			cb := uint32(pre.b[e.mask[o+2]])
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

func (p *Painter) blend(dst *raster.Backing, e *glyphEntry, left, top int, clip geom.Rect, sr, sg, sb, sa uint32, lut *[256]uint8) {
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
			mv := lut[e.mask[mo+col]]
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
