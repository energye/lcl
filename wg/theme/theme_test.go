package theme

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
)

// 黄金值测试：**外观对齐的真相源（替代官方截图对照）**。
//
// antd v5 默认主题的关键颜色/圆角/字号/控件高值逐值锁定——截图对照
// 成本高且不可执行验证，token 值断言即改即测：任何 token 改动导致
// 与官方值或既定设计漂移，本测试先挂。规格来源=antd v5 默认算法
// 的输出值（light 注释标注官方十六进制；alpha 通道保留原始值）。
//
// 注意两类断言对象：
//  1. 纯色 token（Solid 语义）：断言 RGB 与官方值相等；
//  2. 半透明 token（FillHover/FillActive/Overlay/Shadow）：组件渲染
//     时与白底（light）或黑底（dark）混合，此处断言**原始 RGBA**，
//     混合等价色以注释标注。
//
// Space 阶梯是 wg 自身的紧凑设计（非官方 8/12/16/24/32），黄金值
// 测试冻结现状防回归，注释如实标注差异。

func c(col geom.Color) [3]int {
	return [3]int{int(col.R), int(col.G), int(col.B)}
}

func want(t *testing.T, got, want [3]int, name string) {
	t.Helper()
	d := 0
	for i := 0; i < 3; i++ {
		d += (got[i] - want[i]) * (got[i] - want[i])
	}
	if d != 0 {
		t.Errorf("%s = %v，与官方值 %v 漂移（分量差平方和 %d）", name, got, want, d)
	}
}

func wantAlpha(t *testing.T, col geom.Color, a uint8, name string) {
	t.Helper()
	if col.A != a {
		t.Errorf("%s alpha = %v，期望 %v", name, col.A, a)
	}
}

