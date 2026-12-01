package textdraw

import (
	"github.com/energye/lcl/wg/text"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
	"github.com/golang/freetype/raster"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// lcd.go：ClearType 式次像素字形（纯 Go，方案 B）。
//
// FreeType 字形在 3× 横向分辨率下光栅化，按 LCD FIR（1,2,1）下采样为
// 每像素 R/G/B 三个覆盖率；混合时逐通道 source-over，得到 native
// ClearType 同类的彩边与锐度。DirectWrite 的 GASP/gamma 细节仍不同，
// 验收按数值阈值（bbox/墨迹面积/平均色差），不承诺逐像素一致。

// lcdHinting 是 LCD 光栅采用的 hinting 策略。DirectWrite 的自然渲染更接近
// 无 hint（hinting 会把小字号拉成块状）；开启 Full 可作对照。
const lcdHinting = font.HintingNone

// renderLCDMask 生成一个字形的 ClearType 式三通道覆盖率蒙版。
//
// fx 是 1/4 像素笔位（0..3）。mask 为 w*h*3（R,G,B 交错），xoff/yoff
// 相对基线笔位（设备像素）。
func renderLCDMask(face *tsfont.Face, gid uint32, sizePx float32, fx int8) (mask []uint8, w, h, xoff, yoff int, ok bool) {
	file, index, ok := text.FaceLocation(face)
	if !ok || sizePx < 1 {
		return nil, 0, 0, 0, 0, false
	}
	tt := ttFontFor(file, index)
	if tt == nil {
		return nil, 0, 0, 0, 0, false
	}

	ttRenderMu.Lock()
	defer ttRenderMu.Unlock()
	var buf truetype.GlyphBuf
	if err := buf.Load(tt, fixed.I(int(sizePx)), truetype.Index(gid), lcdHinting); err != nil {
		return nil, 0, 0, 0, 0, false
	}
	sub := fixed.Int26_6(int(fx) * 16) // 1/4 px
	xmin := int(sub+buf.Bounds.Min.X) >> 6
	ymin := int(-buf.Bounds.Max.Y) >> 6
	xmax := int(sub+buf.Bounds.Max.X+63) >> 6
	ymax := int(-buf.Bounds.Min.Y+63) >> 6
	w, h = xmax-xmin, ymax-ymin
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, 0, 0, 0, 0, false
	}
	w3 := w * 3

	var rz raster.Rasterizer
	rz.SetBounds(w3, h)
	alpha := newAlpha(w3, h)
	drawContours(&rz, &buf, sub, fixed.Int26_6(-xmin<<6), fixed.Int26_6(-ymin<<6), 3)
	rz.Rasterize(raster.NewAlphaSrcPainter(alpha))

	mask = make([]uint8, w*h*3)
	for y := 0; y < h; y++ {
		row := alpha.Pix[y*alpha.Stride:]
		get := func(k int) int {
			if k < 0 {
				k = 0
			}
			if k >= w3 {
				k = w3 - 1
			}
			return int(row[k])
		}
		for x := 0; x < w; x++ {
			i := 3 * x
			// LCD FIR [1,2,1]/4：每通道取相邻子像素的加权和。
			cr := uint8((get(i-1) + 2*get(i) + get(i+1)) / 4)
			cg := uint8((get(i) + 2*get(i+1) + get(i+2)) / 4)
			cb := uint8((get(i+1) + 2*get(i+2) + get(i+3)) / 4)
			o := (y*w + x) * 3
			mask[o], mask[o+1], mask[o+2] = cr, cg, cb
		}
	}
	return mask, w, h, xmin, ymin, true
}
