package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

func moveTestRoot() (*Node, *Node, *Node) {
	a := Box(BoxSpec{Fill: render.Fill(geom.RGBA(10, 20, 30))}).SetSize2(40, 20)
	b := Box(BoxSpec{Fill: render.Fill(geom.RGBA(40, 50, 60))}).SetSize2(40, 20)
	root := Flex(Vertical, 0, a, b)
	root.SetSize2(100, 200)
	root.Layout(Unbounded())
	return root, a, b
}

// TestTakeRigidMoveAccept 单子树整体下移：ok、位移与旧∪新区域正确。
func TestTakeRigidMoveAccept(t *testing.T) {
	root, a, b := moveTestRoot()
	before := b.BoundsInRoot()
	root.BeginMoveFrame()
	b.moveTo(geom.Pt(b.Offset().X, b.Offset().Y+7))
	mv, ok := root.TakeRigidMove()
	if !ok {
		t.Fatal("刚性平移应通过判定")
	}
	if mv.Dx != 0 || mv.Dy != 7 {
		t.Fatalf("位移 = (%d,%d)，应 (0,7)", mv.Dx, mv.Dy)
	}
	if !mv.Region.ContainsRect(before) || !mv.Region.ContainsRect(b.BoundsInRoot()) {
		t.Fatalf("搬运区 %v 应覆盖旧/新位置（旧 %v 新 %v）", mv.Region, before, b.BoundsInRoot())
	}
	_ = a
}

// TestTakeRigidMoveRejects 各类不满足刚性前提的帧必须失败（全量重画兜底）。
func TestTakeRigidMoveRejects(t *testing.T) {
	t.Run("零位移", func(t *testing.T) {
		root, _, _ := moveTestRoot()
		root.BeginMoveFrame()
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("无移动应失败")
		}
	})
	t.Run("多子树不同位移", func(t *testing.T) {
		root, a, b := moveTestRoot()
		root.BeginMoveFrame()
		a.moveTo(geom.Pt(0, 4))
		b.moveTo(geom.Pt(0, 8))
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("位移不一致应失败")
		}
	})
	t.Run("非整数位移", func(t *testing.T) {
		root, _, b := moveTestRoot()
		root.BeginMoveFrame()
		b.moveTo(geom.Pt(0, b.Offset().Y+2.5))
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("非整数位移应失败")
		}
	})
	t.Run("同帧多次移动", func(t *testing.T) {
		root, _, b := moveTestRoot()
		root.BeginMoveFrame()
		b.moveTo(geom.Pt(0, b.Offset().Y+3))
		b.moveTo(geom.Pt(0, b.Offset().Y+2))
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("同帧多次挪动应失败")
		}
	})
	t.Run("移动子树内有绘制脏", func(t *testing.T) {
		root, a, b := moveTestRoot()
		_ = a
		root.BeginMoveFrame()
		b.moveTo(geom.Pt(0, b.Offset().Y+5))
		b.MarkNeedsPaint()
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("移动子树内像素变化应失败")
		}
	})
	t.Run("移动子树内有尺寸变化", func(t *testing.T) {
		root, _, b := moveTestRoot()
		root.BeginMoveFrame()
		old := b.size
		b.SetHeight(30)
		b.Layout(Unbounded()) // 触发 trackResize（尺寸 20→30）
		_ = old
		b.moveTo(geom.Pt(0, b.Offset().Y+5))
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("移动子树内尺寸变化应失败")
		}
	})
	t.Run("移动子树有越界装饰", func(t *testing.T) {
		root, _, b := moveTestRoot()
		b.paintOverscan = 6
		root.BeginMoveFrame()
		b.moveTo(geom.Pt(0, b.Offset().Y+5))
		if _, ok := root.TakeRigidMove(); ok {
			t.Fatal("越界绘制（overscan）应失败")
		}
	})
}

