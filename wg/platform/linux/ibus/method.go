//go:build linux

package ibus

// IBus 输入法后端（textinput.Method/Binding/KeyFilter 实现）。
//
// 生命周期与语义对齐 Windows TSF 后端：Start 每 UI 线程一次（连接私有
// 总线并 CreateInputContext）；Attach 每窗一个 Binding（共享同一上下文，
// 焦点切换走 FocusIn/Out）；按键经 FilterKey 同步裁决；组合/提交信号在
// 每次按键后同步排空（ibus 在回复前发出）——不引入跨线程回调。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform/linux/dbus"
	"github.com/energye/lcl/wg/textinput"
)

const (
	ibusService = "org.freedesktop.IBus"
	ibusPath    = "/org/freedesktop/IBus"
	ibusIface   = "org.freedesktop.IBus"
	icIface     = "org.freedesktop.IBus.InputContext"

	// 客户端承担的输入反馈能力（对齐 GTK3 client/gtk3/ibusimcontext.c 与
	// Qt qibusplatforminputcontext.cpp）：PREEDIT（内联组合）/FOCUS/
	// SURROUNDING。**不设 AUXILIARY_TEXT/LOOKUP_TABLE/PROPERTY**——这三项的
	// 协议语义是“客户端自行渲染 UI/属性”：设了 daemon 只发给客户端，
	// IBus 面板（GNOME Shell 候选弹窗/顶栏输入法指示）反而拿不到
	// （实测：候选窗消失、顶栏中英指示不同步）。wg 不自绘候选/属性面板，
	// 候选、辅助串与输入属性一律交给系统面板。
	capAll = 1<<0 | 1<<3 | 1<<5

	// IBusModifierType。
	modShift    = 1 << 0
	modControl  = 1 << 2
	modMod1     = 1 << 3
	modMod4     = 1 << 6
	modReleased = 1 << 30
)

// Method 实现 textinput.Method + KeyFilter。
type Method struct {
	mu   sync.Mutex
	conn *dbus.Conn
	ctx  string // InputContext D-Bus 路径
	host textinput.Host
	eng  string // 当前引擎名

	// 异步 worker（UI 线程只投递命令，D-Bus 全部在 worker 执行）。
	started  bool
	closed   bool
	cmdq     chan func()
	stopq    chan struct{}
	workerWG sync.WaitGroup

	focusedWin uintptr
	focused    textinput.Client
	focusedTyp textinput.InputType
	bindings   map[uintptr]*binding

	engineSet bool
	composing bool

	// wantInputMode/modeApplied：切到 IME 引擎后，等属性注册出现
	// InputMode 再激活一次中文模式（同 GTK/Qt；否则 libpinyin 初态英文）。
	wantInputMode bool
	modeApplied   bool

	// inflight 是 worker 正在等待 ProcessKeyEvent 回复的按键；ForwardKeyEvent
	// 信号到达时用于匹配并决定回送（异步路径的 GTK forward-key-event 语义）。
	inflight   *imesInflight
	fwdPending bool

	// lastIME 是最近一次全局切换到的 IME 引擎（Ctrl+Space 切回用）；
	// lastKeyboard 是最近一次键盘引擎（Ctrl+Space 切出用）。
	lastIME      string
	lastKeyboard string
	// triggerDown 标记 Ctrl+Space 按下已消费，抬起继续吞掉。
	triggerDown bool

	// 输入属性（RegisterProperties/UpdateProperty 累积；菜单用）。
	props []textinput.Property
	// 引擎列表缓存（worker 刷新；UI 只读）。
	engines []textinput.Engine

	// 周边文本（去重缓存）。
	surrounding    string
	surroundCur    int
	surroundAnchor int
	surroundOK     bool
	// 周边文本方法不可用（老版 daemon）：一次 UnknownMethod 后停发。
	surroundUnsupported bool

	lastErr error
}

// Available 报告本会话是否有可用的 IBus 私有总线（地址文件/环境）。
func Available() bool { return len(busAddressCandidates()) > 0 }

// DaemonAlive 实际探测地址候选上的私有总线能否连通（daemon 已死时地址
// 文件可能残留；热切换监视需要区分“文件在”与“daemon 在”）。
func DaemonAlive() bool {
	for _, addr := range busAddressCandidates() {
		c, err := dbus.OpenPrivate(addr)
		if err != nil {
			continue
		}
		c.Close()
		return true
	}
	return false
}

// New 创建 IBus 后端（未连接；Start 才连总线）。
func New() *Method { return &Method{bindings: map[uintptr]*binding{}} }

var traceOn = os.Getenv("WG_IBUS_TRACE") != ""

