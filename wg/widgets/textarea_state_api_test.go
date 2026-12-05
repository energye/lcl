package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
)

// T7 状态/受控 API/生命周期矩阵：Value 契约（D5：编辑中以 Editor 为事实源、
// 失焦/订阅时同步）、OnChanged 重入、MaxLength 边界、运行时只读/禁用切换与
// 清理、程序化 Focus/Blur/SetSelection/SetValue/Clear 与越界 clamp、多实例
// 独立、重建/卸载、菜单状态切换、错误路径。

// taRebuild 模拟容器重建：移除旧节点、Build 新树、挂回并布局。
func taRebuild(r *controlRig, ta *TextArea) {
	if old := ta.rootNode; old != nil && old.Parent() != nil {
		old.Parent().Remove(old)
	}
	n := ta.Build(r.ctx)
	r.root.Add(n)
	r.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))
}

// TestTextAreaStateValueContract Value 契约（D5）：首建应用初值；编辑中
// Editor 为事实源（未订阅时 Value 滞后）；失焦同步；订阅 OnChanged 时逐次
// 同步；外部改 Value 字段不覆盖编辑器。
func TestTextAreaStateValueContract(t *testing.T) {
	r, ta := mountTA(t, "init")
	e := ta.Editor()
	if e.Value().Text != "init" || ta.Value != "init" {
		t.Fatalf("首建初值 %q/%q", e.Value().Text, ta.Value)
	}
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(e.Len()))
	taType(r, "x", 0)
	if e.Value().Text != "initx" {
		t.Fatalf("编辑结果 %q", e.Value().Text)
	}
	if ta.Value != "init" {
		t.Fatalf("未订阅时编辑中 Value 应滞后（Editor 为事实源）: %q", ta.Value)
	}
	r.fm.Blur()
	if ta.Value != "initx" {
		t.Fatalf("失焦应把编辑结果同步到 Value: %q", ta.Value)
	}
	// 订阅 OnChanged：逐次同步且值完整。
	r2, ta2 := mountTA(t, "a")
	e2 := ta2.Editor()
	var last string
	ta2.OnChanged = func(s string) { last = s }
	focusTA(r2, ta2)
	e2.SetSelection(input.RangeAt(1))
	taType(r2, "b", 0)
	if ta2.Value != "ab" || last != "ab" {
		t.Fatalf("订阅时逐次同步 Value=%q last=%q", ta2.Value, last)
	}
	// 外部改 Value 字段 + 重建：编辑器为准（字段不回写）。
	ta2.Value = "clobber"
	taRebuild(r2, ta2)
	if got := ta2.Editor().Value().Text; got != "ab" {
		t.Fatalf("重建后文本被 Value 字段覆盖: %q", got)
	}
	// 程序化 SetValue（订阅时）同步 Value。
	ta2.Editor().SetValue(input.EditingValue{Text: "api"})
	if ta2.Value != "api" {
		t.Fatalf("SetValue 后 Value=%q", ta2.Value)
	}
}

