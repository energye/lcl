package scene

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

// 布局协议（layout-single-pass 定稿）：**预测式 desired + place 收敛**。
//
//	布局前先判定"宽是否确定"（紧约束/fixedW），可预判处提前使用最终约束
//	（fillWidth 钉宽、横向权重份额、紧交叉拉伸、Scroll 内容/视口、终宽
//	补钉），使随后的 place 收敛重排命中约束缓存——嵌套 fill/权重链保持
//	每节点 1 次（历史 2^k 重排的根因消除）。
//
//	place 段（placeStackLike/placeFlex/…）保留"按最终尺寸给一套收敛约束
//	再定位"的旧语义：文本终宽换行、shrink-to-fit 系、auto 交叉拉伸等
//	不可预判处都在这里收敛，像素与旧协议逐字节一致（A/B diff=0）。
//
// 纪律（03-ENGINE.md §3）：measure 必须可重入、无副作用（除缓存）；
// 布局全程 float32，不做像素取整；禁止在布局里读窗口尺寸或调 TextOut。

// Layout 计算子树布局并返回自身尺寸。
//
// 约束与上次相同且不脏时直接返回缓存——这是"改一个 hover 颜色不重排整棵树"
// 的兜底（真正的保护是 MarkNeedsPaint 不冒泡 MarkNeedsLayout）。
func (n *Node) Layout(c Constraints) geom.Size {
	var act slotBoxOverrides
	hasAct := n.activeSlotBox != nil
	if hasAct {
		act = *n.activeSlotBox
	}
	hit := n.laidOut && n.lastConstraints == c && !n.needsLayout &&
		n.hasSlotBox == hasAct && (!hasAct || n.lastSlotBox == act)
	if layoutCountOn.Load() {
		if hit {
			layoutCacheHits.Add(1)
		} else {
			layoutComputes.Add(1)
			layoutByKind[n.kind].Add(1)
		}
	}
	if hit {
		return n.size
	}
	oldSize := n.size
	n.lastConstraints = c
	n.constraints = c
	n.hasSlotBox = hasAct
	if hasAct {
		n.lastSlotBox = act
	} else {
		n.lastSlotBox = slotBoxOverrides{}
	}
	n.layoutNode(c)
	n.laidOut = true
	n.trackResize(oldSize)
	// 布局已经满足了这次的需要，就地消费掉 needsLayout。
	// needsPaint / needsComposite 不在这里清——它们由帧末统一消费
	//（Container 决定要不要重录/重建层），语义不同不能合并。
	n.needsLayout = false
	return n.size
}

// Relayout 强制重排子树（忽略缓存）。主题/DPI 变化或显式刷新时用。
func (n *Node) Relayout(c Constraints) geom.Size {
	n.invalidateLayoutTree()
	return n.Layout(c)
}

// invalidateLayoutTree 递归标脏布局。
func (n *Node) invalidateLayoutTree() {
	n.needsLayout = true
	n.laidOut = false
	for _, c := range n.children {
		c.invalidateLayoutTree()
	}
}

// finishBox 应用节点自身的尺寸覆盖（固定尺寸 / min-max / 宽高比）。
//
// 顺序：固定尺寸 → 节点 min/max → 宽高比。父约束最后再生效（在 Layout 里），
// 因此"父给了紧约束"永远赢——这是 ConstrainedBox 的语义，也是唯一不会
// 让子节点撑破父节点的顺序。
func (n *Node) finishBox(c Constraints, desired geom.Size) geom.Size {
	w, h := desired.W, desired.H
	if fw := n.boxFixedW(); isSet(fw) {
		w = fw
	}
	if fh := n.boxFixedH(); isSet(fh) {
		h = fh
	}
	if mw := n.boxMinW(); isSet(mw) {
		w = maxf(w, mw)
	}
	if mw := n.boxMaxW(); isSet(mw) {
		w = minf(w, mw)
	}
	if mh := n.boxMinH(); isSet(mh) {
		h = maxf(h, mh)
	}
	if mh := n.boxMaxH(); isSet(mh) {
		h = minf(h, mh)
	}
	if r := n.boxRatio(); r > 0 {
		// 宽已定（固定或紧约束）→ 由宽推高；否则由高推宽。
		if isSet(n.boxFixedW()) || c.IsTightWidth() {
			h = w / r
		} else {
			w = h * r
		}
	}
	return geom.Sz(maxf(0, w), maxf(0, h))
}

