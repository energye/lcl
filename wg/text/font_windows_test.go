//go:build windows

package text

import "testing"

// TestDefaultFontResolvesCJK 断言默认 UI 字体在 Windows 上能解析中文字形
// （平台输入缺省时用内置 "Microsoft YaHei UI"）。
func TestDefaultFontResolvesCJK(t *testing.T) {
	f := DefaultFont(14)
	l := LayoutText("中A文b", f, Options{})
	if len(l.Lines) != 1 || len(l.Lines[0].Glyphs) == 0 {
		t.Fatalf("默认字体没有产出字形: %+v", l.Lines)
	}
	for i, g := range l.Lines[0].Glyphs {
		if g.Face == nil || g.GID == 0 {
			t.Fatalf("字形 %d 未解析到中文字形（face=%v gid=%d）", i, g.Face, g.GID)
		}
	}
}
