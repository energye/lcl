package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 自绘单行编辑器（非 widgets.Input）：只经由公开契约接入——
// BuildContext.TextInput（容器级入口）+ textinput.Client + input.TextKeyHandler。
// 组合/提交/取消由平台后端驱动 Client；光标锚点按 owner 上报用于候选窗定位。

var (
	ed1    = newCanvasEditor("canvas-editor", "编辑器一：点这里，用真实输入法或下方按钮")
	ed2    = newCanvasEditor("canvas-editor", "编辑器二：点它验证焦点切换（组合串不残留）")
	edPwd  = newPasswordEditor("canvas-password", "密码框：IME 禁用，按键直通（掩码显示）")
	simBtn = widgets.NewButton("模拟组合：ni hao → 你好")
)

func init() {
	simBtn.OnClick = func() {
		e := ed2.Editor()
		e.SetValue(input.EditingValue{Text: "hello"})
		e.SetSelection(input.RangeOf(0, 5))
		e.SetComposingRegion(0, 5, "ni hao")
		e.CommitComposingWith("你好")
		ed2.MarkDirty()
	}
}

type canvasEditor struct {
	ui.Base
	label       string
	placeholder string
	width       float32
	height      float32
	password    bool

	ed      *input.TextEditor
	keys    *input.TextKeyHandler
	focus   *input.FocusNode
	text    *scene.Node
	caret   *scene.Node
	refresh func()
}

func newCanvasEditor(label, placeholder string) *canvasEditor {
	return &canvasEditor{label: label, placeholder: placeholder, width: 420, height: 40}
}

// newPasswordEditor 密码编辑器：InputPassword（后端禁用 IME），掩码显示。
func newPasswordEditor(label, placeholder string) *canvasEditor {
	w := newCanvasEditor(label, placeholder)
	w.password = true
	return w
}

// display 返回用于渲染的文本：密码框按 rune 掩码（区间偏移保持同长）。
func (w *canvasEditor) display(text string) string {
	if !w.password {
		return text
	}
	runes := []rune(text)
	for i := range runes {
		runes[i] = '•'
	}
	return string(runes)
}

// inputType 返回给平台的输入类型（密码框由后端禁用 IME）。
func (w *canvasEditor) inputType() textinput.InputType {
	if w.password {
		return textinput.InputPassword
	}
	return textinput.InputText
}

// Editor 返回编辑模型（诊断/测试用）。
func (w *canvasEditor) Editor() *input.TextEditor { return w.ensure() }

func (w *canvasEditor) ensure() *input.TextEditor {
	if w.ed == nil {
		w.ed = input.NewTextEditor(false)
		w.keys = input.NewTextKeyHandler(w.ed)
	}
	return w.ed
}

