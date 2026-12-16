//go:build windows

// Package dwrite 用 DirectWrite 提供字形掩版（Windows 平台字形后端）。
//
// 与 Skia 的 SkScalerContext_DW 同构：CreateGlyphRunAnalysis 产出
// CLEARTYPE_3x1 覆盖率纹理；掩版的 gamma/预混合、亚像素定位、缓存和
// 合成都由引擎完成。这里只负责"向平台要字形像素"。
//
// 三级回退与 Skia 一致（SkScalerContext_win_dw.cpp generateMetrics）：
// GetAlphaTextureBounds 会按字形返回空 bounds（含 0x80000000 哨兵），
// 先降级 ALIASED_1x1 纹理，仍空则取轮廓自行光栅（outline_windows.go）。
// 缺这一链会把"平台偶发空掩版"缓存成永空白——Win7 的 DWrite 1.1 上
// 表现为整字消失（Win10 DWrite 3.x 不触发）。
package dwrite

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	dwriteDLL               = syscall.NewLazyDLL("dwrite.dll")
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

// IDWriteFontFace vtable 下标：GetGlyphRunOutline。
// 方法顺序（含 IsSymbolFont、ReleaseFontTable）：GetType=3、GetFiles=4、
// GetIndex=5、GetSimulations=6、IsSymbolFont=7、GetMetrics=8、
// GetGlyphCount=9、GetDesignGlyphMetrics=10、GetGlyphIndices=11、
// TryGetFontTable=12、ReleaseFontTable=13、GetGlyphRunOutline=14。
const vtGetGlyphRunOutline = 14

// IDWriteGlyphRunAnalysis vtable 下标。
const (
	vtGetAlphaTextureBounds = 3
	vtCreateAlphaTexture    = 4
)

// DWrite 枚举。
const (
	fontFaceTypeTrueType       = 1
	fontFaceTypeFontCollection = 2
	fontFaceTypeCFF            = 0
	renderingModeAliased       = 1
	renderingModeNatural       = 4
	renderingModeNaturalSym    = 5
	measuringModeNatural       = 0
	textureAliased1x1          = 0
	textureClearType3x1        = 1
)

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

// glyphMaskStage 用给定渲染模式/纹理类型一次完成：创建分析 → 取 bounds →
// 取纹理 → 释放。
//
// 生命周期关键（2026-12-09 修复）：IDWriteGlyphRunAnalysis 在
// CreateAlphaTexture 时仍会读取创建它的 glyphRun 数据，而 run 的
// 索引/步进/偏移数组若分配在**被调**函数栈上，返回后栈槽可能复用——
// 表现为"同一字形两次栅格化的 bounds/相位偶发漂移"（text-engine 探针
// 单像素 0xDE 级抖动、~3%/渲染 实证）。因此 run 缓冲与本函数同生命
// 周期，并在两次 COM 调用后用 runtime.KeepAlive 显式保活。
func (p *Provider) glyphMaskStage(face unsafe.Pointer, gid uint16, emSize float32,
	xf matrix, renderMode, textureType uint32) (mask []uint8, w, h, xoff, yoff int, lcd, ok bool) {
	gids := []uint16{gid}
	advances := []float32{0}
	offsets := []glyphOffset{{}}
	run := glyphRun{
		fontFace:      uintptr(face),
		fontEmSize:    emSize,
		glyphCount:    1,
		glyphIndices:  &gids[0],
		glyphAdvances: &advances[0],
		glyphOffsets:  &offsets[0],
	}
	var analysis unsafe.Pointer
	hr := comCall(p.factory, vtCreateGlyphRunAnalysis,
		uintptr(unsafe.Pointer(&run)),
		f32bits(1.0), // pixelsPerDip
		uintptr(unsafe.Pointer(&xf)),
		uintptr(renderMode),
		measuringModeNatural,
		0, // baselineOriginX（亚像素在矩阵 dx 中）
		0, // baselineOriginY
		uintptr(unsafe.Pointer(&analysis)))
	if hr != 0 || analysis == nil {
		return nil, 0, 0, 0, 0, false, false
	}
	defer comRelease(analysis)

	var rc dwrect
	hr = comCall(analysis, vtGetAlphaTextureBounds, uintptr(textureType), uintptr(unsafe.Pointer(&rc)))
	if hr != 0 {
		return nil, 0, 0, 0, 0, false, false
	}
	w, h = int(rc.right-rc.left), int(rc.bottom-rc.top)
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, 0, 0, 0, 0, false, false
	}
	channels := 1
	if textureType == textureClearType3x1 {
		channels = 3
	}
	mask = make([]uint8, w*h*channels)
	hr = comCall(analysis, vtCreateAlphaTexture,
		uintptr(textureType), uintptr(unsafe.Pointer(&rc)),
		uintptr(unsafe.Pointer(&mask[0])), uintptr(len(mask)))
	// 纹理写完才允许 run 缓冲回收。
	runtime.KeepAlive(&run)
	runtime.KeepAlive(gids)
	runtime.KeepAlive(advances)
	runtime.KeepAlive(offsets)
	if hr != 0 {
		return nil, 0, 0, 0, 0, false, false
	}
	return mask, w, h, int(rc.left), int(rc.top), channels == 3, true
}

