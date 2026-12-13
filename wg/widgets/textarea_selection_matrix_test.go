package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// T2 选区/鼠标/右键菜单矩阵：单击定位、拖选（正反/跨行/跨空行/视口外）、
// Shift+单击扩展、双击按词/三击按行拖动、选区边界与复制/剪切、选区绘制
// 映射、深滚动完整性、右键菜单锚点/启用态/点击一次。事件全部注入，不 sleep。

// taDown/taMove/taUp 是指针原语（Pos 即控件局部坐标，控件位于 rig 原点）。
func taDown(r *controlRig, p geom.Point, cc int, mods input.Modifiers) {
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, ClickCount: cc, Mods: mods, Pos: p, PosRoot: p, Time: time.Now()})
}

func taMove(r *controlRig, p geom.Point) {
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: time.Now()})
}

func taUp(r *controlRig, p geom.Point) {
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: p, PosRoot: p, Time: time.Now()})
}

func taRightClick(r *controlRig, p geom.Point) {
	t0 := time.Now()
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonRight, ClickCount: 1, Pos: p, PosRoot: p, Time: t0})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: p, PosRoot: p, Time: t0.Add(16 * time.Millisecond)})
}

// taDrag 完整拖选：按下 → 两次移动 → 抬起。
func taDrag(r *controlRig, from, to geom.Point) {
	taDown(r, from, 1, 0)
	taMove(r, geom.Pt((from.X+to.X)/2, (from.Y+to.Y)/2))
	taMove(r, to)
	taUp(r, to)
}

// taCol 返回某行第 col 列的局部 x（列按文本前缀宽度取，右偏 1px 保证落在 col）。
func taCol(ta *TextArea, lineText string, col int) float32 {
	return ta.padX + textWidth(lineText, col, ta.font) + 1
}

func taLineY(ta *TextArea, line int) float32 {
	return ta.padY + ta.lineH*(float32(line)+0.5)
}

// TestTextAreaClickMatrix 单击落点：文本区/行尾右侧/空行/最后空行/内边距，
// 外部点击不动光标，已有选区被折叠。
func TestTextAreaClickMatrix(t *testing.T) {
	r, ta := mountTA(t, "abcdef\n\ncd")
	e := ta.Editor()
	lines := []string{"abcdef", "", "cd"}
	// 文本区：第 0 行第 3 列。
	r.click(taCol(ta, lines[0], 3), taLineY(ta, 0))
	if e.LineOf(e.FocusPosition()) != 0 || e.FocusPosition() != 3 {
		t.Fatalf("文本区点击落点 %d", e.FocusPosition())
	}
	// 已有选区：单击折叠为空选区。
	e.SetSelection(input.RangeOf(0, 4))
	r.click(taCol(ta, lines[0], 3), taLineY(ta, 0))
	if !e.Selection().IsEmpty() {
		t.Fatalf("单击应折叠选区: %v", e.Selection())
	}
	// 行尾右侧：落行尾。
	r.click(ta.padX+330, taLineY(ta, 0))
	if got := e.FocusPosition(); got != e.LineEnd(0) {
		t.Fatalf("行尾右侧点击 %d，期望 %d", got, e.LineEnd(0))
	}
	// 空行：落行首。
	r.click(taCol(ta, lines[1], 0), taLineY(ta, 1))
	if got := e.FocusPosition(); got != e.LineStart(1) || !e.Selection().IsEmpty() {
		t.Fatalf("空行点击 %d（行首 %d）", got, e.LineStart(1))
	}
	// 最后空行（末尾 \n 之后）。
	r2, ta2 := mountTA(t, "ab\n")
	e2 := ta2.Editor()
	r2.click(ta2.padX+2, taLineY(ta2, 1))
	if got := e2.FocusPosition(); got != e2.LineStart(1) {
		t.Fatalf("最后空行点击 %d，期望 %d", got, e2.LineStart(1))
	}
	// 内边距：落第 0 行行首。
	r.click(2, 2)
	if got := e.FocusPosition(); got != 0 {
		t.Fatalf("内边距点击 %d，期望 0", got)
	}
	// 控件外部：不改光标/选区。
	e.SetSelection(input.RangeOf(1, 3))
	before := e.FocusPosition()
	r.click(390, 290)
	if e.FocusPosition() != before || e.Selection() != input.RangeOf(1, 3) {
		t.Fatalf("外部点击改了光标/选区: pos=%d sel=%v", e.FocusPosition(), e.Selection())
	}
}

