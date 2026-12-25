package scene

import (
	"github.com/energye/lcl/wg/geom"
)

// 单遍布局协议（plan: layout-single-pass）。
//
// 结构：**预测式 desired + 旧 place 收敛**。
//   - 预测式 desired（本文件）：在宽度可预判处（紧约束/fixedW/份额/拉伸/
//     终宽补钉）提前使用最终约束，使后续 place 的二次布局全部命中缓存——
//     嵌套 fillWidth 链因此保持每节点 ≤1 次（指数重排根因消除）。
//   - place 收敛段（layout.go 的 place* 旧实现）：按最终尺寸给子节点一套
//     收敛约束并纯定位。凡预测与最终一致处零计算；不一致处（shrink 链、
//     auto 交叉拉伸、文本终宽换行）退回旧成本，保证**像素与旧协议一致**。
//
// 确定性判定（D2）：宽确定 = 入约束宽紧 ∨ 显式 fixedW；fillWidth 的继承
// 路径表现为父级已把本节点宽钉紧（入约束紧），因此无需向上回溯父链。

// widthDefinite 报告宽度是否布局前确定（D2）。
func widthDefinite(c Constraints, n *Node) bool {
	return c.IsTightWidth() || isSet(n.boxFixedW())
}

// heightDefinite 报告高度是否布局前确定（无 fillHeight）。
func heightDefinite(c Constraints, n *Node) bool {
	return c.IsTightHeight() || isSet(n.boxFixedH())
}

// definiteWidth 在确定轴上复算最终尺寸（与 finishBox+Constrain 同序：
// fixed → min → max → 父约束收口）。
func (n *Node) definiteWidth(c Constraints) float32 {
	w := c.MinW
	if fw := n.boxFixedW(); isSet(fw) {
		w = fw
	}
	if mw := n.boxMinW(); isSet(mw) {
		w = maxf(w, mw)
	}
	if mw := n.boxMaxW(); isSet(mw) {
		w = minf(w, mw)
	}
	return clampf(w, c.MinW, c.MaxW)
}

// definiteHeight 同上（高度轴）。
func (n *Node) definiteHeight(c Constraints) float32 {
	h := c.MinH
	if fh := n.boxFixedH(); isSet(fh) {
		h = fh
	}
	if mh := n.boxMinH(); isSet(mh) {
		h = maxf(h, mh)
	}
	if mh := n.boxMaxH(); isSet(mh) {
		h = minf(h, mh)
	}
	return clampf(h, c.MinH, c.MaxH)
}

// layoutNode 单遍布局入口：预测式尺寸 + place 收敛。
func (n *Node) layoutNode(c Constraints) {
	switch n.kind {
	case KindText:
		n.size = c.Constrain(n.finishBox(c, n.desiredText(c)))
	case KindPath:
		n.size = c.Constrain(n.finishBox(c, n.desiredPath(c)))
	case KindImage:
		n.size = c.Constrain(n.finishBox(c, n.desiredImage(c)))
	case KindBox, KindStack:
		n.predictBoxSize(c)
		n.placeStackLike()
	case KindFlex:
		if n.wrap {
			// Wrap 的换行判决依赖子自然宽，本就需要「测量 → 分行」两段；
			// 直接沿用旧 desiredWrap 尺寸口径 + placeWrap 收敛（像素平价，
			// 非热点链）。
			n.size = c.Constrain(n.finishBox(c, n.desiredWrap(c.Deflate(n.padding))))
			n.placeWrap()
		} else {
			n.predictFlexSize(c)
			n.placeFlex()
		}
	case KindGrid:
		// Grid 尺寸沿用旧 desiredGrid 口径（行高拉伸本就需要两段，不在
		// 预测优化范围）：placeGrid 的行高重测多数命中缓存。
		n.size = c.Constrain(n.finishBox(c, n.desiredGrid(c)))
		n.placeGrid()
	case KindScroll:
		n.layoutScrollSingle(c)
	case KindClip, KindSurface:
		n.size = c.Constrain(n.finishBox(c, n.desiredSingle(c)))
		n.placeSingle()
	case KindTransform, KindOpacity, KindEffect:
		n.size = c.Constrain(n.finishBox(c, n.desiredSingle(c)))
		n.placeSingle()
	case KindSlot:
		n.size = c.Constrain(n.layoutSlot(c))
	default: // KindEmpty / KindCustomPaint
		n.size = c.Constrain(n.finishBox(c, c.MinSize()))
	}
}

