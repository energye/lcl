package widgets

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
)

// 文本控制的位置矩阵：换行/删除在空文档、首/中/末行 × 行首/行中/行尾，
// 滚动条与轨道点击在各位置，清空/替换/撤销后的量程与条状态。

func mountAt(t *testing.T, value string, w, h float32) (*controlRig, *TextArea) {
	t.Helper()
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = w, h
	ta.Value = value
	r.mount(ta)
	return r, ta
}

func maxScrollPx(ta *TextArea) float32 {
	m := float32(ta.Editor().LineCount())*ta.lineH - ta.innerH
	if m < 0 {
		m = 0
	}
	return m
}

// assertLineWindow 断言行节点文本等于模型在当前窗口区间的内容。
func assertLineWindow(t *testing.T, ta *TextArea, line int32) {
	t.Helper()
	span, ok := ta.winSpan[line]
	if !ok {
		t.Fatalf("行 %d 缺少窗口记录", line)
	}
	rs, _ := ta.hLine(line)
	if int(span[1]) > len(rs) || span[1] < span[0] {
		t.Fatalf("行 %d 窗口非法: %v len=%d", line, span, len(rs))
	}
	n := ta.nodes[line]
	if n == nil || n.Text() == nil || n.Text().Src != string(rs[span[0]:span[1]]) {
		t.Fatalf("行 %d 窗口文本与模型不一致", line)
	}
}

func typeEnter(r *controlRig) {
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
}

// TestNewlineAtPositions：换行在空文档、首/中/末行 × 行首/行中/行尾、
// 跨行选区、全选替换；插入符落新行行首，水平归位，末尾钳制正确。
func TestNewlineAtPositions(t *testing.T) {
	cases := []struct {
		name     string
		value    string
		caret    int32
		wantText string
		wantLine int32
	}{
		{"空文档", "", 0, "\n", 1},
		{"首行行首", "aa\nbb\ncc", 0, "\naa\nbb\ncc", 1},
		{"首行行中", "aa\nbb\ncc", 1, "a\na\nbb\ncc", 1},
		{"首行行尾", "aa\nbb\ncc", 2, "aa\n\nbb\ncc", 1},
		{"中间行行首", "aa\nbb\ncc", 3, "aa\n\nbb\ncc", 2},
		{"中间行行中", "aa\nbb\ncc", 4, "aa\nb\nb\ncc", 2},
		{"中间行行尾", "aa\nbb\ncc", 5, "aa\nbb\n\ncc", 2},
		{"末行行中", "aa\nbb\ncc", 7, "aa\nbb\nc\nc", 3},
		{"末行行尾", "aa\nbb\ncc", 8, "aa\nbb\ncc\n", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, ta := mountAt(t, c.value, 360, 100)
			e := ta.Editor()
			r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
			e.SetSelection(input.RangeAt(c.caret))
			ta.refresh()
			typeEnter(r)
			if got := e.Value().Text; got != c.wantText {
				t.Fatalf("文本 %q want %q", got, c.wantText)
			}
			if line := e.LineOf(e.FocusPosition()); line != c.wantLine {
				t.Fatalf("插入符行 %d want %d", line, c.wantLine)
			}
			if got := e.FocusPosition() - e.LineStart(c.wantLine); got != 0 {
				t.Fatalf("插入符应在新行行首: col=%d", got)
			}
			if ta.hOff != 0 {
				t.Fatalf("换行后横向应归 0: %v", ta.hOff)
			}
			if want := maxScrollPx(ta); ta.scrollPx != want {
				t.Fatalf("换行后纵向偏移 %v want %v", ta.scrollPx, want)
			}
			if ta.scroller.Value != ta.scrollPx {
				t.Fatalf("纵向滑块未同步: %v vs %v", ta.scroller.Value, ta.scrollPx)
			}
		})
	}

	// 跨行选区替换为换行。
	r, ta := mountAt(t, "abcd\nef", 360, 160)
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	e.SetSelection(input.RangeOf(2, 7)) // "cd\nef"
	typeEnter(r)
	if got := e.Value().Text; got != "ab\n" {
		t.Fatalf("跨行选区换行 %q", got)
	}
	if e.FocusPosition() != 3 {
		t.Fatalf("选区换行后插入符应在 doc len: %d", e.FocusPosition())
	}

	// 全选替换为换行：只剩一个换行符（两空行），条隐藏、偏移归零。
	r2, ta2 := mountAt(t, "aa\nbb\ncc", 360, 100)
	e2 := ta2.Editor()
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	e2.SelectAll()
	typeEnter(r2)
	if got := e2.Value().Text; got != "\n" {
		t.Fatalf("全选换行 %q", got)
	}
	if ta2.scrollPx != 0 || ta2.hOff != 0 {
		t.Fatalf("全选换行后偏移应归零: sy=%v hx=%v", ta2.scrollPx, ta2.hOff)
	}
	if ta2.hb.Visible() {
		t.Fatal("全选换行后内容不溢出，横向条应隐藏")
	}
}