// TestTextAreaDragSelection 拖选：正向/反向/跨行/跨空行/拖出控件释放/PointerCancel。
func TestTextAreaDragSelection(t *testing.T) {
	// 正向。
	r, ta := mountTA(t, "abcdef")
	e := ta.Editor()
	taDrag(r, geom.Pt(taCol(ta, "abcdef", 1), taLineY(ta, 0)), geom.Pt(taCol(ta, "abcdef", 5), taLineY(ta, 0)))
	if sel := e.Selection(); sel != input.RangeOf(1, 5) {
		t.Fatalf("正向拖选 %v", sel)
	}
	if got := selectedText(e); got != "bcde" {
		t.Fatalf("正向拖选文本 %q", got)
	}
	// 反向：焦点在左端。
	taDrag(r, geom.Pt(taCol(ta, "abcdef", 5), taLineY(ta, 0)), geom.Pt(taCol(ta, "abcdef", 1), taLineY(ta, 0)))
	if sel := e.Selection(); sel != input.RangeOf(1, 5) || e.FocusPosition() != 1 {
		t.Fatalf("反向拖选 %v focus=%d", sel, e.FocusPosition())
	}
	// 跨行。
	r2, ta2 := mountTA(t, "abc\ndef\nghi")
	e2 := ta2.Editor()
	taDrag(r2, geom.Pt(taCol(ta2, "abc", 1), taLineY(ta2, 0)), geom.Pt(taCol(ta2, "ghi", 1), taLineY(ta2, 2)))
	if sel := e2.Selection(); sel != input.RangeOf(1, e2.LineStart(2)+1) {
		t.Fatalf("跨两行拖选 %v", sel)
	}
	if got := selectedText(e2); got != "bc\ndef\ng" {
		t.Fatalf("跨两行拖选文本 %q", got)
	}
	// 跨空行。
	r3, ta3 := mountTA(t, "ab\n\ncd")
	e3 := ta3.Editor()
	taDrag(r3, geom.Pt(taCol(ta3, "ab", 1), taLineY(ta3, 0)), geom.Pt(taCol(ta3, "cd", 1), taLineY(ta3, 2)))
	if got := selectedText(e3); got != "b\n\nc" {
		t.Fatalf("跨空行拖选 %q", got)
	}
	// 拖出控件后释放：捕获路径仍把 Up 交给控件，拖选结束且选区保留。
	r4, ta4 := mountTA(t, "abc\ndef")
	e4 := ta4.Editor()
	taDown(r4, geom.Pt(taCol(ta4, "abc", 1), taLineY(ta4, 0)), 1, 0)
	taMove(r4, geom.Pt(taCol(ta4, "def", 2), taLineY(ta4, 1)))
	out := geom.Pt(390, 250)
	taUp(r4, out)
	sel := e4.Selection()
	if sel.IsEmpty() {
		t.Fatal("拖出控件后释放丢失选区")
	}
	taMove(r4, geom.Pt(taCol(ta4, "def", 3), taLineY(ta4, 1)))
	if e4.Selection() != sel {
		t.Fatal("抬起后的移动不应继续扩展选区")
	}
	// PointerCancel：停止拖选，选区保留，后续移动不再扩展。
	taDown(r4, geom.Pt(taCol(ta4, "abc", 0), taLineY(ta4, 0)), 1, 0)
	taMove(r4, geom.Pt(taCol(ta4, "def", 1), taLineY(ta4, 1)))
	r4.disp.Pointer(&input.PointerEvent{Kind: input.PointerCancel, Pointer: input.MousePointer,
		Pos: geom.Pt(390, 250), PosRoot: geom.Pt(390, 250), Time: time.Now()})
	cancelSel := e4.Selection()
	taMove(r4, geom.Pt(taCol(ta4, "def", 3), taLineY(ta4, 1)))
	if e4.Selection() != cancelSel {
		t.Fatal("PointerCancel 后仍继续扩展选区")
	}
}

