//go:build windows

package text

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
)

// Windows 度量与字体句柄：直接走 gdi32，不经过 LCL。
//
// 为什么不用 lcl.ICanvas 度量：text 包必须能在无窗口、无 LCL 初始化的
// 环境下工作（CI、golden 出图、契约自检），而 LCL 的字体对象依赖其运行时。
//
// 线程安全：一个内存 DC 被所有度量复用，配一把互斥锁。度量是纯查询，
// 不涉及绘制状态，串行化的代价可以忽略（有缓存兜底）。

var (
	gdi32                    = syscall.NewLazyDLL("gdi32.dll")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateFontW          = gdi32.NewProc("CreateFontW")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procGetTextExtentPoint32 = gdi32.NewProc("GetTextExtentPoint32W")
	procGetTextMetricsW      = gdi32.NewProc("GetTextMetricsW")
	procGetDeviceCaps        = gdi32.NewProc("GetDeviceCaps")
)

// LOGFONTW 布局（92 字节）。字段顺序必须与 wingdi.h 一致。
type logFontW struct {
	Height         int32
	Width          int32
	Escapement     int32
	Orientation    int32
	Weight         int32
	Italic         byte
	Underline      byte
	StrikeOut      byte
	CharSet        byte
	OutPrecision   byte
	ClipPrecision  byte
	Quality        byte
	PitchAndFamily byte
	FaceName       [32]uint16
}

// textMetricW 只声明到 tmDescent 为止（后续字段不需要）。
type textMetricW struct {
	Height           int32
	Ascent           int32
	Descent          int32
	InternalLeading  int32
	ExternalLeading  int32
	AveCharWidth     int32
	MaxCharWidth     int32
	Weight           int32
	Overhang         int32
	DigitizedAspectX int32
	DigitizedAspectY int32
	FirstChar        uint16
	LastChar         uint16
	DefaultChar      uint16
	BreakChar        uint16
	Italic           byte
	Underlined       byte
	StruckOut        byte
	PitchAndFamily   byte
	FaceName         [32]uint16
}

const (
	lfWeightNormal     = 400
	cleartypeQuality   = 5 // CLEARTYPE_QUALITY
	defaultCharset     = 1 // DEFAULT_CHARSET
	outTTPrecis        = 4 // OUT_TT_PRECIS
	clipDefaultPrecis  = 0
	pitchAndFamilyVar  = 0
	loGPixelsPerInchY  = 90 // LOGPIXELSY
	antialiasedQuality = 4  // ANTIALIASED_QUALITY
)

var (
	dcOnce   sync.Once
	memDC    uintptr
	dpiOnce  sync.Once
	dpiScale = float32(1)

	fontMu    sync.Mutex
	fontCache = make(map[faceKey]uintptr, 32)
)

// ensureDC 懒加载一个内存 DC（CreateCompatibleDC(0) 不需要窗口）。
func ensureDC() uintptr {
	dcOnce.Do(func() {
		h, _, _ := procCreateCompatibleDC.Call(0)
		memDC = h
	})
	return memDC
}

// scale 返回系统 DPI / 96。
//
// 语义约定：Font.Size 是 DIP。GDI 只认像素，因此度量时按 scale 放大，
// 再把结果除回 scale，得到 DIP 尺寸。这样在 150% 缩放下排版宽度不变，
// 换行位置也不会漂移。
func scale() float32 {
	dpiOnce.Do(func() {
		dc := ensureDC()
		if dc == 0 {
			return
		}
		v, _, _ := procGetDeviceCaps.Call(dc, loGPixelsPerInchY)
		if v > 0 {
			dpiScale = float32(v) / 96.0
		}
	})
	return dpiScale
}

// FontHandle 返回缓存中的 GDI 字体句柄（HFONT）。调用方不得删除它。
func FontHandle(f Font) uintptr {
	if f.Size <= 0 {
		f.Size = 14
	}
	k := f.key()
	fontMu.Lock()
	defer fontMu.Unlock()
	if h, ok := fontCache[k]; ok {
		return h
	}
	dc := ensureDC()
	if dc == 0 {
		return 0
	}
	lf := logFontW{
		Height:         -int32(f.Size*scale() + 0.5),
		Weight:         int32(f.Weight),
		CharSet:        defaultCharset,
		OutPrecision:   outTTPrecis,
		ClipPrecision:  clipDefaultPrecis,
		Quality:        cleartypeQuality,
		PitchAndFamily: pitchAndFamilyVar,
		Italic:         boolByte(f.Italic),
		Underline:      boolByte(f.Underline),
	}
	family := f.Family
	if family == "" {
		family = "Segoe UI"
	}
	copyUTF16(lf.FaceName[:], family)

	h, _, _ := procCreateFontW.Call(
		uintptr(lf.Height), uintptr(lf.Width),
		uintptr(lf.Escapement), uintptr(lf.Orientation), uintptr(lf.Weight),
		uintptr(lf.Italic), uintptr(lf.Underline), uintptr(lf.StrikeOut),
		uintptr(lf.CharSet), uintptr(lf.OutPrecision), uintptr(lf.ClipPrecision),
		uintptr(lf.Quality), uintptr(lf.PitchAndFamily),
		uintptr(unsafe.Pointer(&lf.FaceName[0])),
	)
	if h == 0 {
		return 0
	}
	fontCache[k] = h
	return h
}

