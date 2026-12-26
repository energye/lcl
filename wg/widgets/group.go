package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// ── CheckboxGroup / RadioGroup（M8 对齐 antd）───────────────────────
//
// antd：<Checkbox.Group options value onChange> /
//
//	<Radio.Group options value onChange>
//
// 组持有选中状态并为每个选项缓存持久子控件实例（跨重建保状态）。

// CheckboxGroup 是复选框组。
type CheckboxGroup struct {
	ui.Base
	Options  []string
	Values   []string // 选中的选项
	Disabled bool
	OnChange func([]string)

	boxes       map[string]*Checkbox
	formChanged func()
}

// formNotifyChange 通知 Form 字段绑定值已变更（内部钩子）。
func (g *CheckboxGroup) formNotifyChange() {
	if g != nil && g.formChanged != nil {
		g.formChanged()
	}
}

func (g *CheckboxGroup) setFormChangeHook(fn func()) {
	if g != nil {
		g.formChanged = fn
	}
}

func (g *CheckboxGroup) has(v string) bool {
	for _, s := range g.Values {
		if s == v {
			return true
		}
	}
	return false
}

func (g *CheckboxGroup) toggle(v string, on bool) {
	out := make([]string, 0, len(g.Values)+1)
	for _, s := range g.Values {
		if s != v {
			out = append(out, s)
		}
	}
	if on {
		out = append(out, v)
	}
	// 官方 Group.onChange：先过滤已注册值（本组 options），再按 options
	// 顺序排序——回调顺序与勾选先后无关。
	ordered := make([]string, 0, len(out))
	for _, opt := range g.Options {
		for _, s := range out {
			if s == opt {
				ordered = append(ordered, s)
				break
			}
		}
	}
	g.Values = ordered
	if g.OnChange != nil {
		g.OnChange(ordered)
	}
	g.formNotifyChange()
}

// Build 实现 ui.Widget。
//
// 官方 group：inline-flex + flex-wrap + column-gap 8（无 row-gap）；每个
// 子项是带 label 的 Checkbox（行尾 8 内距由 Checkbox 自带）。
func (g *CheckboxGroup) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(g)
	th := ctx.ThemeOr()
	if g.boxes == nil {
		g.boxes = map[string]*Checkbox{}
	}
	row := scene.Wrap(scene.Horizontal, th.Space.MD, 0).SetCrossAlign(scene.CrossCenter)
	for _, opt := range g.Options {
		cb, ok := g.boxes[opt]
		if !ok {
			cb = NewCheckbox(opt, g.has(opt))
			g.boxes[opt] = cb
			checked := opt
			cb.OnChange = func(on bool) { g.toggle(checked, on) }
		}
		cb.Label = opt
		// 受控同步：官方 Group 以 value 驱动子项 checked；每次 Build 从
		// Values 回写，外部改 Values（如全选）才能反映到子项。子项是独立
		// 槽位，属性变化需标脏才会重建。
		want := g.has(opt)
		if cb.Checked != want || cb.Disabled != g.Disabled {
			cb.Checked, cb.Disabled = want, g.Disabled
			cb.MarkDirty()
		}
		row.Add(ctx.Build(cb))
	}
	return row
}

// RadioGroup 是单选组（互斥由组管理）。
// RadioOptionType 是选项呈现形态（antd optionType）。
type RadioOptionType uint8

const (
	// RadioOptionDefault 默认（圆点+文字）。
	RadioOptionDefault RadioOptionType = iota
	// RadioOptionButton 按钮组（antd optionType="button"）：相连方框、
	// 选中主色实底白字。
	RadioOptionButton
)

type RadioGroup struct {
	controlBase
	Options  []string
	Value    string
	Disabled bool
	// OptionType 选项形态（默认圆点组）。
	OptionType RadioOptionType
	OnChange   func(string)

	radios   map[string]*Radio
	btnWaves map[string]*waveState
}

// btnWave 返回按钮组选项的波纹状态（跨 Build 持久）。
func (g *RadioGroup) btnWave(opt string) *waveState {
	if g.btnWaves == nil {
		g.btnWaves = map[string]*waveState{}
	}
	w, ok := g.btnWaves[opt]
	if !ok {
		w = &waveState{}
		g.btnWaves[opt] = w
	}
	return w
}

