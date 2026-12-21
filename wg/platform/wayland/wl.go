//go:build linux

package wayland

import (
	"sync/atomic"

	"github.com/energye/lcl/wg/platform/wayland/proto"
)

// 核心协议对象与请求/事件封装（只覆盖 wg 壳所需子集）。
//
// 对象 opcode 与事件序按 wayland.xml / xdg-shell.xml 定义；绑定版本取
// min(服务器版本, 我们实现的版本)，见各 Get/Bind。

// wl_shm pixel format。
const (
	FormatARGB8888 = 0
	FormatXRGB8888 = 1
)

// Registry 是 wl_registry。
type Registry struct {
	Object
	Globals  map[string]RegistryGlobal
	List     []RegistryGlobal // 全量（同名 global 可多个，如多 wl_output）
	onGlobal func(RegistryGlobal)
}

// GetRegistry 创建 registry 并开始接收 global 事件。
func (c *Conn) GetRegistry(onGlobal func(RegistryGlobal)) (*Registry, error) {
	r := &Registry{Globals: map[string]RegistryGlobal{}, onGlobal: onGlobal}
	r.conn, r.id = c, c.NewID()
	c.objs[r.id] = r
	if err := c.newMsg(1, proto.DisplayGetRegistry).u32(r.id).Send(); err != nil { // wl_display.get_registry
		return nil, err
	}
	return r, nil
}

// bind 底层：把 global 绑定到新对象并把 handler 注册进分发表。
func (r *Registry) bind(g RegistryGlobal, version uint32, handler any) uint32 {
	if version > g.Version {
		version = g.Version
	}
	id := r.conn.NewID()
	r.conn.objs[id] = handler
	r.conn.newMsg(r.id, proto.RegistryBind).u32(g.Name).str(g.Interface).u32(version).u32(id).Send()
	return id
}

// NewCompositor 绑定 wl_compositor（≤4）。
func (r *Registry) NewCompositor(g RegistryGlobal) *Compositor {
	co := &Compositor{}
	co.id = r.bind(g, 4, co)
	co.conn = r.conn
	return co
}

// NewShm 绑定 wl_shm（v1）。
func (r *Registry) NewShm(g RegistryGlobal) *Shm {
	sh := &Shm{}
	sh.id = r.bind(g, 1, sh)
	sh.conn = r.conn
	return sh
}

// NewXdgWMBase 绑定 xdg_wm_base（≤2）。
func (r *Registry) NewXdgWMBase(g RegistryGlobal) *XdgWMBase {
	x := &XdgWMBase{}
	x.id = r.bind(g, 2, x)
	x.conn = r.conn
	return x
}

// NewSeat 绑定 wl_seat（≤8；axis_value120 需 v8）。
func (r *Registry) NewSeat(g RegistryGlobal) *Seat {
	s := &Seat{}
	s.id = r.bind(g, 8, s)
	s.conn = r.conn
	return s
}

// NewOutput 绑定 wl_output（≤4）。
func (r *Registry) NewOutput(g RegistryGlobal) *Output {
	o := &Output{Scale: 1}
	o.id = r.bind(g, 4, o)
	o.conn = r.conn
	return o
}

func (r *Registry) handle(m *Msg) {
	switch m.Op {
	case 0: // global
		g := RegistryGlobal{Name: m.U32(), Interface: m.Str(), Version: m.U32()}
		r.Globals[g.Interface] = g
		r.List = append(r.List, g)
		if traceWL {
			tracef("registry: global %s v%d", g.Interface, g.Version)
		}
		if r.onGlobal != nil {
			r.onGlobal(g)
		}
	case 1: // global_remove
	}
}

// register 把一个已绑定对象注册进分发表。
func (c *Conn) register(id uint32, h any) { c.objs[id] = h }

// ── wl_compositor / wl_surface ──────────────────────────────────────

// Compositor 是 wl_compositor。
type Compositor struct{ Object }

// CreateSurface 创建 wl_surface。
func (co *Compositor) CreateSurface() *Surface {
	s := &Surface{}
	s.conn, s.id = co.conn, co.conn.NewID()
	co.conn.register(s.id, s)
	s.conn.newMsg(co.id, proto.CompositorCreateSurface).u32(s.id).Send()
	return s
}

// Surface 是 wl_surface（enter/leave 跟踪其所在输出，供多屏缩放）。
type Surface struct {
	Object
	OnOutputEnter func(output uint32)
	OnOutputLeave func(output uint32)
}

