//go:build linux

package wayland

// zwp_text_input_v3 客户端（应用侧输入通道=合成器协议）。
//
// 请求 opcode 按协议 XML 声明序（不是描述文字里的功能序）：
// destroy=0、enable=1、disable=2、set_surrounding_text=3(str,int,int)、
// set_text_change_cause=4(u32)、set_content_type=5(u32,u32)、
// set_cursor_rectangle=6(i32×4)、commit=7。
// 事件：enter=0(o)、leave=1(o)、preedit_string=2(s,i32,i32)、
// commit_string=3(s)、delete_surrounding_text=4(u32,u32)、done=5(u32)。
// manager：get_text_input=1(new_id, seat o)。

// TextInputV3 是 zwp_text_input_v3 对象（每窗一个；事件在 done 前为待定态，
// 应用须在 done 一次性提交/回滚——状态暂存由 ti 方法层负责）。
type TextInputV3 struct {
	Object

	OnEnter             func(surfaceID uint32)
	OnLeave             func(surfaceID uint32)
	OnPreeditString     func(text string, cursorBegin, cursorEnd int32)
	OnCommitString      func(text string)
	OnDeleteSurrounding func(before, after uint32)
	OnDone              func(serial uint32)
}

// TextInputManager 是 zwp_text_input_manager_v3（无事件）。
type TextInputManager struct{ Object }

// NewTextInputManager 绑定管理器。
func (r *Registry) NewTextInputManager(g RegistryGlobal) *TextInputManager {
	m := &TextInputManager{}
	m.id = r.bind(g, 1, m)
	m.conn = r.conn
	return m
}

// GetTextInput 为 seat 创建输入对象。
//
// 参数顺序按协议 XML：先 new_id（本对象），再 seat（对象引用）——
// 反了会报 "invalid arguments for zwp_text_input_manager_v3.get_text_input"。
func (m *TextInputManager) GetTextInput(seatID uint32) *TextInputV3 {
	ti := &TextInputV3{}
	ti.conn = m.conn
	ti.id = m.conn.NewID()
	m.conn.objs[ti.id] = ti
	m.conn.newMsg(m.id, 1).u32(ti.id).u32(seatID).Send()
	return ti
}

// SetSurroundingText 上报周边文本（cursor/anchor 为字节偏移）。
func (t *TextInputV3) SetSurroundingText(text string, cursor, anchor uint32) {
	t.conn.newMsg(t.id, 3).str(text).u32(cursor).u32(anchor).Send()
}

// SetTextChangeCause 变更原因：0=input_method，1=other。
func (t *TextInputV3) SetTextChangeCause(cause uint32) {
	t.conn.newMsg(t.id, 4).u32(cause).Send()
}

// SetContentType 内容类型（hint/purpose 见协议枚举）。
func (t *TextInputV3) SetContentType(hint, purpose uint32) {
	t.conn.newMsg(t.id, 5).u32(hint).u32(purpose).Send()
}

// SetCursorRectangle 光标矩形（surface 局部坐标）。
func (t *TextInputV3) SetCursorRectangle(x, y, w, h int32) {
	t.conn.newMsg(t.id, 6).i32(x).i32(y).i32(w).i32(h).Send()
}

// Commit 使本帧所有 set_* 生效。
func (t *TextInputV3) Commit() { t.conn.newMsg(t.id, 7).Send() }

// Enable 请求输入法服务。
func (t *TextInputV3) Enable() { t.conn.newMsg(t.id, 1).Send() }

// Disable 停止输入法服务。
func (t *TextInputV3) Disable() { t.conn.newMsg(t.id, 2).Send() }

// Destroy 销毁对象。
func (t *TextInputV3) Destroy() {
	if t.conn != nil {
		t.conn.newMsg(t.id, 0).Send()
		delete(t.conn.objs, t.id)
	}
}

// handle 分发事件。
func (t *TextInputV3) handle(m *Msg) {
	switch m.Op {
	case 0: // enter(surface)
		if t.OnEnter != nil {
			t.OnEnter(m.U32())
		}
	case 1: // leave(surface)
		if t.OnLeave != nil {
			t.OnLeave(m.U32())
		}
	case 2: // preedit_string(text, cursor_begin, cursor_end)
		text := m.Str()
		began := m.I32()
		end := m.I32()
		if t.OnPreeditString != nil {
			t.OnPreeditString(text, began, end)
		}
	case 3: // commit_string(text)
		if t.OnCommitString != nil {
			t.OnCommitString(m.Str())
		}
	case 4: // delete_surrounding_text(before_length, after_length)
		before := m.U32()
		after := m.U32()
		if t.OnDeleteSurrounding != nil {
			t.OnDeleteSurrounding(before, after)
		}
	case 5: // done(serial)
		if t.OnDone != nil {
			t.OnDone(m.U32())
		}
	}
}