// TestDefaultTokenColors：light 色板与 antd 默认主题逐值相等。
func TestDefaultTokenColors(t *testing.T) {
	th := Default()
	col := th.Color
	// antd 官方值：primary #1677FF / hover #4096FF / active #0958D9。
	want(t, c(col.Primary), [3]int{22, 119, 255}, "Primary #1677FF")
	want(t, c(col.PrimaryHover), [3]int{64, 150, 255}, "PrimaryHover #4096FF")
	want(t, c(col.PrimaryActive), [3]int{9, 88, 217}, "PrimaryActive #0958D9")
	want(t, c(col.OnPrimary), [3]int{255, 255, 255}, "OnPrimary #FFFFFF")

	// 背景与中性阶：白底/容器 #FFFFFF、fill #F0F0F0、填充三级 #FAFAFA。
	want(t, c(col.Surface), [3]int{255, 255, 255}, "Surface #FFFFFF")
	want(t, c(col.SurfaceActive), [3]int{240, 240, 240}, "SurfaceActive #F0F0F0")
	want(t, c(col.SurfaceSunken), [3]int{250, 250, 250}, "SurfaceSunken #FAFAFA")
	want(t, c(col.SurfaceDisabled), [3]int{245, 245, 245}, "SurfaceDisabled #F5F5F5")
	want(t, c(col.SurfaceHover), [3]int{250, 250, 250}, "SurfaceHover #FAFAFA")

	// 填充与描边：rgba(0,0,0,.04)/.15 原值 + #D9D9D9/#BFBFBF。
	want(t, c(col.FillHover), [3]int{0, 0, 0}, "FillHover 原始 RGB（白底等价 #F5F5F5）")
	wantAlpha(t, col.FillHover, 10, "FillHover alpha（=rgba(0,0,0,.04)）")
	want(t, c(col.FillActive), [3]int{0, 0, 0}, "FillActive 原始 RGB")
	wantAlpha(t, col.FillActive, 38, "FillActive alpha（=rgba(0,0,0,.15)）")
	want(t, c(col.BgTextHover), [3]int{0, 0, 0}, "BgTextHover 原始 RGB")
	wantAlpha(t, col.BgTextHover, 15, "BgTextHover alpha（=rgba(0,0,0,.06)）")
	want(t, c(col.Border), [3]int{217, 217, 217}, "Border #D9D9D9")
	want(t, c(col.BorderStrong), [3]int{191, 191, 191}, "BorderStrong #BFBFBF")
	want(t, c(col.Split), [3]int{240, 240, 240}, "Split #F0F0F0（colorSplit rgba(5,5,5,.06) 白底等价）")

	// 文字：colorText(.88)/secondary(.65)/tertiary(.45)/placeholder 实色等价。
	want(t, c(col.Text), [3]int{31, 31, 31}, "Text 实色等价 #1F1F1F（rgba(0,0,0,.88) 白底）")
	want(t, c(col.TextMuted), [3]int{89, 89, 89}, "TextMuted #595959")
	want(t, c(col.TextFaint), [3]int{140, 140, 140}, "TextFaint #8C8C8C")
	want(t, c(col.TextDescription), [3]int{140, 140, 140}, "TextDescription #8C8C8C（colorTextDescription .45 白底）")
	want(t, c(col.TextPlaceholder), [3]int{191, 191, 191}, "TextPlaceholder #BFBFBF")
	want(t, c(col.TextDisabled), [3]int{191, 191, 191}, "TextDisabled #BFBFBF（colorTextDisabled .25 白底）")
	want(t, c(col.PrimaryBg), [3]int{230, 244, 255}, "PrimaryBg #E6F4FF（colorPrimaryBg）")
	want(t, c(col.PrimaryBgHover), [3]int{186, 224, 255}, "PrimaryBgHover #BAE0FF（colorPrimaryBgHover）")

	// 语义色：#52C41A / #FAAD14 / #FF4D4F 系（含 hover/active/底色）。
	want(t, c(col.Success), [3]int{82, 196, 26}, "Success #52C41A")
	want(t, c(col.Warning), [3]int{250, 173, 20}, "Warning #FAAD14")
	want(t, c(col.WarningHover), [3]int{255, 197, 61}, "WarningHover #FFC53D")
	want(t, c(col.Danger), [3]int{255, 77, 79}, "Danger #FF4D4F")
	want(t, c(col.DangerHover), [3]int{255, 120, 117}, "DangerHover #FF7875")
	want(t, c(col.DangerActive), [3]int{217, 54, 62}, "DangerActive #D9363E")
	want(t, c(col.DangerBg), [3]int{255, 242, 240}, "DangerBg #FFF2F0")
	want(t, c(col.DangerBgActive), [3]int{255, 204, 199}, "DangerBgActive #FFCCC7")
	want(t, c(col.DangerBorderHover), [3]int{255, 163, 158}, "DangerBorderHover #FFA39E")
	// Alert 语义底色/边框（antd 5.29.3 官方值）。
	want(t, c(col.InfoBg), [3]int{230, 244, 255}, "InfoBg #E6F4FF")
	want(t, c(col.SuccessBg), [3]int{246, 255, 237}, "SuccessBg #F6FFED")
	want(t, c(col.WarningBg), [3]int{255, 251, 230}, "WarningBg #FFFBE6")
	want(t, c(col.InfoBorder), [3]int{145, 202, 255}, "InfoBorder #91CAFF")
	want(t, c(col.SuccessBorder), [3]int{183, 235, 143}, "SuccessBorder #B7EB8F")
	want(t, c(col.WarningBorder), [3]int{255, 229, 143}, "WarningBorder #FFE58F")
	want(t, c(col.DangerBorder), [3]int{255, 163, 158}, "DangerBorder #FFA39E")
	// 图标（colorIcon/colorIconHover）的实色等价。
	want(t, c(col.Icon), [3]int{140, 140, 140}, "Icon #8C8C8C（rgba(0,0,0,.45) 白底）")
	want(t, c(col.IconHover), [3]int{31, 31, 31}, "IconHover #1F1F1F（rgba(0,0,0,.88) 白底）")
	want(t, c(col.OnDanger), [3]int{255, 255, 255}, "OnDanger #FFFFFF")
	want(t, c(col.Selection), [3]int{186, 224, 255}, "Selection #BAE0FF（primary 淡底）")
	want(t, c(col.Info), [3]int{22, 119, 255}, "Info = Primary")
	want(t, c(col.FocusRing), [3]int{22, 119, 255}, "FocusRing = Primary")

	// 浮层遮罩 rgba(0,0,0,.45) 原值。
	want(t, c(col.Overlay), [3]int{0, 0, 0}, "Overlay 原始 RGB（黑底等价 rgba(0,0,0,.45)）")
	wantAlpha(t, col.Overlay, 115, "Overlay alpha（≈.45）")

	// Button 投影 alias（antd 5.29.3 getDesignToken 实测原始 RGBA）。
	want(t, c(col.ControlOutline), [3]int{5, 145, 255}, "ControlOutline 原始 RGB")
	wantAlpha(t, col.ControlOutline, 26, "ControlOutline alpha（≈.1）")
	want(t, c(col.ControlTmpOutline), [3]int{0, 0, 0}, "ControlTmpOutline 原始 RGB")
	wantAlpha(t, col.ControlTmpOutline, 5, "ControlTmpOutline alpha（≈.02）")
	want(t, c(col.ErrorOutline), [3]int{255, 38, 5}, "ErrorOutline 原始 RGB")
	wantAlpha(t, col.ErrorOutline, 15, "ErrorOutline alpha（≈.06）")
}

