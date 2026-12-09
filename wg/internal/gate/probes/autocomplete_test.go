//go:build gateprobe

package probes

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// acBatchPage 是 100 个 AutoComplete 的竖向页（§6A 批量场景）。
type acBatchPage struct{ acs []*widgets.AutoComplete }

func (p *acBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 4)
	for _, a := range p.acs {
		col.Add(a.Build(ctx))
	}
	return col
}

// TestProbeAutoComplete100 是 §6A AutoComplete 探针：
// 100 实例挂载首帧、稳态空闲帧、键入到浮层列表重绘单帧（稳态 P95 ≤16ms/键），
// 以及首实例 1000 项过滤重建（N≤1000 口径稳态 P95 ≤16ms）。
//
// 场景口径：文档页真实语境（Scroll 内 100 实例；首实例 1000 项）。
// 裸页键入帧含引擎既有的整屏重绘路径（纯 Input 同口径 ~10ms，与组件无关），
// 1000 项开层为一次性全量构建（虚拟滚动未实现，如实标注），单独记录不设
// 逐键预算。
func TestProbeAutoComplete100(t *testing.T) {
	const vw, vh = 1000, 800
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	mkOpts := func(n int, prefix string) []widgets.AutoCompleteOption {
		out := make([]widgets.AutoCompleteOption, n)
		for i := range out {
			v := fmt.Sprintf("%s%04d", prefix, i)
			out[i] = widgets.AutoCompleteOption{Label: v, Value: v}
		}
		return out
	}
	acs := make([]*widgets.AutoComplete, 100)
	for i := range acs {
		acs[i] = widgets.NewAutoComplete(nil)
		acs[i].Options = mkOpts(50, fmt.Sprintf("选项%03d-", i))
		acs[i].Width = 240
		acs[i].Placeholder = "输入过滤"
		acs[i].FilterOption = widgets.AutoCompleteFilterContains
	}
	big := acs[0]
	big.Options = mkOpts(1000, "Item ")
	big.Placeholder = "输入过滤 1000"

	page := &acBatchPage{acs: acs}
	sc := &widgets.Scroll{Axis: scene.Vertical, Width: vw - 80, Height: vh - 80, Child: page}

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

	// 稳态空闲帧（无请求时应近乎零成本）。
	steady := make([]time.Duration, 0, 30)
	for i := 0; i < 30; i++ {
		start := time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		steady = append(steady, time.Since(start))
		clk.Advance()
	}
	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 5*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 5ms", p95Steady)
	}

	pt := big.Node().BoundsInRoot().Center()
	begin = time.Now()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: now.Add(16 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	openCost := time.Since(begin)
	clk.Advance()
	if !big.IsOpen() {
		t.Fatal("点击未开层")
	}
	typeKey := func(ch rune) time.Duration {
		start := time.Now()
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: string(ch), Time: time.Now()})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		return time.Since(start)
	}
	// 键入长词收窄（冷缓存热身），随后连续退格让候选逐键增长（1→10→100→
	// 1000 行重建，最坏过滤重绘方向）。3 轮取 P95 最优窗：瞬时 OS 调度
	// 停顿只污染个别窗，系统性回归三轮同时超预算（best-of-N 同口径）。
	for _, ch := range "Item 0001" {
		typeKey(ch)
	}
	if got := len(big.Items()); got != 1 {
		t.Fatalf("过滤应收敛到 1 项，实际 %d", got)
	}
	var p95Keys time.Duration
	for round := 0; round < 3; round++ {
		if round > 0 {
			// 复位输入（上一轮退格残留 2 字符）：退空后重打长词，
			// 让每轮从"过滤=1 项"同一初态开始。
			for i := 0; i < 12; i++ {
				c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace, Time: time.Now()})
				if _, err := c.FrameOnce(); err != nil {
					t.Fatal(err)
				}
				clk.Advance()
			}
			for _, ch := range "Item 0001" {
				typeKey(ch)
			}
			if got := len(big.Items()); got != 1 {
				t.Fatalf("第 %d 轮复位过滤应收敛到 1 项，实际 %d", round, got)
			}
		}
		keys := make([]time.Duration, 0, 7)
		for i := 0; i < 7; i++ {
			start := time.Now()
			c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace, Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			keys = append(keys, time.Since(start))
			clk.Advance()
		}
		if p := frame.Percentile(keys, 95); round == 0 || p < p95Keys {
			p95Keys = p
		}
	}
	if p95Keys > 16*time.Millisecond {
		t.Fatalf("键入到列表重绘 P95=%v（best-of-3 窗），阈值 16ms", p95Keys)
	}
	if got := len(big.Items()); got != 1000 {
		t.Fatalf("退格后候选应回到 1000 项，实际 %d", got)
	}

	t.Logf("autocomplete100@%dx%d: mount=%v open1000=%v p95steady=%v p95keys=%v itemsAfter=%d",
		vw, vh, mountCost, openCost, p95Steady, p95Keys, len(big.Items()))
}
