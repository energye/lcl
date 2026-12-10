//go:build gateprobe

package probes

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	framepkg "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// rebuildLeakPage 复刻"卡片闭包每次 Build 新建控件"的页面形态（button
// 示例的真实结构）：每次重建产出全新控件 + 全新场景节点。
type rebuildLeakPage struct {
	ui.Base
	rows   int
	builds int
}

func (p *rebuildLeakPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 12)
	for k := 0; k < p.rows; k++ {
		row := scene.Flex(scene.Horizontal, 8)
		for j := 0; j < 4; j++ {
			row.Add(widgets.NewButton(fmt.Sprintf("按钮 %d-%d", k, j)).Build(ctx))
		}
		col.Add(row)
	}
	block := widgets.NewButton("Block 占满")
	block.Block = true
	col.Add(block.Build(ctx))
	root := scene.Box(scene.BoxSpec{}, col)
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}

// leakEditPage 是"编辑→重建"页：持久 TextArea，键入/退格保持内容长度稳定。
type leakEditPage struct {
	ui.Base
	ta     *widgets.TextArea
	builds int
}

func (p *leakEditPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	if p.ta == nil {
		p.ta = widgets.NewTextArea("")
		p.ta.Width, p.ta.Height = 420, 120
	}
	col := scene.Flex(scene.Vertical, 8)
	col.Add(p.ta.Build(ctx))
	root := scene.Box(scene.BoxSpec{}, col)
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}

// leakTablePage 是"表格排序/筛选列→重建"页：持久 Table（sortable + filters）。
// 覆盖 table.sorts / filterDropdowns 只增不减一类回归。
type leakTablePage struct {
	ui.Base
	tbl    *widgets.Table
	builds int
}

func (p *leakTablePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	if p.tbl == nil {
		cols := []widgets.TableColumn{
			{Title: "名称", Mode: widgets.ColumnAuto, Width: 120, Sortable: true},
			{Title: "类型", Mode: widgets.ColumnAuto, Width: 120, Filters: []string{"INTEGER", "TEXT"}},
		}
		rows := make([][]any, 12)
		for i := range rows {
			rows[i] = []any{fmt.Sprintf("行 %d", i), []string{"INTEGER", "TEXT"}[i%2]}
		}
		p.tbl = widgets.NewTable(cols, rows)
		p.tbl.Width, p.tbl.Height = 420, 300
	}
	root := scene.Box(scene.BoxSpec{}, p.tbl.Build(ctx))
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}

// leakInputPage 是"输入框编辑→paint-only 刷新"页。
type leakInputPage struct {
	ui.Base
	in     *widgets.Input
	builds int
}

func (p *leakInputPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	if p.in == nil {
		p.in = widgets.NewInput("")
		p.in.Width = 320
	}
	root := scene.Box(scene.BoxSpec{}, p.in.Build(ctx))
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}