func TestTakeRigidMoveAcceptsNestedMoveUnderPaintedParent(t *testing.T) {
	child := Box(BoxSpec{Fill: render.Fill(geom.RGBA(1, 2, 3))}).SetSize2(20, 10)
	parent := Box(BoxSpec{Fill: render.Fill(geom.RGBA(4, 5, 6))}).SetSize2(100, 50)
	parent.SetClip(&ClipSpec{})
	parent.Add(child)
	sibling := Box(BoxSpec{Fill: render.Fill(geom.RGBA(7, 8, 9))}).SetSize2(40, 20)
	root := Flex(Vertical, 0, parent, sibling)
	root.SetSize2(200, 200)
	root.Layout(Unbounded())

	root.BeginMoveFrame()
	parent.SetHeight(40)
	parent.Layout(Unbounded())  // resized + clipped → 整块重画祖先
	child.moveTo(geom.Pt(0, 5)) // 祖先内部随重排移动（不再作为顶层位移）
	sibling.moveTo(geom.Pt(0, sibling.Offset().Y-5))
	mv, ok := root.TakeRigidMove()
	if !ok {
		t.Fatal("已整块重画的裁剪祖先内部移动不应阻断兄弟刚性平移")
	}
	if mv.Dy != -5 {
		t.Fatalf("兄弟位移 Dy=%d，应 -5", mv.Dy)
	}
	if !mv.Region.ContainsRect(sibling.BoundsInRoot()) {
		t.Fatalf("搬运区 %v 应覆盖兄弟新位置 %v", mv.Region, sibling.BoundsInRoot())
	}
}

func TestTakeRigidMoveFiltersDamageCoveredByRegion(t *testing.T) {
	root, _, b := moveTestRoot()
	inside := b.BoundsInRoot()
	outside := geom.RectLTRB(80, 120, 100, 140)
	root.BeginMoveFrame()
	root.RecordDamage(inside)
	root.RecordDamage(outside)
	b.moveTo(geom.Pt(0, b.Offset().Y+5))
	mv, ok := root.TakeRigidMove()
	if !ok {
		t.Fatal("刚性平移应通过判定")
	}
	foundOutside := false
	for _, rc := range mv.Paint {
		if rc == inside {
			t.Fatalf("被搬运区覆盖的伤害矩形不应再单独重画：%v", rc)
		}
		if rc == outside {
			foundOutside = true
		}
	}
	if !foundOutside {
		t.Fatalf("搬运区外的具体伤害矩形应保留：paint=%v", mv.Paint)
	}
}

// TestTakeRigidMoveAboveClipsOldArea 子树整体移出视口：旧可见区域仍进入
// 搬运区（否则旧像素残留）。
func TestTakeRigidMoveAboveClipsOldArea(t *testing.T) {
	inner := Box(BoxSpec{Fill: render.Fill(geom.RGBA(1, 2, 3))}).SetSize2(40, 100)
	content := Flex(Vertical, 0, inner)
	content.SetFillWidth(true)
	sc := Scroll(Vertical, content)
	sc.SetSize2(100, 80)
	sc.Layout(Unbounded())
	// 内容摆到 viewport 底部：inner 只露出最后 5px。
	content.moveTo(geom.Pt(0, -95))
	inner.moveTo(geom.Pt(0, 0))
	sc.BeginMoveFrame()
	oldVisible := inner.BoundsInRoot().Intersect(sc.BoundsInRoot())
	inner.moveTo(geom.Pt(0, 10)) // 下移 10 → 完全移出视口
	mv, ok := sc.TakeRigidMove()
	if !ok {
		t.Fatal("整体移出视口仍应是刚性平移")
	}
	if oldVisible.IsEmpty() {
		t.Fatal("用例前提：移动前应有可见像素")
	}
	if !mv.Region.ContainsRect(oldVisible) {
		t.Fatalf("搬运区 %v 应覆盖旧可见区 %v（否则残影）", mv.Region, oldVisible)
	}
}
