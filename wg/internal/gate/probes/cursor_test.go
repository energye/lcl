//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// cursorProbeWidget 是手型光标命中方块（模拟按钮 HitSpec）。
type cursorProbeWidget struct{ ui.Base }

func (w *cursorProbeWidget) Build(*ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, 200, 200))})
	n.SetSize2(120, 60)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cursor-probe", Cursor: scene.CursorPointer})
	return n
}

// TestProbeCursorWiring 覆盖光标落地链路：命中手型节点 → CursorPointer；
// 离开窗口 / 丢失捕获（Cancel）必须回落 CursorDefault。
//
// 回归背景：Dispatcher 在 Leave/Cancel/空命中 Down 分支丢掉了光标变化，
// Container 也从未把 OnCursorChanged 接到 Binder.SetCursor——真窗里
// 按钮永远不出现手形光标。
func TestProbeCursorWiring(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(300, 200)
	var got []scene.Cursor
	c.Dispatcher().OnCursorChanged(func(cur scene.Cursor) { got = append(got, cur) })
	c.MountWidget(&cursorProbeWidget{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	last := func() scene.Cursor {
		if len(got) == 0 {
			return scene.CursorDefault
		}
		return got[len(got)-1]
	}
	p := geom.Pt(40, 20)
	hover := func() {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	}
	hover()
	if last() != scene.CursorPointer {
		t.Fatalf("悬停手型节点后光标 = %v，期望 CursorPointer（got=%v）", last(), got)
	}
	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Device: input.DeviceMouse, Time: time.Now()})
	if last() != scene.CursorDefault {
		t.Fatalf("指针离开窗口后光标 = %v，期望 CursorDefault（got=%v）", last(), got)
	}

	// 丢失捕获（例如宿主弹模态循环）：Cancel 后同样必须回落默认光标。
	hover()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Buttons: input.ButtonLeft, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, ClickCount: 1, Time: time.Now()})
	c.Dispatcher().Cancel(input.MousePointer, nil)
	if last() != scene.CursorDefault {
		t.Fatalf("Cancel 后光标 = %v，期望 CursorDefault（got=%v）", last(), got)
	}
}
