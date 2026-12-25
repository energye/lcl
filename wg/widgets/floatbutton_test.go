package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	frameclk "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func fbNear(t *testing.T, what string, got, want float32) {
	t.Helper()
	if d := got - want; d > 0.15 || d < -0.15 {
		t.Fatalf("%s = %.2f，期望 %.2f", what, got, want)
	}
}

func fbFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func fbAll(c *wg.Container, label string) []*scene.Node {
	var out []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			out = append(out, n)
		}
		return true
	})
	return out
}

func fbFindText(c *wg.Container, src string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil {
			if sp := n.Text(); sp != nil && sp.Src == src {
				out = n
			}
		}
		return out == nil
	})
	return out
}

// fbStage 挂载一个固定视口 Scroll（舞台），子内容里的 FloatButton 按
// 最近 Scroll 视口右下固定；manual clock 供动画帧推进。
func fbStage(t *testing.T, th *theme.Data, child ui.Widget, w, h float32) (*wg.Container, *Scroll, *frameclk.ManualClock) {
	t.Helper()
	opts := wg.DefaultOptions()
	if th != nil {
		opts.Theme = th
	}
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(700, 600)
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	c.SetClock(clk)
	show := false
	sc := &Scroll{Axis: scene.Vertical, Width: w, Height: h, ShowScrollbar: &show, Child: child}
	c.MountWidget(sc)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	return c, sc, clk
}

func fbFrame(t *testing.T, c *wg.Container, clk *frameclk.ManualClock) {
	t.Helper()
	clk.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
}

func fbMove(t *testing.T, c *wg.Container, p geom.Point) {
	t.Helper()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
}

