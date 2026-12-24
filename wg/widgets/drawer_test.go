package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// drawerRig 是带 overlay/focus/dispatcher 的 Drawer 测试台（视口 800×600）。
type drawerRig struct {
	ctx  *ui.BuildContext
	host *overlay.Host
	root *scene.Node
	disp *input.Dispatcher
	fm   *input.FocusManager
	vw   float32
	vh   float32
}

func newDrawerRig(w, h float32) *drawerRig {
	root := scene.Stack().SetSize2(w, h)
	disp := input.NewDispatcher(root)
	fm := input.NewFocusManager(input.NewFocusNode(false))
	fm.Attach(disp)
	host := overlay.New(overlay.Options{
		Viewport: func() geom.Rect { return geom.RectXYWH(0, 0, w, h) },
		Focus:    fm,
	})
	host.SetTheme(theme.Default())
	root.Add(host.Root())
	return &drawerRig{
		ctx: &ui.BuildContext{
			Theme:    theme.Default(),
			Focus:    fm,
			Input:    disp,
			Overlay:  host,
			Viewport: geom.Size{W: w, H: h},
		},
		host: host, root: root, disp: disp, fm: fm, vw: w, vh: h,
	}
}

func (r *drawerRig) settle() {
	r.root.Layout(scene.TightConstraints(geom.Sz(r.vw, r.vh)))
}

func (r *drawerRig) show(t *testing.T, d *Drawer) {
	t.Helper()
	d.Show(r.ctx)
	if !d.IsOpen() {
		t.Fatal("Drawer 未打开")
	}
	r.settle()
}

