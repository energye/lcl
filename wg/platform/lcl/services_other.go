//go:build !windows

package lclhost

import (
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/textinput"
)

// newServices 返回中性平台服务（非 Windows：LCL 壳无系统集成实现）。
func newServices() platform.Services { return neutralServices{} }

// neutralServices 是纯 Go 的平台服务空实现。
type neutralServices struct{}

func (neutralServices) SystemUIFont() string                  { return "" }
func (neutralServices) Clipboard() input.Clipboard            { return nil }
func (neutralServices) ClientAreaAnimation() bool             { return true }
func (neutralServices) AtLeastWindows10() bool                { return true }
func (neutralServices) TextInput() textinput.Method           { return nil }
func (neutralServices) GlyphMasks() platform.GlyphMaskBackend { return nil }
func (neutralServices) RaiseTimerResolution()                 {}
