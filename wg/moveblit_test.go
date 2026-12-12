package wg

import (
	"bytes"
	"testing"
	"time"

	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// moveBlitPage 是刚性平移 blit 的测试页：折叠面板 + 下方若干绘制行
// （标签/卡片），展开/收起时下方内容整体平移。withButton 版本在移动区
// 内放带投影的按钮（越界装饰 → 必须回退全量重画）。
type moveBlitPage struct {
	ui.Base
	col        *widgets.Collapse
	withButton bool
}

func (p *moveBlitPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Background)})
	root.SetSize2(640, 480)
	col := scene.Flex(scene.Vertical, 8)
	col.SetCrossAlign(scene.CrossStretch)
	col.Add(p.col.Build(ctx))
	for i := 0; i < 4; i++ {
		if p.withButton && i == 0 {
			col.Add((&widgets.Button{Text: "操作", Size: ui.SizeMedium}).Build(ctx))
			continue
		}
		row := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface), Border: scene.Stroke(ctx.ThemeOr().Color.Border, 1), Radius: 6})
		row.SetPadding(geom.InLTRB(12, 10, 12, 10))
		row.Add((&widgets.Label{Text: "静态内容行 · MoveBlit"}).Build(ctx))
		col.Add(row)
	}
	root.Add(col)
	return root
}

func findLabelNode(n *scene.Node, label string) *scene.Node {
	if n.HitSpec().Label == label {
		return n
	}
	for _, ch := range n.Children() {
		if got := findLabelNode(ch, label); got != nil {
			return got
		}
	}
	return nil
}

type moveBlitRig struct {
	c  *Container
	tk *frame.ManualTicker
}

func newMoveBlitRig(t *testing.T, disable bool, withButton bool) *moveBlitRig {
	t.Helper()
	opts := DefaultOptions()
	opts.DisableMoveBlit = disable
	c := NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(640, 480)
	coll := widgets.NewCollapse(
		widgets.CollapsePanel{Title: "第一节", Content: &widgets.Label{Text: "第一段内容"}},
		widgets.CollapsePanel{Title: "第二节", Content: &widgets.Label{Text: "第二段内容"}},
		widgets.CollapsePanel{Title: "第三节", Content: &widgets.Label{Text: "第三段内容"}},
	)
	coll.ActiveKeys = []int{0}
	c.MountWidget(&moveBlitPage{col: coll, withButton: withButton})
	clk := frame.NewManualClock(0, frame.DefaultStep)
	tk := c.RunManual(clk)
	if tk == nil {
		t.Fatal("RunManual 失败")
	}
	for i := 0; i < 3; i++ {
		tk.Advance(frame.DefaultStep)
	}
	return &moveBlitRig{c: c, tk: tk}
}

func (r *moveBlitRig) clickHeader(t *testing.T, title string) {
	t.Helper()
	h := findTitledCollapse(r.c.Scene(), title)
	if h == nil {
		t.Fatalf("找不到表头 %q", title)
	}
	p := h.BoundsInRoot().Center()
	now := time.Now()
	r.c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	r.c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
}

func findTitledCollapse(n *scene.Node, title string) *scene.Node {
	if n.HitSpec().Label == "collapse" && subtreeHasText(n, title) {
		return n
	}
	for _, ch := range n.Children() {
		if got := findTitledCollapse(ch, title); got != nil {
			return got
		}
	}
	return nil
}

func subtreeHasText(n *scene.Node, text string) bool {
	if ts := n.Text(); ts != nil && ts.Src == text {
		return true
	}
	for _, ch := range n.Children() {
		if subtreeHasText(ch, text) {
			return true
		}
	}
	return false
}

func backingsEqual(a, b *Container) bool {
	ba, bb := a.Backing(), b.Backing()
	if ba == nil || bb == nil || ba.W() != bb.W() || ba.H() != bb.H() {
		return false
	}
	return bytes.Equal(ba.Bytes(), bb.Bytes())
}

// TestMoveBlitPixelEquivalence 刚性平移 blit 与全量重绘逐帧像素等价。
func TestMoveBlitPixelEquivalence(t *testing.T) {
	a := newMoveBlitRig(t, false, false)
	b := newMoveBlitRig(t, true, false)

	step := func(tag string, i int) {
		a.tk.Advance(frame.DefaultStep)
		b.tk.Advance(frame.DefaultStep)
		if !backingsEqual(a.c, b.c) {
			t.Fatalf("%s frame %d: blit 与全量重绘像素不一致", tag, i)
		}
	}
	// 收起 → 展开 → 开第二节（多面板共存）→ 关第一节。
	a.clickHeader(t, "第一节")
	b.clickHeader(t, "第一节")
	for i := 0; i < 30; i++ {
		step("close", i)
	}
	a.clickHeader(t, "第一节")
	b.clickHeader(t, "第一节")
	for i := 0; i < 30; i++ {
		step("open", i)
	}
	a.clickHeader(t, "第二节")
	b.clickHeader(t, "第二节")
	for i := 0; i < 30; i++ {
		step("open2", i)
	}
	a.clickHeader(t, "第一节")
	b.clickHeader(t, "第一节")
	for i := 0; i < 30; i++ {
		step("close1", i)
	}
	if n := a.c.MoveBlitCount(); n == 0 {
		t.Fatal("应至少命中一帧刚性平移 blit")
	}
	if n := b.c.MoveBlitCount(); n != 0 {
		t.Fatalf("关闭开关后不应搬运（实际 %d 帧）", n)
	}
}

// TestMoveBlitFallbackWithShadow 移动区内含带投影按钮（越界装饰）：
// 判定应回退全量重画，像素仍与基线一致。
func TestMoveBlitFallbackWithShadow(t *testing.T) {
	a := newMoveBlitRig(t, false, true)
	b := newMoveBlitRig(t, true, true)
	a.clickHeader(t, "第一节")
	b.clickHeader(t, "第一节")
	for i := 0; i < 30; i++ {
		a.tk.Advance(frame.DefaultStep)
		b.tk.Advance(frame.DefaultStep)
		if !backingsEqual(a.c, b.c) {
			t.Fatalf("close frame %d: 像素不一致", i)
		}
	}
	if n := a.c.MoveBlitCount(); n != 0 {
		t.Fatalf("含越界装饰的移动区不应搬运（实际 %d 帧）", n)
	}
}
