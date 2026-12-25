package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	frameclk "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func fbZero() *float32 {
	v := float32(0)
	return &v
}

func fbMountScroll(t *testing.T, th *theme.Data, sc *Scroll) (*wg.Container, *frameclk.ManualClock) {
	t.Helper()
	opts := wg.DefaultOptions()
	if th != nil {
		opts.Theme = th
	}
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(700, 600)
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	c.SetClock(clk)
	c.MountWidget(sc)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	return c, clk
}

func TestBackTopVisibilityThreshold(t *testing.T) {
	bt := &FloatButtonBackTop{}
	c, sc, clk := fbStage(t, theme.Light(), &multiWidget{parts: []ui.Widget{bt, &labelSpacer{h: 900}}}, 300, 200)
	node := fbFind(c, "back-top")
	if node == nil {
		t.Fatal("未找到 back-top 节点")
	}
	if bt.visible || node.VisibleInTree() {
		t.Fatal("初始 offset=0 < 400 应隐藏")
	}
	// 阈值边界：399 隐藏，400 显示（>= 语义）
	sc.Offset = 399
	sc.view.SetScrollOffset(399)
	fbFrame(t, c, clk)
	if bt.visible {
		t.Fatal("offset=399 不应显示")
	}
	sc.Offset = 400
	sc.view.SetScrollOffset(400)
	fbFrame(t, c, clk)
	if !bt.visible {
		t.Fatal("offset=400 应显示")
	}
	for i := 0; i < 16; i++ {
		fbFrame(t, c, clk)
	}
	node = fbFind(c, "back-top")
	if !node.VisibleInTree() {
		t.Fatal("fade-in 后节点应可见")
	}
	fbNear(t, "fade-in 终态 opacity", node.Opacity(), 1)
	// 回滚到 399：隐藏（fade-out 完成后节点不可见）
	sc.Offset = 399
	sc.view.SetScrollOffset(399)
	fbFrame(t, c, clk)
	if bt.visible {
		t.Fatal("回滚后应隐藏")
	}
	for i := 0; i < 16; i++ {
		fbFrame(t, c, clk)
	}
	node = fbFind(c, "back-top")
	if node.VisibleInTree() {
		t.Fatal("fade-out 完成后节点应不可见")
	}
}

func TestBackTopVisibilityHeightZeroAndClickScroll(t *testing.T) {
	clicks := 0
	bt := &FloatButtonBackTop{
		VisibilityHeight: fbZero(),
		OnClick:          func() { clicks++ },
	}
	c, sc, clk := fbStage(t, theme.Light(), &multiWidget{parts: []ui.Widget{bt, &labelSpacer{h: 900}}}, 300, 200)
	for i := 0; i < 16; i++ {
		fbFrame(t, c, clk)
	}
	if !bt.visible {
		t.Fatal("visibilityHeight=0 初始应显示")
	}
	node := fbFind(c, "back-top")
	if node == nil || !node.VisibleInTree() {
		t.Fatal("back-top 节点应可见")
	}
	fbNear(t, "初始 opacity", node.Opacity(), 1)
	// 滚到 500 后点击：450ms easeInOutCubic 回到 0，回调同步触发
	sc.Offset = 500
	sc.view.SetScrollOffset(500)
	fbFrame(t, c, clk)
	fbClick(t, c, node.BoundsInRoot().Center())
	if clicks != 1 {
		t.Fatalf("onClick = %d，期望 1", clicks)
	}
	fbFrame(t, c, clk)
	for i := 0; i < 10; i++ {
		fbFrame(t, c, clk)
	}
	if sc.Offset <= 0 || sc.Offset >= 500 {
		t.Fatalf("动画中途 offset = %.1f，应在 (0,500)", sc.Offset)
	}
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	fbNear(t, "动画结束 offset", sc.Offset, 0)
}

func TestBackTopExplicitTarget(t *testing.T) {
	inner := &Scroll{Axis: scene.Vertical, Width: 200, Height: 100, Child: &labelSpacer{h: 900}}
	inner.Offset = 300
	bt := &FloatButtonBackTop{VisibilityHeight: fbZero(), Target: inner}
	outer := &Scroll{Axis: scene.Vertical, Width: 400, Height: 300, Child: &multiWidget{parts: []ui.Widget{bt, inner}}}
	c, clk := fbMountScroll(t, theme.Light(), outer)
	for i := 0; i < 16; i++ {
		fbFrame(t, c, clk)
	}
	node := fbFind(c, "back-top")
	if node == nil {
		t.Fatal("未找到 back-top")
	}
	fbNear(t, "内层初始 offset", inner.Offset, 300)
	fbClick(t, c, node.BoundsInRoot().Center())
	for i := 0; i < 35; i++ {
		fbFrame(t, c, clk)
	}
	fbNear(t, "内层回顶 offset", inner.Offset, 0)
	fbNear(t, "外层 offset 不受影响", outer.Offset, 0)
}

