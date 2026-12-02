package textdraw

// provider.go：平台字形掩版来源。
//
// 与 Skia 的架构一致：字形像素由平台提供（Windows：DirectWrite；
// macOS/iOS：CoreText；Linux：FreeType），引擎负责掩版的 gamma
// 预混合、亚像素定位、缓存与合成。

// MaskProvider 是平台字形掩版接口。
type MaskProvider interface {
	// GlyphMask 返回字形掩版（ClearType 三通道 R,G,B 交错覆盖率）。
	// file/faceIndex 来自 text.FaceLocation；emSize 是设备像素字号；
	// mat 是命令矩阵线性部分（轴对齐时为恒等）；frac 是 1/4 像素笔位。
	// xoff/yoff 相对基线笔位（设备像素）。ok=false 表示无掩版。
	GlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8) (mask []uint8, w, h, xoff, yoff int, ok bool)
}

var maskProvider MaskProvider

// SetMaskProvider 注入平台掩版来源（测试/其它平台可替换）。
func SetMaskProvider(p MaskProvider) { maskProvider = p }

func activeMaskProvider() MaskProvider {
	if maskProvider == nil {
		maskProvider = defaultMaskProvider()
	}
	return maskProvider
}
