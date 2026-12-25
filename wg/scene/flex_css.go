package scene

import "github.com/energye/lcl/wg/geom"

// useCSSFlex reports whether the container uses CSS flex item semantics:
// widgets.Flex containers or any child with an explicit FlexItemStyle.
func (n *Node) useCSSFlex() bool {
	if n.cssFlexBox {
		return true
	}
	for _, ch := range n.children {
		if ch.visibleInLayout() && ch.cssFlexItem {
			return true
		}
	}
	return false
}

type flexCSSItem struct {
	ch         *Node
	lo, hi     float32 // final main-axis inner size constraints
	grow       float32
	shrink     float32
	basisMode  FlexBasisMode
	basis      float32
	fillW      float32 // >0 and <Inf means width:100% pin
	loose      bool
	mainOuter  float32
	crossOuter float32
}

func cssFlexItemSpec(ch *Node) (grow, shrink float32, mode FlexBasisMode, basis float32, loose bool) {
	if ch.cssFlexItem {
		return ch.cssGrow, ch.cssShrink, ch.cssBasisMode, ch.cssBasis, false
	}
	if ch.flex > 0 {
		return ch.flex, 0, FlexBasisPx, 0, ch.flexFit == FlexLoose
	}
	return 0, 1, FlexBasisAuto, 0, false
}

func (n *Node) cssItemCons(crossBound, fillW, mainLo, mainHi float32) Constraints {
	var cs Constraints
	if n.axis == Horizontal {
		cs = NewConstraints(mainLo, mainHi, 0, crossBound)
	} else {
		cs = NewConstraints(0, crossBound, mainLo, mainHi)
	}
	if fillW > 0 && fillW < Inf {
		cs.MinW, cs.MaxW = fillW, fillW
	}
	return cs
}

// layoutCSSFlexItems 按 CSS flex 主轴算法测量并布局所有可见子项：
// 基础尺寸（auto/px/percent）→ grow/shrink 分配 → 最终主轴约束布局。
// 返回子项计划、最终主轴占用（含 gap）、最大交叉尺寸。
func (n *Node) layoutCSSFlexItems(mainKnown bool, mainDefinite, crossBound, fillW float32) (items []flexCSSItem, mainUsed, crossMax float32) {
	for _, ch := range n.children {
		if !ch.visibleInLayout() {
			continue
		}
		grow, shrink, mode, basis, loose := cssFlexItemSpec(ch)
		fw := float32(0)
		if ch.fillWidth {
			fw = fillW
		}
		items = append(items, flexCSSItem{
			ch: ch, grow: grow, shrink: shrink,
			basisMode: mode, basis: basis, fillW: fw, loose: loose,
		})
	}
	if len(items) == 0 {
		return nil, 0, 0
	}
	gapTotal := n.gap * float32(len(items)-1)
	var baseSum float32
	for i := range items {
		it := &items[i]
		mode := it.basisMode
		if mode == FlexBasisPercent {
			if mainKnown {
				it.lo = maxf(0, it.basis*mainDefinite)
			} else {
				mode = FlexBasisAuto
			}
		}
		switch mode {
		case FlexBasisAuto:
			s := it.ch.Layout(n.cssItemCons(crossBound, it.fillW, 0, Inf))
			it.lo = mainOf(n.axis, s)
		case FlexBasisPx:
			it.lo = maxf(0, it.basis)
		}
		baseSum += it.lo + marginMain(n.axis, it.ch)
	}
	baseSum += gapTotal
	free := float32(0)
	if mainKnown {
		free = mainDefinite - baseSum
	}
	if free > 0 {
		var totalGrow float32
		for i := range items {
			totalGrow += items[i].grow
		}
		if totalGrow > 0 {
			for i := range items {
				items[i].lo += free * items[i].grow / totalGrow
			}
		}
	} else if free < 0 {
		var totalShrink float32
		for i := range items {
			totalShrink += items[i].shrink * items[i].lo
		}
		if totalShrink > 0 {
			for i := range items {
				cut := (-free) * items[i].shrink * items[i].lo / totalShrink
				items[i].lo = maxf(0, items[i].lo-cut)
			}
		}
	}
	for i := range items {
		it := &items[i]
		lo, hi := it.lo, it.lo
		if it.loose {
			lo = 0
		}
		it.lo, it.hi = lo, hi
		s := it.ch.Layout(n.cssItemCons(crossBound, it.fillW, lo, hi))
		outer := addMargin(it.ch, s)
		it.mainOuter = mainOf(n.axis, outer)
		it.crossOuter = crossOf(n.axis, outer)
		mainUsed += it.mainOuter
		crossMax = maxf(crossMax, it.crossOuter)
	}
	mainUsed += gapTotal
	if n.axis == Horizontal && n.crossAlign == CrossBaseline {
		asc, desc := baselineExtents(n.children)
		if asc+desc > crossMax {
			crossMax = asc + desc
		}
	}
	return items, mainUsed, crossMax
}

func (n *Node) predictCSSFlexSize(c Constraints) {
	wKnown := widthDefinite(c, n)
	hKnown := heightDefinite(c, n)
	inner := c.Deflate(n.padding)
	innerW, innerH := inner.MaxW, inner.MaxH
	fillW := float32(0)
	if wKnown {
		fillW = maxf(0, n.definiteWidth(c)-n.padding.Horizontal())
	}
	mainKnown, mainDef, crossBound := hKnown, maxf(0, n.definiteHeight(c)-n.padding.Vertical()), innerW
	if n.axis == Horizontal {
		mainKnown = wKnown
		mainDef = maxf(0, n.definiteWidth(c)-n.padding.Horizontal())
		crossBound = innerH
	}
	_, mainUsed, crossMax := n.layoutCSSFlexItems(mainKnown, mainDef, crossBound, fillW)
	content := sizeOf(n.axis, mainUsed, crossMax)
	n.size = c.Constrain(n.finishBox(c, geom.Sz(
		content.W+n.padding.Horizontal(), content.H+n.padding.Vertical())))
}

func (n *Node) placeCSSFlex() {
	inner := n.ContentSize()
	ox, oy := n.ContentOrigin().X, n.ContentOrigin().Y
	main := mainOf(n.axis, inner)
	cross := crossOf(n.axis, inner)
	fillW := float32(0)
	if inner.W > 0 && inner.W < Inf {
		fillW = inner.W
	}
	items, mainUsed, _ := n.layoutCSSFlexItems(true, main, cross, fillW)
	cursor, extra := mainJustify(n.mainAlign, main, mainUsed, len(items))
	useBaseline := n.crossAlign == CrossBaseline && n.axis == Horizontal
	var baseAscent float32
	if useBaseline {
		baseAscent, _ = baselineExtents(n.children)
	}
	for i := range items {
		it := &items[i]
		ch := it.ch
		if i > 0 {
			cursor += n.gap + extra
		}
		if n.crossAlign == CrossStretch && !isSet(n.fixedCross(ch)) {
			target := maxf(0, cross-marginCross(n.axis, ch))
			var cs Constraints
			if n.axis == Horizontal {
				cs = NewConstraints(it.lo, it.hi, target, target)
			} else {
				cs = NewConstraints(target, target, it.lo, it.hi)
			}
			if it.fillW > 0 && it.fillW < Inf {
				cs.MinW, cs.MaxW = it.fillW, it.fillW
			}
			s := ch.Layout(cs)
			outer := addMargin(ch, s)
			it.mainOuter = mainOf(n.axis, outer)
			it.crossOuter = crossOf(n.axis, outer)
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
