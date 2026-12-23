package theme

import (
	"math"

	"github.com/energye/lcl/wg/geom"
)

// 本文件按 antd 5.29.3 的 seed 派生算法（getDesignToken 实测表验收）
// 生成 wg 主题快照：seed → 10 级色板 → mapToken → aliasToken → Data。
//
// 与内置 Light/Dark 的关系：内置主题是逐值对齐官方输出的手写快照
// （含少量按 wg 语义手调的档位）；FromSeed/Build 则是同一算法的可参数化
// 通道，语义色按官方派生规则产出，颜色可能在内置手调值附近 ±数级。

// Config 是自定义主题参数（antd SeedToken 子集）。
//
// 零值字段取官方默认 seed（colorPrimary #1677FF、colorSuccess #52C41A、
// colorWarning #FAAD14、colorError #FF4D4F、colorInfo #1677FF）。
type Config struct {
	Primary geom.Color
	Success geom.Color
	Warning geom.Color
	Error   geom.Color
	Info    geom.Color
	Link    geom.Color // 零值跟随 Info（antd seed 默认）
	Dark    bool
}

// antd 5.29.3 默认 seed（themes/seed.ts）。
var (
	seedPrimary = geom.RGBA(0x16, 0x77, 0xFF)
	seedSuccess = geom.RGBA(0x52, 0xC4, 0x1A)
	seedWarning = geom.RGBA(0xFA, 0xAD, 0x14)
	seedError   = geom.RGBA(0xFF, 0x4D, 0x4F)
	seedInfo    = geom.RGBA(0x16, 0x77, 0xFF)
)

// FromSeed 用主色 seed 生成完整主题快照。
func FromSeed(seed geom.Color, dark bool) *Data {
	return Build(Config{Primary: seed, Dark: dark})
}

// Build 按 antd seed 派生规则生成主题快照。
func Build(cfg Config) *Data {
	cfg = normalizeConfig(cfg)
	t, pal := deriveTokens(cfg)
	dark := cfg.Dark

	surface := t["colorBgContainer"]
	// 半透明 token 的实色等价（GDI 文字通道丢 alpha）：composite(前景, 目标底)。
	onSurface := func(key string) geom.Color {
		return compositeOver(t[key], surface).toGeom()
	}

	base := Light()
	if dark {
		base = Dark()
	}
	d := &Data{
		Name: "seed",
		Dark: dark,
		Color: ColorTokens{
			Primary:       t["colorPrimary"].toGeom(),
			PrimaryHover:  t["colorPrimaryHover"].toGeom(),
			PrimaryActive: t["colorPrimaryActive"].toGeom(),
			OnPrimary:     t["colorWhite"].toGeom(),

			Background:      t["colorBgLayout"].toGeom(),
			Surface:         surface.toGeom(),
			SurfaceHover:    compositeOver(t["colorFillQuaternary"], surface).toGeom(),
			SurfaceActive:   compositeOver(t["colorFillTertiary"], surface).toGeom(),
			SurfaceSunken:   compositeOver(t["colorFillQuaternary"], surface).toGeom(),
			SurfaceDisabled: compositeOver(t["colorFillTertiary"], surface).toGeom(),

			FillHover:   t["colorFillTertiary"].toGeom(),
			FillActive:  t["colorFill"].toGeom(),
			BgTextHover: t["colorFillSecondary"].toGeom(),
			FillAlter:   t["colorFillAlter"].toGeom(),

			Border:       t["colorBorder"].toGeom(),
			BorderStrong: onSurface("colorTextQuaternary"),
			Split:        onSurface("colorSplit"),

			Text:            onSurface("colorText"),
			TextMuted:       onSurface("colorTextSecondary"),
			TextFaint:       onSurface("colorTextTertiary"),
			TextDescription: onSurface("colorTextDescription"),
			TextPlaceholder: onSurface("colorTextPlaceholder"),
			TextDisabled:    onSurface("colorTextDisabled"),
			OnDark:          t["colorWhite"].toGeom(),
			Icon:            onSurface("colorIcon"),
			IconHover:       onSurface("colorIconHover"),
			Spotlight:       compositeOver(t["colorBgSpotlight"], surface).toGeom(),

			Danger:            t["colorError"].toGeom(),
			DangerHover:       t["colorErrorHover"].toGeom(),
			DangerActive:      t["colorErrorActive"].toGeom(),
			DangerBg:          t["colorErrorBg"].toGeom(),
			DangerBgActive:    t["colorErrorBgActive"].toGeom(),
			DangerBorderHover: t["colorErrorBorderHover"].toGeom(),
			InfoBg:            t["colorInfoBg"].toGeom(),
			PrimaryBg:         t["colorPrimaryBg"].toGeom(),
			PrimaryBgHover:    t["colorPrimaryBgHover"].toGeom(),
			SuccessBg:         t["colorSuccessBg"].toGeom(),
			WarningBg:         t["colorWarningBg"].toGeom(),
			InfoBorder:        t["colorInfoBorder"].toGeom(),
			SuccessBorder:     t["colorSuccessBorder"].toGeom(),
			WarningBorder:     t["colorWarningBorder"].toGeom(),
			DangerBorder:      t["colorErrorBorder"].toGeom(),
			OnDanger:          t["colorWhite"].toGeom(),
			Warning:           t["colorWarning"].toGeom(),
			WarningHover:      t["colorWarningHover"].toGeom(),
			Success:           t["colorSuccess"].toGeom(),
			Info:              t["colorInfo"].toGeom(),
			FocusRing:         t["colorPrimary"].toGeom(),
			Selection:         pal[1].toGeom(),

			Overlay: t["colorBgMask"].toGeom(),

			Elevated: t["colorBgElevated"].toGeom(),

			ControlOutline:    t["controlOutline"].toGeom(),
			ControlTmpOutline: t["controlTmpOutline"].toGeom(),
			ErrorOutline:      t["colorErrorOutline"].toGeom(),

			Shadow: base.Color.Shadow,
		},
		Radius:    base.Radius,
		Space:     base.Space,
		Font:      base.Font,
		Motion:    base.Motion,
		Elevation: base.Elevation,
		Z:         defaultZ(),
	}
	return d
}

