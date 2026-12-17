//go:build linux

package fcitx

// Fcitx5 输入法后端（textinput.Method/Binding/KeyFilter 实现）。
//
// 协议对标 fcitx5 dbusfrontend（5.0.14 源码实证）：
//   - 主总线 org.fcitx.Fcitx5，对象 /org/freedesktop/portal/inputmethod，
//     接口 org.fcitx.Fcitx.InputMethod1.CreateInputContext(a(ss))→(o,ay)；
//   - 每窗 IC 对象 /org/freedesktop/portal/inputcontext/<N>，接口
//     org.fcitx.Fcitx.InputContext1；IC 生命周期绑定本连接（断开即销毁）。
//   - 按键 ProcessKeyEvent(keyval,keycode,state,isRelease,time)→bool；
//     state 修饰位与 X11 掩码同值（Shift=1/Ctrl=4/Alt=8/Mod4=64）。
//   - 组合/提交经信号回推：CommitString / UpdateFormattedPreedit(a(si)i，
//     Underline=1<<3、HighLight=1<<4) / ForwardKey / DeleteSurroundingText /
//     CurrentIM(sss)。
//
// 加锁纪律：Client 回调（SetComposingRegion/Commit/Cancel/Insert）与总线泵
// 期间绝不持有 m.mu——回调会经容器再进 Session.SetCaret（重入 m.mu），
// 持锁必死锁（SIGQUIT 栈实证）。所有锁都是短临界区。
//
// 热启用：NameOwnerChanged(org.fcitx.Fcitx5) 看护——daemon 退出标记离线并
// 取消组合；daemon 重启后下一次按键/焦点自动重建 IC 并回放
// Focus/Capability/Caret（对齐 Qt/Chromium 的重连语义）。

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform/linux/dbus"
	"github.com/energye/lcl/wg/textinput"
)

const (
	service  = "org.fcitx.Fcitx5"
	imPath   = "/org/freedesktop/portal/inputmethod"
	imIface  = "org.fcitx.Fcitx.InputMethod1"
	icIface  = "org.fcitx.Fcitx.InputContext1"
	ctlPath  = "/controller"
	ctlIface = "org.fcitx.Fcitx.Controller1"
)

// CapabilityFlag（fcitx5 5.0.14 capabilityflags.h 实证）。
const (
	capPreedit          = 1 << 1
	capPassword         = 1 << 3
	capFormattedPreedit = 1 << 4
	capSurroundingText  = 1 << 6
	capKeyEventOrderFix = 1 << 37
)

const capBase = capPreedit | capFormattedPreedit | capSurroundingText | capKeyEventOrderFix

// TextFormatFlag（fcitx5 textformatflags.h 实证）。
const (
	formatUnderline = 1 << 3
	formatHighlight = 1 << 4
)

var traceOn = os.Getenv("WG_FCITX_TRACE") != ""

func tracef(format string, args ...any) {
	if traceOn {
		fmt.Fprintf(os.Stderr, "fcitx: "+format+"\n", args...)
	}
}

// displayString 返回本会话的 display 属性（影响 fcitx 客户端 UI 决策）。
func displayString() string {
	if d := os.Getenv("WAYLAND_DISPLAY"); d != "" {
		return "wayland:" + d
	}
	if d := os.Getenv("DISPLAY"); d != "" {
		return "x11:" + d
	}
	return ""
}

// Method 实现 textinput.Method + textinput.KeyFilter + CompositionState。
type Method struct {
	mu   sync.Mutex
	conn *dbus.Conn
	host textinput.Host

	display string
	ownerOK bool // org.fcitx.Fcitx5 是否在线

	bindings map[uintptr]*binding
	engine   string // 最近一次 CurrentIM 的 uniqueName

	lastErr error
}

