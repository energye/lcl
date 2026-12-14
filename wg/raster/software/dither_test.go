package software

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// 渐变 4×4 Bayer 抖动（Blink 屏幕语义）：1024px 黑→白渐变在 8bit
// 输出上无抖动时每级平铺 ~4 列（banding）；抖动后同值游程被打散。

func gradientRow(dither bool) []uint8 {
	render.SetDither(dither)
	defer render.SetDither(true)
	b := newDst(1024, 8)
	sh := render.NewLinearGradient(geom.Pt(0, 0), geom.Pt(1024, 0),
		render.Stop{Offset: 0, Color: geom.RGBA(0, 0, 0)},
		render.Stop{Offset: 1, Color: geom.RGBA(255, 255, 255)})
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(0, 0, 1024, 8), render.FillWith(sh))
	})
	draw(dl, b)
	out := make([]uint8, 1024)
	for x := 0; x < 1024; x++ {
		out[x] = uint8(b.Pix()[4*b.W()+x] >> 16) // R（BGRA 预乘：不透明即原值）
	}
	return out
}

func runStats(vals []uint8) (avg, max int) {
	runs, n := 0, 1
	for i := 1; i < len(vals); i++ {
		if vals[i] == vals[i-1] {
			n++
			continue
		}
		runs++
		if n > max {
			max = n
		}
		n = 1
	}
	runs++
	if n > max {
		max = n
	}
	return len(vals) / runs, max
}

func TestGradientDither(t *testing.T) {
	plain := gradientRow(false)
	avg0, _ := runStats(plain)
	if avg0 < 3 {
		t.Fatalf("无抖动渐变平均同值游程 = %d，期望 ≈4（banding 基线）", avg0)
	}
	// 抖动能打散游程（振幅 1 级 + 4×4 相位；个别级数处仍可能连续）。
	if plain[0] != 0 || plain[1023] < 250 {
		t.Fatalf("渐变端色异常：%d..%d", plain[0], plain[1023])
	}
	render.SetDither(true)
	dithered := gradientRow(true)
	avg1, max1 := runStats(dithered)
	if avg1 >= avg0 {
		t.Fatalf("抖动后平均游程 %d 未小于无抖动 %d", avg1, avg0)
	}
	if max1 > 4 {
		t.Fatalf("抖动后最长同值游程 %d > 4", max1)
	}
	// A/B：关闭抖动应稳定复现无抖动输出（字节等价）。
	offA := gradientRow(false)
	offB := gradientRow(false)
	for i := range offA {
		if offA[i] != offB[i] {
			t.Fatalf("关闭抖动输出不稳定：x=%d %d vs %d", i, offA[i], offB[i])
		}
	}
}
