//go:build linux

package fcitx

// Fcitx5 引擎控制器（textinput.EngineController）：列表/当前/切换/激活。
// 协议：Controller1.AvailableInputMethods → a(ssssssb)
//（uniqueName, name, ?, addon, language, ?, enabled）。
//
// 全部 D-Bus 调用在 worker 执行；UI 只读缓存。

import (
	"fmt"

	"github.com/energye/lcl/wg/textinput"
)

func (m *Method) engineErr(err error) {
	m.mu.Lock()
	m.lastErr = err
	m.mu.Unlock()
	tracef("engine err: %v", err)
}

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
	if err := m.ensureConn(); err != nil {
		return
	}
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	rep, callErr := conn.Call(service, ctlPath, ctlIface, "AvailableInputMethods")
	if callErr != nil {
		m.engineErr(callErr)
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
		f, _ := it.([]any)
		if len(f) < 5 {
			continue
		}
		id, _ := f[0].(string)
		name, _ := f[1].(string)
		lang, _ := f[4].(string)
		if id == "" {
			continue
		}
		out = append(out, textinput.Engine{ID: id, Name: name, Language: lang})
	}
	m.mu.Lock()
	m.engines = out
	m.mu.Unlock()
}

// CurrentEngine 实现 textinput.EngineController（优先本地信号缓存）。
func (m *Method) CurrentEngine() string {
	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng == "" {
		m.post(func() { m.refreshEngine() })
	}
	return eng
}

// refreshEngine 在 worker 查询 CurrentInputMethod 并更新缓存。
func (m *Method) refreshEngine() {
	if err := m.ensureConn(); err != nil {
		return
	}
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	rep, err := conn.Call(service, ctlPath, ctlIface, "CurrentInputMethod")
	if err != nil {
		m.engineErr(err)
		return
	}
	args := rep.Args()
	rep.Release()
	if len(args) > 0 {
		s, _ := args[0].(string)
		m.mu.Lock()
		m.engine = s
		m.mu.Unlock()
	}
}

// SetEngine 实现 textinput.EngineController（异步全局切换）。
func (m *Method) SetEngine(id string) error {
	if id == "" {
		return fmt.Errorf("fcitx: 引擎名为空")
	}
	m.mu.Lock()
	conn := m.conn
	if conn != nil {
		m.engine = id
	}
	m.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	m.post(func() {
		if err := m.doSetEngine(id); err != nil {
			m.engineErr(err)
		}
	})
	return nil
}

// doSetEngine 在 worker 执行全局引擎切换。
func (m *Method) doSetEngine(id string) error {
	if err := m.ensureConn(); err != nil {
		return err
	}
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	rep, callErr := conn.Call(service, ctlPath, ctlIface, "SetCurrentIM", id)
	if callErr != nil {
		return callErr
	}
	rep.Release()
	tracef("set engine %s", id)
	return nil
}

// Toggle 实现 textinput.EngineController（异步激活/停用切换）。
func (m *Method) Toggle() error {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	m.post(func() {
		if err := m.toggleNow(); err != nil {
			m.engineErr(err)
		}
	})
	return nil
}

// toggleNow 在 worker 执行 Controller1.Toggle。
func (m *Method) toggleNow() error {
	if err := m.ensureConn(); err != nil {
		return err
	}
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	rep, callErr := conn.Call(service, ctlPath, ctlIface, "Toggle")
	if callErr != nil {
		return callErr
	}
	rep.Release()
	return nil
}

var _ textinput.EngineController = (*Method)(nil)
