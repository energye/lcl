//go:build windows

package host

import (
	"sync"
	"syscall"

	"github.com/energye/lcl/wg/textinput"
)

// TextInputSink 由容器实现：接收/清空平台化输入会话（迁移 A/B）。
type TextInputSink interface {
	SetTextInputSession(sess *textinput.Session)
}

// 进程内服务池：每 UI 线程一个输入服务（TSF 线程管理器是线程级资源），
// 每个窗口一个会话。LCL 当前单 UI 线程，但按线程标识建模以便未来原生宿主。
var (
	tiPool         textinput.Pool
	tiMu           sync.Mutex
	tiHosts        = map[uintptr]*Binder{}
	tiHub          = hubHost{}
	pGetTIThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

func currentThreadID() uintptr {
	id, _, _ := pGetTIThreadID.Call()
	return id
}

// hubHost 把共享服务接到各窗口 Backer（按 winID 查宿主缩放）。
type hubHost struct{}

func (hubHost) Scale(winID uintptr) float32 {
	tiMu.Lock()
	b := tiHosts[winID]
	tiMu.Unlock()
	if b == nil || b.host == nil {
		return 1
	}
	return b.host.Scale()
}

// RequestFrame 无需额外帧：Client 编辑会经 OnChanged 置脏并请求帧。
func (hubHost) RequestFrame() {}

// EnableTextInput 启用平台化输入服务（线程级共享），并关闭旧的 IMM 平台层。
//
// 迁移期开关：容器按 WG_TEXTINPUT 选择后端；旧 IMEBridge 保留供回退与
// 合成诊断（formtest）。
func (b *Binder) EnableTextInput(m textinput.Method) error {
	if m == nil || b.hwnd == 0 {
		return nil
	}
	tiMu.Lock()
	tiHosts[b.hwnd] = b
	tiMu.Unlock()
	tid := currentThreadID()
	svc, err := tiPool.Acquire(tid, tiHub, m)
	if err != nil {
		b.unregisterTIHost()
		return err
	}
	sess, err := svc.Attach(b.hwnd)
	if err != nil {
		b.unregisterTIHost()
		tiPool.Release(tid)
		return err
	}
	b.tiSvc, b.tiSess, b.tiThread = svc, sess, tid
	b.router.SetIME(nil, nil)
	if s, ok := b.sink.(TextInputSink); ok {
		s.SetTextInputSession(sess)
	}
	return nil
}

func (b *Binder) unregisterTIHost() {
	tiMu.Lock()
	delete(tiHosts, b.hwnd)
	tiMu.Unlock()
}

// disableTextInput 注销窗口会话并归还线程服务引用（Uninstall 时调用）。
func (b *Binder) disableTextInput() {
	if b.tiSvc == nil {
		return
	}
	b.tiSvc.Detach(b.hwnd)
	b.unregisterTIHost()
	tiPool.Release(b.tiThread)
	b.tiSvc, b.tiSess = nil, nil
	if s, ok := b.sink.(TextInputSink); ok {
		s.SetTextInputSession(nil)
	}
}
