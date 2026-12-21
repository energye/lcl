//go:build gateprobe

package probes

// x11-resize-present 改动路径探针（Windows 门禁环境执行）：
//  1. 交叉编译 x11 壳与 input 示例；交叉编译 x11 测试（含真机 resize 集成用例）；
//  2. 静态护栏：Presenter 必须按需重建 SHM 段（segmentFor + NewShmSegment），
//     upload 必须经 segmentFor——防止回退成“段固化在启动尺寸→放大黑块”。
// 真机行为（最大化/拖拽缩放整帧上屏）在 VM Xvfb/GNOME 验收。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeX11ResizePresent(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	env := append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	build := exec.Command("go", "build", "./wg/platform/x11", "./wg/examples/input")
	build.Dir = dir
	build.Env = env
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}
	testc := exec.Command("go", "test", "-c", "./wg/platform/x11",
		"-o", filepath.Join(t.TempDir(), "x11.test"))
	testc.Dir = dir
	testc.Env = env
	if out, err := testc.CombinedOutput(); err != nil {
		t.Fatalf("x11 测试交叉编译失败: %v\n%s", err, out)
	}

	src, err := os.ReadFile(filepath.Join(dir, "wg/platform/x11/presenter_linux.go"))
	if err != nil {
		t.Fatalf("读取 presenter_linux.go: %v", err)
	}
	s := string(src)
	if !strings.Contains(s, "func (p *Presenter) segmentFor") ||
		!strings.Contains(s, "conn.NewShmSegment(size)") ||
		!strings.Contains(s, "nextPow2(need + 64)") ||
		!strings.Contains(s, "seg.Size() < 2*need") {
		t.Fatalf("Presenter 缺少按需重建 SHM 段（窗口放大将黑屏）")
	}
	// 双缓冲架构：staged→离屏 pixmap 的路径必须走 segmentFor 重建段。
	if !strings.Contains(s, "func (p *Presenter) shmToPixmap") ||
		!strings.Contains(s, "p.segmentFor(") {
		t.Fatalf("shmToPixmap 未走 segmentFor（段容量不足时整帧会被拦下）")
	}
	if !strings.Contains(s, "applyBackground") || !strings.Contains(s, "0x0001") {
		t.Fatalf("Presenter 缺少窗口背景 None（resize 不得由服务器刷底色）")
	}
	if !strings.Contains(s, "func (p *Presenter) onConfigure") {
		t.Fatalf("Presenter 缺少 onConfigure 过渡帧（拖动 resize 会空窗闪烁）")
	}

	shell, err := os.ReadFile(filepath.Join(dir, "wg/platform/x11/shell_linux.go"))
	if err != nil {
		t.Fatalf("读取 x11/shell_linux.go: %v", err)
	}
	if !strings.Contains(string(shell), "presenter.onConfigure()") {
		t.Fatalf("ConfigureNotify 未触发过渡帧（旧内容 1:1 重放）")
	}
}
