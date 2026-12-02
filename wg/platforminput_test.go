package wg

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// TestIgnorePlatformInputBlocksAllSources 锁定审计隔离语义：
// 开启后平台指针/滚轮/键盘/IME 全部丢弃，合成输入（PushEvent）不受影响。
func TestIgnorePlatformInputBlocksAllSources(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.SetIgnorePlatformInput(true)

	p := geom.Pt(10, 10)
	events := []input.Event{
		&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()},
		&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Device: input.DeviceMouse, Time: time.Now()},
		&input.WheelEvent{Pos: p, Delta: geom.Pt(0, -120), Time: time.Now()},
		&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeSpace, Time: time.Now()},
		&input.IMEEvent{Kind: input.IMEComposition, Text: "x", Time: time.Now()},
	}
	for _, ev := range events {
		if c.PushPlatformEvent(ev) {
			t.Fatalf("%T 未被审计隔离屏蔽", ev)
		}
	}
	if got := c.PlatformInputDropped(); got != uint64(len(events)) {
		t.Fatalf("被屏蔽计数 %d，期望 %d", got, len(events))
	}
	// 合成事件（PushEvent）不受隔离，也不计入丢弃统计。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeSpace, Time: time.Now()})
	if c.PushPlatformEvent(nil) {
		t.Fatal("nil 事件不应被处理")
	}
	if got := c.PlatformInputDropped(); got != uint64(len(events)) {
		t.Fatalf("合成/ nil 事件不应计数：%d", got)
	}
}