func fbClick(t *testing.T, c *wg.Container, p geom.Point) {
	t.Helper()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

func TestFloatButtonGeometryAndDefaultIcon(t *testing.T) {
	f := &FloatButton{}
	c, _, _ := fbStage(t, theme.Light(), f, 400, 300)
	root := fbFind(c, "float-button")
	if root == nil {
		t.Fatal("未找到 float-button")
	}
	b := root.BoundsInRoot()
	fbNear(t, "固定 x", b.Min.X, 400-24-40)
	fbNear(t, "固定 y", b.Min.Y, 300-48-40)
	fbNear(t, "宽", b.W(), 40)
	fbNear(t, "高", b.H(), 40)
	// 结构：root(Stack) → body(Flex 40×40) → content(Stack 26×40) → icon 18
	body := root.Children()[0]
	fbNear(t, "body 宽", body.Size().W, 40)
	fbNear(t, "body 高", body.Size().H, 40)
	content := body.Children()[0]
	fbNear(t, "content 宽", content.Size().W, 26)
	fbNear(t, "content 高", content.Size().H, 40)
	icon := fbFind(c, "icon")
	if icon == nil {
		t.Fatal("默认图标缺失")
	}
	fbNear(t, "icon 宽", icon.Size().W, 18)
	fbNear(t, "icon 高", icon.Size().H, 18)
	ib := icon.BoundsInRoot()
	fbNear(t, "icon x", ib.Min.X-b.Min.X, 11)
	fbNear(t, "icon y", ib.Min.Y-b.Min.Y, 11)
}

func TestFloatButtonSquareDescription(t *testing.T) {
	// icon + 两行描述（HELP INFO）：方按钮高 54，描述 32×32 @ (4,20)
	f := &FloatButton{Shape: FloatShapeSquare, Icon: "plus", Description: "HELP INFO"}
	c, _, _ := fbStage(t, theme.Light(), f, 400, 300)
	root := fbFind(c, "float-button")
	b := root.BoundsInRoot()
	fbNear(t, "高", b.H(), 54)
	fbNear(t, "固定 y", b.Min.Y, 300-48-54)
	desc := fbFindText(c, "HELP INFO")
	if desc == nil {
		t.Fatal("未找到描述文本")
	}
	if got := len(desc.Text().Layout.Lines); got != 2 {
		t.Fatalf("HELP INFO 行数 = %d，期望 2", got)
	}
	db := desc.BoundsInRoot()
	fbNear(t, "desc 宽", db.W(), 32)
	fbNear(t, "desc 高", db.H(), 32)
	fbNear(t, "desc x", db.Min.X-b.Min.X, 4)
	fbNear(t, "desc y", db.Min.Y-b.Min.Y, 20)
	icon := fbFind(c, "icon")
	ib := icon.BoundsInRoot()
	fbNear(t, "icon x", ib.Min.X-b.Min.X, 11)
	fbNear(t, "icon y", ib.Min.Y-b.Min.Y, 2)

	// 仅描述（无图标）：方按钮仍 40×40，描述 32×32 @ (4,4)
	f2 := &FloatButton{Shape: FloatShapeSquare, Description: "HELP INFO"}
	c2, _, _ := fbStage(t, theme.Light(), f2, 400, 300)
	root2 := fbFind(c2, "float-button")
	b2 := root2.BoundsInRoot()
	fbNear(t, "仅描述高", b2.H(), 40)
	if fbFind(c2, "icon") != nil {
		t.Fatal("仅描述形态不应渲染图标")
	}
	desc2 := fbFindText(c2, "HELP INFO")
	db2 := desc2.BoundsInRoot()
	fbNear(t, "仅描述 x", db2.Min.X-b2.Min.X, 4)
	fbNear(t, "仅描述 y", db2.Min.Y-b2.Min.Y, 4)

	// 短描述（HELP 单行）：内容收缩宽（约 34.97），图标 y=3、描述 y=22
	f3 := &FloatButton{Shape: FloatShapeSquare, Icon: "plus", Description: "HELP"}
	c3, _, _ := fbStage(t, theme.Light(), f3, 400, 300)
	root3 := fbFind(c3, "float-button")
	b3 := root3.BoundsInRoot()
	fbNear(t, "短描述高", b3.H(), 40)
	desc3 := fbFindText(c3, "HELP")
	if got := len(desc3.Text().Layout.Lines); got != 1 {
		t.Fatalf("HELP 行数 = %d，期望 1", got)
	}
	db3 := desc3.BoundsInRoot()
	fbNear(t, "短描述高", db3.H(), 16)
	content3 := root3.Children()[0].Children()[0]
	fbNear(t, "短描述内容宽", content3.Size().W, desc3.Text().Layout.Size.W+8)
	ib3 := fbFind(c3, "icon").BoundsInRoot()
	fbNear(t, "短描述 icon y", ib3.Min.Y-b3.Min.Y, 3)
	fbNear(t, "短描述 desc y", db3.Min.Y-b3.Min.Y, 22)
}

func TestFloatButtonBadgeGeometry(t *testing.T) {
	cases := []struct {
		name  string
		fb    *FloatButton
		wantX float32
		wantY float32
		wantW float32
		wantH float32
	}{
		{"circle dot", &FloatButton{Badge: &FloatButtonBadge{Dot: true}}, 40 - 5.857864 - 3, 5.857864 - 3, 6, 6},
		{"square dot", &FloatButton{Shape: FloatShapeSquare, Badge: &FloatButtonBadge{Dot: true}}, 40 - 2.343146 - 3, 2.343146 - 3, 6, 6},
		{"count5", &FloatButton{Badge: &FloatButtonBadge{Count: 5}}, 26, -6, 20, 20},
		{"count0 showZero", &FloatButton{Badge: &FloatButtonBadge{Count: 0, ShowZero: true}}, 26, -6, 20, 20},
		{"small count5", &FloatButton{Badge: &FloatButtonBadge{Count: 5, Small: true}}, 40 - 14 + 6, -6, 14, 14},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _, _ := fbStage(t, theme.Light(), tc.fb, 400, 300)
			root := fbFind(c, "float-button")
			badge := fbFind(c, "float-button-badge")
			if badge == nil {
				t.Fatal("未找到角标")
			}
			rb := root.BoundsInRoot()
			bb := badge.BoundsInRoot()
			fbNear(t, "badge x", bb.Min.X-rb.Min.X, tc.wantX)
			fbNear(t, "badge y", bb.Min.Y-rb.Min.Y, tc.wantY)
			fbNear(t, "badge w", bb.W(), tc.wantW)
			fbNear(t, "badge h", bb.H(), tc.wantH)
		})
	}
	// count=123 overflow 999 → "123"；默认 overflow → "99+"；count=0 无 showZero 不渲染
	f := &FloatButton{Badge: &FloatButtonBadge{Count: 123, OverflowCount: 999}}
	c, _, _ := fbStage(t, theme.Light(), f, 400, 300)
	root := fbFind(c, "float-button")
	badge := fbFind(c, "float-button-badge")
	if fbFindText(c, "123") == nil {
		t.Fatal("overflowCount 999 应显示 123")
	}
	if badge.BoundsInRoot().W() < 30 {
		t.Fatalf("123 宽 = %.2f，应 >30", badge.BoundsInRoot().W())
	}
	fbNear(t, "123 x", badge.BoundsInRoot().Min.X-root.BoundsInRoot().Min.X, 46-badge.BoundsInRoot().W())

	f2 := &FloatButton{Badge: &FloatButtonBadge{Count: 123}}
	c2, _, _ := fbStage(t, theme.Light(), f2, 400, 300)
	if fbFindText(c2, "99+") == nil {
		t.Fatal("默认 overflow 99 应显示 99+")
	}
	f3 := &FloatButton{Badge: &FloatButtonBadge{Count: 0}}
	c3, _, _ := fbStage(t, theme.Light(), f3, 400, 300)
	if fbFind(c3, "float-button-badge") != nil {
		t.Fatal("count=0 未 showZero 不应渲染角标")
	}
}

