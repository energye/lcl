//go:build windows

package textdraw

import "github.com/energye/lcl/wg/raster/textdraw/internal/dwrite"

// defaultMaskProvider 按 Skia 的 Windows 后端同构：字形掩版来自 DirectWrite。
func defaultMaskProvider() MaskProvider { return dwrite.New() }
