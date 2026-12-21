//go:build linux

package fcitx

// 异步执行器：所有 fcitx D-Bus 调用只在 worker goroutine 上执行。
//
// 语义与 IBus 后端一致（GTK/Qt 输入法模块的异步模型）：UI 线程只投递
// 意图并乐观消费按键；未消费键经 ForwardKeyEvent 原样回送键链；
// 组合/提交信号切回 UI 线程驱动 Client。

import (
	"time"

	"github.com/energye/lcl/wg/textinput"
)

// ensureWorker 启动 IME worker（幂等）。
func (m *Method) ensureWorker() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.closed = false
	m.cmdq = make(chan func(), 256)
	m.stopq = make(chan struct{})
	m.workerWG.Add(1)
	m.mu.Unlock()
	go m.worker()
}

func (m *Method) worker() {
	defer m.workerWG.Done()
	tick := time.NewTicker(15 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case fn := <-m.cmdq:
			fn()
		case <-tick.C:
			m.pumpSignals()
		case <-m.stopq:
			m.closeAll()
			return
		}
	}
}

// post 投递一条命令（非阻塞；队列满丢弃并记 trace）。
func (m *Method) post(fn func()) bool {
	if fn == nil {
		return false
	}
	m.mu.Lock()
	ch, closed := m.cmdq, m.closed
	m.mu.Unlock()
	if ch == nil || closed {
		return false
	}
	select {
	case ch <- fn:
		return true
	default:
		tracef("worker 队列满，命令丢弃")
		return false
	}
}

// postUI 把回调切回 UI 线程。
func (m *Method) postUI(winID uintptr, fn func()) {
	if fn == nil {
		return
	}
	m.mu.Lock()
	h := m.host
	m.mu.Unlock()
	if u, ok := h.(textinput.HostUIA); ok {
		u.RunOnUI(winID, fn)
		return
	}
	fn()
}

// forwardKey 把输入法未消费的按键原样送回键链（UI 线程执行）。
func (m *Method) forwardKey(winID uintptr, in textinput.KeyInput) {
	m.mu.Lock()
	h := m.host
	m.mu.Unlock()
	if k, ok := h.(textinput.HostKeyForwarder); ok {
		k.ForwardKey(winID, in)
	}
}

// closeAll 在 worker 退出时销毁 IC 并关闭连接。
func (m *Method) closeAll() {
	m.mu.Lock()
	conn := m.conn
	var paths []string
	for _, b := range m.bindings {
		if b.path != "" {
			paths = append(paths, b.path)
		}
		b.path = ""
	}
	m.bindings = map[uintptr]*binding{}
	m.conn = nil
	m.ownerOK = false
	m.mu.Unlock()
	if conn != nil {
		for _, p := range paths {
			conn.Call(service, p, icIface, "DestroyIC")
		}
		conn.Close()
	}
}

// hideCandidates 关闭客户端候选面板（失焦/复位）。
func (m *Method) hideCandidates(winID uintptr) {
	m.mu.Lock()
	h := m.host
	m.mu.Unlock()
	if p, ok := h.(textinput.CandidatePopupHost); ok {
		p.ShowCandidates(winID, textinput.CandidatePopup{})
	}
}

// currentBinding 返回窗口绑定（UI 侧只读快照）。
func (m *Method) currentBinding(winID uintptr) *binding {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bindings[winID]
}
