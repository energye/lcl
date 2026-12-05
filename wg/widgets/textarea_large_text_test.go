package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// 大文本/长文本矩阵：10 万+字单行、MB 级粘贴与撤销、5 万行深位编辑、
// 大段删除/全选清空撤销、长文档滑块最小长度与量程映射。

// TestLongText160kSingleLine：16 万字单行只排版视口窗口；End/Home/中段
// 定位横向偏移与滑块一致，窗口节点文本有界；末尾键入/撤销、极限偏移点击。
func TestLongText160kSingleLine(t *testing.T) {
	const unit = "长行内容abc;"
	text := strings.Repeat(unit, 20000) // 16 万 rune
	r, ta := mountAt(t, text, 360, 160)
	e := ta.Editor()
	if e.Len() != int32(len([]rune(text))) {
		t.Fatalf("文本长度 %d", e.Len())
	}
	focusTA(r, ta)
	ta.refresh()
	if ta.maxLineW <= ta.innerW {
		t.Fatalf("超长行宽应有横向量程: maxW=%v innerW=%v", ta.maxLineW, ta.innerW)
	}
	if n := ta.CachedLines(); n > 80 {
		t.Fatalf("单行不应产生大量行节点: %d", n)
	}
	// End：贴右端，节点只覆盖窗口（不是整行 16 万字）。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	if ta.hOff != maxHOff(ta) || ta.hscroller.Value != ta.hOff {
		t.Fatalf("End 未贴右: hOff=%v max=%v bar=%v", ta.hOff, maxHOff(ta), ta.hscroller.Value)
	}
	node := ta.nodes[0]
	if node == nil || node.Text() == nil || node.Text().Src == "" {
		t.Fatal("长行无文本节点")
	}
	if got := len([]rune(node.Text().Src)); got > 300 {
		t.Fatalf("窗口节点文本应远小于整行: %d rune", got)
	}
	if !strings.HasSuffix(text, node.Text().Src) {
		t.Fatal("末尾窗口应覆盖行尾")
	}
	if nx := ta.nodeX[0]; nx < -taHGuard-32 || nx > 2 {
		t.Fatalf("末尾窗口节点 X 应在一个字形 guard 内: %v", nx)
	}
	// 极限偏移点击：行内换算 = x + hOff，应落在行尾附近。
	r.click(ta.padX+ta.innerW-5, ta.padY+ta.lineH*0.5)
	if got := e.FocusPosition(); got < e.Len()-100 {
		t.Fatalf("末尾点击命中偏移过小: %d (len=%d)", got, e.Len())
	}
	// Home：回左端，窗口覆盖行首。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome})
	if ta.hOff != 0 || ta.hscroller.Value != 0 {
		t.Fatalf("Home 未回左: %v", ta.hOff)
	}
	if src := ta.nodes[0].Text().Src; src == "" || !strings.HasPrefix(text, src) {
		t.Fatalf("行首窗口应为模型前缀: %q", src)
	}
	// 中段定位：插入符水平可见且偏移在量程内。
	e.SetSelection(input.RangeAt(e.Len() / 2))
	ta.refresh()
	if ta.hOff <= 0 || ta.hOff >= maxHOff(ta)+0.5 {
		t.Fatalf("中段横向偏移异常: %v/%v", ta.hOff, maxHOff(ta))
	}
	_, cum := ta.hLine(0)
	col := e.FocusPosition()
	if cx := cum[col] - ta.hOff; cx < 0 || cx > ta.innerW {
		t.Fatalf("中段插入符越出水平视口: %.1f", cx)
	}
	// 末尾键入 → 仍贴右；撤销 → 回原长且偏移不越界。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "x"})
	if e.Len() != int32(len([]rune(text)))+1 {
		t.Fatalf("末尾键入长度 %d", e.Len())
	}
	if ta.hOff != maxHOff(ta) {
		t.Fatalf("键入后未贴右: %v/%v", ta.hOff, maxHOff(ta))
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if got := e.Len(); got != int32(len([]rune(text))) {
		t.Fatalf("撤销后长度 %d", got)
	}
	if ta.hOff < 0 || ta.hOff > maxHOff(ta)+0.5 {
		t.Fatalf("撤销后横向越界: %v/%v", ta.hOff, maxHOff(ta))
	}
}

