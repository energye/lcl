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

// affixBatchPage 是 100 个 Affix 的长页：每个 40px 间隔 + 一个固钉。
type affixBatchPage struct{ affs []*widgets.Affix }

func (p *affixBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	for _, a := range p.affs {
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(600, 40))
		col.Add(a.Build(ctx))
	}
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(600, 1200))
	return col
}

// TestProbeAffix100 是 §6A Affix 探针：满屏 100 实例批量场景。
// 覆盖挂载/首帧、滚过全部阈值（100 个同时钉住）、底部稳态双向往返滚动
// （固定层结算 + 固定矩形补画 + 滚动 blit），并确认 blit 仍在生效。
func TestProbeAffix100(t *testing.T) {
	const vw, vh = 1900, 1000
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	top := float32(10)
	flips := 0
	affs := make([]*widgets.Affix, 100)
	for i := range affs {
		affs[i] = widgets.NewAffix(&widgets.Label{Text: "固钉"})
		affs[i].OffsetTop = &top
		affs[i].OnAffixChange = func(bool) { flips++ }
	}
	sc := &widgets.Scroll{Axis: scene.Vertical, Width: vw - 120, Height: vh - 160,
		Child: &affixBatchPage{affs: affs}}

	begin := time.Now()
	c.MountWidget(sc)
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

	pt := geom.Pt(200, 200)
	frameOnce := func() float32 {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		return st.DamageArea
	}
	// 滚到底：100 个全部钉在视口顶 +10（固定层最坏叠加场景）。
	prev := float32(-1)
	for i := 0; i < 120; i++ {
		c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 120), Time: time.Now()})
		frameOnce()
		if sc.Offset == prev {
			break
		}
		prev = sc.Offset
	}
	for i, a := range affs {
		if !a.Affixed() {
			t.Fatalf("滚到底后第 %d 个 Affix 未固定", i)
		}
	}
	// 从底部退一档，给稳态往返留空间；所有固钉仍深在阈值内
	// （退回 600 会把第 96 个推到边界上，造成每帧合法翻转、无法测 blit）。
	c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, -60), Time: time.Now()})
	frameOnce()
	for i, a := range affs {
		if !a.Affixed() {
			t.Fatalf("稳态窗口内第 %d 个 Affix 未固定", i)
		}
	}

	viewArea := float32(sc.Width * sc.Height)
	flipsBefore := flips
	samples := make([]time.Duration, 0, 60)
	minDamage := float32(-1)
	for i := 0; i < 60; i++ {
		dir := float32(1)
		if i%2 == 1 {
			dir = -1
		}
		c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dir*60), Time: time.Now()})
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		samples = append(samples, st.FrameDuration)
		if st.DamageArea > 0 && (minDamage < 0 || st.DamageArea < minDamage) {
			minDamage = st.DamageArea
		}
	}
	if flips != flipsBefore {
		t.Fatalf("稳态滚动期间发生 %d 次固定翻转（有实例卡在阈值边界）", flips-flipsBefore)
	}
	p95 := frame.Percentile(samples, 95)
	if p95 > 16*time.Millisecond {
		t.Fatalf("100 实例稳态滚动 P95=%v，阈值 16ms", p95)
	}
	// blit 仍须生效：至少一帧伤害远小于整视口（固定矩形只补画小区域）。
	if minDamage < 0 || minDamage > viewArea*0.5 {
		t.Fatalf("固定态滚动未走 blit：最小伤害面积 %v（视口 %v）", minDamage, viewArea)
	}
	t.Logf("affix100@%dx%d: mount=%v p95=%v minDamage=%v view=%v pinned=100",
		vw, vh, mountCost, p95, minDamage, viewArea)
}
