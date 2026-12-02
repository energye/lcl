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
func (a TextInputClient) InsertText(s string) { a.E.InsertText(s) }

// DeleteBackward 实现 textinput.Client。
func (a TextInputClient) DeleteBackward() { a.E.DeleteBackward() }

// DeleteForward 实现 textinput.Client。
func (a TextInputClient) DeleteForward() { a.E.DeleteForward() }

// SetComposingRegion 实现 textinput.Client（样式暂由引擎统一绘制下划线）。
func (a TextInputClient) SetComposingRegion(r textinput.TextRange, text string, _ textinput.CompositionStyle) {
	a.E.SetComposingRegion(r.Start, r.End, text)
}

// CommitComposing 实现 textinput.Client。
func (a TextInputClient) CommitComposing(result string) {
	if a.E.Value().Composing.IsEmpty() {
		a.E.InsertText(result)
		return
	}
	a.E.CommitComposingWith(result)
}

// CancelComposing 实现 textinput.Client。
func (a TextInputClient) CancelComposing() { a.E.CancelComposing() }

// PerformAction 实现 textinput.Client。
func (a TextInputClient) PerformAction(act textinput.Action) {
	a.E.PerformAction(textinputAction(act))
}

// SetSelection 实现 textinput.SelectionSetter（可选能力）。
func (a TextInputClient) SetSelection(r textinput.TextRange) {
	a.E.SetSelection(RangeOf(r.Start, r.End))
}

// CursorRect 实现 textinput.Client。
func (a TextInputClient) CursorRect() geom.Rect {
	if a.E.CursorRect == nil {
		return geom.ZeroRect
	}
	return a.E.CursorRect(a.E.Value())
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
