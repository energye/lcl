package widgets

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// mountTA 以固定 360×160 挂载（rig 根 400×300，保证控件不被钳制）。
func mountTA(t *testing.T, value string) (*controlRig, *TextArea) {
	t.Helper()
	r := newControlRig()
	ta := NewTextArea("")
	ta.Value = value
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	return r, ta
}

// assertLineNodesSync 校验可见行缓存节点的文本与编辑模型一致。
func assertLineNodesSync(t *testing.T, ta *TextArea) {
	t.Helper()
	top := ta.TopLine()
	last := top + ta.rowsVisible
	if n := ta.editor.LineCount(); last > n {
		last = n
	}
	for line := top; line < last; line++ {
		n := ta.nodes[line]
		if n == nil || n.Text() == nil {
			t.Fatalf("行 %d 无缓存节点", line)
		}
		if want := ta.editor.LineText(line); n.Text().Src != want {
			t.Fatalf("行 %d 节点文本 %q，模型 %q", line, n.Text().Src, want)
		}
	}
}

// TestTextAreaEditCommands 编辑命令矩阵：跨行退格/删除、撤销重做、
// 全选替换、选区替换、剪切粘贴，以及行缓存与模型同步。
func TestTextAreaEditCommands(t *testing.T) {
	r, ta := mountTA(t, "ab\ncd\nef")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	key := func(k input.KeyCode, mods input.Modifiers) {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: k, Mods: mods})
	}
	text := func(want string) {
		t.Helper()
		if got := e.Value().Text; got != want {
			t.Fatalf("文本 %q，期望 %q", got, want)
		}
		assertLineNodesSync(t, ta)
	}

	// 行首退格：与上一行合并。
	r.click(ta.padX+1, ta.padY+ta.lineH*2.5)
	if got := e.LineOf(e.FocusPosition()); got != 2 {
		t.Fatalf("点击应落在第 2 行: %d", got)
	}
	key(input.CodeBackspace, 0)
	text("ab\ncdef")
	if got := e.LineCount(); got != 2 {
		t.Fatalf("合并后行数 %d", got)
	}
	// 行中 Delete：删后一字符。
	key(input.CodeDelete, 0)
	text("ab\ncdf")
	// 撤销两步 / 重做一步（补丁式撤销跨行合并）。
	e.Undo()
	text("ab\ncdef")
	e.Undo()
	text("ab\ncd\nef")
	e.Redo()
	text("ab\ncdef")
	// 全选 + 键入替换。
	key(input.CodeA, input.ModControl)
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "X"})
	text("X")
	// 撤销恢复整段。
	key(input.CodeZ, input.ModControl)
	text("ab\ncdef")
	// 选区替换。
	e.SetSelection(input.RangeOf(0, 2))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "Y"})
	text("Y\ncdef")
	// 剪切 + 粘贴。
	e.SetSelection(input.RangeOf(0, 1))
	key(input.CodeX, input.ModControl)
	text("\ncdef")
	key(input.CodeV, input.ModControl)
	text("Y\ncdef")
}

