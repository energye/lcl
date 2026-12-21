//go:build linux

package ibus

// IBus 引擎控制器（textinput.EngineController）。
//
// 协议（ibus 1.5.26 introspection 实证）：daemon 对象 /org/freedesktop/IBus
// 接口 org.freedesktop.IBus：ListEngines()→av、GetGlobalEngine()→v、
// SetGlobalEngine(s)、GlobalEngineChanged(s)。引擎描述
// ('IBusEngineDesc', a{sv}, name, longname, description, language, …)
// 的 name/longname/language 在展开后结构索引 2/3/5。

import (
	"fmt"

	"github.com/energye/lcl/wg/textinput"
)

// Engines 实现 textinput.EngineController（缓存；worker 异步刷新）。
func (m *Method) Engines() []textinput.Engine {
	m.mu.Lock()
	out := make([]textinput.Engine, len(m.engines))
	copy(out, m.engines)
	empty := len(out) == 0
	m.mu.Unlock()
	if empty {
		m.post(func() { m.refreshEngines() })
	}
	return out
}

// refreshEngines 在 worker 拉取引擎列表并更新缓存。
func (m *Method) refreshEngines() {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	rep, err := conn.Call(ibusService, ibusPath, ibusIface, "ListEngines")
	if err != nil {
		m.mu.Lock()
		m.lastErr = err
		m.mu.Unlock()
		tracef("ListEngines 失败: %v", err)
		return
	}
	args := rep.Args()
	rep.Release()
	if len(args) == 0 {
		return
	}
	list, _ := args[0].([]any)
	out := make([]textinput.Engine, 0, len(list))
	for _, it := range list {
		if e := parseEngineDesc(it); e.ID != "" {
			out = append(out, e)
		}
	}
	m.mu.Lock()
	m.engines = out
	m.mu.Unlock()
}

// parseEngineDesc 解析 IBus 引擎描述（变体已由解码器展开为 []any）。
func parseEngineDesc(v any) textinput.Engine {
	flat, ok := v.([]any)
	if !ok || len(flat) == 0 {
		return textinput.Engine{}
	}
	// ('IBusEngineDesc', a{sv}, name, longname, description, language, …)
	if tag, _ := flat[0].(string); tag == "IBusEngineDesc" && len(flat) >= 6 {
		id, _ := flat[2].(string)
		long, _ := flat[3].(string)
		lang, _ := flat[5].(string)
		return textinput.Engine{ID: id, Name: long, Language: lang}
	}
	// 兼容 (name a{sv} …) 简易形态。
	id, _ := flat[0].(string)
	e := textinput.Engine{ID: id, Name: id}
	if len(flat) > 1 {
		if props, ok := flat[1].([]any); ok {
			for i := 0; i+1 < len(props); i += 2 {
				k, _ := props[i].(string)
				s, _ := props[i+1].(string)
				switch k {
				case "longname":
					if s != "" {
						e.Name = s
					}
				case "language":
					e.Language = s
				}
			}
		}
	}
	return e
}

// CurrentEngine 实现 textinput.EngineController（缓存优先；未命中异步刷新）。
func (m *Method) CurrentEngine() string {
	m.mu.Lock()
	eng := m.eng
	m.mu.Unlock()
	if eng == "" {
		m.post(func() { m.refreshEngine() })
	}
	return eng
}

// refreshEngine 在 worker 查询 GlobalEngine 并更新缓存。
func (m *Method) refreshEngine() {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	rep, err := conn.Call(ibusService, ibusPath, ibusIface, "GetGlobalEngine")
	if err != nil {
		return
	}
	args := rep.Args()
	rep.Release()
	if len(args) > 0 {
		name := parseEngineDesc(args[0]).ID
		m.mu.Lock()
		m.eng = name
		if name != "" {
			if isKeyboardEngine(name) {
				m.lastKeyboard = name
			} else {
				m.lastIME = name
			}
		}
		m.mu.Unlock()
	}
}

// SetEngine 实现 textinput.EngineController：全局切换 + 当前上下文同步。
// 异步投递（UI 不等待 D-Bus）；缓存立即更新供菜单显示。
func (m *Method) SetEngine(id string) error {
	if id == "" {
		return fmt.Errorf("ibus: 引擎名为空")
	}
	m.mu.Lock()
	conn := m.conn
	if conn != nil {
		m.eng, m.engineSet = id, true
		if isKeyboardEngine(id) {
			m.lastKeyboard = id
		} else {
			m.lastIME = id
		}
	}
	m.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("ibus: 未连接私有总线")
	}
	m.post(func() { m.doSetEngine(id) })
	return nil
}

// doSetEngine 在 worker 执行全局/上下文引擎切换。
func (m *Method) doSetEngine(id string) {
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	// 先置期望模式：SetEngine 期间引擎可能立即注册 InputMode 属性，
	// 信号随后的 pump 才能激活中文模式。
	m.wantInputMode = !isKeyboardEngine(id)
	m.modeApplied = false
	m.mu.Unlock()
	if conn == nil {
		return
	}
	rep, err := conn.Call(ibusService, ibusPath, ibusIface, "SetGlobalEngine", id)
	if err != nil {
		m.mu.Lock()
		m.lastErr = err
		m.mu.Unlock()
		tracef("SetGlobalEngine(%s) 失败: %v", id, err)
		return
	}
	rep.Release()
	m.mu.Lock()
	m.eng, m.engineSet = id, true
	if isKeyboardEngine(id) {
		m.lastKeyboard = id
		m.wantInputMode, m.modeApplied = false, false
	} else {
		m.lastIME = id
		m.wantInputMode, m.modeApplied = true, false
	}
	m.mu.Unlock()
	if ctx != "" {
		conn.Call(ibusService, ctx, icIface, "SetEngine", id)
	}
}

// Toggle 实现 textinput.EngineController：等价 Ctrl+Space（InputMode 中/英
// 或从键盘引擎切回最近 IME）。
func (m *Method) Toggle() error {
	m.triggerToggle()
	return nil
}

var _ textinput.EngineController = (*Method)(nil)
