//go:build windows

package wg

import (
	"os"
	"sync"

	"github.com/energye/lcl/wg/host"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/textinput/imm"
	"github.com/energye/lcl/wg/textinput/tsf"
)

// newPlatformTextInput 选择平台输入后端。
//
// Windows 10+ 默认 TSF（Edge 同款 TSF 文档模型：真实组合串、GetTextExt
// 候选定位、启动期预激活解决首键停顿）。
// Vista / 7 / 8 / 8.1 默认 IMM32：这些系统的中文 IME 以 IMM32 为主
// （canvas_ime 同族路径），TSF 文档拿不到它们的组合，WM_IME_* 消息无人
// 摆位，候选窗只能落在 IME 默认位置（屏幕底部）。IMM32 后端按
// ImmSetCompositionWindow/ImmSetCandidateWindow 跟光标定位。
// TSF 启动或建会话失败时自动回退 IMM32；WG_TEXTINPUT=imm|tsf 可强制。
func newPlatformTextInput() textinput.Method {
	switch os.Getenv("WG_TEXTINPUT") {
	case "imm":
		return imm.New()
	case "tsf":
		return tsf.New()
	}
	if host.AtLeastWindows10() {
		return &failoverMethod{primary: tsf.New(), fallback: imm.New()}
	}
	return imm.New()
}

// failoverMethod 先走 primary（TSF），Start/Attach 失败时整体切到
// fallback（IMM32）。切换后消息、焦点、组合都归 fallback 处理。
type failoverMethod struct {
	mu       sync.Mutex
	primary  textinput.Method
	fallback textinput.Method
	// cur 是当前生效的后端；Start 前为 nil（视为 primary）。
	cur  textinput.Method
	host textinput.Host
	fbUp bool
}

func (f *failoverMethod) active() textinput.Method {
	if f.cur != nil {
		return f.cur
	}
	return f.primary
}

func (f *failoverMethod) Start(h textinput.Host) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.host = h
	if err := f.primary.Start(h); err != nil {
		f.cur = f.fallback
		if err2 := f.fallback.Start(h); err2 != nil {
			f.cur = f.primary
			return err
		}
		f.fbUp = true
		return nil
	}
	f.cur = f.primary
	return nil
}

func (f *failoverMethod) Attach(winID uintptr) (textinput.Binding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := f.active().Attach(winID)
	if err == nil || f.active() != f.primary {
		return b, err
	}
	if !f.fbUp {
		if err2 := f.fallback.Start(f.host); err2 != nil {
			return nil, err
		}
		f.fbUp = true
	}
	f.cur = f.fallback
	return f.fallback.Attach(winID)
}

func (f *failoverMethod) Prewarm() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active().Prewarm()
}

func (f *failoverMethod) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fbUp {
		f.fallback.Stop()
	}
	if f.cur == nil || f.cur == f.primary {
		f.primary.Stop()
	}
}

func (f *failoverMethod) HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool {
	f.mu.Lock()
	m := f.active()
	f.mu.Unlock()
	if h, ok := m.(textinput.MessageHandler); ok {
		return h.HandleMessage(winID, msg, wParam, lParam)
	}
	return false
}

func (f *failoverMethod) HandleMessageAfterDefault(winID uintptr, msg uint32, wParam, lParam uintptr) {
	f.mu.Lock()
	m := f.active()
	f.mu.Unlock()
	if h, ok := m.(textinput.PostMessageHandler); ok {
		h.HandleMessageAfterDefault(winID, msg, wParam, lParam)
	}
}

func (f *failoverMethod) TakeCommitChar(winID uintptr, code uint16) bool {
	f.mu.Lock()
	m := f.active()
	f.mu.Unlock()
	if s, ok := m.(textinput.CommitCharSuppressor); ok {
		return s.TakeCommitChar(winID, code)
	}
	return false
}

func (f *failoverMethod) ClearSuppressed(winID uintptr) {
	f.mu.Lock()
	m := f.active()
	f.mu.Unlock()
	if s, ok := m.(textinput.CommitCharSuppressor); ok {
		s.ClearSuppressed(winID)
	}
}

// ── 系统版本 ────────────────────────────────────────────────────────

// （版本探测在 host.AtLeastWindows10：RtlGetVersion，root 包不允许 unsafe。）