// tracef 诊断输出（WG_IBUS_TRACE=1 时打到 stderr）。
func tracef(format string, args ...any) {
	if traceOn {
		fmt.Fprintf(os.Stderr, "ibus: "+format+"\n", args...)
	}
}

// LastError 返回最近一次初始化/调用错误（诊断用）。
func (m *Method) LastError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr
}

// busAddressCandidates 返回候选私有总线地址（IBUS_ADDRESS 环境优先，其后
// 注册文件按 Wayland/X 显示匹配度与 mtime 排序；daemon 重启后旧地址失效，
// 重连时逐个尝试）。
func busAddressCandidates() []string {
	var out []string
	if a := os.Getenv("IBUS_ADDRESS"); a != "" && !isFcitxCompatAddress(a) {
		out = append(out, a)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	dir := filepath.Join(home, ".config", "ibus", "bus")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	disp := os.Getenv("DISPLAY")
	dispNum := ""
	if i := strings.LastIndexByte(disp, ':'); i >= 0 {
		dispNum = disp[i+1:]
		if j := strings.IndexByte(dispNum, '.'); j >= 0 {
			dispNum = dispNum[:j]
		}
	}
	wl := os.Getenv("WAYLAND_DISPLAY")
	wlNum := ""
	if i := strings.LastIndexByte(wl, '-'); i >= 0 {
		wlNum = wl[i+1:]
	}
	type cand struct {
		path string
		mt   time.Time
		rank int
	}
	var cands []cand
	for _, e := range entries {
		name := e.Name()
		info, ierr := e.Info()
		if ierr != nil || info.IsDir() {
			continue
		}
		rank := 0
		if wlNum != "" && strings.HasSuffix(name, "wayland-"+wlNum) {
			rank = 3
		} else if dispNum != "" && strings.HasSuffix(name, "-"+dispNum) {
			rank = 2
		}
		cands = append(cands, cand{filepath.Join(dir, name), info.ModTime(), rank})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank > cands[j].rank
		}
		return cands[i].mt.After(cands[j].mt)
	})
	seen := map[string]bool{}
	for _, c := range cands {
		data, rerr := os.ReadFile(c.path)
		if rerr != nil {
			continue
		}
		deadFile := false
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "IBUS_DAEMON_PID=") {
				if pid := strings.TrimSpace(strings.TrimPrefix(line, "IBUS_DAEMON_PID=")); pid != "" && !daemonAlive(pid) {
					// 注册文件指向的 daemon 已死（fcitx 覆盖/daemon 重启残留）：
					// 该文件里的地址不可用，跳过整个文件。
					deadFile = true
					break
				}
			}
		}
		if deadFile {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "IBUS_ADDRESS=") {
				addr := strings.TrimSpace(strings.TrimPrefix(line, "IBUS_ADDRESS="))
				if addr != "" && !isFcitxCompatAddress(addr) && !seen[addr] {
					seen[addr] = true
					out = append(out, addr)
				}
			}
		}
	}
	return out
}

// daemonAlive 报告注册文件里的 PID 是否为运行中的 ibus-daemon
// （fcitx5 会把自身 PID 写进 IBus 注册文件；仅 PID 存在不够）。
func daemonAlive(pid string) bool {
	data, err := os.ReadFile("/proc/" + pid + "/cmdline")
	if err != nil {
		return true // 取不到进程信息时不冒进过滤
	}
	return strings.Contains(strings.ReplaceAll(string(data), "\x00", " "), "ibus-daemon")
}

// isFcitxCompatAddress 识别 fcitx5 的 IBus 兼容层地址。
//
// fcitx5 会把自己的地址（含 fcitx_random_string）写入 ~/.config/ibus/bus，
// 伪装成 IBus daemon；IBus 客户端误连后 ListEngines/引擎切换全部异常
// （表现为“输入法时好时坏/切换失败”）。IBus 后端必须跳过此类地址。
func isFcitxCompatAddress(addr string) bool {
	return strings.Contains(addr, "fcitx_random_string")
}

// Start 记录宿主并异步连接；daemon 不在时保持惰性（重连热启用）。
func (m *Method) Start(host textinput.Host) error {
	m.mu.Lock()
	m.host = host
	m.mu.Unlock()
	m.ensureWorker()
	m.post(func() {
		if err := m.ensureConnected(); err != nil {
			tracef("start 未连接（惰性）: %v", err)
			return
		}
		m.pumpSignals()
	})
	return nil
}

