//go:build gateprobe

package probes

// linux-ime-ibus-fix 改动路径探针（Windows 门禁环境执行）：
//  1. 交叉编译 IBus 后端/X11 壳/textinput/input 示例（无 cgo）；
//  2. 静态护栏（本轮两处根因不得回退）：
//     - IBus 能力位不得含 AUXILIARY_TEXT/LOOKUP_TABLE（候选必须交给面板）；
//     - X11 FocusOut 分支不得再调用 BlurFocus 清引擎焦点。
// 真机行为（Ctrl+Space/失焦恢复/候选窗）在 VM live 验收，配方见 docs/08 §10。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeLinuxIMEBusFix(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build",
		"./wg/platform/linux/ibus", "./wg/platform/x11",
		"./wg/textinput", "./wg/examples/input")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	method, err := os.ReadFile(filepath.Join(dir, "wg/platform/linux/ibus/method.go"))
	if err != nil {
		t.Fatalf("读取 ibus/method.go: %v", err)
	}
	for _, line := range strings.Split(string(method), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "capAll =") {
			if strings.Contains(line, "1<<1") || strings.Contains(line, "1<<2") || strings.Contains(line, "1<<4") {
				t.Fatalf("capAll 回退到客户端自渲染能力位（候选/属性面板将消失）：%s", line)
			}
		}
	}

	binder, err := os.ReadFile(filepath.Join(dir, "wg/platform/x11/binder_linux.go"))
	if err != nil {
		t.Fatalf("读取 x11/binder_linux.go: %v", err)
	}
	src := string(binder)
	idx := strings.Index(src, "case EvFocusOut:")
	if idx < 0 {
		t.Fatalf("未找到 EvFocusOut 分支")
	}
	block := src[idx:]
	if end := strings.Index(block, "case EvKeyPress"); end > 0 {
		block = block[:end]
	}
	if strings.Contains(block, "BlurFocus") {
		t.Fatalf("X11 FocusOut 仍在清引擎焦点（切换输入法会断流）")
	}
	if !strings.Contains(block, "ResetComposition") {
		t.Fatalf("X11 FocusOut 未复位组合（组合会残留）")
	}
}