// binding 是单窗口会话（IC）。
type binding struct {
	m     *Method
	winID uintptr
	path  string // IC 对象路径；空=未创建

	focused    textinput.Client
	focusedTyp textinput.InputType
	caret      geom.Rect
	caretOK    bool

	composing bool

	// 周边文本（去重缓存；SetSurroundingText）。
	surrounding    string
	surroundPos    uint32
	surroundAnchor uint32
	surroundOK     bool

	// ForwardKey 回传（daemon 要求把本键原样送引擎键链）。
	forwardKey     uint32
	forwardRelease bool
	forwardOK      bool
}

// Available 报告会话总线上 fcitx5 服务是否在线。
func Available() bool {
	c, err := dbus.OpenSession()
	if err != nil {
		return false
	}
	defer c.Close()
	rep, err := c.Call("org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "NameHasOwner", service)
	if err != nil {
		return false
	}
	args := rep.Args()
	rep.Release()
	if len(args) > 0 {
		v, _ := args[0].(bool)
		return v
	}
	return false
}

// New 创建 Fcitx5 后端（未连接；首次使用才连会话总线）。
func New() *Method {
	return &Method{display: displayString(), bindings: map[uintptr]*binding{}}
}

// LastError 返回最近一次错误（诊断用）。
func (m *Method) LastError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr
}

// Start 记录宿主并尝试连接会话总线；daemon 不在时保持惰性（热启用）。
func (m *Method) Start(host textinput.Host) error {
	m.mu.Lock()
	m.host = host
	m.mu.Unlock()
	_ = m.Prewarm()
	return nil
}

// Prewarm 预连接（失败不阻塞：daemon 可能后启动）。
func (m *Method) Prewarm() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ensureConnLocked()
}

