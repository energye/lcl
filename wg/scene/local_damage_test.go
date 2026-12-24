package scene

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

func positioned(n *Node, x, y float32) *Node {
	return n.SetStackPosition(geom.Pt(x, y)).SetPositionKeepSize(true)
}

func rectContainedInAny(rects []geom.Rect, target geom.Rect) bool {
	for _, r := range rects {
		if r.ContainsRect(target) {
			return true
		}
	}
	return false
}

func TestDirtyRectsKeepsDisjoint(t *testing.T) {
	a := positioned(Box(BoxSpec{Fill: render.Fill(geom.RGBA(255, 0, 0))}).SetSize2(10, 10), 10, 10)
	b := positioned(Box(BoxSpec{Fill: render.Fill(geom.RGBA(0, 0, 255))}).SetSize2(10, 10), 100, 100)
	root := Stack(a, b).SetSize2(200, 200)
	root.Layout(TightConstraints(geom.Sz(200, 200)))
	root.ClearDirtyTree()

	a.SetBox(BoxSpec{Fill: render.Fill(geom.RGBA(0, 255, 0))})
	b.SetBox(BoxSpec{Fill: render.Fill(geom.RGBA(0, 255, 255))})

	rects := root.DirtyRects()
	if len(rects) != 2 {
		t.Fatalf("两个不相邻脏区应保留为 2 个矩形，实际 %d: %v", len(rects), rects)
	}
	if !rectContainedInAny(rects, a.BoundsInRoot()) || !rectContainedInAny(rects, b.BoundsInRoot()) {
		t.Fatalf("脏矩形未覆盖目标节点: rects=%v a=%v b=%v", rects, a.BoundsInRoot(), b.BoundsInRoot())
	}
	union := root.DirtyRect()
	if !union.ContainsRect(a.BoundsInRoot()) || !union.ContainsRect(b.BoundsInRoot()) {
		t.Fatalf("DirtyRect 外包应覆盖两处: %v", union)
	}
}

func TestRemoveRecordsOldSubtreeDamage(t *testing.T) {
	child := positioned(Box(BoxSpec{Fill: render.Fill(geom.RGBA(255, 0, 0))}).SetSize2(20, 20), 10, 10)
	root := Stack(child).SetSize2(100, 100)
	root.Layout(TightConstraints(geom.Sz(100, 100)))
	root.ClearDirtyTree()

	old := child.BoundsInRoot()
	if !root.Remove(child) {
		t.Fatal("Remove 失败")
	}
	rects := root.DirtyRects()
	if len(rects) == 0 || !rectContainedInAny(rects, old) {
		t.Fatalf("移除子节点后应记录旧位置伤害 %v，实际 %v", old, rects)
	}

	// RemoveAll 同理：整批旧子树范围记入宿主。
	a := positioned(Box(BoxSpec{}).SetSize2(10, 10), 20, 20)
	b := positioned(Box(BoxSpec{}).SetSize2(10, 10), 70, 70)
	root2 := Stack(a, b).SetSize2(100, 100)
	root2.Layout(TightConstraints(geom.Sz(100, 100)))
	root2.ClearDirtyTree()
	oldA, oldB := a.BoundsInRoot(), b.BoundsInRoot()
	root2.RemoveAll()
	rects = root2.DirtyRects()
	if !rectContainedInAny(rects, oldA.Union(oldB)) {
		t.Fatalf("RemoveAll 应记录旧子树范围 %v，实际 %v", oldA.Union(oldB), rects)
	}
}

func TestReplaceChildrenRecordsRemovedDamage(t *testing.T) {
	a := positioned(Box(BoxSpec{}).SetSize2(12, 12), 10, 10)
	b := positioned(Box(BoxSpec{}).SetSize2(12, 12), 60, 60)
	root := Stack(a, b).SetSize2(100, 100)
	root.Layout(TightConstraints(geom.Sz(100, 100)))
	root.ClearDirtyTree()

	oldB := b.BoundsInRoot()
	root.ReplaceChildren(a)
	rects := root.DirtyRects()
	if !rectContainedInAny(rects, oldB) {
		t.Fatalf("被替换掉的旧子树应记录旧伤害 %v，实际 %v", oldB, rects)
	}
	if b.Parent() != nil {
		t.Fatal("被替换的节点应脱离父级")
	}
}

