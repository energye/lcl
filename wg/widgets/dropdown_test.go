package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Dropdown 测试辅助 ───────────────────────────────────────────────

type ddTestPage struct {
	ui.Base
	ctx   *ui.BuildContext
	child ui.Widget
	px    float32
	py    float32
}

func (p *ddTestPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	st := scene.Stack()
	n := p.child.Build(ctx)
	n.SetPositionKeepSize(true)
	n.SetStackPosition(geom.Pt(p.px, p.py))
	st.Add(n)
	return st
}

func ddSetup(t *testing.T, w ui.Widget, wpx, hpx, px, py float32) (*wg.Container, *ddTestPage) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(int(wpx), int(hpx))
	p := &ddTestPage{child: w, px: px, py: py}
	c.MountWidget(p)
	frame(t, c)
	frame(t, c)
	return c, p
}

func ddFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Scene().Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return true
	})
	return out
}

func ddFindIn(root *scene.Node, label string) *scene.Node {
	var out *scene.Node
	if root == nil {
		return nil
	}
	root.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return true
	})
	return out
}

func ddFindText(n *scene.Node, text string) *scene.Node {
	var out *scene.Node
	if n == nil {
		return nil
	}
	n.Walk(func(x *scene.Node) bool {
		if out == nil && x.Text() != nil {
			if sp := x.Text(); sp.Src == text || strings.Contains(sp.Src, text) {
				out = x
			}
		}
		return true
	})
	return out
}

func ddFindAll(n *scene.Node, label string) []*scene.Node {
	var out []*scene.Node
	if n == nil {
		return nil
	}
	n.Walk(func(x *scene.Node) bool {
		if x.HitSpec().Label == label {
			out = append(out, x)
		}
		return true
	})
	return out
}

func ddMove(c *wg.Container, p geom.Point) {
	c.PushEvent(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
}

func ddClick(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

func ddRightClick(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonRight, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

func ddKey(c *wg.Container, code input.KeyCode) {
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: code})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: code})
}

func ddZeroDelay() *time.Duration {
	z := time.Duration(0)
	return &z
}

func ddItems() []*MenuItem {
	return []*MenuItem{
		{Key: "a", Label: "Item A", Icon: "copy"},
		{Key: "b", Label: "Item B", Disabled: true},
		{Key: "c", Label: "Item C", Danger: true},
		{Key: "d", Label: "Item D", Extra: "⌘P"},
	}
}

// TestDropdownClickTriggerToggle 点击触发：开 → 再点关 → 外点关，OnOpenChange 来源 trigger。
func TestDropdownClickTriggerToggle(t *testing.T) {
	btn := NewButton("触发")
	d := NewDropdown(btn, ddItems()...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	var opens []bool
	var srcs []DropdownOpenSource
	d.OnOpenChange = func(open bool, source DropdownOpenSource) {
		opens = append(opens, open)
		srcs = append(srcs, source)
	}
	c, _ := ddSetup(t, d, 800, 600, 60, 60)
	trig := ddFind(c, "button")
	p := trig.BoundsInRoot().Center()

	ddClick(c, p)
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("点击应打开浮层，count=%d", c.Overlay().Count())
	}
	if len(opens) != 1 || !opens[0] || srcs[0] != DropdownSourceTrigger {
		t.Fatalf("打开回调 = %v/%v", opens, srcs)
	}
	// 再点触发元素关闭。
	ddClick(c, p)
	frame(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatalf("再点应关闭，count=%d", c.Overlay().Count())
	}
	if len(opens) != 2 || opens[1] || srcs[1] != DropdownSourceTrigger {
		t.Fatalf("关闭回调 = %v/%v", opens, srcs)
	}
	// 打开后点外部关闭。
	ddClick(c, p)
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("应再次打开")
	}
	ddClick(c, geom.Pt(600, 450))
	frame(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatalf("外点应关闭，count=%d", c.Overlay().Count())
	}
	if len(opens) != 4 || opens[3] || srcs[3] != DropdownSourceTrigger {
		t.Fatalf("外点关闭回调 = %v/%v", opens, srcs)
	}
}

// TestDropdownMenuClickAndDisabled 菜单项点击回调/关闭/source=menu；禁用项无操作。
func TestDropdownMenuClickAndDisabled(t *testing.T) {
	btn := NewButton("触发")
	d := NewDropdown(btn, ddItems()...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	var clicked []string
	d.OnClick = func(key string) { clicked = append(clicked, key) }
	var events []string
	d.OnOpenChange = func(open bool, source DropdownOpenSource) {
		if source == DropdownSourceMenu {
			events = append(events, "menu")
		} else {
			events = append(events, "trigger")
		}
	}
	c, _ := ddSetup(t, d, 800, 600, 60, 60)
	ddClick(c, ddFind(c, "button").BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("未打开")
	}
	// 点禁用项：不回调、不关闭。
	rowB := ddFindText(c.Overlay().Root(), "Item B")
	if rowB == nil {
		t.Fatal("找不到 Item B")
	}
	var rb *scene.Node
	for n := rowB; n != nil; n = n.Parent() {
		if n.HitSpec().Label == "dropdown-item" {
			rb = n
			break
		}
	}
	if rb == nil {
		t.Fatal("找不到 Item B 行")
	}
	ddClick(c, rb.BoundsInRoot().Center())
	frame(t, c)
	if len(clicked) != 0 || c.Overlay().Count() != 1 {
		t.Fatalf("禁用项不应触发回调/关闭：clicked=%v count=%d", clicked, c.Overlay().Count())
	}
	// 点正常项：回调 + 关闭 + source=menu。
	rowA := ddFindText(c.Overlay().Root(), "Item A")
	var ra *scene.Node
	for n := rowA; n != nil; n = n.Parent() {
		if n.HitSpec().Label == "dropdown-item" {
			ra = n
			break
		}
	}
	if ra == nil {
		t.Fatal("找不到 Item A 行")
	}
	ddClick(c, ra.BoundsInRoot().Center())
	frame(t, c)
	if len(clicked) != 1 || clicked[0] != "a" {
		t.Fatalf("点击回调 = %v", clicked)
	}
	if c.Overlay().Count() != 0 {
		t.Fatalf("点击项后应关闭，count=%d", c.Overlay().Count())
	}
	if len(events) < 2 || events[len(events)-1] != "menu" {
		t.Fatalf("关闭来源应含 menu，实际 %v", events)
	}
}

// TestDropdownPlacements 六向定位与 4px offset。
func TestDropdownPlacements(t *testing.T) {
	cases := []struct {
		p    DropdownPlacement
		name string
	}{
		{DropdownBottomLeft, "bottomLeft"},
		{DropdownBottom, "bottom"},
		{DropdownBottomRight, "bottomRight"},
		{DropdownTopLeft, "topLeft"},
		{DropdownTop, "top"},
		{DropdownTopRight, "topRight"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDropdown(NewButton("锚点"), ddItems()...)
			d.Placement = tc.p
			d.Trigger = []DropdownTrigger{DropdownClick}
			c, p := ddSetup(t, d, 800, 600, 200, 200)
			anchor := ddFind(c, "button").BoundsInRoot()
			d.Show(p.ctx)
			frame(t, c)
			if c.Overlay().Count() != 1 {
				t.Fatal("浮层未打开")
			}
			e := c.Overlay().Entries()[0]
			r := e.PlacedRect()
			wantW := e.Size.W
			switch tc.p {
			case DropdownBottomLeft:
				if !nearF(r.Min.X, anchor.Min.X, 0.5) || !nearF(r.Min.Y, anchor.Max.Y+4, 0.5) {
					t.Fatalf("bottomLeft=%v anchor=%v", r, anchor)
				}
			case DropdownBottom:
				if !nearF(r.Min.X+r.W()/2, anchor.Min.X+anchor.W()/2, 1) || !nearF(r.Min.Y, anchor.Max.Y+4, 0.5) {
					t.Fatalf("bottom=%v anchor=%v", r, anchor)
				}
			case DropdownBottomRight:
				if !nearF(r.Max.X, anchor.Max.X, 0.5) || !nearF(r.Min.Y, anchor.Max.Y+4, 0.5) {
					t.Fatalf("bottomRight=%v anchor=%v", r, anchor)
				}
			case DropdownTopLeft:
				if !nearF(r.Min.X, anchor.Min.X, 0.5) || !nearF(r.Max.Y, anchor.Min.Y-4, 0.5) {
					t.Fatalf("topLeft=%v anchor=%v", r, anchor)
				}
			case DropdownTop:
				if !nearF(r.Min.X+r.W()/2, anchor.Min.X+anchor.W()/2, 1) || !nearF(r.Max.Y, anchor.Min.Y-4, 0.5) {
					t.Fatalf("top=%v anchor=%v", r, anchor)
				}
			case DropdownTopRight:
				if !nearF(r.Max.X, anchor.Max.X, 0.5) || !nearF(r.Max.Y, anchor.Min.Y-4, 0.5) {
					t.Fatalf("topRight=%v anchor=%v", r, anchor)
				}
			}
			if !nearF(r.W(), wantW, 0.5) {
				t.Fatalf("placed 宽=%v entry.Size.W=%v", r.W(), wantW)
			}
			d.Close()
			frame(t, c)
		})
	}
}

