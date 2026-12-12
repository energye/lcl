package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// cpCap 捕获 BuildContext（浮层打开需要 ctx.Overlay）；嵌入 ui.Base
// 使容器根组件具备脏位（否则深层 MarkDirty 不触发根重建）。
type cpCap struct {
	ui.Base
	ctx   *ui.BuildContext
	child ui.Widget
}

func (c *cpCap) Build(ctx *ui.BuildContext) *scene.Node {
	c.ctx = ctx
	return c.child.Build(ctx)
}

// cpFind 在容器树（含浮层内容）中按标签找第 index 个节点。
func cpFind(c *wg.Container, label string, index int) *scene.Node {
	var hits []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			hits = append(hits, n)
		}
		return true
	})
	if len(hits) <= index {
		return nil
	}
	return hits[index]
}

func cpClick(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

func cpClickNode(t *testing.T, c *wg.Container, label string, index int, fx, fy float32) {
	t.Helper()
	n := cpFind(c, label, index)
	if n == nil {
		t.Fatalf("找不到节点 %s[%d]", label, index)
	}
	b := n.BoundsInRoot()
	cpClick(c, geom.Pt(b.Min.X+b.W()*fx, b.Min.Y+b.H()*fy))
	frame(t, c)
	frame(t, c)
}

// TestColorPickerTriggerText 触发文本格式：hex/rgb/hsb/alpha/cleared。
func TestColorPickerTriggerText(t *testing.T) {
	cp := NewColorPicker()
	cp.h, cp.s, cp.v, cp.alpha = 215, 0.9137, 1, 1
	cp.format = "hex"
	if got := cp.triggerText(); got != "#1677FF" {
		t.Fatalf("hex 文本 = %q，应 #1677FF", got)
	}
	cp.alpha = 0.5
	if got := cp.triggerText(); got != "#1677FF,50%" {
		t.Fatalf("alpha 50%% 文本 = %q，应 #1677FF,50%%", got)
	}
	cp.alpha = 1
	cp.format = "rgb"
	if got := cp.triggerText(); got != "rgb(22,119,255)" {
		t.Fatalf("rgb 文本 = %q，应 rgb(22,119,255)", got)
	}
	cp.format = "hsb"
	if got := cp.triggerText(); got != "hsb(215, 91%, 100%)" {
		t.Fatalf("hsb 文本 = %q，应 hsb(215, 91%%, 100%%)", got)
	}
	cp.cleared = true
	cp.format = "hex"
	if got := cp.triggerText(); got != cpTransparent {
		t.Fatalf("cleared 文本 = %q，应 %s", got, cpTransparent)
	}
}

// TestColorPickerParseColor 输入解析：6/8 位、允许缺 #、非法拒绝。
func TestColorPickerParseColor(t *testing.T) {
	r, g, b, a, ok := cpParseColor("00FF80")
	if !ok || r != 0 || g != 0xFF || b != 0x80 || a != 1 {
		t.Fatalf("6 位解析错：%d %d %d %v %v", r, g, b, a, ok)
	}
	r, g, b, a, ok = cpParseColor("#1677FF80")
	if !ok || r != 0x16 || g != 0x77 || b != 0xFF || a < 0.49 || a > 0.51 {
		t.Fatalf("8 位解析错：%d %d %d %v %v", r, g, b, a, ok)
	}
	if _, _, _, _, ok := cpParseColor("12345"); ok {
		t.Fatal("5 位应拒绝")
	}
	if _, _, _, _, ok := cpParseColor("GGGGGG"); ok {
		t.Fatal("非 hex 字符应拒绝")
	}
}

// TestColorPickerPresetKeyBright 勾选键（RGB+A 全等）与 bright 判定。
func TestColorPickerPresetKeyBright(t *testing.T) {
	k1, ok1 := cpColorKey("#1677FF")
	k2, ok2 := cpColorKey("1677ff")
	if !ok1 || !ok2 || k1 != k2 {
		t.Fatal("大小写/缺 # 的同色键应相等")
	}
	k3, _ := cpColorKey("#1677FF80")
	if k3 == k1 {
		t.Fatal("alpha 不同勾选键应不同（antd toHexString 语义）")
	}
	if !cpIsBright("#FFFFFF") || !cpIsBright("#E6F4FF") {
		t.Fatal("亮色应判 bright")
	}
	if cpIsBright("#F5222D") || cpIsBright("#000000") {
		t.Fatal("深色不应判 bright")
	}
}

// TestColorPickerContainerOpenPick 真容器链路：点击开面板 + SV 取色 + 面板保持。
func TestColorPickerContainerOpenPick(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	cp := NewColorPicker()
	cp.ShowText = true
	var changes []string
	cp.OnChange = func(hex string) { changes = append(changes, hex) }
	cap := &cpCap{child: cp}
	c.MountWidget(cap)
	frame(t, c)

	b := cp.Node().BoundsInRoot()
	cpClick(c, b.Center())
	frame(t, c)
	if !cp.IsOpen() {
		t.Fatal("点击触发框应开面板")
	}
	if cpFind(c, "color-sv", 0) == nil {
		t.Fatal("面板应有 color-sv")
	}
	cpClickNode(t, c, "color-sv", 0, 0.5, 0.5)
	if len(changes) == 0 {
		t.Fatal("SV 取色应触发 OnChange")
	}
	if !cp.IsOpen() {
		t.Fatal("取色后 antd 语义面板保持")
	}
	want := hsvToHex(cp.h, cp.s, cp.v)
	if cp.Value != want {
		t.Fatalf("Value = %s，应 %s", cp.Value, want)
	}
	if cp.triggerText() != want {
		t.Fatalf("触发文本 = %s，应随取色更新 %s", cp.triggerText(), want)
	}
}

// TestColorPickerDrag 拖拽连续取色（指针捕获）。
func TestColorPickerDrag(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	cp := NewColorPicker()
	cap := &cpCap{child: cp}
	c.MountWidget(cap)
	frame(t, c)
	cp.Show(cap.ctx)
	frame(t, c)

	sv := cpFind(c, "color-sv", 0)
	if sv == nil {
		t.Fatal("面板应有 color-sv")
	}
	b := sv.BoundsInRoot()
	p0 := geom.Pt(b.Min.X+b.W()*0.2, b.Min.Y+b.H()*0.5)
	p1 := geom.Pt(b.Min.X+b.W()*0.8, b.Min.Y+b.H()*0.5)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p0, PosRoot: p0, Time: now})
	frame(t, c)
	v0 := cp.Value
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p1, PosRoot: p1, Time: now.Add(30 * time.Millisecond)})
	frame(t, c)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p1, PosRoot: p1, Time: now.Add(50 * time.Millisecond)})
	frame(t, c)
	if v0 == cp.Value {
		t.Fatal("拖拽应连续改色")
	}
	if cp.s < 0.7 {
		t.Fatalf("拖到 80%% 后 s = %v，应 ≈0.8（指针捕获链路）", cp.s)
	}
}

