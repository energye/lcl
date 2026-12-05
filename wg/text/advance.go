package text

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
	}
	return out
}
