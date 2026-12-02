//go:build windows

package wg

import (
	"os"

	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/textinput/imm"
	"github.com/energye/lcl/wg/textinput/tsf"
)

// newPlatformTextInput 选择平台输入后端。
//
// 默认 TSF（R2 真窗验证：首键→组合 4–5ms、GetTextExt 候选定位数值正确）；
// WG_TEXTINPUT=imm 回退到 IMM32 后端；WG_TEXTINPUT=legacy 回退旧 IMEBridge。
func newPlatformTextInput() textinput.Method {
	switch os.Getenv("WG_TEXTINPUT") {
	case "legacy":
		return nil
	case "imm":
		return imm.New()
	default:
		return tsf.New()
	}
}
