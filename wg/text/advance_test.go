package text

import "testing"

// TestRunAdvancesMatchesMeasure 验证逐字 advance 与 shaping 度量一致
// （CJK/数字/标点为主、无 kerning 的样本，容差按 1% 或 2px）。
func TestRunAdvancesMatchesMeasure(t *testing.T) {
	f := DefaultFont(14)
	s := "第 00001 行：长行文本虚拟化布局abcdefg0123456789;"
	rs := []rune(s)
	adv := RunAdvances(rs, f)
	if len(adv) != len(rs) {
		t.Fatalf("len=%d want %d", len(adv), len(rs))
	}
	sum := float32(0)
	for i, a := range adv {
		if a <= 0 {
			t.Fatalf("rune %q 宽度应 > 0（idx=%d）", rs[i], i)
		}
		sum += a
	}
	w := Measure(s, f).W
	tol := w * 0.01
	if tol < 2 {
		tol = 2
	}
	if d := sum - w; d > tol || d < -tol {
		t.Fatalf("advance 和 %.2f 与 Measure %.2f 偏差 %.2f 超容差 %.2f", sum, w, d, tol)
	}
	if RunAdvances(nil, f) != nil {
		t.Fatal("空输入应返回 nil")
	}
}
