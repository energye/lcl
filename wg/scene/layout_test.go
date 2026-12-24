package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// TestThreeDirtyFlagsAreSeparate 是 M2 最容易写错的一条：
// 三档脏标记必须独立，否则"改个 hover 颜色"会触发整棵树重排。
func TestThreeDirtyFlagsAreSeparate(t *testing.T) {
	leaf := Box(BoxSpec{Fill: render.Fill(geom.RGBA(1, 2, 3))})
	root := Flex(Vertical, 0, leaf)
	root.Layout(Unbounded())
	root.ClearDirtyTree()

	leaf.MarkNeedsPaint()
	if leaf.NeedsLayout() {
		t.Fatal("MarkNeedsPaint 不应标布局脏")
	}
	if root.NeedsLayout() {
		t.Fatal("MarkNeedsPaint 不应冒泡到父节点")
	}
	if !leaf.NeedsPaint() {
		t.Fatal("MarkNeedsPaint 后应处于绘制脏")
	}

	root.ClearDirtyTree()
	leaf.MarkNeedsLayout()
	if !root.NeedsLayout() {
		t.Fatal("MarkNeedsLayout 应冒泡到父节点")
	}

	root.ClearDirtyTree()
	leaf.MarkNeedsComposite()
	if leaf.NeedsLayout() || leaf.NeedsPaint() {
		t.Fatal("MarkNeedsComposite 不应顺带标布局/绘制脏")
	}
}

// TestLayoutBoundaryStopsBubbling 验证布局边界：脏标记在边界处停住。
func TestLayoutBoundaryStopsBubbling(t *testing.T) {
	inner := Box(BoxSpec{})
	inner.Add(Box(BoxSpec{}).SetSize2(10, 10))
	boundary := Box(BoxSpec{}).SetLayoutBoundary(true)
	boundary.Add(inner)
	root := Flex(Vertical, 0, boundary)
	root.Layout(Unbounded())
	root.ClearDirtyTree()

	inner.MarkNeedsLayout()
	if !boundary.NeedsLayout() {
		t.Fatal("边界自身应变脏")
	}
	if root.NeedsLayout() {
		t.Fatal("脏标记不应越过布局边界")
	}
}

// TestEffectiveLayoutBoundaryStopsBubbling 验证"自身固定宽高/双轴紧约束"
// 也是有效布局边界：内容变化不向父冒泡，但改自身外部布局属性仍向上传播。
func TestEffectiveLayoutBoundaryStopsBubbling(t *testing.T) {
	leaf := Box(BoxSpec{})
	branch := Box(BoxSpec{}).SetSize2(40, 30)
	branch.Add(leaf)
	root := Flex(Vertical, 0, branch)
	root.Layout(TightConstraints(geom.Sz(100, 100)))
	root.ClearDirtyTree()

	leaf.MarkNeedsLayout()
	if !branch.NeedsLayout() {
		t.Fatal("固定尺寸边界自身应变脏")
	}
	if root.NeedsLayout() {
		t.Fatal("内容变化不应越过固定尺寸边界")
	}
	root.ClearDirtyTree()

	branch.SetMargin(geom.In(4))
	if !root.NeedsLayout() {
		t.Fatal("改外边距影响父级摆放，应向上传播到父节点")
	}
}

// TestLayoutCacheHits 验证"约束不变则不重排"。
func TestLayoutCacheHits(t *testing.T) {
	child := Box(BoxSpec{})
	child.Add(Box(BoxSpec{}).SetSize2(10, 10))
	n := Flex(Vertical, 4, child)
	c := LooseConstraints(geom.Sz(100, 100))
	n.Layout(c)
	first := n.Children()[0].Offset()
	// 手动把子节点位置改掉，再跑一次：如果走了缓存，位置不会被重算
	n.Children()[0].offset = geom.Pt(999, 999)
	got := n.Layout(c)
	if got != n.Size() {
		t.Fatal("缓存命中应返回同一尺寸")
	}
	if n.Children()[0].Offset() != geom.Pt(999, 999) {
		t.Fatal("约束不变且不脏时不应重新摆放子节点")
	}
	_ = first
	// 标脏后必须重算
	n.Children()[0].MarkNeedsLayout()
	n.Layout(c)
	if n.Children()[0].Offset() == geom.Pt(999, 999) {
		t.Fatal("标脏后应重新摆放")
	}
}