// GlyphMask 返回字形掩版。
//
// 主路径 ClearType 3x1（Skia 同款模式选择）；bounds 空/失败时按 Skia 的
// 回退链降级：ALIASED_1x1 → 轮廓路径光栅。gray=true 时按成熟框架语义
// 改用 NATURAL + ALIASED_1x1 的**灰度 AA** 掩版（目标非不透明，子像素
// 通道会污染预乘合成）。emSize 是设备像素字号；mat 是命令矩阵线性部分；
// frac 是 1/4 像素笔位。掩版原点相对基线笔位（设备像素）；lcd=true 表示
// 三通道子像素掩版，false 为单通道覆盖率。ok=false 表示三级都出不了字形。
func (p *Provider) GlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8, gray bool) (mask []uint8, w, h, xoff, yoff int, lcd bool, ok bool) {
	if emSize <= 0 {
		return nil, 0, 0, 0, 0, false, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.ensureFactory() {
		return nil, 0, 0, 0, 0, false, false
	}
	face := p.face(file, faceIndex)
	if face == nil {
		return nil, 0, 0, 0, 0, false, false
	}
	gid16 := uint16(gid)
	xf := matrix{m11: mat[0], m12: mat[1], m21: mat[2], m22: mat[3]}
	if frac != 0 {
		xf.dx = float32(frac) / 4
	}
	mode := uint32(renderingModeNatural)
	if emSize > 20 {
		mode = renderingModeNaturalSym
	}
	if gray {
		// 灰度 AA：同一 NATURAL 光栅模式配 1x1 覆盖纹理（Skia A8 同款）。
		if m, mw, mh, mx, my, _, okS := p.glyphMaskStage(face, gid16, emSize, xf, mode, textureAliased1x1); okS {
			return m, mw, mh, mx, my, false, true
		}
	} else if m, mw, mh, mx, my, lcd2, okS := p.glyphMaskStage(face, gid16, emSize, xf, mode, textureClearType3x1); okS {
		// 主路径：ClearType 3x1（≤20px NATURAL，>20px NATURAL_SYMMETRIC）。
		return m, mw, mh, mx, my, lcd2, true
	}
	// 回退一：ALIASED + ALIASED_1x1（Skia 同款；位图/难整形字形的常走项）。
	if m, mw, mh, mx, my, lcd2, okS := p.glyphMaskStage(face, gid16, emSize, xf, renderingModeAliased, textureAliased1x1); okS {
		return m, mw, mh, mx, my, lcd2, true
	}
	// 回退二：轮廓路径光栅（平台纹理两档都空——不应留白）。
	if m, mw, mh, mx, my, okO := p.outlineMask(face, gid16, emSize, xf); okO {
		return m, mw, mh, mx, my, false, true
	}
	return nil, 0, 0, 0, 0, false, false
}

// ProbeStages 报告三级掩版可用性（诊断：textprobe）。
func (p *Provider) ProbeStages(file string, faceIndex int, gid uint32, emSize float32) (clear, alias, outline bool, w, h int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if emSize <= 0 || !p.ensureFactory() {
		return
	}
	face := p.face(file, faceIndex)
	if face == nil {
		return
	}
	xf := matrix{m11: 1, m22: 1}
	mode := uint32(renderingModeNatural)
	if emSize > 20 {
		mode = renderingModeNaturalSym
	}
	if _, mw, mh, _, _, _, okS := p.glyphMaskStage(face, uint16(gid), emSize, xf, mode, textureClearType3x1); okS {
		clear = true
		w, h = mw, mh
	}
	if _, _, _, _, _, _, okS := p.glyphMaskStage(face, uint16(gid), emSize, xf, renderingModeAliased, textureAliased1x1); okS {
		alias = true
	}
	if _, mw, mh, _, _, okO := p.outlineMask(face, uint16(gid), emSize, xf); okO && mw > 0 && mh > 0 {
		outline = true
		if !clear && !alias {
			w, h = mw, mh
		}
	}
	return
}

// Describe 返回底层后端名（诊断用）。
func (p *Provider) Describe() string { return fmt.Sprintf("DirectWrite factory=%p", p.factory) }
