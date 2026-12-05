//go:build !windows

package host

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

// Binder 在非 Windows 平台只提供与 Windows 同名的空实现。
//
// 为什么要有它：Container 在 Run/RunManual 里统一安装 Binder，若平台
// 差异散到容器代码里就会出现 build tag 的分支污染。真正的平台消息
// 循环本来就不存在于 headless/CI，stub 让同一份容器代码可跨平台编译。
type Binder struct{}

// NewBinder 创建空绑定器。
func NewBinder(*Host, EventSink) *Binder { return &Binder{} }

// Router 返回 nil：无窗口平台没有消息路由。
func (*Binder) Router() *Router { return nil }

// Normalizer 返回 nil。
func (*Binder) Normalizer() *Normalizer { return nil }

// Install 在无窗口平台无可安装对象。
func (*Binder) Install() error { return ErrNoForm }

// Uninstall 空操作。
func (*Binder) Uninstall() {}

// SetPresenter 无平台呈现器，忽略。
func (*Binder) SetPresenter(*Presenter) {}

// SetRender 无消息循环，忽略。
func (*Binder) SetRender(func()) {}

// OnUIThread 无窗口平台没有 UI 线程概念，恒 true。
func (*Binder) OnUIThread() bool { return true }

// InvokeSync 无消息循环，直接内联执行。
func (*Binder) InvokeSync(fn func()) {
	if fn != nil {
		fn()
	}
}

// InvokeAsync 无消息循环/无独立 UI 线程，与 InvokeSync 一致内联执行。
func (*Binder) InvokeAsync(fn func()) {
	if fn != nil {
		fn()
	}
}

// SetCursor 无窗口，忽略。
func (*Binder) SetCursor(scene.Cursor) {}

// PointerPos 没有指针输入，始终未命中。
func (*Binder) PointerPos() (geom.Point, bool) { return geom.Point{}, false }

// PostPresent 无消息队列，忽略。
func PostPresent(uintptr) {}

// PostRender 无消息队列，返回 false。
func PostRender(uintptr) bool { return false }
