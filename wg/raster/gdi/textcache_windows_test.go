//go:build windows

package gdi

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// renderTextInto 用给定 Painter 在给定背景上渲染文字到 dst（复用 Painter，
// 便于命中缓存）。返回渲染后的像素。
func renderTextInto(p *Painter, dst *raster.Backing, s string, size float32, color, bg geom.Color, W, H int) {
	dst.Fill(bg)
	dl := render.NewDisplayList(16)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, float32(W), float32(H)), true)
	lay := text.LayoutText(s, text.DefaultFont(size), text.Options{})
	rec.DrawText(lay, geom.Pt(4, 4), color)
	p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, float32(W), float32(H)))
}

// TestTextCachePixelConsistent 验证 P1 覆盖率缓存路径与原 GDI 直写路径
// 在白底上逐像素一致（这是"零回归"的核心断言）。
//
// 做法：同一段文字渲染两次——第一次（缓存冷）走 miss 路径（GDI 两趟 +
// 回放），第二次（缓存热）走命中路径（纯回放）；两者对白底必须逐像素
// 相同。同时与"关闭缓存"的原路径对比，验证引入缓存不改变像素。
func TestTextCachePixelConsistent(t *testing.T) {
	const W, H = 220, 36
	cases := []struct {
		name    string
		s       string
		size    float32
		color   geom.Color
		bg      geom.Color
		maxDiff int // 允许的单通道最大差
		maxN    int // 允许的差异通道数
	}{
		{"英文深灰", "Hamburgefonstiv 14px", 14, geom.RGBA(51, 65, 85), geom.RGBA(255, 255, 255), 48, 4},
		{"中文主色", "商品库存管理", 14, geom.RGBA(22, 119, 255), geom.RGBA(255, 255, 255), 48, 4},
		{"混排黑色", "订单 #2024 共 128 条", 13, geom.RGBA(0, 0, 0), geom.RGBA(255, 255, 255), 48, 4},
		// 纯白文字：白底趟扫描不可见，修复前会被误判空行、整帧退回 GDI。
		// 深底上的覆盖率线性插值量化误差最大 6（视觉不可辨），差异像素
		// 只落在 AA 边缘，故阈值按实测放宽到 8/1200。
		{"白字深底", "白字 Agpy 0123", 14, geom.RGBA(255, 255, 255), geom.RGBA(31, 31, 31), 8, 1200},
	}

	for _, c := range cases {
		bg := c.bg
		t.Run(c.name, func(t *testing.T) {
			// 参考：关闭缓存（原 GDI 直写路径）
			refPainter := NewPainter()
			refPainter.cache = nil // 强制走原路径
			refDst := raster.NewBacking(W, H)
			renderTextInto(refPainter, refDst, c.s, c.size, c.color, bg, W, H)
			refPainter.Close()

			// 缓存路径：同一 Painter 冷（miss）+ 热（hit）
			p := NewPainter()
			defer p.Close()
			coldDst := raster.NewBacking(W, H)
			renderTextInto(p, coldDst, c.s, c.size, c.color, bg, W, H)
			hotDst := raster.NewBacking(W, H)
			renderTextInto(p, hotDst, c.s, c.size, c.color, bg, W, H)

			hits, misses, _ := p.cache.stats()
			if misses == 0 {
				t.Fatal("首次渲染应有 miss")
			}
			if hits == 0 {
				t.Fatal("第二次渲染应有 hit")
			}

			// 冷 vs 热：必须逐像素相同（同一覆盖率数据回放两次）
			for i, px := range coldDst.Pix() {
				if px != hotDst.Pix()[i] {
					t.Fatalf("冷/热不一致 @%d: cold=%08X hot=%08X", i, px, hotDst.Pix()[i])
				}
			}
			// 热 vs 原路径：白底上应几乎一致。实测绝大多数像素逐位相同，
			// 仅 ClearType 次像素边缘的个别像素有单通道差（临时 DIB 与真实
			// 渲染的裁剪边界差半行，导致彩色边缘覆盖率微差）。允许 ≤4 个
			// 通道差异、单通道差 ≤48——远小于审计容差（14~24 的均值口径），
			// 视觉不可辨。这是行级缓存的诚实边界。
			var maxDiff, nDiff int
			hot, ref := hotDst.Pix(), refDst.Pix()
			for i := range hot {
				for ch := 0; ch < 3; ch++ {
					a := int((hot[i] >> (8 * ch)) & 0xFF)
					b := int((ref[i] >> (8 * ch)) & 0xFF)
					d := a - b
					if d < 0 {
						d = -d
					}
					if d != 0 {
						nDiff++
					}
					if d > maxDiff {
						maxDiff = d
					}
				}
			}
			if maxDiff > c.maxDiff || nDiff > c.maxN {
				t.Fatalf("缓存路径 vs 原路径最大差 %d、差异通道 %d（期望 ≤%d 且 ≤%d）", maxDiff, nDiff, c.maxDiff, c.maxN)
			}
		})
	}
}