// ── 叶子 ────────────────────────────────────────────────────────────

func (n *Node) desiredText(c Constraints) geom.Size {
	if n.text == nil || n.text.Layout == nil {
		return geom.Sz(0, 0)
	}
	// 目标排版宽度：节点显式 MaxWidth 优先；否则用父给的可用宽度。
	target := n.text.MaxWidth
	if target <= 0 && c.HasBoundedWidth() {
		target = c.MaxW
	}
	if target > 0 && absf(target-n.text.LayoutW) > 0.5 {
		// 宽度变了就重排。LayoutText 内部按 (字体, 文本) 缓存度量，
		// 所以这里不是"每帧调 GDI"，而是缓存命中。
		//
		// 字体优先取 TextSpec.LayoutFont；没填时退回 Layout 自带的字体。
		// 缺了这条回退会用零值字体重排——字号/行高全变，真窗表现是
		// "重建后文字整体变大/偏移"（输入框 hover 移出后右下偏移的根因）。
		font := n.text.LayoutFont
		if font.Size <= 0 && n.text.Layout != nil {
			font = n.text.Layout.Font
		}
		// 行高倍数按初次排版还原（Options 不存倍数，用 LineHeight/字号反推）。
		// 缺了这条，受限宽重排会把显式行高退回字体默认行高——Divider 标题
		// 25.14→20 的根因（带文字分隔线在真窗被父级有界宽触发重排）。
		lineMul := float32(0)
		if lay := n.text.Layout; lay != nil && lay.LineHeight > 0 && lay.Font.Size > 0 {
			lineMul = lay.LineHeight / lay.Font.Size
		}
		opts := text.Options{
			MaxWidth:   target,
			MaxLines:   n.text.MaxLines,
			Ellipsis:   n.text.Ellipsis,
			Align:      n.text.Layout.Align,
			LineHeight: lineMul,
		}
		n.text.Layout = text.LayoutText(n.text.Src, font, opts)
		n.text.LayoutW = target
	}
	sz := n.text.Layout.Size
	// 宽度取排版宽度（右对齐时布局框要撑满），高度取实际行高和。
	if target > 0 && target > sz.W {
		sz.W = target
	}
	return sz
}

func (n *Node) desiredPath(c Constraints) geom.Size {
	if n.path == nil || n.path.Path == nil {
		return geom.Sz(0, 0)
	}
	b := n.path.Path.Bounds()
	w, h := b.W(), b.H()
	if n.path.Paint.Style == 0 && n.path.Paint.StrokeWidth > 0 {
		// 描边向外扩半个线宽
		half := n.path.Paint.StrokeWidth * 0.5
		w += 2 * half
		h += 2 * half
	}
	return geom.Sz(w, h)
}

func (n *Node) desiredImage(c Constraints) geom.Size {
	if n.image == nil || n.image.Image == nil {
		return geom.Sz(0, 0)
	}
	src := geom.Sz(float32(n.image.Image.W), float32(n.image.Image.H))
	fw, fh := n.boxFixedW(), n.boxFixedH()
	switch {
	case isSet(fw) && isSet(fh):
		return geom.Sz(fw, fh)
	case isSet(fw):
		return geom.Sz(fw, fw*src.H/maxf(1, src.W))
	case isSet(fh):
		return geom.Sz(fh*src.W/maxf(1, src.H), fh)
	}
	return src
}

func (n *Node) desiredSingle(c Constraints) geom.Size {
	if len(n.children) == 0 {
		return c.MinSize()
	}
	inner := c.Deflate(n.padding)
	child := n.children[0]
	want := inner.Loosen()
	if n.kind == KindTransform || n.kind == KindOpacity || n.kind == KindEffect {
		// 这三种不改变布局尺寸：给子节点紧约束，尺寸随子节点。
		want = inner
	}
	s := child.Layout(want)
	s = addMargin(child, s)
	return geom.Sz(s.W+n.padding.Horizontal(), s.H+n.padding.Vertical())
}

// ── Stack / Box ─────────────────────────────────────────────────────

