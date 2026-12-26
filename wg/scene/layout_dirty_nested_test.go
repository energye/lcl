package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// TestLayoutDirtyLaysNestedBoundaryUnderDirtyOuterRoot 锁定嵌套脏边界不漏排：
// 外层边界（页面 Scroll）与内部边界（Form 槽位等）同帧变脏时，外层重排走到
// 中间干净节点会命布局缓存不再下探，内部脏边界必须作为独立根参与补排。
func TestLayoutDirtyLaysNestedBoundaryUnderDirtyOuterRoot(t *testing.T) {
	outer := Box(BoxSpec{}).SetSize2(200, 100)
	mid := Box(BoxSpec{})
	inner := Box(BoxSpec{}).SetSize2(100, 40)
	leaf := Box(BoxSpec{}).SetSize2(100, 40)
	inner.Add(leaf)
	mid.Add(inner)
	outer.Add(mid)
	root := Stack(outer).SetSize2(300, 300)
	root.Layout(TightConstraints(geom.Sz(300, 300)))
	root.ClearDirtyTree()
	if inner.NeedsLayout() || outer.NeedsLayout() {
		t.Fatalf("初始布局后不应残留脏标记: inner=%v outer=%v", inner.NeedsLayout(), outer.NeedsLayout())
	}

	// 内层边界内部改尺寸（脏止于 inner 边界），同时外层边界因无关原因变脏。
	leaf.SetSize2(50, 30)
	if !inner.NeedsLayout() || outer.NeedsLayout() {
		t.Fatalf("内层改动应止于 inner 边界: inner=%v outer=%v", inner.NeedsLayout(), outer.NeedsLayout())
	}
	outer.MarkNeedsLayout()

	if !root.LayoutDirty(TightConstraints(geom.Sz(300, 300))) {
		t.Fatal("LayoutDirty 应执行局部重排")
	}
	if got := leaf.Size(); got.W != 50 || got.H != 30 {
		t.Fatalf("嵌套脏边界未重排: leaf=%v（期望 50x30）", got)
	}
	if !leaf.LaidOut() {
		t.Fatal("嵌套脏边界子树应已布局")
	}
}
