package input

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/energye/lcl/wg/geom"
)

// ── 文本输入 ────────────────────────────────────────────────────────
//
// 分工（04-UI-INTERACTION.md §B7.1）：
//   - TextEditor 是**模型**：文本、选区、组合串、撤销；
//   - 平台连接由 wg/textinput 的 Client/Method 承担（本包只提供
//     TextInputClientOf 适配）；TextEditor 不再持有平台对象。
//
// 偏移单位统一用 **rune**，不是 UTF-16 码元、也不是字节。
//
// 存储（M3）：内部走 `TextBuffer`（间隙缓冲 + 行首索引），编辑不做全量
// `[]rune(text)` 复制；`EditingValue.Text` 是**按需物化**的快照缓存——
// 大文本（万行级）逐键不承担 O(n) 转换，视口布局按行取文本（TextArea）。

// TextRange 是文本区间（rune 偏移，Start ≤ End）。
type TextRange struct {
	Start int32
	End   int32
}

// RangeAt 返回 i 处的空区间（光标）。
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

// Action 是输入法/键盘触发的语义动作。
type Action uint8

const (
	// ActionNone 无动作。
	ActionNone Action = iota
	// ActionDone 完成（单行回车、失焦）。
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

// EditingValue 是编辑状态快照（不可变语义：每次编辑产生新值）。
//
// Composing 是**Text 内部**的组合区间（不是另一份文本）：IME 组合串
// 与已确认文本共存于同一个字符串，光标与选区才能用同一套偏移表达。
// 把组合串单独存放会立刻出现"两个光标"问题（一个是文本里的，一个是组合串里的）。
type EditingValue struct {
	Text      string
	Selection TextRange
	Composing TextRange
	// ComposingClauses 是组合串内的显示分段（绝对 rune 区间，空=整段默认）。
	ComposingClauses []CompClause
}

// CompClauseKind 是组合分段显示语义（与平台 CompositionStyle 对齐）。
type CompClauseKind uint8

const (
	// CompClauseInput 未转换段（细下划线）。
	CompClauseInput CompClauseKind = iota
	// CompClauseConverted 已转换段（粗下划线）。
	CompClauseConverted
	// CompClauseTarget 当前目标段（双下划线）。
	CompClauseTarget
)

// CompClause 是组合串内的一个显示分段（绝对 rune 区间）。
type CompClause struct {
	Range TextRange
	Kind  CompClauseKind
}

// Cursor 返回光标位置。
func (v EditingValue) Cursor() int32 { return v.Selection.End }

// HasSelection 表示存在选区。
func (v EditingValue) HasSelection() bool { return !v.Selection.IsEmpty() }

// SelectedText 返回选中的文本。
func (v EditingValue) SelectedText() string {
	r := v.Selection.Clamp(int32(len([]rune(v.Text))))
	runes := []rune(v.Text)
	return string(runes[r.Start:r.End])
}

// ComposingText 返回组合串。
func (v EditingValue) ComposingText() string {
	if v.Composing.IsEmpty() {
		return ""
	}
	r := v.Composing.Clamp(int32(len([]rune(v.Text))))
	runes := []rune(v.Text)
	return string(runes[r.Start:r.End])
}

// Len 返回文本的 rune 数。
func (v EditingValue) Len() int32 { return int32(len([]rune(v.Text))) }

// normalize 修好越界区间（外部直接赋值时可能给出无效值）。
func (v EditingValue) normalize() EditingValue {
	n := v.Len()
	v.Selection = v.Selection.Clamp(n)
	v.Composing = v.Composing.Clamp(n)
	if v.Composing.Start < 0 || v.Composing.End < 0 {
		v.Composing = TextRange{}
	}
	return v
}

// EditStats 是编辑统计。
type EditStats struct {
	Inserts    int
	Deletes    int
	Commits    int
	Actions    int
	Dropped    int
	Undos      int
	Redos      int
	Selections int
	Copies     int
	Cuts       int
	Pastes     int
}

// editEntry 是一条可逆编辑（补丁式撤销：只为改动区间存前后 rune，
// 大文本不按整值快照，撤销栈内存与 O(编辑量) 成正比）。
//
// 正向（Redo）：删除 [start, start+len(delF)) 后插入 insF；
// 反向（Undo）：删除 [start, start+len(insF)) 后插入 delB。
// 普通编辑 delF==delB；IME 提交时 delF=预编辑串、delB=组合开始前被替换的内容。
type editEntry struct {
	start       int32
	delF, delB  []rune
	insF        []rune
	selF, compF TextRange
	selB, compB TextRange
}

// compSession 记录一次组合会话开始前的状态（提交时生成一条撤销项）。
type compSession struct {
	on      bool
	start   int32
	removed []rune
	sel0    TextRange
	comp0   TextRange
}

// TextEditor 是可编辑文本的模型，同时实现 TextInputClient。
//
// 为什么模型与控件分离：同一个编辑模型要服务输入框、密码框、富文本的
// 纯文本模式、以及表格内联编辑。把它写进控件里这些场景各要一份，
// 而"光标在哪、选区多大、组合串到哪"的规则必须处处一致。
type TextEditor struct {
	buf       *TextBuffer
	multiline bool
	// ReadOnly 只读：允许焦点/选择/导航/复制/全选，拒绝一切修改
	// （键入、删除、剪切、粘贴、撤销重做、IME 组合）。平台 IME 绑定由
	// 控件在只读态直接跳过（不拉起输入法）。
	ReadOnly bool
	// MaxLen > 0 限制总 rune 数（0 不限）。在模型层统一执行：应用侧插入
	// 与 IME 提交都按剩余额度截断，平台（TSF）提交长度与模型保持一致。
	MaxLen int32

	sel  TextRange
	comp TextRange
	// clauses 是组合串的分段显示样式（绝对区间，随 comp 一起清理）。
	clauses []CompClause
	// HitTestACP 由控件在 Build 时安装：客户区 DIP 点 → rune 偏移
	// （平台 GetACPFromPoint 用；未安装时适配器返回 false）。
	HitTestACP func(p geom.Point) (int32, bool)

	// editListener/待上报变更：平台适配层（TSF）据此同步 ITextStoreACPSink。
	editListener func(*EditChange, int32, int32)
	// editHooks 是控件内部订阅（行度量缓存失效等）；与平台监听并存。
	editHooks []func(*EditChange, int32, int32)
	// textChanged 标记自上轮 changed 以来是否发生过文本变更
	// （纯选区变化不触发控件内部钩子）。
	textChanged  bool
	pendingEdit  *EditChange
	platformEdit int

	// 物化缓存：Text 只在需要快照/查询时构建一次，编辑使其失效。
	cache      string
	cacheValid bool

	undo []editEntry
	redo []editEntry

	session compSession

	// anchor/focus 是"扩展选择"的两端：anchor 在普通光标移动/点击时
	// 重置，Shift+移动只动 focus；sel 恒为两者的归一化区间、
	// 光标方向由 focus 表达（方向影响后续 Shift 的行为）。
	anchor int32
	focus  int32

	// Clipboard 覆写本编辑器的剪贴板（nil 用 input.DefaultClipboard）。
	Clipboard Clipboard

	// OnChanged 在每次编辑后调用（含组合串变化）。
	OnChanged func(EditingValue)
	// onChangeLite 是低成本变更钩子（不物化全文）：大文本控件（TextArea）
	// 视口刷新走它；OnChanged 非 nil 时仍会收到完整快照。
	onChangeLite func()
	// OnAction 在语义动作发生时调用。
	OnAction func(Action)
	// CursorRect 由控件提供（控件局部 DIP）。预留能力：桌面 Windows 后端
	// 当前不读取，候选定位走容器锚点 → Session.SetCaret。
	CursorRect func(EditingValue) geom.Rect

	stats EditStats
}

// NewTextEditor 创建编辑模型。
func NewTextEditor(multiline bool) *TextEditor {
	return &TextEditor{buf: NewTextBuffer(""), multiline: multiline}
}

// Multiline 表示是否多行。
func (e *TextEditor) Multiline() bool { return e.multiline }

// Selection/Composing 返回当前选区/组合区间（不物化全文，视口刷新热路径用）。
func (e *TextEditor) Selection() TextRange { return e.sel }
func (e *TextEditor) Composing() TextRange { return e.comp }

// ComposingClauses 返回组合分段（绝对区间；空=整段默认下划线）。
func (e *TextEditor) ComposingClauses() []CompClause { return e.clauses }

// CanPaste 报告剪贴板是否有可粘贴文本（右键菜单启用态用）。
func (e *TextEditor) CanPaste() bool {
	c := e.clip()
	if c == nil {
		return false
	}
	t, ok := c.ReadText()
	return ok && t != ""
}

// Value 返回当前编辑状态（按需物化全文）。
func (e *TextEditor) Value() EditingValue {
	if !e.cacheValid {
		e.cache = e.buf.String()
		e.cacheValid = true
	}
	return EditingValue{Text: e.cache, Selection: e.sel, Composing: e.comp,
		ComposingClauses: e.clauses}
}

// Stats 返回统计。
func (e *TextEditor) Stats() EditStats { return e.stats }

// invalidate 使物化缓存失效（每次文本变化后调用）。
func (e *TextEditor) invalidate() { e.cacheValid = false; e.textChanged = true }

// SetChangeLite 设置低成本变更钩子（nil 取消；与 OnChanged 并存）。
func (e *TextEditor) SetChangeLite(fn func()) { e.onChangeLite = fn }

// changed 通知外部。
func (e *TextEditor) changed() {
	ch := e.pendingEdit
	e.pendingEdit = nil
	if e.editListener != nil && e.platformEdit == 0 {
		e.editListener(ch, e.sel.Start, e.sel.End)
	}
	// 控件内部钩子：只有文本真变更才触发（纯选区变化不失效控件缓存）；
	// 平台发起的编辑没有精确区间（ch=nil），由订阅方保守失效。
	if e.textChanged && len(e.editHooks) > 0 {
		for _, fn := range e.editHooks {
			if fn != nil {
				fn(ch, e.sel.Start, e.sel.End)
			}
		}
	}
	e.textChanged = false
	if e.onChangeLite != nil {
		e.onChangeLite()
	}
	if e.OnChanged != nil {
		e.OnChanged(e.Value())
	}
}

// EditChange 是一次应用侧文本变更（rune 偏移 + UTF-16 码元长度）。
type EditChange struct {
	Start, OldEnd, NewEnd int32
	OldUnits, NewUnits    int32
}

// clampIns 按 MaxLen 把一次插入截到剩余额度（removed 为将被替换区间）。
func (e *TextEditor) clampIns(start, end int32, ins []rune) []rune {
	if e.MaxLen <= 0 {
		return ins
	}
	allowed := e.MaxLen - (e.buf.Len() - (end - start))
	if allowed < 0 {
		allowed = 0
	}
	if int32(len(ins)) > allowed {
		ins = ins[:allowed]
	}
	return ins
}

// imeOwned 报告编辑权是否归输入法：组合进行中且本次编辑不是平台发起的。
// 这类编辑（粘贴/剪切/撤销/重做/应用侧插入/回删/截断）必须拒绝——
// 本地改文本而 TIP 仍处组合态会导致同类卡死（真实输入法实测）。
func (e *TextEditor) imeOwned() bool { return !e.comp.IsEmpty() && e.platformEdit == 0 }

// SetEditListener 安装应用侧编辑/选区监听（平台适配层用；nil 取消）。
func (e *TextEditor) SetEditListener(fn func(*EditChange, int32, int32)) {
	e.editListener = fn
}

// AddEditListener 追加编辑钩子（控件内部用，与平台监听并存）。
// 返回的取消函数把该槽位置空。
func (e *TextEditor) AddEditListener(fn func(*EditChange, int32, int32)) (off func()) {
	if fn == nil {
		return func() {}
	}
	e.editHooks = append(e.editHooks, fn)
	idx := len(e.editHooks) - 1
	return func() {
		if idx < len(e.editHooks) {
			e.editHooks[idx] = nil
		}
	}
}

// BeginPlatformEdit/EndPlatformEdit 标记"平台发起的编辑"（TIP 经
// TextStore 写入）：这类变更由适配层自己发通知，监听器不重复上报。
func (e *TextEditor) BeginPlatformEdit() { e.platformEdit++ }
func (e *TextEditor) EndPlatformEdit() {
	if e.platformEdit > 0 {
		e.platformEdit--
	}
}

func unitsOf(rs []rune) int32 {
	n := int32(0)
	for _, r := range rs {
		n += u16RuneLen(r)
	}
	return n
}

// noteEdit 记录一次文本变更（供 changed() 上报；平台编辑期忽略）。
func (e *TextEditor) noteEdit(start int32, removed, inserted []rune) {
	if e.platformEdit > 0 {
		return
	}
	e.pendingEdit = &EditChange{
		Start: start, OldEnd: start + int32(len(removed)), NewEnd: start + int32(len(inserted)),
		OldUnits: unitsOf(removed), NewUnits: unitsOf(inserted),
	}
}

func (e *TextEditor) noteEditUnits(start, oldLen, newLen, oldUnits, newUnits int32) {
	if e.platformEdit > 0 {
		return
	}
	e.pendingEdit = &EditChange{Start: start, OldEnd: start + oldLen, NewEnd: start + newLen,
		OldUnits: oldUnits, NewUnits: newUnits}
}

// pushEntry 记录撤销项并清空重做栈（标准编辑语义）。
func (e *TextEditor) pushEntry(en editEntry) {
	e.undo = append(e.undo, en)
	if len(e.undo) > 64 {
		e.undo = e.undo[1:]
	}
	e.redo = e.redo[:0]
}

// Undo 回退一次编辑（可重做）。
func (e *TextEditor) Undo() bool {
	if e.ReadOnly || e.imeOwned() || len(e.undo) == 0 {
		return false
	}
	en := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	// 反向：删 insF、插 delB。
	e.noteEdit(en.start, en.insF, en.delB)
	e.buf.Delete(en.start, en.start+int32(len(en.insF)))
	e.buf.Insert(en.start, en.delB)
	// 选区/组合按恢复后的长度收口（组合重定位等历史条目的端点可能超出）。
	n := e.buf.Len()
	e.sel, e.comp = en.selB.Clamp(n), en.compB.Clamp(n)
	e.clauses = nil
	e.session = compSession{}
	e.anchor, e.focus = e.sel.End, e.sel.End
	e.redo = append(e.redo, en)
	if len(e.redo) > 64 {
		e.redo = e.redo[1:]
	}
	e.stats.Undos++
	e.invalidate()
	e.changed()
	return true
}

// Redo 重做一次被撤销的编辑。
func (e *TextEditor) Redo() bool {
	if e.ReadOnly || e.imeOwned() || len(e.redo) == 0 {
		return false
	}
	en := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	// 正向：删 delF、插 insF。
	e.noteEdit(en.start, en.delF, en.insF)
	e.buf.Delete(en.start, en.start+int32(len(en.delF)))
	e.buf.Insert(en.start, en.insF)
	n := e.buf.Len()
	e.sel, e.comp = en.selF.Clamp(n), en.compF.Clamp(n)
	e.clauses = nil
	e.session = compSession{}
	e.anchor, e.focus = e.sel.End, e.sel.End
	e.undo = append(e.undo, en)
	if len(e.undo) > 64 {
		e.undo = e.undo[1:]
	}
	e.stats.Redos++
	e.invalidate()
	e.changed()
	return true
}

// ── 值操作 ──────────────────────────────────────────────────────────

// SetValue 外部赋值（受控输入/初始化）。会清空撤销/重做栈。
func (e *TextEditor) SetValue(v EditingValue) {
	v = v.normalize()
	oldLen, oldUnits := e.buf.Len(), e.buf.ACPLen()
	e.buf = NewTextBuffer(v.Text)
	e.noteEditUnits(0, oldLen, e.buf.Len(), oldUnits, e.buf.ACPLen())
	e.sel, e.comp = v.Selection, v.Composing
	e.clauses = nil
	e.cache, e.cacheValid = v.Text, true
	e.session = compSession{}
	e.undo = e.undo[:0]
	e.redo = e.redo[:0]
	e.anchor, e.focus = e.sel.End, e.sel.End
	// 整篇替换同样属于文本变更：控件内部钩子（行度量缓存失效等）必须
	// 被触发；此路径直接重建缓冲，不经过 invalidate()。
	e.textChanged = true
	e.changed()
}

// Truncate 把文本截到前 n 个 rune（MaxLength 溢出用）。
//
// 与 SetValue 的区别：不重置选区到行首、不走撤销栈与变更回调——
// 由控件在编辑回调内独占处理（SetValue 会把光标拉回 0，继续键入变成
// 倒序插入的实证）。返回是否发生了截断。
func (e *TextEditor) Truncate(n int32) bool {
	if e.imeOwned() {
		return false // 组合期由 IME 拥有文本；截断推迟到提交后
	}
	total := e.buf.Len()
	if n < 0 {
		n = 0
	}
	if n >= total {
		return false
	}
	old := []rune(e.buf.Slice(n, total))
	e.noteEdit(n, old, nil)
	e.buf.Delete(n, total)
	e.sel = e.sel.Clamp(n)
	e.comp = e.comp.Clamp(n)
	e.clauses = normalizeClauses(e.clauses, e.comp)
	if e.anchor > n {
		e.anchor = n
	}
	if e.focus > n {
		e.focus = n
	}
	e.session = compSession{}
	e.invalidate()
	return true
}

// SetSelection 设置选区（光标）。
//
// 非空区间按"从 Start 扩到 End"表达（anchor=Start、focus=End）；
// 点击/键盘普通移动用 RangeAt 重置两端。
func (e *TextEditor) SetSelection(r TextRange) {
	r = r.Clamp(e.buf.Len())
	e.sel = r
	if r.IsEmpty() {
		e.anchor, e.focus = r.Start, r.Start
	} else {
		e.anchor, e.focus = r.Start, r.End
	}
	e.stats.Selections++
	e.changed()
}

// SelectAll 全选。
func (e *TextEditor) SelectAll() {
	e.SetSelection(RangeOf(0, e.buf.Len()))
}

// MoveCursor 移动光标（delta 为 rune 数，clamp 到文本范围）。
func (e *TextEditor) MoveCursor(delta int32) {
	c := e.sel.End + delta
	if c < 0 {
		c = 0
	}
	if n := e.buf.Len(); c > n {
		c = n
	}
	e.SetSelection(RangeAt(c))
}

// ── 扩展选择（Shift+移动 / 拖选）────────────────────────────────────

// ExtendTo 把选择焦点移到 pos，anchor 保持——Shift+移动、拖选走这条。
func (e *TextEditor) ExtendTo(pos int32) {
	n := e.buf.Len()
	if pos < 0 {
		pos = 0
	}
	if pos > n {
		pos = n
	}
	e.focus = pos
	e.sel = RangeOf(e.anchor, e.focus)
	e.stats.Selections++
	e.changed()
}

// ExtendCursor 把焦点移动 delta 个 rune（anchor 不动）。
func (e *TextEditor) ExtendCursor(delta int32) { e.ExtendTo(e.focus + delta) }

// ExtendWord 把焦点按词移动（anchor 不动）。
func (e *TextEditor) ExtendWord(dir int32) {
	start, runes := e.lineRunesAt(e.focus)
	e.ExtendTo(start + wordBoundary(runes, e.focus-start, dir))
}

// ExtendHome/ExtendEnd 把焦点扩到文本首/尾。
func (e *TextEditor) ExtendHome() { e.ExtendTo(0) }
func (e *TextEditor) ExtendEnd()  { e.ExtendTo(e.buf.Len()) }

// Anchor 返回扩展选择的固定端（诊断/测试用）。
func (e *TextEditor) Anchor() int32 { return e.anchor }

// FocusPosition 返回选择焦点（插入符所在端）。
//
// 方向回折的选择（focus < anchor）与 sel.End 不同：编辑器绘制插入符
// 与上报 IME 光标都必须用焦点端，否则反向选择时光标画在错误一端。
func (e *TextEditor) FocusPosition() int32 { return e.focus }

// lineRunesAt 返回 off 所在行的行首偏移与该行 runes（词边界不跨行）。
func (e *TextEditor) lineRunesAt(off int32) (int32, []rune) {
	line := e.buf.LineOf(off)
	return e.buf.LineStart(line), e.buf.LineRunes(line)
}

// wordBoundary 返回从 c 出发按 dir 跨一个词的落点。
//
// 中文没有空格分词，与 Ctrl+←/→ 的既有语义一致：连续非空白算一个词。
func wordBoundary(runes []rune, c int32, dir int32) int32 {
	n := int32(len(runes))
	if c < 0 {
		c = 0
	}
	if c > n {
		c = n
	}
	if dir < 0 {
		for c > 0 && isSpace(runes[c-1]) {
			c--
		}
		for c > 0 && !isSpace(runes[c-1]) {
			c--
		}
		return c
	}
	for c < n && isSpace(runes[c]) {
		c++
	}
	for c < n && !isSpace(runes[c]) {
		c++
	}
	return c
}

// ── 大文本访问（TextArea 视口布局用）────────────────────────────────

// Len 返回文本 rune 数。
func (e *TextEditor) Len() int32 { return e.buf.Len() }

// Slice 返回 [r0, r1) 文本。
func (e *TextEditor) Slice(r0, r1 int32) string { return e.buf.Slice(r0, r1) }

// LineCount 返回行数。
func (e *TextEditor) LineCount() int32 { return e.buf.LineCount() }

// LineOf 返回偏移所在行号。
func (e *TextEditor) LineOf(off int32) int32 { return e.buf.LineOf(off) }

// LineStart/LineEnd 返回行首/行尾（不含换行符）偏移。
func (e *TextEditor) LineStart(line int32) int32 { return e.buf.LineStart(line) }
func (e *TextEditor) LineEnd(line int32) int32   { return e.buf.LineEnd(line) }

// LineText 返回行文本。
func (e *TextEditor) LineText(line int32) string {
	return e.buf.Slice(e.buf.LineStart(line), e.buf.LineEnd(line))
}

// ── 剪贴板命令（L2 编排，L0 服务由宿主注入）──────────────────────────

func (e *TextEditor) clip() Clipboard {
	if e.Clipboard != nil {
		return e.Clipboard
	}
	return defaultClipboard
}

// Copy 复制选区文本到剪贴板；无选区或无剪贴板返回 false。
func (e *TextEditor) Copy() bool {
	c := e.clip()
	sel := e.sel.Clamp(e.buf.Len())
	if c == nil || sel.IsEmpty() {
		return false
	}
	c.WriteText(e.buf.Slice(sel.Start, sel.End))
	e.stats.Copies++
	return true
}

// Cut 剪切选区（复制 + 删除，可撤销）。
func (e *TextEditor) Cut() bool {
	if e.ReadOnly || e.imeOwned() {
		return false
	}
	c := e.clip()
	sel := e.sel.Clamp(e.buf.Len())
	if c == nil || sel.IsEmpty() {
		return false
	}
	c.WriteText(e.buf.Slice(sel.Start, sel.End))
	e.replaceSelection("")
	e.stats.Cuts++
	return true
}

// Paste 用剪贴板文本替换选区/插入光标处（可撤销；按编辑器单/多行过滤）。
func (e *TextEditor) Paste() bool {
	if e.ReadOnly || e.imeOwned() {
		return false
	}
	c := e.clip()
	if c == nil {
		return false
	}
	text, ok := c.ReadText()
	if !ok {
		return false
	}
	text = e.filter(text)
	if text == "" {
		e.stats.Dropped++
		return false
	}
	if !e.insertText(text) {
		return false
	}
	e.stats.Pastes++
	return true
}

// SelectWordAt 选中 pos 所在的连续非空白串（双击选词；空白处选中连续空白）。
func (e *TextEditor) SelectWordAt(pos int32) {
	lineStart, runes := e.lineRunesAt(pos)
	n := int32(len(runes))
	if n == 0 {
		e.SetSelection(RangeAt(lineStart))
		return
	}
	if pos < 0 {
		pos = 0
	}
	if pos >= e.buf.Len() {
		pos = e.buf.Len() - 1
	}
	c := pos - lineStart
	if c < 0 {
		c = 0
	}
	if c >= n {
		c = n - 1
	}
	space := isSpace(runes[c])
	start, end := c, c+1
	for start > 0 && isSpace(runes[start-1]) == space {
		start--
	}
	for end < n && isSpace(runes[end]) == space {
		end++
	}
	e.SetSelection(RangeOf(lineStart+start, lineStart+end))
}

// SelectLineAt 选中 pos 所在的整行（不含换行符；三击选行走这条）。
func (e *TextEditor) SelectLineAt(pos int32) {
	line := e.buf.LineOf(pos)
	s, en := e.buf.LineStart(line), e.buf.LineEnd(line)
	if en <= s { // 空行：光标定位
		e.SetSelection(RangeAt(s))
		return
	}
	e.SetSelection(RangeOf(s, en))
}

// ── TextInputClient ─────────────────────────────────────────────────

// InsertText 插入文本（替换选区）。组合期间的插入会先提交组合串。
//
// 控制字符在单行模式下被丢弃（多行只允许 \n）：IME 偶尔会送 \r\n，
// 直接插进去会让"单行输入框里出现换行"这种诡异现象。
// InsertText 插入文本（替换选区）。返回是否真的发生了插入。
func (e *TextEditor) InsertText(s string) { e.insertText(s) }

func (e *TextEditor) insertText(s string) bool {
	if e.ReadOnly || e.imeOwned() || s == "" {
		return false
	}
	s = e.filter(s)
	if s == "" {
		e.stats.Dropped++
		return false
	}
	// 组合串未提交时先落定：否则把新字符插到组合区间里，IME 会再送一次
	// 组合串，表现为"打的字重复一遍"。
	if !e.comp.IsEmpty() {
		e.comp = TextRange{}
		e.clauses = nil
		e.session = compSession{}
		e.stats.Commits++
	}
	sel := e.sel.Clamp(e.buf.Len())
	del := []rune(e.buf.Slice(sel.Start, sel.End))
	ins := e.clampIns(sel.Start, sel.End, []rune(s))
	if len(ins) == 0 && s != "" {
		e.stats.Dropped++
		return false
	}
	selB, compB := e.sel, e.comp
	e.noteEdit(sel.Start, del, ins)
	e.buf.Delete(sel.Start, sel.End)
	e.buf.Insert(sel.Start, ins)
	c := sel.Start + int32(len(ins))
	e.sel = RangeAt(c)
	e.anchor, e.focus = c, c
	e.stats.Inserts++
	e.pushEntry(editEntry{start: sel.Start, delF: del, delB: del, insF: ins,
		selF: e.sel, compF: e.comp, selB: selB, compB: compB})
	e.invalidate()
	e.changed()
	return true
}

// filter 过滤不可输入的字符。
//
// 换行归一：`\r\n` 折叠为单个 `\n`，单独的 `\r`/`\n` 也都归一为 `\n`
// （Windows 剪贴板/IME 常带 CRLF；逐字符各写一个 `\n` 会让粘贴多出空行）。
func (e *TextEditor) filter(s string) string {
	var b strings.Builder
	cr := false
	for _, r := range s {
		if r == '\r' {
			if e.multiline {
				b.WriteRune('\n') // WM_CHAR 的 Enter 是 '\r'
			}
			cr = true
			continue
		}
		if r == '\n' {
			if e.multiline && !cr {
				b.WriteRune('\n')
			}
			cr = false
			continue
		}
		cr = false
		if r == '\t' {
			if e.multiline {
				b.WriteRune(r)
			}
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// DeleteBackward 删除光标前一个字符（或选区）。
func (e *TextEditor) DeleteBackward() { e.deleteSpan(-1) }

// DeleteForward 删除光标后一个字符（或选区）。
func (e *TextEditor) DeleteForward() { e.deleteSpan(1) }

// deleteSpan 实现前/后删除。delta = -1 向前，+1 向后。
func (e *TextEditor) deleteSpan(delta int32) {
	if e.ReadOnly || e.imeOwned() {
		return
	}
	if !e.sel.IsEmpty() {
		e.replaceSelection("")
		return
	}
	c := e.sel.End
	n := e.buf.Len()
	target := c + delta
	if target < 0 || target > n || target == c {
		return
	}
	s := min32(c, target)
	del := []rune(e.buf.Slice(s, s+1))
	selB, compB := e.sel, e.comp
	e.noteEdit(s, del, nil)
	e.buf.Delete(s, s+1)
	e.sel = RangeAt(s)
	e.anchor, e.focus = s, s
	e.comp = TextRange{}
	e.clauses = nil
	e.session = compSession{}
	e.stats.Deletes++
	e.pushEntry(editEntry{start: s, delF: del, delB: del,
		selF: e.sel, compF: e.comp, selB: selB, compB: compB})
	e.invalidate()
	e.changed()
}

// deleteWordSpan 按词删除（Ctrl+Backspace/Delete）：dir=-1 删光标前一词，
// +1 删光标后一词。词边界与 Ctrl+←/→ 一致（连续非空白=一词）；有选区时
// 只删选区；行首/行尾退化为相邻换行合并（与普通退格/删除一致）。
// 一次调用 = 一条撤销项。
func (e *TextEditor) deleteWordSpan(dir int32) {
	if e.ReadOnly || e.imeOwned() {
		return
	}
	if !e.sel.IsEmpty() {
		e.replaceSelection("")
		return
	}
	c := e.sel.End
	lineStart, runes := e.lineRunesAt(c)
	rel := c - lineStart
	b := wordBoundary(runes, rel, dir)
	if b == rel {
		e.deleteSpan(dir)
		return
	}
	s, t := lineStart+b, c
	if dir > 0 {
		s, t = c, lineStart+b
	}
	del := []rune(e.buf.Slice(s, t))
	selB, compB := e.sel, e.comp
	e.noteEdit(s, del, nil)
	e.buf.Delete(s, t)
	e.sel = RangeAt(s)
	e.anchor, e.focus = s, s
	e.comp = TextRange{}
	e.clauses = nil
	e.session = compSession{}
	e.stats.Deletes++
	e.pushEntry(editEntry{start: s, delF: del, delB: del,
		selF: e.sel, compF: e.comp, selB: selB, compB: compB})
	e.invalidate()
	e.changed()
}

// replaceSelection 用 s 替换当前选区。
func (e *TextEditor) replaceSelection(s string) {
	if e.ReadOnly {
		return
	}
	sel := e.sel.Clamp(e.buf.Len())
	del := []rune(e.buf.Slice(sel.Start, sel.End))
	ins := e.clampIns(sel.Start, sel.End, []rune(s))
	if len(ins) == 0 && s != "" {
		e.stats.Dropped++
		return
	}
	selB, compB := e.sel, e.comp
	e.noteEdit(sel.Start, del, ins)
	e.buf.Delete(sel.Start, sel.End)
	e.buf.Insert(sel.Start, ins)
	c := sel.Start + int32(len(ins))
	e.sel = RangeAt(c)
	e.anchor, e.focus = c, c
	e.comp = TextRange{}
	e.clauses = nil
	e.session = compSession{}
	e.stats.Deletes++
	e.pushEntry(editEntry{start: sel.Start, delF: del, delB: del, insF: ins,
		selF: e.sel, compF: e.comp, selB: selB, compB: compB})
	e.invalidate()
	e.changed()
}

// SetComposingRegion 更新组合串：用 text 替换 [start,end)。
//
// IME 每敲一个字母都会重送整个组合串（拼音 "zhong" 的中间态是 "z"、"zh"…），
// 所以语义是"替换上一次的组合区间"，不是"追加"。
// 与上次完全相同的重送（光标/候选变化时 IME 会重复发）是 no-op。
// 组合期间**不推撤销项**（预编辑是瞬态）；提交时生成一条（见 CommitComposingWith）。
func (e *TextEditor) SetComposingRegion(start, end int32, text string) {
	e.setComposingRegion(start, end, text, nil)
}

// SetComposingRegionStyled 带分段样式的组合更新（clauses 为绝对 rune
// 区间；nil/空 = 整段默认下划线）。平台 TSF display attribute 接线用。
func (e *TextEditor) SetComposingRegionStyled(start, end int32, text string, clauses []CompClause) {
	e.setComposingRegion(start, end, text, clauses)
}

func (e *TextEditor) setComposingRegion(start, end int32, text string, clauses []CompClause) {
	if e.ReadOnly {
		return
	}
	total := e.buf.Len()
	r := RangeOf(start, end).Clamp(total)

	// 组合串要替换的是"上一次的组合区间"，与传入区间合并：
	// 有些 IME 只给当前词的范围，链式输入时旧组合串会残留。
	if old := e.comp; !old.IsEmpty() && old.Clamp(total) != r {
		old = old.Clamp(total)
		if old.Start < r.Start {
			r.Start = old.Start
		}
		if old.End > r.End {
			r.End = old.End
		}
		// 组合区间迁移/扩张（TSF 允许重定位组合）：合并后新覆盖的间隙仍是
		// 原文，按文档顺序并入会话撤销基线。否则提交撤销只还原最初区间，
		// 被合并掉的文字永久丢失、sel0 还可能落在恢复后的文本之外
		// （T9 FuzzTextArea 实证：FocusPosition 越界 + 丢字）。
		if e.session.on {
			var removed []rune
			if r.Start < old.Start {
				removed = append(removed, []rune(e.buf.Slice(r.Start, old.Start))...)
			}
			removed = append(removed, e.session.removed...)
			if r.End > old.End {
				removed = append(removed, []rune(e.buf.Slice(old.End, r.End))...)
			}
			e.session.removed = removed
			e.session.start = r.Start
		}
	}

	ins := []rune(text)
	c := r.Start + int32(len(ins))
	if e.comp == RangeOf(r.Start, c) && e.sel == RangeAt(c) && e.buf.Slice(r.Start, r.End) == text &&
		compClausesEqual(e.clauses, clauses) {
		return
	}
	// 会话起点：首次进入组合时记录被替换的内容与选中状态（提交撤销用）。
	if !e.session.on {
		e.session = compSession{on: true, start: r.Start,
			removed: []rune(e.buf.Slice(r.Start, r.End)), sel0: e.sel, comp0: e.comp}
	}
	oldSeg := []rune(e.buf.Slice(r.Start, r.End))
	e.noteEdit(r.Start, oldSeg, ins)
	e.buf.Delete(r.Start, r.End)
	e.buf.Insert(r.Start, ins)
	e.sel = RangeAt(c)
	e.anchor, e.focus = c, c
	e.comp = RangeOf(r.Start, c)
	e.clauses = normalizeClauses(clauses, e.comp)
	e.invalidate()
	e.changed()
}

// normalizeClauses 把分段钳进组合区间并丢弃空段/越界段。
func normalizeClauses(in []CompClause, comp TextRange) []CompClause {
	if len(in) == 0 || comp.IsEmpty() {
		return nil
	}
	out := make([]CompClause, 0, len(in))
	for _, c := range in {
		r := c.Range.Clamp(comp.End)
		if r.Start < comp.Start {
			r.Start = comp.Start
		}
		if r.IsEmpty() {
			continue
		}
		out = append(out, CompClause{Range: r, Kind: c.Kind})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// compClausesEqual 比较两段组合分段（顺序敏感）。
func compClausesEqual(a, b []CompClause) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SetComposingCursor 在组合区间内定位光标（IME 组合串内部游标/目标段）。
//
// pos 为绝对 rune 位置，钳进组合区间；IBus/TSF 的 preedit 游标经此落位。
func (e *TextEditor) SetComposingCursor(pos int32) {
	if e.comp.IsEmpty() {
		return
	}
	p := pos
	if p < e.comp.Start {
		p = e.comp.Start
	}
	if p > e.comp.End {
		p = e.comp.End
	}
	if e.sel == RangeAt(p) && e.anchor == p && e.focus == p {
		return
	}
	e.sel = RangeAt(p)
	e.anchor, e.focus = p, p
	e.invalidate()
	e.changed()
}

// mapDeletePos 把删除前的 rune 位置映射到删除后位置（区间外平移、
// 区间内收敛到删除起点）。
func mapDeletePos(p, start, end int32) int32 {
	if p <= start {
		return p
	}
	if p >= end {
		return p - (end - start)
	}
	return start
}

// DeleteRange 删除任意绝对区间（引擎侧周边文本删除：fcitx
// DeleteSurroundingText / IBus 同名信号）。绕过 imeOwned——这是输入法
// 自身的编辑请求；组合区间与删除相交时按收缩处理，整段被删则清组合。
// 一次调用 = 一条撤销项（与普通删除一致）。
func (e *TextEditor) DeleteRange(r TextRange) {
	if e.ReadOnly {
		return
	}
	total := e.buf.Len()
	rr := r.Clamp(total)
	if rr.IsEmpty() {
		return
	}
	selB, compB := e.sel, e.comp
	del := []rune(e.buf.Slice(rr.Start, rr.End))
	e.noteEdit(rr.Start, del, nil)
	e.buf.Delete(rr.Start, rr.End)
	caret := mapDeletePos(e.sel.Start, rr.Start, rr.End)
	e.sel = RangeAt(caret)
	e.anchor, e.focus = caret, caret
	if !e.comp.IsEmpty() {
		cs := mapDeletePos(e.comp.Start, rr.Start, rr.End)
		ce := mapDeletePos(e.comp.End, rr.Start, rr.End)
		if ce <= cs {
			cs, ce = 0, 0
			e.clauses = nil
		} else {
			e.clauses = normalizeClauses(e.clauses, RangeOf(cs, ce))
		}
		e.comp = RangeOf(cs, ce)
	}
	e.stats.Deletes++
	e.pushEntry(editEntry{start: rr.Start, delF: del, delB: del,
		selF: e.sel, compF: e.comp, selB: selB, compB: compB})
	e.invalidate()
	e.changed()
}

// CommitComposing 落定组合串（清空组合区间，文本保留）。
func (e *TextEditor) CommitComposing() {
	if e.comp.IsEmpty() {
		return
	}
	e.comp = TextRange{}
	e.clauses = nil
	e.session = compSession{}
	e.stats.Commits++
	e.changed()
}

// CommitComposingWith 用 s 替换组合区间并落定——IME 上屏走这条。
//
// 为什么不是 "CommitComposing + InsertText"：组合串（拼音 "zhong"）是
// **预编辑**，它只是临时占据文本位置；上屏时要用汉字"中"把它顶掉。
// 分成两步做会得到 "zhong中"，用户看到的是自己的拼音被留在输入框里。
//
// 撤销语义：整次组合 = 一条撤销项（恢复到组合开始前的内容与选区）。
func (e *TextEditor) CommitComposingWith(s string) {
	if e.ReadOnly {
		return
	}
	r := e.comp.Clamp(e.buf.Len())
	if r.IsEmpty() {
		e.InsertText(s)
		return
	}
	preedit := []rune(e.buf.Slice(r.Start, r.End))
	ins := e.clampIns(r.Start, r.End, []rune(s))
	en := editEntry{start: r.Start, delF: preedit, delB: preedit, insF: ins}
	en.selB, en.compB = e.sel, e.comp
	if e.session.on && e.session.start == r.Start {
		en.delB = e.session.removed
		en.selB, en.compB = e.session.sel0, e.session.comp0
	}
	e.noteEdit(r.Start, preedit, ins)
	e.buf.Delete(r.Start, r.End)
	e.buf.Insert(r.Start, ins)
	c := r.Start + int32(len(ins))
	e.sel = RangeAt(c)
	e.anchor, e.focus = c, c
	e.comp = TextRange{}
	e.clauses = nil
	e.session = compSession{}
	en.selF, en.compF = e.sel, e.comp
	e.stats.Commits++
	e.pushEntry(en)
	e.invalidate()
	e.changed()
}

// CancelComposing 取消组合串：把它从文本里删掉（Esc / IME 取消）。
//
// 组合开始时被替换的内容这里**不还原**：平台侧（如 IMM 的 replaced）
// 自行决定是否回填，双层还原会重复插入。
func (e *TextEditor) CancelComposing() {
	if e.ReadOnly {
		return
	}
	r := e.comp.Clamp(e.buf.Len())
	if r.IsEmpty() {
		return
	}
	removed := []rune(e.buf.Slice(r.Start, r.End))
	e.noteEdit(r.Start, removed, nil)
	e.comp = TextRange{}
	e.clauses = nil
	e.session = compSession{}
	e.buf.Delete(r.Start, r.End)
	e.sel = RangeAt(r.Start)
	e.anchor, e.focus = r.Start, r.Start
	e.invalidate()
	e.changed()
}

// SelectionChanged 接收平台的选区变化。
//
// 平台会把"我们刚同步过去的选区"再回送一次，这类回声必须过滤：
// 不过滤会与本地编辑互相覆盖，表现为光标乱跳（尤其是输入法组合期间）。
func (e *TextEditor) SelectionChanged(r TextRange) {
	r = r.Clamp(e.buf.Len())
	if r == e.sel {
		return
	}
	e.sel = r
	e.anchor, e.focus = r.End, r.End
	e.changed()
}

// PerformAction 处理语义动作。
//
// 单行模式下 ActionNewline 视为 ActionDone：单行输入框里按回车
// 应该是"提交"，不是"插入换行"（插不进去，也不该没反应）。
func (e *TextEditor) PerformAction(a Action) {
	e.stats.Actions++
	if a == ActionNewline {
		if e.multiline {
			e.InsertText("\n")
			return
		}
		a = ActionDone
	}
	if e.OnAction != nil {
		e.OnAction(a)
	}
}

// ── 小工具 ──────────────────────────────────────────────────────────

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

// RuneLen 返回 s 的 rune 数（供 host 做 UTF-16 换算的对照）。
func RuneLen(s string) int32 { return int32(utf8.RuneCountInString(s)) }

// ── 平台窗口读取（ACP/UTF-16 换算，大文档不物化全文）──────────────

// ACPLen 返回全文 UTF-16 码元数。
func (e *TextEditor) ACPLen() int32 { return e.buf.ACPLen() }

// SliceACP 返回 ACP 区间文本。
func (e *TextEditor) SliceACP(start, end int32) string { return e.buf.SliceACP(start, end) }

// ACPOfRune 返回 rune 偏移处的 ACP。
func (e *TextEditor) ACPOfRune(r int32) int32 { return e.buf.ACPOfRune(r) }

// RuneOfACP 返回 ACP 处的 rune 偏移。
func (e *TextEditor) RuneOfACP(a int32) int32 { return e.buf.RuneOfACP(a) }

// SliceRunes 返回 rune 区间文本（平台窗口读取）。
func (e *TextEditor) SliceRunes(r0, r1 int32) string { return e.buf.Slice(r0, r1) }
