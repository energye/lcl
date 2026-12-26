package widgets

// ── ColorPicker 颜色选择（antd 5.29.3 现有 API 对齐）────────────────
//
// 基准：antd 5.29.3 components/color-picker + @rc-component/color-picker
// （UMD 实测值见 wg/tasks/colorpicker-antd-parity/plan.md §1）。
//
// 已对齐（现有 API 范围）：
//   - 触发器：min 32 盒（sm 24 / lg 40）、padding 3、border #D9D9D9、
//     24 色块（sm 16 / lg 32）+ conic 棋盘底 + 内描边；hover #4096FF、
//     开态主色边框 + 2px controlOutline 环、disabled 底/字/光标；
//     showText 文本（margin 8/5、font 14/16、hex/rgb/hsb 格式、
//     alpha<100 时 `#RRGGBB,NN%`、cleared=“透明”）
//   - 面板：258 外壳（Popover padding 12 + 内容 234、radius 8、
//     Elevation[1]）；SV 234×160（radius 4、handler 16 白环）；滑条组
//     （预览 28×28 + 色相/alpha 条 8 高、handle 8 点 + 12 白环）；
//     输入区（format HEX/HSB/RGB 下拉 + hex input + RGB/HSB/alpha 步进）；
//     presets Collapse 分组（表头 20/箭头 12/label 12、内容 padding 8 0、
//     色块 24 网格 gap 6、选中勾、bright 深勾）；allowClear 操作栏 +
//     cleared 触发块（Split 边 + 红斜线）
//   - 交互：点击/拖拽取色（面板保持）、预设设色、format 切换、
//     hex/rgb/hsb/alpha 输入提交、外点/Esc 关闭。
//
// 已知缺口（如实台账）：渐变模式、自定义 children 触发器、trigger=hover、
// panelRender、showText 函数形态、受控 open/placement/箭头（wg 浮层无箭头）、
// onChangeComplete、CSS 过渡与 presets 展开动画；InputNumber 步进器常显、
// 无 % 后缀文本。

import (
	"fmt"
	"math"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// 官方 token 常量（antd 5.29.3 UMD 实测）。
const (
	cpWidth        = float32(234) // colorPickerWidth
	cpPopoverPad   = float32(12)  // Popover inner padding
	cpSVHeight     = float32(160) // palette minHeight = controlHeightLG×4
	cpHandlerSize  = float32(16)  // colorPickerHandlerSize
	cpSliderH      = float32(8)   // colorPickerSliderHeight
	cpPreviewSize  = float32(28)  // slider×2 + marginSM
	cpPresetSize   = float32(24)  // colorPickerPresetColorSize
	cpAlphaInputW  = float32(44)  // colorPickerAlphaInputWidth
	cpRowH         = float32(24)  // controlHeightSM
	cpTransparent  = "透明"         // zh_CN locale ColorPicker.transparent
	cpPresetEmpty  = "暂无预设颜色"     // zh_CN locale ColorPicker.presetEmpty
	cpGroupGap     = float32(4)   // 预设组间 gap（marginXXS）
	cpPresetGap    = float32(6)   // 预设色块 gap（marginXXS×1.5）
	cpSliderRadius = float32(4)   // 滑条/面板圆角（borderRadiusSM）
)

// ColorPickerSize 是触发器尺寸档（antd size，零值=middle）。
type ColorPickerSize uint8

const (
	// ColorPickerSizeMiddle 默认 32 盒（antd size 默认）。
	ColorPickerSizeMiddle ColorPickerSize = iota
	// ColorPickerSizeSmall 小号（24 盒、16 色块）。
	ColorPickerSizeSmall
	// ColorPickerSizeLarge 大号（40 盒、32 色块、16 号字）。
	ColorPickerSizeLarge
)

// ColorPreset 是一组预设颜色（antd presets item）。
type ColorPreset struct {
	Label  string
	Colors []string
	// DefaultOpen 初始展开（antd defaultOpen，默认 true）。
	DefaultOpen *bool
	// Key 组键（antd key；wg 仅用于诊断标签）。
	Key string
}

// ColorPicker 是颜色选择器（HSV 状态机 + antd 视觉结构）。
type ColorPicker struct {
	controlBase
	Value    string // 当前值（#RRGGBB；alpha<1 时 #RRGGBBAA；cleared 时 ""）
	Defaults string // 无值时初始色（antd defaultValue）
	Presets  []ColorPreset
	OnChange func(hex string)
	// OnClear 清除回调（antd onClear；先 OnChange("") 后 OnClear）。
	OnClear func()
	// ShowText 触发框显示颜色文本（antd showText）。
	ShowText bool
	// Size 触发器尺寸档（antd size）。
	Size ColorPickerSize
	// Disabled 禁用（不可开面板）。
	Disabled bool
	// Status 校验态（antd ColorPicker status）。
	Status InputStatus
	// AllowClear 允许清除（面板操作栏清除钮 + cleared 语义）。
	AllowClear bool
	// DisabledAlpha 禁用透明度（隐藏 alpha 滑条/步进，提交强制 alpha=1）。
	DisabledAlpha bool
	// Format 颜色格式初始值 "hex"/"rgb"/"hsb"（antd format；空=hex）。
	Format string
	// OnFormatChange format 切换回调（antd onFormatChange）。
	OnFormatChange func(format string)

	handle       overlay.Handle
	fmtHandle    overlay.Handle
	host         *overlay.Host
	childNode    *scene.Node
	triggerNode  *scene.Node
	panelOpen    bool
	showCtx      *ui.BuildContext
	triggerHover bool

	h, s, v, alpha float32
	cleared        bool
	format         string
	groups         []bool // 预设组展开状态
	groupSig       string

	inited    bool
	lastValue string

	hexInput      *Input
	alphaInput    *InputNumber
	vecInputs     [3]*InputNumber
	syncing       bool
	refreshQueued bool
	// panelCtx 面板槽位上下文（SV 拖拽/预设展开/悬停只重建浮层 Slot）。
	panelCtx *ui.BuildContext
	// clearHover / presetHover 面板内悬停态（状态驱动，重建浮层 Slot）。
	clearHover  bool
	presetHover string
}

// NewColorPicker 创建颜色选择器（默认 #1677FF，alpha 不透明）。
func NewColorPicker() *ColorPicker {
	return &ColorPicker{Value: "#1677FF", alpha: 1}
}

// cpRound 四舍五入到整数（antd getRoundNumber）。
func cpRound(v float32) int {
	return int(float32(math.Round(float64(v))))
}

// hsvToHexA HSV(0-360,0-1,0-1,alpha) → hex；alpha=1 输出 #RRGGBB，
// alpha<1 输出 #RRGGBBAA（antd toHexString 语义）。
func hsvToHexA(h, s, v, a float32) string {
	base := hsvToHex(h, s, v)
	if a >= 1 {
		return base
	}
	av := uint8(a*255 + 0.5)
	return base + fmt.Sprintf("%02X", av)
}

// hsvToHex HSV(0-360,0-1,0-1) → #RRGGBB。
func hsvToHex(h, s, v float32) string {
	c := v * s
	x := c * (1 - float32(math.Abs(float64(math.Mod(float64(h/60), 2)-1))))
	m := v - c
	var r, g, b float32
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return fmt.Sprintf("#%02X%02X%02X",
		uint8((r+m)*255+0.5), uint8((g+m)*255+0.5), uint8((b+m)*255+0.5))
}

// hueColor hue(0-360) 的纯色（s=v=1，antd hsl(h,100%,50%) 等价）。
func hueColor(h float32) geom.Color {
	hex := hsvToHex(h, 1, 1)
	r, g, b := parseHex(hex)
	return geom.RGBA(r, g, b)
}

// parseHex #RRGGBB（8 位 #RRGGBBAA 时取前 6 位）→ (r,g,b)；失败返回黑。
func parseHex(hex string) (uint8, uint8, uint8) {
	if (len(hex) != 7 && len(hex) != 9) || hex[0] != '#' {
		return 0, 0, 0
	}
	v := uint32(0)
	for i := 1; i < 7; i++ {
		c := hex[i]
		var d uint32
		switch {
		case c >= '0' && c <= '9':
			d = uint32(c - '0')
		case c >= 'A' && c <= 'F':
			d = uint32(c-'A') + 10
		case c >= 'a' && c <= 'f':
			d = uint32(c-'a') + 10
		default:
			return 0, 0, 0
		}
		v = v<<4 | d
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v)
}

// parseHexAlpha #RRGGBBAA 末两位 → alpha 0-1（6 位/失败返回 1）。
func parseHexAlpha(hex string) float32 {
	if len(hex) != 9 || hex[0] != '#' {
		return 1
	}
	v := uint32(0)
	for i := 7; i < 9; i++ {
		c := hex[i]
		var d uint32
		switch {
		case c >= '0' && c <= '9':
			d = uint32(c - '0')
		case c >= 'A' && c <= 'F':
			d = uint32(c-'A') + 10
		case c >= 'a' && c <= 'f':
			d = uint32(c-'a') + 10
		default:
			return 1
		}
		v = v<<4 | d
	}
	return float32(v) / 255
}

// cpParseColor 解析 #RGB(6)/#RRGGBBAA(8)（允许省略 #）→ r,g,b,a。
func cpParseColor(hex string) (uint8, uint8, uint8, float32, bool) {
	s := strings.TrimSpace(hex)
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	if len(s) != 6 && len(s) != 8 {
		return 0, 0, 0, 1, false
	}
	var vals [4]uint32
	for i := 0; i < len(s)/2; i++ {
		c1, c2 := s[i*2], s[i*2+1]
		hi, ok1 := cpHexDigit(c1)
		lo, ok2 := cpHexDigit(c2)
		if !ok1 || !ok2 {
			return 0, 0, 0, 1, false
		}
		vals[i] = hi<<4 | lo
	}
	a := float32(1)
	if len(s) == 8 {
		a = float32(vals[3]) / 255
	}
	return uint8(vals[0]), uint8(vals[1]), uint8(vals[2]), a, true
}

func cpHexDigit(c byte) (uint32, bool) {
	switch {
	case c >= '0' && c <= '9':
		return uint32(c - '0'), true
	case c >= 'A' && c <= 'F':
		return uint32(c-'A') + 10, true
	case c >= 'a' && c <= 'f':
		return uint32(c-'a') + 10, true
	}
	return 0, false
}

// cpNormalizeFormat format 归一（空/未知 → hex）。
func cpNormalizeFormat(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "rgb":
		return "rgb"
	case "hsb":
		return "hsb"
	}
	return "hex"
}