// placeStackLike 把子节点按 align 叠放在 padding 内容区。
func (n *Node) placeStackLike() {
	inner := n.ContentSize()
	ox, oy := n.ContentOrigin().X, n.ContentOrigin().Y
	for _, ch := range n.children {
		if ch.positioned {
			continue // placeChildren 末尾统一处理
		}
		s := ch.Layout(fillWidthCons(ch, LooseConstraints(inner), inner))
		s = addMargin(ch, s)
		p := n.align.AlignChild(inner.W, inner.H, s.W, s.H)
		ch.moveTo(geom.Pt(ox+p.X+ch.margin.Left, oy+p.Y+ch.margin.Top))
	}
	for _, ch := range n.children {
		if !ch.positioned {
			continue
		}
		// 绝对定位：偏移相对内容区原点。尺寸默认按内容区紧约束（铺满）；
		// keepSize=true 的（浮层/影子/滑块手柄）按自身期望尺寸，不受父级
		// 内容区钳制——松约束仍会把超过父级的子节点压小（4px 滑轨上的
		// 14px 手柄被压成 8px 椭圆），与"保持自身尺寸"的语义相悖。
		if ch.keepSize {
			ch.Layout(Unbounded())
		} else {
			ch.Layout(TightConstraints(inner))
		}
		ch.moveTo(geom.Pt(ox+ch.position.X+ch.margin.Left, oy+ch.position.Y+ch.margin.Top))
	}
}

// ── Flex / Wrap ─────────────────────────────────────────────────────

// mainOf / crossOf 取尺寸在主轴/交叉轴上的分量。
func mainOf(a Axis, s geom.Size) float32 {
	if a == Horizontal {
		return s.W
	}
	return s.H
}

func crossOf(a Axis, s geom.Size) float32 {
	if a == Horizontal {
		return s.H
	}
	return s.W
}

func sizeOf(a Axis, main, cross float32) geom.Size {
	if a == Horizontal {
		return geom.Sz(main, cross)
	}
	return geom.Sz(cross, main)
}

// ptOf 同 sizeOf，但产出 Point（放置子节点时用）。
func ptOf(a Axis, main, cross float32) geom.Point {
	if a == Horizontal {
		return geom.Pt(main, cross)
	}
	return geom.Pt(cross, main)
}

// desiredWrap 需要真正跑一遍换行，才知道有几行、最宽一行多宽。
//
// 子项按无界约束测自然尺寸（CSS flex-wrap 的 max-content 语义）：
// 有界宽会让文本节点把自身宽回填成整行（desiredText 的右对齐填充），
// 每个子项占满一行、换行彻底失效。
func (n *Node) desiredWrap(inner Constraints) geom.Size {
	maxMain := mainOf(n.axis, inner.MaxSize())
	if !hasBoundedMain(n.axis, inner) {
		maxMain = Inf
	}
	// 节点显式主轴尺寸（SetWidth/SetHeight）优先于父级可用空间：
	// CSS 里 width 固定时按自身宽换行（否则先按父宽算行数，高度差）。
	if n.axis == Horizontal && isSet(n.boxFixedW()) {
		maxMain = maxf(0, n.boxFixedW()-n.padding.Horizontal())
	} else if n.axis == Vertical && isSet(n.boxFixedH()) {
		maxMain = maxf(0, n.boxFixedH()-n.padding.Vertical())
	}
	var runMain, runCross, maxRunMain, totalCross float32
	var runAscent, runDescent float32
	runs := 1
	useCSS := n.useCSSFlex()
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		var s geom.Size
		baseInner := float32(0)
		measuredMain := false
		if useCSS {
			grow, _, mode, basis, _ := cssFlexItemSpec(ch)
			resolved := mode
			if resolved == FlexBasisPercent {
				if maxMain < Inf {
					baseInner = maxf(0, basis*maxMain)
				} else {
					resolved = FlexBasisAuto
				}
			}
			if resolved == FlexBasisAuto {
				s = ch.Layout(Unbounded())
				baseInner = mainOf(n.axis, s)
				measuredMain = true
			} else {
				if resolved == FlexBasisPx {
					baseInner = maxf(0, basis)
				}
				if grow > 0 {
					s = ch.Layout(Unbounded())
				} else {
					var cs Constraints
					if n.axis == Horizontal {
						cs = NewConstraints(baseInner, baseInner, 0, Inf)
					} else {
						cs = NewConstraints(0, Inf, baseInner, baseInner)
					}
					s = ch.Layout(cs)
				}
			}
		} else {
			s = ch.Layout(Unbounded())
		}
		outer := addMargin(ch, s)
		m, cr := mainOf(n.axis, outer), crossOf(n.axis, outer)
		if useCSS && !measuredMain {
			m = baseInner + marginMain(n.axis, ch)
		}
		asc, desc := float32(0), float32(0)
		if n.axis == Horizontal {
			b := ch.margin.Top + nodeFirstBaseline(ch)
			asc, desc = b, cr-b
		}
		need := m
		if runMain > 0 {
			need += n.gap
		}
		if maxMain < Inf && runMain+need > maxMain && runMain > 0 {
			maxRunMain = maxf(maxRunMain, runMain)
			totalCross += wrapRunCross(n, runCross, runAscent, runDescent)
			runs++
			runMain, runCross = m, cr
			runAscent, runDescent = asc, desc
			continue
		}
		runMain += need
		runCross = maxf(runCross, cr)
		runAscent = maxf(runAscent, asc)
		runDescent = maxf(runDescent, desc)
	}
	maxRunMain = maxf(maxRunMain, runMain)
	totalCross += wrapRunCross(n, runCross, runAscent, runDescent)
	if runs > 1 {
		totalCross += n.runGap * float32(runs-1)
	}
	w := maxRunMain
	h := totalCross
	if n.axis == Horizontal {
		return geom.Sz(w+n.padding.Horizontal(), h+n.padding.Vertical())
	}
	return geom.Sz(h+n.padding.Horizontal(), w+n.padding.Vertical())
}

