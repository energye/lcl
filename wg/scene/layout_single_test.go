package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

// T3 语义矩阵逐行用例（plan §1 语义矩阵 + 补充场景）。
//
// 断言的是**单遍协议**（预测式 desired + place 收敛）的语义裁定
//（D2/D3/D4/D5 与 OPEN-01…09）；旧两阶段路径已在 T7 删除。

// layoutCounted 开计数跑一次布局。
func layoutCounted(t *testing.T, n *Node, c Constraints) (geom.Size, LayoutStats) {
	t.Helper()
	ResetLayoutStats()
	SetLayoutCountEnabled(true)
	sz := n.Layout(c)
	SetLayoutCountEnabled(false)
	return sz, LayoutStatsSnapshot()
}

// TestSemFillWidthShrinkParentPin：fillWidth 在 auto 宽（shrink-to-fit）
// 父级先按 auto 参与测量，父终宽落定后按 width:100% 补钉一次（CSS 语义；
// T5 oracle 修订：不补钉会让内部子树塌成 0 宽）。补钉 ≤2 次/子。
func TestSemFillWidthShrinkParentPin(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	sib := Box(BoxSpec{}).SetSize2(100, 10)
	fill := Box(BoxSpec{}).SetFillWidth(true)
	fill.Add(Box(BoxSpec{}).SetSize2(30, 10))
	col := Flex(Vertical, 0, sib, fill)
	_, _ = layoutCounted(t, col, LooseConstraints(geom.Sz(500, 500)))
	if !approxf(col.Size().W, 100) {
		t.Fatalf("auto 父宽应汇总为 100，实际 %v", col.Size().W)
	}
	if !approxf(fill.Size().W, 100) {
		t.Fatalf("终宽落定后 fillWidth 子应按 100%% 补钉到 100，实际 %v", fill.Size().W)
	}
	if !approxf(fill.Offset().Y, 10) {
		t.Fatalf("fill 子应在 y=10，实际 %v", fill.Offset().Y)
	}
	// 计数：settle 收敛段在 shrink 链上按旧成本补排（像素平价的代价，
	// 见 plan 不变量 3 与 OPEN-12）；fill/拉伸可预判链才是 1× 目标。
}

// TestSemFillWidthNestedPin：补钉沿链一次级联——被钉子变宽确定后，其内部
// fillWidth 子孙在同一次补钉布局中直接钉紧（不再逐层翻倍）。
func TestSemFillWidthNestedPin(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	sib := Box(BoxSpec{}).SetSize2(100, 10)
	grand := Box(BoxSpec{}).SetFillWidth(true)
	grand.Add(Box(BoxSpec{}).SetSize2(20, 10))
	mid := Box(BoxSpec{}).SetFillWidth(true)
	mid.Add(grand)
	col := Flex(Vertical, 0, sib, mid)
	_, _ = layoutCounted(t, col, LooseConstraints(geom.Sz(500, 500)))
	if !approxf(mid.Size().W, 100) || !approxf(grand.Size().W, 100) {
		t.Fatalf("补钉应级联：mid=%v grand=%v 均应为 100", mid.Size().W, grand.Size().W)
	}
}

// TestSemFillWidthMaxClampPin：auto 宽父级被 maxW 钳制后，fillWidth 子按
// **钳后终宽**补钉（CSS 百分比对已定包含块宽度；T5 oracle 修订）。
func TestSemFillWidthMaxClampPin(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	sib := Box(BoxSpec{}).SetSize2(250, 10)
	fill := Box(BoxSpec{}).SetFillWidth(true)
	fill.Add(Box(BoxSpec{}).SetSize2(50, 10))
	box := Box(BoxSpec{}, sib, fill).SetMaxSize(200, 500)
	box.Layout(LooseConstraints(geom.Sz(500, 500)))
	if !approxf(box.Size().W, 200) {
		t.Fatalf("maxW 应钳制 box 宽到 200，实际 %v", box.Size().W)
	}
	if !approxf(fill.Size().W, 200) {
		t.Fatalf("maxW 钳制后 fillWidth 子应按终宽 200 补钉，实际 %v", fill.Size().W)
	}
}