// TestDeleteMergeAtPositions：行首 Backspace / 行尾 Delete 合并、末行行首
// 回并、全选删除；插入符落合并点，量程与条状态同步。
func TestDeleteMergeAtPositions(t *testing.T) {
	// 首行行首 Backspace：不吞不并。
	r, ta := mountAt(t, "aa\nbb\ncc", 360, 160)
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	e.SetSelection(input.RangeAt(0))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	if got := e.Value().Text; got != "aa\nbb\ncc" {
		t.Fatalf("首行行首退格不应改变: %q", got)
	}

	// 第二行行首 Backspace：并入上一行，插入符在合并点。
	e.SetSelection(input.RangeAt(e.LineStart(1)))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	if got := e.Value().Text; got != "aabb\ncc" {
		t.Fatalf("行首退格合并 %q", got)
	}
	if e.FocusPosition() != 2 {
		t.Fatalf("合并点插入符 %d want 2", e.FocusPosition())
	}
	e.Undo()

	// 第一行行尾 Delete：并入下一行，插入符不动。
	e.SetSelection(input.RangeAt(2))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if got := e.Value().Text; got != "aabb\ncc" {
		t.Fatalf("行尾删除合并 %q", got)
	}
	e.Undo()

	// 末行行首 Backspace：并入上一行。
	e.SetSelection(input.RangeAt(e.LineStart(2)))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	if got := e.Value().Text; got != "aa\nbbcc" {
		t.Fatalf("末行回并 %q", got)
	}
	if e.FocusPosition() != 5 {
		t.Fatalf("末行合并点插入符 %d want 5", e.FocusPosition())
	}

	// 全选删除：空文档、量程归零、条隐藏、占位回填。
	e.SelectAll()
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if e.Value().Text != "" {
		t.Fatalf("全选删除后应为空: %q", e.Value().Text)
	}
	if ta.scrollPx != 0 || ta.hOff != 0 || ta.scroller.Max != 0 || ta.hscroller.Max != 0 {
		t.Fatalf("清空后量程/偏移应归零: sy=%v hx=%v vmax=%v hmax=%v",
			ta.scrollPx, ta.hOff, ta.scroller.Max, ta.hscroller.Max)
	}
	if ta.sb.Visible() || ta.hb.Visible() {
		t.Fatal("清空后纵横条应隐藏")
	}
	if ta.innerW != ta.Width-2*ta.padX || ta.innerH != ta.Height-2*ta.padY {
		t.Fatalf("清空后应回填内边距: %.1fx%.1f", ta.innerW, ta.innerH)
	}
}

// TestLongLineNewlinePositions：横向已滚到两端时在行首/行尾回车，
// 横向必须归 0、新行窗口从行首起排版，插入符落新行行首。
func TestLongLineNewlinePositions(t *testing.T) {
	for _, c := range []struct {
		name string
		key  input.KeyCode
	}{
		{"行首回车", input.CodeHome},
		{"行尾回车", input.CodeEnd},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, ta, e := mountLongArea(t)
			e.SetValue(input.EditingValue{Text: longLine()})
			focusTA(r, ta)
			r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: c.key})
			if c.key == input.CodeHome && ta.hOff != 0 {
				t.Fatalf("Home 后应贴左: %v", ta.hOff)
			}
			if c.key == input.CodeEnd && ta.hOff <= 0 {
				t.Fatalf("End 后应贴右: %v", ta.hOff)
			}
			typeEnter(r)
			if e.LineCount() != 2 {
				t.Fatalf("回车应拆两行: %d", e.LineCount())
			}
			if got := e.FocusPosition(); got != e.LineStart(1) {
				t.Fatalf("插入符应在第二行行首: %d", got)
			}
			if ta.hOff != 0 || ta.hscroller.Value != 0 {
				t.Fatalf("回车后横向应归 0: %v/%v", ta.hOff, ta.hscroller.Value)
			}
			span, ok := ta.winSpan[1]
			if !ok || span[0] != 0 {
				t.Fatalf("新行窗口应从 rune 0 起: %v ok=%v", span, ok)
			}
			assertLineWindow(t, ta, 1)
		})
	}
}