// TestProbeRebuildLeakFree 反复交互触发整树重建，断言输入/焦点/组件登记不泄漏。
//
// 背景（2026-12-10 真窗实测）：button 示例连点 "Block 占满"（每次点击触发
// 根重建）工作集 58→143MB 线性增长。两类 id 登记表在换树后残留：
//  1. Dispatcher.handlers：换树只清理"被移除树"的登记，更早树留在
//     hover/capture keep 集里的条目无人清扫——每个条目闭包指向当时的
//     瞬时控件，控件→节点→parent 链整棵钉住旧场景树（~250KB/击）；
//  2. FocusManager 焦点树：瞬时控件的 FocusNode 挂根后永不摘除，且
//     FocusNode.Node 同样钉住旧树（~47KB/击）。
//
// 修复后断言三项（全部负载无关、确定性）：
//   - 120 次点击 + 根重建后，GC 后 HeapAlloc 增量 ≤512KB（修复前 ~6MB+）；
//   - HeapObjects 增量 ≤1024（修复前 ~+18000）；
//   - 焦点树根子节点数 ≤40（存活控件 21；修复前随点击线性增长）。
func TestProbeRebuildLeakFree(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1200, 900)
	clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c.SetClock(clk)
	page := &rebuildLeakPage{rows: 5}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	// Block 按钮 = 第 6 行（前 5 行各 32 高 + 12 间隙，页 padding 20）。
	pt := geom.Pt(100, 20+5*(32+12)+16)
	click := func() {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Buttons: input.ButtonLeft, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
	}
	b0 := page.builds
	click()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	if page.builds <= b0 {
		t.Fatalf("点击未被受理（builds %d→%d）", b0, page.builds)
	}
	heapNow := func() (uint64, uint64) {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc, ms.HeapObjects
	}
	baseAlloc, baseObj := heapNow()
	const clicks = 120
	for i := 0; i < clicks; i++ {
		click()
		for k := 0; k < 3; k++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			clk.Advance()
		}
	}
	alloc, obj := heapNow()
	dAlloc := int64(alloc) - int64(baseAlloc)
	dObj := int64(obj) - int64(baseObj)
	if dAlloc > 512<<10 {
		t.Fatalf("%d 次连点重建后 GC 堆增长 %dKB > 512KB（输入/焦点登记表泄漏回归）", clicks, dAlloc>>10)
	}
	if dObj > 1024 {
		t.Fatalf("%d 次连点重建后对象数增长 %d > 1024", clicks, dObj)
	}
	if fm := c.Focus(); fm != nil && fm.Root() != nil {
		if n := fm.Root().ChildCount(); n > 40 {
			t.Fatalf("焦点树根子节点 %d > 40（瞬时控件 FocusNode 未剪枝）", n)
		}
	}
	t.Logf("clicks=%d dAlloc=%dKB dObj=%d builds=%d", clicks, dAlloc>>10, dObj, page.builds)

	// 场景 B：编辑→重建（TextArea 键入/退格，内容长度稳定）。
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(800, 400)
	clk2 := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c2.SetClock(clk2)
	ep := &leakEditPage{}
	c2.MountWidget(ep)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk2.Advance()
	pt2 := geom.Pt(200, 80) // textarea（padding 20 起，420×120）中心附近
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt2, PosRoot: pt2, Buttons: input.ButtonLeft, Time: time.Now()})
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt2, PosRoot: pt2, Time: time.Now()})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk2.Advance()
	baseAlloc2, baseObj2 := heapNow()
	d := c2.Dispatcher()
	if d == nil {
		t.Fatal("分发器缺失")
	}
	// 编辑是行缓存 + paint-only 路径（不保证整树重建）：以编辑器文本变化
	// 自证键入生效，再测堆。首击 "a" 文本必须 +1。
	ed := ep.ta.Editor()
	if ed == nil {
		t.Fatal("TextArea 编辑器缺失")
	}
	d.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "a"})
	if got := len([]rune(ed.Value().Text)); got != 1 {
		t.Fatalf("键入未到达 TextArea（文本长度=%d）", got)
	}
	d.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	const edits = 120
	for i := 0; i < edits; i++ {
		d.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "a"})
		d.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
		if _, err := c2.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk2.Advance()
	}
	if got := ed.Value().Text; got != "" {
		t.Fatalf("编辑循环后文本未复位（%q）", got)
	}
	alloc2, obj2 := heapNow()
	dA2, dO2 := int64(alloc2)-int64(baseAlloc2), int64(obj2)-int64(baseObj2)
	if dA2 > 512<<10 {
		t.Fatalf("TextArea 编辑 %d 次后 GC 堆增长 %dKB > 512KB", edits, dA2>>10)
	}
	if dO2 > 1024 {
		t.Fatalf("TextArea 编辑 %d 次后对象增长 %d > 1024", edits, dO2)
	}
	t.Logf("edits=%d dAlloc=%dKB dObj=%d builds=%d", edits, dA2>>10, dO2, ep.builds)

	// 场景 C：Table（sortable+filters）纯重建，覆盖 sorts/filterDropdowns
	// 只增不减一类组件登记泄漏。
	c3 := wg.NewHeadless(wg.DefaultOptions())
	defer c3.Close()
	c3.Resize(800, 500)
	clk3 := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c3.SetClock(clk3)
	tp := &leakTablePage{}
	c3.MountWidget(tp)
	if _, err := c3.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk3.Advance()
	baseAlloc3, baseObj3 := heapNow()
	const rebuilds = 120
	for i := 0; i < rebuilds; i++ {
		tp.tbl.MarkDirty()
		if _, err := c3.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk3.Advance()
	}
	if tp.builds < rebuilds {
		t.Fatalf("Table 纯重建次数不足（builds=%d/%d）", tp.builds, rebuilds)
	}
	alloc3, obj3 := heapNow()
	dA3, dO3 := int64(alloc3)-int64(baseAlloc3), int64(obj3)-int64(baseObj3)
	if dA3 > 512<<10 {
		t.Fatalf("Table 重建 %d 次后 GC 堆增长 %dKB > 512KB（sorts/filterDropdowns 类回归）", rebuilds, dA3>>10)
	}
	if dO3 > 1024 {
		t.Fatalf("Table 重建 %d 次后对象增长 %d > 1024", rebuilds, dO3)
	}
	t.Logf("tableRebuilds=%d dAlloc=%dKB dObj=%d", rebuilds, dA3>>10, dO3)

	// 场景 D：Input 编辑（与 TextArea 共享编辑器内核；覆盖输入框部件路径）。
	c4 := wg.NewHeadless(wg.DefaultOptions())
	defer c4.Close()
	c4.Resize(600, 300)
	clk4 := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c4.SetClock(clk4)
	ip := &leakInputPage{}
	c4.MountWidget(ip)
	if _, err := c4.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk4.Advance()
	pt4 := geom.Pt(160, 36) // input（padding 20 起，320×32）中心
	c4.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt4, PosRoot: pt4, Buttons: input.ButtonLeft, Time: time.Now()})
	c4.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt4, PosRoot: pt4, Time: time.Now()})
	if _, err := c4.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk4.Advance()
	baseAlloc4, baseObj4 := heapNow()
	d4 := c4.Dispatcher()
	if d4 == nil {
		t.Fatal("分发器缺失")
	}
	inEd := ip.in.Editor()
	if inEd == nil {
		t.Fatal("Input 编辑器缺失")
	}
	d4.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "a"})
	if got := len([]rune(inEd.Value().Text)); got != 1 {
		t.Fatalf("键入未到达 Input（文本长度=%d）", got)
	}
	d4.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
	const inEdits = 120
	for i := 0; i < inEdits; i++ {
		d4.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "a"})
		d4.Key(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace})
		if _, err := c4.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk4.Advance()
	}
	if got := inEd.Value().Text; got != "" {
		t.Fatalf("Input 编辑循环后文本未复位（%q）", got)
	}
	alloc4, obj4 := heapNow()
	dA4, dO4 := int64(alloc4)-int64(baseAlloc4), int64(obj4)-int64(baseObj4)
	if dA4 > 512<<10 {
		t.Fatalf("Input 编辑 %d 次后 GC 堆增长 %dKB > 512KB", inEdits, dA4>>10)
	}
	if dO4 > 1024 {
		t.Fatalf("Input 编辑 %d 次后对象增长 %d > 1024", inEdits, dO4)
	}
	t.Logf("inEdits=%d dAlloc=%dKB dObj=%d", inEdits, dA4>>10, dO4)
}
