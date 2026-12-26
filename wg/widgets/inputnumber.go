package widgets

import (
	"strconv"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/ui"
)

// ── InputNumber（M8 对齐 antd）──────────────────────────────────────
//
// antd：<InputNumber min max step precision onChange>
// 已对齐：min/max 钳制、step 步进（按钮 + 聚焦后 ↑/↓ 键）、右侧上下
// 步进器、禁用；非法输入回退上一个合法值。
// 未实现：precision 小数位格式化（按输入原样显示）、键盘长按连发。

// InputNumber 是数字输入框。
type InputNumber struct {
	controlBase
	Min, Max float32
	Step     float32 // 默认 1
	Value    float32
	Disabled bool
	Size     ui.Size
	Width    float32
	// Status 校验状态（antd InputNumber status；Form.Item 校验联动用）。
	Status InputStatus
	// Variant 形态（antd InputNumber variant）。
	Variant InputVariant
	// Precision 小数位（antd precision）：>=0 时按固定位数四舍五入显示；
	// -1 = 不限制（默认）。
	Precision int
	// Compact 紧凑形态（嵌入复合控件，antd color-picker steppers）：
	// 12 号字、左内距 4、步进器宽 16、radius 4、高 24。
	Compact bool
	// HitLabel 自定义命中标签（空 = "input-number"）。嵌入复合组件时
	// 用于稳定定位（ColorPicker 的 RGB/HSB/alpha 步进）。
	HitLabel string
	OnChange func(float32)

	editor *input.TextEditor
	keys   *input.TextKeyHandler
}

// NewInputNumber 创建数字输入框。
func NewInputNumber(min, max, value float32) *InputNumber {
	return &InputNumber{Min: min, Max: max, Value: value, Step: 1, Precision: -1,
		Size: ui.SizeMedium, Width: 120}
}

func (w *InputNumber) clamp(v float32) float32 {
	if v < w.Min {
		return w.Min
	}
	if v > w.Max {
		return w.Max
	}
	return v
}

func (w *InputNumber) stepBy(dir float32) {
	d := w.Step
	if d <= 0 {
		d = 1
	}
	next := w.clamp(w.Value + dir*d)
	if next == w.Value {
		return
	}
	w.Value = next
	// 步进是"确定值"操作（非用户正在键入）：立即把新值写进编辑模型并
	// 格式化显示。否则 Build 里 editing（聚焦中）分支会跳过文本同步，
	// 点 +/- 后数字不刷新，必须重新聚焦才显示（实测问题）。
	if w.editor != nil {
		disp := w.displayText()
		w.editor.SetValue(input.EditingValue{Text: disp,
			Selection: input.RangeAt(input.RuneLen(disp))})
	}
	w.MarkDirty()
	if w.OnChange != nil {
		w.OnChange(next)
	}
	w.formNotifyChange()
}

