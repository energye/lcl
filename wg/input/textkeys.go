package input

// TextKeyHandler 把引擎按键翻译成编辑动作。
//
// 为什么需要这一层：C28 要求"控制字符不进 Text、语义键只由 Code 处理"。
// 如果每个输入框自己写 switch，第一版都会漏掉一种组合——
// 典型的是 Ctrl+A 先被当成字符 'a' 插进文本，或者 Tab 在输入框里变成空格。
// 把映射收在一处，组件只接一个 Handle，契约也只需要断言这一处。
//
// 它不碰 TextEditor 以外的东西：焦点切换、提交表单这些"语义键的外延"
// 通过 OnAction 回调交给外层，编辑内核因此不需要认识 FocusManager。
type TextKeyHandler struct {
	editor *TextEditor
	// OnAction 在 Enter/Tab 这类语义动作上被调用。
	// 返回 true 表示已消费（例如焦点管理者切了字段）；返回 false 时
	// 编辑器仍会执行默认编辑动作（多行 Enter 的换行）。
	OnAction func(a Action, ev *KeyEvent) bool
	// OnUnhandled 收到本处理器不认识的键时调用，给滚动/快捷键层兜底。
	OnUnhandled func(ev *KeyEvent) bool
}

// NewTextKeyHandler 创建处理器。
func NewTextKeyHandler(e *TextEditor) *TextKeyHandler {
	return &TextKeyHandler{editor: e}
}

// Editor 返回绑定的编辑模型。
func (h *TextKeyHandler) Editor() *TextEditor { return h.editor }

// Handle 处理一条按键；返回是否消费。
//
// 判定顺序是刻意的：**先看 Text，再看 Code**。
// 一条 KeyEvent 不该同时携带可打印文本和语义键；若平台胶水层误送了
// （例如 IME 组合期间混进 WM_CHAR），以文本为准，避免删掉刚上屏的字。
func (h *TextKeyHandler) Handle(ev *KeyEvent) bool {
	if ev == nil || h.editor == nil {
		return false
	}
	// 编辑动作只在**按下沿**执行。窗口系统对同一物理按键会同时发
	// KeyDown 与 KeyUp；不区分时方向键/删除键会被执行两次（真窗表现为
	// "光标一次跳两个字符"、Backspace 一次删两个字）。抬起事件消费掉，
	// 避免继续冒泡给焦点管理再处理一次 Tab。
	if ev.Kind == KeyUp {
		return true
	}
	// 组合期间**普通**按键属于输入法：Enter 上屏/选词、Backspace 改拼音、
	// 方向键选候选、Tab/空格上屏、Esc 取消。应用层若在这里消费（把 Enter
	// 当换行、Esc 当 Done），会先本地清组合串再插入文本，而 IMM/TSF 仍处
	// 于组合状态——候选窗可见但按键/点选全部失效，直到布局变化（改窗口
	// 大小触发重同步）才恢复（真窗"输入法卡死"实证）。
	//
	// Ctrl/Alt 组合不属于输入法（Ctrl+A/C/V/Z 与按词移动仍归编辑/快捷键
	// 层；输入法在这些组合下不接管）。
	if !ev.Mods.Has(ModControl) && !ev.Mods.Has(ModAlt) && !h.editor.Composing().IsEmpty() {
		return false
	}
	if ev.Text != "" {
		// 归一化层已过滤控制字符；这里再过一遍编辑模型（多行策略），
		// 让"直接构造 KeyEvent"的调用方也无法把 \r 塞进单行框。
		if h.editor.filter(ev.Text) == "" {
			return true // 控制字符被吞掉，但事件算已处理
		}
		h.editor.InsertText(ev.Text)
		return true
	}

	// Ctrl/Alt 组合只有语义，没有文本。
	//
	// 编辑键必须先放行：Ctrl+←/→ 是按词移动，Ctrl+Backspace 是删词，
	// 它们落在"编辑"而不是"快捷键"这一侧。若在这里一刀切拦截，
	// 用户按 Ctrl+← 会毫无反应——而这正是最容易漏测的组合。
	//
	// Ctrl 命令：A 全选、C 复制、X 剪切、V 粘贴、Z 撤销（Shift+Z 重做）、
	// Y 重做。剪贴板命令走编辑模型（模型只依赖注入的 Clipboard 契约）。
	if (ev.Mods.Has(ModControl) || ev.Mods.Has(ModAlt)) && !isEditingKey(ev.Code) {
		if ev.Mods.Has(ModControl) {
			switch ev.Code {
			case CodeA:
				h.editor.SelectAll()
				return true
			case CodeC:
				h.editor.Copy()
				return true
			case CodeX:
				h.editor.Cut()
				return true
			case CodeV:
				h.editor.Paste()
				return true
			case CodeZ:
				if ev.Mods.Has(ModShift) {
					h.editor.Redo()
				} else {
					h.editor.Undo()
				}
				return true
			case CodeY:
				h.editor.Redo()
				return true
			}
		}
		return h.unhandled(ev)
	}

	switch ev.Code {
	case CodeBackspace:
		if ev.Mods.Has(ModControl) {
			h.editor.deleteWordSpan(-1)
			return true
		}
		h.editor.DeleteBackward()
		return true
	case CodeDelete:
		if ev.Mods.Has(ModControl) {
			h.editor.deleteWordSpan(1)
			return true
		}
		h.editor.DeleteForward()
		return true
	case CodeLeft:
		h.move(ev, -1)
		return true
	case CodeRight:
		h.move(ev, 1)
		return true
	case CodeHome:
		if ev.Mods.Has(ModShift) {
			h.editor.ExtendHome()
		} else {
			h.editor.SetSelection(RangeAt(0))
		}
		return true
	case CodeEnd:
		if ev.Mods.Has(ModShift) {
			h.editor.ExtendEnd()
		} else {
			h.editor.SetSelection(RangeAt(h.editor.Value().Len()))
		}
		return true
	case CodeEnter:
		if h.editor.Multiline() {
			// 多行换行由字符管线落定（WM_CHAR 的回车归一为换行）：
			// KeyDown 不再插文本，避免与输入法处理同一按键双轨。
			return true
		}
		// 单行框的 PerformAction 会把 Newline 降级成 Done（不插换行）。
		h.action(ActionNewline, ev)
		return true
	case CodeTab:
		// Tab 永远是焦点导航，不在文本里插入制表符——
		// 连多行框也不插：缩进有专门的命令，直接插 \t 会和输入法打架。
		h.action(ActionNext, ev)
		return true
	case CodeEscape:
		h.editor.CancelComposing()
		h.action(ActionDone, ev)
		return true
	}
	return h.unhandled(ev)
}

