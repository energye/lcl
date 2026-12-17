//go:build linux

package launcher

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux"
	"github.com/energye/lcl/wg/platform/wayland"
	"github.com/energye/lcl/wg/platform/x11"
)

// openLinuxShell 显式构造 Linux 壳（--host=x11|wayland；允许在任一 Linux
// 会话下指定壳跑验收——wayland 壳在 nested/headless 合成器里同样可用）。
func openLinuxShell(host string) (platform.App, platform.Services, error) {
	switch host {
	case "wayland":
		return wayland.NewApp(), linux.Services{}, nil
	}
	return x11.NewApp(), linux.Services{}, nil
}
