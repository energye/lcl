//go:build linux

package ibus

// IBus 输入属性与候选控制（textinput.PropertyController /
// textinput.CandidateController）。

import (
	"fmt"

	"github.com/energye/lcl/wg/textinput"
)

// updateProps 累积 RegisterProperties（replace=true）或 UpdateProperty。
func (m *Method) updateProps(args []any, replace bool) {
	if len(args) < 1 {
		return
	}
	lf, ok := args[0].([]any)
	if !ok || len(lf) < 3 {
		return
	}
	items, _ := lf[2].([]any)
	parsed := make([]textinput.Property, 0, len(items))
	for _, it := range items {
		if p, ok := parseProp(it); ok {
			parsed = append(parsed, p)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if replace {
		m.props = parsed
		return
	}
	for _, p := range parsed {
		found := false
		for i := range m.props {
			if m.props[i].ID == p.ID {
				m.props[i] = p
				found = true
				break
			}
		}
		if !found {
			m.props = append(m.props, p)
		}
	}
}

// parseProp 解析一个 IBusProperty 结构：
// [tag, a{sv}, id, 0, IBusText(label), icon, IBusText(tooltip), vis, enabled,
//
//	state, IBusPropList(sub), IBusText(symbol)]。
func parseProp(v any) (textinput.Property, bool) {
	f, ok := v.([]any)
	if !ok || len(f) < 9 {
		return textinput.Property{}, false
	}
	id, _ := f[2].(string)
	if id == "" {
		return textinput.Property{}, false
	}
	p := textinput.Property{ID: id, Label: ibusText(f[4])}
	p.Enabled, _ = f[8].(bool)
	if len(f) > 9 {
		if st, ok := f[9].(uint32); ok && st != 0 {
			p.Active = true
		}
	}
	return p, true
}

// activateInputModeOnce 引擎属性注册就绪后激活一次中文模式。
// libpinyin 等引擎初态为英文（InputMode 未激活），切到 IME 后必须显式
// PropertyActivate("InputMode",0) 才进入中文输入（GTK/Qt 同语义）。
func (m *Method) activateInputModeOnce() {
	m.mu.Lock()
	need := m.wantInputMode && !m.modeApplied
	conn, ctx := m.conn, m.ctx
	if need {
		m.modeApplied = true
	}
	m.mu.Unlock()
	if need && conn != nil && ctx != "" {
		conn.Call(ibusService, ctx, icIface, "PropertyActivate", "InputMode", uint32(0))
		tracef("input mode -> 中文（属性就绪后激活）")
	}
}

// Properties 实现 textinput.PropertyController。
// 默认能力位不请求属性（属性 UI 归 IBus 面板/桌面顶栏），返回空列表；
// 外部若强制能力位，仍可在缓存中出现。
func (m *Method) Properties() []textinput.Property {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]textinput.Property, len(m.props))
	copy(out, m.props)
	return out
}

// ActivateProperty 实现 textinput.PropertyController（异步投递）。
func (m *Method) ActivateProperty(id string) error {
	if id == "" {
		return fmt.Errorf("ibus: 属性名为空")
	}
	m.mu.Lock()
	ready := m.conn != nil && m.ctx != ""
	m.mu.Unlock()
	if !ready {
		return fmt.Errorf("ibus: 未连接")
	}
	m.post(func() {
		m.mu.Lock()
		conn, ctx := m.conn, m.ctx
		m.mu.Unlock()
		if conn == nil || ctx == "" {
			return
		}
		rep, err := conn.Call(ibusService, ctx, icIface, "PropertyActivate", id, uint32(0))
		if err != nil {
			tracef("PropertyActivate(%s) 失败: %v", id, err)
			return
		}
		rep.Release()
	})
	return nil
}

// PrevPage 实现 textinput.CandidateController：IBus 的翻页由面板侧
// 处理（客户端只有 PageUp/PageDown 信号），无可调用方法。
func (m *Method) PrevPage() error { return fmt.Errorf("ibus: 翻页由面板处理") }

// NextPage 实现 textinput.CandidateController（同上）。
func (m *Method) NextPage() error { return fmt.Errorf("ibus: 翻页由面板处理") }

// SelectCandidate 实现 textinput.CandidateController（等价左键点击）。
func (m *Method) SelectCandidate(index int) error {
	return m.ClickCandidate(index, 1, 0)
}

// ClickCandidate 实现 textinput.CandidateController（异步投递）。
func (m *Method) ClickCandidate(index, button, state int) error {
	m.mu.Lock()
	ready := m.conn != nil && m.ctx != ""
	m.mu.Unlock()
	if !ready {
		return fmt.Errorf("ibus: 未连接")
	}
	m.post(func() {
		m.mu.Lock()
		conn, ctx := m.conn, m.ctx
		m.mu.Unlock()
		if conn == nil || ctx == "" {
			return
		}
		rep, err := conn.Call(ibusService, ctx, icIface, "CandidateClicked",
			uint32(index), uint32(button), uint32(state))
		if err != nil {
			tracef("CandidateClicked 失败: %v", err)
			return
		}
		rep.Release()
	})
	return nil
}

var _ textinput.PropertyController = (*Method)(nil)
var _ textinput.CandidateController = (*Method)(nil)
