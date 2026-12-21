//go:build linux

package x11

// EWMH / ICCCM 窗口管理属性（成熟 X11 客户端基线）：
//   - WM_CLASS / _NET_WM_PID / _NET_WM_WINDOW_TYPE（桌面识别与分组）；
//   - _NET_WM_STATE（最大化/全屏/置顶/HIDDEN）与 WM_CHANGE_STATE（最小化）；
//   - WM_NORMAL_HINTS（min/max 客户区尺寸）；
//   - _NET_ACTIVE_WINDOW（激活请求，焦点窃取防护下唯一正路）；
//   - Xft.dpi（RESOURCE_MANAGER）读取，作为整进程 DPI 来源。
//
// 语义对齐 GTK3/Qt5 X11 后端：初始状态写 _NET_WM_STATE 属性（Map 前），
// 运行期用 ClientMessage 请求 WM 变更；最小化走 WM_CHANGE_STATE。

import (
	"encoding/binary"
	"os"
	"strconv"
	"strings"

	"github.com/energye/lcl/wg/platform"
)

// ewmhAtoms 是 EWMH/ICCCM 原子集合（连接级缓存）。
type ewmhAtoms struct {
	utf8, wmName            uint32
	wmClass                 uint32
	wmProtocols, wmDelete   uint32
	wmNormalHints           uint32
	wmSizeHints             uint32
	wmChangeState           uint32
	netWmName               uint32
	netWmPid                uint32
	netWmWindowType         uint32
	netWmWindowTypeNormal   uint32
	netWmState              uint32
	netWmStateMaxVert       uint32
	netWmStateMaxHorz       uint32
	netWmStateFullscreen    uint32
	netWmStateAbove         uint32
	netWmStateFocused       uint32
	netWmStateHidden        uint32
	netActiveWindow         uint32
	netWmSyncRequestCounter uint32
	resourceManager         uint32
}

func (a *App) initEWMH(c *Conn) {
	if a.ew != nil {
		return
	}
	ew := &ewmhAtoms{}
	get := func(name string) uint32 {
		v, err := c.InternAtom(name, false)
		if err != nil {
			return 0
		}
		return v
	}
	ew.utf8 = get("UTF8_STRING")
	ew.wmName = 39 // XA_STRING
	ew.wmClass = get("WM_CLASS")
	ew.wmProtocols = get("WM_PROTOCOLS")
	ew.wmDelete = get("WM_DELETE_WINDOW")
	ew.wmNormalHints = get("WM_NORMAL_HINTS")
	ew.wmSizeHints = get("WM_SIZE_HINTS")
	ew.wmChangeState = get("WM_CHANGE_STATE")
	ew.netWmName = get("_NET_WM_NAME")
	ew.netWmPid = get("_NET_WM_PID")
	ew.netWmWindowType = get("_NET_WM_WINDOW_TYPE")
	ew.netWmWindowTypeNormal = get("_NET_WM_WINDOW_TYPE_NORMAL")
	ew.netWmState = get("_NET_WM_STATE")
	ew.netWmStateMaxVert = get("_NET_WM_STATE_MAXIMIZED_VERT")
	ew.netWmStateMaxHorz = get("_NET_WM_STATE_MAXIMIZED_HORZ")
	ew.netWmStateFullscreen = get("_NET_WM_STATE_FULLSCREEN")
	ew.netWmStateAbove = get("_NET_WM_STATE_ABOVE")
	ew.netWmStateFocused = get("_NET_WM_STATE_FOCUSED")
	ew.netWmStateHidden = get("_NET_WM_STATE_HIDDEN")
	ew.netActiveWindow = get("_NET_ACTIVE_WINDOW")
	ew.netWmSyncRequestCounter = get("_NET_WM_SYNC_REQUEST_COUNTER")
	ew.resourceManager = get("RESOURCE_MANAGER")
	a.mu.Lock()
	a.ew = ew
	a.mu.Unlock()
}

