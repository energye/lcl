//go:build windows

package windows

import "testing"

// TestAtLeastWindows10 守版本探测可用（IME 后端选择依赖它；Win7 上返回 false）。
func TestAtLeastWindows10(t *testing.T) {
	got := AtLeastWindows10()
	if got {
		t.Log("AtLeastWindows10=true（Win10+：默认 TSF）")
	} else {
		t.Log("AtLeastWindows10=false（6.x：默认 IMM32）")
	}
}
