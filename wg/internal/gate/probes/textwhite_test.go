//go:build gateprobe && windows

package probes

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/gdi"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// TestProbeTextWhiteCache 覆盖白色文字的行缓存回退修复：
//
//  1. 正确性：纯白文字必须进入行缓存（修复前白底趟扫描误判空行、整帧
//     退回 GDI，已混合的行被二次叠画变粗连黏）；深色行 + 纯白行同帧时，
//     缓存热回放与关闭缓存的 GDI 直写近似逐像素一致；
//  2. §6A：100 行（半数为纯白）热回放成本不回归。
func TestProbeTextWhiteCache(t *testing.T) {
	const W, H = 240, 80
	bg := geom.RGBA(255, 255, 255)
	dark := geom.RGBA(30, 30, 30)
	white := geom.RGBA(255, 255, 255)

	build := func() *render.DisplayList {
		dl := render.NewDisplayList(8)
		rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, W, H), true)
		l1 := text.LayoutText("深灰行 Agpy", text.DefaultFont(14), text.Options{})
		rec.DrawText(l1, geom.Pt(4, 4), dark)
		l2 := text.LayoutText("白字行 Agpy", text.DefaultFont(14), text.Options{})
		rec.DrawText(l2, geom.Pt(4, 44), white)
		return rec.Finish()
	}
	paint := func(p *gdi.Painter) *raster.Backing {
		dst := raster.NewBacking(W, H)
		dst.Fill(bg)
		p.PaintText(dst, build(), geom.RectXYWH(0, 0, W, H))
		return dst
	}

	// 纯白文字必须能命中行缓存（修复前每次都是回退）。
	whiteOnly := func() *render.DisplayList {
		dl := render.NewDisplayList(8)
		rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, W, H), true)
		lay := text.LayoutText("白字 Agpy", text.DefaultFont(14), text.Options{})
		rec.DrawText(lay, geom.Pt(4, 4), white)
		return rec.Finish()
	}
	wp := gdi.NewPainter()
	wdst := raster.NewBacking(W, H)
	wdst.Fill(bg)
	wp.PaintText(wdst, whiteOnly(), geom.RectXYWH(0, 0, W, H))
	wp.PaintText(wdst, whiteOnly(), geom.RectXYWH(0, 0, W, H))
	whits, _, _ := wp.TextCacheStats()
	wp.Close()
	if whits == 0 {
		t.Fatal("纯白文字未进入行缓存（仍走 GDI 回退）")
	}

	t.Setenv("WG_TEXT_CACHE", "0")
	refP := gdi.NewPainter()
	ref := paint(refP)
	refP.Close()

	t.Setenv("WG_TEXT_CACHE", "1")
	p := gdi.NewPainter()
	defer p.Close()
	_ = paint(p)    // 冷帧：填充缓存
	hot := paint(p) // 热帧：全部命中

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
	if maxDiff > 8 || nDiff > 1200 {
		t.Fatalf("深色+纯白混合行：缓存热回放 vs 直写最大差 %d、差异通道 %d（期望 ≤8 且 ≤1200）", maxDiff, nDiff)
	}

	// ── §6A：100 行（半数为纯白）热回放 ──────────────────────────
	const BW, BH = 900, 2600
	big := raster.NewBacking(BW, BH)
	big.Fill(bg)
	clip := geom.RectXYWH(0, 0, BW, BH)
	dl := render.NewDisplayList(256)
	rec := render.NewRecorderAt(dl, geom.Identity, clip, true)
	for i := 0; i < 100; i++ {
		s := fmt.Sprintf("第 %d 行：订单 Agpy 金额 ¥1,200.00", i)
		lay := text.LayoutText(s, text.DefaultFont(14), text.Options{})
		c := dark
		if i%2 == 1 {
			c = white
		}
		rec.DrawText(lay, geom.Pt(16, float32(16+i*24)), c)
	}
	frozen := rec.Finish()
	if n := p.PaintText(big, frozen, clip); n != 100 {
		t.Fatalf("首帧绘制行 %d，期望 100", n)
	}
	samples := make([]time.Duration, 0, 9)
	for i := 0; i < 9; i++ {
		start := time.Now()
		if n := p.PaintText(big, frozen, clip); n != 100 {
			t.Fatalf("热回放绘制行 %d，期望 100", n)
		}
		samples = append(samples, time.Since(start))
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	med := samples[len(samples)/2]
	const hotLimit = 20 * time.Millisecond
	if med > hotLimit {
		t.Fatalf("100 行热回放中位 %v，阈值 %v", med, hotLimit)
	}
	t.Logf("100 行（含纯白）热回放中位 %v", med)
}
