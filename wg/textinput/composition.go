package textinput

// CommitCompositionIfAny 在失焦/窗口失活时提交当前预编辑文本
// （Windows 编辑控件语义：焦点离开时已组合文本落定保留）。
//
// 只经可选能力读取组合串（大文档不物化全文）；提交走 Client，适配器会把
// 它标记为平台编辑——失焦后 TIP 重新聚焦时会重新读取文本，无需回环通知。
func CommitCompositionIfAny(c Client) {
	if c == nil {
		return
	}
	var comp TextRange
	if sp, ok := c.(SelectionProvider); ok {
		_, comp = sp.SelectionState()
	} else {
		comp = c.Value().Composing
	}
	if comp.IsEmpty() {
		return
	}
	var text string
	if w, ok := c.(TextWindowProvider); ok {
		text = w.SliceRunes(comp.Start, comp.End)
	} else {
		runes := []rune(c.Value().Text)
		s, e := comp.Clamp(int32(len(runes))).Start, comp.Clamp(int32(len(runes))).End
		text = string(runes[s:e])
	}
	c.CommitComposing(text)
}
