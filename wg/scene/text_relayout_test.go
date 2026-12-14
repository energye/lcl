package scene

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/text"
)

// 受限宽触发重排时必须保留显式行高倍数（Divider 标题真窗 25.14→20 根因）：
// Options 不存倍数，desiredText 用初次 Layout 的 LineHeight/字号反推。
func TestTextRelayoutKeepsLineHeight(t *testing.T) {
	f := text.DefaultFont(14)
	lay := text.LayoutText("测试文本", f, text.Options{LineHeight: 22.0 / 14.0})
	n := Text(TextSpec{Src: "测试文本", Layout: lay, LayoutFont: f})
	if math.Abs(float64(lay.Size.H-22)) > 0.01 {
		t.Fatalf("初次排版高 = %v，应 22", lay.Size.H)
	}
	// 有界宽 + LayoutW=0 → 触发 desiredText 重排。
	n.Layout(NewConstraints(0, 100, 0, 100))
	if got := n.Size().H; math.Abs(float64(got-22)) > 0.01 {
		t.Fatalf("重排后高 = %v，应保留 22（行高倍数不丢失）", got)
	}
}

// 默认行高文本重排后高度不变（回归护栏：反推倍数与字体默认一致）。
func TestTextRelayoutDefaultLineHeightStable(t *testing.T) {
	f := text.DefaultFont(14)
	lay := text.LayoutText("默认行高", f, text.Options{})
	n := Text(TextSpec{Src: "默认行高", Layout: lay, LayoutFont: f})
	want := lay.Size.H
	n.Layout(NewConstraints(0, 100, 0, 100))
	if got := n.Size().H; math.Abs(float64(got-want)) > 0.01 {
		t.Fatalf("默认行高重排后高 = %v，应保持 %v", got, want)
	}
}
