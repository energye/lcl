package options

import "testing"

func TestFromEnvIMESemantics(t *testing.T) {
	t.Setenv("WG_IME", "fcitx")
	t.Setenv("WG_NO_IBUS", "1")
	t.Setenv("WG_IME_LEGACY", "1")
	t.Setenv("GTK_IM_MODULE", "ibus")
	t.Setenv("XMODIFIERS", "@im=fcitx")
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", ":0")

	o := FromEnv()
	if o.IME != "fcitx" || !o.NoIBUS || !o.IMELegacy {
		t.Fatalf("IME 配置解析错误: %+v", o)
	}
	if o.DisplayString() != "wayland:wayland-0" {
		t.Fatalf("display 回退应为 wayland: %q", o.DisplayString())
	}
	if !o.ExplicitDBusIMModule() {
		t.Fatal("GNOME + GTK_IM_MODULE=ibus 应判定显式 D-Bus 模块")
	}
}

func TestExplicitDBusIMModuleScopes(t *testing.T) {
	o := Options{Desktop: "sway", GTKIM: "ibus", XModifiers: "@im=fcitx"}
	if o.ExplicitDBusIMModule() {
		t.Fatal("非 GNOME 不应因继承模块变量而禁用 text-input-v3")
	}
	o = Options{Desktop: "ubuntu:gnome", QTIM: "fcitx5"}
	if !o.ExplicitDBusIMModule() {
		t.Fatal("GNOME + QT_IM_MODULE=fcitx5 应判定显式模块")
	}
	o = Options{Desktop: "gnome", XModifiers: "@im=ibus"}
	if !o.ExplicitDBusIMModule() {
		t.Fatal("GNOME + XMODIFIERS=@im=ibus 应判定显式模块")
	}
}
