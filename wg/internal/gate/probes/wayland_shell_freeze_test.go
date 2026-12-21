//go:build gateprobe

package probes

// wayland-shell-freeze 探针（Windows 门禁环境执行）：
//  1. 交叉编译 Linux IME 双后端 + Wayland 壳 + input 示例（无 cgo）；
//  2. 静态护栏（UI 线程零 D-Bus 等待不得回退）：
//     - Container.syncIMECaretLocked 内不得出现 D-Bus 调用；
//     - IBus/Fcitx FilterKey 不得同步 ProcessKeyEvent（必须异步投递）；
//     - 两后端必须存在 worker（ensureWorker/post/processKey）；
//     - fcitx 兼容地址必须被 IBus 后端过滤。
// 真机卡死压测（daemon STOP 下事件循环仍响应）在 VM 验收，配方见 08。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func readProbeFile(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatalf("读取 %s: %v", rel, err)
	}
	return string(data)
}

// funcBody 返回源码中函数名后的花括号块（粗略但足够静态护栏）。
func funcBody(src, name string) string {
	idx := strings.Index(src, "func "+name)
	if idx < 0 {
		// 方法形态：func (x *T) name
		idx = strings.Index(src, ") "+name+"(")
		if idx < 0 {
			return ""
		}
	}
	open := strings.Index(src[idx:], "{")
	if open < 0 {
		return ""
	}
	start := idx + open
	depth := 0
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start : i+1]
			}
		}
	}
	return src[start:]
}

func TestProbeWaylandShellFreeze(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build",
		"./wg/platform/linux/ibus", "./wg/platform/linux/fcitx",
		"./wg/platform/wayland", "./wg/textinput", "./wg/examples/input")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	container := readProbeFile(t, dir, "wg/container.go")
	if body := funcBody(container, "(c *Container) syncIMECaretLocked"); body != "" {
		if strings.Contains(body, ".Call(") || strings.Contains(body, "dbus.") {
			t.Fatalf("syncIMECaretLocked 出现 D-Bus 调用（UI 线程会阻塞）:\n%s", body)
		}
		if !strings.Contains(body, "sess.SetCaret") {
			t.Fatalf("syncIMECaretLocked 未走异步 Session.SetCaret")
		}
	} else {
		t.Fatalf("未找到 syncIMECaretLocked")
	}

	ibus := readProbeFile(t, dir, "wg/platform/linux/ibus/method.go")
	if body := funcBody(ibus, "(m *Method) FilterKey"); body != "" {
		if strings.Contains(body, "conn.Call(") || strings.Contains(body, "ProcessKeyEvent") {
			t.Fatalf("IBus FilterKey 仍在 UI 线程同步 ProcessKeyEvent:\n%s", body)
		}
	} else {
		t.Fatalf("未找到 IBus FilterKey")
	}
	for _, marker := range []string{"ensureWorker", "post(func() { m.processKey", "isFcitxCompatAddress"} {
		if !strings.Contains(ibus, marker) {
			t.Fatalf("IBus 异步护栏缺失: %s", marker)
		}
	}

	fcitx := readProbeFile(t, dir, "wg/platform/linux/fcitx/method.go")
	if body := funcBody(fcitx, "(m *Method) FilterKey"); body != "" {
		if strings.Contains(body, "conn.Call(") || strings.Contains(body, "ProcessKeyEvent") {
			t.Fatalf("Fcitx FilterKey 仍在 UI 线程同步 ProcessKeyEvent:\n%s", body)
		}
	} else {
		t.Fatalf("未找到 Fcitx FilterKey")
	}
	for _, marker := range []string{"ensureWorker", "post(func() { m.processKey"} {
		if !strings.Contains(fcitx, marker) {
			t.Fatalf("Fcitx 异步护栏缺失: %s", marker)
		}
	}
}
