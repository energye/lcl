package textdraw

import "math"

// preblend.go：Skia SkMaskGamma 的覆盖率预混合（纯 Go 移植）。
//
// Skia 在 8bit sRGB 空间做线性混合，因此先把字形覆盖率按显示传递函数
// 反解成"混合后正好呈现目标亮度"的 alpha（SkMaskGamma::PreBlend）。
// Chromium 在 Windows 的实测参数为 textContrast=1.0、textGamma=0
// （sRGB 传递函数）：其 DirectWrite 掩码经该 LUT 后的像素与 Edge 基准
// 平均差 <0.1/255。公式来自 Skia src/core/SkMaskGamma.cpp（BSD）。

const (
	preblendContrast = 1.0
	preblendGamma    = 0.0 // 0 表示 sRGB 传递函数
)

func srgbToLuma(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func srgbFromLuma(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1.0/2.4) - 0.055
}

// maskGammaTable 计算某个文字色分量（0..255，非预乘）对应的覆盖率
// 修正表：table[字形覆盖率] → 供 8bit 线性混合使用的 alpha。
func maskGammaTable(srcByte uint32) *[256]uint8 {
	src := float64(srcByte) / 255
	linSrc := srgbToLuma(src)
	dst := 1 - src
	linDst := srgbToLuma(dst)
	adjusted := preblendContrast * linDst

	var t [256]uint8
	for i := 0; i < 256; i++ {
		a := float64(i) / 255
		srca := a + (1-a)*adjusted*a
		linOut := linSrc*srca + (1-srca)*linDst
		out := srgbFromLuma(linOut)
		res := (out - dst) / (src - dst)
		v := int(math.Round(255 * res))
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		t[i] = uint8(v)
	}
	return &t
}

type preblendKey struct{ r, g, b uint32 }

type preblendTables struct {
	r, g, b *[256]uint8
	// lum 用于灰度蒙版（Skia 对 A8 用亮度色计算单表）。
	lum *[256]uint8
}

// preblendFor 返回文字色对应的三通道 + 亮度修正表，并在 Painter 内缓存
// （Painter 与 Container 同粒度、单线程使用，无需锁）。
func (p *Painter) preblendFor(sr, sg, sb, sa uint32) preblendTables {
	var rU, gU, bU uint32
	if sa > 0 && sa < 255 {
		rU = sr * 255 / sa
		gU = sg * 255 / sa
		bU = sb * 255 / sa
	} else {
		rU, gU, bU = sr, sg, sb
	}
	k := preblendKey{rU, gU, bU}
	for i := range p.pbKeys {
		if p.pbKeys[i] == k {
			return p.pbVals[i]
		}
	}
	lum := uint32((rU*77 + gU*150 + bU*29) >> 8)
	t := preblendTables{
		r:   maskGammaTable(rU),
		g:   maskGammaTable(gU),
		b:   maskGammaTable(bU),
		lum: maskGammaTable(lum),
	}
	if len(p.pbKeys) >= 16 {
		p.pbKeys = p.pbKeys[:0]
		p.pbVals = p.pbVals[:0]
	}
	p.pbKeys = append(p.pbKeys, k)
	p.pbVals = append(p.pbVals, t)
	return t
}
