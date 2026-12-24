package scene

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

func collectLabelBounds(n *Node, out map[string]geom.Rect) {
	if n == nil {
		return
	}
	if l := n.HitSpec().Label; l != "" && n.LaidOut() && n.VisibleInTree() {
		out[l] = n.BoundsInRoot()
	}
	for _, c := range n.Children() {
		collectLabelBounds(c, out)
	}
}

func reqNearRect(t *testing.T, name string, got, want geom.Rect) {
	t.Helper()
	const eps = 0.02
	eq := func(a, b float32) bool { return float32(math.Abs(float64(a-b))) <= eps }
	if !eq(got.Min.X, want.Min.X) || !eq(got.Min.Y, want.Min.Y) ||
		!eq(got.Max.X, want.Max.X) || !eq(got.Max.Y, want.Max.Y) {
		t.Fatalf("%s 几何不一致: got=%v want=%v", name, got, want)
	}
}

func compareSlotLayout(t *testing.T, oldRoot, newRoot *Node, c Constraints) {
	t.Helper()
	oldRoot.Layout(c)
	newRoot.Layout(c)
	if oldRoot.Size() != newRoot.Size() {
		t.Fatalf("根尺寸不一致: old=%v new=%v", oldRoot.Size(), newRoot.Size())
	}
	oldLabels := map[string]geom.Rect{}
	newLabels := map[string]geom.Rect{}
	collectLabelBounds(oldRoot, oldLabels)
	collectLabelBounds(newRoot, newLabels)
	if len(oldLabels) != len(newLabels) {
		t.Fatalf("标签节点数不一致: old=%d new=%d", len(oldLabels), len(newLabels))
	}
	for name, want := range oldLabels {
		got, ok := newLabels[name]
		if !ok {
			t.Fatalf("新路径缺少标签节点 %q", name)
		}
		reqNearRect(t, name, got, want)
	}
}

func TestSlotLayoutParityFlex(t *testing.T) {
	mk := func(slot bool) *Node {
		panel := func(label string, w, h float32) *Node {
			n := Box(BoxSpec{}).SetHitLabel(label)
			n.Add(Box(BoxSpec{}).SetSize2(w, h).SetHitLabel(label + "-in"))
			return n
		}
		row := Flex(Horizontal, 8)
		row.SetCrossAlign(CrossStretch)

		a := panel("a", 20, 10)
		b := panel("b", 40, 10)
		c := panel("c", 15, 10)
		if slot {
			as := Slot(a)
			as.SetFlex(1, FlexTight)
			as.SetMargin(geom.InLTRB(4, 0, 4, 0))
			bs := Slot(b)
			bs.SetFlex(2, FlexLoose)
			cs := Slot(c)
			cs.SetHeight(30)
			row.Add(as, bs, cs)
		} else {
			a.SetFlex(1, FlexTight)
			a.SetMargin(geom.InLTRB(4, 0, 4, 0))
			b.SetFlex(2, FlexLoose)
			c.SetHeight(30)
			row.Add(a, b, c)
		}
		root := Flex(Vertical, 6)
		root.Add(row)
		fill := panel("fill", 30, 12)
		if slot {
			fs := Slot(fill)
			fs.SetFillWidth(true)
			root.Add(fs)
		} else {
			fill.SetFillWidth(true)
			root.Add(fill)
		}
		return root
	}
	compareSlotLayout(t, mk(false), mk(true), TightConstraints(geom.Sz(240, 120)))
}

func TestSlotLayoutParityGrid(t *testing.T) {
	mk := func(slot bool) *Node {
		item := func(label string, w, h float32) *Node {
			n := Box(BoxSpec{}).SetHitLabel(label)
			n.Add(Box(BoxSpec{}).SetSize2(w, h).SetHitLabel(label + "-in"))
			return n
		}
		g := Grid(3, 6)
		a, b, c := item("a", 20, 10), item("b", 24, 12), item("c", 18, 14)
		if slot {
			as := Slot(a)
			as.SetSpan(2)
			as.SetMinSize(50, 20)
			as.SetMaxSize(90, 40)
			bs := Slot(b)
			cs := Slot(c)
			g.Add(as, bs, cs)
		} else {
			a.SetSpan(2)
			a.SetMinSize(50, 20)
			a.SetMaxSize(90, 40)
			g.Add(a, b, c)
		}
		return g
	}
	compareSlotLayout(t, mk(false), mk(true), TightConstraints(geom.Sz(220, 120)))
}