// compositeOver 把带 alpha 的前景合成到不透明底色上，返回实色。
func compositeOver(fg, bg rgba) rgba {
	a := fg.a
	return rgba{
		r: int(math.Round(float64(fg.r)*a + float64(bg.r)*(1-a))),
		g: int(math.Round(float64(fg.g)*a + float64(bg.g)*(1-a))),
		b: int(math.Round(float64(fg.b)*a + float64(bg.b)*(1-a))),
		a: 1,
	}
}

// getAlphaColor 对齐 antd util/getAlphaColor：返回最小 alpha 的等价色
// （合成到 bg 后等于 front 的 RGB）。
func getAlphaColor(front, bg rgba) rgba {
	if front.a < 1 {
		return front
	}
	fA := 0.0
	for i := 1; i <= 100; i++ {
		fA += 0.01
		r := math.Round((float64(front.r) - float64(bg.r)*(1-fA)) / fA)
		g := math.Round((float64(front.g) - float64(bg.g)*(1-fA)) / fA)
		b := math.Round((float64(front.b) - float64(bg.b)*(1-fA)) / fA)
		if inByte(r) && inByte(g) && inByte(b) {
			return rgba{int(r), int(g), int(b), math.Round(fA*100) / 100}
		}
	}
	return rgba{front.r, front.g, front.b, 1}
}

func inByte(v float64) bool { return v >= 0 && v <= 255 }

// paletteMap 是 antd 语义映射后的 10 级色板（index 0 = level 1）。
type paletteMap [10]rgba

// mapPalette 对齐 default(colors.ts)/dark(colors.ts) 的 level 映射。
func mapPalette(seed rgba, dark bool) paletteMap {
	var src [10]rgba
	if dark {
		src = generateDarkPalette(seed)
		return paletteMap{src[0], src[1], src[2], src[3], src[6], src[5], src[4], src[6], src[5], src[4]}
	}
	src = generatePalette(seed)
	return paletteMap{src[0], src[1], src[2], src[3], src[4], src[5], src[6], src[4], src[5], src[6]}
}

