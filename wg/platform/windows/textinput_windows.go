//go:build windows

package windows

import (
	"sync"
	"syscall"

	"github.com/energye/lcl/wg/textinput"
)

// 进程内服务池：每 UI 线程一个输入服务（TSF 线程管理器是线程级资源），
// 每个窗口一个会话。LCL 当前单 UI 线程，但按线程标识建模以便原生宿主。
var (
	tiPool         textinput.Pool
	tiMu           sync.Mutex
	tiHosts        = map[uintptr]*sessionHost{}
	tiHub          = hubHost{}
	pGetTIThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

// CurrentThreadID 返回当前 OS 线程 ID。
func CurrentThreadID() uintptr {
	id, _, _ := pGetTIThreadID.Call()
	return id
}

// sessionHost 是每窗的宿主侧信息（供 Client 读缩放）。
type sessionHost struct {
	scale func() float32
}

// hubHost 把共享服务接到各窗口宿主（按 winID 查宿主缩放）。
type hubHost struct{}

func (hubHost) Scale(winID uintptr) float32 {
	tiMu.Lock()
	h := tiHosts[winID]
	tiMu.Unlock()
	if h == nil || h.scale == nil {
		return 1
	}
	return h.scale()
}

// RequestFrame 无需额外帧：Client 编辑会经 OnChanged 置脏并请求帧。
func (hubHost) RequestFrame() {}

// TextInputSession 绑定一个窗口的输入法会话（服务线程级共享，会话窗口级）。
type TextInputSession struct {
	svc   *textinput.Service
	sess  *textinput.Session
	winID uintptr
	tid   uintptr
}

// Service 返回线程级输入服务。
func (t *TextInputSession) Service() *textinput.Service { return t.svc }

// Session 返回本窗会话。
func (t *TextInputSession) Session() *textinput.Session { return t.sess }

// Close 注销窗口会话并归还线程服务引用。
func (t *TextInputSession) Close() {
	if t == nil || t.svc == nil {
		return
	}
	t.svc.Detach(t.winID)
	tiMu.Lock()
	delete(tiHosts, t.winID)
	tiMu.Unlock()
	tiPool.Release(t.tid)
	t.svc, t.sess = nil, nil
}

// AttachTextInput 启用平台化输入服务（线程级共享，每窗一个会话）。
//
// scale 是宿主缩放查询（候选窗/组合窗定位与 DIP 换算用）。
func AttachTextInput(winID uintptr, m textinput.Method, scale func() float32) (*TextInputSession, error) {
	if m == nil || winID == 0 {
		return nil, nil
	}
	tid := CurrentThreadID()
	tiMu.Lock()
	tiHosts[winID] = &sessionHost{scale: scale}
	tiMu.Unlock()
	svc, err := tiPool.Acquire(tid, tiHub, m)
	if err != nil {
		tiMu.Lock()
		delete(tiHosts, winID)
		tiMu.Unlock()
		return nil, err
	}
	sess, err := svc.Attach(winID)
	if err != nil {
		tiMu.Lock()
		delete(tiHosts, winID)
		tiMu.Unlock()
		tiPool.Release(tid)
		return nil, err
	}
	return &TextInputSession{svc: svc, sess: sess, winID: winID, tid: tid}, nil
}