// TestDefaultTokenRadiusFont：圆角与字号与官方值逐值相等。
func TestDefaultTokenRadiusFont(t *testing.T) {
	th := Default()
	// antd borderRadius：SM 4 / Base 6 / LG 8 / pill 999。
	if th.Radius.SM != 4 || th.Radius.Base != 6 || th.Radius.LG != 8 || th.Radius.Pill != 999 {
		t.Errorf("Radius = SM%v Base%v LG%v Pill%v，与官方 4/6/8/999 不符",
			th.Radius.SM, th.Radius.Base, th.Radius.LG, th.Radius.Pill)
	}
	// antd 字号：xs 11 / sm 12 / base 14 / lg 16 / xl 20 / title 24。
	ft := th.Font
	if ft.SizeXS != 11 || ft.SizeSM != 12 || ft.SizeBase != 14 || ft.SizeLG != 16 || ft.SizeXL != 20 || ft.SizeTitle != 24 {
		t.Errorf("Font = %+v，与官方字号 11/12/14/16/20/24 不符", ft)
	}
	if ft.LineHeight != 1.5 {
		t.Errorf("LineHeight = %v，期望 1.5", ft.LineHeight)
	}
}

// TestDefaultTokenSpace：间距阶梯冻结 wg 紧凑设计（非官方 8/12/16/24/32），
// 防回归漂移；如实标注与官方的差异。
func TestDefaultTokenSpace(t *testing.T) {
	th := Default()
	sp := th.Space
	wantN(t, sp.XS, 2, "Space.XS（wg 紧凑阶梯，官方 xs=8）")
	wantN(t, sp.SM, 4, "Space.SM（wg 紧凑阶梯，官方 sm=12）")
	wantN(t, sp.MD, 8, "Space.MD（wg 紧凑阶梯，官方 md=16）")
	wantN(t, sp.LG, 12, "Space.LG（wg 紧凑阶梯，官方 lg=24）")
	wantN(t, sp.XL, 16, "Space.XL（wg 紧凑阶梯，官方 xl=32）")
	wantN(t, sp.XXL, 24, "Space.XXL（wg 紧凑阶梯）")
}

func wantN(t *testing.T, got, want float32, name string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v，期望 %v", name, got, want)
	}
}

