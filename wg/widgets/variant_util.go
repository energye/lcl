package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// variantBoxStyle 折算控件触发框在 antd variant 下的底色/边框/圆角/下划线。
type variantBoxStyle struct {
	Fill         geom.Color
	Border       geom.Color
	BorderW      float32
	Radius       float32
	Underline    bool
	UnderlineCol geom.Color
}

func widgetEffSize(s *ui.Size) ui.Size {
	if s == nil {
		return ui.SizeMedium
	}
	return *s
}

func variantBoxFor(th *theme.Data, v InputVariant, disabled, hover, focused bool) variantBoxStyle {
	c := th.Color
	base := variantBoxStyle{Fill: c.Surface, Border: c.Border, BorderW: 1, Radius: th.Radius.Base}
	if disabled {
		base.Fill = c.SurfaceDisabled
		switch v {
		case InputFilled:
			base.BorderW = 0
		case InputBorderless:
			base.BorderW, base.Fill = 0, geom.Color{}
		case InputUnderlined:
			base.BorderW, base.Radius, base.Underline = 0, 0, true
			base.UnderlineCol = c.Border
			base.Fill = c.SurfaceDisabled
		}
		return base
	}
	switch v {
	case InputFilled:
		base.Fill = c.SurfaceSunken
		if hover {
			base.Fill = c.SurfaceActive
		}
		if focused {
			base.Fill = c.Surface
		}
		base.BorderW = 0
	case InputBorderless:
		base.Fill = geom.Color{}
		base.BorderW = 0
		base.Radius = 0
	case InputUnderlined:
		base.Fill = c.Surface
		base.BorderW = 0
		base.Radius = 0
		base.Underline = true
		base.UnderlineCol = c.Border
		if hover {
			base.UnderlineCol = c.PrimaryHover
		}
		if focused {
			base.UnderlineCol = c.Primary
		}
	default:
		if focused {
			base.Border = c.Primary
		} else if hover {
			base.Border = c.PrimaryHover
		}
	}
	return base
}

// applyFormStatusStyle 把 Form 校验态（error/warning）落到触发框样式：
// antd 各输入类控件读取 FormItemInputContext.status 改边框（outlined/filled
// 描边或 underlined 下划线）；success/无状态保持默认。
func applyFormStatusStyle(th *theme.Data, vb *variantBoxStyle, st InputStatus, hover bool) {
	if vb == nil || th == nil {
		return
	}
	var col, hoverCol geom.Color
	switch st {
	case InputStatusError:
		col, hoverCol = th.Color.Danger, th.Color.DangerHover
	case InputStatusWarning:
		col, hoverCol = th.Color.Warning, th.Color.WarningHover
	default:
		return
	}
	if vb.Underline {
		vb.UnderlineCol = col
		if hover {
			vb.UnderlineCol = hoverCol
		}
		return
	}
	if vb.BorderW > 0 {
		vb.Border = col
		if hover {
			vb.Border = hoverCol
		}
	}
}

func (s variantBoxStyle) boxSpec() scene.BoxSpec {
	spec := scene.BoxSpec{Fill: scene.Solid(s.Fill), Radius: s.Radius}
	if s.BorderW > 0 {
		spec.Border = scene.Stroke(s.Border, s.BorderW)
	}
	return spec
}

// statusIconColor 返回选择器后缀图标的 antd 状态色（error/warning 跟随状态，
// 其余（含 success）保持默认弱化色）。
func statusIconColor(th *theme.Data, st InputStatus) geom.Color {
	if th == nil {
		return geom.Color{}
	}
	switch st {
	case InputStatusError:
		return th.Color.Danger
	case InputStatusWarning:
		return th.Color.Warning
	}
	return th.Color.TextPlaceholder
}

// addUnderline 在 variant=underlined 的触发框底部追加 1px 下划线。
func addVariantUnderline(n *scene.Node, w, h float32, col geom.Color) {
	if n == nil || col == (geom.Color{}) {
		return
	}
	ln := scene.Box(scene.BoxSpec{Fill: scene.Solid(col)}).SetSize2(w, 1)
	ln.SetPositionKeepSize(true)
	ln.SetStackPosition(geom.Pt(0, h-1))
	n.Add(ln)
}

// formVariantBox 统一输入类控件的形态/校验态样式入口（antd variant + Form
// status）：禁用态保持禁用样式（antd 状态选择器带 :not(disabled)）。
func formVariantBox(th *theme.Data, v InputVariant, disabled, hover, focused bool, st InputStatus) variantBoxStyle {
	vb := variantBoxFor(th, v, disabled, hover, focused)
	if !disabled {
		applyFormStatusStyle(th, &vb, st, hover)
	}
	return vb
}

// formTriggerBox 构建输入类触发框底板：统一形态/状态/underlined 底线/展开光晕。
// focused 表示开态（面板展开）；openRing 为 outlined 的 2px 主色光晕。
func formTriggerBox(th *theme.Data, v InputVariant, disabled, hover, open bool, st InputStatus, w, h float32) (variantBoxStyle, *scene.Node) {
	vb := formVariantBox(th, v, disabled, hover, open, st)
	spec := vb.boxSpec()
	if open && !disabled && v == InputOutlined {
		spec.Shadow = &scene.ShadowSpec{Spread: 2, Color: th.Color.ControlOutline}
	}
	n := scene.Box(spec).SetSize2(w, h)
	if vb.Underline {
		addVariantUnderline(n, w, h, vb.UnderlineCol)
	}
	return vb, n
}

// addClearButton 在触发框后缀区放置灰色实心圆 × 清空钮（antd allowClear），
// 命中区吃点击并回调清空。返回节点便于调用方记录/切换可见性。
func addClearButton(ctx *ui.BuildContext, parent *scene.Node, th *theme.Data, size, x, y float32, hitLabel, key string, onClear func()) *scene.Node {
	if parent == nil || onClear == nil {
		return nil
	}
	clear := dpCloseCircleIcon(th, size)
	clear.SetPositionKeepSize(true)
	clear.SetStackPosition(geom.Pt(x, y))
	clear.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorPointer})
	if key != "" {
		clear.SetKey(key)
	}
	if ctx != nil && ctx.Input != nil {
		ctx.Input.Set(clear, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			onClear()
			return true
		}})
	}
	parent.Add(clear)
	return clear
}