// clamp01 把值夹到 [0,1]。
func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func cpClampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// setFromRGB RGB → HSV。
func (c *ColorPicker) setFromRGB(r, g, b uint8) {
	rf, gf, bf := float32(r)/255, float32(g)/255, float32(b)/255
	max, min := rf, rf
	if gf > max {
		max = gf
	}
	if bf > max {
		max = bf
	}
	if gf < min {
		min = gf
	}
	if bf < min {
		min = bf
	}
	if max == min {
		c.h, c.s, c.v = 0, 0, max
		return
	}
	d := max - min
	c.s = d / max
	c.v = max
	var h float32
	switch max {
	case rf:
		h = 60 * float32(math.Mod(float64((gf-bf)/d), 6))
	case gf:
		h = 60 * ((bf-rf)/d + 2)
	default:
		h = 60 * ((rf-gf)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	c.h = h
}

// loadValue 从 Value/Defaults 初始化 HSV/alpha（外部改值时重入）。
func (c *ColorPicker) loadValue() {
	hex := c.Value
	if hex == "" {
		if c.cleared {
			return
		}
		if c.Defaults != "" {
			hex = c.Defaults
		} else {
			hex = "#1677FF"
		}
		c.Value = hex
	}
	c.cleared = false
	c.lastValue = c.Value
	r, g, b := parseHex(hex)
	c.alpha = parseHexAlpha(hex)
	c.setFromRGB(r, g, b)
}

// displayHex 当前 HSV/alpha → hex（alpha=1 六位，否则八位）。
func (c *ColorPicker) displayHex() string {
	if c.alpha >= 1 {
		return hsvToHex(c.h, c.s, c.v)
	}
	return hsvToHexA(c.h, c.s, c.v, c.alpha)
}

// currentColor 当前色（含 alpha）。
func (c *ColorPicker) currentColor() geom.Color {
	r, g, b := parseHex(hsvToHex(c.h, c.s, c.v))
	return geom.RGBAa(r, g, b, uint8(clamp01(c.alpha)*255+0.5))
}

// triggerText 触发框文本（antd ColorTrigger desc 语义）。
func (c *ColorPicker) triggerText() string {
	if c.cleared {
		return cpTransparent
	}
	switch c.format {
	case "rgb":
		r, g, b := parseHex(hsvToHex(c.h, c.s, c.v))
		return fmt.Sprintf("rgb(%d,%d,%d)", r, g, b)
	case "hsb":
		return fmt.Sprintf("hsb(%d, %d%%, %d%%)",
			cpRound(c.h), cpRound(c.s*100), cpRound(c.v*100))
	default:
		hex := hsvToHex(c.h, c.s, c.v)
		if pct := cpRound(c.alpha * 100); pct < 100 {
			return fmt.Sprintf("%s,%d%%", hex, pct)
		}
		return hex
	}
}

// rgbChannels 当前色 RGB。
func (c *ColorPicker) rgbChannels() (uint8, uint8, uint8) {
	return parseHex(hsvToHex(c.h, c.s, c.v))
}

// cpMetrics 触发器度量（antd 实测：盒/色块/圆角/字）。
type cpMetrics struct {
	box, block, radius, blockRadius, font float32
}

func cpMetricsOf(th *theme.Data, size ColorPickerSize) cpMetrics {
	m := cpMetrics{box: 32, block: 24, radius: th.Radius.Base, blockRadius: th.Radius.SM, font: th.Font.SizeBase}
	switch size {
	case ColorPickerSizeSmall:
		m.box, m.block, m.radius, m.blockRadius = 24, 16, th.Radius.SM, 2
	case ColorPickerSizeLarge:
		m.box, m.block, m.radius, m.blockRadius, m.font = 40, 32, th.Radius.LG, th.Radius.Base, th.Font.SizeLG
	}
	return m
}

// Build 实现 ui.Widget：触发框。
func (c *ColorPicker) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	th := ctx.ThemeOr()
	if !c.inited {
		c.inited = true
		c.format = cpNormalizeFormat(c.Format)
		c.initGroups()
		c.loadValue()
	} else {
		if c.format == "" {
			c.format = cpNormalizeFormat(c.Format)
		}
		if c.Value != c.lastValue {
			c.loadValue()
		}
	}
	if c.alpha == 0 && !c.cleared {
		c.alpha = 1
	}
	return c.buildTrigger(ctx, th)
}

// buildTrigger 触发框（antd ColorTrigger：色块/clear 块 + 可选文本）。
func (c *ColorPicker) buildTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	m := cpMetricsOf(th, c.Size)
	desc := c.triggerText()
	var layout *text.Layout
	textW := float32(0)
	if c.ShowText {
		layout = text.LayoutText(desc, ui.FontOf(th, m.font), text.Options{})
		textW = layout.Size.W
	}
	w := m.box
	if c.ShowText {
		// 内容宽 = 色块 + 8 + 文本 + 5 + padding6 + border2（UMD 实测）。
		w = m.block + textW + 8 + 5 + 6 + 2
		if w < m.box {
			w = m.box
		}
	}
	h := m.block + 8 // padding 3×2 + border 1×2
	row := scene.Flex(scene.Horizontal, 0)
	row.SetBox(c.triggerBoxSpec(th))
	row.SetSize2(w, h)
	row.SetCrossAlign(scene.CrossCenter)
	row.SetMainAlign(scene.MainCenter)
	row.SetPadding(geom.InLTRB(3, 0, 3, 0))

	var block *scene.Node
	if c.cleared {
		block = c.buildClearBlock(th, m.block, m.blockRadius)
		block.SetHit(scene.HitSpec{Label: "color-trigger-clear"})
	} else {
		block = cpColorBlock(th, c.currentColor(), m.block, m.blockRadius)
		block.SetHit(scene.HitSpec{Label: "color-swatch"})
	}
	row.Add(block)

	if c.ShowText {
		textColor := th.Color.Text
		if c.Disabled {
			textColor = th.Color.TextPlaceholder
		}
		tv := scene.Text(scene.TextSpec{Src: desc, Layout: layout, Color: textColor})
		tv.SetMargin(geom.InLTRB(8, 0, 5, 0))
		tv.SetHit(scene.HitSpec{Label: "color-hex"})
		row.Add(tv)
	}

	cursor := scene.CursorPointer
	if c.Disabled {
		cursor = scene.CursorNotAllowed
	}
	row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-picker", Cursor: cursor, Disabled: c.Disabled})
	handler := input.Handler{
		Pointer: func(ev *input.PointerEvent) bool {
			if c.Disabled || !ev.Down() {
				return false
			}
			if c.panelOpen {
				c.closePanel()
			} else {
				c.openPanel(ctx, row, th)
			}
			return true
		},
		Enter: func(*input.PointerEvent) { c.setTriggerHover(ctx, true) },
		Leave: func(*input.PointerEvent) { c.setTriggerHover(ctx, false) },
	}
	c.attach(ctx, row, handler, false)
	c.triggerNode = row
	c.childNode = row
	return row
}