// measureString 用 GDI 度量单行文本，结果换算为 DIP。
func measureString(s string, f Font) geom.Size {
	dc := ensureDC()
	hf := FontHandle(f)
	if dc == 0 || hf == 0 {
		return geom.Sz(0, f.lineHeight())
	}
	sc := scale()

	fontMu.Lock()
	prev, _, _ := procSelectObject.Call(dc, hf)
	var sz struct{ CX, CY int32 }
	u := syscall.StringToUTF16Ptr(s)
	procGetTextExtentPoint32.Call(dc, uintptr(unsafe.Pointer(u)), uintptr(len(syscall.StringToUTF16(s))-1), uintptr(unsafe.Pointer(&sz)))
	if prev != 0 {
		procSelectObject.Call(dc, prev)
	}
	var tm textMetricW
	procSelectObject.Call(dc, hf)
	procGetTextMetricsW.Call(dc, uintptr(unsafe.Pointer(&tm)))
	if prev != 0 {
		procSelectObject.Call(dc, prev)
	}
	fontMu.Unlock()

	h := float32(sz.CY) / sc
	if h < f.Size {
		h = f.lineHeight()
	}
	return geom.Sz(float32(sz.CX)/sc, h)
}

// runeKey 是单字符推进的缓存键。
type runeKey struct {
	face faceKey
	r    rune
}

// runeWidthCache 缓存单字符推进宽度（DIP）。
//
// 断行是逐字累加宽度的：每次 LayoutText 都会把整段文本的每个 rune 走一遍。
// 不缓存时每次调用都是一次 GDI SelectObject/GetTextExtentPoint32/GetTextMetrics
// ——真窗实测整页重建 93ms 里约 40ms 花在这里（万次 FFI）。
var runeWidthCache = struct {
	sync.RWMutex
	m map[runeKey]float32
}{m: make(map[runeKey]float32, 1024)}

// runeAdvance 返回单个字符的推进宽度（DIP）。
func runeAdvance(r rune, f Font) float32 {
	k := runeKey{face: f.key(), r: r}
	runeWidthCache.RLock()
	v, ok := runeWidthCache.m[k]
	runeWidthCache.RUnlock()
	if ok {
		return v
	}
	v = measureString(string(r), f).W
	runeWidthCache.Lock()
	if len(runeWidthCache.m) > 8192 {
		runeWidthCache.m = make(map[runeKey]float32, 1024)
	}
	runeWidthCache.m[k] = v
	runeWidthCache.Unlock()
	return v
}

// fontMetrics 是字形单元度量（DIP）。
//
// ascent/descent 构成 GDI 的字符单元（tmHeight = ascent+descent），
// leading 是单元之间的外部行距（tmExternalLeading，通常为 0）。
type fontMetrics struct {
	ascent, descent, leading float32
}

// metricsCache 缓存字体单元度量：LayoutText 取基线、计算默认行高与
// PaintHeight 都要用，不缓存时每行都是两三次 GDI 调用。
var metricsCache = struct {
	sync.RWMutex
	m map[faceKey]fontMetrics
}{m: make(map[faceKey]fontMetrics, 32)}

// metricsOf 返回字体单元度量（DIP）。GDI 不可用时退化为 1.2×字号的
// 经验比例（0.8 ascent / 0.2 descent），保证无会话环境仍可排版。
func metricsOf(f Font) fontMetrics {
	k := f.key()
	metricsCache.RLock()
	v, ok := metricsCache.m[k]
	metricsCache.RUnlock()
	if ok {
		return v
	}
	dc := ensureDC()
	hf := FontHandle(f)
	if dc == 0 || hf == 0 {
		return fallbackMetrics(f)
	}
	fontMu.Lock()
	prev, _, _ := procSelectObject.Call(dc, hf)
	var tm textMetricW
	procGetTextMetricsW.Call(dc, uintptr(unsafe.Pointer(&tm)))
	if prev != 0 {
		procSelectObject.Call(dc, prev)
	}
	fontMu.Unlock()
	sc := scale()
	m := fontMetrics{
		ascent:  float32(tm.Ascent) / sc,
		descent: float32(tm.Descent) / sc,
		leading: float32(tm.ExternalLeading) / sc,
	}
	if m.ascent <= 0 || m.descent < 0 {
		return fallbackMetrics(f)
	}
	metricsCache.Lock()
	metricsCache.m[k] = m
	metricsCache.Unlock()
	return m
}

