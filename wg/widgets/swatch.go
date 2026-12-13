package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// ColorSwatch 是圆形颜色样本按钮（主题预设色板/chip 用）。
//
// 视觉 = 圆形实色块 + 描边：选中时描边用正文色加粗（antd 预设色板的
// 选中勾选环的等价表达），未选中用常规边框色。
type ColorSwatch struct {
	controlBase
	Color    geom.Color
	Size     float32 // 直径，<=0 用 20
	Selected bool
	OnClick  func()
	// Label 是诊断/审计标签，空则 "color-swatch"。
	Label string
}

// Build 实现 ui.Widget。
func (s *ColorSwatch) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(s)
	th := ctx.ThemeOr()
	size := s.Size
	if size <= 0 {
		size = 20
	}
	border := scene.Stroke(th.Color.Border, 1)
	if s.Selected {
		border = scene.Stroke(th.Color.Text, 2)
	}
	n := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(s.Color),
		Border: border,
		Radius: th.Radius.Pill,
	})
	n.SetSize2(size, size)
	label := s.Label
	if label == "" {
		label = "color-swatch"
	}
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer})
	owner := s
	h := s.tapHandler(ctx, false, func() {
		owner.MarkDirty()
		if owner.OnClick != nil {
			owner.OnClick()
		}
	})
	s.attach(ctx, n, h, false)
	return n
}
