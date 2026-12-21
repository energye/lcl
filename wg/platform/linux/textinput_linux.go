//go:build linux

package linux

import (
	"sync"
	"syscall"

	"github.com/energye/lcl/wg/textinput"
)

// 进程内服务池：每 UI 线程一个输入服务，每窗口一个会话（与
// platform/windows 同构；Linux 双壳共用同一 IBus 后端）。
//
// 宿主状态按 UI 线程注册（threadHosts），窗口表生命周期与线程服务引用
// 绑定：最后一个窗口 Close 时整表移除。不再使用进程级 winID→host
// 全局表（原实现会在多壳/测试同进程时 winID 冲突，且关闭后容易残留）。
var (
	tiPool     textinput.Pool
	hostsMu    sync.Mutex
	hostsByTID = map[uintptr]*threadHosts{}
)

// windowHost 是每窗宿主侧信息（候选定位/缩放/帧请求/UI 投递/按键回送）。
type windowHost struct {
	scale      func() float32
	frame      func()
	origin     func() (int, int, bool)
	chrome     func() (int, int)
	ui         func(func())
	key        func(textinput.KeyInput)
	cand       func(winID uintptr, popup textinput.CandidatePopup)
	clientSide bool
	display    string
}

// threadHosts 是一个 UI 线程的窗口宿主表（refs=附着窗口数）。
type threadHosts struct {
	mu    sync.Mutex
	byWin map[uintptr]*windowHost
	refs  int
}

func (th *threadHosts) get(winID uintptr) *windowHost {
	th.mu.Lock()
	h := th.byWin[winID]
	th.mu.Unlock()
	return h
}

func (th *threadHosts) put(winID uintptr, h *windowHost) {
	th.mu.Lock()
	th.byWin[winID] = h
	th.mu.Unlock()
}

func (th *threadHosts) remove(winID uintptr) {
	th.mu.Lock()
	delete(th.byWin, winID)
	th.mu.Unlock()
}

func (th *threadHosts) snapshot() []*windowHost {
	th.mu.Lock()
	out := make([]*windowHost, 0, len(th.byWin))
	for _, h := range th.byWin {
		out = append(out, h)
	}
	th.mu.Unlock()
	return out
}

// hubHost 把池内共享服务接到本线程的窗口宿主表（按 winID 分发）。
type hubHost struct{ th *threadHosts }

// Scale 实现 textinput.Host。
func (h hubHost) Scale(winID uintptr) float32 {
	wh := h.th.get(winID)
	if wh == nil || wh.scale == nil {
		return 1
	}
	return wh.scale()
}

// RequestFrame 广播帧请求（IBus 组合/提交发生在 UI 线程按键调用链内，
// Client 编辑一般已经 OnChanged 置脏；这里兜底唤醒各窗出帧）。
func (h hubHost) RequestFrame() {
	for _, wh := range h.th.snapshot() {
		if wh.frame != nil {
			wh.frame()
		}
	}
}

// ScreenOrigin 实现 textinput.HostScreen（Wayland 无屏幕原点能力时返回 false）。
func (h hubHost) ScreenOrigin(winID uintptr) (int, int, bool) {
	wh := h.th.get(winID)
	if wh == nil || wh.origin == nil {
		return 0, 0, false
	}
	return wh.origin()
}

// RunOnUI 实现 textinput.HostUIA：把 IME 工作线程的回调切到 UI 线程。
func (h hubHost) RunOnUI(winID uintptr, fn func()) {
	if fn == nil {
		return
	}
	wh := h.th.get(winID)
	if wh != nil && wh.ui != nil {
		wh.ui(fn)
		return
	}
	fn()
}

// ForwardKey 实现 textinput.HostKeyForwarder：输入法未消费的键回到键链。
func (h hubHost) ForwardKey(winID uintptr, in textinput.KeyInput) {
	wh := h.th.get(winID)
	if wh == nil || wh.key == nil {
		return
	}
	if wh.ui != nil {
		wh.ui(func() { wh.key(in) })
		return
	}
	wh.key(in)
}

