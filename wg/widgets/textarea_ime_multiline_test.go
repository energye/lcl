package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
)

// T4 IME 与多行语义矩阵：组合生命周期（真实 fake 会话路径）、提交替换选区/
// 取消恢复、组合位置、候选锚点（ReportIMECaret）、组合期按键归属、
// MaxLength 组合/提交截断、失焦取消、只读/禁用不拉 IME、多行行模型、
// 粘贴 tab 的测量/命中。真实 IME 手工矩阵留 T8。

// taIMECapture 记录 TextArea 上报的候选锚点。
type taIMECapture struct {
	calls int
	owner any
	node  *scene.Node
	rect  geom.Rect
}

// mountTAIME 挂载带候选锚点捕获的 TextArea。
func mountTAIME(t *testing.T, value string) (*controlRig, *TextArea, *taIMECapture) {
	t.Helper()
	r := newControlRig()
	rep := &taIMECapture{}
	r.ctx.ReportIMECaret = func(owner any, node *scene.Node, local geom.Rect) {
		rep.calls++
		rep.owner, rep.node, rep.rect = owner, node, local
	}
	ta := NewTextArea("")
	ta.Value = value
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	return r, ta, rep
}

// taIMEBind 返回 rig 会话的 fake 输入法绑定（winID=1）。
func taIMEBind(t *testing.T, r *controlRig) *textinput.FakeBinding {
	t.Helper()
	b := r.ti.Binding(1)
	if b == nil {
		t.Fatal("缺少 fake IME 绑定")
	}
	return b
}

func taNear(a, b float32) bool { d := a - b; return d > -0.01 && d < 0.01 }

// TestTextAreaIMEComposeLifecycle 组合开始/更新/重复同串 no-op/提交；
// 组合串替换上次区间；提交一次撤销；组合串每键回调（模型契约）。
func TestTextAreaIMEComposeLifecycle(t *testing.T) {
	r, ta := mountTA(t, "")
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	var calls []string
	ta.OnChanged = func(s string) { calls = append(calls, s) }

	b.Compose("z")
	if got := e.Value().Text; got != "z" || e.Composing() != input.RangeOf(0, 1) {
		t.Fatalf("首次组合 text=%q comp=%v", got, e.Composing())
	}
	b.Compose("zh")
	if got := e.Value().Text; got != "zh" || e.Composing() != input.RangeOf(0, 2) {
		t.Fatalf("组合更新应替换上次区间 text=%q comp=%v", got, e.Composing())
	}
	if len(calls) != 2 {
		t.Fatalf("组合串每键变更应回调（%d 次）", len(calls))
	}
	b.Compose("zh") // 完全相同的重送：no-op
	if len(calls) != 2 || e.Value().Text != "zh" {
		t.Fatalf("重复组合串应为 no-op: calls=%d text=%q", len(calls), e.Value().Text)
	}
	b.Commit("中")
	if got := e.Value().Text; got != "中" || !e.Composing().IsEmpty() {
		t.Fatalf("提交 text=%q comp=%v", got, e.Composing())
	}
	if e.FocusPosition() != 1 {
		t.Fatalf("提交后插入符 %d，期望 1", e.FocusPosition())
	}
	if len(calls) != 3 || calls[2] != "中" {
		t.Fatalf("提交应恰好一次且值完整: calls=%d last=%q", len(calls), calls[len(calls)-1])
	}
	if !e.Undo() {
		t.Fatal("提交应有撤销项")
	}
	if got := e.Value().Text; got != "" || e.FocusPosition() != 0 {
		t.Fatalf("撤销提交 text=%q pos=%d", got, e.FocusPosition())
	}

	// 取消：删除组合串，恢复组合前文本，不产生撤销项。
	e.SetValue(input.EditingValue{Text: "ab"})
	b.Compose("ni")
	if got := e.Value().Text; got != "niab" {
		t.Fatalf("取消前组合 text=%q", got)
	}
	b.Cancel()
	if got := e.Value().Text; got != "ab" || !e.Composing().IsEmpty() {
		t.Fatalf("取消后 text=%q comp=%v", got, e.Composing())
	}
	if e.FocusPosition() != 0 {
		t.Fatalf("取消后插入符 %d，期望 0", e.FocusPosition())
	}
	if e.Undo() {
		t.Fatal("取消不应产生撤销项")
	}
}

