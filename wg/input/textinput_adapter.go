package input

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// TextInputClient 把 TextEditor 适配成 textinput.Client（R1 迁移胶水）。
//
// 语义保持与引擎现状一致：组合串替换、提交用结果串顶掉预编辑、
// 取消删除组合区间；动作枚举显式转换，避免依赖数值巧合。
type TextInputClient struct {
	E *TextEditor
}

// TextInputClientOf 返回适配器（nil 编辑模型返回 nil）。
func TextInputClientOf(e *TextEditor) textinput.Client {
	if e == nil {
		return nil
	}
	return TextInputClient{E: e}
}

// Value 实现 textinput.Client。
func (a TextInputClient) Value() textinput.EditValue {
	v := a.E.Value()
	return textinput.EditValue{
		Text:      v.Text,
		Selection: textinput.RangeOf(v.Selection.Start, v.Selection.End),
		Composing: textinput.RangeOf(v.Composing.Start, v.Composing.End),
	}
}

// InsertText 实现 textinput.Client。
func (a TextInputClient) InsertText(s string) {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	a.E.InsertText(s)
}

// DeleteBackward 实现 textinput.Client。
func (a TextInputClient) DeleteBackward() {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	a.E.DeleteBackward()
}

// DeleteForward 实现 textinput.Client。
func (a TextInputClient) DeleteForward() {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	a.E.DeleteForward()
}

// SetComposingRegion 实现 textinput.Client：组合分段样式映射为编辑器
// 绝对区间（TSF display attribute 的接线点），并按 style.Cursor 落位
// 组合串内部光标。
func (a TextInputClient) SetComposingRegion(r textinput.TextRange, text string, style textinput.CompositionStyle) {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	if len(style.Clauses) == 0 {
		a.E.SetComposingRegion(r.Start, r.End, text)
	} else {
		clauses := make([]CompClause, 0, len(style.Clauses))
		for _, c := range style.Clauses {
			clauses = append(clauses, CompClause{
				Range: RangeOf(r.Start+c.Range.Start, r.Start+c.Range.End),
				Kind:  compClauseKind(c.Kind),
			})
		}
		a.E.SetComposingRegionStyled(r.Start, r.End, text, clauses)
	}
	if style.Cursor >= 0 {
		a.E.SetComposingCursor(r.Start + int32(style.Cursor))
	}
}

// DeleteSurroundingText 实现 textinput.SurroundingTextDeleter。
//
// offset 是相对光标的 rune 偏移、size 为删除长度（IBus/fcitx 同义）。
func (a TextInputClient) DeleteSurroundingText(offset int, size uint) {
	if size == 0 {
		return
	}
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	caret := a.E.Value().Selection.End
	start := caret + int32(offset)
	a.E.DeleteRange(RangeOf(start, start+int32(size)))
}

func compClauseKind(k textinput.ClauseKind) CompClauseKind {
	switch k {
	case textinput.ClauseConverted:
		return CompClauseConverted
	case textinput.ClauseTarget:
		return CompClauseTarget
	default:
		return CompClauseInput
	}
}

// CommitComposing 实现 textinput.Client。
func (a TextInputClient) CommitComposing(result string) {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	if a.E.Value().Composing.IsEmpty() {
		a.E.InsertText(result)
		return
	}
	a.E.CommitComposingWith(result)
}

// CancelComposing 实现 textinput.Client。
func (a TextInputClient) CancelComposing() {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	a.E.CancelComposing()
}

// PerformAction 实现 textinput.Client。
func (a TextInputClient) PerformAction(act textinput.Action) {
	a.E.PerformAction(textinputAction(act))
}

// SetSelection 实现 textinput.SelectionSetter（可选能力）。
func (a TextInputClient) SetSelection(r textinput.TextRange) {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	a.E.SetSelection(RangeOf(r.Start, r.End))
}

// CursorRect 实现 textinput.Client。
func (a TextInputClient) CursorRect() geom.Rect {
	if a.E.CursorRect == nil {
		return geom.ZeroRect
	}
	return a.E.CursorRect(a.E.Value())
}

// PointToACP 实现 textinput.PointToACPProvider。
func (a TextInputClient) PointToACP(x, y float32) (int32, bool) {
	if a.E.HitTestACP == nil {
		return 0, false
	}
	return a.E.HitTestACP(geom.Pt(x, y))
}

// SurroundingText 实现 textinput.SurroundingTextProvider（可选能力）：
// 上报光标前后至多 ~100 rune 的已提交上下文（联想/重转换用）。
// 组合串不进入周边文本（preedit 属输入法内部，成熟客户端同语义）；
// 组合期光标收敛到组合起点。选区为相对窗口起点的区间。
func (a TextInputClient) SurroundingText() (string, textinput.TextRange, bool) {
	text, cursor, anchor, ok := a.surroundingWindow()
	if !ok {
		return "", textinput.TextRange{}, false
	}
	if cursor > anchor {
		cursor, anchor = anchor, cursor
	}
	return text, textinput.RangeOf(cursor, anchor), true
}

// SurroundingSelection 上报方向化光标（cursor=焦点端，anchor=固定端）。
func (a TextInputClient) SurroundingSelection() (string, int, int, bool) {
	text, cursor, anchor, ok := a.surroundingWindow()
	return text, int(cursor), int(anchor), ok
}

