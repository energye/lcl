package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

func recordTextNode(t *testing.T, spec TextSpec) *render.DisplayList {
	t.Helper()
	dl := render.NewDisplayList(16)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, 300, 60), true)
	Text(spec).Record(rec)
	return dl
}

// TestTextSelectionAndComposingPaint 断言 recordText 录制选区高亮（文字前）
// 与组合下划线（文字后），且区间空时不产生任何填充指令。
func TestTextSelectionAndComposingPaint(t *testing.T) {
	const src = "ab你好"
	lay := text.LayoutText(src, text.DefaultFont(14), text.Options{})
	selColor := geom.RGBA(10, 20, 30).WithAlpha(0x40)
	spec := TextSpec{
		Src: src, Layout: lay,
		Color:    geom.RGBA(0, 0, 0),
		SelStart: 1, SelEnd: 4,
		SelectionColor: selColor,
		ComposingStart: 0, ComposingEnd: 1,
	}
	dl := recordTextNode(t, spec)

	var selCount, underCount, textCount int
	var selRect, underRect geom.Rect
	textIdx, selIdx := -1, -1
	for i, cmd := range dl.Commands() {
		switch cmd.Op {
		case render.OpFillRect:
			p := dl.Paint(cmd.Paint)
			if p == nil {
				continue
			}
			if p.Color == selColor {
				selCount++
				selRect = cmd.Rect
				selIdx = i
			} else if p.Color == spec.Color {
				underCount++
				underRect = cmd.Rect
			}
		case render.OpDrawText:
			textCount++
			textIdx = i
		}
	}
	if textCount != 1 {
		t.Fatalf("文字指令 %d", textCount)
	}
	if selCount != 1 || underCount != 1 {
		t.Fatalf("选区=%d 下划线=%d", selCount, underCount)
	}
	if !(selIdx >= 0 && selIdx < textIdx) {
		t.Fatalf("选区应在文字之前: sel=%d text=%d", selIdx, textIdx)
	}
	if selRect.W() <= 0 || selRect.H() <= 0 || underRect.W() <= 0 || underRect.H() <= 0 {
		t.Fatalf("矩形非法 sel=%v under=%v", selRect, underRect)
	}
	if underRect.Min.Y <= selRect.Min.Y {
		t.Fatalf("下划线应低于选区顶: sel=%v under=%v", selRect, underRect)
	}

	// 空区间：不产生填充。
	empty := spec
	empty.SelStart, empty.SelEnd = 2, 2
	empty.ComposingStart, empty.ComposingEnd = 0, 0
	for _, cmd := range recordTextNode(t, empty).Commands() {
		if cmd.Op == render.OpFillRect {
			t.Fatalf("空区间不应有填充: %v", cmd.Rect)
		}
	}
}
