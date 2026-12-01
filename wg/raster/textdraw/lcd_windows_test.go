//go:build windows

package textdraw

import (
	"testing"

	"github.com/energye/lcl/wg/text"
)

// TestLCDMaskAvailable 锁定 ClearType 式三通道次像素字形路径可用。
func TestLCDMaskAvailable(t *testing.T) {
	lay := text.LayoutText("中文Abc 123", text.DefaultFont(14), text.Options{})
	for _, line := range lay.Lines {
		for _, g := range line.Glyphs {
			if g.Face == nil || g.GID == 0 {
				continue
			}
			mask, w, h, _, _, ok := renderLCDMask(g.Face, g.GID, 14, 0)
			if !ok || len(mask) != w*h*3 {
				t.Fatalf("LCD 蒙版不可用：gid=%d ok=%v %dx%d len=%d", g.GID, ok, w, h, len(mask))
			}
			diff := false
			for i := 0; i+2 < len(mask); i += 3 {
				if mask[i] != mask[i+1] || mask[i+1] != mask[i+2] {
					diff = true
					break
				}
			}
			if !diff {
				t.Fatal("LCD 蒙版三通道完全相同（次像素彩边缺失）")
			}
			return
		}
	}
	t.Fatal("没有可渲染字形")
}
