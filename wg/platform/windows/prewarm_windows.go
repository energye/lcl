//go:build windows

package windows

import (
	"runtime"
	"sync"
	"syscall"

	"github.com/energye/lcl/wg/platform/windows/internal/prewarmwin"
)

var (
	prewarmOnce            sync.Once
	prewarmErr             error
	pwUser32               = syscall.NewLazyDLL("user32.dll")
	pwKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procEnumThreadWindows  = pwUser32.NewProc("EnumThreadWindows")
	procGetCurrentThreadID = pwKernel32.NewProc("GetCurrentThreadId")
)

// threadHasWindow 报告当前线程是否已有顶层窗口。
func threadHasWindow() bool {
	found := false
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		found = true
		return 0 // 中止枚举
	})
	tid, _, _ := procGetCurrentThreadID.Call()
	procEnumThreadWindows.Call(tid, cb, 0)
	return found
}

// Prewarm 把 Windows 输入法初始化前移到首窗创建之前（幂等）。
//
// 失败不是致命错误：调用方可忽略，首键会退回系统懒加载（即旧行为）。
func Prewarm() error {
	prewarmOnce.Do(func() {
		runtime.LockOSThread() // TSF 是线程亲和对象；主 goroutine 固定到 UI 线程
		if threadHasWindow() {
			prewarmErr = ErrTooLate
			return
		}
		prewarmErr = prewarmwin.Activate()
	})
	return prewarmErr
}
