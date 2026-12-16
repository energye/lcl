//go:build windows

package windows

import (
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/energye/lcl/wg/input"
)

// Windows 系统剪贴板（纯文本，CF_UNICODETEXT）。
//
// 放在 host（L0 系统服务）而不是 input：input 契约层不得触达平台 API；
// Container 在真实窗启动时把本实现注入 input.SetClipboard。
const cfUnicodeText = 13

var (
	clipUser32   = syscall.NewLazyDLL("user32.dll")
	clipKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procOpenClipboard              = clipUser32.NewProc("OpenClipboard")
	procCloseClipboard             = clipUser32.NewProc("CloseClipboard")
	procEmptyClipboard             = clipUser32.NewProc("EmptyClipboard")
	procGetClipboardData           = clipUser32.NewProc("GetClipboardData")
	procSetClipboardData           = clipUser32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = clipUser32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc                = clipKernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = clipKernel32.NewProc("GlobalLock")
	procGlobalUnlock               = clipKernel32.NewProc("GlobalUnlock")
	procGlobalFree                 = clipKernel32.NewProc("GlobalFree")
)

// ptrFromUintptr 把 Win32 返回的整数指针转回指针（vet 安全的惯例写法）。
func ptrFromUintptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// Clipboard 实现 input.Clipboard。
type Clipboard struct{}

// NewClipboard 返回可注入的系统剪贴板（真实窗启动时由 Container 接入）。
func NewClipboard() input.Clipboard { return Clipboard{} }

// openClipboard 带重试：剪贴板可能被其它进程短暂占用。
func openClipboard() bool {
	for i := 0; i < 5; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return false
}

// ReadText 实现 input.Clipboard。
func (Clipboard) ReadText() (string, bool) {
	if r, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText); r == 0 {
		return "", false
	}
	if !openClipboard() {
		return "", false
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", false
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", false
	}
	defer procGlobalUnlock.Call(h)
	// HGLOBAL 内容为 NUL 结尾 UTF-16；上限防护 16M 码元。
	for n := uintptr(0); n < 1<<24; n++ {
		if *(*uint16)(unsafe.Add(ptrFromUintptr(p), n*2)) == 0 {
			units := unsafe.Slice((*uint16)(ptrFromUintptr(p)), n)
			return string(utf16.Decode(units)), n > 0
		}
	}
	return "", false
}

// WriteText 实现 input.Clipboard（空文本清空剪贴板）。
func (Clipboard) WriteText(s string) {
	units := utf16.Encode([]rune(s))
	if !openClipboard() {
		return
	}
	defer procCloseClipboard.Call()
	if len(units) == 0 {
		procEmptyClipboard.Call()
		return
	}
	h, _, _ := procGlobalAlloc.Call(0x0042, uintptr((len(units)+1)*2)) // GMEM_MOVEABLE|GMEM_ZEROINIT
	if h == 0 {
		return
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return
	}
	dst := unsafe.Slice((*uint16)(ptrFromUintptr(p)), len(units)+1)
	copy(dst, units)
	dst[len(units)] = 0
	procGlobalUnlock.Call(h)
	procEmptyClipboard.Call()
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		procGlobalFree.Call(h) // 成功后内存所有权归系统，不得再释放
	}
}