// Build 实现 ui.Widget。
func (w *InputNumber) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	if w.editor == nil {
		w.editor = input.NewTextEditor(false)
		w.keys = input.NewTextKeyHandler(w.editor)
	}
	cur := w.displayText()
	// 编辑中（聚焦）不强制同步格式化文本：precision 会把用户正在输入的
	// "1." / "1.0" 立刻补成 "1.00"，光标被重置打断输入（antd userTyping
	// 同款语义——输入期间按原样显示，失焦/步进后再格式化）。
	editing := w.focus != nil && w.focus.Focused()
	if !editing && w.editor.Value().Text != cur {
		w.editor.SetValue(input.EditingValue{Text: cur,
			Selection: input.RangeAt(input.RuneLen(cur))})
	}
	w.editor.OnChanged = func(v input.EditingValue) {
		s := strings.TrimSpace(v.Text)
		if f, err := strconv.ParseFloat(s, 32); err == nil {
			nv := w.clamp(float32(f))
			if nv != w.Value {
				w.Value = nv
				if w.OnChange != nil {
					w.OnChange(nv)
				}
				w.formNotifyChange()
			}
			return
		}
		// 非法输入：回退上一个合法值（光标到末尾）。
		disp := w.displayText()
		w.editor.SetValue(input.EditingValue{Text: disp,
			Selection: input.RangeAt(input.RuneLen(disp))})
	}
	e := w.editor

	m := ui.MetricsFor(th, w.Size)
	height := m.Height
	width := w.Width
	if width <= 0 {
		width = 120
	}
	// antd disabled：底 colorBgContainerDisabled、文字/步进器转灰
	// （colorTextDisabled），无 hover/focus 反馈。
	focused := w.focus != nil && w.focus.Focused()
	vb := formVariantBox(th, w.Variant, w.Disabled, w.hover, focused, w.Status)
	textColor, iconColor := th.Color.Text, th.Color.TextMuted
	if w.Disabled {
		textColor, iconColor = th.Color.BorderStrong, th.Color.BorderStrong
	}
	const stepW = float32(18)
	radius := vb.Radius
	padLeft := float32(11)
	stepWc := stepW
	if w.Compact {
		radius = th.Radius.SM
		padLeft = 4
		stepWc = 16
		height = 24 // antd color-picker steppers（controlHeightSM）
	}
	spec := vb.boxSpec()
	spec.Radius = radius
	box := scene.Box(spec).SetSize2(width, height)
	if vb.Underline {
		addVariantUnderline(box, width, height, vb.UnderlineCol)
	}

	font := text.DefaultFont(m.Font)
	if w.Compact {
		font = ui.FontOf(th, th.Font.SizeSM)
	}
	label := w.HitLabel
	if label == "" {
		label = "input-number"
	}
	fb := w.formFeedbackNode(ctx)
	// antd 6 InputNumber：步进器默认隐藏（宽度 0/透明），hover 或聚焦才展开；
	// Compact 形态（ColorPicker 内部步进）常显。隐藏时只保留反馈图标贴右，
	// 否则静态表单里多出上下箭头与反馈图标重叠。
	showSteps := w.Compact || (!w.Disabled && (w.hover || focused))
	stepAreaW := stepWc
	fbX := width - 26
	textRight := width - 11
	if showSteps {
		textRight = width - stepAreaW - 4
		if fb != nil {
			fbX = width - stepAreaW - 8 - 14
			textRight = fbX - 4
		}
	} else if fb != nil {
		textRight = fbX - 4
	}
	maxTextW := textRight - padLeft
	if maxTextW < 24 {
		maxTextW = 24
	}
	if fb != nil {
		fb.SetStackPosition(geom.Pt(fbX, (height-14)/2))
		box.Add(fb)
	}
	layout := text.LayoutText(e.Value().Text, font, text.Options{MaxWidth: maxTextW, MaxLines: 1, Ellipsis: "…"})
	t := scene.Text(scene.TextSpec{Src: e.Value().Text, Layout: layout, Color: textColor, MaxWidth: maxTextW, MaxLines: 1, Ellipsis: "…"})
	t.SetMargin(geom.InLTRB(padLeft, (height-layout.Size.H)/2, 0, 0))
	box.Add(t)
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorText, Disabled: w.Disabled})

	// 右侧步进器：上/下两个半区（仅展开时创建节点，避免静态态多图标/重叠）。
	if showSteps {
		icSize := float32(8)
		if w.Compact {
			icSize = 10
		}
		for i, name := range []string{"up", "down"} {
			ic := ctx.Build((&Icon{Name: name, Size: icSize, Color: iconColor}))
			ic.SetPositionKeepSize(true)
			ic.SetStackPosition(geom.Pt(width-stepAreaW+(stepAreaW-icSize)/2, float32(i)*(height/2)+(height/2-icSize)/2))
			ic.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label + "-" + name, Cursor: scene.CursorPointer})
			dir := float32(1)
			if i == 1 {
				dir = -1
			}
			if ctx.Input != nil {
				ctx.Input.Set(ic, input.Handler{
					Pointer: func(ev *input.PointerEvent) bool {
						if w.Disabled || !ev.Down() {
							return false
						}
						w.stepBy(dir)
						return true
					},
				})
			}
			box.Add(ic)
		}
		// 分隔线
		sep := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).SetSize2(1, height-8)
		sep.SetPositionKeepSize(true).SetStackPosition(geom.Pt(width-stepAreaW, 4))
		box.Add(sep)
	}

	h := input.Handler{
		Enter: func(*input.PointerEvent) { w.hover = true; w.MarkDirty() },
		Leave: func(*input.PointerEvent) {
			if w.hover {
				w.hover = false
				w.MarkDirty()
			}
		},
		Key: func(ev *input.KeyEvent) bool {
			if w.Disabled {
				return false
			}
			if ev.Kind != input.KeyUp {
				switch ev.Code {
				case input.CodeUp:
					w.stepBy(1)
					return true
				case input.CodeDown:
					w.stepBy(-1)
					return true
				}
			}
			if w.keys.Handle(ev) {
				if ev.Code == input.CodeTab && ctx.Focus != nil {
					ctx.Focus.HandleKey(ev)
				}
				return true
			}
			return ctx.Focus != nil && ctx.Focus.HandleKey(ev)
		},
		Focus: func(ev *input.FocusEvent) bool {
			if ctx.TextInput != nil {
				client := input.TextInputClientOf(e)
				if ev.Kind == input.FocusIn {
					ctx.TextInput.Focus(client, textinput.InputNumber)
				} else {
					ctx.TextInput.Blur(client)
				}
			}
			w.MarkDirty()
			return true
		},
		Pointer: func(ev *input.PointerEvent) bool {
			if w.Disabled || !ev.Down() {
				return false
			}
			if ctx.Focus != nil && w.focus != nil {
				ctx.Focus.Focus(w.focus)
			}
			return true
		},
	}
	w.attach(ctx, box, h, !w.Disabled)
	return box
}

// displayText 显示文本：Precision>=0 按固定小数位四舍五入，否则 fmtFloat。
func (w *InputNumber) displayText() string {
	if w.Precision >= 0 {
		return strconv.FormatFloat(float64(w.Value), 'f', w.Precision, 32)
	}
	return fmtFloat(w.Value)
}

// fmtFloat 数字文本（整数不带小数点）。
func fmtFloat(v float32) string {
	if v == float32(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(float64(v), 'f', -1, 32)
}