// TestSemFlexHorizontalShare：横向行主轴确定 → 份额一次算定（含 gap），
// 每节点恰算一次。
func TestSemFlexHorizontalShare(t *testing.T) {
	a := Box(BoxSpec{}).SetFlex(1, FlexTight)
	b := Box(BoxSpec{}).SetFlex(2, FlexTight)
	row := Flex(Horizontal, 10, a, b)
	_, st := layoutCounted(t, row, TightConstraints(geom.Sz(200, 40)))
	// free = 200-10 = 190；shareA=190/3，shareB=380/3。
	if !approxf(a.Size().W, 190.0/3) {
		t.Fatalf("a 份额应 %.3f，实际 %v", 190.0/3, a.Size().W)
	}
	if !approxf(b.Size().W, 380.0/3) {
		t.Fatalf("b 份额应 %.3f，实际 %v", 380.0/3, b.Size().W)
	}
	if !approxf(b.Offset().X, 190.0/3+10) {
		t.Fatalf("b 起点应 %.3f，实际 %v", 190.0/3+10, b.Offset().X)
	}
	if st.Computes != 3 {
		t.Fatalf("单遍应恰算 3 次（行+两子），实际 %d", st.Computes)
	}
}

// TestSemFlexVerticalShareZero：纵向 flex 主轴（高）不定 → 自由空间按 0
// （OPEN-02：与旧 place 结果一致，share=0）。
func TestSemFlexVerticalShareZero(t *testing.T) {
	w := Box(BoxSpec{}).SetFlex(1, FlexTight).SetWidth(40).SetHeight(30)
	col := Flex(Vertical, 0, w)
	col.Layout(LooseConstraints(geom.Sz(100, 200)))
	if !approxf(w.Size().H, 0) {
		t.Fatalf("auto 高纵向 flex 内权重子高应为 0（share=0），实际 %v", w.Size().H)
	}
	if !approxf(w.Size().W, 40) {
		t.Fatalf("权重子交叉宽应取自身 40，实际 %v", w.Size().W)
	}
	if !approxf(col.Size().H, 0) {
		t.Fatalf("容器 auto 高应为 0（权重子主轴贡献 0），实际 %v", col.Size().H)
	}
}

// TestSemCrossStretchDetermined：交叉确定 → 子交叉 tight 拉伸（1 次）；
// 显式交叉尺寸不拉伸。
func TestSemCrossStretchDetermined(t *testing.T) {
	item := Box(BoxSpec{}).SetWidth(30)
	row := Flex(Horizontal, 0, item).SetCrossAlign(CrossStretch)
	_, st := layoutCounted(t, row, TightConstraints(geom.Sz(100, 44)))
	if !approxf(item.Size().H, 44) {
		t.Fatalf("交叉确定应拉伸到 44，实际 %v", item.Size().H)
	}
	if st.Computes > uint64(2*row.Count()) {
		t.Fatalf("拉伸收敛应 ≤2×节点：computes=%d nodes=%d", st.Computes, row.Count())
	}
	fixed := Box(BoxSpec{}).SetSize2(30, 10)
	row2 := Flex(Horizontal, 0, fixed).SetCrossAlign(CrossStretch)
	row2.Layout(TightConstraints(geom.Sz(100, 44)))
	if !approxf(fixed.Size().H, 10) {
		t.Fatalf("显式高不应被拉伸，实际 %v", fixed.Size().H)
	}
}

