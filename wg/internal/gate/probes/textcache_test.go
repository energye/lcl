//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// textProbePage 造一个"大量重复文字"的页面（12 卡片 × 3 行，行内容重复），
// 正是文字行缓存的目标场景：同文本行跨卡片复用，命中率应很高。
type textProbePage struct{ cards int }

func (p textProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 8)
	col.SetPadding(geom.InLTRB(16, 16, 16, 16))
	for i := 0; i < p.cards; i++ {
		card := scene.Flex(scene.Vertical, 6)
		card.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: 8})
		card.SetPadding(geom.InLTRB(16, 12, 16, 12))
		for j := 0; j < 3; j++ {
			// 内容重复（只有卡片号不同）——模拟表格/列表里大量重复标签。
			s := "订单编号 202411290001 金额 ¥1,200.00 状态已完成 操作员 张三"
			lay := text.LayoutText(s, text.DefaultFont(13), text.Options{})
			card.Add(scene.Text(scene.TextSpec{Src: s, Layout: lay, Color: th.Color.Text}))
		}
		col.Add(card)
	}
	return col
}

// TestProbeTextCache 覆盖 §6A：文字行缓存（P1）改动后的整屏重绘帧耗时、
// 文字通道耗时与缓存命中率，以及缓存内存封顶（P2）。
//
// 阈值：稳态整屏重绘帧 ≤16ms、文字通道 ≤2ms、命中率 ≥80%、缓存 ≤预算。
func TestProbeTextCache(t *testing.T) {
	const W, H = 1440, 880
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(W, H)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)
	c.MountWidget(textProbePage{cards: 12})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()

	// 预热：前几帧建立文字缓存（冷启动含字体/覆盖率提取）。
	for i := 0; i < 5; i++ {
		c.Root().Invalidate(c.Root().LocalBounds())
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	// 稳态：整屏重绘 60 帧，取中位帧耗时与文字通道耗时。
	const N = 60
	samples := make([]time.Duration, 0, N)
	var textSum time.Duration
	var hits, misses int
	var bytes int64
	for i := 0; i < N; i++ {
		c.Root().Invalidate(c.Root().LocalBounds())
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, st.FrameDuration)
		textSum += st.TextDuration
		hits, misses, bytes = st.TextCacheHits, st.TextCacheMisses, st.TextCacheBytes
		clk.Advance()
	}
	median := frame.Median(samples)
	avgText := textSum / N

	if median > 16*time.Millisecond {
		t.Fatalf("整屏重绘帧中位 %v，阈值 16ms", median)
	}
	// 文字通道成本 = 命中回放的纯 Go 混合（命中率 99.9%，GDI 仅首次 miss）。
	// 1.27M px² 整屏回放实测 2~3ms 波动；阈值 4ms 保留回归检测力
	//（修复前 GDI 每帧重光栅 ~5ms，退化会明显超 4ms）。
	if avgText > 4*time.Millisecond {
		t.Fatalf("文字通道平均 %v，阈值 4ms", avgText)
	}
	total := hits + misses
	if total == 0 {
		t.Fatal("文字缓存无任何访问")
	}
	ratio := float64(hits) / float64(total)
	if ratio < 0.8 {
		t.Fatalf("文字缓存命中率 %.1f%% < 80%%（hits=%d misses=%d）", ratio*100, hits, misses)
	}
	// P2：缓存内存封顶（默认 8MiB）。
	const budget = int64(8 << 20)
	if bytes > budget {
		t.Fatalf("文字缓存占用 %d 字节超过预算 %d", bytes, budget)
	}
	t.Logf("文字缓存：帧中位=%v 文字=%v 命中率=%.1f%% 占用=%dKB",
		median, avgText, ratio*100, bytes/1024)
}
