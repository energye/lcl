package wg

import (
	"bytes"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── 槽位运行时测试探针组件 ─────────────────────────────────────────

type rtChild struct {
	ui.Base
	builds int
	color  geom.Color
	label  string
	heavy  bool
	node   *scene.Node

	registerHook   bool
	registerTicker bool
	reportIME      bool

	hookHits int
	tickHits int
}

func (c *rtChild) Build(ctx *ui.BuildContext) *scene.Node {
	c.builds++
	ctx.BindState(c)
	col := c.color
	if col == (geom.Color{}) {
		col = geom.RGBA(40, 110, 220)
	}
	label := c.label
	if label == "" {
		label = "rt-child"
	}
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(col)}).SetSize2(44, 26)
	if c.heavy {
		for i := 0; i < 12; i++ {
			dot := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(uint8(20+i*10), 90, 180))}).SetSize2(4, 4)
			dot.SetStackPosition(geom.Pt(float32((i%6)*6), float32((i/6)*8)))
			dot.SetPositionKeepSize(true)
			n.Add(dot)
		}
	}
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label})
	if ctx.Input != nil {
		ctx.Input.Set(n, input.Handler{Pointer: func(ev *input.PointerEvent) bool { return true }})
	}
	c.node = n
	if c.registerHook && ctx.AfterLayout != nil {
		ctx.AfterLayout(c, func() { c.hookHits++ })
	}
	if c.registerTicker && ctx.Ticker != nil {
		ctx.Ticker(c, func(time.Duration) { c.tickHits++ })
	}
	if c.reportIME {
		if ctx.ReportIMECaret != nil {
			ctx.ReportIMECaret(c, n, geom.RectXYWH(2, 3, 1, 12))
		}
		if ctx.ReportCaret != nil {
			ctx.ReportCaret(c, n)
		}
	}
	return n
}

type rtPage struct {
	ui.Base
	builds int
	child  *rtChild
	second *rtChild
	useVP  bool

	childSlot  *scene.Node
	secondSlot *scene.Node
	childNode  *scene.Node
	secondNode *scene.Node
	rootNode   *scene.Node

	hookHits int
	lastCtx  *ui.BuildContext
}

func (p *rtPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	ctx.BindState(p)
	p.lastCtx = ctx
	if p.useVP {
		_ = ctx.ViewportSize()
	}
	root := scene.Flex(scene.Horizontal, 8)
	root.SetBox(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Background)})
	root.SetSize2(300, 180)
	if p.child != nil {
		p.childSlot = ctx.Build(p.child)
		p.childNode = p.child.node
		root.Add(p.childSlot)
	}
	if p.second != nil {
		p.secondSlot = ctx.Build(p.second)
		p.secondNode = p.second.node
		root.Add(p.secondSlot)
	}
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(p, func() { p.hookHits++ })
	}
	p.rootNode = root
	return root
}

func TestSlotChildDirtyLocalRebuild(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(300, 180)

	child := &rtChild{color: geom.RGBA(40, 110, 220)}
	second := &rtChild{color: geom.RGBA(220, 120, 40), label: "rt-second", heavy: true}
	page := &rtPage{child: child, second: second}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || child.builds != 1 || second.builds != 1 {
		t.Fatalf("首帧构建次数不符: page=%d child=%d second=%d", page.builds, child.builds, second.builds)
	}
	childSlotNode := page.childSlot
	childContent := child.node
	secondSlotNode := page.secondSlot
	secondContent := second.node
	before := localDamageBytes(c)

	// 子组件状态变化：只重建该 Slot，父/兄弟/根不重建，Slot 与节点身份保持。
	child.color = geom.RGBA(30, 190, 90)
	child.MarkDirty()
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if child.builds != 2 || page.builds != 1 || second.builds != 1 {
		t.Fatalf("子组件重建范围越界: page=%d child=%d second=%d", page.builds, child.builds, second.builds)
	}
	if page.childSlot != childSlotNode {
		t.Fatal("子 Slot 节点身份应跨重建保持")
	}
	if child.node == childContent {
		t.Fatal("子内容节点应重建为新节点")
	}
	if page.secondSlot != secondSlotNode || second.node != secondContent {
		t.Fatal("未脏兄弟 Slot/节点应保持原身份")
	}
	if st.DamageArea > 120*120 {
		t.Fatalf("子组件局部重建伤害面积 = %v，应收敛到子 Slot 区域", st.DamageArea)
	}
	if st.ReusedSubtrees == 0 {
		t.Fatalf("Slot 外未变化兄弟子树应命中录制缓存并复用: %+v", st)
	}
	after := localDamageBytes(c)
	if bytes.Equal(before, after) {
		t.Fatal("子组件刷新后像素应变化")
	}

	// 同帧多个不相邻脏 Slot 合批，各自只重建一次。
	child.MarkDirty()
	child.MarkDirty()
	second.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if child.builds != 3 || second.builds != 2 || page.builds != 1 {
		t.Fatalf("同帧多脏合批不符: page=%d child=%d second=%d", page.builds, child.builds, second.builds)
	}

	// 根页壳重建：ctx.Build 复用同实例子 Slot（子内容不重建）。
	before = localDamageBytes(c)
	page.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 2 || child.builds != 3 || second.builds != 2 {
		t.Fatalf("根页壳重建不应重建同实例子组件: page=%d child=%d second=%d", page.builds, child.builds, second.builds)
	}
	if page.childSlot != childSlotNode || page.secondSlot != secondSlotNode {
		t.Fatal("根页壳重建后子 Slot 节点应复用")
	}
	_ = before
}

