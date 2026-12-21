//go:build linux

package ibus

// 异步执行器：所有 IBus D-Bus 调用只在 worker goroutine 上执行。
//
// 成熟框架语义（GTK3 ibusimcontext.c）：按键 ProcessKeyEvent 异步；
// 客户端乐观消费按键，引擎未消费时经 ForwardKeyEvent 原样回送键链；
// 组合/提交信号切回 UI 线程驱动 Client。UI 线程永不等待 D-Bus。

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

// worker 串行执行 D-Bus 命令并周期泵入站信号。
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
			m.closeConn()
			return
		}
	}
}

// post 投递一条命令（非阻塞；队列满丢弃并记 trace，绝不阻塞 UI）。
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

// postUI 把回调切回 UI 线程（Host 未实现 HostUIA 时退化为直接执行）。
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

// closeConn 在 worker 退出时关闭连接。
func (m *Method) closeConn() {
	m.mu.Lock()
	c := m.conn
	m.conn, m.ctx = nil, ""
	m.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

// currentFocused 返回当前聚焦 Client 与窗口（调用方在 UI 线程使用）。
func (m *Method) currentFocused() (textinput.Client, uintptr) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.focused, m.focusedWin
}
