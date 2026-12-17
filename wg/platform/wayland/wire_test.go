//go:build linux

package wayland_test

// 集成测试：需要真实 Wayland 合成器（VM 内 sway headless）。
//
//	XDG_RUNTIME_DIR=… WAYLAND_DISPLAY=… WG_WAYLAND_INTEGRATION=1 \
//	  WG_WL_PNG=/tmp/wg/wl-int.png ./wayland.test -test.v
//
// 验收：连接/registry → 绑定核心全局 → xdg 建窗（固定尺寸）→ wl_shm
// 双缓冲提交测试图案 → grim（合成器侧）截整屏 → 解码 PNG 逐像素校验
// 图案矩形（存在性/尺寸/中心色）。Wayland 无客户端反读，grim 即上屏真值。

import (
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/energye/lcl/wg/platform/wayland"
)

func pump(c *wayland.Conn, d time.Duration) {
	_ = c.SetReadDeadline(time.Now().Add(d))
	for {
		if err := c.DispatchOne(); err != nil {
			break // 超时或关闭
		}
	}
	_ = c.SetReadDeadline(time.Time{})
}

// XRGB8888 像素（LE：B,G,R,X）。
func setPx(buf []byte, i int, r, g, b byte) {
	buf[i*4+0] = b
	buf[i*4+1] = g
	buf[i*4+2] = r
	buf[i*4+3] = 0xFF
}

