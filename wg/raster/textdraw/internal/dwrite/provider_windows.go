//go:build windows

// Package dwrite 用 DirectWrite 提供字形掩版（Windows 平台字形后端）。
//
// 与 Skia 的 SkScalerContext_DW 同构：CreateGlyphRunAnalysis 产出
// CLEARTYPE_3x1 覆盖率纹理；掩版的 gamma/预混合、亚像素定位、缓存和
// 合成都由引擎完成。这里只负责"向平台要字形像素"。
package dwrite

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

var (
	dwriteDLL             = syscall.NewLazyDLL("dwrite.dll")
	procDWriteCreateFactory = dwriteDLL.NewProc("DWriteCreateFactory")
)

var iidFactory = [16]byte{
	0x5a, 0xee, 0x59, 0xb8, 0x38, 0xd8, 0x5b, 0x4b,
	0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48,
}

// IDWriteFactory vtable 下标（IUnknown 占 0..2）。
const (
	vtCreateFontFileReference = 7
	vtCreateFontFace          = 9
	vtCreateGlyphRunAnalysis  = 23
)

// IDWriteGlyphRunAnalysis vtable 下标。
const (
	vtGetAlphaTextureBounds = 3
	vtCreateAlphaTexture    = 4
)

// DWrite 枚举。
const (
	fontFaceTypeTrueType     = 1
	fontFaceTypeFontCollection = 2
	fontFaceTypeCFF          = 0
	renderingModeNatural     = 4
	renderingModeNaturalSym  = 5
	measuringModeNatural     = 0
	textureClearType3x1      = 1
)

var runtimeProcs struct {
	once sync.Once
	fn   uintptr
}

func procCall(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(fn, args...)
	return r
}

func comCall(this unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(this)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*8))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(this))
	all = append(all, args...)
	return procCall(fn, all...)
}

func comRelease(this unsafe.Pointer) {
	if this != nil {
		comCall(this, 2)
	}
}

func f32bits(v float32) uintptr {
	return uintptr(*(*uint32)(unsafe.Pointer(&v)))
}

type glyphRun struct {
	fontFace      uintptr
	fontEmSize    float32
	glyphCount    uint32
	glyphIndices  *uint16
	glyphAdvances *float32
	glyphOffsets  *glyphOffset
	isSideways    int32
	bidiLevel     uint32
}

type glyphOffset struct {
	advanceOffset  float32
	ascenderOffset float32
}

type matrix struct {
	m11, m12, m21, m22, dx, dy float32
}

type dwrect struct {
	left, top, right, bottom int32
}

type faceKey struct {
	file  string
	index int
}

// Provider 是线程安全的 DirectWrite 掩版提供者。
type Provider struct {
	mu      sync.Mutex
	factory unsafe.Pointer
	faces   map[faceKey]unsafe.Pointer
}

// New 创建 Provider（延迟初始化 DirectWrite 工厂）。
func New() *Provider {
	return &Provider{faces: make(map[faceKey]unsafe.Pointer, 8)}
}

func (p *Provider) ensureFactory() bool {
	if p.factory != nil {
		return true
	}
	var factory unsafe.Pointer
	hr := procCall(procDWriteCreateFactory.Addr(),
		0, // DWRITE_FACTORY_TYPE_SHARED
		uintptr(unsafe.Pointer(&iidFactory[0])),
		uintptr(unsafe.Pointer(&factory)))
	if hr != 0 || factory == nil {
		return false
	}
	p.factory = factory
	return true
}

func faceTypeForFile(file string) (uint32, bool) {
	f, err := os.Open(file)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var hdr [4]byte
	if _, err := f.Read(hdr[:]); err != nil {
		return 0, false
	}
	switch string(hdr[:]) {
	case "ttcf", "ttc\x00", "otcf":
		return fontFaceTypeFontCollection, true
	case "OTTO":
		return fontFaceTypeCFF, true
	case "\x00\x01\x00\x00", "true", "typ1":
		return fontFaceTypeTrueType, true
	}
	return fontFaceTypeTrueType, true
}

