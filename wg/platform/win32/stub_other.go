//go:build !windows

// Package win32 是 Win32 原生窗口壳（纯 Go syscall，无 cgo）。
//
// 与 platform/lcl 平级：同一套 platform.Window 契约（窗口/消息循环/呈现/
// IME 复用 platform/windows 服务），呈现走持久 DIB + 脏区 BitBlt。
// 本文件是非 Windows 构建的编译占位——运行期一律返回 ErrNoBackend。
package win32

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
)

// pixelProbeStub 声明占位类型（保持签名与 Windows 构建一致）。
type pixelProbeStub struct{}

// Window 是占位窗口类型（非 Windows 不可用）。
type Window struct{}

// ClientSize 实现 platform.Window。
func (*Window) ClientSize() geom.Size { return geom.Size{} }

// Scale 实现 platform.Window。
func (*Window) Scale() float32 { return 1 }

// Show 实现 platform.Window。
func (*Window) Show() {}

// Close 实现 platform.Window。
func (*Window) Close() {}

// Focus 实现 platform.Window。
func (*Window) Focus() {}

// SetTitle 实现 platform.Window。
func (*Window) SetTitle(string) {}

// Interactive 实现 platform.Window。
func (*Window) Interactive() bool { return false }

// Start 实现 platform.Window。
func (*Window) Start(platform.EventSink, platform.StartHooks) error { return platform.ErrNoBackend }

// OnUIThread 实现 platform.Window。
func (*Window) OnUIThread() bool { return true }

// InvokeSync 实现 platform.Window。
func (*Window) InvokeSync(fn func()) {
	if fn != nil {
		fn()
	}
}

// Post 实现 platform.Window。
func (*Window) Post(fn func()) {
	if fn != nil {
		fn()
	}
}

// PostRender 实现 platform.Window。
func (*Window) PostRender() bool { return false }

// SetCursor 实现 platform.Window。
func (*Window) SetCursor(platform.Cursor) {}

// PointerPos 实现 platform.Window。
func (*Window) PointerPos() (geom.Point, bool) { return geom.Point{}, false }

// SetInputScale 实现 platform.Window。
func (*Window) SetInputScale(float32) {}

// Capture 实现 platform.Window。
func (*Window) Capture(bool) {}

// Invalidate 实现 platform.Window。
func (*Window) Invalidate(geom.Rect) {}

// Presenter 实现 platform.Window。
func (*Window) Presenter() platform.Presenter { return nil }

// App 实现 platform.Window。
func (*Window) App() platform.App { return &App{} }

// Services 实现 platform.Window。
func (*Window) Services() platform.Services { return nil }

// App 是占位应用（非 Windows 不可用）。
type App struct{}

// NewApp 返回占位应用。
func NewApp() *App { return &App{} }

// NewWindow 实现 platform.App。
func (*App) NewWindow(platform.Spec) (platform.Window, error) { return nil, platform.ErrNoBackend }

// Run 实现 platform.App。
func (*App) Run() error { return platform.ErrNoBackend }

// Quit 实现 platform.App。
func (*App) Quit() {}
