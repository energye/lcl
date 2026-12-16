//go:build !windows

package windows

// ClientAreaAnimationEnabled 在非 Windows 平台没有系统级“显示动画”开关，
// 恒为 true（由调用方/环境变量决定是否减少动效）。
func ClientAreaAnimationEnabled() bool { return true }
