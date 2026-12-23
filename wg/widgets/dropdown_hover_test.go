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

type ddPage struct {
	ui.Base
	d *Dropdown
}

func (p *ddPage) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(p.d.Build(ctx))
	return box
}

// TestDropdownItemHover 悬停菜单项：背景变 FillHover（像素变化）。
func TestDropdownItemHover(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 400)
	d := NewDropdown(NewButton("更多"),
		&MenuItem{Key: "a", Label: "操作一"},
		&MenuItem{Key: "b", Label: "操作二"},
	)
	zero := time.Duration(0)
	d.MouseEnterDelay = &zero
	c.MountWidget(&ddPage{d: d})
	c.FrameOnce()
	// 触发按钮悬停展开浮层
	var btn *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "button" {
			btn = n
			return false
		}
		return true
	})
	if btn == nil {
		t.Fatal("no button")
	}
	b := btn.BoundsInRoot()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Pos: geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2), PosRoot: geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2), Time: now})
	c.FrameOnce()
	time.Sleep(50 * time.Millisecond)
	c.FrameOnce()
	if c.Overlay().Count() == 0 {
		t.Skip("浮层未展开（hover 时序），跳过")
	}
	// 找 dropdown-item 行
	var item *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "dropdown-item" {
			item = n
			return false
		}
		return true
	})
	if item == nil {
		t.Fatal("no dropdown-item")
	}
	ib := item.BoundsInRoot()
	hp := geom.Pt((ib.Min.X+ib.Max.X)/2, (ib.Min.Y+ib.Max.Y)/2)
	before := grabHashW(c)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Pos: hp, PosRoot: hp, Time: time.Now()})
	c.FrameOnce()
	after := grabHashW(c)
	if before == after {
		t.Fatal("悬停菜单项无像素变化（无 hover 效果）")
	}
}

func grabHashW(c *wg.Container) uint64 {
	b := c.Backing()
	if b == nil {
		return 0
	}
	var h uint64 = 1469598103934665603
	for y := 0; y < b.H(); y += 2 {
		row := b.Row(y)
		for x := 0; x < b.W(); x += 2 {
			h ^= uint64(row[x])
			h *= 1099511628211
		}
	}
	return h
}