func hasBoundedMain(a Axis, c Constraints) bool {
	if a == Horizontal {
		return c.HasBoundedWidth()
	}
	return c.HasBoundedHeight()
}

// childConstraints 给 flex 子节点造约束。
// flex=true 时主轴是"固定份额"，否则主轴是 0..Inf（自然尺寸）。
func (n *Node) childConstraints(inner geom.Size, flex bool, share float32) Constraints {
	if flex {
		if n.axis == Horizontal {
			return NewConstraints(share, share, 0, inner.H)
		}
		return NewConstraints(0, inner.W, share, share)
	}
	if n.axis == Horizontal {
		return NewConstraints(0, Inf, 0, inner.H)
	}
	return NewConstraints(0, inner.W, 0, Inf)
}

// fillWidthCons 落实子项的 fillWidth（CSS width:100%）：容器内宽有界时
// 把子项宽度钉到内容宽；无界保持原约束（百分比在不定宽包含块中按 auto）。
func fillWidthCons(ch *Node, c Constraints, inner geom.Size) Constraints {
	if ch.fillWidth && inner.W > 0 && inner.W < Inf {
		c.MinW, c.MaxW = inner.W, inner.W
	}
	return c
}

// placeFlex 按最终尺寸分配主轴空间并定位。
func (n *Node) placeFlex() {
	if n.wrap {
		n.placeWrap()
		return
	}
	if n.useCSSFlex() {
		n.placeCSSFlex()
		return
	}
	inner := n.ContentSize()
	ox, oy := n.ContentOrigin().X, n.ContentOrigin().Y
	main := mainOf(n.axis, inner)
	cross := crossOf(n.axis, inner)

	// ① 非 flex 子节点先测（主轴拿自然尺寸）
	var used float32
	visible := 0
	totalFlex := float32(0)
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		visible++
		if ch.flex > 0 {
			totalFlex += ch.flex
			continue
		}
		s := ch.Layout(fillWidthCons(ch, n.childConstraints(inner, false, 0), inner))
		used += mainOf(n.axis, addMargin(ch, s))
	}
	if visible > 1 {
		used += n.gap * float32(visible-1)
	}

	// ② 剩余空间按权重分配
	free := maxf(0, main-used)
	unit := float32(0)
	if totalFlex > 0 {
		unit = free / totalFlex
	}

	// ③ 测 flex 子节点，并把每项的"主轴份额区间"记下来。
	//
	// 为什么要记：交叉轴拉伸（CrossStretch）需要**重测**子节点（交叉轴变紧），
	// 重测时主轴约束必须保持第③步分配的结果，否则会把 flex 份额冲掉——
	// 这正是 `--layout` 第一轮把 100 宽打成 0 宽的原因。
	shareMin := make([]float32, len(n.children))
	shareMax := make([]float32, len(n.children))
	for i, ch := range n.children {
		shareMax[i] = Inf
		if !ch.visibleInLayout() || ch.flex <= 0 {
			continue
		}
		share := maxf(0, unit*ch.flex-marginMain(n.axis, ch))
		shareMax[i] = share
		if ch.flexFit == FlexLoose {
			shareMin[i] = 0
		} else {
			shareMin[i] = share
		}
		var cs Constraints
		if n.axis == Horizontal {
			cs = NewConstraints(shareMin[i], shareMax[i], 0, inner.H)
		} else {
			cs = NewConstraints(0, inner.W, shareMin[i], shareMax[i])
			// fillWidth 在纵向容器交叉轴同样生效（与 ① 非权重子一致；
			// 权重子漏钉宽会让 fillWidth+flex 的外壳收缩到内容自然宽）。
			if ch.fillWidth {
				cs = fillWidthCons(ch, cs, inner)
			}
		}
		ch.Layout(cs)
	}

	// ④ 重算实际占用（flex 子节点的真实尺寸由它们自己决定）
	used = 0
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		used += mainOf(n.axis, addMargin(ch, ch.Size()))
	}
	if visible > 1 {
		used += n.gap * float32(visible-1)
	}

	// ⑤ 主轴游标：MainSpaceXxx 决定起点与额外间隙
	cursor, extra := mainJustify(n.mainAlign, main, used, visible)

	useBaseline := n.crossAlign == CrossBaseline && n.axis == Horizontal
	var baseAscent float32
	if useBaseline {
		baseAscent, _ = baselineExtents(n.children)
	}

	first := true
	for i, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		if !first {
			cursor += n.gap + extra
		}
		first = false

		// 交叉轴拉伸必须**先于**读数：它会把交叉尺寸改掉。
		// 但主轴游标依赖的 m 是主轴分量，不受交叉轴改变影响，所以顺序安全。
		if n.crossAlign == CrossStretch && !isSet(n.fixedCross(ch)) {
			target := maxf(0, cross-marginCross(n.axis, ch))
			var cs Constraints
			if n.axis == Horizontal {
				cs = NewConstraints(shareMin[i], shareMax[i], target, target)
			} else {
				cs = NewConstraints(target, target, shareMin[i], shareMax[i])
			}
			ch.Layout(cs)
		}

		s := addMargin(ch, ch.Size())
		m, cr := mainOf(n.axis, s), crossOf(n.axis, s)

		var co float32
		switch n.crossAlign {
		case CrossStart:
			co = 0
		case CrossCenter:
			co = (cross - cr) / 2
		case CrossEnd:
			co = cross - cr
		case CrossStretch:
			co = 0
		case CrossBaseline:
			if n.axis == Horizontal {
				co = baseAscent - (ch.margin.Top + nodeFirstBaseline(ch))
			} else {
				co = 0
			}
		}

		pt := ptOf(n.axis, cursor+marginMainStart(n.axis, ch), co+marginCrossStart(n.axis, ch))
		ch.moveTo(geom.Pt(ox+pt.X, oy+pt.Y))
		cursor += m
	}
}