func (r *drawerRig) clickAt(p geom.Point) {
	now := time.Now()
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

func (r *drawerRig) hoverAt(p geom.Point) {
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
}

func drawerFind(n *scene.Node, label string) *scene.Node {
	var hit *scene.Node
	n.Walk(func(x *scene.Node) bool {
		if hit == nil && x.HitSpec().Label == label {
			hit = x
			return false
		}
		return true
	})
	return hit
}

func drawerFindAll(n *scene.Node, label string) []*scene.Node {
	var out []*scene.Node
	n.Walk(func(x *scene.Node) bool {
		if x.HitSpec().Label == label {
			out = append(out, x)
		}
		return true
	})
	return out
}

func drawerBounds(t *testing.T, root *scene.Node, label string) geom.Rect {
	t.Helper()
	n := drawerFind(root, label)
	if n == nil {
		t.Fatalf("缺少锚点 %s", label)
	}
	return n.BoundsInRoot()
}

func nearF(a, b, eps float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= eps
}

// TestDrawerDefaultGeometry 验证默认 placement=right / 378 通栏高 / header 57。
func TestDrawerDefaultGeometry(t *testing.T) {
	r := newDrawerRig(800, 600)
	d := NewDrawer("设置", Label{Text: "抽屉内容"})
	if d.Placement != DrawerRight {
		t.Fatalf("默认 placement=%v，want Right", d.Placement)
	}
	r.show(t, d)
	defer d.Close()

	e := r.host.Entries()[0]
	if e.Size.W != 378 || e.Size.H != 600 {
		t.Fatalf("entry Size=%v，want 378×600", e.Size)
	}
	panel := drawerBounds(t, r.root, "drawer-panel")
	if !nearF(panel.W(), 378, 0.5) || !nearF(panel.H(), 600, 0.5) {
		t.Fatalf("panel=%v，want 378×600", panel)
	}
	if !nearF(panel.Min.X, 422, 0.5) || !nearF(panel.Min.Y, 0, 0.5) {
		t.Fatalf("panel 位置=%v，want (422,0)", panel.Min)
	}
	header := drawerBounds(t, r.root, "drawer-header")
	if !nearF(header.H(), 57, 1) {
		t.Fatalf("header 高=%v，want 57", header.H())
	}
	line := drawerBounds(t, r.root, "drawer-header-line")
	if !nearF(line.H(), 1, 0.6) || !nearF(line.Max.Y, header.Max.Y, 0.6) {
		t.Fatalf("header 底线=%v，header=%v", line, header)
	}
	body := drawerBounds(t, r.root, "drawer-body")
	if !nearF(body.Min.Y, header.Max.Y, 0.5) || !nearF(body.H(), 543, 1) {
		t.Fatalf("body=%v，want y=57 h=543", body)
	}
	closeB := drawerBounds(t, r.root, "drawer-close")
	if !nearF(closeB.W(), 24, 0.5) || !nearF(closeB.H(), 24, 0.5) {
		t.Fatalf("close 尺寸=%v，want 24×24", closeB)
	}
	title := drawerBounds(t, r.root, "drawer-title")
	if !nearF(title.Min.X, panel.Min.X+24+24+8, 0.8) {
		t.Fatalf("title x=%v，want panel+56=%v", title.Min.X, panel.Min.X+56)
	}
	if !nearF(closeB.Min.X, panel.Min.X+24, 0.8) {
		t.Fatalf("close x=%v，want panel+24=%v", closeB.Min.X, panel.Min.X+24)
	}
	if drawerFind(r.root, "drawer-footer") != nil {
		t.Fatal("默认不应有 footer")
	}
}

// TestDrawerPlacementAndSize 验证四向贴边、size=large 736、显式 Width/Height 优先。
func TestDrawerPlacementAndSize(t *testing.T) {
	cases := []struct {
		name      string
		placement DrawerPlacement
		size      DrawerSize
		w, h      float32
		wantX     float32
		wantY     float32
		wantW     float32
		wantH     float32
	}{
		{"right", DrawerRight, DrawerSizeDefault, 0, 0, 422, 0, 378, 600},
		{"left", DrawerLeft, DrawerSizeDefault, 0, 0, 0, 0, 378, 600},
		{"top", DrawerTop, DrawerSizeDefault, 0, 0, 0, 0, 800, 378},
		{"bottom", DrawerBottom, DrawerSizeDefault, 0, 0, 0, 222, 800, 378},
		{"right-large", DrawerRight, DrawerSizeLarge, 0, 0, 64, 0, 736, 600},
		{"top-large-explicit-width-height-priority", DrawerTop, DrawerSizeLarge, 0, 300, 0, 0, 800, 300},
		{"right-explicit-width-wins", DrawerRight, DrawerSizeLarge, 400, 0, 400, 0, 400, 600},
		{"bottom-explicit-height-wins", DrawerBottom, DrawerSizeLarge, 0, 200, 0, 400, 800, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newDrawerRig(800, 600)
			d := NewDrawer("T", Label{Text: "c"})
			d.Placement = c.placement
			d.Size = c.size
			d.Width = c.w
			d.Height = c.h
			r.show(t, d)
			defer d.Close()
			panel := drawerBounds(t, r.root, "drawer-panel")
			if !nearF(panel.Min.X, c.wantX, 0.6) || !nearF(panel.Min.Y, c.wantY, 0.6) ||
				!nearF(panel.W(), c.wantW, 0.6) || !nearF(panel.H(), c.wantH, 0.6) {
				t.Fatalf("panel=%v，want x=%v y=%v %vx%v", panel, c.wantX, c.wantY, c.wantW, c.wantH)
			}
		})
	}
}

