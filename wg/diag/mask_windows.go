//go:build windows

package diag

import (
	"sync"

	"github.com/energye/lcl/wg/platform/windows/dwrite"
	"github.com/energye/lcl/wg/raster/textdraw"
)

var maskOnce sync.Once

// PreparePlatform 注入平台字形后端（Windows：DirectWrite）。
//
// 诊断入口（wg-diag main）在解析参数后调用一次：golden/bench/matrix 等
// 直绘路径不经容器，但同样需要真实掩版（引擎核心不 import 平台实现）。
func PreparePlatform() {
	maskOnce.Do(func() { textdraw.SetMaskProvider(dwrite.New()) })
}