// placeWrap 按行（run）摆放。支持 CSS flex-wrap 语义：每行独立
// justify-content、align-items（含 baseline/stretch）、wrap-reverse 行序，
// 以及多行容器默认 align-content:normal（等价 stretch）的多余交叉空间均分。
func (n *Node) placeWrap() {
	inner := n.ContentSize()
	ox, oy := n.ContentOrigin().X, n.ContentOrigin().Y
	maxMain := mainOf(n.axis, inner)
	crossAvail := crossOf(n.axis, inner)

	type wrapItem struct {
		ch        *Node
		main      float32
		cross     float32
		outerBase float32
		grow      float32
		shrink    float32
		baseInner float32
		fillW     float32
		loose     bool
		mainLo    float32
		mainHi    float32
	}
	type wrapRun struct {
		items    []wrapItem
		mainUsed float32
		cross    float32
		ascent   float32
		descent  float32
	}
	var runs []wrapRun
	var cur wrapRun
	appendRun := func() {
		if len(cur.items) == 0 {
			return
		}
		runs = append(runs, cur)
		cur = wrapRun{}
	}
	useCSS := n.useCSSFlex()
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		var m, cr float32
		it := wrapItem{ch: ch, mainHi: Inf}
		if useCSS {
			grow, shrink, mode, basis, loose := cssFlexItemSpec(ch)
			it.grow, it.shrink, it.loose = grow, shrink, loose
			if ch.fillWidth && inner.W > 0 && inner.W < Inf {
				it.fillW = inner.W
			}
			resolved := mode
			baseInner := float32(0)
			if resolved == FlexBasisPercent {
				if maxMain < Inf {
					baseInner = maxf(0, basis*maxMain)
				} else {
					resolved = FlexBasisAuto
				}
			}
			switch resolved {
			case FlexBasisAuto:
				s := ch.Layout(fillWidthCons(ch, Unbounded(), inner))
				baseInner = mainOf(n.axis, s)
			case FlexBasisPx:
				baseInner = maxf(0, basis)
			}
			it.baseInner = baseInner
			m = baseInner + marginMain(n.axis, ch)
			it.main = m
		} else {
			// 自然尺寸测量（max-content 语义）；fillWidth 子项钉到内容宽
			//（独占整行，CSS width:100%）。
			s := ch.Layout(fillWidthCons(ch, Unbounded(), inner))
			s = addMargin(ch, s)
			m, cr = mainOf(n.axis, s), crossOf(n.axis, s)
			it.main, it.cross = m, cr
		}
		need := m
		if len(cur.items) > 0 {
			need += n.gap
		}
		if len(cur.items) > 0 && cur.mainUsed+need > maxMain {
			appendRun()
			need = m
		}
		if len(cur.items) > 0 {
			cur.mainUsed += n.gap
		}
		cur.items = append(cur.items, it)
		cur.mainUsed += m
	}
	appendRun()

	if useCSS {
		for ri := range runs {
			run := &runs[ri]
			gapTotal := n.gap * float32(len(run.items)-1)
			baseUsed := gapTotal
			for j := range run.items {
				baseUsed += run.items[j].main
			}
			free := float32(0)
			if maxMain < Inf {
				free = maxMain - baseUsed
			}
			var totalGrow, totalShrink float32
			if free > 0 {
				for j := range run.items {
					totalGrow += run.items[j].grow
				}
			} else if free < 0 {
				for j := range run.items {
					totalShrink += run.items[j].shrink * run.items[j].baseInner
				}
			}
			for j := range run.items {
				it := &run.items[j]
				target := it.baseInner
				if free > 0 && totalGrow > 0 {
					target += free * it.grow / totalGrow
				} else if free < 0 && totalShrink > 0 {
					target -= (-free) * it.shrink * it.baseInner / totalShrink
				}
				target = maxf(0, target)
				lo, hi := target, target
				if it.loose {
					lo = 0
				}
				it.mainLo, it.mainHi = lo, hi
				var cs Constraints
				if n.axis == Horizontal {
					cs = NewConstraints(lo, hi, 0, Inf)
				} else {
					cs = NewConstraints(0, Inf, lo, hi)
				}
				if it.fillW > 0 && it.fillW < Inf {
					cs.MinW, cs.MaxW = it.fillW, it.fillW
				}
				s := it.ch.Layout(cs)
				outer := addMargin(it.ch, s)
				it.main = mainOf(n.axis, outer)
				it.cross = crossOf(n.axis, outer)
			}
		}
	}
	for ri := range runs {
		run := &runs[ri]
		run.cross = 0
		run.ascent = 0
		run.descent = 0
		run.mainUsed = 0
		for j := range run.items {
			it := &run.items[j]
			if j > 0 {
				run.mainUsed += n.gap
			}
			run.mainUsed += it.main
			run.cross = maxf(run.cross, it.cross)
			if n.axis == Horizontal {
				it.outerBase = it.ch.margin.Top + nodeFirstBaseline(it.ch)
				run.ascent = maxf(run.ascent, it.outerBase)
				run.descent = maxf(run.descent, it.cross-it.outerBase)
			}
		}
		run.cross = wrapRunCross(n, run.cross, run.ascent, run.descent)
	}

	// 多行容器默认 align-content: normal → stretch：多余交叉空间均分行槽。
	slots := make([]float32, len(runs))
	var totalCross float32
	for i := range runs {
		slots[i] = runs[i].cross
		totalCross += runs[i].cross
	}
	if len(runs) > 1 {
		totalCross += n.runGap * float32(len(runs)-1)
	}
	if extra := crossAvail - totalCross; extra > 0 && len(runs) > 0 {
		add := extra / float32(len(runs))
		for i := range slots {
			slots[i] += add
		}
	}
	// 行槽起点（交叉轴）：普通从头排，wrap-reverse 从交叉末端反向排。
	slotStart := make([]float32, len(runs))
	if !n.wrapReverse {
		c := float32(0)
		for i := range runs {
			slotStart[i] = c
			c += slots[i] + n.runGap
		}
	} else {
		c := crossAvail
		for i := range runs {
			c -= slots[i]
			slotStart[i] = c
			c -= n.runGap
		}
	}

	for ri := range runs {
		run := &runs[ri]
		slot := slots[ri]
		cursor, extraMain := mainJustify(n.mainAlign, maxMain, run.mainUsed, len(run.items))
		for j := range run.items {
			it := &run.items[j]
			ch := it.ch
			if j > 0 {
				cursor += n.gap + extraMain
			}
			// 交叉轴拉伸：auto 交叉尺寸铺满本行槽；固定交叉尺寸回退起点。
			if n.crossAlign == CrossStretch && !isSet(n.fixedCross(ch)) {
				target := maxf(0, slot-marginCross(n.axis, ch))
				var cs Constraints
				if n.axis == Horizontal {
					cs = NewConstraints(it.mainLo, it.mainHi, target, target)
				} else {
					cs = NewConstraints(target, target, it.mainLo, it.mainHi)
				}
				cs = fillWidthCons(ch, cs, inner)
				ch.Layout(cs)
				it.main = mainOf(n.axis, addMargin(ch, ch.Size()))
				it.cross = crossOf(n.axis, addMargin(ch, ch.Size()))
			}
			var co float32
			switch n.crossAlign {
			case CrossStart:
				if n.wrapReverse {
					co = slot - it.cross
				}
			case CrossCenter:
				co = (slot - it.cross) / 2
			case CrossEnd:
				if n.wrapReverse {
					co = 0
				} else {
					co = slot - it.cross
				}
			case CrossStretch:
				if n.wrapReverse && isSet(n.fixedCross(ch)) {
					co = slot - it.cross
				}
			case CrossBaseline:
				if n.axis == Horizontal {
					co = run.ascent - it.outerBase
				} else if n.wrapReverse {
					co = slot - it.cross
				}
			}
			pt := ptOf(n.axis, cursor+marginMainStart(n.axis, ch), slotStart[ri]+co+marginCrossStart(n.axis, ch))
			ch.moveTo(geom.Pt(ox+pt.X, oy+pt.Y))
			cursor += it.main
		}
	}
}

