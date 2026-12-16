//go:build windows

package lclhost

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/windows"
)

// newServices 返回 LCL 壳的平台服务（Windows：与 Win32 壳共用同一套）。
func newServices() platform.Services { return windows.Services{} }
