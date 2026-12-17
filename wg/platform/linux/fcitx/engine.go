//go:build linux

package fcitx

// Fcitx5 引擎控制器（textinput.EngineController）：列表/当前/切换/激活。
// 协议：Controller1.AvailableInputMethods → a(ssssssb)
//（uniqueName, name, ?, addon, language, ?, enabled）。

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

// Engines 实现 textinput.EngineController。
func (m *Method) Engines() []textinput.Engine {
	m.mu.Lock()
	err := m.ensureConnLocked()
	conn := m.conn
	m.mu.Unlock()
	if err != nil || conn == nil {
		return nil
	}
	rep, callErr := conn.Call(service, ctlPath, ctlIface, "AvailableInputMethods")
	if callErr != nil {
		m.engineErr(callErr)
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
	return out
}

// CurrentEngine 实现 textinput.EngineController（优先本地信号缓存）。
func (m *Method) CurrentEngine() string {
	m.mu.Lock()
	eng := m.engine
	conn := m.conn
	m.mu.Unlock()
	if eng != "" {
		return eng
	}
	if conn == nil {
		return ""
	}
	rep, err := conn.Call(service, ctlPath, ctlIface, "CurrentInputMethod")
	if err != nil {
		m.engineErr(err)
		return ""
	}
	args := rep.Args()
	rep.Release()
	if len(args) > 0 {
		s, _ := args[0].(string)
		return s
	}
	return ""
}

// SetEngine 实现 textinput.EngineController（全局切换，热生效于后续按键）。
func (m *Method) SetEngine(id string) error {
	if id == "" {
		return fmt.Errorf("fcitx: 引擎名为空")
	}
	m.mu.Lock()
	err := m.ensureConnLocked()
	conn := m.conn
	m.mu.Unlock()
	if err != nil {
		return err
	}
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	rep, callErr := conn.Call(service, ctlPath, ctlIface, "SetCurrentIM", id)
	if callErr != nil {
		m.engineErr(callErr)
		return callErr
	}
	rep.Release()
	tracef("set engine %s", id)
	return nil
}

// Toggle 实现 textinput.EngineController（激活/停用切换）。
func (m *Method) Toggle() error {
	m.mu.Lock()
	err := m.ensureConnLocked()
	conn := m.conn
	m.mu.Unlock()
	if err != nil {
		return err
	}
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	rep, callErr := conn.Call(service, ctlPath, ctlIface, "Toggle")
	if callErr != nil {
		m.engineErr(callErr)
		return callErr
	}
	rep.Release()
	return nil
}

var _ textinput.EngineController = (*Method)(nil)
