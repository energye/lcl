// Package windows 是 Windows 平台服务（按 OS 分，LCL 壳与未来的 Win32 壳共用）。
//
// 职责（两层模型的 Services 层）：
//   - 剪贴板（CF_UNICODETEXT）；
//   - 系统 UI 字体查询（SPI_GETNONCLIENTMETRICS）；
//   - "显示动画"偏好（SPI_GETCLIENTAREAANIMATION）；
//   - 系统版本（RtlGetVersion）；
//   - 输入法后端选择（TSF/IMM + 回退）、线程级服务池、窗口会话；
//   - 字形掩版（DirectWrite，子包 dwrite）；
//   - 帧节拍计时精度（timeBeginPeriod）。
//
// 本包是 wg 中仅有的可 import syscall/unsafe/平台 API 的地方之一
// （platform/** 内；C17 由 checkdeps 强制；全程禁 cgo）。
package windows

import (
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/textinput"
)

// Services 实现 platform.Services（Windows 平台服务集）。
type Services struct{}

// SystemUIFont 实现 platform.Services。
func (Services) SystemUIFont() string { return SystemUIFont() }

// Clipboard 实现 platform.Services。
func (Services) Clipboard() input.Clipboard { return NewClipboard() }

// ClientAreaAnimation 实现 platform.Services。
func (Services) ClientAreaAnimation() bool { return ClientAreaAnimationEnabled() }

// AtLeastWindows10 实现 platform.Services。
func (Services) AtLeastWindows10() bool { return AtLeastWindows10() }

// TextInput 实现 platform.Services。
func (Services) TextInput() textinput.Method { return NewTextInput() }

// GlyphMasks 实现 platform.Services（Windows 平台的字形掩版来源）。
func (Services) GlyphMasks() platform.GlyphMaskBackend { return newGlyphMasks() }

// RaiseTimerResolution 实现 platform.Services。
func (Services) RaiseTimerResolution() { RaiseTimerResolution() }

// 编译期接口断言。
var _ platform.Services = Services{}