// Stop 销毁全部 IC 并关闭连接。
func (m *Method) Stop() {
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

// Attach 创建窗口会话（IC 延迟到首次使用创建）。
func (m *Method) Attach(winID uintptr) (textinput.Binding, error) {
	b := &binding{m: m, winID: winID}
	m.mu.Lock()
	m.bindings[winID] = b
	m.mu.Unlock()
	return b, nil
}

// ensureConnLocked 建立会话总线连接并订阅看护信号（调用方持锁）。
func (m *Method) ensureConnLocked() error {
	if m.conn != nil {
		return nil
	}
	c, err := dbus.OpenSession()
	if err != nil {
		m.lastErr = err
		return err
	}
	_ = c.AddMatch(fmt.Sprintf("type='signal',interface='%s'", icIface))
	_ = c.AddMatch(fmt.Sprintf(
		"type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',member='NameOwnerChanged',arg0='%s'",
		service))
	m.conn = c
	m.ownerOK = m.nameHasOwnerLocked()
	tracef("会话总线已连接 owner=%v display=%q", m.ownerOK, m.display)
	return nil
}

// nameHasOwnerLocked 查询 fcitx5 服务是否在线。
func (m *Method) nameHasOwnerLocked() bool {
	if m.conn == nil {
		return false
	}
	rep, err := m.conn.Call("org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "NameHasOwner", service)
	if err != nil {
		return false
	}
	args := rep.Args()
	rep.Release()
	if len(args) > 0 {
		v, _ := args[0].(bool)
		return v
	}
	return false
}

// ensureIC 确保本窗 IC 存在；daemon 重启后自动重建并回放状态。
//
// 只做总线调用（无 Client 回调），可持锁执行。
func (m *Method) ensureIC(b *binding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureConnLocked(); err != nil {
		return err
	}
	if b.path != "" {
		return nil
	}
	if !m.ownerOK {
		m.ownerOK = m.nameHasOwnerLocked()
		if !m.ownerOK {
			return fmt.Errorf("fcitx5 未运行")
		}
	}
	rep, err := m.conn.Call(service, imPath, imIface, "CreateInputContext",
		[][2]string{{"program", "wg"}, {"display", m.display}})
	if err != nil {
		m.ownerOK = false
		m.lastErr = err
		return err
	}
	args := rep.Args()
	rep.Release()
	if len(args) == 0 {
		return fmt.Errorf("CreateInputContext 回复为空")
	}
	path, _ := args[0].(string)
	if path == "" {
		return fmt.Errorf("CreateInputContext 未返回路径")
	}
	b.path = path
	tracef("IC 创建 win=%d path=%s", b.winID, path)
	// 回放状态（daemon 重启重建后保持一致）。
	m.conn.Call(service, b.path, icIface, "SetCapability", capabilityFor(b.focusedTyp))
	if b.focused != nil {
		m.conn.Call(service, b.path, icIface, "FocusIn")
		m.pushCaretLocked(b)
	}
	return nil
}

// capabilityFor 按输入类型返回能力位（密码会话声明 Password 且不接引擎）。
func capabilityFor(t textinput.InputType) uint64 {
	if t == textinput.InputPassword {
		return capPassword
	}
	return capBase
}

// dropICs daemon 退出：标记离线并取消组合（Client 回调在锁外执行）。
func (m *Method) dropICs() {
	m.mu.Lock()
	var cancels []textinput.Client
	for _, b := range m.bindings {
		if b.path != "" && b.focused != nil && !b.focused.Value().Composing.IsEmpty() {
			cancels = append(cancels, b.focused)
		}
		b.path = ""
		b.composing = false
	}
	m.ownerOK = false
	m.mu.Unlock()
	for _, c := range cancels {
		c.CancelComposing()
	}
}

// drain 泵入站消息并分发（UI 线程；不持锁，回调可安全重入）。
func (m *Method) drain() {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	conn.Pump(func(msg *dbus.Reply) {
		name := msg.Member()
		path := msg.Path()
		if name == "NameOwnerChanged" {
			args := msg.Args()
			if len(args) >= 3 {
				s, _ := args[0].(string)
				newOwner, _ := args[2].(string)
				if s == service {
					if newOwner == "" {
						tracef("daemon 退出，离线")
						m.dropICs()
					} else {
						tracef("daemon 上线（下次交互重建）")
						m.mu.Lock()
						m.ownerOK = true
						m.mu.Unlock()
					}
				}
			}
			return
		}
		if path == "" {
			return
		}
		m.mu.Lock()
		var b *binding
		for _, bb := range m.bindings {
			if bb.path == path {
				b = bb
				break
			}
		}
		m.mu.Unlock()
		if b == nil {
			return
		}
		args := msg.Args()
		tracef("signal %s %v", name, clipArgs(args))
		m.handleSignal(b, name, args)
	})
}

func clipArgs(args []any) string {
	s := fmt.Sprintf("%v", args)
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}

// handleSignal 把 IC 信号映射为 Client 组合/提交（不持锁）。
func (m *Method) handleSignal(b *binding, name string, args []any) {
	m.mu.Lock()
	c := b.focused
	m.mu.Unlock()
	switch name {
	case "CommitString":
		if c == nil || len(args) < 1 {
			return
		}
		text, _ := args[0].(string)
		if text == "" {
			return
		}
		if !c.Value().Composing.IsEmpty() {
			c.CommitComposing(text)
		} else {
			c.InsertText(text)
		}
		m.mu.Lock()
		b.composing = false
		m.mu.Unlock()
	case "UpdateFormattedPreedit":
		if c == nil || len(args) < 2 {
			return
		}
		text := ""
		var clauses []textinput.CompositionClause
		off := 0
		if runs, ok := args[0].([]any); ok {
			for _, run := range runs {
				if kv, ok := run.([]any); ok && len(kv) >= 1 {
					rs, _ := kv[0].(string)
					if len(rs) > 0 {
						n := int32(len([]rune(rs)))
						kind := textinput.ClauseInput
						if f, ok := kv[1].(int32); ok && f&formatHighlight != 0 {
							kind = textinput.ClauseConverted
						}
						clauses = append(clauses, textinput.CompositionClause{
							Range: textinput.RangeOf(int32(off), int32(off)+n), Kind: kind})
						off += int(n)
						text += rs
					}
				}
			}
		}
		cursor := int32(-1)
		if v, ok := args[1].(int32); ok {
			cursor = v
		}
		if text == "" {
			if !c.Value().Composing.IsEmpty() {
				c.CancelComposing()
			}
			m.mu.Lock()
			b.composing = false
			m.mu.Unlock()
			return
		}
		v := c.Value()
		r := v.Composing
		if r.IsEmpty() {
			r = v.Selection
		}
		style := textinput.UnderlineStyle
		style.Cursor = int(cursor)
		style.Clauses = clauses
		c.SetComposingRegion(r, text, style)
		m.mu.Lock()
		b.composing = true
		m.mu.Unlock()
	case "ForwardKey":
		// daemon 要求把按键原样送达引擎键链：本键改走未消费路径。
		if len(args) >= 3 {
			kv, _ := args[0].(uint32)
			rel, _ := args[2].(bool)
			m.mu.Lock()
			b.forwardKey, b.forwardRelease, b.forwardOK = kv, rel, true
			m.mu.Unlock()
		}
	case "DeleteSurroundingText":
		if c == nil || len(args) < 2 {
			return
		}
		off, _ := args[0].(int32)
		size, _ := args[1].(uint32)
		if d, ok := c.(textinput.SurroundingTextDeleter); ok {
			d.DeleteSurroundingText(int(off), uint(size))
			tracef("delete surrounding off=%d size=%d", off, size)
		}
	case "CurrentIM":
		if len(args) >= 2 {
			if name, ok := args[1].(string); ok {
				m.mu.Lock()
				m.engine = name
				m.mu.Unlock()
				tracef("engine=%s", name)
			}
		}
	}
}

// pushCaret 上报光标（取锁入口）。
func (m *Method) pushCaret(b *binding) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushCaretLocked(b)
}

// pushCaretLocked 上报光标（客户区物理像素→屏幕坐标若宿主支持）。
//
// 调用方持 m.mu：宿主回调直读，不能再取锁（曾致 Focus 死锁）。
func (m *Method) pushCaretLocked(b *binding) {
	if b.path == "" || !b.caretOK {
		return
	}
	x, y := int(b.caret.Min.X), int(b.caret.Min.Y)
	if hs, ok := m.host.(textinput.HostScreen); ok && b.winID != 0 {
		if sx, sy, sok := hs.ScreenOrigin(b.winID); sok {
			x += sx
			y += sy
		}
	}
	m.conn.Call(service, b.path, icIface, "SetCursorRect",
		int32(x), int32(y), int32(b.caret.W()), int32(b.caret.H()))
}

// Focus 实现 textinput.Binding。
func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	m := b.m
	m.mu.Lock()
	b.focused, b.focusedTyp = c, t
	path := b.path
	m.mu.Unlock()
	if t == textinput.InputPassword {
		if path != "" {
			m.mu.Lock()
			conn := m.conn
			m.mu.Unlock()
			if conn != nil {
				conn.Call(service, path, icIface, "SetCapability", uint64(capPassword))
				conn.Call(service, path, icIface, "FocusOut")
			}
		}
		return nil
	}
	if err := m.ensureIC(b); err != nil {
		tracef("focus 失败: %v", err)
		return nil // daemon 缺席不阻塞焦点（热启用）
	}
	m.mu.Lock()
	conn := m.conn
	path = b.path
	m.mu.Unlock()
	conn.Call(service, path, icIface, "SetCapability", uint64(capBase))
	if _, err := conn.Call(service, path, icIface, "FocusIn"); err != nil {
		tracef("FocusIn 失败: %v", err)
	}
	m.pushCaret(b)
	m.drain()
	tracef("focus win=%d typ=%d ic=%s", b.winID, t, path)
	return nil
}

