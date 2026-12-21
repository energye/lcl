//go:build linux

// Package x11 是纯 Go 实现的 X11 协议栈（无 cgo），供 platform/x11 壳使用。
//
// 只实现 wg 需要的子集：连接/setup 握手、InternAtom、窗口/GC/光标、
// 属性、键盘映射、事件读取、MIT-SHM（ShmPutImage）与 GetImage（验收）。
// 协议参考 X11 规范（X11R6：X Protocol Reference Manual）。
package x11

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// traceX11 打开协议级调试输出（WG_X11_TRACE=1）。
var traceX11 = os.Getenv("WG_X11_TRACE") != ""

// syncTrace 只输出 _NET_WM_SYNC_REQUEST 请求/ack（WG_X11_SYNC_TRACE=1；
// 轻量诊断，不打印协议字节，不影响拖动帧路径）。
var syncTrace = os.Getenv("WG_X11_SYNC_TRACE") != ""

// Errors。
var (
	ErrNoDisplay  = errors.New("x11: 无法连接 DISPLAY")
	ErrHandshake  = errors.New("x11: setup 握手失败")
	ErrNoVisual   = errors.New("x11: 找不到 TrueColor 24 位 visual")
	ErrNoSHM      = errors.New("x11: 服务器不支持 MIT-SHM")
	ErrXError     = errors.New("x11: X 协议错误")
	ErrBadReply   = errors.New("x11: 回复格式非法")
	ErrNoFreeType = errors.New("x11: FreeType 不可用")
	// ErrStrayReply 表示事件读取路径消费了一个不属于在途请求窗口的回复。
	ErrStrayReply = errors.New("x11: 收到意外回复")
)

// 请求 opcode。
const (
	opCreateWindow     = 1
	opChangeWindowAttr = 2
	opDestroyWindow    = 4
	opMapWindow        = 8
	opConfigureWindow  = 12
	opGetGeometry      = 14
	opQueryTree        = 15
	opInternAtom       = 16
	opChangeProperty   = 18
	opDeleteProperty   = 19
	opGetProperty      = 20
	opSetSelectionOwn  = 22
	opGetSelectionOwn  = 23
	opConvertSelection = 24
	opSendEvent        = 25
	opGrabPointer      = 26
	opUngrabPointer    = 27
	opQueryPointer     = 38
	opTranslateCoords  = 40
	opSetInputFocus    = 42
	opGetInputFocus    = 43
	opOpenFont         = 45
	opCreateGC         = 55
	opGetImage         = 73
	opCreateGlyphCur   = 94
	opPutImage         = 72
	opCreatePixmap     = 53
	opFreePixmap       = 54
	opCopyArea         = 62
	opQueryExtension   = 98
	opGetKbdMapping    = 101
	opNoOperation      = 127
)

// 事件码。
const (
	EvKeyPress         = 2
	EvKeyRelease       = 3
	EvButtonPress      = 4
	EvButtonRelease    = 5
	EvMotionNotify     = 6
	EvEnterNotify      = 7
	EvLeaveNotify      = 8
	EvFocusIn          = 9
	EvFocusOut         = 10
	EvExpose           = 12
	EvDestroyNotify    = 17
	EvUnmapNotify      = 18
	EvMapNotify        = 19
	EvConfigureNotify  = 22
	EvPropertyNotify   = 28
	EvSelectionClear   = 29
	EvSelectionRequest = 30
	EvSelectionNotify  = 31
	EvClientMessage    = 33
	EvMappingNotify    = 34
	EvGenericEvent     = 35
	// EvExtension 表示扩展事件（原始 code>=128；Code/Detail 携带扩展码与
	// 扩展内事件类型）。XKB MapNotify 等按扩展区分派。
	EvExtension = 255
)

// 事件掩码。
const (
	MaskKeyPress      = 1 << 0
	MaskKeyRelease    = 1 << 1
	MaskButtonPress   = 1 << 2
	MaskButtonRelease = 1 << 3
	MaskEnterWindow   = 1 << 4
	MaskLeaveWindow   = 1 << 5
	MaskPointerMotion = 1 << 6
	MaskExposure      = 1 << 15
	MaskStructureNoti = 1 << 17
	MaskFocusChange   = 1 << 21
	MaskPropertyChg   = 1 << 22
)

// Event 是一条 X 事件（已解析公共字段；按 Type 取用对应字段）。
type Event struct {
	Type   uint8
	Code   uint8 // 原始事件码（扩展事件码；核心事件=掩掉 send_event 位）
	Detail uint8
	Seq    uint16
	Time   uint32
	// SendEvent 表示该核心事件由 XSendEvent 投递（原始码 bit7=1）。
	SendEvent bool

	Root, EventWin, Child uint32

	RootX, RootY   int16
	EventX, EventY int16

	State   uint16
	Button  uint8
	Keycode uint8

	// ConfigureNotify。
	Above         uint32
	Width, Height uint16

	// Expose。
	// （EventX/EventY/Width/Height 同字段复用）

	// ClientMessage。
	Format  uint8
	MsgType uint32
	Data    [5]uint32

	// Selection 事件。
	Requestor     uint32
	Selection     uint32
	Target        uint32
	Property      uint32
	SelectionTime uint32
	// PropertyNotify 的 state（0=NewValue，1=Delete；INCR 分块用）。
	PropertyState uint8
}

// Setup 是连接握手结果。
type Setup struct {
	Root        uint32
	RootVisual  uint32
	RootDepth   uint8
	VisualClass uint8
	RedMask     uint32
	GreenMask   uint32
	BlueMask    uint32
	BPP         uint8 // pixmap format bits-per-pixel（典型 32）
	ScanlinePad uint8
	WidthPx     uint16
	HeightPx    uint16
	MinKeycode  uint8
	MaxKeycode  uint8
	// ResourceIDBase/Mask 是客户端资源 ID 的分配范围（XID）。
	ResourceIDBase uint32
	ResourceIDMask uint32
}

// Conn 是一条 X11 连接（单 goroutine 使用；壳保证由 UI 线程独占）。
type Conn struct {
	c   net.Conn
	seq uint16

	setup Setup

	atoms map[string]uint32

	evq []Event

	// recent 记录最近请求的 seq→opcode（错误事件定位用；环形）。
	recent    [16]uint8
	recentSeq [16]uint16

	// asyncErr 记录最近一次"迟到的"错误事件（属于更早请求的异步错误，
	// 如 CreateGlyphCursor 的 BadValue）。协议规定错误按请求序到达，
	// 与在途请求序号不符即历史请求的异步错误，不得影响当前请求。
	asyncErr error

	// xidNext 是客户端资源 ID 分配游标（从 setup 的 base 起）。
	xidNext uint32

	shmOpcode  uint8
	hasSHM     bool
	shmChecked bool

	syncOpcode  uint8
	hasSync     bool
	syncChecked bool

	xtestOpcode  uint8
	hasXTEST     bool
	xtestChecked bool

	xkbOpcode    uint8
	xkbEventBase uint8
	hasXKB       bool
	xkbChecked   bool

	keymapCache map[uint8][]uint32

	mu sync.Mutex // 仅保护 close 状态
}

