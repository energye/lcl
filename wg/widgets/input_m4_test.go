package widgets

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/textinput"
)

// typeText 逐字符注入键入事件。
func typeText(r *controlRig, s string) {
	for _, ch := range s {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: string(ch)})
	}
}

// TestInputPasswordMaskAndToggle 密码是视图层掩码：模型保留真实文本，
// 文本节点呈现掩码；眼睛按钮切换明文；平台输入类型保持 InputPassword。
func TestInputPasswordMaskAndToggle(t *testing.T) {
	r := newControlRig()
	in := NewInput("输入密码试试")
	in.Width, in.Height = 260, 32
	in.Password, in.VisibilityToggle = true, true
	r.mount(in)
	e := in.Editor()
	if got := in.inputType(); got != textinput.InputPassword {
		t.Fatalf("输入类型 %v，期望 InputPassword", got)
	}
	r.click(20, 16)
	if got := r.sess.InputType(); got != textinput.InputPassword {
		t.Fatalf("会话输入类型 %v，期望 InputPassword", got)
	}
	typeText(r, "abc")
	if got := e.Value().Text; got != "abc" {
		t.Fatalf("模型文本 %q（必须是真实文本）", got)
	}
	if in.textNode == nil || in.textNode.Text() == nil || in.textNode.Text().Src != "•••" {
		t.Fatalf("掩码呈现错误: %+v", in.textNode)
	}
	// 眼睛切换 → 明文。
	var tog *scene.Node
	r.root.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "input-password-toggle" {
			tog = n
		}
		return true
	})
	if tog == nil {
		t.Fatal("未找到密码切换按钮")
	}
	b := tog.BoundsInRoot()
	r.click(b.Center().X, b.Center().Y)
	in.Build(r.ctx) // rig 无帧泵：手动重建以获取新呈现节点
	if in.textNode == nil || in.textNode.Text() == nil || in.textNode.Text().Src != "abc" {
		t.Fatalf("切明文后呈现 %+v", in.textNode)
	}
	// 再切回掩码。
	r.click(b.Center().X, b.Center().Y)
	in.Build(r.ctx)
	if in.textNode == nil || in.textNode.Text().Src != "•••" {
		t.Fatalf("再切回掩码失败: %+v", in.textNode)
	}
	// 明文态仍保持密码输入语义（IME 不拉起）。
	if r.sess.InputType() != textinput.InputPassword {
		t.Fatal("显隐切换不应改变输入语义")
	}
}

// TestInputReadOnlyMatrix 只读矩阵：键入/删除/剪切/粘贴/撤销全拒；
// 选择/复制/全选可用。
func TestInputReadOnlyMatrix(t *testing.T) {
	r := newControlRig()
	in := NewInput("")
	in.Width, in.Height = 360, 32
	in.ReadOnly = true
	in.Value = "只读内容"
	r.mount(in)
	e := in.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.Clipboard.WriteText("zz")
	r.click(20, 16)
	typeText(r, "X")
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeX, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if got := e.Value().Text; got != "只读内容" {
		t.Fatalf("只读被修改: %q", got)
	}
	// 全选 + 复制可用。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	if e.Selection().Len() != 4 {
		t.Fatalf("只读全选失败: %v", e.Selection())
	}
	e.Clipboard = input.NewMemoryClipboard()
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeC, Mods: input.ModControl})
	if txt, ok := e.Clipboard.ReadText(); !ok || txt != "只读内容" {
		t.Fatalf("只读复制失败: %q %v", txt, ok)
	}
}

