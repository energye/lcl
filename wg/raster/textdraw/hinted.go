package textdraw

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"sync"

	"github.com/energye/lcl/wg/text"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
	"github.com/golang/freetype/raster"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// hinted.go：TTF/TTC 字形蒙版走 FreeType 端口的 TrueType hinting 光栅。
//
// 无 hinting 的轮廓光栅在小字号下笔画不落像素网格，和系统 native
// （GDI/DirectWrite 的 GridFit/ClearType 共享同一套 TrueType 指令）观感
// 差距明显。这里与 Skia/Flutter 的 FreeType 后端同源：typesetting 负责
// shaping/度量，字形像素由 hinted raster 生成；CFF/解析失败时回退轮廓光栅。

var hintedFonts struct {
	sync.Mutex
	m map[string]*truetype.Font // key = file#index
}

// hintableCache 记录某 face 是否能走 TrueType hinting（TTF/TTC + 可解析）。
var hintableCache struct {
	sync.RWMutex
	m map[*tsfont.Face]bool
}

// canHint 判断 face 是否可走 FreeType hinting（带缓存，PaintText 热路径调用）。
func canHint(face *tsfont.Face) bool {
	if face == nil {
		return false
	}
	hintableCache.RLock()
	v, ok := hintableCache.m[face]
	hintableCache.RUnlock()
	if ok {
		return v
	}
	file, index, ok := text.FaceLocation(face)
	v = ok && ttFontFor(file, index) != nil
	hintableCache.Lock()
	if hintableCache.m == nil {
		hintableCache.m = make(map[*tsfont.Face]bool, 8)
	}
	hintableCache.m[face] = v
	hintableCache.Unlock()
	return v
}

// Warmup 预热 hinted 字体解析与光栅（容器初始化阶段调用，移出首帧计时）。
func Warmup() {
	lay := text.LayoutText("Aa中 123", text.DefaultFont(14), text.Options{})
	for _, line := range lay.Lines {
		for _, g := range line.Glyphs {
			if g.Face == nil {
				continue
			}
			if file, index, ok := text.FaceLocation(g.Face); ok && ttFontFor(file, index) != nil {
				_, _, _, _, _, _ = renderHintedMask(g.Face, g.GID, 14, 0)
			}
			return
		}
	}
}

// ttRenderMu 串行化 hinting 光栅（truetype.Font 的 hint 执行器非并发安全）。
var ttRenderMu sync.Mutex