// surroundingWindow 生成周边文本窗口与窗口内 cursor/anchor（rune）。
func (a TextInputClient) surroundingWindow() (string, int32, int32, bool) {
	const around = 100
	n := a.E.Len()
	comp := a.E.Composing()
	caret := a.E.FocusPosition()
	if !comp.IsEmpty() && caret > comp.Start {
		caret = comp.Start
	}
	leftStart := caret - around
	if leftStart < 0 {
		leftStart = 0
	}
	left := a.E.Slice(leftStart, caret)
	rightStart := caret
	if !comp.IsEmpty() {
		rightStart = comp.End
	}
	rightEnd := rightStart + around
	if rightEnd > n {
		rightEnd = n
	}
	right := ""
	if rightEnd > rightStart {
		right = a.E.Slice(rightStart, rightEnd)
	}
	text := left + right
	leftLen := int32(len([]rune(left)))
	// 原坐标 → 去组合窗口坐标。
	mapPos := func(pos int32) int32 {
		if pos <= caret {
			p := pos - leftStart
			if p < 0 {
				p = 0
			}
			return p
		}
		if !comp.IsEmpty() && pos > comp.Start && pos < comp.End {
			pos = comp.Start
			if pos <= caret {
				return leftLen
			}
		}
		if !comp.IsEmpty() && pos >= comp.End {
			return leftLen + (pos - comp.End)
		}
		return leftLen + (pos - caret)
	}
	total := leftLen + int32(len([]rune(right)))
	clamp := func(v int32) int32 {
		if v < 0 {
			return 0
		}
		if v > total {
			return total
		}
		return v
	}
	cursorPos, anchorPos := a.E.FocusPosition(), a.E.Anchor()
	sel := a.E.Selection().Clamp(n)
	if !sel.IsEmpty() && cursorPos == anchorPos {
		// 程序设值/SetValue 不保留方向（anchor=focus=End）：按 End 为
		// 光标、Start 为固定端，兼容旧 SurroundingText 语义。
		cursorPos, anchorPos = sel.End, sel.Start
	}
	cursor := clamp(mapPos(cursorPos))
	anchor := clamp(mapPos(anchorPos))
	return text, cursor, anchor, true
}

func textinputAction(a textinput.Action) Action {
	switch a {
	case textinput.ActionDone:
		return ActionDone
	case textinput.ActionNext:
		return ActionNext
	case textinput.ActionSearch:
		return ActionSearch
	case textinput.ActionGo:
		return ActionGo
	case textinput.ActionNewline:
		return ActionNewline
	default:
		return ActionNone
	}
}

// SelectionState 实现 textinput.SelectionProvider（只读选区/组合，
// 大文档不物化全文）。
func (a TextInputClient) SelectionState() (textinput.TextRange, textinput.TextRange) {
	sel, comp := a.E.Selection(), a.E.Composing()
	return textinput.RangeOf(sel.Start, sel.End), textinput.RangeOf(comp.Start, comp.End)
}

// RuneLen 实现 textinput.TextWindowProvider。
func (a TextInputClient) RuneLen() int32 { return a.E.Len() }

// SliceRunes 实现 textinput.TextWindowProvider。
func (a TextInputClient) SliceRunes(start, end int32) string { return a.E.SliceRunes(start, end) }

// ACPLen 实现 textinput.ACPTextProvider。
func (a TextInputClient) ACPLen() int32 { return a.E.ACPLen() }

// SliceACP 实现 textinput.ACPTextProvider。
func (a TextInputClient) SliceACP(start, end int32) string { return a.E.SliceACP(start, end) }

// ACPOfRune 实现 textinput.ACPTextProvider。
func (a TextInputClient) ACPOfRune(r int32) int32 { return a.E.ACPOfRune(r) }

// RuneOfACP 实现 textinput.ACPTextProvider。
func (a TextInputClient) RuneOfACP(acp int32) int32 { return a.E.RuneOfACP(acp) }

// ReadOnly 实现 textinput.ReadOnlyState。
func (a TextInputClient) ReadOnly() bool { return a.E.ReadOnly }

var (
	_ textinput.ReadOnlyState      = TextInputClient{}
	_ textinput.PointToACPProvider = TextInputClient{}
	_ textinput.SelectionProvider  = TextInputClient{}
	_ textinput.TextWindowProvider = TextInputClient{}
	_ textinput.ACPTextProvider    = TextInputClient{}
)

// SetEditListener 实现 textinput.EditListenerProvider。
func (a TextInputClient) SetEditListener(fn func(*textinput.EditChange, int32, int32)) {
	if fn == nil {
		a.E.SetEditListener(nil)
		return
	}
	a.E.SetEditListener(func(ch *EditChange, ss, se int32) {
		if ch == nil {
			fn(nil, ss, se)
			return
		}
		fn(&textinput.EditChange{Start: ch.Start, OldEnd: ch.OldEnd, NewEnd: ch.NewEnd,
			OldUnits: ch.OldUnits, NewUnits: ch.NewUnits}, ss, se)
	})
}

var _ textinput.EditListenerProvider = TextInputClient{}