// TestDropdownArrowGeometry 箭头位置/朝向 + pointAtCenter 面板平移。
func TestDropdownArrowGeometry(t *testing.T) {
	check := func(t *testing.T, pl DropdownPlacement, center bool) {
		d := NewDropdown(NewButton("锚点"), ddItems()...)
		d.Placement = pl
		d.Arrow = true
		d.ArrowPointAtCenter = center
		d.Trigger = []DropdownTrigger{DropdownClick}
		c, p := ddSetup(t, d, 800, 600, 200, 220)
		anchor := ddFind(c, "button").BoundsInRoot()
		d.Show(p.ctx)
		frame(t, c)
		if c.Overlay().Count() != 1 {
			t.Fatal("浮层未打开")
		}
		panel := ddFind(c, "dropdown-menu").BoundsInRoot()
		arrow := ddFind(c, "dropdown-arrow").BoundsInRoot()
		if !nearF(arrow.W(), 16, 0.5) || !nearF(arrow.H(), 8, 0.5) {
			t.Fatalf("arrow 尺寸=%v，want 16×8", arrow)
		}
		aC := anchor.Min.X + anchor.W()/2
		switch pl {
		case DropdownBottomLeft, DropdownTopLeft:
			if !nearF(panel.Min.X, aC-20, 0.5) && center {
				t.Fatalf("pointAtCenter Left 面板 x=%v，want 锚中心-20=%v", panel.Min.X, aC-20)
			}
			if !nearF(arrow.Min.X-panel.Min.X, 12, 0.5) {
				t.Fatalf("%v 箭头距左=%v，want 12", pl, arrow.Min.X-panel.Min.X)
			}
		case DropdownBottomRight, DropdownTopRight:
			if !nearF(panel.Max.X, aC+20, 0.5) && center {
				t.Fatalf("pointAtCenter Right 面板右=%v，want 锚中心+20=%v", panel.Max.X, aC+20)
			}
			if !nearF(panel.Max.X-arrow.Max.X, 12, 0.5) {
				t.Fatalf("%v 箭头距右=%v，want 12", pl, panel.Max.X-arrow.Max.X)
			}
		case DropdownBottom, DropdownTop:
			if !nearF(arrow.Min.X+arrow.W()/2, panel.Min.X+panel.W()/2, 0.5) {
				t.Fatalf("%v 箭头应居中 panel=%v arrow=%v", pl, panel, arrow)
			}
		}
		if center {
			if !nearF(arrow.Min.X+arrow.W()/2, aC, 0.75) {
				t.Fatalf("%v pointAtCenter 箭头中心=%v，want 锚中心=%v", pl, arrow.Min.X+arrow.W()/2, aC)
			}
		}
		switch pl {
		case DropdownBottomLeft, DropdownBottom, DropdownBottomRight:
			if !nearF(arrow.Max.Y, panel.Min.Y, 0.5) || !nearF(arrow.Min.Y, panel.Min.Y-8, 0.5) {
				t.Fatalf("%v 底向箭头应凸出面板上沿 8px：arrow=%v panel=%v", pl, arrow, panel)
			}
			if !nearF(panel.Min.Y, anchor.Max.Y+12, 0.5) {
				t.Fatalf("%v 有箭头间距=%v，want 12（anchor bottom=%v panel top=%v）", pl, panel.Min.Y-anchor.Max.Y, anchor.Max.Y, panel.Min.Y)
			}
		case DropdownTopLeft, DropdownTop, DropdownTopRight:
			if !nearF(arrow.Min.Y, panel.Max.Y, 0.5) || !nearF(arrow.Max.Y, panel.Max.Y+8, 0.5) {
				t.Fatalf("%v 顶向箭头应凸出面板下沿 8px：arrow=%v panel=%v", pl, arrow, panel)
			}
			if !nearF(panel.Max.Y, anchor.Min.Y-12, 0.5) {
				t.Fatalf("%v 有箭头间距=%v，want 12（panel bottom=%v anchor top=%v）", pl, anchor.Min.Y-panel.Max.Y, panel.Max.Y, anchor.Min.Y)
			}
		}
		d.Close()
		frame(t, c)
	}
	t.Run("bottomLeft", func(t *testing.T) { check(t, DropdownBottomLeft, false) })
	t.Run("bottom", func(t *testing.T) { check(t, DropdownBottom, false) })
	t.Run("bottomRight", func(t *testing.T) { check(t, DropdownBottomRight, false) })
	t.Run("topLeft", func(t *testing.T) { check(t, DropdownTopLeft, false) })
	t.Run("center-bottomLeft", func(t *testing.T) { check(t, DropdownBottomLeft, true) })
	t.Run("center-bottomRight", func(t *testing.T) { check(t, DropdownBottomRight, true) })
}