// TestTextAreaDragAutoScrollPostsToUI 拖选自动滚动的重复步进只允许"投递到
// UI 线程"：定时器线程直接改模型/场景会与 UI 线程并发读写节点表
// （真窗 fatal: concurrent map read and map write，反馈 textarea-drag-autoscroll-race）。
func TestTextAreaDragAutoScrollPostsToUI(t *testing.T) {
	r := newControlRig()
	posted := make(chan func(), 8)
	r.ctx.PostUI = func(fn func()) { posted <- fn }
	r.ctx.RequestFrame = func() {}
	ta := NewTextArea("")
	ta.Value = manyLines(60)
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	e := ta.Editor()
	ta.dragRepeat = time.Millisecond // 让重复定时器快速触发
	taDown(r, geom.Pt(ta.padX+2, taLineY(ta, 0)), 1, 0)
	below := geom.Pt(ta.padX+2, ta.padY+ta.innerH+40)
	taMove(r, below) // 首次步进 + 启动停留重复
	baseScroll, baseEnd := ta.scrollPx, e.Selection().End
	select {
	case fn := <-posted:
		// 定时器线程只允许投递：回调执行前不得有任何状态变化。
		if ta.scrollPx != baseScroll || e.Selection().End != baseEnd {
			t.Fatalf("定时器线程直接改了状态（竞态根因）: scroll %v->%v end %d->%d",
				baseScroll, ta.scrollPx, baseEnd, e.Selection().End)
		}
		fn() // 模拟 UI 线程执行投递的 tick
		if ta.scrollPx <= baseScroll || e.Selection().End <= baseEnd {
			t.Fatalf("投递的 tick 未步进: scroll %v end %d", ta.scrollPx, e.Selection().End)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("重复步进未投递到 UI 线程（定时器线程直接执行会崩溃）")
	}
	taUp(r, below)
	ta.stopDragScroll()
	if ta.dragTimer != nil {
		t.Fatal("抬起后重复定时器未停止")
	}
}

// TestTextAreaDragAutoScroll 拖选视口外自动滚动（GAP-DRAG-AUTOSCROLL）：
// 每次越界移动步进一行/24px（帧/定时器驱动的重复同一入口），选区焦点
// 投影到视口边缘；到量程夹紧；指针停在外侧时由 dragScrollTick 继续步进。
func TestTextAreaDragAutoScroll(t *testing.T) {
	r, ta := mountTA(t, manyLines(60))
	e := ta.Editor()
	start := geom.Pt(ta.padX+2, taLineY(ta, 0))
	taDown(r, start, 1, 0)
	below := geom.Pt(ta.padX+2, ta.padY+ta.innerH+40)
	taMove(r, below)
	if ta.scrollPx != ta.lineH {
		t.Fatalf("一次越界移动应步进一行: scrollPx=%v lineH=%v", ta.scrollPx, ta.lineH)
	}
	firstEnd := e.Selection().End
	for i := 0; i < 5; i++ {
		taMove(r, below)
	}
	if want := 6 * ta.lineH; ta.scrollPx != want {
		t.Fatalf("六次越界移动 scrollPx=%v want %v", ta.scrollPx, want)
	}
	if e.Selection().End <= firstEnd {
		t.Fatalf("继续拖出应继续扩展: %d -> %d", firstEnd, e.Selection().End)
	}
	// 越界移动与指针停留共用同一步进入口：无移动时 tick 继续步进。
	beforeTick := ta.scrollPx
	ta.dragScrollTick()
	if ta.scrollPx != beforeTick+ta.lineH {
		t.Fatalf("停留 tick 未步进: %v -> %v", beforeTick, ta.scrollPx)
	}
	ta.dragScrollTick()
	if ta.scrollPx != beforeTick+2*ta.lineH {
		t.Fatalf("连续 tick 未持续步进: %v", ta.scrollPx)
	}
	for i := 0; i < 140; i++ {
		taMove(r, below)
	}
	if want := maxScrollPx(ta); ta.scrollPx != want {
		t.Fatalf("自动滚动应在底部夹紧: %v want %v", ta.scrollPx, want)
	}
	if line := e.LineOf(e.Selection().End); line != e.LineCount()-1 {
		t.Fatalf("拖到底选区终点应到末行: %d", line)
	}
	// 向上拖回顶部外侧：逐行回滚，到顶夹紧且焦点回到文首。
	above := geom.Pt(ta.padX+2, ta.padY-40)
	for i := 0; i < 140; i++ {
		taMove(r, above)
	}
	if ta.scrollPx != 0 {
		t.Fatalf("向上自动滚动应回顶: %v", ta.scrollPx)
	}
	if e.Selection().End != 0 {
		t.Fatalf("拖回文首外选区焦点 %d，期望 0", e.Selection().End)
	}
	taUp(r, above)

	// 水平：拖到右缘外，每次步进 24px，按 hOff 继续扩展。
	line := strings.Repeat("abcdefghij", 10) // ≈700px，视口内溢出
	r2, ta2 := mountTA(t, line)
	e2 := ta2.Editor()
	ta2.refresh()
	if ta2.maxLineW <= ta2.innerW {
		t.Fatalf("长行应溢出视口: maxW=%v innerW=%v", ta2.maxLineW, ta2.innerW)
	}
	rowY := taLineY(ta2, 0)
	taDown(r2, geom.Pt(ta2.padX+2, rowY), 1, 0)
	right := geom.Pt(ta2.padX+ta2.innerW+40, rowY)
	taMove(r2, right)
	if ta2.hOff != taDragStepH {
		t.Fatalf("一次右缘外移动应步进 %v: hOff=%v", taDragStepH, ta2.hOff)
	}
	firstCol := e2.Selection().End
	for i := 0; i < 5; i++ {
		taMove(r2, right)
	}
	if want := float32(6) * taDragStepH; ta2.hOff != want {
		t.Fatalf("六次越界移动 hOff=%v want %v", ta2.hOff, want)
	}
	if e2.Selection().End <= firstCol {
		t.Fatalf("继续拖出应继续扩展: %d -> %d", firstCol, e2.Selection().End)
	}
	for i := 0; i < 60; i++ {
		taMove(r2, right)
	}
	if want := maxHOff(ta2); ta2.hOff != want {
		t.Fatalf("水平自动滚动应夹到行尾: %v want %v", ta2.hOff, want)
	}
	if got := e2.Selection().End; got != e2.LineEnd(0) {
		t.Fatalf("水平拖到行尾选区终点 %d，期望 %d", got, e2.LineEnd(0))
	}
	taUp(r2, right)
	if ta2.dragTimer != nil {
		t.Fatal("抬起后仍在自动滚动")
	}
}

// TestTextAreaClickShiftExtend Shift+单击从锚点扩展（GAP-SHIFT-CLICK）。
func TestTextAreaClickShiftExtend(t *testing.T) {
	r, ta := mountTA(t, "abcdefgh\nijkl")
	e := ta.Editor()
	line0 := "abcdefgh"
	// 先单击第 2 列（锚点），Shift+单击第 6 列。
	r.click(taCol(ta, line0, 2), taLineY(ta, 0))
	taDown(r, geom.Pt(taCol(ta, line0, 6), taLineY(ta, 0)), 1, input.ModShift)
	taUp(r, geom.Pt(taCol(ta, line0, 6), taLineY(ta, 0)))
	if sel := e.Selection(); sel != input.RangeOf(2, 6) {
		t.Fatalf("Shift+单击扩选 %v", sel)
	}
	if e.FocusPosition() != 6 {
		t.Fatalf("Shift+单击焦点 %d", e.FocusPosition())
	}
	// 反向：单击第 6 列后 Shift+单击第 2 列。
	r.click(taCol(ta, line0, 6), taLineY(ta, 0))
	taDown(r, geom.Pt(taCol(ta, line0, 2), taLineY(ta, 0)), 1, input.ModShift)
	taUp(r, geom.Pt(taCol(ta, line0, 2), taLineY(ta, 0)))
	if sel := e.Selection(); sel != input.RangeOf(2, 6) || e.FocusPosition() != 2 {
		t.Fatalf("反向 Shift+单击 %v focus=%d", sel, e.FocusPosition())
	}
	// Shift+单击后继续拖动：从锚点继续扩展。
	r.click(taCol(ta, line0, 2), taLineY(ta, 0))
	taDown(r, geom.Pt(taCol(ta, line0, 4), taLineY(ta, 0)), 1, input.ModShift)
	taMove(r, geom.Pt(taCol(ta, line0, 7), taLineY(ta, 0)))
	taUp(r, geom.Pt(taCol(ta, line0, 7), taLineY(ta, 0)))
	if sel := e.Selection(); sel != input.RangeOf(2, 7) {
		t.Fatalf("Shift+单击后拖动 %v", sel)
	}
}

// TestTextAreaPointerWordLineDrag 双击按词/三击按行拖动扩展；双击词类别、
// 双击行尾/空行、三击空行/末行语义。
func TestTextAreaPointerWordLineDrag(t *testing.T) {
	// 双击词类别：连续非空白 = 一词（下划线/点号/数字/CJK/emoji 均不断词）。
	doc := "foo_bar a.b 123 中文 😀x"
	r, ta := mountTA(t, doc)
	e := ta.Editor()
	lineY := taLineY(ta, 0)
	words := []struct {
		col  int
		want string
	}{
		{0, "foo_bar"}, {8, "a.b"}, {12, "123"}, {16, "中文"}, {19, "😀x"},
	}
	for _, w := range words {
		r.clickCount(2, taCol(ta, doc, w.col), lineY)
		if got := selectedText(e); got != w.want {
			t.Fatalf("双击第 %d 列选中 %q，期望 %q", w.col, got, w.want)
		}
	}
	// 双击行尾（文本右侧）：选中最后一个词。
	r.clickCount(2, ta.padX+330, lineY)
	if got := selectedText(e); got != "😀x" {
		t.Fatalf("双击行尾选中 %q", got)
	}
	// 双击空行：折叠为行首光标。
	r2, ta2 := mountTA(t, "ab\n\ncd")
	e2 := ta2.Editor()
	r2.clickCount(2, taCol(ta2, "", 0), taLineY(ta2, 1))
	if got := e2.FocusPosition(); got != e2.LineStart(1) || !e2.Selection().IsEmpty() {
		t.Fatalf("双击空行 %d sel=%v", got, e2.Selection())
	}

	// 双击后拖动：按词扩展。
	r3, ta3 := mountTA(t, "hello world\nnext")
	e3 := ta3.Editor()
	r3.clickCount(2, taCol(ta3, "hello world", 0), taLineY(ta3, 0))
	if got := selectedText(e3); got != "hello" {
		t.Fatalf("双击选词 %q", got)
	}
	taDown(r3, geom.Pt(taCol(ta3, "hello world", 0), taLineY(ta3, 0)), 2, 0)
	taMove(r3, geom.Pt(taCol(ta3, "hello world", 8), taLineY(ta3, 0)))
	taUp(r3, geom.Pt(taCol(ta3, "hello world", 8), taLineY(ta3, 0)))
	if got := selectedText(e3); got != "hello world" {
		t.Fatalf("双击拖动应按词扩展: %q", got)
	}
	// 反向双击拖动：从 world 拖回 hello。
	r3.clickCount(2, taCol(ta3, "hello world", 8), taLineY(ta3, 0))
	taDown(r3, geom.Pt(taCol(ta3, "hello world", 8), taLineY(ta3, 0)), 2, 0)
	taMove(r3, geom.Pt(taCol(ta3, "hello world", 2), taLineY(ta3, 0)))
	taUp(r3, geom.Pt(taCol(ta3, "hello world", 2), taLineY(ta3, 0)))
	if sel := e3.Selection(); sel != input.RangeOf(0, 11) {
		t.Fatalf("反向双击拖动 %v", sel)
	}

	// 三击选行：非空/空行/末行。
	r4, ta4 := mountTA(t, "aa\n\nbb")
	e4 := ta4.Editor()
	r4.clickCount(3, taCol(ta4, "aa", 0), taLineY(ta4, 0))
	if got := selectedText(e4); got != "aa" {
		t.Fatalf("三击非空行 %q", got)
	}
	r4.clickCount(3, taCol(ta4, "", 0), taLineY(ta4, 1))
	if e4.FocusPosition() != e4.LineStart(1) || !e4.Selection().IsEmpty() {
		t.Fatalf("三击空行 %d sel=%v", e4.FocusPosition(), e4.Selection())
	}
	r4.clickCount(3, taCol(ta4, "bb", 0), taLineY(ta4, 2))
	if got := selectedText(e4); got != "bb" {
		t.Fatalf("三击末行 %q", got)
	}

	// 三击后拖动：按行扩展（向下、向上回折）。
	r5, ta5 := mountTA(t, "aa\nbb\ncc")
	e5 := ta5.Editor()
	taDown(r5, geom.Pt(taCol(ta5, "aa", 0), taLineY(ta5, 0)), 3, 0)
	taMove(r5, geom.Pt(taCol(ta5, "bb", 1), taLineY(ta5, 1)))
	if sel := e5.Selection(); sel != input.RangeOf(0, e5.LineEnd(1)) {
		t.Fatalf("三击拖动应扩到行尾: %v", sel)
	}
	taMove(r5, geom.Pt(taCol(ta5, "cc", 1), taLineY(ta5, 2)))
	if sel := e5.Selection(); sel != input.RangeOf(0, e5.LineEnd(2)) {
		t.Fatalf("三击拖动到末行 %v", sel)
	}
	taMove(r5, geom.Pt(taCol(ta5, "aa", 1), taLineY(ta5, 0)))
	if sel := e5.Selection(); sel != input.RangeOf(0, e5.LineEnd(0)) {
		t.Fatalf("三击拖回锚点行 %v", sel)
	}
	taUp(r5, geom.Pt(taCol(ta5, "aa", 1), taLineY(ta5, 0)))
}

// TestTextAreaSelectionBoundary 跨行选区含换行、行尾选区不含下一行；
// 复制/剪切结果与行数；滚轮/滚动条不改选区。
func TestTextAreaSelectionBoundary(t *testing.T) {
	r, ta := mountTA(t, "ab\ncd\nef")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	r.click(ta.padX+1, taLineY(ta, 0)) // 键盘命令需要焦点
	// 跨行选区包含内部换行。
	e.SetSelection(input.RangeOf(0, 5)) // "ab\ncd"
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeC, Mods: input.ModControl})
	if txt, _ := e.Clipboard.ReadText(); txt != "ab\ncd" || strings.Count(txt, "\n") != 1 {
		t.Fatalf("跨行复制 %q", txt)
	}
	// 行尾选区不吞换行。
	e.SetSelection(input.RangeOf(0, 2))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeC, Mods: input.ModControl})
	if txt, _ := e.Clipboard.ReadText(); txt != "ab" {
		t.Fatalf("行尾复制吞了换行: %q", txt)
	}
	// 跨行剪切：复制 + 删除，行合并；单步撤销。
	e.SetSelection(input.RangeOf(2, 5)) // "\ncd"
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeX, Mods: input.ModControl})
	if txt, _ := e.Clipboard.ReadText(); txt != "\ncd" {
		t.Fatalf("跨行剪切内容 %q", txt)
	}
	if e.Value().Text != "ab\nef" || e.LineCount() != 2 {
		t.Fatalf("跨行剪切后 %q lines=%d", e.Value().Text, e.LineCount())
	}
	e.Undo()
	if e.Value().Text != "ab\ncd\nef" {
		t.Fatalf("撤销剪切 %q", e.Value().Text)
	}

	// 滚轮与滚动条操作不改选区/光标。
	r2, ta2 := mountTA(t, manyLines(80))
	e2 := ta2.Editor()
	e2.SetSelection(input.RangeOf(e2.LineStart(2), e2.LineStart(3)))
	sel, pos := e2.Selection(), e2.FocusPosition()
	r2.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
	r2.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(20, 20)})
	if e2.Selection() != sel || e2.FocusPosition() != pos {
		t.Fatal("滚轮改变了选区/光标")
	}
	track := ta2.sb.BoundsInRoot()
	px, py := track.Min.X+track.W()/2, track.Max.Y-8
	t0 := time.Now()
	r2.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0})
	r2.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0.Add(16 * time.Millisecond)})
	if e2.Selection() != sel || e2.FocusPosition() != pos {
		t.Fatal("点滚动条改变了选区/光标")
	}
}