func TestLocalLayoutOnlyDirtyBoundary(t *testing.T) {
	leafA := Box(BoxSpec{Fill: render.Fill(geom.RGBA(255, 0, 0))}).SetSize2(30, 10)
	branchA := positioned(Box(BoxSpec{Fill: render.Fill(geom.RGBA(0, 0, 0))}).SetSize2(100, 60), 10, 10)
	branchA.Add(leafA)
	leafB := Box(BoxSpec{Fill: render.Fill(geom.RGBA(0, 0, 255))}).SetSize2(30, 10)
	branchB := positioned(Box(BoxSpec{Fill: render.Fill(geom.RGBA(0, 0, 0))}).SetSize2(100, 60), 120, 10)
	branchB.Add(leafB)
	root := Stack(branchA, branchB).SetSize2(240, 160)
	root.Layout(TightConstraints(geom.Sz(240, 160)))
	root.ClearDirtyTree()

	leafA.SetSize2(40, 10)
	if branchA.NeedsLayout() != true {
		t.Fatal("固定尺寸边界自身应变脏")
	}
	if root.NeedsLayout() {
		t.Fatal("边界内改动不应把祖先标成布局脏")
	}

	ResetLayoutStats()
	SetLayoutCountEnabled(true)
	ok := root.LayoutDirty(TightConstraints(geom.Sz(240, 160)))
	st := LayoutStatsSnapshot()
	SetLayoutCountEnabled(false)
	if !ok {
		t.Fatal("LayoutDirty 应执行局部重排")
	}
	// 单遍协议允许预测/落定收敛段对同一节点至多两次布局（与
	// TestLayoutCountLinear 的 2×nodes 口径一致），且绝不能覆盖兄弟边界。
	if st.Computes == 0 || st.Computes > uint64(2*branchA.Count()) {
		t.Fatalf("局部重排只应覆盖脏边界子树（nodes=%d，上限 2×=%d），实际 computes=%d",
			branchA.Count(), 2*branchA.Count(), st.Computes)
	}
	if leafA.Size().W != 40 || leafB.Size().W != 30 {
		t.Fatalf("目标子树应重排且兄弟不变: leafA=%v leafB=%v", leafA.Size(), leafB.Size())
	}
	rects := root.DirtyRects()
	if len(rects) == 0 {
		t.Fatal("局部重排应产出伤害矩形")
	}
	limit := branchA.BoundsInRoot().RoundOut()
	for _, r := range rects {
		if !limit.ContainsRect(r) {
			t.Fatalf("伤害矩形 %v 超出脏边界子树范围 %v", r, limit)
		}
	}
}

func TestLayoutDirtyRecordsMovedSiblingOldNew(t *testing.T) {
	top := Box(BoxSpec{Fill: render.Fill(geom.RGBA(255, 0, 0))}).SetSize2(40, 20)
	bottom := Box(BoxSpec{Fill: render.Fill(geom.RGBA(0, 0, 255))}).SetSize2(40, 20)
	col := Flex(Vertical, 4, top, bottom)
	branch := positioned(Box(BoxSpec{}).SetSize2(100, 100), 10, 10)
	branch.Add(col)
	root := Stack(branch).SetSize2(200, 200)
	root.Layout(TightConstraints(geom.Sz(200, 200)))
	root.ClearDirtyTree()

	oldBottom := bottom.BoundsInRoot()
	top.SetSize2(40, 40)
	if !root.LayoutDirty(TightConstraints(geom.Sz(200, 200))) {
		t.Fatal("应发生局部重排")
	}
	newBottom := bottom.BoundsInRoot()
	if newBottom.Min.Y <= oldBottom.Min.Y {
		t.Fatalf("下方兄弟应下移: old=%v new=%v", oldBottom, newBottom)
	}
	rects := root.DirtyRects()
	if !rectContainedInAny(rects, oldBottom) || !rectContainedInAny(rects, newBottom) {
		t.Fatalf("布局移动旧/新位置都应被伤害覆盖: rects=%v old=%v new=%v", rects, oldBottom, newBottom)
	}
}

func TestSubtreePaintBoundsIncludesEffectsAndOverflow(t *testing.T) {
	overflow := positioned(Box(BoxSpec{}).SetSize2(20, 20), 80, 80)
	parent := positioned(Box(BoxSpec{}).SetSize2(40, 40), 10, 10)
	parent.Add(overflow)
	eff := Effect(EffectSpec{BlurSigma: 2, GlowRadius: 3, GlowColor: geom.RGBA(255, 255, 255)}, Box(BoxSpec{}).SetSize2(20, 20))
	shadow := Box(BoxSpec{Shadow: &ShadowSpec{Dx: 3, Dy: 2, Blur: 4, Spread: 1, Color: geom.RGBA(0, 0, 0)}}).SetSize2(20, 20)
	root := Stack(parent, eff, shadow).SetSize2(300, 300)
	root.Layout(TightConstraints(geom.Sz(300, 300)))

	// 越界绝对定位子节点：子树的绘制包围盒必须覆盖到父盒之外。
	if got := parent.SubtreePaintBoundsInRoot(); !got.ContainsRect(overflow.BoundsInRoot()) {
		t.Fatalf("子树包围盒 %v 未覆盖越界子节点 %v", got, overflow.BoundsInRoot())
	}
	// 滤镜（模糊/发光）：3σ 外扩必须进入包围盒。
	eb := eff.BoundsInRoot()
	ep := eff.SubtreePaintBoundsInRoot()
	pad := float32(math.Ceil(2*3)) + float32(math.Ceil(3*3))
	if ep.Min.X > eb.Min.X-pad || ep.Min.Y > eb.Min.Y-pad || ep.Max.X < eb.Max.X+pad || ep.Max.Y < eb.Max.Y+pad {
		t.Fatalf("滤镜子树包围盒 %v 未按 3σ 外扩（期望至少 ±%v）", ep, pad)
	}
	// 盒阴影：spread + 3σ(blur) + dx/dy 偏移。
	sb := shadow.BoundsInRoot()
	sp := shadow.SubtreePaintBoundsInRoot()
	padX := 1 + float32(math.Ceil(4*3)) + 3
	padY := 1 + float32(math.Ceil(4*3)) + 2
	if sp.Min.X > sb.Min.X-padX || sp.Min.Y > sb.Min.Y-padY ||
		sp.Max.X < sb.Max.X+padX || sp.Max.Y < sb.Max.Y+padY {
		t.Fatalf("阴影子树包围盒 %v 未包含外扩/偏移（期望 ±%.0f,±%.0f）", sp, padX, padY)
	}
}