// fallbackMetrics 在无 GDI 时按 1.2×字号估算单元度量。
func fallbackMetrics(f Font) fontMetrics {
	cell := f.Size * 1.2
	if cell <= 0 {
		cell = 16
	}
	return fontMetrics{ascent: cell * 0.8, descent: cell * 0.2}
}

// clearPlatformCaches 清空平台层度量缓存（DPI/字体变化时由 ClearMeasureCache 调用）。
func clearPlatformCaches() {
	runeWidthCache.Lock()
	runeWidthCache.m = make(map[runeKey]float32, 1024)
	runeWidthCache.Unlock()
	metricsCache.Lock()
	metricsCache.m = make(map[faceKey]fontMetrics, 32)
	metricsCache.Unlock()
}

// ascentOf 返回基线到字形单元顶部的距离（DIP）。
func ascentOf(f Font) float32 {
	return metricsOf(f).ascent
}

// descentOf 返回基线到字形单元底部的距离（DIP）。
func descentOf(f Font) float32 {
	return metricsOf(f).descent
}

// defaultLineHeight 返回字体默认行高（DIP）：GDI 字符单元高加外部行距，
// 与 Win32/Qt/DirectWrite 的 normal 行距语义一致。
func defaultLineHeight(f Font) float32 {
	m := metricsOf(f)
	cell := m.ascent + m.descent
	if cell <= 0 {
		return f.Size * 1.2
	}
	return cell + m.leading
}

// ReleaseFonts 释放所有缓存的字体句柄（进程退出或 DPI 变化时调用）。
func ReleaseFonts() {
	fontMu.Lock()
	for k, h := range fontCache {
		procDeleteObject.Call(h)
		delete(fontCache, k)
	}
	fontMu.Unlock()
	ClearMeasureCache()
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// copyUTF16 把字符串写入定长 uint16 数组（截断，保证 0 结尾）。
func copyUTF16(dst []uint16, s string) {
	u := syscall.StringToUTF16(s)
	n := len(u)
	if n > len(dst) {
		n = len(dst)
	}
	copy(dst[:n], u[:n])
	dst[len(dst)-1] = 0
}

// ── 系统 UI 字体解析 ────────────────────────────────────────────────

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
)

// spiGetNonClientMetrics 是 SPI_GETNONCLIENTMETRICS。
const spiGetNonClientMetrics = 0x0029

// querySystemUIFont 查询系统 UI 字体族（lfMessageFont）。
//
// 用 SystemParametersInfo(SPI_GETNONCLIENTMETRICS) 取非客户区度量里的
// 消息字体——这正是 Windows 资源管理器/对话框使用的 UI 字体（中文系统
// 为 "Microsoft YaHei UI"，英文系统为 "Segoe UI"）。
//
// 为什么"扫描"而不是按固定偏移取：NONCLIENTMETRICSW 的布局随 Windows
// 版本变化（Vista 前无 iPaddedBorderWidth、无 caption/smCaption/menu
// 字体；实测 Win10 19045 返回的 StatusFont 落在偏移 24 而非标准的 44）。
// 硬编码偏移会读到错位的字节。这里扫描 4 对齐偏移、找第一个"Height 为
// 负、Weight 在 [100,900]、FaceName 非空可打印"的 LOGFONTW——结构合法
// 即命中，跨版本鲁棒。
func querySystemUIFont() string {
	// 按 Vista+ 的最大尺寸分配（504 字节）；cbSize 传 504，旧系统会自动
	// 截断只填它能填的部分。
	const bufSize = 504
	buf := make([]byte, bufSize)
	*(*uint32)(unsafe.Pointer(&buf[0])) = bufSize
	r, _, _ := procSystemParametersInfo.Call(
		spiGetNonClientMetrics, bufSize, uintptr(unsafe.Pointer(&buf[0])), 0)
	if r == 0 {
		return ""
	}
	const lfSize = 92 // sizeof(LOGFONTW)
	for off := 4; off+lfSize <= bufSize; off += 4 {
		lf := (*logFontW)(unsafe.Pointer(&buf[off]))
		if lf.Height >= 0 || lf.Height < -200 {
			continue
		}
		if lf.Weight < 100 || lf.Weight > 900 {
			continue
		}
		name := utf16FaceName(lf.FaceName[:])
		if len(name) < 3 {
			continue
		}
		return name
	}
	return ""
}

// utf16FaceName 把 UTF-16 定长数组转成字符串（到 0 结尾为止）。
func utf16FaceName(s []uint16) string {
	var rs []rune
	for _, c := range s {
		if c == 0 {
			break
		}
		if c < 32 {
			return ""
		}
		rs = append(rs, rune(c))
	}
	return string(rs)
}
