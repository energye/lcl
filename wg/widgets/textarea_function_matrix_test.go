package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// 文本输入框（TextArea）功能矩阵补充：多行粘贴、组合窗横向映射、
// Tab 焦点遍历、Auto 滚动条随键入出现/消失。

// TestTextAreaPasteMultilineUndo 多行剪贴板粘贴替换选区，一次撤销恢复。
func TestTextAreaPasteMultilineUndo(t *testing.T) {
	r, ta := mountTA(t, "ab\ncd")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.Clipboard.WriteText("X\nY")
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	// 选中 "b\n"（跨行区间），粘贴后替换。
	e.SetSelection(input.RangeOf(1, 3))
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV, Mods: input.ModControl})
	if got := e.Value().Text; got != "aX\nYcd" {
		t.Fatalf("多行粘贴结果 %q", got)
	}
	// 单步撤销恢复。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeZ, Mods: input.ModControl})
	if got := e.Value().Text; got != "ab\ncd" {
		t.Fatalf("撤销多行粘贴 %q", got)
	}
}

// TestLongLineCompositionWindow 长行横向滚动后组合预编辑：节点组合区间/
// 分段下划线按窗口裁剪映射，提交/取消后模型与窗口一致。
func TestLongLineCompositionWindow(t *testing.T) {
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	mid := e.LineEnd(0) / 2
	e.SetSelection(input.RangeAt(mid))
	ta.refresh()
	if ta.hOff <= 0 {
		t.Fatalf("中部插入符应横向滚动: %v", ta.hOff)
	}
	clauses := []input.CompClause{{Range: input.RangeOf(mid, mid+3), Kind: input.CompClauseConverted}}
	e.SetComposingRegionStyled(mid, mid, "nihao", clauses)
	ta.refresh()
	comp := e.Composing()
	if comp.IsEmpty() || e.Value().Text == "" {
		t.Fatal("组合区未建立")
	}
	span, ok := ta.winSpan[0]
	if !ok {
		t.Fatal("长行缺少窗口记录")
	}
	ls := e.LineStart(0) + int32(span[0])
	n := ta.nodes[0]
	if n == nil || n.Text() == nil {
		t.Fatal("长行无文本节点")
	}
	spec := n.Text()
	wantCS := comp.Start - ls
	if wantCS < 0 {
		wantCS = 0
	}
	wantCE := comp.End - ls
	if lim := int32(span[1] - span[0]); wantCE > lim {
		wantCE = lim
	}
	if spec.ComposingStart != wantCS || spec.ComposingEnd != wantCE {
		t.Fatalf("窗口组合区间映射错误: got [%d,%d) want [%d,%d)",
			spec.ComposingStart, spec.ComposingEnd, wantCS, wantCE)
	}
	if len(spec.ComposingClauses) == 0 {
		t.Fatal("组合分段下划线未映射到窗口")
	}
	// 提交后模型替换为结果串，组合清空且窗口重新一致。
	e.CommitComposingWith("你好")
	ta.refresh()
	if !e.Composing().IsEmpty() {
		t.Fatal("提交后组合区应清空")
	}
	if !strings.Contains(e.Value().Text, "你好") {
		t.Fatal("提交结果未写入模型")
	}
	span2, ok2 := ta.winSpan[0]
	if !ok2 {
		t.Fatal("提交后缺少窗口记录")
	}
	rs, _ := ta.hLine(0)
	if n2 := ta.nodes[0]; n2 == nil || n2.Text() == nil ||
		n2.Text().Src != string(rs[span2[0]:span2[1]]) {
		t.Fatal("提交后窗口文本与模型不一致")
	}
	// 取消路径：再次组合后取消，模型回到取消前文本。
	before := e.Value().Text
	e.SetComposingRegion(mid, mid, "abc")
	e.CancelComposing()
	ta.refresh()
	if got := e.Value().Text; got != before {
		t.Fatalf("取消组合后模型未恢复: %d vs %d 字符", len([]rune(got)), len([]rune(before)))
	}
}

