package wg

import (
	"bytes"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func slotABWrap(node *scene.Node, slot bool, deco func(*scene.Node)) *scene.Node {
	if slot {
		s := scene.Slot(node)
		if deco != nil {
			deco(s)
		}
		return s
	}
	if deco != nil {
		deco(node)
	}
	return node
}

// buildSlotABPage 用同一份视觉内容分别构造"父级直接改子节点"（旧路径）
// 与"父级装饰落在透明 Slot 上"（新路径）的页面，覆盖 Flex 份额/CrossStretch、
// fillWidth、Grid span/min/max、Stack 定位/keepSize、Scroll 视口与内容、
// 文本换行、固定尺寸与带阴影圆角盒的录制/合层。
func buildSlotABPage(slot bool) *scene.Node {
	bg := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(248, 248, 250))})
	bg.SetPadding(geom.InLTRB(10, 10, 10, 10))

	row := scene.Flex(scene.Horizontal, 10)
	row.SetCrossAlign(scene.CrossStretch)

	side := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(30, 90, 200)), Radius: 6})
	side.SetPadding(geom.InLTRB(6, 6, 6, 6))
	sideTxt := text.LayoutText("侧栏", text.DefaultFont(13), text.Options{})
	side.Add(scene.Text(scene.TextSpec{Src: "侧栏", Layout: sideTxt, Color: geom.RGBA(255, 255, 255)}))
	row.Add(slotABWrap(side, slot, func(n *scene.Node) { n.SetWidth(72) }))

	col := scene.Flex(scene.Vertical, 8)
	long := "透明 Slot 需要保证文本换行、固定宽度与 flex 份额在旧新路径逐像素一致。"
	lay := text.LayoutText(long, text.DefaultFont(13), text.Options{LineHeight: 1.35})
	txt := scene.Text(scene.TextSpec{Src: long, Layout: lay, Color: geom.RGBA(20, 20, 20)})
	col.Add(slotABWrap(txt, slot, func(n *scene.Node) { n.SetFillWidth(true) }))

	card := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.RGBA(255, 255, 255)),
		Border: scene.Stroke(geom.RGBA(220, 220, 228), 1),
		Radius: 6,
		Shadow: &scene.ShadowSpec{Dx: 0, Dy: 3, Blur: 5, Spread: 0, Color: geom.RGBAa(0, 0, 0, 60)},
	})
	card.SetPadding(geom.InLTRB(6, 6, 6, 6))
	scrollContent := scene.Flex(scene.Vertical, 3)
	for i := 0; i < 8; i++ {
		item := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(uint8(40+i*20), uint8(120+i*10), 240))})
		item.Add(scene.Box(scene.BoxSpec{}).SetSize2(24, 14))
		scrollContent.Add(item)
	}
	scroll := scene.Scroll(scene.Vertical, nil)
	if slot {
		scroll.Add(scene.Slot(scrollContent))
	} else {
		scroll.Add(scrollContent)
	}
	scroll.SetScrollOffset(22)
	card.Add(slotABWrap(scroll, slot, func(n *scene.Node) {
		n.SetFillWidth(true)
		n.SetHeight(64)
	}))
	col.Add(slotABWrap(card, slot, func(n *scene.Node) { n.SetFillWidth(true) }))

	clipContent := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(90, 160, 220))}).SetSize2(54, 20)
	clipContent.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(240, 120, 40)), Radius: 3}).
		SetSize2(24, 18).SetStackPosition(geom.Pt(38, 4)).SetPositionKeepSize(true))
	clipSpec := scene.ClipSpec{Rect: geom.RectXYWH(0, 0, 58, 23), Radius: 6}
	var clipHost *scene.Node
	if slot {
		clipHost = scene.Clip(clipSpec, scene.Slot(clipContent))
	} else {
		clipHost = scene.Clip(clipSpec, clipContent)
	}
	col.Add(clipHost)
	row.Add(slotABWrap(col, slot, func(n *scene.Node) { n.SetFlex(1, scene.FlexTight) }))

	grid := scene.Grid(2, 4)
	cellColors := []geom.Color{geom.RGBA(220, 80, 80), geom.RGBA(80, 180, 90), geom.RGBA(220, 170, 60)}
	for i := 0; i < 3; i++ {
		cell := scene.Box(scene.BoxSpec{Fill: scene.Solid(cellColors[i]), Radius: 4})
		cell.Add(scene.Box(scene.BoxSpec{}).SetSize2(18, 12))
		switch i {
		case 0:
			grid.Add(slotABWrap(cell, slot, func(n *scene.Node) {
				n.SetSpan(2)
				n.SetMinSize(50, 18)
				n.SetMaxSize(90, 40)
			}))
		case 1:
			grid.Add(slotABWrap(cell, slot, nil))
		default:
			grid.Add(slotABWrap(cell, slot, nil))
		}
	}
	row.Add(slotABWrap(grid, slot, func(n *scene.Node) { n.SetWidth(108) }))
	bg.Add(slotABWrap(row, slot, func(n *scene.Node) { n.SetFillWidth(true) }))

	badgeStack := scene.Stack().SetSize2(64, 30)
	badge := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, 60, 160)), Radius: 4})
	badge.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 200, 220)), Radius: 3}).SetSize2(10, 10).
		SetStackPosition(geom.Pt(4, 4)).SetPositionKeepSize(true))
	badgeStack.Add(slotABWrap(badge, slot, func(n *scene.Node) {
		n.SetStackPosition(geom.Pt(6, 6))
		n.SetPositionKeepSize(true)
	}))
	bg.Add(slotABWrap(badgeStack, slot, func(n *scene.Node) {
		n.SetStackPosition(geom.Pt(300, 6))
		n.SetPositionKeepSize(true)
	}))
	return bg
}

