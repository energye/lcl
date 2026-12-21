//go:build linux

// Package wayland 是纯 Go 实现的 Wayland 客户端协议栈（无 cgo），供
// platform/wayland 壳使用。
//
// 只实现 wg 需要的子集：wl_display/registry、wl_compositor/surface、
// wl_shm（memfd 共享内存缓冲）、xdg_wm_base/xdg_surface/xdg_toplevel、
// wl_seat/wl_pointer/wl_keyboard、wl_output。
//
// 线上格式（LE）：消息头 = object_id(u32) + opcode(u16) + size(u16，总长
// 含头)；string = u32 长度（含 NUL）+ 数据 + 4 字节对齐；array 同理；
// fd 在消息体内占 4 字节占位、真实 fd 走 SCM_RIGHTS 附属数据（按出现序）。
package wayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/energye/lcl/wg/platform/wayland/proto"
)

// ErrNoDisplay 无法连接合成器。
var ErrNoDisplay = errors.New("wayland: 无法连接合成器")

// ErrProtocol 协议级错误（wl_display.error 事件）。
var ErrProtocol = errors.New("wayland: 协议错误")

// traceWL 打开协议级调试输出（WG_WL_TRACE=1）。
var traceWL = os.Getenv("WG_WL_TRACE") != ""

func tracef(format string, args ...any) {
	if traceWL {
		fmt.Fprintf(os.Stderr, "wl: "+format+"\n", args...)
	}
}

// ErrNoCompositor 表示进程环境里没有可用的 Wayland 合成器。
var ErrNoCompositor = errors.New("wayland: 没有 WAYLAND_DISPLAY")

// Conn 是一条 wl_display 连接（单 goroutine 使用；壳保证由 UI 线程独占）。
type Conn struct {
	c      *net.UnixConn
	mu     sync.Mutex // 仅保护关闭
	idNext uint32

	objs map[uint32]any

	// 输入缓冲与 fd 队列（SCM_RIGHTS 按消息出现顺序消费）。
	buf []byte
	fds []int

	dispErr error
}

// Object 是协议对象（事件处理器注册点；ID 唯一）。
type Object struct {
	conn *Conn
	id   uint32
}

// ID 返回对象 ID。
func (o *Object) ID() uint32 { return o.id }

// RegistryGlobal 是一条 wl_registry.global。
type RegistryGlobal struct {
	Name      uint32
	Interface string
	Version   uint32
}

// Dial 连接合成器：$WAYLAND_DISPLAY（默认 wayland-0）@ $XDG_RUNTIME_DIR。
func Dial() (*Conn, error) {
	wd := os.Getenv("WAYLAND_DISPLAY")
	if wd == "" {
		return nil, ErrNoCompositor
	}
	path := wd
	if !filepath.IsAbs(wd) {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			return nil, ErrNoDisplay
		}
		path = filepath.Join(dir, wd)
	}
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoDisplay, err)
	}
	conn := &Conn{c: c, idNext: 2, objs: map[uint32]any{}, buf: make([]byte, 0, 4096)}
	conn.objs[1] = &Object{conn: conn, id: 1} // wl_display 恒为 1
	return conn, nil
}

// NewID 分配一个客户端对象 ID（wl_display 恒为 1）。
func (c *Conn) NewID() uint32 {
	id := c.idNext
	c.idNext++
	return id
}

// FD 返回底层 socket fd（事件循环 poll 用）。
func (c *Conn) FD() (uintptr, error) {
	raw, err := c.c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var fd uintptr
	if err := raw.Control(func(f uintptr) { fd = f }); err != nil {
		return 0, err
	}
	return fd, nil
}

// Close 关闭连接。
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, fd := range c.fds {
		syscall.Close(fd)
	}
	c.fds = nil
	return c.c.Close()
}

// SetReadDeadline 设置读超时（泵事件用；零值清除）。
func (c *Conn) SetReadDeadline(t time.Time) error { return c.c.SetReadDeadline(t) }

// DisplayError 返回 wl_display.error 记录的致命错误（nil 表示无）。
func (c *Conn) DisplayError() error { return c.dispErr }

// ── 写 ─────────────────────────────────────────────────────────────

// msg 构造一条请求。
type msg struct {
	c    *Conn
	data []byte
	fds  []int
}

func (c *Conn) newMsg(obj uint32, op uint16) *msg {
	m := &msg{c: c, data: make([]byte, 8)}
	binary.LittleEndian.PutUint32(m.data[0:], obj)
	binary.LittleEndian.PutUint16(m.data[4:], op)
	return m
}

