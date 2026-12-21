package text

// isEmojiBase 判断 rune 是否为 emoji 基字符（Unicode Emoji 常见区间）。
//
// Noto Color Emoji 的 hmtx advance=0（位图自带尺寸），layout-only 字体又
// 不解析 CBDT 表；按成熟引擎（Chrome/GTK）语义，emoji 占 1em，否则相邻
// 字形/候选项会重叠。
func isEmojiBase(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF: // 表情/交通/补充符号/扩展
		return true
	case r >= 0x1F1E6 && r <= 0x1F1FF: // 区域旗帜
		return true
	case r >= 0x2600 && r <= 0x27BF: // 杂项符号/装饰符号
		return true
	case r >= 0x2B00 && r <= 0x2BFF: // 杂项符号箭头
		return true
	case r >= 0x2300 && r <= 0x23FF: // 杂项技术符号（⌚⏰等）
		return true
	case r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139 ||
		r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	}
	return false
}

// RunAdvances 返回 rs 每个 rune 的步进宽度（DIP）。
//
// 按回退解析的物理字体取 nominal glyph 的水平 advance（设计单位 ÷ upem ×
// 字号），不做 kerning/合字/变形。这是水平滚动坐标系（滚动条量程、窗口
// 起点、命中换算）的廉价度量：与 Scintilla 的逐字 advance 模型同语义
// （每 rune O(1)，4500 字 ≈ 微秒级）；窗口内文字排版仍走 shaping 精确
// 定位，插入符/选区在窗口内以 shaping 字形 X 对齐。
//
// 解析不到字体的 rune 宽度记为 0。
func RunAdvances(rs []rune, f Font) []float32 {
	if len(rs) == 0 {
		return nil
	}
	id := f.faceID()
	out := make([]float32, len(rs))
	engine.mu.Lock()
	defer engine.mu.Unlock()
	for i, r := range rs {
		face := engine.faceForLocked(id, r)
		if face == nil {
			continue
		}
		gid, ok := face.NominalGlyph(r)
		if !ok {
			continue
		}
		upem := float32(face.Upem())
		if upem <= 0 {
			continue
		}
		out[i] = face.HorizontalAdvance(gid) / upem * f.Size
		if out[i] == 0 && isEmojiBase(r) {
			out[i] = f.Size
		}
	}
	return out
}
