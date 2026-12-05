package widgets

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

func mountTextArea(t *testing.T, value string) (*controlRig, *TextArea) {
	t.Helper()
	r := newControlRig()
	ta := NewTextArea("")
	ta.Value = value
	r.mount(ta)
	return r, ta
}

// TestTextAreaTypeAndLines 点击定位行 + 键入 + 行数。
func TestTextAreaTypeAndLines(t *testing.T) {
	r, ta := mountTextArea(t, "ab\ncd")
	e := ta.Editor()
	ln := ta.lineH
	// 点第二行行首附近。
	r.click(ta.padX+1, ta.padY+ln*1+ln*0.5)
	if got := e.LineOf(e.FocusPosition()); got != 1 {
		t.Fatalf("点击应落在第 1 行: %d", got)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "X"})
	if got := e.Value().Text; got != "ab\nXcd" && got != "ab\ncdX" {
		// 落点列取决于前缀取整；两种都合法，只要在第 1 行内。
		if !strings.HasPrefix(got, "ab\n") || strings.Contains(strings.TrimPrefix(got, "ab\n"), "\n") {
			t.Fatalf("键入后 text=%q", got)
		}
	}
	if got := e.Value().Text; !strings.Contains(got, "X") {
		t.Fatalf("键入未生效: %q", got)
	}
}

// TestTextAreaUpDownAndShift 上下导航与 Shift 扩选（跨行）。
func TestTextAreaUpDownAndShift(t *testing.T) {
	r, ta := mountTextArea(t, "one\ntwo\nthree")
	e := ta.Editor()
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5) // 第 0 行
	if got := e.LineOf(e.FocusPosition()); got != 0 {
		t.Fatalf("初始行 %d", got)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown})
	if got := e.LineOf(e.FocusPosition()); got != 1 {
		t.Fatalf("Down 后行 %d", got)
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Mods: input.ModShift})
	if got := e.LineOf(e.FocusPosition()); got != 2 {
		t.Fatalf("Shift+Down 后行 %d", got)
	}
	if e.Value().Selection.IsEmpty() {
		t.Fatal("Shift+Down 应产生跨行选区")
	}
	// Home/End 行内语义。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome})
	if e.FocusPosition() != e.LineStart(2) {
		t.Fatalf("Home 后位置 %d want %d", e.FocusPosition(), e.LineStart(2))
	}
}

// TestTextAreaDoubleClickWord 双击选词（行内）。
func TestTextAreaDoubleClickWord(t *testing.T) {
	r, ta := mountTextArea(t, "hello world\nnext")
	e := ta.Editor()
	r.clickCount(2, ta.padX+60, ta.padY+ta.lineH*0.5)
	if got := e.Value().SelectedText(); got != "world" {
		t.Fatalf("双击选词=%q", got)
	}
}

// TestTextAreaWheelScroll 滚轮改变顶部行并保持池大小不变。
func TestTextAreaWheelScroll(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 100; i++ {
		sb.WriteString("line\n")
	}
	r, ta := mountTextArea(t, sb.String())
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(10, 10)})
	if ta.TopLine() == 0 {
		t.Fatal("滚轮后顶部行未变化")
	}
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -120), Pos: geom.Pt(10, 10)})
	if ta.TopLine() != 0 {
		t.Fatalf("上滚应回到 0: %d", ta.TopLine())
	}
	if ta.CachedLines() > 700 {
		t.Fatalf("滚动后行缓存过大: %d", ta.CachedLines())
	}
}

// TestTextAreaVirtualization10k 万行文档：行池恒定、挂载与中段编辑在
// 量级内完成（非门禁探针，§6A 数值探针在 M3c 提供）。
func TestTextAreaVirtualization10k(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 10000; i++ {
		sb.WriteString("line-content\n")
	}
	begin := time.Now()
	r, ta := mountTextArea(t, sb.String())
	if d := time.Since(begin); d > 500*time.Millisecond {
		t.Fatalf("万行挂载耗时 %v", d)
	}
	if cached := ta.CachedLines(); cached > 700 {
		t.Fatalf("行缓存过大: %d", cached)
	}
	e := ta.Editor()
	// 中段点击 + 键入 20 字。
	midLine := int32(5000)
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5) // 先聚焦第 0 行
	_ = midLine
	e.SetSelection(input.RangeAt(e.LineStart(5000)))
	begin = time.Now()
	for i := 0; i < 20; i++ {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "z"})
	}
	if d := time.Since(begin); d > 300*time.Millisecond {
		t.Fatalf("中段连续键入 20 字耗时 %v", d)
	}
	if e.LineCount() != 10001 {
		t.Fatalf("行数 %d", e.LineCount())
	}
}

// TestTextAreaOnChangedSyncs Value 仅在订阅 OnChanged 时才物化并同步 Value。
func TestTextAreaOnChangedSyncsValue(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	var last string
	ta.OnChanged = func(s string) { last = s }
	r.mount(ta)
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "ok"})
	if last != ta.Value || !strings.Contains(last, "ok") {
		t.Fatalf("OnChanged=%q Value=%q", last, ta.Value)
	}
}

