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

// SurroundingSelectionProvider 是可选能力：上报周边文本与方向化光标
// （cursor=焦点端，anchor=固定端），供 text-input-v3/IBus 的 anchor 语义。
type SurroundingSelectionProvider interface {
	SurroundingSelection() (text string, cursor, anchor int, ok bool)
}

// SurroundingTextDeleter 是可选能力：引擎要求删除光标周边文本
// （IBus DeleteSurroundingText 信号 / fcitx 同名信号）。
//
// offset 是相对光标的 rune 偏移（负=光标前），size 为删除长度。
type SurroundingTextDeleter interface {
	DeleteSurroundingText(offset int, size uint)
}

// SelectionSetter 是可选能力：平台设置选区/光标（TSF 组合与光标同步用）。
type SelectionSetter interface {
	SetSelection(r TextRange)
}

// CaretRefresher 是可选能力：窗口屏幕原点变化（X11 移动/缩放）后
// 重发最近一次光标位置，让候选窗跟随窗口。
type CaretRefresher interface {
	RefreshCaret()
}

// CharacterBoundsProvider 是可选能力：逐字矩形（候选跟随/触摸定位用）。
type CharacterBoundsProvider interface {
	CharacterBounds(r TextRange) (rect geom.Rect, ok bool)
}

// SelectionProvider 是可选能力：只读选区/组合区间。
// 大文档下平台适配层取选区不应物化全文（Value().Text 是 O(n)）。
type SelectionProvider interface {
	SelectionState() (selection, composing TextRange)
}

// TextWindowProvider 是可选能力：按 rune 区间取文本。
// 供平台适配层做大文档窗口读取/组合串提交（避免一次性物化全文）。
type TextWindowProvider interface {
	RuneLen() int32
	SliceRunes(start, end int32) string
}

// ACPTextProvider 是可选能力：ACP（UTF-16 码元）窗口读取与换算。
//
// TSF 的 ITextStoreACP 全部以 ACP（UTF-16 码元偏移）交互；1300 万字符级
// 文档在每次 GetText/SetSelection 上物化全文会直接卡死 UI 线程。实现方
// 应维护行级 ACP 索引，按需扫描单行完成换算。
type ACPTextProvider interface {
	ACPLen() int32
	SliceACP(start, end int32) string
	ACPOfRune(runeIndex int32) int32
	RuneOfACP(acp int32) int32
}

// EditChange 是一次应用侧文本变更（rune 偏移 + UTF-16 单位数）。
// 平台适配层（TSF）据此推送 ITextStoreACPSink::OnTextChange，保持
// 输入法内部文本流与真实文本一致（缺失会导致组合在首个请求后卡死）。
type EditChange struct {
	Start, OldEnd, NewEnd int32 // rune 区间（OldEnd 可超新文长度）
	OldUnits, NewUnits    int32 // 被删/插入内容的 UTF-16 码元数
}

// ReadOnlyState 可选能力：只读状态（TSF GetStatus 静态标志，TIP 不应写入组合）。
type ReadOnlyState interface {
	ReadOnly() bool
}

// PointToACPProvider 是可选能力：客户区 DIP 坐标 → rune 偏移
// （ITextStoreACP::GetACPFromPoint 的真实映射；点击定位/组合内重定位用）。
type PointToACPProvider interface {
	PointToACP(x, y float32) (runeIndex int32, ok bool)
}

// EditListenerProvider 是可选能力：应用侧编辑/选区变化通知。
// fn 的 ch 为 nil 表示仅选区变化。
type EditListenerProvider interface {
	SetEditListener(fn func(ch *EditChange, selStart, selEnd int32))
}