func (s *Surface) handle(m *Msg) {
	switch m.Op {
	case 0: // enter(output)
		if s.OnOutputEnter != nil {
			s.OnOutputEnter(m.U32())
		}
	case 1: // leave(output)
		if s.OnOutputLeave != nil {
			s.OnOutputLeave(m.U32())
		}
	}
}

func (s *Surface) Destroy() {
	if s.conn == nil {
		return
	}
	s.conn.newMsg(s.id, proto.SurfaceDestroy).Send()
	delete(s.conn.objs, s.id)
}
func (s *Surface) Attach(b *Buffer, dx, dy int32) {
	m := s.conn.newMsg(s.id, proto.SurfaceAttach)
	if b != nil {
		m.u32(b.id)
	} else {
		m.u32(0)
	}
	m.i32(dx).i32(dy).Send()
}
func (s *Surface) Damage(x, y, w, h int32) {
	s.conn.newMsg(s.id, proto.SurfaceDamage).i32(x).i32(y).i32(w).i32(h).Send()
}
func (s *Surface) DamageBuffer(x, y, w, h int32) {
	s.conn.newMsg(s.id, proto.SurfaceDamageBuffer).i32(x).i32(y).i32(w).i32(h).Send()
}
func (s *Surface) Commit() { s.conn.newMsg(s.id, proto.SurfaceCommit).Send() }
func (s *Surface) SetBufferScale(n int32) {
	s.conn.newMsg(s.id, proto.SurfaceSetBufferScale).i32(n).Send()
}

// FrameRequest 是一次 wl_surface.frame 回调。
type FrameRequest struct {
	obj  *frameObj
	id   uint32
	conn *Conn
}

type frameObj struct {
	done   atomic.Bool
	onDone func()
}

// Frame 请求下一次呈现帧回调（v1 节拍用）。
func (s *Surface) Frame(onDone func()) *FrameRequest {
	f := &frameObj{onDone: onDone}
	id := s.conn.NewID()
	s.conn.objs[id] = f
	s.conn.newMsg(s.id, proto.SurfaceFrame).u32(id).Send()
	return &FrameRequest{obj: f, id: id, conn: s.conn}
}

// Cancel 丢弃未完成的帧回调对象（窗口关闭时调用；wl_callback 无 destroy
// 请求，done 前由客户端从对象表摘除即可终止本地引用）。
func (f *FrameRequest) Cancel() {
	if f == nil || f.conn == nil {
		return
	}
	delete(f.conn.objs, f.id)
}

// ── wl_shm ─────────────────────────────────────────────────────────

// Shm 是 wl_shm。
type Shm struct{ Object }

// CreatePool 创建共享内存池（fd 走附属数据）。
func (sh *Shm) CreatePool(fd int, size int32) *ShmPool {
	p := &ShmPool{}
	p.conn, p.id = sh.conn, sh.conn.NewID()
	sh.conn.register(p.id, p)
	sh.conn.newMsg(sh.id, proto.ShmCreatePool).u32(p.id).fd(fd).i32(size).Send()
	return p
}

// ShmPool 是 wl_shm_pool。
type ShmPool struct{ Object }

func (p *ShmPool) CreateBuffer(offset, w, h, stride int32, format uint32) *Buffer {
	b := &Buffer{}
	b.conn, b.id = p.conn, p.conn.NewID()
	b.released.Store(true) // 从未 attach：立即可用
	p.conn.register(b.id, b)
	p.conn.newMsg(p.id, proto.ShmPoolCreateBuffer).u32(b.id).i32(offset).i32(w).i32(h).i32(stride).u32(format).Send()
	return b
}
func (p *ShmPool) Resize(size int32) { p.conn.newMsg(p.id, proto.ShmPoolResize).i32(size).Send() }
func (p *ShmPool) Destroy()          { p.conn.newMsg(p.id, proto.ShmPoolDestroy).Send() }

// Buffer 是 wl_buffer。
type Buffer struct {
	Object
	released  atomic.Bool
	onRelease func()
}

func (b *Buffer) Destroy()       { b.conn.newMsg(b.id, proto.BufferDestroy).Send() }
func (b *Buffer) Released() bool { return b.released.Load() }
func (b *Buffer) ResetReleased() { b.released.Store(false) }

// ── xdg_wm_base / xdg_surface / xdg_toplevel ────────────────────────

// XdgWMBase 是 xdg_wm_base。
type XdgWMBase struct{ Object }