// noteOp 记录已发送请求（seq 已自增）。
func (c *Conn) noteOp(opcode uint8) {
	i := int(c.seq) % len(c.recent)
	c.recent[i] = opcode
	c.recentSeq[i] = c.seq
}

// opOf 查 seq 对应的 opcode（0 = 未知）。
func (c *Conn) opOf(seq uint16) (uint8, bool) {
	i := int(seq) % len(c.recent)
	if c.recentSeq[i] == seq {
		return c.recent[i], true
	}
	return 0, false
}

// xerr 构造带请求上下文的错误。
func (c *Conn) xerr(head []byte) error {
	code := head[1]
	seq := binary.LittleEndian.Uint16(head[2:])
	bad := binary.LittleEndian.Uint32(head[4:])
	major := head[10]
	op, opOK := c.opOf(seq)
	if !opOK {
		op = major
	}
	return fmt.Errorf("%w: code=%d seq=%d req-op=%d bad=%#x", ErrXError, code, seq, op, bad)
}

// Dial 连接 DISPLAY（":99"、":99.0"、host:1）。优先 unix socket，TCP 兜底。
func Dial(display string) (*Conn, error) {
	if display == "" {
		return nil, ErrNoDisplay
	}
	host, disp := parseDisplay(display)
	conn, err := dialServer(host, disp)
	if err != nil {
		return nil, err
	}
	c := &Conn{c: conn}
	if err := c.handshake(); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func parseDisplay(display string) (host string, num int) {
	s := display
	if i := strings.LastIndexByte(s, ':'); i >= 0 {
		host = s[:i]
		s = s[i+1:]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return host, n
}

func dialServer(host string, num int) (net.Conn, error) {
	var lastErr error
	if host == "" || host == "unix" {
		p := fmt.Sprintf("/tmp/.X11-unix/X%d", num)
		if conn, err := net.Dial("unix", p); err == nil {
			return conn, nil
		} else {
			lastErr = err
		}
	}
	addr := host
	if addr == "" || addr == "unix" {
		addr = "127.0.0.1"
	}
	if conn, err := net.Dial("tcp", fmt.Sprintf("%s:%d", addr, 6000+num)); err == nil {
		return conn, nil
	} else if lastErr == nil {
		lastErr = err
	}
	return nil, fmt.Errorf("%w: %v", ErrNoDisplay, lastErr)
}

// handshake 发送 setup 请求并解析成功响应。
func (c *Conn) handshake() error {
	var req [12]byte
	req[0] = 'l' // little-endian
	binary.LittleEndian.PutUint16(req[2:], 11)
	binary.LittleEndian.PutUint16(req[4:], 0)
	binary.LittleEndian.PutUint16(req[6:], 0) // auth name len（Xvfb 无认证；真实桌面见后续）
	binary.LittleEndian.PutUint16(req[8:], 0) // auth data len
	if _, err := c.c.Write(req[:]); err != nil {
		return err
	}
	var head [8]byte
	if _, err := io.ReadFull(c.c, head[:]); err != nil {
		return err
	}
	if head[0] != 1 {
		reasonLen := int(head[1])
		buf := make([]byte, reasonLen)
		io.ReadFull(c.c, buf)
		return fmt.Errorf("%w: %s", ErrHandshake, buf)
	}
	addLen := int(binary.LittleEndian.Uint16(head[6:])) * 4
	buf := make([]byte, addLen)
	if _, err := io.ReadFull(c.c, buf); err != nil {
		return err
	}
	return c.parseSetup(buf)
}

// parseSetup 解析 setup additional data。
func (c *Conn) parseSetup(b []byte) error {
	rd := func(off int, n int) []byte { return b[off : off+n] }
	u16 := func(off int) int { return int(binary.LittleEndian.Uint16(b[off:])) }
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	// 布局：release4 resbase4 mask4 motion4 vendorLen2 maxReq2 screens1
	// formats1 imgByteOrder1 bitmapOrder1 scanlineUnit1 scanlinePad1
	// minKey1 maxKey1 pad4 vendor... formats(8*n) screens...
	vendorLen := u16(16)
	screensN := int(b[20])
	formatsN := int(b[21])
	c.setup.ScanlinePad = b[25]
	c.setup.MinKeycode = b[26]
	c.setup.MaxKeycode = b[27]
	c.setup.ResourceIDBase = u32(4)
	c.setup.ResourceIDMask = u32(8)
	c.xidNext = c.setup.ResourceIDBase
	off := 32 + align4(vendorLen)

	bpp := uint8(32)
	for i := 0; i < formatsN; i++ {
		depth := b[off]
		bits := b[off+1]
		if depth == 24 {
			bpp = bits
		}
		off += 8
	}
	c.setup.BPP = bpp

	if screensN == 0 {
		return ErrBadReply
	}
	// 只取第一屏幕。
	root := u32(off)
	c.setup.WidthPx = uint16(u16(off + 20))
	c.setup.HeightPx = uint16(u16(off + 22))
	c.setup.RootVisual = u32(off + 32)
	depthN := int(b[off+39])
	off += 40
	_ = rd
	for i := 0; i < depthN; i++ {
		depth := b[off]
		visualsN := u16(off + 2)
		off += 8
		for j := 0; j < visualsN; j++ {
			vid := u32(off)
			class := b[off+4]
			rm := u32(off + 8)
			gm := u32(off + 12)
			bm := u32(off + 16)
			if depth == 24 && vid == c.setup.RootVisual {
				c.setup.Root = root
				c.setup.RootDepth = depth
				c.setup.VisualClass = class
				c.setup.RedMask = rm
				c.setup.GreenMask = gm
				c.setup.BlueMask = bm
			}
			off += 24
		}
	}
	if c.setup.Root == 0 {
		return ErrNoVisual
	}
	c.atoms = map[string]uint32{}
	return nil
}

func align4(n int) int { return (n + 3) &^ 3 }

// NewXID 分配一个客户端资源 ID（窗口/GC/光标/SHM 段等）。
// NewXID 分配客户端资源 ID。
//
// X11 资源 ID = resource-id-base | (n << 2)：低两位必须为 0、按 4 步进。
// 曾按 +1 分配：Xvfb 宽容未暴露，XWayland 严格校验时 GC/字体等资源
// 与窗口 ID 相互覆盖 → PutImage/ShmPutImage 报 BadMatch、窗口内容不更新。
func (c *Conn) NewXID() uint32 {
	id := c.xidNext
	c.xidNext += 4
	return id
}

// Setup 返回握手结果。
func (c *Conn) Setup() Setup { return c.setup }

// FD 返回底层连接的文件描述符（事件循环 poll 用）。
func (c *Conn) FD() (uintptr, error) {
	type sc interface {
		SyscallConn() (syscall.RawConn, error)
	}
	u, ok := c.c.(sc)
	if !ok {
		return 0, errors.New("x11: 连接不支持 SyscallConn")
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return 0, err
	}
	var fd uintptr
	if err := raw.Control(func(f uintptr) { fd = f }); err != nil {
		return 0, err
	}
	return fd, nil
}

// SetReadDeadline 设置读超时（事件循环/集成测试用）。
func (c *Conn) SetReadDeadline(t time.Time) error { return c.c.SetReadDeadline(t) }

// WaitReadable 在 fd 上等待可读。
//
// timeout < 0 纯阻塞；timeout == 0 非阻塞（立即返回）；timeout > 0 限时。
// 事件循环用它避免"带超时的 ReadFull 在消息中途过期"造成流错位。
func (c *Conn) WaitReadable(timeout time.Duration) error {
	if len(c.evq) > 0 {
		return nil
	}
	fd, err := c.FD()
	if err != nil {
		return err
	}
	var tv *syscall.Timeval
	switch {
	case timeout < 0:
		tv = nil
	case timeout == 0:
		zero := syscall.Timeval{}
		tv = &zero
	default:
		t := syscall.NsecToTimeval(timeout.Nanoseconds())
		tv = &t
	}
	var rfds syscall.FdSet
	bits := int(fd / 64)
	if bits >= len(rfds.Bits) {
		return errors.New("x11: fd 超出 select 范围")
	}
	rfds.Bits[bits] |= 1 << (fd % 64)
	for {
		n, err := syscall.Select(int(fd)+1, &rfds, nil, nil, tv)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return errWaitTimeout
		}
		return nil
	}
}

// errWaitTimeout 表示 WaitReadable 超时。
var errWaitTimeout = errors.New("x11: 等待事件超时")

// IsWaitTimeout 判断错误是否 WaitReadable 超时。
func IsWaitTimeout(err error) bool { return err == errWaitTimeout }

// Close 关闭连接。
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.c.Close()
}