// appID 返回 X11 WM_CLASS 的 instance/class（WG_X11_CLASS 可覆盖，
// 与 Wayland WG_WL_APPID 同口径，便于测试与桌面集成）。
func appID() string {
	if v := os.Getenv("WG_X11_CLASS"); v != "" {
		return v
	}
	return "wg-window"
}

// applyWindowProps 设置窗口的静态属性（Map 前调用）。
func (w *Window) applyWindowProps() {
	c := w.conn()
	w.app.mu.Lock()
	ew := w.app.ew
	w.app.mu.Unlock()
	if ew == nil {
		return
	}
	// WM_CLASS：instance\0class\0（XA_STRING）。
	id := appID()
	cls := make([]byte, 0, len(id)*2+2)
	cls = append(cls, []byte(id)...)
	cls = append(cls, 0)
	cls = append(cls, []byte(id)...)
	cls = append(cls, 0)
	_ = c.ChangeProperty(w.wid, ew.wmClass, 39, 8, cls)
	// _NET_WM_PID（CARDINAL）。
	var pid [4]byte
	binary.LittleEndian.PutUint32(pid[:], uint32(os.Getpid()))
	_ = c.ChangeProperty(w.wid, ew.netWmPid, 6 /*XA_CARDINAL*/, 32, pid[:])
	// _NET_WM_WINDOW_TYPE = NORMAL。
	if ew.netWmWindowTypeNormal != 0 {
		var typ [4]byte
		binary.LittleEndian.PutUint32(typ[:], ew.netWmWindowTypeNormal)
		_ = c.ChangeProperty(w.wid, ew.netWmWindowType, 4 /*XA_ATOM*/, 32, typ[:])
	}
	// WM_NORMAL_HINTS（ICCCM 18×CARD32；仅有约束时写，避免影响可缩放）。
	w.applySizeHints()
	// 初始状态：_NET_WM_STATE 属性（Map 前）。
	var states []uint32
	if w.spec.Maximized {
		states = append(states, ew.netWmStateMaxVert, ew.netWmStateMaxHorz)
	}
	if w.spec.Fullscreen {
		states = append(states, ew.netWmStateFullscreen)
	}
	if w.spec.AlwaysOnTop {
		states = append(states, ew.netWmStateAbove)
	}
	if len(states) > 0 && ew.netWmState != 0 {
		buf := make([]byte, 4*len(states))
		for i, s := range states {
			binary.LittleEndian.PutUint32(buf[i*4:], s)
		}
		_ = c.ChangeProperty(w.wid, ew.netWmState, 4, 32, buf)
	}
}