// TestColorPickerClear 清除语义：Value=""、OnClear/OnChange 顺序、再取色恢复。
func TestColorPickerClear(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	cp := NewColorPicker()
	cp.AllowClear = true
	var calls []string
	cp.OnChange = func(hex string) { calls = append(calls, "change:"+hex) }
	cp.OnClear = func() { calls = append(calls, "clear") }
	cap := &cpCap{child: cp}
	c.MountWidget(cap)
	frame(t, c)
	cp.Show(cap.ctx)
	frame(t, c)
	if cpFind(c, "color-clear", 0) == nil {
		t.Fatal("allowClear 面板应有清除钮")
	}
	cpClickNode(t, c, "color-clear", 0, 0.5, 0.5)
	if !cp.cleared || cp.Value != "" {
		t.Fatalf("清除后应 cleared 且 Value 空，got %v %q", cp.cleared, cp.Value)
	}
	if len(calls) != 2 || calls[0] != "change:" || calls[1] != "clear" {
		t.Fatalf("回调顺序应 change:'' → clear，got %v", calls)
	}
	if !cp.IsOpen() {
		t.Fatal("清除后面板应保持（antd）")
	}
	if cpFind(c, "color-trigger-clear", 0) == nil {
		t.Fatal("清除后触发区应渲染清除块")
	}
	cpClickNode(t, c, "color-sv", 0, 0.6, 0.4)
	if cp.cleared || cp.Value == "" {
		t.Fatalf("再取色应恢复，got cleared=%v value=%q", cp.cleared, cp.Value)
	}
}

// TestColorPickerFormatSwitch format 下拉切换（HSB → 输入区步进出现）。
func TestColorPickerFormatSwitch(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	cp := NewColorPicker()
	var formats []string
	cp.OnFormatChange = func(f string) { formats = append(formats, f) }
	cap := &cpCap{child: cp}
	c.MountWidget(cap)
	frame(t, c)
	cp.Show(cap.ctx)
	frame(t, c)
	cpClickNode(t, c, "color-format", 0, 0.4, 0.5)
	if cpFind(c, "color-format-option", 0) == nil {
		t.Fatal("format 下拉应有选项")
	}
	cpClickNode(t, c, "color-format-option", 1, 0.5, 0.5)
	if cp.format != "hsb" || len(formats) != 1 || formats[0] != "hsb" {
		t.Fatalf("format 切换失败：%q %v", cp.format, formats)
	}
	if cpFind(c, "color-hsb-h", 0) == nil {
		t.Fatal("HSB 模式应出现色相步进")
	}
}

// TestColorPickerHexInput hex 输入提交（clear → typeText 链路）。
func TestColorPickerHexInput(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	cp := NewColorPicker()
	cap := &cpCap{child: cp}
	c.MountWidget(cap)
	frame(t, c)
	cp.Show(cap.ctx)
	frame(t, c)
	cpClickNode(t, c, "color-hex-input", 0, 0.5, 0.5)
	// 全选清空后键入。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete, Time: time.Now()})
	frame(t, c)
	for _, ch := range "00FF00" {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: string(ch), Time: time.Now()})
	}
	frame(t, c)
	if cp.Value != "#00FF00" {
		t.Fatalf("键入 00FF00 后 Value = %q，应 #00FF00", cp.Value)
	}
	if !strings.HasPrefix(cp.triggerText(), "#00FF00") {
		t.Fatalf("触发文本 = %q，应大写 #00FF00", cp.triggerText())
	}
}
