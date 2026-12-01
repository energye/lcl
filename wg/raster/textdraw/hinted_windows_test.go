//go:build windows

package textdraw

import (
	"testing"

	"github.com/energye/lcl/wg/text"
)

// TestHintedMaskAvailable 锁定 TTF/TTC 轴对齐文字走 TrueType hinting 路径
// （native 观感的关键）；CFF/解析失败才允许回退轮廓光栅。
func TestHintedMaskAvailable(t *testing.T) {
	lay := text.LayoutText("中文Abc 123", text.DefaultFont(14), text.Options{})
	if len(lay.Lines) == 0 || len(lay.Lines[0].Glyphs) == 0 {
		t.Fatal("没有排版字形")
	}
	for _, g := range lay.Lines[0].Glyphs {
		if g.Face == nil || g.GID == 0 {
			continue
		}
		mask, w, h, _, _, ok := renderHintedMask(g.Face, g.GID, 14, 0)
		if !ok || w <= 0 || h <= 0 || len(mask) != w*h {
			t.Fatalf("hinted 蒙版不可用：gid=%d ok=%v %dx%d", g.GID, ok, w, h)
		}
		ink := 0
		for _, v := range mask {
			if v != 0 {
				ink++
			}
		}
		if ink == 0 {
			t.Fatalf("hinted 蒙版为空：gid=%d", g.GID)
		}
		// 亚像素笔位应改变蒙版。
		m2, w2, h2, _, _, ok2 := renderHintedMask(g.Face, g.GID, 14, 1)
		if ok2 && w2 == w && h2 == h {
			diff := false
			for i := range mask {
				if mask[i] != m2[i] {
					diff = true
					break
				}
			}
			if !diff {
				t.Fatal("hinted 亚像素笔位未改变蒙版")
			}
		}
		return
	}
	t.Fatal("没有可 hint 的字形")
}
