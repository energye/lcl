package input

import (
	"fmt"
	"testing"
)

// TestSetComposingRegionDedupesRepeat 锁定组合串重送去重与撤销语义：
// 重发同一组合串 no-op（不通知/不重建）；组合期**不入撤销栈**（预编辑是
// 瞬态），提交时生成一条可撤销项（回到组合开始前的文本与选区）。
func TestSetComposingRegionDedupesRepeat(t *testing.T) {
	e := NewTextEditor(false)
	notify := 0
	e.OnChanged = func(EditingValue) { notify++ }

	e.SetComposingRegion(0, 0, "zh")
	e.SetComposingRegion(0, 0, "zh") // 重送同一组合串：no-op
	if notify != 1 {
		t.Fatalf("重复组合串通知 %d 次，期望 1", notify)
	}
	if v := e.Value(); v.Composing != RangeOf(0, 2) {
		t.Fatalf("组合区间 = %+v", v.Composing)
	}
	// 组合期不入撤销栈：此时 Undo 应无事可做。
	if e.Undo() {
		t.Fatal("组合期不应产生撤销项")
	}

	// 组合串变化仍必须通知。
	notify = 0
	e.SetComposingRegion(0, 0, "z")
	e.SetComposingRegion(0, 1, "zh")
	if notify != 2 {
		t.Fatalf("变化组合串通知 %d 次，期望 2", notify)
	}
	if v := e.Value(); v.Text != "zh" || v.Composing != RangeOf(0, 2) {
		t.Fatalf("组合态 text=%q composing=%+v", v.Text, v.Composing)
	}

	// 提交 = 一条撤销项：撤销回到组合开始前（空文本、无组合）。
	e.CommitComposingWith("中")
	if v := e.Value(); v.Text != "中" || !v.Composing.IsEmpty() {
		t.Fatalf("提交后 text=%q composing=%+v", v.Text, v.Composing)
	}
	if !e.Undo() {
		t.Fatal("提交应留下撤销项")
	}
	if v := e.Value(); v.Text != "" || !v.Composing.IsEmpty() {
		t.Fatalf("撤销提交后 text=%q composing=%+v", v.Text, v.Composing)
	}
	if !e.Redo() || e.Value().Text != "中" {
		t.Fatalf("重做提交后 text=%q", e.Value().Text)
	}
}

// TestComposingClausesLifecycle 组合分段：样式随组合更新/提交清理，
// 同文同样式重送是 no-op。
func TestComposingClausesLifecycle(t *testing.T) {
	e := NewTextEditor(false)
	e.InsertText("xy")
	clauses := []CompClause{
		{Range: TextRange{Start: 0, End: 1}, Kind: CompClauseConverted},
		{Range: TextRange{Start: 1, End: 2}, Kind: CompClauseTarget},
	}
	e.SetComposingRegionStyled(0, 2, "ab", clauses)
	got := e.ComposingClauses()
	if len(got) != 2 || got[0].Kind != CompClauseConverted || got[1].Kind != CompClauseTarget {
		t.Fatalf("分段未保存: %+v", got)
	}
	// 同文同样式重送：no-op（不产生编辑）。
	before := e.Value().Text
	e.SetComposingRegionStyled(0, 2, "ab", clauses)
	if e.Value().Text != before {
		t.Fatalf("重送改变了文本: %q", e.Value().Text)
	}
	// 提交清理分段。
	e.CommitComposingWith("好")
	if len(e.ComposingClauses()) != 0 {
		t.Fatalf("提交后分段未清理: %+v", e.ComposingClauses())
	}
	if e.Value().Text != "好" {
		t.Fatalf("提交结果 %q", e.Value().Text)
	}
}

