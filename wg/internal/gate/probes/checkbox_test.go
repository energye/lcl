//go:build gateprobe

package probes

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// checkboxProbePage 是 100 个 Checkbox 的批量页（未选/已选/半选/禁用混合）。
type checkboxProbePage struct {
	ui.Base
	boxes  []*widgets.Checkbox
	builds int
}

func (p *checkboxProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	const perRow = 10
	for i := 0; i < len(p.boxes); i += perRow {
		row := scene.Flex(scene.Horizontal, 16)
		for j := i; j < i+perRow && j < len(p.boxes); j++ {
			row.Add(p.boxes[j].Build(ctx))
		}
		col.Add(row)
	}
	return col
}

func checkboxProbeP95(ds []time.Duration) time.Duration {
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

func checkboxProbeFind(c *wg.Container, label string, index int) *scene.Node {
	var hits []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			hits = append(hits, n)
		}
		return true
	})
	if index >= len(hits) {
		return nil
	}
	return hits[index]
}

// checkboxProbeClick 注入点击 + 落一帧，返回动作到帧完成的耗时。
func checkboxProbeClick(c *wg.Container, p geom.Point) time.Duration {
	t0 := time.Now()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		panic(err)
	}
	return time.Since(t0)
}

// TestProbeCheckbox100 是 §6A Checkbox 探针：100 实例挂载首帧、稳态帧、
// 失效重绘、点击勾选（含 Wave 首帧）。best-of-N 口径（阈值不随负载调整）。
func TestProbeCheckbox100(t *testing.T) {
	const vw, vh = 1100, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)

	page := &checkboxProbePage{}
	for i := 0; i < 100; i++ {
		cb := widgets.NewCheckbox(fmt.Sprintf("选项%d", i), false)
		switch i % 4 {
		case 1:
			cb.Checked = true
		case 2:
			cb.Indeterminate = true
		case 3:
			cb.Disabled = true
		}
		page.boxes = append(page.boxes, cb)
	}

	begin := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	if mountCost > 250*time.Millisecond {
		t.Fatalf("100 实例挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ { // 字体/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}

	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		steady = append(steady, st.FrameDuration)
	}

	var invalBest time.Duration
	for i := 0; i < 3; i++ {
		t0 := time.Now()
		page.MarkDirty()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(t0); invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 实例失效重绘 best=%v，阈值 30ms", invalBest)
	}

	// 点击勾选（未选→已选，触发 Wave 首帧 + 整页重建）。
	box := checkboxProbeFind(c, "checkbox", 0)
	if box == nil {
		t.Fatal("未找到复选框")
	}
	var toggleBest time.Duration
	for i := 0; i < 3; i++ {
		if d := checkboxProbeClick(c, box.BoundsInRoot().Center()); toggleBest == 0 || d < toggleBest {
			toggleBest = d
		}
		if _, err := c.FrameOnce(); err != nil { // Wave 尾帧
			t.Fatal(err)
		}
	}
	if toggleBest > 30*time.Millisecond {
		t.Fatalf("点击勾选帧 best=%v，阈值 30ms", toggleBest)
	}

	p95 := checkboxProbeP95(steady)
	if p95 > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95)
	}
	t.Logf("checkbox100@%dx%d: mount=%v steadyP95=%v invalBest=%v toggleBest=%v rebuilds=%d",
		vw, vh, mountCost, p95, invalBest, toggleBest, page.builds)
}
