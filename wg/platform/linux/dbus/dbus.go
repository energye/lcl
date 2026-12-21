//go:build linux

// Package dbus 是纯 Go 的 libdbus-1 最小封装（purego dlopen，无 cgo）。
//
// IBus（私有总线）与 Fcitx5（会话总线）两个输入后端共用：连接/注册、
// 匹配规则、同步方法调用、入站消息泵与类型化参数编解码。
package dbus

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	dbusOnce sync.Once
	dbusErr  error

	dbusErrorInit          func(err *dbusError)
	dbusErrorFree          func(err *dbusError)
	dbusErrorIsSet         func(err *dbusError) uint32
	dbusConnectionOpenPriv func(addr *byte, err *dbusError) uintptr
	dbusBusRegister        func(conn uintptr, err *dbusError) uint32
	dbusConnSetExitOnDisc  func(conn uintptr, v uint32)
	dbusBusAddMatch        func(conn uintptr, rule *byte, err *dbusError)
	dbusMsgNewMethodCall   func(dest, path, iface, method *byte) uintptr
	dbusMsgIterInitAppend  func(msg uintptr, it *dbusIter) uint32
	dbusIterAppendBasic    func(it *dbusIter, typ int32, val unsafe.Pointer) uint32
	dbusIterOpenContainer  func(it *dbusIter, typ int32, sig *byte, sub *dbusIter) uint32
	dbusIterCloseContainer func(it *dbusIter, sub *dbusIter) uint32
	dbusSendWithReply      func(conn, msg uintptr, timeoutMS int32, err *dbusError) uintptr
	dbusMsgIterInit        func(msg uintptr, it *dbusIter) uint32
	dbusIterGetArgType     func(it *dbusIter) int32
	dbusIterGetBasic       func(it *dbusIter, val unsafe.Pointer)
	dbusIterRecurse        func(it *dbusIter, sub *dbusIter)
	dbusIterNext           func(it *dbusIter) uint32
	dbusMsgGetType         func(msg uintptr) int32
	dbusMsgGetMember       func(msg uintptr) *byte
	dbusMsgGetPath         func(msg uintptr) *byte
	dbusMsgGetSender       func(msg uintptr) *byte
	dbusConnReadWrite      func(conn uintptr, timeoutMS int32) uint32
	dbusConnPopMessage     func(conn uintptr) uintptr
	dbusMessageUnref       func(msg uintptr)
	dbusConnectionClose    func(conn uintptr)
	dbusConnectionUnref    func(conn uintptr)
)

// D-Bus 基础类型码（dbus_message_iter_get_arg_type 的运行时值：
// 结构与字典条目是 'r'/'e'，不是签名里的 '(' / '{'）。
const (
	typeBool    = int32('b')
	typeByte    = int32('y')
	typeString  = int32('s')
	typeUint32  = int32('u')
	typeInt32   = int32('i')
	typeUint64  = int32('t')
	typeDouble  = int32('d')
	typeVariant = int32('v')
	typeObjPath = int32('o')
	typeStruct  = int32('r')
	typeArray   = int32('a')
	typeDict    = int32('e')
)

// MsgTypeSignal 是 D-Bus 消息类型：信号。
const MsgTypeSignal = int32(4)

// dbusError 是 DBusError 的不透明存储（name/message/bitfield/pad）。
type dbusError struct{ p [5]uintptr }

// dbusIter 是 DBusMessageIter 的不透明存储（x86-64 真实 72 字节，
// 此处保守放大到 128——按 64 字节分配曾实测栈溢出 SIGSEGV）。
type dbusIter struct{ p [16]uintptr }

// dbusBool 是 dbus_bool_t（32 位）。
type dbusBool = uint32