// TestTextAreaIMECommitReplacesSelection 提交替换选区：caret 在结果后、
// 提交一次回调且值完整、一次撤销恢复文本与选区。
func TestTextAreaIMECommitReplacesSelection(t *testing.T) {
	r, ta := mountTA(t, "hello world")
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	var calls []string
	ta.OnChanged = func(s string) { calls = append(calls, s) }

	e.SetSelection(input.RangeOf(0, 5)) // "hello"
	b.Compose("zhong")
	if got := e.Value().Text; got != "zhong world" {
		t.Fatalf("组合应替换选区: %q", got)
	}
	if e.Composing() != input.RangeOf(0, 5) {
		t.Fatalf("组合区间 %v", e.Composing())
	}
	b.Commit("中")
	if got := e.Value().Text; got != "中 world" || e.FocusPosition() != 1 {
		t.Fatalf("提交 text=%q pos=%d", got, e.FocusPosition())
	}
	if len(calls) != 2 || calls[1] != "中 world" {
		t.Fatalf("提交回调 calls=%d last=%q", len(calls), calls[len(calls)-1])
	}
	e.Undo()
	if got := e.Value().Text; got != "hello world" {
		t.Fatalf("撤销提交 %q", got)
	}
	if sel := e.Selection(); sel != input.RangeOf(0, 5) || e.FocusPosition() != 5 {
		t.Fatalf("撤销后选区 %v focus=%d", sel, e.FocusPosition())
	}
}

// TestTextAreaIMECancelRestores 取消恢复组合前文本/插入符，滚动偏移不变，
// 行节点组合区间清空。
func TestTextAreaIMECancelRestores(t *testing.T) {
	r, ta := mountTA(t, "abcd")
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	e.SetSelection(input.RangeAt(2))
	before := ta.scrollPx
	b.Compose("ni")
	if got := e.Value().Text; got != "abnicd" {
		t.Fatalf("组合 text=%q", got)
	}
	if n := ta.nodes[0]; n == nil || n.Text() == nil || n.Text().ComposingEnd <= n.Text().ComposingStart {
		t.Fatalf("行节点缺少组合区间: %+v", n)
	}
	b.Cancel()
	if got := e.Value().Text; got != "abcd" || e.FocusPosition() != 2 {
		t.Fatalf("取消后 text=%q pos=%d", got, e.FocusPosition())
	}
	if ta.hOff != 0 {
		t.Fatalf("取消后横向偏移异常: %v", ta.hOff)
	}
	if ta.scrollPx != before {
		t.Fatalf("取消后滚动偏移变化: %v -> %v", before, ta.scrollPx)
	}
	if n := ta.nodes[0]; n == nil || n.Text() == nil || n.Text().ComposingEnd != 0 || n.Text().ComposingStart != 0 {
		t.Fatalf("取消后行节点仍带组合区间: %+v", n.Text())
	}
}

