//go:build !windows

package wg

import "github.com/energye/lcl/wg/textinput"

// newPlatformTextInput 非 Windows 暂未接入平台化后端。
func newPlatformTextInput() textinput.Method { return nil }