// TestTextAreaSelectionPaintMap 选区逐行映射到行节点（SelStart/SelEnd/颜色），
// 深滚动离开再回来后选区仍完整。
func TestTextAreaSelectionPaintMap(t *testing.T) {
	r, ta := mountTA(t, "abcdef\nghij\nkl")
	e := ta.Editor()
	r.click(ta.padX+1, taLineY(ta, 0))
	e.SetSelection(input.RangeOf(2, 9)) // 行0 [2,6)，行1 [0,2)
	n0, n1 := ta.nodes[0], ta.nodes[1]
	if n0 == nil || n0.Text() == nil || n1 == nil || n1.Text() == nil {
		t.Fatal("选区行缺少节点")
	}
	if s := n0.Text(); s.SelStart != 2 || s.SelEnd != 6 {
		t.Fatalf("行0选区映射 [%d,%d)，期望 [2,6)", s.SelStart, s.SelEnd)
	}
	if s := n1.Text(); s.SelStart != 0 || s.SelEnd != 2 {
		t.Fatalf("行1选区映射 [%d,%d)，期望 [0,2)", s.SelStart, s.SelEnd)
	}
	wantColor := ta.th.Color.Primary.WithAlpha(0x40)
	if n0.Text().SelectionColor != wantColor {
		t.Fatalf("选区色 %v，期望 %v", n0.Text().SelectionColor, wantColor)
	}

	// 深滚动离开选区行再回来：模型选区完整，节点重新带上选区映射。
	r2, ta2 := mountTA(t, manyLines(300))
	e2 := ta2.Editor()
	e2.SetSelection(input.RangeOf(e2.LineStart(250), e2.LineStart(252)))
	sel := e2.Selection()
	for i := 0; i < 60; i++ {
		r2.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(20, 20)})
	}
	if e2.Selection() != sel {
		t.Fatalf("滚动离开后选区变化: %v -> %v", sel, e2.Selection())
	}
	for i := 0; i < 60; i++ {
		r2.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
	}
	if e2.Selection() != sel {
		t.Fatalf("滚动回来后选区变化: %v", e2.Selection())
	}
	top := ta2.TopLine()
	if top > 250 || top+ta2.rowsVisible < 250 {
		t.Fatalf("视口未回到选区行附近: top=%d", top)
	}
	n := ta2.nodes[250]
	if n == nil || n.Text() == nil || n.Text().SelEnd <= n.Text().SelStart {
		t.Fatalf("回到选区行后节点未重建选区映射: %+v", n)
	}
}

