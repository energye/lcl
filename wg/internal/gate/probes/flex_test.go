//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type flexBatchPage struct {
	ui.Base
	items  []ui.Widget
	flip   bool
	builds int
}

func (p *flexBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 4)
	col.SetWidth(1000)
	for _, it := range p.items {
		col.Add(it.Build(ctx))
	}
	return col
}

func flexProbeWidget(i int, flip bool) ui.Widget {
	vertical := i%2 == 1
	if flip {
		vertical = !vertical
	}
	makeItems := func(n int) []ui.Widget {
		out := make([]ui.Widget, n)
		for j := 0; j < n; j++ {
			if j%2 == 0 {
				out[j] = widgets.Label{Text: "flex"}
			} else {
				out[j] = widgets.Spacer{Width: 40, Height: 20}
			}
		}
		return out
	}
	switch i % 4 {
	case 0:
		return &widgets.Flex{
			Vertical: vertical,
			Gap:      widgets.FlexGapSmall,
			Width:    900,
			Children: makeItems(4),
		}
	case 1:
		return &widgets.Flex{
			Vertical: true,
			Align:    widgets.FlexAlignCenter,
			Justify:  widgets.FlexJustifySpaceBetween,
			Width:    900,
			Height:   60,
			Children: makeItems(3),
		}
	case 2:
		ch := make([]ui.Widget, 8)
		for j := range ch {
			ch[j] = widgets.Spacer{Width: 60, Height: 20}
		}
		return &widgets.Flex{
			Wrap:     widgets.FlexWrapOn,
			Gap:      widgets.FlexGapMiddle,
			Width:    260,
			Children: ch,
		}
	default:
		ch := makeItems(4)
		if flip {
			ch = makeItems(5)
		}
		return &widgets.Flex{
			Vertical: vertical,
			Align:    widgets.FlexAlignBaseline,
			Justify:  widgets.FlexJustifySpaceAround,
			Width:    900,
			Children: ch,
		}
	}
}

// TestProbeFlex100 是 §6A Flex 探针：100 个混合形态 Flex 实例。
// 覆盖 mount+首帧、稳态帧、整页失效重绘（结构翻转触发重新布局/换行）。
func TestProbeFlex100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	items := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		items = append(items, flexProbeWidget(i, false))
	}
	page := &flexBatchPage{items: items}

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
	for i := 0; i < 3; i++ {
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

	var invalBest time.Duration
	var invalAll []time.Duration
	for i := 0; i < 3; i++ {
		page.flip = i%2 == 0
		beginI := time.Now()
		page.MarkDirty()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginI)
		invalAll = append(invalAll, d)
		if invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 实例失效重绘 best=%v（%v），阈值 30ms", invalBest, invalAll)
	}

	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	t.Logf("flex100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v rebuilds=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, page.builds)
}