// TestDrawerHeaderFooterExtra 验证 header 65（extra 32）、footer 内距/线、body 24 内距、模板顺序。
func TestDrawerHeaderFooterExtra(t *testing.T) {
	r := newDrawerRig(800, 600)
	content := nodeFn(func(ctx *ui.BuildContext) *scene.Node {
		l := (&Label{Text: "正文"}).Build(ctx)
		l.SetHit(scene.HitSpec{Label: "drawer-test-body-text"})
		return l
	})
	footer := nodeFn(func(ctx *ui.BuildContext) *scene.Node {
		l := (&Label{Text: "页脚"}).Build(ctx)
		l.SetHit(scene.HitSpec{Label: "drawer-test-footer-text"})
		return l
	})
	extra := &Button{Text: "确定", Size: ui.SizeMedium}
	d := NewDrawer("带额外操作和页脚", content)
	d.Extra = extra
	d.Footer = footer
	r.show(t, d)
	defer d.Close()

	panel := drawerBounds(t, r.root, "drawer-panel")
	header := drawerBounds(t, r.root, "drawer-header")
	if !nearF(header.H(), 65, 1) {
		t.Fatalf("有 extra 时 header 高=%v，want 65", header.H())
	}
	extraB := drawerBounds(t, r.root, "drawer-extra")
	if extraB.W() < 10 || extraB.Min.X < panel.Min.X+panel.W()/2 {
		t.Fatalf("extra 应在右侧，bounds=%v", extraB)
	}
	titleB := drawerBounds(t, r.root, "drawer-title")
	if extraB.Min.X < titleB.Max.X-0.5 {
		t.Fatalf("extra 与 title 重叠: extra=%v title=%v", extraB, titleB)
	}
	if cy := extraB.Center().Y - titleB.Center().Y; cy > 2 || cy < -2 {
		t.Fatalf("extra 与 title 垂直中心差=%v", cy)
	}
	bodyText := drawerBounds(t, r.root, "drawer-test-body-text")
	if !nearF(bodyText.Min.X, panel.Min.X+24, 1) {
		t.Fatalf("body 左内距=%v，want 24", bodyText.Min.X-panel.Min.X)
	}
	if !nearF(bodyText.Min.Y, header.Max.Y+24, 1) {
		t.Fatalf("body 顶内距=%v，want 24", bodyText.Min.Y-header.Max.Y)
	}
	footerB := drawerBounds(t, r.root, "drawer-footer")
	if !nearF(footerB.Max.Y, panel.Max.Y, 0.6) {
		t.Fatalf("footer 应贴面板底: footer=%v panel=%v", footerB, panel)
	}
	fline := drawerBounds(t, r.root, "drawer-footer-line")
	if !nearF(fline.H(), 1, 0.6) || !nearF(fline.Min.Y, footerB.Min.Y, 0.6) {
		t.Fatalf("footer 顶线=%v，footer=%v", fline, footerB)
	}
	ftext := drawerBounds(t, r.root, "drawer-test-footer-text")
	if !nearF(ftext.Min.X, panel.Min.X+16, 1) {
		t.Fatalf("footer 左内距=%v，want 16", ftext.Min.X-panel.Min.X)
	}
	if !nearF(ftext.Min.Y, footerB.Min.Y+1+8, 1.2) {
		t.Fatalf("footer 顶内距=%v，want 8(+1 线)", ftext.Min.Y-footerB.Min.Y)
	}
}

// TestDrawerFooterNullAndTokens 验证 FooterNull 优先与 DrawerTokens 覆盖。
func TestDrawerFooterNullAndTokens(t *testing.T) {
	r := newDrawerRig(800, 600)
	d := NewDrawer("T", Label{Text: "c"})
	d.Footer = Label{Text: "F"}
	d.FooterNull = true
	r.show(t, d)
	if drawerFind(r.root, "drawer-footer") != nil {
		t.Fatal("FooterNull 应隐藏 footer")
	}
	d.Close()
	r.settle()

	zero := float32(0)
	d2 := NewDrawer("T", Label{Text: "c"})
	d2.Footer = Label{Text: "F"}
	d2.Tokens = &DrawerTokens{FooterPaddingBlock: &zero, FooterPaddingInline: &zero}
	r.show(t, d2)
	footerB := drawerBounds(t, r.root, "drawer-footer")
	// 1px 线 + 文本自然高（14×1.5=21），无上下/左右内距。
	if !nearF(footerB.H(), 22, 2) {
		t.Fatalf("Tokens 零内距 footer 高=%v，want ≈22", footerB.H())
	}
	d2.Close()
}

