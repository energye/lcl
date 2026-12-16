//go:build !windows

package windows

// AtLeastWindows10 在非 Windows 平台恒为 true（无版本差异语义）。
func AtLeastWindows10() bool { return true }