// GetXdgSurface 创建 xdg_surface。
func (x *XdgWMBase) GetXdgSurface(s *Surface) *XdgSurface {
	xs := &XdgSurface{}
	xs.conn, xs.id = x.conn, x.conn.NewID()
	x.conn.register(xs.id, xs)
	x.conn.newMsg(x.id, proto.WMBaseGetXdgSurface).u32(xs.id).u32(s.id).Send()
	return xs
}

// Pong 应答 ping。
func (x *XdgWMBase) Pong(serial uint32) { x.conn.newMsg(x.id, proto.WMBasePong).u32(serial).Send() }

// XdgSurface 是 xdg_surface。
type XdgSurface struct {
	Object
	OnConfigure func(serial uint32)
}

func (xs *XdgSurface) GetToplevel() *XdgToplevel {
	t := &XdgToplevel{}
	t.conn, t.id = xs.conn, xs.conn.NewID()
	xs.conn.register(t.id, t)
	// xdg_surface 请求序（wayland-protocols xdg-shell.xml，wlroots 回调
	// 表同序）：destroy=0、get_toplevel=1、get_popup=2、
	// set_window_geometry=3、ack_configure=4。
	xs.conn.newMsg(xs.id, proto.XdgSurfaceGetToplevel).u32(t.id).Send()
	return t
}
func (xs *XdgSurface) SetWindowGeometry(x, y, w, h int32) {
	xs.conn.newMsg(xs.id, proto.XdgSurfaceSetWindowGeometry).i32(x).i32(y).i32(w).i32(h).Send()
}
func (xs *XdgSurface) AckConfigure(serial uint32) {
	xs.conn.newMsg(xs.id, proto.XdgSurfaceAckConfigure).u32(serial).Send()
}

// Destroy 销毁 xdg_surface（须先销毁 role 对象，如 xdg_toplevel）。
func (xs *XdgSurface) Destroy() {
	if xs.conn == nil {
		return
	}
	xs.conn.newMsg(xs.id, proto.XdgSurfaceDestroy).Send()
	delete(xs.conn.objs, xs.id)
}

func (xs *XdgSurface) handle(m *Msg) {
	if m.Op == 0 { // configure
		serial := m.U32()
		if xs.OnConfigure != nil {
			xs.OnConfigure(serial)
		}
	}
}

// XdgToplevel 是 xdg_toplevel。
type XdgToplevel struct {
	Object
	Width, Height int
	Closed        bool
	Maximized     bool
	Fullscreen    bool
	Activated     bool
	Tiled         bool
	OnConfigure   func(w, h int)
	OnClose       func()
}

func (t *XdgToplevel) SetTitle(title string) {
	t.conn.newMsg(t.id, proto.ToplevelSetTitle).str(title).Send()
}
func (t *XdgToplevel) SetAppID(id string) { t.conn.newMsg(t.id, proto.ToplevelSetAppID).str(id).Send() }
func (t *XdgToplevel) SetMaxSize(w, h int32) {
	t.conn.newMsg(t.id, proto.ToplevelSetMaxSize).i32(w).i32(h).Send()
}
func (t *XdgToplevel) SetMinSize(w, h int32) {
	t.conn.newMsg(t.id, proto.ToplevelSetMinSize).i32(w).i32(h).Send()
}

// SetMaximized 请求最大化（configure 状态生效）。
func (t *XdgToplevel) SetMaximized() { t.conn.newMsg(t.id, proto.ToplevelSetMaximized).Send() }

// UnsetMaximized 取消最大化。
func (t *XdgToplevel) UnsetMaximized() { t.conn.newMsg(t.id, proto.ToplevelUnsetMaximized).Send() }

// SetMinimized 最小化。
func (t *XdgToplevel) SetMinimized() { t.conn.newMsg(t.id, proto.ToplevelSetMinimized).Send() }

// SetFullscreen 请求全屏（output=0 表示合成器选择输出）。
func (t *XdgToplevel) SetFullscreen(output uint32) {
	t.conn.newMsg(t.id, proto.ToplevelSetFullscreen).u32(output).Send()
}

// UnsetFullscreen 退出全屏。
func (t *XdgToplevel) UnsetFullscreen() { t.conn.newMsg(t.id, proto.ToplevelUnsetFullscreen).Send() }