// TestValidateCatchesKindSpecMismatch 验证 Validate 能抓住"声明与数据不一致"。
func TestValidateCatchesKindSpecMismatch(t *testing.T) {
	n := newNode(KindText) // 故意不给 text spec
	if err := n.Validate(); err == nil {
		t.Fatal("KindText 缺 text spec 应被 Validate 抓到")
	}
	ok := Text(TextSpec{Src: "hi", Layout: text.LayoutText("hi", text.DefaultFont(12), text.Options{})})
	if err := ok.Validate(); err != nil {
		t.Fatalf("合法文本节点不应报错: %v", err)
	}
	// 单子节点容器塞两个子节点
	bad := Clip(ClipSpec{}, Box(BoxSpec{}))
	bad.Add(Box(BoxSpec{}))
	if err := bad.Validate(); err == nil {
		t.Fatal("单子节点容器塞两个子节点应被 Validate 抓到")
	}
}

// TestRecordAppliesOffsetAndPadding 守住"子节点 offset 已含父 padding"这条约定。
func TestRecordAppliesOffsetAndPadding(t *testing.T) {
	child := Box(BoxSpec{Fill: render.Fill(geom.RGBA(0, 0, 0))}).SetSize2(10, 10)
	root := Box(BoxSpec{}).SetPadding(geom.In(6)).Add(child)
	root.Layout(LooseConstraints(geom.Sz(100, 100)))

	if got, want := child.Offset(), geom.Pt(6, 6); got != want {
		t.Fatalf("子节点偏移应含 padding：得到 %v 期望 %v", got, want)
	}
	dl := root.RecordTree(nil)
	if dl.Empty() {
		t.Fatal("录制结果不应为空")
	}
	// 填充矩形的设备坐标 = padding + 子节点自身（0,0）→ (6,6)
	b := dl.Bounds()
	if b.Min.X < 5.9 || b.Min.Y < 5.9 {
		t.Fatalf("矩形应在 (6,6) 起，实际包围盒 %v", b)
	}
}

// TestLocalHitShapes 验证命中形状与绘制几何一致。
func TestLocalHitShapes(t *testing.T) {
	r := Box(BoxSpec{}).SetSize2(20, 20)
	r.Layout(Unbounded())
	r.SetHit(HitSpec{Shape: ShapeRect})
	if !r.LocalHit(geom.Pt(1, 1)) || r.LocalHit(geom.Pt(-1, 1)) {
		t.Fatal("矩形命中判定错误")
	}

	rr := Box(BoxSpec{}).SetSize2(20, 20)
	rr.Layout(Unbounded())
	rr.SetHit(HitSpec{Shape: ShapeRRect, Radius: 10})
	// 圆角半径 10 = 半宽，四角必须落在圆外
	if rr.LocalHit(geom.Pt(0.5, 0.5)) {
		t.Fatal("圆角矩形的方角不应命中")
	}
	if !rr.LocalHit(geom.Pt(10, 10)) {
		t.Fatal("圆心应命中")
	}

	c := Box(BoxSpec{}).SetSize2(20, 20)
	c.Layout(Unbounded())
	c.SetHit(HitSpec{Shape: ShapeCircle})
	if c.LocalHit(geom.Pt(0.5, 0.5)) {
		t.Fatal("圆形的方角不应命中")
	}
	if !c.LocalHit(geom.Pt(10, 10)) {
		t.Fatal("圆心应命中")
	}
}

// TestScrollClampAndFollow 验证滚动偏移的 clamp 与内容跟随。
func TestScrollClampAndFollow(t *testing.T) {
	content := Flex(Vertical, 0, Box(BoxSpec{}).SetSize2(10, 300))
	s := Scroll(Vertical, content)
	s.Layout(TightConstraints(geom.Sz(50, 100)))
	if got := s.ScrollContentSize().H; !approxf(got, 300) {
		t.Fatalf("内容高应为 300，实际 %v", got)
	}
	s.SetScrollOffset(50)
	if !approxf(content.Offset().Y, -50) {
		t.Fatalf("内容应上移 50，实际 %v", content.Offset().Y)
	}
	s.SetScrollOffset(10000)
	if got := s.ScrollOffset(); !approxf(got, 200) {
		t.Fatalf("越界偏移应 clamp 到 200，实际 %v", got)
	}
}

