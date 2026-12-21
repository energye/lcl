//go:build gateprobe

package probes

// x11-xwayland-present 探针：交叉编译 + 首帧/缩放呈现护栏。
//  - MapNotify/Expose 可见性握手（SetViewable）；
//  - upload 返回失败并保留脏区重试；
//  - XID 按 4 步进（XWayland 严格校验的根因）。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeX11XWaylandPresent(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := filepath.Clean(string(root[:len(root)-1]))
	cmd := exec.Command("go", "build",
		"./wg/platform/x11", "./wg/examples/input")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}

	presenter := readProbeFile(t, dir, "wg/platform/x11/presenter_linux.go")
	for _, marker := range []string{"SetViewable", "func (p *Presenter) upload(region geom.Rect) bool", "needsFull.Store(true)"} {
		if !strings.Contains(presenter, marker) {
			t.Fatalf("X11 呈现护栏缺失: %s", marker)
		}
	}
	shell := readProbeFile(t, dir, "wg/platform/x11/shell_linux.go")
	if !strings.Contains(shell, "case EvMapNotify") || !strings.Contains(shell, "case EvUnmapNotify") {
		t.Fatalf("X11 壳未接 MapNotify/UnmapNotify 可见性握手")
	}
	wire := readProbeFile(t, dir, "wg/platform/x11/wire.go")
	if body := funcBody(wire, "(c *Conn) NewXID"); !strings.Contains(body, "+= 4") {
		t.Fatalf("X11 XID 未按资源掩码 4 步进（XWayland BadMatch 根因）:\n%s", body)
	}
	if body := funcBody(wire, "(s *ShmSegment) Release"); !strings.Contains(body, "SYS_SHMCTL") {
		t.Fatalf("ShmSegment.Release 未回收 SysV 段")
	}
	// X11 Conn 属 UI 线程：IME worker 只能读缓存的窗口原点，否则与呈现
	// 请求交叉回复序号会把窗口打成空白（实测 ErrBadReply 57 != 55）。
	binder := readProbeFile(t, dir, "wg/platform/x11/binder_linux.go")
	if body := funcBody(binder, "(b *Binder) attachTextInput"); !strings.Contains(body, "cachedOrigin") {
		t.Fatalf("X11 TextInput OriginFn 未使用 UI 线程缓存:\n%s", body)
	}
	if body := funcBody(binder, "(b *Binder) refreshOrigin"); !strings.Contains(body, "RefreshCaret") {
		t.Fatalf("X11 原点变化未重发 IME caret:\n%s", body)
	}
	// XWayland 早期 ShmPutImage/PutImage 块会被静默丢弃（GetImage 读回
	// pixmap 仍为背景），直接写窗口会出现空白/半帧/块状。标准双缓冲：
	// 帧写离屏 pixmap（可校验），完整后单次 CopyArea 原子上屏。
	for _, marker := range []string{
		"func (p *Presenter) ensurePixmap", "pmReady", "winReady",
		"PutImageRegion(pm", "func (p *Presenter) shmToPixmap",
		"conn.CopyArea(pm", "drawableDiff", "pixmap 整帧校验通过", "双缓冲上屏校验通过",
		"exposed.Store", "CWBackPixmap",
	} {
		if !strings.Contains(presenter, marker) {
			t.Fatalf("X11 双缓冲/首帧校验护栏缺失: %s", marker)
		}
	}
	// resize 不得由服务器自动刷背景（否则拖拽闪白）；窗口背景固定 None。
	if body := funcBody(presenter, "(p *Presenter) applyBackground"); !strings.Contains(body, "0x0001") {
		t.Fatalf("X11 窗口背景未设为 None（resize 闪白根因）:\n%s", body)
	}
	// EWMH 同步计数器：Mutter 在 X11 交互 resize 时发 WM_PROTOCOLS +
	// data[0]=_NET_WM_SYNC_REQUEST、data[2..3]=counter 目标值；客户端
	// 在完整新尺寸帧上屏后必须回 ack（否则 Mutter 1s 超时后 disable_sync，
	// 首拖冻结、后续无同步 resize 引发撕裂）。
	for _, marker := range []string{
		"installSyncCounter", "_NET_WM_SYNC_REQUEST_COUNTER", "ackSyncPresented",
		"wmProtocolsAtom", "proto.SyncRequestCounter(", "hasSyncRequest",
	} {
		if !strings.Contains(shell, marker) {
			t.Fatalf("X11 sync counter 协议护栏缺失: %s", marker)
		}
	}
	// 协议布局（WM_PROTOCOLS + data[2..3]）与 client message 表驱动单测
	// 在纯解码层，壳只调用；防回退到壳内手写字段偏移。
	event := readProbeFile(t, dir, "wg/platform/x11/proto/event.go")
	for _, marker := range []string{
		"func SyncRequestCounter", "ev.Data[2]", "ev.Data[3]",
	} {
		if !strings.Contains(event, marker) {
			t.Fatalf("X11 sync ClientMessage 解码护栏缺失: %s", marker)
		}
	}
	if !strings.Contains(presenter, "hasSyncRequest") || !strings.Contains(presenter, "syncMode") {
		t.Fatalf("X11 resize 未按 sync 能力选择过渡路径（sync 下不得旧帧 replay）")
	}
	if strings.Contains(presenter, "kickStartupSweep") || strings.Contains(presenter, "startup sweep repaint") {
		t.Fatalf("X11 首帧不得使用定时重发 sweep（非成熟标准）")
	}
	for _, marker := range []string{"func (c *Conn) CreatePixmap", "func (c *Conn) CopyArea", "func (c *Conn) PutImageRegion"} {
		if !strings.Contains(wire, marker) {
			t.Fatalf("X11 双缓冲 wire 缺失: %s", marker)
		}
	}
	if !strings.Contains(shell, "b.refreshOrigin()") {
		t.Fatalf("X11 壳 Configure/Map/Focus 未刷新窗口原点缓存")
	}
}
