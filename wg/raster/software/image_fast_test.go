package software

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

func bilinearTestImage(translucent bool) *render.ImageRef {
	img := render.NewImageRef(7, 5)
	for y := 0; y < 5; y++ {
		for x := 0; x < 7; x++ {
			r := uint8(30 + x*30)
			g := uint8(20 + y*45)
			b := uint8(200 - x*15)
			a := uint8(255)
			if translucent {
				a = uint8(80 + x*20)
				r = uint8(float32(r) * float32(a) / 255)
				g = uint8(float32(g) * float32(a) / 255)
				b = uint8(float32(b) * float32(a) / 255)
			}
			img.Pix[y*img.Stride+x] = uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
		}
	}
	return img
}

// bilinearReference 用浮点参考路径 sampleBilinear 计算预期目标像素。
func bilinearReference(dstW, dstH int, img *render.ImageRef, m geom.Matrix, lr geom.Rect) []uint32 {
	out := make([]uint32, dstW*dstH)
	inv, ok := m.Invert()
	if !ok {
		return out
	}
	sx := float32(img.W) / lr.W()
	sy := float32(img.H) / lr.H()
	box := m.MapRectSubpixel(lr).RoundOut().Intersect(geom.RectXYWH(0, 0, float32(dstW), float32(dstH)))
	x0, y0, x1, y1 := int(box.Min.X), int(box.Min.Y), int(box.Max.X), int(box.Max.Y)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > dstW {
		x1 = dstW
	}
	if y1 > dstH {
		y1 = dstH
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			lp := inv.MapPoint(geom.Pt(float32(x)+0.5, float32(y)+0.5))
			if lp.X < lr.Min.X || lp.X >= lr.Max.X || lp.Y < lr.Min.Y || lp.Y >= lr.Max.Y {
				continue
			}
			u := (lp.X-lr.Min.X)*sx - 0.5
			v := (lp.Y-lr.Min.Y)*sy - 0.5
			r, g, b, a := sampleBilinear(img, u, v)
			out[y*dstW+x] = blendPremul(0, r, g, b, a)
		}
	}
	return out
}

func TestBackdropBlurCacheKeyedReuse(t *testing.T) {
	be := New(Options{})
	rect := geom.RectXYWH(8, 8, 32, 16)
	buildDL := func(stripes bool) *render.DisplayList {
		return rec(func(c *render.Recorder) {
			if stripes {
				for x := 0; x < 64; x += 4 {
					col := geom.RGBA(255, 255, 255)
					if (x/4)%2 == 0 {
						col = geom.RGBA(0, 0, 0)
					}
					c.FillRect(geom.RectXYWH(float32(x), 0, 4, 32), render.Fill(col))
				}
			} else {
				c.FillRect(geom.RectXYWH(0, 0, 64, 32), render.Fill(geom.RGBA(220, 40, 40)))
			}
			c.Save()
			c.BackdropBlurKey(rect, 0, 3, 77)
			c.Restore()
		})
	}
	stripes := newDst(64, 32)
	be.Draw(stripes, buildDL(true), stripes.Bounds())
	// 同键重放：背景改成纯红，但尚未换键 → 复用上次模糊缓冲（条纹灰）。
	hit := newDst(64, 32)
	be.Draw(hit, buildDL(false), hit.Bounds())
	pr, pg, pb := pixRGB(hit.Pix()[16*64+24])
	if absI(pr-pg) > 20 || absI(pg-pb) > 20 {
		t.Fatalf("同键缓存命中应复用条纹模糊（灰），实际=(%d,%d,%d)", pr, pg, pb)
	}
	// 换键：背景变化后必须重算，红色背景模糊后应明显偏红。
	miss := newDst(64, 32)
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(0, 0, 64, 32), render.Fill(geom.RGBA(220, 40, 40)))
		c.BackdropBlurKey(rect, 0, 3, 78)
	})
	be.Draw(miss, dl, miss.Bounds())
	mr, mg, mb := pixRGB(miss.Pix()[16*64+24])
	if mr-mb < 80 {
		t.Fatalf("换键后应从红底重算模糊，实际=(%d,%d,%d)", mr, mg, mb)
	}
}

