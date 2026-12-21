//go:build gateprobe

package probes

// linux-robustness B1 探针：协议纯化/共享表的行为与架构护栏。
//  - X11 事件/ClientMessage 解码与 sync counter 布局（表驱动单测）；
//  - Wayland 核心 opcode 表；
//  - keysym 共享表 + 两壳局部扩表；
//  - Linux 目标交叉编译（x11/wayland/input/wg-xtest）。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeLinuxRobustnessProto(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))

	// 纯协议/共享表的表驱动单测（Windows 可运行）。
	unit := exec.Command("go", "test", "-count=1",
		"./wg/platform/x11/proto", "./wg/platform/wayland/proto",
		"./wg/platform/linux/keymap")
	unit.Dir = dir
	if out, err := unit.CombinedOutput(); err != nil {
		t.Fatalf("协议/共享表单测失败: %v\n%s", err, out)
	}

	// Linux 目标交叉编译（含验收工具，覆盖 xtest 引用面）。
	build := exec.Command("go", "build",
		"./wg/platform/x11", "./wg/platform/wayland",
		"./wg/examples/input", "./wg/cmd/wg-xtest")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	// X11：事件结构/解码迁移到纯层，壳只保留薄封装与 sync 语义调用。
	wire := readProbeFile(t, dir, "wg/platform/x11/wire.go")
	for _, marker := range []string{
		"type Event = proto.Event", "proto.Parse(b)",
	} {
		if !strings.Contains(wire, marker) {
			t.Fatalf("X11 事件解码未迁入 proto: %s", marker)
		}
	}
	shell := readProbeFile(t, dir, "wg/platform/x11/shell_linux.go")
	if !strings.Contains(shell, "proto.SyncRequestCounter(") {
		t.Fatalf("X11 sync counter 未走 proto 解码")
	}

	// Wayland：核心 opcode 常量集中；surface/xdg 方法不得回落数字字面量。
	wl := readProbeFile(t, dir, "wg/platform/wayland/wl.go")
	for _, marker := range []string{
		"proto.SurfaceCommit", "proto.SurfaceFrame", "proto.SurfaceAttach",
		"proto.XdgSurfaceGetToplevel", "proto.XdgSurfaceAckConfigure",
		"proto.ToplevelSetTitle", "proto.ToplevelResize",
		"proto.DisplayGetRegistry", "proto.RegistryBind",
	} {
		if !strings.Contains(wl, marker) {
			t.Fatalf("Wayland 核心 opcode 未走 proto 常量: %s", marker)
		}
	}
	ww := readProbeFile(t, dir, "wg/platform/wayland/wire.go")
	if !strings.Contains(ww, "proto.DisplaySync") {
		t.Fatalf("wl_display.sync 未走 proto 常量")
	}

	// keysym：共享表 + 两壳局部扩展（禁止再出现整张功能键 switch）。
	km := readProbeFile(t, dir, "wg/platform/linux/keymap/keymap.go")
	if !strings.Contains(km, "func Code(ks uint32)") {
		t.Fatalf("keysym 共享表缺失")
	}
	for _, f := range []string{"wg/platform/x11/binder_linux.go", "wg/platform/wayland/binder_linux.go"} {
		b := readProbeFile(t, dir, f)
		if !strings.Contains(b, "keymap.Code(ks)") {
			t.Fatalf("%s 未使用共享 keysym 表", f)
		}
		if strings.Count(b, "case 0xff0d") > 0 {
			t.Fatalf("%s 仍保留重复功能键 switch", f)
		}
	}
}
