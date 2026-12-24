//go:build windows

package win32

import "testing"

// TestWin32ProcBindingsResolve 锁定 Win32 API 的 DLL 归属：FillRect 在
// user32.dll（winuser.h），曾误绑到 gdi32.dll，导致窗口缩放/过渡呈现
// 背景填边时 LazyProc.Call panic（Failed to find FillRect procedure）。
func TestWin32ProcBindingsResolve(t *testing.T) {
	procs := map[string]interface{ Find() error }{
		"FillRect": procFillRect,
	}
	for name, p := range procs {
		if err := p.Find(); err != nil {
			t.Fatalf("%s 找不到：%v", name, err)
		}
	}
}