func (p *Provider) face(file string, index int) unsafe.Pointer {
	k := faceKey{file, index}
	if f := p.faces[k]; f != nil {
		return f
	}
	typ, ok := faceTypeForFile(file)
	if !ok {
		return nil
	}
	path, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return nil
	}
	var fontFile unsafe.Pointer
	hr := comCall(p.factory, vtCreateFontFileReference,
		uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&fontFile)))
	if hr != 0 || fontFile == nil {
		return nil
	}
	defer comRelease(fontFile)
	files := []uintptr{uintptr(fontFile)}
	var face unsafe.Pointer
	hr = comCall(p.factory, vtCreateFontFace,
		uintptr(typ), 1, uintptr(unsafe.Pointer(&files[0])),
		uintptr(index), 0, uintptr(unsafe.Pointer(&face)))
	if hr != 0 || face == nil {
		return nil
	}
	p.faces[k] = face
	return face
}

// GlyphMask 返回字形的 ClearType 三通道覆盖率掩版。
//
// emSize 是设备像素字号；mat 是命令矩阵线性部分；frac 是 1/4 像素笔位
// （0..3）。掩版字节为 R,G,B 交错（子像素覆盖率），xoff/yoff 相对基线
// 笔位（设备像素）。ok=false 表示无掩版（空字形或 DirectWrite 失败）。
func (p *Provider) GlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8) (mask []uint8, w, h, xoff, yoff int, ok bool) {
	if emSize <= 0 {
		return nil, 0, 0, 0, 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.ensureFactory() {
		return nil, 0, 0, 0, 0, false
	}
	face := p.face(file, faceIndex)
	if face == nil {
		return nil, 0, 0, 0, 0, false
	}
	var gid16 uint16 = uint16(gid)
	var advance float32
	var off glyphOffset
	run := glyphRun{
		fontFace:      uintptr(face),
		fontEmSize:    emSize,
		glyphCount:    1,
		glyphIndices:  &gid16,
		glyphAdvances: &advance,
		glyphOffsets:  &off,
	}
	xf := matrix{m11: mat[0], m12: mat[1], m21: mat[2], m22: mat[3]}
	if frac != 0 {
		xf.dx = float32(frac) / 4
	}
	mode := uintptr(renderingModeNatural)
	if emSize > 20 {
		mode = renderingModeNaturalSym
	}
	var analysis unsafe.Pointer
	hr := comCall(p.factory, vtCreateGlyphRunAnalysis,
		uintptr(unsafe.Pointer(&run)),
		f32bits(1.0), // pixelsPerDip
		uintptr(unsafe.Pointer(&xf)),
		mode,
		measuringModeNatural,
		0, // baselineOriginX（亚像素在矩阵 dx 中）
		0, // baselineOriginY
		uintptr(unsafe.Pointer(&analysis)))
	if hr != 0 || analysis == nil {
		return nil, 0, 0, 0, 0, false
	}
	defer comRelease(analysis)
	var rc dwrect
	hr = comCall(analysis, vtGetAlphaTextureBounds, textureClearType3x1, uintptr(unsafe.Pointer(&rc)))
	if hr != 0 {
		return nil, 0, 0, 0, 0, false
	}
	w, h = int(rc.right-rc.left), int(rc.bottom-rc.top)
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, 0, 0, 0, 0, false
	}
	mask = make([]uint8, w*h*3)
	size := uintptr(len(mask))
	hr = comCall(analysis, vtCreateAlphaTexture,
		textureClearType3x1, uintptr(unsafe.Pointer(&rc)),
		uintptr(unsafe.Pointer(&mask[0])), size)
	if hr != 0 {
		return nil, 0, 0, 0, 0, false
	}
	return mask, w, h, int(rc.left), int(rc.top), true
}

// Describe 返回底层后端名（诊断用）。
func (p *Provider) Describe() string { return fmt.Sprintf("DirectWrite factory=%p", p.factory) }