// ttFontFor 加载（并缓存）字体文件中的指定 face。
func ttFontFor(file string, index int) *truetype.Font {
	key := fmt.Sprintf("%s#%d", file, index)
	hintedFonts.Lock()
	defer hintedFonts.Unlock()
	if f := hintedFonts.m[key]; f != nil {
		return f
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	if len(data) >= 4 && string(data[:4]) == "ttcf" {
		data, err = extractTTCFace(data, index)
		if err != nil {
			return nil
		}
	}
	f, err := truetype.Parse(data)
	if err != nil {
		return nil
	}
	if hintedFonts.m == nil {
		hintedFonts.m = make(map[string]*truetype.Font, 8)
	}
	hintedFonts.m[key] = f
	return f
}

// extractTTCFace 把 TTC 中指定 face 重写为独立 sfnt（表目录偏移重算）。
func extractTTCFace(data []byte, index int) ([]byte, error) {
	n := int(binary.BigEndian.Uint32(data[8:12]))
	if index < 0 || index >= n {
		return nil, fmt.Errorf("ttc index %d/%d", index, n)
	}
	off := int(binary.BigEndian.Uint32(data[12+4*index:]))
	numTables := int(binary.BigEndian.Uint16(data[off+4:]))
	dirLen := 12 + 16*numTables
	out := make([]byte, dirLen)
	copy(out[:12], data[off:off+12])
	pos := dirLen
	for i := 0; i < numTables; i++ {
		rec := off + 12 + 16*i
		tag := binary.BigEndian.Uint32(data[rec:])
		checksum := binary.BigEndian.Uint32(data[rec+4:])
		toff := int(binary.BigEndian.Uint32(data[rec+8:]))
		tlen := int(binary.BigEndian.Uint32(data[rec+12:]))
		if pos%4 != 0 {
			pad := 4 - pos%4
			out = append(out, make([]byte, pad)...)
			pos += pad
		}
		newOff := pos
		out = append(out, data[toff:toff+tlen]...)
		pos += tlen
		dst := 12 + 16*i
		binary.BigEndian.PutUint32(out[dst:], tag)
		binary.BigEndian.PutUint32(out[dst+4:], checksum)
		binary.BigEndian.PutUint32(out[dst+8:], uint32(newOff))
		binary.BigEndian.PutUint32(out[dst+12:], uint32(tlen))
	}
	return out, nil
}

// renderHintedMask 用 TrueType hinting 渲染一个字形到覆盖率蒙版。
//
// sizePx 是 em 的像素尺寸（含 DPI 与矩阵缩放）；fx 是 1/4 像素笔位
// （0..3）。返回的 xoff/yoff 相对基线笔位（设备像素）。ok=false 表示
// 字体不可 hint（CFF/解析失败/DPI 异常），调用方回退轮廓光栅。
func renderHintedMask(face *tsfont.Face, gid uint32, sizePx float32, fx int8) (mask []uint8, w, h, xoff, yoff int, ok bool) {
	file, index, ok := text.FaceLocation(face)
	if !ok {
		return nil, 0, 0, 0, 0, false
	}
	if sizePx < 1 {
		return nil, 0, 0, 0, 0, false
	}
	tt := ttFontFor(file, index)
	if tt == nil {
		return nil, 0, 0, 0, 0, false
	}

	ttRenderMu.Lock()
	defer ttRenderMu.Unlock()
	var buf truetype.GlyphBuf
	scale := fixed.Int26_6(int(sizePx*64 + 0.5))
	if err := buf.Load(tt, scale, truetype.Index(gid), font.HintingFull); err != nil {
		return nil, 0, 0, 0, 0, false
	}
	sub := fixed.Int26_6(int(fx) * 16) // 1/4 px = 16/64
	xmin := int(sub+buf.Bounds.Min.X) >> 6
	ymin := int(-buf.Bounds.Max.Y) >> 6
	xmax := int(sub+buf.Bounds.Max.X+63) >> 6
	ymax := int(-buf.Bounds.Min.Y+63) >> 6
	w, h = xmax-xmin, ymax-ymin
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, 0, 0, 0, 0, false
	}

	var rz raster.Rasterizer
	rz.SetBounds(w, h)
	alpha := newAlpha(w, h)
	dx := fixed.Int26_6(-xmin << 6)
	dy := fixed.Int26_6(-ymin << 6)
	drawContours(&rz, &buf, sub, dx, dy, 1)
	rz.Rasterize(raster.NewAlphaSrcPainter(alpha))

	mask = make([]uint8, w*h)
	for y := 0; y < h; y++ {
		copy(mask[y*w:(y+1)*w], alpha.Pix[y*alpha.Stride:y*alpha.Stride+w])
	}
	return mask, w, h, xmin, ymin, true
}

// drawContours 把 GlyphBuf 的轮廓写入 rasterizer。
//
// xScale=3 时用于 LCD 3× 横向采样；x 坐标按 (dx+sub+point.X)*xScale，
// y 坐标按 dy-point.Y（字体 Y 向上 → 屏幕向下）。
func drawContours(rz *raster.Rasterizer, buf *truetype.GlyphBuf, sub, dx, dy fixed.Int26_6, xScale int) {
	x := func(v fixed.Int26_6) fixed.Int26_6 {
		return fixed.Int26_6(xScale) * (dx + sub + v)
	}
	y := func(v fixed.Int26_6) fixed.Int26_6 { return dy - v }
	draw := func(ps []truetype.Point) {
		if len(ps) == 0 {
			return
		}
		start := fixed.Point26_6{X: x(ps[0].X), Y: y(ps[0].Y)}
		var others []truetype.Point
		if ps[0].Flags&0x01 != 0 {
			others = ps[1:]
		} else {
			last := fixed.Point26_6{X: x(ps[len(ps)-1].X), Y: y(ps[len(ps)-1].Y)}
			if ps[len(ps)-1].Flags&0x01 != 0 {
				start = last
				others = ps[:len(ps)-1]
			} else {
				start = fixed.Point26_6{X: (start.X + last.X) / 2, Y: (start.Y + last.Y) / 2}
				others = ps
			}
		}
		rz.Start(start)
		q0, on0 := start, true
		for _, p := range others {
			q := fixed.Point26_6{X: x(p.X), Y: y(p.Y)}
			on := p.Flags&0x01 != 0
			if on {
				if on0 {
					rz.Add1(q)
				} else {
					rz.Add2(q0, q)
				}
			} else if !on0 {
				mid := fixed.Point26_6{X: (q0.X + q.X) / 2, Y: (q0.Y + q.Y) / 2}
				rz.Add2(q0, mid)
			}
			q0, on0 = q, on
		}
		if on0 {
			rz.Add1(start)
		} else {
			rz.Add2(q0, start)
		}
	}
	e0 := 0
	for _, e1 := range buf.Ends {
		draw(buf.Points[e0:e1])
		e0 = e1
	}
}

func newAlpha(w, h int) *image.Alpha {
	return image.NewAlpha(image.Rect(0, 0, w, h))
}