func loadDBus() error {
	dbusOnce.Do(func() {
		var lib uintptr
		var lastErr error
		for _, name := range []string{"libdbus-1.so.3", "libdbus-1.so"} {
			if l, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
				lib = l
				break
			} else {
				lastErr = err
			}
		}
		if lib == 0 {
			dbusErr = fmt.Errorf("libdbus: 不可用: %v", lastErr)
			return
		}
		purego.RegisterLibFunc(&dbusErrorInit, lib, "dbus_error_init")
		purego.RegisterLibFunc(&dbusErrorFree, lib, "dbus_error_free")
		purego.RegisterLibFunc(&dbusErrorIsSet, lib, "dbus_error_is_set")
		purego.RegisterLibFunc(&dbusConnectionOpenPriv, lib, "dbus_connection_open_private")
		purego.RegisterLibFunc(&dbusBusRegister, lib, "dbus_bus_register")
		purego.RegisterLibFunc(&dbusConnSetExitOnDisc, lib, "dbus_connection_set_exit_on_disconnect")
		purego.RegisterLibFunc(&dbusBusAddMatch, lib, "dbus_bus_add_match")
		purego.RegisterLibFunc(&dbusMsgNewMethodCall, lib, "dbus_message_new_method_call")
		purego.RegisterLibFunc(&dbusMsgIterInitAppend, lib, "dbus_message_iter_init_append")
		purego.RegisterLibFunc(&dbusIterAppendBasic, lib, "dbus_message_iter_append_basic")
		purego.RegisterLibFunc(&dbusIterOpenContainer, lib, "dbus_message_iter_open_container")
		purego.RegisterLibFunc(&dbusIterCloseContainer, lib, "dbus_message_iter_close_container")
		purego.RegisterLibFunc(&dbusSendWithReply, lib, "dbus_connection_send_with_reply_and_block")
		purego.RegisterLibFunc(&dbusMsgIterInit, lib, "dbus_message_iter_init")
		purego.RegisterLibFunc(&dbusIterGetArgType, lib, "dbus_message_iter_get_arg_type")
		purego.RegisterLibFunc(&dbusIterGetBasic, lib, "dbus_message_iter_get_basic")
		purego.RegisterLibFunc(&dbusIterRecurse, lib, "dbus_message_iter_recurse")
		purego.RegisterLibFunc(&dbusIterNext, lib, "dbus_message_iter_next")
		purego.RegisterLibFunc(&dbusMsgGetType, lib, "dbus_message_get_type")
		purego.RegisterLibFunc(&dbusMsgGetMember, lib, "dbus_message_get_member")
		purego.RegisterLibFunc(&dbusMsgGetPath, lib, "dbus_message_get_path")
		purego.RegisterLibFunc(&dbusMsgGetSender, lib, "dbus_message_get_sender")
		purego.RegisterLibFunc(&dbusConnReadWrite, lib, "dbus_connection_read_write")
		purego.RegisterLibFunc(&dbusConnPopMessage, lib, "dbus_connection_pop_message")
		purego.RegisterLibFunc(&dbusMessageUnref, lib, "dbus_message_unref")
		purego.RegisterLibFunc(&dbusConnectionClose, lib, "dbus_connection_close")
		purego.RegisterLibFunc(&dbusConnectionUnref, lib, "dbus_connection_unref")
	})
	return dbusErr
}

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

// errorMessage 读取 DBusError.message（公有字段，偏移 8：name 之后的指针）。
func errorMessage(err *dbusError) *byte {
	return (*byte)(unsafe.Pointer(err.p[1]))
}

func goStr(p *byte) string {
	if p == nil {
		return ""
	}
	var out []byte
	for i := uintptr(0); ; i++ {
		ch := *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
		if ch == 0 {
			return string(out)
		}
		out = append(out, ch)
		if len(out) > 1<<16 {
			return string(out)
		}
	}
}

// Conn 是一条 D-Bus 连接（单 UI 线程使用）。
type Conn struct {
	h uintptr
}

func takeErr(err *dbusError) error {
	if dbusErrorIsSet(err) == 0 {
		return nil
	}
	msg := goStr(errorMessage(err))
	dbusErrorFree(err)
	return fmt.Errorf("libdbus: %s", msg)
}

// OpenPrivate 打开私有总线连接并注册。
func OpenPrivate(addr string) (*Conn, error) {
	if err := loadDBus(); err != nil {
		return nil, err
	}
	var err dbusError
	dbusErrorInit(&err)
	h := dbusConnectionOpenPriv(cstr(addr), &err)
	if e := takeErr(&err); e != nil {
		return nil, e
	}
	if h == 0 {
		return nil, fmt.Errorf("libdbus: 无法连接 %q", addr)
	}
	dbusConnSetExitOnDisc(h, 0)
	var rerr dbusError
	dbusErrorInit(&rerr)
	if dbusBusRegister(h, &rerr) == 0 {
		dbusConnectionClose(h)
		dbusConnectionUnref(h)
		if e := takeErr(&rerr); e != nil {
			return nil, e
		}
		return nil, fmt.Errorf("libdbus: 总线注册失败")
	}
	return &Conn{h: h}, nil
}

