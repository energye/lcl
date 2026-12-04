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
	"github.com/energye/lcl/wg/scene"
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
	// 实测 31–92ms（含负载调度噪声），阈值 100ms；作为"选区图层化"后续优化项登记。
	if selSt.FrameDuration > 100*time.Millisecond {
		t.Fatalf("全选帧 %v，阈值 100ms（一次性）", selSt.FrameDuration)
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

	// 6) 长行场景（每行约 4000 字 × 600 行）：滚轮与拖滑块大步跳的帧预算。
	//    超宽行只排版可视前缀；大位移放弃 blit、整视口一次重画。
	longWheelP95, longDragP95, longFastMax := time.Duration(0), time.Duration(0), time.Duration(0)
	{
		c2 := wg.NewHeadless(wg.DefaultOptions())
		c2.Resize(vw, vh)
		c2.SetClock(frame.NewManualClock(0, frame.DefaultStep))
		var lb strings.Builder
		unit := "长行内容abcdef中文;"
		body := strings.Repeat(unit, 4000/len([]rune(unit)))
		for i := 0; i < 600; i++ {
			fmt.Fprintf(&lb, "%05d:", i+1)
			lb.WriteString(body)
			lb.WriteByte('\n')
		}
		ta2 := &widgets.TextArea{Value: lb.String(), Width: vw - 24, Height: vh - 52}
		c2.MountWidget(ta2)
		for i := 0; i < 3; i++ {
			if _, err := c2.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		pt2 := geom.Pt(vw/2, vh/2)
		lw := &frameStat{}
		for i := 0; i < 20; i++ {
			c2.PushEvent(&input.WheelEvent{Pos: pt2, Delta: geom.Pt(0, 60), Time: time.Now()})
			st, err := c2.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			lw.samples = append(lw.samples, st.FrameDuration)
			clk.Advance()
		}
		longWheelP95 = frame.Percentile(lw.samples, 95)
		if longWheelP95 > 16*time.Millisecond {
			t.Fatalf("长行滚轮 P95=%v，阈值 16ms", longWheelP95)
		}
		var track, thumb *scene.Node
		c2.Scene().Walk(func(n *scene.Node) bool {
			switch n.HitSpec().Label {
			case "scrollbar":
				track = n
			case "scrollbar-thumb":
				thumb = n
			}
			return true
		})
		if track == nil || thumb == nil {
			t.Fatal("长行场景无滚动条")
		}
		tb, hb := track.BoundsInRoot(), thumb.BoundsInRoot()
		span := tb.H() - hb.H()
		start := geom.Pt(hb.Center().X, hb.Center().Y)
		c2.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Buttons: input.ButtonLeft, Pos: start, PosRoot: start, Time: time.Now()})
		// 慢速连续拖（≈6 行/事件，真实拖拽节奏）；
		ld := &frameStat{}
		for k := 1; k <= 96; k++ {
			p := geom.Pt(start.X, tb.Min.Y+2+span*float32(k)/96)
			c2.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
				Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: time.Now()})
			st, err := c2.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			ld.samples = append(ld.samples, st.FrameDuration)
			clk.Advance()
		}
		longDragP95 = frame.Percentile(ld.samples, 95)
		// 慢拖典型 8–13ms；负载噪声下偶发 16–18ms，按 20ms 交互阈值把关。
		if longDragP95 > 20*time.Millisecond {
			t.Fatalf("长行慢速拖滑块 P95=%v，阈值 20ms", longDragP95)
		}
		// 极速甩滑块（每次事件 ≥ 一屏）：整视口重画是一次性大帧（与全选
		// 同级的边界，实测 20–55ms 含调度噪声），只按边界值把关。
		fast := &frameStat{}
		for k := 1; k <= 4; k++ {
			p := geom.Pt(start.X, tb.Max.Y-2-span*float32(k)/4)
			c2.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
				Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: time.Now()})
			st, err := c2.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			fast.samples = append(fast.samples, st.FrameDuration)
			clk.Advance()
		}
		fastMax := frame.Percentile(fast.samples, 100)
		if fastMax > 150*time.Millisecond {
			t.Fatalf("长行甩滑块最大帧 %v，阈值 150ms（一次性）", fastMax)
		}
		c2.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Pos: start, PosRoot: start, Time: time.Now()})
		longFastMax = fastMax
		c2.Close()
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
	t.Logf("textarea10k@%dx%d: mount=%v keyAvg=%v keyP95=%v keyMax=%v wheelP95=%v jumpP95=%v sel=%v composeP95=%v pool=%d longWheelP95=%v longDragP95=%v longFastMax=%v",
		vw, vh, mountCost, keyAvg, keyP95, keyMax, wheelP95, jumpP95, selSt.FrameDuration, composeP95, pool, longWheelP95, longDragP95, longFastMax)
}