// TestTextAreaIMEComposePositions 组合位置矩阵：文首/文中/文末/空行/最后一行；
// 提交落点正确、撤销恢复；长行水平滚动后组合区间映射到窗口。
func TestTextAreaIMEComposePositions(t *testing.T) {
	cases := []struct {
		name      string
		doc       string
		caret     int32
		want      string
		wantCaret int32
	}{
		{"文首", "abcd", 0, "你abcd", 1},
		{"文中", "abcd", 2, "ab你cd", 3},
		{"文末", "abcd", 4, "abcd你", 5},
		{"空行", "ab\n\ncd", 3, "ab\n你\ncd", 4},
		{"最后一行", "ab\n", 3, "ab\n你", 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, ta := mountTA(t, c.doc)
			e := ta.Editor()
			focusTA(r, ta)
			b := taIMEBind(t, r)
			e.SetSelection(input.RangeAt(c.caret))
			b.Compose("ni")
			if e.Composing() != input.RangeOf(c.caret, c.caret+2) {
				t.Fatalf("组合区间 %v，期望 [%d,%d)", e.Composing(), c.caret, c.caret+2)
			}
			b.Commit("你")
			if got := e.Value().Text; got != c.want {
				t.Fatalf("提交 text=%q，期望 %q", got, c.want)
			}
			if e.FocusPosition() != c.wantCaret {
				t.Fatalf("提交插入符 %d，期望 %d", e.FocusPosition(), c.wantCaret)
			}
			line := e.LineOf(e.FocusPosition())
			if n := ta.nodes[line]; n == nil || n.Text() == nil || n.Text().ComposingEnd != 0 {
				t.Fatalf("提交后行节点组合区间未清空")
			}
			e.Undo()
			if got := e.Value().Text; got != c.doc {
				t.Fatalf("撤销提交 %q", got)
			}
		})
	}

	// 长行水平滚动后：组合区间映射到行窗口，提交后清空。
	r, ta, e := mountLongArea(t)
	e.SetValue(input.EditingValue{Text: longLine()})
	focusTA(r, ta)
	b := taIMEBind(t, r)
	mid := e.LineEnd(0) / 2
	e.SetSelection(input.RangeAt(mid))
	ta.refresh()
	if ta.hOff <= 0 {
		t.Fatalf("中部插入符应横向滚入视口: %v", ta.hOff)
	}
	b.Compose("ni")
	spec := ta.nodes[0].Text()
	if spec == nil || spec.ComposingEnd <= spec.ComposingStart {
		t.Fatalf("长行窗口缺少组合区间映射: %+v", spec)
	}
	b.Commit("你")
	if !strings.Contains(e.LineText(0), "你") {
		t.Fatalf("长行提交未落模型: %.40q", e.LineText(0))
	}
	if spec := ta.nodes[0].Text(); spec == nil || spec.ComposingEnd != 0 {
		t.Fatalf("长行提交后组合区间未清空")
	}
}

