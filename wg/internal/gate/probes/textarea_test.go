//go:build gateprobe

package probes

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/widgets"
)

// textAreaDoc 造 n 行满宽文档（每行唯一、宽近满屏：既压行数也压每行
// shaping；TextArea 不折行，超宽部分视口裁剪）。
func textAreaDoc(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "第 %05d 行 %s\n", i+1,
			strings.Repeat("虚拟化布局abcdef中文混排;", 10))
	}
	return sb.String()
}

// TestProbeTextArea10k 是**满屏（最大化窗口尺度）**的 §6A 输入/滚动探针：
// 1900×1000 视口 × 10000 行满宽文档，验证挂载、稳态逐键、稳态滚动、
// 中段跳转键入、全选、IME 组合更新的帧延迟，以及"只布局视口行"有界。
func TestProbeTextArea10k(t *testing.T) {
	const vw, vh = 1900, 1000
	c := wg.NewHeadless(wg.DefaultOptions())
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	// 与 examples/textarea 满屏演示同尺寸（视口 - 24 边距 - 标签行 28）。
	ta := &widgets.TextArea{Value: textAreaDoc(10000), Width: vw - 24, Height: vh - 24 - 28}
	c.MountWidget(ta)

	begin := time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 250*time.Millisecond {
		t.Fatalf("满屏万行挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ { // 字体/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	type frameStat struct {
		samples   []time.Duration
		maxDamage float32
	}
	newStat := &frameStat{}
	frames := func(s *frameStat, n int, inject func(i int)) {
		for i := 0; i < n; i++ {
			inject(i)
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			s.samples = append(s.samples, st.FrameDuration)
			if st.DamageArea > s.maxDamage {
				s.maxDamage = st.DamageArea
			}
			clk.Advance()
		}
	}
	sum := func(s *frameStat) time.Duration {
		var t time.Duration
		for _, d := range s.samples {
			t += d
		}
		return t
	}

	// 点击聚焦（中部）。
	pt := geom.Pt(600, 400)
	t0 := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Buttons: input.ButtonLeft, ClickCount: 1, Pos: pt, PosRoot: pt, Time: t0})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: pt, PosRoot: pt, Time: t0.Add(10 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()

	// 1) 稳态逐键（预热 20 字后测 60 字）。
	frames(newStat, 20, func(int) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "w", Time: time.Now()})
	})
	key := &frameStat{}
	frames(key, 60, func(int) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "z", Time: time.Now()})
	})
	keyP95 := frame.Percentile(key.samples, 95)
	keyAvg := sum(key) / time.Duration(len(key.samples))
	keyMax := frame.Percentile(key.samples, 100)
	if keyP95 > 16*time.Millisecond {
		t.Fatalf("满屏逐键 P95=%v（avg=%v max=%v），阈值 16ms", keyP95, keyAvg, keyMax)
	}

	// 2) 稳态滚动（单向预热 200 步，采样带内交替方向）。
	frames(newStat, 200, func(int) {
		c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 60), Time: time.Now()})
	})
	wheel := &frameStat{}
	frames(wheel, 40, func(i int) {
		dir := float32(1)
		if i >= 20 {
			dir = -1
		}
		c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dir*60), Time: time.Now()})
	})
	wheelP95 := frame.Percentile(wheel.samples, 95)
	if wheelP95 > 16*time.Millisecond {
		t.Fatalf("满屏滚动 P95=%v，阈值 16ms", wheelP95)
	}

	// 3) 中段跳转键入（5000 行处）。
	e := ta.Editor()
	e.SetSelection(input.RangeAt(e.LineStart(5000)))
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	frames(newStat, 10, func(int) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "q", Time: time.Now()})
	})
	jump := &frameStat{}
	frames(jump, 30, func(int) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "j", Time: time.Now()})
	})
	jumpP95 := frame.Percentile(jump.samples, 95)
	if jumpP95 > 16*time.Millisecond {
		t.Fatalf("中段跳转后键入 P95=%v，阈值 16ms", jumpP95)
	}

	// 4) 全选（跨 1 万行选区的高亮采样帧）。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl, Time: time.Now()})
	selSt, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	// 全选=可见行整体重高亮的一次性帧（成熟编辑器同样整视口重绘）；
	// 实测 36–48ms，阈值 60ms 留抖动余量，并作为"选区图层化"后续优化项登记。
	if selSt.FrameDuration > 60*time.Millisecond {
		t.Fatalf("全选帧 %v，阈值 60ms（一次性）", selSt.FrameDuration)
	}

	// 5) IME 组合更新（模拟 TIP 逐键写组合串，与真实后端同一编辑器回调）。
	comp := &frameStat{}
	ins := []string{"n", "ni", "nihao"}
	frames(comp, 3, func(i int) {
		p := e.FocusPosition()
		e.SetComposingRegion(p, p, ins[i])
	})
	e.CommitComposingWith("你哈")
	composeP95 := frame.Percentile(comp.samples, 95)
	if composeP95 > 16*time.Millisecond {
		t.Fatalf("IME 组合帧 P95=%v，阈值 16ms", composeP95)
	}

	// 6) 只布局视口行：行池有界（≈47 可见行 + 2 预取）。
	pool := ta.CachedLines()
	if pool > 700 {
		t.Fatalf("满屏视口行池 %d 超过 700（虚拟化失效）", pool)
	}
	if got := e.LineCount(); got != 10001 {
		t.Fatalf("行数 %d", got)
	}
	c.Close()
	t.Logf("textarea10k@%dx%d: mount=%v keyAvg=%v keyP95=%v keyMax=%v wheelP95=%v jumpP95=%v sel=%v composeP95=%v pool=%d",
		vw, vh, mountCost, keyAvg, keyP95, keyMax, wheelP95, jumpP95, selSt.FrameDuration, composeP95, pool)
}
