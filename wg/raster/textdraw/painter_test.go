package textdraw

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

func drawText(t *testing.T, p *Painter, w, h int, s string, size float32, color geom.Color, origin geom.Point, clip geom.Rect) *raster.Backing {
	t.Helper()
	dst := raster.NewBacking(w, h)
	dst.Fill(geom.RGBA(255, 255, 255))
	lay := text.LayoutText(s, text.DefaultFont(size), text.Options{})
	dl := render.NewDisplayList(8)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, float32(w), float32(h)), true)
	rec.DrawText(lay, origin, color)
	if n := p.PaintText(dst, rec.Finish(), clip); n == 0 {
		t.Fatalf("没有绘制任何行: %q", s)
	}
	return dst
}

// TestPaintTextDrawsInk 断言引擎文字通道能出墨迹。
func TestPaintTextDrawsInk(t *testing.T) {
	p := New()
	dst := drawText(t, p, 220, 40, "WG Engine 文字", 14, geom.RGBA(0, 0, 0),
		geom.Pt(4, 4), geom.RectXYWH(0, 0, 220, 40))
	dark := 0
	for y := 0; y < dst.H(); y++ {
		row := dst.Row(y)
		for x := 0; x < dst.W(); x++ {
			if row[x]>>24 == 255 && row[x]&0xFF < 128 {
				dark++
			}
		}
	}
	if dark < 20 {
		t.Fatalf("墨迹像素过少: %d", dark)
	}
}

// TestPaintTextClip 断言绘制严格受命令矩形 ∩ 帧裁剪约束。
func TestPaintTextClip(t *testing.T) {
	p := New()
	clip := geom.RectXYWH(0, 0, 60, 20)
	dst := drawText(t, p, 220, 40, "WG Engine 文字", 14, geom.RGBA(0, 0, 0),
		geom.Pt(4, 4), clip)
	for y := 0; y < dst.H(); y++ {
		row := dst.Row(y)
		for x := 0; x < dst.W(); x++ {
			if float32(x) >= clip.Max.X || float32(y) >= clip.Max.Y {
				if row[x] != 0xFFFFFFFF {
					t.Fatalf("裁剪区外出现墨迹 @(%d,%d)=%08X", x, y, row[x])
				}
			}
		}
	}
}

// TestPaintTextAlpha 断言半透明目标上的预乘合成（组层路径）。
func TestPaintTextAlpha(t *testing.T) {
	p := New()
	dst := raster.NewBacking(120, 30)
	dst.Fill(geom.RGBA(255, 255, 255))
	// 逐个像素设为半透明
	for y := 0; y < dst.H(); y++ {
		row := dst.Row(y)
		for x := 0; x < dst.W(); x++ {
			row[x] = 0x80808080 // 预乘 50% 白
		}
	}
	lay := text.LayoutText("Alpha", text.DefaultFont(14), text.Options{})
	dl := render.NewDisplayList(4)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, 120, 30), true)
	rec.DrawText(lay, geom.Pt(2, 2), geom.RGBA(0, 0, 0))
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, 120, 30)); n == 0 {
		t.Fatal("没有绘制")
	}
	for i, px := range dst.Pix() {
		a := px >> 24
		if px&0xFF > a || (px>>8)&0xFF > a || (px>>16)&0xFF > a {
			t.Fatalf("预乘不变式被破坏 @%d: %08X", i, px)
		}
	}
}

// TestPaintTextRotated 断言文字参与任意线性变换（90° 旋转后墨迹纵向排布）。
func TestPaintTextRotated(t *testing.T) {
	p := New()
	const w, h = 80, 200
	dst := raster.NewBacking(w, h)
	dst.Fill(geom.RGBA(255, 255, 255))
	lay := text.LayoutText("Rotate", text.DefaultFont(14), text.Options{})
	dl := render.NewDisplayList(4)
	m := geom.Matrix{A: 0, B: 1, C: -1, D: 0}
	rec := render.NewRecorderAt(dl, m, geom.RectXYWH(0, 0, w, h), true)
	rec.DrawText(lay, geom.Pt(60, -40), geom.RGBA(0, 0, 0))
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, w, h)); n == 0 {
		t.Fatal("旋转文字没有绘制")
	}
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		row := dst.Row(y)
		for x := 0; x < w; x++ {
			if row[x] != 0xFFFFFFFF {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < 0 {
		t.Fatal("旋转文字没有墨迹")
	}
	if maxY-minY <= maxX-minX {
		t.Fatalf("旋转后墨迹应纵向更长: bbox=(%d,%d)-(%d,%d)", minX, minY, maxX, maxY)
	}
}

// TestAtlasReuse 断言同字重复渲染命中图集。
func TestAtlasReuse(t *testing.T) {
	p := New()
	drawText(t, p, 120, 30, "Reuse", 14, geom.RGBA(0, 0, 0), geom.Pt(2, 2), geom.RectXYWH(0, 0, 120, 30))
	drawText(t, p, 120, 30, "Reuse", 14, geom.RGBA(0, 0, 0), geom.Pt(2, 2), geom.RectXYWH(0, 0, 120, 30))
	hits, misses, bytes := p.TextCacheStats()
	if hits == 0 {
		t.Fatal("第二次绘制应命中字形图集")
	}
	if misses == 0 {
		t.Fatal("首次绘制应有未命中")
	}
	if bytes <= 0 {
		t.Fatal("图集占用应为正")
	}
}

// TestAtlasEviction 断言小预算下图集占用封顶。
func TestAtlasEviction(t *testing.T) {
	a := newAtlas(1024)
	for i := 0; i < 20; i++ {
		e := &glyphEntry{
			key:   glyphKey{gid: uint32(i), size: 56},
			mask:  make([]uint8, 128),
			w:     16, h: 8,
			bytes: 128 + 64,
		}
		a.put(e)
	}
	_, _, bytes := a.stats()
	if bytes > a.budget {
		t.Fatalf("图集占用 %d 超过预算 %d", bytes, a.budget)
	}
}