// TestTextAreaIMECandidateAnchor 候选锚点：跟随插入符行/横向视口 clamp、
// 随纵向滚动移动、失焦清除；只读/禁用不报锚点。
func TestTextAreaIMECandidateAnchor(t *testing.T) {
	r, ta, rep := mountTAIME(t, manyLines(30))
	e := ta.Editor()
	r.click(ta.padX+2, taLineY(ta, 0))
	if rep.node == nil || rep.node != ta.rootNode || rep.owner == nil {
		t.Fatalf("聚焦应上报候选锚点: node=%v calls=%d", rep.node, rep.calls)
	}
	lineH := ta.lineH
	y0 := ta.padY + (lineH-ta.font.Size)/2
	if rep.rect.W() != 2 || rep.rect.H() != ta.font.Size || !taNear(rep.rect.Min.X, ta.padX) || !taNear(rep.rect.Min.Y, y0) {
		t.Fatalf("初始锚点 %v（期望 x=%v y=%v w=2 h=%v）", rep.rect, ta.padX, y0, ta.font.Size)
	}
	// 插入符换行：锚点 Y 移动一个行高。
	e.SetSelection(input.RangeAt(e.LineStart(1)))
	if d := rep.rect.Min.Y - y0; !taNear(d, lineH) {
		t.Fatalf("换行后锚点 Y 位移 %v，期望 %v", d, lineH)
	}
	// 纵向滚动：锚点跟随插入符的屏幕位置（随 scrollPx 反向移动）。
	for i := 0; i < 2; i++ {
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
	}
	if ta.scrollPx <= 0 {
		t.Fatalf("滚轮未生效: %v", ta.scrollPx)
	}
	if d := rep.rect.Min.Y - (y0 + lineH - ta.scrollPx); !taNear(d, 0) {
		t.Fatalf("滚动后锚点 Y=%v，期望 %v", rep.rect.Min.Y, y0+lineH-ta.scrollPx)
	}
	// 失焦：清除锚点。
	r.fm.Blur()
	if rep.node != nil || rep.rect != geom.ZeroRect {
		t.Fatalf("失焦后锚点未清除: node=%v rect=%v", rep.node, rep.rect)
	}

	// 横向：长行 End 贴边 clamp 在视口内，Home 回到左缘。
	r2, ta2, rep2 := mountTAIME(t, longLine())
	r2.click(ta2.padX+2, taLineY(ta2, 0))
	r2.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModControl})
	if ta2.hOff <= 0 {
		t.Fatalf("End 后应横向滚动: %v", ta2.hOff)
	}
	if want := ta2.padX + ta2.innerW - 3; !taNear(rep2.rect.Min.X, want) {
		t.Fatalf("行尾锚点 X=%v，期望贴右缘 %v", rep2.rect.Min.X, want)
	}
	if rep2.rect.Max.X > ta2.padX+ta2.innerW+0.5 {
		t.Fatalf("锚点越出视口: %v", rep2.rect)
	}
	r2.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeHome, Mods: input.ModControl})
	if !taNear(rep2.rect.Min.X, ta2.padX) {
		t.Fatalf("Home 后锚点 X=%v，期望 %v", rep2.rect.Min.X, ta2.padX)
	}

	// 只读/禁用不拉 IME、不报锚点。
	r3 := newControlRig()
	rep3 := &taIMECapture{}
	r3.ctx.ReportIMECaret = func(owner any, node *scene.Node, local geom.Rect) {
		rep3.node, rep3.rect = node, local
	}
	ta3 := NewTextArea("")
	ta3.Value = "readonly"
	ta3.ReadOnly = true
	ta3.Width, ta3.Height = 360, 160
	r3.mount(ta3)
	r3.click(ta3.padX+2, taLineY(ta3, 0))
	if taIMEBind(t, r3).Focused() {
		t.Fatal("只读控件不应拉起输入法会话")
	}
	if rep3.node != nil {
		t.Fatal("只读控件不应上报候选锚点")
	}
	r4 := newControlRig()
	ta4 := NewTextArea("")
	ta4.Value = "disabled"
	ta4.Disabled = true
	ta4.Width, ta4.Height = 360, 160
	r4.mount(ta4)
	r4.click(ta4.padX+2, taLineY(ta4, 0))
	if taIMEBind(t, r4).Focused() {
		t.Fatal("禁用控件不应拉起输入法会话")
	}
}

// TestTextAreaIMEKeyOwnership 组合期间普通键归 IME（含 Esc 不取消组合），
// Ctrl 快捷键归编辑器；C/V/X/Z 不破坏组合；提交仍可上屏。
func TestTextAreaIMEKeyOwnership(t *testing.T) {
	r, ta := mountTA(t, "ab")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	b.Compose("ni")
	if got := e.Value().Text; got != "niab" {
		t.Fatalf("组合 text=%q", got)
	}
	before := e.Value().Text
	for _, k := range []input.KeyCode{input.CodeEnter, input.CodeTab, input.CodeEscape,
		input.CodeBackspace, input.CodeDelete, input.CodeLeft, input.CodeRight,
		input.CodeUp, input.CodeDown, input.CodeHome, input.CodeEnd} {
		taKey(r, k, 0)
	}
	taType(r, " ", 0)
	if got := e.Value().Text; got != before || e.Composing().IsEmpty() {
		t.Fatalf("组合期普通键改动了模型: %q comp=%v", got, e.Composing())
	}
	// Ctrl+A 归编辑器：全选但组合保持。
	taClipKeys(r, input.CodeA, input.ModControl)
	if sel := e.Selection(); sel != input.RangeOf(0, e.Len()) {
		t.Fatalf("组合期 Ctrl+A 选区 %v", sel)
	}
	// Ctrl+C 复制当前选区；C/V/X/Z 不破坏组合。
	taClipKeys(r, input.CodeC, input.ModControl)
	if txt, _ := e.Clipboard.ReadText(); txt != before {
		t.Fatalf("组合期复制 %q", txt)
	}
	taClipKeys(r, input.CodeV, input.ModControl)
	taClipKeys(r, input.CodeX, input.ModControl)
	taClipKeys(r, input.CodeZ, input.ModControl)
	taClipKeys(r, input.CodeY, input.ModControl)
	if got := e.Value().Text; got != before || e.Composing().IsEmpty() {
		t.Fatalf("组合期 Ctrl 命令破坏了模型: %q comp=%v", got, e.Composing())
	}
	// 提交上屏。
	b.Commit("你")
	if got := e.Value().Text; got != "你ab" {
		t.Fatalf("组合期命令后提交 %q", got)
	}
}