type rtNested struct {
	ui.Base
	builds int
	leaf   *rtChild
	node   *scene.Node
}

func (n *rtNested) Build(ctx *ui.BuildContext) *scene.Node {
	n.builds++
	ctx.BindState(n)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(30, 30, 30))})
	root.SetSize2(60, 40)
	root.Add(ctx.Build(n.leaf))
	n.node = root
	return root
}

func TestSlotNestedDirtyDedup(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(240, 160)

	leaf := &rtChild{color: geom.RGBA(90, 90, 200), label: "leaf"}
	nested := &rtNested{leaf: leaf}
	// 用独立根承载嵌套结构。
	np := &rtNestedPage{nested: nested}
	c.MountWidget(np)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if np.builds != 1 || nested.builds != 1 || leaf.builds != 1 {
		t.Fatalf("首帧构建次数: page=%d nested=%d leaf=%d", np.builds, nested.builds, leaf.builds)
	}

	// 嵌套父子同时脏：父重建复用同实例子 Slot，随后子再单独重建一次（不重复）。
	nested.MarkDirty()
	leaf.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if np.builds != 1 {
		t.Fatalf("嵌套脏不应重建根: page=%d", np.builds)
	}
	if nested.builds != 2 || leaf.builds != 2 {
		t.Fatalf("嵌套脏重建次数应各一次: nested=%d leaf=%d", nested.builds, leaf.builds)
	}

	// 仅叶子脏：祖先不重建。
	leaf.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if np.builds != 1 || nested.builds != 2 || leaf.builds != 3 {
		t.Fatalf("仅叶子脏影响范围过大: page=%d nested=%d leaf=%d", np.builds, nested.builds, leaf.builds)
	}
}

type rtNestedPage struct {
	ui.Base
	builds int
	nested *rtNested
}

func (p *rtNestedPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	ctx.BindState(p)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(240, 240, 240))})
	root.SetSize2(200, 140)
	root.Add(ctx.Build(p.nested))
	return root
}

func TestSlotRootGlobalSemantics(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(300, 180)

	child := &rtChild{color: geom.RGBA(40, 120, 220)}
	page := &rtPage{child: child, useVP: true}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || child.builds != 1 {
		t.Fatalf("首帧: page=%d child=%d", page.builds, child.builds)
	}
	light := localDamageBytes(c)

	// 子状态变化不置根脏。
	child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || child.builds != 2 {
		t.Fatalf("子状态变化不应重建根: page=%d child=%d", page.builds, child.builds)
	}

	// 根状态变化重建 RootSlot 页壳，但子 Slot 内容复用不重建。
	page.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 2 || child.builds != 2 {
		t.Fatalf("根状态变化: page=%d child=%d", page.builds, child.builds)
	}

	// 主题变化：全局语义，RootSlot 与子 Slot 都重建并读到新主题。
	c.SetTheme(theme.Dark())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 3 || child.builds != 3 {
		t.Fatalf("主题切换应重建全部槽位: page=%d child=%d", page.builds, child.builds)
	}
	dark := localDamageBytes(c)
	if bytes.Equal(light, dark) {
		t.Fatal("主题切换后像素应变化")
	}

	// 视口变化：依赖视口的槽位全部重建。
	c.Resize(360, 220)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 4 || child.builds != 4 {
		t.Fatalf("视口变化应重建依赖视口的槽位: page=%d child=%d", page.builds, child.builds)
	}
}