// triggerBoxSpec 触发框外观（antd：hover #4096FF、开态主色+2px 环、
// disabled 底 rgba(0,0,0,.04)）。
func (c *ColorPicker) triggerBoxSpec(th *theme.Data) scene.BoxSpec {
	m := cpMetricsOf(th, c.Size)
	border := th.Color.Border
	fill := th.Color.Surface
	var shadow *scene.ShadowSpec
	if c.Disabled {
		fill = th.Color.SurfaceDisabled
	} else if c.panelOpen {
		border = th.Color.Primary
		shadow = &scene.ShadowSpec{Spread: 2, Color: th.Color.ControlOutline}
	} else if c.triggerHover {
		border = th.Color.PrimaryHover
	}
	if !c.Disabled && c.Status == InputStatusError {
		border = th.Color.Danger
		if c.triggerHover && !c.panelOpen {
			border = th.Color.DangerHover
		}
	} else if !c.Disabled && c.Status == InputStatusWarning {
		border = th.Color.Warning
		if c.triggerHover && !c.panelOpen {
			border = th.Color.WarningHover
		}
	}
	return scene.BoxSpec{
		Fill:   scene.Solid(fill),
		Border: scene.Stroke(border, 1),
		Radius: m.radius,
		Shadow: shadow,
	}
}

// setTriggerHover 悬停态切换：状态驱动，重建本组件 Slot。
func (c *ColorPicker) setTriggerHover(ctx *ui.BuildContext, hover bool) {
	if c.Disabled || c.triggerHover == hover {
		return
	}
	c.triggerHover = hover
	ctx.RefreshSlot()
}

// cpColorBlock antd color-block：棋盘底 + 内层色块（1px colorFillSecondary
// 内描边）+ 圆角裁剪。
func cpColorBlock(th *theme.Data, col geom.Color, size, radius float32) *scene.Node {
	st := scene.Stack()
	st.SetSize2(size, size)
	st.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)}).SetSize2(size, size))
	cpChecker(st, size, size, size/2, th)
	inner := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(col),
		Radius: radius,
		Border: scene.Stroke(th.Color.BgTextHover, 1),
	}).SetSize2(size, size)
	st.Add(inner)
	clip := scene.Clip(scene.ClipSpec{Radius: radius, AA: true}, st)
	clip.SetSize2(size, size)
	return clip
}