// ChromeOffset 实现 textinput.HostChrome：CSD 标题条偏移（surface 局部）。
func (h hubHost) ChromeOffset(winID uintptr) (int, int) {
	wh := h.th.get(winID)
	if wh == nil || wh.chrome == nil {
		return 0, 0
	}
	return wh.chrome()
}

// HostDisplay 实现 textinput.HostDisplay。
func (h hubHost) HostDisplay(winID uintptr) string {
	wh := h.th.get(winID)
	if wh == nil {
		return ""
	}
	return wh.display
}

// ClientSideCandidates 实现 textinput.HostClientSideCandidates。
func (h hubHost) ClientSideCandidates(winID uintptr) bool {
	wh := h.th.get(winID)
	return wh != nil && wh.clientSide
}

// ShowCandidates 实现 textinput.CandidatePopupHost：客户端候选面板。
func (h hubHost) ShowCandidates(winID uintptr, popup textinput.CandidatePopup) {
	wh := h.th.get(winID)
	if wh == nil || wh.cand == nil {
		return
	}
	run := func() { wh.cand(winID, popup) }
	if wh.ui != nil {
		wh.ui(run)
		return
	}
	run()
}

// TextInputHost 是壳侧每窗宿主回调（全部可选）。
type TextInputHost struct {
	ScaleFn  func() float32
	FrameFn  func()
	OriginFn func() (int, int, bool)
	// ChromeFn 返回客户区相对 surface 的偏移（CSD 标题条）。
	ChromeFn func() (int, int)
	// UIFn 把跨线程回调投递到 UI 线程（异步 IME 用；nil=直接执行）。
	UIFn func(func())
	// KeyFn 把输入法未消费的按键送回键链（ForwardKeyEvent）。
	KeyFn func(textinput.KeyInput)
	// CandFn 渲染客户端候选面板（fcitx ClientSideInputPanel）。
	CandFn func(winID uintptr, popup textinput.CandidatePopup)
	// ClientSide 声明是否客户端候选（Wayland=true；X11 用 fcitx 自身 UI）。
	ClientSide bool
	// Display 是后端显示标识（Wayland="wayland:<name>"，X11="x11:<DISPLAY>"）。
	Display string
}

// TextInputSession 是窗口级输入会话（服务线程级共享，会话窗口级）。
type TextInputSession struct {
	svc   *textinput.Service
	sess  *textinput.Session
	winID uintptr
	tid   uintptr
	th    *threadHosts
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

// releaseHost 注销窗口宿主并递减线程引用；最后一个窗口移除线程表。
func releaseHost(tid uintptr, th *threadHosts, winID uintptr) {
	if th == nil {
		return
	}
	th.remove(winID)
	hostsMu.Lock()
	th.refs--
	if th.refs <= 0 && hostsByTID[tid] == th {
		delete(hostsByTID, tid)
	}
	hostsMu.Unlock()
}

// Close 注销窗口会话并归还线程服务引用（最后一个窗口关闭才停后端）。
func (t *TextInputSession) Close() {
	if t == nil || t.svc == nil {
		return
	}
	t.sess.Detach()
	releaseHost(t.tid, t.th, t.winID)
	tiPool.Release(t.tid)
	t.svc, t.sess, t.th = nil, nil, nil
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
	hostsMu.Lock()
	th := hostsByTID[tid]
	if th == nil {
		th = &threadHosts{byWin: map[uintptr]*windowHost{}}
		hostsByTID[tid] = th
	}
	th.refs++
	hostsMu.Unlock()
	th.put(winID, &windowHost{
		scale: host.ScaleFn, frame: host.FrameFn, origin: host.OriginFn,
		chrome: host.ChromeFn, ui: host.UIFn, key: host.KeyFn,
		cand: host.CandFn, clientSide: host.ClientSide, display: host.Display,
	})
	svc, err := tiPool.Acquire(tid, hubHost{th: th}, m)
	if err != nil {
		releaseHost(tid, th, winID)
		return nil, err
	}
	sess, err := svc.Attach(winID)
	if err != nil {
		tiPool.Release(tid)
		releaseHost(tid, th, winID)
		return nil, err
	}
	return &TextInputSession{svc: svc, sess: sess, winID: winID, tid: tid, th: th}, nil
}
