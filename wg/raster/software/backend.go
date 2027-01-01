// Package software 是默认光栅后端：纯 Go 扫描线覆盖率抗锯齿。
//
// 它不 import lcl，可以在无窗口、无图形设备的环境下出图，
// 因此 golden 比对、契约自检、CI 全部跑在它上面。
//
// 能力边界（诚实上报，缺失的指令由上层计 degraded，见 C22）：
//   - 支持：填充/描边/虚线、线性/径向渐变、矩形裁剪、任意仿射变换；
//   - 不支持：路径裁剪（降级为包围盒）、位图绘制（M2）、扫描渐变（M4）。
//
// 文字不在本后端绘制：字形由 raster/textdraw 经平台字形后端
// （MaskProvider，Windows: DirectWrite）绘制（07-TEXT-ENGINE.md）。
package software

import (
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// Options 是后端选项。
type Options struct {
	// DisableAA 关闭抗锯齿（A/B 对照用，对应 WG_AA=0）。
	DisableAA bool
	// Tolerance 是曲线扁平化容差（设备像素）；0 表示 0.25。
	Tolerance float32
}

// Backend 是软件光栅后端。
//
// 它持有可复用的扫描线缓冲与折线缓冲，因此**不是并发安全的**：
// 一个 Backend 只能被一个光栅序列使用（当前等于"一个窗口一帧"）。
type Backend struct {
	aa  bool
	tol float32

	fill filler

	polys   []render.Polyline
	outline strokeBuf
	// scratch 是"变换后的折线"暂存缓冲：addPolyline 只读取点、不保留引用，
	// 因此同一条折线可以整批复用，避免每条折线都 make 一个新切片。
	scratch []geom.Point

	// textOps 记录本次绘制遇到的文字指令数（由文字通道执行，不计 degraded）。
	textOps int

	// mask 是当前裁剪蒙版（nil 表示无圆角/路径裁剪），只覆盖裁剪包围盒
	// （盒式寻址：像素 (x,y) 命中 pix[(y-y0)*w+(x-x0)]）。矩形裁剪走
	// scissor，不进这里——OpClipRRect/OpClipPath 才会建蒙版。
	mask *clipMask
	// maskStack 保存 Save/Restore 之间的蒙版（nil 也要能压栈）。
	maskStack []*clipMask
	// maskTmp 是蒙版光栅化的暂存缓冲（按尺寸复用，避免逐帧分配）。
	maskTmp *raster.Backing
	// maskFill 是蒙版光栅化的扫描线填充器（复用，避免逐裁分配）。
	maskFill filler
	// maskPath 是圆角矩形裁剪的路径暂存（Reset 复用）。
	maskPath render.Path
	// maskCache 按（设备圆角矩形, scissor）缓存裁剪蒙版：静态布局下
	// 逐帧动画的同一药丸复用同一蒙版（100 实例场景的关键）。
	maskCache      map[maskKey]*clipMask
	maskCacheBytes int

	// 位图双线性采样的逐列缓存（当前绘制调用有效，跨行复用避免重复
	// floor/clamp/权重计算；容量按需复用，不逐帧分配）。
	imgIdx0 []int32
	imgIdx1 []int32
	imgW    []uint32
	imgOK   []bool

	// backdrop blur 结果缓存：键由调用方（如 Image 预览遮罩）在背景或
	// 尺寸变化时更换；同键的后续局部重绘直接复用模糊像素，避免整屏
	// 卷积重算。最多保留 2 项且总字节 ≤64MB（单项超限也可保留）。
	blurCache      map[uint64]*backdropBlurEntry
	blurCacheBytes int
	blurCacheSeq   uint64
}

// maskKey 是圆角裁剪蒙版的缓存键（设备空间）。
type maskKey struct {
	rect   geom.Rect
	clip   geom.Rect
	radius float32
}

const maskCacheMax = 128

// clipMask 是裁剪覆盖率蒙版（0..255），只覆盖包围盒 [x,x+w)×[y,y+h)。
type clipMask struct {
	pix  []uint8
	x, y int
	w, h int
}

// coverage 取像素覆盖率；盒外视为 0（裁掉了）。
func (m *clipMask) coverage(x, y int) uint32 {
	if m == nil {
		return 255
	}
	fx, fy := x-m.x, y-m.y
	if fx < 0 || fy < 0 || fx >= m.w || fy >= m.h {
		return 0
	}
	return uint32(m.pix[fy*m.w+fx])
}

// New 创建软件后端。
func New(opts Options) *Backend {
	tol := opts.Tolerance
	if tol <= 0 {
		tol = 0.25
	}
	b := &Backend{aa: !opts.DisableAA, tol: tol}
	b.fill = *newFiller()
	b.fill.aa = b.aa
	b.maskFill = *newFiller()
	return b
}

// Name 实现 raster.Backend。
func (b *Backend) Name() string { return "software" }

// Caps 实现 raster.Backend。
func (b *Backend) Caps() raster.Caps {
	return raster.Caps{
		AA:             b.aa,
		Stroke:         true,
		Dash:           true,
		LinearGradient: true,
		RadialGradient: true,
		ClipRect:       true,
		ClipPath:       false, // M1 降级为包围盒
		Text:           false, // 文字由 raster/textdraw（平台字形后端）执行
		Image:          true,
		Transform:      true,
	}
}

// TextOps 返回上次 Draw 遇到的文字指令数。
func (b *Backend) TextOps() int { return b.textOps }

// CoverageBytes 返回覆盖率缓冲占用的字节数。
//
// 这是契约 C5"AA 就地混色、不额外分配整帧 alpha 缓冲"的可测量证据：
// 按行实现时该值约为 2×行宽，按整帧实现时会等于 2×宽×高。
func (b *Backend) CoverageBytes() int { return cap(b.fill.cov) * 2 }

// Draw 实现 raster.Backend。
func (b *Backend) Draw(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect) raster.Stats {
	return b.draw(dst, dl, clip, 1, 0, 0, false, nil)
}

// DrawOrdered 实现 raster.OrderedTextBackend：在指令流顺序中回调文字。
func (b *Backend) DrawOrdered(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool, text raster.OrderedTextFunc) raster.Stats {
	return b.draw(dst, dl, clip, 1, 0, 0, opaqueDest, text)
}

// DrawScaledOrdered 实现 raster.OrderedTextBackend 的缩放路径。
func (b *Backend) DrawScaledOrdered(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, scale float32, dx, dy int, opaqueDest bool, text raster.OrderedTextFunc) raster.Stats {
	if scale <= 0 {
		scale = 1
	}
	return b.draw(dst, dl, clip, scale, dx, dy, opaqueDest, text)
}

// DrawScaled 实现 raster.ScaledBackend：把 DIP 录制的指令表按
// device = Translate(dx,dy)∘Scale(S) 回放到物理像素。
//
// 映射点只有三类（其余全部由 cmd.Matrix 派生，天然跟随缩放）：
//   - 已固化的绝对矩形（cmd.Rect，scissor/包围盒）；
//   - 圆角裁剪半径（录制期按 sx 折算过，这里补 S）；
//   - 命令矩阵本身（路径几何是 local + Matrix 形式）。
func (b *Backend) DrawScaled(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, scale float32, dx, dy int) raster.Stats {
	if scale <= 0 {
		scale = 1
	}
	return b.draw(dst, dl, clip, scale, dx, dy, false, nil)
}

// draw 是 Draw/DrawScaled/DrawOrdered/DrawScaledOrdered 的共同实现。
// S=1 且无平移时逐位等价于旧路径；textFn 非 nil 时在遇到 OpDrawText 的
// 指令流位置回调文字（保持与后续填充的 painter's order）。
func (b *Backend) draw(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, scale float32, dx, dy int, opaqueDest bool, textFn raster.OrderedTextFunc) raster.Stats {
	var total raster.Stats
	if dst == nil || dl == nil || dl.Empty() {
		return total
	}
	b.textOps = 0

	// 设备变换（DIP 录制空间 → 物理像素）。
	scaled := scale != 1 || dx != 0 || dy != 0
	dev := geom.Matrix{}
	if scaled {
		dev = geom.Translate(float32(dx), float32(dy)).Concat(geom.ScaleUniform(scale))
	}

	// 裁剪栈：指令里的矩阵是绝对值，裁剪也按设备空间逐步求交。
	var clips []geom.Rect
	cur := clip
	if cur.IsEmpty() {
		cur = dst.Bounds()
	}
	// 上帧不平衡的 Save 不能把蒙版漏到本帧。
	b.mask = nil
	b.maskStack = b.maskStack[:0]

	for _, cmd := range dl.Commands() {
		if cmd.Op == render.OpDrawText {
			total.Ops++
			b.textOps++
			if textFn != nil {
				textFn(dst, dl, cmd, cur, opaqueDest, scale, dx, dy)
			}
			continue
		}
		if scaled {
			cmd.Rect = dev.MapRectSubpixel(cmd.Rect)
			cmd.Matrix = dev.Concat(cmd.Matrix)
			if cmd.Op == render.OpClipRRect {
				cmd.Radius *= scale
			}
			if cmd.Op == render.OpBackdropBlur {
				cmd.Radius *= scale
				cmd.Blur *= scale
			}
		}
		total.Ops++
		switch cmd.Op {
		case render.OpSave:
			clips = append(clips, cur)
			b.maskStack = append(b.maskStack, b.mask)
		case render.OpRestore:
			if n := len(clips); n > 0 {
				cur = clips[n-1]
				clips = clips[:n-1]
			}
			if n := len(b.maskStack); n > 0 {
				b.mask = b.maskStack[n-1]
				b.maskStack = b.maskStack[:n-1]
			}
		case render.OpConcat:
			// 矩阵已固化在每条指令里，这里无需处理

		case render.OpClipRect:
			cur = cur.Intersect(cmd.Rect)
		case render.OpClipRRect:
			// 包围盒先收 scissor，圆角轮廓按覆盖率精确裁（盒式蒙版，
			// 按（矩形, scissor）缓存——逐帧动的同一药丸只建一次）。
			cur = cur.Intersect(cmd.Rect)
			if cur.IsEmpty() {
				// 空 scissor：本帧什么都画不出。绝不能走缓存（空盒蒙版
				// 若以"含矩形"的规范键落下，之后的正常帧会命中它把填充
				// 整块裁掉——滚动/局部脏帧后动画"消失"的根因）。
				b.mask = &clipMask{}
				break
			}
			b.mask = b.rrectMask(cmd.Rect, cmd.Radius, cur)
		case render.OpClipPath:
			// 包围盒先收 scissor（省掉大量无用像素），再叠一层精确路径蒙版。
			cur = cur.Intersect(cmd.Rect)
			if cur.IsEmpty() {
				b.mask = &clipMask{}
				break
			}
			if p := dl.Path(cmd.Path); p != nil {
				b.mask = b.buildPathMask(p, cmd.Matrix, cur)
			}

		case render.OpFillRect:
			paint := dl.Paint(cmd.Paint)
			if paint == nil {
				continue
			}
			st := b.fillRect(dst, cmd.Rect, cmd.Matrix, paint, cur)
			total.Add(st)

		case render.OpFillPath:
			path := dl.Path(cmd.Path)
			paint := dl.Paint(cmd.Paint)
			if path == nil || paint == nil {
				total.Degraded++
				continue
			}
			st := b.fillPath(dst, path, cmd.Matrix, paint, cur)
			total.Add(st)

		case render.OpStrokePath:
			path := dl.Path(cmd.Path)
			paint := dl.Paint(cmd.Paint)
			if path == nil || paint == nil {
				total.Degraded++
				continue
			}
			st := b.strokePath(dst, path, cmd.Matrix, paint, cur)
			total.Add(st)

		case render.OpDrawText:
			// 已在循环顶部按指令顺序处理（保留分支避免将来重构遗漏）。

		case render.OpDrawImage:
			img := dl.Image(cmd.Image)
			if img == nil {
				total.Degraded++
				continue
			}
			st := b.drawImageCommand(dst, img, cmd, cur)
			total.Add(st)

		case render.OpBackdropBlur:
			st := b.backdropBlur(dst, cmd.Rect, cmd.Radius, cmd.Blur, cur, cmd.BlurKey)
			total.Add(st)
		}
	}
	return total
}

// fillPath 填充路径。
func (b *Backend) fillPath(dst *raster.Backing, path *render.Path, m geom.Matrix, paint *render.Paint, clip geom.Rect) raster.Stats {
	// 解析形状快路径（圆/椭圆/圆角矩形/圆环/扇环）：SDF 精确覆盖率，
	// 任意半径与 DPI 都是数学圆；不适用（渐变/椭圆扇等）回退展平。
	if st, ok := b.fillPathAnalytic(dst, path, m, paint, clip); ok {
		return st
	}
	scale := m.ScaleFactor()
	polys := path.Flatten(b.tol/maxf(scale, 0.01), b.polys)
	b.polys = polys

	b.fill.reset()
	b.fill.aa = b.aa && paint.AntiAlias
	b.fill.mask = b.mask
	if paint.FillRule == render.NonZero {
		// 精确面积覆盖率（stb v2）：fill() 内按行缓冲 x 裁剪后建边。
		b.fill.setPolysFlat(polys, m)
	} else {
		for _, pl := range polys {
			b.fill.addPolyline(b.transform(pl.Pts, m))
		}
	}
	inv, ok := m.Invert()
	if !ok {
		inv = geom.Identity
	}
	b.fill.fill(dst, clip, paint.FillRule, paint, inv)
	return b.fill.stats
}

// strokeFlattenTolerance 返回描边中心线的展平容差（设备像素口径，已除 S）。
//
// 分档（兼容性契约，2026-12-15 圆形质量根修）：
//   - 细描边（设备宽 < 3px：1px 边框/细图标弧）：**保持历史口径**
//     `0.25 + w/8` 逐位不变——细线弦高本就 ≤0.07px、视觉无差，而逐像素
//     blit 等价门禁（TextArea 四组）锁定了这一几何相位，改动会破坏契约；
//   - 粗描边（≥ 3px：进度环/仪表盘/环形图）：额外容差封顶 **0.05px**
//     （= 0.25 + 0.05 设备，弦高 ≤0.31px）——旧 0.25 + w/8 在 8px 环达
//     1.25px、r=36 整圆仅 ≈17 条弦（弦高 0.71px），环呈多边形、内外沿
//     折角、内沿台阶（用户真窗报障"圆像短线拼接"）。
//
// 成熟框架（Skia）对粗细统一用设备弦高；本引擎的分档是像素级兼容约束下
// 的收敛解，粗环质量与填充同档，细线维持可字节复核的历史基线。
func (b *Backend) strokeFlattenTolerance(scale float32) float32 {
	base := b.tol / maxf(scale, 0.01)
	return base
}

// strokeFlattenToleranceW 按设备线宽分档返回局部展平容差。
func (b *Backend) strokeFlattenToleranceW(scale, devW float32) float32 {
	base := b.strokeFlattenTolerance(scale)
	extra := devW / 8
	if devW >= 3 {
		if capDev := float32(0.05); extra > capDev {
			extra = capDev
		}
	}
	return base + extra/maxf(scale, 0.01)
}

// strokePath 描边路径（stroke-to-fill）。
func (b *Backend) strokePath(dst *raster.Backing, path *render.Path, m geom.Matrix, paint *render.Paint, clip geom.Rect) raster.Stats {
	// 解析形状快路径：单圆环/圆角矩形边框/圆弧描边（SDF 精确覆盖率）。
	if st, ok := b.strokePathAnalytic(dst, path, m, paint, clip); ok {
		return st
	}
	scale := m.ScaleFactor()
	devW := paint.StrokeWidthOr() * scale
	tol := b.strokeFlattenToleranceW(scale, devW)
	polys := path.Flatten(tol, b.polys)
	b.polys = polys

	b.outline.reset()
	strokePolygons(polys, paint, tol, &b.outline)

	b.fill.reset()
	b.fill.aa = b.aa && paint.AntiAlias
	b.fill.mask = b.mask
	// 描边一律 nonzero：线段四边形与拐角补丁会重叠，靠环绕数求并。
	b.fill.setPolysCount(b.outline.count(), b.outline.poly, m)
	inv, ok := m.Invert()
	if !ok {
		inv = geom.Identity
	}
	b.fill.fill(dst, clip, render.NonZero, paint, inv)
	return b.fill.stats
}

// fillRect 轴对齐矩形填充：解析覆盖率，比走扫描线更精确也更快。
//
// 关键优化：把矩形拆成**内接整像素块**与**边带**两部分。
// 内接块里每个像素的覆盖率恒为 1，逐像素解析覆盖率是纯浪费——
// 一屏 1440×880 的清屏如果走逐像素路径要 6.4ms，批量铺只要 0.6ms，
// 而清屏正是每帧面积最大的一条指令（见 05-API-ROADMAP.md §12）。
// 边带（左/右各 ≤1 列、上/下各 ≤1 行）仍然逐像素算，保证亚像素精度不变。
func (b *Backend) fillRect(dst *raster.Backing, r geom.Rect, m geom.Matrix, paint *render.Paint, clip geom.Rect) raster.Stats {
	r = r.Intersect(clip)
	if r.IsEmpty() {
		return raster.Stats{}
	}
	x0 := int(floorf(r.Min.X))
	x1 := int(ceilf(r.Max.X))
	y0 := int(floorf(r.Min.Y))
	y1 := int(ceilf(r.Max.Y))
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
		return raster.Stats{Ops: 1}
	}

	// 有蒙版时不能走"批量铺内接块"的快速路径（覆盖率要逐像素乘蒙版），
	// 但纯色矩形仍可用定点快路径（内接像素 = 蒙版覆盖率，直接存/混）。
	if b.mask != nil {
		if paint.Shader != nil {
			// 渐变 + 蒙版：r 已是设备坐标，fillPath 会再应用 m，先映射回局部。
			local := r
			if inv, ok := m.Invert(); ok {
				local = inv.MapRect(r)
			}
			p := render.NewPath().AddRect(local)
			return b.fillPath(dst, p, m, paint, clip)
		}
		return b.fillRectMasked(dst, r, paint)
	}

	var st raster.Stats
	shader := paint.Shader
	// 渐变端点用**局部坐标**定义，而这里 r 已是设备坐标（recorder 用矩阵
	// 映射过）。采样前必须把设备像素位置经逆矩阵映射回局部坐标，否则浮层
	// 偏移到非原点处时渐变 t 全部钳到端点（实测取色面板偏移后全黑）。
	var inv geom.Matrix
	if shader != nil {
		var ok bool
		inv, ok = m.Invert()
		if !ok {
			inv = geom.Identity
		}
	}
	base := paint.Color.PremulBGRA()
	opaque := paint.IsOpaque()
	sr0 := (base >> 16) & 0xFF
	sg0 := (base >> 8) & 0xFF
	sb0 := base & 0xFF
	sa0 := base >> 24

	// 内接整像素范围 [ix0,ix1)×[iy0,iy1)：这些像素完全落在矩形内部，覆盖率 1。
	ix0, ix1 := x0, x1
	iy0, iy1 := y0, y1
	if b.aa && paint.AntiAlias {
		ix0 = clampInt(int(ceilf(r.Min.X)), x0, x1)
		ix1 = clampInt(int(floorf(r.Max.X)), x0, x1)
		iy0 = clampInt(int(ceilf(r.Min.Y)), y0, y1)
		iy1 = clampInt(int(floorf(r.Max.Y)), y0, y1)
	}

	if iy0 < iy1 && ix0 < ix1 {
		n := ix1 - ix0
		switch {
		case shader != nil:
			// 渐变横向变化，只能逐像素采样（设备像素→局部坐标再采样）。
			for y := iy0; y < iy1; y++ {
				row := dst.Row(y)
				for x := ix0; x < ix1; x++ {
					lp := inv.MapPoint(geom.Pt(float32(x)+0.5, float32(y)+0.5))
					col := shader.SampleD(shader.GradientT(lp), int(floorf(lp.X)), int(floorf(lp.Y)))
					cr, cg, cb, ca := premulScaled(col, 255)
					row[x] = blendPremul(row[x], cr, cg, cb, ca)
				}
				st.Pixels += n
			}
		case opaque || sa0 == 255:
			// 覆盖满、颜色不透明 → 纯存储。先铺首行，其余行整行拷贝：
			// memmove 比逐像素写快数倍，全屏背景矩形是每帧面积最大的指令。
			row := dst.Row(iy0)
			for x := ix0; x < ix1; x++ {
				row[x] = base
			}
			span := row[ix0:ix1]
			for y := iy0 + 1; y < iy1; y++ {
				copy(dst.Row(y)[ix0:ix1], span)
			}
			st.Pixels += n * (iy1 - iy0)
		default:
			for y := iy0; y < iy1; y++ {
				row := dst.Row(y)
				for x := ix0; x < ix1; x++ {
					row[x] = blendPremul(row[x], sr0, sg0, sb0, sa0)
				}
				st.Pixels += n
			}
		}
		st.Spans += iy1 - iy0
	}

	// 边带：只在开启 AA 时存在（关闭 AA 时整块都是满覆盖，已由上面的内接块覆盖）
	if ix0 == x0 && ix1 == x1 && iy0 == y0 && iy1 == y1 {
		return st
	}
	// 上下不满整行的两段：整宽逐像素
	for y := y0; y < y1; y++ {
		if y >= iy0 && y < iy1 {
			continue
		}
		coverRow(dst, r, y, x0, x1, base, opaque, shader, inv, &st)
	}
	// 内部行的左右边带：通常各只有 1 列
	for y := iy0; y < iy1; y++ {
		coverRow(dst, r, y, x0, ix0, base, opaque, shader, inv, &st)
		coverRow(dst, r, y, ix1, x1, base, opaque, shader, inv, &st)
	}
	return st
}