// TestTextAreaScrollbarExtent 滚动条量程/可见性/滑块几何。
//
// 对齐成熟编辑器语义：无溢出隐藏滚动条；Max=可滚动距离（内容−视口，
// 不是内容总高）；滑块长度=轨长×视口/内容、不小于最小拇指；滑块不越轨。
func TestTextAreaScrollbarExtent(t *testing.T) {
	// 短内容：无溢出 → 隐藏。
	ra := newControlRig()
	short := NewTextArea("")
	short.Value = "a\nb\nc"
	short.Width, short.Height = 360, 160
	ra.mount(short)
	if short.sb == nil {
		t.Fatal("滚动条轨道未构建")
	}
	if short.sb.Visible() {
		t.Fatal("短内容应隐藏滚动条")
	}

	var sb strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, "第 %03d 行 内容内容内容\n", i+1)
	}
	r := newControlRig()
	ta := NewTextArea("")
	ta.Value = sb.String()
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	if !ta.sb.Visible() {
		t.Fatal("溢出内容滚动条应可见")
	}
	track := ta.sb.BoundsInRoot()
	if track.W() != scrollbarThickness {
		t.Fatalf("轨道宽 %v，期望 %d（被紧约束拉满？）", track.W(), scrollbarThickness)
	}
	if track.H() != ta.innerH {
		t.Fatalf("轨道高 %v，期望 innerH=%v", track.H(), ta.innerH)
	}
	if root := ta.rootNode.BoundsInRoot(); !root.ContainsRect(track) {
		t.Fatalf("轨道越出控件: track=%v root=%v", track, root)
	}

	total := float32(ta.editor.LineCount()) * ta.lineH
	if want := total - ta.innerH; ta.scroller.Max != want {
		t.Fatalf("Max=%v，期望 内容−视口=%v（传内容总高是历史错误）", ta.scroller.Max, want)
	}
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(10, 10)})
	if got, want := ta.scroller.Value, float32(ta.TopLine())*ta.lineH; got != want {
		t.Fatalf("滑块值 %v 与顶部行 %d 不一致（%v）", got, ta.TopLine(), want)
	}
	if ta.scroller.Value <= 0 || ta.scroller.Value > ta.scroller.Max {
		t.Fatalf("滑块值越界: %v / Max %v", ta.scroller.Value, ta.scroller.Max)
	}
	_, thumbLen := ta.scroller.thumbGeometry()
	if ta.scroller.thumb.Size().H != thumbLen {
		t.Fatalf("滑块高 %v 未同步到比例 %v（Build 后 Max 变化的旧快照）",
			ta.scroller.thumb.Size().H, thumbLen)
	}
	if thumbLen < scrollbarMinThumb || thumbLen > ta.scroller.trackLen {
		t.Fatalf("滑块比例越界: %v（轨长 %v）", thumbLen, ta.scroller.trackLen)
	}
	if thumb := ta.scroller.thumb.BoundsInRoot(); !track.ContainsRect(thumb) {
		t.Fatalf("滑块越轨: thumb=%v track=%v", thumb, track)
	}
}

// TestTextAreaDeepScrollLines 深滚动与跳转后，可见行缓存文本必须逐行
// 等于文档对应行（虚拟化行映射/缓存复用不得错位——真窗"滚过 70 行后
// 文本被切/错位"的门禁）。
func TestTextAreaDeepScrollLines(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sb, "第 %04d 行 文本内容\n", i+1)
	}
	r := newControlRig()
	ta := NewTextArea("")
	ta.Value = sb.String()
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	check := func() {
		top := ta.TopLine()
		last := top + ta.rowsVisible
		if n := ta.editor.LineCount(); last > n-2 {
			last = n - 2
		}
		for line := top; line < last; line++ {
			n := ta.nodes[line]
			if n == nil || n.Text() == nil {
				t.Fatalf("行 %d 无缓存节点（top=%d）", line, top)
			}
			want := fmt.Sprintf("第 %04d 行 文本内容", line+1)
			if n.Text().Src != want {
				t.Fatalf("行 %d 文本 %q，期望 %q", line, n.Text().Src, want)
			}
		}
	}
	for i := 0; i < 30; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(10, 10)})
	}
	if ta.TopLine() == 0 {
		t.Fatal("滚轮后顶部行未变化")
	}
	check()
	ta.Editor().SetSelection(input.RangeAt(ta.Editor().LineStart(600)))
	check()
	for i := 0; i < 10; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Pos: geom.Pt(10, 10)})
	}
	check()
}

