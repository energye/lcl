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

	// IBUS_CAP_PREEDIT_TEXT|AUXILIARY|LOOKUP_TABLE|FOCUS|PROPERTY|SURROUNDING
	capAll = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5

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

	focusedWin uintptr
	focused    textinput.Client
	focusedTyp textinput.InputType
	caret      geom.Rect
	caretOK    bool

	engineSet bool
	composing bool

	// 期望中文输入模式：等引擎注册 InputMode 属性后再激活一次
	// （引擎实例化与属性注册有竞态，早发会被丢弃——本轮实测）。
	wantInputMode bool
	modeApplied   bool

	// ForwardKeyEvent 回传（被转发键回到引擎键链）。
	forwardKey uint32
	forwardOK  bool

	// 输入属性（RegisterProperties/UpdateProperty 累积；菜单用）。
	props []textinput.Property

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

// New 创建 IBus 后端（未连接；Start 才连总线）。
func New() *Method { return &Method{} }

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
	if a := os.Getenv("IBUS_ADDRESS"); a != "" {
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
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "IBUS_ADDRESS=") {
				addr := strings.TrimSpace(strings.TrimPrefix(line, "IBUS_ADDRESS="))
				if addr != "" && !seen[addr] {
					seen[addr] = true
					out = append(out, addr)
				}
			}
		}
	}
	return out
}

// Start 记录宿主并尝试连接；daemon 不在时保持惰性（重连热启用）。
func (m *Method) Start(host textinput.Host) error {
	m.mu.Lock()
	m.host = host
	err := m.ensureConnectedLocked()
	m.mu.Unlock()
	if err != nil {
		tracef("start 未连接（惰性）: %v", err)
		return nil
	}
	m.pushCaret()
	m.drain()
	return nil
}

// ensureConnectedLocked 确保连接与输入上下文存在；daemon 重启后按地址
// 候选重建并回放能力/焦点/引擎（调用方持锁；仅总线调用，无 Client 回调）。
func (m *Method) ensureConnectedLocked() error {
	if m.conn != nil {
		return nil
	}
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
		m.conn, m.ctx = c, path
		tracef("bus=%s ctx=%s", addr, path)
		_ = c.AddMatch(fmt.Sprintf("type='signal',path='%s',interface='%s'", path, icIface))
		_ = c.AddMatch(fmt.Sprintf("type='signal',sender='%s',path='%s'", ibusService, path))
		_ = c.AddMatch(fmt.Sprintf(
			"type='signal',sender='%s',path='%s',interface='%s',member='GlobalEngineChanged'",
			ibusService, ibusPath, ibusIface))
		// 回放（daemon 重启重建后保持一致）。
		tracef("replay: caps")
		c.Call(ibusService, path, icIface, "SetCapabilities", uint32(capAll))
		if m.focused != nil && m.focusedTyp != textinput.InputPassword {
			tracef("replay: focusin+engine=%s", m.eng)
			c.Call(ibusService, path, icIface, "FocusIn")
			if m.eng != "" {
				c.Call(ibusService, path, icIface, "SetEngine", m.eng)
				m.wantInputMode, m.modeApplied = true, false
			}
			m.props = nil
			m.surroundOK = false
		}
		m.lastErr = nil
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("ibus: 未找到 IBus 私有总线地址（~/.config/ibus/bus 无注册文件）")
	}
	m.lastErr = lastErr
	return lastErr
}

// dropBus 断连处理：关闭旧连接并标记离线（Client 回调制外）。
//
// 下一次按键/焦点经 ensureConnectedLocked 按地址候选热重建。
func (m *Method) dropBus() {
	var c textinput.Client
	m.mu.Lock()
	if m.focused != nil && !m.focused.Value().Composing.IsEmpty() {
		c = m.focused
	}
	if m.conn != nil {
		m.conn.Close()
	}
	m.conn, m.ctx = nil, ""
	m.surroundOK = false
	m.composing = false
	m.mu.Unlock()
	if c != nil {
		c.CancelComposing()
	}
	tracef("daemon 断连，离线（下次交互重建）")
}

// Prewarm 预激活：Start 已连接；此处把引擎推起来（代价前移）。
func (m *Method) Prewarm() error {
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	m.mu.Unlock()
	if conn == nil {
		return nil
	}
	// 预设能力位（Focus 时还要再过一遍，幂等）。
	conn.Call(ibusService, ctx, icIface, "SetCapabilities", uint32(capAll))
	return nil
}

