// Package headless 是一等壳：无窗口、无消息循环、无 OS 调用。
//
// 它是引擎接口的试金石——全量单测/golden/§6A 都先在 headless 壳上通过，
// 再上真窗。平台服务在 Windows 上复用 platform/windows（字形掩版/计时
// 精度与真窗一致，像素基线不变）；其余平台用中性空服务。
package headless

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
)

// Window 是无窗口的 platform.Window 实现。
//
// 行为对齐旧 NewContainer(nil)：无呈现器（Presenter 返回 nil）、
// 无消息循环（PostRender 返回 false，引擎在帧线程内联合成）、
// UI 线程投递内联执行、光标/捕获/重绘全部 no-op。
type Window struct {
	services platform.Services
	app      App
}

// New 创建 headless 窗口（初始客户区 0×0，由 Container.Resize 指定）。
func New() *Window {
	return &Window{services: newServices()}
}

// ClientSize 实现 platform.Window。headless 没有平台窗口尺寸账本——
// 引擎以 wg.Container.Resize 的记录为准，这里始终返回 0。
func (*Window) ClientSize() geom.Size { return geom.Size{} }

// Scale 实现 platform.Window（headless 恒 100%）。
func (*Window) Scale() float32 { return 1 }

// Show 实现 platform.Window。
func (*Window) Show() {}

// Close 实现 platform.Window。
func (*Window) Close() {}

// Focus 实现 platform.Window。
func (*Window) Focus() {}

// SetTitle 实现 platform.Window。
func (*Window) SetTitle(string) {}

// Interactive 实现 platform.Window：headless 没有消息循环。
func (*Window) Interactive() bool { return false }

// Start 实现 platform.Window：headless 无消息接管（Container 在 Start
// 入口就用 Interactive 拦下了这条路径）。
func (*Window) Start(platform.EventSink, platform.StartHooks) error {
	return platform.ErrNoMessageLoop
}

// OnUIThread 实现 platform.Window：无独立 UI 线程，恒 true。
func (*Window) OnUIThread() bool { return true }

// InvokeSync 实现 platform.Window：无消息循环，直接内联。
func (*Window) InvokeSync(fn func()) {
	if fn != nil {
		fn()
	}
}

// Post 实现 platform.Window：无消息循环，直接内联。
func (*Window) Post(fn func()) {
	if fn != nil {
		fn()
	}
}

// PostRender 实现 platform.Window：无消息队列（引擎内联合成）。
func (*Window) PostRender() bool { return false }

// SetCursor 实现 platform.Window。
func (*Window) SetCursor(platform.Cursor) {}

// PointerPos 实现 platform.Window：没有指针输入。
func (*Window) PointerPos() (geom.Point, bool) { return geom.Point{}, false }

// SetInputScale 实现 platform.Window。
func (*Window) SetInputScale(float32) {}

// Capture 实现 platform.Window。
func (*Window) Capture(bool) {}

// Invalidate 实现 platform.Window。
func (*Window) Invalidate(geom.Rect) {}

// Presenter 实现 platform.Window：headless 无呈现路径。
func (*Window) Presenter() platform.Presenter { return nil }

// App 实现 platform.Window。
func (w *Window) App() platform.App { return &w.app }

// Services 实现 platform.Window。
func (w *Window) Services() platform.Services { return w.services }

// App 是无消息循环的应用（Run 返回 ErrNoMessageLoop）。
type App struct{}

// NewWindow 实现 platform.App：再开一个 headless 窗口（多窗单测用）。
func (*App) NewWindow(platform.Spec) (platform.Window, error) { return New(), nil }

// Run 实现 platform.App：headless 没有消息循环可进。
func (*App) Run() error { return platform.ErrNoMessageLoop }

// Quit 实现 platform.App。
func (*App) Quit() {}