// ensureConnected 确保连接与输入上下文存在；daemon 重启后按地址候选
// 重建并回放能力/焦点/引擎（worker 调用；D-Bus 期间不持 m.mu）。
func (m *Method) ensureConnected() error {
	m.mu.Lock()
	if m.conn != nil {
		m.mu.Unlock()
		return nil
	}
	focused, focusedTyp := m.focused, m.focusedTyp
	m.mu.Unlock()
	var lastErr error
	for _, addr := range busAddressCandidates() {
		tracef("dial %s", addr)
		c, err := dbus.OpenPrivate(addr)
		if err != nil {
			lastErr = err
			continue
		}
		rep, err := c.Call(ibusService, ibusPath, ibusIface, "CreateInputContext", "wg")
		if err != nil {
			lastErr = err
			c.Close()
			continue
		}
		args := rep.Args()
		rep.Release()
		path := ""
		if len(args) > 0 {
			path, _ = args[0].(string)
		}
		if path == "" {
			lastErr = fmt.Errorf("ibus: CreateInputContext 未返回路径")
			c.Close()
			continue
		}
		m.mu.Lock()
		m.conn, m.ctx = c, path
		m.mu.Unlock()
		tracef("bus=%s ctx=%s", addr, path)
		_ = c.AddMatch(fmt.Sprintf("type='signal',path='%s',interface='%s'", path, icIface))
		_ = c.AddMatch(fmt.Sprintf("type='signal',sender='%s',path='%s'", ibusService, path))
		_ = c.AddMatch(fmt.Sprintf(
			"type='signal',sender='%s',path='%s',interface='%s',member='GlobalEngineChanged'",
			ibusService, ibusPath, ibusIface))
		// 回放（daemon 重启重建后保持一致）。
		tracef("replay: caps")
		c.Call(ibusService, path, icIface, "SetCapabilities", uint32(capAll))
		if focused != nil && focusedTyp != textinput.InputPassword {
			tracef("replay: focusin")
			c.Call(ibusService, path, icIface, "FocusIn")
			if eng := os.Getenv("WG_IBUS_ENGINE"); eng != "" {
				c.Call(ibusService, path, icIface, "SetEngine", eng)
			}
			m.mu.Lock()
			m.props = nil
			m.surroundOK = false
			m.surroundUnsupported = false
			if m.eng != "" {
				m.wantInputMode = !isKeyboardEngine(m.eng)
				m.modeApplied = false
			}
			m.mu.Unlock()
		}
		m.mu.Lock()
		m.lastErr = nil
		fwin := m.focusedWin
		b := m.bindings[fwin]
		m.mu.Unlock()
		m.refreshEngines()
		m.pushCaretFor(b)
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("ibus: 未找到 IBus 私有总线地址（~/.config/ibus/bus 无注册文件）")
	}
	m.mu.Lock()
	m.lastErr = lastErr
	m.mu.Unlock()
	return lastErr
}

// dropBus 断连处理：关闭旧连接并标记离线（Client 回调制外）。
//
// 下一次按键/焦点经 ensureConnected 按地址候选热重建。
func (m *Method) dropBus() {
	m.mu.Lock()
	c, win := m.focused, m.focusedWin
	if m.conn != nil {
		m.conn.Close()
	}
	m.conn, m.ctx = nil, ""
	m.surroundOK = false
	m.composing = false
	m.engineSet = false
	m.mu.Unlock()
	if c != nil {
		m.postUI(win, func() {
			if cur, _ := m.currentFocused(); cur == c && !c.Value().Composing.IsEmpty() {
				c.CancelComposing()
			}
		})
	}
	tracef("daemon 断连，离线（下次交互重建）")
}

// Prewarm 预激活：异步把引擎推起来（代价前移，不阻塞 UI）。
func (m *Method) Prewarm() error {
	m.post(func() {
		m.mu.Lock()
		conn, ctx := m.conn, m.ctx
		m.mu.Unlock()
		if conn == nil {
			return
		}
		conn.Call(ibusService, ctx, icIface, "SetCapabilities", uint32(capAll))
	})
	return nil
}

// Stop 停止 worker 并释放连接（worker 内关闭连接）。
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
	m.mu.Lock()
	m.focused = nil
	m.focusedWin = 0
	m.engineSet = false
	m.bindings = map[uintptr]*binding{}
	m.mu.Unlock()
}

// Attach 创建窗口会话（共享上下文；每窗一个 Binding 记录类型）。
func (m *Method) Attach(winID uintptr) (textinput.Binding, error) {
	b := &binding{m: m, winID: winID}
	m.mu.Lock()
	if m.bindings == nil {
		m.bindings = map[uintptr]*binding{}
	}
	m.bindings[winID] = b
	m.mu.Unlock()
	return b, nil
}

// imesInflight 是一次等待 ProcessKeyEvent 回复的按键。
type imesInflight struct {
	win uintptr
	key textinput.KeyInput
}

// binding 是单窗口会话。
type binding struct {
	m       *Method
	winID   uintptr
	caret   geom.Rect
	caretOK bool
}

