package textdraw

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// benchTextDL56 与 07-TEXT-ENGINE.md §6 的基线场景一致：
// 1440×880，4 列 × 14 行 = 56 行 13px 中英混排标签。
func benchTextDL56() *render.DisplayList {
	const w, h = 1440, 880
	clip := geom.RectXYWH(0, 0, w, h)
	lay := text.LayoutText("商品库存管理 WG Engine 56", text.DefaultFont(13), text.Options{})
	dl := render.NewDisplayList(64)
	rec := render.NewRecorderAt(dl, geom.Identity, clip, true)
	for row := 0; row < 14; row++ {
		for col := 0; col < 4; col++ {
			rec.DrawText(lay, geom.Pt(float32(col*360+12), float32(row*62+10)), geom.RGBA(51, 65, 85))
		}
	}
	return rec.Finish()
}

// BenchmarkPaintText56 是引擎文字通道的基线（与 gdi 的旧基线同场景）。
func BenchmarkPaintText56(b *testing.B) {
	dl := benchTextDL56()
	clip := geom.RectXYWH(0, 0, 1440, 880)
	const w, h = 1440, 880
	newDst := func() *raster.Backing {
		dst := raster.NewBacking(w, h)
		dst.Fill(geom.RGBA(255, 255, 255))
		return dst
	}

	b.Run("cold", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			p := New()
			dst := newDst()
			p.PaintText(dst, dl, clip, true)
		}
	})

	b.Run("cache-on", func(b *testing.B) {
		p := New()
		dst := newDst()
		p.PaintText(dst, dl, clip, true) // 预热图集
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			p.PaintText(dst, dl, clip, true)
		}
	})
}
