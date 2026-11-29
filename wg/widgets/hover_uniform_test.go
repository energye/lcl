package widgets

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func hashB(c *wg.Container) uint64 {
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

func moveTo(c *wg.Container, n *scene.Node) {
	b := n.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: time.Now()})
}

type hvPage struct {
	ui.Base
	w ui.Widget
}

func (p *hvPage) Build(ctx *ui.BuildContext) *scene.Node {
	b := scene.Box(scene.BoxSpec{})
	b.SetPadding(geom.InLTRB(16, 16, 16, 16))
	b.Add(p.w.Build(ctx))
	return b
}

// TestSelectOptionHover Select 选项悬停应有像素变化。
func TestSelectOptionHover(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	s := NewSelect([]string{"甲", "乙", "丙"})
	s.Selected = 0
	c.MountWidget(&hvPage{w: s})
	c.FrameOnce()
	// 点开
	var trig *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "select" {
			trig = n
			return false
		}
		return true
	})
	b := trig.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16e6)})
	c.FrameOnce()
	// 找一个非选中项（乙）
	var opt *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "select-option" {
			txt := ""
			n.Walk(func(ch *scene.Node) bool {
				if sp := ch.Text(); sp != nil {
					txt += sp.Src
				}
				return true
			})
			if txt == "乙" {
				opt = n
				return false
			}
		}
		return true
	})
	if opt == nil {
		t.Skip("选项未渲染")
	}
	before := hashB(c)
	moveTo(c, opt)
	c.FrameOnce()
	after := hashB(c)
	if before == after {
		t.Fatal("Select 选项悬停无变化（缺 hover）")
	}
}

func TestTreeRowHover(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 400)
	tr := NewTree([]TreeNode{{Key: "r", Label: "根", Children: []TreeNode{{Key: "c1", Label: "叶一"}, {Key: "c2", Label: "叶二"}}}})
	tr.Expanded = map[string]bool{"r": true}
	c.MountWidget(&hvPage{w: tr})
	c.FrameOnce()
	var leaf *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "tree-node" {
			txt := ""
			n.Walk(func(ch *scene.Node) bool {
				if sp := ch.Text(); sp != nil {
					txt += sp.Src
				}
				return true
			})
			if len(txt) >= 6 && txt[len(txt)-6:] == "叶一" {
				leaf = n
				return false
			}
		}
		return true
	})
	if leaf == nil {
		t.Fatal("未找到叶一")
	}
	before := hashB(c)
	moveTo(c, leaf)
	c.FrameOnce()
	after := hashB(c)
	if before == after {
		t.Fatal("Tree 行悬停无变化（缺 hover）")
	}
}

func TestDateCellHover(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(500, 500)
	dp := NewDatePicker()
	c.MountWidget(&hvPage{w: dp})
	c.FrameOnce()
	var trig *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "date-picker" {
			trig = n
			return false
		}
		return true
	})
	b := trig.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16e6)})
	c.FrameOnce()
	// 选一个**非选中**的日期格：选中格（今天）不叠 hover 底（antd 语义），
	// 盲取第一个格在"今天是 1 号/月末"时会命中选中格而误判"缺 hover"。
	var cell *scene.Node
	today := fmt.Sprintf("%d", time.Now().Day())
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label != "date-cell" || cell != nil {
			return cell == nil
		}
		txt := ""
		n.Walk(func(ch *scene.Node) bool {
			if sp := ch.Text(); sp != nil {
				txt += sp.Src
			}
			return true
		})
		if txt != today {
			cell = n
		}
		return cell == nil
	})
	if cell == nil {
		t.Fatal("无非选中 date-cell")
	}
	before := hashB(c)
	moveTo(c, cell)
	c.FrameOnce()
	after := hashB(c)
	if before == after {
		t.Fatal("日期格悬停无变化（缺 hover）")
	}
}
