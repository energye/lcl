//go:build gateprobe

package probes

// Wayland 壳（backend-wayland）改动路径的跨平台探针：
//
//  1. 交叉编译检查：platform/wayland 全子树 + wg-xtest + launcher 组合根在
//     linux 目标下可编译（纯 Go、无 cgo）；
//  2. 呈现闭环不变量（引擎侧）：renderOnMain 投递成功后帧只在 UI 线程合成
//     ——headless 合成路径（帧线程内联，无 URL）与交互壳语义分离；
//     Presenter double-buffer 选择纯逻辑在 linux 包内由 VM 集成测试覆盖。
//
// 真窗语义（sway headless + grim + 虚拟输入）在 VM 内验证，配方见
// docs/wg-engine/08-VM-LINUX-HARNESS.md §9。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestProbeWaylandBuild 交叉编译 Wayland 壳子树（Windows 门禁环境执行）。
func TestProbeWaylandBuild(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := string(root[:len(root)-1])
	cmd := exec.Command("go", "build", "-tags", "wgxtest",
		"./wg/platform/wayland", "./wg/platform/linux", "./wg/platform/freetype",
		"./wg/platform/default", "./wg/cmd/wg-xtest",
		"./wg/examples/internal/launcher")
	cmd.Dir = filepath.Clean(dir)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}
}