// buildClearBlock antd clear 块：colorSplit 边 + 红斜线（40×2、rotate -45°，
// 圆角裁剪）。
func (c *ColorPicker) buildClearBlock(th *theme.Data, size, radius float32) *scene.Node {
	st := scene.Stack()
	st.SetSize2(size, size)
	st.Add(scene.Box(scene.BoxSpec{
		Border: scene.Stroke(th.Color.Split, 1),
		Radius: radius,
	}).SetSize2(size, size))
	lineLen := float32(40)
	if lineLen < size*1.4 {
		lineLen = size * 1.4
	}
	line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Danger)}).SetSize2(lineLen, 2)
	tf := scene.Transform(geom.Rotate(-math.Pi/4), line)
	tf.SetTransformOrigin(scene.Center)
	tf.SetPositionKeepSize(true)
	tf.SetStackPosition(geom.Pt((size-lineLen)/2, (size-2)/2))
	st.Add(tf)
	clip := scene.Clip(scene.ClipSpec{Radius: radius, AA: true}, st)
	clip.SetSize2(size, size)
	return clip
}

// cpChecker 棋盘格（antd conic 50% 棋盘：tile 内四分格 TR/BL 填充）。
func cpChecker(st *scene.Node, w, h, tile float32, th *theme.Data) {
	cell := tile / 2
	if cell <= 0 {
		return
	}
	cols := int(math.Ceil(float64(w / cell)))
	rows := int(math.Ceil(float64(h / cell)))
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if (x+y)%2 == 0 {
				continue
			}
			cw, ch := cell, cell
			if fx := float32(x+1) * cell; fx > w {
				cw = w - float32(x)*cell
			}
			if fy := float32(y+1) * cell; fy > h {
				ch = h - float32(y)*cell
			}
			if cw <= 0 || ch <= 0 {
				continue
			}
			b := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.BgTextHover)}).SetSize2(cw, ch)
			b.SetPositionKeepSize(true)
			b.SetStackPosition(geom.Pt(float32(x)*cell, float32(y)*cell))
			st.Add(b)
		}
	}
}

// Show 程序化打开面板（测试/自动化用）。
func (c *ColorPicker) Show(ctx *ui.BuildContext) {
	if !c.Disabled && c.childNode != nil {
		c.openPanel(ctx, c.childNode, ctx.ThemeOr())
	}
}

// IsOpen 返回面板是否打开。
func (c *ColorPicker) IsOpen() bool { return c.panelOpen }

// Close 关闭面板。
func (c *ColorPicker) Close() {
	if c.host != nil && c.handle != 0 {
		c.host.Close(c.handle)
	}
}

// openPanel 打开取色面板（antd Popover：padding 12、内容 234）。
func (c *ColorPicker) openPanel(ctx *ui.BuildContext, anchor *scene.Node, th *theme.Data) {
	if c.Disabled || c.handle != 0 || ctx == nil || ctx.Overlay == nil {
		return
	}
	c.host = ctx.Overlay
	c.panelOpen = true
	c.showCtx = ctx
	c.alpha = parseHexAlpha(c.Value)
	if c.cleared {
		c.alpha = 0
	}
	c.clearHover, c.presetHover = false, ""

	c.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Offset:    geom.Pt(0, 4),
		Size:      geom.Size{W: cpWidth + cpPopoverPad*2, H: 0},
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor | overlay.DismissEsc | overlay.DismissAnchorGone,
		Tag:       "colorpicker",
		OnClose: func() {
			c.handle = 0
			c.panelOpen = false
			c.panelCtx = nil
			c.clearHover, c.presetHover = false, ""
			c.closeFormatMenu()
			c.MarkDirty()
		},
		// 槽位上下文：面板内容/悬停/主题变更只重建浮层 Slot。
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			c.panelCtx = sc
			th := sc.ThemeOr()
			panel := scene.Box(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Radius: th.Radius.LG,
				Shadow: func() *scene.ShadowSpec {
					if len(th.Elevation) > 1 {
						e := th.Elevation[1]
						return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
					}
					return nil
				}(),
			})
			panel.SetPadding(geom.InLTRB(cpPopoverPad, cpPopoverPad, cpPopoverPad, cpPopoverPad))
			panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-panel"})
			content := scene.Flex(scene.Vertical, 0)
			content.SetWidth(cpWidth)
			panel.Add(content)
			c.syncing = true
			c.fillPanel(sc, th, content)
			c.syncing = false
			return panel
		},
	})
	ctx.RefreshSlot() // 开态环
}

// closePanel 关闭面板（经宿主，OnClose 复位状态）。
func (c *ColorPicker) closePanel() {
	if c.host != nil && c.handle != 0 {
		c.host.Close(c.handle)
	}
}

// refreshPanel 重建面板内容（浮层 Slot 路径；保留 SV 拖拽态/输入焦点）。
func (c *ColorPicker) refreshPanel() {
	if c.panelCtx != nil && c.panelCtx.InSlot() {
		c.panelCtx.RefreshSlot()
	}
}

// requestRefresh 合并调度一次面板内容重建（事件分发内不直接换树）。
func (c *ColorPicker) requestRefresh() {
	if c.refreshQueued {
		return
	}
	c.refreshQueued = true
	uiPost(c.showCtx, func() {
		c.refreshQueued = false
		c.refreshPanel()
	})
}

// fillPanel 把面板内容填进容器（操作栏/取色区/输入区/预设）。
func (c *ColorPicker) fillPanel(ctx *ui.BuildContext, th *theme.Data, content *scene.Node) {
	if c.AllowClear {
		content.Add(c.buildOperation(ctx, th))
	}
	content.Add(c.buildPickArea(ctx, th))
	content.Add(c.buildInputRow(ctx, th))
	if len(c.Presets) > 0 {
		div := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetHeight(1)
		div.SetMargin(geom.InLTRB(0, 12, 0, 8))
		div.SetHit(scene.HitSpec{Label: "color-divider"})
		content.Add(div)
		content.Add(c.buildPresets(ctx, th))
	}
}

