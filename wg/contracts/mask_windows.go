//go:build windows

package contracts

import (
	"sync"

	"github.com/energye/lcl/wg/platform/windows/dwrite"
	"github.com/energye/lcl/wg/raster/textdraw"
)

var maskOnce sync.Once

// ensurePlatformMaskProvider 在契约断言绘制文字前注入平台字形后端。
//
// 掩版来源属于平台服务（Windows：DirectWrite）；断言包是校验组合根，
// 允许显式接线（引擎核心不经 platform 实现 import，C17）。
func ensurePlatformMaskProvider() {
	maskOnce.Do(func() { textdraw.SetMaskProvider(dwrite.New()) })
}