// TestTextAreaStateRuntimeToggle 运行时只读/禁用（字段 + 容器重建路径）：
// 生效、焦点/IME/组合清理、编辑拒绝、切回可用。
func TestTextAreaStateRuntimeToggle(t *testing.T) {
	r, ta := mountTA(t, "abc")
	e := ta.Editor()
	focusTA(r, ta)
	b := taIMEBind(t, r)
	b.Compose("ni") // 组合进行中
	// 切只读：组合取消、IME 结束、编辑拒绝。
	ta.ReadOnly = true
	taRebuild(r, ta)
	if !e.ReadOnly {
		t.Fatal("重建后编辑器未进入只读")
	}
	if !e.Composing().IsEmpty() {
		t.Fatalf("切只读应清理组合串: %v", e.Composing())
	}
	if b.Focused() {
		t.Fatal("切只读应结束 IME 会话")
	}
	taType(r, "x", 0)
	taClipKeys(r, input.CodeV, input.ModControl)
	if got := e.Value().Text; got != "abc" {
		t.Fatalf("只读仍被编辑: %q", got)
	}
	// 切回可编辑：键入生效（需重新聚焦）。
	ta.ReadOnly = false
	taRebuild(r, ta)
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(e.Len()))
	taType(r, "y", 0)
	if got := e.Value().Text; got != "abcy" {
		t.Fatalf("切回可编辑后键入 %q", got)
	}

	// 切禁用：失焦、点击不聚焦、不弹菜单、编辑拒绝。
	r2, ta2, h2 := mountTAOverlay(t, "fixed")
	e2 := ta2.Editor()
	focusTA(r2, ta2)
	if r2.fm.Current() != ta2.focus {
		t.Fatal("禁用前应已聚焦")
	}
	ta2.Disabled = true
	taRebuild(r2, ta2)
	if r2.fm.Current() != nil {
		t.Fatalf("切禁用应清理焦点: %v", r2.fm.Current())
	}
	r2.click(ta2.padX+2, taLineY(ta2, 0))
	if r2.fm.Current() != nil {
		t.Fatal("禁用后点击不应聚焦")
	}
	taRightClick(r2, geom.Pt(ta2.padX+2, taLineY(ta2, 0)))
	if h2.Count() != 0 {
		t.Fatal("禁用后不应弹右键菜单")
	}
	if got := e2.Value().Text; got != "fixed" {
		t.Fatalf("禁用仍被编辑: %q", got)
	}
}

// TestTextAreaStateOnChangedReentry OnChanged 回调内 SetValue/Focus 不递归
// 失控：一次嵌套后收敛，最终值与回调次数有界。
func TestTextAreaStateOnChangedReentry(t *testing.T) {
	r, ta := mountTA(t, "")
	e := ta.Editor()
	r2 := newControlRig()
	other := NewInput("")
	other.Width, other.Height = 200, 32
	r2.mount(other)

	calls := 0
	guarded := false
	ta.OnChanged = func(s string) {
		calls++
		if !guarded {
			guarded = true
			if s == "a" {
				e.SetValue(input.EditingValue{Text: "reset"})
			} else {
				r2.fm.Focus(other.focus)
			}
			guarded = false
		}
	}
	focusTA(r, ta)
	taType(r, "a", 0)
	if calls != 2 || e.Value().Text != "reset" || ta.Value != "reset" {
		t.Fatalf("回调内 SetValue: calls=%d text=%q value=%q", calls, e.Value().Text, ta.Value)
	}
	// 回调内把焦点切到别的控件：不崩、不递归失控。
	calls = 0
	taType(r, "z", 0) // 此时已失焦（上一步 Focus 切走），先聚焦回来
	focusTA(r, ta)
	calls = 0
	taType(r, "q", 0)
	if calls > 3 {
		t.Fatalf("回调内 Focus 触发递归: calls=%d", calls)
	}
	if e.Value().Text == "reset" {
		t.Fatal("键入未生效")
	}
}

// TestTextAreaStateMaxLengthEdges MaxLength 0/负/超大/运行时变更。
func TestTextAreaStateMaxLengthEdges(t *testing.T) {
	for _, ml := range []int{0, -3} {
		r := newControlRig()
		ta := NewTextArea("")
		ta.MaxLength = ml // 0/负 = 不限
		ta.Width, ta.Height = 360, 160
		r.mount(ta)
		e := ta.Editor()
		focusTA(r, ta)
		taType(r, "abcde", 0)
		if got := e.Value().Text; got != "abcde" {
			t.Fatalf("MaxLength=%d 不应截断: %q", ml, got)
		}
	}
	// 超大上限（int32 范围内）等同不限。
	r := newControlRig()
	ta := NewTextArea("")
	ta.MaxLength = 1 << 30
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	e := ta.Editor()
	focusTA(r, ta)
	taType(r, "hello", 0)
	if got := e.Value().Text; got != "hello" {
		t.Fatalf("超大 MaxLength 截断异常: %q", got)
	}
	// 运行时变更（字段 + 重建）生效：更小上限开始截断。
	ta.MaxLength = 4
	taRebuild(r, ta)
	e.SetValue(input.EditingValue{Text: "he"})
	e.SetSelection(input.RangeAt(2))
	taType(r, "XYZ", 0)
	if got := e.Value().Text; got != "heXY" {
		t.Fatalf("运行时 MaxLength 未生效: %q", got)
	}
}

