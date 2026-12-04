package input

import (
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