func TestSlotLayoutParityStack(t *testing.T) {
	mk := func(slot bool) *Node {
		item := func(label string, w, h float32) *Node {
			n := Box(BoxSpec{}).SetHitLabel(label)
			n.Add(Box(BoxSpec{}).SetSize2(w, h).SetHitLabel(label + "-in"))
			return n
		}
		root := Stack().SetSize2(160, 100)
		a := item("a", 30, 20)
		b := item("b", 40, 24)
		if slot {
			as := Slot(a)
			as.SetStackPosition(geom.Pt(12, 16))
			as.SetPositionKeepSize(true)
			bs := Slot(b)
			bs.SetStackPosition(geom.Pt(70, 30))
			root.Add(as, bs)
		} else {
			a.SetStackPosition(geom.Pt(12, 16))
			a.SetPositionKeepSize(true)
			b.SetStackPosition(geom.Pt(70, 30))
			root.Add(a, b)
		}
		return root
	}
	compareSlotLayout(t, mk(false), mk(true), TightConstraints(geom.Sz(160, 100)))
}

func TestSlotLayoutParityTextWrap(t *testing.T) {
	src := "这是一段用于验证透明 Slot 文本换行布局一致性的较长中文文本，包含多个分句与标点符号。"
	mk := func(slot bool) *Node {
		font := text.DefaultFont(14)
		lay := text.LayoutText(src, font, text.Options{MaxWidth: 120, LineHeight: 1.4})
		txt := Text(TextSpec{Src: src, Layout: lay, Color: geom.RGBA(0, 0, 0)}).SetHitLabel("txt")
		box := Box(BoxSpec{})
		if slot {
			s := Slot(txt)
			s.SetFillWidth(true)
			box.Add(s)
		} else {
			txt.SetFillWidth(true)
			box.Add(txt)
		}
		return box
	}
	oldRoot, newRoot := mk(false), mk(true)
	compareSlotLayout(t, oldRoot, newRoot, TightConstraints(geom.Sz(120, 200)))
	txt := newRoot.Children()[0].Children()[0]
	if txt.Size().H <= laySingleLineHeight(t, src) {
		t.Fatalf("文本应发生换行（高 > 单行）: size=%v", txt.Size())
	}
}

func laySingleLineHeight(t *testing.T, src string) float32 {
	t.Helper()
	font := text.DefaultFont(14)
	return text.LayoutText(src, font, text.Options{MaxWidth: 9999, LineHeight: 1.4}).Size.H - 0.01
}

func TestSlotLayoutParityBoxProps(t *testing.T) {
	mk := func(slot bool) *Node {
		content := Box(BoxSpec{}).SetHitLabel("box-props")
		content.Add(Box(BoxSpec{}).SetSize2(80, 20).SetHitLabel("box-props-in"))
		if slot {
			s := Slot(content)
			s.SetWidth(60)
			s.SetMinSize(40, 10)
			s.SetMaxSize(100, 50)
			s.SetAspectRatio(1.5)
			root := Flex(Vertical, 0)
			root.Add(s)
			return root
		}
		content.SetWidth(60)
		content.SetMinSize(40, 10)
		content.SetMaxSize(100, 50)
		content.SetAspectRatio(1.5)
		root := Flex(Vertical, 0)
		root.Add(content)
		return root
	}
	oldRoot, newRoot := mk(false), mk(true)
	compareSlotLayout(t, oldRoot, newRoot, LooseConstraints(geom.Sz(200, 200)))
	got := newRoot.Children()[0].Size()
	if !approxf(got.W, 60) || !approxf(got.H, 40) {
		t.Fatalf("Slot 盒属性覆盖结果 = %v，期望 60x40", got)
	}
}