// TestTextAreaNavigationMatrix 导航矩阵：Up/Down 列保持、PageUp/PageDown、
// Ctrl+Home/End 文档首尾、行内 Home/End、Shift 扩展。
func TestTextAreaNavigationMatrix(t *testing.T) {
	r, ta := mountTA(t, "one\ntwo\nthree\nfour")
	e := ta.Editor()
	key := func(k input.KeyCode, mods input.Modifiers) {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: k, Mods: mods})
	}
	r.click(ta.padX+1+textWidth("o", 1, ta.font), ta.padY+ta.lineH*0.5) // 第 0 行第 1 列附近
	if got := e.LineOf(e.FocusPosition()); got != 0 {
		t.Fatalf("初始行 %d", got)
	}
	col0 := e.FocusPosition()
	// 顶部 Up 不动。
	key(input.CodeUp, 0)
	if got := e.LineOf(e.FocusPosition()); got != 0 {
		t.Fatalf("顶部 Up 后行 %d", got)
	}
	// Down 保持列。
	key(input.CodeDown, 0)
	if got := e.LineOf(e.FocusPosition()); got != 1 {
		t.Fatalf("Down 后行 %d", got)
	}
	if got := e.FocusPosition() - e.LineStart(1); got != col0 {
		t.Fatalf("Down 列 %d，期望 %d", got, col0)
	}
	// PageDown 到末行（rowsVisible=9 > 4 行）。
	key(input.CodePageDown, 0)
	if got := e.LineOf(e.FocusPosition()); got != 3 {
		t.Fatalf("PageDown 后行 %d", got)
	}
	key(input.CodePageUp, 0)
	if got := e.LineOf(e.FocusPosition()); got != 0 {
		t.Fatalf("PageUp 后行 %d", got)
	}
	// Ctrl+End/Home 文档首尾。
	key(input.CodeEnd, input.ModControl)
	if got := e.FocusPosition(); got != e.Len() {
		t.Fatalf("Ctrl+End 偏移 %d，期望 %d", got, e.Len())
	}
	key(input.CodeHome, input.ModControl)
	if got := e.FocusPosition(); got != 0 {
		t.Fatalf("Ctrl+Home 偏移 %d", got)
	}
	// 行内 End/Home。
	r.click(ta.padX+1, ta.padY+ta.lineH*1.5)
	key(input.CodeEnd, 0)
	if got := e.FocusPosition(); got != e.LineEnd(1) {
		t.Fatalf("End 偏移 %d，期望行尾 %d", got, e.LineEnd(1))
	}
	key(input.CodeHome, 0)
	if got := e.FocusPosition(); got != e.LineStart(1) {
		t.Fatalf("Home 偏移 %d，期望行首 %d", got, e.LineStart(1))
	}
	// Shift+End 扩展选择（anchor 不动）。
	anchor := e.FocusPosition()
	key(input.CodeEnd, input.ModShift)
	sel := e.Selection()
	if sel.Start != anchor || sel.End != e.LineEnd(1) {
		t.Fatalf("Shift+End 选区 %v，anchor=%d 行尾=%d", sel, anchor, e.LineEnd(1))
	}
}

// TestTextAreaPointerMatrix 指针矩阵：双击选词（英文/CJK/空白）、三击选行、
// 点击超宽行尾、深滚动后点击行映射。
func TestTextAreaPointerMatrix(t *testing.T) {
	r, ta := mountTA(t, "hello world 中文测试")
	e := ta.Editor()
	lineY := ta.padY + ta.lineH*0.5
	// 双击英文词。
	r.clickCount(2, ta.padX+2, lineY)
	if got := selectedText(e); got != "hello" {
		t.Fatalf("双击选词 %q", got)
	}
	// 双击 CJK 串（连续非空白）。
	x := ta.padX + textWidth("hello world ", 12, ta.font) + 2
	r.clickCount(2, x, lineY)
	if got := selectedText(e); got != "中文测试" {
		t.Fatalf("双击 CJK 选中 %q", got)
	}
	// 双击空白：选中连续空白。
	x = ta.padX + textWidth("hello", 5, ta.font) + 1
	r.clickCount(2, x, lineY)
	if got := selectedText(e); got != " " {
		t.Fatalf("双击空白选中 %q", got)
	}
	// 三击选行。
	r.clickCount(3, ta.padX+2, lineY)
	if got := selectedText(e); got != "hello world 中文测试" {
		t.Fatalf("三击选行 %q", got)
	}
	// 点击文本右侧空白：光标落行尾。
	r.click(ta.padX+330, lineY)
	if got := e.FocusPosition(); got != e.LineEnd(0) {
		t.Fatalf("行尾点击偏移 %d，期望 %d", got, e.LineEnd(0))
	}

	// 深滚动后点击：屏幕第 3 行 = 文档 top+2 行。
	var sb strings.Builder
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&sb, "第 %03d 行 内容\n", i+1)
	}
	r2, ta2 := mountTA(t, sb.String())
	e2 := ta2.Editor()
	for i := 0; i < 30; i++ {
		r2.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(10, 10)})
	}
	top := ta2.TopLine()
	if top == 0 {
		t.Fatal("滚轮后顶部行未变化")
	}
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*2.5)
	wantLine := top + 2
	if got := e2.LineOf(e2.FocusPosition()); got != wantLine {
		t.Fatalf("深滚动点击行 %d，期望 %d（top=%d）", got, wantLine, top)
	}
	if got, want := e2.LineText(wantLine), fmt.Sprintf("第 %03d 行 内容", wantLine+1); got != want {
		t.Fatalf("深滚动行文本 %q，期望 %q", got, want)
	}
}