// mountTAOverlay 挂载带 Overlay 的 TextArea（右键菜单集成用）。
func mountTAOverlay(t *testing.T, value string) (*controlRig, *TextArea, *overlay.Host) {
	t.Helper()
	r := newControlRig()
	h := overlay.New(overlay.Options{
		Viewport: func() geom.Rect { return geom.RectXYWH(0, 0, 400, 300) },
	})
	r.ctx.Overlay = h
	ta := NewTextArea("")
	ta.Value = value
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	return r, ta, h
}

// taMenuRows 返回当前菜单的四个行节点（构建顺序 = cut/copy/paste/select-all）。
func taMenuRows(t *testing.T, h *overlay.Host) []*scene.Node {
	t.Helper()
	es := h.Entries()
	if len(es) != 1 {
		t.Fatalf("浮层数 %d，期望 1", len(es))
	}
	var rows []*scene.Node
	es[0].Content().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "text-menu-item" {
			rows = append(rows, n)
		}
		return true
	})
	if len(rows) != 4 {
		t.Fatalf("菜单行数 %d，期望 4", len(rows))
	}
	return rows
}

// taRowDisabled 返回各菜单行禁用态（cut/copy/paste/select-all）。
func taRowDisabled(rows []*scene.Node) [4]bool {
	var out [4]bool
	for i, n := range rows {
		if i < 4 {
			out[i] = n.HitSpec().Disabled
		}
	}
	return out
}

