//go:build linux

package defaults

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux"
	"github.com/energye/lcl/wg/platform/x11"
)

// open 返回 Linux 默认后端：X11 壳 + linux 平台服务。
// （Wayland 会话探测 + wayland 壳为后续轮次；届时按 WAYLAND_DISPLAY/
// XDG_SESSION_TYPE 选择，x11 仍可 --host=x11 显式指定。）
func open() (platform.App, platform.Services, error) {
	return x11.NewApp(), linux.Services{}, nil
}