// applySizeHints 写 WM_NORMAL_HINTS（客户区 min/max）。
func (w *Window) applySizeHints() {
	c := w.conn()
	w.app.mu.Lock()
	ew := w.app.ew
	w.app.mu.Unlock()
	if ew == nil || ew.wmNormalHints == 0 {
		return
	}
	sp := w.spec
	if sp.MinWidth <= 0 && sp.MinHeight <= 0 && sp.MaxWidth <= 0 && sp.MaxHeight <= 0 {
		return
	}
	var hints [18]uint32
	flags := uint32(0)
	if sp.MinWidth > 0 || sp.MinHeight > 0 {
		flags |= 1 << 4 // PMinSize
		hints[5] = uint32(max32(sp.MinWidth, 0))
		hints[6] = uint32(max32(sp.MinHeight, 0))
	}
	if sp.MaxWidth > 0 || sp.MaxHeight > 0 {
		flags |= 1 << 5 // PMaxSize
		hints[7] = uint32(max32(sp.MaxWidth, 0))
		hints[8] = uint32(max32(sp.MaxHeight, 0))
	}
	hints[0] = flags
	buf := make([]byte, len(hints)*4)
	for i, v := range hints {
		binary.LittleEndian.PutUint32(buf[i*4:], v)
	}
	_ = c.ChangeProperty(w.wid, ew.wmNormalHints, ew.wmSizeHints, 32, buf)
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

// sendRootMessage 向根窗口发送 32 位 ClientMessage（EWMH 请求标准路径）。
func (w *Window) sendRootMessage(msgType uint32, data [5]uint32) {
	c := w.conn()
	var ev [32]byte
	ev[0] = EvClientMessage
	ev[1] = 32
	// XClientMessageEvent.window = 消息所指窗口（不是 SendEvent 目标 root；
	// WM 从 root 收取后按该字段定位客户窗口）。
	binary.LittleEndian.PutUint32(ev[4:], w.wid)
	binary.LittleEndian.PutUint32(ev[8:], msgType)
	for i := 0; i < 5; i++ {
		binary.LittleEndian.PutUint32(ev[12+i*4:], data[i])
	}
	// SubstructureNotify|SubstructureRedirect：WM 通过该掩码接收。
	trace("ewmh: message type=%d win=%d data=%v", msgType, w.wid, data)
	_ = c.SendEventMask(c.Setup().Root, 1<<19|1<<20, ev)
}

// setStateProperty 一次性重写当前 _NET_WM_STATE 属性（初始状态用）。
func (w *Window) writeStateProperty(states []uint32) {
	c := w.conn()
	w.app.mu.Lock()
	ew := w.app.ew
	w.app.mu.Unlock()
	if ew == nil || ew.netWmState == 0 {
		return
	}
	buf := make([]byte, 4*len(states))
	for i, s := range states {
		binary.LittleEndian.PutUint32(buf[i*4:], s)
	}
	_ = c.ChangeProperty(w.wid, ew.netWmState, 4, 32, buf)
}

// SetWindowState 实现 platform.WindowStateController。
func (w *Window) SetWindowState(st platform.WindowState) {
	if !w.OnUIThread() {
		w.InvokeSync(func() { w.SetWindowState(st) })
		return
	}
	c := w.conn()
	w.app.mu.Lock()
	ew := w.app.ew
	w.app.mu.Unlock()
	if ew == nil || ew.netWmState == 0 {
		return
	}
	// 最小化：ICCCM WM_CHANGE_STATE → IconicState。
	if st == platform.WindowStateMinimized {
		w.sendRootMessage(ew.wmChangeState, [5]uint32{3 /*IconicState*/, 0, 0, 0, 0})
		return
	}
	// 目标状态：先移除互斥状态，再加目标（EWMH 推荐顺序在单条消息里
	// 只能两个 atom；分两条发，WM 按序处理）。
	remove := func(atoms ...uint32) {
		for _, a := range atoms {
			if a != 0 {
				w.sendRootMessage(ew.netWmState, [5]uint32{0 /*remove*/, a, 0, 1, 0})
			}
		}
	}
	add := func(atoms ...uint32) {
		for _, a := range atoms {
			if a != 0 {
				w.sendRootMessage(ew.netWmState, [5]uint32{1 /*add*/, a, 0, 1, 0})
			}
		}
	}
	switch st {
	case platform.WindowStateNormal:
		remove(ew.netWmStateMaxVert, ew.netWmStateMaxHorz, ew.netWmStateFullscreen)
		// 若当前被图标化，Map 恢复（ICCCM 去图标化标准路径）。
		_ = c.MapWindow(w.wid)
	case platform.WindowStateMaximized:
		remove(ew.netWmStateFullscreen)
		add(ew.netWmStateMaxVert, ew.netWmStateMaxHorz)
	case platform.WindowStateFullscreen:
		remove(ew.netWmStateMaxVert, ew.netWmStateMaxHorz)
		add(ew.netWmStateFullscreen)
	}
	w.mu.Lock()
	w.state = st
	w.mu.Unlock()
}

// SetAlwaysOnTop 实现 platform.TopmostController。
func (w *Window) SetAlwaysOnTop(on bool) {
	if !w.OnUIThread() {
		w.InvokeSync(func() { w.SetAlwaysOnTop(on) })
		return
	}
	w.app.mu.Lock()
	ew := w.app.ew
	w.app.mu.Unlock()
	if ew == nil || ew.netWmStateAbove == 0 {
		return
	}
	action := uint32(0)
	if on {
		action = 1
	}
	w.sendRootMessage(ew.netWmState, [5]uint32{action, ew.netWmStateAbove, 0, 1, 0})
}

// requestActivate 请求 WM 激活本窗（_NET_ACTIVE_WINDOW，source=1）。
func (w *Window) requestActivate() {
	w.app.mu.Lock()
	ew := w.app.ew
	w.app.mu.Unlock()
	if ew == nil || ew.netActiveWindow == 0 {
		_ = w.conn().SetInputFocus(w.wid)
		return
	}
	w.sendRootMessage(ew.netActiveWindow, [5]uint32{1, 0, 0, 0, 0})
	// 无 WM（Xvfb）时 _NET_ACTIVE_WINDOW 无人处理：ICCCM 兜底直接
	// SetInputFocus（GTK 无 WM 同路径），保证键盘可达。
	_ = w.conn().SetInputFocus(w.wid)
}

// readXftDPI 从根窗口 RESOURCE_MANAGER 读取 Xft.dpi（无则 96）。
//
// 成熟框架（GTK3/Qt5）X11 后端的整进程 DPI 来源；桌面未设置时回退 96，
// 与 Win32 96 DPI=1 同口径。Xvfb 验收可用 xrdb -merge 设置。
func (a *App) readXftDPI() float32 {
	c := a.conn
	a.mu.Lock()
	ew := a.ew
	a.mu.Unlock()
	if c == nil || ew == nil || ew.resourceManager == 0 {
		return 1
	}
	data, typ, err := c.GetProperty(c.Setup().Root, ew.resourceManager, 31 /*XA_STRING*/, 1<<18)
	if err != nil || typ == 0 || len(data) == 0 {
		return 1
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Xft.dpi:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "Xft.dpi:"))
		if i := strings.IndexAny(rest, " \t\r"); i >= 0 {
			rest = rest[:i]
		}
		v, err := strconv.ParseFloat(rest, 32)
		if err == nil && v >= 48 && v <= 480 {
			return float32(v / 96.0)
		}
	}
	return 1
}

