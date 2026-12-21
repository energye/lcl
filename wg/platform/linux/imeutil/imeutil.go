// Package imeutil 是 Linux IME 后端共享的纯工具（display/宿主判定）。
package imeutil

import (
	"strings"

	"github.com/energye/lcl/wg/textinput"
)

// HostIsWayland 按宿主真实上报的 display（x11:/wayland:）判定。
//
// 不能用 WAYLAND_DISPLAY 环境变量：GNOME 会话里 X11 壳进程同样带有该
// 变量，会误把 X11 光标坐标当 surface 相对坐标（候选框错位根因）。
// 仅在宿主没有 HostDisplay 能力时回退到环境标志。
func HostIsWayland(host textinput.Host, win uintptr, envWayland bool) bool {
	if h, ok := host.(textinput.HostDisplay); ok {
		if d := h.HostDisplay(win); d != "" {
			if strings.HasPrefix(d, "wayland:") {
				return true
			}
			if strings.HasPrefix(d, "x11:") {
				return false
			}
		}
	}
	return envWayland
}