// ShowWindowMenu 请求合成器窗口菜单（右键标题栏/键盘菜单键同一语义）。
func (t *XdgToplevel) ShowWindowMenu(seatID, serial uint32, x, y int32) {
	t.conn.newMsg(t.id, proto.ToplevelShowWindowMenu).u32(seatID).u32(serial).i32(x).i32(y).Send()
}

// Move 进入合成器窗口移动模式（serial=触发的指针按键事件）。
func (t *XdgToplevel) Move(seatID uint32, serial uint32) {
	t.conn.newMsg(t.id, proto.ToplevelMove).u32(seatID).u32(serial).Send()
}

// Resize 进入合成器窗口缩放模式（edges=xdg_toplevel resize_edge 位）。
func (t *XdgToplevel) Resize(seatID uint32, serial uint32, edges uint32) {
	t.conn.newMsg(t.id, proto.ToplevelResize).u32(seatID).u32(serial).u32(edges).Send()
}

// Destroy 销毁 xdg_toplevel（窗口关闭时先于 xdg_surface）。
func (t *XdgToplevel) Destroy() {
	if t.conn == nil {
		return
	}
	t.conn.newMsg(t.id, proto.ToplevelDestroy).Send()
	delete(t.conn.objs, t.id)
}

func (t *XdgToplevel) handle(m *Msg) {
	switch m.Op {
	case 0: // configure(w, h, states array)
		w, h := int(m.I32()), int(m.I32())
		n := int(m.U32())
		max, full, active, tiled := false, false, false, false
		for i := 0; i < n; i++ {
			switch m.U32() {
			case 1: // xdg_toplevel_state.maximized
				max = true
			case 2: // fullscreen
				full = true
			case 4: // activated
				active = true
			case 5, 6, 7, 8: // tiled_left/right/top/bottom
				tiled = true
			}
		}
		t.Width, t.Height, t.Maximized = w, h, max
		t.Fullscreen, t.Activated, t.Tiled = full, active, tiled
		if t.OnConfigure != nil {
			t.OnConfigure(w, h)
		}
	case 1: // close
		t.Closed = true
		if t.OnClose != nil {
			t.OnClose()
		}
	}
}

// ── wl_seat / wl_pointer / wl_keyboard ──────────────────────────────

// Seat 是 wl_seat。
type Seat struct {
	Object
	Caps           uint32
	Pointer        *Pointer
	Keyboard       *Keyboard
	OnCapabilities func(caps uint32)
}

const (
	SeatCapPointer  = 1
	SeatCapKeyboard = 2
)

func (s *Seat) GetPointer() *Pointer {
	p := &Pointer{}
	p.conn, p.id = s.conn, s.conn.NewID()
	s.conn.register(p.id, p)
	s.conn.newMsg(s.id, proto.SeatGetPointer).u32(p.id).Send()
	s.Pointer = p
	return p
}

func (s *Seat) GetKeyboard() *Keyboard {
	k := &Keyboard{}
	k.conn, k.id = s.conn, s.conn.NewID()
	s.conn.register(k.id, k)
	s.conn.newMsg(s.id, proto.SeatGetKeyboard).u32(k.id).Send()
	s.Keyboard = k
	return k
}

func (s *Seat) handle(m *Msg) {
	switch m.Op {
	case 0: // capabilities
		s.Caps = m.U32()
		if s.OnCapabilities != nil {
			s.OnCapabilities(s.Caps)
		}
	case 1: // name
	}
}

// Pointer 是 wl_pointer（事件回调在壳 UI 线程触发）。
type Pointer struct {
	Object
	OnEnter  func(serial, surface uint32, sx, sy float32)
	OnLeave  func(surface uint32)
	OnMotion func(sx, sy float32)
	OnButton func(serial, time, button uint32, pressed bool)
	OnAxis   func(time uint32, axis uint32, value float32)
	// OnAxis120 是 axis_value120（v8，精度 1/120 格；优先于 fixed axis）。
	OnAxis120 func(axis int, value120 int32)
	OnFrame   func()
}

func (p *Pointer) SetCursor(serial uint32, surf *Surface, hx, hy int32) {
	m := p.conn.newMsg(p.id, proto.PointerSetCursor).u32(serial)
	if surf != nil {
		m.u32(surf.id)
	} else {
		m.u32(0)
	}
	m.i32(hx).i32(hy).Send()
}

func fixedToFloat(v uint32) float32 { return float32(int32(v)) / 256 }