// buildOperation 操作栏（allowClear：右对齐清除钮 24×24）。
func (c *ColorPicker) buildOperation(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	op := scene.Flex(scene.Horizontal, 0)
	op.SetSize2(cpWidth, cpRowH)
	op.SetMainAlign(scene.MainEnd)
	op.SetMargin(geom.InLTRB(0, 0, 0, 8))
	op.SetHit(scene.HitSpec{Label: "color-operation"})

	box := scene.Stack()
	box.SetSize2(cpRowH, cpRowH)
	bmBox := scene.BoxSpec{Fill: scene.Solid(geom.Color{}), Border: scene.Stroke(th.Color.Split, 1), Radius: th.Radius.SM}
	if c.clearHover {
		bmBox.Border = scene.Stroke(th.Color.Border, 1)
	}
	bm := scene.Box(bmBox)
	bm.SetSize2(cpRowH, cpRowH)
	box.Add(bm)
	line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Danger)}).SetSize2(34, 2)
	tf := scene.Transform(geom.Rotate(-math.Pi/4), line)
	tf.SetTransformOrigin(scene.Center)
	tf.SetPositionKeepSize(true)
	tf.SetStackPosition(geom.Pt(-5, 11))
	box.Add(tf)
	clip := scene.Clip(scene.ClipSpec{Radius: th.Radius.SM, AA: true}, box)
	clip.SetSize2(cpRowH, cpRowH)
	clip.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-clear", Cursor: scene.CursorPointer})
	clip.SetKey(c.instanceKey() + "|clear")
	if ctx.Input != nil {
		ctx.Input.Set(clip, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() || c.cleared {
					return false
				}
				c.clearValue()
				return true
			},
			Enter: func(*input.PointerEvent) {
				if !c.clearHover {
					c.clearHover = true
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.clearHover {
					c.clearHover = false
					ctx.RefreshSlot()
				}
			},
		})
	}
	op.Add(clip)
	return op
}

// clearValue cleared 语义：保留 RGB/alpha=0，Value 置空，通知 OnChange("")+OnClear。
func (c *ColorPicker) clearValue() {
	r, g, b := c.rgbChannels()
	c.setFromRGB(r, g, b)
	c.alpha = 0
	c.cleared = true
	c.Value = ""
	c.lastValue = ""
	c.MarkDirty()
	c.requestRefresh()
	if c.OnChange != nil {
		c.OnChange("")
	}
	c.formNotifyChange()
	if c.OnClear != nil {
		c.OnClear()
	}
}

// commitValue 提交当前 HSV/alpha：更新 Value、触发框与面板、回调。
func (c *ColorPicker) commitValue() {
	if c.DisabledAlpha {
		c.alpha = 1
	}
	c.alpha = clamp01(c.alpha)
	c.cleared = false
	c.Value = c.displayHex()
	c.lastValue = c.Value
	c.MarkDirty()
	c.requestRefresh()
	if c.OnChange != nil {
		c.OnChange(c.Value)
	}
	c.formNotifyChange()
}

// buildPickArea 取色区：SV 面板 + 滑条容器（预览 + 色相/alpha）。
func (c *ColorPicker) buildPickArea(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	col := scene.Flex(scene.Vertical, 0).SetWidth(cpWidth)

	// SV 面板：hue 底 + 白→透明（横）+ 透明→黑（纵）+ handler。
	pal := scene.Stack()
	pal.SetSize2(cpWidth, cpSVHeight)
	pal.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(hueColor(c.h))}).SetSize2(cpWidth, cpSVHeight))
	pal.Add(scene.Box(scene.BoxSpec{Fill: render.FillWith(render.NewLinearGradient(
		geom.Pt(0, 0), geom.Pt(cpWidth, 0),
		render.Stop{Offset: 0, Color: geom.RGBAa(255, 255, 255, 255)},
		render.Stop{Offset: 1, Color: geom.RGBAa(255, 255, 255, 0)},
	))}).SetSize2(cpWidth, cpSVHeight))
	pal.Add(scene.Box(scene.BoxSpec{Fill: render.FillWith(render.NewLinearGradient(
		geom.Pt(0, 0), geom.Pt(0, cpSVHeight),
		render.Stop{Offset: 0, Color: geom.RGBAa(0, 0, 0, 0)},
		render.Stop{Offset: 1, Color: geom.RGBAa(0, 0, 0, 255)},
	))}).SetSize2(cpWidth, cpSVHeight))

	thumb := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.Color{}),
		Border: scene.Stroke(geom.RGBA(255, 255, 255), 2),
		Radius: cpHandlerSize / 2,
		Shadow: &scene.ShadowSpec{Spread: 1, Color: th.Color.BgTextHover},
	}).SetSize2(cpHandlerSize, cpHandlerSize)
	thumb.SetPositionKeepSize(true)
	thumb.SetStackPosition(geom.Pt(clamp01(c.s)*cpWidth-cpHandlerSize/2, (1-clamp01(c.v))*cpSVHeight-cpHandlerSize/2))
	pal.Add(thumb)

	clip := scene.Clip(scene.ClipSpec{Radius: cpSliderRadius, AA: true}, pal)
	clip.SetSize2(cpWidth, cpSVHeight)
	clip.SetMargin(geom.InLTRB(0, 0, 0, 12))
	clip.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-sv", Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		ctx.Input.Set(clip, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() && !ev.Drag() {
				return false
			}
			c.s = clamp01(ev.Pos.X / cpWidth)
			c.v = clamp01(1 - ev.Pos.Y/cpSVHeight)
			c.commitValue()
			return true
		}})
	}
	col.Add(clip)

	// 滑条容器：预览 28×28 + 滑条组（gap 12、高 28）。
	sc := scene.Flex(scene.Horizontal, 12)
	sc.SetSize2(cpWidth, cpPreviewSize)
	sc.SetCrossAlign(scene.CrossStart)
	sc.SetMargin(geom.InLTRB(0, 0, 0, 12))
	preview := cpColorBlock(th, c.currentColor(), cpPreviewSize, cpSliderRadius)
	preview.SetHit(scene.HitSpec{Label: "color-preview"})
	sc.Add(preview)
	groupW := cpWidth - cpPreviewSize - 12
	group := scene.Flex(scene.Vertical, 0)
	group.SetSize2(groupW, cpPreviewSize)
	if c.DisabledAlpha {
		group.SetMainAlign(scene.MainCenter)
		group.Add(c.buildSlider(ctx, th, groupW, false))
	} else {
		group.SetMainAlign(scene.MainSpaceBetween)
		group.Add(c.buildSlider(ctx, th, groupW, false))
		group.Add(c.buildSlider(ctx, th, groupW, true))
	}
	sc.Add(group)
	col.Add(sc)
	return col
}