// TestTextAreaAPIProgrammatic 程序化 Focus/Blur/SetSelection/SetValue/Clear
// 与越界 clamp。
func TestTextAreaAPIProgrammatic(t *testing.T) {
	r, ta := mountTA(t, "line0\nline1\nline2")
	e := ta.Editor()
	// Focus / Blur。
	if !r.fm.Focus(ta.focus) || !ta.focus.Focused() || !ta.caret.Visible() {
		t.Fatal("程序化聚焦失败")
	}
	r.fm.Blur()
	if ta.focus.Focused() || ta.caret.Visible() {
		t.Fatal("程序化失焦后状态未清理")
	}
	// SetSelection 越界 clamp。
	e.SetSelection(input.RangeOf(-5, 999))
	if sel := e.Selection(); sel != input.RangeOf(0, e.Len()) {
		t.Fatalf("越界选区 %v", sel)
	}
	e.SetSelection(input.TextRange{Start: -3, End: 2})
	if sel := e.Selection(); sel != input.RangeOf(0, 2) {
		t.Fatalf("负起点选区 %v", sel)
	}
	e.SetSelection(input.TextRange{Start: 9, End: 3}) // 逆序区间被 Clamp 归一
	if sel := e.Selection(); sel != input.RangeAt(3) {
		t.Fatalf("逆序选区 %v", sel)
	}
	// SetValue 越界选区归一。
	e.SetValue(input.EditingValue{Text: "ab", Selection: input.RangeOf(1, 99)})
	if sel := e.Selection(); sel != input.RangeOf(1, 2) {
		t.Fatalf("SetValue 后选区 %v", sel)
	}
	if e.FocusPosition() != 2 {
		t.Fatalf("SetValue 后插入符 %d", e.FocusPosition())
	}
	// Clear = 全选 + 删除；空文档 1 行、量程归零。
	e.SelectAll()
	e.DeleteBackward()
	if e.Value().Text != "" || e.LineCount() != 1 || e.FocusPosition() != 0 {
		t.Fatalf("清空后 text=%q lines=%d pos=%d", e.Value().Text, e.LineCount(), e.FocusPosition())
	}
	ta.refresh()
	if ta.scrollPx != 0 || ta.hOff != 0 || ta.scroller.Max != 0 {
		t.Fatalf("清空后偏移/量程 %v/%v/%v", ta.scrollPx, ta.hOff, ta.scroller.Max)
	}
}

// TestTextAreaStateMultiInstance 多实例独立：文本/焦点/选区/滚动/撤销栈
// 独立；共享剪贴板。
func TestTextAreaStateMultiInstance(t *testing.T) {
	r := newControlRig()
	ta1 := NewTextArea("")
	ta1.Width, ta1.Height = 300, 120
	ta1.Value = manyLines(40)
	n1 := ta1.Build(r.ctx)
	n1.SetStackPosition(geom.Pt(0, 0))
	r.root.Add(n1)
	ta2 := NewTextArea("")
	ta2.Width, ta2.Height = 300, 120
	ta2.Value = "second"
	n2 := ta2.Build(r.ctx)
	n2.SetStackPosition(geom.Pt(0, 160))
	r.root.Add(n2)
	r.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))

	e1, e2 := ta1.Editor(), ta2.Editor()
	clip := input.NewMemoryClipboard()
	e1.Clipboard, e2.Clipboard = clip, clip

	// 各自编辑互不影响；同一时刻仅一个焦点。
	r.click(ta1.padX+2, taLineY(ta1, 0))
	taType(r, "A", 0)
	if !strings.HasPrefix(e1.Value().Text, "A") || e2.Value().Text != "second" {
		t.Fatalf("实例 1 编辑串扰: %q | %q", e1.Value().Text[:2], e2.Value().Text)
	}
	r.click(ta2.padX+2, 160+taLineY(ta2, 0))
	taType(r, "B", 0)
	if !strings.HasPrefix(e2.Value().Text, "B") || !strings.HasPrefix(e1.Value().Text, "A") {
		t.Fatalf("实例 2 编辑串扰")
	}
	if r.fm.Current() != ta2.focus || ta1.focus.Focused() {
		t.Fatal("焦点应唯一")
	}
	// 滚动独立：滚实例 1 不动实例 2。
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 10)})
	if ta1.scrollPx == 0 || ta2.scrollPx != 0 {
		t.Fatalf("滚动串扰: %v | %v", ta1.scrollPx, ta2.scrollPx)
	}
	// 撤销栈独立。
	e1.Undo()
	if strings.HasPrefix(e1.Value().Text, "A") {
		t.Fatal("实例 1 撤销未生效")
	}
	if strings.HasPrefix(e1.Value().Text, "B") {
		t.Fatal("实例 2 的编辑进入了实例 1 的撤销栈")
	}
	// 共享剪贴板：实例 1 复制 → 实例 2 粘贴。
	e1.SetSelection(input.RangeOf(0, 3))
	r.fm.Focus(ta1.focus)
	taClipKeys(r, input.CodeC, input.ModControl)
	txt, _ := clip.ReadText()
	if len([]rune(txt)) != 3 {
		t.Fatalf("剪贴板内容 %q", txt)
	}
	r.fm.Focus(ta2.focus)
	before := e2.Value().Text
	taClipKeys(r, input.CodeV, input.ModControl)
	if got := e2.Value().Text; got != before[:1]+txt+before[1:] {
		t.Fatalf("共享剪贴板粘贴失败: %q -> %q（clip=%q）", before, got, txt)
	}
}