// OpenSession 打开会话总线（DBUS_SESSION_BUS_ADDRESS）。
func OpenSession() (*Conn, error) {
	addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if addr == "" {
		return nil, fmt.Errorf("libdbus: 无 DBUS_SESSION_BUS_ADDRESS（无会话总线）")
	}
	return OpenPrivate(addr)
}

// Close 关闭连接。
func (c *Conn) Close() {
	if c.h != 0 {
		dbusConnectionClose(c.h)
		dbusConnectionUnref(c.h)
		c.h = 0
	}
}

// AddMatch 订阅信号。
func (c *Conn) AddMatch(rule string) error {
	var err dbusError
	dbusErrorInit(&err)
	dbusBusAddMatch(c.h, cstr(rule), &err)
	return takeErr(&err)
}

// IBusTextValue 是 IBus 文本对象的 wire 编码（历史序列化格式）：
//
//	变体 '(sa{sv}sv)'：("IBusText", 空 a{sv}, 文本, 变体 '(sa{sv}av)' 的
//	("IBusAttrList", 空 a{sv}, 空 av)) —— 用于 SetSurroundingText 等以
//	IBusText 为参数的方法（ibus 1.5.26 源玛 serialize 实证）。
type IBusTextValue struct{ Text string }

// ContentTypeValue 是 IBus InputContext.ContentType 属性的 variant (uu)
// 编码（hint,purpose；DBus Properties.Set 第三参）。
type ContentTypeValue struct{ Hint, Purpose uint32 }

// appendContentType 编码 ContentTypeValue（variant 内 (uu) 结构）。
func appendContentType(it *dbusIter, v ContentTypeValue) error {
	fail := func(what string) error { return fmt.Errorf("libdbus: 编码 ContentType %s 失败", what) }
	var vIter, stIter dbusIter
	if dbusIterOpenContainer(it, typeVariant, cstr("(uu)"), &vIter) == 0 {
		return fail("variant")
	}
	if dbusIterOpenContainer(&vIter, typeStruct, nil, &stIter) == 0 {
		return fail("struct")
	}
	h, p := v.Hint, v.Purpose
	if dbusIterAppendBasic(&stIter, typeUint32, unsafe.Pointer(&h)) == 0 {
		return fail("hint")
	}
	if dbusIterAppendBasic(&stIter, typeUint32, unsafe.Pointer(&p)) == 0 {
		return fail("purpose")
	}
	if dbusIterCloseContainer(&vIter, &stIter) == 0 {
		return fail("struct-close")
	}
	if dbusIterCloseContainer(it, &vIter) == 0 {
		return fail("variant-close")
	}
	return nil
}

// appendIBusText 编码 IBusTextValue（variant）。
func appendIBusText(it *dbusIter, text string) error {
	fail := func(what string) error { return fmt.Errorf("libdbus: 编码 IBusText %s 失败", what) }
	var vIter, stIter dbusIter
	if dbusIterOpenContainer(it, typeVariant, cstr("(sa{sv}sv)"), &vIter) == 0 {
		return fail("variant")
	}
	if dbusIterOpenContainer(&vIter, typeStruct, nil, &stIter) == 0 {
		return fail("struct")
	}
	tag := cstr("IBusText")
	if dbusIterAppendBasic(&stIter, typeString, unsafe.Pointer(&tag)) == 0 {
		return fail("tag")
	}
	var dict dbusIter
	if dbusIterOpenContainer(&stIter, typeArray, cstr("{sv}"), &dict) == 0 {
		return fail("dict")
	}
	if dbusIterCloseContainer(&stIter, &dict) == 0 {
		return fail("dict-close")
	}
	txt := cstr(text)
	if dbusIterAppendBasic(&stIter, typeString, unsafe.Pointer(&txt)) == 0 {
		return fail("text")
	}
	var aVar, aStruct, aDict, aArr dbusIter
	if dbusIterOpenContainer(&stIter, typeVariant, cstr("(sa{sv}av)"), &aVar) == 0 {
		return fail("attrlist-variant")
	}
	if dbusIterOpenContainer(&aVar, typeStruct, nil, &aStruct) == 0 {
		return fail("attrlist-struct")
	}
	atag := cstr("IBusAttrList")
	if dbusIterAppendBasic(&aStruct, typeString, unsafe.Pointer(&atag)) == 0 {
		return fail("attrlist-tag")
	}
	if dbusIterOpenContainer(&aStruct, typeArray, cstr("{sv}"), &aDict) == 0 {
		return fail("attrlist-dict")
	}
	if dbusIterCloseContainer(&aStruct, &aDict) == 0 {
		return fail("attrlist-dict-close")
	}
	if dbusIterOpenContainer(&aStruct, typeArray, cstr("v"), &aArr) == 0 {
		return fail("attrlist-arr")
	}
	if dbusIterCloseContainer(&aStruct, &aArr) == 0 {
		return fail("attrlist-arr-close")
	}
	if dbusIterCloseContainer(&aVar, &aStruct) == 0 {
		return fail("attrlist-struct-close")
	}
	if dbusIterCloseContainer(&stIter, &aVar) == 0 {
		return fail("attrlist-variant-close")
	}
	if dbusIterCloseContainer(&vIter, &stIter) == 0 {
		return fail("struct-close")
	}
	if dbusIterCloseContainer(it, &vIter) == 0 {
		return fail("variant-close")
	}
	return nil
}

