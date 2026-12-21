//go:build gateprobe

package probes

// wayland-ime-candidate 探针：交叉编译 + 候选定位护栏。
//  - Wayland 走 SetCursorLocationRelative（surface 局部坐标，含 CSD 偏移）；
//  - caret 每窗独立（binding 字段 + pushCaretFor）；
//  - fcitx Wayland 同样计入 CSD 偏移。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeWaylandIMECandidate(t *testing.T) {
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
	for _, marker := range []string{"SetCursorLocationRelative", "HostChrome", "pushCaretFor"} {
		if !strings.Contains(ibus, marker) {
			t.Fatalf("IBus 候选定位护栏缺失: %s", marker)
		}
	}
	if body := funcBody(ibus, "(b *binding) SetCaret"); body == "" || !strings.Contains(body, "b.caret") {
		t.Fatalf("IBus caret 未按窗口绑定存储")
	}
	fcitx := readProbeFile(t, dir, "wg/platform/linux/fcitx/method.go")
	for _, marker := range []string{"HostChrome", "UpdateClientSideUI", "capClientSidePanel", "HostClientSideCandidates"} {
		if !strings.Contains(fcitx, marker) {
			t.Fatalf("fcitx Wayland 候选面板/定位护栏缺失: %s", marker)
		}
	}
	optsSrc := readProbeFile(t, dir, "wg/platform/linux/options/options.go")
	if !strings.Contains(optsSrc, "WAYLAND_DISPLAY") {
		t.Fatalf("options 单入口未解析 WAYLAND_DISPLAY")
	}
	linuxHost := readProbeFile(t, dir, "wg/platform/linux/textinput_linux.go")
	if !strings.Contains(linuxHost, "HostDisplay") {
		t.Fatalf("linux 宿主缺少 fcitx 显示标识上报")
	}
	key := readProbeFile(t, dir, "wg/textinput/key.go")
	if !strings.Contains(key, "type HostChrome interface") {
		t.Fatalf("textinput 缺少 HostChrome 契约")
	}
	mi := readProbeFile(t, dir, "wg/textinput/method.go")
	if !strings.Contains(mi, "type CandidatePopupHost interface") {
		t.Fatalf("textinput 缺少客户端候选面板契约")
	}
	wayCand := readProbeFile(t, dir, "wg/platform/wayland/candidates_linux.go")
	if !strings.Contains(wayCand, "drawCandidates") || !strings.Contains(wayCand, "candidateHit") {
		t.Fatalf("Wayland 客户端候选面板缺失")
	}
	// 彩色 emoji：FreeType CBDT 固定 strike + 预乘 BGRA 合成 + 1em 步进。
	ft := readProbeFile(t, dir, "wg/platform/freetype/freetype_linux.go")
	for _, marker := range []string{"FT_Select_Size", "ColorGlyphMask", "pixelModeBGRA", "strike"} {
		if !strings.Contains(ft, marker) {
			t.Fatalf("彩色 emoji 光栅护栏缺失: %s", marker)
		}
	}
	csd := readProbeFile(t, dir, "wg/platform/wayland/csd_linux.go")
	if !strings.Contains(csd, "ColorGlyphMask") ||
		!strings.Contains(csd, "int(pix[i+0]) + int(buf[o+0])*inv/255") ||
		strings.Contains(csd, "int(pix[i+0]) + int(buf[o+0])*inv) / 255") {
		t.Fatalf("候选面板 emoji 合成必须按预乘 BGRA（不得二次除 255）")
	}
	resolve := readProbeFile(t, dir, "wg/text/resolve.go")
	if !strings.Contains(resolve, "Noto Color Emoji") {
		t.Fatalf("默认字体回退链缺少 Noto Color Emoji")
	}
	adv := readProbeFile(t, dir, "wg/text/advance.go")
	if !strings.Contains(adv, "isEmojiBase") {
		t.Fatalf("emoji 零 advance 的 1em 补宽护栏缺失")
	}
	// X11 壳在 GNOME 会话里仍带 WAYLAND_DISPLAY：候选定位必须按宿主
	// display（x11:/wayland:）判定，不能直接读环境变量。
	for _, f := range []string{"wg/platform/linux/ibus/method.go", "wg/platform/linux/fcitx/method.go"} {
		src := readProbeFile(t, dir, f)
		if !strings.Contains(src, "imeutil.HostIsWayland") {
			t.Fatalf("%s 缺少宿主 display 判定护栏", f)
		}
	}
	util := readProbeFile(t, dir, "wg/platform/linux/imeutil/imeutil.go")
	if !strings.Contains(util, "HostIsWayland") || !strings.Contains(util, "HostDisplay") {
		t.Fatalf("imeutil 缺少宿主 display（x11:/wayland:）判定")
	}
}