// buildSlider 色相/alpha 滑条（rail 8 高棋盘+渐变、handle 8 点 + 12 白环）。
func (c *ColorPicker) buildSlider(ctx *ui.BuildContext, th *theme.Data, w float32, alpha bool) *scene.Node {
	st := scene.Stack()
	st.SetSize2(w, cpSliderH)
	rail := scene.Stack()
	rail.SetSize2(w, cpSliderH)
	rail.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)}).SetSize2(w, cpSliderH))
	cpChecker(rail, w, cpSliderH, 8, th)
	var sh *render.Shader
	if alpha {
		r, g, b := c.rgbChannels()
		sh = render.NewLinearGradient(geom.Pt(0, 0), geom.Pt(w, 0),
			render.Stop{Offset: 0, Color: geom.RGBAa(r, g, b, 0)},
			render.Stop{Offset: 1, Color: geom.RGBAa(r, g, b, 255)},
		)
	} else {
		sh = render.NewLinearGradient(geom.Pt(0, 0), geom.Pt(w, 0),
			render.Stop{Offset: 0, Color: geom.RGBA(255, 0, 0)},
			render.Stop{Offset: 1.0 / 6, Color: geom.RGBA(255, 255, 0)},
			render.Stop{Offset: 2.0 / 6, Color: geom.RGBA(0, 255, 0)},
			render.Stop{Offset: 3.0 / 6, Color: geom.RGBA(0, 255, 255)},
			render.Stop{Offset: 4.0 / 6, Color: geom.RGBA(0, 0, 255)},
			render.Stop{Offset: 5.0 / 6, Color: geom.RGBA(255, 0, 255)},
			render.Stop{Offset: 1, Color: geom.RGBA(255, 0, 0)},
		)
	}
	rail.Add(scene.Box(scene.BoxSpec{Fill: render.FillWith(sh)}).SetSize2(w, cpSliderH))
	rclip := scene.Clip(scene.ClipSpec{Radius: cpSliderRadius, AA: true}, rail)
	rclip.SetSize2(w, cpSliderH)
	st.Add(rclip)

	frac := clamp01(c.h / 360)
	dotColor := hueColor(c.h)
	if alpha {
		frac = clamp01(c.alpha)
		r, g, b := c.rgbChannels()
		dotColor = geom.RGBAa(r, g, b, uint8(clamp01(c.alpha)*255+0.5))
	}
	handle := scene.Stack()
	handle.SetSize2(12, 12)
	ring := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.Color{}),
		Border: scene.Stroke(geom.RGBA(255, 255, 255), 2),
		Radius: 6,
		Shadow: &scene.ShadowSpec{Spread: 1, Color: th.Color.BgTextHover},
	}).SetSize2(12, 12)
	handle.Add(ring)
	dot := scene.Box(scene.BoxSpec{Fill: scene.Solid(dotColor), Radius: 4}).SetSize2(8, 8)
	dot.SetPositionKeepSize(true)
	dot.SetStackPosition(geom.Pt(2, 2))
	handle.Add(dot)
	handle.SetPositionKeepSize(true)
	handle.SetStackPosition(geom.Pt(frac*w-6, -2))
	handle.SetHit(scene.HitSpec{Label: "color-handle"})
	st.Add(handle)

	label := "color-hue"
	if alpha {
		label = "color-alpha"
	}
	st.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		ctx.Input.Set(st, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() && !ev.Drag() {
				return false
			}
			f := clamp01(ev.Pos.X / w)
			if alpha {
				c.alpha = f
			} else {
				c.h = f * 360
			}
			c.commitValue()
			return true
		}})
	}
	return st
}

// buildInputRow 输入区：format 下拉 + hex/RGB/HSB + alpha 步进。
func (c *ColorPicker) buildInputRow(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	row := scene.Flex(scene.Horizontal, 0)
	row.SetSize2(cpWidth, cpRowH)

	fontFmt := ui.FontOf(th, th.Font.SizeSM)
	fmtLabel := strings.ToUpper(c.format)
	fl := text.LayoutText(fmtLabel, fontFmt, text.Options{})
	fmtW := fl.Size.W + 16
	fmtNode := scene.Box(scene.BoxSpec{})
	fmtNode.SetSize2(fmtW, cpRowH)
	ft := scene.Text(scene.TextSpec{Src: fmtLabel, Layout: fl, Color: th.Color.Text})
	ft.SetMargin(geom.InLTRB(0, (cpRowH-fl.Size.H)/2, 0, 0))
	fmtNode.Add(ft)
	arrow := ctx.Build((&Icon{Name: "down", Size: 12, Color: th.Color.TextPlaceholder}))
	arrow.SetPositionKeepSize(true)
	arrow.SetStackPosition(geom.Pt(fmtW-12, (cpRowH-12)/2))
	fmtNode.Add(arrow)
	fmtNode.SetMargin(geom.InLTRB(0, 0, 8, 0))
	fmtNode.SetKey(c.instanceKey() + "|format")
	fmtNode.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-format", Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		ctx.Input.Set(fmtNode, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			if c.fmtHandle != 0 {
				c.closeFormatMenu()
			} else {
				c.openFormatMenu(ctx, fmtNode, th)
			}
			return true
		}})
	}
	row.Add(fmtNode)
	alphaW := float32(0)
	if !c.DisabledAlpha {
		alphaW = cpAlphaInputW + 4
	}
	inputW := cpWidth - fmtW - 8 - alphaW
	area := scene.Flex(scene.Horizontal, 4)
	area.SetSize2(inputW, cpRowH)
	switch c.format {
	case "rgb":
		r, g, b := c.rgbChannels()
		vals := [3]float32{float32(r), float32(g), float32(b)}
		names := [3]string{"color-rgb-r", "color-rgb-g", "color-rgb-b"}
		w := (inputW - 8) / 3
		for i := 0; i < 3; i++ {
			in := c.vecInputs[i]
			if in == nil {
				in = &InputNumber{}
				c.vecInputs[i] = in
			}
			in.Compact = true
			in.Min, in.Max, in.Precision = 0, 255, 0
			in.Width = w
			in.HitLabel = names[i]
			in.Value = vals[i]
			ch := i
			in.OnChange = func(v float32) {
				if c.syncing {
					return
				}
				r2, g2, b2 := c.rgbChannels()
				switch ch {
				case 0:
					r2 = uint8(cpClampF(v, 0, 255) + 0.5)
				case 1:
					g2 = uint8(cpClampF(v, 0, 255) + 0.5)
				default:
					b2 = uint8(cpClampF(v, 0, 255) + 0.5)
				}
				c.setFromRGB(r2, g2, b2)
				c.commitValue()
			}
			// 池化子组件 props 已变（Value/HitLabel/Width）：标脏确保重建。
			in.MarkDirty()
			area.Add(ctx.Build(in))
		}
	case "hsb":
		vals := [3]float32{float32(cpRound(c.h)), float32(cpRound(c.s * 100)), float32(cpRound(c.v * 100))}
		names := [3]string{"color-hsb-h", "color-hsb-s", "color-hsb-b"}
		w := (inputW - 8) / 3
		for i := 0; i < 3; i++ {
			in := c.vecInputs[i]
			if in == nil {
				in = &InputNumber{}
				c.vecInputs[i] = in
			}
			in.Compact = true
			in.Precision = 0
			in.HitLabel = names[i]
			in.Value = vals[i]
			in.Width = w
			if i == 0 {
				in.Min, in.Max = 0, 360
			} else {
				in.Min, in.Max = 0, 100
			}
			ch := i
			in.OnChange = func(v float32) {
				if c.syncing {
					return
				}
				switch ch {
				case 0:
					c.h = cpClampF(v, 0, 360)
				case 1:
					c.s = clamp01(v / 100)
				default:
					c.v = clamp01(v / 100)
				}
				c.commitValue()
			}
			// 池化子组件 props 已变（Value/HitLabel/Min/Max）：标脏确保重建。
			in.MarkDirty()
			area.Add(ctx.Build(in))
		}
	default:
		if c.hexInput == nil {
			c.hexInput = &Input{Size: ui.SizeSmall}
		}
		in := c.hexInput
		in.Variant = InputOutlined
		in.Width = inputW
		in.HitLabel = "color-hex-input"
		in.Prefix = &Label{Text: "#", Size: th.Font.SizeSM, Color: th.Color.TextPlaceholder}
		in.Value = c.hexInputText()
		in.OnChanged = func(text string) {
			if c.syncing {
				return
			}
			r, g, b, a, ok := cpParseColor(text)
			if !ok {
				return
			}
			// 光标/选区变化也会触发 OnChanged（同一文本）：与当前色相同
			// 时不提交，否则点进输入框就会走一轮无意义的 commit+重建。
			cr, cg, cb := c.rgbChannels()
			if r == cr && g == cg && b == cb && uint8(a*255+0.5) == uint8(clamp01(c.alpha)*255+0.5) && !c.cleared {
				return
			}
			c.setFromRGB(r, g, b)
			c.alpha = a
			c.commitValue()
		}
		in.MarkDirty()
		area.Add(ctx.Build(in))
	}
	row.Add(area)

	if !c.DisabledAlpha {
		if c.alphaInput == nil {
			c.alphaInput = &InputNumber{}
		}
		ai := c.alphaInput
		ai.Compact = true
		ai.Min, ai.Max, ai.Precision = 0, 100, 0
		ai.Width = cpAlphaInputW
		ai.HitLabel = "color-alpha-input"
		ai.Value = float32(cpRound(clamp01(c.alpha) * 100))
		ai.OnChange = func(v float32) {
			if c.syncing {
				return
			}
			c.alpha = clamp01(v / 100)
			c.commitValue()
		}
		ai.MarkDirty()
		node := ctx.Build(ai)
		node.SetMargin(geom.InLTRB(4, 0, 0, 0))
		row.Add(node)
	}
	return row
}

