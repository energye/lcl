//go:build windows

package tsf

import (
	"syscall"
	"unsafe"
)

// ── COM 基建 ────────────────────────────────────────────────────────
//
// Go 对象作为 COM 接口的实现：对象首字段必须是 vtable 指针，方法表是
// 一组 syscall.NewCallback 函数指针。所有窗口/线程共享同一张方法表。

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidTFThreadMgr  = guid{0x529A9E6B, 0x6587, 0x4F23, [8]byte{0xAB, 0x9E, 0x9C, 0x7D, 0x68, 0x3E, 0x3C, 0x50}}
	iidTFThreadMgr    = guid{0xAA80E801, 0x2021, 0x11D2, [8]byte{0x93, 0xE0, 0x00, 0x60, 0xB0, 0x67, 0xB8, 0x6E}}
	iidTFDocumentMgr  = guid{0xAA80E7F4, 0x2021, 0x11D2, [8]byte{0x93, 0xE0, 0x00, 0x60, 0xB0, 0x67, 0xB8, 0x6E}}
	iidTFContext      = guid{0xAA80E7FD, 0x2021, 0x11D2, [8]byte{0x93, 0xE0, 0x00, 0x60, 0xB0, 0x67, 0xB8, 0x6E}}
	iidTFSource       = guid{0x4EA48A35, 0x60AE, 0x446F, [8]byte{0x8F, 0xD6, 0xE6, 0xA8, 0xD8, 0x24, 0x59, 0xF7}}
	iidCompSink       = guid{0x5F20AA40, 0xB57A, 0x4F34, [8]byte{0x96, 0xAB, 0x35, 0x76, 0xF3, 0x77, 0xCC, 0x79}}
	iidTextStoreACP   = guid{0x28888FE3, 0xC2A0, 0x483A, [8]byte{0xA3, 0xEA, 0x8C, 0xB1, 0xCE, 0x51, 0xFF, 0x3D}}
	iidTextStoreSink  = guid{0x22D44C94, 0xA419, 0x4542, [8]byte{0xA2, 0x72, 0xAE, 0x26, 0x09, 0x3E, 0xCE, 0xCF}}
	iidIUnknown       = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidCompMgr        = guid{0x7DCF57AC, 0x18AD, 0x438B, [8]byte{0x82, 0x4D, 0x97, 0x9B, 0xFF, 0xB7, 0x4B, 0x7C}}
	iidCompartment    = guid{0xBB08F7A9, 0x607A, 0x4384, [8]byte{0x86, 0x23, 0x05, 0x68, 0x92, 0xB6, 0x43, 0x71}}
	guidCompOpenClose = guid{0x58273AAD, 0x01BB, 0x4164, [8]byte{0x95, 0xC6, 0x75, 0x5B, 0xA0, 0xB5, 0x16, 0x2D}}
	// GUID_COMPARTMENT_KEYBOARD_INPUTMODE_CONVERSION（SDK Uuid.Lib 导出值）。
	guidCompConv = guid{0xCCF05DD8, 0x4A87, 0x11D7, [8]byte{0xA6, 0xE2, 0x00, 0x06, 0x5B, 0x84, 0x43, 0x5C}}
	tfConvNative = 0x1
)

const (
	hrSOK          = 0
	hrENoInterface = 0x80004002
	hrEFail        = 0x80004005
	hrENotImpl     = 0x80004001
	hrEInvalidArg  = 0x80070057

	clsctxInprocServer = 0x1
	coinitApartment    = 0x2

	wmActivate   = 0x0006
	wmMove       = 0x0003
	wmSize       = 0x0005
	wmSetFocus   = 0x0007
	wmKillFocus  = 0x0008
	wmDpiChanged = 0x02E0
	wmKeyDown    = 0x0100
	waInactive   = 0
	tfPopfAll    = 0x1
	tsLcChange   = 1
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	user32               = syscall.NewLazyDLL("user32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procGetClientRect    = user32.NewProc("GetClientRect")
	procClientToScreen   = user32.NewProc("ClientToScreen")
	procScreenToClient   = user32.NewProc("ScreenToClient")
)

// ptrFromUintptr 把 COM 对象地址包成 unsafe.Pointer（避免 vet 误报）。
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = u
	return p
}

// comCall 按 vtable 索引调用 COM 方法（obj 为接口指针）。
func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	if obj == 0 {
		return hrEFail
	}
	vtbl := *(*unsafe.Pointer)(ptrFromUintptr(obj))
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	call := make([]uintptr, 0, len(args)+1)
	call = append(call, obj)
	call = append(call, args...)
	r, _, _ := syscall.SyscallN(fn, call...)
	return r
}

func hrFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func coCreate(clsid, iid *guid, out *uintptr) uintptr {
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(out)))
	return r
}

// ── VARIANT / 小结构 ────────────────────────────────────────────────

type variant struct {
	Vt  uint16
	_   [6]byte
	Val int64
}

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }

type tsSelectionStyle struct {
	Ase          uint32
	FInterimChar int32
}

type tsSelectionACP struct {
	AcpStart int32
	AcpEnd   int32
	Style    tsSelectionStyle
}

type tsRunInfo struct {
	UCount uint32
	Type   uint32
}

type tsTextChange struct {
	AcpStart  int32
	AcpOldEnd int32
	AcpNewEnd int32
}

type tsStatus struct {
	DwDynamicFlags uint32
	DwStaticFlags  uint32
}

// writeHR 写入 HRESULT 输出参数（常量高位允许）。
func writeHR(p uintptr, hr uintptr) {
	if p != 0 {
		*(*int32)(ptrFromUintptr(p)) = int32(uint32(hr))
	}
}

func writeInt32(p uintptr, v int32) {
	if p != 0 {
		*(*int32)(ptrFromUintptr(p)) = v
	}
}

func writeU32(p uintptr, v uint32) {
	if p != 0 {
		*(*uint32)(ptrFromUintptr(p)) = v
	}
}

func writeUintptr(p uintptr, v uintptr) {
	if p != 0 {
		*(*uintptr)(ptrFromUintptr(p)) = v
	}
}
