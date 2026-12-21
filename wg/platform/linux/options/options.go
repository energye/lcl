// Package options 是 Linux 平台层的唯一环境配置入口（进程启动读取一次）。
//
// 核心路径（壳/IME 后端）不再直接 os.Getenv；行为差异集中在这里，便于
// 审计、测试注入与多窗口/多实例推理。
package options

import (
	"os"
	"strings"
)

// Options 是 Linux 平台行为配置。
type Options struct {
	// IME 是显式后端选择（WG_IME=none|ibus|fcitx）；空=自动。
	IME string
	// NoIBUS 是旧 A/B 开关（等价 WG_IME=none，仅当 IME 为空时生效）。
	NoIBUS bool
	// IMELegacy 强制 Wayland 走 D-Bus IME（禁用 text-input-v3）。
	IMELegacy bool
	// NoFreeType 禁用 FreeType 字形掩版后端（回退 nil）。
	NoFreeType bool

	// GTKIM/QTIM/XModifiers/Desktop 用于识别会话显式声明的 IME 模块。
	GTKIM      string
	QTIM       string
	XModifiers string
	Desktop    string

	// IBusAddress/IBusEngine/IBusKeyboardEngine 是 IBus 直连参数。
	IBusAddress        string
	IBusEngine         string
	IBusKeyboardEngine string

	// Display/WaylandDisplay 是后端 display 属性的回退来源。
	Display        string
	WaylandDisplay string

	// 诊断开关（集中解析，避免 init 时各自读 env）。
	TraceFcitx     bool
	TraceIBus      bool
	TraceIMESwitch bool
}

// FromEnv 从环境变量解析配置（进程入口/测试可显式调用）。
func FromEnv() Options {
	return Options{
		IME:                strings.ToLower(os.Getenv("WG_IME")),
		NoIBUS:             os.Getenv("WG_NO_IBUS") != "",
		IMELegacy:          os.Getenv("WG_IME_LEGACY") != "",
		NoFreeType:         os.Getenv("WG_NO_FREETYPE") != "",
		GTKIM:              strings.ToLower(os.Getenv("GTK_IM_MODULE")),
		QTIM:               strings.ToLower(os.Getenv("QT_IM_MODULE")),
		XModifiers:         strings.ToLower(os.Getenv("XMODIFIERS")),
		Desktop:            strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")),
		IBusAddress:        os.Getenv("IBUS_ADDRESS"),
		IBusEngine:         os.Getenv("WG_IBUS_ENGINE"),
		IBusKeyboardEngine: os.Getenv("WG_IBUS_KEYBOARD_ENGINE"),
		Display:            os.Getenv("DISPLAY"),
		WaylandDisplay:     os.Getenv("WAYLAND_DISPLAY"),
		TraceFcitx:         os.Getenv("WG_FCITX_TRACE") != "",
		TraceIBus:          os.Getenv("WG_IBUS_TRACE") != "",
		TraceIMESwitch:     os.Getenv("WG_IME_SWITCH_TRACE") != "",
	}
}

var cached = FromEnv()

// Get 返回进程启动时解析的配置（只读快照）。
func Get() Options { return cached }

// SetForTest 仅测试使用：替换进程配置快照。
func SetForTest(o Options) (restore func()) {
	old := cached
	cached = o
	return func() { cached = old }
}

// ExplicitDBusIMModule 判断 GNOME 会话是否显式声明了 D-Bus IME 模块
// （GTK_IM_MODULE/QT_IM_MODULE/XMODIFIERS）。只对 GNOME 生效：sway 等
// 会话可能继承父会话模块变量，仍应优先合成器 text-input-v3。
func (o Options) ExplicitDBusIMModule() bool {
	if !strings.Contains(o.Desktop, "gnome") {
		return false
	}
	for _, m := range []string{o.GTKIM, o.QTIM} {
		switch m {
		case "ibus", "fcitx", "fcitx5":
			return true
		}
	}
	return strings.Contains(o.XModifiers, "@im=ibus") || strings.Contains(o.XModifiers, "@im=fcitx")
}

// DisplayString 返回后端 display 属性回退值（Wayland 优先，其次 X11）。
func (o Options) DisplayString() string {
	if o.WaylandDisplay != "" {
		return "wayland:" + o.WaylandDisplay
	}
	if o.Display != "" {
		return "x11:" + o.Display
	}
	return ""
}