func TestSlotLayoutParityScroll(t *testing.T) {
	mk := func(slot bool) *Node {
		content := Flex(Vertical, 0).SetHitLabel("content")
		for i := 0; i < 6; i++ {
			row := Box(BoxSpec{}).SetHitLabel("row")
			row.Add(Box(BoxSpec{}).SetSize2(60, 24).SetHitLabel("row-in"))
			content.Add(row)
		}
		sc := Scroll(Vertical, nil)
		if slot {
			sc.Add(Slot(content))
		} else {
			sc.Add(content)
		}
		sc.SetSize2(80, 70)
		sc.SetHitLabel("scroll")
		return sc
	}
	oldRoot, newRoot := mk(false), mk(true)
	compareSlotLayout(t, oldRoot, newRoot, TightConstraints(geom.Sz(80, 70)))
	oldRoot.SetScrollOffset(38)
	newRoot.SetScrollOffset(38)
	oldContent := oldRoot.Children()[0]
	newContent := newRoot.Children()[0].Children()[0]
	reqNearRect(t, "content", newContent.BoundsInRoot(), oldContent.BoundsInRoot())
	if oldRoot.ScrollContentSize() != newRoot.ScrollContentSize() {
		t.Fatalf("滚动内容尺寸不一致: old=%v new=%v", oldRoot.ScrollContentSize(), newRoot.ScrollContentSize())
	}
}

func TestSlotLayoutParityInvisibleChild(t *testing.T) {
	mk := func(slot bool) *Node {
		row := Flex(Horizontal, 4)
		vis := func(label string) *Node {
			n := Box(BoxSpec{}).SetHitLabel(label)
			n.Add(Box(BoxSpec{}).SetSize2(20, 10).SetHitLabel(label + "-in"))
			return n
		}
		a, b, c := vis("a"), vis("b"), vis("c")
		b.SetVisible(false)
		if slot {
			row.Add(a, Slot(b), c)
		} else {
			row.Add(a, b, c)
		}
		return row
	}
	compareSlotLayout(t, mk(false), mk(true), LooseConstraints(geom.Sz(200, 60)))
}

// TestSlotLayoutCost：Slot 透明层带来每节点一次的布局开销，但不改变
// 收敛次数上限（单遍协议 computes 仍为线性量级）。
func TestSlotLayoutCost(t *testing.T) {
	mk := func(slot bool) *Node {
		col := Flex(Vertical, 4)
		for i := 0; i < 40; i++ {
			row := Flex(Horizontal, 4)
			for j := 0; j < 4; j++ {
				cell := Box(BoxSpec{})
				cell.Add(Box(BoxSpec{}).SetSize2(20, 12))
				if slot {
					s := Slot(cell)
					s.SetFlex(1, FlexTight)
					row.Add(s)
				} else {
					cell.SetFlex(1, FlexTight)
					row.Add(cell)
				}
			}
			if slot {
				rs := Slot(row)
				rs.SetFillWidth(true)
				col.Add(rs)
			} else {
				row.SetFillWidth(true)
				col.Add(row)
			}
		}
		root := Box(BoxSpec{})
		root.Add(col)
		return root
	}
	oldRoot, newRoot := mk(false), mk(true)
	ResetLayoutStats()
	SetLayoutCountEnabled(true)
	oldRoot.Layout(TightConstraints(geom.Sz(500, 500)))
	raw := LayoutStatsSnapshot()
	ResetLayoutStats()
	newRoot.Layout(TightConstraints(geom.Sz(500, 500)))
	slotted := LayoutStatsSnapshot()
	SetLayoutCountEnabled(false)
	rawNodes := oldRoot.Count()
	slotNodes := newRoot.Count()
	if oldRoot.Size() != newRoot.Size() {
		t.Fatalf("成本场景尺寸应一致: old=%v new=%v", oldRoot.Size(), newRoot.Size())
	}
	if slotted.Computes > raw.Computes+4*uint64(slotNodes-rawNodes) || slotted.Computes > 2*raw.Computes {
		t.Fatalf("Slot 布局开销超出透明层预算: raw=%d (nodes=%d) slotted=%d (nodes=%d)",
			raw.Computes, rawNodes, slotted.Computes, slotNodes)
	}
	t.Logf("slot layout cost: raw computes=%d nodes=%d; slotted computes=%d nodes=%d",
		raw.Computes, rawNodes, slotted.Computes, slotNodes)
}