// TestFillWidth 锁定 fillWidth 的 CSS width:100% 语义：纵向 Flex 与 Box
// 容器内均铺满父内容宽（SetFlex 在纵向容器里分配的是高度，会塌成 0）；
// 父宽无界时退化为自然宽度。
func TestFillWidth(t *testing.T) {
	// 纵向 Flex：行 + 填充块。
	row := Flex(Horizontal, 0, Box(BoxSpec{}).SetSize2(120, 20))
	blk := Box(BoxSpec{}).SetFillWidth(true).SetHeight(30)
	col := Flex(Vertical, 0, row, blk)
	col.Layout(TightConstraints(geom.Sz(300, 200)))
	if !approxf(blk.Size().W, 300) {
		t.Fatalf("纵向 Flex 内 fillWidth 宽 = %v，期望父内容宽 300", blk.Size().W)
	}
	if !approxf(blk.Size().H, 30) {
		t.Fatalf("fillWidth 不应改变高度，实际 %v", blk.Size().H)
	}
	// Box 容器（Stack 叠放）：同样铺满内容区（扣除 padding）。
	box := Box(BoxSpec{}).SetSize2(200, 100)
	box.SetPadding(geom.InLTRB(10, 10, 10, 10))
	child := Box(BoxSpec{}).SetFillWidth(true).SetHeight(8)
	box.Add(child)
	box.Layout(TightConstraints(geom.Sz(200, 100)))
	if !approxf(child.Size().W, 180) {
		t.Fatalf("Box 内 fillWidth 宽 = %v，期望内容区 180", child.Size().W)
	}
	// 父宽无界：退化为自然宽度（0），不得出现 Inf。
	st := Stack()
	lonely := Box(BoxSpec{}).SetFillWidth(true).SetHeight(8)
	st.Add(lonely)
	st.Layout(Unbounded())
	if lonely.Size().W != 0 {
		t.Fatalf("无界父宽下 fillWidth 宽 = %v，期望自然宽 0", lonely.Size().W)
	}
}

// TestFlexWeightChildrenIntrinsicCross 权重子项参与容器固有交叉尺寸：
// 仅含权重子项的行/列，auto 高/宽 = 子项自然尺寸（CSS flex container
// intrinsic cross size），不得塌成 0。
func TestFlexWeightChildrenIntrinsicCross(t *testing.T) {
	// 横向行：两个权重子项（固定高 22）→ 宽紧约束、高松约束下行自然高 22。
	row := Flex(Horizontal, 0)
	for i := 0; i < 2; i++ {
		cell := Flex(Horizontal, 0).SetFlex(1, FlexTight).SetHeight(22)
		row.Add(cell)
	}
	row.Layout(NewConstraints(900, 900, 0, 800))
	if !approxf(row.Size().H, 22) {
		t.Fatalf("权重子项行自然高 = %v，期望 22", row.Size().H)
	}
	if !approxf(row.Size().W, 900) {
		t.Fatalf("权重子项行宽 = %v，期望 900（主轴分配）", row.Size().W)
	}
	if !approxf(row.Children()[0].Size().H, 22) {
		t.Fatalf("权重子项高 = %v，期望不被压成 0", row.Children()[0].Size().H)
	}
	// 纵向列：两个权重子项（固定宽 40）→ 高紧约束、宽松约束下列自然宽 40。
	col := Flex(Vertical, 0)
	for i := 0; i < 2; i++ {
		cell := Flex(Vertical, 0).SetFlex(1, FlexTight).SetWidth(40)
		col.Add(cell)
	}
	col.Layout(NewConstraints(0, 300, 200, 200))
	if !approxf(col.Size().W, 40) {
		t.Fatalf("权重子项列自然宽 = %v，期望 40", col.Size().W)
	}
}