// fillRectMasked 画"纯色矩形 ∩ 裁剪蒙版"（蒙版激活时的 FillRect 快路径）。
//
// 内接像素覆盖率恒为 1，只需乘蒙版；边带按解析覆盖率再乘蒙版。源色
// 不透明且蒙版满覆盖时直接存像素（进度条主体走这条），避免逐像素混合。
func (b *Backend) fillRectMasked(dst *raster.Backing, r geom.Rect, paint *render.Paint) raster.Stats {
	m := b.mask
	if m == nil {
		return raster.Stats{}
	}
	r = r.Intersect(geom.RectXYWH(float32(m.x), float32(m.y), float32(m.w), float32(m.h)))
	if r.IsEmpty() {
		return raster.Stats{}
	}
	x0 := clampInt(int(floorf(r.Min.X)), 0, dst.W())
	x1 := clampInt(int(ceilf(r.Max.X)), 0, dst.W())
	y0 := clampInt(int(floorf(r.Min.Y)), 0, dst.H())
	y1 := clampInt(int(ceilf(r.Max.Y)), 0, dst.H())
	if x0 >= x1 || y0 >= y1 {
		return raster.Stats{}
	}
	base := paint.Color.PremulBGRA()
	opaque := paint.IsOpaque()
	sr0 := (base >> 16) & 0xFF
	sg0 := (base >> 8) & 0xFF
	sb0 := base & 0xFF
	sa0 := base >> 24
	fullAxis := !b.aa || !paint.AntiAlias
	ix0, ix1, iy0, iy1 := x0, x1, y0, y1
	if !fullAxis {
		ix0 = clampInt(int(ceilf(r.Min.X)), x0, x1)
		ix1 = clampInt(int(floorf(r.Max.X)), x0, x1)
		iy0 = clampInt(int(ceilf(r.Min.Y)), y0, y1)
		iy1 = clampInt(int(floorf(r.Max.Y)), y0, y1)
	}
	var st raster.Stats
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		rowFull := fullAxis || (y >= iy0 && y < iy1)
		cy := float32(1)
		if !rowFull {
			cy = coverageAxis(float32(y), r.Min.Y, r.Max.Y)
			if cy <= 0 {
				continue
			}
		}
		for x := x0; x < x1; x++ {
			a := uint32(m.coverage(x, y))
			if a == 0 {
				continue
			}
			if !rowFull {
				a = uint32(cy*float32(a) + 0.5)
				if a == 0 {
					continue
				}
			}
			if !fullAxis && (x < ix0 || x >= ix1) {
				cx := coverageAxis(float32(x), r.Min.X, r.Max.X)
				if cx <= 0 {
					continue
				}
				a = uint32(cx*float32(a) + 0.5)
				if a == 0 {
					continue
				}
			}
			if a == 255 {
				if opaque {
					row[x] = base
				} else {
					row[x] = blendPremul(row[x], sr0, sg0, sb0, sa0)
				}
			} else {
				row[x] = blendPremul(row[x], sr0*a/255, sg0*a/255, sb0*a/255, sa0*a/255)
			}
			st.Pixels++
		}
		st.Spans++
	}
	return st
}

