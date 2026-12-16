//go:build linux

// Package linux 是 Linux 平台服务（无 cgo；字形后端走 purego FreeType）。
//
// 服务与窗口壳解耦（plan 两层模型）：X11/Wayland 壳共用本包。
package linux

import (
	"os"
	"sync"

	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/textinput"
)

// Services 实现 platform.Services（Linux）。
type Services struct{}

// SystemUIFont 返回系统 UI 字体族名（fontconfig 常见路径探测；
// 空串交给 text 回退链）。
func (Services) SystemUIFont() string {
	for _, f := range []string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/opentype/noto/NotoSerifCJK-Regular.ttc",
		"/usr/share/fonts/truetype/arphic/uming.ttc",
	} {
		if _, err := os.Stat(f); err == nil {
			switch {
			case len(f) > 0 && contains(f, "NotoSansCJK"):
				return "Noto Sans CJK SC"
			case contains(f, "NotoSerifCJK"):
				return "Noto Serif CJK SC"
			case contains(f, "uming"):
				return "AR PL UMing TW MBE"
			}
		}
	}
	return ""
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// Clipboard 返回系统剪贴板；X selections 实现随 X11 壳接线（T3）。
func (Services) Clipboard() input.Clipboard { return nil }

// ClientAreaAnimation 实现 platform.Services。
func (Services) ClientAreaAnimation() bool { return true }

// AtLeastWindows10 实现 platform.Services（非 Windows 恒 true）。
func (Services) AtLeastWindows10() bool { return true }

// TextInput 实现 platform.Services：基础键流阶段尚无 IME 后端（IBus/fcitx 后补）。
func (Services) TextInput() textinput.Method { return nil }

// GlyphMasks 返回 FreeType 字形后端（purego；初始化失败返回 nil）。
func (Services) GlyphMasks() platform.GlyphMaskBackend { return glyphMasks() }

// RaiseTimerResolution 实现 platform.Services（Linux 无此概念）。
func (Services) RaiseTimerResolution() {}

var (
	glyphOnce sync.Once
	glyphProv platform.GlyphMaskBackend
)

// 编译期断言。
var _ platform.Services = Services{}