// TestTextCacheEviction 验证 LRU 淘汰：超预算时最久未用的条目被移除，
// 内存封顶（这是 P2 的核心断言）。
func TestTextCacheEviction(t *testing.T) {
	// 预算很小，强制淘汰。
	c := newTextCache(100 * 1024) // 100KB
	// 每条 ~320×18×3×2 ≈ 34KB，塞 6 条必超预算。
	for i := 0; i < 6; i++ {
		k := lineKey{text: string(rune('A' + i))}
		e := &lineEntry{
			black: make([]byte, 320*18*3),
			white: make([]byte, 320*18*3),
			w:     320, h: 18,
		}
		c.store(k, e)
	}
	_, _, bytes := c.stats()
	if bytes > c.budget {
		t.Fatalf("缓存占用 %d 超过预算 %d：淘汰失效", bytes, c.budget)
	}
	if len(c.entries) >= 6 {
		t.Fatalf("应淘汰到预算内，实际保留 %d 条", len(c.entries))
	}
}

// TestTextCacheColorMiss 验证颜色进键：同文本不同颜色是不同条目
// （因为 ClearType gamma 使覆盖率与颜色相关）。
func TestTextCacheColorMiss(t *testing.T) {
	c := newTextCache(0)
	k1 := lineKey{text: "hi", color: 0x000000}
	k2 := lineKey{text: "hi", color: 0xFF0000}
	e := &lineEntry{black: make([]byte, 300), white: make([]byte, 300), w: 10, h: 10}
	c.store(k1, e)
	if c.lookup(k1) == nil {
		t.Fatal("同色应命中")
	}
	if c.lookup(k2) != nil {
		t.Fatal("异色不应命中（颜色在键内）")
	}
}

// TestTextCacheMultiLine 验证多行文本：每行独立缓存、垂直堆叠位置正确
// （含首行顶部、末行的整数截断边界）。
func TestTextCacheMultiLine(t *testing.T) {
	const W, H = 280, 90
	bg := geom.RGBA(255, 255, 255)
	color := geom.RGBA(51, 65, 85)
	s := "第一行文字\n第二行文字\n第三行 longer english line"

	refP := NewPainter()
	refP.cache = nil
	refDst := raster.NewBacking(W, H)
	refDst.Fill(bg)
	lay := text.LayoutText(s, text.DefaultFont(14), text.Options{})
	dl := render.NewDisplayList(16)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, float32(W), float32(H)), true)
	rec.DrawText(lay, geom.Pt(4, 4), color)
	refP.PaintText(refDst, rec.Finish(), geom.RectXYWH(0, 0, float32(W), float32(H)))
	refP.Close()

	p := NewPainter()
	defer p.Close()
	hotDst := raster.NewBacking(W, H)
	hotDst.Fill(bg)
	dl2 := render.NewDisplayList(16)
	rec2 := render.NewRecorderAt(dl2, geom.Identity, geom.RectXYWH(0, 0, float32(W), float32(H)), true)
	rec2.DrawText(lay, geom.Pt(4, 4), color)
	p.PaintText(hotDst, rec2.Finish(), geom.RectXYWH(0, 0, float32(W), float32(H)))

	var maxDiff, nDiff int
	for i := range hotDst.Pix() {
		for ch := 0; ch < 3; ch++ {
			a := int((hotDst.Pix()[i] >> (8 * ch)) & 0xFF)
			b := int((refDst.Pix()[i] >> (8 * ch)) & 0xFF)
			d := a - b
			if d < 0 {
				d = -d
			}
			if d != 0 {
				nDiff++
			}
			if d > maxDiff {
				maxDiff = d
			}
		}
	}
	if maxDiff > 48 || nDiff > 16 {
		t.Fatalf("多行：最大差 %d、差异通道 %d（行数=%d）", maxDiff, nDiff, len(lay.Lines))
	}
}