// TestTextAreaIMEMaxLength 组合中暂超 MaxLength、提交按剩余额度截断，
// 不产生半个字符。
func TestTextAreaIMEMaxLength(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.MaxLength = 5
	ta.Value = "abc"
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	e.SetSelection(input.RangeAt(3))
	b.Compose("nihaoma") // 组合串暂超上限
	if got := e.Len(); got != 10 {
		t.Fatalf("组合中应暂超 MaxLength: len=%d", got)
	}
	b.Commit("你好")
	if got := e.Value().Text; got != "abc你好" {
		t.Fatalf("提交截断 %q", got)
	}
	if e.Len() != 5 || e.FocusPosition() != 5 {
		t.Fatalf("截断后 len=%d pos=%d", e.Len(), e.FocusPosition())
	}

	// 额度用尽：提交被截为空插入，文本回到提交前，不产生半个字符。
	r2 := newControlRig()
	ta2 := NewTextArea("")
	ta2.MaxLength = 5
	ta2.Value = "abcde"
	ta2.Width, ta2.Height = 360, 160
	r2.mount(ta2)
	e2 := ta2.Editor()
	focusTA(r2, ta2)
	b2 := taIMEBind(t, r2)
	e2.SetSelection(input.RangeAt(5))
	b2.Compose("ni")
	if got := e2.Value().Text; got != "abcdeni" {
		t.Fatalf("满额组合暂超 %q", got)
	}
	b2.Commit("你好")
	if got := e2.Value().Text; got != "abcde" {
		t.Fatalf("满额提交应截为空插入: %q", got)
	}
	if e2.Len() != 5 || e2.FocusPosition() != 5 || !e2.Composing().IsEmpty() {
		t.Fatalf("满额提交后 len=%d pos=%d comp=%v", e2.Len(), e2.FocusPosition(), e2.Composing())
	}
}

// TestTextAreaIMEFocusCancel 失焦取消组合（平台契约），重新聚焦后组合可用。
func TestTextAreaIMEFocusCancel(t *testing.T) {
	r, ta := mountTA(t, "abc")
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	b.Compose("ni")
	if got := e.Value().Text; got != "niabc" {
		t.Fatalf("组合 text=%q", got)
	}
	if !b.Focused() {
		t.Fatal("组合中绑定应为聚焦")
	}
	r.fm.Blur()
	if got := e.Value().Text; got != "abc" {
		t.Fatalf("失焦应取消组合串: %q", got)
	}
	if !e.Composing().IsEmpty() || e.FocusPosition() != 0 {
		t.Fatalf("失焦后 comp=%v pos=%d", e.Composing(), e.FocusPosition())
	}
	if b.Focused() {
		t.Fatal("失焦后绑定仍为聚焦")
	}
	// 重新聚焦后可继续组合/提交。
	focusTA(r, ta)
	b.Compose("zh")
	b.Commit("中")
	if got := e.Value().Text; got != "中abc" {
		t.Fatalf("重新聚焦后提交 %q", got)
	}
}

