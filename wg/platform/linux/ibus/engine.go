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

// Engines 实现 textinput.EngineController。
func (m *Method) Engines() []textinput.Engine {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return nil
	}
	rep, err := conn.Call(ibusService, ibusPath, ibusIface, "ListEngines")
	if err != nil {
		m.mu.Lock()
		m.lastErr = err
		m.mu.Unlock()
		tracef("ListEngines 失败: %v", err)
		return nil
	}
	args := rep.Args()
	rep.Release()
	if len(args) == 0 {
		return nil
	}
	list, _ := args[0].([]any)
	out := make([]textinput.Engine, 0, len(list))
	for _, it := range list {
		if e := parseEngineDesc(it); e.ID != "" {
			out = append(out, e)
		}
	}
	return out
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

// CurrentEngine 实现 textinput.EngineController（缓存优先，未知时查询
// daemon GlobalEngine）。
func (m *Method) CurrentEngine() string {
	m.mu.Lock()
	eng := m.eng
	conn := m.conn
	m.mu.Unlock()
	if eng != "" {
		return eng
	}
	if conn == nil {
		return ""
	}
	rep, err := conn.Call(ibusService, ibusPath, ibusIface, "GetGlobalEngine")
	if err != nil {
		return ""
	}
	args := rep.Args()
	rep.Release()
	if len(args) > 0 {
		return parseEngineDesc(args[0]).ID
	}
	return ""
}

// SetEngine 实现 textinput.EngineController：全局切换 + 当前上下文同步。
func (m *Method) SetEngine(id string) error {
	if id == "" {
		return fmt.Errorf("ibus: 引擎名为空")
	}
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	m.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("ibus: 未连接私有总线")
	}
	rep, err := conn.Call(ibusService, ibusPath, ibusIface, "SetGlobalEngine", id)
	if err != nil {
		return err
	}
	rep.Release()
	m.mu.Lock()
	m.eng, m.engineSet = id, true
	m.wantInputMode, m.modeApplied = true, false
	m.mu.Unlock()
	if ctx != "" {
		// 上下文同步 SetEngine；InputMode 由属性注册信号触发一次激活
		//（引擎实例化竞态，见 Method.handleSignal）。
		m.mu.Lock()
		conn2, ctxNow := m.conn, m.ctx
		m.mu.Unlock()
		if conn2 != nil && ctxNow != "" {
			conn2.Call(ibusService, ctxNow, icIface, "SetEngine", id)
		}
	}
	return nil
}

// Toggle 实现 textinput.EngineController：IBus 的激活开关由引擎快捷键
// （Ctrl+Space）在框架内部处理，应用侧无等价的全局方法——按 no-op 提供。
func (m *Method) Toggle() error { return nil }

var _ textinput.EngineController = (*Method)(nil)
