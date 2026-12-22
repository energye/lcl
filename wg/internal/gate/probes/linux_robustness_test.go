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
	build := exec.Command("go", "build", "-tags", "wgxtest",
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

	// B2 生命周期：Wayland 子对象销毁 + conn.objs 摘除 + 帧回调取消。
	for _, marker := range []string{
		"func (xs *XdgSurface) Destroy", "func (t *XdgToplevel) Destroy",
		"delete(t.conn.objs, t.id)", "func (f *FrameRequest) Cancel",
	} {
		if !strings.Contains(wl, marker) {
			t.Fatalf("Wayland 子对象销毁护栏缺失: %s", marker)
		}
	}
	scale := readProbeFile(t, dir, "wg/platform/wayland/scale_linux.go")
	for _, marker := range []string{
		"func (f *FractionalScale) Destroy", "func (v *Viewport) Destroy",
	} {
		if !strings.Contains(scale, marker) {
			t.Fatalf("Wayland scale/viewport 销毁护栏缺失: %s", marker)
		}
	}
	wshell := readProbeFile(t, dir, "wg/platform/wayland/shell_linux.go")
	for _, marker := range []string{
		"func (w *Window) destroyProtocolObjects",
		"top.Destroy()", "xs.Destroy()", "frac.Destroy()", "vp.Destroy()",
		"deco.Destroy()",
		"releaseCursor()", "事件循环退出",
	} {
		if !strings.Contains(wshell, marker) {
			t.Fatalf("Wayland 窗口生命周期护栏缺失: %s", marker)
		}
	}
	wp := readProbeFile(t, dir, "wg/platform/wayland/presenter_linux.go")
	for _, marker := range []string{"frameReq", "req.Cancel()", "closed"} {
		if !strings.Contains(wp, marker) {
			t.Fatalf("Wayland 帧回调取消护栏缺失: %s", marker)
		}
	}

	// B2 生命周期：X11 GC 释放 + Presenter 定时器可取消 + 退出原因。
	xw := readProbeFile(t, dir, "wg/platform/x11/wire.go")
	for _, marker := range []string{"opFreeGC", "func (c *Conn) FreeGC"} {
		if !strings.Contains(xw, marker) {
			t.Fatalf("X11 FreeGC 护栏缺失: %s", marker)
		}
	}
	xp := readProbeFile(t, dir, "wg/platform/x11/presenter_linux.go")
	for _, marker := range []string{"func (p *Presenter) stopTimers", "p.afterFunc(", "FreeGC(gc)", "closed"} {
		if !strings.Contains(xp, marker) {
			t.Fatalf("X11 Presenter 生命周期护栏缺失: %s", marker)
		}
	}
	xs := readProbeFile(t, dir, "wg/platform/x11/shell_linux.go")
	if !strings.Contains(xs, "事件循环退出") {
		t.Fatalf("X11 连接丢失原因日志缺失")
	}

	// B3 IME：env 单入口 / 共享宿主判定 / 每线程 host 表 / Stop 上界。
	optsSrc := readProbeFile(t, dir, "wg/platform/linux/options/options.go")
	for _, marker := range []string{"func FromEnv()", "func (o Options) ExplicitDBusIMModule", "func (o Options) DisplayString"} {
		if !strings.Contains(optsSrc, marker) {
			t.Fatalf("Linux Options 单入口护栏缺失: %s", marker)
		}
	}
	ti := readProbeFile(t, dir, "wg/platform/linux/textinput_linux.go")
	for _, marker := range []string{"type threadHosts struct", "hostsByTID", "func releaseHost", "hubHost{th: th}"} {
		if !strings.Contains(ti, marker) {
			t.Fatalf("IME 每线程宿主表护栏缺失: %s", marker)
		}
	}
	if strings.Contains(ti, "tiHosts") {
		t.Fatalf("IME 仍保留进程级 winID→host 全局表")
	}
	for _, f := range []string{"wg/platform/linux/fcitx/method.go", "wg/platform/linux/ibus/method.go"} {
		src := readProbeFile(t, dir, f)
		for _, marker := range []string{"imeutil.HostIsWayland", "options.Get()", "worker 退出超时"} {
			if !strings.Contains(src, marker) {
				t.Fatalf("%s B3 护栏缺失: %s", f, marker)
			}
		}
		if strings.Contains(src, "func hostIsWayland") {
			t.Fatalf("%s 仍保留本地 hostIsWayland 重复实现", f)
		}
	}
	if !strings.Contains(readProbeFile(t, dir, "wg/platform/linux/imeutil/imeutil.go"), "func HostIsWayland") {
		t.Fatalf("imeutil 共享宿主判定缺失")
	}
	if !strings.Contains(wshell, "opts.IMELegacy || opts.IME != \"\"") {
		t.Fatalf("Wayland nativeTextInput 未走 options 单入口")
	}
}