func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	m := b.m
	m.mu.Lock()
	m.focusedWin, m.focused, m.focusedTyp = b.winID, c, t
	m.mu.Unlock()
	m.post(func() { m.doFocus(b, c, t) })
	return nil
}

// doFocus 在 worker 执行 Focus 的 D-Bus 序列（不触碰 Client）。
func (m *Method) doFocus(b *binding, c textinput.Client, t textinput.InputType) {
	if err := m.ensureConnected(); err != nil {
		return
	}
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	m.mu.Unlock()
	if conn == nil {
		return
	}
	if t == textinput.InputPassword {
		// 密码：不接引擎（FilterKey 直接放行；不 FocusIn 防组合）。
		conn.Call(ibusService, ctx, icIface, "FocusOut")
		return
	}
	conn.Call(ibusService, ctx, icIface, "SetCapabilities", uint32(capAll))
	if _, err := conn.Call(ibusService, ctx, icIface, "FocusIn"); err != nil {
		tracef("focus in 失败: %v", err)
		m.dropBus()
		return
	}
	// 内容类型（对齐 GTK input purpose）：数字/URL/邮箱等让引擎收紧候选。
	conn.Call(ibusService, ctx, "org.freedesktop.DBus.Properties", "Set",
		icIface, "ContentType", dbus.ContentTypeValue{Purpose: ibusPurposeFor(t)})
	m.mu.Lock()
	m.props = nil
	m.surroundOK = false
	m.surroundUnsupported = false
	m.mu.Unlock()
	// 引擎策略：默认跟随系统全局引擎（InputContext 自动跟随
	// GlobalEngineChanged，不能在每次 Focus 重写 SetEngine——会重置用户
	// Shift 切到的英文模式）；WG_IBUS_ENGINE 仅在显式强制时应用一次。
	if eng := os.Getenv("WG_IBUS_ENGINE"); eng != "" {
		m.mu.Lock()
		applied := m.engineSet && m.eng == eng
		m.mu.Unlock()
		if !applied {
			if _, err := conn.Call(ibusService, ctx, icIface, "SetEngine", eng); err == nil {
				m.mu.Lock()
				m.eng, m.engineSet = eng, true
				if isKeyboardEngine(eng) {
					m.lastKeyboard = eng
					m.wantInputMode, m.modeApplied = false, false
				} else {
					m.lastIME = eng
					m.wantInputMode, m.modeApplied = true, false
				}
				m.mu.Unlock()
				tracef("engine=%s（WG_IBUS_ENGINE 强制）", eng)
			} else {
				tracef("SetEngine(%s) 失败: %v", eng, err)
			}
		}
	} else if rep, err := conn.Call(ibusService, ibusPath, ibusIface, "GetGlobalEngine"); err == nil {
		args := rep.Args()
		rep.Release()
		if len(args) > 0 {
			name := parseEngineDesc(args[0]).ID
			m.mu.Lock()
			m.eng = name
			m.engineSet = true // 跟随全局引擎，无需上下文 SetEngine
			if isKeyboardEngine(name) {
				m.lastKeyboard = name
			} else if name != "" {
				m.lastIME = name
			}
			m.mu.Unlock()
			tracef("跟随全局引擎 %s", name)
		}
	}
	tracef("focus win=%d typ=%d", b.winID, t)
	m.pushCaretFor(b)
	m.pumpSignals()
}

// hostIsWayland 按宿主真实上报的 display 判定（x11:/wayland:）。
// 不能用 WAYLAND_DISPLAY 环境变量：GNOME 会话里 X11 壳进程同样带有该
// 变量，会误把 X11 光标坐标发成 surface 相对坐标（候选框错位根因）。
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

func (b *binding) Blur() {
	m := b.m
	m.mu.Lock()
	wasFocused := m.focusedWin == b.winID
	if wasFocused {
		m.focused, m.focusedWin = nil, 0
	}
	m.mu.Unlock()
	m.post(func() {
		m.mu.Lock()
		// 共享 InputContext：仅当本窗失焦且没有其它窗口接替焦点时才
		// FocusOut；后台窗口 Detach 不能打掉前台窗口的引擎焦点。
		noOther := m.focusedWin == 0 && m.focused == nil
		conn, ctx := m.conn, m.ctx
		m.mu.Unlock()
		if wasFocused && noOther && conn != nil {
			conn.Call(ibusService, ctx, icIface, "FocusOut")
		}
		m.pumpSignals()
	})
}

// SetCaret 上报光标（客户区物理像素）→ 投递候选定位（UI 不等待）。
func (b *binding) SetCaret(rect geom.Rect) {
	m := b.m
	m.mu.Lock()
	b.caret, b.caretOK = rect, true
	m.mu.Unlock()
	m.post(func() { m.pushCaretFor(b) })
}