// ── 请求/回复 ───────────────────────────────────────────────────────

// newReq 构造请求头 + body 占位（body 之后由调用方填充）。
func (c *Conn) newReq(opcode, data uint8, bodyLen int) []byte {
	bodyLen = align4(bodyLen)
	buf := make([]byte, 4+bodyLen)
	buf[0] = opcode
	buf[1] = data
	binary.LittleEndian.PutUint16(buf[2:], uint16((4+bodyLen)/4))
	return buf
}

func (c *Conn) write(buf []byte) error {
	_, err := c.c.Write(buf)
	return err
}

// roundTrip 发送请求并等待对应回复（事件先入队；10s 兜底防挂死）。
func (c *Conn) roundTrip(buf []byte) ([]byte, error) {
	c.seq++
	seq := c.seq
	c.noteOp(buf[0])
	if traceX11 {
		fmt.Fprintf(os.Stderr, "x11 send seq=%d: %x\n", seq, buf)
	}
	if err := c.write(buf); err != nil {
		return nil, err
	}
	_ = c.c.SetReadDeadline(time.Now().Add(10 * time.Second))
	defer c.c.SetReadDeadline(time.Time{})
	for {
		var head [32]byte
		if _, err := io.ReadFull(c.c, head[:]); err != nil {
			return nil, err
		}
		if traceX11 {
			fmt.Fprintf(os.Stderr, "x11 recv: %x\n", head[:8])
		}
		code := head[0]
		switch {
		case code == 0: // Error
			got := binary.LittleEndian.Uint16(head[2:])
			if got != seq {
				// 异步错误（seq 属更早的请求，通常是 no-reply 请求失败）：
				// 记录后继续等待本请求回复。若在此返回，本请求的回复会滞留
				// 在流里被事件循环误读为"无主回复"→ 读阻塞死锁（实测）。
				c.asyncErr = c.xerr(head[:])
				if traceX11 {
					fmt.Fprintf(os.Stderr, "x11 async error (want seq=%d): %v\n", seq, c.asyncErr)
				}
				continue
			}
			return nil, c.xerr(head[:])
		case code == 1: // Reply（X11 核心协议回复首字节为 1，无 0x80 标记）
			got := binary.LittleEndian.Uint16(head[2:])
			if got != seq {
				return nil, fmt.Errorf("%w: 回复序号 %d != %d", ErrBadReply, got, seq)
			}
			extra := int(binary.LittleEndian.Uint32(head[4:])) * 4
			if traceX11 {
				fmt.Fprintf(os.Stderr, "x11 reply seq=%d extra=%d\n", got, extra)
			}
			data := make([]byte, 32+extra)
			copy(data, head[:])
			if extra > 0 {
				if _, err := io.ReadFull(c.c, data[32:]); err != nil {
					return nil, err
				}
			}
			return data, nil
		default: // Event
			ev, ok := parseEvent(head[:])
			if ok {
				c.evq = append(c.evq, ev)
			}
		}
	}
}

// sendNoReply 发送无回复请求（自动编号）。
func (c *Conn) sendNoReply(buf []byte) error {
	c.seq++
	c.noteOp(buf[0])
	if traceX11 {
		fmt.Fprintf(os.Stderr, "x11 send(nr) seq=%d: %x\n", c.seq, buf)
	}
	return c.write(buf)
}

// ReadEvent 读取一条事件（先取队列）。阻塞。
//
// 恰好消费一个协议包：读到回复（无在途请求窗口，协议异常）时返回
// ErrStrayReply，由事件循环自行决定继续；绝不在此循环等待下一包——
// 这里的等待会在"回复之后无事件"时永久阻塞（实测 b5.log 死锁）。
func (c *Conn) ReadEvent() (Event, error) {
	if len(c.evq) > 0 {
		ev := c.evq[0]
		c.evq = c.evq[1:]
		return ev, nil
	}
	var head [32]byte
	if _, err := io.ReadFull(c.c, head[:]); err != nil {
		return Event{}, err
	}
	code := head[0]
	if code == 1 {
		return Event{}, ErrStrayReply
	}
	if code == 0 {
		return Event{}, c.xerr(head[:])
	}
	// 扩展事件码可能 >=128（与 send_event 位同域）：先按已知扩展码精确
	// 匹配，再按核心事件 send_event 位解析（SelectionNotify 等）。
	if c.hasXKB && code == c.xkbEventBase {
		return Event{Type: EvExtension, Code: code, Detail: head[1], Seq: binary.LittleEndian.Uint16(head[2:])}, nil
	}
	if code&0x80 != 0 {
		// 核心事件经 XSendEvent 投递时服务器置 send_event 位（0x80）：
		// SelectionNotify/ClientMessage 等必须按核心类型解析。扩展事件码
		// 本身可 >=64（XKB 等），但没有 send 位时不落入本分支。
		base := code & 0x7f
		if base <= 35 {
			ev, _ := parseEvent(head[:])
			ev.Code = base
			ev.SendEvent = true
			return ev, nil
		}
		return Event{Type: EvExtension, Code: code, Detail: head[1], Seq: binary.LittleEndian.Uint16(head[2:])}, nil
	}
	if code > 35 {
		// 扩展事件（无 send 位）：XKB 等；扩展内事件类型在 byte1。
		return Event{Type: EvExtension, Code: code, Detail: head[1], Seq: binary.LittleEndian.Uint16(head[2:])}, nil
	}
	ev, _ := parseEvent(head[:])
	return ev, nil
}