func TestSlotScopedResourcesAfterLayoutTicker(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(300, 180)
	child := &rtChild{registerHook: true, registerTicker: true, label: "a"}
	second := &rtChild{registerHook: true, registerTicker: true, label: "b"}
	page := &rtPage{child: child, second: second}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil { // frame1
		t.Fatal(err)
	}
	if child.hookHits != 1 || second.hookHits != 1 || page.hookHits != 1 {
		t.Fatalf("首帧 hooks: a=%d b=%d page=%d", child.hookHits, second.hookHits, page.hookHits)
	}
	if child.tickHits != 1 || second.tickHits != 1 {
		t.Fatalf("首帧 tickers: a=%d b=%d", child.tickHits, second.tickHits)
	}

	child.registerHook = false
	child.registerTicker = false
	child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil { // frame2：旧 A ticker 先跑一次，再重建注销；旧 A hook 被清
		t.Fatal(err)
	}
	if child.tickHits != 2 || second.tickHits != 2 {
		t.Fatalf("frame2 tickers: a=%d b=%d", child.tickHits, second.tickHits)
	}
	if child.hookHits != 1 || second.hookHits != 2 || page.hookHits != 2 {
		t.Fatalf("frame2 hooks: a=%d b=%d page=%d", child.hookHits, second.hookHits, page.hookHits)
	}
	if _, err := c.FrameOnce(); err != nil { // frame3：A 不再 tick/hook，B/page 继续
		t.Fatal(err)
	}
	if child.tickHits != 2 || second.tickHits != 3 {
		t.Fatalf("frame3 tickers: a=%d b=%d", child.tickHits, second.tickHits)
	}
	if child.hookHits != 1 || second.hookHits != 3 || page.hookHits != 3 {
		t.Fatalf("frame3 hooks: a=%d b=%d page=%d", child.hookHits, second.hookHits, page.hookHits)
	}

	second.registerHook = false
	second.registerTicker = false
	second.MarkDirty()
	if _, err := c.FrameOnce(); err != nil { // frame4
		t.Fatal(err)
	}
	if second.hookHits != 3 || page.hookHits != 4 {
		t.Fatalf("frame4 hooks: b=%d page=%d", second.hookHits, page.hookHits)
	}
	if _, err := c.FrameOnce(); err != nil { // frame5
		t.Fatal(err)
	}
	if second.tickHits != 4 {
		t.Fatalf("frame5 b tickers=%d，旧 ticker 仍残留", second.tickHits)
	}
	if c.Animating() {
		t.Fatal("子槽位注销全部 ticker 后动画状态应关闭")
	}
}

func TestSlotScopedIMECaretLifecycle(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(240, 140)
	child := &rtChild{reportIME: true}
	page := &rtPage{child: child}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if c.imeAnchor != child.node {
		t.Fatal("IME 光标锚点应指向首次构建节点")
	}
	if c.caretNode != child.node {
		t.Fatal("插入符闪烁节点应指向首次构建节点")
	}

	old := child.node
	child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if child.node == old {
		t.Fatal("子 Slot 应重建新内容节点")
	}
	if c.imeAnchor != child.node || c.caretNode != child.node {
		t.Fatal("局部重建后 IME/插入符应重绑到新节点")
	}

	child.reportIME = false
	child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if c.imeAnchor != nil || c.caretNode != nil {
		t.Fatalf("停止上报后旧 IME/光标锚点应被槽位资源域清理: ime=%v caret=%v", c.imeAnchor, c.caretNode)
	}
}

type rtFocusChild struct {
	ui.Base
	builds  int
	node    *scene.Node
	focus   *input.FocusNode
	keyHits int
}