// TestDropdownAutoAdjustOverflow autoAdjustOverflow 默认翻转；false 保留首选。
func TestDropdownAutoAdjustOverflow(t *testing.T) {
	mk := func(auto bool) (*wg.Container, *Dropdown, *ddTestPage) {
		d := NewDropdown(NewButton("锚点"), ddItems()...)
		d.Placement = DropdownBottomLeft
		d.Trigger = []DropdownTrigger{DropdownClick}
		d.AutoAdjustOverflow = &auto
		c, p := ddSetup(t, d, 800, 600, 200, 540)
		return c, d, p
	}
	c, d, p := mk(true)
	defer c.Close()
	d.Show(p.ctx)
	frame(t, c)
	ent := c.Overlay().Entries()[0]
	if !ent.Placed().Flipped || ent.Placed().Placement.String() != "top-start" {
		t.Fatalf("默认 autoAdjustOverflow=true 应在底部越界时翻到 top-start，实际 %+v rect=%v", ent.Placed(), ent.PlacedRect())
	}
	d.Close()
	frame(t, c)

	c2, d2, p2 := mk(false)
	defer c2.Close()
	anchor := ddFind(c2, "button").BoundsInRoot()
	d2.Show(p2.ctx)
	frame(t, c2)
	ent2 := c2.Overlay().Entries()[0]
	if ent2.Placed().Placement.String() != "bottom-start" || ent2.Placed().Flipped || ent2.Placed().Shifted {
		t.Fatalf("autoAdjustOverflow=false 不应翻转/挤压：%+v", ent2.Placed())
	}
	if !nearF(ent2.PlacedRect().Min.Y, anchor.Max.Y+4, 0.5) {
		t.Fatalf("未翻转时应保持锚点下 +4：rect=%v anchor=%v", ent2.PlacedRect(), anchor)
	}
}

// TestDropdownMinWidthStretch 非 contextMenu 弹层宽度 = max(内容宽, 触发宽)。
func TestDropdownMinWidthStretch(t *testing.T) {
	// 宽触发按钮：弹层宽度拉伸到触发宽。
	btn := NewButton("Wide Trigger Button")
	btn.Text = "非常宽的触发按钮文字"
	d := NewDropdown(btn, &MenuItem{Key: "a", Label: "A"})
	d.Trigger = []DropdownTrigger{DropdownClick}
	c, p := ddSetup(t, d, 800, 600, 60, 60)
	anchor := ddFind(c, "button").BoundsInRoot()
	d.Show(p.ctx)
	frame(t, c)
	e := c.Overlay().Entries()[0]
	panel := ddFind(c, "dropdown-menu").BoundsInRoot()
	if anchor.W() <= 80 {
		t.Fatalf("触发按钮应足够宽以验证拉伸，实际 %v", anchor.W())
	}
	if !nearF(panel.W(), anchor.W(), 0.5) || !nearF(e.Size.W, anchor.W(), 0.5) {
		t.Fatalf("panel/entry 宽应为触发宽 %v，实际 panel=%v entry=%v", anchor.W(), panel.W(), e.Size.W)
	}
	row := ddFind(c, "dropdown-item").BoundsInRoot()
	if !nearF(row.W(), panel.W()-8, 0.5) {
		t.Fatalf("行宽应铺满菜单内容宽（panel-8）=%v，实际 %v", panel.W()-8, row.W())
	}
	d.Close()
	frame(t, c)
}

// TestDropdownContextMenu 右键触发：指针点锚 + offset4 + 不拉伸。
func TestDropdownContextMenu(t *testing.T) {
	btn := NewButton("右键区")
	d := NewDropdown(btn, &MenuItem{Key: "a", Label: "Ctx A"}, &MenuItem{Key: "b", Label: "Ctx B"})
	d.Trigger = []DropdownTrigger{DropdownContextMenu}
	var clicked string
	d.OnClick = func(k string) { clicked = k }
	c, _ := ddSetup(t, d, 800, 600, 200, 200)
	anchor := ddFind(c, "button").BoundsInRoot()
	pt := geom.Pt(anchor.Min.X+17, anchor.Min.Y+11)
	ddRightClick(c, pt)
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("右键应打开菜单，count=%d", c.Overlay().Count())
	}
	e := c.Overlay().Entries()[0]
	r := e.PlacedRect()
	if !nearF(r.Min.X, pt.X, 0.5) || !nearF(r.Min.Y, pt.Y+4, 0.5) {
		t.Fatalf("contextMenu 应以指针点为锚（+4 y）：rect=%v pt=%v", r, pt)
	}
	if e.Size.W >= anchor.W() {
		t.Fatalf("contextMenu 不应按触发宽拉伸：entry.W=%v trigger.W=%v", e.Size.W, anchor.W())
	}
	rowA := ddRowByText(c.Overlay().Root(), "Ctx A")
	ddClick(c, rowA.BoundsInRoot().Center())
	frame(t, c)
	if clicked != "a" || c.Overlay().Count() != 0 {
		t.Fatalf("右键菜单项点击应回调并关闭：clicked=%q count=%d", clicked, c.Overlay().Count())
	}
	// 左键点触发元素关闭。
	ddRightClick(c, pt)
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("右键应再次打开")
	}
	ddClick(c, geom.Pt(anchor.Min.X+4, anchor.Min.Y+4))
	frame(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatalf("contextMenu 左键点触发元素应关闭，count=%d", c.Overlay().Count())
	}
}

func ddRowByText(root *scene.Node, text string) *scene.Node {
	n := ddFindText(root, text)
	for n != nil {
		l := n.HitSpec().Label
		if l == "dropdown-item" || l == "dropdown-submenu-title" {
			return n
		}
		n = n.Parent()
	}
	return nil
}