// RefreshCaret 窗口屏幕原点变化后重发缓存 caret（候选跟随窗口移动）。
func (b *binding) RefreshCaret() {
	m := b.m
	m.post(func() { m.pushCaretFor(b) })
}

// pushCaretFor 上报指定窗口的 caret（仅聚焦窗生效；每窗独立）。
func (m *Method) pushCaretFor(b *binding) {
	if b == nil {
		return
	}
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	caret, ok := b.caret, b.caretOK
	win := b.winID
	focused := m.focused
	focusedWin := m.focusedWin
	host := m.host
	m.mu.Unlock()
	if conn == nil || !ok || focused == nil || focusedWin != win {
		return
	}
	x, y := int(caret.Min.X), int(caret.Min.Y)
	if hostIsWayland(host, win) {
		// Wayland 没有屏幕原点：按 GTK3 ibusimcontext.c 的 Wayland 分支，
		// 用 surface 相对坐标（含 CSD 标题条偏移）调 SetCursorLocationRelative。
		if ch, okc := host.(textinput.HostChrome); okc && win != 0 {
			cx, cy := ch.ChromeOffset(win)
			x += cx
			y += cy
		}
		conn.Call(ibusService, ctx, icIface, "SetCursorLocationRelative",
			int32(x), int32(y), int32(caret.W()), int32(caret.H()))
		tracef("caret rel x=%d y=%d w=%d h=%d", x, y, int32(caret.W()), int32(caret.H()))
		return
	}
	// X11：绝对屏幕坐标（窗口屏幕原点 + 客户区物理像素）。
	if hs, okh := host.(textinput.HostScreen); okh && win != 0 {
		if sx, sy, sok := hs.ScreenOrigin(win); sok {
			x += sx
			y += sy
		}
	}
	conn.Call(ibusService, ctx, icIface, "SetCursorLocation",
		int32(x), int32(y), int32(caret.W()), int32(caret.H()))
	tracef("caret loc x=%d y=%d w=%d h=%d", x, y, int32(caret.W()), int32(caret.H()))
}

// SetSurroundingText 实现 textinput.SurroundingTexter（去重后异步下发）。
func (b *binding) SetSurroundingText(text string, cursor, anchor int) {
	m := b.m
	m.mu.Lock()
	if m.surroundOK && m.surrounding == text &&
		m.surroundCur == cursor && m.surroundAnchor == anchor {
		m.mu.Unlock()
		return
	}
	m.surrounding, m.surroundCur, m.surroundAnchor, m.surroundOK = text, cursor, anchor, true
	unsupported := m.surroundUnsupported
	m.mu.Unlock()
	if unsupported {
		return
	}
	m.post(func() {
		m.mu.Lock()
		conn, ctx := m.conn, m.ctx
		unsupported := m.surroundUnsupported
		m.mu.Unlock()
		if unsupported || conn == nil || ctx == "" {
			return
		}
		tracef("surrounding %q cur=%d anchor=%d", text, cursor, anchor)
		if _, err := conn.Call(ibusService, ctx, icIface, "SetSurroundingText",
			dbus.IBusTextValue{Text: text}, uint32(cursor), uint32(anchor)); err != nil {
			m.mu.Lock()
			m.surroundUnsupported = true
			m.mu.Unlock()
			tracef("SetSurroundingText 不可用（停发）: %v", err)
		}
	})
}

func (b *binding) Detach() {
	m := b.m
	m.mu.Lock()
	if m.bindings != nil && m.bindings[b.winID] == b {
		delete(m.bindings, b.winID)
	}
	m.mu.Unlock()
}

// FilterKey 异步裁决按键（GTK3 语义：IME 聚焦时乐观消费，未消费键经
// ForwardKeyEvent 原样回送键链）。UI 线程永不等待 ProcessKeyEvent。
func (m *Method) FilterKey(winID uintptr, in textinput.KeyInput) bool {
	m.mu.Lock()
	conn, focused, typ, host := m.conn, m.focused, m.focusedTyp, m.host
	m.mu.Unlock()
	if focused == nil || typ == textinput.InputPassword {
		return false
	}
	if conn == nil {
		m.post(func() { _ = m.ensureConnected() })
		return false
	}
	// Wayland 下切换权归系统/合成器（Super+Space/系统绑定 Ctrl+Space）；
	// 应用层抓 Ctrl+Space 会与 GNOME 输入源切换重复/打架。X11 保留兜底。
	if !hostIsWayland(host, winID) && m.consumeTrigger(&in) {
		return true
	}
	if !m.post(func() { m.processKey(winID, in) }) {
		// 队列满/worker 已关闭：直接回送键链，绝不丢键。
		m.forwardKey(winID, in)
	}
	return true
}