// TestSemCrossStretchAutoNatural：交叉不定 → 子自然交叉尺寸，不二次拉伸
// （D4/OPEN-06）。
func TestSemCrossStretchAutoNatural(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	tall := Box(BoxSpec{}).SetSize2(20, 30)
	short := Box(BoxSpec{}).SetSize2(20, 10)
	row := Flex(Horizontal, 0, tall, short).SetCrossAlign(CrossStretch)
	row.Layout(LooseConstraints(geom.Sz(100, 100)))
	if !approxf(short.Size().H, 10) {
		t.Fatalf("交叉不定时短路子应保持自然高 10（不拉伸），实际 %v", short.Size().H)
	}
	if !approxf(row.Size().H, 30) {
		t.Fatalf("行高应为最高子 30，实际 %v", row.Size().H)
	}
}

// TestSemTextFillTarget：文本按 target 宽排版并填充布局宽（右对齐填充
// 依赖）；显式 MaxWidth 优先；两协议一致。
func TestSemTextFillTarget(t *testing.T) {
	font := text.DefaultFont(13)
	l := text.LayoutText("hi", font, text.Options{Align: text.AlignEnd})
	tn := Text(TextSpec{Src: "hi", Layout: l, LayoutFont: font, Color: geom.RGBA(0, 0, 0)})
	tn.Layout(LooseConstraints(geom.Sz(100, 50)))
	if !approxf(tn.Size().W, 100) {
		t.Fatalf("有界父宽下文本布局框应填充到 100，实际 %v", tn.Size().W)
	}
	if !approxf(tn.Size().H, l.Size.H) {
		t.Fatalf("文本高应为行高和 %v，实际 %v", l.Size.H, tn.Size().H)
	}
	tn2 := Text(TextSpec{Src: "hi", Layout: l, LayoutFont: font, MaxWidth: 40, Color: geom.RGBA(0, 0, 0)})
	tn2.Layout(LooseConstraints(geom.Sz(100, 50)))
	if !approxf(tn2.Size().W, 40) {
		t.Fatalf("显式 MaxWidth 应优先（40），实际 %v", tn2.Size().W)
	}
}

// TestSemRatio：宽高比语义不变（固定宽 → 由宽推高；固定高 → 由高推宽）。
func TestSemRatio(t *testing.T) {
	a := Box(BoxSpec{}).SetWidth(160).SetAspectRatio(2)
	a.Layout(LooseConstraints(geom.Sz(500, 500)))
	if !approxf(a.Size().W, 160) || !approxf(a.Size().H, 80) {
		t.Fatalf("固定宽+比例应为 160×80，实际 %v", a.Size())
	}
	b := Box(BoxSpec{}).SetHeight(80).SetAspectRatio(2)
	b.Layout(LooseConstraints(geom.Sz(500, 500)))
	if !approxf(b.Size().W, 160) || !approxf(b.Size().H, 80) {
		t.Fatalf("固定高+比例应为 160×80，实际 %v", b.Size())
	}
}

// TestSemWrapFillWidthChild：Wrap 内 fillWidth 子按**最终行宽**补钉并独占
// 整行（旧 placeWrap 语义；T5 oracle 修订——终宽补钉而非可用宽）。
func TestSemWrapFillWidthChild(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	fw := Box(BoxSpec{}).SetFillWidth(true)
	fw.Add(Box(BoxSpec{}).SetSize2(40, 10))
	other := Box(BoxSpec{}).SetSize2(50, 10)
	w := Wrap(Horizontal, 0, 0, fw, other)
	_, st := layoutCounted(t, w, LooseConstraints(geom.Sz(120, 100)))
	// 测量宽 40+50=90 定终宽；补钉 fw=90 后重新分行（fw 占整行）。
	if !approxf(w.Size().W, 90) {
		t.Fatalf("Wrap 终宽应为测量行宽 90，实际 %v", w.Size().W)
	}
	if !approxf(fw.Size().W, 90) {
		t.Fatalf("Wrap 内 fillWidth 子应按终宽补钉到 90，实际 %v", fw.Size().W)
	}
	if !approxf(other.Offset().Y, 10) {
		t.Fatalf("fill 子独占一行，other 应换行到 y=10，实际 %v", other.Offset().Y)
	}
	if nodes := w.Count(); st.Computes > uint64(2*nodes) {
		t.Fatalf("补钉应 ≤2×节点：computes=%d nodes=%d", st.Computes, nodes)
	}
}

