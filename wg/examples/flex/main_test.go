package main

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/scene"
)

func flexTestFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func flexTestFrame(t *testing.T, c *wg.Container) {
	t.Helper()
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestFlexDemosFollowViewportResize 锁定真窗反馈：Flex demo 的宽度语义
// 跟随窗口（官方 width:100%），调整窗口时基本布局 25% 块宽与自动换行
// 行数/高度必须重排，而不是固定宽度。
func TestFlexDemosFollowViewportResize(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 1100)
	c.MountWidget(doc.Page(meta()))
	flexTestFrame(t, c)

	block := flexTestFind(c, "flex-basic-block")
	wrap := flexTestFind(c, "flex-wrap")
	if block == nil || wrap == nil {
		t.Fatal("未找到 flex-basic-block / flex-wrap 锚点")
	}
	w1 := block.BoundsInRoot().W()
	h1 := wrap.BoundsInRoot().H()

	c.Resize(1500, 1100)
	flexTestFrame(t, c)
	w2 := flexTestFind(c, "flex-basic-block").BoundsInRoot().W()
	h2 := flexTestFind(c, "flex-wrap").BoundsInRoot().H()
	if !(w2 > w1) {
		t.Fatalf("窗口放大后块宽应随 25%% 增长：%v -> %v", w1, w2)
	}
	if !(h2 < h1) {
		t.Fatalf("窗口放大后自动换行行数应减少：高 %v -> %v", h1, h2)
	}

	c.Resize(650, 1100)
	flexTestFrame(t, c)
	w3 := flexTestFind(c, "flex-basic-block").BoundsInRoot().W()
	h3 := flexTestFind(c, "flex-wrap").BoundsInRoot().H()
	if !(w3 < w1) {
		t.Fatalf("窗口缩小后块宽应变窄：%v -> %v", w1, w3)
	}
	if !(h3 > h1) {
		t.Fatalf("窗口缩小后自动换行行数应增加：高 %v -> %v", h1, h3)
	}
}
