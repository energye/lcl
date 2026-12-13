//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// collapseBatchPage 是 100 个三面板 Collapse（1/3 初始展开）。
// 嵌 ui.Base：深层 Collapse 的 MarkDirty 经 InvalidateRoot 置根脏。
type collapseBatchPage struct {
	ui.Base
	colls  []ui.Widget
	builds int
}

func (p *collapseBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	for _, c := range p.colls {
		col.Add(c.Build(ctx))
	}
	return col
}

// TestProbeCollapse100 是 §6A Collapse 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、单实例失效重绘、展开动画帧预算。
func TestProbeCollapse100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	colls := make([]*widgets.Collapse, 0, 100)
	for i := 0; i < 100; i++ {
		col := widgets.NewCollapse(
			widgets.CollapsePanel{Title: "面板一", Content: &widgets.Label{Text: "内容一"}},
			widgets.CollapsePanel{Title: "面板二", Content: &widgets.Label{Text: "内容二"}},
			widgets.CollapsePanel{Title: "面板三", Content: &widgets.Label{Text: "内容三"}},
		)
		if i%3 == 0 {
			col.ActiveKeys = []int{0}
		}
		colls = append(colls, col)
	}
	page := &collapseBatchPage{}
	for _, col := range colls {
		page.colls = append(page.colls, col)
	}

	begin := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 250*time.Millisecond {
		t.Fatalf("100 实例挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ { // 字体/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		steady = append(steady, st.FrameDuration)
	}

	// 失效重绘路径：页面级 MarkDirty → InvalidateRoot → 整页重建。
	// best-of-3 错峰口径（首拍可能含一次性缓存成本）。
	var invalBest time.Duration
	var invalAll []time.Duration
	for i := 0; i < 3; i++ {
		invalBegin := time.Now()
		page.MarkDirty()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(invalBegin)
		invalAll = append(invalAll, d)
		if invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 实例失效重绘 best=%v（%v），阈值 30ms", invalBest, invalAll)
	}

	// 展开/收起动画帧预算：单实例点击切换（真实分发路径）→ 0.2s 高度+
	// 透明度动画逐帧（Ticker 布局前改高 + 局部重排/重画）。
	// best-of-5 P95 错峰口径：系统调度单尖峰（如 18ms；门禁实测出现过
	// 356ms 级停顿）不得误杀 60fps 预算探针（阈值不变，扩 N；
	// 口径与 button hover/Wave/loading 探针的 best-of-N 一致）。
	target := colls[0]
	animRuns := make([][]time.Duration, 0, 5)
	for round := 0; round < 5; round++ {
		if !probeClickCollapseHeader(c, target) {
			t.Fatal("无法定位 Collapse 表头")
		}
		anim := make([]time.Duration, 0, 12)
		for i := 0; i < 12; i++ {
			animBegin := time.Now()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			clk.Advance()
			anim = append(anim, time.Since(animBegin))
		}
		animRuns = append(animRuns, anim)
		// 动画尾段落定（0.2s ≈ 13 步），下一轮从稳定态再切换。
		for i := 0; i < 14; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			clk.Advance()
		}
	}
	animP95 := time.Duration(1<<62 - 1)
	var animAll []time.Duration
	for _, run := range animRuns {
		p := frame.Percentile(run, 95)
		animAll = append(animAll, run...)
		if p < animP95 {
			animP95 = p
		}
	}
	if animP95 > 16*time.Millisecond {
		t.Fatalf("动画帧 P95(best-of-5)=%v（全部帧 %v），阈值 16ms", animP95, animAll)
	}

	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	t.Logf("collapse100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v animP95=%v animAll=%v rebuilds=%d moveBlits=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, animP95, animAll, page.builds, c.MoveBlitCount())
}

// probeClickCollapseHeader 沿 Collapse 根 → 列 → 首项 → 表头取中心，
// 经容器真实分发路径注入一次点击。
func probeClickCollapseHeader(c *wg.Container, col *widgets.Collapse) bool {
	root := col.Node()
	if root == nil || len(root.Children()) == 0 || len(root.Children()[0].Children()) == 0 {
		return false
	}
	body := root.Children()[0]
	if len(body.Children()) == 0 || len(body.Children()[0].Children()) == 0 {
		return false
	}
	header := body.Children()[0].Children()[0]
	p := header.BoundsInRoot().Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: p, PosRoot: p, Time: now.Add(10 * time.Millisecond)})
	return true
}
