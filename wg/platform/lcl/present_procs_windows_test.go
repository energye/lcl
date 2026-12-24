//go:build windows

package lclhost

import "testing"

// TestPresentWin32ProcBindingsResolve 锁定呈现链的 Win32 API DLL 归属：
// FillRect 在 user32.dll（winuser.h），误绑 gdi32.dll 会在精确模式背景
// 填边时 panic（Failed to find FillRect procedure in gdi32.dll）。
func TestPresentWin32ProcBindingsResolve(t *testing.T) {
	if err := procPresentFillRect.Find(); err != nil {
		t.Fatalf("procPresentFillRect 找不到：%v", err)
	}
}