// predictBoxSize 预测式测量 Box/Stack 自身尺寸：可达最终约束（宽确定时的
// fillWidth 钉宽、交叉确定）提前使用，使 placeStackLike 的收敛重排命中缓存。
//
// Box 与 Stack 的差异沿用旧语义：Box 把定位子计入内容（浮层/面板锚形态），
// Stack 跳过定位子。
func (n *Node) predictBoxSize(c Constraints) {
	wKnown := widthDefinite(c, n)
	inner := c.Deflate(n.padding)
	// 普通子用**入约束可用内框**（与旧 desiredBox 相同，保证尺寸预测与
	// 旧一致）；fillWidth 子在宽确定时按**最终**内宽钉紧（place 命中）。
	iw, ih := inner.MaxW, inner.MaxH
	pinW := iw
	if wKnown {
		pinW = maxf(0, n.definiteWidth(c)-n.padding.Horizontal())
	}
	skipPositioned := n.kind == KindStack
	var content geom.Size
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		if skipPositioned && ch.positioned {
			continue
		}
		cs := NewConstraints(0, iw, 0, ih)
		if ch.fillWidth && wKnown {
			cs.MinW, cs.MaxW = pinW, pinW
		}
		s := ch.Layout(cs)
		s = addMargin(ch, s)
		content.W = maxf(content.W, s.W)
		content.H = maxf(content.H, s.H)
	}
	n.size = c.Constrain(n.finishBox(c, geom.Sz(
		content.W+n.padding.Horizontal(), content.H+n.padding.Vertical())))
}

// predictFlexSize 预测式测量 Flex（非换行）自身尺寸：主轴确定时份额在
// 测量阶段一次算定（placeFlex ③ 的份额约束与之相同 → 命中）；fillWidth
// 子宽确定时钉紧（place ① 命中）。交叉拉伸（CrossStretch）留给收敛段 ⑤
// ——预测提前给 tight 会与 ①/③ 的松交叉不同键，反而多花一次重排。
func (n *Node) predictFlexSize(c Constraints) {
	if n.useCSSFlex() {
		n.predictCSSFlexSize(c)
		return
	}
	wKnown := widthDefinite(c, n)
	hKnown := heightDefinite(c, n)
	inner := c.Deflate(n.padding)
	// 普通子/权重子的交叉上界用**入约束可用值**（与旧 desiredFlex 相同）；
	// fillWidth 子按最终内宽钉（place 命中）。
	innerW, innerH := inner.MaxW, inner.MaxH
	pinW := innerW
	if wKnown {
		pinW = maxf(0, n.definiteWidth(c)-n.padding.Horizontal())
	}
	mainKnown, mainDefinite, crossBound := hKnown, maxf(0, n.definiteHeight(c)-n.padding.Vertical()), innerW
	if n.axis == Horizontal {
		mainKnown, mainDefinite, crossBound = wKnown, maxf(0, n.definiteWidth(c)-n.padding.Horizontal()), innerH
	}
	childCons := func(ch *Node) Constraints {
		var cs Constraints
		if n.axis == Horizontal {
			cs = NewConstraints(0, Inf, 0, crossBound)
		} else {
			cs = NewConstraints(0, crossBound, 0, Inf)
		}
		if ch.fillWidth && wKnown {
			cs.MinW, cs.MaxW = pinW, pinW
		}
		return cs
	}

	// ① 非权重子一次布局，累计 used（含间隙）。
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
		s := ch.Layout(childCons(ch))
		used += mainOf(n.axis, addMargin(ch, s))
	}
	if visible > 1 {
		used += n.gap * float32(visible-1)
	}

	// ② 自由空间按权重分配（主轴不定时 free=0，与旧 place 结果一致）。
	free := float32(0)
	if mainKnown {
		free = maxf(0, mainDefinite-used)
	}
	unit := float32(0)
	if totalFlex > 0 {
		unit = free / totalFlex
	}

	// ③ 权重子按份额一次布局（与 placeFlex ③/⑤ 的收敛约束一致）。
	// fillWidth（CSS width:100%）在纵向容器的交叉轴同样生效——权重子项
	// 此前漏了钉宽，fillWidth+flex 的包装层会收缩到内容自然宽
	//（缩放工具条 body 787≠2880 实证：app 内容区半宽、交互全偏）。
	var mainSum, crossMax float32
	for _, ch := range n.children {
		if !ch.visibleInLayout() || ch.flex <= 0 {
			continue
		}
		share := maxf(0, unit*ch.flex-marginMain(n.axis, ch))
		shMin, shMax := share, share
		if ch.flexFit == FlexLoose {
			shMin = 0
		}
		var cs Constraints
		if n.axis == Horizontal {
			cs = NewConstraints(shMin, shMax, 0, crossBound)
		} else {
			cs = NewConstraints(0, crossBound, shMin, shMax)
			if ch.fillWidth && wKnown {
				cs.MinW, cs.MaxW = pinW, pinW
			}
		}
		ch.Layout(cs)
		s := addMargin(ch, ch.Size())
		if mainKnown {
			mainSum += mainOf(n.axis, s)
		}
		crossMax = maxf(crossMax, crossOf(n.axis, s))
	}
	for _, ch := range n.children {
		if !ch.visibleInLayout() || ch.flex > 0 {
			continue
		}
		s := addMargin(ch, ch.Size())
		mainSum += mainOf(n.axis, s)
		crossMax = maxf(crossMax, crossOf(n.axis, s))
	}
	if visible > 1 {
		mainSum += n.gap * float32(visible-1)
	}
	if n.crossAlign == CrossBaseline && n.axis == Horizontal {
		asc, desc := baselineExtents(n.children)
		if asc+desc > crossMax {
			crossMax = asc + desc
		}
	}
	content := sizeOf(n.axis, mainSum, crossMax)
	n.size = c.Constrain(n.finishBox(c, geom.Sz(
		content.W+n.padding.Horizontal(), content.H+n.padding.Vertical())))
}

