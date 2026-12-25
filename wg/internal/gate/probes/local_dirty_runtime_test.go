//go:build gateprobe

package probes

import (
	"bytes"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// §6A 局部重建基座探针（local-dirty-runtime）：
// 100+ 组件同页，单项/批量状态变化只重建目标 Slot：根页壳与未脏组件
// Build 次数不变、DamageArea 收敛、未变化子树复用、呈现与全量重绘逐字节
// 一致；并覆盖 App/Layout/List/FloatButton 与 scene Slot/Damage/Validate。

type ldrItem struct {
	ui.Base
	builds int
	color  geom.Color
	label  string
}

func (it *ldrItem) Build(ctx *ui.BuildContext) *scene.Node {
	it.builds++
	ctx.BindState(it)
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(it.color), Radius: 4}).SetSize2(28, 18)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: it.label})
	return n
}

type ldrGrid struct {
	ui.Base
	builds int
	items  []*ldrItem
	cols   int
}

func (g *ldrGrid) Build(ctx *ui.BuildContext) *scene.Node {
	g.builds++
	ctx.BindState(g)
	col := scene.Flex(scene.Vertical, 4)
	col.SetFillWidth(true)
	for i := 0; i < len(g.items); i += g.cols {
		row := scene.Flex(scene.Horizontal, 4)
		row.SetFillWidth(true)
		row.SetHeight(18)
		for j := i; j < i+g.cols && j < len(g.items); j++ {
			row.Add(ctx.Build(g.items[j]))
		}
		col.Add(row)
	}
	return col
}

type ldrRoot struct {
	ui.Base
	builds int
	grid   *ldrGrid
	list   *widgets.List
	fb     *widgets.FloatButton
	app    *widgets.App
	layout *widgets.Layout
	group  *widgets.FloatButtonGroup
	rate   *widgets.Rate
	clicks int
}

func (r *ldrRoot) Build(ctx *ui.BuildContext) *scene.Node {
	r.builds++
	ctx.BindState(r)
	if r.app == nil {
		r.app = widgets.NewApp(widgets.Label{Text: "app probe"})
	}
	if r.layout == nil {
		l := widgets.NewLayout(widgets.Label{Text: "content"})
		l.Width, l.Height = 1040, 180
		l.Header = widgets.Label{Text: "local-dirty-runtime probe", Size: 14}
		l.Footer = widgets.Label{Text: "footer", Size: 12}
		l.Sider = widgets.Label{Text: "sider", Size: 12}
		r.layout = l
	}
	if r.fb == nil {
		r.fb = &widgets.FloatButton{Icon: "plus", Tooltip: "probe float", OnClick: func() {
			r.clicks++
		}}
	}
	if r.group == nil {
		r.group = &widgets.FloatButtonGroup{Children: []ui.Widget{r.fb}}
	}
	if r.rate == nil {
		r.rate = &widgets.Rate{Count: 5, Value: 3}
	}
	col := scene.Flex(scene.Vertical, 8)
	col.Add(ctx.Build(r.app))
	col.Add(ctx.Build(r.layout))
	col.Add(ctx.Build(r.grid))
	col.Add(ctx.Build(r.list))
	col.Add(ctx.Build(r.group))
	col.Add(ctx.Build(r.rate))
	return col
}

func ldrBytes(c *wg.Container) []byte {
	b := c.Snapshot()
	if b == nil {
		return nil
	}
	out := make([]byte, 0, b.W()*b.H()*4)
	for y := 0; y < b.H(); y++ {
		row := b.Row(y)
		for x := 0; x < b.W(); x++ {
			p := row[x]
			out = append(out, byte(p), byte(p>>8), byte(p>>16), byte(p>>24))
		}
	}
	return out
}

func ldrRequireFullEqual(t *testing.T, c *wg.Container, local []byte) {
	t.Helper()
	c.RequestFullRepaint()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatalf("全量重绘帧失败: %v", err)
	}
	full := ldrBytes(c)
	if !bytes.Equal(local, full) {
		diff := 0
		for i := 0; i < len(local) && i < len(full); i++ {
			if local[i] != full[i] {
				diff++
			}
		}
		t.Fatalf("局部重绘与全量重绘像素不一致（字节差 %d）", diff)
	}
}

func ldrFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func TestProbeLocalDirtyRuntime(t *testing.T) {
	const width, height = 1200, 820
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(width, height)

	items := make([]*ldrItem, 0, 110)
	for i := 0; i < 110; i++ {
		items = append(items, &ldrItem{
			color: geom.RGBA(uint8(40+i*2), uint8(90+i%80), uint8(200-i%120)),
			label: "ldr-item",
		})
	}
	grid := &ldrGrid{items: items, cols: 11}
	listItems := make([]widgets.ListItem, 0, 6)
	for i := 0; i < 6; i++ {
		listItems = append(listItems, widgets.ListItem{
			Key:    ui.Key("k" + string(rune('a'+i))),
			Widget: widgets.Label{Text: "list-" + string(rune('a'+i))},
		})
	}
	list := widgets.NewList(listItems...)
	list.Gap = 2
	root := &ldrRoot{grid: grid, list: list}

	scene.ResetLayoutStats()
	scene.SetLayoutCountEnabled(true)
	began := time.Now()
	c.MountWidget(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(began)
	scene.SetLayoutCountEnabled(false)
	stats := scene.LayoutStatsSnapshot()
	nodes := c.Scene().Count()
	if stats.Computes > uint64(2*nodes)+8 {
		t.Fatalf("挂载帧布局计数 %d > 2×nodes+8=%d（byKind %v）", stats.Computes, 2*nodes+8, stats.ByKind)
	}
	if err := c.Scene().Validate(); err != nil {
		t.Fatalf("场景结构校验失败: %v", err)
	}
	slots := 0
	c.Walk(func(n *scene.Node) bool {
		if n.Kind() == scene.KindSlot {
			slots++
		}
		return true
	})
	if slots < 110 {
		t.Fatalf("场景 Slot 节点数=%d，应覆盖 110 个组件槽位", slots)
	}
	if root.builds != 1 || grid.builds != 1 || root.app == nil || root.app.LastMessage() != "" {
		t.Fatalf("首帧构建次数不符: root=%d grid=%d", root.builds, grid.builds)
	}
	for i, it := range items {
		if it.builds != 1 {
			t.Fatalf("首帧 item[%d] builds=%d", i, it.builds)
		}
	}
	if mountCost > 120*time.Millisecond {
		t.Fatalf("110 实例挂载+首帧=%v，阈值 120ms", mountCost)
	}

	// 单项状态变化：只重建目标 Slot，根/网格/其它项不重建，伤害收敛。
	target := items[42]
	target.color = geom.RGBA(250, 90, 40)
	began = time.Now()
	target.MarkDirty()
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	singleCost := time.Since(began)
	if target.builds != 2 {
		t.Fatalf("单项重建次数=%d，期望 2", target.builds)
	}
	if root.builds != 1 || grid.builds != 1 {
		t.Fatalf("单项状态变化重建越界: root=%d grid=%d", root.builds, grid.builds)
	}
	for i, it := range items {
		if i != 42 && it.builds != 1 {
			t.Fatalf("未脏 item[%d] 被重建: builds=%d", i, it.builds)
		}
	}
	if st.DamageArea <= 0 || st.DamageArea > 8000 {
		t.Fatalf("单项变化伤害面积=%v，应收敛（阈值 8000）: %v", st.DamageArea, st.Damage)
	}
	if st.DamageRects < 1 {
		t.Fatalf("单项变化应产出伤害矩形: %+v", st)
	}
	if st.ReusedSubtrees == 0 {
		t.Fatalf("单项变化应复用未变化子树录制缓存: %+v", st)
	}
	local := ldrBytes(c)
	ldrRequireFullEqual(t, c, local)

	// best-of-5 单项脏帧耗时（复用之后）。
	var best time.Duration
	for i := 0; i < 5; i++ {
		target.color = geom.RGBA(uint8(60+i*20), 120, 200)
		target.MarkDirty()
		began = time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		d := time.Since(began)
		if best == 0 || d < best {
			best = d
		}
	}
	if best > 16*time.Millisecond {
		t.Fatalf("单项局部重绘帧 best=%v，阈值 16ms", best)
	}

	// 两个不相邻脏区：多矩形伤害并各自局部重建。
	a, b := items[3], items[107]
	a.color = geom.RGBA(10, 200, 10)
	b.color = geom.RGBA(200, 10, 200)
	a.MarkDirty()
	b.MarkDirty()
	began = time.Now()
	st, err = c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	multiCost := time.Since(began)
	if st.DamageRects < 2 {
		t.Fatalf("两个不相邻脏区应按多矩形提交，实际 %d: %v", st.DamageRects, st.Damage)
	}
	if st.DamageArea > 16000 {
		t.Fatalf("双脏区伤害面积=%v，应保持两块局部面积", st.DamageArea)
	}
	if root.builds != 1 || grid.builds != 1 {
		t.Fatalf("双脏区重建越界: root=%d grid=%d", root.builds, grid.builds)
	}
	ldrRequireFullEqual(t, c, ldrBytes(c))

	// 100+ 同类实例同帧批量脏：全部 Slot 重建但根/页壳不重建。
	beforeBuilds := make([]int, len(items))
	for i, it := range items {
		beforeBuilds[i] = it.builds
		it.color = geom.RGBA(uint8(30+i), uint8(180-i%100), 120)
		it.MarkDirty()
	}
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	batchCost := time.Since(began)
	for i, it := range items {
		if it.builds != beforeBuilds[i]+1 {
			t.Fatalf("批量脏 item[%d] builds=%d，期望 %d", i, it.builds, beforeBuilds[i]+1)
		}
	}
	if root.builds != 1 || grid.builds != 1 {
		t.Fatalf("批量脏不应重建根/网格: root=%d grid=%d", root.builds, grid.builds)
	}
	if batchCost > 50*time.Millisecond {
		t.Fatalf("110 实例批量脏帧=%v，阈值 50ms", batchCost)
	}

	// FloatButton 悬停/点击：hover 重建与回调只重建自身 Slot、根不重建。
	fbNode := ldrFind(c, "float-button")
	if fbNode == nil {
		t.Fatal("未找到 FloatButton")
	}
	fp := fbNode.BoundsInRoot().Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: fp, PosRoot: fp, Time: now})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: fp, PosRoot: fp, Time: now.Add(16 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if root.clicks != 1 {
		t.Fatalf("FloatButton 点击回调 = %d，期望 1", root.clicks)
	}
	if root.builds != 1 || grid.builds != 1 {
		t.Fatalf("FloatButton 交互不应重建根/网格: root=%d grid=%d", root.builds, grid.builds)
	}
	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Device: input.DeviceMouse, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 点击波纹（1.2s）仍在动画：等它过期并重建移除后再做局部/全量逐字节
	// 对照，否则两帧处于不同波纹相位必然像素不等。
	time.Sleep(1300 * time.Millisecond)
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if ldrFind(c, "wave") != nil {
		t.Fatal("FloatButton 波纹过期后应移除")
	}

	// List KeyedList：插入新 Key 后旧 Key 节点复用、只构建新项。
	oldNodes := map[ui.Key]*scene.Node{}
	for i, k := range []ui.Key{"ka", "kb", "kc", "kd", "ke", "kf"} {
		oldNodes[k] = root.list.Nodes()[i]
	}
	list.Items = append([]widgets.ListItem{{Key: "kz", Widget: widgets.Label{Text: "list-z"}}}, list.Items...)
	list.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if len(list.Nodes()) != 7 {
		t.Fatalf("List 项数=%d，期望 7", len(list.Nodes()))
	}
	for _, k := range []ui.Key{"ka", "kb", "kc", "kd", "ke", "kf"} {
		found := false
		for _, n := range list.Nodes() {
			if n == oldNodes[k] {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("List 同 Key 项 %s 未复用节点", k)
		}
	}
	if root.builds != 1 || grid.builds != 1 {
		t.Fatalf("List 重建不应重建根/网格: root=%d grid=%d", root.builds, grid.builds)
	}

	// App.ShowMessage：组合反馈经槽位浮层弹出，根不重建。
	root.app.ShowMessage(widgets.MessageSuccess, "probe-message")
	if root.app.LastMessage() != "probe-message" {
		t.Fatalf("App.LastMessage=%q", root.app.LastMessage())
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if root.builds != 1 || grid.builds != 1 {
		t.Fatalf("App.ShowMessage 不应重建根/网格: root=%d grid=%d", root.builds, grid.builds)
	}
	ldrRequireFullEqual(t, c, ldrBytes(c))

	t.Logf("local-dirty-runtime: mount=%v single=%v best=%v multi=%v batch=%v nodes=%d slots=%d",
		mountCost, singleCost, best, multiCost, batchCost, nodes, slots)
}
