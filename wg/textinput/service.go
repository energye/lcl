package textinput

import (
	"errors"
	"sync"

	"github.com/energye/lcl/wg/geom"
)

// ErrDetached 表示会话已注销。
var ErrDetached = errors.New("textinput: session detached")

// Service 是每 UI 线程唯一的输入服务。
//
// 并发约定：所有方法都在 UI 线程调用；内部只对簿记加锁，平台与 Client
// 回调在锁外执行（回调可能重入宿主）。
type Service struct {
	mu       sync.Mutex
	host     Host
	method   Method
	sessions map[uintptr]*Session
	focused  *Session
	started  bool
}

// NewService 创建服务（method 必填）。
func NewService(h Host, m Method) *Service {
	if h == nil {
		h = nopHost{}
	}
	return &Service{host: h, method: m, sessions: map[uintptr]*Session{}}
}

type nopHost struct{}

func (nopHost) Scale(uintptr) float32 { return 1 }
func (nopHost) RequestFrame()         {}

// Start 初始化线程级后端（幂等）。
func (s *Service) Start() error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	s.started = true
	m := s.method
	s.mu.Unlock()
	if err := m.Start(s.host); err != nil {
		s.mu.Lock()
		s.started = false
		s.mu.Unlock()
		return err
	}
	return nil
}

// Prewarm 把 IME 初始化前移（时机契约见 Method.Prewarm）。
func (s *Service) Prewarm() error {
	if err := s.Start(); err != nil {
		return err
	}
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	return m.Prewarm()
}

// Attach 为窗口创建会话（同窗口幂等）。
func (s *Service) Attach(winID uintptr) (*Session, error) {
	if err := s.Start(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if sess := s.sessions[winID]; sess != nil {
		s.mu.Unlock()
		return sess, nil
	}
	m := s.method
	s.mu.Unlock()

	b, err := m.Attach(winID)
	if err != nil {
		return nil, err
	}
	sess := &Session{svc: s, winID: winID, bind: b}
	s.mu.Lock()
	if existing := s.sessions[winID]; existing != nil {
		s.mu.Unlock()
		b.Detach()
		return existing, nil
	}
	s.sessions[winID] = sess
	s.mu.Unlock()
	return sess, nil
}

// Detach 注销窗口会话：先取消组合，再释放平台资源。
func (s *Service) Detach(winID uintptr) {
	s.mu.Lock()
	sess := s.sessions[winID]
	delete(s.sessions, winID)
	var c Client
	if sess != nil {
		sess.dead = true
		c = sess.client
		sess.client = nil
		if s.focused == sess {
			s.focused = nil
		}
	}
	s.mu.Unlock()
	if sess == nil {
		return
	}
	sess.bind.Blur()
	if c != nil && !c.Value().Composing.IsEmpty() {
		c.CancelComposing()
	}
	sess.bind.Detach()
}

// HandleMessage 把原生窗口消息交给后端（Windows）。返回 true 表示已消费。
func (s *Service) HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if h, ok := m.(MessageHandler); ok {
		return h.HandleMessage(winID, msg, wParam, lParam)
	}
	return false
}

// HandleMessageAfterDefault 转发 DefWindowProc 之后的重摆位钩子。
func (s *Service) HandleMessageAfterDefault(winID uintptr, msg uint32, wParam, lParam uintptr) {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if h, ok := m.(PostMessageHandler); ok {
		h.HandleMessageAfterDefault(winID, msg, wParam, lParam)
	}
}

// Composing 报告窗口当前是否处于 IME 组合（宿主按键路由用）。
func (s *Service) Composing(winID uintptr) bool {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if h, ok := m.(CompositionState); ok {
		return h.Composing(winID)
	}
	return false
}

// TakeCommitChar 尝试吞掉一个系统补发的 WM_CHAR 码元。
func (s *Service) TakeCommitChar(winID uintptr, code uint16) bool {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if h, ok := m.(CommitCharSuppressor); ok {
		return h.TakeCommitChar(winID, code)
	}
	return false
}

// ClearSuppressed 清空补发抑制队列（新按键/新组合时调用）。
func (s *Service) ClearSuppressed(winID uintptr) {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if h, ok := m.(CommitCharSuppressor); ok {
		h.ClearSuppressed(winID)
	}
}