// Stop 释放连接。
func (m *Method) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conn != nil {
		m.conn.Close()
		m.conn = nil
	}
	m.ctx = ""
	m.focused = nil
	m.focusedWin = 0
	m.engineSet = false
}

// Attach 创建窗口会话（共享上下文；每窗一个 Binding 记录类型）。
func (m *Method) Attach(winID uintptr) (textinput.Binding, error) {
	return &binding{m: m, winID: winID}, nil
}

// binding 是单窗口会话。
type binding struct {
	m     *Method
	winID uintptr
}

func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	m := b.m
	m.mu.Lock()
	_ = m.ensureConnectedLocked()
	conn, ctx := m.conn, m.ctx
	m.focusedWin, m.focused, m.focusedTyp = b.winID, c, t
	m.mu.Unlock()
	if conn == nil {
		return nil // daemon 缺席：惰性等待下次交互
	}
	if t == textinput.InputPassword {
		// 密码：不接引擎（FilterKey 直接放行；不 FocusIn 防组合）。
		conn.Call(ibusService, ctx, icIface, "FocusOut")
		return nil
	}
	conn.Call(ibusService, ctx, icIface, "SetCapabilities", uint32(capAll))
	if _, err := conn.Call(ibusService, ctx, icIface, "FocusIn"); err != nil {
		tracef("focus in 失败: %v", err)
		m.dropBus()
		return nil
	}
	// 每次聚焦幂等应用当前引擎：预聚焦的 SetEngine 可能只改了全局而
	// 未落到本上下文（引擎不实现→无属性/不消费，live 探针实证）。
	m.mu.Lock()
	eng := m.eng
	m.mu.Unlock()
	if eng == "" {
		eng = os.Getenv("WG_IBUS_ENGINE")
		if eng == "" {
			eng = "libpinyin"
		}
	}
	if _, err := conn.Call(ibusService, ctx, icIface, "SetEngine", eng); err == nil {
		m.mu.Lock()
		m.eng, m.engineSet = eng, true
		m.wantInputMode, m.modeApplied = true, false
		m.props = nil
		m.mu.Unlock()
		tracef("engine=%s 待属性注册后激活输入模式", eng)
	} else {
		tracef("SetEngine(%s) 失败: %v", eng, err)
	}
	tracef("focus win=%d typ=%d", b.winID, t)
	m.pushCaret()
	m.drain()
	return nil
}

func (b *binding) Blur() {
	m := b.m
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	if m.focusedWin == b.winID {
		m.focused, m.focusedWin = nil, 0
	}
	m.mu.Unlock()
	if conn != nil {
		conn.Call(ibusService, ctx, icIface, "FocusOut")
		m.drain()
	}
}

// SetCaret 上报光标（客户区物理像素）→ 换算屏幕坐标下发候选定位。
func (b *binding) SetCaret(rect geom.Rect) {
	m := b.m
	m.mu.Lock()
	m.caret, m.caretOK = rect, true
	m.mu.Unlock()
	m.pushCaret()
}

func (m *Method) pushCaret() {
	m.mu.Lock()
	conn, ctx := m.conn, m.ctx
	caret, ok := m.caret, m.caretOK
	win := m.focusedWin
	m.mu.Unlock()
	if conn == nil || !ok || m.focused == nil {
		return
	}
	x, y := int(caret.Min.X), int(caret.Min.Y)
	// 窗口屏幕原点（宿主提供则换算绝对坐标；Wayland 无原点能力时按客户
	// 区坐标上报，候选面板在无 panel 的会话下不可见，属已标注缺口）。
	if hs, okh := m.host.(textinput.HostScreen); okh && win != 0 {
		if sx, sy, sok := hs.ScreenOrigin(win); sok {
			x += sx
			y += sy
		}
	}
	conn.Call(ibusService, ctx, icIface, "SetCursorLocation",
		int32(x), int32(y), int32(caret.W()), int32(caret.H()))
}

// SetSurroundingText 实现 textinput.SurroundingTexter（去重后下发）。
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
	conn, ctx := m.conn, m.ctx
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
}

func (b *binding) Detach() {}

