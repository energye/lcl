//go:build !windows

package textinput

// Prewarm 在非 Windows 平台为空实现（各平台后端按需接管）。
func Prewarm() error { return nil }
