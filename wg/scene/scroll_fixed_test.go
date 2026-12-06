package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// fixedLayerRig 造“滚动视口 + 固定层”最小树并完成一次布局与已呈现记账。
func fixedLayerRig(t *testing.T) (root, sc, item *Node) {
	t.Helper()
	root = Stack().SetSize2(300, 200)
	content := Box(BoxSpec{}).SetSize2(300, 800)
	sc = Scroll(Vertical, content)
	sc.SetSize2(300, 200)
	root.Add(sc)

	layer := Stack().SetPositionKeepSize(true).SetStackPosition(geom.Pt(0, 0))
	layer.SetScrollFixed(true)
	item = Box(BoxSpec{}).SetSize2(100, 20)
	item.SetPositionKeepSize(true)
	item.SetStackPosition(geom.Pt(0, 10))
	layer.Add(item)
	root.Add(layer)

	root.Layout(TightConstraints(geom.Sz(300, 200)))
	sc.MarkScrollRendered()
	return root, sc, item
}

// TestPureScrollDeltaAllowsFixedLayerDirty 固定层自身脏（悬停/落位等）不
// 拒绝纯滚动判定：blit 后由 ScrollFixedRect 补画。
func TestPureScrollDeltaAllowsFixedLayerDirty(t *testing.T) {
	root, sc, item := fixedLayerRig(t)
	item.SetFixedSizePaint(100, 21) // 固定层内部 paint 脏（非布局）
	sc.SetScrollOffset(40)
	if _, d, ok := root.PureScrollDelta(); !ok || d != 40 {
		t.Fatalf("固定层内部脏不应拒绝纯滚动: ok=%v delta=%d", ok, d)
	}
}

// TestScrollFixedRectCoversMoveDamage 固定项移动时旧/新位置都进重画并集。
func TestScrollFixedRectCoversMoveDamage(t *testing.T) {
	root, _, item := fixedLayerRig(t)
	item.SetStackPositionPaint(geom.Pt(0, 60)) // 旧 10..30 → 新 60..80
	r := root.ScrollFixedRect()
	if r.IsEmpty() {
		t.Fatal("固定层可见内容应产生重画矩形")
	}
	if r.Min.Y > 10.5 || r.Max.Y < 79.5 {
		t.Fatalf("重画矩形未覆盖旧/新位置: %v", r)
	}
}

// TestScrollFixedRectSkipsLayerRootBounds 固定层根的视口尺寸不参与并集
// （只重画内容，否则整视口失效，blit 收益归零）。
func TestScrollFixedRectSkipsLayerRootBounds(t *testing.T) {
	root, _, item := fixedLayerRig(t)
	r := root.ScrollFixedRect()
	if r.W() > 200 || r.H() > 100 {
		t.Fatalf("重画矩形混入层根视口尺寸: %v", r)
	}
	if r.Min.Y < 9 || r.Max.Y > 31 {
		t.Fatalf("重画矩形应贴合内容: %v", r)
	}
	_ = item
}