// FilterKey 同步裁决按键（IBus ProcessKeyEvent）。
func (m *Method) FilterKey(winID uintptr, in textinput.KeyInput) bool {
	m.mu.Lock()
	_ = m.ensureConnectedLocked()
	conn, ctx := m.conn, m.ctx
	typ := m.focusedTyp
	focused := m.focused
	m.mu.Unlock()
	if conn == nil || focused == nil || typ == textinput.InputPassword {
		return false
	}
	state := in.State
	if !in.Down {
		state |= modReleased
	}
	m.mu.Lock()
	m.forwardOK = false
	m.mu.Unlock()
	t0 := time.Now()
	rep, err := conn.Call(ibusService, ctx, icIface, "ProcessKeyEvent",
		in.KeyVal, in.KeyCode, state)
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
		m.dropBus()
	}
	m.drain()
	m.mu.Lock()
	forwarded := m.forwardOK && m.forwardKey == in.KeyVal
	m.mu.Unlock()
	tracef("key kv=%x kc=%d st=%x down=%v -> consumed=%v fwd=%v (%v)",
		in.KeyVal, in.KeyCode, state, in.Down, consumed, forwarded, time.Since(t0))
	if forwarded {
		return false // IBus ForwardKeyEvent：本键回到引擎键链
	}
	return consumed
}

// Composing 报告组合状态（宿主按键路由/文本抑制用）。
func (m *Method) Composing(winID uintptr) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.composing
}

// drain 排空入站信号并驱动 Client（UI 线程）。
func (m *Method) drain() {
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
		text := ibusText(args[0])
		visible, _ := args[2].(bool)
		cursor := int32(-1)
		if v, ok := args[1].(uint32); ok {
			cursor = int32(v)
		}
		m.mu.Lock()
		c := m.focused
		m.mu.Unlock()
		if c == nil {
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
		c.SetComposingRegion(r, text, style)
		tracef("preedit %q region=%v cursor=%d", text, r, cursor)
		m.mu.Lock()
		m.composing = true
		m.mu.Unlock()
	case "CommitText":
		if len(args) < 1 {
			return
		}
		text := ibusText(args[0])
		m.mu.Lock()
		c := m.focused
		m.mu.Unlock()
		if c == nil || text == "" {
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
	case "HidePreeditText":
		m.mu.Lock()
		c := m.focused
		m.mu.Unlock()
		if c != nil && !c.Value().Composing.IsEmpty() {
			c.CancelComposing()
		}
		m.mu.Lock()
		m.composing = false
		m.mu.Unlock()
	case "RegisterProperties":
		m.updateProps(args, true)
		if !strings.Contains(fmt.Sprint(args), "InputMode") {
			return
		}
		m.activateInputModeOnce()
	case "UpdateProperty":
		m.updateProps(args, false)
		if !strings.Contains(fmt.Sprint(args), "InputMode") {
			return
		}
		m.activateInputModeOnce()
	case "ForwardKeyEvent":
		// daemon 要求把按键原样送入引擎键链：本键改走未消费路径。
		if len(args) >= 1 {
			if kv, ok := args[0].(uint32); ok {
				m.mu.Lock()
				m.forwardKey, m.forwardOK = kv, true
				m.mu.Unlock()
			}
		}
	case "DeleteSurroundingText":
		if len(args) < 2 {
			return
		}
		off, _ := args[0].(int32)
		size, _ := args[1].(uint32)
		m.mu.Lock()
		c := m.focused
		m.mu.Unlock()
		if c != nil {
			if d, ok := c.(textinput.SurroundingTextDeleter); ok {
				d.DeleteSurroundingText(int(off), uint(size))
				tracef("delete surrounding off=%d size=%d", off, size)
			}
		}
	case "GlobalEngineChanged":
		if len(args) < 1 {
			return
		}
		name, _ := args[0].(string)
		if name == "" {
			return
		}
		m.mu.Lock()
		conn, ctx := m.conn, m.ctx
		m.eng, m.engineSet = name, true
		m.mu.Unlock()
		tracef("global engine -> %s", name)
		if conn != nil && ctx != "" {
			conn.Call(ibusService, ctx, icIface, "SetEngine", name)
		}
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

var _ textinput.Method = (*Method)(nil)
var _ textinput.KeyFilter = (*Method)(nil)
var _ textinput.CompositionState = (*Method)(nil)
var _ textinput.SurroundingTexter = (*binding)(nil)