// TestTextAreaScrollMatrix 滚动矩阵：顶底 clamp、方向翻转、拖动滑块、
// 点击轨道翻页，且滚动条操作不改编辑器选区。
func TestTextAreaScrollMatrix(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&sb, "第 %03d 行\n", i+1)
	}
	r, ta := mountTA(t, sb.String())
	e := ta.Editor()
	total := e.LineCount()
	// 纵向为像素量程：偏移上限 = 内容高−视口高（末行可完整露出）。
	maxScrollPx := float32(total)*ta.lineH - ta.innerH
	if maxScrollPx < 0 {
		maxScrollPx = 0
	}
	maxTop := int32(math.Floor(float64(maxScrollPx / ta.lineH)))
	wheel := func(dy float32) {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, dy), Pos: geom.Pt(10, 10)})
	}
	// 顶部 clamp。
	wheel(-120)
	if ta.TopLine() != 0 {
		t.Fatalf("顶部上滚后 top=%d", ta.TopLine())
	}
	// 底部 clamp。
	for i := 0; i < 120; i++ {
		wheel(60)
	}
	if ta.scrollPx != maxScrollPx {
		t.Fatalf("底部 scrollPx=%v，期望 %v", ta.scrollPx, maxScrollPx)
	}
	if ta.scroller.Value != ta.scroller.Max {
		t.Fatalf("底部滑块值 %v，Max %v", ta.scroller.Value, ta.scroller.Max)
	}
	// 方向翻转（上翻 3 行像素量）。
	wheel(-60)
	if want := maxScrollPx - 3*ta.lineH; ta.scrollPx != want {
		t.Fatalf("上翻 scrollPx=%v，期望 %v", ta.scrollPx, want)
	}

	// 回到顶部，测试拖动滑块与点击轨道。
	for i := 0; i < 120; i++ {
		wheel(-60)
	}
	if ta.TopLine() != 0 {
		t.Fatalf("回顶 top=%d", ta.TopLine())
	}
	bar := ta.scroller
	thumb := bar.thumb.BoundsInRoot()
	track := ta.sb.BoundsInRoot()
	cx, cy := thumb.Center().X, thumb.Center().Y
	span := bar.trackLen - bar.thumbLen
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(cx, cy), PosRoot: geom.Pt(cx, cy), Time: time.Now()})
	mid := geom.Pt(cx, cy+span*0.5)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: mid, PosRoot: mid, Time: time.Now().Add(16 * time.Millisecond)})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: mid, PosRoot: mid, Time: time.Now().Add(32 * time.Millisecond)})
	midTop := ta.TopLine()
	if midTop < maxTop/3 || midTop > maxTop*2/3 {
		t.Fatalf("拖动到中段 top=%d（maxTop=%d）", midTop, maxTop)
	}
	// 点击轨道（滑块下方）翻页；编辑器选区/光标不变。
	before := e.FocusPosition()
	selBefore := e.Selection()
	px := track.Min.X + track.W()/2
	py := track.Max.Y - 10
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: time.Now()})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: time.Now().Add(16 * time.Millisecond)})
	if ta.TopLine() <= midTop {
		t.Fatalf("点击轨道未翻页: %d -> %d", midTop, ta.TopLine())
	}
	if e.FocusPosition() != before || e.Selection() != selBefore {
		t.Fatal("滚动条操作不应改变编辑器光标/选区")
	}
}