// TestConstraintsInvariants 守住 Constraints 的不变式。
func TestConstraintsInvariants(t *testing.T) {
	c := NewConstraints(50, 10, 30, 20) // 故意倒置
	if c.MinW > c.MaxW || c.MinH > c.MaxH {
		t.Fatalf("NewConstraints 应修正倒置: %v", c)
	}
	if got := c.Constrain(geom.Sz(5, 5)); got != (geom.Size{W: 50, H: 30}) {
		t.Fatalf("Constrain 应取下界，实际 %v", got)
	}
	d := c.Deflate(geom.In(100)) // 内边距大于可用空间
	if d.MinW < 0 || d.MinH < 0 {
		t.Fatalf("Deflate 不应产生负约束: %v", d)
	}
}

func approxf(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= 0.01
}

// fillChainTreeTest 构建深 fillWidth 链（与 wg-diag --layout-count 的
// fill-chain 同形）：横向行 / 纵向列 / 带内距盒 / 值行四类容器循环交替，
// 每层 SetFillWidth，外包舞台 Box，叶子为固定排版文本。
func fillChainTreeTest(depth int) *Node {
	font := text.DefaultFont(13)
	l := text.LayoutText("31", font, text.Options{})
	cur := Text(TextSpec{Src: "31", Layout: l, Color: geom.RGBA(0, 0, 0)})
	for i := 0; i < depth; i++ {
		var n *Node
		switch i % 4 {
		case 0:
			n = Flex(Horizontal, 0).SetHeight(116)
		case 1:
			n = Flex(Vertical, 0).SetPadding(geom.InLTRB(8, 0, 8, 0))
		case 2:
			n = Flex(Vertical, 0)
		default:
			n = Flex(Horizontal, 0).SetHeight(24)
		}
		n.Add(cur)
		cur = n.SetFillWidth(true)
	}
	stage := Box(BoxSpec{}).SetPadding(geom.InLTRB(16, 16, 16, 16))
	stage.Add(cur)
	return stage
}

// TestLayoutCountLinear 是布局协议单遍化的 RED→GREEN 门禁：深 fillWidth 链
// 单帧 computes ≤ 2×节点数。旧两阶段协议下该链按 2^深度 增长（14 节点实测
// 16,383 次）；单遍协议每节点至多一次（Grid 行高例外不在链内）。
func TestLayoutCountLinear(t *testing.T) {
	root := fillChainTreeTest(12)
	nodes := root.Count()
	ResetLayoutStats()
	SetLayoutCountEnabled(true)
	root.Layout(TightConstraints(geom.Sz(1080, 1100)))
	SetLayoutCountEnabled(false)
	st := LayoutStatsSnapshot()
	if st.Computes == 0 {
		t.Fatal("布局计数未生效")
	}
	if st.Computes > uint64(2*nodes) {
		t.Fatalf("深 fillWidth 链 computes=%d > 2×nodes=%d（比值 %.1f×，byKind %v）",
			st.Computes, 2*nodes, float64(st.Computes)/float64(nodes), st.ByKind)
	}
}

// TestScrollOffsetClampsToFixedContentGrowth 锁定：内容以固定尺寸增行
// （SetSize2）后立即 SetScrollOffset（不等下一趟布局）必须按**新**量程
// 钳制并立刻摆放内容。
//
// 真窗症状：编辑在帧前增行并把插入符滚到末尾，旧实现用布局缓存的旧
// contentSize 钳制，偏移被旧量程截住且 lastOff 已记账——最后一行不可见，
// 需再滚一次才出现。
func TestScrollOffsetClampsToFixedContentGrowth(t *testing.T) {
	content := Stack().SetSize2(50, 300)
	s := Scroll(Vertical, content)
	s.SetSize2(50, 100)
	s.Layout(TightConstraints(geom.Sz(50, 100)))
	content.SetSize2(50, 500) // 增行，尚未再次布局
	s.SetScrollOffset(10000)
	if got := s.ScrollOffset(); !approxf(got, 400) {
		t.Fatalf("偏移应按新固定内容高 clamp 到 400，实际 %v", got)
	}
	if !approxf(content.Offset().Y, -400) {
		t.Fatalf("内容应立刻上移 400，实际 %v", content.Offset().Y)
	}
}

