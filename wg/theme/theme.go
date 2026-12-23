// Package theme 是设计 Token 树：颜色、圆角、间距、字体、动效、阴影、层带。
//
// 它只依赖 geom（纯值类型），因此可以被任何层引用而不引入环。
// 组件不写颜色/尺寸字面量，一律从这里取（契约 C9 的延伸：唯一色源）。
//
// 为什么 Token 而不是"主题对象"：
//   - 组件是纯函数 `ButtonStyle(variant, size, status, state, theme)`，
//     可单测、可快照、无隐藏状态；
//   - 换肤只换 Data，不需要重建组件树；
//   - 局部覆盖用 ui.ThemeProvider 写入 Inherited 链，不引全局变量。
package theme

import (
	"time"

	"github.com/energye/lcl/wg/geom"
)

// Band 是层带（堆叠上下文）的整数桶，取值见 02-CANVAS.md §5.2。
//
// 它定义在 theme 而不是 host/overlay：overlay 依赖 host，若 Band 也住在
// host，overlay 与 theme 之间会出现"谁定义谁"的纠缠。host 只需接受
// int32 的层带（`Surface.SetBand(int32)`），因为 Band 的底层就是 int32。
//
// 禁止使用任意浮点 z：桶内按创建序号排序，避免"永远差 0.1"的调试地狱。
type Band int32

const (
	BandBase    Band = 0   // 背景 / 网格 / 画布底
	BandContent Band = 100 // 主内容
	BandSticky  Band = 200 // 吸顶表头 / 悬浮按钮
	BandPopup   Band = 300 // Dropdown / ContextMenu / Select
	BandTooltip Band = 400 // Tooltip / Popover
	BandModal   Band = 500 // 遮罩 + Dialog / Drawer
	BandToast   Band = 600 // Message / Notification
	BandDebug   Band = 900 // 性能叠加层 / damage 可视化
)

// String 返回可读名（诊断输出用）。
func (b Band) String() string {
	switch b {
	case BandBase:
		return "base"
	case BandContent:
		return "content"
	case BandSticky:
		return "sticky"
	case BandPopup:
		return "popup"
	case BandTooltip:
		return "tooltip"
	case BandModal:
		return "modal"
	case BandToast:
		return "toast"
	case BandDebug:
		return "debug"
	default:
		return "band"
	}
}

// Curve 是缓动曲线：输入 0..1 的进度，输出按曲线定义（Back 类可过冲 0..1）。
type Curve func(t float32) float32

// Linear 是线性曲线（输入钳制到 0..1）。
func Linear(t float32) float32 { return clamp01(t) }

// CubicBezier 返回 CSS cubic-bezier(x1, y1, x2, y2) 的等价曲线。
//
// 语义与 CSS Easing Level 2 一致：x 控制点钳制到 [0,1]（时间轴必须单调），
// y 不受限（motionEaseOutBack 等过冲曲线是特性）；输入 t 钳制到 [0,1]，
// 输出不钳制。求值用 Newton-Raphson 定位时间参数、二分兜底，误差 <1e-5
// ——远超 60Hz 逐帧动画的像素可辨阈值，且是 O(1)、零分配。
func CubicBezier(x1, y1, x2, y2 float64) Curve {
	x1 = clampF64(x1, 0, 1)
	x2 = clampF64(x2, 0, 1)
	// CSS：控制点落在对角线上时恒等（也是求解器的最稳退化情形）。
	if x1 == y1 && x2 == y2 {
		return Linear
	}
	b := cssBezier{
		cx: 3 * x1, cy: 3 * y1,
		bx: 3*(x2-x1) - 3*x1, by: 3*(y2-y1) - 3*y1,
	}
	b.ax = 1 - b.cx - b.bx
	b.ay = 1 - b.cy - b.by
	return func(t float32) float32 {
		if t <= 0 {
			return 0
		}
		if t >= 1 {
			return 1
		}
		return float32(b.sampleY(b.solveT(float64(t))))
	}
}

