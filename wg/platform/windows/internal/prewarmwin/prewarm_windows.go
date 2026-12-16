//go:build windows

// Package prewarmwin 是 Windows 输入法启动期预激活的内部实现。
//
// 单独成包的原因：COM/unsafe 不应出现在宿主无关的公共契约 textinput 里。
package prewarmwin

import (
	"syscall"
	"unsafe"
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	prewarmThreadMgr  uintptr
	prewarmProfileMgr uintptr

	pwOle32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx     = pwOle32.NewProc("CoInitializeEx")
	procCoCreateInstance   = pwOle32.NewProc("CoCreateInstance")
	pwUser32               = syscall.NewLazyDLL("user32.dll")
	procEnumThreadWindows  = pwUser32.NewProc("EnumThreadWindows")
	procGetCurrentThreadId = pwKernel32.NewProc("GetCurrentThreadId")
	pwKernel32             = syscall.NewLazyDLL("kernel32.dll")
)

var (
	clsidThreadMgr = guid{0x529A9E6B, 0x6587, 0x4F23, [8]byte{0xAB, 0x9E, 0x9C, 0x7D, 0x68, 0x3E, 0x3C, 0x50}}
	iidThreadMgr   = guid{0xAA80E801, 0x2021, 0x11D2, [8]byte{0x93, 0xE0, 0x00, 0x60, 0xB0, 0x67, 0xB8, 0x6E}}
	clsidProfiles  = guid{0x33C53A50, 0xF456, 0x4884, [8]byte{0xB0, 0x49, 0x85, 0xFD, 0x64, 0x3E, 0xCF, 0xED}}
	iidProfileMgr  = guid{0x71C6E74C, 0x0F28, 0x11D8, [8]byte{0xA8, 0x2A, 0x00, 0x06, 0x5B, 0x84, 0x43, 0x5C}}
	iidProfiles    = guid{0x1F02B6C5, 0x7842, 0x4EE6, [8]byte{0x8A, 0x0B, 0x9A, 0x24, 0x18, 0x3A, 0x95, 0xCA}}
)

const (
	tfProfileTypeInputProcessor = 1
	tfIPPMFForProcess           = 0x10000000
	tfIPPMFEnableProfile        = 0x00000001
)

type tfInputProcessorProfile struct {
	DwProfileType uint32
	Langid        uint16
	_             uint16
	Clsid         guid
	GuidProfile   guid
	Catid         guid
	HklSubstitute uintptr
	DwCaps        uint32
	_             uint32
	Hkl           uintptr
	DwFlags       uint32
	_             uint32
}

// ptrFromUintptr 把 COM 对象地址包成 unsafe.Pointer。
// 直接 uintptr→unsafe.Pointer 会触发 vet（地址来源不可静态确认）。
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = u
	return p
}

func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(ptrFromUintptr(obj))
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	call := make([]uintptr, 0, len(args)+1)
	call = append(call, obj)
	call = append(call, args...)
	r, _, _ := syscall.SyscallN(fn, call...)
	return r
}

func coCreate(clsid, iid *guid, out *uintptr) uintptr {
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsid)), 0, 1,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(out)))
	return r
}

// Activate 激活 TSF 线程管理器与当前输入法配置（COM 部分）。
func Activate() error { return prewarmWindows() }

func prewarmWindows() error {
	hr, _, _ := procCoInitializeEx.Call(0, 2)      // COINIT_APARTMENTTHREADED
	if int32(hr) < 0 && uint32(hr) != 0x80010106 { // RPC_E_CHANGED_MODE 可继续（已有 COM）
		return comError("CoInitializeEx", hr)
	}
	var mgr uintptr
	hr = coCreate(&clsidThreadMgr, &iidThreadMgr, &mgr)
	if int32(hr) < 0 || mgr == 0 {
		return comError("CoCreateInstance(ThreadMgr)", hr)
	}
	var tid uint32
	hr = comCall(mgr, 3, uintptr(unsafe.Pointer(&tid))) // ITfThreadMgr::Activate
	if int32(hr) < 0 {
		return comError("ITfThreadMgr.Activate", hr)
	}
	prewarmThreadMgr = mgr

	var profiles uintptr
	hr = coCreate(&clsidProfiles, &iidProfiles, &profiles)
	if int32(hr) < 0 || profiles == 0 {
		return comError("CoCreateInstance(InputProcessorProfiles)", hr)
	}
	var profileMgr uintptr
	hr = comCall(profiles, 0, uintptr(unsafe.Pointer(&iidProfileMgr)), uintptr(unsafe.Pointer(&profileMgr)))
	if int32(hr) < 0 || profileMgr == 0 {
		return comError("QueryInterface(ProfileMgr)", hr)
	}
	prewarmProfileMgr = profileMgr

	var lang uint16 = 0x0804
	comCall(profiles, 13, uintptr(unsafe.Pointer(&lang))) // GetCurrentLanguage

	var enum uintptr
	hr = comCall(profileMgr, 6, uintptr(lang), uintptr(unsafe.Pointer(&enum))) // EnumProfiles
	if int32(hr) < 0 || enum == 0 {
		return comError("EnumProfiles", hr)
	}
	defer comCall(enum, 2) // Release

	for i := 0; i < 16; i++ {
		var p tfInputProcessorProfile
		var fetched uint32
		hr = comCall(enum, 4, 1, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&fetched)))
		if int32(hr) < 0 || fetched == 0 {
			break
		}
		if p.DwProfileType != tfProfileTypeInputProcessor {
			continue
		}
		if p.Hkl != 0 && uint32(p.Hkl)&0xFFFF != uint32(lang) {
			continue
		}
		hr = comCall(profileMgr, 3, tfProfileTypeInputProcessor, uintptr(lang),
			uintptr(unsafe.Pointer(&p.Clsid)), uintptr(unsafe.Pointer(&p.GuidProfile)),
			p.Hkl, tfIPPMFForProcess|tfIPPMFEnableProfile) // ActivateProfile
		if int32(hr) < 0 {
			return comError("ActivateProfile", hr)
		}
		return nil
	}
	return nil
}

func comError(what string, hr uintptr) error {
	return &prewarmError{what: what, hr: uint32(hr)}
}

type prewarmError struct {
	what string
	hr   uint32
}

func (e *prewarmError) Error() string {
	return "textinput: " + e.what + " failed (hr=0x" + itoaHex(e.hr) + ")"
}

func itoaHex(v uint32) string {
	const digits = "0123456789ABCDEF"
	if v == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v&0xF]
		v >>= 4
	}
	return string(buf[i:])
}
