package text

import "testing"

// BenchmarkLayoutText56 是排版基线：56 个 13px 中英混排标签的
// LayoutText + Measure 成本。迁移后（typesetting shaping + UAX14）用
// 同一基准对比；场景与 07-TEXT-ENGINE.md §6 一致。
func BenchmarkLayoutText56(b *testing.B) {
	const lines = 56
	f := DefaultFont(13)
	src := "商品库存管理 WG Engine 56"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := 0; j < lines; j++ {
			_ = LayoutText(src, f, Options{})
			_ = Measure(src, f)
		}
	}
}