// hexInputText hex 输入的显示值（无 #、大写；alpha<1 时 8 位）。
func (c *ColorPicker) hexInputText() string {
	hex := hsvToHex(c.h, c.s, c.v)
	if c.alpha < 1 {
		return strings.TrimPrefix(hsvToHexA(c.h, c.s, c.v, c.alpha), "#")
	}
	return strings.TrimPrefix(hex, "#")
}

// openFormatMenu 打开 format 下拉（面板内第二浮层，68 宽）。
func (c *ColorPicker) openFormatMenu(ctx *ui.BuildContext, anchor *scene.Node, _ *theme.Data) {
	if c.fmtHandle != 0 || ctx == nil || ctx.Overlay == nil {
		return
	}
	opts := []string{"hex", "hsb", "rgb"}
	build := func(oc any) *scene.Node {
		ctx := ui.OverlayCtx(oc, ctx)
		th := ctx.ThemeOr()
		col := scene.Flex(scene.Vertical, 0)
		col.SetWidth(68)
		col.SetBox(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Radius: th.Radius.LG,
			Shadow: func() *scene.ShadowSpec {
				if len(th.Elevation) > 1 {
					e := th.Elevation[1]
					return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
				}
				return nil
			}(),
		})
		col.SetPadding(geom.InLTRB(4, 4, 4, 4))
		col.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-format-menu"})
		for _, opt := range opts {
			label := strings.ToUpper(opt)
			font := ui.FontOf(th, th.Font.SizeSM)
			if opt == c.format {
				font = font.WithWeight(text.SemiBold)
			}
			layout := text.LayoutText(label, font, text.Options{})
			row := scene.Box(scene.BoxSpec{Radius: th.Radius.SM}).SetSize2(60, 28)
			if opt == c.format {
				row.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg), Radius: th.Radius.SM})
			}
			tv := scene.Text(scene.TextSpec{Src: label, Layout: layout, Color: th.Color.Text})
			tv.SetMargin(geom.InLTRB(12, (28-layout.Size.H)/2, 0, 0))
			row.Add(tv)
			row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-format-option", Cursor: scene.CursorPointer})
			choice := opt
			if ctx.Input != nil {
				ctx.Input.Set(row, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					c.setFormat(choice)
					return true
				}})
			}
			col.Add(row)
		}
		return col
	}
	c.fmtHandle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Offset:    geom.Pt(0, 4),
		Size:      geom.Size{W: 68, H: 0},
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor | overlay.DismissEsc | overlay.DismissAnchorGone,
		Tag:       "colorpicker-format",
		OnClose:   func() { c.fmtHandle = 0 },
		BuildCtx:  build,
	})
}

// setFormat 切换 format（关闭下拉、重建输入区、触发框文本联动）。
func (c *ColorPicker) setFormat(format string) {
	if c.host != nil && c.fmtHandle != 0 {
		c.host.Close(c.fmtHandle)
	}
	c.fmtHandle = 0
	next := cpNormalizeFormat(format)
	if next == c.format {
		return
	}
	c.format = next
	c.hexInput = nil // 切回 hex 时重建编辑器
	c.MarkDirty()
	c.requestRefresh()
	if c.OnFormatChange != nil {
		c.OnFormatChange(next)
	}
}

// closeFormatMenu 关闭 format 下拉。
func (c *ColorPicker) closeFormatMenu() {
	if c.host != nil && c.fmtHandle != 0 {
		c.host.Close(c.fmtHandle)
	}
	c.fmtHandle = 0
}

