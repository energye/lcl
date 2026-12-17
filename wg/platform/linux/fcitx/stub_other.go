//go:build !linux

// Package fcitx 是 Fcitx5 输入法后端（仅 linux 构建可用）。
package fcitx

import (
	"github.com/energye/lcl/wg/textinput"
)

// Method 占位（非 linux 不可用）。
type Method struct{}

// New 在非 linux 返回空占位（textinput.Method 面可用但 Start 无效果）。
func New() *Method { return &Method{} }

func (m *Method) Start(textinput.Host) error                { return nil }
func (m *Method) Prewarm() error                            { return nil }
func (m *Method) Attach(uintptr) (textinput.Binding, error) { return nil, nil }
func (m *Method) Stop()                                     {}

var _ textinput.Method = (*Method)(nil)