// TestSemScrollUnboundedAxisFresh：Scroll 视口轴无界时按**本帧**内容定
// 视口（OPEN-07：弃跨帧陈旧 contentSize）。
func TestSemScrollUnboundedAxisFresh(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	content := Box(BoxSpec{}).SetSize2(300, 500)
	s := Scroll(Vertical, content)
	s.Layout(Unbounded())
	if !approxf(s.Size().W, 300) || !approxf(s.Size().H, 500) {
		t.Fatalf("首次布局视口应随内容 300×500，实际 %v", s.Size())
	}
	content.SetSize2(400, 600)
	s.Layout(Unbounded())
	if !approxf(s.Size().W, 400) {
		t.Fatalf("内容变宽后视口应立即跟上 400（不得用陈旧 contentSize），实际 %v", s.Size().W)
	}
	if got := s.ScrollContentSize(); !approxf(got.W, 400) || !approxf(got.H, 600) {
		t.Fatalf("contentSize 应为 400×600，实际 %v", got)
	}
}

// TestSemBoxIncludesPositioned：Box 的定位子参与内容测量（浮层/面板锚
// 形态）；Stack 跳过定位子（OPEN-11，两协议一致）。
func TestSemBoxIncludesPositioned(t *testing.T) {
	pos := Box(BoxSpec{}).SetSize2(40, 20).SetStackPosition(geom.Pt(5, 5))
	box := Box(BoxSpec{}, pos)
	box.Layout(LooseConstraints(geom.Sz(100, 100)))
	if !approxf(box.Size().W, 40) || !approxf(box.Size().H, 20) {
		t.Fatalf("Box 内容应含定位子 40×20，实际 %v", box.Size())
	}
	if pos.Offset() != geom.Pt(5, 5) {
		t.Fatalf("定位子偏移应为 (5,5)，实际 %v", pos.Offset())
	}

	pos2 := Box(BoxSpec{}).SetSize2(40, 20).SetStackPosition(geom.Pt(5, 5))
	st := Stack(pos2)
	st.Layout(LooseConstraints(geom.Sz(100, 100)))
	if !approxf(st.Size().W, 0) || !approxf(st.Size().H, 0) {
		t.Fatalf("Stack 内容应跳过定位子（0×0），实际 %v", st.Size())
	}

	pop := Box(BoxSpec{}).SetSize2(30, 30).SetStackPosition(geom.Pt(50, 50)).SetPositionKeepSize(true)
	host := Box(BoxSpec{}, Box(BoxSpec{}).SetSize2(100, 50), pop)
	host.Layout(LooseConstraints(geom.Sz(500, 500)))
	if !approxf(pop.Size().W, 30) || !approxf(pop.Size().H, 30) {
		t.Fatalf("keepSize 定位子应保持 30×30，实际 %v", pop.Size())
	}
	if pop.Offset() != geom.Pt(50, 50) {
		t.Fatalf("keepSize 定位子偏移应为 (50,50)，实际 %v", pop.Offset())
	}
}

// TestSemShrinkToFitSettle：shrink-to-fit 父（约束 max ≠ 最终尺寸）语义
// 保持不变（父由内容汇总、子按最终尺寸收敛重排一次——像素平价的旧成本，
// OPEN-12；fill/拉伸可预判链才是 1× 目标）。
func TestSemShrinkToFitSettle(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	inner := Box(BoxSpec{}).SetSize2(60, 20)
	outer := Box(BoxSpec{}, inner)
	sz, st := layoutCounted(t, outer, LooseConstraints(geom.Sz(500, 500)))
	if !approxf(sz.W, 60) || !approxf(sz.H, 20) {
		t.Fatalf("shrink-to-fit 应为 60×20，实际 %v", sz)
	}
	if st.Computes < 2 {
		t.Fatalf("两节点至少各算一次，实际 %d", st.Computes)
	}
}

