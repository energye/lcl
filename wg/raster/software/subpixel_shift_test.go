package software

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// 绘制期设备坐标统一吸附 1/64 子像素栅格（geom.MapPointSubpixel）：
// 整像素平移下 AA 覆盖率必须逐位一致，否则移动 blit 的"复用已呈现像素"
// 与整片重画会在 float32 ulp 边界（512/1024/2048）出现 1 级翻转
// （collapse move-blit oracle 跨 1024 的实证）。

func shiftPathBacking(dy float32) *raster.Backing {
	b := newDst(16, 1100)
	dl := rec(func(c *render.Recorder) {
		c.Translate(0, dy)
		p := render.NewPath().MoveTo(2, 2).LineTo(12, 6).LineTo(2, 10)
		c.StrokePath(p, render.Stroke(geom.RGBA(0, 0, 0), 1.5))
	})
	draw(dl, b)
	return b
}

func shiftRectBacking(dy float32) *raster.Backing {
	b := newDst(20, 1100)
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.Rect{Min: geom.Pt(3.37, dy+1.37), Max: geom.Pt(12.61, dy+9.83)},
			render.Fill(geom.RGBA(20, 40, 200)))
	})
	draw(dl, b)
	return b
}

func compareShifted(t *testing.T, a, b *raster.Backing, w, h int, dy int) {
	t.Helper()
	diff := 0
	pa, pb := a.Pix(), b.Pix()
	wa, wb := a.W(), b.W()
	for y := 0; y < h; y++ {
		ra := pa[(1015+y)*wa : (1015+y)*wa+w]
		rb := pb[(1015+dy+y)*wb : (1015+dy+y)*wb+w]
		for x := 0; x < w; x++ {
			if ra[x] != rb[x] {
				diff++
				if diff <= 4 {
					t.Logf("(%d,%d) A=%08X B=%08X", x, 1015+y, ra[x], rb[x])
				}
			}
		}
	}
	if diff != 0 {
		t.Fatalf("整像素平移后 AA 不一致：%d 像素", diff)
	}
}

func TestSubpixelTranslationInvariancePath(t *testing.T) {
	a := shiftPathBacking(1015)
	b := shiftPathBacking(1016)
	compareShifted(t, a, b, 16, 14, 1)
}

func TestSubpixelTranslationInvarianceRect(t *testing.T) {
	a := shiftRectBacking(1015)
	b := shiftRectBacking(1016)
	compareShifted(t, a, b, 20, 12, 1)
}