// AsyncError 返回最近一次迟到的异步错误（诊断用；nil 表示无）。
func (c *Conn) AsyncError() error { return c.asyncErr }

// Sync 往返一次（GetInputFocus）确保服务器已处理此前请求。
func (c *Conn) Sync() error {
	_, err := c.GetInputFocus()
	return err
}

// parseEvent 解析 32 字节事件公共字段（按类型补充）。
func parseEvent(b []byte) (Event, bool) {
	le := binary.LittleEndian
	ev := Event{Type: b[0] & 0x7f, Detail: b[1], Seq: le.Uint16(b[2:])}
	switch ev.Type {
	case EvKeyPress, EvKeyRelease, EvButtonPress, EvButtonRelease, EvMotionNotify,
		EvEnterNotify, EvLeaveNotify:
		ev.Time = le.Uint32(b[4:])
		ev.Root = le.Uint32(b[8:])
		ev.EventWin = le.Uint32(b[12:])
		ev.Child = le.Uint32(b[16:])
		ev.RootX = int16(le.Uint16(b[20:]))
		ev.RootY = int16(le.Uint16(b[22:]))
		ev.EventX = int16(le.Uint16(b[24:]))
		ev.EventY = int16(le.Uint16(b[26:]))
		ev.State = le.Uint16(b[28:])
		// 按钮号/键码都在 detail（b[1]）；b[30] 是 same-screen 布尔，
		// 固定为 1（曾误读成按钮号：滚轮 4/5 全变"左键"）。
		ev.Button = b[1]
		ev.Keycode = b[1]
		return ev, true
	case EvFocusIn, EvFocusOut:
		ev.EventWin = le.Uint32(b[4:])
		return ev, true
	case EvExpose:
		ev.EventWin = le.Uint32(b[4:])
		ev.EventX = int16(le.Uint16(b[8:]))
		ev.EventY = int16(le.Uint16(b[10:]))
		ev.Width = le.Uint16(b[12:])
		ev.Height = le.Uint16(b[14:])
		return ev, true
	case EvConfigureNotify:
		ev.EventWin = le.Uint32(b[4:])
		ev.Width = le.Uint16(b[20:])
		ev.Height = le.Uint16(b[22:])
		return ev, true
	case EvMapNotify, EvUnmapNotify, EvDestroyNotify:
		ev.EventWin = le.Uint32(b[4:])
		return ev, true
	case EvPropertyNotify:
		ev.EventWin = le.Uint32(b[4:])
		ev.Selection = le.Uint32(b[8:]) // atom
		ev.Time = le.Uint32(b[12:])
		ev.PropertyState = b[16]
		return ev, true
	case EvClientMessage:
		ev.EventWin = le.Uint32(b[4:])
		ev.MsgType = le.Uint32(b[8:])
		ev.Format = b[1]
		for i := 0; i < 5; i++ {
			ev.Data[i] = le.Uint32(b[12+i*4:])
		}
		return ev, true
	case EvSelectionClear:
		ev.Time = le.Uint32(b[4:])
		ev.Requestor = le.Uint32(b[8:]) // owner
		ev.Selection = le.Uint32(b[12:])
		return ev, true
	case EvSelectionRequest:
		ev.Time = le.Uint32(b[4:])
		ev.Root = le.Uint32(b[8:]) // owner
		ev.Requestor = le.Uint32(b[12:])
		ev.Selection = le.Uint32(b[16:])
		ev.Target = le.Uint32(b[20:])
		ev.Property = le.Uint32(b[24:])
		return ev, true
	case EvSelectionNotify:
		ev.Time = le.Uint32(b[4:])
		ev.Requestor = le.Uint32(b[8:])
		ev.Selection = le.Uint32(b[12:])
		ev.Target = le.Uint32(b[16:])
		ev.Property = le.Uint32(b[20:])
		return ev, true
	case EvMappingNotify:
		return ev, true
	case EvGenericEvent:
		return ev, true
	}
	return ev, true
}

// ── 常用请求 ────────────────────────────────────────────────────────

// InternAtom 返回原子（缓存）。
//
// 请求 data 字节是 only-if-exists：0=不存在则创建（常规用法）。
func (c *Conn) InternAtom(name string, onlyIfExists bool) (uint32, error) {
	if a, ok := c.atoms[name]; ok && !onlyIfExists {
		return a, nil
	}
	body := align4(len(name))
	buf := c.newReq(opInternAtom, boolByte(onlyIfExists), 4+body)
	binary.LittleEndian.PutUint16(buf[4:], uint16(len(name)))
	copy(buf[8:], name)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, err
	}
	a := binary.LittleEndian.Uint32(rep[8:])
	if a != 0 {
		c.atoms[name] = a
	}
	return a, nil
}

func boolByte(v bool) uint8 {
	if v {
		return 1
	}
	return 0
}

// CreateWindow 创建 InputOutput 窗口（使用 setup 的 TrueColor visual）。
func (c *Conn) CreateWindow(wid, parent uint32, x, y int16, w, h uint16, mask uint32, background uint32) error {
	buf := c.newReq(opCreateWindow, uint8(c.setup.RootDepth), 36)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], wid)
	le.PutUint32(buf[8:], parent)
	le.PutUint16(buf[12:], uint16(x))
	le.PutUint16(buf[14:], uint16(y))
	le.PutUint16(buf[16:], w)
	le.PutUint16(buf[18:], h)
	le.PutUint16(buf[20:], 0) // border
	le.PutUint16(buf[22:], 1) // InputOutput
	le.PutUint32(buf[24:], c.setup.RootVisual)
	le.PutUint32(buf[28:], 0x0002|0x0800) // CWBackPixel|CWEventMask
	le.PutUint32(buf[32:], background)
	le.PutUint32(buf[36:], mask)
	return c.sendNoReply(buf)
}