// TestTextAreaIMEClickWhileComposing 组合期点击的现状契约（OPEN-CLICK-COMPOSING）：
// 控件层不主动提交/取消组合，只移动选中位置；提交仍落在组合区间。
// 真实平台（TSF/IMM）是否在点击时先提交由 T8 真机矩阵裁决。
func TestTextAreaIMEClickWhileComposing(t *testing.T) {
	r, ta := mountTA(t, "abcd")
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	e.SetSelection(input.RangeAt(0))
	b.Compose("ni")
	if got := e.Value().Text; got != "niabcd" {
		t.Fatalf("组合 text=%q", got)
	}
	// 点击到第 3 列：组合区间保持，选区移到点击处。
	r.click(taCol(ta, "niabcd", 3), taLineY(ta, 0))
	if e.Composing() != input.RangeOf(0, 2) {
		t.Fatalf("组合期点击不应清组合区间: %v", e.Composing())
	}
	if e.FocusPosition() != 3 || !e.Selection().IsEmpty() {
		t.Fatalf("组合期点击应只移动选中位置: pos=%d sel=%v", e.FocusPosition(), e.Selection())
	}
	b.Commit("你")
	if got := e.Value().Text; got != "你abcd" {
		t.Fatalf("组合期点击后提交 %q", got)
	}
	if e.FocusPosition() != 1 {
		t.Fatalf("提交后插入符 %d，期望 1", e.FocusPosition())
	}
}

// TestTextAreaMultilineLines 多行行模型：空文档 1 行、仅换行、连续空行、
// 末尾换行产生最后空行、LineStart/LineEnd 一致；D3 换行管线；
// 跨行选区剪切合并与撤销。
func TestTextAreaMultilineLines(t *testing.T) {
	// 行模型一致性。
	for _, doc := range []string{"", "\n", "\n\n\n", "ab\ncd\n", "ab\n\ncd"} {
		_, ta := mountTA(t, doc)
		e := ta.Editor()
		if got, want := e.LineCount(), int32(strings.Count(doc, "\n"))+1; got != want {
			t.Fatalf("doc=%q 行数 %d，期望 %d", doc, got, want)
		}
		runes := []rune(doc)
		for line := int32(0); line < e.LineCount(); line++ {
			ls, le := e.LineStart(line), e.LineEnd(line)
			if got := e.LineText(line); got != string(runes[ls:le]) {
				t.Fatalf("doc=%q 行 %d 文本 %q 与区间 [%d,%d) 不一致", doc, line, got, ls, le)
			}
			if line+1 < e.LineCount() && e.LineStart(line+1) != le+1 {
				t.Fatalf("doc=%q 行 %d 与下一行不连续", doc, line)
			}
		}
		if last := e.LineCount() - 1; e.LineEnd(last) != e.Len() {
			t.Fatalf("doc=%q 末行行尾应为文末: %d len=%d", doc, e.LineEnd(last), e.Len())
		} else if (doc == "" || strings.HasSuffix(doc, "\n")) && e.LineStart(last) != e.Len() {
			t.Fatalf("doc=%q 末尾空行行首应为文末: %d len=%d", doc, e.LineStart(last), e.Len())
		}
	}

	// D3：KeyDown Enter 不插文本，换行走字符管线（Text="\r"）。
	r, ta := mountTA(t, "x")
	e := ta.Editor()
	focusTA(r, ta)
	taCaret(ta, 1)
	taKey(r, input.CodeEnter, 0)
	if got := e.Value().Text; got != "x" {
		t.Fatalf("KeyDown Enter 插入了文本: %q", got)
	}
	typeEnter(r)
	if got := e.Value().Text; got != "x\n" || e.LineCount() != 2 {
		t.Fatalf("字符管线换行 %q lines=%d", got, e.LineCount())
	}

	// 跨行选区剪切合并成单行；撤销恢复文本。
	r2, ta2 := mountTA(t, "ab\ncd")
	e2 := ta2.Editor()
	e2.Clipboard = input.NewMemoryClipboard()
	focusTA(r2, ta2)
	e2.SetSelection(input.RangeOf(1, 5)) // "b\ncd"
	taClipKeys(r2, input.CodeX, input.ModControl)
	if got := e2.Value().Text; got != "a" || e2.LineCount() != 1 {
		t.Fatalf("跨行剪切合并 %q lines=%d", got, e2.LineCount())
	}
	taClipKeys(r2, input.CodeZ, input.ModControl)
	if got := e2.Value().Text; got != "ab\ncd" || e2.LineCount() != 2 {
		t.Fatalf("撤销跨行剪切 %q lines=%d", got, e2.LineCount())
	}
}