func (p *Pointer) handle(m *Msg) {
	switch m.Op {
	case 0: // enter(serial, surface, sx, sy)
		serial := m.U32()
		surface := m.U32()
		sx, sy := fixedToFloat(m.U32()), fixedToFloat(m.U32())
		if p.OnEnter != nil {
			p.OnEnter(serial, surface, sx, sy)
		}
	case 1: // leave(serial, surface)
		m.U32()
		surface := m.U32()
		if p.OnLeave != nil {
			p.OnLeave(surface)
		}
	case 2: // motion(time, sx, sy)
		m.U32()
		sx, sy := fixedToFloat(m.U32()), fixedToFloat(m.U32())
		if p.OnMotion != nil {
			p.OnMotion(sx, sy)
		}
	case 3: // button(serial, time, button, state)
		serial, tm, btn, st := m.U32(), m.U32(), m.U32(), m.U32()
		if p.OnButton != nil {
			p.OnButton(serial, tm, btn, st != 0)
		}
	case 4: // axis(time, axis, value fixed)
		tm, axis := m.U32(), m.U32()
		if p.OnAxis != nil {
			p.OnAxis(tm, axis, fixedToFloat(m.U32()))
		}
	case 6: // axis_source
		m.U32()
	case 7: // axis_stop(time, axis)
		m.U32()
		m.U32()
	case 8: // axis_discrete(axis, discrete) — v5 兼容事件
		axis := int(m.U32())
		disc := int32(m.U32())
		if p.OnAxis120 != nil {
			p.OnAxis120(axis, disc*120)
		}
	case 9: // axis_value120(axis, value120) — v8 高精度
		axis := int(m.U32())
		v := int32(m.U32())
		if p.OnAxis120 != nil {
			p.OnAxis120(axis, v)
		}
	case 5: // frame
		if p.OnFrame != nil {
			p.OnFrame()
		}
	}
}

// Keyboard 是 wl_keyboard。
type Keyboard struct {
	Object
	OnKeymap    func(format uint32, fd int, size uint32)
	OnEnter     func(serial, surface uint32)
	OnLeave     func(surface uint32)
	OnKey       func(serial, time, key, state uint32)
	OnModifiers func(serial, depressed, latched, locked, group uint32)
}

func (k *Keyboard) handle(m *Msg) {
	switch m.Op {
	case 0: // keymap(format, fd, size)
		format := m.U32()
		fd, _ := k.FDof(m)
		size := m.U32()
		if k.OnKeymap != nil {
			k.OnKeymap(format, fd, size)
		}
	case 1: // enter(serial, surface, keys array)
		serial := m.U32()
		surface := m.U32()
		m.U32() // array len
		if k.OnEnter != nil {
			k.OnEnter(serial, surface)
		}
	case 2: // leave(serial, surface)
		m.U32()
		surface := m.U32()
		if k.OnLeave != nil {
			k.OnLeave(surface)
		}
	case 3: // key(serial, time, key, state)
		serial, tm, key, st := m.U32(), m.U32(), m.U32(), m.U32()
		if k.OnKey != nil {
			k.OnKey(serial, tm, key, st)
		}
	case 4: // modifiers
		s, dep, lat, lock, grp := m.U32(), m.U32(), m.U32(), m.U32(), m.U32()
		if k.OnModifiers != nil {
			k.OnModifiers(s, dep, lat, lock, grp)
		}
	}
}

// FDof 从消息取附属 fd（键盘 keymap 用；占位参数已消费）。
func (k *Keyboard) FDof(m *Msg) (int, error) {
	// keymap 参数序：format(u32) fd fd 占位在 format 之后。
	return m.FD()
}

// ── wl_output ───────────────────────────────────────────────────────

// Output 是 wl_output（取逻辑尺寸与 scale）。
type Output struct {
	Object
	WidthPx, HeightPx int
	Scale             int
	Done              bool
	OnChanged         func(*Output) // scale/done 变化（多输出缩放跟踪）
}

func (o *Output) handle(m *Msg) {
	switch m.Op {
	case 0: // geometry
	case 1: // mode(flags, w, h, refresh)
		flags := m.U32()
		w, h := int(m.I32()), int(m.I32())
		if flags&1 != 0 { // current
			o.WidthPx, o.HeightPx = w, h
		}
	case 2: // done
		o.Done = true
		if o.OnChanged != nil {
			o.OnChanged(o)
		}
	case 3: // scale
		o.Scale = int(m.I32())
		if o.OnChanged != nil {
			o.OnChanged(o)
		}
	}
}