// ConfigureWindow 调整窗口宽高（CWWidth|CWHeight；值按 4 字节槽编码）。
func (c *Conn) ConfigureWindow(wid uint32, w, h uint16) error {
	buf := c.newReq(opConfigureWindow, 0, 16)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], wid)
	le.PutUint16(buf[8:], 0x0004|0x0008) // CWWidth|CWHeight
	le.PutUint32(buf[12:], uint32(w))
	le.PutUint32(buf[16:], uint32(h))
	return c.sendNoReply(buf)
}

// ChangeWindowAttributes（属性掩码见 CW*）。
func (c *Conn) ChangeWindowAttributes(wid, mask uint32, values ...uint32) error {
	buf := c.newReq(opChangeWindowAttr, 0, 8+4*len(values))
	binary.LittleEndian.PutUint32(buf[4:], wid)
	binary.LittleEndian.PutUint32(buf[8:], mask)
	for i, v := range values {
		binary.LittleEndian.PutUint32(buf[12+i*4:], v)
	}
	return c.sendNoReply(buf)
}

// DeleteProperty 删除窗口属性（INCR 分块读取的确认语义）。
func (c *Conn) DeleteProperty(wid, prop uint32) error {
	buf := c.newReq(opDeleteProperty, 0, 8)
	binary.LittleEndian.PutUint32(buf[4:], wid)
	binary.LittleEndian.PutUint32(buf[8:], prop)
	return c.sendNoReply(buf)
}

// RaiseWindow 把窗口抬到同层最上（CWStackMode=Above）。
func (c *Conn) RaiseWindow(wid uint32) error {
	buf := c.newReq(opConfigureWindow, 0, 12)
	binary.LittleEndian.PutUint32(buf[4:], wid)
	binary.LittleEndian.PutUint16(buf[8:], 0x0040) // CWStackMode
	binary.LittleEndian.PutUint32(buf[12:], 0)     // Above
	return c.sendNoReply(buf)
}

// MapWindow 映射窗口。
func (c *Conn) MapWindow(wid uint32) error {
	buf := c.newReq(opMapWindow, 0, 4)
	binary.LittleEndian.PutUint32(buf[4:], wid)
	return c.sendNoReply(buf)
}

// DestroyWindow 销毁窗口。
func (c *Conn) DestroyWindow(wid uint32) error {
	buf := c.newReq(opDestroyWindow, 0, 4)
	binary.LittleEndian.PutUint32(buf[4:], wid)
	return c.sendNoReply(buf)
}

// ChangeProperty 设置属性（format 8/32）。
func (c *Conn) ChangeProperty(wid, prop, typ uint32, format uint8, data []byte) error {
	n := len(data)
	if format == 32 {
		n /= 4
	}
	buf := c.newReq(opChangeProperty, 0, 20+align4(len(data)))
	le := binary.LittleEndian
	le.PutUint32(buf[4:], wid)
	le.PutUint32(buf[8:], prop)
	le.PutUint32(buf[12:], typ)
	buf[16] = format
	le.PutUint32(buf[20:], uint32(n))
	copy(buf[24:], data)
	return c.sendNoReply(buf)
}

// GetProperty 读取属性；返回实际数据与属性类型（0 表示不存在）。
func (c *Conn) GetProperty(wid, prop, typ uint32, longLength uint32) ([]byte, uint32, error) {
	buf := c.newReq(opGetProperty, 0, 20)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], wid)
	le.PutUint32(buf[8:], prop)
	le.PutUint32(buf[12:], typ)
	le.PutUint32(buf[16:], 0)
	le.PutUint32(buf[20:], longLength)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return nil, 0, err
	}
	format := rep[1]
	typOut := le.Uint32(rep[8:])
	nItems := int(le.Uint32(rep[16:]))
	var bytesPer int
	switch format {
	case 8:
		bytesPer = 1
	case 16:
		bytesPer = 2
	case 32:
		bytesPer = 4
	default:
		return nil, 0, ErrBadReply
	}
	n := nItems * bytesPer
	if n <= 0 || n > len(rep)-32 {
		return nil, typOut, nil
	}
	out := make([]byte, n)
	copy(out, rep[32:32+n])
	return out, typOut, nil
}

// CreateGC 创建 GC（graphics-exposures 关闭）。
func (c *Conn) CreateGC(gc, drawable uint32) error {
	buf := c.newReq(opCreateGC, 0, 16)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], gc)
	le.PutUint32(buf[8:], drawable)
	le.PutUint32(buf[12:], 0x10000) // GCGraphicsExposures
	le.PutUint32(buf[16:], 0)
	return c.sendNoReply(buf)
}

// OpenFont 打开字体（cursor 特殊字体名为 "cursor"）。
func (c *Conn) OpenFont(fid uint32, name string) error {
	body := align4(len(name))
	buf := c.newReq(opOpenFont, 0, 8+body)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], fid)
	le.PutUint16(buf[8:], uint16(len(name)))
	copy(buf[12:], name)
	return c.sendNoReply(buf)
}

// CreateGlyphCursor 创建字形光标（8 words / body 28）。
func (c *Conn) CreateGlyphCursor(cid, source, mask uint32, sourceChar, maskChar uint16, fg, bg uint32) error {
	buf := c.newReq(opCreateGlyphCur, 0, 28)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], cid)
	le.PutUint32(buf[8:], source)
	le.PutUint32(buf[12:], mask)
	le.PutUint16(buf[16:], sourceChar)
	le.PutUint16(buf[18:], maskChar)
	comp := func(color uint32, shift uint) uint16 { return uint16((color >> shift & 0xFF) * 0x101) }
	le.PutUint16(buf[20:], comp(fg, 16))
	le.PutUint16(buf[22:], comp(fg, 8))
	le.PutUint16(buf[24:], comp(fg, 0))
	le.PutUint16(buf[26:], comp(bg, 16))
	le.PutUint16(buf[28:], comp(bg, 8))
	le.PutUint16(buf[30:], comp(bg, 0))
	return c.sendNoReply(buf)
}

// GrabPointer / UngrabPointer / SetInputFocus。
func (c *Conn) GrabPointer(win uint32, eventMask uint16, ownerEvents bool, cursor uint32) (uint8, error) {
	buf := c.newReq(opGrabPointer, boolByte(ownerEvents), 20)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], win)
	le.PutUint16(buf[8:], eventMask)
	buf[10] = 1               // pointer-mode GrabModeAsync
	buf[11] = 1               // keyboard-mode GrabModeAsync
	le.PutUint32(buf[12:], 0) // confine-to none
	le.PutUint32(buf[16:], cursor)
	le.PutUint32(buf[20:], 0) // time CurrentTime
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, err
	}
	return rep[1], nil
}

func (c *Conn) UngrabPointer() error {
	buf := c.newReq(opUngrabPointer, 0, 4)
	return c.sendNoReply(buf)
}