// TestProbeLinuxRobustnessIME 覆盖 B3：env 单入口 / 共享宿主判定 /
// 每线程 host 表 / Stop 上界 / Linux 包（含 host 单测）可编译。
func TestProbeLinuxRobustnessIME(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))

	unit := exec.Command("go", "test", "-count=1",
		"./wg/platform/linux/options", "./wg/platform/linux/imeutil")
	unit.Dir = dir
	if out, err := unit.CombinedOutput(); err != nil {
		t.Fatalf("Options/imeutil 单测失败: %v\n%s", err, out)
	}
	tc := exec.Command("go", "test", "-c", "./wg/platform/linux",
		"-o", filepath.Join(t.TempDir(), "linux.test"))
	tc.Dir = dir
	tc.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := tc.CombinedOutput(); err != nil {
		t.Fatalf("platform/linux 测试交叉编译失败: %v\n%s", err, out)
	}

	optsSrc := readProbeFile(t, dir, "wg/platform/linux/options/options.go")
	for _, marker := range []string{
		"func FromEnv()", "func (o Options) ExplicitDBusIMModule",
		"func (o Options) DisplayString", "WG_IME_LEGACY",
	} {
		if !strings.Contains(optsSrc, marker) {
			t.Fatalf("Options 单入口护栏缺失: %s", marker)
		}
	}
	ti := readProbeFile(t, dir, "wg/platform/linux/textinput_linux.go")
	for _, marker := range []string{"type threadHosts struct", "hostsByTID", "func releaseHost", "hubHost{th: th}"} {
		if !strings.Contains(ti, marker) {
			t.Fatalf("每线程 host 表护栏缺失: %s", marker)
		}
	}
	if strings.Contains(ti, "tiHosts") {
		t.Fatalf("仍保留进程级 winID→host 全局表")
	}
	for _, f := range []string{
		"wg/platform/linux/fcitx/method.go", "wg/platform/linux/ibus/method.go",
	} {
		src := readProbeFile(t, dir, f)
		for _, marker := range []string{"imeutil.HostIsWayland", "options.Get()", "worker 退出超时"} {
			if !strings.Contains(src, marker) {
				t.Fatalf("%s B3 护栏缺失: %s", f, marker)
			}
		}
		if strings.Contains(src, "func hostIsWayland") {
			t.Fatalf("%s 仍保留本地 hostIsWayland 重复实现", f)
		}
	}
	if !strings.Contains(readProbeFile(t, dir, "wg/platform/linux/ime_proxy_linux.go"), "func selectIMKindWith") {
		t.Fatalf("后端选择缺少可注入纯逻辑 selectIMKindWith")
	}
	shell := readProbeFile(t, dir, "wg/platform/wayland/shell_linux.go")
	if !strings.Contains(shell, "options.Get()") || !strings.Contains(shell, "ExplicitDBusIMModule") {
		t.Fatalf("Wayland nativeTextInput 未走 options 单入口")
	}
}