// move 处理 ←/→：Shift 扩展选择、Ctrl 按词、否则逐 rune。
// 有选区时普通方向键只折叠：左折起点、右折终点（成熟编辑器语义），
// 不能从 sel.End 再加减一（会越过终点或落进选区内部）。
func (h *TextKeyHandler) move(ev *KeyEvent, dir int32) {
	shift := ev.Mods.Has(ModShift)
	ctrl := ev.Mods.Has(ModControl)
	switch {
	case shift && ctrl:
		h.editor.ExtendWord(dir)
	case shift:
		h.editor.ExtendCursor(dir)
	case ctrl:
		h.editor.SetSelection(RangeAt(wordBoundary([]rune(h.editor.Value().Text), h.editor.Value().Cursor(), dir)))
	default:
		if sel := h.editor.Selection(); !sel.IsEmpty() {
			if dir < 0 {
				h.editor.SetSelection(RangeAt(sel.Start))
			} else {
				h.editor.SetSelection(RangeAt(sel.End))
			}
			return
		}
		h.editor.MoveCursor(dir)
	}
}

func (h *TextKeyHandler) action(a Action, ev *KeyEvent) {
	if h.OnAction != nil && h.OnAction(a, ev) {
		return
	}
	h.editor.PerformAction(a)
}

func (h *TextKeyHandler) unhandled(ev *KeyEvent) bool {
	return h.OnUnhandled != nil && h.OnUnhandled(ev)
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

// isEditingKey 列出"带修饰键也仍归编辑模型管"的键。
func isEditingKey(c KeyCode) bool {
	switch c {
	case CodeBackspace, CodeDelete, CodeLeft, CodeRight, CodeHome, CodeEnd,
		CodeEnter, CodeTab, CodeEscape:
		return true
	}
	return false
}