// SetInputFocus 把键盘焦点给窗口。
func (c *Conn) SetInputFocus(win uint32) error {
	buf := c.newReq(opSetInputFocus, 1 /*RevertToPointerRoot*/, 8)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], win)
	le.PutUint32(buf[8:], 0)
	return c.sendNoReply(buf)
}

// SetSelectionOwner 声明选择所有者（owner=0 表示放弃所有权）。
func (c *Conn) SetSelectionOwner(owner, selection uint32) error {
	buf := c.newReq(opSetSelectionOwn, 0, 12)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], owner)
	le.PutUint32(buf[8:], selection)
	le.PutUint32(buf[12:], 0) // time=CurrentTime
	return c.sendNoReply(buf)
}

// ConvertSelection 请求选择内容（结果是异步的 SelectionNotify 事件）。
func (c *Conn) ConvertSelection(requestor, selection, target, property uint32) error {
	buf := c.newReq(opConvertSelection, 0, 20)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], requestor)
	le.PutUint32(buf[8:], selection)
	le.PutUint32(buf[12:], target)
	le.PutUint32(buf[16:], property)
	le.PutUint32(buf[20:], 0) // time=CurrentTime
	return c.sendNoReply(buf)
}

// SendEvent 向目标窗口投递一条 32 字节事件（event-mask=0）。
//
// 布局以 Xproto.h 为准（sz_xSendEventReq=44）：header 的 data 字节就是
// propagate BOOL，destination@4、event-mask@8、event@12——按"destination
// 4 字节+propagate+pad3"的自造布局发会 BadLength（实测）。
func (c *Conn) SendEvent(dst uint32, propagate bool, ev [32]byte) error {
	buf := c.newReq(opSendEvent, boolByte(propagate), 40)
	binary.LittleEndian.PutUint32(buf[4:], dst)
	copy(buf[12:], ev[:])
	return c.sendNoReply(buf)
}

// SendEventMask 同 SendEvent，但带 event-mask（EWMH 根窗口消息必须用
// SubstructureNotify|SubstructureRedirect）。
func (c *Conn) SendEventMask(dst, mask uint32, ev [32]byte) error {
	buf := c.newReq(opSendEvent, 0, 40)
	binary.LittleEndian.PutUint32(buf[4:], dst)
	binary.LittleEndian.PutUint32(buf[8:], mask)
	copy(buf[12:], ev[:])
	return c.sendNoReply(buf)
}

// SendWMDelete 向窗口发送 WM_DELETE_WINDOW 客户端消息（ICCCM 关窗协议）。
func (c *Conn) SendWMDelete(win uint32) error {
	proto, err := c.InternAtom("WM_PROTOCOLS", false)
	if err != nil {
		return err
	}
	del, err := c.InternAtom("WM_DELETE_WINDOW", false)
	if err != nil {
		return err
	}
	var ev [32]byte
	ev[0] = EvClientMessage
	ev[1] = 32
	binary.LittleEndian.PutUint32(ev[4:], win)
	binary.LittleEndian.PutUint32(ev[8:], proto)
	binary.LittleEndian.PutUint32(ev[12:], del) // data.l[0]
	return c.SendEvent(win, false, ev)
}

// GetInputFocus 返回焦点窗口。
func (c *Conn) GetInputFocus() (uint32, error) {
	buf := c.newReq(opGetInputFocus, 0, 0)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(rep[8:]), nil
}

// GetKeyboardMapping 返回 keycode→keysyms。
//
// 请求布局经真实 Xorg 字节矩阵实证：byte1=0、byte2..4=length、
// byte4=first-keycode（CARD8）、byte5..7=count（CARD16，线上非对齐）。
func (c *Conn) GetKeyboardMapping() (map[uint8][]uint32, error) {
	first := c.setup.MinKeycode
	count := int(c.setup.MaxKeycode-first) + 1
	if count > 255 {
		count = 255
	}
	buf := c.newReq(opGetKbdMapping, 0, 4)
	buf[4] = first
	binary.LittleEndian.PutUint16(buf[5:], uint16(count))
	rep, err := c.roundTrip(buf)
	if err != nil {
		return nil, err
	}
	kps := int(rep[1])
	le := binary.LittleEndian
	if kps <= 0 || 32+count*kps*4 > len(rep) {
		return nil, fmt.Errorf("%w: kbd reply kps=%d count=%d len=%d", ErrBadReply, kps, count, len(rep))
	}
	out := make(map[uint8][]uint32, count)
	for i := 0; i < count; i++ {
		kc := uint8(int(first) + i)
		syms := make([]uint32, kps)
		for j := 0; j < kps; j++ {
			off := 32 + (i*kps+j)*4
			syms[j] = le.Uint32(rep[off:])
		}
		out[kc] = syms
	}
	return out, nil
}

// GetImage 读回 drawable 像素（ZPixmap）。返回 BGRX 行（每像素 4 字节）。
func (c *Conn) GetImage(drawable uint32, x, y int16, w, h uint16) ([]byte, error) {
	buf := c.newReq(opGetImage, 2, 16)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], drawable)
	le.PutUint16(buf[8:], uint16(x))
	le.PutUint16(buf[10:], uint16(y))
	le.PutUint16(buf[12:], w)
	le.PutUint16(buf[14:], h)
	le.PutUint32(buf[16:], 0xFFFFFFFF)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return nil, err
	}
	// 行宽由 pixmap format（bpp 与 scanline-pad bits）决定。
	bytesPerLine := (int(w)*int(c.setup.BPP) + 31) / 32 * 4
	need := bytesPerLine * int(h)
	if len(rep)-32 < need {
		return nil, ErrBadReply
	}
	out := make([]byte, need)
	copy(out, rep[32:32+need])
	return out, nil
}

// QueryTree 返回窗口的 root/parent 与子窗口列表。
func (c *Conn) QueryTree(win uint32) (root, parent uint32, children []uint32, err error) {
	buf := c.newReq(opQueryTree, 0, 4)
	binary.LittleEndian.PutUint32(buf[4:], win)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, 0, nil, err
	}
	le := binary.LittleEndian
	root = le.Uint32(rep[8:])
	parent = le.Uint32(rep[12:])
	n := int(le.Uint16(rep[16:]))
	if 32+n*4 > len(rep) {
		return 0, 0, nil, ErrBadReply
	}
	children = make([]uint32, n)
	for i := 0; i < n; i++ {
		children[i] = le.Uint32(rep[32+i*4:])
	}
	return root, parent, children, nil
}

// TranslateCoordinates 把 src 窗口坐标 (sx,sy) 换算到 dst 窗口坐标。
func (c *Conn) TranslateCoordinates(src, dst uint32, sx, sy int16) (int16, int16, error) {
	buf := c.newReq(opTranslateCoords, 0, 12)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], src)
	le.PutUint32(buf[8:], dst)
	le.PutUint16(buf[12:], uint16(sx))
	le.PutUint16(buf[14:], uint16(sy))
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, 0, err
	}
	return int16(le.Uint16(rep[12:])), int16(le.Uint16(rep[14:])), nil
}