// margin* 取子节点外边距在主/交叉轴上的分量。
func marginMain(a Axis, ch *Node) float32 {
	if a == Horizontal {
		return ch.margin.Left + ch.margin.Right
	}
	return ch.margin.Top + ch.margin.Bottom
}

func marginCross(a Axis, ch *Node) float32 { return marginMain(a.Flip(), ch) }

func marginMainStart(a Axis, ch *Node) float32 {
	if a == Horizontal {
		return ch.margin.Left
	}
	return ch.margin.Top
}

func marginCrossStart(a Axis, ch *Node) float32 { return marginMainStart(a.Flip(), ch) }

func addMargin(ch *Node, s geom.Size) geom.Size {
	return geom.Sz(s.W+ch.margin.Horizontal(), s.H+ch.margin.Vertical())
}

// fixedCross 返回子节点交叉轴上的显式尺寸（用于判断能否拉伸）。
func (n *Node) fixedCross(ch *Node) float32 {
	return childFixedCross(ch, n.axis)
}

// ── Grid ────────────────────────────────────────────────────────────

func (n *Node) desiredGrid(c Constraints) geom.Size {
	inner := c.Deflate(n.padding)
	cols := maxi(1, n.columns)
	cellW := float32(0)
	if inner.HasBoundedWidth() {
		cellW = (inner.MaxW - n.gap*float32(cols-1)) / float32(cols)
	}
	var col, row float32
	var rowH float32
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		span := maxi(1, mini(ch.span, cols))
		var cs Constraints
		if cellW > 0 {
			w := cellW*float32(span) + n.gap*float32(span-1)
			cs = TightConstraints(geom.Sz(w, 0)).Loosen()
			cs = NewConstraints(0, w, 0, Inf)
		} else {
			cs = Unbounded()
		}
		s := ch.Layout(cs)
		s = addMargin(ch, s)
		rowH = maxf(rowH, s.H)
		row += s.H
		col += s.W
	}
	cols2 := cols
	if cellW <= 0 && len(n.children) > 0 {
		cellW = col / float32(cols2)
	}
	rows := (len(n.children) + cols - 1) / cols
	totalH := row + n.gap*float32(maxi(0, rows-1))
	totalW := cellW*float32(cols) + n.gap*float32(cols-1)
	return geom.Sz(totalW+n.padding.Horizontal(), totalH+n.padding.Vertical())
}