func TestFloatButtonClickDisabledHover(t *testing.T) {
	clicks := 0
	f := &FloatButton{OnClick: func() { clicks++ }}
	c, _, clk := fbStage(t, theme.Light(), f, 400, 300)
	center := fbFind(c, "float-button").BoundsInRoot().Center()
	fbClick(t, c, center)
	fbFrame(t, c, clk)
	if clicks != 1 {
		t.Fatalf("点击回调 = %d，期望 1", clicks)
	}
	// 悬停：Enter 置 hover（重建自身 Slot），Leave 复位
	fbMove(t, c, center)
	fbFrame(t, c, clk)
	if !f.hover {
		t.Fatal("悬停未置 hover 态")
	}
	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Device: input.DeviceMouse, Time: time.Now()})
	fbFrame(t, c, clk)
	if f.hover {
		t.Fatal("移出未清 hover 态")
	}
	// 禁用：吞点击（官方无 disabled 样式）
	f.Disabled = true
	f.MarkDirty()
	fbFrame(t, c, clk)
	center = fbFind(c, "float-button").BoundsInRoot().Center()
	fbClick(t, c, center)
	fbFrame(t, c, clk)
	if clicks != 1 {
		t.Fatalf("禁用后仍触发点击：%d", clicks)
	}
}

func TestFloatButtonTooltipAndNoScrollFallback(t *testing.T) {
	f := &FloatButton{Tooltip: "Documents", TooltipColor: geom.RGBA(22, 119, 255)}
	c, _, clk := fbStage(t, theme.Light(), f, 400, 300)
	center := fbFind(c, "float-button").BoundsInRoot().Center()
	fbMove(t, c, center)
	fbFrame(t, c, clk)
	ov := c.Overlay()
	if ov == nil || ov.Count() != 1 {
		t.Fatalf("悬停应显示 1 个浮层，实际 %v", ov)
	}
	entries := ov.Entries()
	if entries[0].Tag != "tooltip" {
		t.Fatalf("浮层 Tag = %q", entries[0].Tag)
	}
	var tip *scene.Node
	entries[0].Content().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "tooltip" {
			tip = n
			return false
		}
		return true
	})
	if tip == nil || tip.Box() == nil || tip.Box().Fill.Color != geom.RGBA(22, 119, 255) {
		t.Fatalf("tooltip 自定义底色未生效: %+v", tip)
	}
	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Device: input.DeviceMouse, Time: time.Now()})
	fbFrame(t, c, clk)
	if ov.Count() != 0 {
		t.Fatalf("移出后浮层应关闭，实际 %d", ov.Count())
	}

	// 无 Scroll 祖先：流内静态回退，仍产出 40×40 节点
	n := (&FloatButton{}).Build(testCtx())
	n.Layout(scene.Unbounded())
	if n.Size().W != 40 || n.Size().H != 40 {
		t.Fatalf("无 Scroll 回退尺寸 = %+v", n.Size())
	}
}

