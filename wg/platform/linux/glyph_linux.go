//go:build linux

package linux

import (
	"sync"

	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/freetype"
	"github.com/energye/lcl/wg/platform/linux/options"
)

// glyphMasks 惰性初始化 FreeType 字形后端（purego dlopen libfreetype.so.6）。
//
// 失败（库缺失/初始化错误）返回 nil：引擎文字通道不绘制字形但页面其余
// 照常；自检/审计会通过"非背景像素+文本断言"暴露该环境问题。
func glyphMasks() platform.GlyphMaskBackend {
	glyphOnce.Do(func() {
		if options.Get().NoFreeType {
			return
		}
		if p, err := freetype.New(); err == nil {
			glyphProv = p
		}
	})
	return glyphProv
}

var _ = sync.Once{}
