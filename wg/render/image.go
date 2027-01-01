package render

import (
	"container/list"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"reflect"
	"sync"

	_ "golang.org/x/image/webp"

	"github.com/energye/lcl/wg/geom"
)

// ImageQuality 是缩放采样质量。
type ImageQuality uint8

const (
	// ImageNearest 最近邻（图标放大、像素画）。
	ImageNearest ImageQuality = iota
	// ImageBilinear 双线性（默认）。
	ImageBilinear
	// ImageMipmap 预乘 mip 采样（大幅缩小，M2 落地）。
	ImageMipmap
)

// ImageRef 是绘制用的位图引用。
//
// 像素格式固定为**预乘 BGRA**（与 raster.Backing 一致），这样软件后端
// 可以零转换直接混色。来源（PNG/JPEG/截图）在解码时统一转成这个格式。
type ImageRef struct {
	W, H   int
	Stride int
	// Pix 是预乘 BGRA 像素；索引方式 y*Stride+x。
	Pix []uint32
}

// NewImageRef 分配一张透明位图。
func NewImageRef(w, h int) *ImageRef {
	if w <= 0 || h <= 0 {
		return nil
	}
	return &ImageRef{W: w, H: h, Stride: w, Pix: make([]uint32, w*h)}
}

// Bounds 返回像素尺寸（DIP 由调用方决定缩放）。
func (img *ImageRef) Bounds() geom.Rect {
	if img == nil {
		return geom.ZeroRect
	}
	return geom.RectXYWH(0, 0, float32(img.W), float32(img.H))
}

// DecodeImage 解码 PNG/JPEG/GIF 图片字节为标准库 image.Image。
func DecodeImage(r io.Reader) (image.Image, error) {
	img, _, err := image.Decode(r)
	return img, err
}

// LoadImageFile 读取并解码图片文件（PNG/JPEG/GIF）。
func LoadImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return DecodeImage(f)
}

// ImageFrom 把标准库 image.Image 转成 ImageRef（预乘 BGRA）。
//
// 常见解码类型（YCbCr/NRGBA/RGBA/Gray/Paletted）走无接口分派的直读快路径；
// 其余自定义类型回退通用路径。输出统一为单次预乘 BGRA，调用方缓存引用。
func ImageFrom(src image.Image) *ImageRef {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := NewImageRef(w, h)
	if out == nil {
		return nil
	}
	switch p := src.(type) {
	case *image.YCbCr:
		if b.Min.X >= 0 && b.Min.Y >= 0 {
			copyYCbCr(out, p, b)
		} else {
			copyGeneric(out, src, b)
		}
	case *image.NRGBA:
		copyNRGBA(out, p, b)
	case *image.RGBA:
		copyRGBA(out, p, b)
	case *image.Gray:
		copyGray(out, p, b)
	case *image.Paletted:
		copyPaletted(out, p, b)
	default:
		copyGeneric(out, src, b)
	}
	return out
}

func copyGeneric(out *ImageRef, src image.Image, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		row := out.Pix[y*out.Stride : y*out.Stride+w]
		for x := 0; x < w; x++ {
			r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			row[x] = uint32(a>>8)<<24 | uint32(r>>8)<<16 | uint32(g>>8)<<8 | uint32(bl>>8)
		}
	}
}

// packPremul 把非预乘 8 位 RGBA 打包成预乘 BGRA（与 geom.Color.PremulBGRA 同式）。
func packPremul(r, g, b, a uint8) uint32 {
	if a == 0 {
		return 0
	}
	if a == 255 {
		return uint32(r)<<16 | uint32(g)<<8 | uint32(b) | 0xFF000000
	}
	aa := uint32(a)
	pr := (uint32(r)*aa + 128) / 255
	pg := (uint32(g)*aa + 128) / 255
	pb := (uint32(b)*aa + 128) / 255
	return pr<<16 | pg<<8 | pb | aa<<24
}

func copyNRGBA(out *ImageRef, p *image.NRGBA, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	start := p.PixOffset(b.Min.X, b.Min.Y)
	for y := 0; y < h; y++ {
		src := p.Pix[start+y*p.Stride:]
		row := out.Pix[y*out.Stride : y*out.Stride+w]
		for x := 0; x < w; x++ {
			row[x] = packPremul(src[x*4], src[x*4+1], src[x*4+2], src[x*4+3])
		}
	}
}