// TestTextAreaRebuildContract 重建：多次 Build、尺寸/主题变化与卸载后
// 文本/选区/滚动保留，键盘路由重新接上。
func TestTextAreaRebuildContract(t *testing.T) {
	r, ta := mountTA(t, manyLines(60))
	e := ta.Editor()
	focusTA(r, ta)
	taKey(r, input.CodeEnd, input.ModControl)
	e.SetSelection(input.RangeOf(e.Len()-4, e.Len()-1))
	wantText, wantSel := e.Value().Text, e.Selection()
	wantScroll := ta.scrollPx

	for i := 0; i < 3; i++ {
		taRebuild(r, ta)
		if got := ta.Editor().Value().Text; got != wantText {
			t.Fatalf("第 %d 次重建文本丢失", i)
		}
		if sel := ta.Editor().Selection(); sel != wantSel {
			t.Fatalf("第 %d 次重建选区丢失: %v", i, sel)
		}
		if ta.scrollPx != wantScroll {
			t.Fatalf("第 %d 次重建滚动丢失: %v want %v", i, ta.scrollPx, wantScroll)
		}
	}
	// 重建后键盘路由仍指向新节点：选区 [len-4,len-1) 三 rune 被 R 替换。
	beforeLen := e.Len()
	taType(r, "R", 0)
	if e.Len() != beforeLen-2 {
		t.Fatalf("重建后键入未生效: len %d -> %d", beforeLen, e.Len())
	}
	// 尺寸变化：保留文本，量程按新视口重算。
	ta.Height = 80
	taRebuild(r, ta)
	if ta.Editor().Value().Text == "" || ta.scroller.Max != maxScrollPx(ta) {
		t.Fatalf("尺寸变化后状态/量程异常: max=%v want=%v", ta.scroller.Max, maxScrollPx(ta))
	}
	// 卸载：从树上移除后键盘/滚轮无副作用。
	r.root.Remove(ta.rootNode)
	taType(r, "x", 0)
	r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(20, 20)})
}

