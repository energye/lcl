package wg

import (
	"testing"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// hookProbe 是布局落定钩子的最小宿主：Box 高度由子节点在布局阶段决定，
// 钩子若在布局前执行读到 H=0，可据此判定执行时机。
type hookProbe struct {
	dirty  bool
	mode   int // 0=不登记 1=登记一次 2=同 owner 登记两次
	callsA int
	callsB int
	sawH   float32
}

func (p *hookProbe) Dirty() bool   { return p.dirty }
func (p *hookProbe) SetDirtyOnly() { p.dirty = true }
func (p *hookProbe) Build(ctx *ui.BuildContext) *scene.Node {
	p.dirty = false
	box := scene.Box(scene.BoxSpec{}).SetWidth(120)
	box.Add(scene.Box(scene.BoxSpec{}).SetSize2(80, 30))
	root := scene.Flex(scene.Vertical, 0)
	root.Add(box)
	switch p.mode {
	case 1:
		ctx.AfterLayout(p, func() {
			p.callsA++
			p.sawH = box.Size().H
		})
	case 2:
		ctx.AfterLayout(p, func() { p.callsA++ })
		ctx.AfterLayout(p, func() { p.callsB++ })
	}
	return root
}

// TestAfterLayoutHookRunsAfterLayoutOncePerFrame 布局落定钩子必须在布局
// 完成之后、每帧一次执行（滚动/静止帧都要跑，固定项结算依赖它）。
func TestAfterLayoutHookRunsAfterLayoutOncePerFrame(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	p := &hookProbe{mode: 1}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 1 {
		t.Fatalf("首帧钩子次数 = %d，应 1", p.callsA)
	}
	if p.sawH != 30 {
		t.Fatalf("钩子读到盒高 %v，应 30（布局落定后执行）", p.sawH)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 2 {
		t.Fatalf("第二个静止帧钩子次数 = %d，应 2（每帧执行）", p.callsA)
	}
}

// TestAfterLayoutOwnerOverwrite 同一 owner 重复登记以最后一次为准。
func TestAfterLayoutOwnerOverwrite(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	p := &hookProbe{mode: 2}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 0 || p.callsB != 1 {
		t.Fatalf("同 owner 重复登记应只执行最后一次: A=%d B=%d", p.callsA, p.callsB)
	}
}

// TestAfterLayoutDropsStaleAfterRebuild 重建后未再登记的 owner 钩子必须
// 被清掉（组件卸载/停止登记时不得继续回调旧闭包）。
func TestAfterLayoutDropsStaleAfterRebuild(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	p := &hookProbe{mode: 1}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 1 {
		t.Fatalf("首帧应 1 次: %d", p.callsA)
	}
	p.mode = 0
	p.dirty = true // 触发重建：本轮不再登记
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 1 {
		t.Fatalf("重建未登记后钩子仍执行: %d", p.callsA)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 1 {
		t.Fatalf("陈旧钩子跨帧残留: %d", p.callsA)
	}
}

// TestAfterLayoutClearedOnUnmount 卸载后钩子不得再执行。
func TestAfterLayoutClearedOnUnmount(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	p := &hookProbe{mode: 1}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	p.mode = 0
	c.MountWidget(nil)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.callsA != 1 {
		t.Fatalf("卸载后钩子仍执行: %d", p.callsA)
	}
}
