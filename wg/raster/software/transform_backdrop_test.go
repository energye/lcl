package software

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

func pixRGB(p uint32) (int, int, int) {
	return int((p >> 16) & 0xff), int((p >> 8) & 0xff), int(p & 0xff)
}

// TestDrawImageFlipMatrix：负缩放（flip）按逆矩阵采样，像素真正镜像。
func TestDrawImageFlipMatrix(t *testing.T) {
	img := render.NewImageRef(2, 1)
	img.Pix[0] = geom.RGBA(255, 0, 0).PremulBGRA()
	img.Pix[1] = geom.RGBA(0, 0, 255).PremulBGRA()
	b := newDst(16, 8)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.Translate(16, 0)
		c.Scale(-1, 1)
		c.DrawImage(img, geom.RectXYWH(0, 0, 16, 8), render.ImageNearest)
		c.Restore()
	})
	st := draw(dl, b)
	if st.Degraded != 0 {
		t.Fatalf("flip 位图不应降级: %+v", st)
	}
	// 原左红右蓝 → flipX 后左蓝右红。
	r, _, bl := pixRGB(b.Row(4)[2])
	if bl < 200 || r > 40 {
		t.Fatalf("flipX 左缘像素=(%d,_,%d)，want 蓝", r, bl)
	}
	r, _, bl = pixRGB(b.Row(4)[13])
	if r < 200 || bl > 40 {
		t.Fatalf("flipX 右缘像素=(%d,_,%d)，want 红", r, bl)
	}
}

// TestDrawImageRotateMatrix：90° 旋转后方向正确且包围盒外无像素。
func TestDrawImageRotateMatrix(t *testing.T) {
	// 2×1：左红右蓝 → 旋转 90°（顺时针）后上红下蓝。
	img := render.NewImageRef(2, 1)
	img.Pix[0] = geom.RGBA(255, 0, 0).PremulBGRA()
	img.Pix[1] = geom.RGBA(0, 0, 255).PremulBGRA()
	b := newDst(8, 16)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		// 旋转 +90°（CSS 顺时针）并平移回 [0,8]×[0,16]
		c.Translate(8, 0)
		c.Rotate(math.Pi / 2)
		c.DrawImage(img, geom.RectXYWH(0, 0, 8, 4), render.ImageNearest)
		c.Restore()
	})
	st := draw(dl, b)
	if st.Degraded != 0 {
		t.Fatalf("rotate 位图不应降级: %+v", st)
	}
	// 旋转后目标矩形：本地 8×4 绕原点旋转 90° 再平移(8,0) → x 4..8, y 0..8?
	// Canvas 旋转后 (x,y)→(8-y, x)：本地 (0..8,0..4) → x∈[4,8], y∈[0,8]。
	// 原左红(x 小) → y 小（上）；右蓝 → y 大（下）。注意缩放后 dst y 0..8 才画到；
	// 用更大目标 8×16 仅前 8 行有像素：上半红、下半蓝。
	rTop, _, bTop := pixRGB(b.Row(2)[6])
	if rTop < 200 || bTop > 40 {
		t.Fatalf("rotate 左上像素=(%d,_,%d)，want 红", rTop, bTop)
	}
	rBot, _, bBot := pixRGB(b.Row(6)[6])
	if bBot < 200 || rBot > 40 {
		t.Fatalf("rotate 下部像素=(%d,_,%d)，want 蓝", rBot, bBot)
	}
	// 旋转包围盒之外必须干净（y > 8）。
	if p := b.Row(10)[6]; p != 0 {
		t.Fatalf("旋转位图溢出包围盒: %08X", p)
	}
}

// TestBackdropBlurOpSmoothesBackground：OpBackdropBlur 在指令流位置模糊 dst
// 已绘制背景，且不影响目标矩形之外。
func TestBackdropBlurOpSmoothesBackground(t *testing.T) {
	mk := func(blur bool) *raster.Backing {
		b := newDst(64, 32)
		dl := rec(func(c *render.Recorder) {
			for x := 0; x < 64; x += 4 {
				col := geom.RGBA(255, 255, 255)
				if (x/4)%2 == 0 {
					col = geom.RGBA(0, 0, 0)
				}
				c.FillRect(geom.RectXYWH(float32(x), 0, 4, 32), render.Fill(col))
			}
			if blur {
				c.BackdropBlur(geom.RectXYWH(8, 0, 40, 32), 0, 3)
			}
			// 45% 黑罩
			c.FillRect(geom.RectXYWH(8, 0, 40, 32), render.Fill(geom.RGBAa(0, 0, 0, 115)))
		})
		st := draw(dl, b)
		if st.Degraded != 0 {
			t.Fatalf("BackdropBlur 不应降级: %+v", st)
		}
		return b
	}
	contrast := func(b *raster.Backing, x0, x1 int) int {
		minV, maxV := 255, 0
		for x := x0; x < x1; x++ {
			r, _, _ := pixRGB(b.Row(16)[x])
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		return maxV - minV
	}
	clearB := mk(false)
	blurB := mk(true)
	clearC := contrast(clearB, 10, 30)
	blurC := contrast(blurB, 10, 30)
	if clearC < 80 {
		t.Fatalf("无模糊条纹对比=%d，基线异常", clearC)
	}
	if blurC > 40 {
		t.Fatalf("模糊后条纹对比=%d（无模糊 %d），未生效", blurC, clearC)
	}
	// 目标矩形外（x<8）保持原条纹对比。
	if outC := contrast(blurB, 0, 8); outC < 80 {
		t.Fatalf("模糊区域外对比=%d，不应被影响", outC)
	}
}
