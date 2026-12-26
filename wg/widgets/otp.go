package widgets

import (
	"math"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// OTP 是一次性验证码输入（antd Input.OTP）：Length 个固定方框按位存储，
// 支持点击定位、键入/粘贴、退格/Delete、方向键移动、受控 Value；空格显示
// 光标、非空活动格显示选中高亮。onChange/Value 按官方语义仅在全部格子有值
// 且相对上一状态发生变化时提交完整串。
type OTP struct {
	controlBase
	Value    string
	Length   int
	Width    float32 // 0 = 按 Length 计算（46×n + 8×(n-1)，medium）
	Size     *ui.Size
	Status   InputStatus
	Variant  InputVariant
	Disabled bool
	HitLabel string
	OnChange func(string)

	cells        []string
	active       int
	inited       bool
	lastValue    string
	valueEpoch   uint64
	syncedEpoch  uint64
	focusByClick bool
}

// SetValue 程序化设置受控值并重置格子状态（Form/Reset 同值回填也生效）。
func (o *OTP) SetValue(v string) {
	o.Value = v
	o.valueEpoch++
	o.MarkDirty()
}

func (o *OTP) effLength() int {
	if o.Length <= 0 {
		return 6
	}
	return o.Length
}

func (o *OTP) syncCells(length int) {
	need := !o.inited || o.Value != o.lastValue || o.valueEpoch != o.syncedEpoch
	if o.cells == nil || len(o.cells) != length {
		need = true
	}
	if !need {
		return
	}
	if len(o.cells) != length {
		o.cells = make([]string, length)
	} else {
		for i := range o.cells {
			o.cells[i] = ""
		}
	}
	for i, r := range []rune(o.Value) {
		if i >= length {
			break
		}
		o.cells[i] = string(r)
	}
	o.lastValue = o.Value
	o.syncedEpoch = o.valueEpoch
	o.inited = true
}

// firstEmptyBefore 返回 active 之前第一个空格下标（无则 -1）。
func (o *OTP) firstEmptyBefore(limit int) int {
	if limit > len(o.cells) {
		limit = len(o.cells)
	}
	for i := 0; i < limit; i++ {
		if o.cells[i] == "" {
			return i
		}
	}
	return -1
}

// emitIfFull 全部格子非空且相对 prev 变化时提交完整串（官方 OTP 语义）。
func (o *OTP) emitIfFull(prev string) {
	var sb strings.Builder
	for _, c := range o.cells {
		if c == "" {
			return
		}
		sb.WriteString(c)
	}
	joined := sb.String()
	if joined == prev {
		return
	}
	o.Value = joined
	o.lastValue = joined
	if o.OnChange != nil {
		o.OnChange(joined)
	}
	o.formNotifyChange()
}

func (o *OTP) insertText(s string) {
	rs := []rune(s)
	if len(rs) == 0 {
		return
	}
	prev := strings.Join(o.cells, "")
	length := len(o.cells)
	if len(rs) == 1 {
		o.cells[o.active] = string(rs[0])
	} else {
		// 多字符（粘贴/多字节输入）：按官方语义从当前格起覆盖后续格。
		next := make([]string, length)
		copy(next, o.cells[:o.active])
		for i, r := range rs {
			if o.active+i >= length {
				break
			}
			next[o.active+i] = string(r)
		}
		o.cells = next
	}
	nextActive := o.active + len(rs)
	if nextActive >= length {
		nextActive = length - 1
	}
	if nextActive != o.active && o.cells[o.active] != "" {
		o.active = nextActive
	}
	o.emitIfFull(prev)
	o.MarkDirty()
}

// Build 实现 ui.Widget。
func (o *OTP) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	length := o.effLength()
	o.syncCells(length)
	if o.active < 0 {
		o.active = 0
	}
	if o.active >= length {
		o.active = length - 1
	}

	m := ui.MetricsFor(th, widgetEffSize(o.Size))
	height := m.Height
	boxW := float32(math.Round(float64(height) * 1.4375))
	if boxW < 20 {
		boxW = 20
	}
	const gap = float32(8)
	totalW := float32(length)*boxW + float32(length-1)*gap
	width := o.Width
	if width <= 0 {
		width = totalW
	}
	focused := o.focus != nil && o.focus.Focused()
	font := ui.FontOf(th, m.Font)
	vb := formVariantBox(th, o.Variant, o.Disabled, false, false, o.Status)
	baseSpec := vb.boxSpec()
	textColor := th.Color.Text
	if o.Disabled {
		textColor = th.Color.TextDisabled
	}

	root := scene.Stack()
	root.SetSize2(width, height)
	for i := 0; i < length; i++ {
		bx := float32(i) * (boxW + gap)
		spec := baseSpec
		activeCell := focused && i == o.active && !o.Disabled
		if activeCell {
			if !vb.Underline && vb.BorderW > 0 {
				spec.Border = scene.Stroke(th.Color.Primary, vb.BorderW)
			}
			if o.Variant == InputOutlined {
				spec.Shadow = &scene.ShadowSpec{Dx: 0, Dy: 0, Spread: 2, Color: geom.RGBAa(22, 119, 255, 26)}
			}
		}
		box := scene.Box(spec).SetSize2(boxW, height)
		if vb.Underline {
			uc := vb.UnderlineCol
			if activeCell {
				uc = th.Color.Primary
			}
			box.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(uc)}).SetSize2(boxW, 1).SetPositionKeepSize(true).SetStackPosition(geom.Pt(0, height-1)))
		}
		box.SetPositionKeepSize(true).SetStackPosition(geom.Pt(bx, 0))
		if c := o.cells[i]; c != "" {
			lay := text.LayoutText(c, font, text.Options{})
			// 有焦点且非空活动格：选中高亮显示（antd 输入框聚焦选中文本语义）。
			if activeCell {
				sw := lay.Size.W + 6
				sb := scene.Box(scene.BoxSpec{
					Fill:   scene.Solid(th.Color.Primary.WithAlpha(0x40)),
					Radius: th.Radius.SM,
				}).SetSize2(sw, lay.Size.H)
				sb.SetPositionKeepSize(true)
				sb.SetStackPosition(geom.Pt((boxW-sw)/2, (height-lay.Size.H)/2))
				sb.SetHit(scene.HitSpec{Label: "otp-selection"})
				box.Add(sb)
			}
			tn := scene.Text(scene.TextSpec{Src: c, Layout: lay, Color: textColor, LayoutFont: font})
			tn.SetPositionKeepSize(true)
			tn.SetStackPosition(geom.Pt((boxW-lay.Size.W)/2, (height-lay.Size.H)/2))
			box.Add(tn)
		}
		root.Add(box)
	}
	// 光标只在聚焦且当前活动格为空时显示；非空活动格显示选中高亮（见上）。
	if focused && !o.Disabled && o.cells[o.active] == "" {
		lineH := text.Measure("Ag", font).H
		cx := float32(o.active)*(boxW+gap) + boxW/2 - 1
		caret := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Text)}).SetSize2(2, lineH)
		caret.SetPositionKeepSize(true)
		caret.SetStackPosition(geom.Pt(cx, (height-lineH)/2))
		caret.SetHit(scene.HitSpec{Label: "otp-caret"})
		root.Add(caret)
	}
	hitLabel := o.HitLabel
	if hitLabel == "" {
		hitLabel = "input-otp"
	}
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorText, Disabled: o.Disabled})

	h := input.Handler{
		Enter: func(*input.PointerEvent) {
			if !o.hover {
				o.hover = true
				o.MarkDirty()
			}
		},
		Leave: func(*input.PointerEvent) {
			if o.hover {
				o.hover = false
				o.MarkDirty()
			}
		},
		Key: func(ev *input.KeyEvent) bool {
			if o.Disabled || ev.Kind == input.KeyUp {
				return false
			}
			if ev.Code == input.CodeTab {
				if ctx.Focus != nil {
					ctx.Focus.HandleKey(ev)
				}
				return true
			}
			if ev.Text != "" {
				o.insertText(ev.Text)
				return true
			}
			switch ev.Code {
			case input.CodeBackspace:
				if o.cells[o.active] != "" {
					o.cells[o.active] = ""
				} else if o.active > 0 {
					o.active--
				}
				o.MarkDirty()
				return true
			case input.CodeDelete:
				if o.cells[o.active] != "" {
					o.cells[o.active] = ""
					o.MarkDirty()
				}
				return true
			case input.CodeLeft:
				if o.active > 0 {
					o.active--
					o.MarkDirty()
				}
				return true
			case input.CodeRight:
				if o.active < length-1 {
					o.active++
					o.MarkDirty()
				}
				return true
			}
			return ctx.Focus != nil && ctx.Focus.HandleKey(ev)
		},
		Focus: func(ev *input.FocusEvent) bool {
			if ev.Kind == input.FocusIn {
				if !o.focusByClick {
					o.active = 0
				}
				if j := o.firstEmptyBefore(o.active); j >= 0 {
					o.active = j
				}
			}
			o.MarkDirty()
			return true
		},
		Pointer: func(ev *input.PointerEvent) bool {
			if o.Disabled || !ev.Down() {
				return false
			}
			idx := int(ev.Pos.X / (boxW + gap))
			if idx < 0 {
				idx = 0
			}
			if idx >= length {
				idx = length - 1
			}
			if j := o.firstEmptyBefore(idx); j >= 0 {
				idx = j
			}
			o.active = idx
			if ctx.Focus != nil && o.focus != nil {
				o.focusByClick = true
				ctx.Focus.Focus(o.focus)
				o.focusByClick = false
			}
			o.MarkDirty()
			return true
		},
	}
	o.attach(ctx, root, h, !o.Disabled)
	return root
}