func (f *rtFocusChild) Build(ctx *ui.BuildContext) *scene.Node {
	f.builds++
	ctx.BindState(f)
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(60, 140, 220))}).SetSize2(44, 26)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "rt-focus"})
	if ctx.Input != nil {
		ctx.Input.Set(n, input.Handler{
			Pointer: func(*input.PointerEvent) bool { return true },
			Key: func(*input.KeyEvent) bool {
				f.keyHits++
				return true
			},
		})
	}
	var old *scene.Node
	if f.focus == nil {
		f.focus = input.NewFocusNode(true)
	} else {
		old = f.focus.Node
	}
	f.focus.Node = n
	if ctx.Focus != nil {
		root := ctx.Focus.Root()
		if root == nil {
			root = input.NewFocusNode(false)
			ctx.Focus.SetRoot(root)
		}
		if f.focus.Parent == nil {
			root.AddChild(f.focus)
		}
		if f.focus.Focused() && old != n && ctx.Input != nil {
			ctx.Input.ReplaceFocus(n)
		}
	}
	f.node = n
	return n
}

func TestSlotFocusAndHandlerLeak1000Rebuilds(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(240, 140)
	child := &rtFocusChild{}
	page := &rtPage{}
	_ = page
	fp := &rtFocusPage{child: child}
	c.MountWidget(fp)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 建立焦点并给控件一个可聚焦状态。
	c.Focus().SetCurrent(child.focus)
	if !child.focus.Focused() || c.Dispatcher().Focus() != child.node {
		t.Fatal("初始焦点未落到控件节点")
	}
	if !c.HandleKey(&input.KeyEvent{Kind: input.KeyDown}) || child.keyHits != 1 {
		t.Fatalf("初始键盘投递失败: hits=%d", child.keyHits)
	}
	baseHandlers := c.Dispatcher().HandlerCount()
	for i := 0; i < 1000; i++ {
		child.MarkDirty()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatalf("第 %d 次重建帧失败: %v", i, err)
		}
	}
	if child.builds != 1001 {
		t.Fatalf("1000 次重建后 builds=%d，应 1001", child.builds)
	}
	if !c.HandleKey(&input.KeyEvent{Kind: input.KeyDown}) || child.keyHits != 2 {
		t.Fatalf("局部重建后键盘投递未保持: hits=%d", child.keyHits)
	}
	if fp.builds != 1 {
		t.Fatalf("子交互不应重建根页壳: page=%d", fp.builds)
	}
	if got := c.Focus().Root().ChildCount(); got != 1 {
		t.Fatalf("焦点树子节点 %d，应保持 1（无泄漏）", got)
	}
	if c.Focus().Current() != child.focus || !child.focus.Focused() {
		t.Fatal("局部重建后焦点所有者应保持")
	}
	if child.focus.Node != child.node {
		t.Fatal("焦点节点应指向最新内容节点")
	}
	if c.Dispatcher().Focus() != child.node {
		t.Fatal("键盘投递目标应重绑到最新内容节点")
	}
	h, ok := c.Dispatcher().Handler(child.node)
	if !ok || h.Key == nil || h.Pointer == nil {
		t.Fatal("新节点应重新注册键盘/指针处理器")
	}
	if got := c.Dispatcher().HandlerCount(); got > baseHandlers+2 {
		t.Fatalf("1000 次重建后 handler 数量 %d（基线 %d）疑似泄漏", got, baseHandlers)
	}
}

type rtFocusPage struct {
	ui.Base
	builds int
	child  *rtFocusChild
}

func (p *rtFocusPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	ctx.BindState(p)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(240, 240, 240))})
	root.SetSize2(200, 120)
	root.Add(ctx.Build(p.child))
	return root
}

type rtItem struct {
	ui.Base
	label  string
	color  geom.Color
	builds int
	node   *scene.Node
	hooks  int
	watch  bool
}

func (it *rtItem) Build(ctx *ui.BuildContext) *scene.Node {
	it.builds++
	ctx.BindState(it)
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(it.color)}).SetSize2(30, 18)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: it.label})
	if it.watch && ctx.AfterLayout != nil {
		ctx.AfterLayout(it, func() { it.hooks++ })
	}
	it.node = n
	return n
}

type rtList struct {
	ui.Base
	builds int
	items  []*rtItem
	slots  map[ui.Key]*scene.Node
}

