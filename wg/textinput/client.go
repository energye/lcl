package textinput

import "github.com/energye/lcl/wg/geom"

// Client 由任何具备编辑语义的渲染组件实现。
//
// 简单控件只实现本接口即可（无 IME 附加能力）；能力按可选接口探测。
// 所有方法都在 UI 线程调用，偏移单位一律 rune。
type Client interface {
	// Value 返回当前编辑状态（文本/选区/组合区间）。
	Value() EditValue
	// InsertText 插入文本（替换选区）；组合期间先落定组合串。
	InsertText(s string)
	// DeleteBackward 删除光标前一个字符（或选区）。
	DeleteBackward()
	// DeleteForward 删除光标后一个字符（或选区）。
	DeleteForward()
	// SetComposingRegion 用 text 替换 [r.Start,r.End)；调用后
	// Value().Composing == RangeOf(r.Start, r.Start+runeLen(text))。
	SetComposingRegion(r TextRange, text string, style CompositionStyle)
	// CommitComposing 用 result 替换当前组合区间并落定（IME 上屏）。
	CommitComposing(result string)
	// CancelComposing 删除组合区间（Esc/IME 取消）。
	CancelComposing()
	// PerformAction 处理语义动作。
	PerformAction(a Action)
	// CursorRect 返回光标矩形（DIP，控件局部坐标），供候选窗定位。
	//
	// 预留能力：桌面 Windows 后端当前不读取——候选定位走容器锚点管线
	// （BuildContext.TextInput.SetCaret → Session.SetCaret）。逐字矩形与
	// 移动端候选定位接入时启用。
	CursorRect() geom.Rect
}

// SurroundingTextProvider 是可选能力：上报光标前后文本（联想/替换用）。
type SurroundingTextProvider interface {
	SurroundingText() (text string, selection TextRange, ok bool)
}

// SelectionSetter 是可选能力：平台设置选区/光标（TSF 组合与光标同步用）。
type SelectionSetter interface {
	SetSelection(r TextRange)
}

// CharacterBoundsProvider 是可选能力：逐字矩形（候选跟随/触摸定位用）。
type CharacterBoundsProvider interface {
	CharacterBounds(r TextRange) (rect geom.Rect, ok bool)
}