// taClickRow 通过注册在行节点上的真实处理器点一下菜单项。
func taClickRow(t *testing.T, r *controlRig, n *scene.Node) bool {
	t.Helper()
	hh, ok := r.disp.Handler(n)
	if !ok || hh.Pointer == nil {
		t.Fatalf("菜单行未注册处理器")
	}
	p := geom.Pt(4, 4)
	return hh.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: time.Now()})
}

// TestTextAreaMenuStates 右键菜单：打开锚点/层带/关闭策略/贴边；四项启用态
// （无选区、有选区、剪贴板、只读、组合期）；选区内外光标语义；禁用无菜单。
func TestTextAreaMenuStates(t *testing.T) {
	r, ta, h := mountTAOverlay(t, "hello world")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	lineY := taLineY(ta, 0)
	// 无选区 + 空剪贴板：右键打开，光标落到点击点。
	p := geom.Pt(taCol(ta, "hello world", 2), lineY)
	taRightClick(r, p)
	es := h.Entries()
	if len(es) != 1 {
		t.Fatalf("右键未打开菜单: %d", len(es))
	}
	en := es[0]
	if en.Band != theme.BandPopup || en.Anchor.Kind != overlay.AnchorPoint || en.Anchor.Pt != p {
		t.Fatalf("菜单锚点错误: band=%v anchor=%+v p=%v", en.Band, en.Anchor, p)
	}
	if !en.Dismiss.Has(overlay.DismissOutsideClick) || !en.Dismiss.Has(overlay.DismissEsc) {
		t.Fatal("菜单应支持外部点击/Esc 关闭")
	}
	if en.Tag != "text-menu" {
		t.Fatalf("菜单 Tag=%q", en.Tag)
	}
	if e.FocusPosition() != 2 {
		t.Fatalf("右键应把光标落到点击点: %d", e.FocusPosition())
	}
	d := taRowDisabled(taMenuRows(t, h))
	if !d[0] || !d[1] || !d[2] || d[3] {
		t.Fatalf("无选区/空剪贴板启用态 cut/copy/paste/select-all=%v", d)
	}

	// 选区内右键：保留选区；cut/copy 可用、paste 仍禁用。
	e.SetSelection(input.RangeOf(0, 5))
	taRightClick(r, geom.Pt(taCol(ta, "hello world", 2), lineY))
	if e.Selection() != input.RangeOf(0, 5) {
		t.Fatalf("选区内右键应保留选区: %v", e.Selection())
	}
	d = taRowDisabled(taMenuRows(t, h))
	if d[0] || d[1] || !d[2] || d[3] {
		t.Fatalf("有选区启用态 %v", d)
	}

	// 剪贴板有内容：paste 可用。
	e.Clipboard.WriteText("x")
	taRightClick(r, geom.Pt(taCol(ta, "hello world", 2), lineY))
	d = taRowDisabled(taMenuRows(t, h))
	if d[2] {
		t.Fatal("剪贴板有内容时粘贴应可用")
	}

	// 选区外右键：光标落到点击点、选区折叠（菜单启用态随之变化）。
	taRightClick(r, geom.Pt(taCol(ta, "hello world", 8), lineY))
	if e.FocusPosition() != 8 || !e.Selection().IsEmpty() {
		t.Fatalf("选区外右键 pos=%d sel=%v", e.FocusPosition(), e.Selection())
	}
	d = taRowDisabled(taMenuRows(t, h))
	if !d[0] || !d[1] {
		t.Fatalf("折叠选区后 cut/copy 应禁用: %v", d)
	}

	// 贴边：右下角打开时菜单不越出视口。
	h.CloseAll(0)
	taRightClick(r, geom.Pt(350, 150))
	es = h.Entries()
	if len(es) != 1 {
		t.Fatal("贴边右键未打开菜单")
	}
	if rect := es[0].Placed().Rect; rect.Max.X > 400.5 || rect.Max.Y > 300.5 || rect.Min.X < -0.5 || rect.Min.Y < -0.5 {
		t.Fatalf("菜单越出视口: %v", rect)
	}
	h.CloseAll(0)

	// 只读：cut/paste 禁用、copy 可用（有选区）。
	r2, ta2, h2 := mountTAOverlay(t, "readonly text")
	e2 := ta2.Editor()
	ta2.ReadOnly = true
	e2.ReadOnly = true
	e2.Clipboard = input.NewMemoryClipboard()
	e2.SetSelection(input.RangeOf(0, 8))
	taRightClick(r2, geom.Pt(taCol(ta2, "readonly text", 2), taLineY(ta2, 0)))
	d = taRowDisabled(taMenuRows(t, h2))
	if !d[0] || d[1] || !d[2] || d[3] {
		t.Fatalf("只读启用态 %v（cut/copy/paste/select-all）", d)
	}
	h2.CloseAll(0)

	// 组合期：编辑项（cut/paste）禁用，select-all 可用。
	e2.ReadOnly = false
	ta2.ReadOnly = false
	e2.SetComposingRegion(0, 0, "nihao")
	items := textMenuItems(e2, false)
	if items[0].Enabled || items[2].Enabled || !items[3].Enabled {
		t.Fatalf("组合期启用态 cut=%v paste=%v all=%v",
			items[0].Enabled, items[2].Enabled, items[3].Enabled)
	}
	e2.CancelComposing()

	// 禁用控件：右键不打开菜单。
	r3 := newControlRig()
	h3 := overlay.New(overlay.Options{
		Viewport: func() geom.Rect { return geom.RectXYWH(0, 0, 400, 300) },
	})
	r3.ctx.Overlay = h3
	ta3 := NewTextArea("")
	ta3.Value = "fixed"
	ta3.Disabled = true
	ta3.Width, ta3.Height = 360, 160
	r3.mount(ta3)
	taRightClick(r3, geom.Pt(ta3.padX+2, taLineY(ta3, 0)))
	if h3.Count() != 0 {
		t.Fatal("禁用控件不应打开右键菜单")
	}
}

