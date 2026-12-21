//go:build linux

package fcitx

// Fcitx5 候选控制（textinput.CandidateController）。
//
// 服务端面板（classicui）语义：ic.PrevPage/NextPage/SelectCandidate 直接
// 驱动候选列表；点击映射为 SelectCandidate（fcitx 无按鼠标键点击 API）。
// 输入属性不走 D-Bus（fcitx 属性由框架自身 UI 管理），不实现
// PropertyController。

import (
	"fmt"

	"github.com/energye/lcl/wg/platform/linux/dbus"
	"github.com/energye/lcl/wg/textinput"
)

// focusedIC 返回当前聚焦窗口的 IC 连接快照。
func (m *Method) focusedIC() (*dbus.Conn, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bindings {
		if b.focused != nil && b.path != "" {
			return m.conn, b.path, m.conn != nil
		}
	}
	return nil, "", false
}

func (m *Method) candidateCall(method string, args ...any) error {
	m.post(func() {
		conn, path, ok := m.focusedIC()
		tracef("candidate %s ok=%v path=%s", method, ok, path)
		if !ok {
			return
		}
		rep, err := conn.Call(service, path, icIface, method, args...)
		if err != nil {
			tracef("candidate %s 失败: %v", method, err)
			return
		}
		rep.Release()
		m.pumpSignals()
	})
	return nil
}

// PrevPage 实现 textinput.CandidateController。
func (m *Method) PrevPage() error { return m.candidateCall("PrevPage") }

// NextPage 实现 textinput.CandidateController。
func (m *Method) NextPage() error { return m.candidateCall("NextPage") }

// SelectCandidate 实现 textinput.CandidateController。
func (m *Method) SelectCandidate(index int) error {
	return m.candidateCall("SelectCandidate", int32(index))
}

// ClickCandidate 实现 textinput.CandidateController（映射为选中）。
func (m *Method) ClickCandidate(index, button, state int) error {
	if button != 1 {
		return fmt.Errorf("fcitx: 仅左键点选候选")
	}
	return m.SelectCandidate(index)
}

var _ textinput.CandidateController = (*Method)(nil)
