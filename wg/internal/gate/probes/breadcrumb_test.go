//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// breadcrumbBatchPage 是 100 个 Breadcrumb 的批量页（混合链接/菜单/纯文本
// 形态）。嵌 ui.Base：项悬停/菜单的 MarkDirty 经 InvalidateRoot 置根脏。
type breadcrumbBatchPage struct {
	ui.Base
	crumbs []*widgets.Breadcrumb
	builds int
}

func (p *breadcrumbBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 4)
	for _, bc := range p.crumbs {
		col.Add(bc.Build(ctx))
	}
	return col
}

// TestProbeBreadcrumb100 是 §6A Breadcrumb 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、单实例失效重绘、悬停重建、菜单浮层开
// （antd mouseEnterDelay 150ms + 面板构建帧）。
func TestProbeBreadcrumb100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	crumbs := make([]*widgets.Breadcrumb, 0, 100)
	for i := 0; i < 100; i++ {
		bc := &widgets.Breadcrumb{Items: []string{"首页", "资源管理", "渲染引擎", "详情"}}
		if i%2 == 0 {
			bc.OnClick = func(int) {}
		}
		if i%10 == 0 {
			bc.Menus = [][]string{{"General", "Layout", "Navigation"}, nil, nil, nil}
		}
		crumbs = append(crumbs, bc)
	}
	page := &breadcrumbBatchPage{crumbs: crumbs}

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

	// 稳态帧（无脏源）。
	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		steady = append(steady, st.FrameDuration)
	}
	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}

	// 单实例失效重绘：指针悬停第 51 个面包屑（可点项）→ 该实例
	// MarkDirty → 整页重建一帧。
	item := crumbs[50].Node().Children()[0]
	ib := item.BoundsInRoot()
	ipt := geom.Pt((ib.Min.X+ib.Max.X)/2, (ib.Min.Y+ib.Max.Y)/2)
	invalBegin := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: ipt, PosRoot: ipt, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	invalCost := time.Since(invalBegin)
	if invalCost > 30*time.Millisecond {
		t.Fatalf("单实例失效重绘 %v，阈值 30ms", invalCost)
	}

	// 悬停重建：指针移到第 1 个面包屑的菜单项（首项 "首页" 带菜单）。
	// Enter → hover 置脏 → 整页重建一帧（§6A 鼠标操作→视觉反馈 ≤16ms）。
	wrap := crumbs[0].Node().Children()[0]
	b := wrap.BoundsInRoot()
	pt := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	hoverBegin := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	hoverCost := time.Since(hoverBegin)
	if hoverCost > 30*time.Millisecond {
		t.Fatalf("悬停重建一帧 %v，阈值 30ms（含事件分发 + 整页重建）", hoverCost)
	}

	// 菜单浮层开：antd mouseEnterDelay 150ms 后 Show；面板构建帧 ≤16ms。
	openBegin := time.Now()
	var buildFrame time.Duration
	deadline := time.Now().Add(2 * time.Second)
	for c.Overlay().Count() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		if c.Overlay().Count() > 0 {
			buildFrame = st.FrameDuration
		}
	}
	openCost := time.Since(openBegin)
	if c.Overlay().Count() != 1 {
		t.Fatalf("菜单浮层未打开: count=%d", c.Overlay().Count())
	}
	// 含 150ms 进入延迟（antd 语义）；上限给足负载余量。
	if openCost < 140*time.Millisecond || openCost > 1*time.Second {
		t.Fatalf("浮层打开耗时 %v，应 ≈150ms 进入延迟（140ms–1s）", openCost)
	}
	if buildFrame > 16*time.Millisecond {
		t.Fatalf("浮层构建帧 %v，阈值 16ms", buildFrame)
	}
	// 面板内容 = 3 个菜单行。
	var rows int
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "breadcrumb-menu-item" {
			rows++
		}
		return true
	})
	if rows != 3 {
		t.Fatalf("面板菜单行 = %d，应 3", rows)
	}

	t.Logf("breadcrumb100@%dx%d: mount=%v steadyP95=%v inval=%v hover=%v open=%v buildFrame=%v builds=%d",
		vw, vh, mountCost, p95Steady, invalCost, hoverCost, openCost, buildFrame, page.builds)
}
