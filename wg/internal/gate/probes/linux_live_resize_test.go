//go:build gateprobe

package probes

// linux-live-resize-native 探针：交互 resize 的成熟框架机制护栏。
//  - Wayland：wl_surface.frame 提交节拍（回调先于 commit）、Configure 合并
//    到帧首、wl_callback done 回收；
//  - X11：容量 pixmap/SHM 段（Qt backingstore 阈值）、Configure 合并、
//    sync counter 上屏后 ack；
//  - 引擎：raster.Backing 容量复用（Reset）；
//  - 示例：内容最小尺寸显式声明（input 400×300）。
//
// 真窗手感在 VM 内验证（08 §14/§15 配方 + wg-platformtest 采样）。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/energye/lcl/wg/raster"
)

func TestProbeLinuxLiveResize(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build",
		"./wg/platform/x11", "./wg/platform/wayland",
		"./wg/cmd/wg-platformtest", "./wg/examples/input")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	// Wayland 帧节拍：请求必须在 commit 之前（回调绑定本次提交）。
	wp := readProbeFile(t, dir, "wg/platform/wayland/presenter_linux.go")
	for _, marker := range []string{
		"func (p *Presenter) FrameReady", "frameSyncTimeout",
		"func (p *Presenter) requestCompositorFrame",
		"func (p *Presenter) onCompositorFrame",
		"p.requestCompositorFrame()",
		"time.Since(p.frameSince) >= frameSyncTimeout",
	} {
		if !strings.Contains(wp, marker) {
			t.Fatalf("Wayland 帧节拍护栏缺失: %s", marker)
		}
	}
	if strings.Index(wp, "p.requestCompositorFrame()") > strings.Index(wp, "p.win.surface.Commit()") {
		t.Fatalf("Wayland frame 请求必须在 commit 之前（否则回调等不到本次提交）")
	}
	ws := readProbeFile(t, dir, "wg/platform/wayland/shell_linux.go")
	for _, marker := range []string{
		"resizeDirty", "func (w *Window) flushPendingResize",
		"w.flushPendingResize(b)", "b.renderPending.Store(true)",
	} {
		if !strings.Contains(ws, marker) {
			t.Fatalf("Wayland Configure 合并护栏缺失: %s", marker)
		}
	}
	ww := readProbeFile(t, dir, "wg/platform/wayland/wire.go")
	if !strings.Contains(ww, "delete(c.objs, m.Obj)") {
		t.Fatalf("wl_callback done 后未回收对象（每帧泄漏一个）")
	}

	// X11 容量池 + Configure 合并。
	xp := readProbeFile(t, dir, "wg/platform/x11/presenter_linux.go")
	for _, marker := range []string{
		"pmCapW", "pmCapH", "func nextPow2",
		"len(p.staged) < need", "seg.Size() < 2*need",
		"FreePixmap",
	} {
		if !strings.Contains(xp, marker) {
			t.Fatalf("X11 容量缓冲护栏缺失: %s", marker)
		}
	}
	xs := readProbeFile(t, dir, "wg/platform/x11/shell_linux.go")
	for _, marker := range []string{
		"resizeDirty", "func (w *Window) flushPendingResize", "w.flushPendingResize(b)",
	} {
		if !strings.Contains(xs, marker) {
			t.Fatalf("X11 Configure 合并护栏缺失: %s", marker)
		}
	}

	// 引擎帧缓冲容量复用。
	rb := readProbeFile(t, dir, "wg/raster/backing.go")
	if !strings.Contains(rb, "func (b *Backing) Reset") {
		t.Fatalf("raster.Backing 缺少容量复用 Reset")
	}
	cp := readProbeFile(t, dir, "wg/composite/compositor.go")
	if !strings.Contains(cp, "dst.Reset(w, h)") {
		t.Fatalf("Compositor.Resize 未复用 Backing 容量")
	}

	// 示例内容最小尺寸。
	ln := readProbeFile(t, dir, "wg/examples/internal/launcher/launcher.go")
	for _, marker := range []string{"applyExampleMin", "400, 300"} {
		if !strings.Contains(ln, marker) {
			t.Fatalf("示例最小尺寸护栏缺失: %s", marker)
		}
	}
}

// TestProbeBackingResetReuse 验证容量复用阈值：容量内的小步变化复用同一
// 底层数组，超过容量（或容量 ≥2×新尺寸）才重新分配。
func TestProbeBackingResetReuse(t *testing.T) {
	b := raster.NewBacking(110, 110) // 容量余量 12100 px
	if b == nil {
		t.Fatal("NewBacking 失败")
	}
	p0 := &b.Pix()[0]
	if !b.Reset(100, 100) {
		t.Fatal("Reset 缩小失败")
	}
	if &b.Pix()[0] != p0 {
		t.Fatal("容量足够时未复用底层像素（拖动每步重新分配）")
	}
	if !b.Reset(105, 105) {
		t.Fatal("Reset 小步增长失败")
	}
	if &b.Pix()[0] != p0 {
		t.Fatal("容量内增长不应重新分配")
	}
	if b.W() != 105 || b.H() != 105 {
		t.Fatalf("Reset 后尺寸错误: %dx%d", b.W(), b.H())
	}
	if b.Reset(0, 10) {
		t.Fatal("非法尺寸应拒绝")
	}
	if !b.Reset(400, 400) {
		t.Fatal("大幅增长 Reset 失败")
	}
	if &b.Pix()[0] == p0 {
		t.Fatal("超过容量应重新分配")
	}
}