// processKey 在 worker 执行 ProcessKeyEvent；引擎不消费时把键回送键链。
func (m *Method) processKey(winID uintptr, in textinput.KeyInput) {
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	focused, typ := m.focused, m.focusedTyp
	m.mu.Unlock()
	if conn == nil || focused == nil || typ == textinput.InputPassword {
		m.forwardKey(winID, in)
		return
	}
	state := in.State
	if !in.Down {
		state |= modReleased
	}
	t0 := time.Now()
	m.mu.Lock()
	m.inflight = &imesInflight{win: winID, key: in}
	m.fwdPending = false
	m.mu.Unlock()
	rep, err := conn.Call(ibusService, ctx, icIface, "ProcessKeyEvent",
		in.KeyVal, in.KeyCode, state)
	if err != nil {
		m.mu.Lock()
		m.lastErr = err
		m.inflight, m.fwdPending = nil, false
		m.mu.Unlock()
		tracef("ProcessKeyEvent 失败: %v", err)
		m.dropBus()
		m.forwardKey(winID, in)
		return
	}
	args := rep.Args()
	rep.Release()
	consumed := false
	if len(args) > 0 {
		if v, ok := args[0].(bool); ok {
			consumed = v
		}
	}
	m.pumpSignals()
	m.mu.Lock()
	forwarded := m.fwdPending
	m.inflight, m.fwdPending = nil, false
	m.mu.Unlock()
	tracef("key kv=%x kc=%d st=%x down=%v -> consumed=%v fwd=%v (%v)",
		in.KeyVal, in.KeyCode, state, in.Down, consumed, forwarded, time.Since(t0))
	if forwarded || !consumed {
		m.forwardKey(winID, in)
	}
}

// keySpace 是空格 keysym。
const keySpace = 0x20

// consumeTrigger 处理 IBus 默认触发器 Ctrl+Space：直接 D-Bus 客户端没有
// 面板/全局抓键，必须在本层实现（成熟 embedder 等价语义）——
// 引擎有 InputMode 属性时切中/英（同 Shift）；键盘引擎时切回最近 IME。
// 按下与抬起都消费；Alt/Super 组合不拦截（留给系统输入源切换）。
func (m *Method) consumeTrigger(in *textinput.KeyInput) bool {
	if in.KeyVal != keySpace {
		return false
	}
	m.mu.Lock()
	down := m.triggerDown
	m.mu.Unlock()
	if in.State&modControl == 0 && !down {
		return false
	}
	if in.State&(modMod1|modMod4) != 0 {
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

// isKeyboardEngine 判断引擎是否为纯键盘布局（非 IME）。
func isKeyboardEngine(name string) bool {
	return name == "" || strings.HasPrefix(name, "xkb:") || strings.HasPrefix(name, "keyboard")
}

// ibusPurposeFor 把编辑语义映射到 IBus content purpose（GTK 同源枚举）。
func ibusPurposeFor(t textinput.InputType) uint32 {
	switch t {
	case textinput.InputNumber:
		return 3 // number
	case textinput.InputTelephone:
		return 4 // phone
	case textinput.InputURL:
		return 5 // url
	case textinput.InputEmail:
		return 6 // email
	case textinput.InputPassword:
		return 8 // password
	default:
		return 0 // normal
	}
}

// triggerToggle 执行 Ctrl+Space（IBus trigger 语义）：切换**全局输入法**
// （IME ↔ 键盘引擎）。异步投递到 worker；UI 不等待。
func (m *Method) triggerToggle() {
	m.post(func() { m.doTriggerToggle() })
}

// doTriggerToggle 在 worker 计算目标引擎并切换。
func (m *Method) doTriggerToggle() {
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	eng := m.eng
	lastIME, lastKeyboard := m.lastIME, m.lastKeyboard
	m.mu.Unlock()
	if conn == nil || ctx == "" {
		return
	}
	if eng == "" {
		if rep, err := conn.Call(ibusService, ctx, icIface, "GetEngine"); err == nil {
			args := rep.Args()
			rep.Release()
			if len(args) > 0 {
				eng = parseEngineDesc(args[0]).ID
				m.mu.Lock()
				m.eng = eng
				if eng != "" {
					if isKeyboardEngine(eng) {
						m.lastKeyboard = eng
					} else {
						m.lastIME = eng
					}
				}
				m.mu.Unlock()
			}
		}
	}
	target := ""
	if eng != "" && !isKeyboardEngine(eng) {
		// IME → 键盘引擎（关闭输入法）。
		target = lastKeyboard
		if target == "" {
			target = os.Getenv("WG_IBUS_KEYBOARD_ENGINE")
		}
		if target == "" {
			target = "xkb:us::eng"
		}
	} else {
		// 键盘引擎 → 最近 IME（打开输入法）。
		target = lastIME
		if target == "" {
			target = os.Getenv("WG_IBUS_ENGINE")
		}
		if target == "" {
			m.mu.Lock()
			for _, e := range m.engines {
				if e.ID != "" && !isKeyboardEngine(e.ID) {
					target = e.ID
					break
				}
			}
			m.mu.Unlock()
		}
		if target == "" {
			target = "libpinyin"
		}
	}
	m.doSetEngine(target)
	tracef("trigger: 全局引擎 %s -> %s", eng, target)
}

// ResetComposition 实现 textinput.CompositionResetter：通知引擎复位
// preedit（不发 FocusOut、保留全局焦点），并清掉客户端组合。
func (m *Method) ResetComposition() {
	m.mu.Lock()
	c := m.focused
	comp := m.composing
	m.mu.Unlock()
	m.post(func() {
		m.mu.Lock()
		conn, ctx := m.conn, m.ctx
		m.mu.Unlock()
		if conn != nil && ctx != "" {
			conn.Call(ibusService, ctx, icIface, "Reset")
		}
		m.pumpSignals()
	})
	if c != nil && comp && !c.Value().Composing.IsEmpty() {
		c.CancelComposing()
	}
	m.mu.Lock()
	m.composing = false
	m.mu.Unlock()
	tracef("reset composition（失焦保留焦点）")
}

// Composing 报告组合状态（宿主按键路由/文本抑制用）。
func (m *Method) Composing(winID uintptr) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.focusedWin != winID {
		return false
	}
	return m.composing
}

// pumpSignals 排空入站信号（worker 线程；Client 回调经 postUI 切回 UI）。
func (m *Method) pumpSignals() {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return
	}
	conn.Pump(func(msg *dbus.Reply) {
		name := msg.Member()
		args := msg.Args()
		tracef("signal %s args=%v", name, clipArgs(args))
		m.handleSignal(name, args)
	})
}

