//go:build windows

package win32

import (
	"testing"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
)

// TestPresenterExactFillRegion 锁定精确模式（帧尺寸 ≠ 客户区）的背景填边
// 路径：曾把 FillRect 绑定到 gdi32.dll，resize/悬停过渡帧走 FillRect 时
// 直接 panic。这里用真实内存 DC 跑 submitRegion，断言 1:1 拷贝与填边色。
func TestPresenterExactFillRegion(t *testing.T) {
	const fw, fh = 40, 30
	const cw, ch = 60, 40
	cl := func() geom.Size { return geom.Size{W: cw, H: ch} }
	p := newPresenter(0, cl)
	defer p.Close()
	p.background = geom.RGBA(0x12, 0x34, 0x56)

	b := raster.NewBacking(fw, fh)
	raw := b.Bytes()
	for i := 0; i+3 < len(raw); i += 4 {
		raw[i], raw[i+1], raw[i+2], raw[i+3] = 0x11, 0x22, 0x33, 0xFF
	}
	p.Submit(b, geom.Rect{})

	// 目标内存 DC + 60×40 top-down 24bpp DIB。
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		t.Fatal("CreateCompatibleDC 失败")
	}
	defer procDeleteDC.Call(dc)
	bi := bitmapInfoHeader{Size: 40, Width: cw, Height: -ch, Planes: 1, BitCount: 24}
	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		t.Fatal("CreateDIBSection 失败")
	}
	old, _, _ := procSelectObject.Call(dc, hbm)
	defer func() {
		procSelectObject.Call(dc, old)
		procDeleteObject.Call(hbm)
	}()

	if !p.submitRegion(dc, geom.Rect{}) {
		t.Fatal("submitRegion 失败")
	}
	// GetPixel 返回 COLORREF = R | G<<8 | B<<16。
	pix := func(x, y int) (r, g, b uint8) {
		c, _, _ := procGetPixel.Call(dc, uintptr(x), uintptr(y))
		v := uint32(c)
		return uint8(v), uint8(v >> 8), uint8(v >> 16)
	}
	// 交集 1:1 拷贝：源 R=0x33,G=0x22,B=0x11。
	if rr, gg, bb := pix(10, 10); rr != 0x33 || gg != 0x22 || bb != 0x11 {
		t.Fatalf("拷贝区像素 = (%02X,%02X,%02X)，应 (33,22,11)", rr, gg, bb)
	}
	// 右侧/底部条带用背景色填充（R=12,G=34,B=56）。
	for _, pt := range [][2]int{{50, 10}, {10, 35}, {50, 35}} {
		if rr, gg, bb := pix(pt[0], pt[1]); rr != 0x12 || gg != 0x34 || bb != 0x56 {
			t.Fatalf("填边区 (%d,%d) = (%02X,%02X,%02X)，应 (12,34,56)", pt[0], pt[1], rr, gg, bb)
		}
	}
}

// TestPresenterNewStagedCopiesFullFrame 锁定“超出显示器区域拖回变黑”：
// 帧尺寸变化重建 staged 时即使本帧 damage 只有局部，也必须整帧拷贝，
// 不能把新缓冲未覆盖区留成零（黑）。
func TestPresenterNewStagedCopiesFullFrame(t *testing.T) {
	p := newPresenter(0, func() geom.Size { return geom.Size{W: 20, H: 10} })
	defer p.Close()
	b := raster.NewBacking(20, 10)
	raw := b.Bytes()
	for i := 0; i+3 < len(raw); i += 4 {
		raw[i], raw[i+1], raw[i+2], raw[i+3] = 0x11, 0x22, 0x33, 0xFF
	}
	// 首帧只报局部 damage（模拟尺寸变化后的局部帧）。
	p.Submit(b, geom.RectXYWH(0, 0, 2, 2))
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.staged) != 20*3*10 {
		t.Fatalf("staged 长度 = %d", len(p.staged))
	}
	for _, pt := range [][2]int{{0, 0}, {19, 0}, {0, 9}, {19, 9}} {
		off := (pt[1]*20 + pt[0]) * 3
		if p.staged[off] != 0x11 || p.staged[off+1] != 0x22 || p.staged[off+2] != 0x33 {
			t.Fatalf("像素 %v = (%02X,%02X,%02X)，应整帧拷贝 (11,22,33)",
				pt, p.staged[off], p.staged[off+1], p.staged[off+2])
		}
	}
}