// cssBezier 是三次贝塞尔在 t∈[0,1] 上的多项式系数。
type cssBezier struct {
	ax, bx, cx float64
	ay, by, cy float64
}

func (b cssBezier) sampleX(t float64) float64 { return ((b.ax*t+b.bx)*t + b.cx) * t }
func (b cssBezier) sampleY(t float64) float64 { return ((b.ay*t+b.by)*t + b.cy) * t }
func (b cssBezier) derivX(t float64) float64  { return (3*b.ax*t+2*b.bx)*t + b.cx }

// solveT 求 sampleX(t) == x 的时间参数。
func (b cssBezier) solveT(x float64) float64 {
	// Newton 从 t=x 起步（对常见缓动 3–4 次即收敛）。
	t := x
	for i := 0; i < 8; i++ {
		dx := b.sampleX(t) - x
		if dx > -1e-7 && dx < 1e-7 {
			return t
		}
		d := b.derivX(t)
		if d > -1e-6 && d < 1e-6 {
			break
		}
		next := t - dx/d
		if next < 0 || next > 1 {
			break
		}
		t = next
	}
	// 二分兜底（x(t) 在 [0,1] 上单调不减）。
	lo, hi := 0.0, 1.0
	t = x
	for i := 0; i < 40; i++ {
		xt := b.sampleX(t)
		if xt > x-1e-7 && xt < x+1e-7 {
			break
		}
		if xt < x {
			lo = t
		} else {
			hi = t
		}
		t = (lo + hi) / 2
	}
	return t
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// antd 5.29.3 motionEase* 曲线（components/theme/themes/seed.ts 逐值）。
var (
	EaseOutCirc   Curve = CubicBezier(0.08, 0.82, 0.17, 1)
	EaseInOutCirc Curve = CubicBezier(0.78, 0.14, 0.15, 0.86)
	EaseOut       Curve = CubicBezier(0.215, 0.61, 0.355, 1)
	EaseInOut     Curve = CubicBezier(0.645, 0.045, 0.355, 1)
	EaseOutBack   Curve = CubicBezier(0.12, 0.4, 0.29, 1.46)
	EaseInBack    Curve = CubicBezier(0.71, -0.46, 0.88, 0.6)
	EaseInQuint   Curve = CubicBezier(0.755, 0.05, 0.855, 0.06)
	EaseOutQuint  Curve = CubicBezier(0.23, 1, 0.32, 1)
	// EaseIn 是旧名：antd 无 motionEaseIn token，取 quint 加速曲线作为
	// “消失/退场加速”语义。
	EaseIn Curve = EaseInQuint
)

func clamp01(t float32) float32 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// ColorTokens 是语义色板。
//
// 命名按**用途**而不是色相：组件写 `Color.Surface`，不写 `Color.Gray50`，
// 这样换肤不需要改组件，暗色主题也不用逐个改映射表。
type ColorTokens struct {
	// 主色三态
	Primary       geom.Color
	PrimaryHover  geom.Color
	PrimaryActive geom.Color
	OnPrimary     geom.Color

	// 表面
	Background      geom.Color // 窗口底
	Surface         geom.Color // 卡片/输入框
	SurfaceHover    geom.Color
	SurfaceActive   geom.Color
	SurfaceSunken   geom.Color // 内凹区（表格斑马、代码块）
	SurfaceDisabled geom.Color // 禁用容器底（colorBgContainerDisabled #F5F5F5）

	// 交互填充（半透明叠加，antd colorFillTertiary/Quaternary）。
	// 与 SurfaceHover 的区别：Surface 系列是不透明表面色，铺在同类表面上
	// 会"同色隐形"（Text 按钮 hover 画在 #FAFAFA 舞台上完全看不见）；
	// Fill 系列带 alpha，铺在任何底色上都有对比。
	FillHover  geom.Color // ≈ rgba(0,0,0,.06)
	FillActive geom.Color // ≈ rgba(0,0,0,.15)
	// BgTextHover 是文字链接悬停底色（antd colorBgTextHover =
	// colorFillSecondary：light rgba(0,0,0,.06) / dark rgba(255,255,255,.12)；
	// 比 FillHover（colorFillTertiary .04/.08）重一档，Breadcrumb 链接用）。
	BgTextHover geom.Color
	// FillAlter 是最浅一档填充（antd colorFillAlter .02/.04，
	// Descriptions bordered label 底等"提示性底纹"用）。
	FillAlter geom.Color

	// 描边
	Border       geom.Color
	BorderStrong geom.Color
	// Split 是分割线色（antd colorSplit rgba(5,5,5,.06) 的实色等价；
	// Anchor 左轨/水平底线等"比 Border 更淡"的装饰线用它）。
	Split geom.Color

	// 文字
	Text      geom.Color
	TextMuted geom.Color
	TextFaint geom.Color
	// TextDescription 是 antd colorTextDescription（=.45，明暗同义；
	// TextMuted/TextFaint 在暗色下语义漂移，描述级文字用它）。
	TextDescription geom.Color
	TextPlaceholder geom.Color // 占位文本（colorTextPlaceholder #BFBFBF）
	// TextDisabled 是禁用文字色（antd colorTextDisabled = colorTextQuaternary）。
	TextDisabled geom.Color
	OnDark       geom.Color

	// 图标（antd colorIcon/colorIconHover）：关闭按钮等弱化图标用。
	Icon      geom.Color // colorIcon
	IconHover geom.Color // colorIconHover

	// Spotlight 是深底提示面（antd colorBgSpotlight）：Tooltip 等
	// "反相底"用。亮色 #1F1F1F、暗色 #424242（antd dark 实色）；
	// 不能用 Text 代替——暗色下 Text 是浅色，Tooltip 会变白底白字。
	Spotlight geom.Color

	// 语义
	Danger       geom.Color
	DangerHover  geom.Color // antd colorErrorHover #FF7875
	DangerActive geom.Color // antd colorErrorActive #D9363E
	DangerBg     geom.Color // antd colorErrorBg #FFF2F0（danger text 悬停底）
	// DangerBgActive 是 danger text 按下底（antd colorErrorBgActive
	// #FFCCC7 / dark #5B2526）。
	DangerBgActive geom.Color
	// DangerBorderHover 是 danger 描边按钮悬停边框（antd
	// colorErrorBorderHover #FFA39E / dark #7E2E2F；hover 前景仍是
	// DangerHover，二者不同档）。
	DangerBorderHover geom.Color
	// Alert 语义底色（antd colorXxxBg）：Alert/Notification 浅底形态用。
	// 注意 InfoBg 取的是 colorInfoBg（暗色 #111A2C）；colorPrimaryBg 另见
	// PrimaryBg（暗色 #15325B，Menu/Dropdown 选中底）。
	InfoBg    geom.Color // antd colorInfoBg #E6F4FF / dark #111A2C
	SuccessBg geom.Color // antd colorSuccessBg #F6FFED
	WarningBg geom.Color // antd colorWarningBg #FFFBE6
	// PrimaryBg / PrimaryBgHover 是 antd colorPrimaryBg / colorPrimaryBgHover
	// （controlItemBgActive / controlItemBgActiveHover）：菜单/下拉选中底。
	PrimaryBg      geom.Color // light #E6F4FF / dark #15325B
	PrimaryBgHover geom.Color // light #BAE0FF / dark #15417E
	// Alert 语义边框（antd colorXxxBorder，antd 5.29.3 实测值）。
	InfoBorder    geom.Color // colorInfoBorder #91CAFF
	SuccessBorder geom.Color // colorSuccessBorder #B7EB8F
	WarningBorder geom.Color // colorWarningBorder #FFE58F
	DangerBorder  geom.Color // colorErrorBorder #FFA39E
	OnDanger      geom.Color
	Warning       geom.Color
	WarningHover  geom.Color // antd colorWarningHover #FFC53D
	Success       geom.Color
	Info          geom.Color
	FocusRing     geom.Color
	Selection     geom.Color

	// Overlay 是模态遮罩色（带 alpha）
	Overlay geom.Color

	// Elevated 是浮层面板底（antd colorBgElevated：light #FFFFFF /
	// dark #1F1F1F）；Modal/Drawer 等抬升面用，区别于页面容器 Surface。
	Elevated geom.Color

	// Button 投影色（antd alias token：controlOutline / controlTmpOutline /
	// colorErrorOutline）。官方按钮 box-shadow 是 `0 2px 0 <色>`——0 模糊的
	// 实心底边，不是柔光；值取 theme.getDesignToken 5.29.3 实测。
	ControlOutline    geom.Color // 主色按钮投影
	ControlTmpOutline geom.Color // 默认按钮投影
	ErrorOutline      geom.Color // 危险按钮投影

	// Shadow 是默认阴影色（带 alpha）
	Shadow geom.Color
}

// RadiusTokens 是圆角。
type RadiusTokens struct {
	SM   float32 // 4
	Base float32 // 6
	LG   float32 // 8（antd borderRadiusLG）
	Pill float32 // 999（用于胶囊）
}

// SpaceTokens 是间距标尺（4 的倍数）。
type SpaceTokens struct {
	XS  float32 // 2
	SM  float32 // 4
	MD  float32 // 8
	LG  float32 // 12
	XL  float32 // 16
	XXL float32 // 24
}

// FontTokens 是字体标尺。
//
// 权重用 int32 而不是 text.Weight：theme 要保持零依赖（只依赖 geom），
// 由 ui/scene 在构造 text.Font 时转换。
type FontTokens struct {
	Family     string
	SizeXS     float32 // 11
	SizeSM     float32 // 12
	SizeBase   float32 // 14
	SizeLG     float32 // 16
	SizeXL     float32 // 20
	SizeTitle  float32 // 24
	LineHeight float32 // 行高倍数，1.5
	WeightReg  int32   // 400
	WeightMed  int32   // 500
	WeightBold int32   // 700
}

// MotionTokens 是动效时长与曲线。
//
// 时长与曲线逐值对齐 antd 5.29.3（motionBase=0、motionUnit=0.1 →
// 0.1/0.2/0.3s；曲线为 seed.ts 的 8 条 cubic-bezier）。组件禁止硬编码
// `200 * time.Millisecond`：时长必须来自这里，这样"减少动效"设置可以
// 一次性把时长归零而不改组件。
type MotionTokens struct {
	Fast time.Duration // 100ms（antd motionDurationFast，小型元素）
	Mid  time.Duration // 200ms（antd motionDurationMid，中型元素）
	Slow time.Duration // 300ms（antd motionDurationSlow，大型面板）

	// Easing 是引擎默认缓动（= EaseOut / motionEaseOut）。
	Easing Curve
	// antd motionEase* 全量曲线（命名与 token 一一对应）。
	EaseOutCirc   Curve
	EaseInOutCirc Curve
	EaseOut       Curve
	EaseInOut     Curve
	EaseOutBack   Curve
	EaseInBack    Curve
	EaseInQuint   Curve
	EaseOutQuint  Curve
	// EaseIn 无官方 token：quint 加速曲线（退场/消失语义）。
	EaseIn Curve
}

// ShadowSpec 是一层阴影（离屏模糊的参数）。
type ShadowSpec struct {
	Dx, Dy float32
	Blur   float32
	Color  geom.Color
}

// ZTokens 是层带别名，方便写成 `theme.Z.Popup`。
type ZTokens struct {
	Base    Band
	Content Band
	Sticky  Band
	Popup   Band
	Tooltip Band
	Modal   Band
	Toast   Band
	Debug   Band
}

// Data 是一整套主题。
//
// 约定：`Data` 是不可变的——换肤 = 换一个 `*Data`，不是原地改字段。
// 这样才能安全地被多棵树共享，也不需要订阅/失效机制。
type Data struct {
	Name      string
	Dark      bool
	Color     ColorTokens
	Radius    RadiusTokens
	Space     SpaceTokens
	Font      FontTokens
	Motion    MotionTokens
	Elevation []ShadowSpec
	Z         ZTokens
	// NoWave 关闭点击波纹（antd `ConfigProvider wave={{disabled:true}}`
	// 的等价开关）。零值 = 启用，与 antd 默认一致；局部关闭用
	// ui.ThemeProvider 的子主题（等价 ConfigProvider 嵌套）。
	NoWave bool
}

func defaultZ() ZTokens {
	return ZTokens{
		Base: BandBase, Content: BandContent, Sticky: BandSticky,
		Popup: BandPopup, Tooltip: BandTooltip, Modal: BandModal,
		Toast: BandToast, Debug: BandDebug,
	}
}

func defaultMotion() MotionTokens {
	return MotionTokens{
		Fast:          100 * time.Millisecond,
		Mid:           200 * time.Millisecond,
		Slow:          300 * time.Millisecond,
		Easing:        EaseOut,
		EaseOutCirc:   EaseOutCirc,
		EaseInOutCirc: EaseInOutCirc,
		EaseOut:       EaseOut,
		EaseInOut:     EaseInOut,
		EaseOutBack:   EaseOutBack,
		EaseInBack:    EaseInBack,
		EaseInQuint:   EaseInQuint,
		EaseOutQuint:  EaseOutQuint,
		EaseIn:        EaseIn,
	}
}

// Light 返回内置亮色主题（M7：值对齐 antd v5 默认算法，seed #1677FF）。
//
// antd 的大量 token 是带 alpha 的 rgba（colorText rgba(0,0,0,.88)、
// colorFillQuaternary rgba(0,0,0,.04)…），这里换算成它们在白底上的
// **实色等价**——GDI 文字通道会丢 alpha 字节（见 03-ENGINE.md §6.4），
// 带 alpha 的文字色会把文字画成全黑。换算规则：
// out = fg*a + bg*(1-a)，bg 取各自目标底色。
func Light() *Data {
	return &Data{
		Name: "light",
		Color: ColorTokens{
			// antd colorPrimary/hover/active = #1677FF/#4096FF/#0958D9
			Primary:       geom.RGBA(22, 119, 255),
			PrimaryHover:  geom.RGBA(64, 150, 255),
			PrimaryActive: geom.RGBA(9, 88, 217),
			OnPrimary:     geom.RGBA(255, 255, 255),

			// colorBgLayout / colorBgContainer / fillQuaternary / fillTertiary / fillQuaternary
			Background:      geom.RGBA(245, 245, 245), // #F5F5F5
			Surface:         geom.RGBA(255, 255, 255), // #FFFFFF
			SurfaceHover:    geom.RGBA(250, 250, 250), // #FAFAFA
			SurfaceActive:   geom.RGBA(240, 240, 240), // #F0F0F0
			SurfaceSunken:   geom.RGBA(250, 250, 250), // 表格斑马/演示舞台
			SurfaceDisabled: geom.RGBA(245, 245, 245), // colorBgContainerDisabled rgba(0,0,0,.04)
			FillHover:       geom.RGBAa(0, 0, 0, 10),  // colorFillTertiary rgba(0,0,0,.04)
			FillActive:      geom.RGBAa(0, 0, 0, 38),  // rgba(0,0,0,.15)
			BgTextHover:     geom.RGBAa(0, 0, 0, 15),  // colorBgTextHover=colorFillSecondary rgba(0,0,0,.06)
			FillAlter:       geom.RGBAa(0, 0, 0, 5),   // colorFillAlter rgba(0,0,0,.02)

			// colorBorder rgba(5,5,5,.15) 与 borderHover 的实色等价
			Border:       geom.RGBA(217, 217, 217), // #D9D9D9
			BorderStrong: geom.RGBA(191, 191, 191), // #BFBFBF
			Split:        geom.RGBA(240, 240, 240), // colorSplit rgba(5,5,5,.06) 白底实色等价

			// colorText(.88)/TextSecondary(.65)/TextTertiary(.45) 的实色等价
			Text:            geom.RGBA(31, 31, 31),    // #1F1F1F
			TextMuted:       geom.RGBA(89, 89, 89),    // #595959
			TextFaint:       geom.RGBA(140, 140, 140), // #8C8C8C
			TextDescription: geom.RGBA(140, 140, 140), // colorTextDescription .45 白底实色等价 #8C8C8C
			TextPlaceholder: geom.RGBA(191, 191, 191), // colorTextPlaceholder #BFBFBF
			TextDisabled:    geom.RGBA(191, 191, 191), // colorTextDisabled rgba(0,0,0,.25) 白底等价
			OnDark:          geom.RGBA(255, 255, 255),
			Icon:            geom.RGBA(140, 140, 140), // colorIcon rgba(0,0,0,.45) 实色等价 #8C8C8C
			IconHover:       geom.RGBA(31, 31, 31),    // colorIconHover rgba(0,0,0,.88) 实色等价
			Spotlight:       geom.RGBA(31, 31, 31),    // Tooltip 深底（与既有视觉一致）

			// #52C41A / #FAAD14 / #FF4D4F / #1677FF
			Danger:            geom.RGBA(255, 77, 79),
			DangerHover:       geom.RGBA(255, 120, 117), // #FF7875
			DangerActive:      geom.RGBA(217, 54, 62),   // #D9363E
			DangerBg:          geom.RGBA(255, 242, 240), // #FFF2F0（antd 5.29.3 实测）
			DangerBgActive:    geom.RGBA(255, 204, 199), // colorErrorBgActive #FFCCC7
			DangerBorderHover: geom.RGBA(255, 163, 158), // colorErrorBorderHover #FFA39E
			InfoBg:            geom.RGBA(230, 244, 255), // colorInfoBg #E6F4FF
			PrimaryBg:         geom.RGBA(230, 244, 255), // colorPrimaryBg #E6F4FF
			PrimaryBgHover:    geom.RGBA(186, 224, 255), // colorPrimaryBgHover #BAE0FF
			SuccessBg:         geom.RGBA(246, 255, 237), // colorSuccessBg #F6FFED
			WarningBg:         geom.RGBA(255, 251, 230), // colorWarningBg #FFFBE6
			InfoBorder:        geom.RGBA(145, 202, 255), // #91CAFF
			SuccessBorder:     geom.RGBA(183, 235, 143), // #B7EB8F
			WarningBorder:     geom.RGBA(255, 229, 143), // #FFE58F
			DangerBorder:      geom.RGBA(255, 163, 158), // #FFA39E
			OnDanger:          geom.RGBA(255, 255, 255),
			Warning:           geom.RGBA(250, 173, 20),
			WarningHover:      geom.RGBA(255, 197, 61), // colorWarningHover #FFC53D
			Success:           geom.RGBA(82, 196, 26),
			Info:              geom.RGBA(22, 119, 255),
			FocusRing:         geom.RGBA(22, 119, 255),
			Selection:         geom.RGBA(186, 224, 255), // antd blue-2 #BAE0FF

			Overlay:  geom.RGBAa(0, 0, 0, 115), // colorBgMask rgba(0,0,0,.45)
			Elevated: geom.RGBA(255, 255, 255), // colorBgElevated #FFFFFF
			// antd 按钮投影 alias（5.29.3 getDesignToken 实测）：
			// controlOutline rgba(5,145,255,.1)、controlTmpOutline
			// rgba(0,0,0,.02)、colorErrorOutline rgba(255,38,5,.06)。
			ControlOutline:    geom.RGBAa(5, 145, 255, 26),
			ControlTmpOutline: geom.RGBAa(0, 0, 0, 5),
			ErrorOutline:      geom.RGBAa(255, 38, 5, 15),

			Shadow: geom.RGBAa(0, 0, 0, 40), // boxShadow 色
		},
		Radius: RadiusTokens{SM: 4, Base: 6, LG: 8, Pill: 999}, // antd borderRadiusSM/Base/LG
		Space:  SpaceTokens{XS: 2, SM: 4, MD: 8, LG: 12, XL: 16, XXL: 24},
		Font: FontTokens{
			Family: "", LineHeight: 1.5,
			SizeXS: 11, SizeSM: 12, SizeBase: 14, SizeLG: 16, SizeXL: 20, SizeTitle: 24,
			WeightReg: 400, WeightMed: 500, WeightBold: 700,
		},
		Motion: defaultMotion(),
		Elevation: []ShadowSpec{
			{Dx: 0, Dy: 1, Blur: 2, Color: geom.RGBAa(0, 0, 0, 20)},
			{Dx: 0, Dy: 3, Blur: 6, Color: geom.RGBAa(0, 0, 0, 30)},
			{Dx: 0, Dy: 6, Blur: 16, Color: geom.RGBAa(0, 0, 0, 41)},
		},
		Z: defaultZ(),
	}
}

// Dark 返回内置暗色主题（M7：对齐 antd v5 dark 算法，基底 #141414）。
// 语义键与亮色完全一致，只换值；文字同样是暗底上的实色等价。
func Dark() *Data {
	return &Data{
		Name: "dark",
		Dark: true,
		Color: ColorTokens{
			// dark 算法下 primary = #1668DC（hover #3C89E8 / active #1554AD）
			Primary:       geom.RGBA(22, 104, 220),
			PrimaryHover:  geom.RGBA(60, 137, 232),
			PrimaryActive: geom.RGBA(21, 84, 173),
			OnPrimary:     geom.RGBA(255, 255, 255),

			// colorBgLayout #000 / container #141414 / fillWhite 透明度阶梯
			Background:      geom.RGBA(0, 0, 0),
			Surface:         geom.RGBA(20, 20, 20), // #141414
			SurfaceHover:    geom.RGBA(29, 29, 29), // #1D1D1D
			SurfaceActive:   geom.RGBA(34, 34, 34), // #222222
			SurfaceSunken:   geom.RGBA(29, 29, 29),
			SurfaceDisabled: geom.RGBA(29, 29, 29),         // dark colorBgContainerDisabled 实色等价
			FillHover:       geom.RGBAa(255, 255, 255, 20), // rgba(255,255,255,.08)
			FillActive:      geom.RGBAa(255, 255, 255, 41), // rgba(255,255,255,.16)
			BgTextHover:     geom.RGBAa(255, 255, 255, 31), // dark colorBgTextHover rgba(255,255,255,.12)
			FillAlter:       geom.RGBAa(255, 255, 255, 10), // dark colorFillAlter rgba(255,255,255,.04)

			Border:       geom.RGBA(48, 48, 48), // rgba(253,253,253,.12) 实色等价
			BorderStrong: geom.RGBA(57, 57, 57), // .16
			Split:        geom.RGBA(48, 48, 48), // colorSplit rgba(255,255,255,.12) 在 #141414 的实色等价

			Text:            geom.RGBA(219, 219, 219), // rgba(255,255,255,.85) 实色等价
			TextMuted:       geom.RGBA(126, 126, 126), // .45
			TextFaint:       geom.RGBA(90, 90, 90),    // .30
			TextDescription: geom.RGBA(126, 126, 126), // colorTextDescription .45 在 #141414 的实色等价
			TextPlaceholder: geom.RGBA(93, 93, 93),    // dark colorTextPlaceholder .25 实色等价
			TextDisabled:    geom.RGBA(93, 93, 93),    // dark colorTextDisabled .25 实色等价
			OnDark:          geom.RGBA(255, 255, 255),
			Icon:            geom.RGBA(126, 126, 126), // dark colorIcon rgba(255,255,255,.45)
			IconHover:       geom.RGBA(219, 219, 219), // dark colorIconHover .85
			Spotlight:       geom.RGBA(66, 66, 66),    // dark colorBgSpotlight #424242

			// dark 算法：#49AA19 / #D89614 / #DC4446 / #1668DC
			Danger:            geom.RGBA(220, 68, 70),
			DangerHover:       geom.RGBA(228, 96, 97), // dark colorErrorHover
			DangerActive:      geom.RGBA(166, 39, 40), // dark colorErrorActive
			DangerBg:          geom.RGBA(44, 22, 24),  // dark colorErrorBg #2C1618
			DangerBgActive:    geom.RGBA(91, 37, 38),  // dark colorErrorBgActive #5B2526
			DangerBorderHover: geom.RGBA(126, 46, 47), // dark colorErrorBorderHover #7E2E2F
			InfoBg:            geom.RGBA(17, 26, 44),  // dark colorInfoBg #111A2C
			PrimaryBg:         geom.RGBA(21, 50, 91),  // dark colorPrimaryBg #15325B
			PrimaryBgHover:    geom.RGBA(21, 65, 126), // dark colorPrimaryBgHover #15417E
			SuccessBg:         geom.RGBA(22, 35, 18),  // dark colorSuccessBg #162312
			WarningBg:         geom.RGBA(43, 33, 17),  // dark colorWarningBg #2B2111
			InfoBorder:        geom.RGBA(21, 50, 91),  // #15325B
			SuccessBorder:     geom.RGBA(39, 73, 22),  // #274916
			WarningBorder:     geom.RGBA(89, 66, 20),  // #594214
			DangerBorder:      geom.RGBA(91, 37, 38),  // #5B2526
			OnDanger:          geom.RGBA(255, 255, 255),
			Warning:           geom.RGBA(216, 150, 20),
			WarningHover:      geom.RGBA(228, 172, 60), // dark colorWarningHover 实色等价
			Success:           geom.RGBA(73, 170, 25),
			Info:              geom.RGBA(22, 104, 220),
			FocusRing:         geom.RGBA(22, 104, 220),
			Selection:         geom.RGBA(20, 41, 70), // primary 25% 实色等价

			Overlay:  geom.RGBAa(0, 0, 0, 166), // colorBgMask rgba(0,0,0,.65)
			Elevated: geom.RGBA(31, 31, 31),    // colorBgElevated #1F1F1F

			// dark 投影 alias（实测）：rgba(23,117,249,.31) /
			// rgba(255,255,255,.04) / rgba(238,38,56,.11)。
			ControlOutline:    geom.RGBAa(23, 117, 249, 79),
			ControlTmpOutline: geom.RGBAa(255, 255, 255, 10),
			ErrorOutline:      geom.RGBAa(238, 38, 56, 28),

			Shadow: geom.RGBAa(0, 0, 0, 102),
		},
		Radius: RadiusTokens{SM: 4, Base: 6, LG: 8, Pill: 999},
		Space:  SpaceTokens{XS: 2, SM: 4, MD: 8, LG: 12, XL: 16, XXL: 24},
		Font: FontTokens{
			Family: "", LineHeight: 1.5,
			SizeXS: 11, SizeSM: 12, SizeBase: 14, SizeLG: 16, SizeXL: 20, SizeTitle: 24,
			WeightReg: 400, WeightMed: 500, WeightBold: 700,
		},
		Motion: defaultMotion(),
		Elevation: []ShadowSpec{
			{Dx: 0, Dy: 1, Blur: 2, Color: geom.RGBAa(0, 0, 0, 77)},
			{Dx: 0, Dy: 3, Blur: 6, Color: geom.RGBAa(0, 0, 0, 115)},
			{Dx: 0, Dy: 6, Blur: 16, Color: geom.RGBAa(0, 0, 0, 140)},
		},
		Z: defaultZ(),
	}
}

// Default 返回默认主题（亮色）。
func Default() *Data { return Light() }

// ElevationAt 返回第 i 层阴影；越界时返回最后一层（不 panic，缺省语义明确）。
func (d *Data) ElevationAt(i int) ShadowSpec {
	if d == nil || len(d.Elevation) == 0 {
		return ShadowSpec{}
	}
	if i < 0 {
		i = 0
	}
	if i >= len(d.Elevation) {
		i = len(d.Elevation) - 1
	}
	return d.Elevation[i]
}
