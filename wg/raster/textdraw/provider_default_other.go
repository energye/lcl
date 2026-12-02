//go:build !windows

package textdraw

// defaultMaskProvider 返回 nil：其它平台尚未接入字形后端
// （macOS/iOS 用 CoreText，Linux 用 FreeType，后续按同一接口实现）。
func defaultMaskProvider() MaskProvider { return nil }
