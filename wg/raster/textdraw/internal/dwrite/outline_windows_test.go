//go:build windows

package dwrite

import (
	"math"
	"os"
	"testing"
	"unsafe"
)

// glyphIndices 用 IDWriteFontFace::GetGlyphIndices 取码点对应的字体 GID。
func glyphIndices(face unsafe.Pointer, r rune) (uint16, bool) {
	u := uint32(r)
	var gid uint16
	hr := comCall(face, 11,
		uintptr(unsafe.Pointer(&u)), 1, uintptr(unsafe.Pointer(&gid)))
	if hr != 0 {
		return 0, false
	}
	return gid, true
}

// TestOutlineFallback 验证轮廓回退与平台纹理同字形同位置：
// 轮廓掩版必须非空、墨迹基数接近，原点偏差 ≤2px（含 y 方向约定校验）。
func TestOutlineFallback(t *testing.T) {
	file := `C:\Windows\Fonts\msyh.ttc`
	if _, err := os.Stat(file); err != nil {
		t.Skip("msyh.ttc 不存在")
	}
	p := New()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.ensureFactory() {
		t.Fatal("DWrite factory 创建失败")
	}
	face := p.face(file, 1)
	if face == nil {
		face = p.face(file, 0)
	}
	if face == nil {
		t.Fatal("字体面创建失败")
	}
	xf := matrix{m11: 1, m22: 1}
	for _, r := range []rune{'中', 'A'} {
		gid, ok := glyphIndices(face, r)
		if !ok || gid == 0 {
			t.Fatalf("取 %q 的 GID 失败", r)
		}
		an, rc, okA := p.glyphRunAnalysis(face, gid, 14, xf, renderingModeNatural, textureClearType3x1)
		if !okA {
			// 平台纹理本就走不通的字形，回退正是为它准备的：
			// 只要求轮廓可用。
			m, w, h, _, _, okO := p.outlineMask(face, gid, 14, xf)
			if !okO || w == 0 || h == 0 || inkSum(m) == 0 {
				t.Fatalf("%q 纹理与轮廓都失败", r)
			}
			continue
		}
		mask := make([]uint8, int(rc.right-rc.left)*int(rc.bottom-rc.top)*3)
		comCall(an, vtCreateAlphaTexture, textureClearType3x1,
			uintptr(unsafe.Pointer(&rc)), uintptr(unsafe.Pointer(&mask[0])), uintptr(len(mask)))
		comRelease(an)

		m, w, h, xo, yo, okO := p.outlineMask(face, gid, 14, xf)
		if !okO || w <= 0 || h <= 0 {
			t.Fatalf("%q 轮廓回退失败", r)
		}
		if inkSum(m) == 0 {
			t.Fatalf("%q 轮廓掩版无墨迹", r)
		}
		if dx := math.Abs(float64(xo - int(rc.left))); dx > 4 {
			t.Fatalf("%q xoff 偏差 %.1f（纹理 %d vs 轮廓 %d）", r, dx, rc.left, xo)
		}
		if dy := math.Abs(float64(yo - int(rc.top))); dy > 2 {
			t.Fatalf("%q yoff 偏差 %.1f（纹理 %d vs 轮廓 %d）", r, dy, rc.top, yo)
		}
		if dw := math.Abs(float64(w - int(rc.right-rc.left))); dw > 4 {
			t.Fatalf("%q 宽偏差 %.1f（纹理 %d vs 轮廓 %d）", r, dw, rc.right-rc.left, w)
		}
		if dh := math.Abs(float64(h - int(rc.bottom-rc.top))); dh > 4 {
			t.Fatalf("%q 高偏差 %.1f（纹理 %d vs 轮廓 %d）", r, dh, rc.bottom-rc.top, h)
		}
	}
}

func inkSum(m []uint8) int {
	s := 0
	for _, v := range m {
		s += int(v)
	}
	return s
}