// TestDrawerClosableVariants 验证 closable=false / 无 header 条件 / closeEnd / disabled / 自定义图标。
func TestDrawerClosableVariants(t *testing.T) {
	// closable=false：无 close，但 title 仍渲染 header。
	r := newDrawerRig(800, 600)
	no := false
	d := NewDrawer("T", Label{Text: "c"})
	d.Closable = &no
	r.show(t, d)
	if drawerFind(r.root, "drawer-close") != nil {
		t.Fatal("Closable=false 不应有关闭钮")
	}
	title := drawerBounds(t, r.root, "drawer-title")
	panel := drawerBounds(t, r.root, "drawer-panel")
	if !nearF(title.Min.X, panel.Min.X+24, 0.8) {
		t.Fatalf("无关闭钮 title x=%v，want panel+24", title.Min.X)
	}
	d.Close()
	r.settle()

	// 无 title 且 closable=false：按官方 renderHeader 提前返回 null（extra 也不渲染）。
	d2 := NewDrawer("", Label{Text: "c"})
	d2.Closable = &no
	d2.Extra = &Button{Text: "OK"}
	r.show(t, d2)
	if drawerFind(r.root, "drawer-header") != nil {
		t.Fatal("无 title 且 closable=false 不应渲染 header")
	}
	if drawerFind(r.root, "drawer-extra") != nil {
		t.Fatal("header 为 null 时 extra 不应渲染")
	}
	body := drawerBounds(t, r.root, "drawer-body")
	panel2 := drawerBounds(t, r.root, "drawer-panel")
	if !nearF(body.Min.Y, panel2.Min.Y, 0.5) {
		t.Fatalf("无 header 时 body 应贴面板顶，body=%v", body)
	}
	d2.Close()
	r.settle()

	// closeEnd + disabled + custom icon。
	d3 := NewDrawer("标题", Label{Text: "c"})
	d3.ClosePlacement = DrawerCloseEnd
	d3.CloseDisabled = true
	d3.CloseIcon = "plus"
	r.show(t, d3)
	closeB := drawerBounds(t, r.root, "drawer-close")
	title3 := drawerBounds(t, r.root, "drawer-title")
	if closeB.Center().X < title3.Center().X {
		t.Fatalf("closeEnd 关闭钮应在标题右侧: close=%v title=%v", closeB, title3)
	}
	if hit := drawerFind(r.root, "drawer-close").HitSpec(); !hit.Disabled {
		t.Fatal("CloseDisabled 应置 Disabled 命中")
	}
	if drawerFind(r.root, "drawer-close-icon") == nil {
		t.Fatal("缺少关闭图标节点")
	}
	d3.Close()
}

