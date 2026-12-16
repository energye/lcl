//go:build windows

package win32

import "unsafe"

// ── 窗口级像素探针 ──────────────────────────────────────────────────
//
// 与 platform/lcl 的 WindowPixelStats 同实现：直接 GetDC(hwnd) + GetPixel
// 采样真实窗口客户区，给出屏幕级证据（内存缓冲有内容 ≠ 窗口有像素）。

// windowPixelStats 采样窗口客户区的真实像素。
//
// 返回非白采样点数与总采样点数；客户区为空或 GetDC 失败时返回 ok=false。
// step 是采样步长（像素），建议 8：兼顾覆盖率与 GetPixel 的调用开销。
func windowPixelStats(hwnd uintptr, step int) (nonWhite, sampled, cw, ch int, ok bool) {
	if hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	if step < 1 {
		step = 8
	}
	var rc winRect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch = int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	if cw <= 0 || ch <= 0 {
		return 0, 0, cw, ch, false
	}
	hdc, _, _ := procGetDC.Call(hwnd)
	if hdc == 0 {
		return 0, 0, cw, ch, false
	}
	defer procReleaseDC.Call(hwnd, hdc)

	clrInvalid := uintptr(0xFFFFFFFF)
	for y := 0; y < ch; y += step {
		for x := 0; x < cw; x += step {
			c, _, _ := procGetPixel.Call(hdc, uintptr(int32(x)), uintptr(int32(y)))
			if c == clrInvalid {
				continue
			}
			sampled++
			// COLORREF 是 0x00BBGGRR。
			r := byte(c & 0xFF)
			g := byte((c >> 8) & 0xFF)
			b := byte((c >> 16) & 0xFF)
			if r != 255 || g != 255 || b != 255 {
				nonWhite++
			}
		}
	}
	return nonWhite, sampled, cw, ch, true
}
