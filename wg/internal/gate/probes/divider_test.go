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

// dividerBatchPage 是 100 个混合形态分隔线（裸线/带文字/plain/竖线/
// 虚线/点线）。嵌 ui.Base：深层 MarkDirty 经 InvalidateRoot 置根脏。
type dividerBatchPage struct {
	ui.Base
	items  []ui.Widget
	builds int
}

func (p *dividerBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	col.SetWidth(900)
	for _, it := range p.items {
		col.Add(it.Build(ctx))
	}
	return col
}

// TestProbeDivider100 是 §6A Divider 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、整页失效重绘（CustomPaint 描边 + 文本排版）。
func TestProbeDivider100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	items := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		switch i % 5 {
		case 0:
			items = append(items, &widgets.Divider{})
		case 1:
			d := &widgets.Divider{Text: "分组标题"}
			if i%2 == 0 {
				d.Orientation = widgets.DividerOrientationStart
			}
			items = append(items, d)
		case 2:
			items = append(items, &widgets.Divider{Text: "正文标题", Plain: true})
		case 3:
			items = append(items, &widgets.Divider{Variant: widgets.DividerVariantDashed})
		default:
			m := widgets.Divider{Vertical: true}
			row := &widgets.Row{Gap: 0, CrossAlign: scene.CrossCenter, Children: []ui.Widget{
				&widgets.Label{Text: "文本"}, &m, &widgets.Label{Text: "链接"},
			}}
			items = append(items, row)
		}
	}
	page := &dividerBatchPage{items: items}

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

	var invalBest time.Duration
	var invalAll []time.Duration
	for i := 0; i < 3; i++ {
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
	t.Logf("divider100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v rebuilds=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, page.builds)
}
