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
	"strings"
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
	// capClientSidePanel：客户端自绘候选（Wayland 下 GNOME 不显示 fcitx
	// 自身 面板时使用；fcitx dbusfrontend 依此发 UpdateClientSideUI）。
	capClientSidePanel = 1 << 39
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

// hostIsWayland 按宿主真实上报的 display（x11:/wayland:）判定。
// 不能用 WAYLAND_DISPLAY 环境变量：GNOME 会话里 X11 壳进程同样带有该
// 变量，会误把 X11 光标坐标当 surface 相对坐标（候选框错位根因）。
func hostIsWayland(host textinput.Host, win uintptr) bool {
	if h, ok := host.(textinput.HostDisplay); ok {
		if d := h.HostDisplay(win); d != "" {
			if strings.HasPrefix(d, "wayland:") {
				return true
			}
			if strings.HasPrefix(d, "x11:") {
				return false
			}
		}
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

// Method 实现 textinput.Method + textinput.KeyFilter + CompositionState。
type Method struct {
	mu   sync.Mutex
	conn *dbus.Conn
	host textinput.Host

	// 异步 worker（UI 线程只投递命令，D-Bus 全部在 worker 执行）。
	started  bool
	closed   bool
	cmdq     chan func()
	stopq    chan struct{}
	workerWG sync.WaitGroup

	display string
	ownerOK bool // org.fcitx.Fcitx5 是否在线

	bindings map[uintptr]*binding
	engine   string // 最近一次 CurrentIM 的 uniqueName
	engines  []textinput.Engine

	lastErr error

	// Ctrl+Space 局部触发器（GNOME Wayland 下 fcitx 无全局抓键；
	// 直连 D-Bus 的 embedder 必须自己实现，成熟框架同语义）。
	triggerDown bool

	// inflight/fwdPending：ProcessKeyEvent 在途键与 ForwardKey 信号匹配。
	inflight   *fcitxInflight
	fwdPending bool
}

// 按键状态位（IBusModifierType 口径，与 X11 binder 映射一致）。
const (
	ibusModControl = 1 << 2
	ibusModMod1    = 1 << 3
	ibusModMod4    = 1 << 6
	keySpaceVal    = 0x20
)

// binding 是单窗口会话（IC）。
type binding struct {
	m       *Method
	winID   uintptr
	path    string // IC 对象路径；空=未创建
	display string // fcitx display（wayland:<name> / x11:<DISPLAY>）

	focused    textinput.Client
	focusedTyp textinput.InputType
	caret      geom.Rect
	caretOK    bool

	composing bool
	// activated 记录本 IC 是否已显式 Activate（每 IC 只做一次：每次
	// Focus 重激活会把用户已切的英文模式重置回默认中文）。
	activated bool

	// 周边文本（去重缓存；SetSurroundingText）。
	surrounding    string
	surroundPos    uint32
	surroundAnchor uint32
	surroundOK     bool
}

// fcitxInflight 是一次等待 ProcessKeyEvent 回复的按键。
type fcitxInflight struct {
	win uintptr
	key textinput.KeyInput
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

// Start 记录宿主并异步连接会话总线；daemon 不在时保持惰性（热启用）。
func (m *Method) Start(host textinput.Host) error {
	m.mu.Lock()
	m.host = host
	m.mu.Unlock()
	m.ensureWorker()
	m.post(func() { _ = m.ensureConn() })
	return nil
}

// isExplicitFcitx 显式选择 fcitx 后端（WG_IME=fcitx|fcitx5）。
func isExplicitFcitx() bool {
	v := os.Getenv("WG_IME")
	return v == "fcitx" || v == "fcitx5"
}

// activateExplicit 显式选择 fcitx 时激活 daemon。必须在聚焦 IC 建立后
// 调用（无 IC 的 Activate 不生效；GNOME Wayland 下 fcitx 的全局激活
// 热键被桌面占用→未激活时按键原样落盘=用户“有时完全没作用”的根因）。
func (m *Method) activateExplicit() {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	rep, err := conn.Call(service, ctlPath, ctlIface, "Activate")
	if err != nil {
		tracef("显式 WG_IME=fcitx 激活失败: %v", err)
		return
	}
	rep.Release()
	m.pumpSignals()
	tracef("已激活 fcitx")
}

// Prewarm 预连接（异步，失败不阻塞：daemon 可能后启动）。
func (m *Method) Prewarm() error {
	m.post(func() { _ = m.ensureConn() })
	return nil
}

// Stop 停止 worker 并销毁全部 IC（worker 内关闭连接）。
func (m *Method) Stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	m.started = false
	m.closed = true
	stop := m.stopq
	m.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	m.workerWG.Wait()
}

// Attach 创建窗口会话（IC 延迟到首次使用创建）。
func (m *Method) Attach(winID uintptr) (textinput.Binding, error) {
	m.mu.Lock()
	display := m.display
	host := m.host
	m.mu.Unlock()
	if h, ok := host.(textinput.HostDisplay); ok {
		if d := h.HostDisplay(winID); d != "" {
			display = d
		}
	}
	b := &binding{m: m, winID: winID, display: display}
	m.mu.Lock()
	m.bindings[winID] = b
	m.mu.Unlock()
	return b, nil
}

// ensureConn 建立会话总线连接并订阅看护信号（worker 调用，不持锁调 D-Bus）。
func (m *Method) ensureConn() error {
	m.mu.Lock()
	if m.conn != nil {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()
	c, err := dbus.OpenSession()
	if err != nil {
		m.mu.Lock()
		m.lastErr = err
		m.mu.Unlock()
		return err
	}
	_ = c.AddMatch(fmt.Sprintf("type='signal',interface='%s'", icIface))
	_ = c.AddMatch(fmt.Sprintf(
		"type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',member='NameOwnerChanged',arg0='%s'",
		service))
	owner := nameHasOwner(c)
	m.mu.Lock()
	m.conn = c
	m.ownerOK = owner
	m.mu.Unlock()
	tracef("会话总线已连接 owner=%v display=%q", owner, m.display)
	return nil
}

// dropConn 关闭并清空会话总线连接（总线死亡/不可恢复错误后重建）。
func (m *Method) dropConn() {
	m.mu.Lock()
	c := m.conn
	m.conn = nil
	m.ownerOK = false
	m.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

// nameHasOwner 查询 fcitx5 服务是否在线（不持 m.mu）。
func nameHasOwner(c *dbus.Conn) bool {
	if c == nil {
		return false
	}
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

// ensureIC 确保本窗 IC 存在；daemon 重启后自动重建并回放状态。
//
// worker 调用；D-Bus 期间不持 m.mu（UI 快照读取不被阻塞）。
func (m *Method) ensureIC(b *binding) error {
	m.mu.Lock()
	conn := m.conn
	path := b.path
	owner := m.ownerOK
	focused := b.focused
	focusedTyp := b.focusedTyp
	caretOK := b.caretOK
	caret := b.caret
	m.mu.Unlock()
	if err := m.ensureConn(); err != nil {
		return err
	}
	m.mu.Lock()
	conn = m.conn
	owner = m.ownerOK
	m.mu.Unlock()
	if path != "" {
		return nil
	}
	if conn == nil {
		return fmt.Errorf("fcitx: 无会话总线")
	}
	if !owner {
		owner = nameHasOwner(conn)
		if !owner {
			m.mu.Lock()
			m.ownerOK = false
			m.mu.Unlock()
			return fmt.Errorf("fcitx5 未运行")
		}
		m.mu.Lock()
		m.ownerOK = true
		m.mu.Unlock()
	}
	rep, err := conn.Call(service, imPath, imIface, "CreateInputContext",
		[][2]string{{"program", "wg"}, {"display", b.display}})
	if err != nil {
		m.mu.Lock()
		m.ownerOK = false
		m.lastErr = err
		m.mu.Unlock()
		m.dropConn()
		return err
	}
	args := rep.Args()
	rep.Release()
	if len(args) == 0 {
		return fmt.Errorf("CreateInputContext 回复为空")
	}
	path, _ = args[0].(string)
	if path == "" {
		return fmt.Errorf("CreateInputContext 未返回路径")
	}
	m.mu.Lock()
	b.path = path
	b.activated = false // 新 IC：允许下一次 Focus 激活一次
	m.mu.Unlock()
	tracef("IC 创建 win=%d path=%s", b.winID, path)
	// 回放状态（daemon 重启重建后保持一致）。
	conn.Call(service, path, icIface, "SetCapability", m.capabilityFor(b.winID, focusedTyp))
	m.mu.Lock()
	surroundOK := b.surroundOK
	surrounding, surroundPos, surroundAnchor := b.surrounding, b.surroundPos, b.surroundAnchor
	m.mu.Unlock()
	if surroundOK {
		conn.Call(service, path, icIface, "SetSurroundingText", surrounding, surroundPos, surroundAnchor)
	}
	if focused != nil {
		conn.Call(service, path, icIface, "FocusIn")
		if caretOK {
			x, y := int(caret.Min.X), int(caret.Min.Y)
			if hs, ok := m.host.(textinput.HostScreen); ok && b.winID != 0 {
				if sx, sy, sok := hs.ScreenOrigin(b.winID); sok {
					x += sx
					y += sy
				}
			}
			conn.Call(service, path, icIface, "SetCursorRect",
				int32(x), int32(y), int32(caret.W()), int32(caret.H()))
		}
		// 新 IC（daemon 重启）初态 inactive：重建后立即激活一次，
		// 否则按键直通直到用户换焦点。
		m.mu.Lock()
		needActivate := !b.activated
		if needActivate {
			b.activated = true
		}
		m.mu.Unlock()
		if needActivate {
			m.activateExplicit()
		}
	}
	return nil
}

// capabilityFor 按输入类型/宿主返回能力位（密码会话声明 Password 且不接引擎）。
func (m *Method) capabilityFor(winID uintptr, t textinput.InputType) uint64 {
	if t == textinput.InputPassword {
		return capPassword
	}
	caps := uint64(capBase)
	m.mu.Lock()
	host := m.host
	m.mu.Unlock()
	if h, ok := host.(textinput.HostClientSideCandidates); ok && h.ClientSideCandidates(winID) {
		// Wayland：fcitx 自身面板不可见，声明客户端候选面板。
		caps |= capClientSidePanel
	}
	return caps
}

// dropICs daemon 退出：标记离线并取消组合（Client 回调切回 UI）。
func (m *Method) dropICs() {
	m.mu.Lock()
	var cancels []struct {
		c   textinput.Client
		win uintptr
	}
	for _, b := range m.bindings {
		if b.focused != nil {
			cancels = append(cancels, struct {
				c   textinput.Client
				win uintptr
			}{b.focused, b.winID})
		}
		b.path = ""
		b.composing = false
		b.activated = false
	}
	m.ownerOK = false
	m.mu.Unlock()
	for _, it := range cancels {
		c, win := it.c, it.win
		m.postUI(win, func() {
			if !c.Value().Composing.IsEmpty() {
				c.CancelComposing()
			}
		})
	}
}

// pumpSignals 泵入站消息并分发（worker 线程；Client 回调经 postUI）。
func (m *Method) pumpSignals() {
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

// handleSignal 把 IC 信号映射为 Client 组合/提交（worker；回调经 postUI）。
func (m *Method) handleSignal(b *binding, name string, args []any) {
	m.mu.Lock()
	c := b.focused
	win := b.winID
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
		m.postUI(win, func() {
			if cur := m.currentBinding(win); cur != b || b.focused != c {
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
		})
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
		m.postUI(win, func() {
			if cur := m.currentBinding(win); cur != b || b.focused != c {
				return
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
		})
	case "ForwardKey":
		// daemon 要求把按键原样送达引擎键链：优先匹配在途键（保留
		// keycode），迟到信号按信号参数直接回送。
		if len(args) < 3 {
			return
		}
		kv, _ := args[0].(uint32)
		st, _ := args[1].(uint32)
		rel, _ := args[2].(bool)
		m.mu.Lock()
		inf := m.inflight
		if inf != nil && inf.win == b.winID && inf.key.KeyVal == kv &&
			(inf.key.State&^(1<<30)) == (st&^(1<<30)) && inf.key.Down == !rel {
			m.fwdPending = true
			m.mu.Unlock()
			return
		}
		win := b.winID
		m.mu.Unlock()
		m.forwardKey(win, textinput.KeyInput{KeyVal: kv, State: st, Down: !rel})
	case "DeleteSurroundingText":
		if c == nil || len(args) < 2 {
			return
		}
		off, _ := args[0].(int32)
		size, _ := args[1].(uint32)
		m.postUI(win, func() {
			if cur := m.currentBinding(win); cur != b || b.focused != c {
				return
			}
			if d, ok := c.(textinput.SurroundingTextDeleter); ok {
				d.DeleteSurroundingText(int(off), uint(size))
				tracef("delete surrounding off=%d size=%d", off, size)
			}
		})
	case "CurrentIM":
		if len(args) >= 2 {
			if name, ok := args[1].(string); ok {
				m.mu.Lock()
				m.engine = name
				m.mu.Unlock()
				tracef("engine=%s", name)
			}
		}
	case "UpdateClientSideUI":
		// a(si)i a(si) a(si) a(ss) i i b b（fcitx dbusfrontend 源码实证）：
		// preedit, cursor, auxUp, auxDown, candidates(label,text), cursorIndex,
		// layoutHint, hasPrev, hasNext。
		if len(args) < 5 {
			return
		}
		var items []textinput.CandidateItem
		if list, ok := args[4].([]any); ok {
			for _, it := range list {
				f, ok := it.([]any)
				if !ok || len(f) < 2 {
					continue
				}
				label, _ := f[0].(string)
				text, _ := f[1].(string)
				if text == "" && label == "" {
					continue
				}
				items = append(items, textinput.CandidateItem{Label: label, Text: text})
			}
		}
		selected := 0
		if len(args) > 5 {
			if v, ok := args[5].(int32); ok {
				selected = int(v)
			}
		}
		layout, hasPrev, hasNext := 0, false, false
		if len(args) >= 6 {
			if v, ok := args[6].(int32); ok {
				layout = int(v)
			}
		}
		if len(args) >= 7 {
			hasPrev, _ = args[7].(bool)
		}
		if len(args) >= 8 {
			hasNext, _ = args[8].(bool)
		}
		auxUp := ""
		if len(args) >= 3 {
			auxUp = fcitxFormattedText(args[2])
		}
		auxDown := ""
		if len(args) >= 4 {
			auxDown = fcitxFormattedText(args[3])
		}
		m.mu.Lock()
		host := m.host
		caret, caretOK := b.caret, b.caretOK
		focused := b.focused != nil
		win := b.winID
		m.mu.Unlock()
		if !focused {
			return
		}
		if !caretOK {
			caret = geom.Rect{}
		}
		if h, ok := host.(textinput.CandidatePopupHost); ok {
			popup := textinput.CandidatePopup{
				Caret: caret, Items: items, Selected: selected,
				Layout: layout, HasPrev: hasPrev, HasNext: hasNext,
				AuxUp: auxUp, AuxDown: auxDown,
			}
			m.postUI(win, func() {
				if cur := m.currentBinding(win); cur != b || b.focused == nil {
					return
				}
				h.ShowCandidates(win, popup)
			})
			tracef("client-side candidates=%d sel=%d layout=%d prev=%v next=%v aux=%q/%q",
				len(items), selected, layout, hasPrev, hasNext, auxUp, auxDown)
		}
	}
}

// fcitxFormattedText 拼接 a(si) 格式文本（只取文本段）。
func fcitxFormattedText(v any) string {
	list, ok := v.([]any)
	if !ok {
		return ""
	}
	out := ""
	for _, it := range list {
		f, ok := it.([]any)
		if !ok || len(f) < 1 {
			continue
		}
		s, _ := f[0].(string)
		out += s
	}
	return out
}

// pushCaret 上报光标（客户区物理像素→屏幕坐标若宿主支持）。
//
// worker 调用；D-Bus 期间不持 m.mu（UI 快照读取不被阻塞）。
func (m *Method) pushCaret(b *binding) {
	m.mu.Lock()
	conn := m.conn
	path := b.path
	caret, caretOK := b.caret, b.caretOK
	host := m.host
	m.mu.Unlock()
	if conn == nil || path == "" || !caretOK {
		return
	}
	x, y := int(caret.Min.X), int(caret.Min.Y)
	if hostIsWayland(host, b.winID) {
		// Wayland：SetCursorRect 使用 surface 相对坐标，CSD 标题条必须计入。
		if ch, okc := host.(textinput.HostChrome); okc && b.winID != 0 {
			cx, cy := ch.ChromeOffset(b.winID)
			x += cx
			y += cy
		}
	} else if hs, ok := host.(textinput.HostScreen); ok && b.winID != 0 {
		if sx, sy, sok := hs.ScreenOrigin(b.winID); sok {
			x += sx
			y += sy
		}
	}
	conn.Call(service, path, icIface, "SetCursorRect",
		int32(x), int32(y), int32(caret.W()), int32(caret.H()))
}

// Focus 实现 textinput.Binding（异步 D-Bus）。
func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	m := b.m
	m.mu.Lock()
	b.focused, b.focusedTyp = c, t
	m.mu.Unlock()
	m.post(func() { m.doFocus(b, c, t) })
	return nil
}

// doFocus 在 worker 执行 Focus 的 D-Bus 序列。
func (m *Method) doFocus(b *binding, c textinput.Client, t textinput.InputType) {
	m.mu.Lock()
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
		return
	}
	if err := m.ensureIC(b); err != nil {
		tracef("focus 失败: %v", err)
		return // daemon 缺席不阻塞焦点（热启用）
	}
	m.mu.Lock()
	conn := m.conn
	path = b.path
	m.mu.Unlock()
	conn.Call(service, path, icIface, "SetCapability", m.capabilityFor(b.winID, t))
	if _, err := conn.Call(service, path, icIface, "FocusIn"); err != nil {
		tracef("FocusIn 失败: %v", err)
	}
	m.pushCaret(b)
	// fcitx5 初态 inactive：每 IC 建立后激活一次；后续 Focus（含同一
	// 应用内换输入框）不得重复 Activate——会重置用户已切的英文模式。
	m.mu.Lock()
	needActivate := !b.activated
	b.activated = true
	m.mu.Unlock()
	if needActivate {
		m.activateExplicit()
	}
	m.pumpSignals()
	tracef("focus win=%d typ=%d ic=%s", b.winID, t, path)
}

// Blur 实现 textinput.Binding（异步 D-Bus）。
func (b *binding) Blur() {
	m := b.m
	m.mu.Lock()
	b.focused = nil
	b.composing = false
	m.mu.Unlock()
	m.hideCandidates(b.winID)
	m.post(func() {
		m.mu.Lock()
		path := b.path
		conn := m.conn
		m.mu.Unlock()
		if path != "" && conn != nil {
			conn.Call(service, path, icIface, "FocusOut")
		}
		m.pumpSignals()
	})
}

// SetCaret 实现 textinput.Binding（物理像素客户区矩形；异步投递）。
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
		m.post(func() { m.pushCaret(b) })
	}
}

// RefreshCaret 窗口屏幕原点变化后重发缓存 caret（候选跟随窗口移动）。
func (b *binding) RefreshCaret() {
	m := b.m
	m.post(func() { m.pushCaret(b) })
}

// SetSurroundingText 实现 textinput.SurroundingTexter（去重后异步下发）。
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
	m.mu.Unlock()
	if path == "" {
		return
	}
	m.post(func() {
		m.mu.Lock()
		conn := m.conn
		path := b.path
		m.mu.Unlock()
		if path == "" || conn == nil {
			return
		}
		tracef("surrounding %q cur=%d anchor=%d", text, cursor, anchor)
		conn.Call(service, path, icIface, "SetSurroundingText",
			text, uint32(cursor), uint32(anchor))
	})
}

// Detach 实现 textinput.Binding：移除会话并异步销毁 IC。
func (b *binding) Detach() {
	m := b.m
	m.mu.Lock()
	if m.bindings[b.winID] == b {
		delete(m.bindings, b.winID)
	}
	path := b.path
	b.path = ""
	b.activated = false
	b.surroundOK = false
	m.mu.Unlock()
	if path == "" {
		return
	}
	m.post(func() {
		m.mu.Lock()
		conn := m.conn
		m.mu.Unlock()
		if conn != nil {
			conn.Call(service, path, icIface, "DestroyIC")
		}
		m.pumpSignals()
	})
}

// ResetComposition 实现 textinput.CompositionResetter（异步 D-Bus）。
func (m *Method) ResetComposition() {
	m.mu.Lock()
	var path string
	var c textinput.Client
	var target *binding
	comp := false
	for _, b := range m.bindings {
		if b.focused != nil {
			path = b.path
			c = b.focused
			comp = b.composing
			target = b
			break
		}
	}
	if target != nil {
		target.composing = false
	}
	m.mu.Unlock()
	if path != "" {
		m.post(func() {
			m.mu.Lock()
			conn := m.conn
			m.mu.Unlock()
			if conn != nil {
				// InputContext1.Reset：只复位引擎组合，不发 FocusOut，
				// 保留引擎焦点（GTK/Qt 失焦语义）。
				conn.Call(service, path, icIface, "Reset")
			}
			m.pumpSignals()
		})
	}
	if c != nil && comp && !c.Value().Composing.IsEmpty() {
		c.CancelComposing()
	}
	tracef("reset composition（失焦保留焦点）")
}

// consumeTrigger 处理 Ctrl+Space：GNOME Wayland 下 fcitx 没有全局抓键，
// 应用侧触发 Controller1.Toggle（输入法↔键盘，等价系统热键语义）。
func (m *Method) consumeTrigger(in *textinput.KeyInput) bool {
	if in.KeyVal != keySpaceVal {
		return false
	}
	m.mu.Lock()
	down := m.triggerDown
	m.mu.Unlock()
	if in.State&ibusModControl == 0 && !down {
		return false
	}
	if in.State&(ibusModMod1|ibusModMod4) != 0 {
		return false
	}
	if in.Down {
		m.mu.Lock()
		m.triggerDown = true
		m.mu.Unlock()
		m.triggerToggle()
	} else if down {
		m.mu.Lock()
		m.triggerDown = false
		m.mu.Unlock()
	}
	return true
}

func (m *Method) triggerToggle() {
	m.post(func() {
		if err := m.toggleNow(); err != nil {
			tracef("trigger toggle 失败: %v", err)
			return
		}
		m.pumpSignals()
		tracef("trigger: 切换输入法（fcitx Toggle）")
	})
}

// FilterKey 异步裁决按键（IME 聚焦时乐观消费；未消费键经 ForwardKey 回送）。
func (m *Method) FilterKey(winID uintptr, in textinput.KeyInput) bool {
	m.mu.Lock()
	b := m.bindings[winID]
	active := b != nil && b.focused != nil && b.focusedTyp != textinput.InputPassword
	host := m.host
	m.mu.Unlock()
	if !active {
		return false
	}
	// Wayland 下切换权归系统/合成器；应用层不再抓 Ctrl+Space（X11 兜底）。
	if !hostIsWayland(host, winID) && m.consumeTrigger(&in) {
		return true
	}
	if !m.post(func() { m.processKey(winID, in) }) {
		m.forwardKey(winID, in)
	}
	return true
}

// processKey 在 worker 执行 ProcessKeyEvent；未消费时把键回送键链。
func (m *Method) processKey(winID uintptr, in textinput.KeyInput) {
	m.mu.Lock()
	b := m.bindings[winID]
	m.mu.Unlock()
	if b == nil {
		m.forwardKey(winID, in)
		return
	}
	if err := m.ensureIC(b); err != nil {
		m.forwardKey(winID, in)
		return
	}
	m.mu.Lock()
	conn := m.conn
	path := b.path
	focused := b.focused
	typ := b.focusedTyp
	m.mu.Unlock()
	if conn == nil || path == "" || focused == nil || typ == textinput.InputPassword {
		m.forwardKey(winID, in)
		return
	}
	state := in.State &^ (1 << 30) // 去掉 IBus release 位；fcitx 用 isRelease 参数
	m.mu.Lock()
	m.inflight = &fcitxInflight{win: winID, key: in}
	m.fwdPending = false
	m.mu.Unlock()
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
		m.inflight, m.fwdPending = nil, false
		m.mu.Unlock()
		tracef("ProcessKeyEvent 失败: %v", err)
		m.dropICs()
		m.dropConn()
		m.forwardKey(winID, in)
		return
	}
	m.pumpSignals()
	m.mu.Lock()
	forwarded := m.fwdPending
	m.inflight, m.fwdPending = nil, false
	m.mu.Unlock()
	tracef("key kv=%x kc=%d st=%x down=%v -> consumed=%v fwd=%v",
		in.KeyVal, in.KeyCode, state, in.Down, consumed, forwarded)
	if forwarded || !consumed {
		m.forwardKey(winID, in)
	}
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
var _ textinput.CompositionResetter = (*Method)(nil)
var _ textinput.SurroundingTexter = (*binding)(nil)
