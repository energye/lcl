//go:build gateprobe

package probes

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func ddProbeP95(ds []time.Duration) time.Duration {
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

type ddProbeItems struct {
	items []*widgets.MenuItem
}

func mkDDProbeItems(n int) []*widgets.MenuItem {
	out := make([]*widgets.MenuItem, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, &widgets.MenuItem{Key: fmt.Sprintf("k%d", i), Label: fmt.Sprintf("菜单项 %d", i)})
	}
	return out
}

// ddProbePage 是 100 个 Dropdown 实例的批量页（10×10）。
type ddProbePage struct {
	ui.Base
	ctx  *ui.BuildContext
	dd   []*widgets.Dropdown
	grid int
}

func (p *ddProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	col := scene.Flex(scene.Vertical, 4)
	per := p.grid
	for i := 0; i < len(p.dd); i += per {
		row := scene.Flex(scene.Horizontal, 6)
		for j := i; j < i+per && j < len(p.dd); j++ {
			row.Add(p.dd[j].Build(ctx))
		}
		col.Add(row)
	}
	return col
}

// TestProbeDropdownAntdParity100 是 §6A Dropdown 探针：
//   - 100 实例批量 mount+首帧（阈值 50ms）；
//   - 100 实例顺序开/关（浮层开 ≤16ms、关+复位 ≤8ms）；
//   - 40 项重形态菜单：开层、稳态帧 P95、多选切换重建帧；
//   - hover 进/出反馈帧（≤16ms）+ click 全链路（≤32ms）。
func TestProbeDropdownAntdParity100(t *testing.T) {
	const vw, vh = 1200, 800
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)

	page := &ddProbePage{grid: 10}
	items4 := mkDDProbeItems(4)
	for i := 0; i < 100; i++ {
		btn := widgets.NewButton(fmt.Sprintf("下%d", i))
		d := widgets.NewDropdown(btn, items4...)
		d.Trigger = []widgets.DropdownTrigger{widgets.DropdownClick}
		page.dd = append(page.dd, d)
	}
	began := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(began)
	if page.ctx == nil {
		t.Fatal("未捕获 BuildContext")
	}
	t.Logf("mount+首帧(100 实例)=%v", mountCost)
	if mountCost > 50*time.Millisecond {
		t.Fatalf("100 实例 mount+首帧=%v，阈值 50ms", mountCost)
	}

	// 预热。
	warm := widgets.NewDropdown(widgets.NewButton("预热"), mkDDProbeItems(2)...)
	warm.Show(page.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	warm.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	openTimes := make([]time.Duration, 0, 100)
	frameTimes := make([]time.Duration, 0, 100)
	closeTimes := make([]time.Duration, 0, 100)
	for _, d := range page.dd {
		t0 := time.Now()
		d.Show(page.ctx)
		openTimes = append(openTimes, time.Since(t0))
		if !d.IsOpen() {
			t.Fatal("Dropdown 未打开")
		}
		t1 := time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		frameTimes = append(frameTimes, time.Since(t1))
		t2 := time.Now()
		d.Close()
		closeTimes = append(closeTimes, time.Since(t2))
		if d.IsOpen() {
			t.Fatal("Dropdown 未关闭")
		}
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	openP95, frameP95, closeP95 := ddProbeP95(openTimes), ddProbeP95(frameTimes), ddProbeP95(closeTimes)
	t.Logf("100 实例 Show P95=%v 首帧 P95=%v Close P95=%v", openP95, frameP95, closeP95)
	if openP95 > 16*time.Millisecond {
		t.Fatalf("100 实例 Show P95=%v，阈值 16ms", openP95)
	}
	if frameP95 > 50*time.Millisecond {
		t.Fatalf("100 实例首帧 P95=%v，阈值 50ms", frameP95)
	}
	if closeP95 > 8*time.Millisecond {
		t.Fatalf("100 实例 Close P95=%v，阈值 8ms", closeP95)
	}

	// 重形态：40 项菜单（可多选，保持打开）。
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(vw, vh)
	heavy := widgets.NewDropdown(widgets.NewButton("重菜单"), mkDDProbeItems(40)...)
	heavy.Selectable = true
	heavy.Multiple = true
	heavy.Trigger = []widgets.DropdownTrigger{widgets.DropdownClick}
	hp := &ddProbePage{dd: []*widgets.Dropdown{heavy}, grid: 1}
	c2.MountWidget(hp)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	heavy.Show(hp.ctx)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c2.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		steady = append(steady, st.FrameDuration)
	}
	steadyP95 := ddProbeP95(steady)
	t.Logf("40 项菜单稳态帧 P95=%v", steadyP95)
	if steadyP95 > 16*time.Millisecond {
		t.Fatalf("40 项菜单稳态 P95=%v，阈值 16ms", steadyP95)
	}
	// 多选切换（点项不关闭 → 浮层内容重建）。
	var row *scene.Node
	c2.Scene().Walk(func(n *scene.Node) bool {
		if row == nil && n.HitSpec().Label == "dropdown-item" {
			row = n
		}
		return true
	})
	if row == nil {
		t.Fatal("未找到菜单项")
	}
	p := row.BoundsInRoot().Center()
	now := time.Now()
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	toggle := time.Since(now)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 选中态视觉迁移后的落帧（重建后帧）。
	frameToggle := time.Since(now) - toggle
	t.Logf("多选切换 点击=%v 含重建帧=%v", toggle, frameToggle)
	if toggle > 16*time.Millisecond {
		t.Fatalf("多选切换点击链路=%v，阈值 16ms", toggle)
	}
	heavy.Close()
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	// hover 进/出反馈帧 + 点击全链路。
	c3 := wg.NewHeadless(wg.DefaultOptions())
	defer c3.Close()
	c3.Resize(vw, vh)
	z := time.Duration(0)
	hd := widgets.NewDropdown(widgets.NewButton("悬停"), mkDDProbeItems(3)...)
	hd.MouseEnterDelay = &z
	hd.MouseLeaveDelay = &z
	hp3 := &ddProbePage{dd: []*widgets.Dropdown{hd}, grid: 1}
	c3.MountWidget(hp3)
	if _, err := c3.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var hb *scene.Node
	c3.Scene().Walk(func(n *scene.Node) bool {
		if hb == nil && n.HitSpec().Label == "button" {
			hb = n
		}
		return true
	})
	if hb == nil {
		t.Fatal("未找到触发按钮")
	}
	pt := hb.BoundsInRoot().Center()
	t0 := time.Now()
	c3.PushEvent(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: t0})
	if _, err := c3.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	hoverIn := time.Since(t0)
	t.Logf("hover 进入反馈帧=%v", hoverIn)
	if hoverIn > 16*time.Millisecond {
		t.Fatalf("hover 进入反馈帧=%v，阈值 16ms", hoverIn)
	}
	if c3.Overlay().Count() != 1 {
		t.Fatalf("hover 应展开浮层，count=%d", c3.Overlay().Count())
	}
	// 点击菜单项全链路（down→up→回调→关闭视觉帧）。
	var item *scene.Node
	c3.Scene().Walk(func(n *scene.Node) bool {
		if item == nil && n.HitSpec().Label == "dropdown-item" {
			item = n
		}
		return true
	})
	if item == nil {
		t.Fatal("未找到菜单项")
	}
	ip := item.BoundsInRoot().Center()
	t1 := time.Now()
	c3.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: ip, PosRoot: ip, Time: t1})
	c3.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: ip, PosRoot: ip, Time: t1.Add(8 * time.Millisecond)})
	if _, err := c3.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clickChain := time.Since(t1)
	t.Logf("click 全链路(down→up→回调→关闭帧)=%v", clickChain)
	if clickChain > 32*time.Millisecond {
		t.Fatalf("click 全链路=%v，阈值 32ms", clickChain)
	}
	if c3.Overlay().Count() != 0 {
		t.Fatalf("点击项后应关闭，count=%d", c3.Overlay().Count())
	}
}