// barThumbCenter 按滚动条当前状态计算滑块中心的根坐标（不依赖
// 只读 paint-offset 的 BoundsInRoot）。
func barThumbCenter(bar *Scrollbar) geom.Point {
	pos, length := bar.thumbGeometry()
	tb := bar.track.BoundsInRoot()
	if bar.Axis == scene.Vertical {
		return geom.Pt(tb.Min.X+tb.W()/2, tb.Min.Y+pos+length/2)
	}
	return geom.Pt(tb.Min.X+pos+length/2, tb.Min.Y+tb.H()/2)
}

// dragBarBy 在滚动条滑块中心按下并位移 (dx,dy)（根坐标）。
func dragBarBy(r *controlRig, bar *Scrollbar, dx, dy float32) {
	c := barThumbCenter(bar)
	p0 := geom.Pt(c.X, c.Y)
	p1 := geom.Pt(c.X+dx, c.Y+dy)
	t0 := time.Now()
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: p0, PosRoot: p0, Time: t0})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: p1, PosRoot: p1, Time: t0.Add(16 * time.Millisecond)})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: p1, PosRoot: p1, Time: t0.Add(32 * time.Millisecond)})
}

// TestHorizontalScrollbarPositions：横向滑块拖到右端/左端 clamp、
// 轨道左右两侧点击翻页；拖动翻页不改变编辑器光标/选区。
func TestHorizontalScrollbarPositions(t *testing.T) {
	r, ta := mountAt(t, longLine(), 360, 160)
	e := ta.Editor()
	focusTA(r, ta)
	ta.refresh()
	bar := ta.hscroller
	if bar.Max <= 0 {
		t.Fatalf("长行应有横向量程: max=%v", bar.Max)
	}
	// 拖到右端。
	dragBarBy(r, bar, (bar.trackLen-bar.thumbLen)*2, 0)
	if ta.hOff != maxHOff(ta) || bar.Value != bar.Max {
		t.Fatalf("拖到右端未 clamp: hOff=%v/%v value=%v/%v", ta.hOff, maxHOff(ta), bar.Value, bar.Max)
	}
	// 轨道左侧点击：回退一页，不动光标/选区。
	selBefore, posBefore := e.Selection(), e.FocusPosition()
	track := ta.hb.BoundsInRoot()
	px, py := track.Min.X+4, track.Min.Y+track.H()/2
	t0 := time.Now()
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0.Add(16 * time.Millisecond)})
	if ta.hOff >= maxHOff(ta) {
		t.Fatalf("轨道左翻未回退: %v", ta.hOff)
	}
	if e.Selection() != selBefore || e.FocusPosition() != posBefore {
		t.Fatal("横向轨道翻页不应改变光标/选区")
	}
	// 拖回左端。
	dragBarBy(r, bar, -(bar.trackLen-bar.thumbLen)*2, 0)
	if ta.hOff != 0 {
		t.Fatalf("拖回左端未 clamp: %v", ta.hOff)
	}
	// 轨道右侧点击：前进一页（视口宽）。
	track = ta.hb.BoundsInRoot()
	px = track.Max.X - 4
	py = track.Min.Y + track.H()/2
	t0 = time.Now()
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0.Add(16 * time.Millisecond)})
	if want := ta.innerW; ta.hOff < want-40 || ta.hOff > want+40 {
		t.Fatalf("轨道右翻应约一页: hOff=%v want≈%v", ta.hOff, want)
	}
}

