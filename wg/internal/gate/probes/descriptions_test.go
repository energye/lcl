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

// descBatchPage 是 100 个混合形态描述列表（plain/bordered/vertical/
// small/span 跨列/多行内容）。嵌 ui.Base：深层 MarkDirty 经 InvalidateRoot
// 置根脏。
type descBatchPage struct {
	ui.Base
	descs  []ui.Widget
	builds int
}

func (p *descBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	for _, d := range p.descs {
		col.Add(d.Build(ctx))
	}
	return col
}

// TestProbeDescriptions100 是 §6A Descriptions 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、整页失效重绘（网格求解 + 文本排版预算）。
func TestProbeDescriptions100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	descs := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		items := []widgets.DescriptionItem{
			{Label: "用户名", Content: "张三"},
			{Label: "电话", Content: "13800000000"},
			{Label: "城市", Content: "杭州"},
			{Label: "备注", Content: "跨列内容", Span: 2},
		}
		switch i % 4 {
		case 0:
			d := widgets.NewDescriptions(items)
			d.Width = 520
			d.Columns = 2
			descs = append(descs, d)
		case 1:
			d := widgets.NewDescriptions(items)
			d.Width = 520
			d.Columns = 2
			d.Bordered = true
			d.Title = "详情"
			descs = append(descs, d)
		case 2:
			d := widgets.NewDescriptions(items)
			d.Width = 520
			d.Columns = 2
			d.Vertical = true
			descs = append(descs, d)
		default:
			d := widgets.NewDescriptions(items)
			d.Width = 520
			d.Columns = 3
			d.Bordered = true
			d.Size = widgets.DescSizeSmall
			descs = append(descs, d)
		}
	}
	page := &descBatchPage{descs: descs}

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

	// 失效重绘：整页重建（网格求解每实例一次）。best-of-3 错峰口径。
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
	t.Logf("descriptions100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v rebuilds=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, page.builds)
}