// TestDropdownMenuGeometryAndColors 面板/行/图标/extra/divider/group/选中/危险 视觉。
func TestDropdownMenuGeometryAndColors(t *testing.T) {
	th := theme.Light()
	items := []*MenuItem{
		{Key: "a", Label: "Row A", Icon: "copy"},
		{Key: "b", Label: "Row B", Disabled: true},
		{Key: "c", Label: "Row C", Danger: true},
		{Key: "d", Label: "Row D", Extra: "⌘P"},
		{Divider: true},
		{Key: "g", Label: "Group", Group: true, Children: []*MenuItem{
			{Key: "g1", Label: "Group Child"},
		}},
		{Key: "sel", Label: "Selected Row"},
	}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Selectable = true
	d.DefaultSelectedKeys = []string{"sel"}
	c, p := ddSetup(t, d, 800, 600, 60, 60)
	d.Show(p.ctx)
	frame(t, c)
	panelNode := ddFind(c, "dropdown-menu")
	panel := panelNode.BoundsInRoot()
	if panelNode.Box() == nil || panelNode.Box().Fill.Color != th.Color.Elevated {
		t.Fatalf("面板底应 Elevated %+v，实际 %+v", th.Color.Elevated, panelNode.Box())
	}
	if panelNode.Box().Radius != 8 {
		t.Fatalf("面板圆角=%v，want 8", panelNode.Box().Radius)
	}
	rowA := ddRowByText(c.Overlay().Root(), "Row A")
	rowB := ddRowByText(c.Overlay().Root(), "Row B")
	rowC := ddRowByText(c.Overlay().Root(), "Row C")
	rowD := ddRowByText(c.Overlay().Root(), "Row D")
	rowSel := ddRowByText(c.Overlay().Root(), "Selected Row")
	rA := rowA.BoundsInRoot()
	if !nearF(rA.Min.X, panel.Min.X+4, 0.5) || !nearF(rA.Min.Y, panel.Min.Y+4, 0.5) {
		t.Fatalf("首行应在菜单内距 4 处：row=%v panel=%v", rA, panel)
	}
	if !nearF(rA.W(), panel.W()-8, 0.5) || !nearF(rA.H(), 32, 0.5) {
		t.Fatalf("行尺寸=%v，want 宽 %v 高 32", rA, panel.W()-8)
	}
	rB := rowB.BoundsInRoot()
	if !nearF(rB.Min.Y, rA.Max.Y, 0.5) {
		t.Fatalf("行间应无 gap：A.Bottom=%v B.Top=%v", rA.Max.Y, rB.Min.Y)
	}
	// 图标槽 14x22 + 右距 8（图标 12x12，槽左缘 x=row+12，文本 x=row+12+14+8）。
	icon := ddFindIn(rowA, "icon")
	ib := icon.BoundsInRoot()
	if !nearF(ib.W(), 12, 0.5) || !nearF(ib.H(), 12, 0.5) {
		t.Fatalf("图标尺寸=%v，want 12×12", ib)
	}
	labA := ddFindText(rowA, "Row A")
	lb := labA.BoundsInRoot()
	if !nearF(lb.Min.X, rA.Min.X+12+14+8, 1) {
		t.Fatalf("文本 x=%v，want 行左+34=%v", lb.Min.X, rA.Min.X+34)
	}
	// disabled 文字色 TextDisabled。
	labB := ddFindText(rowB, "Row B")
	if labB.Text().Color != th.Color.TextDisabled {
		t.Fatalf("disabled 文字色=%+v，want TextDisabled", labB.Text().Color)
	}
	if rowB.HitSpec().Cursor != scene.CursorNotAllowed || !rowB.HitSpec().Disabled {
		t.Fatalf("disabled 行光标/命中=%+v", rowB.HitSpec())
	}
	// danger 文字色 Danger。
	labC := ddFindText(rowC, "Row C")
	if labC.Text().Color != th.Color.Danger {
		t.Fatalf("danger 文字色=%+v，want Danger", labC.Text().Color)
	}
	// extra 右对齐 + 12 字号 + 描述色 + 16 前距。
	extra := ddFindText(rowD, "⌘P")
	eb := extra.BoundsInRoot()
	if !nearF(eb.Max.X, rowD.BoundsInRoot().Max.X-12, 1) {
		t.Fatalf("extra 右缘=%v，want 行右-12=%v", eb.Max.X, rowD.BoundsInRoot().Max.X-12)
	}
	if extra.Text().Color != th.Color.TextDescription {
		t.Fatalf("extra 颜色=%+v，want TextDescription", extra.Text().Color)
	}
	// divider：行高 9，线 1px Split。
	div := ddFind(c, "dropdown-divider")
	db := div.BoundsInRoot()
	if !nearF(db.H(), 9, 0.5) {
		t.Fatalf("divider 总高=%v，want 9（4+1+4）", db.H())
	}
	line := div.Children()[0]
	if line.Box() == nil || line.Box().Fill.Color != th.Color.Split || !nearF(line.BoundsInRoot().H(), 1, 0.5) {
		t.Fatalf("divider 线=%+v h=%v", line.Box(), line.BoundsInRoot().H())
	}
	// group 标题 32 高；列表左右缩进 8。
	gt := ddFind(c, "dropdown-group-title")
	gb := gt.BoundsInRoot()
	if !nearF(gb.H(), 32, 0.5) || !nearF(gb.Min.X, panel.Min.X+4, 0.5) {
		t.Fatalf("group title=%v", gb)
	}
	gtText := ddFindText(gt, "Group")
	if gtText.Text().Color != th.Color.TextDescription {
		t.Fatalf("group title 颜色=%+v，want TextDescription", gtText.Text().Color)
	}
	child := ddRowByText(c.Overlay().Root(), "Group Child")
	cb := child.BoundsInRoot()
	if !nearF(cb.Min.X, panel.Min.X+4+8, 0.5) || !nearF(cb.W(), panel.W()-8-16, 0.5) {
		t.Fatalf("group child bounds=%v，want x=panel+12 w=panel-24", cb)
	}
	// 选中行：PrimaryBg 底 + Primary 文字。
	if rowSel.Box() == nil || rowSel.Box().Fill.Color != th.Color.PrimaryBg {
		t.Fatalf("选中行底=%+v，want PrimaryBg", rowSel.Box())
	}
	selText := ddFindText(rowSel, "Selected Row")
	if selText.Text().Color != th.Color.Primary {
		t.Fatalf("选中文字色=%+v，want Primary", selText.Text().Color)
	}
	d.Close()
	frame(t, c)
}

// ── 延迟/浮层交接（PostUI 手工驱动）────────────────────────────────

type ddTestRig struct {
	root   *scene.Node
	host   *overlay.Host
	disp   *input.Dispatcher
	fm     *input.FocusManager
	ctx    *ui.BuildContext
	posted chan func()
}

func newDDTestRig() *ddTestRig {
	const vw, vh = 800, 600
	root := scene.Stack().SetSize2(vw, vh)
	disp := input.NewDispatcher(root)
	fm := input.NewFocusManager(input.NewFocusNode(false))
	fm.Attach(disp)
	host := overlay.New(overlay.Options{
		Viewport: func() geom.Rect { return geom.RectXYWH(0, 0, vw, vh) },
		Focus:    fm,
	})
	host.SetTheme(theme.Default())
	posted := make(chan func(), 8)
	r := &ddTestRig{
		root: root, host: host, disp: disp, fm: fm, posted: posted,
		ctx: &ui.BuildContext{
			Theme: theme.Default(), Focus: fm, Input: disp, Overlay: host,
			Viewport: geom.Size{W: vw, H: vh},
			PostUI:   func(fn func()) { posted <- fn },
		},
	}
	return r
}

func (r *ddTestRig) mount(w ui.Widget) *scene.Node {
	n := w.Build(r.ctx)
	n.SetPositionKeepSize(true)
	n.SetStackPosition(geom.Pt(80, 80))
	r.root.Add(n)
	r.root.Add(r.host.Root())
	r.layout()
	return n
}

func (r *ddTestRig) layout() {
	r.host.Relayout()
	r.root.Layout(scene.TightConstraints(geom.Size{W: 800, H: 600}))
}

func (r *ddTestRig) move(p geom.Point) {
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	r.layout()
}

func ddWaitPosted(t *testing.T, ch chan func()) func() {
	t.Helper()
	select {
	case fn := <-ch:
		return fn
	case <-time.After(2 * time.Second):
		t.Fatal("等待 PostUI 回调超时（定时器未投递）")
		return nil
	}
}

