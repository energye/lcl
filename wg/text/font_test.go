package text

import (
	"math"
	"sync"
	"testing"
)

var testFontOnce sync.Once
var testFontErr error

// testFont 返回一份确定性测试字体（仓内 Roboto），避免依赖系统字体。
func testFont(t *testing.T) Font {
	t.Helper()
	testFontOnce.Do(func() {
		testFontErr = RegisterFontFile("wg-test-roboto",
			"../third_party/go-text/typesetting/font/testdata/Roboto-Regular.ttf")
	})
	if testFontErr != nil {
		t.Fatalf("注册测试字体失败: %v", testFontErr)
	}
	return DefaultFont(14).WithFamily("wg-test-roboto")
}

// TestDefaultLineHeightUsesFontMetrics 断言默认行高来自字体度量
// （ascent+descent+leading），基线 = ascent，行盒装得下字形单元。
func TestDefaultLineHeightUsesFontMetrics(t *testing.T) {
	f := DefaultFont(14)
	m := metricsOf(f)
	if m.ascent <= 0 || m.descent < 0 {
		t.Fatalf("字体度量为空: %+v", m)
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

// TestLayoutProducesShapedGlyphs 断言排版产出可回放字形，行宽与推进一致。
func TestLayoutProducesShapedGlyphs(t *testing.T) {
	f := testFont(t)
	l := LayoutText("WG Engine 排版", f, Options{})
	if len(l.Lines) != 1 {
		t.Fatalf("单行文本应排 1 行，得到 %d", len(l.Lines))
	}
	line := l.Lines[0]
	if len(line.Glyphs) == 0 {
		t.Fatal("没有产出字形")
	}
	var sum float32
	for i, g := range line.Glyphs {
		if g.Face == nil {
			t.Fatalf("字形 %d 没有物理字体", i)
		}
		if g.GID == 0 {
			t.Logf("字形 %d GID=0（可能缺字形）", i)
		}
		sum += g.Advance
	}
	if math.Abs(float64(sum-line.Width)) > 0.51 {
		t.Fatalf("字形推进和 %v 与行宽 %v 不一致", sum, line.Width)
	}
	if got := l.Size.W; math.Abs(float64(got-line.Width)) > 0.01 {
		t.Fatalf("Size.W=%v 与行宽 %v 不一致", got, line.Width)
	}
	if line.Baseline <= 0 || line.Baseline >= l.LineHeight+0.01 {
		t.Fatalf("基线 %v 不在 (0,%v] 内", line.Baseline, l.LineHeight)
	}
}

// TestLayoutWrapUsesBreakOpportunities 断言 UAX14 断行：每行不超宽，
// 且换行后仍产出字形。
func TestLayoutWrapUsesBreakOpportunities(t *testing.T) {
	f := testFont(t)
	s := "The quick brown fox jumps over the lazy dog"
	l := LayoutText(s, f, Options{MaxWidth: 100})
	if len(l.Lines) < 2 {
		t.Fatalf("应换行，实际 %d 行", len(l.Lines))
	}
	for i, line := range l.Lines {
		if line.Width > 100.01 {
			t.Fatalf("第 %d 行宽 %v 超过上限", i, line.Width)
		}
		if len(line.Glyphs) == 0 && line.Text != "" {
			t.Fatalf("第 %d 行没有字形: %q", i, line.Text)
		}
	}
}

// TestLayoutMaxLinesTruncates 断言行数上限。
func TestLayoutMaxLinesTruncates(t *testing.T) {
	f := testFont(t)
	l := LayoutText("one two three four five six seven", f, Options{MaxWidth: 80, MaxLines: 2})
	if len(l.Lines) != 2 || !l.Truncated {
		t.Fatalf("期望 2 行且 Truncated，得到 %d 行 truncated=%v", len(l.Lines), l.Truncated)
	}
}

// TestLayoutCacheReuse 断言相同输入复用同一 Layout，选项变化产生新结果。
func TestLayoutCacheReuse(t *testing.T) {
	f := testFont(t)
	a := LayoutText("cache key text", f, Options{})
	b := LayoutText("cache key text", f, Options{})
	if a != b {
		t.Fatal("相同输入应命中 Layout 缓存")
	}
	c := LayoutText("cache key text", f, Options{LineHeight: 1.5})
	if c == a {
		t.Fatal("不同选项不应复用同一 Layout")
	}
}

// TestMeasureMatchesLayout 断言 Measure 与布局宽度一致。
func TestMeasureMatchesLayout(t *testing.T) {
	f := testFont(t)
	s := "Measure vs Layout"
	if got, want := Measure(s, f).W, LayoutText(s, f, Options{}).Lines[0].Width; math.Abs(float64(got-want)) > 0.01 {
		t.Fatalf("Measure=%v 布局宽=%v", got, want)
	}
	if Measure("", f).W != 0 {
		t.Fatal("空串宽度应为 0")
	}
}

// TestEmptyText 断言空文本产生一行空行，基线 = ascent。
func TestEmptyText(t *testing.T) {
	f := testFont(t)
	l := LayoutText("", f, Options{})
	if len(l.Lines) != 1 || l.Lines[0].Text != "" {
		t.Fatalf("空文本应产生一行空行，得到 %+v", l.Lines)
	}
	if math.Abs(float64(l.Lines[0].Baseline-ascentOf(f))) > 0.01 {
		t.Fatalf("空行基线 %v，期望 ascent %v", l.Lines[0].Baseline, ascentOf(f))
	}
	multi := LayoutText("a\n\nb", f, Options{})
	if len(multi.Lines) != 3 {
		t.Fatalf("显式换行应保留空段，得到 %d 行", len(multi.Lines))
	}
}

// TestShapingDeterministic 断言清理缓存后重复整形结果一致。
func TestShapingDeterministic(t *testing.T) {
	f := testFont(t)
	first := LayoutText("deterministic 123", f, Options{})
	gids := make([]uint32, len(first.Lines[0].Glyphs))
	for i, g := range first.Lines[0].Glyphs {
		gids[i] = g.GID
	}
	ClearMeasureCache()
	second := LayoutText("deterministic 123", f, Options{})
	if len(second.Lines[0].Glyphs) != len(gids) {
		t.Fatalf("字形数变化: %d → %d", len(gids), len(second.Lines[0].Glyphs))
	}
	for i, g := range second.Lines[0].Glyphs {
		if g.GID != gids[i] {
			t.Fatalf("字形 %d GID 变化: %d → %d", i, gids[i], g.GID)
		}
	}
}

// TestGlyphCluster 断言字形携带行内 rune 簇位（选区/下划线换算用）。
func TestGlyphCluster(t *testing.T) {
	lay := LayoutText("你ab", DefaultFont(14), Options{})
	if lay.Empty() {
		t.Fatal("无排版结果")
	}
	gl := lay.Lines[0].Glyphs
	if len(gl) != 3 {
		t.Fatalf("字形数 %d", len(gl))
	}
	for i, want := range []int32{0, 1, 2} {
		if gl[i].Cluster != want {
			t.Fatalf("glyph[%d].Cluster=%d want %d", i, gl[i].Cluster, want)
		}
	}
}

// TestWrapTrailingSpaceHangs 行尾空格可悬挂/裁剪：断点按去尾空白宽度判定，
// 不允许因空格超宽把单词硬拆（FloatButton 32px 描述 "HELP INFO" 两行）。
func TestWrapTrailingSpaceHangs(t *testing.T) {
	f := testFont(t)
	full := Measure("HELP INFO", f)
	helpW := Measure("HELP", f).W
	maxW := helpW + 0.5
	if maxW >= full.W {
		t.Fatalf("测试字体 HELP 宽 %v 与全串宽 %v 不足以构造场景", helpW, full.W)
	}
	l := LayoutText("HELP INFO", f, Options{MaxWidth: maxW, LineHeight: 16.0 / 12.0})
	if len(l.Lines) != 2 || l.Lines[0].Text != "HELP" || l.Lines[1].Text != "INFO" {
		texts := make([]string, len(l.Lines))
		for i := range l.Lines {
			texts[i] = l.Lines[i].Text
		}
		t.Fatalf("断行 = %v，期望 [HELP INFO]", texts)
	}
}