func absI(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestDrawImageBilinearFastPathParity(t *testing.T) {
	pi := float32(math.Pi)
	cases := []struct {
		name string
		dstW int
		dstH int
		lr   geom.Rect
		m    geom.Matrix
		draw func(c *render.Recorder)
	}{
		{
			name: "scale-axis",
			dstW: 24, dstH: 20,
			lr: geom.RectXYWH(0, 0, 10, 8),
			m:  geom.Translate(3, 2).Concat(geom.Scale(1.2, 1.1)),
			draw: func(c *render.Recorder) {
				c.Save()
				c.Translate(3, 2)
				c.Scale(1.2, 1.1)
				c.DrawImage(bilinearTestImage(false), geom.RectXYWH(0, 0, 10, 8), render.ImageBilinear)
				c.Restore()
			},
		},
		{
			name: "flipX",
			dstW: 18, dstH: 10,
			lr: geom.RectXYWH(0, 0, 16, 8),
			m:  geom.Translate(16, 0).Concat(geom.Scale(-1, 1)),
			draw: func(c *render.Recorder) {
				c.Save()
				c.Translate(16, 0)
				c.Scale(-1, 1)
				c.DrawImage(bilinearTestImage(false), geom.RectXYWH(0, 0, 16, 8), render.ImageBilinear)
				c.Restore()
			},
		},
		{
			name: "flipY",
			dstW: 18, dstH: 12,
			lr: geom.RectXYWH(0, 0, 14, 8),
			m:  geom.Translate(2, 10).Concat(geom.Scale(1, -1)),
			draw: func(c *render.Recorder) {
				c.Save()
				c.Translate(2, 10)
				c.Scale(1, -1)
				c.DrawImage(bilinearTestImage(false), geom.RectXYWH(0, 0, 14, 8), render.ImageBilinear)
				c.Restore()
			},
		},
		{
			name: "rotate90",
			dstW: 12, dstH: 12,
			lr: geom.RectXYWH(0, 0, 8, 4),
			m:  geom.Translate(8, 0).Concat(geom.Rotate(pi / 2)),
			draw: func(c *render.Recorder) {
				c.Save()
				c.Translate(8, 0)
				c.Rotate(pi / 2)
				c.DrawImage(bilinearTestImage(false), geom.RectXYWH(0, 0, 8, 4), render.ImageBilinear)
				c.Restore()
			},
		},
		{
			name: "rotate270-translucent",
			dstW: 12, dstH: 12,
			lr: geom.RectXYWH(0, 0, 8, 6),
			m:  geom.Translate(0, 8).Concat(geom.Rotate(-pi / 2)),
			draw: func(c *render.Recorder) {
				c.Save()
				c.Translate(0, 8)
				c.Rotate(-pi / 2)
				c.DrawImage(bilinearTestImage(true), geom.RectXYWH(0, 0, 8, 6), render.ImageBilinear)
				c.Restore()
			},
		},
		{
			name: "rotate45-general",
			dstW: 30, dstH: 24,
			lr: geom.RectXYWH(0, 0, 10, 7),
			m:  geom.Translate(14, 2).Concat(geom.Rotate(pi / 4)),
			draw: func(c *render.Recorder) {
				c.Save()
				c.Translate(14, 2)
				c.Rotate(pi / 4)
				c.DrawImage(bilinearTestImage(true), geom.RectXYWH(0, 0, 10, 7), render.ImageBilinear)
				c.Restore()
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := newDst(tc.dstW, tc.dstH)
			dl := rec(tc.draw)
			st := draw(dl, dst)
			if st.Degraded != 0 {
				t.Fatalf("degraded=%d", st.Degraded)
			}
			want := bilinearReference(tc.dstW, tc.dstH, bilinearTestImage(tc.name == "rotate270-translucent" || tc.name == "rotate45-general"), tc.m, tc.lr)
			nonZero := 0
			for i, w := range want {
				g := dst.Pix()[i]
				if w != 0 {
					nonZero++
				}
				for ch := uint(0); ch < 4; ch++ {
					ga := int((g >> (ch * 8)) & 0xFF)
					wa := int((w >> (ch * 8)) & 0xFF)
					if d := ga - wa; d < -1 || d > 1 {
						t.Fatalf("pixel %d (%d,%d) ch%d: got %08X want %08X", i, i%tc.dstW, i/tc.dstW, ch, g, w)
					}
				}
			}
			if nonZero == 0 {
				t.Fatal("参考图没有绘制出像素")
			}
		})
	}
}

func TestDrawImageBilinearFlipRotatePixels(t *testing.T) {
	// 2×1：左红右蓝；翻转后左蓝右红。
	img := render.NewImageRef(2, 1)
	img.Pix[0] = geom.RGBA(255, 0, 0).PremulBGRA()
	img.Pix[1] = geom.RGBA(0, 0, 255).PremulBGRA()
	dst := newDst(16, 8)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.Translate(16, 0)
		c.Scale(-1, 1)
		c.DrawImage(img, geom.RectXYWH(0, 0, 16, 8), render.ImageBilinear)
		c.Restore()
	})
	st := draw(dl, dst)
	if st.Degraded != 0 {
		t.Fatalf("flip bilinear degraded=%d", st.Degraded)
	}
	if r, _, b := pixRGB(dst.Row(4)[2]); b < 200 || r > 40 {
		t.Fatalf("flipX bilinear 左缘=(%d,_,%d) want 蓝", r, b)
	}
	if r, _, b := pixRGB(dst.Row(4)[13]); r < 200 || b > 40 {
		t.Fatalf("flipX bilinear 右缘=(%d,_,%d) want 红", r, b)
	}

	// 顺时针旋转 90°：2×1 左红右蓝 → 上红下蓝，包围盒外干净。
	dst2 := newDst(8, 16)
	dl2 := rec(func(c *render.Recorder) {
		c.Save()
		c.Translate(8, 0)
		c.Rotate(math.Pi / 2)
		c.DrawImage(img, geom.RectXYWH(0, 0, 8, 4), render.ImageBilinear)
		c.Restore()
	})
	st2 := draw(dl2, dst2)
	if st2.Degraded != 0 {
		t.Fatalf("rotate bilinear degraded=%d", st2.Degraded)
	}
	if r, _, b := pixRGB(dst2.Row(2)[6]); r < 200 || b > 40 {
		t.Fatalf("rotate bilinear 上部=(%d,_,%d) want 红", r, b)
	}
	if r, _, b := pixRGB(dst2.Row(6)[6]); b < 200 || r > 40 {
		t.Fatalf("rotate bilinear 下部=(%d,_,%d) want 蓝", r, b)
	}
	if p := dst2.Row(10)[6]; p != 0 {
		t.Fatalf("rotate bilinear 溢出包围盒: %08X", p)
	}
}
