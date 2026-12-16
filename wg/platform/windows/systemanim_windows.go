//go:build windows

package windows

import (
	"sync"
	"syscall"
	"unsafe"
)

// SPI_GETCLIENTAREAANIMATION：系统“显示动画”开关（SPI_SETCLIENTAREAANIMATION
// 为 0x1043，设置页“辅助功能 → 视觉效果 → 动画效果”写的就是它）。
const spiGetClientAreaAnimation = 0x1042

var (
	user32SPI   = syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW")
	animOnce    sync.Once
	animEnabled bool
)

// ClientAreaAnimationEnabled 返回系统“显示动画”是否开启。
//
// 关闭时应用应把动效时长归零（等价 antd `theme.token.motion=false`）：
// 状态变更与完成回调照走、无中间帧。查询失败按开启处理（保守，不误关）。
func ClientAreaAnimationEnabled() bool {
	animOnce.Do(func() {
		animEnabled = true
		var enabled int32
		r, _, _ := user32SPI.Call(spiGetClientAreaAnimation, 0,
			uintptr(unsafe.Pointer(&enabled)), 0)
		if r != 0 {
			animEnabled = enabled != 0
		}
	})
	return animEnabled
}