// watchRootChanges 选择根窗口 PropertyChange（Xft.dpi 变更）与
// StructureNotify（屏幕尺寸变化）事件。
func (a *App) watchRootChanges(c *Conn) {
	if err := c.ChangeWindowAttributes(c.Setup().Root, 0x800 /*CWEventMask*/, MaskPropertyChg|MaskStructureNoti); err != nil {
		trace("root property watch: %v", err)
	}
}

// handleRootEvent 处理根窗口级事件（DPI/屏幕变化）。
func (a *App) handleRootEvent(ev Event) bool {
	if ev.EventWin != a.conn.Setup().Root {
		return false
	}
	switch ev.Type {
	case EvPropertyNotify:
		a.mu.Lock()
		ew := a.ew
		a.mu.Unlock()
		if ew != nil && ev.Selection == ew.resourceManager {
			a.applyScale(a.readXftDPI())
		}
		return true
	case EvConfigureNotify:
		// 屏幕分辨率变化：DPI 可能随之改变（Xft.dpi 由桌面重写）。
		a.applyScale(a.readXftDPI())
		return true
	}
	return false
}

// applyScale 把整进程 DPI 下发到全部窗口（引擎 DPISink 路径）。
func (a *App) applyScale(scale float32) {
	if scale <= 0 {
		scale = 1
	}
	a.mu.Lock()
	if a.scale == scale {
		a.mu.Unlock()
		return
	}
	a.scale = scale
	wins := make([]*Window, 0, len(a.windows))
	for _, w := range a.windows {
		wins = append(wins, w)
	}
	a.mu.Unlock()
	for _, w := range wins {
		w.mu.Lock()
		w.scale = scale
		w.mu.Unlock()
		if b := w.binder.Load(); b != nil {
			b.updateScale(scale)
		}
	}
}

// 编译期断言。
var _ platform.WindowStateController = (*Window)(nil)
var _ platform.TopmostController = (*Window)(nil)
