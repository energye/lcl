//go:build windows

package win32

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/windows"
)

// ── Win32 应用：窗口类注册 + 消息循环 ───────────────────────────────
//
// DPI：进程级 PER_MONITOR_AWARE_V2（与 LCL 壳同口径的 Per-Monitor 缩放），
// 缩放因子 = GetDpiForWindow/96。
// 线程：NewApp 锁定主 goroutine 到 UI 线程（TSF/COM 线程亲和；与
// lcl.Init 的 runtime.LockOSThread 同语义）。

const className = "WgWin32Window"

var (
	classOnce sync.Once
	classErr  error
)

// NewApp 创建 Win32 应用（进程内单实例使用；同进程只跑一种壳）。
func NewApp() *App {
	runtime.LockOSThread()
	ensureDPIAwareness()
	_ = ensureClass()
	return &App{}
}

// App 实现 platform.App。
type App struct {
	mu   sync.Mutex
	main *Window
}

func (a *App) isMain(w *Window) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.main == w
}

// NewWindow 实现 platform.App：创建隐藏窗口（Show 后可见）。
func (a *App) NewWindow(spec platform.Spec) (platform.Window, error) {
	if err := ensureClass(); err != nil {
		return nil, err
	}
	if spec.Width <= 0 {
		spec.Width = 1080
	}
	if spec.Height <= 0 {
		spec.Height = 720
	}
	style := uintptr(wsOverlappedWindow)
	rc := winRect{Right: spec.Width, Bottom: spec.Height}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0)
	outerW := rc.Right - rc.Left
	outerH := rc.Bottom - rc.Top
	var sw, sh int32
	sx, _, _ := procGetSystemMetrics.Call(smCxScreen)
	sy, _, _ := procGetSystemMetrics.Call(smCyScreen)
	sw, sh = int32(sx), int32(sy)
	x := (sw - outerW) / 2
	y := (sh - outerH) / 2

	namePtr, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		return nil, err
	}
	titlePtr, err := syscall.UTF16PtrFromString(spec.Title)
	if err != nil {
		return nil, err
	}
	inst, _, _ := procGetModuleHandleW.Call(0)
	hwnd, _, errCall := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(namePtr)), uintptr(unsafe.Pointer(titlePtr)),
		style, uintptr(x), uintptr(y), uintptr(outerW), uintptr(outerH),
		0, 0, inst, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("wg/platform/win32: CreateWindowEx 失败: %v", errCall)
	}
	w := &Window{app: a, services: windows.Services{}, spec: spec, hwnd: hwnd, scale: 1}
	windowRegistry.Store(hwnd, w)
	var cr winRect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	w.client = geom.Sz(float32(cr.Right-cr.Left), float32(cr.Bottom-cr.Top))
	w.scale = dpiScale(hwnd)
	a.mu.Lock()
	if a.main == nil {
		a.main = w
	}
	a.mu.Unlock()
	return w, nil
}

// Run 实现 platform.App：进入唯一消息循环，返回即程序退出。
func (a *App) Run() error {
	var m winMsg
	for {
		r, _, errCall := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case -1:
			return fmt.Errorf("wg/platform/win32: GetMessage 失败: %v", errCall)
		case 0:
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// Quit 实现 platform.App（须在 UI 线程调用——容器经 Window.Post 投递）。
func (a *App) Quit() {
	procPostQuitMessage.Call(0)
}

// ensureDPIAwareness 设置进程 DPI 感知（Per-Monitor V2；失败忽略——
// 旧系统或已被清单设置时保持当前感知级）。
func ensureDPIAwareness() {
	if err := procSetProcDpiCtx.Find(); err == nil {
		procSetProcDpiCtx.Call(dpiAwareCtxPerMonitorV2)
	}
}

// ensureClass 注册窗口类（进程一次）。
func ensureClass() error {
	classOnce.Do(func() {
		namePtr, err := syscall.UTF16PtrFromString(className)
		if err != nil {
			classErr = err
			return
		}
		inst, _, _ := procGetModuleHandleW.Call(0)
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{
			size:     uint32(unsafe.Sizeof(wndClassEx{})),
			wndProc:  syscall.NewCallback(wndProc),
			instance: inst,
			cursor:   cursor,
			className: namePtr,
		}
		r, _, errCall := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			const errorClassAlreadyExists = 1410
			// 同类名重复注册（极端情况）不算失败。
			if errno, ok := errCall.(syscall.Errno); !ok || errno != errorClassAlreadyExists {
				classErr = fmt.Errorf("wg/platform/win32: RegisterClassEx 失败: %v", errCall)
			}
		}
	})
	return classErr
}

// dpiScale 返回窗口当前 DPI 缩放（96 DPI = 1）。
func dpiScale(hwnd uintptr) float32 {
	if err := procGetDpiForWindow.Find(); err == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi > 0 {
			return float32(dpi) / 96
		}
	}
	if err := procGetDpiForSystem.Find(); err == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi > 0 {
			return float32(dpi) / 96
		}
	}
	return 1
}

// postMessage 向窗口投递一条消息（0 = 失败/窗口已销毁）。
func postMessage(hwnd uintptr, msg uint32) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procPostMessageW.Call(hwnd, uintptr(msg), 0, 0)
	return r != 0
}
