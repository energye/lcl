package widgets

import (
	"fmt"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Input（M8 对齐 antd v5）─────────────────────────────────────────
//
// antd：<Input variant="outlined|filled|borderless" status="error|warning"
//
//	size prefix suffix addonBefore addonAfter count allowClear>
//
// 视觉对齐：outlined 边框 #D9D9D9、hover/focus 转主色 + 主色光晕；
// filled 灰底无边框；borderless 纯文本；status 用 error/warning 边框色；
// 控件高 24/32/40；禁用底 #FAFAFA、文字 #BFBFBF。
// antd 语义：status 仅改边框色，不绘制状态图标；反馈图标仅由 Form.Item
// hasFeedback 提供。未实现（如实标注）：textarea 的 showCount 行。

// InputVariant 是输入框形态（antd Input.variant）。
type InputVariant uint8

const (
	// InputOutlined 默认描边形态。
	InputOutlined InputVariant = iota
	// InputFilled 灰底形态。
	InputFilled
	// InputBorderless 无边框形态。
	InputBorderless
	// InputUnderlined 仅下边框形态（antd variant="underlined"）。
	InputUnderlined
)

// InputStatus 是校验状态（antd Input.status）。
type InputStatus uint8

const (
	// StatusOK 常态。
	StatusOK InputStatus = iota
	// InputStatusError 错误（红边）。
	InputStatusError
	// InputStatusWarning 警告（黄边）。
	InputStatusWarning
)

// Input 是单行/多行文本输入框。
//
// 编辑状态放在 input.TextEditor（可跨 Build 存活），控件只负责呈现与
// 把 Key/Focus/IME 接到正确的模型上。重建时不会丢光标、选区、撤销栈。
type Input struct {
	controlBase
	Placeholder string
	Value       string
	Multiline   bool
	// Password 启用密码语义：掩码显示 + 平台后端禁用 IME（InputPassword）。
	Password bool
	// VisibilityToggle 密码框显示眼睛图标切换明/暗文（antd Input.Password
	// visibilityToggle；Password=false 时忽略）。切明仍保持密码输入语义
	// （IME 保持禁用），与"仅视图显隐"对齐。
	VisibilityToggle bool
	// ReadOnly 只读：可聚焦/选择/复制/全选，不可编辑；不拉起 IME。
	ReadOnly bool
	// Type 显式输入语义（InputSearch/InputNumber/InputURL/InputEmail/
	// InputTelephone），零值按 Password/Multiline 推导。
	Type        textinput.InputType
	Disabled    bool
	Variant     InputVariant
	Status      InputStatus
	Size        ui.Size
	Prefix      ui.Widget // 框内左侧
	Suffix      ui.Widget // 框内右侧（allowClear 时清除图标在其后）
	AllowClear  bool
	AddonBefore ui.Widget // 框外左侧灰块
	AddonAfter  ui.Widget // 框外右侧灰块
	Count       bool      // 右下角显示字数
	Width       float32
	Height      float32
	// HitLabel 自定义命中标签（空 = "input"）。嵌入复合组件（如分页跳页框）
	// 时设成非交互标签，避免被自动化审计当独立输入框枚举。
	HitLabel string
	MaxLines int
	// AutoSize 多行高度随内容自适应（antd TextArea autoSize）：按换行+
	// 自动折行计行，高度 = 行数 × 行高 + 上下内边距。
	AutoSize bool
	// AutoMinRows/AutoMaxRows 行数范围（antd autoSize.minRows/maxRows）：
	// 0 = 不限。超过 AutoMaxRows 高度封顶，内容裁切。
	AutoMinRows int
	AutoMaxRows int
	OnChanged   func(string)
	OnSubmit    func(string)
	// OnKey 嵌入组件的外置键钩子（Mentions 键盘上下选等）：Key 链最前
	// 调用，返回 true 消费（不落编辑模型）；nil 跳过。
	OnKey func(*input.KeyEvent) bool
	// OnPointerDown 外置点击观察钩子（AutoComplete 点击开层等）：输入框
	// 本体左键按下时调用，非消费；禁用/右键不触发。
	OnPointerDown func()
	// OnClear 清除图标回调（在 OnChanged("") 之前调用）：AutoComplete
	// 用 OnClear 与「删到空」区分（antd onClear 语义）。
	OnClear func()

	editor *input.TextEditor
	keys   *input.TextKeyHandler
	// dragSel 表示正在拖选（PointerDown 到 Up/Cancel 之间，捕获路径持续
	// 送 Move 扩展选择焦点）。
	dragSel bool

	// 呈现缓存：编辑时只更新 Text 节点与光标节点（SetText/SetStackPosition），
	// **不整页重建**——每次按键全树 Build 是输入延迟/连发卡顿的主因。
	textNode  *scene.Node
	caretNode *scene.Node
	// countNode 是右下角字数行（单行原地刷新时一并更新）。
	countNode  *scene.Node
	countFont  text.Font
	countColor geom.Color
	countLH    float32
	countMaxW  float32
	refresh    func()
	// scrollX 是单行输入的横向滚动量（保证光标可见）。
	scrollX float32
	// passwordVisible 是密码框当前是否明文显示（视图态，不进模型）。
	passwordVisible bool
	// menu 是右键上下文菜单（跨重建持有）。
	menu textContextMenu
}

// NewInput 创建输入框。
func NewInput(placeholder string) *Input {
	return &Input{Placeholder: placeholder, Width: 200, Height: ui.MetricsFor(nil, ui.SizeMedium).Height}
}

// Editor 返回编辑模型（诊断/测试用）。
func (w *Input) Editor() *input.TextEditor {
	w.ensureEditor()
	return w.editor
}

// inputType 返回给平台的输入类型。
func (w *Input) inputType() textinput.InputType {
	if w.Password {
		return textinput.InputPassword
	}
	if w.Multiline {
		return textinput.InputMultiline
	}
	if w.Type != 0 {
		return w.Type
	}
	return textinput.InputText
}

// displayText 是呈现文本：密码未明文时按 rune 数掩码（模型保留真实文本）。
func (w *Input) displayText(s string) string {
	if w.Password && !w.passwordVisible {
		return strings.Repeat("•", runeLen(s))
	}
	return s
}

// sceneTextClauses 把组合分段映射为场景 TextSpec 分段。
func sceneTextClauses(cs []input.CompClause) []scene.TextClause {
	if len(cs) == 0 {
		return nil
	}
	out := make([]scene.TextClause, 0, len(cs))
	for _, c := range cs {
		k := scene.TextClauseInput
		switch c.Kind {
		case input.CompClauseConverted:
			k = scene.TextClauseConverted
		case input.CompClauseTarget:
			k = scene.TextClauseTarget
		}
		out = append(out, scene.TextClause{Start: c.Range.Start, End: c.Range.End, Kind: k})
	}
	return out
}

// Composing 报告当前是否处于 IME 组合态（组合串未提交）。
// 供嵌入组件（Transfer 搜索过滤等）在组合期跳过昂贵重建——组合期每键
// 都触发全树重建是 IME 输入卡顿的根因。
func (w *Input) Composing() bool {
	if w.editor == nil {
		return false
	}
	return !w.editor.Value().Composing.IsEmpty()
}

// FocusNode 返回持久焦点节点（焦点管理/诊断用）。
func (w *Input) FocusNode() *input.FocusNode {
	if w.focus == nil {
		w.focus = input.NewFocusNode(true)
	}
	return w.focus
}

// focusFor 由组合控件（Cascader 多选+搜索触发框）在点击触发区时调用：
// 把焦点与文本输入会话绑到本输入框（与输入框自身 Pointer 路径同款，
// 含 IMETextInputClient 连接；否则点一次不能输入）。
func (w *Input) focusFor(ctx *ui.BuildContext) {
	if w.Disabled || w.ReadOnly {
		return
	}
	e := w.ensureEditor()
	if ctx == nil {
		return
	}
	if ctx.Focus != nil && w.focus != nil {
		ctx.Focus.Focus(w.focus)
	}
	if ctx.TextInput != nil {
		ctx.TextInput.Focus(input.TextInputClientOf(e), w.inputType())
	}
}

// CaretNode 返回当前插入符节点（诊断/测试用；未聚焦时为 nil）。
func (w *Input) CaretNode() *scene.Node { return w.caretNode }

func (w *Input) ensureEditor() *input.TextEditor {
	if w.editor == nil {
		w.editor = input.NewTextEditor(w.Multiline)
		w.keys = input.NewTextKeyHandler(w.editor)
	} else if w.editor.Multiline() != w.Multiline {
		// 单行 ↔ 多行是结构变化，换模型但保留文本。
		old := w.editor.Value().Text
		w.editor = input.NewTextEditor(w.Multiline)
		w.keys = input.NewTextKeyHandler(w.editor)
		w.editor.SetValue(input.EditingValue{Text: old, Selection: input.RangeAt(input.RuneLen(old))})
	}
	return w.editor
}

// variantBox 折算输入框形态/状态外观。filled 错误/警告沿用 antd 的 1px
// 状态描边语义（variantBoxFor 默认无描边，这里恢复描边宽度并着色）。
func (w *Input) variantBox(th *theme.Data, hover, focused bool) variantBoxStyle {
	vb := formVariantBox(th, w.Variant, w.Disabled, hover, focused, w.Status)
	if w.Variant == InputOutlined || w.Variant == InputFilled {
		vb.Radius = st2radius(w.Size, th)
	}
	if !w.Disabled && w.Variant == InputFilled {
		switch w.Status {
		case InputStatusError:
			vb.BorderW = 1
			vb.Border = th.Color.Danger
			if hover {
				vb.Border = th.Color.DangerHover
			}
		case InputStatusWarning:
			vb.BorderW = 1
			vb.Border = th.Color.Warning
			if hover {
				vb.Border = th.Color.WarningHover
			}
		}
	}
	return vb
}

// hostInputProps 是宿主组件（AutoComplete/Mentions）转发给内嵌 Input 的属性。
type hostInputProps struct {
	width           float32
	height          float32
	placeholder     string
	keepPlaceholder bool // true：空 placeholder 不覆盖（保留构造默认占位）
	disabled        bool
	allowClear      bool
	hitLabel        string
	size            ui.Size
	variant         InputVariant
	status          InputStatus
	fbIcon          string
	fbColor         geom.Color
	fbSpin          bool
}

// syncHostProps 把宿主属性同步到内嵌 Input，返回是否有变化（调用方据此标脏
// 子槽位：同实例复用时槽位命中缓存不重建）。
func (w *Input) syncHostProps(p hostInputProps) bool {
	changed := false
	set := func(diff bool, apply func()) {
		if diff {
			apply()
			changed = true
		}
	}
	set(w.Width != p.width, func() { w.Width = p.width })
	set(w.Height != p.height, func() { w.Height = p.height })
	if !p.keepPlaceholder || p.placeholder != "" {
		set(w.Placeholder != p.placeholder, func() { w.Placeholder = p.placeholder })
	}
	set(w.Disabled != p.disabled, func() { w.Disabled = p.disabled })
	set(w.AllowClear != p.allowClear, func() { w.AllowClear = p.allowClear })
	set(w.HitLabel != p.hitLabel, func() { w.HitLabel = p.hitLabel })
	set(w.Size != p.size, func() { w.Size = p.size })
	set(w.Variant != p.variant, func() { w.Variant = p.variant })
	set(w.Status != p.status, func() { w.Status = p.status })
	set(w.formFeedbackIcon != p.fbIcon || w.formFeedbackColor != p.fbColor || w.formFeedbackSpin != p.fbSpin,
		func() { w.setFormFeedback(p.fbIcon, p.fbColor, p.fbSpin) })
	return changed
}

// Build 实现 ui.Widget。
func (w *Input) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	e := w.ensureEditor()
	e.ReadOnly = w.ReadOnly
	// 本帧结束前 refresh 不可指向旧节点（重建会替换整棵树）。
	w.refresh = nil
	w.textNode, w.caretNode, w.countNode = nil, nil, nil
	if w.Value != e.Value().Text {
		// 受控值同步走程序回填：不得复用上一帧的 OnChanged 触发用户回调
		// 与 Form 校验（否则 ResetFields/SetFieldsValue 重建时会虚假校验）。
		e.OnChanged = nil
		v := input.EditingValue{Text: w.Value, Selection: input.RangeAt(input.RuneLen(w.Value))}
		e.SetValue(v)
	}
	lastText := e.Value().Text
	lastSel := e.Value().Selection
	e.OnChanged = func(v input.EditingValue) {
		textChanged := v.Text != lastText
		selChanged := v.Selection != lastSel
		lastText = v.Text
		lastSel = v.Selection
		w.Value = v.Text
		if textChanged {
			if w.OnChanged != nil {
				w.OnChanged(v.Text)
			}
			w.formNotifyChange()
		}
		// 单行（含 Count 行）：原地更新文本/光标/字数，不整页重建。
		if w.refresh != nil && !w.Multiline {
			w.refresh()
			return
		}
		if textChanged || selChanged {
			w.MarkDirty()
		}
	}
	e.OnAction = func(a input.Action) {
		if a == input.ActionDone && w.OnSubmit != nil {
			w.OnSubmit(w.Value)
		}
	}
	// 预留能力占位：桌面后端不读取整框矩形（候选定位走锚点→Session.SetCaret）。
	e.CursorRect = func(input.EditingValue) geom.Rect {
		return geom.RectXYWH(0, 0, w.Width, w.Height)
	}

	m := ui.MetricsFor(th, w.Size)
	height := w.Height
	if height <= 0 {
		height = m.Height
	}
	width := w.Width
	if width <= 0 {
		width = 200
	}
	focused := w.focus != nil && w.focus.Focused()
	hover := w.hover
	vb := w.variantBox(th, hover, focused)
	bg := vb.Fill

	// 前景/装饰色（antd Input prefix 继承文字/状态/禁用色；addon 同款）。
	prefixColor := th.Color.Text
	addonFg := th.Color.Text
	addonBorder := th.Color.Border
	addonBg := th.Color.SurfaceSunken
	if w.Disabled {
		prefixColor = th.Color.TextDisabled
		addonFg = th.Color.TextDisabled
		addonBg = th.Color.SurfaceDisabled
	} else if w.Status == InputStatusError {
		prefixColor = th.Color.Danger
		addonFg = th.Color.Danger
		addonBorder = th.Color.Danger
	} else if w.Status == InputStatusWarning {
		prefixColor = th.Color.Warning
		addonFg = th.Color.Warning
		addonBorder = th.Color.Warning
	}

	// 构建装饰节点（先构建以取得真实宽高；槽位包装布局前尺寸为 0，用
	// builtNodeSize 下钻）。prefix/suffix/addon 任意自定义控件都能按真实
	// 宽度让位，不再用 18px 常量导致 RMB 等宽前缀与文本重叠。
	var prefixNode *scene.Node
	var prefixW float32
	if w.Prefix != nil {
		prefixNode = ctx.Build(tintForeground(w.Prefix, prefixColor))
		if sz := builtNodeSize(prefixNode); sz.W > 0 {
			prefixW = sz.W
		} else {
			prefixW = 14
		}
	}
	var suffixNode *scene.Node
	var suffixW float32
	if w.Suffix != nil {
		suffixNode = ctx.Build(w.Suffix)
		if sz := builtNodeSize(suffixNode); sz.W > 0 {
			suffixW = sz.W
		} else {
			suffixW = 14
		}
	}
	showClear := w.AllowClear && w.Value != "" && !w.Disabled && !w.ReadOnly
	showPwd := w.Password && w.VisibilityToggle && !w.Disabled
	fbNode := w.formFeedbackNode(ctx)

	// addon 宽度从总宽扣除（Width 语义=含 addon 的整体宽；无 addon 时即框宽）。
	var abChild, aaChild *scene.Node
	abW, aaW := float32(0), float32(0)
	if w.AddonBefore != nil {
		abChild = ctx.Build(tintForeground(w.AddonBefore, addonFg))
		abW = addonBoxWidth(abChild)
	}
	if w.AddonAfter != nil {
		aaChild = ctx.Build(tintForeground(w.AddonAfter, addonFg))
		aaW = addonBoxWidth(aaChild)
	}
	boxW := width - abW - aaW
	if boxW < 24 {
		boxW = 24
	}

	// 后缀项自右向左排布（antd 顺序：feedback 最右，密码眼/清除钮在其左，
	// 自定义 suffix 最左；项间距 8，右内距 12）。
	const suffixRightInset = float32(12)
	const suffixGap = float32(8)
	suffixCount := 0
	suffixTotal := float32(0)
	if fbNode != nil {
		suffixCount++
		suffixTotal += 14
	}
	if showPwd {
		suffixCount++
		suffixTotal += 14
	}
	if showClear {
		suffixCount++
		suffixTotal += 12
	}
	if suffixNode != nil {
		suffixCount++
		suffixTotal += suffixW
	}
	if suffixCount > 1 {
		suffixTotal += float32(suffixCount-1) * suffixGap
	}
	textRight := boxW - 11
	if suffixCount > 0 {
		textRight = boxW - suffixRightInset - suffixTotal - 4
	}
	textX := float32(11)
	if prefixNode != nil {
		textX += prefixW + 4
	}
	innerW := textRight - textX
	if innerW < 24 {
		innerW = 24
	}
	// autosize 多行：按内容行数算高度（换行+自动折行）。行数钳制在
	// [AutoMinRows, AutoMaxRows]（0 不限）。先按行高与上下内边距估算。
	if w.Multiline && w.AutoSize {
		af := text.DefaultFont(m.Font)
		lineH := text.Measure("Ag", af).H
		lines := countLines(e.Value().Text, af, innerW)
		if w.AutoMinRows > 0 && lines < w.AutoMinRows {
			lines = w.AutoMinRows
		}
		if w.AutoMaxRows > 0 && lines > w.AutoMaxRows {
			lines = w.AutoMaxRows
		}
		if lines < 1 {
			lines = 1
		}
		// 上下内边距 ≈ (控件高 - 单行高)/2 的两倍；用 8px 近似 antd padding。
		height = float32(lines)*lineH + 16
	}
	spec := scene.BoxSpec{Fill: scene.Solid(bg), Radius: vb.Radius}
	if vb.BorderW > 0 && !vb.Underline {
		spec.Border = scene.Stroke(vb.Border, vb.BorderW)
	}
	if focused && w.Variant == InputOutlined && w.Status == StatusOK {
		// antd 焦点光晕 = `0 0 0 2px` 主色 10%：零模糊 + 2px spread 硬阴影。
		// 不能用模糊阴影近似——那会开滤镜层，组合期每键重卷积一遍离屏
		// （实测 ~1–1.5ms/键），且视觉上比 antd 更散。
		spec.Shadow = &scene.ShadowSpec{Dx: 0, Dy: 0, Spread: 2, Color: geom.RGBAa(22, 119, 255, 26)}
	}
	if w.Disabled {
		spec.Shadow = nil
	}
	n := scene.Box(spec).SetSize2(boxW, height)
	n.SetOpacity(1)
	if vb.Underline {
		addVariantUnderline(n, boxW, height, vb.UnderlineCol)
	}

	v := e.Value()
	src := w.displayText(v.Text)
	color := th.Color.Text
	if w.Disabled {
		color = th.Color.BorderStrong
	}
	if src == "" {
		src = w.Placeholder
		color = th.Color.TextPlaceholder // antd colorTextPlaceholder #BFBFBF
	}
	font := text.DefaultFont(m.Font)
	lineH := text.Measure("Ag", font).H
	caretIdx := int(e.FocusPosition())
	caretX := textWidth(w.displayText(v.Text), caretIdx, font)
	if !w.Multiline {
		// 单行横向滚动：保证光标在可视区内。
		if caretX-w.scrollX > innerW-2 {
			w.scrollX = caretX - (innerW - 2)
		}
		if caretX-w.scrollX < 0 {
			w.scrollX = 0
		}
		if w.scrollX < 0 {
			w.scrollX = 0
		}
	} else {
		w.scrollX = 0
	}
	// 单行始终单行省略（antd input 不换行；长 placeholder 折行会撑出框）。
	maxLines := w.MaxLines
	ellipsis := ""
	if !w.Multiline {
		maxLines = 1
		ellipsis = "…"
	} else if maxLines > 0 {
		ellipsis = "…"
	}
	layoutOpts := text.Options{MaxWidth: innerW, MaxLines: maxLines, Ellipsis: ellipsis}
	layout := text.LayoutText(src, font, layoutOpts)
	t := scene.Text(scene.TextSpec{
		Src: src, Layout: layout, Color: color,
		SelectionColor: th.Color.Primary.WithAlpha(0x40),
		SelStart:       v.Selection.Start, SelEnd: v.Selection.End,
		ComposingStart: v.Composing.Start, ComposingEnd: v.Composing.End,
		ComposingClauses: sceneTextClauses(v.ComposingClauses),
		// 重排元数据必须与本次排版一致：缺 LayoutFont 时场景会用零值字体
		// 重排（字号变大、基线偏移），真窗表现为"重建后文字右下偏移"。
		MaxWidth: innerW, MaxLines: maxLines, Ellipsis: ellipsis, LayoutFont: font, LayoutW: innerW,
	})
	if prefixNode != nil {
		ph := builtNodeSize(prefixNode).H
		prefixNode.SetPositionKeepSize(true)
		prefixNode.SetStackPosition(geom.Pt(11, (height-ph)/2))
		n.Add(prefixNode)
	}
	// 垂直位置：多行从顶部内边距排（antd textarea padding 4px；autosize
	// 沿用 8）；单行垂直居中。
	textY := (height - layout.Size.H) / 2
	if w.Multiline {
		textY = 5
		if w.AutoSize {
			textY = 8
		}
	}
	t.SetMargin(geom.InLTRB(textX-w.scrollX, textY, 0, 0))
	n.Add(t)

	// 后缀自右向左放置。
	right := boxW - suffixRightInset
	if fbNode != nil {
		fx := right - 14
		fbNode.SetStackPosition(geom.Pt(fx, (height-14)/2))
		n.Add(fbNode)
		right = fx - suffixGap
	}
	if showPwd {
		eyeX := right - 14
		iconName := "eye"
		if !w.passwordVisible {
			iconName = "eye-invisible"
		}
		eye := ctx.Build((&Icon{Name: iconName, Size: 14, Color: th.Color.TextFaint}))
		eye.SetPositionKeepSize(true)
		eye.SetStackPosition(geom.Pt(eyeX, (height-14)/2))
		eye.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "input-password-toggle", Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			ctx.Input.Set(eye, input.Handler{
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					w.passwordVisible = !w.passwordVisible
					w.MarkDirty()
					return true
				},
			})
		}
		n.Add(eye)
		right = eyeX - suffixGap
	}
	if showClear {
		clearX := right - 12
		clear := dpCloseCircleIcon(th, 12)
		clear.SetPositionKeepSize(true)
		clearY := (height - 12) / 2
		if w.Multiline {
			clearY = 8
		}
		clear.SetStackPosition(geom.Pt(clearX, clearY))
		// 清除图标自己吃点击：挂在同一 Box 上的独立命中区。
		clear.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "input-clear", Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			ctx.Input.Set(clear, input.Handler{
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					if w.OnClear != nil {
						w.OnClear()
					}
					// SetValue 已经驱动 OnChanged（编辑器变更回调）——这里
					// 不能再手动回调一次（旧实现重复触发两次）。
					e.SetValue(input.EditingValue{})
					w.Value = ""
					w.MarkDirty()
					// antd onClear：清除后焦点回到输入框。
					if ctx.Focus != nil && w.focus != nil {
						ctx.Focus.Focus(w.focus)
					}
					if ctx.TextInput != nil && !w.ReadOnly {
						ctx.TextInput.Focus(input.TextInputClientOf(e), w.inputType())
					}
					return true
				},
			})
		}
		n.Add(clear)
		right = clearX - suffixGap
	}
	if suffixNode != nil {
		sz := builtNodeSize(suffixNode)
		sx := right - suffixW
		suffixNode.SetPositionKeepSize(true)
		suffixNode.SetStackPosition(geom.Pt(sx, (height-sz.H)/2))
		n.Add(suffixNode)
	}
	hitLabel := w.HitLabel
	if hitLabel == "" {
		hitLabel = "input"
	}
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorText, Disabled: w.Disabled})

	// 光标（自绘）：聚焦时显示，位置由选区末端决定。
	caretY := (height - lineH) / 2
	if w.Multiline {
		caretY = 5
		if w.AutoSize {
			caretY = 8
		}
	}
	caretLocal := geom.RectXYWH(textX+caretX-w.scrollX, caretY, 2, lineH)
	w.textNode = t
	if focused {
		caret := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Text)}).SetSize2(2, lineH)
		// Stack 定位默认 keepSize=false（走 Tight 约束，会被拉伸成整框）；
		// 光标必须固定 2×行高。
		caret.SetPositionKeepSize(true)
		caret.SetStackPosition(caretLocal.Min)
		n.Add(caret)
		w.caretNode = caret
	}
	// IME 锚点：宿主布局后换算成客户区坐标（组合窗/候选窗定位）。
	// 以 w 作为 owner：页面上其它未聚焦输入框的 nil 上报不会清掉这里。
	if ctx.ReportIMECaret != nil {
		if focused && !w.ReadOnly {
			ctx.ReportIMECaret(w, n, caretLocal)
		} else {
			ctx.ReportIMECaret(w, nil, geom.Rect{})
		}
	}
	// 插入符闪烁交给宿主：按 530ms 切换可见性；编辑时重报会重置相位。
	if ctx.ReportCaret != nil {
		if focused {
			ctx.ReportCaret(w, w.caretNode)
		} else {
			ctx.ReportCaret(w, nil)
		}
	}

	// 原地刷新（单行）：编辑后只更新文本/光标/字数/锚点并请求一帧。
	// 这是"打字/连发不卡"的关键——全树 Build 每键一次在复杂页面上是几十 ms。
	if !w.Multiline {
		opts := text.Options{MaxWidth: innerW, MaxLines: maxLines, Ellipsis: ellipsis}
		req := ctx.RequestFrame
		w.refresh = func() {
			if w.textNode == nil {
				w.MarkDirty()
				return
			}
			vv := e.Value()
			src2, color2 := w.displayText(vv.Text), th.Color.Text
			if vv.Text == "" {
				src2, color2 = w.Placeholder, th.Color.TextPlaceholder
			}
			lay := text.LayoutText(src2, font, opts)
			// 只重绘不重排：父框尺寸固定，文本变宽/变窄不该触发整页布局。
			w.textNode.SetTextPaint(scene.TextSpec{
				Src: src2, Layout: lay, Color: color2,
				SelectionColor: th.Color.Primary.WithAlpha(0x40),
				SelStart:       vv.Selection.Start, SelEnd: vv.Selection.End,
				ComposingStart: vv.Composing.Start, ComposingEnd: vv.Composing.End,
				ComposingClauses: sceneTextClauses(vv.ComposingClauses),
				MaxWidth:         innerW, MaxLines: maxLines, Ellipsis: ellipsis,
				LayoutFont: font, LayoutW: innerW,
			})
			cx := textWidth(w.displayText(vv.Text), int(e.FocusPosition()), font)
			if cx-w.scrollX > innerW-2 {
				w.scrollX = cx - (innerW - 2)
			}
			if cx-w.scrollX < 0 {
				w.scrollX = 0
			}
			ins := geom.InLTRB(textX-w.scrollX, (height-lay.Size.H)/2, 0, 0)
			w.textNode.SetMarginPaint(ins)
			org := n.ContentOrigin()
			w.textNode.SetOffsetPaint(geom.Pt(org.X+ins.Left, org.Y+ins.Top))
			// 文本变短时旧字形要用框底色覆盖；标父框（连带子树）重绘。
			n.MarkNeedsPaint()
			loc := geom.RectXYWH(textX+cx-w.scrollX, (height-lineH)/2, 2, lineH)
			if w.caretNode != nil {
				w.caretNode.SetStackPositionPaint(loc.Min)
			}
			if ctx.ReportIMECaret != nil && !w.ReadOnly {
				ctx.ReportIMECaret(w, n, loc)
			}
			// 编辑/移动光标：恢复可见并重置闪烁相位。
			if ctx.ReportCaret != nil && w.caretNode != nil {
				ctx.ReportCaret(w, w.caretNode)
			}
			// 字数行原地更新：只换文本并标父级重绘（旧数字变短也要覆盖）。
			if w.countNode != nil {
				cnt := fmt.Sprintf("%d", runeLen(vv.Text))
				cl := text.LayoutText(cnt, w.countFont, text.Options{LineHeight: w.countLH})
				w.countNode.SetTextPaint(scene.TextSpec{
					Src: cnt, Layout: cl, Color: w.countColor, LayoutFont: w.countFont,
					MaxWidth: w.countMaxW, LayoutW: w.countMaxW,
				})
				if w.Multiline {
					w.countNode.SetStackPositionPaint(geom.Pt(width-cl.Size.W-1, height+2))
				}
				if p := w.countNode.Parent(); p != nil {
					p.MarkNeedsPaint()
				}
			}
			if req != nil {
				req()
			}
		}
	}

	// 选区交互只在"root==输入框本体"时启用（addon/count 下 ev.Pos 不是
	// 文本局部坐标；多行按行定位属 TextArea 项目）。
	selEnabled := !w.Multiline && w.AddonBefore == nil && w.AddonAfter == nil && !w.Count
	h := input.Handler{
		Enter: func(*input.PointerEvent) {
			// 幂等：无条件置 hover 并重建所属 Slot（防 Leave 丢失）。
			w.hover = true
			w.MarkDirty()
		},
		Leave: func(*input.PointerEvent) {
			w.hover = false
			w.MarkDirty()
		},
		Key: func(ev *input.KeyEvent) bool {
			if w.Disabled {
				return false
			}
			// 嵌入组件的外置键钩子（Mentions 键盘上下选等——面板打开时
			// 优先消费 ↑↓Enter；false 时落到编辑模型）。
			if w.OnKey != nil && w.OnKey(ev) {
				return true
			}
			if w.keys.Handle(ev) {
				// Tab 在编辑模型里是 ActionNext，但它不认识焦点管理器。
				// 组件必须显式转发，否则输入框里按 Tab 光标不动（最常见的"焦点陷阱"）。
				if ev.Code == input.CodeTab && ctx.Focus != nil {
					ctx.Focus.HandleKey(ev)
				}
				return true
			}
			return ctx.Focus != nil && ctx.Focus.HandleKey(ev)
		},
		Focus: func(ev *input.FocusEvent) bool {
			if ctx.TextInput != nil && !w.ReadOnly {
				client := input.TextInputClientOf(e)
				if ev.Kind == input.FocusIn {
					ctx.TextInput.Focus(client, w.inputType())
				} else {
					ctx.TextInput.Blur(client)
					ctx.TextInput.SetCaret(w, nil, geom.Rect{})
				}
			}
			w.MarkDirty() // 焦点框变化需要重绘
			return true
		},
		Pointer: func(ev *input.PointerEvent) bool {
			if w.Disabled {
				return false
			}
			// 拖选：按下后捕获路径会持续把 Move/Up 送到这里（Dispatcher 在
			// PointerDown 时自动捕获目标路径），x 换算后扩展选择焦点。
			switch ev.Kind {
			case input.PointerMove:
				if w.dragSel && selEnabled {
					lx := ev.Pos.X - textX + w.scrollX
					e.ExtendTo(int32(caretFromX(e.Value().Text, lx, font)))
					return true
				}
				return false
			case input.PointerUp, input.PointerCancel:
				if w.dragSel {
					w.dragSel = false
					return true
				}
				return false
			}
			if !ev.Down() {
				return false
			}
			right := ev.Buttons.Has(input.ButtonRight)
			if !right && w.OnPointerDown != nil {
				w.OnPointerDown()
			}
			// 点击定位光标/选择：仅当 root==输入框本体（无 addon/字数行）时
			// ev.Pos 才相对输入框。单击=落点；双击=选词；三击=选行；
			// 右键=落点（选区内保留选区，随后弹菜单）。
			if selEnabled {
				lx := ev.Pos.X - textX + w.scrollX
				pos := int32(caretFromX(e.Value().Text, lx, font))
				if right {
					selr := e.Selection()
					if selr.IsEmpty() || pos < selr.Start || pos > selr.End {
						e.SetSelection(input.RangeAt(pos))
					}
				} else {
					switch {
					case ev.ClickCount >= 3:
						e.SelectLineAt(pos)
					case ev.ClickCount == 2:
						e.SelectWordAt(pos)
					default:
						e.SetSelection(input.RangeAt(pos))
					}
				}
			}
			w.dragSel = selEnabled && !right
			if ctx.Focus != nil && w.focus != nil {
				ctx.Focus.Focus(w.focus)
			}
			// 首次点击即绑定文本编辑器（IME）：不能只靠 FocusIn 回调——
			// 真实窗里聚焦触发的重建与 FocusIn 时序存在错位，首次点击可能
			// 只聚焦未绑定编辑器，表现为"点一次不能输入、要再点一次"。
			if ctx.TextInput != nil && !w.ReadOnly {
				ctx.TextInput.Focus(input.TextInputClientOf(e), w.inputType())
			}
			if right {
				w.menu.Open(ctx, ev.PosRoot, textMenuItems(e, w.ReadOnly))
			}
			return true
		},
	}

	// 外层组合：addon 块 + 输入框 (+ count 行)。
	var root *scene.Node
	if abChild != nil || aaChild != nil {
		row := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossStretch)
		if abChild != nil {
			row.Add(addonBoxNode(ctx, abChild, height, addonBorder, addonBg))
		}
		row.Add(n)
		if aaChild != nil {
			row.Add(addonBoxNode(ctx, aaChild, height, addonBorder, addonBg))
		}
		root = row
	} else {
		root = n
	}
	if w.Count {
		cnt := fmt.Sprintf("%d", runeLen(e.Value().Text))
		cf := ui.FontOf(th, th.Font.SizeXS)
		cl := text.LayoutText(cnt, cf, text.Options{LineHeight: th.Font.LineHeight})
		if w.Multiline {
			// antd textarea showCount：字数贴右下方、绝对定位不占行高（位于
			// 表单 additional 区右侧；帮助文案在其下同一区）。
			stage := scene.Box(scene.BoxSpec{}).SetSize2(width, height)
			root.SetPositionKeepSize(true)
			stage.Add(root)
			cn := scene.Text(scene.TextSpec{
				Src: cnt, Layout: cl, Color: th.Color.TextFaint, LayoutFont: cf,
				MaxWidth: width, LayoutW: width,
			})
			cn.SetPositionKeepSize(true)
			cn.SetSize2(cl.Size.W, cl.Size.H)
			cn.SetStackPosition(geom.Pt(width-cl.Size.W-1, height+2))
			stage.Add(cn)
			root = stage
			w.countNode, w.countFont, w.countColor = cn, cf, th.Color.TextFaint
			w.countLH, w.countMaxW = th.Font.LineHeight, width
		} else {
			// MaxWidth 钉住自然宽度：否则文本节点会按父级可用宽度撑满，
			// 字数行随页面版心变宽（原地刷新时脏区跟着放大）。
			cn := scene.Text(scene.TextSpec{
				Src: cnt, Layout: cl, Color: th.Color.TextFaint, LayoutFont: cf,
				MaxWidth: width, LayoutW: width,
			})
			col := scene.Flex(scene.Vertical, 2)
			col.Add(root)
			col.Add(cn)
			root = col
			// 字数行参与原地刷新（每键只改文本，不整页重建）。
			w.countNode, w.countFont, w.countColor = cn, cf, th.Color.TextFaint
			w.countLH, w.countMaxW = th.Font.LineHeight, width
		}
	}
	// 处理器与焦点必须挂在输入框本体 n 上：分发器只把 Pointer 投给命中的
	// 最深节点，挂在 addon 的 row / count 的 col 上时点击输入框命中 n，
	// row/col 的处理器不会被调用（--audit 实测：点击不聚焦、键盘无输入）。
	// addon/字数行点击不聚焦，与 antd 一致。
	if w.Disabled {
		e.HitTestACP = nil
	} else {
		e.HitTestACP = func(p geom.Point) (int32, bool) {
			b := n.BoundsInRoot()
			lp := geom.Pt(p.X-b.Min.X, p.Y-b.Min.Y)
			if lp.X < 0 || lp.Y < 0 || lp.X > b.W() || lp.Y > b.H() {
				return 0, false
			}
			lx := lp.X - textX + w.scrollX
			return int32(caretFromX(e.Value().Text, lx, font)), true
		}
	}
	w.attach(ctx, n, h, !w.Disabled)
	return root
}

