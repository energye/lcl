//go:build gateprobe

package probes

// §6A 圆形描边质量探针：100 个粗描边圆环批量场景——首帧/失效重绘/稳态帧
// 成本必须达标（圆/圆弧现走解析 SDF 覆盖率路径，回退展平管线为兜底）。
// 几何品质由 raster/software 的 TestStrokeCircleSagitta（回退管线弦高）
// 与 TestAnalyticCircleQuality（解析 SDF 面积反解）断言。

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// circleProbePage 是 100 个描边圆环（粗线宽，覆盖"环多边形化"路径）。
type circleProbePage struct {
	ui.Base
	builds int
}

func (p *circleProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 6)
	col.SetWidth(1100)
	for row := 0; row < 10; row++ {
		r := scene.Flex(scene.Horizontal, 6)
		for i := 0; i < 10; i++ {
			n := i
			rr := float32(16 + (row+n)%5*6) // 16..40 半径抖动
			w := float32(4 + (row+n)%3*2)   // 4/6/8 线宽
			ring := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
				c := geom.Pt(sz.W/2, sz.H/2)
				path := render.NewPath().AddCircle(c.X, c.Y, rr)
				cv.StrokePath(path, render.Stroke(geom.RGBA(22, 119, 255), w))
				arc := render.NewPath().AddArc(geom.RectXYWH(c.X-rr+8, c.Y-rr+8, (rr-8)*2, (rr-8)*2), 0.4, 4.6)
				cv.StrokePath(arc, render.Stroke(geom.RGBA(250, 173, 20), w*0.75))
			})
			ring.SetSize2(rr*2+4, rr*2+4)
			r.Add(ring)
		}
		col.Add(r)
	}
	return col
}

// TestProbeCircleStroke100 是 §6A 圆形描边探针：100 圆环批量。
func TestProbeCircleStroke100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	page := &circleProbePage{}
	begin := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 250*time.Millisecond {
		t.Fatalf("100 圆环挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ { // 预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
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
		t.Fatalf("100 圆环失效重绘 best=%v（%v），阈值 30ms", invalBest, invalAll)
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
	p95 := frame.Percentile(steady, 95)
	if p95 > 16*time.Millisecond {
		t.Fatalf("100 圆环稳态帧 P95=%v，阈值 16ms", p95)
	}
	t.Logf("circle100@%dx%d: mount=%v invalBest=%v invalAll=%v steadyP95=%v rebuilds=%d",
		vw, vh, mountCost, invalBest, invalAll, p95, page.builds)
}
