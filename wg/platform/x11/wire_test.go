//go:build linux

package x11

// 集成测试：需要真实 X 服务器（VM 内 Xvfb）。
//
//	DISPLAY=:99 WG_X11_INTEGRATION=1 ./x11.test -test.v
//
// 测试内容：连接/setup 解析 → 建窗 → MIT-SHM 全帧上屏 → GetImage 回读
// 逐像素校验（BGRX 与写入一致）→ PNG 落盘（WG_X11_PNG 指定路径）。

import (
	"image"
	"image/png"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestX11WireAndShmPutImage(t *testing.T) {
	if os.Getenv("WG_X11_INTEGRATION") == "" {
		t.Skip("设置 WG_X11_INTEGRATION=1 且提供 DISPLAY 后运行")
	}
	display := os.Getenv("DISPLAY")
	c, err := Dial(display)
	if err != nil {
		t.Fatalf("Dial(%q): %v", display, err)
	}
	defer c.Close()
	s := c.Setup()
	t.Logf("setup: root=%#x visual=%#x depth=%d class=%d bpp=%d pad=%d screen=%dx%d keys=%d..%d",
		s.Root, s.RootVisual, s.RootDepth, s.VisualClass, s.BPP, s.ScanlinePad,
		s.WidthPx, s.HeightPx, s.MinKeycode, s.MaxKeycode)
	if s.Root == 0 || s.BPP != 32 || s.RootDepth != 24 {
		t.Fatalf("setup 非预期（want 24 位 TrueColor / 32bpp）")
	}

	// 键盘映射可读。
	km, err := c.GetKeyboardMapping()
	if err != nil {
		t.Fatalf("GetKeyboardMapping: %v", err)
	}
	if len(km) < 100 {
		t.Fatalf("键盘映射条目过少: %d", len(km))
	}

	const w, h = 320, 200
	// 资源 ID 必须由连接分配（NewXID）：不同服务器的 resource-id-base 不同
	// （Xvfb 曾为 0x200000、桌面 Xwayland 另一段——硬编码会 BadIDChoice）。
	wid := c.NewXID()
	gc := c.NewXID()
	evMask := uint32(MaskExposure | MaskStructureNoti)
	if err := c.CreateWindow(wid, s.Root, 0, 0, w, h, evMask, 0x000000); err != nil {
		t.Fatalf("CreateWindow: %v", err)
	}
	if err := c.CreateGC(gc, wid); err != nil {
		t.Fatalf("CreateGC: %v", err)
	}
	seg, err := c.NewShmSegment(w * h * 4)
	if err != nil {
		t.Fatalf("NewShmSegment: %v", err)
	}
	defer seg.Release()

	// 先 Map 并等到 Expose：无 backing store 时，映射前对窗口的绘制会被
	// 服务器丢弃（实测回读全黑）；壳的真实语义也是"映射/暴露后再提交"。
	if err := c.MapWindow(wid); err != nil {
		t.Fatalf("MapWindow: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	sawMap := false
	for !sawMap && time.Now().Before(deadline) {
		if err := c.WaitReadable(200 * time.Millisecond); err != nil {
			if IsWaitTimeout(err) {
				continue
			}
			t.Fatalf("WaitReadable: %v", err)
		}
		ev, err := c.ReadEvent()
		if err != nil {
			t.Fatalf("ReadEvent: %v", err)
		}
		if ev.Type == EvMapNotify || ev.Type == EvExpose {
			sawMap = true
		}
	}
	if !sawMap {
		t.Fatalf("未收到 MapNotify/Expose")
	}

	// 写 BGRX 测试图：B=x%256, G=y%256, R=(x+y)%256。
	buf := seg.Bytes()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			buf[o+0] = byte(x)
			buf[o+1] = byte(y)
			buf[o+2] = byte(x + y)
			buf[o+3] = 0xFF
		}
	}
	if err := c.ShmPutImage(seg, wid, gc, w, h, 0, 0, w, h, 0, 0, 24, 0); err != nil {
		t.Fatalf("ShmPutImage: %v", err)
	}
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	// 可视化演示：WG_X11_HOLD_MS 让窗口在真实桌面上停留指定毫秒。
	if ms, _ := strconv.Atoi(os.Getenv("WG_X11_HOLD_MS")); ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}

	img, err := c.GetImage(wid, 0, 0, w, h)
	if err != nil {
		t.Fatalf("GetImage: %v", err)
	}
	mismatch := 0
	var firstX, firstY int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			want := [3]byte{byte(x), byte(y), byte(x + y)}
			if img[o] != want[0] || img[o+1] != want[1] || img[o+2] != want[2] {
				if mismatch == 0 {
					firstX, firstY = x, y
				}
				mismatch++
			}
		}
	}
	if mismatch != 0 {
		t.Fatalf("回读像素不一致: %d/%d（首个 %d,%d: got %v want B=%d G=%d R=%d）",
			mismatch, w*h, firstX, firstY, img[(firstY*w+firstX)*4:(firstY*w+firstX)*4+4],
			byte(firstX), byte(firstY), byte(firstX+firstY))
	}
	t.Logf("ShmPutImage→GetImage 逐像素一致: %dx%d", w, h)

	// PNG 证据（BGRX→NRGBA）。
	if path := os.Getenv("WG_X11_PNG"); path != "" {
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				o := (y*w + x) * 4
				d := y*out.Stride + x*4
				out.Pix[d+0] = img[o+2]
				out.Pix[d+1] = img[o+1]
				out.Pix[d+2] = img[o+0]
				out.Pix[d+3] = 0xFF
			}
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("创建 PNG: %v", err)
		}
		if err := png.Encode(f, out); err != nil {
			f.Close()
			t.Fatalf("编码 PNG: %v", err)
		}
		f.Close()
		t.Logf("PNG 已写入 %s", path)
	}

	// ── 窗口增长：旧段存量不足→按新尺寸重建段并整帧上屏 ──
	// X11 壳 Presenter 曾把 SHM 段固化为启动尺寸：最大化后整帧被容量检查
	// 拦下、屏幕黑块。这里用最小协议矩阵锁定“变大必须重建段”前提。
	const w2, h2 = 480, 320
	if err := c.ConfigureWindow(wid, w2, h2); err != nil {
		t.Fatalf("ConfigureWindow: %v", err)
	}
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync(resize): %v", err)
	}
	if _, _, gw, gh, err := c.GetGeometry(wid); err != nil || gw != w2 || gh != h2 {
		t.Fatalf("resize 后几何=%dx%d err=%v（期望 %dx%d）", gw, gh, err, w2, h2)
	}
	seg2, err := c.NewShmSegment(w2 * h2 * 4)
	if err != nil {
		t.Fatalf("NewShmSegment(grow): %v", err)
	}
	defer seg2.Release()
	buf2 := seg2.Bytes()
	for y := 0; y < h2; y++ {
		for x := 0; x < w2; x++ {
			o := (y*w2 + x) * 4
			buf2[o+0] = byte(x)
			buf2[o+1] = byte(y)
			buf2[o+2] = byte((2*x + y) % 251)
			buf2[o+3] = 0xFF
		}
	}
	if err := c.ShmPutImage(seg2, wid, gc, w2, h2, 0, 0, w2, h2, 0, 0, 24, 0); err != nil {
		t.Fatalf("ShmPutImage(grow): %v", err)
	}
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync(grow): %v", err)
	}
	img2, err := c.GetImage(wid, 0, 0, w2, h2)
	if err != nil {
		t.Fatalf("GetImage(grow): %v", err)
	}
	mismatch2 := 0
	for y := 0; y < h2; y++ {
		for x := 0; x < w2; x++ {
			o := (y*w2 + x) * 4
			want := [3]byte{byte(x), byte(y), byte((2*x + y) % 251)}
			if img2[o] != want[0] || img2[o+1] != want[1] || img2[o+2] != want[2] {
				mismatch2++
			}
		}
	}
	if mismatch2 != 0 {
		t.Fatalf("resize 后整帧回读不一致: %d/%d", mismatch2, w2*h2)
	}
	t.Logf("resize 段重建→整帧上屏逐像素一致: %dx%d", w2, h2)

	c.DestroyWindow(wid)
	_ = c.Sync()
}

func isTimeout(err error) bool {
	type te interface{ Timeout() bool }
	if e, ok := err.(te); ok {
		return e.Timeout()
	}
	return false
}