func TestWaylandShmWindow(t *testing.T) {
	if os.Getenv("WG_WAYLAND_INTEGRATION") == "" {
		t.Skip("设置 WG_WAYLAND_INTEGRATION=1 且提供 WAYLAND_DISPLAY 后运行")
	}
	c, err := wayland.Dial()
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	reg, err := c.GetRegistry(nil)
	if err != nil {
		t.Fatalf("GetRegistry: %v", err)
	}
	if err := c.Roundtrip(); err != nil {
		t.Fatalf("roundtrip: %v", err)
	}
	for _, need := range []string{"wl_shm", "wl_compositor", "xdg_wm_base", "wl_seat", "wl_output"} {
		if _, ok := reg.Globals[need]; !ok {
			t.Fatalf("缺少全局 %s", need)
		}
	}
	comp := reg.NewCompositor(reg.Globals["wl_compositor"])
	shm := reg.NewShm(reg.Globals["wl_shm"])
	xdg := reg.NewXdgWMBase(reg.Globals["xdg_wm_base"])
	if os.Getenv("WG_BIND_EXTRA") != "" {
		// A/B：与壳一致，先绑 seat/output 再建窗（定位 configure 抑制源）。
		reg.NewSeat(reg.Globals["wl_seat"])
		if g, ok := reg.Globals["wl_output"]; ok {
			reg.NewOutput(g)
		}
	}

	if ms := os.Getenv("WG_MIMIC_GAP"); ms != "" {
		var n int
		fmt.Sscanf(ms, "%d", &n)
		time.Sleep(time.Duration(n) * time.Millisecond)
	}
	surf := comp.CreateSurface()
	xs := xdg.GetXdgSurface(surf)
	top := xs.GetToplevel()
	title, appid := "wg-wayland-int", "wg-int"
	W, H := 320, 200
	if os.Getenv("WG_MIMIC_SHELL") != "" {
		title, appid = "Button 按钮 · wg 功能窗 · wayland 壳", "wg-window"
		W, H = 800, 600
	}
	top.SetTitle(title)
	top.SetAppID(appid)
	top.SetMinSize(int32(W), int32(H))
	top.SetMaxSize(int32(W), int32(H))

	configured := false
	var serial uint32
	xs.OnConfigure = func(s uint32) { serial, configured = s, true }
	w, h := W, H
	top.OnConfigure = func(cw, ch int) {
		if cw > 0 && ch > 0 {
			w, h = cw, ch
		}
	}
	surf.Commit() // 空提交触发初始 configure
	if os.Getenv("WG_MIMIC_SYNC") != "" {
		if err := c.Sync(); err != nil {
			t.Fatalf("mimic sync: %v", err)
		}
	}

	deadline := time.Now().Add(3 * time.Second)
	for !configured && time.Now().Before(deadline) {
		pump(c, 100*time.Millisecond)
		if err := c.DisplayError(); err != nil {
			t.Fatalf("协议错误: %v", err)
		}
	}
	if !configured {
		t.Fatalf("未收到 xdg_surface.configure")
	}
	xs.AckConfigure(serial)
	if w != W || h != H {
		t.Logf("configure 尺寸 %dx%d（期望 %dx%d，按实际绘制）", w, h, W, H)
	}

	seg, err := shm.NewSegment(w, h)
	if err != nil {
		t.Fatalf("NewSegment: %v", err)
	}
	defer seg.Close()

	// 测试图案：整窗 (30,144,255) 蓝，左上 40×40 红块，便于定位与色准断言。
	const (
		Rr, Gg, Bb = 30, 144, 255
	)
	frame := seg.Frame(0)
	for i := 0; i < w*h; i++ {
		setPx(frame, i, Rr, Gg, Bb)
	}
	for y := 0; y < 40 && y < h; y++ {
		for x := 0; x < 40 && x < w; x++ {
			setPx(frame, y*w+x, 255, 0, 0)
		}
	}
	surf.Attach(seg.Buffers[0], 0, 0)
	surf.DamageBuffer(0, 0, int32(w), int32(h))
	surf.Commit()

	// 给合成器时间合成，然后 grim 截整屏（合成器侧真值）。
	pump(c, 600*time.Millisecond)
	if err := c.DisplayError(); err != nil {
		t.Fatalf("协议错误: %v", err)
	}
	pngPath := os.Getenv("WG_WL_PNG")
	if pngPath == "" {
		pngPath = "/tmp/wg/wl-int.png"
	}
	cmd := exec.Command("grim", pngPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("grim: %v %s", err, out)
	}

	f, err := os.Open(pngPath)
	if err != nil {
		t.Fatalf("打开 grim PNG: %v", err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatalf("解码 PNG: %v", err)
	}
	ib := img.Bounds()
	t.Logf("grim 截图 %dx%d", ib.Dx(), ib.Dy())

	// 定位蓝色矩形包围盒。
	minX, minY, maxX, maxY := ib.Max.X, ib.Max.Y, -1, -1
	matches := 0
	for y := ib.Min.Y; y < ib.Max.Y; y++ {
		for x := ib.Min.X; x < ib.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if int(r>>8) == Rr && int(g>>8) == Gg && int(b>>8) == Bb {
				matches++
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if matches == 0 {
		t.Fatalf("截图中找不到测试图案色 (%d,%d,%d)", Rr, Gg, Bb)
	}
	bw, bh := maxX-minX+1, maxY-minY+1
	t.Logf("测试图案 bbox=(%d,%d)-(%d,%d) %dx%d，蓝色像素 %d", minX, minY, maxX, maxY, bw, bh, matches)
	if bw < w-2 || bw > w+2 || bh < h-2 || bh > h+2 {
		t.Fatalf("图案尺寸 %dx%d 与窗口 %dx%d 不符", bw, bh, w, h)
	}
	// 红块（左上 40×40）在 bbox 左上角。
	r, g, b, _ := img.At(minX+20, minY+20).RGBA()
	if int(r>>8) != 255 || int(g>>8) != 0 || int(b>>8) != 0 {
		t.Fatalf("左上红块颜色不符: (%d,%d,%d)", r>>8, g>>8, b>>8)
	}
	// 中心蓝。
	r, g, b, _ = img.At(minX+bw/2, minY+bh/2).RGBA()
	if int(r>>8) != Rr || int(g>>8) != Gg || int(b>>8) != Bb {
		t.Fatalf("中心颜色不符: (%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}
