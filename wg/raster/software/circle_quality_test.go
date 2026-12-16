package software

// 圆形描边质量 oracle：描边路径的展平品质必须与填充同口径——折线对真圆
// 的弦高（sagitta）最大偏差 ≤0.35 设备像素，且不随线宽放宽（旧实现
// tol=0.25+w/8、simplify 按 hw/8，粗环呈多边形——用户真窗报障
// "圆像多条短线拼接、内沿锯齿"）。
//
// 测试直接消费实现口径（strokeFlattenTolerance），实现回退放宽容差时
// 本测试必红；同时打印旧口径对照数值（progress 记录用）。

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// circleSagitta 返回折线各弦中点相对真圆的最大弦高偏差（设备 px）。
func circleSagitta(pts []geom.Point, cx, cy, r float32) float32 {
	maxDev := float32(0)
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		mx, my := (a.X+b.X)*0.5, (a.Y+b.Y)*0.5
		d := float32(math.Hypot(float64(mx-cx), float64(my-cy)))
		if dev := r - d; dev > maxDev {
			maxDev = dev
		}
	}
	return maxDev
}

// flattenCircle 按给定局部容差展平整圆，返回点串。
func flattenCircle(r, tol float32) []geom.Point {
	p := render.NewPath().AddOval(geom.RectXYWH(300-r, 300-r, 2*r, 2*r))
	var pts []geom.Point
	for _, pl := range p.Flatten(tol, nil) {
		pts = append(pts, pl.Pts...)
	}
	return pts
}

// TestStrokeCircleSagitta 锁定描边圆环的展平弦高 ≤0.35px（与线宽无关）。
func TestStrokeCircleSagitta(t *testing.T) {
	b := New(Options{})
	cases := []struct{ r, w float32 }{
		{6, 1.2}, {6, 4}, {36, 6}, {36, 8}, {120, 8}, {120, 12},
	}
	for _, c := range cases {
		tol := b.strokeFlattenToleranceW(1, c.w) // S=1 设备容差（按线宽分档）
		pts := flattenCircle(c.r, tol)
		sag := circleSagitta(pts, 300, 300, c.r)
		chords := len(pts) - 1
		if sag > 0.35 {
			t.Fatalf("r=%v w=%v 弦高 %.3fpx > 0.35（弦数 %d，多边形化）", c.r, c.w, sag, chords)
		}
		// 旧口径对照（仅记录）：容差 0.25 + w/8。细线（<3px）必须与新口径
		// **完全一致**（逐位兼容契约：历史像素级 blit 等价门禁锁定其相位）。
		oldPts := flattenCircle(c.r, 0.25+c.w/8)
		oldSag := circleSagitta(oldPts, 300, 300, c.r)
		if c.w < 3 && (len(oldPts) != len(pts) || oldSag != sag) {
			t.Fatalf("r=%v w=%v 细线展平必须与历史口径逐位一致（chords %d vs %d, sag %.3f vs %.3f）",
				c.r, c.w, len(pts), len(oldPts), sag, oldSag)
		}
		t.Logf("r=%v w=%v chords=%d sagitta=%.3fpx（旧口径 chords=%d sagitta=%.2fpx）",
			c.r, c.w, chords, sag, len(oldPts)-1, oldSag)
	}
}