// TestThumbMidWindowConsistency：纵横滑块都拖到中段，偏移与滑块值一致；
// 顶部可见行的窗口区间、节点 X 与模型/偏移自洽；光标/选区不被拖动改变。
func TestThumbMidWindowConsistency(t *testing.T) {
	line := longLine()
	var sb strings.Builder
	for i := 0; i < 30; i++ {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(line)
	}
	r, ta := mountAt(t, sb.String(), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	ta.refresh()
	selBefore, posBefore := e.Selection(), e.FocusPosition()
	vbar, hbar := ta.scroller, ta.hscroller
	dragBarBy(r, vbar, 0, (vbar.trackLen-vbar.thumbLen)*0.5)
	wantV := maxScrollPx(ta) * 0.5
	if d := ta.scrollPx - wantV; d < -ta.lineH || d > ta.lineH {
		t.Fatalf("纵向中段: scrollPx=%v want≈%v", ta.scrollPx, wantV)
	}
	dragBarBy(r, hbar, (hbar.trackLen-hbar.thumbLen)*0.5, 0)
	wantH := maxHOff(ta) * 0.5
	if d := ta.hOff - wantH; d < -40 || d > 40 {
		t.Fatalf("横向中段: hOff=%v want≈%v", ta.hOff, wantH)
	}
	if e.Selection() != selBefore || e.FocusPosition() != posBefore {
		t.Fatal("拖动滚动条不应改变光标/选区")
	}
	top := ta.TopLine()
	assertLineWindow(t, ta, top)
	spanW := ta.winSpan[top]
	_, cum := ta.hLine(top)
	if wantX := cum[spanW[0]] - ta.hOff; ta.nodeX[top] < wantX-0.5 || ta.nodeX[top] > wantX+0.5 {
		t.Fatalf("行 %d 节点 X=%v want %v（窗口/偏移不自洽）", top, ta.nodeX[top], wantX)
	}
	if vbar.Value != ta.scrollPx || hbar.Value != ta.hOff {
		t.Fatalf("滑块值与偏移不一致: v=%v/%v h=%v/%v", vbar.Value, ta.scrollPx, hbar.Value, ta.hOff)
	}
}

// TestLongLinePasteThenLayoutKeepsThumb：粘贴长行后横向滑块必须贴右；
// 之后再发生一次布局（横条出现引起的内部重排），滑块不得按旧布局位置
// 回弹到最左（真实窗实证：Value 正确但节点 offset 被布局重算回 0）。
func TestLongLinePasteThenLayoutKeepsThumb(t *testing.T) {
	r, ta := mountAt(t, "", 760, 140)
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	line := "第 00001 行：" + strings.Repeat("长行文本虚拟化布局abcdefg0123456789;", 166)
	e.Clipboard.WriteText(line)
	focusTA(r, ta)
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV, Mods: input.ModControl})
	if ta.hscroller.Value != ta.hOff || ta.hOff <= 0 {
		t.Fatalf("粘贴后滑块值未跟随: %v/%v", ta.hscroller.Value, ta.hOff)
	}
	ta.refresh()
	thumbAt := func() float32 { return ta.hscroller.thumb.BoundsInRoot().Center().X }
	before := thumbAt()
	// 触发一次容器布局：真实窗中横条出现会缩视口并重排。
	r.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))
	ta.refresh()
	after := thumbAt()
	track := ta.hb.BoundsInRoot()
	if after <= track.Min.X+track.W()/2 {
		t.Fatalf("布局后滑块回弹到左端: before=%.1f after=%.1f track=%.0f..%.0f",
			before, after, track.Min.X, track.Max.X)
	}
	if ta.hscroller.Value != ta.hOff {
		t.Fatalf("布局后滑块值漂移: %v/%v", ta.hscroller.Value, ta.hOff)
	}
}

func manyLines(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "第 %03d 行 内容\n", i+1)
	}
	return sb.String()
}

// TestVerticalScrollbarPositions：滚动条顶/底 clamp、拖滑块到两端、
// 轨道点击在滑块上方/下方（不动光标/选区）。
func TestVerticalScrollbarPositions(t *testing.T) {
	r, ta := mountAt(t, manyLines(100), 360, 140)
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	// 滚轮到底/到顶 clamp。
	for i := 0; i < 200; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
	}
	if ta.scrollPx != maxScrollPx(ta) || ta.scroller.Value != ta.scroller.Max {
		t.Fatalf("滚轮到底未 clamp: px=%v max=%v", ta.scrollPx, maxScrollPx(ta))
	}
	for i := 0; i < 200; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(20, 20)})
	}
	if ta.scrollPx != 0 {
		t.Fatalf("滚轮到顶未 clamp: %v", ta.scrollPx)
	}
	// 拖滑块到下端/上端。
	bar := ta.scroller
	span := bar.trackLen - bar.thumbLen
	dragBarBy(r, bar, 0, span*2)
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("拖滑块到底未 clamp: %v want %v", ta.scrollPx, maxScrollPx(ta))
	}
	// 轨道点击（滑块上方）：回到更小偏移，且不改光标/选区。
	track := ta.sb.BoundsInRoot()
	selBefore := e.Selection()
	posBefore := e.FocusPosition()
	px := track.Min.X + track.W()/2
	py := track.Min.Y + 4
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: time.Now()})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: time.Now().Add(16 * time.Millisecond)})
	if ta.scrollPx >= maxScrollPx(ta) {
		t.Fatalf("轨道上翻未减小偏移: %v", ta.scrollPx)
	}
	if e.Selection() != selBefore || e.FocusPosition() != posBefore {
		t.Fatal("轨道翻页不应改变编辑器光标/选区")
	}
	// Ctrl+End / Ctrl+Home 与量程一致。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModControl})
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("Ctrl+End 未到末尾: %v", ta.scrollPx)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome, Mods: input.ModControl})
	if ta.scrollPx != 0 {
		t.Fatalf("Ctrl+Home 未回顶: %v", ta.scrollPx)
	}
}

