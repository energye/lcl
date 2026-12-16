//go:build windows

package windows

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/windows/dwrite"
)

// newGlyphMasks 返回 DirectWrite 字形后端（与 Skia 的 Windows 后端同构）。
func newGlyphMasks() platform.GlyphMaskBackend { return dwrite.New() }