func TestSlotPixelABPage(t *testing.T) {
	mount := func(slot bool) (*Container, []byte, int) {
		c := NewHeadless(DefaultOptions())
		t.Cleanup(c.Close)
		c.Resize(400, 300)
		root := buildSlotABPage(slot)
		root.SetHit(scene.HitSpec{Label: "ab-root"})
		c.Mount(root)
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatalf("FrameOnce: %v", err)
		}
		if !st.Presented {
			t.Fatal("首帧应提交")
		}
		return c, localDamageBytes(c), st.RasterOps
	}
	cOld, oldPix, oldOps := mount(false)
	cNew, newPix, newOps := mount(true)
	if !bytes.Equal(oldPix, newPix) {
		diff := 0
		for i := 0; i < len(oldPix) && i < len(newPix); i++ {
			if oldPix[i] != newPix[i] {
				diff++
			}
		}
		t.Fatalf("Slot 新旧路径像素不一致（diff bytes=%d）", diff)
	}
	if newOps < oldOps {
		t.Fatalf("Slot 路径光栅指令数异常: old=%d new=%d", oldOps, newOps)
	}
	if got := cNew.Scene().Count(); got <= cOld.Scene().Count() {
		t.Fatalf("新路径应包含 Slot 节点: old=%d new=%d", cOld.Scene().Count(), got)
	}
	t.Logf("slot A/B pixel equal: oldNodes=%d newNodes=%d rasterOps old=%d new=%d",
		cOld.Scene().Count(), cNew.Scene().Count(), oldOps, newOps)
}

func TestSlotHitAndClipTransparency(t *testing.T) {
	mk := func(slot bool) (*scene.Node, *scene.Node) {
		root := scene.Stack().SetSize2(200, 120)
		inner := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(40, 120, 220))}).SetSize2(40, 30)
		inner.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "target"})
		wrapped := slotABWrap(inner, slot, func(n *scene.Node) {
			n.SetStackPosition(geom.Pt(20, 10))
			n.SetPositionKeepSize(true)
		})
		root.Add(wrapped)
		return root, inner
	}
	oldRoot, oldInner := mk(false)
	newRoot, newInner := mk(true)
	oldRoot.Layout(scene.TightConstraints(geom.Sz(200, 120)))
	newRoot.Layout(scene.TightConstraints(geom.Sz(200, 120)))

	center := geom.Pt(35, 20)
	pOld := input.HitTest(oldRoot, center)
	pNew := input.HitTest(newRoot, center)
	if pOld.Label() != "target" || pNew.Label() != "target" {
		t.Fatalf("默认 Defer 穿透命中标签不一致: old=%q new=%q", pOld.Label(), pNew.Label())
	}
	if pOld.Target() != oldInner || pNew.Target() != newInner {
		t.Fatalf("命中目标应为内容节点: old=%v new=%v", pOld.Target(), pNew.Target())
	}
	if !pNew.Contains(newRoot.Children()[0]) {
		t.Fatal("新路径命中链路应包含 Slot 祖先")
	}
	ol, nl := pOld.Local(), pNew.Local()
	if ol != nl {
		t.Fatalf("命中局部坐标不一致: old=%v new=%v", ol, nl)
	}
	if !input.HitTest(oldRoot, geom.Pt(5, 5)).Empty() || !input.HitTest(newRoot, geom.Pt(5, 5)).Empty() {
		t.Fatal("未命中区域应一致为空")
	}

	// 父级命中包裹写在 Slot 上（旧路径直接写内容根）：整块区域可命中同一标签。
	wrapHit := func(slot bool) (*scene.Node, *scene.Node) {
		root := scene.Stack().SetSize2(120, 80)
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, 80, 40))}).SetSize2(30, 20)
		holder := slotABWrap(box, slot, func(n *scene.Node) {
			n.SetStackPosition(geom.Pt(15, 12))
			n.SetPositionKeepSize(true)
			n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "wrap"})
		})
		root.Add(holder)
		return root, box
	}
	oldWrap, oldBox := wrapHit(false)
	newWrap, newBox := wrapHit(true)
	oldWrap.Layout(scene.TightConstraints(geom.Sz(120, 80)))
	newWrap.Layout(scene.TightConstraints(geom.Sz(120, 80)))
	pOld = input.HitTest(oldWrap, geom.Pt(25, 22))
	pNew = input.HitTest(newWrap, geom.Pt(25, 22))
	if pOld.Label() != "wrap" || pNew.Label() != "wrap" {
		t.Fatalf("命中包裹标签不一致: old=%q new=%q", pOld.Label(), pNew.Label())
	}
	if pOld.Local() != pNew.Local() {
		t.Fatalf("命中包裹局部坐标不一致: old=%v new=%v", pOld.Local(), pNew.Local())
	}
	_ = oldBox
	_ = newBox
}