func (m *msg) u32(v uint32) *msg {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	m.data = append(m.data, b[:]...)
	return m
}

func (m *msg) i32(v int32) *msg { return m.u32(uint32(v)) }

func (m *msg) fixed(v float32) *msg { return m.i32(int32(v * 256)) }

func (m *msg) str(s string) *msg {
	m.u32(uint32(len(s) + 1))
	m.data = append(m.data, s...)
	m.data = append(m.data, 0)
	for len(m.data)%4 != 0 {
		m.data = append(m.data, 0)
	}
	return m
}

// fd 不占线上字：fd 只走附属数据（SCM_RIGHTS），消息体无占位字。
// （曾按 4 字节占位编码 → 合成器把占位读成 size=0，wl_shm invalid size
// 实证。）
func (m *msg) fd(f int) *msg {
	m.fds = append(m.fds, f)
	return m
}

// Send 发送请求（size 会自动回填）。
func (m *msg) Send() error {
	if len(m.data)%4 != 0 || len(m.data) > 0xFFFF {
		return fmt.Errorf("wayland: 消息长度非法 %d", len(m.data))
	}
	binary.LittleEndian.PutUint16(m.data[6:], uint16(len(m.data)))
	obj := binary.LittleEndian.Uint32(m.data[0:])
	op := binary.LittleEndian.Uint16(m.data[4:])
	tracef("send obj=%d op=%d len=%d fds=%d", obj, op, len(m.data), len(m.fds))
	if len(m.fds) == 0 {
		_, err := m.c.c.Write(m.data)
		return err
	}
	oob := syscall.UnixRights(m.fds...)
	_, _, err := m.c.c.WriteMsgUnix(m.data, oob, nil)
	return err
}

// ── 读 ─────────────────────────────────────────────────────────────

// Msg 是一条已解码的入站消息（参数按签名惰性解码）。
type Msg struct {
	Conn *Conn
	Obj  uint32
	Op   uint16
	args []byte // 消息体（不含头）

	fdOff int
}

// readOne 读入至少一条完整消息；返回首条消息并推进缓冲。
func (c *Conn) readOne() (*Msg, error) {
	for {
		// 缓冲里已有完整消息？
		if len(c.buf) >= 8 {
			size := int(binary.LittleEndian.Uint16(c.buf[6:]))
			if size < 8 || size%4 != 0 {
				return nil, fmt.Errorf("wayland: 消息 size 非法 %d", size)
			}
			if len(c.buf) >= size {
				m := &Msg{
					Conn: c,
					Obj:  binary.LittleEndian.Uint32(c.buf[0:]),
					Op:   binary.LittleEndian.Uint16(c.buf[4:]),
					args: c.buf[8:size],
				}
				c.buf = c.buf[size:]
				return m, nil
			}
		}
		tmp := make([]byte, 4096)
		oob := make([]byte, syscall.CmsgSpace(4*8))
		n, oobn, _, _, err := c.c.ReadMsgUnix(tmp, oob)
		if err != nil {
			return nil, err
		}
		c.buf = append(c.buf, tmp[:n]...)
		if oobn > 0 {
			scms, err := syscall.ParseSocketControlMessage(oob[:oobn])
			if err != nil {
				return nil, err
			}
			for _, scm := range scms {
				fds, err := syscall.ParseUnixRights(&scm)
				if err != nil {
					return nil, err
				}
				c.fds = append(c.fds, fds...)
			}
		}
	}
}

// U32 读取一个 uint32 参数。
func (m *Msg) U32() uint32 {
	if len(m.args) < 4 {
		return 0
	}
	v := binary.LittleEndian.Uint32(m.args)
	m.args = m.args[4:]
	return v
}

// I32 读取一个 int32 参数。
func (m *Msg) I32() int32 { return int32(m.U32()) }

// Str 读取一个字符串参数。
func (m *Msg) Str() string {
	n := int(m.U32())
	if n <= 0 || len(m.args) < n {
		if n > 0 {
			m.args = m.args[min(len(m.args), align4(n)):]
		}
		return ""
	}
	s := string(m.args[:n-1])
	m.args = m.args[align4(n):]
	return s
}

// FD 取走一个附属 fd（fd 不占消息字，直接从附属队列按序弹）。
func (m *Msg) FD() (int, error) {
	c := m.Conn
	if len(c.fds) == 0 {
		return -1, errors.New("wayland: 缺少附属 fd")
	}
	fd := c.fds[0]
	c.fds = c.fds[1:]
	return fd, nil
}

