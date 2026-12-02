//go:build !windows

package host

import "github.com/energye/lcl/wg/textinput"

// TextInputSink 由容器实现：接收/清空平台化输入会话（迁移 A/B）。
type TextInputSink interface {
	SetTextInputSession(sess *textinput.Session)
}

// EnableTextInput 在非 Windows 平台暂为空实现（后端按平台落地）。
func (b *Binder) EnableTextInput(textinput.Method) error { return nil }

func (b *Binder) disableTextInput() {}