// Call 同步方法调用；args 按顺序追加。
//
// 支持参数类型：string / uint32 / int32 / uint64 / bool / [][2]string（a(ss)）。
func (c *Conn) Call(dest, path, iface, method string, args ...any) (*Reply, error) {
	msg := dbusMsgNewMethodCall(cstr(dest), cstr(path), cstr(iface), cstr(method))
	if msg == 0 {
		return nil, fmt.Errorf("libdbus: 构造调用失败 %s.%s", iface, method)
	}
	var it dbusIter
	dbusMsgIterInitAppend(msg, &it)
	fail := func(format string, a ...any) (*Reply, error) {
		dbusMessageUnref(msg)
		return nil, fmt.Errorf("libdbus: "+format, a...)
	}
	for _, a := range args {
		switch v := a.(type) {
		case string:
			p := cstr(v)
			if dbusIterAppendBasic(&it, typeString, unsafe.Pointer(&p)) == 0 {
				return fail("参数追加失败 string")
			}
		case uint32:
			if dbusIterAppendBasic(&it, typeUint32, unsafe.Pointer(&v)) == 0 {
				return fail("参数追加失败 uint32")
			}
		case int32:
			if dbusIterAppendBasic(&it, typeInt32, unsafe.Pointer(&v)) == 0 {
				return fail("参数追加失败 int32")
			}
		case uint64:
			if dbusIterAppendBasic(&it, typeUint64, unsafe.Pointer(&v)) == 0 {
				return fail("参数追加失败 uint64")
			}
		case bool:
			b := dbusBool(0)
			if v {
				b = 1
			}
			if dbusIterAppendBasic(&it, typeBool, unsafe.Pointer(&b)) == 0 {
				return fail("参数追加失败 bool")
			}
		case IBusTextValue: // 变体 IBusText（IBus SetSurroundingText 等）
			if err := appendIBusText(&it, v.Text); err != nil {
				return fail("IBusText 编码失败")
			}
		case ContentTypeValue: // 变体 (uu)：IBus InputContext.ContentType 属性
			if err := appendContentType(&it, v); err != nil {
				return fail("ContentType 编码失败")
			}
		case [][2]string: // a(ss)：键值对数组（如 fcitx CreateInputContext）
			var sub, st dbusIter
			if dbusIterOpenContainer(&it, typeArray, cstr("(ss)"), &sub) == 0 {
				return fail("容器打开失败 a(ss)")
			}
			for _, kv := range v {
				if dbusIterOpenContainer(&sub, typeStruct, nil, &st) == 0 {
					return fail("容器打开失败 struct")
				}
				p0 := cstr(kv[0])
				if dbusIterAppendBasic(&st, typeString, unsafe.Pointer(&p0)) == 0 {
					return fail("参数追加失败 struct[0]")
				}
				p1 := cstr(kv[1])
				if dbusIterAppendBasic(&st, typeString, unsafe.Pointer(&p1)) == 0 {
					return fail("参数追加失败 struct[1]")
				}
				if dbusIterCloseContainer(&sub, &st) == 0 {
					return fail("容器关闭失败 struct")
				}
			}
			if dbusIterCloseContainer(&it, &sub) == 0 {
				return fail("容器关闭失败 a(ss)")
			}
		default:
			return fail("不支持的参数类型 %T", a)
		}
	}
	var err dbusError
	dbusErrorInit(&err)
	reply := dbusSendWithReply(c.h, msg, 3000, &err)
	dbusMessageUnref(msg)
	if e := takeErr(&err); e != nil {
		return nil, e
	}
	if reply == 0 {
		return nil, fmt.Errorf("libdbus: %s.%s 无回复", iface, method)
	}
	return &Reply{h: reply}, nil
}

