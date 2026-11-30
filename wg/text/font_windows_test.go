//go:build windows

package text

import (
	"math"
	"testing"
)

// TestDefaultLineHeightUsesFontMetrics 断言默认行高来自平台字体度量
// （ascent+descent+leading），而不是固定倍数——行盒必须装下整个字形
// 单元，否则 GDI 按行盒裁剪时会把降部切掉。
func TestDefaultLineHeightUsesFontMetrics(t *testing.T) {
	f := DefaultFont(14)
	m := metricsOf(f)
	if m.ascent <= 0 || m.descent <= 0 {
		t.Fatalf("GDI 字体度量为空: %+v", m)
	}
	l := LayoutText("国Ag", f, Options{})
	if want := m.ascent + m.descent + m.leading; math.Abs(float64(l.LineHeight-want)) > 0.01 {
		t.Fatalf("默认行高 %v，期望字体度量 %v", l.LineHeight, want)
	}
	if math.Abs(float64(l.Lines[0].Baseline-m.ascent)) > 0.01 {
		t.Fatalf("基线 %v，期望 ascent %v", l.Lines[0].Baseline, m.ascent)
	}
	if l.Size.H < m.ascent+m.descent-0.01 {
		t.Fatalf("行盒高 %v 装不下字形单元 %v", l.Size.H, m.ascent+m.descent)
	}
}
