//go:build windows

package windows

import "testing"

// TestClipboardRoundTrip 往返系统剪贴板纯文本。
//
// 会临时占用用户剪贴板：先备份原文本，结束（含跳转）后恢复，避免污染
// 用户正在使用的内容。
func TestClipboardRoundTrip(t *testing.T) {
	c := NewClipboard()
	prev, prevOK := c.ReadText()
	defer func() {
		if prevOK {
			c.WriteText(prev)
		}
	}()
	const text = "wg-clipboard-roundtrip 中文"
	c.WriteText(text)
	got, ok := c.ReadText()
	if !ok {
		t.Skip("剪贴板不可用（非交互会话）")
	}
	if got != text {
		t.Fatalf("读回 %q", got)
	}
}