func copyRGBA(out *ImageRef, p *image.RGBA, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	start := p.PixOffset(b.Min.X, b.Min.Y)
	for y := 0; y < h; y++ {
		src := p.Pix[start+y*p.Stride:]
		row := out.Pix[y*out.Stride : y*out.Stride+w]
		for x := 0; x < w; x++ {
			r, g, bl, a := src[x*4], src[x*4+1], src[x*4+2], src[x*4+3]
			if a == 0 {
				row[x] = 0
				continue
			}
			if r > a {
				r = a
			}
			if g > a {
				g = a
			}
			if bl > a {
				bl = a
			}
			row[x] = uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
		}
	}
}

func copyGray(out *ImageRef, p *image.Gray, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	start := p.PixOffset(b.Min.X, b.Min.Y)
	for y := 0; y < h; y++ {
		src := p.Pix[start+y*p.Stride:]
		row := out.Pix[y*out.Stride : y*out.Stride+w]
		for x := 0; x < w; x++ {
			v := uint32(src[x])
			row[x] = 0xFF000000 | v<<16 | v<<8 | v
		}
	}
}

func copyPaletted(out *ImageRef, p *image.Paletted, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	pal := make([]uint32, len(p.Palette))
	for i, c := range p.Palette {
		r, g, bl, a := c.RGBA()
		pal[i] = uint32(a>>8)<<24 | uint32(r>>8)<<16 | uint32(g>>8)<<8 | uint32(bl>>8)
	}
	start := p.PixOffset(b.Min.X, b.Min.Y)
	for y := 0; y < h; y++ {
		src := p.Pix[start+y*p.Stride:]
		row := out.Pix[y*out.Stride : y*out.Stride+w]
		for x := 0; x < w; x++ {
			row[x] = pal[src[x]]
		}
	}
}

func copyYCbCr(out *ImageRef, p *image.YCbCr, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	srcX0, srcY0 := b.Min.X, b.Min.Y
	yRow := (srcY0-p.Rect.Min.Y)*p.YStride + (srcX0 - p.Rect.Min.X)
	chromaBase := p.COffset(srcX0, srcY0)
	switch p.SubsampleRatio {
	case image.YCbCrSubsampleRatio444:
		for y := 0; y < h; y++ {
			row := out.Pix[y*out.Stride : y*out.Stride+w]
			yi := yRow + y*p.YStride
			ci := chromaBase + y*p.CStride
			for x := 0; x < w; x++ {
				r, g, bl := color.YCbCrToRGB(p.Y[yi], p.Cb[ci], p.Cr[ci])
				row[x] = 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
				yi++
				ci++
			}
		}
	case image.YCbCrSubsampleRatio422:
		for y := 0; y < h; y++ {
			row := out.Pix[y*out.Stride : y*out.Stride+w]
			yi := yRow + y*p.YStride
			ci := chromaBase + y*p.CStride
			for x := 0; x < w; x++ {
				r, g, bl := color.YCbCrToRGB(p.Y[yi], p.Cb[ci], p.Cr[ci])
				row[x] = 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
				yi++
				if (srcX0+x)&1 == 1 {
					ci++
				}
			}
		}
	case image.YCbCrSubsampleRatio420:
		for y := 0; y < h; y++ {
			row := out.Pix[y*out.Stride : y*out.Stride+w]
			yi := yRow + y*p.YStride
			ci := p.COffset(srcX0, srcY0+y)
			for x := 0; x < w; x++ {
				r, g, bl := color.YCbCrToRGB(p.Y[yi], p.Cb[ci], p.Cr[ci])
				row[x] = 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
				yi++
				if (srcX0+x)&1 == 1 {
					ci++
				}
			}
		}
	case image.YCbCrSubsampleRatio440:
		for y := 0; y < h; y++ {
			row := out.Pix[y*out.Stride : y*out.Stride+w]
			yi := yRow + y*p.YStride
			ci := p.COffset(srcX0, srcY0+y)
			for x := 0; x < w; x++ {
				r, g, bl := color.YCbCrToRGB(p.Y[yi], p.Cb[ci], p.Cr[ci])
				row[x] = 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
				yi++
				ci++
			}
		}
	default:
		for y := 0; y < h; y++ {
			row := out.Pix[y*out.Stride : y*out.Stride+w]
			yi := yRow + y*p.YStride
			for x := 0; x < w; x++ {
				ci := p.COffset(srcX0+x, srcY0+y)
				r, g, bl := color.YCbCrToRGB(p.Y[yi], p.Cb[ci], p.Cr[ci])
				row[x] = 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
				yi++
			}
		}
	}
}