func TestFloatButtonDarkThemeTokens(t *testing.T) {
	f := &FloatButton{Type: FloatPrimary, Icon: "plus"}
	c, _, _ := fbStage(t, theme.Dark(), f, 400, 300)
	root := fbFind(c, "float-button")
	body := root.Children()[0]
	if root.Box() == nil || body.Box() == nil {
		t.Fatal("根/body 缺少 Box")
	}
	if root.Box().Fill.Color != theme.Dark().Color.Primary {
		t.Fatalf("暗色主色底 = %v", root.Box().Fill.Color)
	}
	if body.Box().Fill.Color != theme.Dark().Color.Primary {
		t.Fatalf("暗色 body 底 = %v", body.Box().Fill.Color)
	}
}

func TestFloatButtonWaveAndContent(t *testing.T) {
	clicks := 0
	f := &FloatButton{OnClick: func() { clicks++ }}
	c, _, clk := fbStage(t, theme.Light(), f, 400, 300)
	center := fbFind(c, "float-button").BoundsInRoot().Center()
	fbClick(t, c, center)
	fbFrame(t, c, clk)
	if clicks != 1 {
		t.Fatalf("点击回调 = %d，期望 1", clicks)
	}
	if f.wave.activeCount() == 0 || fbFind(c, "wave") == nil {
		t.Fatal("点击应产生 antd Button 同款波纹节点")
	}
	// 波纹寿命 1.2s（manual clock 步进）：过期后节点移除。
	for i := 0; i < 90; i++ {
		fbFrame(t, c, clk)
	}
	if f.wave.activeCount() != 0 || fbFind(c, "wave") != nil {
		t.Fatal("波纹过期后应清除")
	}

	// Content（6.7.5 新字段）优先于 Description；两者都兼容。
	f2 := &FloatButton{Shape: FloatShapeSquare, Icon: "file-text", Content: "HELP INFO", Description: "IGNORED"}
	c2, _, _ := fbStage(t, theme.Light(), f2, 400, 300)
	root := fbFind(c2, "float-button")
	fbNear(t, "Content 两行高", root.BoundsInRoot().H(), 54)
	if fbFindText(c2, "HELP INFO") == nil {
		t.Fatal("Content 未渲染")
	}
	if fbFindText(c2, "IGNORED") != nil {
		t.Fatal("Content 非空时不应渲染 Description")
	}
}

func TestFloatButtonBadgeClickable(t *testing.T) {
	clicks := 0
	f := &FloatButton{Badge: &FloatButtonBadge{Count: 5}, OnClick: func() { clicks++ }}
	c, _, clk := fbStage(t, theme.Light(), f, 400, 300)
	root := fbFind(c, "float-button")
	badge := fbFind(c, "float-button-badge")
	if root == nil || badge == nil {
		t.Fatal("未找到按钮/角标")
	}
	rb, bb := root.BoundsInRoot(), badge.BoundsInRoot()
	// 角标溢出按钮根盒的右上角区域：点击/悬停仍归属按钮（antd Badge 在
	// button DOM 内，溢出子节点事件冒泡到按钮）。
	p := geom.Pt(bb.Max.X-2, bb.Center().Y)
	if rb.Contains(p) {
		t.Fatalf("测试点 %v 应在按钮根盒 %v 之外", p, rb)
	}
	fbMove(t, c, p)
	fbFrame(t, c, clk)
	if !f.hover {
		t.Fatal("悬停溢出角标应触发按钮 hover")
	}
	fbClick(t, c, p)
	fbFrame(t, c, clk)
	if clicks != 1 {
		t.Fatalf("点击溢出角标回调 = %d，期望 1", clicks)
	}
}
