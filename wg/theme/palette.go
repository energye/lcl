package theme

import (
	"math"

	"github.com/energye/lcl/wg/geom"
)

// 本文件是 @ant-design/colors@7.2.1（generate.js）与 @ant-design/fast-color@2.0.6
// 的逐语义移植，用于 antd 式 seed → 10 级色板。验收值以官方 UMD
// getDesignToken 实测表为准（testdata/antd-seed-tokens-5.29.3.json），
// 逐通道容差 ±1。
//
// 注意：npm 5.29.3 的 dist 与 GitHub tag 源码在暗色 getSolidColor 上不一致
// （dist 用 lighten、tag 源码写 darken）；实测表来自 dist，本实现对齐 dist。

// rgba 是内部颜色：整数 RGB + 浮点 alpha（FastColor 等价）。
type rgba struct {
	r, g, b int
	a       float64
}

func newRGBA(c geom.Color) rgba {
	return rgba{int(c.R), int(c.G), int(c.B), float64(c.A) / 255}
}

func (c rgba) toGeom() geom.Color {
	a := math.Round(c.a * 255)
	if a > 255 {
		a = 255
	}
	if a < 0 {
		a = 0
	}
	return geom.RGBAa(uint8(c.r), uint8(c.g), uint8(c.b), uint8(a))
}

func (c rgba) opacity(a float64) rgba { c.a = a; return c }

func (c rgba) toHex() string {
	const digits = "0123456789abcdef"
	out := []byte{'#'}
	put := func(v int) {
		out = append(out, digits[(v>>4)&0xF], digits[v&0xF])
	}
	put(c.r)
	put(c.g)
	put(c.b)
	return string(out)
}

func (c rgba) max3() int { return maxInt(c.r, maxInt(c.g, c.b)) }
func (c rgba) min3() int { return minInt(c.r, minInt(c.g, c.b)) }

// hue 返回 FastColor getHue：整数色相（0..360）。
func (c rgba) hue() float64 {
	delta := c.max3() - c.min3()
	if delta == 0 {
		return 0
	}
	var h float64
	switch c.max3() {
	case c.r:
		h = float64(c.g-c.b) / float64(delta)
		if c.g < c.b {
			h += 6
		}
	case c.g:
		h = float64(c.b-c.r)/float64(delta) + 2
	default:
		h = float64(c.r-c.g)/float64(delta) + 4
	}
	return math.Round(60 * h)
}

func (c rgba) saturation() float64 {
	delta := c.max3() - c.min3()
	if delta == 0 {
		return 0
	}
	return float64(delta) / float64(c.max3())
}

func (c rgba) lightness() float64 {
	return float64(c.max3()+c.min3()) / 510
}

func (c rgba) value() float64 {
	return float64(c.max3()) / 255
}

// fromHSV 对齐 FastColor.fromHsv（h 用原始值除 60 取扇区，不做 mod）。
func fromHSV(h, s, v float64) rgba {
	c := rgba{a: 1}
	vv := int(math.Round(v * 255))
	c.r, c.g, c.b = vv, vv, vv
	if s <= 0 {
		return c
	}
	hh := h / 60
	i := int(math.Floor(hh))
	f := hh - float64(i)
	p := int(math.Round(v * (1 - s) * 255))
	q := int(math.Round(v * (1 - s*f) * 255))
	t := int(math.Round(v * (1 - s*(1-f)) * 255))
	switch i {
	case 0:
		c.g, c.b = t, p
	case 1:
		c.r, c.b = q, p
	case 2:
		c.r, c.b = p, t
	case 3:
		c.r, c.g = p, q
	case 4:
		c.r, c.g = t, p
	default:
		c.g, c.b = p, q
	}
	return c
}

// fromHSL 对齐 FastColor.fromHsl。
func fromHSL(h, s, l, a float64) rgba {
	c := rgba{a: a}
	chroma := (1 - math.Abs(2*l-1)) * s
	huePrime := h / 60
	var r, g, b float64
	second := chroma * (1 - math.Abs(math.Mod(huePrime, 2)-1))
	switch {
	case huePrime >= 0 && huePrime < 1:
		r, g = chroma, second
	case huePrime >= 1 && huePrime < 2:
		r, g = second, chroma
	case huePrime >= 2 && huePrime < 3:
		g, b = chroma, second
	case huePrime >= 3 && huePrime < 4:
		g, b = second, chroma
	case huePrime >= 4 && huePrime < 5:
		r, b = second, chroma
	case huePrime >= 5 && huePrime < 6:
		r, b = chroma, second
	}
	lm := l - chroma/2
	c.r = int(math.Round((r + lm) * 255))
	c.g = int(math.Round((g + lm) * 255))
	c.b = int(math.Round((b + lm) * 255))
	return c
}

// darken 对齐 FastColor.darken（amount 为百分点）。
func (c rgba) darken(amount float64) rgba {
	l := c.lightness() - amount/100
	if l < 0 {
		l = 0
	}
	return fromHSL(c.hue(), c.saturation(), l, c.a)
}

// lighten 对齐 FastColor.lighten。
func (c rgba) lighten(amount float64) rgba {
	l := c.lightness() + amount/100
	if l > 1 {
		l = 1
	}
	return fromHSL(c.hue(), c.saturation(), l, c.a)
}

// mix 对齐 FastColor.mix（amount 0..100；alpha 取两位小数）。
func (c rgba) mix(o rgba, amount float64) rgba {
	p := amount / 100
	calc := func(a, b int) int {
		return int(math.Round(float64(b-a)*p + float64(a)))
	}
	c.r = calc(c.r, o.r)
	c.g = calc(c.g, o.g)
	c.b = calc(c.b, o.b)
	c.a = math.Round((c.a+(o.a-c.a)*p)*100) / 100
	return c
}

