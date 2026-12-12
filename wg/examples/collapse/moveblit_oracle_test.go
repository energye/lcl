package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	frameclk "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// 布局刚性平移 blit 的真页像素 oracle：同一脚本分别跑 blit 开/关的
// 两套独立实例（pageMeta 每页新建控件），逐帧对比整缓冲，必须字节等价。
// 覆盖基础多开（关闭/展开/追加/关一）、简洁/自定义变体与手风琴切换。

type oraclePage struct {
	ui.Base
	page ui.Widget
}

func (p *oraclePage) Build(ctx *ui.BuildContext) *scene.Node { return p.page.Build(ctx) }

type oracleRunner struct {
	c  *wg.Container
	tk *frameclk.ManualTicker
}

func newOracleRunner(t *testing.T, disableMove bool) *oracleRunner {
	t.Helper()
	opts := wg.DefaultOptions()
	opts.DisableMoveBlit = disableMove
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(1920, 1080)
	c.MountWidget(&oraclePage{page: doc.Page(pageMeta())})
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	tk := c.RunManual(clk)
	if tk == nil {
		t.Fatal("RunManual 失败")
	}
	for i := 0; i < 3; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	return &oracleRunner{c: c, tk: tk}
}

func oracleFind(n *scene.Node, label, text string) *scene.Node {
	if n.HitSpec().Label == label && oracleHasText(n, text) {
		return n
	}
	for _, ch := range n.Children() {
		if got := oracleFind(ch, label, text); got != nil {
			return got
		}
	}
	return nil
}

func oracleHasText(n *scene.Node, text string) bool {
	if ts := n.Text(); ts != nil {
		s := ts.Src
		if len(s) >= len(text) && (s == text || indexOf(s, text) >= 0) {
			return true
		}
	}
	for _, ch := range n.Children() {
		if oracleHasText(ch, text) {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func oracleClick(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
}

func oracleEqual(a, b *wg.Container) (bool, string) {
	ba, bb := a.Backing(), b.Backing()
	if ba == nil || bb == nil {
		return false, "backing nil"
	}
	if ba.W() != bb.W() || ba.H() != bb.H() {
		return false, "size"
	}
	pa, pb := ba.Bytes(), bb.Bytes()
	if len(pa) != len(pb) {
		return false, "len"
	}
	if string(pa) == string(pb) {
		return true, ""
	}
	// 报第一个差异点，便于定位。
	stride := ba.Stride()
	for y := 0; y < ba.H(); y++ {
		row := y * stride
		for x := 0; x < ba.W(); x++ {
			i := row + x*4
			if pa[i] != pb[i] || pa[i+1] != pb[i+1] || pa[i+2] != pb[i+2] {
				return false, fmt.Sprintf("first diff (%d,%d)", x, y)
			}
		}
	}
	return false, "diff"
}

func TestCollapseMoveBlitOracle(t *testing.T) {
	a := newOracleRunner(t, false)
	b := newOracleRunner(t, true)

	step := func(tag string, i int) {
		a.tk.Advance(frameclk.DefaultStep)
		b.tk.Advance(frameclk.DefaultStep)
		if ok, why := oracleEqual(a.c, b.c); !ok {
			t.Fatalf("%s frame %d: %s", tag, i, why)
		}
	}
	clickAndRun := func(tag, title string, frames int) {
		ha := oracleFind(a.c.Scene(), "collapse", title)
		hb := oracleFind(b.c.Scene(), "collapse", title)
		if ha == nil || hb == nil {
			t.Fatalf("%s: 表头 %q 不存在", tag, title)
		}
		pa, pb := ha.BoundsInRoot().Center(), hb.BoundsInRoot().Center()
		oracleClick(a.c, pa)
		oracleClick(b.c, pb)
		for i := 0; i < frames; i++ {
			step(tag, i)
		}
	}
	clickAndRun("basic-close", "第一节 · 渲染管线", 30)
	clickAndRun("basic-open", "第一节 · 渲染管线", 30)
	clickAndRun("basic-open2", "第二节 · 交互链路", 30)
	clickAndRun("basic-close1", "第一节 · 渲染管线", 30)
	clickAndRun("borderless-close", "简洁 · 第一节", 30)
	clickAndRun("borderless-open", "简洁 · 第一节", 30)
	clickAndRun("custom-close", "自定义 · 第一节", 30)
	clickAndRun("custom-open", "自定义 · 第一节", 30)
	clickAndRun("accordion-open", "手风琴 · 第一节", 30)
	clickAndRun("accordion-switch", "手风琴 · 第二节", 30)

	if n := a.c.MoveBlitCount(); n == 0 {
		t.Fatal("真页动效应至少命中一帧刚性平移 blit")
	}
	if n := b.c.MoveBlitCount(); n != 0 {
		t.Fatalf("关闭开关后不应搬运（实际 %d 帧）", n)
	}
}
