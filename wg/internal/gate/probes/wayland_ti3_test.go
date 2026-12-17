//go:build gateprobe

package probes

// wayland-text-input-v3 改动路径探针（Windows 门禁环境执行）：
//  1. platform/wayland 全子树与 examples/input 在 linux 目标交叉编译
//     （CGO_ENABLED=0，覆盖 zwp_text_input_v3 客户端接线）；
//  2. platform/wayland 单测（协议编解码/帧状态机）可编译——实际执行在
//     VM Linux 内，协议 opcode 正确性由 textinput_v3_linux_test.go 断言。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestProbeWaylandTextInputV3 交叉编译 + 单测编译（协议/帧状态机）。
func TestProbeWaylandTextInputV3(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	env := append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")

	build := exec.Command("go", "build",
		"./wg/platform/wayland", "./wg/examples/input")
	build.Dir = dir
	build.Env = env
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	testc := exec.Command("go", "test", "-c", "./wg/platform/wayland",
		"-o", filepath.Join(t.TempDir(), "wayland.test"))
	testc.Dir = dir
	testc.Env = env
	if out, err := testc.CombinedOutput(); err != nil {
		t.Fatalf("wayland 单测交叉编译失败: %v\n%s", err, out)
	}
}