// Skip 跳过 n 个 uint32 参数。
func (m *Msg) Skip(n int) {
	if 4*n <= len(m.args) {
		m.args = m.args[4*n:]
	} else {
		m.args = nil
	}
}

func align4(n int) int { return (n + 3) &^ 3 }

// Roundtrip 发一次 wl_display.sync 并等回调（收事件期间照常分发）。
func (c *Conn) Roundtrip() error {
	id := c.NewID()
	done := false
	c.objs[id] = &callbackObj{done: &done}
	if err := c.newMsg(1, proto.DisplaySync).u32(id).Send(); err != nil { // wl_display.sync
		return err
	}
	for !done {
		m, err := c.readOne()
		if err != nil {
			return err
		}
		c.dispatch(m)
		if c.dispErr != nil {
			return c.dispErr
		}
	}
	delete(c.objs, id)
	return nil
}

// Sync 往返一次（Roundtrip 别名，与 X11 壳同名习惯）。
func (c *Conn) Sync() error { return c.Roundtrip() }

// callbackObj 是 wl_callback 的事件落点。
type callbackObj struct{ done *bool }

// DispatchOne 读并分发一条消息（事件循环用；阻塞）。
func (c *Conn) DispatchOne() error {
	m, err := c.readOne()
	if err != nil {
		return err
	}
	c.dispatch(m)
	return c.dispErr
}

// HasBuffered 报告内存缓冲里是否已有一条完整消息。
//
// 关键语义：Roundtrip 在回调 done 处返回时，同一批次读入的后续消息
// （如紧随其后的 configure）留在 c.buf 里而行上已无可读字节——事件泵
// 若只按 fd 可读判断会永久错过它们（首窗 configure 丢失的实测根因）。
func (c *Conn) HasBuffered() bool {
	if len(c.buf) < 8 {
		return false
	}
	size := int(binary.LittleEndian.Uint16(c.buf[6:]))
	return size >= 8 && len(c.buf) >= size
}

// dispatch 按对象路由一条消息。
func (c *Conn) dispatch(m *Msg) {
	tracef("recv obj=%d op=%d size=%d type=%T", m.Obj, m.Op, len(m.args)+8, c.objs[m.Obj])
	// 通用事件处理器（新增协议对象只需实现 handle(*Msg)；既有类型继续
	// 走下面的兼容分支）。
	if h, ok := c.objs[m.Obj].(interface{ handle(*Msg) }); ok {
		h.handle(m)
		return
	}
	handled := false
	switch o := c.objs[m.Obj].(type) {
	case nil:
		// 未知对象（已销毁等）：丢弃。
	case *callbackObj:
		handled = true
		if m.Op == 0 { // done
			*o.done = true
		}
	case *frameObj:
		handled = true
		if m.Op == 0 { // done
			delete(c.objs, m.Obj) // wl_callback 无 destroy 请求，done 后对象即终止
			o.done.Store(true)
			if o.onDone != nil {
				o.onDone()
			}
		}
	case *Registry:
		handled = true
		o.handle(m)
	case *TextInputManager:
		handled = m.Op == 0
	case *TextInputV3:
		handled = true
		o.handle(m)
	case *Shm:
		handled = m.Op == 0
	case *XdgWMBase:
		handled = true
		if m.Op == 0 { // ping → 必须 pong，否则被视为无响应
			o.Pong(m.U32())
		}
	case *XdgSurface:
		handled = true
		o.handle(m)
	case *XdgToplevel:
		handled = true
		o.handle(m)
	case *Buffer:
		handled = true
		if m.Op == 0 { // release
			o.released.Store(true)
			if o.onRelease != nil {
				o.onRelease()
			}
		}
	case *Seat:
		handled = true
		o.handle(m)
	case *Pointer:
		handled = true
		o.handle(m)
	case *Keyboard:
		handled = true
		o.handle(m)
	case *Output:
		handled = true
		o.handle(m)
	case *Surface:
		handled = true
		o.handle(m)
	case *Object:
		handled = true
		if m.Obj == 1 && m.Op == 0 { // wl_display.error
			obj := m.U32()
			code := m.U32()
			text := m.Str()
			c.dispErr = fmt.Errorf("%w: obj=%d code=%d %s", ErrProtocol, obj, code, text)
		}
	default:
	}
	if !handled {
		tracef("UNHANDLED obj=%d op=%d size=%d type=%T", m.Obj, m.Op, len(m.args)+8, c.objs[m.Obj])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
