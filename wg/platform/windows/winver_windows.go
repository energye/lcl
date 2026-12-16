//go:build windows

package windows

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	ntdllGetVersion = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
	winVerOnce      sync.Once
	atLeastWin10    bool
)

type osVersionInfoW struct {
	Size       uint32
	Major      uint32
	Minor      uint32
	Build      uint32
	PlatformID uint32
	CSDVersion [128]uint16
}

// AtLeastWindows10 用 RtlGetVersion 判断系统版本（GetVersionEx 受 manifest
// 影响不可靠）。取不到版本时按 Win10 处理（当前主环境）。
func AtLeastWindows10() bool {
	winVerOnce.Do(func() {
		var vi osVersionInfoW
		vi.Size = uint32(unsafe.Sizeof(vi))
		r, _, _ := ntdllGetVersion.Call(uintptr(unsafe.Pointer(&vi)))
		if uint32(r) != 0 {
			atLeastWin10 = true
			return
		}
		atLeastWin10 = vi.Major >= 10
	})
	return atLeastWin10
}
