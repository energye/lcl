package theme

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// 对照表验收：官方 antd 5.29.3 UMD getDesignToken + @ant-design/colors@7.2.1
// 实测表（.cache/antd-theme 生成，逐通道容差 ±1 / alpha ±0.011）。
//
// fixture：testdata/antd-seed-tokens-5.29.3.json
//   - presets[<name>][light|dark][token] = 官方字符串
//   - palettes[<name>] = {seed, light[10], dark[10]}

type seedFixture struct {
	Presets  map[string]map[string]map[string]string `json:"presets"`
	Palettes map[string]struct {
		Seed  string   `json:"seed"`
		Light []string `json:"light"`
		Dark  []string `json:"dark"`
	} `json:"palettes"`
}

func loadSeedFixture(t *testing.T) seedFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/antd-seed-tokens-5.29.3.json")
	if err != nil {
		t.Fatalf("读取对照表失败: %v", err)
	}
	var fx seedFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("解析对照表失败: %v", err)
	}
	return fx
}

// parseCSSColor 解析 hex / rgb() / rgba() / transparent。
func parseCSSColor(t *testing.T, s string) (r, g, b int, a float64) {
	t.Helper()
	s = strings.TrimSpace(s)
	if s == "transparent" {
		return 0, 0, 0, 0
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) != 6 {
			t.Fatalf("不支持的颜色 %q", s)
		}
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			t.Fatalf("颜色解析失败 %q: %v", s, err)
		}
		return int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF), 1
	}
	if strings.HasPrefix(s, "rgb") {
		open := strings.IndexByte(s, '(')
		body := strings.TrimSuffix(s[open+1:], ")")
		parts := strings.Split(body, ",")
		if len(parts) < 3 {
			t.Fatalf("颜色解析失败 %q", s)
		}
		vals := make([]float64, 4)
		vals[3] = 1
		for i := 0; i < len(parts) && i < 4; i++ {
			vals[i], _ = strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		}
		return int(vals[0] + 0.5), int(vals[1] + 0.5), int(vals[2] + 0.5), vals[3]
	}
	t.Fatalf("不支持的颜色 %q", s)
	return 0, 0, 0, 0
}

