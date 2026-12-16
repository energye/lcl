//go:build windows

package headless

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/windows"
)

// newServices 返回 Windows 平台服务（headless 也走同一套 OS 能力：
// 字形掩版与计时精度必须与真窗一致，110 窗 selfcheck 的像素基线依赖它）。
func newServices() platform.Services { return windows.Services{} }