// TestDarkTokenColors：暗色主题同键换值（dark 算法基底），关键色锁定。
func TestDarkTokenColors(t *testing.T) {
	th := Dark()
	col := th.Color
	// dark 算法：primary #1668DC（hover #3C89E8 / active #1554AD）。
	want(t, c(col.Primary), [3]int{22, 104, 220}, "Dark Primary #1668DC")
	want(t, c(col.PrimaryHover), [3]int{60, 137, 232}, "Dark PrimaryHover #3C89E8")
	// dark 算法：#49AA19 / #D89614 / #DC4446 / #1668DC。
	want(t, c(col.Success), [3]int{73, 170, 25}, "Dark Success #49AA19")
	want(t, c(col.Warning), [3]int{216, 150, 20}, "Dark Warning #D89614")
	want(t, c(col.Danger), [3]int{220, 68, 70}, "Dark Danger #DC4446")
	// 状态底/边与 antd 5.29.3 暗色算法实测一致。
	want(t, c(col.InfoBg), [3]int{17, 26, 44}, "Dark InfoBg #111A2C")
	want(t, c(col.PrimaryBg), [3]int{21, 50, 91}, "Dark PrimaryBg #15325B（colorPrimaryBg）")
	want(t, c(col.PrimaryBgHover), [3]int{21, 65, 126}, "Dark PrimaryBgHover #15417E（colorPrimaryBgHover）")
	want(t, c(col.TextDisabled), [3]int{93, 93, 93}, "Dark TextDisabled #5D5D5D（colorTextDisabled .25）")
	want(t, c(col.SuccessBg), [3]int{22, 35, 18}, "Dark SuccessBg #162312")
	want(t, c(col.WarningBg), [3]int{43, 33, 17}, "Dark WarningBg #2B2111")
	want(t, c(col.DangerBg), [3]int{44, 22, 24}, "Dark DangerBg #2C1618")
	want(t, c(col.DangerBgActive), [3]int{91, 37, 38}, "Dark DangerBgActive #5B2526")
	want(t, c(col.DangerBorderHover), [3]int{126, 46, 47}, "Dark DangerBorderHover #7E2E2F")
	want(t, c(col.InfoBorder), [3]int{21, 50, 91}, "Dark InfoBorder #15325B")
	want(t, c(col.SuccessBorder), [3]int{39, 73, 22}, "Dark SuccessBorder #274916")
	want(t, c(col.WarningBorder), [3]int{89, 66, 20}, "Dark WarningBorder #594214")
	want(t, c(col.DangerBorder), [3]int{91, 37, 38}, "Dark DangerBorder #5B2526")
	want(t, c(col.Icon), [3]int{126, 126, 126}, "Dark Icon #7E7E7E（rgba(255,255,255,.45)）")
	want(t, c(col.IconHover), [3]int{219, 219, 219}, "Dark IconHover #DBDBDB")
	// 背景基底 #141414；文字 rgba(255,255,255,.85) 白底混合等价。
	want(t, c(col.Surface), [3]int{20, 20, 20}, "Dark Surface #141414")
	want(t, c(col.Text), [3]int{219, 219, 219}, "Dark Text 实色等价 #DBDBDB")
	want(t, c(col.TextDescription), [3]int{126, 126, 126}, "Dark TextDescription #7E7E7E（rgba(255,255,255,.45) 在 #141414 等价）")
	want(t, c(col.BgTextHover), [3]int{255, 255, 255}, "Dark BgTextHover 原始 RGB")
	wantAlpha(t, col.BgTextHover, 31, "Dark BgTextHover alpha（≈.12）")
	want(t, c(col.Split), [3]int{48, 48, 48}, "Dark Split #303030（rgba(255,255,255,.12) 在 #141414 等价）")
	// dark 遮罩 rgba(0,0,0,.65) 原值。
	want(t, c(col.Overlay), [3]int{0, 0, 0}, "Dark Overlay 原始 RGB")
	wantAlpha(t, col.Overlay, 166, "Dark Overlay alpha（≈.65）")

	// dark Button 投影 alias（实测）：rgba(23,117,249,.31) /
	// rgba(255,255,255,.04) / rgba(238,38,56,.11)。
	want(t, c(col.ControlOutline), [3]int{23, 117, 249}, "Dark ControlOutline 原始 RGB")
	wantAlpha(t, col.ControlOutline, 79, "Dark ControlOutline alpha（≈.31）")
	want(t, c(col.ControlTmpOutline), [3]int{255, 255, 255}, "Dark ControlTmpOutline 原始 RGB")
	wantAlpha(t, col.ControlTmpOutline, 10, "Dark ControlTmpOutline alpha（≈.04）")
	want(t, c(col.ErrorOutline), [3]int{238, 38, 56}, "Dark ErrorOutline 原始 RGB")
	wantAlpha(t, col.ErrorOutline, 28, "Dark ErrorOutline alpha（≈.11）")
}

// TestDarkSameRadiusFontSpace：几何 token 双主题一致（同键同值）。
func TestDarkSameRadiusFontSpace(t *testing.T) {
	l, d := Light(), Dark()
	if d.Radius != l.Radius {
		t.Errorf("dark/light Radius 不一致：%+v vs %+v", d.Radius, l.Radius)
	}
	if d.Space != l.Space {
		t.Errorf("dark/light Space 不一致：%+v vs %+v", d.Space, l.Space)
	}
	if d.Font != l.Font {
		t.Errorf("dark/light Font 不一致：%+v vs %+v", d.Font, l.Font)
	}
}

// ── 动画 token 与 CSS cubic-bezier ─────────────────────────────────

// TestMotionTokensMatchAntd 锁定 antd 5.29.3 的 motion token：
// motionBase=0、motionUnit=0.1 → 0.1/0.2/0.3s；8 条曲线与包级函数同值。
func TestMotionTokensMatchAntd(t *testing.T) {
	m := defaultMotion()
	if m.Fast != 100*time.Millisecond || m.Mid != 200*time.Millisecond || m.Slow != 300*time.Millisecond {
		t.Fatalf("时长 = %v/%v/%v，应 100/200/300ms", m.Fast, m.Mid, m.Slow)
	}
	if m.Easing(0.25) != EaseOut(0.25) {
		t.Fatalf("默认 Easing 应为 motionEaseOut")
	}
	cases := []struct {
		name string
		got  Curve
		want Curve
	}{
		{"EaseOutCirc", m.EaseOutCirc, EaseOutCirc},
		{"EaseInOutCirc", m.EaseInOutCirc, EaseInOutCirc},
		{"EaseOut", m.EaseOut, EaseOut},
		{"EaseInOut", m.EaseInOut, EaseInOut},
		{"EaseOutBack", m.EaseOutBack, EaseOutBack},
		{"EaseInBack", m.EaseInBack, EaseInBack},
		{"EaseInQuint", m.EaseInQuint, EaseInQuint},
		{"EaseOutQuint", m.EaseOutQuint, EaseOutQuint},
	}
	for _, c := range cases {
		for _, p := range []float32{0.1, 0.37, 0.8} {
			if c.got(p) != c.want(p) {
				t.Fatalf("%s 字段与包级曲线不同值：t=%v %v≠%v", c.name, p, c.got(p), c.want(p))
			}
		}
	}
}

