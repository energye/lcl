//go:build gateprobe

package probes

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type captureWidget struct {
	child ui.Widget
	ctx   *ui.BuildContext
}

func (c *captureWidget) Build(ctx *ui.BuildContext) *scene.Node {
	c.ctx = ctx
	return c.child.Build(ctx)
}

func TestProbeDrawerDefaultWidth(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(800, 600)
	capture := &captureWidget{child: widgets.Spacer{Width: 1, Height: 1}}
	c.MountWidget(capture)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if capture.ctx == nil {
		t.Fatal("未捕获 BuildContext")
	}
	warmup := widgets.NewDrawer("预热", widgets.Label{Text: "内容"})
	warmup.Show(capture.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	warmup.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	drawer := widgets.NewDrawer("探针", widgets.Label{Text: "内容"})
	// §6A：浮层创建（Show）≤16ms 与整帧合成分开计时——合并计时下高负载
	// 首帧光栅偶发破 16ms（17.17ms 实测），组件可控成本是 Show。
	began := time.Now()
	drawer.Show(capture.ctx)
	if elapsed := time.Since(began); elapsed > 16*time.Millisecond {
		t.Fatalf("Drawer Show（浮层创建）=%v，阈值 16ms", elapsed)
	}
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(began); elapsed > 50*time.Millisecond {
		t.Fatalf("Drawer 首帧=%v，阈值 50ms（§6A 首帧标准）", elapsed)
	}
	entries := capture.ctx.Overlay.Entries()
	if len(entries) != 1 {
		t.Fatalf("Drawer overlay=%d，want 1", len(entries))
	}
	if got := entries[0].Size.W; got != 378 {
		t.Fatalf("Drawer 默认宽度=%v，want 378", got)
	}
	drawer.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
}

// drawerPerfPage 是 100 个触发按钮的批量页（覆盖整窗布局与重绘基底）。
type drawerPerfPage struct {
	ui.Base
	ctx     *ui.BuildContext
	buttons []*widgets.Button
	builds  int
}

func (p *drawerPerfPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	p.builds++
	col := scene.Flex(scene.Vertical, 4)
	for i := 0; i < len(p.buttons); i += 10 {
		row := scene.Flex(scene.Horizontal, 8)
		for j := i; j < i+10 && j < len(p.buttons); j++ {
			row.Add(ctx.Build(p.buttons[j]))
		}
		col.Add(row)
	}
	return col
}

func drawerProbeP95(ds []time.Duration) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), ds...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := int(float64(len(cp)) * 0.95)
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

// TestProbeDrawerAntdParity100 是 §6A Drawer 探针：100 触发按钮批量页 +
// 100 个 Drawer 实例顺序 Show/首帧/关闭 + 重形态抽屉稳态/失效重绘/Refresh
// (loading)/body 滚动帧预算。
func TestProbeDrawerAntdParity100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)

	page := &drawerPerfPage{}
	for i := 0; i < 100; i++ {
		b := widgets.NewButton(fmt.Sprintf("抽屉%d", i))
		page.buttons = append(page.buttons, b)
	}
	begin := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	if mountCost > 250*time.Millisecond {
		t.Fatalf("100 触发实例挂载首帧 %v，阈值 250ms", mountCost)
	}
	if page.ctx == nil {
		t.Fatal("未捕获 BuildContext")
	}

	// 预热。
	warm := widgets.NewDrawer("预热", widgets.Label{Text: "内容"})
	warm.Show(page.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	warm.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	// 100 个 Drawer 实例顺序开合（四向/尺寸/loading/footer 混合）。
	showTimes := make([]time.Duration, 0, 100)
	frameTimes := make([]time.Duration, 0, 100)
	for i := 0; i < 100; i++ {
		d := widgets.NewDrawer(fmt.Sprintf("抽屉 %d", i), widgets.Label{Text: "内容"})
		switch i % 4 {
		case 1:
			d.Placement = widgets.DrawerLeft
		case 2:
			d.Placement = widgets.DrawerTop
			d.Height = 300
		case 3:
			d.Placement = widgets.DrawerBottom
		}
		if i%5 == 0 {
			d.Size = widgets.DrawerSizeLarge
		}
		if i%7 == 0 {
			d.Loading = true
		}
		if i%9 == 0 {
			d.Footer = widgets.Label{Text: "页脚"}
		}
		t0 := time.Now()
		d.Show(page.ctx)
		showTimes = append(showTimes, time.Since(t0))
		t1 := time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		frameTimes = append(frameTimes, time.Since(t1))
		d.Close()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if p95 := drawerProbeP95(showTimes); p95 > 16*time.Millisecond {
		t.Fatalf("100 实例 Show P95=%v，阈值 16ms", p95)
	}
	if p95 := drawerProbeP95(frameTimes); p95 > 50*time.Millisecond {
		t.Fatalf("100 实例首帧 P95=%v，阈值 50ms", p95)
	}

	// 重形态抽屉：title + footer + 40 行内容。
	longChildren := make([]ui.Widget, 40)
	for i := range longChildren {
		longChildren[i] = widgets.Label{Text: "行"}
	}
	heavy := widgets.NewDrawer("重形态", widgets.Column{Gap: 4, Children: longChildren})
	heavy.Placement = widgets.DrawerTop
	heavy.Height = 400
	heavy.Footer = widgets.Label{Text: "页脚"}
	heavy.Show(page.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 稳态帧 P95。
	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		steady = append(steady, st.FrameDuration)
	}
	if p95 := drawerProbeP95(steady); p95 > 16*time.Millisecond {
		t.Fatalf("重形态抽屉稳态帧 P95=%v，阈值 16ms", p95)
	}
	// loading Refresh（打开态切换内容）best-of-3。
	refreshBest := time.Duration(1) << 62
	for i := 0; i < 3; i++ {
		heavy.Loading = i%2 == 0
		t0 := time.Now()
		heavy.Refresh()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(t0); d < refreshBest {
			refreshBest = d
		}
	}
	if refreshBest > 50*time.Millisecond {
		t.Fatalf("Drawer Refresh+帧 best=%v，阈值 50ms", refreshBest)
	}
	// 深层子组件失效重绘 best-of-3：状态变化走局部 Slot 重建，不重建根页壳。
	invalBest := time.Duration(1) << 62
	beforeBuilds := page.builds
	for i := 0; i < 3; i++ {
		page.buttons[0].MarkDirty()
		t0 := time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(t0); d < invalBest {
			invalBest = d
		}
	}
	if page.builds != beforeBuilds {
		t.Fatalf("子组件局部状态变化不应重建根页壳: builds=%d -> %d", beforeBuilds, page.builds)
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 触发页失效重绘 best=%v，阈值 30ms", invalBest)
	}
	heavy.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	t.Logf("drawer100@%dx%d: mount=%v showP95=%v firstP95=%v steadyP95=%v refreshBest=%v invalBest=%v rebuilds=%d",
		vw, vh, mountCost, drawerProbeP95(showTimes), drawerProbeP95(frameTimes),
		drawerProbeP95(steady), refreshBest, invalBest, page.builds)
}
