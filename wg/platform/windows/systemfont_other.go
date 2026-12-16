//go:build !windows

package windows

// SystemUIFont 在非 Windows 平台没有平台查询；返回空串，由 text 的
// 回退链（fontscan 字体发现）解析。
func SystemUIFont() string { return "" }
