//go:build linux

package defaults

import (
	"os"

	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux"
	"github.com/energye/lcl/wg/platform/wayland"
	"github.com/energye/lcl/wg/platform/x11"
)

// open 返回 Linux 默认后端：Wayland 会话（WAYLAND_DISPLAY 存在）→ wayland
// 壳，否则 x11 壳；平台服务共用 linux 包（FreeType 掩版/字体探测）。
// 显式 --host=x11|wayland 可覆盖（launcher）。
func open() (platform.App, platform.Services, error) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return wayland.NewApp(), linux.Services{}, nil
	}
	return x11.NewApp(), linux.Services{}, nil
}
