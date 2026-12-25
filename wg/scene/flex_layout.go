package scene

// mainJustify 返回主轴起始偏移与项间额外间距（CSS justify-content）。
// used 已含项尺寸与基础 gap；free = 容器主轴内容尺寸 - used。
func mainJustify(align MainAlign, main, used float32, count int) (cursor, extra float32) {
	free := maxf(0, main-used)
	if count <= 0 {
		return 0, 0
	}
	n := float32(count)
	switch align {
	case MainCenter:
		return free / 2, 0
	case MainEnd:
		return free, 0
	case MainSpaceBetween:
		if count > 1 {
			return 0, free / float32(count-1)
		}
		return 0, 0
	case MainSpaceAround:
		unit := free / (2 * n)
		return unit, 2 * unit
	case MainSpaceEvenly:
		unit := free / (n + 1)
		return unit, unit
	default:
		return 0, 0
	}
}

// nodeFirstBaseline 返回节点首行基线相对节点原点的偏移（DIP）。
// 文本节点取首行 Layout.Baseline；其它节点沿首个非定位可见子节点递归；
// 无文本基线时返回节点高度（CSS 无基线项按边框盒底边合成）。
func nodeFirstBaseline(n *Node) float32 {
	if n == nil {
		return 0
	}
	if n.kind == KindText {
		if t := n.text; t != nil && t.Layout != nil && len(t.Layout.Lines) > 0 {
			return t.Layout.Lines[0].Baseline
		}
		return n.size.H
	}
	for _, ch := range n.children {
		if !ch.visibleInLayout() || ch.positioned {
			continue
		}
		return ch.offset.Y + nodeFirstBaseline(ch)
	}
	return n.size.H
}

// baselineExtents 计算一组子节点按首行基线对齐时的最大上升与最大下降
// （相对行交叉起点；含外边距）。仅水平轴 Flex 使用。
func baselineExtents(children []*Node) (ascent, descent float32) {
	for _, ch := range children {
		if !ch.visibleInLayout() {
			continue
		}
		outer := ch.margin.Top + ch.size.H + ch.margin.Bottom
		b := ch.margin.Top + nodeFirstBaseline(ch)
		if b > ascent {
			ascent = b
		}
		if d := outer - b; d > descent {
			descent = d
		}
	}
	return
}

// wrapRunCross 返回一行（run）的交叉尺寸：水平轴基线对齐取 ascent+descent，
// 其余取最大子项外框交叉尺寸。
func wrapRunCross(n *Node, maxCross, ascent, descent float32) float32 {
	if n.axis == Horizontal && n.crossAlign == CrossBaseline {
		if s := ascent + descent; s > 0 {
			return s
		}
	}
	return maxCross
}