func (l *rtList) Build(ctx *ui.BuildContext) *scene.Node {
	l.builds++
	ctx.BindState(l)
	root := scene.Flex(scene.Horizontal, 4)
	root.SetSize2(200, 80)
	l.slots = map[ui.Key]*scene.Node{}
	for _, it := range l.items {
		n := ctx.Build(it)
		if n == nil {
			continue
		}
		l.slots[it.Base.Key()] = n
		root.Add(n)
	}
	return root
}

func TestSlotKeyedDynamicList(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(220, 100)
	a := &rtItem{label: "item-a", color: geom.RGBA(200, 60, 60), watch: true}
	b := &rtItem{label: "item-b", color: geom.RGBA(60, 180, 60), watch: true}
	cc := &rtItem{label: "item-c", color: geom.RGBA(60, 80, 200), watch: true}
	a.Base.SetKey("a")
	b.Base.SetKey("b")
	cc.Base.SetKey("c")
	list := &rtList{items: []*rtItem{a, b, cc}}
	c.MountWidget(list)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if a.builds != 1 || b.builds != 1 || cc.builds != 1 || list.builds != 1 {
		t.Fatalf("首帧构建: list=%d a=%d b=%d c=%d", list.builds, a.builds, b.builds, cc.builds)
	}
	aSlot, cSlot := list.slots["a"], list.slots["c"]
	aNode := a.node

	// 单项状态变化：仅该项重建。
	b.color = geom.RGBA(30, 220, 120)
	b.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if list.builds != 1 || a.builds != 1 || b.builds != 2 || cc.builds != 1 {
		t.Fatalf("单项脏重建越界: list=%d a=%d b=%d c=%d", list.builds, a.builds, b.builds, cc.builds)
	}

	// 删除中间项：父列表重建，同 Key 保留的 a/c Slot 复用且内容不重建。
	list.items = []*rtItem{a, cc}
	list.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if list.builds != 2 || a.builds != 1 || cc.builds != 1 || b.builds != 2 {
		t.Fatalf("删除中间项重建次数: list=%d a=%d b=%d c=%d", list.builds, a.builds, b.builds, cc.builds)
	}
	if list.slots["a"] != aSlot || list.slots["c"] != cSlot {
		t.Fatal("同 Key 子 Slot 节点应复用")
	}
	if a.node != aNode {
		t.Fatal("未变化项内容节点应复用")
	}

	// 新增项：只构建新项，旧项不重建。
	d := &rtItem{label: "item-d", color: geom.RGBA(200, 150, 40)}
	d.Base.SetKey("d")
	list.items = append(list.items, d)
	list.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if list.builds != 3 || a.builds != 1 || cc.builds != 1 || d.builds != 1 {
		t.Fatalf("新增项构建次数: list=%d a=%d c=%d d=%d", list.builds, a.builds, cc.builds, d.builds)
	}

	// 删除 b 后其旧 hook 不得继续执行。
	bHooks := b.hooks
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if b.hooks != bHooks {
		t.Fatalf("已移除项 hook 仍有残留执行: %d -> %d", bHooks, b.hooks)
	}
}

// ── 浮层 Slot 宿主测试 ─────────────────────────────────────────────

type rtOverlayChild struct {
	ui.Base
	builds   int
	color    geom.Color
	node     *scene.Node
	hook     bool
	hookHits int
}

func (o *rtOverlayChild) Build(ctx *ui.BuildContext) *scene.Node {
	o.builds++
	ctx.BindState(o)
	col := o.color
	if col == (geom.Color{}) {
		col = geom.RGBA(220, 90, 40)
	}
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(col), Radius: 4}).SetSize2(70, 34)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "rt-overlay-content"})
	if o.hook && ctx.AfterLayout != nil {
		ctx.AfterLayout(o, func() { o.hookHits++ })
	}
	o.node = n
	return n
}

type rtTrigger struct {
	ui.Base
	builds int
	node   *scene.Node
}

func (tr *rtTrigger) Build(ctx *ui.BuildContext) *scene.Node {
	tr.builds++
	ctx.BindState(tr)
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(50, 120, 200))}).SetSize2(40, 20)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "rt-trigger"})
	if ctx.Overlay != nil && tr.node != nil && tr.node != n {
		ctx.Overlay.RetargetAnchors(tr.node, n)
	}
	tr.node = n
	return n
}

