//go:build windows

package gdi

import (
	"fmt"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// TestTextDescenderNotClipped 断言字形墨迹不被行盒裁剪：基线以下的降部
// 必须上屏。修复前命令矩形取 Layout.Size（行盒），且默认行高 1.2×字号
// 小于 GDI 字形单元，整数原点时裁剪线正好落在基线，g/p/y 降部整段丢失。
// 覆盖默认行高与显式压缩行距（字形单元高于行盒）两种情形，缓存开关
// 两条路径都必须在场。
func TestTextDescenderNotClipped(t *testing.T) {
	const W, H = 160, 80
	bg := geom.RGBA(255, 255, 255)
	ink := geom.RGBA(0, 0, 0)
	cases := []struct {
		name string
		src  string
		opts text.Options
	}{
		{"默认行高", "Agpy", text.Options{}},
		{"压缩行距 1.0", "Agpy", text.Options{LineHeight: 1.0}},
		{"压缩行距 1.2", "Agpy", text.Options{LineHeight: 1.2}},
		{"多行末行降部", "Ag\npy", text.Options{LineHeight: 1.0}},
	}
	for _, tc := range cases {
		for _, cacheOn := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/cache=%v", tc.name, cacheOn), func(t *testing.T) {
				p := NewPainter()
				if !cacheOn {
					p.cache = nil
				}
				defer p.Close()
				lay := text.LayoutText(tc.src, text.DefaultFont(14), tc.opts)
				dst := raster.NewBacking(W, H)
				dst.Fill(bg)
				dl := render.NewDisplayList(8)
				clip := geom.RectXYWH(0, 0, W, H)
				rec := render.NewRecorderAt(dl, geom.Identity, clip, true)
				rec.DrawText(lay, geom.Pt(4, 4), ink)
				n := p.PaintText(dst, rec.Finish(), clip)
				if n == 0 {
					t.Fatal("没有绘制任何文字行")
				}

				last := lay.Lines[len(lay.Lines)-1]
				// 末行基线：line.Baseline 已含行前缀，设备空间 y=int32(origin+Baseline)。
				baseline := int(4 + last.Baseline)
				if !inkBelow(dst, baseline, H) {
					t.Fatalf("末行基线 %d 之下无墨迹：降部被行盒裁剪（layoutH=%v paintH=%v）",
						baseline, lay.Size.H, lay.PaintHeight())
				}
			})
		}
	}
}

// inkBelow 报告 [baseline, baseline+6) 行内是否有非背景像素。
func inkBelow(dst *raster.Backing, baseline, h int) bool {
	for y := baseline; y < baseline+6 && y < h; y++ {
		row := dst.Row(y)
		for x := 0; x < dst.W(); x++ {
			if row[x] != 0xFFFFFFFF {
				return true
			}
		}
	}
	return false
}
