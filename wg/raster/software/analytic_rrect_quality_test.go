package software

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// TestAnalyticRRectCornerCoverage 锁定圆角弧近水平处的像素面积覆盖率：
// 行中心左右边界近似会把圆角底行画成"整块直边"（按钮投影右下角出现
// 过长横线）；逐像素与 64×64 子采样 oracle 对比，底行弧线必须是平滑
// 衰减的部分覆盖。
func TestAnalyticRRectCornerCoverage(t *testing.T) {
	rect := geom.RectXYWH(20.3, 20.6, 60, 40)
	const radius = float32(8)
	rec := render.NewRecorder(nil)
	rec.FillPath(render.NewPath().AddRRect(rect, radius), render.Fill(geom.RGBA(22, 119, 255)))
	b := drawDL(t, 1, 120, rec)

	radii := [4]float32{radius, radius, radius, radius}
	const n = 64
	maxDiff := 0.0
	partialBottom := 0
	x0 := int(rect.Max.X-radius) - 1
	x1 := int(rect.Max.X) + 2
	y0 := int(rect.Max.Y-radius) - 1
	y1 := int(rect.Max.Y) + 2
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			hits := 0
			for j := 0; j < n; j++ {
				sy := float32(y) + (float32(j)+0.5)/n
				for i := 0; i < n; i++ {
					sx := float32(x) + (float32(i)+0.5)/n
					if rrectDist(rect, radii, sx, sy) <= 0 {
						hits++
					}
				}
			}
			ref := float64(hits) / (n * n)
			got := float64(b.Row(y)[x]>>24) / 255
			d := got - ref
			if d < 0 {
				d = -d
			}
			if d > maxDiff {
				maxDiff = d
			}
			if y == int(rect.Max.Y) && got > 0.05 && got < 0.95 {
				partialBottom++
			}
		}
	}
	if maxDiff > 0.06 {
		t.Fatalf("圆角区域覆盖率与面积 oracle 最大偏差 %.3f（应 ≤0.06）", maxDiff)
	}
	if partialBottom < 4 {
		t.Fatalf("圆角底行部分覆盖像素数=%d，弧线被画成直边/台阶", partialBottom)
	}
}
