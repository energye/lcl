//go:build linux

package wayland

import "testing"

func TestExplicitIMModule(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	t.Setenv("GTK_IM_MODULE", "ibus")
	t.Setenv("QT_IM_MODULE", "")
	t.Setenv("XMODIFIERS", "")
	if !explicitIMModule() {
		t.Fatalf("GNOME + GTK_IM_MODULE=ibus 应走 D-Bus")
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "sway")
	if explicitIMModule() {
		t.Fatalf("sway 不应被继承的 GTK_IM_MODULE 改写（text-input-v3 优先）")
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	t.Setenv("GTK_IM_MODULE", "")
	t.Setenv("XMODIFIERS", "@im=fcitx")
	if !explicitIMModule() {
		t.Fatalf("GNOME + XMODIFIERS=@im=fcitx 应走 D-Bus")
	}
}
