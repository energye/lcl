//go:build linux

// Package linux 是 Linux 平台服务（无 cgo；字形后端走 purego FreeType）。
//
// 服务与窗口壳解耦（plan 两层模型）：X11/Wayland 壳共用本包。
package linux

import (
	"os"
	"strings"
	"sync"

	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/linux/fcitx"
	"github.com/energye/lcl/wg/platform/linux/ibus"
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

// TextInput 实现 platform.Services：输入法后端选择（IBus/Fcitx5，双壳共用）。
//
// 优先级：WG_IME=ibus|fcitx|none 显式覆盖 > XMODIFIERS(@im=fcitx|ibus) >
// 活探测（fcitx5 会话总线 owner / IBus 私有总线地址文件）> fcitx（惰性：
// daemon 后启动时遇到首次交互自动建连）。WG_NO_IBUS=1 旧 A/B 开关等价
// WG_IME=none。
func (Services) TextInput() textinput.Method { return platformIM() }

// GlyphMasks 返回 FreeType 字形后端（purego；初始化失败返回 nil）。
func (Services) GlyphMasks() platform.GlyphMaskBackend { return glyphMasks() }

// RaiseTimerResolution 实现 platform.Services（Linux 无此概念）。
func (Services) RaiseTimerResolution() {}

var (
	glyphOnce sync.Once
	glyphProv platform.GlyphMaskBackend

	imOnce    sync.Once
	imBackend textinput.Method
)

// platformIM 返回进程级输入法后端（惰性创建一次）。
func platformIM() textinput.Method {
	imOnce.Do(func() {
		if os.Getenv("WG_NO_IBUS") != "" && os.Getenv("WG_IME") == "" {
			return
		}
		switch os.Getenv("WG_IME") {
		case "none":
			return
		case "ibus":
			imBackend = ibus.New()
			return
		case "fcitx", "fcitx5":
			imBackend = fcitx.New()
			return
		}
		x := os.Getenv("XMODIFIERS")
		if strings.Contains(x, "@im=fcitx") {
			imBackend = fcitx.New()
			return
		}
		if strings.Contains(x, "@im=ibus") {
			imBackend = ibus.New()
			return
		}
		if fcitx.Available() {
			imBackend = fcitx.New()
			return
		}
		if ibus.Available() {
			imBackend = ibus.New()
			return
		}
		imBackend = fcitx.New() // 惰性：daemon 后启动按热启用重建
	})
	return imBackend
}

// 编译期断言。
var _ platform.Services = Services{}
