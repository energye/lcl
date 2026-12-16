//go:build windows

package lclhost

import (
	"testing"

	"github.com/energye/lcl/types"
	"github.com/energye/lcl/wg/platform"
)

// TestCursorOfUsesLCLConstants 锁定 Binder 光标映射的值域：LCL 的 TCursor
// 用**负数系统枚举**（crHandPoint=-21…）。曾把 Win32 的 IDC_HAND(32649)
// 直接传给 Form/Control.SetCursor——正数被当作 Screen.Cursors 自定义槽，
// 得到无效光标（实测 HCURSOR=0/回退箭头），真窗按钮永远没有手形。
func TestCursorOfUsesLCLConstants(t *testing.T) {
	cases := []struct {
		in   platform.Cursor
		want types.TCursor
	}{
		{platform.CursorDefault, types.CrDefault},
		{platform.CursorPointer, types.CrHandPoint},
		{platform.CursorText, types.CrIBeam},
		{platform.CursorCrosshair, types.CrCross},
		{platform.CursorMove, types.CrSizeAll},
		{platform.CursorResizeEW, types.CrSizeWE},
		{platform.CursorResizeNS, types.CrSizeNS},
		{platform.CursorNotAllowed, types.CrNo},
		{platform.CursorArrow, types.CrArrow},
	}
	for _, c := range cases {
		if got := cursorOf(c.in); got != c.want {
			t.Fatalf("cursorOf(%v) = %d，期望 %d", c.in, got, c.want)
		}
	}
	if cursorOf(platform.CursorPointer) >= 0 {
		t.Fatal("手形光标必须是负数 LCL 枚举（正数会被当成 Screen.Cursors 自定义槽）")
	}
}
