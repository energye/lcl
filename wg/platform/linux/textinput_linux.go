//go:build linux

package linux

import (
	"sync"
	"syscall"

	"github.com/energye/lcl/wg/textinput"
)

// 进程内服务池：每 UI 线程一个输入服务，每窗口一个会话（与
// platform/windows 同构；Linux 双壳共用同一 IBus 后端）。
var (
	tiPool  textinput.Pool
	tiMu    sync.Mutex
	tiHosts = map[uintptr]*windowHost{}
)

// windowHost 是每窗宿主侧信息（候选定位/缩放/帧请求）。
type windowHost struct {
	scale  func() float32
	frame  func()
	origin func() (int, int, bool)
}

// hubHost 把池内共享服务接到各窗口宿主（按 winID 分发）。
type hubHost struct{}

// Scale 实现 textinput.Host。
func (hubHost) Scale(winID uintptr) float32 {
	tiMu.Lock()
	h := tiHosts[winID]
	tiMu.Unlock()
	if h == nil || h.scale == nil {
		return 1
	}
	return h.scale()
}

// RequestFrame 广播帧请求（IBus 组合/提交发生在 UI 线程按键调用链内，
// Client 编辑一般已经 OnChanged 置脏；这里兜底唤醒各窗出帧）。
func (hubHost) RequestFrame() {
	tiMu.Lock()
	hosts := make([]*windowHost, 0, len(tiHosts))
	for _, h := range tiHosts {
		hosts = append(hosts, h)
	}
	tiMu.Unlock()
	for _, h := range hosts {
		if h.frame != nil {
			h.frame()
		}
	}
}

// ScreenOrigin 实现 textinput.HostScreen（Wayland 无屏幕原点能力时返回 false）。
func (hubHost) ScreenOrigin(winID uintptr) (int, int, bool) {
	tiMu.Lock()
	h := tiHosts[winID]
	tiMu.Unlock()
	if h == nil || h.origin == nil {
		return 0, 0, false
	}
	return h.origin()
}

// TextInputHost 是壳侧每窗宿主回调（全部可选）。
type TextInputHost struct {
	ScaleFn  func() float32
	FrameFn  func()
	OriginFn func() (int, int, bool)
}

// TextInputSession 是窗口级输入会话（服务线程级共享，会话窗口级）。
type TextInputSession struct {
	svc   *textinput.Service
	sess  *textinput.Session
	winID uintptr
	tid   uintptr
}

// Service 返回线程级服务（按键过滤入口）。
func (t *TextInputSession) Service() *textinput.Service {
	if t == nil {
		return nil
	}
	return t.svc
}

// Session 返回底层会话（交给容器 SetTextInputSession）。
func (t *TextInputSession) Session() *textinput.Session {
	if t == nil {
		return nil
	}
	return t.sess
}

// Close 注销窗口会话并归还线程服务引用（最后一个窗口关闭才停后端）。
func (t *TextInputSession) Close() {
	if t == nil || t.svc == nil {
		return
	}
	t.sess.Detach()
	tiMu.Lock()
	delete(tiHosts, t.winID)
	tiMu.Unlock()
	tiPool.Release(t.tid)
	t.svc, t.sess = nil, nil
}

// currentThreadID 返回当前 OS 线程 ID。
func currentThreadID() uintptr {
	id, _, errno := syscall.Syscall(syscall.SYS_GETTID, 0, 0, 0)
	if errno != 0 {
		return 0
	}
	return id
}

// AttachTextInput 为窗口装配输入服务与会话（与 Windows AttachTextInput 同构）。
func AttachTextInput(winID uintptr, m textinput.Method, host TextInputHost) (*TextInputSession, error) {
	if m == nil || winID == 0 {
		return nil, nil
	}
	tid := currentThreadID()
	tiMu.Lock()
	tiHosts[winID] = &windowHost{scale: host.ScaleFn, frame: host.FrameFn, origin: host.OriginFn}
	tiMu.Unlock()
	svc, err := tiPool.Acquire(tid, hubHost{}, m)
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