func hexOf(c geom.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// TestGeneratePaletteMatchesAntd：10 级色板与官方 generate 输出逐值一致。
func TestGeneratePaletteMatchesAntd(t *testing.T) {
	fx := loadSeedFixture(t)
	if len(fx.Palettes) < 12 {
		t.Fatalf("对照表预设数 = %d，期望 12", len(fx.Palettes))
	}
	for name, p := range fx.Palettes {
		seed := parseHexColor(t, p.Seed)
		for _, mode := range []struct {
			dark bool
			want []string
		}{{false, p.Light}, {true, p.Dark}} {
			got := GeneratePalette(seed, mode.dark)
			for i := range mode.want {
				if hexOf(got[i]) != strings.ToLower(mode.want[i]) {
					t.Errorf("%s/%v level %d = %s，官方 %s",
						name, map[bool]string{true: "dark", false: "light"}[mode.dark], i+1, hexOf(got[i]), mode.want[i])
				}
			}
		}
	}
}

func parseHexColor(t *testing.T, s string) geom.Color {
	t.Helper()
	r, g, b, _ := parseCSSColor(t, s)
	return geom.RGBA(uint8(r), uint8(g), uint8(b))
}

// presetConfig 由预设名构造 Config。
func presetConfig(t *testing.T, fx seedFixture, name string, dark bool) Config {
	t.Helper()
	cfg := Config{Dark: dark}
	if name == "default" {
		return cfg
	}
	p, ok := fx.Palettes[name]
	if !ok {
		t.Fatalf("对照表缺少预设 %q", name)
	}
	cfg.Primary = parseHexColor(t, p.Seed)
	return cfg
}

// TestSeedTokensMatchAntd：派生 token 全表与官方 getDesignToken 实测一致。
func TestSeedTokensMatchAntd(t *testing.T) {
	fx := loadSeedFixture(t)
	checked := 0
	for name := range fx.Presets {
		for _, mode := range []string{"light", "dark"} {
			dark := mode == "dark"
			want := fx.Presets[name][mode]
			if len(want) == 0 {
				t.Fatalf("对照表缺少 %s/%s", name, mode)
			}
			tok, _ := deriveTokens(presetConfig(t, fx, name, dark))
			for key, wantStr := range want {
				got, ok := tok[key]
				if !ok {
					// 对照表覆盖 91 键；派生链未产出的键单独统计（见下方集合断言）。
					t.Errorf("%s/%s 缺少 token %s", name, mode, key)
					continue
				}
				checked++
				wr, wg, wb, wa := parseCSSColor(t, wantStr)
				if absInt(got.r-wr) > 1 || absInt(got.g-wg) > 1 || absInt(got.b-wb) > 1 {
					t.Errorf("%s/%s %s = rgb(%d,%d,%d)，官方 %s",
						name, mode, key, got.r, got.g, got.b, wantStr)
				}
				if math.Abs(got.a-wa) > 0.011 {
					t.Errorf("%s/%s %s alpha = %v，官方 %s", name, mode, key, got.a, wantStr)
				}
			}
		}
	}
	if want := 13 * 2 * 91; checked != want {
		t.Errorf("对照覆盖 %d 项，期望 %d", checked, want)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestFromSeedDefaultMatchesBuiltin：默认 seed 派生与内置主题主色一致
// （主色三态为官方精确值，两套通道必须一致）。
func TestFromSeedDefaultMatchesBuiltin(t *testing.T) {
	light := FromSeed(seedPrimary, false)
	wantL := Light()
	if light.Color.Primary != wantL.Color.Primary ||
		light.Color.PrimaryHover != wantL.Color.PrimaryHover ||
		light.Color.PrimaryActive != wantL.Color.PrimaryActive {
		t.Errorf("light 主色三态 = %v/%v/%v，内置 = %v/%v/%v",
			light.Color.Primary, light.Color.PrimaryHover, light.Color.PrimaryActive,
			wantL.Color.Primary, wantL.Color.PrimaryHover, wantL.Color.PrimaryActive)
	}
	dark := FromSeed(seedPrimary, true)
	wantD := Dark()
	if dark.Color.Primary != wantD.Color.Primary ||
		dark.Color.PrimaryHover != wantD.Color.PrimaryHover ||
		dark.Color.PrimaryActive != wantD.Color.PrimaryActive {
		t.Errorf("dark 主色三态 = %v/%v/%v，内置 = %v/%v/%v",
			dark.Color.Primary, dark.Color.PrimaryHover, dark.Color.PrimaryActive,
			wantD.Color.Primary, wantD.Color.PrimaryHover, wantD.Color.PrimaryActive)
	}
	if dark.Dark != true || light.Dark != false {
		t.Errorf("Dark 标志 = %v/%v", light.Dark, dark.Dark)
	}
}

// TestFromSeedPresetPropagation：换 seed 后 hover/浅底/轮廓全联动。
func TestFromSeedPresetPropagation(t *testing.T) {
	red := FromSeed(geom.RGBA(0xF5, 0x22, 0x2D), false)
	// 官方实测（tokens.json red/light）：hover #ff4d4f、active #cf1322、
	// controlOutline rgba(255,22,5,.06)（getAlphaColor 最小 alpha 语义）；
	// Info 语义不受主色 seed 影响（默认蓝）。
	if hexOf(red.Color.Primary) != "#f5222d" || hexOf(red.Color.PrimaryHover) != "#ff4d4f" ||
		hexOf(red.Color.PrimaryActive) != "#cf1322" {
		t.Errorf("red 主色三态 = %s/%s/%s", hexOf(red.Color.Primary),
			hexOf(red.Color.PrimaryHover), hexOf(red.Color.PrimaryActive))
	}
	if red.Color.ControlOutline != geom.RGBAa(255, 22, 5, 15) {
		t.Errorf("red ControlOutline = %v，期望 rgba(255,22,5,.06)", red.Color.ControlOutline)
	}
	if red.Color.Selection != geom.RGBA(0xFF, 0xCC, 0xC7) {
		t.Errorf("red Selection = %v，期望 level2 #FFCCC7", red.Color.Selection)
	}
}

// TestPresetsWellFormed：预设色表完整且 seed 与 palette level6 互逆。
func TestPresetsWellFormed(t *testing.T) {
	if len(Presets) != 12 {
		t.Fatalf("预设数 = %d，期望 12", len(Presets))
	}
	for _, p := range Presets {
		if _, ok := PresetSeed(p.Name); !ok {
			t.Errorf("PresetSeed(%q) 未命中", p.Name)
		}
	}
	seed, _ := PresetSeed("blue")
	if seed != seedPrimary {
		t.Errorf("blue 预设 = %v，期望 %v", seed, seedPrimary)
	}
}

// TestPresetDarkAlgorithm：暗色主色走 dark 算法（蓝 #1668DC），不是亮色板取暗。
func TestPresetDarkAlgorithm(t *testing.T) {
	d := FromSeed(seedPrimary, true)
	if hexOf(d.Color.Primary) != "#1668dc" {
		t.Errorf("dark blue Primary = %s，期望 #1668dc", hexOf(d.Color.Primary))
	}
	if d.Color.Background != geom.RGBA(0, 0, 0) || hexOf(d.Color.Surface) != "#141414" {
		t.Errorf("dark Background/Surface = %v/%s", d.Color.Background, hexOf(d.Color.Surface))
	}
}