// Blur 实现 textinput.Binding。
func (b *binding) Blur() {
	m := b.m
	m.mu.Lock()
	b.focused = nil
	b.composing = false
	path := b.path
	conn := m.conn
	m.mu.Unlock()
	if path != "" && conn != nil {
		conn.Call(service, path, icIface, "FocusOut")
		m.drain()
	}
}

// SetCaret 实现 textinput.Binding（物理像素客户区矩形）。
func (b *binding) SetCaret(rect geom.Rect) {
	m := b.m
	m.mu.Lock()
	if rect == b.caret && b.caretOK {
		m.mu.Unlock()
		return
	}
	b.caret, b.caretOK = rect, true
	path := b.path
	m.mu.Unlock()
	if path != "" {
		m.pushCaret(b)
	}
}

// SetSurroundingText 实现 textinput.SurroundingTexter（去重后下发）。
func (b *binding) SetSurroundingText(text string, cursor, anchor int) {
	m := b.m
	m.mu.Lock()
	if b.surroundOK && b.surrounding == text &&
		b.surroundPos == uint32(cursor) && b.surroundAnchor == uint32(anchor) {
		m.mu.Unlock()
		return
	}
	b.surrounding, b.surroundPos, b.surroundAnchor, b.surroundOK =
		text, uint32(cursor), uint32(anchor), true
	path := b.path
	conn := m.conn
	m.mu.Unlock()
	if path == "" || conn == nil {
		return
	}
	tracef("surrounding %q cur=%d anchor=%d", text, cursor, anchor)
	conn.Call(service, path, icIface, "SetSurroundingText",
		text, uint32(cursor), uint32(anchor))
}