// TestProbeLinuxRobustnessChrome 覆盖 B4：CSD chrome.State 纯状态机、
// 壳命中走 chrome.Hit、Presenter 只消费 Snapshot、Wayland 交叉编译。
func TestProbeLinuxRobustnessChrome(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))

	unit := exec.Command("go", "test", "-count=1", "./wg/platform/wayland/chrome")
	unit.Dir = dir
	if out, err := unit.CombinedOutput(); err != nil {
		t.Fatalf("chrome 状态机单测失败: %v\n%s", err, out)
	}
	build := exec.Command("go", "build", "./wg/platform/wayland", "./wg/examples/input")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("Wayland 交叉编译失败: %v\n%s", err, out)
	}

	st := readProbeFile(t, dir, "wg/platform/wayland/chrome/state.go")
	for _, marker := range []string{
		"func Edges", "func ButtonAt", "func Hit", "type State struct", "type Snapshot struct",
		"func (s *State) SetHover", "func (s *State) PressUp",
	} {
		if !strings.Contains(st, marker) {
			t.Fatalf("chrome 状态机护栏缺失: %s", marker)
		}
	}
	csd := readProbeFile(t, dir, "wg/platform/wayland/csd_linux.go")
	for _, marker := range []string{"chrome.Hit(", "w.cs.SetHover", "w.cs.PressUp", "w.cs.SetEdge"} {
		if !strings.Contains(csd, marker) {
			t.Fatalf("CSD 未走 chrome 状态机: %s", marker)
		}
	}
	presenter := readProbeFile(t, dir, "wg/platform/wayland/presenter_linux.go")
	if !strings.Contains(presenter, "chromeState chrome.Snapshot") ||
		!strings.Contains(presenter, "p.chromeState.Hover") {
		t.Fatalf("Presenter 未消费 chrome.Snapshot")
	}
}

// TestProbeLinuxRobustnessFinal 覆盖 B5 收口：纯包 -race 行为测试、
// xtest/虚拟输入仅在 wgxtest 构建标签下进入产品包（默认构建排除）、
// wg-xtest 带标签可编译。
func TestProbeLinuxRobustnessFinal(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))

	// 纯协议/状态机/共享表在 -race 下的行为测试（Windows cgo）。
	race := exec.Command("go", "test", "-race", "-count=1",
		"./wg/platform/x11/proto", "./wg/platform/wayland/proto",
		"./wg/platform/wayland/chrome", "./wg/platform/linux/options",
		"./wg/platform/linux/imeutil", "./wg/platform/linux/keymap")
	race.Dir = dir
	race.Env = append(os.Environ(), "CGO_ENABLED=1")
	if out, err := race.CombinedOutput(); err != nil {
		t.Fatalf("纯包 -race 失败: %v\n%s", err, out)
	}

	// 默认（无 wgxtest）Linux 构建必须成功：xtest 代码不进入产品包。
	def := exec.Command("go", "build", "./wg/platform/x11", "./wg/platform/wayland", "./wg/...")
	def.Dir = dir
	def.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := def.CombinedOutput(); err != nil {
		t.Fatalf("默认 Linux 全树构建失败（xtest 未隔离）: %v\n%s", err, out)
	}
	// wgxtest 标签构建验收工具。
	tagged := exec.Command("go", "build", "-tags", "wgxtest", "./wg/cmd/wg-xtest")
	tagged.Dir = dir
	tagged.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := tagged.CombinedOutput(); err != nil {
		t.Fatalf("wgxtest 标签构建失败: %v\n%s", err, out)
	}

	for _, f := range []string{"wg/platform/x11/xtest.go", "wg/platform/wayland/xtest.go", "wg/cmd/wg-xtest/main.go"} {
		src := readProbeFile(t, dir, f)
		if !strings.Contains(src, "linux && wgxtest") {
			t.Fatalf("%s 缺少 wgxtest 构建标签（仍进入产品包）", f)
		}
	}
}
