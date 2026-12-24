//go:build windows

package win32

import "syscall"

// ── Win32 syscall 声明（纯 Go，无 cgo） ────────────────────────────
//
// 与 platform/lcl 的 LCL 壳同构：窗口/消息/捕获/光标与 DIB 呈现全部走
// user32/gdi32 直调。结构体布局按 amd64 ABI（字段顺序与 wingdi.h/winuser.h
// 一致）；非 Windows 构建见 stub_other.go。

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procShowWindow         = user32.NewProc("ShowWindow")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procPostQuitMessage    = user32.NewProc("PostQuitMessage")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procGetClientRect      = user32.NewProc("GetClientRect")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procAdjustWindowRectEx = user32.NewProc("AdjustWindowRectEx")
	procSetWindowLongPtrW  = user32.NewProc("SetWindowLongPtrW")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procGetUpdateRect      = user32.NewProc("GetUpdateRect")
	procBeginPaint         = user32.NewProc("BeginPaint")
	procEndPaint           = user32.NewProc("EndPaint")
	procInvalidateRect     = user32.NewProc("InvalidateRect")
	procValidateRect       = user32.NewProc("ValidateRect")
	procUpdateWindow       = user32.NewProc("UpdateWindow")
	procSetCapture         = user32.NewProc("SetCapture")
	procReleaseCapture     = user32.NewProc("ReleaseCapture")
	procTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	procGetKeyState        = user32.NewProc("GetKeyState")
	procGetMessageTime     = user32.NewProc("GetMessageTime")
	procScreenToClient     = user32.NewProc("ScreenToClient")
	procClientToScreen     = user32.NewProc("ClientToScreen")
	procSetCursor          = user32.NewProc("SetCursor")
	procLoadCursorW        = user32.NewProc("LoadCursorW")
	procSetForegroundWin   = user32.NewProc("SetForegroundWindow")
	procSetFocus           = user32.NewProc("SetFocus")
	procSetWindowTextW     = user32.NewProc("SetWindowTextW")
	procSetWindowPos       = user32.NewProc("SetWindowPos")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procSetProcDpiCtx      = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	// FillRect 在 user32.dll（winuser.h），不在 gdi32.dll。
	procFillRect = user32.NewProc("FillRect")

	procGetPixel           = gdi32.NewProc("GetPixel")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procBitBlt             = gdi32.NewProc("BitBlt")
	procStretchBlt         = gdi32.NewProc("StretchBlt")
	procSetStretchBltMode  = gdi32.NewProc("SetStretchBltMode")
	procCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	procGdiFlush           = gdi32.NewProc("GdiFlush")

	procGetModuleHandleW = kernel.NewProc("GetModuleHandleW")
	procGetCurrentThread = kernel.NewProc("GetCurrentThreadId")
)

// CurrentThreadID 返回当前 OS 线程 ID（UI 线程判定用）。
func CurrentThreadID() uintptr {
	id, _, _ := procGetCurrentThread.Call()
	return id
}

// 窗口样式/位置常量。
const (
	wsOverlappedWindow = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	swShow             = 5          // SW_SHOW
	swShowMaximized    = 3          // SW_SHOWMAXIMIZED
	htClient           = 1          // HTCLIENT
	gwlpUserData       = -21        // GWLP_USERDATA

	swpNoZOrder    = 0x0004
	swpNoActivate  = 0x0010
	smCxScreen     = 0
	smCyScreen     = 1
	dpiAwareCtxPerMonitorV2 = uintptr(0xFFFFFFFFFFFFFFFC) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2（-4）
)

// 私有消息（WM_APP 区间；与 platform/lcl 壳同值同语义）。
const (
	wmRequestPresent = 0x8000 + 0x21
	wmRequestRender  = 0x8000 + 0x23
	wmRequestInvoke  = 0x8000 + 0x25
)

// 光标系统枚举（IDC_*）。
const (
	idcArrow  = 32512
	idcIBeam  = 32513
	idcCross  = 32515
	idcSizeWE = 32644
	idcSizeNS = 32645
	idcSizeAll = 32646
	idcNo     = 32648
	idcHand   = 32649
)

// wndClassEx 是 WNDCLASSEXW（amd64 布局，80 字节）。
type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

// winRect 是 RECT。
type winRect struct {
	Left, Top, Right, Bottom int32
}

// winMsg 是 MSG（amd64 布局，48 字节，含 lPrivate）。
type winMsg struct {
	hwnd     uintptr
	message  uint32
	_        uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       struct{ X, Y int32 }
	lPrivate uint32
	_        uint32
}

// paintStruct 是 PAINTSTRUCT（amd64 布局，72 字节）。
type paintStruct struct {
	hdc         uintptr
	fErase      int32
	_           int32
	rcPaint     winRect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

// trackMouseEvent 是 TRACKMOUSEEVENT。
type trackMouseEvent struct {
	size      uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

const tmeLeave = 0x00000002

// bitmapInfoHeader 是 BITMAPINFOHEADER。
type bitmapInfoHeader struct {
	Size, Width, Height int32
	Planes, BitCount    uint16
	Compression         uint32
	SizeImage           uint32
	XPelsPerMeter       int32
	YPelsPerMeter       int32
	ClrUsed             uint32
	ClrImportant        uint32
}

// GDI 常量：SRCCOPY 位块传输；COLORONCOLOR 拉伸模式（LCL CopyRect 同款）。
const (
	bitbltSrcCopy  = 0x00CC0020
	stretchColorOn = 3
)
