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

// anchorBatchPage 是 100 个 Anchor（各 5 项）的长页：每个锚点后跟 5 个区块。
type anchorBatchPage struct {
	anchors  []*widgets.Anchor
	sections [][]*scene.Node
}

func (p *anchorBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	for i, a := range p.anchors {
		col.Add(a.Build(ctx))
		secs := make([]*scene.Node, 5)
		for j := 0; j < 5; j++ {
			secs[j] = scene.Box(scene.BoxSpec{}).SetSize2(600, 80)
			col.Add(secs[j])
		}
		p.sections[i] = secs
	}
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(600, 1200))
	return col
}

// TestProbeAnchor100 是 §6A Anchor 探针：100 实例、每实例 5 链接，
// 覆盖挂载/首帧、滚动高亮结算（每帧 O(链接)）、稳态纯滚动帧预算。
func TestProbeAnchor100(t *testing.T) {
	const vw, vh = 1900, 1000
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	anchors := make([]*widgets.Anchor, 100)
	sections := make([][]*scene.Node, 100)
	for i := range anchors {
		items := make([]widgets.AnchorItem, 5)
		for j := 0; j < 5; j++ {
			items[j] = widgets.AnchorItem{Href: anchorHref(j), Title: anchorTitle(j)}
		}
		a := widgets.NewAnchor(items...)
		a.Affix = anchorFalse()
		idx := i
		a.SectionTop = func(href string) (float32, bool) {
			j := anchorIndex(href)
			if j < 0 || sections[idx] == nil || sections[idx][j] == nil {
				return 0, false
			}
			return sections[idx][j].BoundsInRoot().Min.Y, true
		}
		anchors[i] = a
	}
	sc := &widgets.Scroll{Axis: scene.Vertical, Width: vw - 120, Height: vh - 160,
		Child: &anchorBatchPage{anchors: anchors, sections: sections}}

	begin := time.Now()
	c.MountWidget(sc)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 300*time.Millisecond {
		t.Fatalf("100 实例挂载首帧 %v，阈值 300ms", mountCost)
	}
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	pt := geom.Pt(200, 200)
	frameOnce := func() (time.Duration, float32) {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		return st.FrameDuration, st.DamageArea
	}
	// 滚到接近底部：100 个锚点全部越过首区块，稳态高亮为各自末项。
	prev := float32(-1)
	for i := 0; i < 400; i++ {
		c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 240), Time: time.Now()})
		frameOnce()
		if sc.Offset == prev {
			break
		}
		prev = sc.Offset
	}
	for i, a := range anchors {
		if got := a.ActiveHref(); got != anchorHref(4) {
			t.Fatalf("第 %d 个锚点稳态高亮 = %q，应 %q", i, got, anchorHref(4))
		}
	}
	// 退一档留出稳态往返窗口（避免卡在阈值边界造成合法翻转）。
	c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, -300), Time: time.Now()})
	frameOnce()

	viewArea := float32(sc.Width * sc.Height)
	changes := 0
	for _, a := range anchors {
		a.OnChange = func(string) { changes++ }
	}
	// 3 窗 × 20 滚动帧，P95 取最优窗（瞬时 OS 调度停顿只污染个别窗；
	// 系统性回归三窗同时超预算——与 button wave best-of-N 同口径）。
	var bestP95 time.Duration
	samplesTotal := 0
	minDamage := float32(-1)
	for w := 0; w < 3; w++ {
		samples := make([]time.Duration, 0, 20)
		for i := 0; i < 20; i++ {
			dir := float32(1)
			if i%2 == 1 {
				dir = -1
			}
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dir*60), Time: time.Now()})
			dur, d := frameOnce()
			samples = append(samples, dur)
			if d > 0 && (minDamage < 0 || d < minDamage) {
				minDamage = d
			}
		}
		samplesTotal += len(samples)
		p := frame.Percentile(samples, 95)
		if w == 0 || p < bestP95 {
			bestP95 = p
		}
	}
	if changes != 0 {
		t.Fatalf("稳态窗口内发生 %d 次高亮变化（有实例卡在阈值边界）", changes)
	}
	if bestP95 > 16*time.Millisecond {
		t.Fatalf("100 实例稳态滚动 P95=%v（best-of-3 窗），阈值 16ms", bestP95)
	}
	if minDamage < 0 || minDamage > viewArea*0.5 {
		t.Fatalf("稳态滚动未走 blit：最小伤害面积 %v（视口 %v）", minDamage, viewArea)
	}
	t.Logf("anchor100@%dx%d: mount=%v p95=%v minDamage=%v view=%v active=100 frames=%d",
		vw, vh, mountCost, bestP95, minDamage, viewArea, samplesTotal)
}

func anchorHref(i int) string  { return "#a" + string(rune('1'+i)) }
func anchorTitle(i int) string { return "Item " + string(rune('1'+i)) }
func anchorIndex(href string) int {
	if len(href) != 3 || href[0] != '#' || href[1] != 'a' {
		return -1
	}
	return int(href[2] - '1')
}
func anchorFalse() *bool { v := false; return &v }