// WindowOrigin 返回窗口客户区左上角的根坐标。
func (c *Conn) WindowOrigin(win uint32) (int, int, bool) {
	x, y, err := c.TranslateCoordinates(win, c.setup.Root, 0, 0)
	if err != nil {
		return 0, 0, false
	}
	return int(x), int(y), true
}

// QueryPointer 返回指针的根坐标（win 为查询窗口）。
func (c *Conn) QueryPointer(win uint32) (rootX, rootY int16, err error) {
	buf := c.newReq(opQueryPointer, 0, 4)
	binary.LittleEndian.PutUint32(buf[4:], win)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, 0, err
	}
	le := binary.LittleEndian
	return int16(le.Uint16(rep[16:])), int16(le.Uint16(rep[18:])), nil
}

// GetGeometry 返回窗口几何（相对父窗口坐标与尺寸）。
func (c *Conn) GetGeometry(win uint32) (x, y int16, w, h uint16, err error) {
	buf := c.newReq(opGetGeometry, 0, 4)
	binary.LittleEndian.PutUint32(buf[4:], win)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	le := binary.LittleEndian
	x = int16(le.Uint16(rep[12:]))
	y = int16(le.Uint16(rep[14:]))
	w = le.Uint16(rep[16:])
	h = le.Uint16(rep[18:])
	return x, y, w, h, nil
}

// ── MIT-SHM ─────────────────────────────────────────────────────────

// InitSHM 探测 MIT-SHM 扩展（幂等）。
func (c *Conn) InitSHM() error {
	if c.shmChecked {
		if c.hasSHM {
			return nil
		}
		return ErrNoSHM
	}
	c.shmChecked = true
	name := "MIT-SHM"
	// 布局：nameLen(2)@4、pad(2)、name@8 —— body = 4 + align4(len)。
	buf := c.newReq(opQueryExtension, 0, 4+align4(len(name)))
	le := binary.LittleEndian
	le.PutUint16(buf[4:], uint16(len(name)))
	copy(buf[8:], name)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return err
	}
	if rep[8] == 0 {
		return ErrNoSHM
	}
	c.shmOpcode = rep[9]
	c.hasSHM = true
	return nil
}

// InitSync 探测 XSync 扩展并初始化（_NET_WM_SYNC_REQUEST 用）。
func (c *Conn) InitSync() error {
	if c.syncChecked {
		if c.hasSync {
			return nil
		}
		return errors.New("x11: 无 XSync 扩展")
	}
	c.syncChecked = true
	name := "SYNC"
	buf := c.newReq(opQueryExtension, 0, 4+align4(len(name)))
	le := binary.LittleEndian
	le.PutUint16(buf[4:], uint16(len(name)))
	copy(buf[8:], name)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return err
	}
	if rep[8] == 0 {
		return errors.New("x11: 无 XSync 扩展")
	}
	c.syncOpcode = rep[9]
	// XSyncInitialize：majorVersion/minorVersion 各 1 字节。
	initBuf := c.newReq(c.syncOpcode, 0 /*X_SyncInitialize*/, 4)
	initBuf[4] = 3 // 支持版本
	initBuf[5] = 1
	if _, err := c.roundTrip(initBuf); err != nil {
		return err
	}
	c.hasSync = true
	return nil
}

// SyncCreateCounter 创建同步计数器（XID 由 NewXID 分配）。
func (c *Conn) SyncCreateCounter(counter uint32, initial uint64) error {
	if err := c.InitSync(); err != nil {
		return err
	}
	buf := c.newReq(c.syncOpcode, 2 /*X_SyncCreateCounter*/, 12)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], counter)
	le.PutUint32(buf[8:], uint32(initial>>32))
	le.PutUint32(buf[12:], uint32(initial))
	return c.sendNoReply(buf)
}

// SyncSetCounter 设置同步计数器（resize 完成后的 EWMH ack）。
func (c *Conn) SyncSetCounter(counter uint32, value uint64) error {
	if err := c.InitSync(); err != nil {
		return err
	}
	buf := c.newReq(c.syncOpcode, 3 /*X_SyncSetCounter*/, 12)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], counter)
	le.PutUint32(buf[8:], uint32(value>>32))
	le.PutUint32(buf[12:], uint32(value))
	return c.sendNoReply(buf)
}

// SyncDestroyCounter 销毁同步计数器。
func (c *Conn) SyncDestroyCounter(counter uint32) error {
	if err := c.InitSync(); err != nil {
		return err
	}
	buf := c.newReq(c.syncOpcode, 6 /*X_SyncDestroyCounter*/, 4)
	binary.LittleEndian.PutUint32(buf[4:], counter)
	return c.sendNoReply(buf)
}

// SHM 段（SysV shared memory + X 侧 ShmSeg XID）。
type ShmSegment struct {
	c      *Conn
	xid    uint32 // X 侧 SHMSEG 资源号（ShmAttach/ShmPutImage/ShmDetach 引用）
	id     int    // SysV shmid
	addr   uintptr
	size   int
	buf    []byte
	closed bool
}

// SysV IPC 常量（syscall 包未导出）。
const (
	ipcCreat = 0o1000
	ipcRmid  = 0
)

// NewShmSegment 创建 size 字节的共享段并 Attach 到服务器。
//
// ShmAttach（4 words，真实 Xorg 字节实证）：shmseg(XID，客户端分配) +
// shmid(SysV) + readOnly(BOOL) + pad3；3 words=BadLength、shmid 当 XID=BadIDChoice。
func (c *Conn) NewShmSegment(size int) (*ShmSegment, error) {
	if err := c.InitSHM(); err != nil {
		return nil, err
	}
	shmid, _, errno := syscall.Syscall(syscall.SYS_SHMGET, 0 /*IPC_PRIVATE*/, uintptr(size), 0600|ipcCreat)
	if errno != 0 {
		return nil, fmt.Errorf("x11: shmget: %v", errno)
	}
	addr, _, errno := syscall.Syscall(syscall.SYS_SHMAT, shmid, 0, 0)
	if errno != 0 {
		syscall.Syscall(syscall.SYS_SHMCTL, shmid, ipcRmid, 0)
		return nil, fmt.Errorf("x11: shmat: %v", errno)
	}
	seg := &ShmSegment{c: c, xid: c.NewXID(), id: int(shmid), addr: addr, size: size}
	seg.buf = unsafe.Slice((*byte)(ptrFromUintptr(addr)), size)

	// ShmAttach(shmseg=xid, shmid=sysv, readOnly=false)
	buf := c.newReq(c.shmOpcode, 1, 12)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], seg.xid)
	le.PutUint32(buf[8:], uint32(shmid))
	buf[12] = 0
	if err := c.sendNoReply(buf); err != nil {
		seg.Release()
		return nil, err
	}
	// 不能在 Attach 后立即 IPC_RMID：XWayland 可能尚未处理 Attach，
	// 此时 RMID 会让服务器的 shmat 失败（EIDRM）→ ShmPutImage 静默不生效
	// （Xvfb 处理快，偶发通过，真机表现为窗口内容空白）。
	// 段在 Release 中随 Detach 一起释放。
	return seg, nil
}

