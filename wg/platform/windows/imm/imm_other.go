//go:build !windows

package imm

import (
	"errors"

	"github.com/energye/lcl/wg/textinput"
)

// ErrUnsupported 表示当前平台没有 IMM32。
var ErrUnsupported = errors.New("imm: only supported on windows")

// New 返回空实现（其他平台由对应后端接管）。
func New() textinput.Method { return stub{} }

type stub struct{}

func (stub) Start(textinput.Host) error                { return ErrUnsupported }
func (stub) Prewarm() error                            { return nil }
func (stub) Attach(uintptr) (textinput.Binding, error) { return nil, ErrUnsupported }
func (stub) Stop()                                     {}