// neutralTokens 对齐 default/dark colors.ts 的 generateNeutralColorPalettes。
func neutralTokens(dark bool) tokenMap {
	var bg, fg rgba
	if dark {
		bg, fg = rgba{0, 0, 0, 1}, rgba{0xFF, 0xFF, 0xFF, 1}
	} else {
		bg, fg = rgba{0xFF, 0xFF, 0xFF, 1}, rgba{0, 0, 0, 1}
	}
	solid := func(amount float64) rgba {
		if dark {
			return bg.lighten(amount)
		}
		return bg.darken(amount)
	}
	alpha := func(a float64) rgba { return fg.opacity(a) }
	if dark {
		return tokenMap{
			"colorBgBase": bg, "colorTextBase": fg,
			"colorText": alpha(0.85), "colorTextSecondary": alpha(0.65),
			"colorTextTertiary": alpha(0.45), "colorTextQuaternary": alpha(0.25),
			"colorFill": alpha(0.18), "colorFillSecondary": alpha(0.12),
			"colorFillTertiary": alpha(0.08), "colorFillQuaternary": alpha(0.04),
			"colorBgSolid": alpha(0.95), "colorBgSolidHover": alpha(1), "colorBgSolidActive": alpha(0.9),
			"colorBgElevated": solid(12), "colorBgContainer": solid(8), "colorBgLayout": solid(0),
			"colorBgSpotlight": solid(26), "colorBgBlur": alpha(0.04),
			"colorBorder": solid(26), "colorBorderSecondary": solid(19),
		}
	}
	return tokenMap{
		"colorBgBase": bg, "colorTextBase": fg,
		"colorText": alpha(0.88), "colorTextSecondary": alpha(0.65),
		"colorTextTertiary": alpha(0.45), "colorTextQuaternary": alpha(0.25),
		"colorFill": alpha(0.15), "colorFillSecondary": alpha(0.06),
		"colorFillTertiary": alpha(0.04), "colorFillQuaternary": alpha(0.02),
		"colorBgSolid": alpha(1), "colorBgSolidHover": alpha(0.75), "colorBgSolidActive": alpha(0.95),
		"colorBgElevated": solid(0), "colorBgContainer": solid(0), "colorBgLayout": solid(4),
		"colorBgSpotlight": alpha(0.85), "colorBgBlur": rgba{a: 0},
		"colorBorder": solid(15), "colorBorderSecondary": solid(6),
	}
}

type tokenMap map[string]rgba

// normalizeConfig 为零值字段填入官方默认 seed。
func normalizeConfig(cfg Config) Config {
	if cfg.Primary == (geom.Color{}) {
		cfg.Primary = seedPrimary
	}
	if cfg.Success == (geom.Color{}) {
		cfg.Success = seedSuccess
	}
	if cfg.Warning == (geom.Color{}) {
		cfg.Warning = seedWarning
	}
	if cfg.Error == (geom.Color{}) {
		cfg.Error = seedError
	}
	if cfg.Info == (geom.Color{}) {
		cfg.Info = seedInfo
	}
	if cfg.Link == (geom.Color{}) {
		cfg.Link = cfg.Info
	}
	return cfg
}