// TestTextAreaAutoCaretPlaceholder 编辑自动滚入视口、滚轮不拽回光标、
// placeholder 显示/消失/恢复、Disabled 不响应。
func TestTextAreaAutoCaretPlaceholder(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&sb, "line %02d\n", i+1)
	}
	r, ta := mountTA(t, sb.String())
	e := ta.Editor()
	rows := ta.rowsVisible
	// 光标移到 15 行：编辑触发 ensureCaret 自动滚入。
	e.SetSelection(input.RangeAt(e.LineStart(15)))
	if ta.TopLine() > 15 || ta.TopLine()+rows <= 15 {
		t.Fatalf("编辑后光标未滚入视口: top=%d rows=%d", ta.TopLine(), rows)
	}
	// 滚轮移开视口（光标不拽回）。
	for i := 0; i < 2; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(10, 10)})
	}
	topAfterWheel := ta.TopLine()
	if topAfterWheel <= 0 {
		t.Fatal("滚轮未生效")
	}
	// 键入：光标重新滚入视口。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "z"})
	if ta.TopLine() > 15 || ta.TopLine()+rows <= 15 {
		t.Fatalf("键入后光标未滚回视口: top=%d", ta.TopLine())
	}

	// placeholder。
	rp := newControlRig()
	tp := NewTextArea("请输入内容")
	tp.Width, tp.Height = 360, 160
	rp.mount(tp)
	if n := tp.nodes[0]; n == nil || n.Text() == nil || n.Text().Src != "请输入内容" {
		t.Fatal("placeholder 未渲染")
	}
	rp.click(tp.padX+1, tp.padY+tp.lineH*0.5)
	rp.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "a"})
	if n := tp.nodes[0]; n == nil || n.Text() == nil || n.Text().Src != "a" {
		t.Fatal("输入后 placeholder 未消失")
	}
	rp.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	rp.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if n := tp.nodes[0]; n == nil || n.Text() == nil || n.Text().Src != "请输入内容" {
		t.Fatal("清空后 placeholder 未恢复")
	}

	// Disabled：不聚焦、不编辑。
	rd := newControlRig()
	td := NewTextArea("")
	td.Value = "fixed"
	td.Disabled = true
	td.Width, td.Height = 360, 160
	rd.mount(td)
	rd.click(td.padX+1, td.padY+td.lineH*0.5)
	rd.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "x"})
	if got := td.Editor().Value().Text; got != "fixed" {
		t.Fatalf("Disabled 仍被编辑: %q", got)
	}
}

// TestTextAreaMaxLengthAnd50k MaxLength 截断（键入/粘贴）、5 万行压力。
func TestTextAreaMaxLengthAnd50k(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	ta.MaxLength = 5 // 配置在 Build 前（MaxLen 进模型）
	r.mount(ta)
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	for _, ch := range "abcdefgh" {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: string(ch)})
	}
	if got := ta.Editor().Value().Text; got != "abcde" {
		t.Fatalf("MaxLength 键入截断 %q", got)
	}
	ta.Editor().Clipboard = input.NewMemoryClipboard()
	ta.Editor().Clipboard.WriteText("0123456789")
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV, Mods: input.ModControl})
	if got := ta.Editor().Value().Text; got != "abcde" {
		t.Fatalf("MaxLength 粘贴截断 %q（应保留前 5 字）", got)
	}

	// 5 万行：挂载、底部跳转、键入预算。
	var sb strings.Builder
	for i := 0; i < 50000; i++ {
		fmt.Fprintf(&sb, "第 %05d 行 文本内容\n", i+1)
	}
	begin := time.Now()
	r50, ta50 := mountTA(t, sb.String())
	if d := time.Since(begin); d > 800*time.Millisecond {
		t.Fatalf("5 万行挂载 %v", d)
	}
	e := ta50.Editor()
	if got := e.LineCount(); got != 50001 {
		t.Fatalf("行数 %d", got)
	}
	e.SetSelection(input.RangeAt(e.LineStart(49000)))
	if ta50.TopLine() == 0 {
		t.Fatal("跳转后未滚入")
	}
	begin = time.Now()
	for i := 0; i < 10; i++ {
		r50.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "z"})
	}
	if d := time.Since(begin); d > 300*time.Millisecond {
		t.Fatalf("5 万行进位键入 10 字 %v", d)
	}
	if ta50.CachedLines() > 700 {
		t.Fatalf("行缓存过大: %d", ta50.CachedLines())
	}
}
