package software

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// TestExactCoverageClipInvariancePartialRow 锁定精确面积光栅的两条不变量：
//  1. 裁剪到竖直边界内与整幅绘制的像素逐位一致（多列边在行内只占部分
//     行高时，旧实现按整行假设算错覆盖，局部重绘裁剪边界会叠出错误 AA）；
//  2. 整幅覆盖墨量 = 多边形面积（星形凹多边形含多条浅斜边）。
func TestExactCoverageClipInvariancePartialRow(t *testing.T) {
	const cx, cy, rr, inner = float32(66), float32(643), float32(20 * 0.42), float32(0.424)
	var pts []geom.Point
	for i := 0; i < 10; i++ {
		ang := -math.Pi/2 + float32(i)*math.Pi/5
		rad := rr
		if i%2 == 1 {
			rad = rr * inner
		}
		pts = append(pts, geom.Pt(
			cx+rad*float32(math.Cos(float64(ang))),
			cy+rad*float32(math.Sin(float64(ang))),
		))
	}
	p := render.NewPath().MoveTo(pts[0].X, pts[0].Y)
	for _, q := range pts[1:] {
		p.LineTo(q.X, q.Y)
	}
	p.Close()
	dl := rec(func(c *render.Recorder) {
		c.FillPath(p, render.Fill(geom.RGBA(250, 173, 20)))
	})
	be := New(Options{})
	full := newDst(100, 700)
	be.Draw(full, dl, geom.RectLTRB(0, 0, 100, 700))
	clip := newDst(100, 700)
	be.Draw(clip, dl, geom.RectLTRB(0, 0, 59, 700))

	for y := 0; y < 700; y++ {
		fr, cr := full.Row(y), clip.Row(y)
		for x := 0; x < 59; x++ {
			if fr[x] != cr[x] {
				t.Fatalf("裁剪区像素不一致 (%d,%d): full=%#08x clip=%#08x", x, y, fr[x], cr[x])
			}
		}
	}
	// 像素 (58,640) 是左臂尖端跨列浅斜边：覆盖率 ≈ 0.392（100/255）。
	if a := full.Pix()[640*100+58] >> 24; a < 98 || a > 102 {
		t.Fatalf("尖端像素覆盖率 = %d，期望 ≈100", a)
	}
	// 总墨量 = 多边形面积（shoelace）。
	area := float64(0)
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		area += float64(a.X)*float64(b.Y) - float64(b.X)*float64(a.Y)
	}
	area = math.Abs(area) / 2
	ink := float64(0)
	for y := 0; y < 700; y++ {
		row := full.Row(y)
		for x := 0; x < 100; x++ {
			ink += float64(row[x]>>24) / 255
		}
	}
	if math.Abs(ink-area) > area*0.01+1 {
		t.Fatalf("星形墨量 %.2f 与面积 %.2f 偏差 >1%%", ink, area)
	}
}