// coverRow 把矩形 r 在第 y 行的 [xa,xb) 列按解析覆盖率混合进 dst。
//
// 只在边带上调用：内部像素已由 fillRect 批量铺过，这里再写会重复混合。
func coverRow(dst *raster.Backing, r geom.Rect, y, xa, xb int, base uint32, opaque bool, shader *render.Shader, inv geom.Matrix, st *raster.Stats) {
	if xa >= xb {
		return
	}
	cy := coverageAxis(float32(y), r.Min.Y, r.Max.Y)
	if cy <= 0 {
		return
	}
	row := dst.Row(y)
	sr0 := (base >> 16) & 0xFF
	sg0 := (base >> 8) & 0xFF
	sb0 := base & 0xFF
	sa0 := base >> 24
	for x := xa; x < xb; x++ {
		cx := coverageAxis(float32(x), r.Min.X, r.Max.X)
		if cx <= 0 {
			continue
		}
		a := uint32(cy*cx*255 + 0.5)
		if a == 0 {
			continue
		}
		if shader != nil {
			lp := inv.MapPoint(geom.Pt(float32(x)+0.5, float32(y)+0.5))
			col := shader.SampleD(shader.GradientT(lp), int(floorf(lp.X)), int(floorf(lp.Y)))
			cr, cg, cb, ca := premulScaled(col, a)
			row[x] = blendPremul(row[x], cr, cg, cb, ca)
		} else if a == 255 {
			if opaque {
				row[x] = base
			} else {
				row[x] = blendPremul(row[x], sr0, sg0, sb0, sa0)
			}
		} else {
			row[x] = blendPremul(row[x], sr0*a/255, sg0*a/255, sb0*a/255, sa0*a/255)
		}
		st.Pixels++
	}
	st.Spans++
}

// clampInt 把 v 夹到 [lo, hi]。
func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// coverageAxis 返回像素区间 [i, i+1) 与 [a, b) 的重叠比例。
func coverageAxis(i, a, b float32) float32 {
	lo := maxf(a, i)
	hi := minf(b, i+1)
	if hi <= lo {
		return 0
	}
	return hi - lo
}

// transform 把折线点变换到设备空间，复用 scratch 缓冲（热路径零分配）。
//
// 前提：调用方紧接着把结果交给 addPolyline/fill.addPolyline，且不保留引用。
func (b *Backend) transform(pts []geom.Point, m geom.Matrix) []geom.Point {
	out := b.scratch[:0]
	if cap(out) < len(pts) {
		out = make([]geom.Point, 0, len(pts))
	}
	for _, p := range pts {
		out = append(out, m.MapPointSubpixel(p))
	}
	b.scratch = out
	return out
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func floorf(v float32) float32 {
	i := float32(int64(v))
	if v < 0 && i != v {
		i--
	}
	return i
}

func ceilf(v float32) float32 { return -floorf(-v) }

func cosf(v float32) float32 { return float32(math.Cos(float64(v))) }
func sinf(v float32) float32 { return float32(math.Sin(float64(v))) }