func TestDropdownHoverDelayAndOverlayHandoff(t *testing.T) {
	r := newDDTestRig()
	enter := 12 * time.Millisecond
	leave := 12 * time.Millisecond
	d := NewDropdown(NewButton("触发"), &MenuItem{Key: "a", Label: "甲"}, &MenuItem{Key: "b", Label: "乙"})
	d.MouseEnterDelay = &enter
	d.MouseLeaveDelay = &leave
	var events []bool
	d.OnOpenChange = func(open bool, _ DropdownOpenSource) { events = append(events, open) }
	n := r.mount(d)
	btnP := n.BoundsInRoot().Center()

	r.move(btnP)
	if r.host.Count() != 0 {
		t.Fatal("hover 开层延迟内不应打开")
	}
	showFn := ddWaitPosted(t, r.posted)
	if r.host.Count() != 0 {
		t.Fatal("投递回调执行前不应打开")
	}
	showFn()
	r.layout()
	if r.host.Count() != 1 {
		t.Fatalf("延时回调执行后应打开，count=%d", r.host.Count())
	}
	if len(events) != 1 || !events[0] {
		t.Fatalf("开层回调=%v", events)
	}
	item := ddRowByText(r.root, "甲").BoundsInRoot().Center()
	// 移到菜单项：Child Leave 与浮层 Enter 同事件，浮层 Enter 取消关闭。
	r.move(item)
	r.move(geom.Pt(740, 520)) // 移出菜单 → 排定关闭
	hideFn := ddWaitPosted(t, r.posted)
	if r.host.Count() != 1 {
		t.Fatal("关闭延时回调执行前仍应保持打开")
	}
	r.move(item) // 移回浮层 → 取消失效
	hideFn()
	r.layout()
	if r.host.Count() != 1 {
		t.Fatalf("移入浮层应取消关闭（过期的关闭回调不得生效），count=%d", r.host.Count())
	}
	r.move(geom.Pt(760, 560))
	hideFn2 := ddWaitPosted(t, r.posted)
	hideFn2()
	r.layout()
	if r.host.Count() != 0 {
		t.Fatalf("移出浮层延时后应关闭，count=%d", r.host.Count())
	}
	if len(events) != 2 || events[1] {
		t.Fatalf("关层回调=%v", events)
	}
}

// TestDropdownHoverVisuals hover 原地刷：普通 FillHover / 选中 PrimaryBgHover /
// 危险红底白字 / 禁用无变化；移出恢复。
func TestDropdownHoverVisuals(t *testing.T) {
	th := theme.Light()
	items := []*MenuItem{
		{Key: "a", Label: "Normal"},
		{Key: "c", Label: "Danger", Danger: true},
		{Key: "b", Label: "Disabled", Disabled: true},
		{Key: "s", Label: "Selected"},
	}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Selectable = true
	d.DefaultSelectedKeys = []string{"s"}
	c, p := ddSetup(t, d, 800, 600, 60, 60)
	d.Show(p.ctx)
	frame(t, c)

	hoverRow := func(row *scene.Node) {
		ddMove(c, row.BoundsInRoot().Center())
		frame(t, c)
	}
	// 悬停视觉由槽位局部重建驱动：每次重建后按文本重新取行节点。
	rowA := ddRowByText(c.Overlay().Root(), "Normal")
	hoverRow(rowA)
	rowA = ddRowByText(c.Overlay().Root(), "Normal")
	if rowA.Box() == nil || rowA.Box().Fill.Color != th.Color.FillHover {
		t.Fatalf("普通项 hover 底=%+v，want FillHover", rowA.Box())
	}
	ddMove(c, geom.Pt(700, 520))
	frame(t, c)
	rowA = ddRowByText(c.Overlay().Root(), "Normal")
	if rowA.Box() != nil && rowA.Box().Fill.Color == th.Color.FillHover {
		t.Fatal("普通项移出应恢复无底")
	}

	rowC := ddRowByText(c.Overlay().Root(), "Danger")
	hoverRow(rowC)
	rowC = ddRowByText(c.Overlay().Root(), "Danger")
	if rowC.Box() == nil || rowC.Box().Fill.Color != th.Color.Danger {
		t.Fatalf("danger hover 底=%+v，want Danger", rowC.Box())
	}
	if got := ddFindText(rowC, "Danger").Text().Color; got != th.Color.OnPrimary {
		t.Fatalf("danger hover 文字=%+v，want OnPrimary", got)
	}
	ddMove(c, geom.Pt(700, 520))
	frame(t, c)
	rowC = ddRowByText(c.Overlay().Root(), "Danger")
	if got := ddFindText(rowC, "Danger").Text().Color; got != th.Color.Danger {
		t.Fatalf("danger 移出文字恢复=%+v，want Danger", got)
	}

	rowB := ddRowByText(c.Overlay().Root(), "Disabled")
	before := rowB.Box()
	hoverRow(rowB)
	rowB = ddRowByText(c.Overlay().Root(), "Disabled")
	if rowB.Box() != nil && before != nil && (rowB.Box().Fill.Color != before.Fill.Color) {
		t.Fatalf("disabled hover 不应变色：%+v -> %+v", before, rowB.Box())
	}

	rowS := ddRowByText(c.Overlay().Root(), "Selected")
	hoverRow(rowS)
	rowS = ddRowByText(c.Overlay().Root(), "Selected")
	if rowS.Box() == nil || rowS.Box().Fill.Color != th.Color.PrimaryBgHover {
		t.Fatalf("选中项 hover 底=%+v，want PrimaryBgHover", rowS.Box())
	}
	d.Close()
	frame(t, c)
}