// TestTextAreaReadOnlyMatrix 多行只读：拖选可用、编辑被拒。
func TestTextAreaReadOnlyMatrix(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	ta.ReadOnly = true
	ta.Value = "one\ntwo"
	r.mount(ta)
	e := ta.Editor()
	// 拖选跨行（只读是被允许的）：按下→移动→抬起（不能先 click，Up 会结束拖选）。
	p0 := geom.Pt(ta.padX+2, ta.padY+ta.lineH*0.5)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, Pos: p0, PosRoot: p0})
	p1 := geom.Pt(60, ta.padY+ta.lineH*1.5)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, Pos: p1, PosRoot: p1})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p1, PosRoot: p1})
	if e.Selection().IsEmpty() {
		t.Fatal("只读应允许拖选")
	}
	typeText(r, "X")
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnter})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	if got := e.Value().Text; got != "one\ntwo" {
		t.Fatalf("只读多行被修改: %q", got)
	}
}

// TestTextMenuItemsStates 右键菜单启用态矩阵（可编辑/选区/剪贴板）。
func TestTextMenuItemsStates(t *testing.T) {
	e := input.NewTextEditor(false)
	e.SetValue(input.EditingValue{Text: "hello"})
	enabled := func(items []TextMenuItem, key string) bool {
		for _, it := range items {
			if it.Key == key {
				return it.Enabled
			}
		}
		t.Fatalf("缺少菜单项 %s", key)
		return false
	}
	// 可编辑 + 无选区 + 空剪贴板。
	e.Clipboard = input.NewMemoryClipboard()
	items := textMenuItems(e, false)
	if enabled(items, "cut") || enabled(items, "copy") || enabled(items, "paste") {
		t.Fatal("无选区/空剪贴板时剪切复制粘贴应禁用")
	}
	if !enabled(items, "select-all") {
		t.Fatal("全选应始终可用")
	}
	// 有选区。
	e.SetSelection(input.RangeOf(0, 2))
	items = textMenuItems(e, false)
	if !enabled(items, "cut") || !enabled(items, "copy") {
		t.Fatal("有选区时剪切/复制应可用")
	}
	// 剪贴板有内容。
	e.Clipboard.WriteText("x")
	items = textMenuItems(e, false)
	if !enabled(items, "paste") {
		t.Fatal("剪贴板有内容时粘贴应可用")
	}
	// 只读：剪切/粘贴禁用、复制可用。
	items = textMenuItems(e, true)
	if enabled(items, "cut") || enabled(items, "paste") {
		t.Fatal("只读时剪切/粘贴应禁用")
	}
	if !enabled(items, "copy") {
		t.Fatal("只读时复制应可用")
	}
}

// TestInputTypeMapping 输入语义映射：密码/多行优先，其余按 Type。
func TestInputTypeMapping(t *testing.T) {
	in := NewInput("")
	if got := in.inputType(); got != textinput.InputText {
		t.Fatalf("默认类型 %v", got)
	}
	in.Type = textinput.InputSearch
	if got := in.inputType(); got != textinput.InputSearch {
		t.Fatalf("Type 未生效: %v", got)
	}
	for _, tc := range []textinput.InputType{textinput.InputNumber, textinput.InputURL,
		textinput.InputEmail, textinput.InputTelephone} {
		in.Type = tc
		if got := in.inputType(); got != tc {
			t.Fatalf("Type %v 映射为 %v", tc, got)
		}
	}
	in.Password = true
	if got := in.inputType(); got != textinput.InputPassword {
		t.Fatalf("密码应优先: %v", got)
	}
}

// TestInputHitTestACPMap 单行输入的点映射。
func TestInputHitTestACPMap(t *testing.T) {
	r := newControlRig()
	in := NewInput("")
	in.Width, in.Height = 260, 32
	n := r.mount(in)
	b := n.BoundsInRoot()
	off, ok := in.Editor().HitTestACP(geom.Pt(b.Min.X+40, b.Min.Y+16))
	if !ok || off < 0 {
		t.Fatalf("输入框点映射 %d %v", off, ok)
	}
	if _, ok := in.Editor().HitTestACP(geom.Pt(b.Min.X-10, b.Min.Y)); ok {
		t.Fatal("框外点不应命中")
	}
}
