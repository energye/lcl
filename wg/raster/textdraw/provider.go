package textdraw

// provider.go：平台字形掩版来源。
//
// 与 Skia 的架构一致：字形像素由平台提供（Windows：DirectWrite；
// macOS/iOS：CoreText；Linux：FreeType），引擎负责掩版的 gamma
// 预混合、亚像素定位、缓存与合成。

import (
	"github.com/energye/lcl/wg/text"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
)

// MaskProvider 是平台字形掩版接口。
type MaskProvider interface {
	// GlyphMask 返回字形掩版。file/faceIndex 来自 text.FaceLocation；
	// emSize 是设备像素字号；mat 是命令矩阵线性部分（轴对齐时为恒等）；
	// frac 是 1/4 像素笔位。xoff/yoff 相对基线笔位（设备像素）。
	// gray=true 要求灰度 AA 掩版（目标非不透明：LCD 子像素会污染预乘
	// 合成，浏览器/成熟框架同语义）；false 时轴对齐走 ClearType。
	// lcd=true：3 通道 R,G,B 交错覆盖率（ClearType 主路径）；
	// lcd=false：单通道覆盖率（灰度 AA/平台回退）。
	// ok=false 表示无掩版（空字形或平台后端失败）。
	GlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8, gray bool) (mask []uint8, w, h, xoff, yoff int, lcd bool, ok bool)
}

// ColorGlyphMaskProvider 由支持彩色位图字形（CBDT 等）的后端实现。
// 返回 BGRA 预乘像素（w*h*4）；非彩色字形返回 ok=false。
type ColorGlyphMaskProvider interface {
	ColorGlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8) (pixels []uint8, w, h, xoff, yoff int, ok bool)
}

var (
	maskProvider    MaskProvider
	defaultProvider MaskProvider
)

// SetMaskProvider 注入平台掩版来源（容器/真窗接线；测试可临时替换）。
func SetMaskProvider(p MaskProvider) { maskProvider = p }

// SetDefaultMaskProvider 注入平台默认掩版来源（组合根/测试按平台接线）。
//
// 与 SetMaskProvider 分离：显式槽被临时替换（SetMaskProvider(fp) +
// defer SetMaskProvider(nil)）后回落到平台默认，而不是静默无后端。
func SetDefaultMaskProvider(p MaskProvider) { defaultProvider = p }

func activeMaskProvider() MaskProvider {
	if maskProvider != nil {
		return maskProvider
	}
	return defaultMaskProvider()
}

// StageProbe 是后端可选诊断能力：报告三级掩版可达性。
type StageProbe interface {
	ProbeStages(file string, faceIndex int, gid uint32, emSize float32) (clear, alias, outline bool, w, h int)
}

// ProbeMaskStages 返回字形在平台后端的三级掩版可用性（Windows 诊断用）。
// stage 依次为 ClearType / ALIASED / 轮廓回退；ok=false 表示后端不支持探测。
func ProbeMaskStages(face *tsfont.Face, gid uint32, sizePx float32) (clear, alias, outline bool, w, h int, ok bool) {
	prov := activeMaskProvider()
	sp, isProbe := prov.(StageProbe)
	if !isProbe {
		return false, false, false, 0, 0, false
	}
	file, index, okLoc := text.FaceLocation(face)
	if !okLoc {
		return false, false, false, 0, 0, false
	}
	clear, alias, outline, w, h = sp.ProbeStages(file, index, gid, sizePx)
	return clear, alias, outline, w, h, true
}
