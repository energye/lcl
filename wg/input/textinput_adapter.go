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
// 绝对区间（TSF display attribute 的接线点）。
func (a TextInputClient) SetComposingRegion(r textinput.TextRange, text string, style textinput.CompositionStyle) {
	a.E.BeginPlatformEdit()
	defer a.E.EndPlatformEdit()
	if len(style.Clauses) == 0 {
		a.E.SetComposingRegion(r.Start, r.End, text)
		return
	}
	clauses := make([]CompClause, 0, len(style.Clauses))
	for _, c := range style.Clauses {
		clauses = append(clauses, CompClause{
			Range: RangeOf(r.Start+c.Range.Start, r.Start+c.Range.End),
			Kind:  compClauseKind(c.Kind),
		})
	}
	a.E.SetComposingRegionStyled(r.Start, r.End, text, clauses)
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
// 上报光标前后各至多 100 rune 的上下文（联想/重转换用）。
// 选区为相对窗口起点的区间。
func (a TextInputClient) SurroundingText() (string, textinput.TextRange, bool) {
	const around = 100
	n := a.E.Len()
	caret := a.E.FocusPosition()
	lo := caret - around
	if lo < 0 {
		lo = 0
	}
	hi := caret + around
	if hi > n {
		hi = n
	}
	sel := a.E.Selection().Clamp(n)
	s := sel.Start
	if s < lo {
		s = lo
	}
	e := sel.End
	if e > hi {
		e = hi
	}
	if e < s {
		e = s
	}
	return a.E.Slice(lo, hi), textinput.RangeOf(s-lo, e-lo), true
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