// initGroups 预设组展开状态初始化（defaultOpen 默认 true；Presets 变化重算）。
func (c *ColorPicker) initGroups() {
	sig := ""
	for i, p := range c.Presets {
		sig += p.Label + "|" + p.Key + "|" + fmt.Sprint(i, len(p.Colors)) + ";"
	}
	if sig == c.groupSig && len(c.groups) == len(c.Presets) {
		return
	}
	c.groupSig = sig
	c.groups = make([]bool, len(c.Presets))
	for i, p := range c.Presets {
		open := true
		if p.DefaultOpen != nil {
			open = *p.DefaultOpen
		}
		c.groups[i] = open
	}
}

// buildPresets 预设区（antd ColorPresets：Collapse ghost 分组 + 勾选）。
func (c *ColorPicker) buildPresets(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	c.initGroups()
	col := scene.Flex(scene.Vertical, cpGroupGap)
	col.SetWidth(cpWidth)
	for i, p := range c.Presets {
		open := i < len(c.groups) && c.groups[i]
		group := scene.Flex(scene.Vertical, 0)
		group.SetWidth(cpWidth)

		header := scene.Flex(scene.Horizontal, 4)
		header.SetSize2(cpWidth, 20)
		header.SetCrossAlign(scene.CrossCenter)
		icon := ctx.Build((&Icon{Name: "right", Size: 12, Color: th.Color.TextPlaceholder}))
		if open {
			tf := scene.Transform(geom.Rotate(math.Pi/2), icon)
			tf.SetTransformOrigin(scene.Center)
			icon = tf
		}
		icon.SetHit(scene.HitSpec{Label: "color-preset-arrow"})
		header.Add(icon)
		label := p.Label
		if label == "" {
			label = fmt.Sprint("分组 ", i+1)
		}
		fl := text.LayoutText(label, ui.FontOf(th, th.Font.SizeSM), text.Options{LineHeight: 20.0 / 12.0})
		lv := scene.Text(scene.TextSpec{Src: label, Layout: fl, Color: th.Color.Text})
		lv.SetHit(scene.HitSpec{Label: "color-preset-label"})
		header.Add(lv)
		header.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-preset-group", Cursor: scene.CursorPointer})
		gi := i
		if ctx.Input != nil {
			ctx.Input.Set(header, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				if gi < len(c.groups) {
					c.groups[gi] = !c.groups[gi]
					c.requestRefresh()
				}
				return true
			}})
		}
		group.Add(header)

		if open {
			box := scene.Box(scene.BoxSpec{})
			box.SetWidth(cpWidth)
			box.SetPadding(geom.InLTRB(0, 8, 0, 8))
			if len(p.Colors) == 0 {
				el := text.LayoutText(cpPresetEmpty, ui.FontOf(th, th.Font.SizeSM), text.Options{})
				ev := scene.Text(scene.TextSpec{Src: cpPresetEmpty, Layout: el, Color: th.Color.TextPlaceholder})
				box.Add(ev)
			} else {
				items := make([]*scene.Node, 0, len(p.Colors))
				for _, hex := range p.Colors {
					items = append(items, c.buildPresetColor(ctx, th, hex))
				}
				wrap := scene.Wrap(scene.Horizontal, cpPresetGap, cpPresetGap, items...)
				wrap.SetWidth(cpWidth)
				box.Add(wrap)
			}
			group.Add(box)
		}
		col.Add(group)
	}
	return col
}

// cpColorKey 颜色键（argb）用于预设勾选（antd toHexString 全等语义）。
func cpColorKey(hex string) (uint32, bool) {
	r, g, b, a, ok := cpParseColor(hex)
	if !ok {
		return 0, false
	}
	ab := uint32(255)
	if a < 1 {
		ab = uint32(a*255 + 0.5)
	}
	return uint32(r)<<24 | uint32(g)<<16 | uint32(b)<<8 | ab, true
}

// cpIsBright 预设勾选色判定（antd isBright：a≤.5 用 v>.5，否则 luma>192）。
func cpIsBright(hex string) bool {
	r, g, b, a, ok := cpParseColor(hex)
	if !ok {
		return false
	}
	if a <= 0.5 {
		rf, gf, bf := float32(r)/255, float32(g)/255, float32(b)/255
		mx := rf
		if gf > mx {
			mx = gf
		}
		if bf > mx {
			mx = bf
		}
		return mx > 0.5
	}
	return float32(r)*0.299+float32(g)*0.587+float32(b)*0.114 > 192
}

// buildPresetColor 预设色块（24 棋盘块 + hover 外环 + 选中勾）。
func (c *ColorPicker) buildPresetColor(ctx *ui.BuildContext, th *theme.Data, hex string) *scene.Node {
	pr, pg, pb, pa, ok := cpParseColor(hex)
	if !ok {
		pr, pg, pb, pa = 0, 0, 0, 1
	}
	st := scene.Stack()
	st.SetSize2(cpPresetSize, cpPresetSize)
	st.SetKey(c.instanceKey() + "|preset|" + hex)
	st.SetMargin(geom.InLTRB(0, 0, 0, 0))

	ringBorder := scene.Stroke(geom.Color{}, 1)
	if c.presetHover == hex {
		ringBorder = scene.Stroke(th.Color.FillActive, 1)
	}
	ring := scene.Box(scene.BoxSpec{
		Border: ringBorder,
		Radius: th.Radius.Base,
	}).SetSize2(cpPresetSize+4, cpPresetSize+4)
	ring.SetPositionKeepSize(true)
	ring.SetStackPosition(geom.Pt(-2, -2))
	st.Add(ring)

	block := cpColorBlock(th, geom.RGBAa(pr, pg, pb, uint8(pa*255+0.5)), cpPresetSize, cpSliderRadius)
	st.Add(block)

	curKey, _ := cpColorKey(c.displayHex())
	if c.cleared {
		curKey = 0
	}
	if key, okc := cpColorKey(hex); okc && key == curKey {
		checkColor := geom.RGBA(255, 255, 255)
		if cpIsBright(hex) {
			checkColor = geom.RGBAa(0, 0, 0, 115) // rgba(0,0,0,.45)
		}
		ck := ctx.Build((&Icon{Name: "check", Size: 14, Color: checkColor}))
		ck.SetPositionKeepSize(true)
		ck.SetStackPosition(geom.Pt(5, 4))
		ck.SetHit(scene.HitSpec{Label: "color-preset-check"})
		st.Add(ck)
	}

	st.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-preset", Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		ctx.Input.Set(st, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				r2, g2, b2, a2, ok2 := cpParseColor(hex)
				if !ok2 {
					return false
				}
				c.setFromRGB(r2, g2, b2)
				c.alpha = a2
				c.commitValue()
				return true
			},
			Enter: func(*input.PointerEvent) {
				if c.presetHover != hex {
					c.presetHover = hex
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.presetHover == hex {
					c.presetHover = ""
					ctx.RefreshSlot()
				}
			},
		})
	}
	return st
}