func (n *Node) placeGrid() {
	inner := n.ContentSize()
	ox, oy := n.ContentOrigin().X, n.ContentOrigin().Y
	cols := maxi(1, n.columns)
	cellW := (inner.W - n.gap*float32(cols-1)) / float32(cols)

	// 逐行算行高（跨列子节点按 span 展宽）
	type cell struct {
		ch   *Node
		span int
		col  int
		row  int
	}
	cells := make([]cell, 0, len(n.children))
	row := 0
	col := 0
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		span := maxi(1, mini(ch.span, cols))
		if col+span > cols {
			row++
			col = 0
		}
		cells = append(cells, cell{ch: ch, span: span, col: col, row: row})
		col += span
		if col >= cols {
			row++
			col = 0
		}
	}

	rows := row
	if col > 0 {
		rows++
	}
	rowH := make([]float32, maxi(1, rows))
	for _, cl := range cells {
		w := cellW*float32(cl.span) + n.gap*float32(cl.span-1)
		s := cl.ch.Layout(NewConstraints(0, w, 0, Inf))
		s = addMargin(cl.ch, s)
		if cl.row < len(rowH) {
			rowH[cl.row] = maxf(rowH[cl.row], s.H)
		}
	}
	for _, cl := range cells {
		w := cellW*float32(cl.span) + n.gap*float32(cl.span-1)
		h := rowH[cl.row]
		target := geom.Sz(w, maxf(0, h-cl.ch.margin.Vertical()))
		cl.ch.Layout(TightConstraints(target))
		x := float32(cl.col)*(cellW+n.gap) + cl.ch.margin.Left
		var ry float32
		for k := 0; k < cl.row; k++ {
			ry += rowH[k] + n.gap
		}
		cl.ch.moveTo(geom.Pt(ox+x, oy+ry+cl.ch.margin.Top))
	}
}

