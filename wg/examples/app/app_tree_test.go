package main

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
)

// TestAppGoodsTreeChildClick 验证商品库分类树子节点（叶子）可点击选中。
func TestAppGoodsTreeChildClick(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1400, 900)
	a := &appRoot{}
	a.page = "goods"
	c.MountWidget(a)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	// 找 "鼠标" 叶子行（文本匹配）
	var mouse *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label != "tree-node" {
			return true
		}
		txt := ""
		n.Walk(func(ch *scene.Node) bool {
			if s := ch.Text(); s != nil {
				txt += s.Src
			}
			return true
		})
		if len(txt) >= 2 && txt[len(txt)-6:] == "鼠标" {
			mouse = n
			return false
		}
		return true
	})
	if mouse == nil {
		var all []string
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "tree-node" {
				txt := ""
				n.Walk(func(ch *scene.Node) bool {
					if s := ch.Text(); s != nil {
						txt += s.Src
					}
					return true
				})
				all = append(all, txt)
			}
			return true
		})
		t.Fatalf("未找到 鼠标 叶子节点；现有 tree-node 文本=%v", all)
	}
	before := a.goodsTree.Selected
	b := mouse.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	c.FrameOnce()
	if a.goodsTree.Selected == before {
		t.Fatalf("点击 鼠标 叶子后 Selected 未变化（仍 %q）", before)
	}
	t.Logf("Selected: %q -> %q", before, a.goodsTree.Selected)
}
