//go:build !windows

package contracts

// ensurePlatformMaskProvider 在非 Windows 无平台字形后端（textdraw 保持
// 注入状态为零；相关文字断言在无后端平台上不参与本机门槛）。
func ensurePlatformMaskProvider() {}
