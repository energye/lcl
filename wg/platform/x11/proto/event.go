// Package proto 是 X11 协议事件的纯解码层（无连接、无窗口、无环境）。
//
// 只承载 32 字节核心事件的字段布局与 ClientMessage 语义；
// 连接/扩展探测/事件队列仍由 platform/x11 负责。
package proto

import "encoding/binary"

// 事件码（X11 核心协议）。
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
	// 扩展内事件类型）。
	EvExtension = 255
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

	// ClientMessage。
	Format  uint8
	MsgType uint32
	Data    [5]uint32

	// Selection 事件。
	Requestor uint32
	Selection uint32
	Target    uint32
	Property  uint32
	// PropertyNotify 的 state（0=NewValue，1=Delete；INCR 分块用）。
	PropertyState uint8
}

// Parse 解析 32 字节事件公共字段（按类型补充）。
// 调用方保证 len(b) >= 32；b[0] 的 send_event 位在这里掩掉。
func Parse(b []byte) Event {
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
		// 按钮号/键码都在 detail（b[1]）；b[30] 是 same-screen 布尔。
		ev.Button = b[1]
		ev.Keycode = b[1]
	case EvFocusIn, EvFocusOut:
		ev.EventWin = le.Uint32(b[4:])
	case EvExpose:
		ev.EventWin = le.Uint32(b[4:])
		ev.EventX = int16(le.Uint16(b[8:]))
		ev.EventY = int16(le.Uint16(b[10:]))
		ev.Width = le.Uint16(b[12:])
		ev.Height = le.Uint16(b[14:])
	case EvConfigureNotify:
		ev.EventWin = le.Uint32(b[4:])
		ev.Width = le.Uint16(b[20:])
		ev.Height = le.Uint16(b[22:])
	case EvMapNotify, EvUnmapNotify, EvDestroyNotify:
		ev.EventWin = le.Uint32(b[4:])
	case EvPropertyNotify:
		ev.EventWin = le.Uint32(b[4:])
		ev.Selection = le.Uint32(b[8:]) // atom
		ev.Time = le.Uint32(b[12:])
		ev.PropertyState = b[16]
	case EvClientMessage:
		ev.EventWin = le.Uint32(b[4:])
		ev.MsgType = le.Uint32(b[8:])
		ev.Format = b[1]
		for i := 0; i < 5; i++ {
			ev.Data[i] = le.Uint32(b[12+i*4:])
		}
	case EvSelectionClear:
		ev.Time = le.Uint32(b[4:])
		ev.Requestor = le.Uint32(b[8:]) // owner
		ev.Selection = le.Uint32(b[12:])
	case EvSelectionRequest:
		ev.Time = le.Uint32(b[4:])
		ev.Root = le.Uint32(b[8:]) // owner
		ev.Requestor = le.Uint32(b[12:])
		ev.Selection = le.Uint32(b[16:])
		ev.Target = le.Uint32(b[20:])
		ev.Property = le.Uint32(b[24:])
	case EvSelectionNotify:
		ev.Time = le.Uint32(b[4:])
		ev.Requestor = le.Uint32(b[8:])
		ev.Selection = le.Uint32(b[12:])
		ev.Target = le.Uint32(b[16:])
		ev.Property = le.Uint32(b[20:])
	}
	return ev
}

// SyncRequestCounter 解析 EWMH _NET_WM_SYNC_REQUEST ClientMessage：
// message_type=WM_PROTOCOLS、data[0]=_NET_WM_SYNC_REQUEST、
// data[1]=timestamp、data[2..3]=counter 目标值（低/高 32 位）。
// （Mutter send_sync_request / EWMH 规范布局。）
func SyncRequestCounter(ev Event, wmProtocolsAtom, syncRequestAtom uint32) (uint64, bool) {
	if ev.Type != EvClientMessage || ev.MsgType != wmProtocolsAtom ||
		ev.Data[0] != syncRequestAtom {
		return 0, false
	}
	return uint64(ev.Data[2]) | uint64(ev.Data[3])<<32, true
}
