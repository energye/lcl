//go:build !windows

package windows

import (
	"github.com/energye/lcl/wg/platform"
)

// newGlyphMasks 返回 nil：非 Windows 平台尚无字形后端（CoreText/FreeType 后续）。
func newGlyphMasks() platform.GlyphMaskBackend { return nil }
