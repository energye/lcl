package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type tabsRelPage struct {
	ui.Base
	t *Tabs
}

func (p *tabsRelPage) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(p.t.Build(ctx))
	return box
}

// TestTabsAnimRelease 切换页签动画结束后必须释放 60Hz 动画声明（否则空转耗 CPU）。
func TestTabsAnimRelease(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 300)
	tb := NewTabs(
		Tab{Key: "a", Label: "第一页", Content: Label{Text: "A"}},
		Tab{Key: "b", Label: "第二页", Content: Label{Text: "B"}},
	)
	c.MountWidget(&tabsRelPage{t: tb})
	c.FrameOnce()
	if c.Animating() {
		t.Fatal("静止态不应声明动画")
	}

	// 点第二页签触发切换动画
	var tab2 *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "tab" {
			if b := n.BoundsInRoot(); b.Min.X > 60 {
				tab2 = n
			}
		}
		return true
	})
	if tab2 == nil {
		t.Fatal("未找到第二页签")
	}
	b := tab2.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	c.FrameOnce()
	if !c.Animating() {
		t.Fatal("切换后应声明动画")
	}

	// 等动画结束（时长 200ms + 余量），期间出帧
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		c.FrameOnce()
		time.Sleep(10 * time.Millisecond)
	}
	// 再出几帧让 AfterFunc 的 MarkDirty 落地
	for i := 0; i < 3; i++ {
		c.FrameOnce()
		time.Sleep(20 * time.Millisecond)
	}
	if c.Animating() {
		t.Fatal("动画结束后动画声明未释放（帧泵会永久 60Hz 空转耗 CPU）")
	}
}

// TestTabsIdleNoSpin 动画结束后静止态不再持续出帧（帧号不增长）。
func TestTabsIdleNoSpin(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 300)
	tb := NewTabs(
		Tab{Key: "a", Label: "第一页", Content: Label{Text: "A"}},
		Tab{Key: "b", Label: "第二页", Content: Label{Text: "B"}},
	)
	c.MountWidget(&tabsRelPage{t: tb})
	c.FrameOnce()
	var tab2 *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "tab" {
			if b := n.BoundsInRoot(); b.Min.X > 60 { tab2 = n }
		}
		return true
	})
	b := tab2.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	c.FrameOnce()
	// 等动画结束
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) { c.FrameOnce(); time.Sleep(10 * time.Millisecond) }
	for i := 0; i < 3; i++ { c.FrameOnce(); time.Sleep(20 * time.Millisecond) }
	// 记录帧号，静止一段时间后确认不再自动出帧
	f0 := c.PresentStats().Frames
	time.Sleep(200 * time.Millisecond)
	if c.Animating() {
		t.Fatal("静止态仍在动画声明")
	}
	f1 := c.PresentStats().Frames
	if f1 != f0 {
		t.Fatalf("静止态仍在出帧：%d→%d（应停止，按需渲染）", f0, f1)
	}
}