type rtOverlayPage struct {
	ui.Base
	builds  int
	trigger *rtTrigger
	root    *scene.Node
	lastCtx *ui.BuildContext
}

func (p *rtOverlayPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	ctx.BindState(p)
	p.lastCtx = ctx
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(245, 245, 245))})
	root.SetSize2(300, 200)
	root.Add(ctx.Build(p.trigger))
	p.root = root
	return root
}

func TestSlotOverlayHostLocalRebuild(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(300, 200)
	trigger := &rtTrigger{}
	page := &rtOverlayPage{trigger: trigger}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || trigger.builds != 1 {
		t.Fatalf("首帧: page=%d trigger=%d", page.builds, trigger.builds)
	}

	content := &rtOverlayChild{hook: true}
	slot := page.lastCtx.NewSlot(content)
	if slot == nil || !slot.Alive() || content.builds != 1 {
		t.Fatal("浮层内容槽位创建/首次构建失败")
	}
	handle := page.lastCtx.Overlay.Show(overlay.Entry{
		Band:        theme.BandPopup,
		Anchor:      overlay.NodeAnchor(trigger.node),
		Placement:   overlay.PlacementBottomStart,
		Size:        geom.Size{W: 70, H: 0},
		ContentSlot: slot,
		Tag:         "rt-overlay",
	})
	if handle == 0 {
		t.Fatal("ContentSlot 浮层 Show 失败")
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	entries := rtOverlayEntries(c)
	if len(entries) != 1 || entries[0].Content() != slot.Node() {
		t.Fatalf("浮层内容应为槽位节点: entries=%d", len(entries))
	}
	slotNode := slot.Node()

	// 浮层内部状态变化：只重建浮层 Slot，页面根组件不重建。
	content.color = geom.RGBA(40, 180, 120)
	content.MarkDirty()
	before := localDamageBytes(c)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || trigger.builds != 1 || content.builds != 2 {
		t.Fatalf("浮层内部状态重建越界: page=%d trigger=%d content=%d", page.builds, trigger.builds, content.builds)
	}
	if entries[0].Content() != slotNode || slot.Node() != slotNode {
		t.Fatal("浮层 Slot 节点身份应保持")
	}
	if bytes.Equal(before, localDamageBytes(c)) {
		t.Fatal("浮层内容重建后像素应变化")
	}

	// 触发框局部重建：浮层锚点改锚到新节点，浮层 Slot 不重建。
	oldTrigger := trigger.node
	trigger.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if trigger.builds != 2 || page.builds != 1 || content.builds != 2 {
		t.Fatalf("触发框重建影响范围: trigger=%d page=%d content=%d", trigger.builds, page.builds, content.builds)
	}
	if entries[0].Anchor.Node != trigger.node || trigger.node == oldTrigger {
		t.Fatal("浮层锚点应改锚到触发框新节点")
	}

	// Refresh 走槽位重建，不触发页面 Build。
	if !page.lastCtx.Overlay.Refresh(handle) {
		t.Fatal("浮层 Refresh 失败")
	}
	if content.builds != 3 || page.builds != 1 {
		t.Fatalf("Refresh 重建范围: page=%d content=%d", page.builds, content.builds)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	// 关闭浮层释放槽位资源；页面仍不受影响。
	if !page.lastCtx.Overlay.Close(handle) {
		t.Fatal("浮层 Close 失败")
	}
	if slot.Alive() {
		t.Fatal("关闭后浮层槽位应失效释放")
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || content.builds != 3 {
		t.Fatalf("关闭浮层不应重建页面/浮层内容: page=%d content=%d", page.builds, content.builds)
	}
	closedHooks := content.hookHits
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if content.hookHits != closedHooks {
		t.Fatalf("关闭浮层后槽位 AfterLayout 钩子仍执行: %d -> %d", closedHooks, content.hookHits)
	}
	if len(rtOverlayEntries(c)) != 0 {
		t.Fatal("关闭后浮层集合应为空")
	}
}

func rtOverlayEntries(c *Container) []*overlay.Entry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ov == nil {
		return nil
	}
	return c.ov.Entries()
}

// rtCtxPage 捕获根槽位上下文并把内容保持为小块（页面重建伤害可度量）。
type rtCtxPage struct {
	ui.Base
	ctx    *ui.BuildContext
	builds int
	color  geom.Color
	box    *scene.Node
}

func (p *rtCtxPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	p.ctx = ctx
	ctx.BindState(p)
	root := scene.Stack()
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(p.color)}).SetSize2(20, 10)
	box.SetPositionKeepSize(true)
	box.SetStackPosition(geom.Pt(10, 10))
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "rt-ctx-box"})
	p.box = box
	root.Add(box)
	return root
}