// TestWrapTextNaturalWidth 锁定 CSS flex-wrap 语义：子项主轴取
// max-content（自然宽），不得被父级有界宽拉伸成整行。
//
// 真窗症状（Breadcrumb 换行）：placeWrap/desiredWrap 以 LooseConstraints
// 有界宽测文本子节点，desiredText 对"有界宽 + 无显式 MaxWidth"回填整行宽
// ——每个面包屑项被拉成一整行，换行布局完全失效。
func TestWrapTextNaturalWidth(t *testing.T) {
	font := text.DefaultFont(14)
	mk := func(s string) *Node {
		return Text(TextSpec{Src: s, Layout: text.LayoutText(s, font, text.Options{}), Color: geom.RGBA(0, 0, 0)})
	}
	a, b, c := mk("首页"), mk("/"), mk("资源管理")
	wa, wb, wc := a.Text().Layout.Size.W, b.Text().Layout.Size.W, c.Text().Layout.Size.W

	// 宽 400：三项同行，各自自然宽。
	w := Wrap(Horizontal, 0, 0, a, b, c)
	root := Stack(w).SetSize2(400, 100)
	root.Layout(TightConstraints(geom.Size{W: 400, H: 100}))
	if !approxf(a.Bounds().W(), wa) || !approxf(b.Bounds().W(), wb) || !approxf(c.Bounds().W(), wc) {
		t.Fatalf("同行 items 宽 = (%.1f,%.1f,%.1f)，应自然宽 (%.1f,%.1f,%.1f)",
			a.Bounds().W(), b.Bounds().W(), c.Bounds().W(), wa, wb, wc)
	}
	if !approxf(a.Bounds().Min.Y, b.Bounds().Min.Y) || !approxf(b.Bounds().Min.Y, c.Bounds().Min.Y) {
		t.Fatalf("同行 y 应一致：%v %v %v", a.Bounds().Min.Y, b.Bounds().Min.Y, c.Bounds().Min.Y)
	}
	if !approxf(b.Bounds().Min.X, a.Bounds().Max.X) || !approxf(c.Bounds().Min.X, b.Bounds().Max.X) {
		t.Fatalf("同行 x 应紧密相接：a=%v b=%v c=%v", a.Bounds(), b.Bounds(), c.Bounds())
	}
	if !approxf(w.Size().W, wa+wb+wc) {
		t.Fatalf("wrap 自然宽 = %.1f，应三自然宽之和 %.1f", w.Size().W, wa+wb+wc)
	}

	// 宽 40：首页(28)+"/"(6) 一行；资源管理(56) 单独一行（自然宽超过
	// 容器，溢出而不是被压成 40）。
	w.SetWidth(40)
	root.Relayout(TightConstraints(geom.Size{W: 40, H: 100}))
	if !approxf(a.Bounds().Min.Y, b.Bounds().Min.Y) || b.Bounds().Min.Y >= c.Bounds().Min.Y {
		t.Fatalf("宽 40 应两行：a.y=%.1f b.y=%.1f c.y=%.1f",
			a.Bounds().Min.Y, b.Bounds().Min.Y, c.Bounds().Min.Y)
	}
	if !approxf(c.Bounds().W(), wc) {
		t.Fatalf("超宽项宽 = %.1f，应保持自然宽 %.1f（overflow 而非压缩）", c.Bounds().W(), wc)
	}
}

// TestOpacityDoesNotBumpSignature 组透明度仅合成期生效：改透明度不能递增
// 视觉签名（否则合成层缓存键逐帧变化，折叠/渐隐动效每帧重栅格化内容）。
func TestOpacityDoesNotBumpSignature(t *testing.T) {
	n := Box(BoxSpec{}).SetSize2(10, 10)
	s0 := n.Signature()
	n.SetOpacity(0.5)
	if n.Signature() != s0 {
		t.Fatalf("SetOpacity 递增了视觉签名 %d→%d", s0, n.Signature())
	}
	if !n.NeedsComposite() {
		t.Fatal("SetOpacity 应置合成脏（合成树需更新层透明度）")
	}
	// 变换/裁剪改变层内坐标系与裁剪结果，必须递增签名使缓存失效。
	n.SetTransform(geom.Translate(1, 1))
	if n.Signature() == s0 {
		t.Fatal("SetTransform 应递增视觉签名")
	}
	s1 := n.Signature()
	n.SetClip(&ClipSpec{})
	if n.Signature() == s1 {
		t.Fatal("SetClip 应递增视觉签名")
	}
}