// ── 10 级色板 ──────────────────────────────────────────────────────

const (
	palHueStep         = 2.0
	palSatStep         = 0.16
	palSatStep2        = 0.05
	palBrightStep1     = 0.05
	palBrightStep2     = 0.15
	palLightColorCount = 5
	palDarkColorCount  = 4
)

// palDarkColorMap 是暗色板映射（@ant-design/colors generate.js）。
var palDarkColorMap = [10]struct {
	index  int
	amount float64
}{
	{7, 15}, {6, 25}, {5, 30}, {5, 45}, {5, 65},
	{5, 85}, {4, 90}, {3, 95}, {2, 97}, {1, 98},
}

// palHue 对齐 generate.js getHue。
func palHue(hsvH, i float64, light bool) float64 {
	var h float64
	if math.Round(hsvH) >= 60 && math.Round(hsvH) <= 240 {
		if light {
			h = math.Round(hsvH) - palHueStep*i
		} else {
			h = math.Round(hsvH) + palHueStep*i
		}
	} else {
		if light {
			h = math.Round(hsvH) + palHueStep*i
		} else {
			h = math.Round(hsvH) - palHueStep*i
		}
	}
	if h < 0 {
		h += 360
	} else if h >= 360 {
		h -= 360
	}
	return h
}

// palSat 对齐 generate.js getSaturation。
func palSat(hsvH, hsvS, i float64, light bool) float64 {
	if hsvH == 0 && hsvS == 0 {
		return hsvS
	}
	var s float64
	switch {
	case light:
		s = hsvS - palSatStep*i
	case i == palDarkColorCount:
		s = hsvS + palSatStep
	default:
		s = hsvS + palSatStep2*i
	}
	if s > 1 {
		s = 1
	}
	if light && i == palLightColorCount && s > 0.1 {
		s = 0.1
	}
	if s < 0.06 {
		s = 0.06
	}
	return math.Round(s*100) / 100
}

// palValue 对齐 generate.js getValue。
func palValue(hsvV, i float64, light bool) float64 {
	var v float64
	if light {
		v = hsvV + palBrightStep1*i
	} else {
		v = hsvV - palBrightStep2*i
	}
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	return math.Round(v*100) / 100
}

// generatePalette 对齐 @ant-design/colors generate(color)（亮色板）。
func generatePalette(seed rgba) [10]rgba {
	var out [10]rgba
	h, s, v := seed.hue(), seed.saturation(), seed.value()
	for i := float64(palLightColorCount); i > 0; i-- {
		out[palLightColorCount-int(i)] = fromHSV(palHue(h, i, true), palSat(h, s, i, true), palValue(v, i, true))
	}
	out[5] = seed
	for i := float64(1); i <= palDarkColorCount; i++ {
		out[5+int(i)] = fromHSV(palHue(h, i, false), palSat(h, s, i, false), palValue(v, i, false))
	}
	return out
}

// generateDarkPalette 对齐 generate(color, {theme:'dark'})。
func generateDarkPalette(seed rgba) [10]rgba {
	light := generatePalette(seed)
	bg := rgba{0x14, 0x14, 0x14, 1}
	var out [10]rgba
	for i, m := range palDarkColorMap {
		out[i] = bg.mix(light[m.index], m.amount)
	}
	return out
}

// GeneratePalette 返回 seed 的 10 级色板（level 1..10）。
//
// 亮色取 @ant-design/colors 亮色算法，暗色取暗色算法（antd 主题切换时
// 预设色板走同一 generate 入口）。
func GeneratePalette(seed geom.Color, dark bool) [10]geom.Color {
	c := newRGBA(seed)
	var src [10]rgba
	if dark {
		src = generateDarkPalette(c)
	} else {
		src = generatePalette(c)
	}
	var out [10]geom.Color
	for i, v := range src {
		out[i] = v.toGeom()
	}
	return out
}

// ── antd 预设色 ─────────────────────────────────────────────────────

// PresetColor 是 antd 官方预设主色。
type PresetColor struct {
	Name  string
	Label string // antd 官方中文名
	Seed  geom.Color
}

// Presets 是 antd 预设色列表（官方顺序，components/theme/util/genPresetColor）。
var Presets = []PresetColor{
	{"red", "薄暮", geom.RGBA(0xF5, 0x22, 0x2D)},
	{"volcano", "火山", geom.RGBA(0xFA, 0x54, 0x1C)},
	{"orange", "日暮", geom.RGBA(0xFA, 0x8C, 0x16)},
	{"gold", "金盏花", geom.RGBA(0xFA, 0xAD, 0x14)},
	{"yellow", "日出", geom.RGBA(0xFA, 0xDB, 0x14)},
	{"lime", "青柠", geom.RGBA(0xA0, 0xD9, 0x11)},
	{"green", "极光绿", geom.RGBA(0x52, 0xC4, 0x1A)},
	{"cyan", "明青", geom.RGBA(0x13, 0xC2, 0xC2)},
	{"blue", "拂晓蓝", geom.RGBA(0x16, 0x77, 0xFF)},
	{"geekblue", "极客蓝", geom.RGBA(0x2F, 0x54, 0xEB)},
	{"purple", "酱紫", geom.RGBA(0x72, 0x2E, 0xD1)},
	{"magenta", "洋红", geom.RGBA(0xEB, 0x2F, 0x96)},
}

// PresetSeed 按名查预设主色。
func PresetSeed(name string) (geom.Color, bool) {
	for _, p := range Presets {
		if p.Name == name {
			return p.Seed, true
		}
	}
	return geom.Color{}, false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