// TestTextAreaIMETabPaste 粘贴的 \t 保留在模型并参与排版/命中（D2：
// Tab 键本身仍为焦点遍历不插字）；记录 tab advance 作为 GAP-TAB-RENDER 证据。
func TestTextAreaIMETabPaste(t *testing.T) {
	r, ta := mountTA(t, "")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.Clipboard.WriteText("a\tb")
	focusTA(r, ta)
	taClipKeys(r, input.CodeV, input.ModControl)
	if got := e.Value().Text; got != "a\tb" || e.Len() != 3 {
		t.Fatalf("粘贴 tab 保留 %q len=%d", got, e.Len())
	}
	// Tab 键仍是焦点遍历，不插入制表符。
	taKey(r, input.CodeTab, 0)
	if got := e.Value().Text; got != "a\tb" {
		t.Fatalf("Tab 键插入了文本: %q", got)
	}
	// 测量：tab 按制表位展开为 N 个空格（与逐字累计同宽）；非 tab 用字体 advance。
	rs, cum := ta.hLine(0)
	space := taSpaceAdvance(ta.font)
	if len(rs) != 3 || len(cum) != 4 {
		t.Fatalf("行度量 len(rs)=%d len(cum)=%d", len(rs), len(cum))
	}
	tabN := taTabSpaces(space, cum[1])
	tabW := float32(tabN) * space
	if tabW <= 0 {
		t.Fatalf("tab 制表位宽为 0")
	}
	if !taNear(cum[2]-cum[1], tabW) {
		t.Fatalf("tab 展开宽 %v，期望 %v（%d 空格）", cum[2]-cum[1], tabW, tabN)
	}
	advA := text.RunAdvances(rs[0:1], ta.font)[0]
	advB := text.RunAdvances(rs[2:3], ta.font)[0]
	if !taNear(cum[1], advA) || !taNear(cum[3]-cum[2], advB) {
		t.Fatalf("非 tab rune 度量不一致: a=%v/%v b=%v/%v", cum[1], advA, cum[3]-cum[2], advB)
	}
	t.Logf("FIX-TA-TAB 证据: tab=%v（%d 空格）a=%.2f b=%.2f", tabW, tabN, advA, advB)
	// 渲染展开：节点文本不含 \t，展开为制表位空格；选区按显示坐标映射。
	n0 := ta.nodes[0]
	if src := n0.Text().Src; strings.Contains(src, "\t") || len([]rune(src)) != 2+tabN {
		t.Fatalf("节点未按制表位展开: %q（期望 %d 列）", src, 2+tabN)
	}
	e.SelectAll()
	if spec := n0.Text(); spec.SelStart != 0 || int(spec.SelEnd) != 2+tabN {
		t.Fatalf("选区未映射到显示坐标: [%d,%d)", spec.SelStart, spec.SelEnd)
	}
	e.SetSelection(input.RangeAt(3))
	// 命中：tab 宽度区间内落 col 1，b 之后落 col 2/3。
	if col := ta.colAtX(0, cum[1]+(cum[2]-cum[1])*0.5); col != 1 {
		t.Fatalf("tab 中点命中 col=%d，期望 1", col)
	}
	if col := ta.colAtX(0, cum[2]+1); col != 2 {
		t.Fatalf("b 起点命中 col=%d，期望 2", col)
	}
	taKey(r, input.CodeEnd, 0)
	if e.FocusPosition() != 3 {
		t.Fatalf("End 后插入符 %d，期望 3", e.FocusPosition())
	}
}