// TestDropdownSingleSelect 单选 selectable：默认选中样式、点另一项替换并关闭。
func TestDropdownSingleSelect(t *testing.T) {
	th := theme.Light()
	items := []*MenuItem{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Selectable = true
	d.DefaultSelectedKeys = []string{"a"}
	var selected []string
	d.OnSelect = func(key string, sel bool) {
		selected = append(selected, key)
	}
	c, p := ddSetup(t, d, 800, 600, 60, 60)
	d.Show(p.ctx)
	frame(t, c)
	rowA := ddRowByText(c.Overlay().Root(), "A")
	if rowA.Box() == nil || rowA.Box().Fill.Color != th.Color.PrimaryBg {
		t.Fatalf("默认选中 A 底=%+v，want PrimaryBg", rowA.Box())
	}
	ddClick(c, ddRowByText(c.Overlay().Root(), "B").BoundsInRoot().Center())
	frame(t, c)
	if len(selected) != 1 || selected[0] != "b" {
		t.Fatalf("OnSelect=%v", selected)
	}
	if c.Overlay().Count() != 0 {
		t.Fatal("单选点击后应关闭")
	}
}

// TestDropdownMultipleSelectable 多选：点项不关闭、状态切换、受控集合只读。
func TestDropdownMultipleSelectable(t *testing.T) {
	th := theme.Light()
	items := []*MenuItem{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Selectable = true
	d.Multiple = true
	var selCalls []string
	d.OnSelect = func(key string, sel bool) {
		selCalls = append(selCalls, key+map[bool]string{true: "+", false: "-"}[sel])
	}
	var menuClose bool
	d.OnOpenChange = func(open bool, source DropdownOpenSource) {
		if !open && source == DropdownSourceMenu {
			menuClose = true
		}
	}
	c, p := ddSetup(t, d, 800, 600, 60, 60)
	d.Show(p.ctx)
	frame(t, c)
	ddClick(c, ddRowByText(c.Overlay().Root(), "A").BoundsInRoot().Center())
	ddMove(c, geom.Pt(700, 520))
	frame(t, c)
	if c.Overlay().Count() != 1 || menuClose {
		t.Fatalf("多选点项不应关闭：count=%d menuClose=%v", c.Overlay().Count(), menuClose)
	}
	rowA := ddRowByText(c.Overlay().Root(), "A")
	if rowA.Box() == nil || rowA.Box().Fill.Color != th.Color.PrimaryBg {
		t.Fatalf("选中 A 底=%+v，want PrimaryBg", rowA.Box())
	}
	ddClick(c, ddRowByText(c.Overlay().Root(), "A").BoundsInRoot().Center())
	ddMove(c, geom.Pt(700, 520))
	frame(t, c)
	rowA = ddRowByText(c.Overlay().Root(), "A")
	if rowA.Box() != nil && rowA.Box().Fill.Color == th.Color.PrimaryBg {
		t.Fatal("再点应取消选中")
	}
	if strings.Join(selCalls, ",") != "a+,a-" {
		t.Fatalf("OnSelect 序列=%v", selCalls)
	}
	// 受控 SelectedKeys：显示集不随点击变化。
	d.SelectedKeys = []string{"a"}
	ddClick(c, ddRowByText(c.Overlay().Root(), "B").BoundsInRoot().Center())
	frame(t, c)
	rowA = ddRowByText(c.Overlay().Root(), "A")
	rowB := ddRowByText(c.Overlay().Root(), "B")
	if rowA.Box() == nil || rowA.Box().Fill.Color != th.Color.PrimaryBg {
		t.Fatalf("受控选中 A 应仍保持主色底：%+v", rowA.Box())
	}
	if rowB.Box() != nil && rowB.Box().Fill.Color == th.Color.PrimaryBg {
		t.Fatal("受控未选 B 不应出现主色底")
	}
	d.Close()
	frame(t, c)
}

// TestDropdownSubmenu 子菜单右侧弹出/点击/禁用/嵌套/父项高亮/根关闭全关。
func TestDropdownSubmenu(t *testing.T) {
	z := time.Duration(0)
	items := []*MenuItem{
		{Key: "a", Label: "Root A"},
		{Key: "sub", Label: "Sub Menu", Children: []*MenuItem{
			{Key: "s1", Label: "Sub One"},
			{Key: "s2", Label: "Sub Two", Children: []*MenuItem{
				{Key: "n1", Label: "Nested One"},
			}},
		}},
		{Key: "dsub", Label: "Disabled Sub", Disabled: true, Children: []*MenuItem{
			{Key: "dx", Label: "Should Not Open"},
		}},
	}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.SubMenuOpenDelay = &z
	d.Selectable = true
	d.SelectedKeys = []string{"s1"}
	var clicks []string
	d.OnClick = func(k string) { clicks = append(clicks, k) }
	c, p := ddSetup(t, d, 900, 700, 60, 60)
	d.Show(p.ctx)
	frame(t, c)
	// 子项被选中 → 父标题文字 Primary。
	title := ddRowByText(c.Overlay().Root(), "Sub Menu")
	if got := ddFindText(title, "Sub Menu").Text().Color; got != theme.Light().Color.Primary {
		t.Fatalf("含选中子项的父标题文字=%+v，want Primary", got)
	}
	// hover 展开子面板：右侧弹出、顶与标题对齐。
	ddMove(c, title.BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 2 {
		t.Fatalf("hover 应展开子面板，count=%d", c.Overlay().Count())
	}
	subPanel := ddFind(c, "dropdown-submenu")
	if subPanel == nil {
		t.Fatal("缺少 dropdown-submenu 面板")
	}
	// hover 触发面板槽位重建（行节点被替换）：按最新行节点取根空间 bounds。
	if cur := ddRowByText(c.Overlay().Root(), "Sub Menu"); cur != nil {
		title = cur
	}
	red := subPanel.BoundsInRoot()
	tb := title.BoundsInRoot()
	if !nearF(red.Min.X, tb.Max.X, 1) || !nearF(red.Min.Y, tb.Min.Y, 0.5) {
		t.Fatalf("子面板应贴标题右侧顶对齐：sub=%v title=%v", red, tb)
	}
	// 点子项 → 回调并关闭根+子面板。
	ddClick(c, ddRowByText(c.Overlay().Root(), "Sub One").BoundsInRoot().Center())
	frame(t, c)
	if len(clicks) != 1 || clicks[0] != "s1" || c.Overlay().Count() != 0 {
		t.Fatalf("点子项：clicks=%v count=%d", clicks, c.Overlay().Count())
	}
	// 禁用子菜单标题不展开。
	d.Show(p.ctx)
	frame(t, c)
	dTitle := ddRowByText(c.Overlay().Root(), "Disabled Sub")
	ddMove(c, dTitle.BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("禁用子菜单不应展开，count=%d", c.Overlay().Count())
	}
	// 嵌套子菜单：root → sub → nested，点嵌套项关闭全部。
	title2 := ddRowByText(c.Overlay().Root(), "Sub Menu")
	ddMove(c, title2.BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 2 {
		t.Fatalf("子面板数=%d, want 2", c.Overlay().Count())
	}
	nestedTitle := ddRowByText(c.Overlay().Root(), "Sub Two")
	ddMove(c, nestedTitle.BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 3 {
		t.Fatalf("嵌套子面板数=%d, want 3", c.Overlay().Count())
	}
	ddClick(c, ddRowByText(c.Overlay().Root(), "Nested One").BoundsInRoot().Center())
	frame(t, c)
	if len(clicks) != 2 || clicks[1] != "n1" || c.Overlay().Count() != 0 {
		t.Fatalf("嵌套点击：clicks=%v count=%d", clicks, c.Overlay().Count())
	}
	// 根关闭时子面板一并关闭。
	d.Show(p.ctx)
	frame(t, c)
	ddMove(c, ddRowByText(c.Overlay().Root(), "Sub Menu").BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 2 {
		t.Fatal("子面板未打开")
	}
	d.Close()
	frame(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatalf("根关闭后子面板应全关，count=%d", c.Overlay().Count())
	}
}

// TestDropdownControlledOpen 受控 open：回调拒绝不改变界面；菜单来源被忽略保持开。
func TestDropdownControlledOpen(t *testing.T) {
	open := false
	items := []*MenuItem{{Key: "1", Label: "One"}, {Key: "2", Label: "Two"}, {Key: "3", Label: "Three"}}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Open = &open
	var srcs []DropdownOpenSource
	d.OnOpenChange = func(next bool, source DropdownOpenSource) {
		srcs = append(srcs, source)
		if source == DropdownSourceTrigger || next {
			open = next
		}
	}
	d.OnClick = func(key string) {
		if key == "3" {
			open = false
		}
	}
	c, _ := ddSetup(t, d, 800, 600, 60, 60)
	trigP := ddFind(c, "button").BoundsInRoot().Center()
	ddClick(c, trigP)
	for i := 0; i < 3; i++ {
		frame(t, c)
	}
	if c.Overlay().Count() != 1 {
		t.Fatalf("受控打开失败：count=%d open=%v", c.Overlay().Count(), open)
	}
	// 项 1：onOpenChange(false, menu) 被忽略 → 保持打开。
	ddClick(c, ddRowByText(c.Overlay().Root(), "One").BoundsInRoot().Center())
	for i := 0; i < 3; i++ {
		frame(t, c)
	}
	if c.Overlay().Count() != 1 || !open {
		t.Fatalf("菜单来源关闭被忽略应保持打开：count=%d open=%v", c.Overlay().Count(), open)
	}
	if len(srcs) < 2 || srcs[len(srcs)-1] != DropdownSourceMenu {
		t.Fatalf("应回调 menu 来源，实际 %v", srcs)
	}
	// 项 3：OnClick 把 open 置 false → 关闭。
	ddClick(c, ddRowByText(c.Overlay().Root(), "Three").BoundsInRoot().Center())
	for i := 0; i < 3; i++ {
		frame(t, c)
	}
	if c.Overlay().Count() != 0 || open {
		t.Fatalf("open=false 后应关闭：count=%d open=%v", c.Overlay().Count(), open)
	}
}

// TestDropdownKeyboardAndFocus autoFocus + ↑↓/Enter/Esc + 焦点归还。
func TestDropdownKeyboardAndFocus(t *testing.T) {
	btn := NewButton("键盘")
	items := []*MenuItem{
		{Key: "a", Label: "A"},
		{Key: "b", Label: "B", Disabled: true},
		{Divider: true},
		{Key: "c", Label: "C"},
	}
	d := NewDropdown(btn, items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.AutoFocus = true
	var clicked []string
	d.OnClick = func(k string) { clicked = append(clicked, k) }
	c, _ := ddSetup(t, d, 800, 600, 60, 60)
	ddClick(c, ddFind(c, "button").BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("未打开")
	}
	if d.focus == nil || !d.focus.Focused() {
		t.Fatalf("autoFocus 应聚焦菜单：focus=%v focused=%v", d.focus, d.focus != nil && d.focus.Focused())
	}
	ddKey(c, input.CodeDown)
	frame(t, c)
	if d.focusKey != "a" {
		t.Fatalf("首次 ↓ 应焦点 A，实际 %q", d.focusKey)
	}
	rowA := ddRowByText(c.Overlay().Root(), "A")
	if rowA.Box() == nil || rowA.Box().Fill.Color != theme.Light().Color.FillHover {
		t.Fatalf("焦点项应有 hover 底：%+v", rowA.Box())
	}
	ddKey(c, input.CodeDown)
	frame(t, c)
	if d.focusKey != "c" {
		t.Fatalf("↓ 应跳过禁用/分隔线到 C，实际 %q", d.focusKey)
	}
	ddKey(c, input.CodeEnter)
	frame(t, c)
	if len(clicked) != 1 || clicked[0] != "c" {
		t.Fatalf("Enter 激活=%v", clicked)
	}
	if c.Overlay().Count() != 0 {
		t.Fatal("Enter 激活后应关闭")
	}
	if btn.focus == nil || !btn.focus.Focused() {
		t.Fatal("关闭后焦点应归还触发按钮")
	}
	// Esc 关闭并归还焦点。
	ddClick(c, ddFind(c, "button").BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("应再次打开")
	}
	ddKey(c, input.CodeEscape)
	frame(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatal("Esc 应关闭")
	}
	if btn.focus == nil || !btn.focus.Focused() {
		t.Fatal("Esc 后焦点应归还触发按钮")
	}
	// autoFocus=false 不主动聚焦菜单。
	d2 := NewDropdown(NewButton("空"), &MenuItem{Key: "a", Label: "A"})
	d2.Trigger = []DropdownTrigger{DropdownClick}
	c2, _ := ddSetup(t, d2, 800, 600, 60, 60)
	ddClick(c2, ddFind(c2, "button").BoundsInRoot().Center())
	frame(t, c2)
	frame(t, c2)
	if d2.focus != nil && d2.focus.Focused() {
		t.Fatal("autoFocus=false 不应聚焦菜单")
	}
}

// TestDropdownButton Dropdown.Button 组合几何/回调/默认 bottomRight/禁用/loading。
func TestDropdownButton(t *testing.T) {
	var leftClicks []int
	var menuClicks []string
	db := NewDropdownButton("操作", &MenuItem{Key: "a", Label: "A"})
	db.OnClick = func() { leftClicks = append(leftClicks, 1) }
	db.OnMenuClick = func(k string) { menuClicks = append(menuClicks, k) }
	db.Trigger = []DropdownTrigger{DropdownClick}
	c, _ := ddSetup(t, db, 900, 700, 80, 80)
	left := ddFind(c, "button")
	right := ddFind(c, "dropdown-trigger")
	if left == nil || right == nil {
		t.Fatalf("缺少左右按钮：left=%v right=%v", left, right)
	}
	lb, rb := left.BoundsInRoot(), right.BoundsInRoot()
	if !nearF(lb.H(), 32, 0.5) || !nearF(rb.H(), 32, 0.5) || !nearF(rb.W(), 32, 0.5) {
		t.Fatalf("按钮几何 left=%v right=%v", lb, rb)
	}
	if !nearF(rb.Min.X, lb.Max.X-1, 0.5) {
		t.Fatalf("左右按钮应重叠 1px：left=%v right=%v", lb, rb)
	}
	lc, rc := left.Box(), right.Box()
	if lc == nil || lc.Corners == nil || lc.Corners.TL != 6 || lc.Corners.BL != 6 || lc.Corners.TR != 0 || lc.Corners.BR != 0 {
		t.Fatalf("左钮分角圆角=%+v", lc)
	}
	if rc == nil || rc.Corners == nil || rc.Corners.TR != 6 || rc.Corners.BR != 6 || rc.Corners.TL != 0 || rc.Corners.BL != 0 {
		t.Fatalf("右钮分角圆角=%+v", rc)
	}
	// 左钮点击回调，不开浮层。
	ddClick(c, lb.Center())
	frame(t, c)
	if len(leftClicks) != 1 || c.Overlay().Count() != 0 {
		t.Fatalf("左钮点击：left=%d overlay=%d", len(leftClicks), c.Overlay().Count())
	}
	// 右钮触发：默认 placement=bottomRight（右缘对齐 + 下方 4）。
	ddClick(c, rb.Center())
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("右钮应打开菜单")
	}
	e := c.Overlay().Entries()[0]
	pr := e.PlacedRect()
	if e.Placed().Placement.String() != "bottom-end" {
		t.Fatalf("Dropdown.Button 默认 placement=%v，want bottom-end", e.Placed().Placement)
	}
	if !nearF(pr.Max.X, rb.Max.X, 0.5) || !nearF(pr.Min.Y, rb.Max.Y+4, 0.5) {
		t.Fatalf("bottomRight 定位=%v，触发=%v", pr, rb)
	}
	ddClick(c, ddRowByText(c.Overlay().Root(), "A").BoundsInRoot().Center())
	frame(t, c)
	if len(menuClicks) != 1 || menuClicks[0] != "a" || c.Overlay().Count() != 0 {
		t.Fatalf("菜单回调=%v count=%d", menuClicks, c.Overlay().Count())
	}

	// disabled：两钮禁用，点击无回调/不开层。
	db2 := NewDropdownButton("禁用")
	db2.Items = []*MenuItem{{Key: "a", Label: "A"}}
	db2.Disabled = true
	db2.Trigger = []DropdownTrigger{DropdownClick}
	leftClicks = nil
	db2.OnClick = func() { leftClicks = append(leftClicks, 1) }
	c2, _ := ddSetup(t, db2, 900, 700, 80, 80)
	l2 := ddFind(c2, "button")
	r2 := ddFind(c2, "dropdown-trigger")
	if !l2.HitSpec().Disabled || !r2.HitSpec().Disabled {
		t.Fatalf("disabled 应作用于两钮：left=%+v right=%+v", l2.HitSpec(), r2.HitSpec())
	}
	ddClick(c2, l2.BoundsInRoot().Center())
	ddClick(c2, r2.BoundsInRoot().Center())
	frame(t, c2)
	if len(leftClicks) != 0 || c2.Overlay().Count() != 0 {
		t.Fatalf("disabled 点击不应生效：left=%d overlay=%d", len(leftClicks), c2.Overlay().Count())
	}

	// loading 只作用于左钮：左钮点击无效，右钮仍可打开。
	db3 := NewDropdownButton("载入")
	db3.Items = []*MenuItem{{Key: "a", Label: "A"}}
	db3.Loading = true
	db3.Trigger = []DropdownTrigger{DropdownClick}
	leftClicks = nil
	db3.OnClick = func() { leftClicks = append(leftClicks, 1) }
	c3, _ := ddSetup(t, db3, 900, 700, 80, 80)
	l3 := ddFind(c3, "button")
	r3 := ddFind(c3, "dropdown-trigger")
	ddClick(c3, l3.BoundsInRoot().Center())
	frame(t, c3)
	if len(leftClicks) != 0 {
		t.Fatal("loading 左钮点击应无效")
	}
	ddClick(c3, r3.BoundsInRoot().Center())
	frame(t, c3)
	if c3.Overlay().Count() != 1 {
		t.Fatalf("loading 时右钮仍应打开菜单，count=%d", c3.Overlay().Count())
	}
}

// TestDropdownThemeFollow 开态主题切换：面板/选中/危险/禁用颜色跟随暗色 token。
func TestDropdownThemeFollow(t *testing.T) {
	items := []*MenuItem{
		{Key: "a", Label: "Normal"},
		{Key: "c", Label: "Danger", Danger: true},
		{Key: "b", Label: "Disabled", Disabled: true},
	}
	d := NewDropdown(NewButton("Trigger"), items...)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Selectable = true
	d.SelectedKeys = []string{"a"}
	c, p := ddSetup(t, d, 800, 600, 60, 60)
	d.Show(p.ctx)
	frame(t, c)
	light := theme.Light()
	if got := ddFind(c, "dropdown-menu").Box().Fill.Color; got != light.Color.Elevated {
		t.Fatalf("亮色面板底=%+v", got)
	}
	c.SetTheme(theme.Dark())
	frame(t, c)
	frame(t, c)
	dark := theme.Dark()
	panel := ddFind(c, "dropdown-menu")
	if panel == nil {
		t.Fatal("切主题后菜单丢失")
	}
	if got := panel.Box().Fill.Color; got != dark.Color.Elevated {
		t.Fatalf("暗色面板底=%+v，want %+v", got, dark.Color.Elevated)
	}
	rowA := ddRowByText(c.Overlay().Root(), "Normal")
	if rowA.Box() == nil || rowA.Box().Fill.Color != dark.Color.PrimaryBg {
		t.Fatalf("暗色选中底=%+v，want PrimaryBg %+v", rowA.Box(), dark.Color.PrimaryBg)
	}
	if got := ddFindText(rowA, "Normal").Text().Color; got != dark.Color.Primary {
		t.Fatalf("暗色选中文字=%+v，want Primary", got)
	}
	rowC := ddRowByText(c.Overlay().Root(), "Danger")
	if got := ddFindText(rowC, "Danger").Text().Color; got != dark.Color.Danger {
		t.Fatalf("暗色危险文字=%+v，want Danger", got)
	}
	rowB := ddRowByText(c.Overlay().Root(), "Disabled")
	if got := ddFindText(rowB, "Disabled").Text().Color; got != dark.Color.TextDisabled {
		t.Fatalf("暗色禁用文字=%+v，want TextDisabled", got)
	}
	d.Close()
	frame(t, c)
}

var _ = theme.Default
var _ = ui.Base{}

func ddWaitOverlayCount(t *testing.T, c *wg.Container, want int, max time.Duration) {
	t.Helper()
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if c.Overlay().Count() == want {
			return
		}
		c.FrameOnce()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待浮层数=%d 超时，实际 %d", want, c.Overlay().Count())
}

// TestDropdownSubmenuPointerHandoffChain 真实指针逐级移入（带定时器延迟）：
// 进入子面板时须取消父级关闭链，三级菜单不能自动关闭。
func TestDropdownSubmenuPointerHandoffChain(t *testing.T) {
	delay := 30 * time.Millisecond
	items := []*MenuItem{
		{Key: "a", Label: "Root A"},
		{Key: "sub", Label: "子菜单", Children: []*MenuItem{
			{Key: "s1", Label: "子项一"},
			{Key: "s2", Label: "子项二", Children: []*MenuItem{
				{Key: "n1", Label: "孙项"},
			}},
		}},
	}
	d := NewDropdown(NewButton("多级"), items...)
	zero := time.Duration(0)
	d.MouseEnterDelay = &zero
	d.SubMenuOpenDelay = &delay
	d.SubMenuCloseDelay = &delay
	d.MouseLeaveDelay = &delay
	c, _ := ddSetup(t, d, 900, 700, 60, 60)
	ddMove(c, ddFind(c, "button").BoundsInRoot().Center())
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("根菜单未打开 count=%d", c.Overlay().Count())
	}
	// 逐级移入：根子菜单标题 → 二级标题 → 三级项，每步等定时器真实落帧。
	title := ddRowByText(c.Overlay().Root(), "子菜单")
	ddMove(c, title.BoundsInRoot().Center())
	ddWaitOverlayCount(t, c, 2, time.Second)

	title2 := ddRowByText(c.Overlay().Root(), "子项二")
	if title2 == nil {
		t.Fatal("二级子菜单标题未出现")
	}
	ddMove(c, title2.BoundsInRoot().Center())
	ddWaitOverlayCount(t, c, 3, time.Second)

	nested := ddRowByText(c.Overlay().Root(), "孙项")
	if nested == nil {
		t.Fatal("三级子菜单项未出现")
	}
	ddMove(c, nested.BoundsInRoot().Center())
	// 停留超过关闭延迟：父级关闭链必须已被子面板 Enter 取消。
	deadline := time.Now().Add(180 * time.Millisecond)
	for time.Now().Before(deadline) {
		c.FrameOnce()
		time.Sleep(10 * time.Millisecond)
	}
	if c.Overlay().Count() != 3 {
		t.Fatalf("移入三级菜单后整链应保持 3 层，实际 %d", c.Overlay().Count())
	}
	if ddFindText(c.Overlay().Root(), "孙项") == nil {
		t.Fatal("三级项在停留后消失（关闭链误触发）")
	}
	// 移出全部浮层 → 根与子面板在延迟后全部关闭。
	ddMove(c, geom.Pt(850, 650))
	deadline = time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) && c.Overlay().Count() > 0 {
		c.FrameOnce()
		time.Sleep(10 * time.Millisecond)
	}
	if c.Overlay().Count() != 0 {
		var labels []string
		c.Scene().Walk(func(n *scene.Node) bool {
			if l := n.HitSpec().Label; l == "dropdown-menu" || l == "dropdown-submenu" {
				labels = append(labels, l)
			}
			return true
		})
		var subKeys []string
		for k, st := range d.subs {
			subKeys = append(subKeys, k)
			_ = st
		}
		t.Fatalf("移出后应关闭全部浮层，实际 %d labels=%v subs=%v handle=%d", c.Overlay().Count(), labels, subKeys, d.handle)
	}
}