// Shutdown 注销全部会话并停止后端（UI 线程尾部调用）。
func (s *Service) Shutdown() {
	s.mu.Lock()
	ids := make([]uintptr, 0, len(s.sessions))
	for id := range s.sessions {
		ids = append(ids, id)
	}
	started := s.started
	s.started = false
	s.mu.Unlock()
	for _, id := range ids {
		s.Detach(id)
	}
	if started {
		s.method.Stop()
	}
}

// FocusedClient 返回当前聚焦的 Client（诊断用）。
func (s *Service) FocusedClient() Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.focused == nil {
		return nil
	}
	return s.focused.client
}

// Session 是单窗口的输入会话。
type Session struct {
	svc   *Service
	winID uintptr
	bind  Binding

	// 以下字段受 svc.mu 保护。
	client Client
	typ    InputType
	dead   bool
}

// WinID 返回会话所属窗口。
func (se *Session) WinID() uintptr { return se.winID }

// Client 返回当前 Client。
func (se *Session) Client() Client {
	se.svc.mu.Lock()
	defer se.svc.mu.Unlock()
	return se.client
}

// InputType 返回当前输入类型。
func (se *Session) InputType() InputType {
	se.svc.mu.Lock()
	defer se.svc.mu.Unlock()
	return se.typ
}

// Focus 把会话切到 c（跨窗口会自动失焦旧会话）。
//
// 焦点切换语义：旧 Client 的组合串取消（任务契约：失焦必须取消组合），
// 平台侧先 Blur 再 Focus 新文档/文本存储。
func (se *Session) Focus(c Client, t InputType) error {
	if c == nil {
		se.Blur()
		return nil
	}
	sv := se.svc
	sv.mu.Lock()
	if se.dead {
		sv.mu.Unlock()
		return ErrDetached
	}
	old := se.client
	oldTyp := se.typ
	prev := sv.focused
	se.client, se.typ = c, t
	sv.focused = se
	sv.mu.Unlock()

	if prev != nil && prev != se {
		prev.Blur()
	}
	if old == c && oldTyp == t {
		// 重复聚焦（重点击/键盘 enter）也重发 FocusIn：daemon 重启或
		// 输入源切换后仅靠缓存会永久失联，重发是 GTK/Qt 的自愈语义。
		return se.bind.Focus(c, t)
	}
	if old != nil && old != c {
		if !old.Value().Composing.IsEmpty() {
			old.CancelComposing()
		}
		se.bind.Blur()
	}
	return se.bind.Focus(c, t)
}

// Blur 失焦：结束平台组合并取消客户端组合串。
func (se *Session) Blur() {
	sv := se.svc
	sv.mu.Lock()
	c := se.client
	se.client = nil
	if sv.focused == se {
		sv.focused = nil
	}
	sv.mu.Unlock()
	if c == nil {
		return
	}
	se.bind.Blur()
	if !c.Value().Composing.IsEmpty() {
		c.CancelComposing()
	}
}

// SetCaret 上报光标矩形（DIP，客户区坐标）。
func (se *Session) SetCaret(r geom.Rect) {
	sv := se.svc
	sv.mu.Lock()
	dead := se.dead
	sv.mu.Unlock()
	if dead {
		return
	}
	se.bind.SetCaret(r)
}

// RefreshCaret 重发最近一次光标位置（X11 窗口移动/缩放后候选跟随）。
func (se *Session) RefreshCaret() {
	sv := se.svc
	sv.mu.Lock()
	dead := se.dead
	sv.mu.Unlock()
	if dead {
		return
	}
	if r, ok := se.bind.(CaretRefresher); ok {
		r.RefreshCaret()
	}
}

// SurroundingTexter 由后端实现：向输入法上报光标周边文本
// （IBus SetSurroundingText / fcitx SetSurroundingText）。
type SurroundingTexter interface {
	SetSurroundingText(text string, cursor, anchor int)
}