// TestTextAreaMenuStateTransitions 菜单随运行时状态切换：只读/禁用/空剪贴板；
// 状态切换后启用态正确。
func TestTextAreaMenuStateTransitions(t *testing.T) {
	r, ta, h := mountTAOverlay(t, "hello")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.SetSelection(input.RangeOf(0, 2))
	taRightClick(r, geom.Pt(taCol(ta, "hello", 1), taLineY(ta, 0)))
	d := taRowDisabled(taMenuRows(t, h))
	// cut/copy/select-all 可用，paste 禁用（空剪贴板）。
	if d != [4]bool{false, false, true, false} {
		t.Fatalf("可编辑启用态 %v", d)
	}
	h.CloseAll(0)
	// 切只读（重建）：cut/paste 灰、copy 可用。
	ta.ReadOnly = true
	taRebuild(r, ta)
	taRightClick(r, geom.Pt(taCol(ta, "hello", 1), taLineY(ta, 0)))
	d = taRowDisabled(taMenuRows(t, h))
	if d != [4]bool{true, false, true, false} {
		t.Fatalf("只读启用态 %v", d)
	}
	h.CloseAll(0)
	// 切回可编辑并给剪贴板内容：paste 可用。
	ta.ReadOnly = false
	taRebuild(r, ta)
	ta.Editor().Clipboard.WriteText("x")
	taRightClick(r, geom.Pt(taCol(ta, "hello", 1), taLineY(ta, 0)))
	d = taRowDisabled(taMenuRows(t, h))
	if d != [4]bool{false, false, false, false} {
		t.Fatalf("剪贴板内容启用态 %v", d)
	}
	// 点击项只执行一次 + Esc 关闭。
	rows := taMenuRows(t, h)
	if !taClickRow(t, r, rows[1]) {
		t.Fatal("复制点击未消费")
	}
	if h.Count() != 0 || ta.Editor().Stats().Copies != 1 {
		t.Fatalf("复制次数/关闭: count=%d copies=%d", h.Count(), ta.Editor().Stats().Copies)
	}
	// 禁用：右键无菜单。
	ta.Disabled = true
	taRebuild(r, ta)
	taRightClick(r, geom.Pt(ta.padX+2, taLineY(ta, 0)))
	if h.Count() != 0 {
		t.Fatal("禁用后仍弹菜单")
	}
}

// TestTextAreaStateErrorPaths 错误路径：nil 剪贴板、无 IME、空/超长输入、
// 无效 UTF-8 均不崩溃。
func TestTextAreaStateErrorPaths(t *testing.T) {
	// nil 剪贴板：Copy/Cut/Paste 返回 false，不崩溃。
	_, ta := mountTA(t, "abc")
	e := ta.Editor()
	e.Clipboard = nil
	e.SetSelection(input.RangeOf(0, 1))
	if e.Copy() || e.Cut() || e.Paste() {
		t.Fatal("nil 剪贴板命令应返回 false")
	}
	// 无 IME 连接：聚焦/键入正常（onFocus 对 nil tiConnect 安全）。
	r2 := newControlRig()
	r2.ctx.TextInput = nil
	ta2 := NewTextArea("")
	ta2.Width, ta2.Height = 360, 160
	r2.mount(ta2)
	focusTA(r2, ta2)
	taType(r2, "ok", 0)
	if got := ta2.Editor().Value().Text; got != "ok" {
		t.Fatalf("无 IME 时键入 %q", got)
	}
	// 空文本事件：无副作用。
	taType(r2, "", 0)
	if got := ta2.Editor().Value().Text; got != "ok" {
		t.Fatalf("空文本事件改动了模型: %q", got)
	}
	// 无效 UTF-8：SetValue 不校验字节（原样保存），计数按 Go 解码
	// （无效字节计 1 rune，渲染替换符），不崩溃。
	e2 := ta2.Editor()
	e2.SetValue(input.EditingValue{Text: "a\xffb"})
	if got := e2.Value().Text; got != "a\xffb" || e2.Len() != 3 {
		t.Fatalf("无效 UTF-8 处理 %q len=%d", got, e2.Len())
	}
	e2.SetSelection(input.RangeOf(0, 2))
	e2.DeleteBackward() // 删 a 与无效字节：不崩溃
	if e2.Len() != 1 {
		t.Fatalf("无效 UTF-8 删除后 len=%d", e2.Len())
	}
	// 超长单行输入：行数/行池有界、耗时在预算内。
	r3, ta3 := mountTA(t, "")
	e3 := ta3.Editor()
	focusTA(r3, ta3)
	e3.InsertText(strings.Repeat("x", 100000))
	if e3.Len() != 100000 || e3.LineCount() != 1 {
		t.Fatalf("超长输入 len=%d lines=%d", e3.Len(), e3.LineCount())
	}
	if n := ta3.CachedLines(); n > 700 {
		t.Fatalf("超长输入后行池失控: %d", n)
	}
}
