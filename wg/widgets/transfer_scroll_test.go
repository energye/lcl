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

type trProbePage struct {
	ui.Base
	t *Transfer
}

func (p *trProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(p.t.Build(ctx))
	return box
}

func newScrollTransfer() *Transfer {
	var items []TransferItem
	for i := 0; i < 20; i++ {
		items = append(items, TransferItem{Key: fmt.Sprintf("k%d", i), Title: fmt.Sprintf("成员%d", i)})
	}
	tr := NewTransfer(items)
	tr.ShowSearch = true
	tr.Height = 160
	return tr
}

// TestTransferScrollPersist 滚动偏移跨重建保留（点项/搜索不归位）。
func TestTransferScrollPersist(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(900, 600)
	tr := newScrollTransfer()
	c.MountWidget(&trProbePage{t: tr})
	c.FrameOnce()

	sc := tr.scrolls["左"]
	if sc == nil {
		t.Fatal("左侧 scroll 未创建")
	}
	sc.Offset = 80
	tr.MarkDirty()
	c.FrameOnce()
	if sc.Offset != 80 || sc.view.ScrollOffset() != 80 {
		t.Fatalf("重建后偏移应保留 80，got s.Offset=%.0f view=%.0f", sc.Offset, sc.view.ScrollOffset())
	}

	// 点一个列表项（触发重建），偏移应保留。
	var item *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "transfer-item" {
			item = n
			return false
		}
		return true
	})
	if item == nil {
		t.Fatal("无 transfer-item")
	}
	b := item.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	c.FrameOnce()
	if sc.Offset == 0 {
		t.Fatal("点项后滚动归位到 0（未保留偏移）")
	}
}

// TestTransferSearchType 搜索框键入：文本正确、列表过滤、无重复上屏。
func TestTransferSearchType(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(900, 600)
	tr := newScrollTransfer()
	c.MountWidget(&trProbePage{t: tr})
	c.FrameOnce()

	// 点左侧搜索框聚焦
	var si *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "transfer-search-左" {
			si = n
			return false
		}
		return true
	})
	if si == nil {
		t.Fatal("无搜索框")
	}
	b := si.BoundsInRoot()
	p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	c.FrameOnce()

	// 键入 "成员1"
	for _, ch := range []string{"成", "员", "1"} {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: ch, Time: time.Now()})
		c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Text: ch, Time: time.Now()})
		c.FrameOnce()
		time.Sleep(10 * time.Millisecond)
	}
	// 输入框编辑器文本
	got := ""
	if ed := tr.searches["左"].Editor(); ed != nil {
		got = ed.Value().Text
	}
	fmt.Printf("search text=%q stored=%q\n", got, tr.searchL)
	if got != "成员1" {
		t.Fatalf("搜索文本应为 成员1，got %q", got)
	}
}

// TestTransferSearchComposingSkipsRebuild IME 组合期不标脏重建（只提交时一次）。
func TestTransferSearchComposingSkipsRebuild(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(900, 600)
	tr := newScrollTransfer()
	c.MountWidget(&trProbePage{t: tr})
	c.FrameOnce()

	si := tr.searches["左"]
	ed := si.Editor()
	// 模拟组合：Composing 区间非空 → setSearch 应跳过 MarkDirty。
	ed.SetComposingRegion(0, 0, "cheng")
	if !si.Composing() {
		t.Fatal("应处于组合态")
	}
	tr.ClearDirty()
	tr.setSearch("左", "cheng")
	if tr.Dirty() {
		t.Fatal("组合期 setSearch 不应标脏（会触发整树重建→卡顿）")
	}
	// 提交后（组合空）应标脏。
	ed.CommitComposing()
	if si.Composing() {
		t.Fatal("提交后不应组合态")
	}
	tr.ClearDirty()
	tr.setSearch("左", "cheng")
	// setSearch 用 AfterFunc 延迟标脏，等一下
	time.Sleep(20 * time.Millisecond)
	if !tr.Dirty() {
		t.Fatal("提交后 setSearch 应标脏重建")
	}
}