// addonBoxWidth 是 addon 灰块外宽（内容宽 + 左右内距 11×2）。
func addonBoxWidth(child *scene.Node) float32 {
	if child == nil {
		return 0
	}
	return builtNodeSize(child).W + 22
}

// addonBoxNode 是 addon 前后缀的灰块容器（垂直居中；状态/禁用色由调用方
// 按 antd 语义传入）。
func addonBoxNode(ctx *ui.BuildContext, child *scene.Node, height float32, border, fill geom.Color) *scene.Node {
	th := ctx.ThemeOr()
	box := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(fill),
		Border: scene.Stroke(border, 1),
		Radius: th.Radius.Base,
	})
	box.SetPadding(geom.InLTRB(11, 0, 11, 0))
	box.SetHeight(height)
	box.SetAlign(scene.Center)
	if child != nil {
		box.Add(child)
	}
	box.SetOpacity(1)
	return box
}

// st2radius 折算控件圆角（antd：large=borderRadiusLG 8、middle/default 6、
// small 4）。
func st2radius(s ui.Size, th *theme.Data) float32 {
	switch s {
	case ui.SizeSmall:
		return th.Radius.SM
	case ui.SizeLarge:
		return th.Radius.LG
	}
	return th.Radius.Base
}

// runeLen 是 rune 计数（antd count 语义）。
func runeLen(s string) int { return len([]rune(s)) }

// textWidth 返回前 n 个 rune 的像素宽（前缀测量，输入框文本通常很短）。
func textWidth(s string, n int, font text.Font) float32 {
	rs := []rune(s)
	if n > len(rs) {
		n = len(rs)
	}
	if n <= 0 {
		return 0
	}
	return text.Measure(string(rs[:n]), font).W
}

// countLines 统计多行文本占用的行数：显式换行 + 超宽自动折行。
func countLines(s string, font text.Font, maxW float32) int {
	if maxW <= 0 {
		maxW = 1
	}
	total := 0
	for _, para := range strings.Split(s, "\n") {
		w := text.Measure(para, font).W
		n := int(w/maxW) + 1
		if w <= 0 {
			n = 1
		}
		total += n
	}
	if total < 1 {
		total = 1
	}
	return total
}

// caretFromX 把点击的局部 x 换算成最近的 rune 光标位。
func caretFromX(s string, x float32, font text.Font) int {
	rs := []rune(s)
	prev := float32(0)
	for i := 1; i <= len(rs); i++ {
		cur := text.Measure(string(rs[:i]), font).W
		if x < (prev+cur)/2 {
			return i - 1
		}
		prev = cur
	}
	return len(rs)
}

var _ = theme.Default