// clipArgs 截短诊断输出。
func clipArgs(args []any) string {
	s := fmt.Sprintf("%v", args)
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}

// handleSignal 把 IBus 信号映射为 Client 组合/提交调用。
func (m *Method) handleSignal(name string, args []any) {
	switch name {
	case "UpdatePreeditText":
		if len(args) < 3 {
			return
		}
		text, attrs := ibusTextAttrs(args[0])
		visible, _ := args[2].(bool)
		cursor := int32(-1)
		if v, ok := args[1].(uint32); ok {
			cursor = int32(v)
		}
		m.mu.Lock()
		c, win := m.focused, m.focusedWin
		m.mu.Unlock()
		if c == nil {
			return
		}
		m.postUI(win, func() {
			if cur, _ := m.currentFocused(); cur != c {
				return
			}
			if !visible || text == "" {
				if !c.Value().Composing.IsEmpty() {
					c.CancelComposing()
				}
				m.mu.Lock()
				m.composing = false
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
			style.Clauses = ibusAttrClauses(attrs)
			c.SetComposingRegion(r, text, style)
			tracef("preedit %q region=%v cursor=%d clauses=%d", text, r, cursor, len(style.Clauses))
			m.mu.Lock()
			m.composing = true
			m.mu.Unlock()
		})
	case "CommitText":
		if len(args) < 1 {
			return
		}
		text := ibusText(args[0])
		m.mu.Lock()
		c, win := m.focused, m.focusedWin
		m.mu.Unlock()
		if c == nil || text == "" {
			return
		}
		m.postUI(win, func() {
			if cur, _ := m.currentFocused(); cur != c {
				return
			}
			if !c.Value().Composing.IsEmpty() {
				c.CommitComposing(text)
			} else {
				c.InsertText(text)
			}
			m.mu.Lock()
			m.composing = false
			m.mu.Unlock()
		})
	case "HidePreeditText":
		m.mu.Lock()
		c, win := m.focused, m.focusedWin
		m.mu.Unlock()
		if c == nil {
			return
		}
		m.postUI(win, func() {
			if cur, _ := m.currentFocused(); cur != c {
				return
			}
			if !c.Value().Composing.IsEmpty() {
				c.CancelComposing()
			}
			m.mu.Lock()
			m.composing = false
			m.mu.Unlock()
		})
	case "RegisterProperties":
		// 能力位不含 PROPERTY 时 daemon 不会发此信号（属性/候选归面板）；
		// 仅在外部强制能力时保持缓存，供 Properties() 只读查询。
		m.updateProps(args, true)
		if strings.Contains(fmt.Sprint(args), "InputMode") {
			m.activateInputModeOnce()
		}
	case "UpdateProperty":
		m.updateProps(args, false)
		if strings.Contains(fmt.Sprint(args), "InputMode") {
			m.activateInputModeOnce()
		}
	case "ForwardKeyEvent":
		// daemon 要求把按键原样送入引擎键链：优先匹配在途键（保留
		// keycode/state），迟到信号按信号参数直接回送。
		if len(args) < 1 {
			return
		}
		kv, _ := args[0].(uint32)
		st := uint32(0)
		if len(args) > 1 {
			st, _ = args[1].(uint32)
		}
		m.mu.Lock()
		inf := m.inflight
		if inf != nil && inf.key.KeyVal == kv && (inf.key.State&^modReleased) == (st&^modReleased) {
			m.fwdPending = true
			m.mu.Unlock()
			return
		}
		win := m.focusedWin
		m.mu.Unlock()
		in := textinput.KeyInput{KeyVal: kv, State: st, Down: st&modReleased == 0}
		m.forwardKey(win, in)
	case "DeleteSurroundingText":
		if len(args) < 2 {
			return
		}
		off, _ := args[0].(int32)
		size, _ := args[1].(uint32)
		m.mu.Lock()
		c, win := m.focused, m.focusedWin
		m.mu.Unlock()
		if c == nil {
			return
		}
		m.postUI(win, func() {
			if cur, _ := m.currentFocused(); cur != c {
				return
			}
			if d, ok := c.(textinput.SurroundingTextDeleter); ok {
				d.DeleteSurroundingText(int(off), uint(size))
				tracef("delete surrounding off=%d size=%d", off, size)
			}
		})
	case "GlobalEngineChanged":
		if len(args) < 1 {
			return
		}
		name, _ := args[0].(string)
		if name == "" {
			return
		}
		// 只更新本地镜像；输入上下文自动跟随全局引擎。在信号回调里
		// 回写 SetEngine 会产生回声/引擎反复重注册（实测 cpu/断流）。
		m.mu.Lock()
		m.eng, m.engineSet = name, true
		if isKeyboardEngine(name) {
			m.lastKeyboard = name
		} else {
			m.lastIME = name
		}
		m.props = nil
		m.surroundOK = false
		m.mu.Unlock()
		tracef("global engine -> %s", name)
	}
}

// ibusText 从 IBusText 序列化结构提取字符串。
//
// 结构：('IBusText', a{sv}, text, IBusAttrList) —— text 为第 3 字段；
// 某些路径外层多包一层 variant（iterValue 已展开）。
func ibusText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		if len(t) >= 3 {
			if s, ok := t[2].(string); ok {
				return s
			}
		}
	}
	return ""
}