// TestDrawerClosePaths 验证关闭钮/Esc/遮罩/程序 Close 的 OnClose 次数与 AfterOpenChange。
func TestDrawerClosePaths(t *testing.T) {
	// 1) 关闭钮点击 → OnClose 一次。
	r := newDrawerRig(800, 600)
	onClose, afterTrue, afterFalse := 0, 0, 0
	d := NewDrawer("T", Label{Text: "c"})
	d.OnClose = func() { onClose++ }
	d.AfterOpenChange = func(open bool) {
		if open {
			afterTrue++
		} else {
			afterFalse++
		}
	}
	r.show(t, d)
	if afterTrue != 1 {
		t.Fatalf("AfterOpenChange(true)=%d，want 1", afterTrue)
	}
	closeB := drawerBounds(t, r.root, "drawer-close")
	r.clickAt(closeB.Center())
	r.settle()
	if d.IsOpen() || r.host.Count() != 0 {
		t.Fatal("点关闭钮应关闭抽屉")
	}
	if onClose != 1 || afterFalse != 1 {
		t.Fatalf("OnClose=%d AfterOpenChange(false)=%d，want 1/1", onClose, afterFalse)
	}

	// 2) Esc 关闭 → OnClose 一次。
	r2 := newDrawerRig(800, 600)
	closed2 := 0
	d2 := NewDrawer("T", Label{Text: "c"})
	d2.OnClose = func() { closed2++ }
	r2.show(t, d2)
	if !r2.host.HandleKey(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape}) {
		t.Fatal("Esc 应被浮层消费")
	}
	if d2.IsOpen() || closed2 != 1 {
		t.Fatalf("Esc 关闭: open=%v OnClose=%d", d2.IsOpen(), closed2)
	}

	// 3) 遮罩点击关闭 → OnClose 一次。
	r3 := newDrawerRig(800, 600)
	closed3 := 0
	d3 := NewDrawer("T", Label{Text: "c"})
	d3.OnClose = func() { closed3++ }
	r3.show(t, d3)
	if r3.host.HandlePointer(&input.PointerEvent{Kind: input.PointerDown}, geom.Pt(20, 20)) {
		t.Fatal("遮罩点击应被消费")
	}
	if d3.IsOpen() || closed3 != 1 {
		t.Fatalf("遮罩点击关闭: open=%v OnClose=%d", d3.IsOpen(), closed3)
	}

	// 4) 程序 Close 不触发 OnClose。
	r4 := newDrawerRig(800, 600)
	closed4 := 0
	d4 := NewDrawer("T", Label{Text: "c"})
	d4.OnClose = func() { closed4++ }
	r4.show(t, d4)
	d4.Close()
	if d4.IsOpen() || closed4 != 0 {
		t.Fatalf("程序 Close 不应触发 OnClose: open=%v OnClose=%d", d4.IsOpen(), closed4)
	}
}

// TestDrawerMaskVariants 验证 Mask=false（穿透不关）、MaskClosable=false（消费不关）、Keyboard=false。
func TestDrawerMaskVariants(t *testing.T) {
	// mask=false：不创建遮罩、外点穿透、不关闭。
	r := newDrawerRig(800, 600)
	off, closed := false, 0
	d := NewDrawer("T", Label{Text: "c"})
	d.Mask = &off
	d.OnClose = func() { closed++ }
	r.show(t, d)
	if drawerFind(r.host.Root(), "overlay.mask") != nil {
		t.Fatal("Mask=false 不应创建遮罩")
	}
	if !r.host.HandlePointer(&input.PointerEvent{Kind: input.PointerDown}, geom.Pt(20, 20)) {
		t.Fatal("无遮罩外点应穿透")
	}
	if !d.IsOpen() || closed != 0 {
		t.Fatalf("无遮罩外点不应关闭，open=%v closed=%d", d.IsOpen(), closed)
	}
	d.Close()

	// maskClosable=false：有遮罩、外点消费不关闭。
	r2 := newDrawerRig(800, 600)
	off2 := false
	d2 := NewDrawer("T", Label{Text: "c"})
	d2.MaskClosable = &off2
	r2.show(t, d2)
	if drawerFind(r2.host.Root(), "overlay.mask") == nil {
		t.Fatal("默认应创建遮罩")
	}
	if r2.host.HandlePointer(&input.PointerEvent{Kind: input.PointerDown}, geom.Pt(20, 20)) {
		t.Fatal("maskClosable=false 遮罩应消费点击")
	}
	if !d2.IsOpen() {
		t.Fatal("maskClosable=false 点遮罩不应关闭")
	}
	d2.Close()

	// keyboard=false：Esc 不关闭。
	r3 := newDrawerRig(800, 600)
	off3 := false
	d3 := NewDrawer("T", Label{Text: "c"})
	d3.Keyboard = &off3
	r3.show(t, d3)
	if r3.host.HandleKey(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape}) {
		t.Fatal("Keyboard=false 时 Esc 不应被消费")
	}
	if !d3.IsOpen() {
		t.Fatal("Keyboard=false 时 Esc 不应关闭")
	}
	d3.Close()
}