// Reply 是方法回复或入站消息（使用后 release）。
type Reply struct {
	h uintptr
}

// Release 释放消息。
func (r *Reply) Release() {
	if r.h != 0 {
		dbusMessageUnref(r.h)
		r.h = 0
	}
}

// Args 解析消息参数为类型化切片（string/uint32/int32/uint64/bool/[]any）。
func (r *Reply) Args() []any {
	var it dbusIter
	if dbusMsgIterInit(r.h, &it) == 0 {
		return nil
	}
	var out []any
	for {
		out = append(out, iterValue(&it))
		if dbusIterNext(&it) == 0 {
			return out
		}
	}
}

// iterValue 读取当前参数字（按运行时类型递归）。
func iterValue(it *dbusIter) any {
	switch dbusIterGetArgType(it) {
	case typeString, typeObjPath:
		var p *byte
		dbusIterGetBasic(it, unsafe.Pointer(&p))
		return goStr(p)
	case typeUint32:
		var v uint32
		dbusIterGetBasic(it, unsafe.Pointer(&v))
		return v
	case typeInt32:
		var v int32
		dbusIterGetBasic(it, unsafe.Pointer(&v))
		return v
	case typeUint64:
		var v uint64
		dbusIterGetBasic(it, unsafe.Pointer(&v))
		return v
	case typeByte:
		var v uint8
		dbusIterGetBasic(it, unsafe.Pointer(&v))
		return v
	case typeDouble:
		var v float64
		dbusIterGetBasic(it, unsafe.Pointer(&v))
		return v
	case typeBool:
		var v dbusBool
		dbusIterGetBasic(it, unsafe.Pointer(&v))
		return v != 0
	case typeVariant:
		var sub dbusIter
		dbusIterRecurse(it, &sub)
		return iterValue(&sub)
	case typeStruct, typeArray, typeDict:
		var sub dbusIter
		dbusIterRecurse(it, &sub)
		vals := []any{}
		if dbusIterGetArgType(&sub) == 0 {
			return vals // 空容器（如空 a{sv}）：不要读出 nil 元素
		}
		for {
			vals = append(vals, iterValue(&sub))
			if dbusIterNext(&sub) == 0 {
				break
			}
		}
		return vals
	}
	return nil
}

// Pump 读取并弹出可用的入站消息（信号/方法调用），流式交给 fn。
//
// fn 返回后对应消息即释放；调用方可在 fn 内继续使用参数值。
func (c *Conn) Pump(fn func(*Reply)) {
	for {
		dbusConnReadWrite(c.h, 0)
		m := dbusConnPopMessage(c.h)
		if m == 0 {
			return
		}
		r := &Reply{h: m}
		if fn != nil {
			fn(r)
		}
		r.Release()
	}
}

// Member 返回消息成员名（信号名/方法名）。
func (r *Reply) Member() string {
	if r.h == 0 {
		return ""
	}
	return goStr(dbusMsgGetMember(r.h))
}

// Path 返回消息对象路径。
func (r *Reply) Path() string {
	if r.h == 0 {
		return ""
	}
	return goStr(dbusMsgGetPath(r.h))
}

// Sender 返回消息发送方唯一名。
func (r *Reply) Sender() string {
	if r.h == 0 {
		return ""
	}
	return goStr(dbusMsgGetSender(r.h))
}

// IsSignal 报告消息是否为信号。
func (r *Reply) IsSignal() bool {
	if r.h == 0 {
		return false
	}
	return dbusMsgGetType(r.h) == MsgTypeSignal
}