// DownscaleImage 把源位图缩到 dstW×dstH（预乘 BGRA），用于缩略图显示
// 而无需保留/转换全分辨率 ImageRef。每目标像素 4×4 子采样求平均（预乘
// 空间），兼顾抗锯齿与一次性转换成本。
func DownscaleImage(src image.Image, dstW, dstH int) *ImageRef {
	if src == nil || dstW <= 0 || dstH <= 0 {
		return nil
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	out := NewImageRef(dstW, dstH)
	if out == nil {
		return nil
	}
	const sub = 4
	const samples = sub * sub
	fw, fh := float64(sw), float64(sh)
	for dy := 0; dy < dstH; dy++ {
		sy0 := float64(dy) * fh / float64(dstH)
		sy1 := float64(dy+1) * fh / float64(dstH)
		row := out.Pix[dy*out.Stride : dy*out.Stride+dstW]
		for dx := 0; dx < dstW; dx++ {
			sx0 := float64(dx) * fw / float64(dstW)
			sx1 := float64(dx+1) * fw / float64(dstW)
			var ar, ag, ab, aa uint64
			for iy := 0; iy < sub; iy++ {
				fy := sy0 + (float64(iy)+0.5)*(sy1-sy0)/sub
				y := b.Min.Y + int(fy)
				if y < b.Min.Y {
					y = b.Min.Y
				}
				if y >= b.Max.Y {
					y = b.Max.Y - 1
				}
				for ix := 0; ix < sub; ix++ {
					fx := sx0 + (float64(ix)+0.5)*(sx1-sx0)/sub
					x := b.Min.X + int(fx)
					if x < b.Min.X {
						x = b.Min.X
					}
					if x >= b.Max.X {
						x = b.Max.X - 1
					}
					r, g, bl, a := src.At(x, y).RGBA()
					ar += uint64(r)
					ag += uint64(g)
					ab += uint64(bl)
					aa += uint64(a)
				}
			}
			a := uint32(aa/samples) >> 8
			if a == 0 {
				row[dx] = 0
				continue
			}
			r := uint32(ar/samples) >> 8
			g := uint32(ag/samples) >> 8
			bl := uint32(ab/samples) >> 8
			if r > a {
				r = a
			}
			if g > a {
				g = a
			}
			if bl > a {
				bl = a
			}
			row[dx] = a<<24 | r<<16 | g<<8 | bl
		}
	}
	return out
}

type downscaleKey struct {
	src  image.Image
	w, h int
}

type downscaleEntry struct {
	ref   *ImageRef
	bytes int64
	elem  *list.Element
	key   downscaleKey
}

const (
	downscaleCacheMaxBytes   = 32 << 20
	downscaleCacheMaxEntries = 32
)

var downscaleRefs = struct {
	mu      sync.Mutex
	entries map[downscaleKey]*downscaleEntry
	order   *list.List
	bytes   int64
}{
	entries: make(map[downscaleKey]*downscaleEntry),
	order:   list.New(),
}

// SharedDownscaleImage 与 DownscaleImage 相同，但按 (源位图, 目标尺寸) 做
// 有界 LRU 共享：同一张大图在多个缩略图复用同一份小尺寸 ImageRef。
// 缓存字节预算同时计入源图近似像素内存，避免常驻大量解码原图。
func SharedDownscaleImage(src image.Image, dstW, dstH int) *ImageRef {
	if src == nil || dstW <= 0 || dstH <= 0 {
		return nil
	}
	comparable := false
	if t := reflect.TypeOf(src); t != nil && t.Comparable() {
		comparable = true
	}
	key := downscaleKey{src: src, w: dstW, h: dstH}
	if comparable {
		downscaleRefs.mu.Lock()
		if e := downscaleRefs.entries[key]; e != nil {
			downscaleRefs.order.MoveToFront(e.elem)
			ref := e.ref
			downscaleRefs.mu.Unlock()
			return ref
		}
		downscaleRefs.mu.Unlock()
	}
	ref := DownscaleImage(src, dstW, dstH)
	if ref == nil || !comparable {
		return ref
	}
	b := src.Bounds()
	weight := int64(b.Dx()*b.Dy()*4 + len(ref.Pix)*4)
	if weight > downscaleCacheMaxBytes {
		return ref
	}
	downscaleRefs.mu.Lock()
	defer downscaleRefs.mu.Unlock()
	if e := downscaleRefs.entries[key]; e != nil {
		downscaleRefs.order.MoveToFront(e.elem)
		return e.ref
	}
	e := &downscaleEntry{ref: ref, bytes: weight, key: key}
	e.elem = downscaleRefs.order.PushFront(key)
	downscaleRefs.entries[key] = e
	downscaleRefs.bytes += weight
	for len(downscaleRefs.entries) > 1 && (len(downscaleRefs.entries) > downscaleCacheMaxEntries ||
		downscaleRefs.bytes > downscaleCacheMaxBytes) {
		back := downscaleRefs.order.Back()
		if back == nil {
			break
		}
		k := back.Value.(downscaleKey)
		old := downscaleRefs.entries[k]
		if old != nil {
			delete(downscaleRefs.entries, k)
			downscaleRefs.bytes -= old.bytes
		}
		downscaleRefs.order.Remove(back)
	}
	return ref
}

// SharedImageFrom 与 ImageFrom 相同，但对值可比较的源位图使用有界 LRU
// 共享 ImageRef：同一张照片被多个 Image/缩略图与预览复用时只转换/占一份
// 像素内存。缓存只保存只读引用，调用方不得修改返回的 Pix。
func SharedImageFrom(src image.Image) *ImageRef {
	if src == nil {
		return nil
	}
	comparable := false
	if t := reflect.TypeOf(src); t != nil && t.Comparable() {
		comparable = true
	}
	if comparable {
		sharedRefs.mu.Lock()
		if e, ok := sharedRefs.entries[src]; ok {
			sharedRefs.order.MoveToFront(e.elem)
			ref := e.ref
			sharedRefs.mu.Unlock()
			return ref
		}
		sharedRefs.mu.Unlock()
	}
	ref := ImageFrom(src)
	if ref == nil || !comparable {
		return ref
	}
	nbytes := int64(len(ref.Pix) * 4)
	if nbytes > sharedRefCacheMaxBytes {
		// 单张已超缓存预算（如 4K 全图）：不进缓存，调用方（预览会话）
		// 关闭后即可释放，避免常驻大块像素。
		return ref
	}
	sharedRefs.mu.Lock()
	defer sharedRefs.mu.Unlock()
	if e, ok := sharedRefs.entries[src]; ok {
		sharedRefs.order.MoveToFront(e.elem)
		return e.ref
	}
	e := &sharedRefCacheEntry{ref: ref, bytes: nbytes}
	e.elem = sharedRefs.order.PushFront(src)
	sharedRefs.entries[src] = e
	sharedRefs.bytes += nbytes
	for sharedRefs.bytes > sharedRefCacheMaxBytes && len(sharedRefs.entries) > 1 {
		back := sharedRefs.order.Back()
		if back == nil {
			break
		}
		key := back.Value.(image.Image)
		old := sharedRefs.entries[key]
		if old != nil {
			delete(sharedRefs.entries, key)
			sharedRefs.bytes -= old.bytes
		}
		sharedRefs.order.Remove(back)
	}
	for len(sharedRefs.entries) > sharedRefCacheMaxEntries {
		back := sharedRefs.order.Back()
		if back == nil {
			break
		}
		key := back.Value.(image.Image)
		old := sharedRefs.entries[key]
		if old != nil {
			delete(sharedRefs.entries, key)
			sharedRefs.bytes -= old.bytes
		}
		sharedRefs.order.Remove(back)
	}
	return ref
}

const (
	sharedRefCacheMaxBytes   = 32 << 20
	sharedRefCacheMaxEntries = 16
)

type sharedRefCacheEntry struct {
	ref   *ImageRef
	bytes int64
	elem  *list.Element
}

var sharedRefs = struct {
	mu      sync.Mutex
	entries map[image.Image]*sharedRefCacheEntry
	order   *list.List
	bytes   int64
}{
	entries: make(map[image.Image]*sharedRefCacheEntry),
	order:   list.New(),
}