// CompositionResetter 由能主动复位引擎组合（不发 FocusOut、不清焦点）的
// 后端实现：窗口失活/输入法源切换时调用，引擎内部 preedit 与客户端组合
// 一同清掉，回焦后可直接继续输入。
type CompositionResetter interface {
	ResetComposition()
}

// ResetComposition 复位组合（后端支持时）；窗口失活路径使用。
func (s *Service) ResetComposition() {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if r, ok := m.(CompositionResetter); ok {
		r.ResetComposition()
	}
}

// WindowKeyboard 处理窗口级键盘焦点（Wayland wl_keyboard enter/leave）。
//
// enter 时按当前编辑语义重发 Focus（引擎/输入源切换后自愈）；
// leave 时只复位组合、保留引擎焦点（与 X11 FocusOut 同语义）。
func (s *Service) WindowKeyboard(winID uintptr, active bool) {
	s.mu.Lock()
	se := s.sessions[winID]
	if se == nil {
		s.mu.Unlock()
		return
	}
	c, typ := se.client, se.typ
	focused := s.focused == se
	m := s.method
	s.mu.Unlock()
	if !focused || c == nil {
		return
	}
	if active {
		_ = se.bind.Focus(c, typ)
		// wl_keyboard enter / 输入源切换后 text-input 状态全部失效，
		// 周边文本必须随 enable 重发（GTK/Qt 同语义）。
		se.SyncSurrounding()
		return
	}
	if r, ok := m.(CompositionResetter); ok {
		r.ResetComposition()
		return
	}
	se.bind.Blur()
}

// SetSurroundingText 下发周边文本（cursor/anchor 为窗口内 rune 位置）。
func (se *Session) SetSurroundingText(text string, cursor, anchor int) {
	sv := se.svc
	sv.mu.Lock()
	dead := se.dead
	sv.mu.Unlock()
	if dead {
		return
	}
	if t, ok := se.bind.(SurroundingTexter); ok {
		t.SetSurroundingText(text, cursor, anchor)
	}
}

// SyncSurrounding 从聚焦 Client 拉取周边文本并下发后端（Client 侧已按
// ±100 rune 窗口上报，选区为窗口内相对区间；未实现 Provider 时不动）。
func (se *Session) SyncSurrounding() {
	c := se.Client()
	if c == nil {
		return
	}
	if p, ok := c.(SurroundingSelectionProvider); ok {
		text, cursor, anchor, ok2 := p.SurroundingSelection()
		if !ok2 {
			return
		}
		se.SetSurroundingText(text, clampRuneIndex(cursor, text), clampRuneIndex(anchor, text))
		return
	}
	p, ok := c.(SurroundingTextProvider)
	if !ok {
		return
	}
	text, sel, ok2 := p.SurroundingText()
	if !ok2 {
		return
	}
	n := len([]rune(text))
	cursor := int(sel.End)
	if cursor < 0 {
		cursor = 0
	}
	if cursor > n {
		cursor = n
	}
	anchor := int(sel.Start)
	if anchor < 0 {
		anchor = 0
	}
	if anchor > n {
		anchor = n
	}
	se.SetSurroundingText(text, cursor, anchor)
}

// clampRuneIndex 把 rune 偏移钳制到 [0,len]。
func clampRuneIndex(i int, text string) int {
	if i < 0 {
		return 0
	}
	if n := len([]rune(text)); i > n {
		return n
	}
	return i
}

// Service 返回会话所属服务（上层取可选控制器用）。
func (se *Session) Service() *Service { return se.svc }

// EngineController 返回后端的引擎控制器（不支持时 nil）。
func (s *Service) EngineController() EngineController {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if ec, ok := m.(EngineController); ok {
		return ec
	}
	return nil
}

// PropertyController 返回后端的输入属性控制器（不支持时 nil）。
func (s *Service) PropertyController() PropertyController {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if pc, ok := m.(PropertyController); ok {
		return pc
	}
	return nil
}

// CandidateController 返回后端的候选控制器（不支持时 nil）。
func (s *Service) CandidateController() CandidateController {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if cc, ok := m.(CandidateController); ok {
		return cc
	}
	return nil
}

// Detach 注销本会话（等价 Service.Detach）。
func (se *Session) Detach() { se.svc.Detach(se.winID) }
