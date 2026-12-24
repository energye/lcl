package wg

import (
	"testing"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/widgets"
)

func TestTableCellLongTextSingleLineEllipsis(t *testing.T) {
	longLeft := "左侧冻结列非常长的说明文字必须在固定行高单元格内单行省略显示不能换行溢出单元格"
	longMid := "中间普通列非常长的说明文字必须在固定行高单元格内单行省略显示不能换行溢出单元格"
	longRight := "右侧冻结列非常长的说明文字必须在固定行高单元格内单行省略显示不能换行溢出单元格"
	cols := []widgets.TableColumn{
		{Title: "左", Mode: widgets.ColumnFixed, Width: 100, Fixed: "left"},
		{Title: "中", Mode: widgets.ColumnFixed, Width: 120},
		{Title: "右", Mode: widgets.ColumnFixed, Width: 100, Fixed: "right"},
	}
	tbl := widgets.NewTable(cols, [][]any{{longLeft, longMid, longRight}})
	// 总列宽 320 > 视口 280 触发横向滚动，同时渲染左右冻结列副本。
	tbl.Width = 280
	tbl.RowHeight = 30
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(480, 200)
	c.MountWidget(tbl)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	c.Walk(func(n *scene.Node) bool {
		if n.Kind() != scene.KindText {
			return true
		}
		sp := n.Text()
		if sp == nil {
			return true
		}
		isLong := sp.Src == longLeft || sp.Src == longMid || sp.Src == longRight
		if !isLong {
			return true
		}
		seen[sp.Src]++
		if sp.MaxLines != 1 || sp.Ellipsis != "…" {
			t.Fatalf("单元格文本缺少单行省略约束: maxLines=%d ellipsis=%q src=%q",
				sp.MaxLines, sp.Ellipsis, sp.Src)
		}
		if sp.Layout == nil || len(sp.Layout.Lines) != 1 || !sp.Layout.Truncated {
			lines := -1
			if sp.Layout != nil {
				lines = len(sp.Layout.Lines)
			}
			t.Fatalf("长文本应单行截断: lines=%d truncated=%v src=%q",
				lines, sp.Layout != nil && sp.Layout.Truncated, sp.Src)
		}
		b := n.BoundsInRoot()
		if b.W() > 120 || b.H() > 30 {
			t.Fatalf("单元格文本溢出: bounds=%v src=%q", b, sp.Src)
		}
		if b.Max.X > 400 || b.Min.X < 0 {
			t.Fatalf("单元格文本横向越界: bounds=%v src=%q", b, sp.Src)
		}
		return true
	})
	for _, src := range []string{longLeft, longMid, longRight} {
		if seen[src] == 0 {
			t.Fatalf("未找到长文本节点: %q", src)
		}
	}
	if seen[longLeft] != 2 || seen[longMid] != 1 || seen[longRight] != 2 {
		t.Fatalf("主表与冻结副本长文本节点数=%v，期望左2/中1/右2", seen)
	}
}
