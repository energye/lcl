//go:build windows

package wg

import (
	"os"

	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/textinput/imm"
)

// newPlatformTextInput 选择平台输入后端。
//
// 默认启用平台化 IMM 后端（R1c/R1d 真窗验证通过）；迁移开关
// WG_TEXTINPUT=legacy 回退到旧 IMM 平台层（IMEBridge 路径）。
func newPlatformTextInput() textinput.Method {
	if os.Getenv("WG_TEXTINPUT") == "legacy" {
		return nil
	}
	return imm.New()
}