// TestEditListenerNotifications 应用侧编辑上报：变更区间与 UTF-16 单位数
// 正确；平台编辑期抑制；仅选区变化时 ch=nil。
func TestEditListenerNotifications(t *testing.T) {
	e := NewTextEditor(true)
	var events []string
	e.SetEditListener(func(ch *EditChange, ss, se int32) {
		if ch == nil {
			events = append(events, fmt.Sprintf("sel %d..%d", ss, se))
			return
		}
		events = append(events, fmt.Sprintf("edit %d old=%d+%d new=%d+%d sel=%d..%d",
			ch.Start, ch.OldEnd-ch.Start, ch.OldUnits, ch.NewEnd-ch.Start, ch.NewUnits, ss, se))
	})
	e.InsertText("a中")
	e.InsertText("𝄞") // 增补平面：2 个 UTF-16 码元
	e.SetSelection(RangeOf(0, 1))
	e.DeleteBackward()
	// 平台编辑不重复上报。
	e.BeginPlatformEdit()
	e.InsertText("x")
	e.EndPlatformEdit()
	if len(events) != 4 {
		t.Fatalf("事件数 %d: %v", len(events), events)
	}
	if events[0] != "edit 0 old=0+0 new=2+2 sel=2..2" {
		t.Fatalf("插入事件 %q", events[0])
	}
	if events[1] != "edit 2 old=0+0 new=1+2 sel=3..3" {
		t.Fatalf("增补平面事件 %q", events[1])
	}
	if events[2] != "sel 0..1" {
		t.Fatalf("选区事件 %q", events[2])
	}
	if events[3] != "edit 0 old=1+1 new=0+0 sel=0..0" {
		t.Fatalf("删除事件 %q", events[3])
	}
	if e.Value().Text != "x中𝄞" {
		t.Fatalf("平台编辑结果 %q", e.Value().Text)
	}
}

// TestCompositionOwnsEditingCommands 组合期编辑权归输入法：粘贴/剪切/
// 撤销/重做/回删/截断/应用侧插入全部拒绝；平台编辑放行；提交正常。
func TestCompositionOwnsEditingCommands(t *testing.T) {
	e := NewTextEditor(true)
	e.InsertText("abc")
	e.Clipboard = NewMemoryClipboard()
	e.Clipboard.WriteText("zz")
	e.SetComposingRegion(3, 3, "ni")
	if e.Composing().IsEmpty() {
		t.Fatal("组合未开始")
	}
	if e.Paste() {
		t.Fatal("组合期粘贴应被拒绝")
	}
	e.SetSelection(RangeOf(0, 1))
	if e.Cut() {
		t.Fatal("组合期剪切应被拒绝")
	}
	if e.Undo() || e.Redo() {
		t.Fatal("组合期撤销/重做应被拒绝")
	}
	if e.Truncate(1) {
		t.Fatal("组合期截断应被拒绝")
	}
	e.DeleteBackward()
	e.InsertText("x")
	if got := e.Value().Text; got != "abcni" {
		t.Fatalf("组合期模型被改动: %q", got)
	}
	if e.Composing().IsEmpty() {
		t.Fatal("组合区间被清掉")
	}
	// 平台编辑（TIP 经 TextStore 写入）放行并提交。
	e.BeginPlatformEdit()
	e.CommitComposingWith("你")
	e.EndPlatformEdit()
	if got := e.Value().Text; got != "abc你" {
		t.Fatalf("提交结果 %q", got)
	}
	// 组合结束后应用侧编辑恢复。
	e.InsertText("!")
	if got := e.Value().Text; got != "abc你!" {
		t.Fatalf("提交后编辑失败: %q", got)
	}
}

// TestMaxLenModel MaxLength 在模型层统一执行：应用插入、替换、IME 提交
// 都按剩余额度截断（平台提交长度与模型一致）。
func TestMaxLenModel(t *testing.T) {
	e := NewTextEditor(false)
	e.MaxLen = 5
	e.InsertText("abcdefgh")
	if got := e.Value().Text; got != "abcde" {
		t.Fatalf("插入截断 %q", got)
	}
	e.Clipboard = NewMemoryClipboard()
	e.Clipboard.WriteText("XY")
	if e.Paste() {
		t.Fatal("超限粘贴应被拒绝")
	}
	if got := e.Value().Text; got != "abcde" {
		t.Fatalf("拒绝后文本 %q", got)
	}
	e.SetSelection(RangeOf(0, 5))
	e.InsertText("0123456789")
	if got := e.Value().Text; got != "01234" {
		t.Fatalf("替换截断 %q", got)
	}
	// IME 提交超限：预编辑可超出，提交按剩余额度截断。
	e.SetValue(EditingValue{Text: "abc"})
	e.SetComposingRegion(3, 3, "你好世界你好")
	if got := e.Value().Text; got != "abc你好世界你好" {
		t.Fatalf("预编辑不应被截断: %q", got)
	}
	e.BeginPlatformEdit()
	e.CommitComposingWith("你好世界你好")
	e.EndPlatformEdit()
	if got := e.Value().Text; got != "abc你好" {
		t.Fatalf("提交截断 %q", got)
	}
}
