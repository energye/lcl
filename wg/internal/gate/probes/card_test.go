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

// cardBatchPage 是 100 张混合形态卡片（描边/无边框/actions/封面）。
// 嵌 ui.Base：深层 Card 的 MarkDirty 经 InvalidateRoot 置根脏。
type cardBatchPage struct {
	ui.Base
	cards  []ui.Widget
	builds int
}

func (p *cardBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	for _, c := range p.cards {
		col.Add(c.Build(ctx))
	}
	return col
}

// TestProbeCard100 是 §6A Card 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、单实例失效重绘。
func TestProbeCard100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	cards := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		var card *widgets.Card
		switch i % 4 {
		case 0:
			card = widgets.NewCard(&widgets.Label{Text: "正文"})
			card.Title = &widgets.Label{Text: "标题"}
		case 1:
			card = widgets.NewCard(&widgets.Label{Text: "正文"})
			card.Title = &widgets.Label{Text: "标题"}
			card.Actions = []ui.Widget{
				&widgets.Label{Text: "收藏"}, &widgets.Label{Text: "编辑"}, &widgets.Label{Text: "分享"},
			}
		case 2:
			card = widgets.NewCard(&widgets.Label{Text: "正文"})
			card.Title = &widgets.Label{Text: "标题"}
			card.Cover = cardCoverProbe{}
		default:
			card = widgets.NewCard(&widgets.Label{Text: "正文"})
			card.Title = &widgets.Label{Text: "标题"}
			card.Elevated = true
		}
		cards = append(cards, card)
	}
	page := &cardBatchPage{cards: cards}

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

	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	t.Logf("card100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v rebuilds=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, page.builds)
}

// cardCoverProbe 是自然高 60、宽自适应的封面内容。
type cardCoverProbe struct{ ui.Base }

func (cardCoverProbe) Build(ctx *ui.BuildContext) *scene.Node {
	return scene.Flex(scene.Horizontal, 0).SetHeight(60)
}
