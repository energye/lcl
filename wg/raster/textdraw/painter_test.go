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
	if n := p.PaintText(dst, rec.Finish(), clip, true); n == 0 {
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
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, 120, 30), true); n == 0 {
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
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, w, h), true); n == 0 {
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

// TestCoverageContinuous 锁定平滑 AA：墨迹必须同时包含中间覆盖率与满覆盖，
// 防止再次用硬阈值/窗口把淡边裁成二值（锯齿/生硬笔画回归）。
func TestCoverageContinuous(t *testing.T) {
	p := New()
	const w, h = 400, 60
	dst := raster.NewBacking(w, h)
	lay := text.LayoutText("Windows 微软雅黑 123", text.DefaultFont(14), text.Options{})
	dl := render.NewDisplayList(4)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, w, h), true)
	rec.DrawText(lay, geom.Pt(4, 4), geom.RGBA(0, 0, 0))
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, w, h), true); n == 0 {
		t.Fatal("没有绘制")
	}
	mid, full := 0, 0
	for _, px := range dst.Pix() {
		a := int(px >> 24)
		if a > 0 && a < 255 {
			mid++
		} else if a == 255 {
			full++
		}
	}
	ink := mid + full
	if ink == 0 || full == 0 {
		t.Fatalf("墨迹缺少满覆盖像素（ink=%d full=%d）", ink, full)
	}
	if float64(mid) < float64(ink)*0.2 {
		t.Fatalf("AA 中间覆盖率过少：mid=%d ink=%d（疑被硬阈值二值化）", mid, ink)
	}
}

// TestSubpixelPositioning 断言 1/4 像素笔位产生不同蒙版（非整像素量化）。
func TestSubpixelPositioning(t *testing.T) {
	p := New()
	lay := text.LayoutText("Hamburgefonstiv", text.DefaultFont(14), text.Options{})
	paintAt := func(x float32) []uint32 {
		dst := raster.NewBacking(240, 40)
		dl := render.NewDisplayList(4)
		rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, 240, 40), true)
		rec.DrawText(lay, geom.Pt(x, 6), geom.RGBA(0, 0, 0))
		p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, 240, 40), true)
		out := make([]uint32, len(dst.Pix()))
		copy(out, dst.Pix())
		return out
	}
	a := paintAt(4.0)
	b := paintAt(4.25)
	diff := 0
	for i := range a {
		if a[i] != b[i] {
			diff++
		}
	}
	if diff == 0 {
		t.Fatal("4.0 与 4.25 像素笔位输出完全相同，亚像素定位未生效")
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
			key:  glyphKey{gid: uint32(i), size: 56},
			mask: make([]uint8, 128),
			w:    16, h: 8,
			bytes: 128 + 64,
		}
		a.put(e)
	}
	_, _, bytes := a.stats()
	if bytes > a.budget {
		t.Fatalf("图集占用 %d 超过预算 %d", bytes, a.budget)
	}
}

// fakeGrayProvider 返回单通道灰度掩版（模拟平台 ALIASED/轮廓回退）。
type fakeGrayProvider struct {
	calls    int
	graySeen int
}

func (f *fakeGrayProvider) GlyphMask(_ string, _ int, _ uint32, _ float32, _ [4]float32, _ int8, gray bool) ([]uint8, int, int, int, int, bool, bool) {
	f.calls++
	if gray {
		f.graySeen++
	}
	const w, h = 3, 3
	m := make([]uint8, w*h)
	for i := range m {
		m[i] = 255
	}
	return m, w, h, 0, -2, false, true
}

// TestPaintTextGrayMask 断言后端回退为单通道掩版时照常出墨迹。
func TestPaintTextGrayMask(t *testing.T) {
	fp := &fakeGrayProvider{}
	SetMaskProvider(fp)
	defer SetMaskProvider(nil)
	p := New()
	dst := drawText(t, p, 120, 40, "AB", 14, geom.RGBA(0, 0, 0),
		geom.Pt(4, 4), geom.RectXYWH(0, 0, 120, 40))
	if fp.calls == 0 {
		t.Fatal("灰度掩版未被请求")
	}
	dark := 0
	for y := 0; y < dst.H(); y++ {
		row := dst.Row(y)
		for x := 0; x < dst.W(); x++ {
			if row[x]>>24 == 255 && row[x]&0xFF < 128 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Fatal("灰度回退掩版没有出墨迹")
	}
}

// TestPaintTextGrayOnTransparent 锁定透明目标的灰度 AA 语义：白字画进
// 透明缓冲时，灰度掩版的预乘像素三通道必须相等（无 ClearType 彩边）；
// 不透明目标仍走 LCD，应存在通道不等的彩边像素。组透明度动画里文字
// 发深发粗（LCD 逐通道最大覆盖率取 alpha + 预乘合成）由这条守住。
func TestPaintTextGrayOnTransparent(t *testing.T) {
	paint := func(opaqueDest bool) *raster.Backing {
		const w, h = 240, 40
		dst := raster.NewBacking(w, h)
		lay := text.LayoutText("Transparent 文字", text.DefaultFont(14), text.Options{})
		rec := render.NewRecorderAt(render.NewDisplayList(4), geom.Identity, geom.RectXYWH(0, 0, w, h), true)
		rec.DrawText(lay, geom.Pt(4, 4), geom.RGBA(255, 255, 255))
		if n := New().PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, w, h), opaqueDest); n == 0 {
			t.Fatal("没有绘制")
		}
		return dst
	}
	skew := func(dst *raster.Backing) int {
		n := 0
		for _, px := range dst.Pix() {
			r := (px >> 16) & 0xFF
			g := (px >> 8) & 0xFF
			b := px & 0xFF
			if r != g || g != b {
				n++
			}
		}
		return n
	}
	gray := paint(false)
	lcd := paint(true)
	ink := 0
	for _, px := range gray.Pix() {
		if px>>24 != 0 {
			ink++
		}
	}
	if ink == 0 {
		t.Fatal("透明目标没有墨迹")
	}
	if sk := skew(gray); sk != 0 {
		t.Fatalf("透明目标出现子像素彩边像素 %d 个（须为灰度 AA）", sk)
	}
	if sk := skew(lcd); sk == 0 {
		t.Fatal("不透明目标没有 LCD 彩边（ClearType 主路径未生效）")
	}
}

// TestPaintTextGrayFlag 断言透明目标把 gray=true 传给平台掩版后端。
func TestPaintTextGrayFlag(t *testing.T) {
	fp := &fakeGrayProvider{}
	SetMaskProvider(fp)
	defer SetMaskProvider(nil)
	p := New()
	dst := raster.NewBacking(120, 40)
	lay := text.LayoutText("AB", text.DefaultFont(14), text.Options{})
	rec := render.NewRecorderAt(render.NewDisplayList(4), geom.Identity, geom.RectXYWH(0, 0, 120, 40), true)
	rec.DrawText(lay, geom.Pt(4, 4), geom.RGBA(0, 0, 0))
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, 120, 40), false); n == 0 {
		t.Fatal("没有绘制")
	}
	if fp.calls == 0 || fp.graySeen != fp.calls {
		t.Fatalf("透明目标未全程请求灰度掩版：calls=%d gray=%d", fp.calls, fp.graySeen)
	}
}
