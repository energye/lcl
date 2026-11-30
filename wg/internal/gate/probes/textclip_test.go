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

// TestProbeTextGlyphClip 覆盖文字绘制矩形改动（行盒 ∪ 末行字形单元）：
//
//  1. 正确性：基线以下的降部必须上屏——默认行高与显式压缩行距
//     （字形单元高于行盒）都要成立，缓存开/关两条路径都验证；
//  2. §6A：100 条不同文本的批量回放成本不回归（热缓存中位耗时）。
func TestProbeTextGlyphClip(t *testing.T) {
	bg := geom.RGBA(255, 255, 255)
	ink := geom.RGBA(20, 30, 40)

	// ── 正确性：降部不被行盒裁剪 ──────────────────────────────────
	for _, tc := range []struct {
		name string
		opts text.Options
	}{
		{"默认行高", text.Options{}},
		{"压缩行距1.0", text.Options{LineHeight: 1.0}},
	} {
		for _, cacheOn := range []bool{false, true} {
			if cacheOn {
				t.Setenv("WG_TEXT_CACHE", "1")
			} else {
				t.Setenv("WG_TEXT_CACHE", "0")
			}
			p := gdi.NewPainter()
			dst := raster.NewBacking(120, 60)
			dst.Fill(bg)
			lay := text.LayoutText("Agpy", text.DefaultFont(14), tc.opts)
			clip := geom.RectXYWH(0, 0, 120, 60)
			dl := render.NewDisplayList(8)
			rec := render.NewRecorderAt(dl, geom.Identity, clip, true)
			rec.DrawText(lay, geom.Pt(4, 4), ink)
			if n := p.PaintText(dst, rec.Finish(), clip); n == 0 {
				t.Fatalf("%s/cache=%v：没有绘制文字", tc.name, cacheOn)
			}
			baseline := int(4 + lay.Lines[0].Baseline)
			gotInk := false
			for y := baseline; y < baseline+6 && y < 60; y++ {
				row := dst.Row(y)
				for x := 0; x < 120; x++ {
					if row[x] != 0xFFFFFFFF {
						gotInk = true
						break
					}
				}
				if gotInk {
					break
				}
			}
			if !gotInk {
				t.Fatalf("%s/cache=%v：基线 %d 以下无墨迹，降部被裁剪（layoutH=%v paintH=%v）",
					tc.name, cacheOn, baseline, lay.Size.H, lay.PaintHeight())
			}
			p.Close()
		}
	}

	// ── §6A：100 条文本批量回放 ──────────────────────────────────
	const W, H = 900, 2600
	p := gdi.NewPainter()
	defer p.Close()
	dst := raster.NewBacking(W, H)
	dst.Fill(bg)
	clip := geom.RectXYWH(0, 0, W, H)
	dl := render.NewDisplayList(256)
	rec := render.NewRecorderAt(dl, geom.Identity, clip, true)
	for i := 0; i < 100; i++ {
		s := fmt.Sprintf("第 %d 行：订单 Agpy 金额 ¥1,200.00", i)
		lay := text.LayoutText(s, text.DefaultFont(14), text.Options{})
		rec.DrawText(lay, geom.Pt(16, float32(16+i*24)), ink)
	}
	frozen := rec.Finish()

	// 预热：首帧冷缓存（GDI 两趟光栅），随后进入命中回放。
	if n := p.PaintText(dst, frozen, clip); n != 100 {
		t.Fatalf("首帧绘制行 %d，期望 100", n)
	}
	samples := make([]time.Duration, 0, 9)
	for i := 0; i < 9; i++ {
		start := time.Now()
		if n := p.PaintText(dst, frozen, clip); n != 100 {
			t.Fatalf("热回放绘制行 %d，期望 100", n)
		}
		samples = append(samples, time.Since(start))
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	med := samples[len(samples)/2]
	// 阈值 20ms：实测热回放中位 4~11ms（机器负载抖动的上界）；关闭行缓存
	// 退回 GDI 每帧重光栅约 22ms（220µs/行），仍会被拦下。
	const hotLimit = 20 * time.Millisecond
	if med > hotLimit {
		t.Fatalf("100 行热回放中位 %v，阈值 %v", med, hotLimit)
	}
	t.Logf("100 行热回放中位 %v", med)
}