// TestCubicBezierBrowserOracle 以 Chromium 内核真值锁定 8 条 antd 曲线。
//
// 采样方法（2026-12-07，browser-use 内置 Chromium）：WAAPI
// `translateY(0px) → translateY(100px)`、`duration:1000ms`、`fill:'both'`，
// 暂停后把 currentTime 设到 p*1000，读 computed transform 的 ty/100。
// 必须用 transform（opacity 会被浏览器钳到 [0,1]，Back 曲线真值被截断）。
func TestCubicBezierBrowserOracle(t *testing.T) {
	pts := []float32{0.1, 0.25, 0.5, 0.75, 0.9}
	cases := []struct {
		name string
		c    Curve
		want [5]float64
	}{
		// linear 见 TestCubicBezierSemantics。
		{"EaseOutCirc", EaseOutCirc, [5]float64{0.594675, 0.838078, 0.957912, 0.992720, 0.999028}},
		{"EaseInOutCirc", EaseInOutCirc, [5]float64{0.023189, 0.0880735, 0.609393, 0.925099, 0.979244}},
		{"EaseOut", EaseOut, [5]float64{0.275687, 0.600300, 0.875094, 0.976024, 0.996627}},
		{"EaseInOut", EaseInOut, [5]float64{0.0158217, 0.0872301, 0.516875, 0.931268, 0.991323}},
		{"EaseOutBack", EaseOutBack, [5]float64{0.365669, 0.768726, 1.06620, 1.10702, 1.05667}},
		{"EaseInBack", EaseInBack, [5]float64{-0.0566691, -0.10702, -0.0662027, 0.231274, 0.634331}},
		{"EaseInQuint", EaseInQuint, [5]float64{0.00673353, 0.0184242, 0.0549474, 0.187297, 0.492197}},
		{"EaseOutQuint", EaseOutQuint, [5]float64{0.398124, 0.775382, 0.965983, 0.997362, 0.999865}},
	}
	for _, c := range cases {
		for i, p := range pts {
			got := float64(c.c(p))
			if d := got - c.want[i]; d < -2e-4 || d > 2e-4 {
				t.Fatalf("%s(t=%v) = %.6f，浏览器真值 %.6f（Δ=%.2e > 2e-4）",
					c.name, p, got, c.want[i], d)
			}
		}
	}
}

// TestCubicBezierSemantics：CSS Easing 的端点/钳制/线性退化/过冲语义。
func TestCubicBezierSemantics(t *testing.T) {
	all := []Curve{EaseOutCirc, EaseInOutCirc, EaseOut, EaseInOut,
		EaseOutBack, EaseInBack, EaseInQuint, EaseOutQuint}
	for _, c := range all {
		if c(-0.5) != 0 || c(0) != 0 {
			t.Fatalf("t<=0 应输出 0")
		}
		if c(1) != 1 || c(2) != 1 {
			t.Fatalf("t>=1 应输出 1")
		}
	}
	// 控制点在对角线 → 恒等（CSS 线性退化）。
	lin := CubicBezier(0.3, 0.3, 0.7, 0.7)
	for _, p := range []float32{0.13, 0.5, 0.91} {
		if got := lin(p); got < p-1e-6 || got > p+1e-6 {
			t.Fatalf("对角控制点应线性：t=%v got=%v", p, got)
		}
	}
	// Back 曲线必须过冲（中间帧允许超出 [0,1]，终帧由 Controller 钳到目标）。
	max, min := float32(-1e9), float32(1e9)
	for i := 0; i <= 100; i++ {
		p := float32(i) / 100
		if v := EaseOutBack(p); v > max {
			max = v
		}
		if v := EaseInBack(p); v < min {
			min = v
		}
	}
	if max <= 1.05 {
		t.Fatalf("EaseOutBack 峰值 = %v，应 >1.05", max)
	}
	if min >= -0.05 {
		t.Fatalf("EaseInBack 谷值 = %v，应 <-0.05", min)
	}
}