// TestTextAreaHorizontalScroll 长行水平滚动：节点只排版可视窗口；
// End 把插入符水平滚入视口；Shift+滚轮/横向滚轮改变窗口；点击按 hOff 换算。
func TestTextAreaHorizontalScroll(t *testing.T) {
	line := strings.Repeat("长行内容abcdef中文;", 200) // ≈2000 字符
	r, ta := mountTA(t, line+"\nshort")
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	n0 := ta.nodes[0]
	if n0 == nil || n0.Text() == nil {
		t.Fatal("长行无缓存节点")
	}
	total := len([]rune(line))
	shown := len([]rune(n0.Text().Src))
	if shown == 0 || shown >= total {
		t.Fatalf("长行应只排版可视窗口: shown=%d total=%d", shown, total)
	}
	// 行尾（End）：插入符水平滚入视口，窗口换成行尾片段。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd})
	if got := ta.Editor().FocusPosition(); got != ta.Editor().LineEnd(0) {
		t.Fatalf("End 应到整行行尾: %d vs %d", got, ta.Editor().LineEnd(0))
	}
	if ta.hOff <= 0 {
		t.Fatalf("End 后应水平滚动: hOff=%.1f", ta.hOff)
	}
	view := ta.view.BoundsInRoot()
	cb := ta.caret.BoundsInRoot()
	if cb.Max.X > view.Max.X+1 || cb.Min.X < view.Min.X-1 {
		t.Fatalf("行尾插入符未在视口内: caret=%v view=%v", cb, view)
	}
	if srcEnd := n0.Text().Src; !strings.HasSuffix(line, srcEnd) {
		t.Fatal("窗口应覆盖行尾")
	}
	// Shift+滚轮左滚回到行首。
	for i := 0; i < 600; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, -60), Mods: input.ModShift, Pos: geom.Pt(10, 10)})
	}
	if ta.hOff != 0 {
		t.Fatalf("Shift+滚轮左滚应回到 0: %.1f", ta.hOff)
	}
	if got := n0.Text().Src; !strings.HasPrefix(line, got) {
		t.Fatal("回滚后窗口应从行首开始")
	}
	// 横向滚轮（Delta.X）向右。
	for i := 0; i < 20; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(60, 0), Pos: geom.Pt(10, 10)})
	}
	if ta.hOff <= 0 {
		t.Fatalf("横向滚轮未生效: %.1f", ta.hOff)
	}
	// 点击视口左缘：列按 hOff 换算（非 0）。
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	if col := ta.Editor().FocusPosition() - ta.Editor().LineStart(0); col <= 0 {
		t.Fatalf("水平滚动后点击左缘列应 > 0: %d", col)
	}
	if ta.hscroller == nil {
		t.Fatal("缺少水平滚动条")
	}
}

// TestIMECompositionOwnsPlainKeys 组合期间普通键归输入法：Enter 不换行、
// Backspace/方向/Tab/字符不改模型，组合串保持；Ctrl 组合仍可用；
// 提交后 Enter 恢复正常换行。
func TestIMECompositionOwnsPlainKeys(t *testing.T) {
	r, ta := mountTA(t, "")
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	e := ta.Editor()
	e.SetComposingRegion(0, 0, "nihao")
	plain := []input.KeyCode{input.CodeEnter, input.CodeBackspace, input.CodeDown,
		input.CodeTab, input.CodeHome}
	for _, k := range plain {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: k})
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "x"})
	if got := e.Value().Text; got != "nihao" {
		t.Fatalf("组合期普通键改动了模型: %q", got)
	}
	if e.Composing().IsEmpty() {
		t.Fatal("组合串被清掉（应与 IME 状态保持一致）")
	}
	// Ctrl+A 仍归应用层。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	if e.Selection().Len() != 5 {
		t.Fatalf("组合期 Ctrl+A 失效: %v", e.Selection())
	}
	// 提交后 Enter 正常换行（换行走字符管线：KeyDown + WM_CHAR 回车）。
	e.SetSelection(input.RangeAt(0))
	e.CommitComposingWith("你好")
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnter})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
	if got := e.Value().Text; got != "你好\n" {
		t.Fatalf("提交后 Enter 未换行: %q", got)
	}

	// 单行 Input 同语义。
	ri := newControlRig()
	in := NewInput("")
	in.Width, in.Height = 260, 32
	ri.mount(in)
	ei := in.Editor()
	ri.click(10, 16)
	ei.SetComposingRegion(0, 0, "nihao")
	ri.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnter})
	ri.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	ri.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "x"})
	if got := ei.Value().Text; got != "nihao" || ei.Composing().IsEmpty() {
		t.Fatalf("Input 组合期被普通键改动: %q comp=%v", got, ei.Composing())
	}
}

// TestEditorHitTestACPMap 控件为客户区点 → rune 偏移提供真实映射
// （TSF GetACPFromPoint 用）。
func TestEditorHitTestACPMap(t *testing.T) {
	_, ta := mountTA(t, "first\nsecond\nthird")
	b := ta.rootNode.BoundsInRoot()
	p := geom.Pt(b.Min.X+ta.padX+1, b.Min.Y+ta.padY+ta.lineH*1.5)
	off, ok := ta.Editor().HitTestACP(p)
	if !ok || ta.Editor().LineOf(off) != 1 {
		t.Fatalf("第二行映射 %d %v", off, ok)
	}
	if _, ok := ta.Editor().HitTestACP(geom.Pt(b.Min.X-50, b.Min.Y-50)); ok {
		t.Fatal("框外点不应命中")
	}
}