// Build 实现自绘编辑器。
func (w *canvasEditor) Build(ctx *ui.BuildContext) *scene.Node {
	if ctx.InvalidateRoot != nil {
		w.Attach(ctx.InvalidateRoot)
	} else if ctx.RequestFrame != nil {
		w.Attach(ctx.RequestFrame)
	}
	th := ctx.ThemeOr()
	e := w.ensure()
	w.refresh = nil
	w.text, w.caret = nil, nil
	e.OnChanged = func(input.EditingValue) {
		if w.refresh != nil {
			w.refresh()
			return
		}
		w.MarkDirty()
	}

	focused := w.focus != nil && w.focus.Focused()
	spec := scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: 6}
	spec.Border = scene.Stroke(th.Color.Border, 1)
	if focused {
		spec.Border = scene.Stroke(th.Color.Primary, 1)
	}
	n := scene.Box(spec).SetSize2(w.width, w.height)

	v := e.Value()
	src, color := w.display(v.Text), th.Color.Text
	if v.Text == "" {
		src, color = w.placeholder, th.Color.TextPlaceholder
	}
	font := text.DefaultFont(th.Font.SizeBase)
	innerW := w.width - 22
	lineH := text.Measure("Ag", font).H
	textY := (w.height - lineH) / 2
	margin := geom.InLTRB(11, textY, 0, 0)
	lay := text.LayoutText(src, font, text.Options{MaxWidth: innerW, MaxLines: 1, Ellipsis: "…"})
	tn := scene.Text(scene.TextSpec{
		Src: src, Layout: lay, Color: color,
		SelectionColor: th.Color.Primary.WithAlpha(0x40),
		SelStart:       v.Selection.Start, SelEnd: v.Selection.End,
		ComposingStart: v.Composing.Start, ComposingEnd: v.Composing.End,
		MaxWidth: innerW, LayoutFont: font, LayoutW: innerW,
	})
	tn.SetMargin(margin)
	n.Add(tn)
	w.text = tn

	caretX := 11 + text.Measure(w.display(prefixAt(v)), font).W
	caretLocal := geom.RectXYWH(caretX, textY, 2, lineH)
	if focused {
		cur := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Text)}).SetSize2(2, lineH)
		cur.SetPositionKeepSize(true)
		cur.SetStackPosition(caretLocal.Min)
		n.Add(cur)
		w.caret = cur
	}

	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: w.label, Cursor: scene.CursorText})
	if w.focus == nil {
		w.focus = input.NewFocusNode(true)
	}
	old := w.focus.Node
	w.focus.Node = n
	if ctx.Focus != nil {
		root := ctx.Focus.Root()
		if root == nil {
			root = input.NewFocusNode(false)
			ctx.Focus.SetRoot(root)
		}
		if w.focus.Parent == nil {
			root.AddChild(w.focus)
		}
		if w.focus.Focused() && old != n && ctx.Input != nil {
			ctx.Input.ReplaceFocus(n)
		}
	}

	client := input.TextInputClientOf(e)
	if ctx.TextInput != nil {
		if focused {
			ctx.TextInput.Focus(client, w.inputType())
			ctx.TextInput.SetCaret(w, n, caretLocal)
		} else {
			ctx.TextInput.SetCaret(w, nil, geom.Rect{})
		}
	}

	// 原地刷新：打字/组合期只改文本与光标，不整页重建。
	req := ctx.RequestFrame
	w.refresh = func() {
		if w.text == nil {
			w.MarkDirty()
			return
		}
		vv := e.Value()
		src2, color2 := w.display(vv.Text), th.Color.Text
		if vv.Text == "" {
			src2, color2 = w.placeholder, th.Color.TextPlaceholder
		}
		lay2 := text.LayoutText(src2, font, text.Options{MaxWidth: innerW, MaxLines: 1, Ellipsis: "…"})
		w.text.SetTextPaint(scene.TextSpec{
			Src: src2, Layout: lay2, Color: color2,
			SelectionColor: th.Color.Primary.WithAlpha(0x40),
			SelStart:       vv.Selection.Start, SelEnd: vv.Selection.End,
			ComposingStart: vv.Composing.Start, ComposingEnd: vv.Composing.End,
			MaxWidth: innerW, LayoutFont: font, LayoutW: innerW,
		})
		w.text.SetMarginPaint(margin)
		n.MarkNeedsPaint()
		cx := 11 + text.Measure(w.display(prefixAt(vv)), font).W
		if w.caret != nil {
			w.caret.SetStackPositionPaint(geom.Pt(cx, textY))
		}
		if ctx.TextInput != nil {
			ctx.TextInput.SetCaret(w, n, geom.RectXYWH(cx, textY, 2, lineH))
		}
		w.MarkDirty()
		if req != nil {
			req()
		}
	}

	if ctx.Input != nil {
		ctx.Input.Set(n, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				if ctx.Focus != nil {
					ctx.Focus.Focus(w.focus)
				}
				if ctx.TextInput != nil {
					ctx.TextInput.Focus(client, w.inputType())
				}
				cur := e.Value().Text
				e.SetSelection(input.RangeAt(indexAtX(cur, font, ev.Pos.X-11)))
				return true
			},
			Key: func(ev *input.KeyEvent) bool {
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
					if ev.Kind == input.FocusIn {
						ctx.TextInput.Focus(client, w.inputType())
					} else {
						ctx.TextInput.Blur(client)
						ctx.TextInput.SetCaret(w, nil, geom.Rect{})
					}
				}
				w.MarkDirty()
				return true
			},
		})
	}
	return n
}

