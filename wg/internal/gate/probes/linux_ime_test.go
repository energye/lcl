//go:build gateprobe

package probes

// Linux IME（IBus，linux-ime-ibus）改动路径的跨平台探针：
//
//  1. textinput 按键先行契约：Service.FilterKey 只委派给实现 KeyFilter 的
//     后端；未实现的后端恒放行（"IME 先行，未消费才进引擎键链"）；
//  2. Linux 双壳 IME 子树交叉编译：ibus 客户端（purego libdbus-1）+
//     platform/linux 会话池 + X11/Wayland 壳 + launcher/input 组合根在
//     linux 目标下可编译（纯 Go、无 cgo）。
//
// 真机语义（真实 ibus-daemon 私有总线 + XTEST/虚拟键盘键入 + grim/GetImage
// 截图证据）在 VM 内验证，配方见 docs/wg-engine/08-VM-LINUX-HARNESS.md §10。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/energye/lcl/wg/textinput"
)

// keyFilterFake 记录询问并按固定结果裁决（模拟 IBus/GTK 类可过滤后端）。
type keyFilterFake struct {
	*textinput.FakeMethod
	consumed bool
	calls    int
}

func (k *keyFilterFake) FilterKey(winID uintptr, in textinput.KeyInput) bool {
	k.calls++
	return k.consumed
}

// TestProbeLinuxIMEKeyRouting 验证 FilterKey 的委派与放行语义。
func TestProbeLinuxIMEKeyRouting(t *testing.T) {
	in := textinput.KeyInput{KeyVal: 'n', KeyCode: 57, Down: true}

	f := &keyFilterFake{FakeMethod: textinput.NewFakeMethod(), consumed: true}
	svc := textinput.NewService(nil, f)
	if !svc.FilterKey(1, in) {
		t.Fatal("KeyFilter 后端返回消费时 Service.FilterKey 必须为 true")
	}
	if f.calls != 1 {
		t.Fatalf("FilterKey 委派次数 = %d，期望 1", f.calls)
	}
	f.consumed = false
	if svc.FilterKey(1, in) {
		t.Fatal("KeyFilter 后端返回放行时 Service.FilterKey 必须为 false")
	}

	plain := textinput.NewService(nil, textinput.NewFakeMethod())
	if plain.FilterKey(1, in) {
		t.Fatal("未实现 KeyFilter 的后端必须恒放行")
	}
}

// TestProbeLinuxIMEBuild 交叉编译 Linux 双壳 IME 子树（Windows 门禁环境执行）。
func TestProbeLinuxIMEBuild(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := string(root[:len(root)-1])
	cmd := exec.Command("go", "build", "-tags", "wgxtest",
		"./wg/platform/linux/...",
		"./wg/platform/x11", "./wg/platform/wayland",
		"./wg/platform/default",
		"./wg/cmd/wg-xtest",
		"./wg/examples/internal/launcher", "./wg/examples/input")
	cmd.Dir = filepath.Clean(dir)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}
}