func TestBackTopShowProgress(t *testing.T) {
	light := theme.Light()
	bt := &FloatButtonBackTop{VisibilityHeight: fbZero(), ShowProgress: true}
	c, sc, clk := fbStage(t, light, &multiWidget{parts: []ui.Widget{bt, &labelSpacer{h: 900}}}, 300, 200)
	for i := 0; i < 16; i++ {
		fbFrame(t, c, clk)
	}
	ring := fbFind(c, "back-top-progress")
	if ring == nil {
		t.Fatal("showProgress 应渲染进度环节点")
	}
	root := fbFind(c, "back-top").BoundsInRoot()
	// 进度 0：左右边缘 2px 环带均为轨道色 Split（#F0F0F0）。
	img0 := c.Snapshot()
	btnNear(t, "进度0 左轨", avPix(img0, int(root.Min.X)+1, int(root.Min.Y)+20), [3]int{240, 240, 240}, 12)
	btnNear(t, "进度0 右轨", avPix(img0, int(root.Max.X)-1, int(root.Min.Y)+20), [3]int{240, 240, 240}, 12)

	// 滚到 350/700 = 0.5：右半圈（12 点顺时针 180°）Primary，左边缘仍是轨道。
	sc.Offset = 350
	sc.view.SetScrollOffset(350)
	fbFrame(t, c, clk)
	if d := bt.progressP - 0.5; d > 0.01 || d < -0.01 {
		t.Fatalf("progressP = %.3f，期望 0.5", bt.progressP)
	}
	img1 := c.Snapshot()
	btnNear(t, "进度0.5 右弧", avPix(img1, int(root.Max.X)-1, int(root.Min.Y)+20), [3]int{22, 119, 255}, 16)
	btnNear(t, "进度0.5 左轨", avPix(img1, int(root.Min.X)+1, int(root.Min.Y)+20), [3]int{240, 240, 240}, 12)

	// 滚到底 700/700 = 1：整圈 Primary。
	sc.Offset = 700
	sc.view.SetScrollOffset(700)
	fbFrame(t, c, clk)
	if d := bt.progressP - 1; d > 0.001 || d < -0.001 {
		t.Fatalf("progressP = %.3f，期望 1", bt.progressP)
	}
	img2 := c.Snapshot()
	btnNear(t, "进度1 左弧", avPix(img2, int(root.Min.X)+1, int(root.Min.Y)+20), [3]int{22, 119, 255}, 16)
	btnNear(t, "进度1 右弧", avPix(img2, int(root.Max.X)-1, int(root.Min.Y)+20), [3]int{22, 119, 255}, 16)

	// square 进度环（圆角环 + 楔形裁剪）：0.5 右弧 Primary、左轨 Split。
	btSq := &FloatButtonBackTop{VisibilityHeight: fbZero(), ShowProgress: true, Shape: FloatShapeSquare}
	c2, sc2, clk2 := fbStage(t, light, &multiWidget{parts: []ui.Widget{btSq, &labelSpacer{h: 900}}}, 300, 200)
	for i := 0; i < 16; i++ {
		fbFrame(t, c2, clk2)
	}
	root2 := fbFind(c2, "back-top").BoundsInRoot()
	sc2.Offset = 350
	sc2.view.SetScrollOffset(350)
	fbFrame(t, c2, clk2)
	imgSq := c2.Snapshot()
	btnNear(t, "方进度0.5 右弧", avPix(imgSq, int(root2.Max.X)-1, int(root2.Min.Y)+20), [3]int{22, 119, 255}, 16)
	btnNear(t, "方进度0.5 左轨", avPix(imgSq, int(root2.Min.X)+1, int(root2.Min.Y)+20), [3]int{240, 240, 240}, 12)
}

func TestBackTopInGroup(t *testing.T) {
	zero := float32(0)
	bt := &FloatButtonBackTop{VisibilityHeight: &zero}
	g := &FloatButtonGroup{Shape: FloatShapeSquare, Children: []ui.Widget{
		&FloatButton{Icon: "plus"},
		bt,
	}}
	c, _, _ := fbStage(t, theme.Light(), g, 400, 300)
	node := fbFind(c, "back-top")
	if node == nil {
		t.Fatal("组内 BackTop 未渲染")
	}
	fbNear(t, "组内 BackTop 高", node.BoundsInRoot().H(), 40)
	body := node.Children()[0]
	fbNear(t, "组内 BackTop body 宽", body.Size().W, 32)
	fbNear(t, "组内 BackTop body 高", body.Size().H, 32)
	if len(fbAll(c, "float-button")) != 1 {
		t.Fatalf("普通子项数 = %d", len(fbAll(c, "float-button")))
	}
}