// deriveTokens 是完整派生链：seed → 语义域色板 → mapToken → aliasToken。
func deriveTokens(cfg Config) (tokenMap, paletteMap) {
	cfg = normalizeConfig(cfg)
	dark := cfg.Dark
	primary := mapPalette(newRGBA(cfg.Primary), dark)
	success := mapPalette(newRGBA(cfg.Success), dark)
	warning := mapPalette(newRGBA(cfg.Warning), dark)
	errorP := mapPalette(newRGBA(cfg.Error), dark)
	info := mapPalette(newRGBA(cfg.Info), dark)
	link := mapPalette(newRGBA(cfg.Link), dark)

	t := neutralTokens(dark)

	t["colorPrimaryBg"] = primary[0]
	t["colorPrimaryBgHover"] = primary[1]
	t["colorPrimaryBorder"] = primary[2]
	t["colorPrimaryBorderHover"] = primary[3]
	t["colorPrimaryHover"] = primary[4]
	t["colorPrimary"] = primary[5]
	t["colorPrimaryActive"] = primary[6]
	t["colorPrimaryTextHover"] = primary[7]
	t["colorPrimaryText"] = primary[8]
	t["colorPrimaryTextActive"] = primary[9]

	t["colorSuccessBg"] = success[0]
	t["colorSuccessBgHover"] = success[1]
	t["colorSuccessBorder"] = success[2]
	t["colorSuccessBorderHover"] = success[3]
	t["colorSuccessHover"] = success[3]
	t["colorSuccess"] = success[5]
	t["colorSuccessActive"] = success[6]
	t["colorSuccessTextHover"] = success[7]
	t["colorSuccessText"] = success[8]
	t["colorSuccessTextActive"] = success[9]

	t["colorErrorBg"] = errorP[0]
	t["colorErrorBgHover"] = errorP[1]
	t["colorErrorBgFilledHover"] = errorP[0].mix(errorP[2], 50)
	t["colorErrorBgActive"] = errorP[2]
	t["colorErrorBorder"] = errorP[2]
	t["colorErrorBorderHover"] = errorP[3]
	t["colorErrorHover"] = errorP[4]
	t["colorError"] = errorP[5]
	t["colorErrorActive"] = errorP[6]
	t["colorErrorTextHover"] = errorP[7]
	t["colorErrorText"] = errorP[8]
	t["colorErrorTextActive"] = errorP[9]

	t["colorWarningBg"] = warning[0]
	t["colorWarningBgHover"] = warning[1]
	t["colorWarningBorder"] = warning[2]
	t["colorWarningBorderHover"] = warning[3]
	t["colorWarningHover"] = warning[3]
	t["colorWarning"] = warning[5]
	t["colorWarningActive"] = warning[6]
	t["colorWarningTextHover"] = warning[7]
	t["colorWarningText"] = warning[8]
	t["colorWarningTextActive"] = warning[9]

	t["colorInfoBg"] = info[0]
	t["colorInfoBgHover"] = info[1]
	t["colorInfoBorder"] = info[2]
	t["colorInfoBorderHover"] = info[3]
	t["colorInfoHover"] = info[3]
	t["colorInfo"] = info[5]
	t["colorInfoActive"] = info[6]
	t["colorInfoTextHover"] = info[7]
	t["colorInfoText"] = info[8]
	t["colorInfoTextActive"] = info[9]

	t["colorLinkHover"] = link[3]
	t["colorLink"] = link[5]
	t["colorLinkActive"] = link[6]

	t["colorBgMask"] = rgba{0, 0, 0, 0.45}
	t["colorWhite"] = rgba{0xFF, 0xFF, 0xFF, 1}

	if dark {
		// 暗色选中项背景取描边档（antd dark 算法覆盖）。
		t["colorPrimaryBg"] = t["colorPrimaryBorder"]
		t["colorPrimaryBgHover"] = t["colorPrimaryBorderHover"]
	}

	// aliasToken（util/alias.ts 中与颜色相关的子集）。
	t["colorFillContent"] = t["colorFillSecondary"]
	t["colorBgContainerDisabled"] = t["colorFillTertiary"]
	t["colorSplit"] = getAlphaColor(t["colorBorderSecondary"], t["colorBgContainer"])
	t["colorTextPlaceholder"] = t["colorTextQuaternary"]
	t["colorTextDisabled"] = t["colorTextQuaternary"]
	t["colorTextHeading"] = t["colorText"]
	t["colorTextDescription"] = t["colorTextTertiary"]
	t["colorBgTextHover"] = t["colorFillSecondary"]
	t["colorBgTextActive"] = t["colorFill"]
	t["colorIcon"] = t["colorTextTertiary"]
	t["colorIconHover"] = t["colorText"]
	t["colorErrorOutline"] = getAlphaColor(t["colorErrorBg"], t["colorBgContainer"])
	t["controlTmpOutline"] = t["colorFillQuaternary"]
	t["controlOutline"] = getAlphaColor(t["colorPrimaryBg"], t["colorBgContainer"])
	return t, primary
}
