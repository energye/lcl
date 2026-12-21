//go:build gateprobe

package probes

// wayland-ime-switch 探针：交叉编译 + 切换语义护栏。
//  - Wayland 下应用不得抢 Ctrl+Space（切换权归系统/合成器）；
//  - wl_keyboard enter/leave 必须接 WindowKeyboard（焦点自愈）；
//  - fcitx 任何选中路径都必须 Activate；
//  - IBus 必须过滤 fcitx5 伪造的 IBus 兼容地址。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeWaylandIMESwitch(t *testing.T) {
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

	ibus := readProbeFile(t, dir, "wg/platform/linux/ibus/method.go")
	if body := funcBody(ibus, "(m *Method) FilterKey"); body != "" {
		// 必须按宿主真实 display（x11:/wayland:）判定：GNOME 里 X11
		// 进程同样带 WAYLAND_DISPLAY，直接用环境变量会误放行/误消费。
		if !strings.Contains(body, "imeutil.HostIsWayland") || !strings.Contains(body, "consumeTrigger") {
			t.Fatalf("IBus FilterKey 未按 Wayland 让出切换权:\n%s", body)
		}
	}
	if !strings.Contains(ibus, "imeutil.HostIsWayland") {
		t.Fatalf("IBus 缺少宿主 display（x11:/wayland:）判定")
	}
	util := readProbeFile(t, dir, "wg/platform/linux/imeutil/imeutil.go")
	if !strings.Contains(util, "HostIsWayland") || !strings.Contains(util, "HostDisplay") {
		t.Fatalf("imeutil 缺少宿主 display（x11:/wayland:）判定")
	}
	if !strings.Contains(ibus, "isFcitxCompatAddress") || !strings.Contains(ibus, "daemonAlive") {
		t.Fatalf("IBus 缺少 fcitx 兼容/死 daemon 地址过滤")
	}
	// 后端选择在热切换代理（linux-ime-hot-switch）内：按可用性回退。
	proxy := readProbeFile(t, dir, "wg/platform/linux/ime_proxy_linux.go")
	if !strings.Contains(proxy, "func selectIMKindWith") || !strings.Contains(proxy, "fcitx.Available") ||
		!strings.Contains(proxy, "ibus.DaemonAlive") || !strings.Contains(proxy, "@im=fcitx") {
		t.Fatalf("输入后端选择缺少按可用性回退（selectIMKindWith）")
	}

	svc := readProbeFile(t, dir, "wg/textinput/service.go")
	if !strings.Contains(svc, "func (s *Service) WindowKeyboard") {
		t.Fatalf("textinput 缺少 WindowKeyboard（wl_keyboard enter/leave 自愈）")
	}
	shell := readProbeFile(t, dir, "wg/platform/wayland/shell_linux.go")
	if !strings.Contains(shell, "k.OnEnter = func") || !strings.Contains(shell, "k.OnLeave = func") {
		t.Fatalf("Wayland 壳未接 wl_keyboard enter/leave")
	}
	fcitx := readProbeFile(t, dir, "wg/platform/linux/fcitx/method.go")
	if body := funcBody(fcitx, "(m *Method) doFocus"); body != "" {
		if !strings.Contains(body, "m.activateExplicit()") || strings.Contains(body, "if isExplicitFcitx()") {
			t.Fatalf("fcitx 选中路径未无条件 Activate:\n%s", body)
		}
	} else {
		t.Fatalf("未找到 fcitx doFocus")
	}
}