// TestSemGridRowStretch：Grid 单元格拉伸到行高（唯一第二段）；容器固有
// 高度沿用旧口径（各子高之和 + 行间隙）。
func TestSemGridRowStretch(t *testing.T) {
	tall := Box(BoxSpec{}).SetSize2(0, 30)
	short := Box(BoxSpec{}).SetSize2(0, 10)
	g := Grid(2, 0, tall, short)
	g.Layout(NewConstraints(100, 100, 0, Inf))
	if !approxf(tall.Size().W, 50) || !approxf(tall.Size().H, 30) {
		t.Fatalf("高格应拉伸为 50×30，实际 %v", tall.Size())
	}
	if !approxf(short.Size().W, 50) || !approxf(short.Size().H, 30) {
		t.Fatalf("矮格应拉伸为行高 50×30，实际 %v", short.Size())
	}
	if !approxf(g.Size().W, 100) {
		t.Fatalf("Grid 宽应为 100，实际 %v", g.Size().W)
	}
}

// TestSemScrollPlacePurePosition：单遍协议下 SetScrollOffset 走纯定位——
// 零布局计算、内容立即平移、量程即时刷新（固定尺寸内容增长）。
func TestSemScrollPlacePurePosition(t *testing.T) {
	content := Flex(Vertical, 0)
	for i := 0; i < 20; i++ {
		content.Add(Box(BoxSpec{}).SetSize2(50, 20))
	}
	s := Scroll(Vertical, content)
	s.Layout(TightConstraints(geom.Sz(100, 100)))
	if got := s.ScrollContentSize().H; !approxf(got, 400) {
		t.Fatalf("内容高应为 400，实际 %v", got)
	}
	ResetLayoutStats()
	SetLayoutCountEnabled(true)
	s.SetScrollOffset(50)
	SetLayoutCountEnabled(false)
	st := LayoutStatsSnapshot()
	if st.Computes != 0 {
		t.Fatalf("单遍协议下 SetScrollOffset 应为纯定位（0 次计算），实际 %d", st.Computes)
	}
	if !approxf(s.ScrollOffset(), 50) || !approxf(content.Offset().Y, -50) {
		t.Fatalf("偏移应 50 / 内容 -50，实际 %v / %v", s.ScrollOffset(), content.Offset().Y)
	}
	if !approxf(s.ScrollContentSize().H, 400) {
		t.Fatalf("量程不应被定位路径改写，实际 %v", s.ScrollContentSize().H)
	}
	// 固定尺寸内容即时增长：SetSize2 后立即 SetScrollOffset 必须按新量程钳制。
	content.SetSize2(50, 500)
	s.SetScrollOffset(10000)
	if !approxf(s.ScrollOffset(), 400) {
		t.Fatalf("按新内容高 500 应钳到 400，实际 %v", s.ScrollOffset())
	}
	if !approxf(content.Offset().Y, -400) {
		t.Fatalf("内容应立刻上移 400，实际 %v", content.Offset().Y)
	}
}

// TestSemScrollSinglePassCounts：Scroll 子树单遍计数——每节点恰算一次
// （内容/视口约束一次给全，布局内无二次测量）。
func TestSemScrollSinglePassCounts(t *testing.T) {
	// 单遍协议语义（T7 后旧两阶段路径已删除）。
	content := Flex(Vertical, 0)
	for i := 0; i < 10; i++ {
		content.Add(Box(BoxSpec{}).SetSize2(50, 20))
	}
	s := Scroll(Vertical, content)
	_, st := layoutCounted(t, s, TightConstraints(geom.Sz(100, 100)))
	if nodes := s.Count(); st.Computes != uint64(nodes) {
		t.Fatalf("Scroll 子树应每节点恰算一次：computes=%d nodes=%d", st.Computes, nodes)
	}
	if got := s.ScrollContentSize().H; !approxf(got, 200) {
		t.Fatalf("内容高应为 200，实际 %v", got)
	}
}
