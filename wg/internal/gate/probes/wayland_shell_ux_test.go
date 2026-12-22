//go:build gateprobe

package probes

// wayland-shell-ux 改动路径探针（Windows 门禁环境执行）：
//  1. 交叉编译 Wayland 壳、input 示例与 wayland 测试（CSD/脏区账本用例）；
//  2. 静态护栏：
//     - WG_IME 显式选择必须分流到 D-Bus 后端（nativeTextInput 守卫）；
//     - CSD：装饰协商、标题栏绘制、边缘 resize、move/maximize 请求存在；
//     - 呈现：每缓冲累计脏区（pending[2]）与 CSD 行偏移；
//     - 初始 min/max 约束不得固化窗口（GNOME 拖边 resize 会失效）。
// 真窗语义（GNOME Wayland CSD 拖动/缩放/关闭、滚动稳定）在 VM 验收。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeWaylandShellUX(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	env := append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	build := exec.Command("go", "build", "-tags", "wgxtest",
		"./wg/platform/wayland", "./wg/examples/input", "./wg/cmd/wg-xtest")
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
		t.Fatalf("wayland 测试交叉编译失败: %v\n%s", err, out)
	}

	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatalf("读取 %s: %v", rel, err)
		}
		return string(b)
	}

	shell := read("wg/platform/wayland/shell_linux.go")
	if !strings.Contains(shell, "options.Get()") ||
		!strings.Contains(shell, "opts.IMELegacy || opts.IME != \"\"") {
		t.Fatalf("nativeTextInput 缺少 WG_IME 显式分流（fcitx/ibus 选择会被原生通道覆盖）")
	}
	optsSrc := read("wg/platform/linux/options/options.go")
	if !strings.Contains(shell, "func explicitIMModule") ||
		!strings.Contains(optsSrc, "GTK_IM_MODULE") ||
		!strings.Contains(optsSrc, `strings.Contains(o.Desktop, "gnome")`) {
		t.Fatalf("nativeTextInput 未尊重 GNOME 显式输入法模块（默认 IBus 直连会失效）")
	}
	tiMethod := read("wg/platform/wayland/ti_method_linux.go")
	if !strings.Contains(tiMethod, "func (b *nativeBinding) enableTI") ||
		!strings.Contains(tiMethod, "b.enableTI()") {
		t.Fatalf("text-input enter 未重发 enable（输入源切换后 IM 会失联）")
	}
	if !strings.Contains(shell, "zxdg_decoration_manager_v1") ||
		!strings.Contains(shell, "SetChrome") {
		t.Fatalf("Wayland 壳缺少 CSD 装饰协商/标题栏接线")
	}
	if strings.Contains(shell, "top.SetMinSize(surfW") ||
		strings.Contains(shell, "top.SetMaxSize(surfW") {
		t.Fatalf("Wayland 壳仍在启动时固化 min/max 尺寸（GNOME 拖边 resize 会失效）")
	}
	if !strings.Contains(shell, "SetWindowGeometry") {
		t.Fatalf("applyConfigure 缺少 set_window_geometry（合成器 resize 命中依据）")
	}

	csd := read("wg/platform/wayland/csd_linux.go")
	for _, need := range []string{
		"func (win *Window) drawCSD", "func csdEdges", "func csdButtonAt",
		"top.Move(", "w.toplevel.Resize(", "SetMinimized(", "SetMaximized(",
		"func (w *Window) inputButton", "drawCSDTitleText", "text.LayoutText",
	} {
		if !strings.Contains(csd, need) {
			t.Fatalf("CSD 缺少 %q（标题栏拖动/缩放/按钮链路）", need)
		}
	}

	cursor := read("wg/platform/wayland/cursor_linux.go")
	for _, need := range []string{
		"type CursorShapeManager", "func loadXCursor", "func (a *App) applyXCursor",
		"func (a *App) setCursorKind", "cursorForEdges",
	} {
		if !strings.Contains(cursor, need) {
			t.Fatalf("光标链路缺少 %q", need)
		}
	}
	binder := read("wg/platform/wayland/binder_linux.go")
	if !strings.Contains(binder, "func (b *Binder) SetCursor") ||
		!strings.Contains(binder, "applyClientCursor(cursorKindOf(c))") {
		t.Fatalf("Binder.SetCursor 未接语义光标（CSD 边缘/标题栏覆盖后需恢复引擎光标）")
	}
	shm := read("wg/platform/wayland/shm.go")
	if !strings.Contains(shm, "NewSegmentFormat") {
		t.Fatalf("光标段缺少按格式建段（ARGB8888 透明会变黑）")
	}
	if !strings.Contains(cursor, "FormatARGB8888") {
		t.Fatalf("cursor 未使用 ARGB8888 段")
	}

	pres := read("wg/platform/wayland/presenter_linux.go")
	for _, need := range []string{
		"pending [2]geom.Rect", "addPendingDamage", "claimPendingDamage",
		"titleH", "drawCSD", "func (p *Presenter) SetChrome",
	} {
		if !strings.Contains(pres, need) {
			t.Fatalf("Wayland Presenter 缺少 %q（双缓冲脏区账本/CSD 行偏移）", need)
		}
	}

	wl := read("wg/platform/wayland/wl.go")
	for _, need := range []string{"func (t *XdgToplevel) Move", "func (t *XdgToplevel) Resize",
		"func (t *XdgToplevel) SetMaximized", "func (t *XdgToplevel) UnsetMaximized"} {
		if !strings.Contains(wl, need) {
			t.Fatalf("xdg_toplevel 缺少 %q", need)
		}
	}

	fcitx := read("wg/platform/linux/fcitx/method.go")
	for _, need := range []string{"func isExplicitFcitx", "func (m *Method) activateExplicit",
		"func (m *Method) consumeTrigger"} {
		if !strings.Contains(fcitx, need) {
			t.Fatalf("fcitx 后端缺少 %q（显式选择未激活/Ctrl+Space 局部触发器）", need)
		}
	}
}