// TestScrollCornersLongDoc：长行文档的四个角落与两端 clamp：
// 顶左/顶右/底左/底右的 hOff/scrollPx/滑块一致，滚轮在角上不越界。
func TestScrollCornersLongDoc(t *testing.T) {
	line := longLine()
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(line)
	}
	r, ta := mountAt(t, sb.String(), 360, 140)
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	maxV, maxH := maxScrollPx(ta), maxHOff(ta)
	if maxV <= 0 || maxH <= 0 {
		t.Fatalf("应与横纵量程均非零: v=%v h=%v", maxV, maxH)
	}
	// 顶左。
	e.SetSelection(input.RangeAt(0))
	ta.refresh()
	if ta.scrollPx != 0 || ta.hOff != 0 {
		t.Fatalf("顶左偏移: v=%v h=%v", ta.scrollPx, ta.hOff)
	}
	// 顶右：首行 End。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	if ta.scrollPx != 0 || ta.hOff != maxHOff(ta) {
		t.Fatalf("顶右偏移: v=%v h=%v want h=%v", ta.scrollPx, ta.hOff, maxHOff(ta))
	}
	// 底右：Ctrl+End（文档末尾 = 末行行尾）。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModControl})
	if ta.scrollPx != maxScrollPx(ta) || ta.hOff != maxHOff(ta) {
		t.Fatalf("底右偏移: v=%v h=%v", ta.scrollPx, ta.hOff)
	}
	if ta.scroller.Value != ta.scroller.Max || ta.hscroller.Value != ta.hscroller.Max {
		t.Fatalf("底右滑块未到底: v=%v/%v h=%v/%v",
			ta.scroller.Value, ta.scroller.Max, ta.hscroller.Value, ta.hscroller.Max)
	}
	// 底左：Home（末行行首）→ 横向归 0，纵向保持末尾。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome})
	if ta.scrollPx != maxScrollPx(ta) || ta.hOff != 0 {
		t.Fatalf("底左偏移: v=%v h=%v", ta.scrollPx, ta.hOff)
	}
	// 回到底右再验证角上滚轮越界 clamp：继续下滚/右滚不变。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(60, 0), Pos: geom.Pt(20, 20)})
	if ta.scrollPx != maxScrollPx(ta) || ta.hOff != maxHOff(ta) {
		t.Fatalf("角上滚轮越界: v=%v h=%v", ta.scrollPx, ta.hOff)
	}
	// 左上回零。
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(20, 20)})
	if ta.scrollPx >= maxScrollPx(ta) {
		t.Fatalf("上滚未减小: %v", ta.scrollPx)
	}
	// 可见行窗口与模型一致（横向中段时抽查首行可见行）。
	top := ta.TopLine()
	assertLineWindow(t, ta, top)
}

// TestTextControlReplaceAndUndo：全选键入替换→短内容条隐藏、量程归零；
// 撤销恢复多行与条/量程（可增可减）。
func TestTextControlReplaceAndUndo(t *testing.T) {
	doc := manyLines(20)
	r, ta := mountAt(t, doc, 360, 100)
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	if !ta.sb.Visible() || ta.needV == false {
		t.Fatal("多行溢出应显示纵向条")
	}
	e.SelectAll()
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "Z"})
	if got := e.Value().Text; got != "Z" {
		t.Fatalf("全选替换 %q", got)
	}
	if ta.scrollPx != 0 || ta.hOff != 0 || ta.sb.Visible() || ta.hb.Visible() {
		t.Fatalf("替换为短内容后条/偏移应复位: sy=%v hx=%v sb=%v hb=%v",
			ta.scrollPx, ta.hOff, ta.sb.Visible(), ta.hb.Visible())
	}
	if ta.innerW != ta.Width-2*ta.padX || ta.innerH != ta.Height-2*ta.padY {
		t.Fatal("替换为短内容后应回填内边距")
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if e.Value().Text != doc {
		t.Fatal("撤销未恢复原文")
	}
	ta.refresh()
	if !ta.sb.Visible() || ta.scroller.Max <= 0 {
		t.Fatalf("撤销后纵向条/量程应恢复: max=%v", ta.scroller.Max)
	}
	if ta.scrollPx < 0 || ta.scrollPx > maxScrollPx(ta)+0.5 {
		t.Fatalf("撤销后偏移越界: %v", ta.scrollPx)
	}
}