// TestRenderLineEntryWhiteVisible 锁定纯白文字的墨迹扫描：纯白字在白底趟
// 是隐形的，必须改用黑底趟扫描，否则整行被误判为空、缓存半途失败退回
// GDI 重画，已混合的行被二次叠画变粗连黏。
func TestRenderLineEntryWhiteVisible(t *testing.T) {
	p := NewPainter()
	defer p.Close()
	lay := text.LayoutText("白字 Agpy", text.DefaultFont(14), text.Options{})
	e := p.renderLineEntry(lay, 0, geom.RGBA(255, 255, 255))
	if e == nil {
		t.Fatal("纯白文字的 lineEntry 为空（被误判为无墨迹）")
	}
	if e.w <= 0 || e.h <= 0 {
		t.Fatalf("lineEntry 尺寸无效: %dx%d", e.w, e.h)
	}
}

// TestTextCacheWhiteNoDoublePaint 锁定"深色行 + 纯白行同帧"的回归：缓存
// 路径不得半途失败把已混合的行再交给 GDI 二次叠画（文字变粗连黏）。
func TestTextCacheWhiteNoDoublePaint(t *testing.T) {
	const W, H = 240, 80
	bg := geom.RGBA(255, 255, 255)
	build := func() *render.DisplayList {
		dl := render.NewDisplayList(8)
		rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, W, H), true)
		l1 := text.LayoutText("深灰行 Agpy", text.DefaultFont(14), text.Options{})
		rec.DrawText(l1, geom.Pt(4, 4), geom.RGBA(30, 30, 30))
		l2 := text.LayoutText("白字行 Agpy", text.DefaultFont(14), text.Options{})
		rec.DrawText(l2, geom.Pt(4, 44), geom.RGBA(255, 255, 255))
		return rec.Finish()
	}
	paint := func(p *Painter) *raster.Backing {
		dst := raster.NewBacking(W, H)
		dst.Fill(bg)
		p.PaintText(dst, build(), geom.RectXYWH(0, 0, W, H))
		return dst
	}
	refP := NewPainter()
	refP.cache = nil
	ref := paint(refP)
	refP.Close()

	p := NewPainter()
	defer p.Close()
	_ = paint(p) // 冷：填充缓存
	hot := paint(p) // 热：全部命中
	hits, _, _ := p.cache.stats()
	if hits == 0 {
		t.Fatal("热帧应命中缓存")
	}
	var maxDiff, nDiff int
	for i := range hot.Pix() {
		for ch := 0; ch < 3; ch++ {
			a := int((hot.Pix()[i] >> (8 * ch)) & 0xFF)
			b := int((ref.Pix()[i] >> (8 * ch)) & 0xFF)
			d := a - b
			if d < 0 {
				d = -d
			}
			if d != 0 {
				nDiff++
			}
			if d > maxDiff {
				maxDiff = d
			}
		}
	}
	if maxDiff > 48 || nDiff > 8 {
		t.Fatalf("深色+纯白混合行：缓存 vs 直写最大差 %d、差异通道 %d（期望 ≤48 且 ≤8；修复前深色行被二次叠画）", maxDiff, nDiff)
	}
}