// TestOverlayUnrelatedLayoutKeepsMaskDamageLocal：页面局部 Slot 重建触发
// 容器布局检查时，未变化的已开模态浮层（含全屏遮罩）不得重排/重绘整屏。
func TestOverlayUnrelatedLayoutKeepsMaskDamageLocal(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	child := &rtChild{color: geom.RGBA(200, 210, 220)}
	page := &rtPage{child: child}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	content := &rtOverlayChild{color: geom.RGBA(40, 120, 200)}
	slot := page.lastCtx.NewSlot(content)
	page.lastCtx.Overlay.Show(overlay.Entry{
		Band:        theme.BandModal,
		Anchor:      overlay.RectAnchor(geom.RectXYWH(20, 20, 20, 10)),
		Placement:   overlay.PlacementBottomStart,
		Size:        geom.Size{W: 70, H: 34},
		Modal:       true,
		Dismiss:     overlay.DismissOutsideClick | overlay.DismissEsc,
		ContentSlot: slot,
		Tag:         "rt-modal-mask",
	})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if content.builds != 1 {
		t.Fatalf("浮层内容首次构建=%d", content.builds)
	}

	child.color = geom.RGBA(120, 160, 200)
	child.MarkDirty()
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if page.builds != 1 || child.builds != 2 || content.builds != 1 {
		t.Fatalf("局部子 Slot 重建范围越界: page=%d child=%d content=%d", page.builds, child.builds, content.builds)
	}
	if st.DamageArea > 8000 {
		t.Fatalf("局部子 Slot 重建伤害面积=%v，全屏遮罩/浮层不应被重绘（阈值 8000）: %v", st.DamageArea, st.Damage)
	}
}

type rtThemeLeaf struct {
	ui.Base
	builds int
	color  geom.Color
}

func (l *rtThemeLeaf) Build(ctx *ui.BuildContext) *scene.Node {
	l.builds++
	ctx.BindState(l)
	l.color = ctx.ThemeOr().Color.Text
	return scene.Box(scene.BoxSpec{Fill: scene.Solid(l.color)}).SetSize2(24, 12)
}

type rtThemeHost struct {
	ui.Base
	leaf *rtThemeLeaf
}

func (h *rtThemeHost) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(h)
	col := scene.Flex(scene.Vertical, 0)
	col.Add(ctx.Build(h.leaf))
	return col
}

// TestOverlayThemeRebuildsNestedSlotChildren：主题广播重建浮层槽位时，
// 复用同值子 widget 的子槽位也必须重建并读到新主题（不能停留旧颜色）。
func TestOverlayThemeRebuildsNestedSlotChildren(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(320, 200)
	page := &rtCtxPage{color: geom.RGBA(200, 210, 220)}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	leaf := &rtThemeLeaf{}
	host := &rtThemeHost{leaf: leaf}
	slot := page.ctx.NewSlot(host)
	page.ctx.Overlay.Show(overlay.Entry{
		Band:        theme.BandPopup,
		Anchor:      overlay.NodeAnchor(page.box),
		Placement:   overlay.PlacementBottomStart,
		Size:        geom.Size{W: 24, H: 0},
		Dismiss:     overlay.DismissOutsideClick | overlay.DismissEsc,
		ContentSlot: slot,
		Tag:         "rt-theme-slot",
	})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if leaf.builds != 1 || leaf.color != theme.Light().Color.Text {
		t.Fatalf("首帧叶子槽位: builds=%d color=%v", leaf.builds, leaf.color)
	}
	slotNode := slot.Node()
	c.SetTheme(theme.Dark())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if leaf.builds != 2 {
		t.Fatalf("主题广播后子槽位应重建: builds=%d", leaf.builds)
	}
	if leaf.color != theme.Dark().Color.Text {
		t.Fatalf("主题广播后子槽位颜色=%v，期望暗色 %v", leaf.color, theme.Dark().Color.Text)
	}
	if entry := rtOverlayEntries(c); len(entry) != 1 || entry[0].Content() != slotNode {
		t.Fatal("主题广播后浮层槽位节点身份应保持")
	}
}

