//go:build windows

package defaults

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/win32"
	"github.com/energye/lcl/wg/platform/windows"
)

// open 返回 Windows 默认后端：win32 原生壳 + windows 平台服务。
func open() (platform.App, platform.Services, error) {
	return win32.NewApp(), windows.Services{}, nil
}
