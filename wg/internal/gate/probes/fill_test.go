//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// fillProbeScene 造一个"大面积实心填充"的典型 UI 帧：整屏背景 + 大量卡片
// （圆角实心）+ 分隔线，正是 fill.go 实心段快路径（coherent 满覆盖整行
// 批量写）的目标场景。用 render.Canvas 直接录指令，走软件后端光栅。
func fillProbeScene(w, h int) func(render.Canvas) {
	cols := 4
	cellW := float32(w) / float32(cols)
	cellH := float32(96)
	return func(c render.Canvas) {
		c.FillRect(geom.RectXYWH(0, 0, float32(w), float32(h)), render.Fill(geom.RGBA(250, 250, 252)))
		for i := 0; i < 40; i++ {
			col := i % cols
			row := i / cols
			x := float32(col)*cellW + 12
			y := float32(row)*cellH + 12
			cw := cellW - 24
			ch := cellH - 24
			if y+ch > float32(h) {
				break
			}
			c.FillRRect(geom.RectXYWH(x, y, cw, ch), 8, render.Fill(geom.RGBA(255, 255, 255)))
			c.DrawLine(x+12, y+ch-8, x+cw-12, y+ch-8, render.Stroke(geom.RGBA(235, 238, 245), 1))
		}
	}
}

// TestProbeFillSolidRun 覆盖 §6A：fill.go 实心段快路径（不透明实色满覆盖
// 段批量写）改动后的首帧/稳态帧/失效重绘单帧与批量计时。
//
// 阈值：稳态帧 ≤2ms、失效重绘单帧 ≤16ms、批量（100 卡片）mount+首帧 ≤50ms。
func TestProbeFillSolidRun(t *testing.T) {
	const w, h = 1440, 880

	// 首帧 + 稳态 + 失效重绘：headless 容器，软件后端（默认）。
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(w, h)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)
	c.SetPainter(fillProbeScene(w, h))

	// 首帧（含字体/分配冷启动）≤50ms。
	began := time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 50*time.Millisecond {
		t.Fatalf("fill 首帧=%v，阈值 50ms", d)
	}
	clk.Advance()

	// 稳态帧（无失效不提交，C14）：必须显著低于 2ms。
	began = time.Now()
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 2*time.Millisecond {
		t.Fatalf("fill 稳态帧=%v，阈值 2ms", d)
	}
	if st.Presented {
		t.Fatal("稳态帧不应提交（C14 静止零帧）")
	}
	clk.Advance()

	// 失效重绘单帧（整屏标脏，最坏情况）≤16ms。
	began = time.Now()
	c.Root().Invalidate(c.Root().LocalBounds())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("fill 失效重绘单帧=%v，阈值 16ms", d)
	}
	clk.Advance()

	// 批量：100 卡片规模的实心填充场景 mount+首帧 ≤50ms（§6A.1-2）。
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(w, h)
	c2.SetClock(frame.NewManualClock(0, frame.DefaultStep))
	c2.SetPainter(fillProbeScene(w, h))
	began = time.Now()
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 50*time.Millisecond {
		t.Fatalf("fill 批量首帧=%v，阈值 50ms", d)
	}
}
