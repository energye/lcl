package host

import "testing"

// TestPrintableAllowsCRLF 回车/换行是文本管线输入（WM_CHAR Enter=13），
// Tab 与其它控制字符仍被丢弃。
func TestPrintableAllowsCRLF(t *testing.T) {
	n := &Normalizer{}
	for _, tc := range []struct {
		text string
		ok   bool
	}{
		{"\r", true},
		{"\n", true},
		{"\t", false},
		{"\x01", false},
		{"a", true},
		{"中", true},
	} {
		ev := n.char(RawEvent{Kind: RawChar, Text: tc.text})
		if (len(ev) == 1) != tc.ok {
			t.Fatalf("%q 归一化结果 %d，期望 ok=%v", tc.text, len(ev), tc.ok)
		}
	}
}
