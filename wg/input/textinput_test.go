package input

import (
	"testing"
)

// TestSetComposingRegionDedupesRepeat 锁定组合串重送去重：
// IME 在光标/候选变化时会重发同一组合串，编辑器不应再推撤销点或通知
// 重建（组合期每键 2–3 条 WM_IME_COMPOSITION，重复是纯开销）。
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
	// 撤销栈同样不应被 no-op 污染：一次撤销要回到空文本。
	e.Undo()
	if v := e.Value(); v.Text != "" {
		t.Fatalf("撤销后文本 = %q，期望空（no-op 不应压撤销点）", v.Text)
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
}
