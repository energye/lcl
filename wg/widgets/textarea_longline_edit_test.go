package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// 长行编辑矩阵：横向偏移（hOff）与编辑/导航/滚动条状态必须始终一致。
// 覆盖真窗反馈：回车后横向归位、粘贴长行跟末尾、Ctrl+A 清空条消失、
// 拆分/合并后的窗口文本正确。

func mountLongArea(t *testing.T) (*controlRig, *TextArea, *input.TextEditor) {
	t.Helper()
	r, ta := mountTA(t, "")
	ta.Width, ta.Height = 360, 160
	e := ta.Editor()
	return r, ta, e
}

func longLine() string {
	return strings.Repeat("长行abcdef0123456789;", 250) // ≈4250 rune
}

func focusTA(r *controlRig, ta *TextArea) {
	r.click(ta.padX+2, ta.padY+ta.lineH*0.5)
}

func maxHOff(ta *TextArea) float32 {
	m := ta.maxLineW - ta.innerW
	if m < 0 {
		m = 0
	}
	return m
}

// TestLongLineEnterResetsHorizontal：横向滚到中段后在行中回车换行，
// 插入符到新行行首 → 横向偏移必须归 0、滑块同步，新行窗口从行首排版。
func TestLongLineEnterResetsHorizontal(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	ta.refresh()
	mid := e.LineEnd(0) / 2
	e.SetSelection(input.RangeAt(mid))
	ta.refresh()
	if ta.hOff <= 0 {
		t.Fatalf("中部插入符应把横向偏移滚入视口: hOff=%v", ta.hOff)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
	if e.LineCount() != 2 {
		t.Fatalf("回车应拆分为两行: %d", e.LineCount())
	}
	if got := e.FocusPosition(); got != e.LineStart(1) {
		t.Fatalf("插入符应在第二行行首: %d vs %d", got, e.LineStart(1))
	}
	if ta.hOff != 0 {
		t.Fatalf("回车后横向偏移应归 0: %v", ta.hOff)
	}
	if got := ta.hscroller.Value; got != 0 {
		t.Fatalf("横向滑块应回到 0: %v", got)
	}
	span, ok := ta.winSpan[1]
	if !ok || span[0] != 0 {
		t.Fatalf("新行窗口应从 rune 0 起排版: span=%v ok=%v", span, ok)
	}
	n1 := ta.nodes[1]
	if n1 == nil || n1.Text() == nil {
		t.Fatal("新行无文本节点")
	}
	want := e.LineText(1)
	if !strings.HasPrefix(want, n1.Text().Src) || n1.Text().Src == "" {
		t.Fatalf("新行窗口文本应为模型行前缀: node=%q model=%q", n1.Text().Src, want)
	}
}

// TestLongLinePasteFollowsEnd：粘贴一行 4000+ 字符后插入符到末尾，
// 横向偏移和滑块必须自动跟到末尾，末尾窗口可见。
func TestLongLinePasteFollowsEnd(t *testing.T) {
	r, ta, e := mountLongArea(t)
	focusTA(r, ta)
	line := longLine()
	e.InsertText(line)
	if ta.maxLineW <= ta.innerW {
		t.Fatalf("长行宽应超过视口: maxW=%.1f innerW=%.1f", ta.maxLineW, ta.innerW)
	}
	want := maxHOff(ta)
	if ta.hOff != want {
		t.Fatalf("粘贴后横向应跟到末尾: hOff=%v want=%v", ta.hOff, want)
	}
	if got := ta.hscroller.Value; got != ta.hOff {
		t.Fatalf("横向滑块未跟随末尾: %v vs %v", got, ta.hOff)
	}
	if !ta.hb.Visible() {
		t.Fatal("溢出内容应显示横向条")
	}
	// 末尾窗口：节点文本应是模型行后缀。
	n := ta.nodes[0]
	if n == nil || n.Text() == nil || n.Text().Src == "" {
		t.Fatal("长行无文本节点")
	}
	if !strings.HasSuffix(line, n.Text().Src) {
		t.Fatalf("末尾窗口应覆盖行尾: node=%q", n.Text().Src)
	}
	// 插入符在视口内（水平）。
	_, cum := ta.hLine(0)
	cx := cum[len(cum)-1] - ta.hOff
	if cx < 0 || cx > ta.innerW {
		t.Fatalf("末尾插入符越出水平视口: caretX=%.1f innerW=%.1f", cx, ta.innerW)
	}
}

// TestLongLineClearHidesBar：全选清空后最长行宽归零、横向条隐藏且不占位。
func TestLongLineClearHidesBar(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	ta.refresh()
	if !ta.hb.Visible() || !ta.needH {
		t.Fatal("长行应显示横向条")
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if got := e.Value().Text; got != "" {
		t.Fatalf("全选删除后应为空: %q", got)
	}
	if ta.maxLineW != 0 {
		t.Fatalf("清空后最长行宽应归零: %v", ta.maxLineW)
	}
	if ta.needH || ta.hb.Visible() {
		t.Fatal("清空后横向条应隐藏")
	}
	if want := ta.Width - 2*ta.padX; ta.innerW != want {
		t.Fatalf("清空后应取消横向占位: innerW=%.1f want=%.1f", ta.innerW, want)
	}
	if ta.hscroller.Max != 0 || ta.hscroller.Value != 0 {
		t.Fatalf("清空后横向量程/滑块应归零: max=%v val=%v", ta.hscroller.Max, ta.hscroller.Value)
	}
}

// TestLongLineSplitJoinWindow：拆分后再合并，横向窗口始终与模型/偏移一致。
func TestLongLineSplitJoinWindow(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	mid := e.LineEnd(0) / 2
	e.SetSelection(input.RangeAt(mid))
	ta.refresh()
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
	// 拆分后行首；End 到第二行行尾 → 横向跟末尾。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	if ta.hOff <= 0 {
		t.Fatalf("End 后应横向滚到行尾: %v", ta.hOff)
	}
	// Backspace 在行首合并（需先 Home）。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	if e.LineCount() != 1 {
		t.Fatalf("合并后应为单行: %d", e.LineCount())
	}
	// 合并点（原 mid）必须可见且窗口文本与偏移一致。
	span, ok := ta.winSpan[0]
	if !ok {
		t.Fatal("合并行缺少窗口记录")
	}
	rs, cum := ta.hLine(0)
	if int(span[0]) >= len(rs) || int(span[1]) > len(rs) || span[1] < span[0] {
		t.Fatalf("窗口区间非法: %v len=%d", span, len(rs))
	}
	wantX := cum[span[0]] - ta.hOff
	if ta.nodeX[0] != wantX {
		t.Fatalf("窗口节点 X 与偏移不一致: %v vs %v", ta.nodeX[0], wantX)
	}
	n := ta.nodes[0]
	if n == nil || n.Text() == nil || n.Text().Src != string(rs[span[0]:span[1]]) {
		t.Fatalf("窗口文本与模型窗口不一致: %q", n.Text().Src)
	}
	// 键入单字符后插入符仍须在水平视口内。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "Z"})
	_, cum = ta.hLine(0)
	pos := e.FocusPosition() - e.LineStart(0)
	if int(pos) >= len(cum) {
		t.Fatalf("插入符列越界: %d", pos)
	}
	cx := cum[pos] - ta.hOff
	if cx < -0.5 || cx > ta.innerW+0.5 {
		t.Fatalf("键入后插入符越出水平视口: caretX=%.1f innerW=%.1f hOff=%.1f", cx, ta.innerW, ta.hOff)
	}
}

