//go:build gateprobe

package probes

// linux-backend-complete 探针：X11/Wayland 后端功能完整化的静态护栏。
//  - X11：EWMH（WM_CLASS/PID/窗口类型/状态/尺寸约束/激活）、XKB（XKEYBOARD
//    扩展名/GetMap/可检测重复）、剪贴板 INCR、多窗口路由、无 SHM 回退、Xft.dpi；
//  - Wayland：wl_data_device 剪贴板、分数缩放/viewporter、xdg_activation、
//    多窗口输入路由/呈现泵、keymap 缓存、全屏状态；
//  - 平台契约：Spec 状态/尺寸约束字段、RawEvent 横向滚轮。
//
// 真窗语义在 VM 内验证（wig-platformtest + 08 配方）。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeLinuxBackendComplete(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build",
		"./wg/platform/x11", "./wg/platform/wayland", "./wg/platform/linux",
		"./wg/platform/default", "./wg/cmd/wg-platformtest")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	// 平台契约扩展。
	plat := readProbeFile(t, dir, "wg/platform/platform.go")
	for _, marker := range []string{
		"type WindowStateController", "SetWindowState(WindowState)",
		"type TopmostController", "MinWidth, MinHeight int32",
		"Fullscreen bool", "AlwaysOnTop bool",
	} {
		if !strings.Contains(plat, marker) {
			t.Fatalf("平台契约缺字段/接口: %s", marker)
		}
	}
	raw := readProbeFile(t, dir, "wg/host/raw.go")
	if !strings.Contains(raw, "WheelX") {
		t.Fatalf("host.RawEvent 缺横向滚轮字段")
	}

	// X11 EWMH。
	ewmh := readProbeFile(t, dir, "wg/platform/x11/ewmh_linux.go")
	for _, marker := range []string{
		"WM_CLASS", "_NET_WM_PID", "_NET_WM_WINDOW_TYPE", "_NET_WM_STATE",
		"WM_NORMAL_HINTS", "_NET_ACTIVE_WINDOW", "WM_CHANGE_STATE",
		"func (w *Window) SetWindowState", "func (w *Window) SetAlwaysOnTop",
		"sendRootMessage", "Xft.dpi",
	} {
		if !strings.Contains(ewmh, marker) {
			t.Fatalf("X11 EWMH 护栏缺失: %s", marker)
		}
	}
	// X11 XKB。
	xkb := readProbeFile(t, dir, "wg/platform/x11/xkb_linux.go")
	for _, marker := range []string{
		`"XKEYBOARD"`, "xkbGetMap", "xkbPerClientFlag", "xkbSelectEvents", "reloadKeymap",
	} {
		if !strings.Contains(xkb, marker) {
			t.Fatalf("X11 XKB 护栏缺失: %s", marker)
		}
	}
	// 交互 resize 跟手护栏：
	//   X11 拖动中不得做整窗 GetImage 读回（XWayland 实测 40ms/帧），
	//   整帧走 SHM→pixmap，校验只在启动/重新可见；Wayland 整数倍停用
	//   viewport（让合成器拉伸旧缓冲），分数缩放 configure 时立即空提交
	//   更新 destination；SHM 池按容量复用。
	xp := readProbeFile(t, dir, "wg/platform/x11/presenter_linux.go")
	for _, marker := range []string{
		"verifyNext", "replay", "requestIdleFullFrame",
		"p.shmToPixmap(pm, geom.RectXYWH", "resize 过渡帧（无读回）",
	} {
		if !strings.Contains(xp, marker) {
			t.Fatalf("X11 resize 跟手护栏缺失: %s", marker)
		}
	}
	wp := readProbeFile(t, dir, "wg/platform/wayland/presenter_linux.go")
	for _, marker := range []string{
		"vpActive", "func (p *Presenter) OnConfigure", "vp.SetDestination(int32(surfW), int32(surfH))",
		"p.win.surface.Commit()", "vp.SetSource(-1, -1, -1, -1)", "p.seg.CanFit(w, h)",
		"func (p *Presenter) requestCompositorFrame", "p.requestCompositorFrame()",
	} {
		if !strings.Contains(wp, marker) {
			t.Fatalf("Wayland resize 跟手护栏缺失: %s", marker)
		}
	}
	shm := readProbeFile(t, dir, "wg/platform/wayland/shm.go")
	for _, marker := range []string{"CapW", "nextPow2", "func (s *ShmSegment) CanFit", "func (s *ShmSegment) Reconfigure"} {
		if !strings.Contains(shm, marker) {
			t.Fatalf("Wayland SHM 池复用护栏缺失: %s", marker)
		}
	}

	// X11 多窗/回退。
	xs := readProbeFile(t, dir, "wg/platform/x11/shell_linux.go")
	for _, marker := range []string{
		"a.windows[wid] = w", "win := a.windows[wid]", "isMain", "MIT-SHM 不可用",
	} {
		if !strings.Contains(xs, marker) {
			t.Fatalf("X11 多窗/回退护栏缺失: %s", marker)
		}
	}
	// X11 剪贴板 INCR + 横向滚轮。
	clip := readProbeFile(t, dir, "wg/platform/x11/clipboard.go")
	for _, marker := range []string{"INCR", "readTarget", "incrOut", "DeleteProperty"} {
		if !strings.Contains(clip, marker) {
			t.Fatalf("X11 剪贴板护栏缺失: %s", marker)
		}
	}

	// Wayland 剪贴板。
	dd := readProbeFile(t, dir, "wg/platform/wayland/data_device_linux.go")
	for _, marker := range []string{
		"wl_data_device_manager", "CreateDataSource", "SetSelection", "text/plain;charset=utf-8", "receive",
	} {
		if !strings.Contains(dd, marker) {
			t.Fatalf("Wayland 剪贴板护栏缺失: %s", marker)
		}
	}
	// Wayland 分数缩放 / 激活。
	sc := readProbeFile(t, dir, "wg/platform/wayland/scale_linux.go")
	for _, marker := range []string{"wp_fractional_scale_manager_v1", "preferred_scale", "GetViewport", "SetDestination"} {
		if !strings.Contains(sc, marker) {
			t.Fatalf("Wayland 缩放护栏缺失: %s", marker)
		}
	}
	act := readProbeFile(t, dir, "wg/platform/wayland/activation_linux.go")
	if !strings.Contains(act, "xdg_activation_v1") || !strings.Contains(act, "activate") {
		t.Fatalf("Wayland xdg_activation 护栏缺失")
	}
	// Wayland 多窗/状态。
	ws := readProbeFile(t, dir, "wg/platform/wayland/shell_linux.go")
	for _, marker := range []string{
		"windows[surf.id] = w", "windowForSurfaceLocked", "SetWindowState", "SetFullscreen",
		"keymapStr", "pointerWin", "keyboardWin",
	} {
		if !strings.Contains(ws, marker) {
			t.Fatalf("Wayland 多窗/状态护栏缺失: %s", marker)
		}
	}
	if !strings.Contains(ws, "for _, w := range wins") {
		t.Fatalf("Wayland 副窗呈现泵缺失（wake 未遍历全部窗口）")
	}
}