// TestLargePaste1MBAndUndo：约 1MB/2 万行粘贴：插入符到末尾、纵向偏移
// 收口、行池有界；单步撤销恢复空文档并隐藏滚动条；MaxLength 对大粘贴
// 同样按前缀截断且不占位。
func TestLargePaste1MBAndUndo(t *testing.T) {
	r, ta := mountAt(t, "seed", 360, 160)
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	big := strings.Repeat("大段粘贴内容abcdefghij;\n", 20000) // ≈1MB / 2 万行
	e.Clipboard.WriteText(big)
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(e.Len()))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV, Mods: input.ModControl})
	if got := e.LineCount(); got != 20001 {
		t.Fatalf("粘贴后行数 %d", got)
	}
	if e.FocusPosition() != e.Len() {
		t.Fatalf("插入符应在末尾: %d/%d", e.FocusPosition(), e.Len())
	}
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("粘贴后纵向未收口: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	if !ta.sb.Visible() {
		t.Fatal("大文本应显示纵向条")
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("大粘贴后行池失控: %d", n)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if e.LineCount() != 1 || e.Len() != 4 {
		t.Fatalf("撤销粘贴未恢复: lines=%d len=%d", e.LineCount(), e.Len())
	}
	ta.refresh()
	if ta.sb.Visible() || ta.hb.Visible() || ta.scrollPx != 0 || ta.hOff != 0 {
		t.Fatalf("撤销后条/偏移应复位: sb=%v hb=%v sy=%v hx=%v",
			ta.sb.Visible(), ta.hb.Visible(), ta.scrollPx, ta.hOff)
	}

	// MaxLength=100：1MB 粘贴按前缀截断，短内容不出现滚动条。
	r2 := newControlRig()
	ta2 := NewTextArea("")
	ta2.Width, ta2.Height = 360, 160
	ta2.MaxLength = 100
	ta2.Value = "abc"
	r2.mount(ta2)
	e2 := ta2.Editor()
	e2.Clipboard = input.NewMemoryClipboard()
	e2.Clipboard.WriteText(big)
	r2.click(ta2.padX+1, ta2.padY+ta2.lineH*0.5)
	r2.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV, Mods: input.ModControl})
	if got := len([]rune(e2.Value().Text)); got != 100 {
		t.Fatalf("MaxLength 大粘贴截断 %d", got)
	}
	ta2.refresh()
	if ta2.sb.Visible() || ta2.hb.Visible() {
		t.Fatal("截断后短内容不应显示滚动条")
	}
}