type slotABWidget struct {
	build func(ctx *ui.BuildContext) *scene.Node
}

func (w *slotABWidget) Build(ctx *ui.BuildContext) *scene.Node { return w.build(ctx) }

func runSlotWidgetAB(t *testing.T, w, h int, makeWidget func(slot bool) ui.Widget) []byte {
	t.Helper()
	snap := func(slot bool) []byte {
		c := NewHeadless(DefaultOptions())
		t.Cleanup(c.Close)
		c.Resize(w, h)
		c.MountWidget(makeWidget(slot))
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatalf("FrameOnce: %v", err)
		}
		if !st.Presented {
			t.Fatal("首帧应提交")
		}
		return localDamageBytes(c)
	}
	oldPix := snap(false)
	newPix := snap(true)
	if !bytes.Equal(oldPix, newPix) {
		diff := 0
		for i := 0; i < len(oldPix) && i < len(newPix); i++ {
			if oldPix[i] != newPix[i] {
				diff++
			}
		}
		t.Fatalf("真实组件 Slot A/B 像素不一致（diff bytes=%d）", diff)
	}
	return oldPix
}

func TestSlotABTableCalendar(t *testing.T) {
	t.Run("Table", func(t *testing.T) {
		runSlotWidgetAB(t, 520, 320, func(slot bool) ui.Widget {
			cols := []widgets.TableColumn{
				{Title: "ID", Mode: widgets.ColumnFixed, Width: 60},
				{Title: "名称", Mode: widgets.ColumnAuto},
				{Title: "值", Mode: widgets.ColumnFlex, Flex: 1, Sortable: true},
			}
			rows := make([][]any, 14)
			for i := range rows {
				rows[i] = []any{i + 1, []string{"甲", "乙", "丙"}[i%3], i % 5}
			}
			return &slotABWidget{build: func(ctx *ui.BuildContext) *scene.Node {
				root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(245, 246, 248))})
				root.SetPadding(geom.InLTRB(10, 10, 10, 10))
				row := scene.Flex(scene.Horizontal, 8)
				row.SetFillWidth(true)
				side := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(60, 110, 200)), Radius: 6})
				side.Add(scene.Box(scene.BoxSpec{}).SetSize2(40, 20))
				side.SetWidth(40)
				row.Add(side)
				tbl := widgets.NewTable(cols, rows)
				tbl.Width, tbl.Height = 420, 180
				row.Add(slotABWrap(tbl.Build(ctx), slot, func(n *scene.Node) { n.SetFlex(1, scene.FlexTight) }))
				root.Add(row)
				return root
			}}
		})
	})
	t.Run("Calendar", func(t *testing.T) {
		runSlotWidgetAB(t, 540, 420, func(slot bool) ui.Widget {
			return &slotABWidget{build: func(ctx *ui.BuildContext) *scene.Node {
				root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(245, 246, 248))})
				root.SetPadding(geom.InLTRB(10, 10, 10, 10))
				row := scene.Flex(scene.Horizontal, 8)
				row.SetFillWidth(true)
				cal := widgets.NewCalendar()
				cal.Width = 480
				fixed := time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)
				cal.Value = fixed
				cal.Now = func() time.Time { return fixed }
				row.Add(slotABWrap(cal.Build(ctx), slot, func(n *scene.Node) { n.SetFlex(1, scene.FlexTight) }))
				root.Add(row)
				return root
			}}
		})
	})
}
