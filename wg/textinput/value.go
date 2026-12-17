package textinput

import (
	"unicode/utf16"
	"unicode/utf8"
)

// TextRange 是文本区间（rune 偏移，Start ≤ End）。
type TextRange struct {
	Start int32
	End   int32
}

// RangeAt 返回光标区间。
func RangeAt(i int32) TextRange { return TextRange{Start: i, End: i} }

// RangeOf 返回 [start,end) 区间（自动纠正顺序）。
func RangeOf(start, end int32) TextRange {
	if start > end {
		start, end = end, start
	}
	return TextRange{Start: start, End: end}
}

// Len 返回区间长度。
func (r TextRange) Len() int32 {
	if r.End <= r.Start {
		return 0
	}
	return r.End - r.Start
}

// IsEmpty 表示光标（非选区）。
func (r TextRange) IsEmpty() bool { return r.End <= r.Start }

// Valid 判定区间是否落在长度 n 的文本内。
func (r TextRange) Valid(n int32) bool {
	return r.Start >= 0 && r.Start <= r.End && r.End <= n
}

// Clamp 把区间夹到 [0,n]。
func (r TextRange) Clamp(n int32) TextRange {
	s, e := r.Start, r.End
	if s < 0 {
		s = 0
	}
	if e < 0 {
		e = 0
	}
	if s > n {
		s = n
	}
	if e > n {
		e = n
	}
	if s > e {
		s = e
	}
	return TextRange{Start: s, End: e}
}

// EditValue 是编辑状态快照（不可变语义）。
//
// Composing 是 Text 内部的组合区间（不是另一份文本）：IME 预编辑串与
// 已确认文本共存于同一字符串，光标/选区才能用同一套偏移表达。
type EditValue struct {
	Text      string
	Selection TextRange
	Composing TextRange
}

// Len 返回文本的 rune 数。
func (v EditValue) Len() int32 { return int32(utf8.RuneCountInString(v.Text)) }

// Cursor 返回光标位置。
func (v EditValue) Cursor() int32 { return v.Selection.End }

// HasSelection 表示存在选区。
func (v EditValue) HasSelection() bool { return !v.Selection.IsEmpty() }

// ComposingText 返回组合串。
func (v EditValue) ComposingText() string {
	if v.Composing.IsEmpty() {
		return ""
	}
	r := v.Composing.Clamp(v.Len())
	return string([]rune(v.Text)[r.Start:r.End])
}

// Normalized 修好越界区间。
func (v EditValue) Normalized() EditValue {
	n := v.Len()
	v.Selection = v.Selection.Clamp(n)
	v.Composing = v.Composing.Clamp(n)
	return v
}

// UTF16Len 返回 s 的 UTF-16 码元数（平台边界换算用）。
func UTF16Len(s string) int32 { return int32(len(utf16.Encode([]rune(s)))) }

// UTF16CursorToRune 把 UTF-16 码元偏移换算成 rune 偏移（Windows IME 光标）。
// fixed 表示确实发生了换算差异（代理对存在）。
func UTF16CursorToRune(s string, u16 int32) (int32, bool) {
	if u16 <= 0 {
		return 0, false
	}
	units := UTF16Len(s)
	if u16 >= units {
		r := int32(utf8.RuneCountInString(s))
		return r, r != u16
	}
	var runes, used int32
	for _, ch := range s {
		w := int32(1)
		if ch > 0xFFFF {
			w = 2
		}
		if used+w > u16 {
			break
		}
		used += w
		runes++
	}
	return runes, runes != u16
}

// InputType 是编辑语义类型（进协议，各平台映射为 IME 能力/限制）。
type InputType uint8

const (
	// InputText 普通单行文本。
	InputText InputType = iota
	// InputPassword 密码：禁用 IME 与联想。
	InputPassword
	// InputMultiline 多行文本。
	InputMultiline
	// InputSearch 搜索框。
	InputSearch
	// InputNumber 数字输入。
	InputNumber
	// InputURL 网址输入（平台映射 URL 键盘/联想）。
	InputURL
	// InputEmail 邮箱输入（平台映射邮件键盘）。
	InputEmail
	// InputTelephone 电话输入（平台映射电话键盘）。
	InputTelephone
)

// Multiline 表示允许多行。
func (t InputType) Multiline() bool { return t == InputMultiline }

// Sensitive 表示应禁用 IME（密码）。
func (t InputType) Sensitive() bool { return t == InputPassword }

// Action 是输入法/键盘触发的语义动作。
type Action uint8

const (
	// ActionNone 无动作。
	ActionNone Action = iota
	// ActionDone 完成。
	ActionDone
	// ActionNext 下一个字段。
	ActionNext
	// ActionSearch 搜索。
	ActionSearch
	// ActionGo 前往。
	ActionGo
	// ActionNewline 换行（多行）。
	ActionNewline
)

// String 返回可读名。
func (a Action) String() string {
	switch a {
	case ActionDone:
		return "done"
	case ActionNext:
		return "next"
	case ActionSearch:
		return "search"
	case ActionGo:
		return "go"
	case ActionNewline:
		return "newline"
	default:
		return "none"
	}
}

// ClauseKind 是组合分段的显示语义（TSF display attribute 的归一化）。
type ClauseKind uint8

const (
	// ClauseInput 未转换段（细下划线）。
	ClauseInput ClauseKind = iota
	// ClauseConverted 已转换段（粗下划线）。
	ClauseConverted
	// ClauseTarget 当前目标段（双下划线）。
	ClauseTarget
)

// CompositionClause 是组合串内的一个显示分段。
//
// Range 是**相对组合区间起点**的 rune 区间；简单控件忽略即可，
// 富输入法（日语 clause/中文分段转换）用。
type CompositionClause struct {
	Range TextRange
	Kind  ClauseKind
}

// CompositionStyle 是组合串的显示样式（TSF display attribute 的归一化）。
//
// Clauses 为空时按整段默认下划线处理；非空时按分段语义绘制
// （未转换细线 / 已转换粗线 / 目标双线）。
type CompositionStyle struct {
	Underline bool
	// Cursor 是组合串内光标位置（相对串首的 rune 偏移；-1=不指定，
	// 光标落在串尾）。IBus cursor_pos / fcitx UpdateFormattedPreedit
	// 游标均映射到此。
	Cursor  int
	Clauses []CompositionClause
}

// UnderlineStyle 是默认组合样式（下划线，光标默认在串尾）。
var UnderlineStyle = CompositionStyle{Underline: true, Cursor: -1}
