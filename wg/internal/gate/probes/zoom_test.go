//go:build gateprobe

package probes

// §6A 运行时 DPI 缩放探针：连续缩放（拖动滑块语义）下的帧成本。
// 页面取 ~100 节点混合内容（文本/色块/分隔线），逐档 SetZoom + FrameOnce，
// 统计切换帧与连续拖动序列的耗时；阈值按开发机实测留余量。

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type zoomProbePage struct {
	ui.Base
}

func (p *zoomProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 4)
	col.SetWidth(1000)
	for i := 0; i < 40; i++ {
		row := scene.Flex(scene.Horizontal, 8)
		row.SetCrossAlign(scene.CrossCenter)
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(uint8(40+i*5), 120, 200))})
		box.SetSize2(24, 16)
		row.Add(box)
		row.Add((&widgets.Label{Text: fmt.Sprintf("缩放探针行 %02d：连续拖动下每帧整树重排+整屏重绘", i + 1)}).Build(ctx))
		col.Add(row)
		if i%8 == 7 {
			col.Add((&widgets.Divider{}).Build(ctx))
		}
	}
	return col
}

// TestProbeZoomSwitch 是 §6A 运行时缩放探针：
//   - 档位切换帧（1→1.5→1）best-of-3；
//   - 连续拖动序列 30 步（1.00→1.50 渐变）逐帧 P95。
func TestProbeZoomSwitch(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	begin := time.Now()
	c.MountWidget(&zoomProbePage{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 250*time.Millisecond {
		t.Fatalf("缩放探针页挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ { // 预热（字体/掩版/缓存）
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	// 档位切换帧：清缓存 + 整树重建 + 整屏重绘（最重路径）。
	var switchBest time.Duration
	var switchAll []time.Duration
	for i := 0; i < 3; i++ {
		beginS := time.Now()
		c.SetZoom(1.5)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginS)
		switchAll = append(switchAll, d)
		if switchBest == 0 || d < switchBest {
			switchBest = d
		}
		beginS = time.Now()
		c.SetZoom(1)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d = time.Since(beginS)
		switchAll = append(switchAll, d)
		if d < switchBest {
			switchBest = d
		}
	}
	if switchBest > 60*time.Millisecond {
		t.Fatalf("缩放档位切换帧 best=%v（%v），阈值 60ms", switchBest, switchAll)
	}

	// 连续拖动：30 步 1.00→1.50（模拟滑块 OnChange 每步一帧）。
	drag := make([]time.Duration, 0, 30)
	for i := 0; i < 30; i++ {
		s := float32(1) + float32(i)*0.5/29
		beginD := time.Now()
		c.SetZoom(s)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		drag = append(drag, time.Since(beginD))
	}
	p95 := frame.Percentile(drag, 95)
	if p95 > 40*time.Millisecond {
		t.Fatalf("连续缩放 30 步 P95=%v，阈值 40ms", p95)
	}
	// 语义自校验：最终缩放生效，且回 1 后无残留（Zoom 读数）。
	if got := c.Zoom(); got < 1.49 || got > 1.51 {
		t.Fatalf("拖动后 Zoom=%v，期望 ≈1.5", got)
	}
	c.SetZoom(1)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := c.Zoom(); got != 1 {
		t.Fatalf("回位后 Zoom=%v，应为 1", got)
	}

	// 主题切换帧成本（app 工具条 theme-mode 同路径：SetTheme 整树重排
	// + 重录 + 整屏重绘），与缩放档位切换同档阈值。
	light, dark := theme.Default(), theme.Dark()
	var themeBest time.Duration
	var themeAll []time.Duration
	for i := 0; i < 3; i++ {
		beginT := time.Now()
		c.SetTheme(dark)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginT)
		themeAll = append(themeAll, d)
		if themeBest == 0 || d < themeBest {
			themeBest = d
		}
		beginT = time.Now()
		c.SetTheme(light)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d = time.Since(beginT)
		themeAll = append(themeAll, d)
		if d < themeBest {
			themeBest = d
		}
	}
	if themeBest > 60*time.Millisecond {
		t.Fatalf("主题切换帧 best=%v（%v），阈值 60ms", themeBest, themeAll)
	}
	t.Logf("zoomProbe@%dx%d: mount=%v switchBest=%v switchAll=%v drag30P95=%v themeBest=%v themeAll=%v",
		vw, vh, mountCost, switchBest, switchAll, p95, themeBest, themeAll)
}
