//go:build gateprobe

package probes

// linux-ime-hot-switch 探针：交叉编译 + 热切换代理静态护栏。
//  - 进程级 Method 由 switchableIM 代理（不再 sync.Once 固定单后端）；
//  - Binding 由 imeSwitchBinding 代理，切换时重放 Focus/Caret/Surrounding；
//  - monitor 只在目标可用时切换、旧后端异步 Stop（不阻塞 UI）；
//  - X11 origin 缓存仍生效（IME worker 不得发 X11 请求）。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeLinuxIMEHotSwitch(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build", "./wg/platform/linux", "./wg/examples/input")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}
	testCmd := exec.Command("go", "test", "-c", "./wg/platform/linux")
	testCmd.Dir = dir
	testCmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("Linux 测试交叉编译失败: %v\n%s", err, out)
	}

	proxy := readProbeFile(t, dir, "wg/platform/linux/ime_proxy_linux.go")
	for _, marker := range []string{
		"type switchableIM", "type imeSwitchBinding", "selectIMKind",
		"ibus.DaemonAlive", "fcitx.Available", "HostUIA",
		"switchBackend", "applySwitch", "go oldMethod.Stop", "RefreshCaret",
	} {
		if !strings.Contains(proxy, marker) {
			t.Fatalf("IME 热切换代理护栏缺失: %s", marker)
		}
	}
	sel := readProbeFile(t, dir, "wg/platform/linux/linux.go")
	if !strings.Contains(sel, "newIMEHotSwitch") {
		t.Fatalf("linux TextInput 未接入热切换代理")
	}
	// 旧实现“sync.Once 固定单后端”不得回退。
	if strings.Contains(proxy, "sync.Once") {
		t.Fatalf("IME 代理不应再用 sync.Once 固定后端")
	}
	binder := readProbeFile(t, dir, "wg/platform/x11/binder_linux.go")
	if !strings.Contains(binder, "cachedOrigin") {
		t.Fatalf("X11 origin 缓存护栏缺失（IME worker 跨线程 X11 请求）")
	}
}