// prefixAt 返回光标前的文本（rune 安全）。
func prefixAt(v input.EditingValue) string {
	r := []rune(v.Text)
	n := int(v.Selection.End)
	if n < 0 {
		n = 0
	}
	if n > len(r) {
		n = len(r)
	}
	return string(r[:n])
}

// indexAtX 返回离局部 x 最近的 rune 插入位（点击定位）。
func indexAtX(s string, font text.Font, x float32) int32 {
	runes := []rune(s)
	best, bestD := int32(0), float32(1<<30)
	for i := 0; i <= len(runes); i++ {
		d := text.Measure(string(runes[:i]), font).W - x
		if d < 0 {
			d = -d
		}
		if d < bestD {
			bestD, best = d, int32(i)
		}
	}
	return best
}

var demoMeta = doc.Meta{
	ID: "canvas-editor", Title: "自绘文本输入（公开接口）", Group: doc.GroupInput,
	What: []string{
		"非 widgets.Input 的自绘单行编辑器：只经公开契约接入输入法",
		"BuildContext.TextInput（Focus/Blur/SetCaret）+ textinput.Client 驱动组合/提交/取消",
		"光标锚点按 owner 上报，候选窗贴着真实光标；两个编辑器演示焦点切换",
	},
	Demos: []doc.Demo{
		{Title: "自绘编辑器：聚焦与键入", Note: "真窗可直接用系统输入法；两个编辑器的焦点互斥切换", Build: func(ctx *ui.BuildContext) ui.Widget {
			col := scene.Flex(scene.Vertical, 10)
			col.Add(widgets.Label{Text: "点击编辑器后键入；组合串由输入法后端经公开 Client 驱动", Size: 12}.Build(ctx))
			col.Add(ed1.Build(ctx))
			col.Add(ed2.Build(ctx))
			return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
		}},
		{Title: "密码输入：IME 禁用直通", Note: "密码框 Focus 时后端不聚焦文档；按键走引擎直通，掩码显示", Build: func(ctx *ui.BuildContext) ui.Widget {
			col := scene.Flex(scene.Vertical, 10)
			col.Add(widgets.Label{Text: "点密码框后键入：无输入法组合，字符以 • 掩码显示", Size: 12}.Build(ctx))
			col.Add(edPwd.Build(ctx))
			return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
		}},
		{Title: "模拟组合提交替换选区", Note: "按钮演示：hello 选区被 ni hao 组合串替换后提交为 你好", Build: func(ctx *ui.BuildContext) ui.Widget {
			row := scene.Flex(scene.Horizontal, 10)
			row.Add(simBtn.Build(ctx))
			row.Add(widgets.Label{Text: "结果见上方编辑器二", Size: 12}.Build(ctx))
			return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
		}},
	},
	API: []doc.APIRow{
		{Name: "ui.BuildContext.TextInput", Type: "ui.TextInputConnector", Desc: "容器级输入入口（Focus/Blur/SetCaret）"},
		{Name: "textinput.Client.SetComposingRegion", Type: "func(r, text, style)", Desc: "组合串替换区间"},
		{Name: "textinput.Client.CommitComposing", Type: "func(result string)", Desc: "提交并用结果串顶掉预编辑"},
		{Name: "textinput.Client.CancelComposing", Type: "func()", Desc: "取消组合"},
		{Name: "input.TextKeyHandler.Handle", Type: "func(*input.KeyEvent) bool", Desc: "编辑键处理（打字/删除/光标）"},
		{Name: "Focus/Blur 生命周期", Type: "FocusIn/FocusOut", Desc: "焦点切换自动切文档；失焦取消组合"},
	},
}

func main() {
	launcher.Main(demoMeta)
}
