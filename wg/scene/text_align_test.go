package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

func recordAlignedText(t *testing.T, src string, align text.Align, boxW float32) render.Command {
	t.Helper()
	f := text.DefaultFont(14)
	lay := text.LayoutText(src, f, text.Options{Align: align, LineHeight: 22.0 / 14.0})
	n := Text(TextSpec{Src: src, Layout: lay, LayoutFont: f, Color: geom.RGBA(0, 0, 0)})
	n.Layout(LooseConstraints(geom.Sz(boxW, 60)))
	dl := render.NewDisplayList(8)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, boxW, 60), true)
	n.Record(rec)
	for _, cmd := range dl.Commands() {
		if cmd.Op == render.OpDrawText {
			return cmd
		}
	}
	t.Fatalf("未录制文字指令")
	return render.Command{}
}

func TestTextAlignWithinNodeWidth(t *testing.T) {
	// 节点宽 = 排版目标宽（200），Layout.Size.W = 自然行宽。
	// 居中：文字包围盒中心 = 节点中心 100；右对齐：右缘 = 200。
	c := recordAlignedText(t, "hi", text.AlignCenter, 200)
	if mid := (c.Rect.Min.X + c.Rect.Max.X) / 2; mid < 99.5 || mid > 100.5 {
		t.Fatalf("居中文字中心 x=%.2f，应 100（rect=%v）", mid, c.Rect)
	}
	e := recordAlignedText(t, "hi", text.AlignEnd, 200)
	if d := absf(e.Rect.Max.X - 200); d > 0.5 {
		t.Fatalf("右对齐文字右缘 = %.2f，应 200（rect=%v）", e.Rect.Max.X, e.Rect)
	}
	s := recordAlignedText(t, "hi", text.AlignStart, 200)
	if s.Rect.Min.X > 0.5 {
		t.Fatalf("左对齐文字左缘 = %.2f，应 0", s.Rect.Min.X)
	}
}

func TestTextAlignMultilineCenteredInBox(t *testing.T) {
	src := "abcdefghij klmnopqrst uvwxyz"
	c := recordAlignedText(t, src, text.AlignCenter, 80)
	// 多行换行后仍按节点盒 80 居中（Layout.Size.W=最长行宽 ≤80）。
	if mid := (c.Rect.Min.X + c.Rect.Max.X) / 2; mid < 39.5 || mid > 40.5 {
		t.Fatalf("多行居中块中心 x=%.2f，应 40（rect=%v）", mid, c.Rect)
	}
	if c.Rect.W() > 80.01 {
		t.Fatalf("多行文字宽 %.2f 超过节点宽 80", c.Rect.W())
	}
}
