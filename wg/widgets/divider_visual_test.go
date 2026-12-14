package widgets

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Divider 视觉像素用例：线色 = Color.Split、1px 墨迹行、dashed 3/2、
// dotted 1/1、带文字线段顶边压在容器垂直中线（translateY(50%) quirk）。

type dividerVisualEntry struct {
	build func(*ui.BuildContext) *scene.Node
	pos   geom.Point
}

type dividerVisualPage struct {
	ui.Base
	entries []dividerVisualEntry
}

func (p *dividerVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	for _, e := range p.entries {
		n := e.build(ctx)
		n.SetStackPosition(e.pos).SetPositionKeepSize(true)
		st.Add(n)
	}
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(theme.Light().Color.Surface)}, st)
	root.SetSize2(460, 220)
	return root
}

// dividerAt 固定宽 400 的分隔线（Stack 绝对定位不吃 margin，显式清零）。
func dividerAt(d *Divider, w float32) func(*ui.BuildContext) *scene.Node {
	return func(ctx *ui.BuildContext) *scene.Node {
		n := d.Build(ctx)
		n.SetWidth(w)
		n.SetMargin(geom.Insets{})
		return n
	}
}

func dividerRender(t *testing.T, entries []dividerVisualEntry) rasterBacking {
	t.Helper()
	th := theme.Light()
	th.Color.Split = geom.RGBA(20, 20, 20) // 高对比，便于游程判定
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(460, 220)
	c.MountWidget(&dividerVisualPage{entries: entries})
	frame(t, c)
	return c.Snapshot()
}

// dividerLineStats 统计一行上墨迹像素占比与墨迹游程数。
func dividerLineStats(img rasterBacking, y, x0, w int, ink uint32) (ratio float64, runs int) {
	row := img.Row(y)
	n := 0
	prev := false
	for x := x0; x < x0+w; x++ {
		on := row[x] == ink
		if on {
			n++
			if !prev {
				runs++
			}
		}
		prev = on
	}
	return float64(n) / float64(w), runs
}

func TestDividerVisualPixels(t *testing.T) {
	split := geom.RGBA(20, 20, 20)
	ink := avColor(split)
	surface := avColor(theme.Light().Color.Surface)
	img := dividerRender(t, []dividerVisualEntry{
		{dividerAt(&Divider{}, 400), geom.Pt(20, 20)},
		{dividerAt(&Divider{Dashed: true}, 400), geom.Pt(20, 50)},
		{dividerAt(&Divider{Variant: DividerVariantDotted}, 400), geom.Pt(20, 80)},
		{dividerAt(&Divider{Text: "标题"}, 400), geom.Pt(20, 110)},
		{dividerAt(&Divider{}, 400), geom.Pt(20, 140.57)},
		{dividerAt(&Divider{Color: geom.RGBA(0x7C, 0xB3, 0x05)}, 400), geom.Pt(20, 170)},
	})

	t.Run("实线1px墨迹行", func(t *testing.T) {
		if got := avPix(img, 100, 20); got != ink {
			t.Fatalf("实线像素 = %08X，应 Split %08X", got, ink)
		}
		if got := avPix(img, 100, 21); got == ink {
			t.Fatalf("实线下方 y=21 仍有墨迹（应只 1px）")
		}
	})

	t.Run("虚线3实2空", func(t *testing.T) {
		ratio, runs := dividerLineStats(img, 50, 20, 400, ink)
		if ratio < 0.55 || ratio > 0.65 {
			t.Fatalf("dashed 覆盖率 %.3f，应≈0.60（3 实/2 空）", ratio)
		}
		if runs < 60 {
			t.Fatalf("dashed 墨迹游程 %d，应≈80", runs)
		}
	})

	t.Run("点线1实1空", func(t *testing.T) {
		ratio, runs := dividerLineStats(img, 80, 20, 400, ink)
		if ratio < 0.45 || ratio > 0.55 {
			t.Fatalf("dotted 覆盖率 %.3f，应≈0.50", ratio)
		}
		if runs < 150 {
			t.Fatalf("dotted 墨迹游程 %d，应≈200", runs)
		}
	})

	t.Run("分数坐标细线吸附单行", func(t *testing.T) {
		// 布局 y=140.57：Hairline 吸附后整条 1px 线占单行（round(140.57)=141），
		// 不再被 AA 拆成相邻两行各半。
		row := int(math.Round(140.57))
		if got := avPix(img, 100, row); got != ink {
			t.Fatalf("吸附行 y=%d 像素 = %08X，应 Split %08X", row, got, ink)
		}
		if avPix(img, 100, row-1) == ink || avPix(img, 100, row+1) == ink {
			t.Fatalf("吸附行上下仍有墨迹（线被拆行）")
		}
	})

	t.Run("自定义线色", func(t *testing.T) {
		green := avColor(geom.RGBA(0x7C, 0xB3, 0x05))
		if got := avPix(img, 100, 170); got != green {
			t.Fatalf("自定义绿线像素 = %08X，应 %08X", got, green)
		}
	})

	t.Run("带文字线顶压中线", func(t *testing.T) {
		// 25.14 高的行里线顶在 12.57：1px 线跨两行亚像素（同 Chrome 边框
		// AA），取最暗行判位置。
		lineRow, darkest := -1, uint32(0xFF)
		for off := 0; off < 27; off++ {
			px := avPix(img, 30, 110+off)
			if r := px & 0xFF; r < darkest {
				darkest, lineRow = r, off
			}
		}
		if lineRow != 12 && lineRow != 13 {
			t.Fatalf("左线段最暗行偏移 = %d，应 12/13（25.14/2）", lineRow)
		}
		if darkest > 0x80 {
			t.Fatalf("线段墨迹过淡（最暗 %02X），未见线", darkest)
		}
		// 标题文字存在（居中区域有深色字形像素）。
		textPix := 0
		for y := 110; y < 136; y++ {
			for x := 160; x < 260; x++ {
				if avPix(img, x, y) != surface {
					textPix++
				}
			}
		}
		if textPix < 40 {
			t.Fatalf("标题区域深色像素 %d < 40（文字未渲染）", textPix)
		}
	})
}