// ── 位置复用槽位的父级装饰清理 ──────────────────────────────────────

type rtSwapA struct{ ui.Base }

func (a *rtSwapA) Build(ctx *ui.BuildContext) *scene.Node {
	return scene.Box(scene.BoxSpec{}).SetSize2(40, 20)
}

type rtSwapB struct{ ui.Base }

func (b *rtSwapB) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{}).SetSize2(40, 20)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "rt-b"})
	return n
}

type rtSwapPage struct {
	ui.Base
	useB bool
	slot *scene.Node
}

func (p *rtSwapPage) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(p)
	row := scene.Flex(scene.Horizontal, 0).SetSize2(300, 60)
	var w ui.Widget = &rtSwapA{}
	if p.useB {
		w = &rtSwapB{}
	}
	n := ctx.Build(w)
	if !p.useB {
		// 旧组件角色：父级给 flex 份额 + 命中标签（换组件后都不得残留）
		n.SetFlex(1, scene.FlexTight)
		n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "stale-label"})
	}
	p.slot = n
	row.Add(n)
	return row
}

func TestSlotReuseResetsStaleParentDecorations(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(300, 60)
	p := &rtSwapPage{}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	p.useB = true
	p.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var bn *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "rt-b" {
			bn = n
			return false
		}
		return true
	})
	if bn == nil {
		t.Fatal("rt-b 内容节点缺失")
	}
	slot := bn.Parent()
	if slot == nil || slot.Kind() != scene.KindSlot {
		t.Fatalf("rt-b 父节点应为 Slot，实际 %v", slot)
	}
	if slot != p.slot {
		t.Fatal("位置复用应保持 Slot 节点身份")
	}
	if got := slot.Size().W; got != 40 {
		t.Fatalf("旧 flex 装饰残留：Slot 宽=%v 期望 40", got)
	}
	if lbl := slot.HitSpec().Label; lbl != "" {
		t.Fatalf("旧命中标签残留：%q", lbl)
	}
	if path := input.HitTest(c.Scene(), geom.Pt(20, 10)); path.Label() == "stale-label" {
		t.Fatal("stale-label 仍可命中")
	}
}

// ── Slot 内容固定尺寸变化必须重排父级 ──────────────────────────────

type rtGrowChild struct {
	ui.Base
	h float32
}

func (c *rtGrowChild) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	return scene.Box(scene.BoxSpec{}).SetSize2(80, c.h)
}

type rtGrowPage struct {
	ui.Base
	child *rtGrowChild
	slot  *scene.Node
	row   *scene.Node
}

func (p *rtGrowPage) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(p)
	col := scene.Flex(scene.Vertical, 0)
	row := scene.Flex(scene.Horizontal, 0)
	n := ctx.Build(p.child)
	p.slot = n
	row.Add(n)
	p.row = row
	col.Add(row)
	return col
}

func TestSlotContentFixedHeightChangeRelayoutsParent(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(300, 200)
	child := &rtGrowChild{h: 32}
	p := &rtGrowPage{child: child}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := p.slot.Size().H; got != 32 {
		t.Fatalf("初态 Slot 高=%v 期望 32", got)
	}
	if got := p.row.Size().H; got != 32 {
		t.Fatalf("初态父行高=%v 期望 32", got)
	}
	// 透传固定尺寸 32→60：布局脏必须越过 Slot 边界冒泡到父级行。
	child.h = 60
	child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := p.slot.Size().H; got != 60 {
		t.Fatalf("增高后 Slot 高=%v 期望 60", got)
	}
	if got := p.row.Size().H; got != 60 {
		t.Fatalf("增高后父行高=%v 期望 60（父级未重排）", got)
	}
	// 回落 60→32 同样要重排父级。
	child.h = 32
	child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := p.row.Size().H; got != 32 {
		t.Fatalf("回落后父行高=%v 期望 32", got)
	}
}
