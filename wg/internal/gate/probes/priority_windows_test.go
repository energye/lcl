//go:build windows && gateprobe

package probes

import (
	"os"
	"syscall"
	"testing"
)

// TestMain 把探针进程提升到 HIGH_PRIORITY_CLASS。
//
// 本机与用户后台程序共享 CPU（实测长期 25–77% 负载、调度尖峰让墙钟探针
// 2× 超预算——card 失效 52ms/30ms、alert 17.3ms/16ms 等实证）。提升
// 进程优先级只降低外部进程对探针线程的抢占，不改变任何阈值与测量语义；
// 与既有 best-of-N 错峰口径互补。
func TestMain(m *testing.M) {
	const (
		highPriorityClass = 0x0080
	)
	if k := syscall.NewLazyDLL("kernel32.dll"); k.Load() == nil {
		if proc := k.NewProc("SetPriorityClass"); proc.Find() == nil {
			// GetCurrentProcess 伪句柄 = (HANDLE)-1
			proc.Call(^uintptr(0), uintptr(highPriorityClass))
		}
	}
	os.Exit(m.Run())
}