// TestDrawerLoadingRefresh 验证 loading 5 行骨架屏、保留 footer、Refresh 切换。
func TestDrawerLoadingRefresh(t *testing.T) {
	r := newDrawerRig(800, 600)
	d := NewDrawer("加载中", nodeFn(func(ctx *ui.BuildContext) *scene.Node {
		return (&Label{Text: "加载完成内容"}).Build(ctx)
	}))
	d.Loading = true
	d.Footer = &Button{Text: "确定"}
	r.show(t, d)
	defer d.Close()

	if drawerFind(r.root, "drawer-body-skeleton") == nil {
		t.Fatal("loading=true 应渲染骨架屏")
	}
	if drawerFind(r.root, "drawer-footer") == nil {
		t.Fatal("loading=true 应保留 footer")
	}
	root := r.host.Entries()[0].Content()
	if drawerFind(root, "drawer-title") == nil {
		t.Fatal("loading 应保留 header/title")
	}
	// 内容区不应出现正文（Skeleton 无 Text 节点；footer 按钮有文本）。
	if n := drawerFind(root, "drawer-body"); n != nil {
		hasBodyText := false
		n.Walk(func(x *scene.Node) bool {
			if sp := x.Text(); sp != nil && sp.Src == "加载完成内容" {
				hasBodyText = true
			}
			return true
		})
		if hasBodyText {
			t.Fatal("loading=true 时不应渲染 Content")
		}
	}

	d.Loading = false
	d.Refresh()
	r.settle()
	if drawerFind(r.root, "drawer-body-skeleton") != nil {
		t.Fatal("Refresh 后应移除骨架屏")
	}
	root2 := r.host.Entries()[0].Content()
	if drawerFind(root2, "drawer-body-skeleton") != nil {
		t.Fatal("Refresh 后内容根仍有骨架屏")
	}
	if drawerFind(root, "drawer-body-skeleton") == nil {
		// 旧 root 指针更新检查（Content() 返回新节点）
		_ = root
	}
	if root2 == root {
		t.Fatal("Refresh 应替换内容节点")
	}
	foundText := false
	root2.Walk(func(x *scene.Node) bool {
		if sp := x.Text(); sp != nil && sp.Src == "加载完成内容" {
			foundText = true
		}
		return true
	})
	if !foundText {
		t.Fatal("Refresh 后应渲染 Content")
	}
}

// TestDrawerPush 验证多层抽屉推动父 drawer 与关闭还原。
func TestDrawerPush(t *testing.T) {
	r := newDrawerRig(1200, 800)
	parent := NewDrawer("父抽屉", Label{Text: "p"})
	r.show(t, parent)
	defer parent.Close()

	child := NewDrawer("子抽屉", Label{Text: "c"})
	r.show(t, child)
	defer child.Close()
	if r.host.Count() != 2 {
		t.Fatalf("两层抽屉 overlay=%d，want 2", r.host.Count())
	}
	// 父（DrawerRight）被推动：offset X=-180 → 落位 x = 1200-378-180。
	pe := r.host.Entries()[0]
	if pe.Offset.X != -180 {
		t.Fatalf("父 Offset=%v，want (-180,0)", pe.Offset)
	}
	if !nearF(pe.PlacedRect().Min.X, 1200-378-180, 1) {
		t.Fatalf("父落位 x=%v，want %v", pe.PlacedRect().Min.X, 1200-378-180)
	}
	child.Close()
	r.settle()
	if pe.Offset.X != 0 {
		t.Fatalf("子关闭后父 Offset=%v，want 0", pe.Offset)
	}
	if !nearF(pe.PlacedRect().Min.X, 1200-378, 1) {
		t.Fatalf("子关闭后父落位 x=%v，want %v", pe.PlacedRect().Min.X, 1200-378)
	}

	// Push=false 的父不被推动；自定义距离。
	r2 := newDrawerRig(1200, 800)
	noPush := false
	p2 := NewDrawer("父", Label{Text: "p"})
	p2.Push = &noPush
	r2.show(t, p2)
	c2 := NewDrawer("子", Label{Text: "c"})
	r2.show(t, c2)
	if r2.host.Entries()[0].Offset.X != 0 {
		t.Fatalf("Push=false 父不应被推动: %v", r2.host.Entries()[0].Offset)
	}
	c2.Close()
	p2.Close()

	r3 := newDrawerRig(1200, 800)
	p3 := NewDrawer("父", Label{Text: "p"})
	p3.PushDistance = 100
	r3.show(t, p3)
	c3 := NewDrawer("子", Label{Text: "c"})
	r3.show(t, c3)
	if r3.host.Entries()[0].Offset.X != -100 {
		t.Fatalf("PushDistance=100 父 Offset=%v", r3.host.Entries()[0].Offset)
	}
	c3.Close()
	p3.Close()
}