// Build 实现 ui.Widget。
func (g *RadioGroup) Build(ctx *ui.BuildContext) *scene.Node {
	if g.OptionType == RadioOptionButton {
		return g.buildButtons(ctx)
	}
	if g.radios == nil {
		g.radios = map[string]*Radio{}
	}
	row := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	for _, opt := range g.Options {
		r, ok := g.radios[opt]
		if !ok {
			r = NewRadio(opt, g.Value == opt)
			g.radios[opt] = r
			choice := opt
			r.OnChange = func(bool) {
				g.Value = choice
				for k, rr := range g.radios {
					rr.Checked = k == choice
					rr.MarkDirty()
				}
				if g.OnChange != nil {
					g.OnChange(choice)
				}
				g.formNotifyChange()
			}
		}
		want := g.Value == opt
		if r.Label != opt || r.Checked != want || r.Disabled != g.Disabled {
			r.Label = opt
			r.Checked = want
			r.Disabled = g.Disabled
			// 子槽位按同实例缓存 Build：不标脏则外部 disabled/受控 value
			// 变化不落到子项（禁用表单里 RadioGroup 子项仍可点/未变灰）。
			r.MarkDirty()
		}
		row.Add(ctx.Build(r))
	}
	return row
}

// buildButtons 构建按钮组形态（antd optionType="button"）：相连方框
// （负 margin 抵消双边框）、选中主色实底白字。整框可点（HitOpaque+
// 手势按索引分流——Tag 轮结论复用）。
func (g *RadioGroup) BuildButtons(ctx *ui.BuildContext) *scene.Node { return g.buildButtons(ctx) }

func (g *RadioGroup) buildButtons(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	row := scene.Flex(scene.Horizontal, 0)
	for i, opt := range g.Options {
		selected := g.Value == opt
		fill := th.Color.Surface
		fg := th.Color.Text
		if selected {
			fill, fg = th.Color.Primary, th.Color.OnPrimary
		} else if i > 0 {
			// 相邻框左边框去重（相连成组）。
			_ = i
		}
		font := ui.FontOf(th, th.Font.SizeBase)
		layout := text.LayoutText(opt, font, text.Options{})
		w := layout.Size.W + th.Space.MD*2
		h := ui.MetricsFor(th, ui.SizeMedium).Height
		n := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(fill),
			Border: scene.Stroke(th.Color.Border, 1),
		}).SetSize2(w, h)
		t := scene.Text(scene.TextSpec{Src: opt, Layout: layout, Color: fg})
		t.SetMargin(geom.InLTRB((w-layout.Size.W)/2, (h-layout.Size.H)/2, 0, 0))
		n.Add(t)
		anchor := opt // 锚=选项文本（可定位）
		_ = anchor
		n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "radio-button", Cursor: scene.CursorPointer})
		// Wave 波纹（antd Radio.Button：wave-quick 0.3s；颜色 = 选中主色 /
		// 未选边框灰）。
		wcol := th.Color.Border
		if selected {
			wcol = th.Color.Primary
		}
		if wn, _ := g.btnWave(opt).build(ctx, g, g.MarkDirty, geom.Sz(w, h), 0, 0, wcol); wn != nil {
			n.Add(wn)
		}
		if ctx.Input != nil {
			choice := opt
			g2 := &ui.GestureDetector{OnTap: func(geom.Point) {
				if g.Disabled {
					return
				}
				// antd：点击已选中项不改变状态，但波纹照常出现。
				if g.btnWave(choice).press(th, true) {
					g.MarkDirty()
				}
				if g.Value == choice {
					return
				}
				g.Value = choice
				g.MarkDirty() // controlBase 标准重建链（InvalidateRoot 注入）
				if g.OnChange != nil {
					g.OnChange(choice)
				}
				g.formNotifyChange()
			}}
			ctx.Input.Set(n, g2.Handler())
			g.attach(ctx, n, g2.Handler(), false)
			n.SetKey(g.instanceKey() + "|radio-btn|" + opt)
		}
		row.Add(n)
	}
	return row
}