// Detach 实现 textinput.Binding。
func (b *binding) Detach() {}

// FilterKey 同步裁决按键（ProcessKeyEvent→bool，随后排空信号）。
func (m *Method) FilterKey(winID uintptr, in textinput.KeyInput) bool {
	m.mu.Lock()
	b := m.bindings[winID]
	if b == nil || b.focused == nil || b.focusedTyp == textinput.InputPassword {
		m.mu.Unlock()
		return false
	}
	m.mu.Unlock()
	if err := m.ensureIC(b); err != nil {
		return false
	}
	m.mu.Lock()
	conn := m.conn
	path := b.path
	b.forwardOK = false
	m.mu.Unlock()
	state := in.State &^ (1 << 30) // 去掉 IBus release 位；fcitx 用 isRelease 参数
	rep, err := conn.Call(service, path, icIface, "ProcessKeyEvent",
		in.KeyVal, in.KeyCode, state, !in.Down, uint32(time.Now().UnixMilli()))
	consumed := false
	if err == nil {
		args := rep.Args()
		rep.Release()
		if len(args) > 0 {
			if v, ok := args[0].(bool); ok {
				consumed = v
			}
		}
	} else {
		m.mu.Lock()
		m.lastErr = err
		m.mu.Unlock()
		tracef("ProcessKeyEvent 失败: %v", err)
		// daemon 消失（ServiceUnknown/断连）：标记离线并取消组合，
		// 下一次按键/焦点按 NameHasOwner 热重建。
		m.dropICs()
	}
	m.drain()
	m.mu.Lock()
	forwarded := b.forwardOK && b.forwardKey == in.KeyVal && b.forwardRelease == !in.Down
	m.mu.Unlock()
	if forwarded {
		return false // daemon 要求转发：本键回到引擎键链
	}
	return consumed
}

// Composing 报告组合状态（宿主按键路由用）。
func (m *Method) Composing(winID uintptr) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.bindings[winID]
	if b == nil {
		return false
	}
	return b.composing
}

var _ textinput.Method = (*Method)(nil)
var _ textinput.KeyFilter = (*Method)(nil)
var _ textinput.CompositionState = (*Method)(nil)
var _ textinput.SurroundingTexter = (*binding)(nil)