// TestLargeDocDeepNavigationAndEdit：5 万行文档深位导航（Ctrl+End/Home、
// 末行整行可见）、深位换行/回并、深位 IME 组合提交，行池有界。
func TestLargeDocDeepNavigationAndEdit(t *testing.T) {
	text := manyLines(50000)
	r, ta := mountAt(t, text, 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	// Ctrl+End：文档末尾 + 末行整行可见。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModControl})
	if e.FocusPosition() != e.Len() {
		t.Fatalf("Ctrl+End 插入符 %d/%d", e.FocusPosition(), e.Len())
	}
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("Ctrl+End 未到底: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	lastLine := e.LineCount() - 1
	cy := float32(lastLine) * ta.lineH
	if cy-ta.scrollPx < -0.5 || cy+ta.lineH-ta.scrollPx > ta.innerH+0.5 {
		t.Fatalf("末行未整行在视口: viewY=%.1f..%.1f innerH=%.1f",
			cy-ta.scrollPx, cy+ta.lineH-ta.scrollPx, ta.innerH)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome, Mods: input.ModControl})
	if ta.scrollPx != 0 {
		t.Fatalf("Ctrl+Home 未回顶: %v", ta.scrollPx)
	}
	// 深位换行：第 50000 行行首回车 → 空行 + 内容后移，插入符到新行行首。
	e.SetSelection(input.RangeAt(e.LineStart(49999)))
	typeEnter(r)
	if got := e.LineCount(); got != 50002 {
		t.Fatalf("深位回车行数 %d", got)
	}
	if got := e.FocusPosition(); got != e.LineStart(50000) {
		t.Fatalf("深位回车插入符 %d want %d", got, e.LineStart(50000))
	}
	if e.LineText(49999) != "" || e.LineText(50000) != "第 50000 行 内容" {
		t.Fatalf("深位回车拆分错误: %q | %q", e.LineText(49999), e.LineText(50000))
	}
	if cyE := float32(e.LineOf(e.FocusPosition())) * ta.lineH; cyE-ta.scrollPx < -0.5 || cyE+ta.lineH-ta.scrollPx > ta.innerH+0.5 {
		t.Fatalf("深位回车后插入符行未整行可见: viewY=%.1f..%.1f", cyE-ta.scrollPx, cyE+ta.lineH-ta.scrollPx)
	}
	if ta.scrollPx > maxScrollPx(ta)+0.5 {
		t.Fatalf("深位回车偏移越界: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	// 深位回并：新行行首退格 → 恢复到原 5 万行结构。
	e.SetSelection(input.RangeAt(e.LineStart(50000)))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	if got := e.LineCount(); got != 50001 {
		t.Fatalf("深位回并行数 %d", got)
	}
	if e.LineText(49999) != "第 50000 行 内容" {
		t.Fatalf("回并后行内容错误: %q", e.LineText(49999))
	}
	if e.FocusPosition() != e.LineStart(49999) {
		t.Fatalf("回并插入符 %d want %d（空行并入点=行首）", e.FocusPosition(), e.LineStart(49999))
	}
	// 深位 IME：组合写入/提交落在第 50000 行窗口。
	e.SetSelection(input.RangeAt(e.LineStart(49999)))
	p := e.FocusPosition()
	e.SetComposingRegion(p, p, "nihao")
	if e.Composing().IsEmpty() {
		t.Fatal("深位组合串未进入模型")
	}
	e.CommitComposingWith("你哈")
	if got := e.LineText(49999); got != "你哈第 50000 行 内容" {
		t.Fatalf("深位 IME 提交 %q", got)
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("深位编辑后行池失控: %d", n)
	}
}

// TestLargeDocRangeDeleteUndo：5 万行中删除 3 万行区间（含跨行合并），
// 行数/插入符/窗口正确；单步撤销完整恢复行数与首尾行内容。
func TestLargeDocRangeDeleteUndo(t *testing.T) {
	r, ta := mountAt(t, manyLines(50000), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	e.SetSelection(input.RangeOf(e.LineStart(10000), e.LineStart(40000)))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if got := e.LineCount(); got != 20001 {
		t.Fatalf("大段删除后行数 %d", got)
	}
	if got := e.FocusPosition(); got != e.LineStart(10000) {
		t.Fatalf("大段删除插入符 %d", got)
	}
	if got := e.LineText(10000); got != "第 40001 行 内容" {
		t.Fatalf("删除后合并行 %q", got)
	}
	if ta.scrollPx < 0 || ta.scrollPx > maxScrollPx(ta)+0.5 {
		t.Fatalf("大段删除后偏移越界: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	assertLineWindow(t, ta, ta.TopLine())
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if got := e.LineCount(); got != 50001 {
		t.Fatalf("撤销大段删除未恢复行数 %d", got)
	}
	if e.LineText(9999) != "第 10000 行 内容" || e.LineText(39999) != "第 40000 行 内容" {
		t.Fatalf("撤销后行内容错误: %q | %q", e.LineText(9999), e.LineText(39999))
	}
	if !ta.sb.Visible() || ta.scrollPx > maxScrollPx(ta)+0.5 {
		t.Fatalf("撤销后条/偏移异常: visible=%v sy=%v", ta.sb.Visible(), ta.scrollPx)
	}
}

// TestLargeDocSelectAllClearUndo：2 万行 Ctrl+A 清空：空文档、条隐藏、
// 偏移归零；撤销恢复全文与滚动条，偏移不越界。
func TestLargeDocSelectAllClearUndo(t *testing.T) {
	doc := manyLines(20000)
	r, ta := mountAt(t, doc, 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	e.SelectAll()
	// 大文档全选复制：剪贴板必须拿到完整文本（非视口窗口）。
	e.Clipboard = input.NewMemoryClipboard()
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeC, Mods: input.ModControl})
	if got, _ := e.Clipboard.ReadText(); got != doc {
		t.Fatalf("2 万行全选复制不完整: %d/%d rune", len([]rune(got)), len([]rune(doc)))
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if e.Value().Text != "" || e.LineCount() != 1 {
		t.Fatalf("全选清空失败: len=%d lines=%d", e.Len(), e.LineCount())
	}
	ta.refresh()
	if ta.sb.Visible() || ta.hb.Visible() || ta.scrollPx != 0 || ta.hOff != 0 {
		t.Fatalf("清空后条/偏移未复位: sb=%v hb=%v sy=%v hx=%v",
			ta.sb.Visible(), ta.hb.Visible(), ta.scrollPx, ta.hOff)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if got := e.LineCount(); got != 20001 {
		t.Fatalf("撤销清空未恢复行数 %d", got)
	}
	ta.refresh()
	if !ta.sb.Visible() {
		t.Fatal("撤销清空后纵向条应恢复")
	}
	if ta.scrollPx < 0 || ta.scrollPx > maxScrollPx(ta)+0.5 {
		t.Fatalf("撤销后偏移越界: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
}

// TestLargeDocThumbMinLengthAndRange：1 万行时长条滑块压到最小长度；
// 拖到中段/底端/顶端与滚轮 clamp，滑块值=像素偏移。
func TestLargeDocThumbMinLengthAndRange(t *testing.T) {
	r, ta := mountAt(t, manyLines(10000), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	ta.refresh()
	bar := ta.scroller
	if bar.thumbLen != scrollbarMinThumb {
		t.Fatalf("超大文档滑块应压到最小长度: %v", bar.thumbLen)
	}
	span := bar.trackLen - bar.thumbLen
	if span <= 0 {
		t.Fatalf("滑轨量程异常: track=%v thumb=%v", bar.trackLen, bar.thumbLen)
	}
	// 中段。
	dragBarBy(r, bar, 0, span*0.5)
	want := maxScrollPx(ta) * 0.5
	if d := ta.scrollPx - want; d < -ta.lineH || d > ta.lineH {
		t.Fatalf("拖到中段: scrollPx=%v want≈%v", ta.scrollPx, want)
	}
	if bar.Value != ta.scrollPx {
		t.Fatalf("滑块值未同步: %v/%v", bar.Value, ta.scrollPx)
	}
	// 底端 clamp + 底部滚轮仍到底。
	dragBarBy(r, bar, 0, span*2)
	if ta.scrollPx != maxScrollPx(ta) || bar.Value != bar.Max {
		t.Fatalf("拖到底未 clamp: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("底部下滚越界: %v", ta.scrollPx)
	}
	// 上滚一档 ≈ 3 行。
	before := ta.scrollPx
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(20, 20)})
	if d := before - ta.scrollPx; d < ta.lineH || d > 4*ta.lineH {
		t.Fatalf("上滚步长异常: %v", d)
	}
	// 顶端 clamp。
	dragBarBy(r, bar, 0, -span*2)
	if ta.scrollPx != 0 || bar.Value != 0 {
		t.Fatalf("拖回顶端未 clamp: %v", ta.scrollPx)
	}
	if e.LineOf(e.FocusPosition()) != 0 {
		t.Fatal("滚动不应移动光标")
	}
}
