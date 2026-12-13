package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

// TestAutoCompleteDropdownTextLCD 下拉面板（白底+圆角+模糊阴影，离屏
// 滤镜层）内的列表文字必须走 LCD 子像素 AA（Chromium contents_opaque：
// 文字落在面板底 alpha=255 像素上，LCD 与灰度路径预乘合成逐像素等价）。
// 用户反馈：下拉列表文字发虚、有锯齿（灰度 AA）——根修回归。
func TestAutoCompleteDropdownTextLCD(t *testing.T) {
	ac := NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	page := &dpVisualPage{child: ac}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	if ac.input == nil || ac.input.node == nil {
		t.Fatal("缺少输入节点")
	}
	dpClickNode(c, ac.input.node.BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	if !ac.IsOpen() {
		t.Fatal("点击应开层")
	}
	var union geom.Rect
	found := 0
	c.Scene().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "autocomplete-item" {
			b := n.BoundsInRoot()
			if found == 0 {
				union = b
			} else {
				union = union.Union(b)
			}
			found++
		}
		return true
	})
	if found == 0 {
		t.Fatal("未找到下拉选项")
	}
	img := c.Backing()
	ink, skew := 0, 0
	for y := int(union.Min.Y); y < int(union.Max.Y); y++ {
		for x := int(union.Min.X); x < int(union.Max.X); x++ {
			r, g, b := pxRGB(img, x, y)
			m := r
			if g > m {
				m = g
			}
			if b > m {
				m = b
			}
			if m < 180 {
				ink++
				if r != g || g != b {
					skew++
				}
			}
		}
	}
	if ink < 50 {
		t.Fatalf("下拉行文字墨迹过少（ink=%d），采样区域不对", ink)
	}
	if skew == 0 {
		t.Fatal("下拉面板文字无子像素彩边（灰度 AA）——应走 LCD（contents_opaque）")
	}
}