// tabFocusPage 依序纵向摆放多个控件（焦点顺序=树序）。
type tabFocusPage struct {
	ui.Base
	kids []ui.Widget
}

func (p *tabFocusPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Stack().SetSize2(400, 400)
	y := float32(0)
	for _, k := range p.kids {
		n := k.Build(ctx)
		n.SetStackPosition(geom.Pt(0, y))
		y += 120
		root.Add(n)
	}
	return root
}

// TestTextAreaTabFocusTraversal 多行框内 Tab 不插制表符而做焦点遍历，
// Shift+Tab 反向返回。
func TestTextAreaTabFocusTraversal(t *testing.T) {
	r := newControlRig()
	a := NewInput("")
	a.Width, a.Height = 300, 36
	ta := NewTextArea("")
	ta.Width, ta.Height = 300, 120
	b := NewInput("")
	b.Width, b.Height = 300, 36
	r.mount(&tabFocusPage{kids: []ui.Widget{a, ta, b}})
	if ta.focus == nil || b.focus == nil {
		t.Fatal("控件缺少焦点节点")
	}
	if !r.fm.Focus(ta.focus) || !ta.focus.Focused() {
		t.Fatal("多行框未能聚焦")
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeTab})
	if r.fm.Current() != b.focus {
		t.Fatal("Tab 应把焦点移到下一个控件")
	}
	if strings.Contains(ta.Editor().Value().Text, "\t") {
		t.Fatal("Tab 不应在文本中插入制表符")
	}
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeTab, Mods: input.ModShift})
	if r.fm.Current() != ta.focus {
		t.Fatal("Shift+Tab 应把焦点移回多行框")
	}
}

// TestTextAreaAutoBarsFollowTyping Auto 策略下滚动条随键入出现/消失，
// 占位随之增减（回填基础内边距）；
func TestTextAreaAutoBarsFollowTyping(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 140
	r.mount(ta)
	baseW := 360 - 2*ta.padX
	baseH := 140 - 2*ta.padY
	if ta.innerW != baseW || ta.innerH != baseH {
		t.Fatalf("初始视口应铺满内边距: %.1fx%.1f", ta.innerW, ta.innerH)
	}
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	// 连续回车直至纵向溢出：纵向条出现并占位。
	for i := 0; i < 10; i++ {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "x"})
	}
	if !ta.needV || !ta.sb.Visible() {
		t.Fatal("纵向溢出后应显示纵向条")
	}
	barT := ta.scroller.ThicknessPx()
	if want := baseW - (barT + taBarGap); ta.innerW != want {
		t.Fatalf("纵向条应按组件厚度占位: innerW=%.1f want=%.1f", ta.innerW, want)
	}
	// 清空：纵向条消失、视口回填。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if ta.needV || ta.sb.Visible() || ta.innerW != baseW || ta.innerH != baseH {
		t.Fatalf("清空后纵向条应消失并回填: inner=%.1fx%.1f", ta.innerW, ta.innerH)
	}
	// 输入超宽单行：横向条出现并占位。
	e := ta.Editor()
	e.InsertText(strings.Repeat("宽", 500))
	ta.refresh()
	if !ta.needH || !ta.hb.Visible() {
		t.Fatal("内容超宽后应显示横向条")
	}
	hT := ta.hscroller.ThicknessPx()
	if want := baseH - (hT + taBarGap); ta.innerH != want || ta.innerW != baseW {
		t.Fatalf("横向条应占视口高度: inner=%.1fx%.1f want=%.1fx%.1f", ta.innerW, ta.innerH, baseW, want)
	}
	// 再次清空：横向条消失、视口回填。
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete})
	if ta.needH || ta.hb.Visible() || ta.innerW != baseW || ta.innerH != baseH {
		t.Fatalf("清空后横向条应消失并回填: inner=%.1fx%.1f", ta.innerW, ta.innerH)
	}
}