// layoutScrollSingle 是 Scroll 的单遍布局：内容一次按视口约束布局（内容
// 置于 desired 阶段），place 只 clamp/量化偏移并平移。
func (n *Node) layoutScrollSingle(c Constraints) {
	wDef, hDef := widthDefinite(c, n), heightDefinite(c, n)
	var vw, vh float32
	if len(n.children) == 0 {
		switch {
		case wDef:
			vw = n.definiteWidth(c)
		case c.HasBoundedWidth():
			vw = c.MaxW
		default:
			vw = n.contentSize.W
		}
		switch {
		case hDef:
			vh = n.definiteHeight(c)
		case c.HasBoundedHeight():
			vh = c.MaxH
		default:
			vh = n.contentSize.H
		}
		n.size = c.Constrain(n.finishBox(c, geom.Sz(vw, vh)))
		return
	}
	ch := n.children[0]
	if n.axis == Vertical {
		// 视口宽：定宽优先（fixedW 即使入约束无界也成立），其次吃满有界约束，
		// 否则按内容（OPEN-07：本帧内容尺寸，弃跨帧陈旧值）。
		haveW := wDef || c.HasBoundedWidth()
		if haveW {
			if wDef {
				vw = n.definiteWidth(c)
			} else {
				vw = c.MaxW
			}
			iw := maxf(0, vw-n.padding.Horizontal())
			s := ch.Layout(NewConstraints(iw, iw, 0, Inf))
			s = addMargin(ch, s)
			n.contentSize = s
		} else {
			s := ch.Layout(Unbounded())
			s = addMargin(ch, s)
			n.contentSize = s
			vw = s.W + n.padding.Horizontal()
		}
		switch {
		case hDef:
			vh = n.definiteHeight(c)
		case c.HasBoundedHeight():
			vh = c.MaxH
		default:
			vh = n.contentSize.H + n.padding.Vertical()
		}
	} else {
		haveH := hDef || c.HasBoundedHeight()
		if haveH {
			if hDef {
				vh = n.definiteHeight(c)
			} else {
				vh = c.MaxH
			}
			ih := maxf(0, vh-n.padding.Vertical())
			s := ch.Layout(NewConstraints(0, Inf, ih, ih))
			s = addMargin(ch, s)
			n.contentSize = s
		} else {
			s := ch.Layout(Unbounded())
			s = addMargin(ch, s)
			n.contentSize = s
			vh = s.H + n.padding.Vertical()
		}
		switch {
		case wDef:
			vw = n.definiteWidth(c)
		case c.HasBoundedWidth():
			vw = c.MaxW
		default:
			vw = n.contentSize.W + n.padding.Horizontal()
		}
	}
	n.size = c.Constrain(n.finishBox(c, geom.Sz(vw, vh)))
	// 偏移 clamp + 整像素量化 + 内容平移（与旧 placeScroll 同语义）。
	n.scrollOffset = clampf(n.scrollOffset, 0, n.maxScroll())
	off := float32(int(n.scrollOffset + 0.5))
	if off > n.maxScroll() {
		off = n.maxScroll()
	}
	n.scrollOffset = off
	p := geom.Pt(n.padding.Left, n.padding.Top)
	if n.axis == Vertical {
		p.Y -= off
	} else {
		p.X -= off
	}
	ch.moveTo(p)
}
