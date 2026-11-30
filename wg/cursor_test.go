package wg

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// cursorProbeWidget 是一个带手型光标的可命中方块（模拟按钮的 HitSpec）。
type cursorProbeWidget struct{ ui.Base }

func (w *cursorProbeWidget) Build(*ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, 200, 200))})
	n.SetSize2(120, 60)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cursor-probe", Cursor: scene.CursorPointer})
	return n
}

// TestCursorAppliedToWindow 验证分发器算出的光标经 Container 钩子落到
// 平台窗口：命中手型节点 → CursorPointer；离开 → CursorDefault。
//
// 这是"按钮没有手形光标"的回归：此前 OnCursorChanged 只存 lastCursor，
// 从未接 Binder.SetCursor，所有真窗都停留在系统箭头。
func TestCursorAppliedToWindow(t *testing.T) {
	c := newWidgetContainer(t)
	defer c.Close()
	var got []scene.Cursor
	apply := func(cur scene.Cursor) { got = append(got, cur) }
	c.cursorApply.Store(&apply)
	c.MountWidget(&cursorProbeWidget{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	p := geom.Pt(30, 20)
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: p, PosRoot: p, Time: time.Now(),
	})
	if len(got) == 0 || got[len(got)-1] != scene.CursorPointer {
		t.Fatalf("悬停手型节点后窗口光标 = %v，期望 CursorPointer（got=%v）", got, got)
	}

	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Device: input.DeviceMouse, Time: time.Now()})
	if len(got) == 0 || got[len(got)-1] != scene.CursorDefault {
		t.Fatalf("指针离开后窗口光标 = %v，期望 CursorDefault", got)
	}
}
