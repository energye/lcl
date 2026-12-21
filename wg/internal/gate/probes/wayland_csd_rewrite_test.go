//go:build gateprobe

package probes

// wayland-csd-rewrite 探针：交叉编译 + CSD 完整性护栏。
//  - 活动/非活动、按钮 hover/pressed、矢量字形绘制；
//  - xdg_toplevel activated/fullscreen/tiled 状态解析；
//  - 右键标题栏 show_window_menu。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeWaylandCSDRewrite(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build",
		"./wg/platform/wayland", "./wg/examples/input")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	csd := readProbeFile(t, dir, "wg/platform/wayland/csd_linux.go")
	for _, marker := range []string{
		"csdInactiveBar", "drawCSDTextCentered", "hover, press csdButtonKind",
		"activateButton", "ShowWindowMenu",
		// 光标状态机：边缘优先、标题栏内不覆盖、离开后恢复引擎光标。
		"func (w *Window) applyClientCursor", "func (w *Window) restoreClientCursor",
		"func (w *Window) setEdgeHover", "w.setEdgeHover(true)", "w.restoreClientCursor()",
	} {
		if !strings.Contains(csd, marker) {
			t.Fatalf("CSD 完整性护栏缺失: %s", marker)
		}
	}
	// 标题栏 hover/按下必须在引擎无像素脏区时也能上屏（壳合成层自查）。
	wp := readProbeFile(t, dir, "wg/platform/wayland/presenter_linux.go")
	for _, marker := range []string{
		"func (p *Presenter) requestChromeRepaint", "func (p *Presenter) drawChromeLocked",
		"func (p *Presenter) prepareChrome", "p.prepareChrome()",
	} {
		if !strings.Contains(wp, marker) {
			t.Fatalf("CSD 按钮 hover 重绘护栏缺失: %s", marker)
		}
	}
	wl := readProbeFile(t, dir, "wg/platform/wayland/wl.go")
	for _, marker := range []string{"Fullscreen", "Tiled", "Activated", "ShowWindowMenu"} {
		if !strings.Contains(strings.ToLower(wl), strings.ToLower(marker)) {
			t.Fatalf("xdg_toplevel 状态/窗口菜单护栏缺失: %s", marker)
		}
	}
	if !strings.Contains(csd, "syncChromeState") || !strings.Contains(csd, "func (w *Window) setActive") {
		t.Fatalf("Wayland 壳未接 CSD 活动态")
	}
	binder := readProbeFile(t, dir, "wg/platform/wayland/binder_linux.go")
	if !strings.Contains(binder, "setActive") {
		t.Fatalf("wl_keyboard 焦点未驱动 CSD 活动态")
	}
	if !strings.Contains(binder, "applyClientCursor(") {
		t.Fatalf("引擎光标未经 CSD 状态机（边缘/标题栏会覆盖方向光标）")
	}
}
