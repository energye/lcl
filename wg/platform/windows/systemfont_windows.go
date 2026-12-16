//go:build windows

package windows

import (
	"sync"
	"syscall"
	"unsafe"
)

// 系统 UI 字体查询：07-TEXT-ENGINE.md T1/T4 要求平台查询留在 host，
// text 只接收族名字符串。

var (
	user32Font               = syscall.NewLazyDLL("user32.dll")
	procSystemParametersInfo = user32Font.NewProc("SystemParametersInfoW")
)

// spiGetNonClientMetrics 是 SPI_GETNONCLIENTMETRICS。
const spiGetNonClientMetrics = 0x0029

// logFontW 布局（92 字节）。字段顺序必须与 wingdi.h 一致。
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

var systemUIFontCache struct {
	once sync.Once
	name string
}

// SystemUIFont 返回系统默认 UI 字体族名（如 Windows 中文的 "Microsoft YaHei UI"）。
//
// 用 SystemParametersInfo(SPI_GETNONCLIENTMETRICS) 取非客户区度量里的消息
// 字体。布局随 Windows 版本变化，这里扫描 4 对齐偏移、找第一个结构合法的
// LOGFONTW（Height 为负、Weight 在 [100,900]、FaceName 非空可打印），
// 跨版本鲁棒。空字符串表示查询失败。
func SystemUIFont() string {
	systemUIFontCache.once.Do(func() {
		systemUIFontCache.name = querySystemUIFont()
	})
	return systemUIFontCache.name
}

func querySystemUIFont() string {
	const bufSize = 504 // Vista+ NONCLIENTMETRICSW 最大尺寸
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