// Bytes 返回段内存视图。
func (s *ShmSegment) Bytes() []byte { return s.buf }

// Size 返回段容量（字节）。
func (s *ShmSegment) Size() int {
	if s == nil {
		return 0
	}
	return s.size
}

// PutImage 用 ShmPutImage 把段内图像的子区画到窗口。
//
// 段内容布局必须与服务器 pixmap format 一致（BGRX 32bpp、行宽 w*4，
// scanline-pad 32 位——与 setup.BPP 一致）。totalW/totalH 是**段内整图**
// 尺寸（服务器按它算行宽并检查段容量）；srcX/srcY + w/h 选定子区域。
// offset 必须是 0：段容量按 totalW×totalH 整图校验，子区偏移靠 srcX/srcY
// 表达（offset 指向子区起点会越过段尾 → BadValue，实测）。
func (c *Conn) ShmPutImage(seg *ShmSegment, drawable, gc uint32, totalW, totalH uint16, srcX, srcY int16, w, h uint16, dstX, dstY int16, depth uint8, offset uint32) error {
	if err := c.InitSHM(); err != nil {
		return err
	}
	buf := c.newReq(c.shmOpcode, 3, 36)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], drawable)
	le.PutUint32(buf[8:], gc)
	le.PutUint16(buf[12:], totalW)
	le.PutUint16(buf[14:], totalH)
	le.PutUint16(buf[16:], uint16(srcX))
	le.PutUint16(buf[18:], uint16(srcY))
	le.PutUint16(buf[20:], w)
	le.PutUint16(buf[22:], h)
	le.PutUint16(buf[24:], uint16(dstX))
	le.PutUint16(buf[26:], uint16(dstY))
	buf[28] = depth
	buf[29] = 2                     // ZPixmap
	buf[30] = 0                     // sendEvent
	le.PutUint32(buf[32:], seg.xid) // X 侧 SHMSEG（非 SysV id）
	le.PutUint32(buf[36:], offset)
	return c.sendNoReply(buf)
}

// PutImageRegion 用核心 PutImage（非 SHM）把 BGRA/BGRX 位图子区画到窗口。
// 用于 XWayland 首帧 SHM 被丢弃时的标准回退路径；按行带分块，避免超出
// X11 请求长度上限。数据行 stride = w*4（ZPixmap、depth 24）。
func (c *Conn) PutImageRegion(drawable, gc uint32, pix []byte, w, h int, x0, y0, x1, y1 int) error {
	if pix == nil || w <= 0 || h <= 0 {
		return ErrBadReply
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	if x0 >= x1 || y0 >= y1 || len(pix) < w*4*h {
		return ErrBadReply
	}
	stride := w * 4
	const maxRows = 32 // 32*800*4 ≈ 100KB < 256KB 请求上限
	for row := y0; row < y1; row += maxRows {
		end := row + maxRows
		if end > y1 {
			end = y1
		}
		rows := end - row
		dataLen := rows * (x1 - x0) * 4
		// Xproto PutImageReq：byte1=format（2=ZPixmap）、byte21=depth、
		// byte22..23=16 位 pad。旧编码把 depth 写进 format → BadValue 24。
		buf := c.newReq(opPutImage, 2, 20+dataLen)
		le := binary.LittleEndian
		le.PutUint32(buf[4:], drawable)
		le.PutUint32(buf[8:], gc)
		le.PutUint16(buf[12:], uint16(x1-x0))
		le.PutUint16(buf[14:], uint16(rows))
		le.PutUint16(buf[16:], uint16(x0))
		le.PutUint16(buf[18:], uint16(row))
		buf[20] = 0  // leftPad
		buf[21] = 24 // depth
		buf[22] = 0
		buf[23] = 0
		dst := buf[24:]
		for r := 0; r < rows; r++ {
			s := (row+r)*stride + x0*4
			copy(dst[r*(x1-x0)*4:(r+1)*(x1-x0)*4], pix[s:s+(x1-x0)*4])
		}
		if err := c.sendNoReply(buf); err != nil {
			return err
		}
	}
	return nil
}

// CreatePixmap 创建同窗口 depth 的离屏 pixmap（双缓冲后端）。
func (c *Conn) CreatePixmap(pid, drawable uint32, w, h uint16, depth uint8) error {
	buf := c.newReq(opCreatePixmap, depth, 12)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], pid)
	le.PutUint32(buf[8:], drawable)
	le.PutUint16(buf[12:], w)
	le.PutUint16(buf[14:], h)
	return c.sendNoReply(buf)
}

// FreePixmap 释放 pixmap。
func (c *Conn) FreePixmap(pid uint32) error {
	buf := c.newReq(opFreePixmap, 0, 4)
	binary.LittleEndian.PutUint32(buf[4:], pid)
	return c.sendNoReply(buf)
}

// CopyArea 在 drawable 间原子拷贝矩形（双缓冲上屏）。
func (c *Conn) CopyArea(src, dst, gc uint32, srcX, srcY, dstX, dstY int16, w, h uint16) error {
	buf := c.newReq(opCopyArea, 0, 24)
	le := binary.LittleEndian
	le.PutUint32(buf[4:], src)
	le.PutUint32(buf[8:], dst)
	le.PutUint32(buf[12:], gc)
	le.PutUint16(buf[16:], uint16(srcX))
	le.PutUint16(buf[18:], uint16(srcY))
	le.PutUint16(buf[20:], uint16(dstX))
	le.PutUint16(buf[22:], uint16(dstY))
	le.PutUint16(buf[24:], w)
	le.PutUint16(buf[26:], h)
	return c.sendNoReply(buf)
}

// Release 解绑并释放段。
func (s *ShmSegment) Release() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	// ShmDetach(shmseg=xid)：body 4、2 words。
	buf := s.c.newReq(s.c.shmOpcode, 2, 4)
	binary.LittleEndian.PutUint32(buf[4:], s.xid)
	s.c.sendNoReply(buf)
	syscall.Syscall(syscall.SYS_SHMDT, s.addr, 0, 0)
	if s.id != 0 {
		syscall.Syscall(syscall.SYS_SHMCTL, uintptr(s.id), ipcRmid, 0)
	}
	s.buf = nil
}

// ptrFromUintptr 是 vet 安全的 uintptr→unsafe.Pointer 惯例写法。
func ptrFromUintptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }
