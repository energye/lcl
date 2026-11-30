package text

import (
	"math"
	"testing"
)

// TestPaintHeightCoversGlyphCell 断言绘制高度始终覆盖末行字形单元
// （基线 + descent）：显式压缩行距时字形单元高于行盒，绘制矩形必须
// 延伸到降部，不能用行盒裁剪墨迹。
func TestPaintHeightCoversGlyphCell(t *testing.T) {
	f := DefaultFont(14)
	for _, mul := range []float32{0, 0.8, 1.0, 1.2, 1.5, 2.0} {
		l := LayoutText("Ag\npy", f, Options{LineHeight: mul})
		cellBottom := float32(len(l.Lines)-1)*l.LineHeight + ascentOf(f) + descentOf(f)
		want := cellBottom
		if l.Size.H > want {
			want = l.Size.H
		}
		if math.Abs(float64(l.PaintHeight()-want)) > 0.01 {
			t.Fatalf("LineHeight=%v PaintHeight=%v，期望 %v（Size.H=%v cellBottom=%v）",
				mul, l.PaintHeight(), want, l.Size.H, cellBottom)
		}
		if l.PaintHeight() < l.Size.H {
			t.Fatalf("LineHeight=%v PaintHeight=%v 小于行盒 %v", mul, l.PaintHeight(), l.Size.H)
		}
	}
}

// TestPaintHeightEmpty 空排版没有绘制高度。
func TestPaintHeightEmpty(t *testing.T) {
	var l *Layout
	if l.PaintHeight() != 0 {
		t.Fatalf("nil Layout PaintHeight = %v", l.PaintHeight())
	}
	if (&Layout{}).PaintHeight() != 0 {
		t.Fatal("无行 Layout PaintHeight 应为 0")
	}
}