// TestTextAreaMenuClick 菜单项点击只执行一次并关闭；禁用项点击无效；
// 外部点击/Esc 关闭。
func TestTextAreaMenuClick(t *testing.T) {
	r, ta, h := mountTAOverlay(t, "xyz")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	lineY := taLineY(ta, 0)
	// 复制项：一次点击 → 一次复制 + 菜单关闭。
	e.SetSelection(input.RangeOf(0, 1)) // "x"
	taRightClick(r, geom.Pt(taCol(ta, "xyz", 0), lineY))
	rows := taMenuRows(t, h)
	if !taClickRow(t, r, rows[1]) {
		t.Fatal("复制项点击未被消费")
	}
	if h.Count() != 0 {
		t.Fatalf("点击菜单项后未关闭: %d", h.Count())
	}
	if txt, _ := e.Clipboard.ReadText(); txt != "x" {
		t.Fatalf("复制结果 %q", txt)
	}
	if e.Stats().Copies != 1 {
		t.Fatalf("复制执行 %d 次", e.Stats().Copies)
	}
	// 粘贴项：光标移到末尾（选区外右键折叠），粘贴一次。
	taRightClick(r, geom.Pt(taCol(ta, "xyz", 3), lineY))
	if e.FocusPosition() != 3 || !e.Selection().IsEmpty() {
		t.Fatalf("末尾右键 pos=%d sel=%v", e.FocusPosition(), e.Selection())
	}
	rows = taMenuRows(t, h)
	if !taClickRow(t, r, rows[2]) {
		t.Fatal("粘贴项点击未被消费")
	}
	if e.Value().Text != "xyzx" || e.Stats().Pastes != 1 {
		t.Fatalf("粘贴结果 %q pastes=%d", e.Value().Text, e.Stats().Pastes)
	}

	// 禁用项点击：空剪贴板状态下的粘贴项不执行、菜单保持打开。
	e.Clipboard.WriteText("")
	e.SetSelection(input.RangeAt(0))
	taRightClick(r, geom.Pt(taCol(ta, "xyzx", 1), lineY))
	rows = taMenuRows(t, h)
	if !rows[2].HitSpec().Disabled {
		t.Fatal("空剪贴板时粘贴项应禁用")
	}
	if taClickRow(t, r, rows[2]) {
		t.Fatal("禁用菜单项不应被消费")
	}
	if h.Count() != 1 {
		t.Fatal("点击禁用项不应关闭菜单")
	}
	// 外部点击关闭并穿透（web/antd 语义：一次点击既收起菜单，也作用于
	// 被点元素）。
	if !h.HandlePointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Pos: geom.Pt(390, 290), PosRoot: geom.Pt(390, 290)}, geom.Pt(390, 290)) {
		t.Fatal("外部点击应穿透（关闭浮层 + 作用于下层）")
	}
	if h.Count() != 0 {
		t.Fatal("外部点击未关闭菜单")
	}
	// Esc 关闭。
	taRightClick(r, geom.Pt(taCol(ta, "xyzx", 1), lineY))
	if h.Count() != 1 {
		t.Fatal("再次右键未打开菜单")
	}
	if !h.HandleKey(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape}) {
		t.Fatal("Esc 未关闭菜单")
	}
	if h.Count() != 0 {
		t.Fatal("Esc 后菜单仍在")
	}
}
