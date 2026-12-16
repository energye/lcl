//go:build !windows

package lclhost

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/textinput"
)

// Binder 在非 Windows 平台只提供与 Windows 同名的空实现。
//
// 为什么要有它：同一份壳代码可跨平台编译；真正的平台消息循环本就不存在
// 于 headless/CI，stub 让 LCL 壳在非 Windows 上保持"可编译、Start 报错"。
type Binder struct{}

// newBinder 创建空绑定器。
func newBinder(*Window, platform.EventSink) *Binder { return &Binder{} }

// setResizeHook 无消息循环，忽略。
func (*Binder) setResizeHook(func(w, h int)) {}

// Router 返回 nil：无窗口平台没有消息路由。
func (*Binder) Router() any { return nil }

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
func (*Binder) SetCursor(platform.Cursor) {}

// setCapture 无窗口，忽略。
func (*Binder) setCapture(bool) {}

// PointerPos 没有指针输入，始终未命中。
func (*Binder) PointerPos() (geom.Point, bool) { return geom.Point{}, false }

// setInputScale 无归一化器，忽略。
func (*Binder) setInputScale(float32) {}

// postRender 无消息队列，返回 false。
func (*Binder) postRender() bool { return false }

// EnableTextInput 在非 Windows 平台暂为空实现（后端按平台落地）。
func (*Binder) EnableTextInput(textinput.Method) error { return nil }

func (*Binder) disableTextInput() {}

// winRect 只在 Windows 呈现路径使用；stub 保持类型可编译。
type winRect struct {
	Left, Top, Right, Bottom int32
}

// wmRequestPresent 在非 Windows 无消息派发（present_other 只记账）。
const wmRequestPresent = 0x8000 + 0x21

// postMessage 无消息队列。
func postMessage(uintptr, uint32) bool { return false }

// invalidateRect 无窗口无效区。
func invalidateRect(uintptr, *winRect) {}
