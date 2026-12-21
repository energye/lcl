//go:build !linux

// Package linux 是 Linux 平台服务（仅 linux 构建可用）。
// 本文件是非 linux 编译占位。
package linux

import (
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/textinput"
)

// Services 是占位实现（非 linux 不可用）。
type Services struct{}

func (Services) SystemUIFont() string                  { return "" }
func (Services) Clipboard() input.Clipboard            { return nil }
func (Services) ClientAreaAnimation() bool             { return true }
func (Services) AtLeastWindows10() bool                { return true }
func (Services) TextInput() textinput.Method           { return nil }
func (Services) GlyphMasks() platform.GlyphMaskBackend { return nil }
func (Services) RaiseTimerResolution()                 {}

// Compose 是组合序列占位（非 linux 不可用）。
type Compose struct{}

// NewCompose 返回 nil（无组合表）。
func NewCompose() *Compose { return nil }

// Feed 占位。
func (*Compose) Feed(uint32) (int, string) { return 0, "" }

// Active 占位。
func (*Compose) Active() bool { return false }

// Reset 占位。
func (*Compose) Reset() {}

// KeysymText 占位。
func KeysymText(uint32) string { return "" }
