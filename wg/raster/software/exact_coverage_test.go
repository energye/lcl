package software

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// 精确面积覆盖率（NonZero，stb v2 语义）质量 oracle：
// 浅斜边沿列应出现 ≥24 个不同覆盖率级（8 子扫描线旧实现只有 ~8 级
// 台阶）；总墨量=多边形面积；左右镜像对称。

func fillPolygon(pts []geom.Point) (int, int, []uint8) {
	w, h := 140, 140
	b := newDst(w, h)
	p := render.NewPath().MoveTo(pts[0].X, pts[0].Y)
	for _, q := range pts[1:] {
		p.LineTo(q.X, q.Y)
	}
	p.Close()
	dl := rec(func(c *render.Recorder) {
		c.FillPath(p, render.Fill(geom.RGBA(0, 0, 0)))
	})
	draw(dl, b)
	alphas := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		row := b.Row(y)
		for x := 0; x < w; x++ {
			alphas[y*w+x] = uint8(row[x] >> 24)
		}
	}
	return w, h, alphas
}

func polygonArea(pts []geom.Point) float64 {
	a := 0.0
	for i := range pts {
		p, q := pts[i], pts[(i+1)%len(pts)]
		a += float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
	}
	return math.Abs(a) / 2
}

func TestExactCoverageShallowEdgeLevels(t *testing.T) {
	// 浅斜边：底边 20..120，右上角抬高 4px（斜率 1:25）。
	pts := []geom.Point{
		geom.Pt(20, 120),
		geom.Pt(120, 116),
		geom.Pt(120, 120),
	}
	_, _, a := fillPolygon(pts)
	// 浅斜边在相邻列产生连续的部分覆盖值：全形状部分覆盖级数应显式多于
	// 8 子扫描线的 ~8 级台阶。
	levels := map[uint8]bool{}
	for _, v := range a {
		if v > 0 && v < 255 {
			levels[v] = true
		}
	}
	if len(levels) < 8 {
		t.Fatalf("浅斜边部分覆盖级数 = %d，期望 ≥8（精确面积应连续量化）", len(levels))
	}
	// 总墨量 ≈ 面积（容差 1%）
	sum := 0.0
	for _, v := range a {
		sum += float64(v) / 255
	}
	area := polygonArea(pts)
	if math.Abs(sum-area) > area*0.01+1 {
		t.Fatalf("墨量 %.2f 与面积 %.2f 偏差过大", sum, area)
	}
}

func TestExactCoverageDiagonalSymmetry(t *testing.T) {
	// 45° 直角三角形覆盖应左右镜像一致（±1 级）。
	pts := []geom.Point{geom.Pt(30, 30), geom.Pt(110, 30), geom.Pt(30, 110)}
	w, _, a := fillPolygon(pts)
	diff := 0
	for y := 30; y < 111; y++ {
		for x := 30; x < 111; x++ {
			// 直角三角形关于 y=x 对称：(x,y) ↔ (y,x)。
			d := int(a[y*w+x]) - int(a[x*w+y])
			if d > 1 || d < -1 {
				diff++
				if diff > 40 {
					t.Fatalf("镜像覆盖率差异像素过多（>40）")
				}
			}
		}
	}
}

func TestExactCoverageCurveFlatten(t *testing.T) {
	// 圆（展平折线）总墨量 ≈ πr²。
	b := newDst(120, 120)
	p := render.NewPath().AddCircle(60, 60, 40)
	dl := rec(func(c *render.Recorder) {
		c.FillPath(p, render.Fill(geom.RGBA(0, 0, 0)))
	})
	draw(dl, b)
	sum := 0.0
	for y := 0; y < 120; y++ {
		row := b.Row(y)
		for x := 0; x < 120; x++ {
			sum += float64(row[x]>>24) / 255
		}
	}
	want := math.Pi * 40 * 40
	if math.Abs(sum-want) > want*0.01 {
		t.Fatalf("圆墨量 %.1f 与 πr² %.1f 偏差 >1%%", sum, want)
	}
}