// TestLongLineHomeEndUndo：Home/End 横向归位/末尾，撤销拆分后状态自洽。
func TestLongLineHomeEndUndo(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	if ta.hOff <= 0 {
		t.Fatalf("End 后应横向滚到末尾: %v", ta.hOff)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome})
	if ta.hOff != 0 {
		t.Fatalf("Home 后横向应归 0: %v", ta.hOff)
	}
	mid := e.LineEnd(0) / 3
	e.SetSelection(input.RangeAt(mid))
	ta.refresh()
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
	if ta.hOff != 0 {
		t.Fatalf("拆分后横向应归 0: %v", ta.hOff)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if e.LineCount() != 1 {
		t.Fatalf("撤销拆分后应为单行: %d", e.LineCount())
	}
	if ta.hOff < 0 || ta.hOff > maxHOff(ta)+0.5 {
		t.Fatalf("撤销后横向偏移越界: hOff=%v max=%v", ta.hOff, maxHOff(ta))
	}
}

// TestLongLineSelectionAndHitTest：横向滚动后 Shift+Home 全行选、点击
// 命中按 hOff 换算；选区与窗口状态保持一致。
func TestLongLineSelectionAndHitTest(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	if ta.hOff <= 0 {
		t.Fatal("End 后应横向滚动")
	}
	// 先验证横向滚动后的命中换算（点击视口左缘列=窗口起点附近，非 0）。
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	if col := e.FocusPosition() - e.LineStart(0); col <= 0 {
		t.Fatalf("横向滚动后点击左缘列应 > 0: %d", col)
	}
	span, ok := ta.winSpan[0]
	if !ok || span[0] == 0 {
		t.Fatalf("滚动后窗口应从中段起: %v ok=%v", span, ok)
	}
	if n := ta.nodes[0]; n == nil || n.Text() == nil ||
		n.Text().Src != string(mustRunes(e.LineText(0))[span[0]:span[1]]) {
		t.Fatal("窗口文本与模型窗口不一致")
	}
	// 再验证 Shift+Home 全行选。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome, Mods: input.ModShift})
	sel := e.Selection()
	if sel.Start != 0 || sel.End != e.LineEnd(0) {
		t.Fatalf("Shift+Home 应全选整行: %v", sel)
	}
}