// ── Scroll ──────────────────────────────────────────────────────────

// placeScroll 按滚动偏移摆内容（纯定位）。
//
// 内容已在布局阶段按最终约束排定，这里只刷新量程（固定尺寸即时生效，
// 见 contentExtent）并平移——不调用子 Layout（SetScrollOffset 高频路径
// 零布局计算，纯滚动 blit 不被额外重排打断）。
func (n *Node) placeScroll() {
	if len(n.children) == 0 {
		return
	}
	ch := n.children[0]
	n.contentSize = n.contentExtent()
	n.scrollOffset = clampf(n.scrollOffset, 0, n.maxScroll())
	// 偏移量化到整像素：blit 搬运要求平移量与像素格对齐（否则残影/抖动），
	// 顺带让文字落在整像素上更锐利。这是软件渲染滚动的既定做法。
	off := float32(int(n.scrollOffset + 0.5))
	if off > n.maxScroll() {
		off = n.maxScroll()
	}
	n.scrollOffset = off
	p := geom.Pt(n.padding.Left, n.padding.Top)
	if n.axis == Vertical {
		p.Y -= n.scrollOffset
	} else {
		p.X -= n.scrollOffset
	}
	ch.moveTo(p)
}

// ── 单子节点容器 ────────────────────────────────────────────────────

func (n *Node) placeSingle() {
	if len(n.children) == 0 {
		return
	}
	inner := n.ContentSize()
	ch := n.children[0]
	var cs Constraints
	switch n.kind {
	case KindTransform, KindOpacity, KindEffect:
		cs = TightConstraints(inner)
	default:
		cs = LooseConstraints(inner)
	}
	s := ch.Layout(cs)
	s = addMargin(ch, s)
	p := n.align.AlignChild(inner.W, inner.H, s.W, s.H)
	ch.moveTo(geom.Pt(n.ContentOrigin().X+p.X+ch.margin.Left, n.ContentOrigin().Y+p.Y+ch.margin.Top))
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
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
