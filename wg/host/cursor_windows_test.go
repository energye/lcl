//go:build windows

package host

import (
	"testing"

	"github.com/energye/lcl/types"
	"github.com/energye/lcl/wg/scene"
)

// TestCursorOfUsesLCLConstants 锁定 Binder 光标映射的值域：LCL 的 TCursor
// 用**负数系统枚举**（crHandPoint=-21…）。曾把 Win32 的 IDC_HAND(32649)
// 直接传给 Form/Control.SetCursor——正数被当作 Screen.Cursors 自定义槽，
// 得到无效光标（实测 HCURSOR=0/回退箭头），真窗按钮永远没有手形。
func TestCursorOfUsesLCLConstants(t *testing.T) {
	cases := []struct {
		in   scene.Cursor
		want types.TCursor
	}{
		{scene.CursorDefault, types.CrDefault},
		{scene.CursorPointer, types.CrHandPoint},
		{scene.CursorText, types.CrIBeam},
		{scene.CursorCrosshair, types.CrCross},
		{scene.CursorMove, types.CrSizeAll},
		{scene.CursorResizeEW, types.CrSizeWE},
		{scene.CursorResizeNS, types.CrSizeNS},
		{scene.CursorNotAllowed, types.CrNo},
		{scene.CursorArrow, types.CrArrow},
	}
	for _, c := range cases {
		if got := cursorOf(c.in); got != c.want {
			t.Fatalf("cursorOf(%v) = %d，期望 %d", c.in, got, c.want)
		}
	}
	if cursorOf(scene.CursorPointer) >= 0 {
		t.Fatal("手形光标必须是负数 LCL 枚举（正数会被当成 Screen.Cursors 自定义槽）")
	}
}
