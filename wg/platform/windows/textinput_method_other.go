//go:build !windows

package windows

import "github.com/energye/lcl/wg/textinput"

// NewTextInput 非 Windows 暂未接入平台化后端。
func NewTextInput() textinput.Method { return nil }
