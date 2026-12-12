//go:build gateprobe && windows

package probes

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/textdraw"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// TestProbeTextWhiteCache 覆盖白色文字的引擎字形通道：
//
//  1. 正确性：深底上的纯白文字必须出可见墨迹，且重复渲染命中图集；
//  2. §6A：100 行（半数为纯白）热回放成本不回归。
func TestProbeTextWhiteCache(t *testing.T) {
	const W, H = 240, 80
	bg := geom.RGBA(30, 30, 30)
	white := geom.RGBA(255, 255, 255)

	whiteOnly := func() *render.DisplayList {
		dl := render.NewDisplayList(8)
		rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, W, H), true)
		lay := text.LayoutText("白字 Agpy", text.DefaultFont(14), text.Options{})
		rec.DrawText(lay, geom.Pt(4, 4), white)
		return rec.Finish()
	}
	p := textdraw.New()
	dst := raster.NewBacking(W, H)
	dst.Fill(bg)
	if n := p.PaintText(dst, whiteOnly(), geom.RectXYWH(0, 0, W, H), true); n == 0 {
		t.Fatal("纯白文字没有绘制")
	}
	bright := 0
	for y := 0; y < H; y++ {
		row := dst.Row(y)
		for x := 0; x < W; x++ {
			if row[x]&0xFF > 200 && row[x]>>24 == 255 {
				bright++
			}
		}
	}
	if bright < 10 {
		t.Fatalf("深底纯白文字墨迹过少: %d", bright)
	}
	dst.Fill(bg)
	p.PaintText(dst, whiteOnly(), geom.RectXYWH(0, 0, W, H), true)
	if hits, _, _ := p.TextCacheStats(); hits == 0 {
		t.Fatal("纯白文字重复渲染未命中图集")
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
		c := geom.RGBA(240, 240, 240)
		if i%2 == 1 {
			c = white
		}
		rec.DrawText(lay, geom.Pt(16, float32(16+i*24)), c)
	}
	frozen := rec.Finish()
	if n := p.PaintText(big, frozen, clip, true); n != 100 {
		t.Fatalf("首帧绘制行 %d，期望 100", n)
	}
	samples := make([]time.Duration, 0, 9)
	for i := 0; i < 9; i++ {
		start := time.Now()
		if n := p.PaintText(big, frozen, clip, true); n != 100 {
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
	t.Logf("100 行热回放中位 %v", med)
}
