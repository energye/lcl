//go:build linux

// Package freetype 用 purego dlopen 系统 libfreetype 提供字形灰度掩版
// （backend-split P2 字形后端选型：Chromium/Skia 同路线；无 cgo）。
//
// 只实现 wg 需要的子集：按 (file, faceIndex, gid, 像素字号, 亚像素分数,
// 轴对齐/简单变换) 取灰度 AA 掩版；LCD 子像素路径 v1 不做（全灰度）。
package freetype

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/energye/lcl/wg/platform"
)

// ErrLoad 表示 libfreetype 不可用/初始化失败。
var ErrLoad = errors.New("platform/freetype: libfreetype 不可用")

// traceFT 打开 FreeType 调用级调试输出（WG_FT_TRACE=1）。
var traceFT = os.Getenv("WG_FT_TRACE") != ""

var (
	loadOnce sync.Once
	loadErr  error
	ftLib    uintptr

	ftInitLibrary   func(out *uintptr) int32
	ftNewFace       func(lib uintptr, path *byte, index int32, aface *uintptr) int32
	ftSetPixelSizes func(face uintptr, w, h uint32) int32
	ftSetTransform  func(face uintptr, matrix *ftMatrix, delta *ftVector) int32
	ftLoadGlyph     func(face uintptr, gid uint32, flags int32) int32
)

// FT_Matrix 的 FT_Fixed 与 FT_Vector 的 FT_Pos 都是 C long（amd64 上
// 8 字节）：用 int32 会让服务器把栈垃圾读成 delta.y → 巨量平移 →
// FT_Err_Raster_Overflow（实测 0x62）。
type ftMatrix struct{ xx, xy, yx, yy int64 } // 16.16 定点
type ftVector struct{ x, y int64 }           // 26.6 定点

// 常量（freetype.h）。
const (
	loadRender     = 0x4 // FT_LOAD_RENDER
	loadNoHinting  = 0x2 // FT_LOAD_NO_HINTING
	pixelModeGray  = 2
)

// Provider 实现 platform.GlyphMaskBackend（并发安全：内部串行化调用 FreeType）。
type Provider struct {
	mu    sync.Mutex
	faces map[faceKey]uintptr
}

type faceKey struct {
	file  string
	index int
}

// New 加载 libfreetype 并初始化库对象。
func New() (platform.GlyphMaskBackend, error) {
	loadOnce.Do(func() {
		var lib uintptr
		var lastErr error
		for _, name := range []string{"libfreetype.so.6", "libfreetype.so"} {
			if l, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
				lib = l
				break
			} else {
				lastErr = err
			}
		}
		if lib == 0 {
			loadErr = ErrLoad
			traceLine("dlopen fail: %v", lastErr)
			return
		}
		purego.RegisterLibFunc(&ftInitLibrary, lib, "FT_Init_FreeType")
		purego.RegisterLibFunc(&ftNewFace, lib, "FT_New_Face")
		purego.RegisterLibFunc(&ftSetPixelSizes, lib, "FT_Set_Pixel_Sizes")
		purego.RegisterLibFunc(&ftSetTransform, lib, "FT_Set_Transform")
		purego.RegisterLibFunc(&ftLoadGlyph, lib, "FT_Load_Glyph")
		var libObj uintptr
		if ftInitLibrary(&libObj) != 0 || libObj == 0 {
			loadErr = ErrLoad
			return
		}
		ftLib = libObj
	})
	if loadErr != nil {
		return nil, loadErr
	}
	return &Provider{faces: map[faceKey]uintptr{}}, nil
}

// face 取（并缓存）FT_Face。
func (p *Provider) face(file string, index int) (uintptr, error) {
	key := faceKey{file, index}
	if f, ok := p.faces[key]; ok {
		return f, nil
	}
	path := append([]byte(file), 0)
	var face uintptr
	if ftNewFace(ftLib, &path[0], int32(index), &face) != 0 || face == 0 {
		return 0, fmt.Errorf("platform/freetype: FT_New_Face(%s#%d) 失败", file, index)
	}
	p.faces[key] = face
	return face, nil
}