// ibusTextAttrs 提取 IBusText 的文本与属性列表（第 3/4 字段）。
func ibusTextAttrs(v any) (string, []any) {
	flat, ok := v.([]any)
	if !ok || len(flat) < 3 {
		return ibusText(v), nil
	}
	text, _ := flat[2].(string)
	if len(flat) >= 4 {
		if al, ok := flat[3].([]any); ok && len(al) >= 3 {
			if attrs, ok := al[2].([]any); ok {
				return text, attrs
			}
		}
	}
	return text, nil
}

// ibusAttrClauses 把 IBusAttribute 下划线（type=1；索引=rune 偏移，与 GTK
// g_utf8_offset_to_pointer 语义一致）映射为组合分段；其他属性忽略。
func ibusAttrClauses(attrs []any) []textinput.CompositionClause {
	var out []textinput.CompositionClause
	for _, it := range attrs {
		f, ok := it.([]any)
		if !ok || len(f) < 6 {
			continue
		}
		typ, ok1 := asU32(f[2])
		val, ok2 := asU32(f[3])
		beg, ok3 := asU32(f[4])
		end, ok4 := asU32(f[5])
		if !ok1 || !ok2 || !ok3 || !ok4 || typ != 1 || end <= beg {
			continue
		}
		var kind textinput.ClauseKind
		switch val {
		case 0:
			continue
		case 2:
			kind = textinput.ClauseTarget
		case 3:
			kind = textinput.ClauseConverted
		default:
			kind = textinput.ClauseInput
		}
		out = append(out, textinput.CompositionClause{
			Range: textinput.RangeOf(int32(beg), int32(end)),
			Kind:  kind,
		})
	}
	return out
}

func asU32(v any) (uint32, bool) {
	switch t := v.(type) {
	case uint32:
		return t, true
	case int32:
		if t >= 0 {
			return uint32(t), true
		}
	case int:
		if t >= 0 {
			return uint32(t), true
		}
	}
	return 0, false
}

var _ textinput.Method = (*Method)(nil)
var _ textinput.KeyFilter = (*Method)(nil)
var _ textinput.CompositionState = (*Method)(nil)
var _ textinput.CompositionResetter = (*Method)(nil)
var _ textinput.SurroundingTexter = (*binding)(nil)
