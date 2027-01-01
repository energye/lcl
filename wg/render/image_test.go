package render

import (
	"image"
	"image/color"
	"testing"
)

func refPackFromRGBA(r, g, b, a uint32) uint32 {
	return uint32(a>>8)<<24 | uint32(r>>8)<<16 | uint32(g>>8)<<8 | uint32(b>>8)
}

func TestImageFromFastPathsMatchGeneric(t *testing.T) {
	// NRGBA：不透明/半透明/全透明。
	nrgba := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	nrgba.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	nrgba.SetNRGBA(1, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	nrgba.SetNRGBA(2, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 0})
	nrgba.SetNRGBA(0, 1, color.NRGBA{R: 1, G: 2, B: 3, A: 1})
	nrgba.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 254})
	nrgba.SetNRGBA(2, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 7})
	ref := ImageFrom(nrgba)
	want := []uint32{
		packPremul(200, 100, 50, 255),
		packPremul(200, 100, 50, 128),
		0,
		packPremul(1, 2, 3, 1),
		packPremul(255, 255, 255, 254),
		packPremul(10, 20, 30, 7),
	}
	for i, w := range want {
		if ref.Pix[i] != w {
			t.Fatalf("NRGBA pix[%d]=%08X want %08X", i, ref.Pix[i], w)
		}
	}
	// 子图（奇数偏移）也要逐像素一致。
	sub := nrgba.SubImage(image.Rect(1, 0, 3, 2)).(*image.NRGBA)
	subRef := ImageFrom(sub)
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			w := ref.Pix[y*3+x+1]
			if got := subRef.Pix[y*2+x]; got != w {
				t.Fatalf("NRGBA sub(%d,%d)=%08X want %08X", x, y, got, w)
			}
		}
	}

	// RGBA：存储即预乘 BGRA 源通道，直接打包，不再二次预乘。
	rgba := image.NewRGBA(image.Rect(0, 0, 2, 1))
	rgba.SetRGBA(0, 0, color.RGBA{R: 128, G: 64, B: 32, A: 128})
	rgba.SetRGBA(1, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	rr := ImageFrom(rgba)
	if rr.Pix[0] != 0x80804020 {
		t.Fatalf("RGBA premul pix=%08X want 80804020", rr.Pix[0])
	}
	if rr.Pix[1] != 0xFFFF0000 {
		t.Fatalf("RGBA opaque pix=%08X want FFFF0000", rr.Pix[1])
	}

	// Gray。
	gray := image.NewGray(image.Rect(0, 0, 2, 1))
	gray.SetGray(0, 0, color.Gray{Y: 42})
	gray.SetGray(1, 0, color.Gray{Y: 200})
	gr := ImageFrom(gray)
	if gr.Pix[0] != 0xFF2A2A2A || gr.Pix[1] != 0xFFC8C8C8 {
		t.Fatalf("Gray pix=%08X,%08X", gr.Pix[0], gr.Pix[1])
	}

	// Paletted。
	pal := color.Palette{color.NRGBA{R: 200, G: 100, B: 50, A: 128}, color.NRGBA{R: 1, G: 2, B: 3, A: 255}}
	pimg := image.NewPaletted(image.Rect(0, 0, 2, 1), pal)
	pimg.SetColorIndex(0, 0, 0)
	pimg.SetColorIndex(1, 0, 1)
	pr := ImageFrom(pimg)
	if pr.Pix[0] != packPremul(200, 100, 50, 128) || pr.Pix[1] != 0xFF010203 {
		t.Fatalf("Paletted pix=%08X,%08X", pr.Pix[0], pr.Pix[1])
	}
}

func TestImageFromYCbCrAllSubsamples(t *testing.T) {
	rect := image.Rect(0, 0, 9, 7)
	for _, ratio := range []image.YCbCrSubsampleRatio{
		image.YCbCrSubsampleRatio444,
		image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420,
		image.YCbCrSubsampleRatio440,
		image.YCbCrSubsampleRatio411,
		image.YCbCrSubsampleRatio410,
	} {
		src := image.NewYCbCr(rect, ratio)
		for i := range src.Y {
			src.Y[i] = uint8((i*37 + 11) & 0xFF)
		}
		for i := range src.Cb {
			src.Cb[i] = uint8((i*53 + 60) & 0xFF)
			src.Cr[i] = uint8((i*29 + 90) & 0xFF)
		}
		// 覆盖奇数偏移子图（验证色度索引步进/偏移与 COffset 一致）。
		sub := src.SubImage(image.Rect(1, 1, 8, 6)).(*image.YCbCr)
		for _, img := range []*image.YCbCr{src, sub} {
			got := ImageFrom(img)
			b := img.Bounds()
			for y := 0; y < b.Dy(); y++ {
				for x := 0; x < b.Dx(); x++ {
					r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
					w := refPackFromRGBA(r, g, bl, a)
					if p := got.Pix[y*got.Stride+x]; p != w {
						t.Fatalf("YCbCr ratio=%v rect=%v (%d,%d): got %08X want %08X",
							ratio, b, x, y, p, w)
					}
				}
			}
		}
	}
}

type customImage struct{ *image.NRGBA }

func TestImageFromFallbackCustom(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	base.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	base.SetNRGBA(1, 0, color.NRGBA{R: 9, G: 8, B: 7, A: 255})
	ref := ImageFrom(customImage{base})
	// 通用路径经 color.Color.RGBA()（预乘 16 位）；与直读路径允许 1 色阶舍入差。
	w0 := packPremul(200, 100, 50, 128)
	for ch := uint(0); ch < 4; ch++ {
		a := int((ref.Pix[0] >> (ch * 8)) & 0xFF)
		b := int((w0 >> (ch * 8)) & 0xFF)
		if diff := a - b; diff < -1 || diff > 1 {
			t.Fatalf("custom pix=%08X want≈%08X", ref.Pix[0], w0)
		}
	}
	if ref.Pix[1] != 0xFF090807 {
		t.Fatalf("custom opaque=%08X", ref.Pix[1])
	}
}

func TestSharedImageFromReusesRef(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	b := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	r1 := SharedImageFrom(a)
	r2 := SharedImageFrom(a)
	if r1 == nil || r1 != r2 {
		t.Fatal("同一源位图应复用同一 ImageRef")
	}
	if r3 := SharedImageFrom(b); r3 == nil || r3 == r1 {
		t.Fatal("不同源位图不应命中同一 ImageRef")
	}
}
