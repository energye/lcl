package host

import (
	"github.com/energye/lcl/wg/textinput"
)

// TextInputSink 由容器实现：接收/清空平台化输入会话（迁移 A/B）。
type TextInputSink interface {
	SetTextInputSession(sess *textinput.Session)
}

// EnableTextInput 启用平台化输入服务，并关闭旧的 IMM 平台层。
//
// 迁移期开关：容器按 WG_TEXTINPUT 选择是否调用；旧 IMEBridge 保留供
// 回退与合成诊断（formtest）。
func (b *Binder) EnableTextInput(m textinput.Method) error {
	if m == nil || b.hwnd == 0 {
		return nil
	}
	svc := textinput.NewService(binderTIHost{b: b}, m)
	if err := svc.Start(); err != nil {
		return err
	}
	sess, err := svc.Attach(b.hwnd)
	if err != nil {
		svc.Shutdown()
		return err
	}
	b.tiSvc, b.tiSess = svc, sess
	b.router.SetIME(nil, nil)
	if s, ok := b.sink.(TextInputSink); ok {
		s.SetTextInputSession(sess)
	}
	return nil
}

// disableTextInput 注销平台化输入服务（Uninstall 时调用）。
func (b *Binder) disableTextInput() {
	if b.tiSvc == nil {
		return
	}
	b.tiSvc.Shutdown()
	b.tiSvc, b.tiSess = nil, nil
	if s, ok := b.sink.(TextInputSink); ok {
		s.SetTextInputSession(nil)
	}
}

// binderTIHost 把 Binder 接到 textinput.Host。
type binderTIHost struct{ b *Binder }

func (h binderTIHost) Scale(uintptr) float32 {
	if h.b.host == nil {
		return 1
	}
	return h.b.host.Scale()
}

// RequestFrame 无需额外帧：Client 编辑会经 OnChanged 置脏并请求帧。
func (h binderTIHost) RequestFrame() {}
