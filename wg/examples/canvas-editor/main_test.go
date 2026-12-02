package main

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/ui"
)

func TestCanvasEditorFocusTyping(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	c.Resize(600, 200)
	a := newCanvasEditor("canvas-editor", "一")
	b := newCanvasEditor("canvas-editor", "二")
	page := doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 8)
		col.Add(a.Build(ctx))
		col.Add(b.Build(ctx))
		return col
	})
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatalf("首帧: %v", err)
	}

	click := func(x, y float32) {
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Pos: geom.Pt(x, y), PosRoot: geom.Pt(x, y), Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Pos: geom.Pt(x, y), PosRoot: geom.Pt(x, y), Time: now.Add(16 * time.Millisecond)})
	}
	key := func(s string) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: s, Time: time.Now()})
	}

	click(100, 20)
	key("w")
	key("g")
	if _, err := c.FrameOnce(); err != nil {
		t.Fatalf("打字帧: %v", err)
	}
	if got := a.Editor().Value().Text; got != "wg" {
		t.Fatalf("编辑器一文本 = %q", got)
	}

	click(100, 68) // 编辑器二（gap 8 + 高 40）
	key("x")
	if _, err := c.FrameOnce(); err != nil {
		t.Fatalf("切换帧: %v", err)
	}
	if got := b.Editor().Value().Text; got != "x" {
		t.Fatalf("编辑器二文本 = %q", got)
	}
	if got := a.Editor().Value().Text; got != "wg" {
		t.Fatalf("切换焦点后编辑器一文本被改动: %q", got)
	}
}

// TestAdapterWithFakeMethod 用真实 TextEditor 适配器跑一遍公开契约的组合流程。
func TestAdapterWithFakeMethod(t *testing.T) {
	e := input.NewTextEditor(false)
	m := textinput.NewFakeMethod()
	svc := textinput.NewService(nil, m)
	sess, err := svc.Attach(1)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	sess.Focus(input.TextInputClientOf(e), textinput.InputText)
	fb := m.Binding(1)
	fb.Compose("ni")
	if got := e.Value().ComposingText(); got != "ni" {
		t.Fatalf("组合串 = %q", got)
	}
	fb.Commit("你")
	if e.Value().Text != "你" || !e.Value().Composing.IsEmpty() {
		t.Fatalf("提交后 text=%q composing=%v", e.Value().Text, e.Value().Composing)
	}
}
