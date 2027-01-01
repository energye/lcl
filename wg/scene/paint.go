package scene

import (
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// Record 把整棵子树录进 Canvas（只录制，不碰像素）。
//
// 坐标约定：子节点的 offset 是相对**父节点原点**的（已含父的 padding），
// 因此这里只叠加自身 offset 与 transform，不需要再平移 padding。
// 这条约定必须与 layout.go 的 place* 保持一致，否则整棵树会整体偏移一个
// 内边距——`TestLayoutPadding` 守着它。
//
// 变换以**节点中心**为支点（旋转/缩放符合直觉）；要改支点用 SetTransformOrigin。
func (n *Node) Record(c render.Canvas) {
	if !n.PaintFrame(c) {
		return
	}
	n.PaintSelf(c)
	for _, ch := range n.children {
		ch.Record(c)
	}
	n.EndFrame(c)
}

// PaintFrame 应用节点的边帧（offset、以支点为中心的 transform、clip）。
//
// 返回 false 表示该子树整体不可见，调用方必须**跳过整棵子树**且不要调
// EndFrame。这是给外部合成器（composite 的层树构建）准备的入口：它需要
// 自己递归子节点，以便在遇到层边界时把录制流切开，而 Record 会一口气
// 录完整个子树、没有切分点。
func (n *Node) PaintFrame(c render.Canvas) bool {
	if c == nil || !n.visible || n.opacity <= 0 {
		return false
	}
	c.Save()
	dx, dy := n.offset.X, n.offset.Y
	// 1px 细线的设备像素行吸附：分数布局坐标会把 1px 线 AA 拆成两行各半
	// （浅色分割线与背景混、边缘发虚）。按根节点 DeviceScale 在**设备
	// 空间**取整（任意 DPI 下都落在物理像素行；S=1 时退化为整 DIP 行，
	// 像素零变化）；位移 ≤0.5 设备像素，伤害外扩已覆盖。
	// 厚度轴判定：设备厚度为 ≤4 的整数的轴视为细线轴（Divider 经
	// HairlineSize 把厚度折算成整物理行数，见 widgets.Divider）。
	if n.hairline && n.transform.IsIdentity() {
		if rc, ok := c.(*render.Recorder); ok {
			if m := rc.Matrix(); m.A == 1 && m.B == 0 && m.C == 0 && m.D == 1 {
				s := n.DeviceScale()
				// 细线轴判定：①DIP 尺寸恰为 1（旧语义，任意 S 下吸附顶边）；
				// ②设备厚度为 ≤4 的整数（Divider 经 HairlineSize 折算的整
				// 物理行厚度）。
				thinDev := func(size float32) bool {
					if absf(size-1) < 0.01 {
						return true
					}
					t := size * s
					return t > 0 && t <= 4.01 && absf(t-float32(math.Round(float64(t)))) < 0.01
				}
				if thinDev(n.size.H) {
					dy = SnapHairlineOffset((m.F+dy)*s, 1, s) - m.F
				}
				if thinDev(n.size.W) {
					dx = SnapHairlineOffset((m.E+dx)*s, 1, s) - m.E
				}
			}
		}
	}
	if dx != 0 || dy != 0 {
		c.Translate(dx, dy)
	}
	if !n.transform.IsIdentity() {
		px, py := n.transformOrigin()
		c.Translate(px, py)
		c.Concat(n.transform)
		c.Translate(-px, -py)
	}
	if n.clip != nil {
		n.recordClip(c)
	}
	return true
}

// EndFrame 与 PaintFrame 配对出栈。
func (n *Node) EndFrame(c render.Canvas) {
	if c != nil {
		c.Restore()
	}
}

// PaintSelf 只画节点自身的视觉，**不**递归子节点、不应用边帧。
func (n *Node) PaintSelf(c render.Canvas) {
	if c == nil || !n.visible {
		return
	}
	n.recordSelf(c)
}

// FrameMatrix 返回 parent ∘ 节点边帧 的矩阵（offset + 以支点为中心的 transform）。
//
// 与 PaintFrame 是同一份数学，只是以矩阵形式返回：合成层需要"先知道
// 节点在设备空间的落点，再决定离屏缓冲开多大"，而 Canvas 的 Save/Translate
// 只能顺序施加、拿不到中间结果。
func (n *Node) FrameMatrix(parent geom.Matrix) geom.Matrix {
	m := parent.Concat(geom.Translate(n.offset.X, n.offset.Y))
	if n.transform.IsIdentity() {
		return m
	}
	px, py := n.transformOrigin()
	return m.Concat(geom.Translate(px, py)).
		Concat(n.transform).
		Concat(geom.Translate(-px, -py))
}

// 组透明度（opacity<1）**不在这里处理**：把子树逐指令乘 alpha 会在
// 重叠处重复变暗，是错的。正确做法是离屏合成——composite 会为 opacity<1
// 的节点升级成 OpacityLayer（ReasonOpacity），由它整体混合。
// 因此直接调 Record 得到的 DisplayList 是"不透明版本"，这是刻意的：
// Record 只负责指令，层语义属于合成阶段。

// transformOrigin 返回变换支点（默认节点中心，可用 SetTransformOrigin 改）。
func (n *Node) transformOrigin() (float32, float32) {
	a := n.transformOriginAlign()
	p := a.AlignChild(n.size.W, n.size.H, 0, 0)
	return p.X, p.Y
}

// recordClip 应用裁剪。矩形走 scissor，圆角走 ClipRRect（精确覆盖率，
// 只算裁剪包围盒），任意路径走 ClipPath。
func (n *Node) recordClip(c render.Canvas) {
	s := n.clip
	r := s.Rect
	if r.IsEmpty() {
		r = geom.RectXYWH(0, 0, n.size.W, n.size.H)
	}
	switch {
	case s.Path != nil:
		c.ClipPath(s.Path)
	case s.Radius > 0:
		c.ClipRRect(r, s.Radius)
	default:
		c.ClipRect(r)
	}
}

// recordSelf 画节点自身的视觉（不含子树）。
func (n *Node) recordSelf(c render.Canvas) {
	if n.backdropBlur > 0 {
		radius := float32(0)
		if n.box != nil {
			radius = n.box.Radius
		}
		rect := geom.RectXYWH(0, 0, n.size.W, n.size.H)
		if n.backdropBlurKey != 0 {
			if kc, ok := c.(interface {
				BackdropBlurKey(geom.Rect, float32, float32, uint64)
			}); ok {
				kc.BackdropBlurKey(rect, radius, n.backdropBlur, n.backdropBlurKey)
			} else {
				c.BackdropBlur(rect, radius, n.backdropBlur)
			}
		} else {
			c.BackdropBlur(rect, radius, n.backdropBlur)
		}
	}
	switch n.kind {
	case KindBox, KindStack, KindFlex:
		// 容器也画自己的 box：表格行斑马纹/选中态、树节点选中、下拉项
		// 高亮、弹层面板底色都写在 Flex/Stack 的 SetBox 上。以前只认
		// KindBox，这些填充从未上屏（--audit 的点击零像素变化暴露）。
		n.recordBox(c)
	case KindText:
		n.recordText(c)
	case KindPath:
		n.recordPath(c)
	case KindImage:
		n.recordImage(c)
	case KindCustomPaint:
		if n.custom != nil {
			n.custom(c, n.size)
		}
	}
}

// deviceAlignedRect 在纯平移（scale=1）录制矩阵下把盒外框对齐到整像素：
// 按盒中心取整外框左上边界，保留四舍五入后的整像素宽高；圆角填充与描边
// 共用同一公式，保证圆环/内圆点在任意小数布局偏移下同心且墨迹尺寸不丢。
func (n *Node) deviceAlignedRect(c render.Canvas) (geom.Rect, bool) {
	rc, ok := c.(*render.Recorder)
	if !ok {
		return geom.Rect{}, false
	}
	m := rc.Matrix()
	if !(m.A == 1 && m.B == 0 && m.C == 0 && m.D == 1) {
		return geom.Rect{}, false
	}
	iw := maxf(1, float32(math.Round(float64(n.size.W))))
	ih := maxf(1, float32(math.Round(float64(n.size.H))))
	cx := m.E + n.size.W*0.5
	cy := m.F + n.size.H*0.5
	ox := float32(math.Round(float64(cx - iw*0.5)))
	oy := float32(math.Round(float64(cy - ih*0.5)))
	return geom.RectXYWH(ox-m.E, oy-m.F, iw, ih), true
}

func (n *Node) recordBox(c render.Canvas) {
	b := n.box
	if b == nil {
		return
	}
	r := geom.RectXYWH(0, 0, n.size.W, n.size.H)

	// 阴影：Blur<=0 走硬阴影（偏移 + spread 的直接填充，零成本）；
	// Blur>0 交给 composite 的滤镜层做离屏卷积——这里**不能**同时画，
	// 否则硬影和软影会叠成两层。
	if b.Shadow != nil && b.Shadow.Color.A > 0 && b.Shadow.Blur <= 0 {
		sr := r.Offset(b.Shadow.Dx, b.Shadow.Dy)
		radius := b.Radius
		if radius == 0 && b.Corners != nil {
			radius = maxf(maxf(b.Corners.TL, b.Corners.TR), maxf(b.Corners.BR, b.Corners.BL))
		}
		if sp := b.Shadow.Spread; sp != 0 {
			sr = sr.Expand(sp)
			radius += sp
			if radius < 0 {
				radius = 0
			}
		}
		if b.Corners != nil {
			// 分角圆角元素（组合按钮等）：阴影轮廓必须沿用同一组分角半径，
			// 否则直角侧被错误削圆（Dropdown.Button 右钮底影起点内缩，
			// 形成截断短线）。
			adj := func(v float32) float32 {
				v += b.Shadow.Spread
				if v < 0 {
					return 0
				}
				return v
			}
			c.FillPath(render.NewPath().AddCornerRRect(sr,
				adj(b.Corners.TL), adj(b.Corners.TR), adj(b.Corners.BR), adj(b.Corners.BL)),
				render.Fill(b.Shadow.Color))
		} else {
			c.FillRRect(sr, radius, render.Fill(b.Shadow.Color))
		}
	}
	if b.Fill.Shader != nil || !b.Fill.Color.IsTransparent() {
		switch {
		case b.Corners != nil:
			c.FillPath(render.NewPath().AddCornerRRect(r,
				b.Corners.TL, b.Corners.TR, b.Corners.BR, b.Corners.BL), b.Fill)
		case b.Radius > 0:
			rf := r
			// 整圆（半径覆盖短边一半，如 Radio 选中圆点/圆点徽标）与描边
			// 共用像素吸附以保持同心；大圆角面板/卡片保持原始小数边界，
			// 避免吸附扩张离屏层边界破坏 contents_opaque/LCD 文字判定。
			if b.Radius*2 >= minf(n.size.W, n.size.H) {
				if aligned, ok := n.deviceAlignedRect(c); ok {
					rf = aligned
				}
			}
			c.FillRRect(rf, b.Radius, b.Fill)
		default:
			c.FillRect(r, b.Fill)
		}
	}
	if b.Border.StrokeWidth > 0 && !b.Border.Color.IsTransparent() &&
		b.Border.Color.A > 0 && b.Fill.Color != b.Border.Color {
		// CSS border-box 语义：边框画在盒**内**。描边路径内缩半线宽——
		// 否则描边骑在盒边上，内外各半：内侧墨量只剩 50%（行色=Mix(边框，
		// 底色)），边框颜色断言不可靠、视觉上边框发虚且向外溢出半像素。
		bw := b.Border.StrokeWidth
		inset := bw * 0.5
		r2 := geom.RectXYWH(inset, inset, n.size.W-bw, n.size.H-bw)
		// 设备像素对齐（CSS border 渲染语义：1px 就是 1px 实色）：布局是
		// 分数坐标（行高 1.5×14=21、gap 8 累加出 .2/.6 尾数），不取整时
		// 1px 描边跨两个像素行各 AA 一半——浅色边框（#D9D9D9）还能混过
		// tol，饱和色（主色/红/黄）墨量被白底稀释到断言必失败。
		// 描边以路径为中心覆盖 [p-0.5, p+0.5]：路径对齐到**半整数**设备
		// 像素，描边才正好铺满一个像素行（整数路径仍会跨行各半）。
		// 四条边必须整体对齐且保持外框墨迹尺寸不变（与圆角填充共用
		// deviceAlignedRect）；仅在纯平移矩阵（scale=1）下取整，带缩放的
		// HiDPI 路径不动。
		if aligned, ok := n.deviceAlignedRect(c); ok {
			r2 = geom.RectXYWH(aligned.Min.X+inset, aligned.Min.Y+inset,
				maxf(0, aligned.W()-2*inset), maxf(0, aligned.H()-2*inset))
		}
		if b.Corners != nil {
			shrink := func(v float32) float32 {
				if v -= inset; v < 0 {
					return 0
				}
				return v
			}
			c.StrokePath(render.NewPath().AddCornerRRect(r2,
				shrink(b.Corners.TL), shrink(b.Corners.TR),
				shrink(b.Corners.BR), shrink(b.Corners.BL)), b.Border)
		} else if b.Radius > 0 {
			radius := b.Radius - inset
			if radius < 0 {
				radius = 0
			}
			c.StrokePath(render.NewPath().AddRRect(r2, radius), b.Border)
		} else {
			c.StrokePath(render.NewPath().AddRect(r2), b.Border)
		}
	}
}

// recordText 录制文字本体 + 选区高亮 + 组合串下划线。
//
// 顺序：选区矩形在文字之前（文字盖在高亮上）、下划线在文字之后（1px 压在
// 笔画下沿）。rune 区间到 x 的换算用字形簇的**行内 rune 位**
// （text.Glyph.Cluster）：折行/合字簇取簇起点，单行输入即逐字推进。
// 行起点按 Layout.Lines 与 Src 并行对齐（折行无换行符、空行对应单个 '\n'）。
func (n *Node) recordText(c render.Canvas) {
	t := n.text
	if t == nil || t.Layout == nil {
		return
	}
	lay := t.Layout
	size := lay.Font.Size
	if !(size > 0) {
		size = 14
	}
	// 文本节点宽 = 排版目标宽（desiredText 回填）；Layout.Size.W 是自然
	// 行宽。对齐必须在节点盒内生效（CSS text-align），否则居中/右对齐
	// 只能按最长行宽对齐、而不是在父级给的容器宽内对齐。
	dx := float32(0)
	if n.size.W > lay.Size.W {
		switch lay.Align {
		case text.AlignCenter:
			dx = (n.size.W - lay.Size.W) * 0.5
		case text.AlignEnd:
			dx = n.size.W - lay.Size.W
		}
	}
	hasSel := t.SelEnd > t.SelStart && t.SelectionColor.A > 0
	hasComp := t.ComposingEnd > t.ComposingStart
	type seg struct {
		line   int
		x0, x1 float32
		kind   TextClauseKind
	}
	var under []seg
	if hasSel || hasComp {
		src := []rune(t.Src)
		pos := int32(0)
		for i := range lay.Lines {
			line := &lay.Lines[i]
			// 段落换行：折行行的行首不会先遇到 '\n'。
			if int(pos) < len(src) && src[pos] == '\n' {
				pos++
			}
			start := pos
			nRunes := int32(len([]rune(line.Text)))
			pos += nRunes
			if hasSel {
				s, e := max32(t.SelStart, start), min32(t.SelEnd, start+nRunes)
				if e > s {
					x0, x1 := lineRuneX(line, s-start), lineRuneX(line, e-start)
					if x1 > x0 {
						y := line.Baseline - size
						c.FillRect(geom.RectXYWH(dx+x0, y, x1-x0, size*1.25), render.Fill(t.SelectionColor))
					}
				}
			}
			if hasComp {
				addSeg := func(s, e int32, kind TextClauseKind) {
					s, e = max32(s, start), min32(e, start+nRunes)
					s, e = max32(s, t.ComposingStart), min32(e, t.ComposingEnd)
					if e <= s {
						return
					}
					x0, x1 := lineRuneX(line, s-start), lineRuneX(line, e-start)
					if x1 > x0 {
						under = append(under, seg{line: i, x0: x0, x1: x1, kind: kind})
					}
				}
				if len(t.ComposingClauses) > 0 {
					for _, cl := range t.ComposingClauses {
						addSeg(cl.Start, cl.End, cl.Kind)
					}
				} else {
					addSeg(t.ComposingStart, t.ComposingEnd, TextClauseInput)
				}
			}
		}
	}
	c.DrawText(lay, geom.Pt(dx, 0), t.Color)
	if len(under) > 0 {
		th := size * 0.07
		if th < 1 {
			th = 1
		}
		for _, u := range under {
			line := &lay.Lines[u.line]
			y := line.Baseline + size*0.12
			x0 := dx + u.x0
			switch u.kind {
			case TextClauseConverted:
				c.FillRect(geom.RectXYWH(x0, y, u.x1-u.x0, th*2), render.Fill(t.Color))
			case TextClauseTarget:
				c.FillRect(geom.RectXYWH(x0, y, u.x1-u.x0, th), render.Fill(t.Color))
				c.FillRect(geom.RectXYWH(x0, y+th+2, u.x1-u.x0, th), render.Fill(t.Color))
			default:
				c.FillRect(geom.RectXYWH(x0, y, u.x1-u.x0, th), render.Fill(t.Color))
			}
		}
	}
}

// lineRuneX 返回行内 rune 位 idx 的 x（簇起点对齐；越界取行宽）。
func lineRuneX(line *text.Line, idx int32) float32 {
	if idx <= 0 {
		return 0
	}
	for _, g := range line.Glyphs {
		if g.Cluster >= idx {
			return g.X
		}
	}
	return line.Width
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func (n *Node) recordPath(c render.Canvas) {
	p := n.path
	if p == nil || p.Path == nil {
		return
	}
	b := p.Path.Bounds()
	// 路径坐标是"路径自己的"空间；节点尺寸由 bounds（含半线宽）得到，
	// 因此把路径左上角对齐到节点左上角，描边自动居中在边界内。
	var pad float32
	if p.Paint.StrokeWidth > 0 {
		pad = p.Paint.StrokeWidth * 0.5
	}
	c.Save()
	c.Translate(pad-b.Min.X, pad-b.Min.Y)
	c.DrawPath(p.Path, p.Paint)
	c.Restore()
}

func (n *Node) recordImage(c render.Canvas) {
	im := n.image
	if im == nil || im.Image == nil {
		return
	}
	c.DrawImage(im.Image, n.imageFitRect(), render.ImageBilinear)
}

// imageFitRect 按 Fit 计算位图在节点内的目标矩形。
func (n *Node) imageFitRect() geom.Rect {
	dst := geom.RectXYWH(0, 0, n.size.W, n.size.H)
	im := n.image
	if im == nil || im.Image == nil || im.Fit == FitFill || im.Fit == FitNone {
		return dst
	}
	srcW, srcH := float32(im.Image.W), float32(im.Image.H)
	if srcW <= 0 || srcH <= 0 {
		return dst
	}
	sx := dst.W() / srcW
	sy := dst.H() / srcH
	s := sx
	if im.Fit == FitContain {
		s = minf(sx, sy)
	} else { // FitCover
		s = maxf(sx, sy)
	}
	w, h := srcW*s, srcH*s
	return geom.RectXYWH(
		dst.Min.X+(dst.W()-w)*0.5,
		dst.Min.Y+(dst.H()-h)*0.5,
		w, h,
	)
}

// LocalHit 判定点是否命中本节点的形状（纯几何，不含遍历与裁剪栈）。
//
// 形状与绘制用**同一份几何**：圆角矩形按圆角判、路径按路径判，
// 避免"点方角也响应"这类不一致。
func (n *Node) LocalHit(p geom.Point) bool {
	if n.size.W <= 0 || n.size.H <= 0 {
		// 零尺寸节点（间距、热区）只在显式声明为矩形命中时按 0 尺寸处理
		return n.hit.Shape == ShapeRect && p == geom.Pt(0, 0)
	}
	switch n.hit.Shape {
	case ShapeRRect:
		return pointInRRect(p, n.size, n.hit.Radius)
	case ShapeCircle:
		cx, cy := n.size.W*0.5, n.size.H*0.5
		rx, ry := cx, cy
		if rx <= 0 || ry <= 0 {
			return false
		}
		dx, dy := (p.X-cx)/rx, (p.Y-cy)/ry
		return dx*dx+dy*dy <= 1
	case ShapePath:
		if n.hit.Path != nil {
			return hitPath(n.hit.Path, p)
		}
		return geom.RectXYWH(0, 0, n.size.W, n.size.H).Contains(p)
	default:
		return geom.RectXYWH(0, 0, n.size.W, n.size.H).Contains(p)
	}
}

// PointInRRect 判定点是否落在 0..size 的圆角矩形内。
//
// 导出是为了让合成层的离屏蒙版与命中测试共用**同一份**圆角几何：
// 蒙版自己算一遍圆角，迟早会出现"点不进的地方画出来了"。
func PointInRRect(p geom.Point, s geom.Size, radius float32) bool {
	return pointInRRect(p, s, radius)
}

// pointInRRect 判定点是否落在圆角矩形内（四角用圆判定）。
func pointInRRect(p geom.Point, s geom.Size, radius float32) bool {
	r := geom.RectXYWH(0, 0, s.W, s.H)
	if !r.Contains(p) {
		return false
	}
	radius = minf(radius, minf(s.W, s.H)*0.5)
	if radius <= 0 {
		return true
	}
	cx := clampf(p.X, radius, s.W-radius)
	cy := clampf(p.Y, radius, s.H-radius)
	dx, dy := p.X-cx, p.Y-cy
	return dx*dx+dy*dy <= radius*radius
}

// hitPath 用路径包围盒做近似命中（精确的点在多边形内判定留给命中缓存优化，
// M2 先用包围盒 + 调用方显式声明 ShapePath 的场景已知形状）。
func hitPath(path *render.Path, p geom.Point) bool {
	return path.Bounds().Contains(p)
}

// RecordTree 录制整棵树，返回一个 DisplayList。
//
// 这是"没有合成层"时的扁平化路径：整棵树进一个列表。
// 有 Reason 的子树由 composite 单独录制（见 composite/tree.go）。
func (n *Node) RecordTree(buf *render.DisplayList) *render.DisplayList {
	rec := render.NewRecorder(buf)
	n.Record(rec)
	return rec.Finish()
}