func mustRunes(s string) []rune { return []rune(s) }

// TestLongLineWheelAndDragH：横向滚轮与拖动滑块都更新 hOff 与窗口；
// 纵向滚轮不改变横向偏移。
func TestLongLineWheelAndDragH(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	ta.refresh()
	before := ta.hOff
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(120, 0), Pos: geom.Pt(40, 40)})
	if ta.hOff <= before {
		t.Fatalf("横向滚轮应推进 hOff: %v -> %v", before, ta.hOff)
	}
	// 纵向滚轮（内容仅一行时不溢出，偏移不变）。
	hoff := ta.hOff
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(40, 40)})
	if ta.hOff != hoff {
		t.Fatalf("纵向滚动不应改变 hOff: %v -> %v", hoff, ta.hOff)
	}
	// 回到行首后拖动横向滑块到中段。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome})
	bar := ta.hscroller
	thumb := bar.thumb.BoundsInRoot()
	span := bar.trackLen - bar.thumbLen
	cx, cy := thumb.Center().X, thumb.Center().Y
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(cx, cy), PosRoot: geom.Pt(cx, cy), Time: time.Now()})
	mid := geom.Pt(cx+span*0.5, cy)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: mid, PosRoot: mid, Time: time.Now().Add(16 * time.Millisecond)})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: mid, PosRoot: mid, Time: time.Now().Add(32 * time.Millisecond)})
	if got, want := ta.hOff, maxHOff(ta)*0.5; got < want-40 || got > want+40 {
		t.Fatalf("拖动滑块应落中段: hOff=%v want≈%v", got, want)
	}
}

// TestLongLineUndoRestoresBar：清空隐藏横向条后撤销恢复长行，条与量程
// 必须重新出现（maxLineW 可增可减）。
func TestLongLineUndoRestoresBar(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	ta.refresh()
	if !ta.hb.Visible() {
		t.Fatal("长行应显示横向条")
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if e.Value().Text != "" || ta.hb.Visible() {
		t.Fatal("清空后横向条应隐藏")
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if e.Value().Text == "" {
		t.Fatal("撤销应恢复长行")
	}
	ta.refresh()
	if ta.maxLineW <= ta.innerW || !ta.hb.Visible() {
		t.Fatalf("撤销后横向条应恢复: maxW=%.1f innerW=%.1f visible=%v",
			ta.maxLineW, ta.innerW, ta.hb.Visible())
	}
	if ta.hscroller.Max <= 0 {
		t.Fatalf("撤销后横向量程应恢复: %v", ta.hscroller.Max)
	}
}