// GlyphMask 实现 platform.GlyphMaskBackend（灰度 AA；mat 为线性变换）。
func (p *Provider) GlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8, gray bool) ([]uint8, int, int, int, int, bool, bool) {
	if !(emSize > 0) || emSize > 512 {
		return nil, 0, 0, 0, 0, false, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	face, err := p.face(file, faceIndex)
	if err != nil {
		return nil, 0, 0, 0, 0, false, false
	}
	px := uint32(emSize + 0.5)
	if ftSetPixelSizes(face, 0, px) != 0 {
		traceLine("setPixelSizes(%d) fail face=%s#%d", px, file, faceIndex)
		return nil, 0, 0, 0, 0, false, false
	}
	// 亚像素笔位（1/4 像素 → 26.6）与线性变换（16.16）。
	delta := ftVector{x: int64(frac) * 16} // 1/4px = 16/64
	m := ftMatrix{xx: 0x10000, yy: 0x10000}
	var mp *ftMatrix
	if mat != [4]float32{1, 0, 0, 1} {
		m = ftMatrix{
			xx: int64(mat[0] * 65536), xy: int64(mat[2] * 65536),
			yx: int64(mat[1] * 65536), yy: int64(mat[3] * 65536),
		}
		mp = &m
	}
	ftSetTransform(face, mp, &delta)
	if ec := ftLoadGlyph(face, gid, loadRender|loadNoHinting); ec != 0 {
		traceLine("loadGlyph(gid=%d px=%d) fail ec=%d", gid, px, ec)
		return nil, 0, 0, 0, 0, false, false
	}
	gly := (*faceRec)(ptr(face))
	slot := (*glyphSlotRec)(ptr(gly.glyph))
	const glyphFormatBitmap = 0x62697473 // 'bits'
	if slot.format != glyphFormatBitmap || slot.bitmap.width == 0 || slot.bitmap.rows == 0 {
		traceLine("slot bad: format=%#x w=%d h=%d", slot.format, slot.bitmap.width, slot.bitmap.rows)
		return nil, 0, 0, 0, 0, false, false
	}
	if slot.bitmap.pixelMode != pixelModeGray && slot.bitmap.pixelMode != 1 { // GRAY / MONO
		traceLine("slot pixelMode=%d unsupported", slot.bitmap.pixelMode)
		return nil, 0, 0, 0, 0, false, false
	}
	w, h := int(slot.bitmap.width), int(slot.bitmap.rows)
	pitch := int(slot.bitmap.pitch)
	if pitch < 0 || slot.bitmap.buffer == 0 {
		return nil, 0, 0, 0, 0, false, false
	}
	src := unsafeSlice(slot.bitmap.buffer, pitch*h)
	mask := make([]uint8, w*h)
	if slot.bitmap.pixelMode == pixelModeGray {
		for y := 0; y < h; y++ {
			copy(mask[y*w:(y+1)*w], src[y*pitch:y*pitch+w])
		}
	} else { // MONO：1bpp 展开成 0/255（保守）
		for y := 0; y < h; y++ {
			row := src[y*pitch:]
			for x := 0; x < w; x++ {
				if row[x>>3]&(0x80>>(uint(x)&7)) != 0 {
					mask[y*w+x] = 255
				}
			}
		}
	}
	return mask, w, h, int(slot.bitmapLeft), -int(slot.bitmapTop), false, true
}

// ── FreeType 结构子集（amd64 布局；只读取到所需字段） ───────────────

type genericRec struct {
	data      uintptr
	finalizer uintptr
}

// bboxRec 是 FT_BBox（4 × FT_Pos，FT_Pos = long = 8 字节 on amd64）。
type bboxRec struct{ xMin, yMin, xMax, yMax int64 }

// faceRec 是 FT_FaceRec 的前缀（到 glyph 指针为止）。
type faceRec struct {
	numFaces       int64
	faceIndex      int64
	faceFlags      int64
	styleFlags     int64
	numGlyphs      int64
	familyName     uintptr
	styleName      uintptr
	numFixedSizes  int32
	_              int32
	availableSizes uintptr
	numCharmaps    int32
	_              int32
	charmaps       uintptr
	generic        genericRec
	bbox           bboxRec
	unitsPerEM     uint16
	ascender       int16
	descender      int16
	height         int16
	maxAdvanceWidth    int16
	maxAdvanceHeight   int16
	underlinePosition  int16
	underlineThickness int16
	glyph          uintptr
}

type bitmapRec struct {
	rows       uint32
	width      uint32
	pitch      int32
	buffer     uintptr
	numGrays   uint16
	pixelMode  byte
	paletteMode byte
	palette    uintptr
}

type glyphMetrics struct {
	width, height          int64
	horiBearingX, horiBearingY int64
	horiAdvance, vertBearingX, vertBearingY, vertAdvance int64
}

// glyphSlotRec 是 FT_GlyphSlotRec 的前缀（到 bitmap_top 为止）。
type glyphSlotRec struct {
	library uintptr
	face    uintptr
	next    uintptr
	glyphIndex uint32
	_       int32
	generic genericRec
	metrics glyphMetrics
	linearHoriAdvance int64
	linearVertAdvance int64
	advanceX int64
	advanceY int64
	format  uint32
	_       int32
	bitmap  bitmapRec
	bitmapLeft int32
	bitmapTop  int32
}

func ptr(p uintptr) unsafePointer { return unsafePointerFrom(p) }

func traceLine(format string, args ...any) {
	if traceFT {
		fmt.Fprintf(os.Stderr, "freetype: "+format+"\n", args...)
	}
}