// TestDrawerFocusAndAutoFocus 验证域内焦点链与 autoFocus=false 保留页面焦点。
func TestDrawerFocusAndAutoFocus(t *testing.T) {
	r := newDrawerRig(800, 600)
	page := input.NewFocusNode(true)
	page.Tag = "page"
	r.fm.Root().AddChild(page)
	r.fm.Focus(page)
	d := NewDrawer("标题", &Button{Text: "内容按钮"})
	r.show(t, d)
	defer d.Close()
	if r.fm.ActiveScope() == nil {
		t.Fatal("Drawer 应激活焦点域")
	}
	if r.fm.Current() == page {
		t.Fatal("默认 autoFocus=true 应把焦点移入抽屉")
	}
	if n := len(r.fm.List()); n < 2 {
		t.Fatalf("域内 Tab 链节点数=%d，want ≥2（关闭钮+内容按钮）", n)
	}
	// 域外节点不被偷焦。
	outside := input.NewFocusNode(true)
	outside.Tag = "outside"
	r.fm.Root().AddChild(outside)
	if r.fm.Focus(outside) {
		t.Fatal("Trap 域应拒绝域外焦点")
	}
	d.Close()
	if r.fm.Current() != page {
		t.Fatalf("关闭后焦点应还原 page，实际 %v", r.fm.Current())
	}

	// autoFocus=false：进入域但保留页面焦点。
	r2 := newDrawerRig(800, 600)
	page2 := input.NewFocusNode(true)
	r2.fm.Root().AddChild(page2)
	r2.fm.Focus(page2)
	no := false
	d2 := NewDrawer("标题", &Button{Text: "内容按钮"})
	d2.AutoFocus = &no
	r2.show(t, d2)
	defer d2.Close()
	if r2.fm.ActiveScope() == nil {
		t.Fatal("autoFocus=false 仍应激活焦点域")
	}
	if r2.fm.Current() != page2 {
		t.Fatalf("autoFocus=false 不应迁移焦点，实际 %v", r2.fm.Current())
	}
}

// TestDrawerCloseHover 验证关闭钮 hover 变色/换底（状态驱动浮层重建）。
func TestDrawerCloseHover(t *testing.T) {
	r := newDrawerRig(800, 600)
	d := NewDrawer("T", Label{Text: "c"})
	r.show(t, d)
	defer d.Close()
	closeNode := drawerFind(r.root, "drawer-close")
	if closeNode == nil {
		t.Fatal("缺少 drawer-close")
	}
	p := closeNode.BoundsInRoot().Center()
	r.hoverAt(p)
	r.settle()
	icon := drawerFind(r.root, "drawer-close-icon")
	if icon == nil {
		t.Fatal("缺少 close icon")
	}
	closeNode = drawerFind(r.root, "drawer-close")
	if b := closeNode.Box(); b == nil || b.Fill.Color.A == 0 {
		t.Fatalf("hover 后关闭钮应有底色: %+v", b)
	}
	// 移出（移到面板外）→ 底色清除。
	r.hoverAt(geom.Pt(10, 10))
	r.settle()
	closeNode = drawerFind(r.root, "drawer-close")
	if b := closeNode.Box(); b != nil && b.Fill.Color.A != 0 {
		t.Fatalf("移出后关闭钮底色应清空: %+v", b)
	}
}
