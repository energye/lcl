package software

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// 快路径像素一致性：同一不透明形状，关/开快路径结果必须逐像素相同。
//
// 覆盖 AA 开与 AA 关两种后端：关 AA 时满色判定分支不同（任何 cov!=0 即
// 满色），必须与逐像素路径的 a=255 语义逐像素一致。
func TestFastPathPixelIdentical(t *testing.T) {
	shapes := []struct {
		name string
		fill func(r *render.Recorder)
	}{
		{"rrect", func(r *render.Recorder) {
			r.FillRRect(geom.RectXYWH(20, 20, 200, 120), 8, render.Fill(geom.RGBA(200, 100, 50)))
		}},
		{"rect", func(r *render.Recorder) {
			r.FillRect(geom.RectXYWH(30, 25, 180, 100), render.Fill(geom.RGBA(200, 100, 50)))
		}},
		{"oval", func(r *render.Recorder) {
			r.FillOval(geom.RectXYWH(40, 30, 160, 120), render.Fill(geom.RGBA(200, 100, 50)))
		}},
	}
	for _, disableAA := range []bool{false, true} {
		aaName := "aa-on"
		if disableAA {
			aaName = "aa-off"
		}
		for _, s := range shapes {
			t.Run(aaName+"/"+s.name, func(t *testing.T) {
				render1 := func(disable bool) *raster.Backing {
					disableSolidRun = disable
					dst := raster.NewBacking(300, 200)
					be := New(Options{DisableAA: disableAA})
					dl := rec(func(r *render.Recorder) {
						r.FillRect(geom.RectXYWH(0, 0, 300, 200), render.Fill(geom.RGBA(255, 255, 255)))
						s.fill(r)
					})
					be.Draw(dst, dl, dst.Bounds())
					return dst
				}
				ref := render1(true)   // 逐像素基准
				fast := render1(false) // 快路径
				disableSolidRun = false
				for y := 0; y < 200; y++ {
					r1, r2 := ref.Row(y), fast.Row(y)
					for x := 0; x < 300; x++ {
						if r1[x] != r2[x] {
							t.Fatalf("%s/%s: (%d,%d) ref=%08X fast=%08X 不一致", aaName, s.name, x, y, r1[x], r2[x])
						}
					}
				}
			})
		}
	}
}
