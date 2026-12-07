package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// scopeReadProbe 在 Build 期间捕获最近滚动作用域（Anchor 的真实用法）。
type scopeReadProbe struct{ scope ui.ScrollScope }

func (p *scopeReadProbe) Build(ctx *ui.BuildContext) *scene.Node {
	p.scope = ctx.Scroll
	return scene.Box(scene.BoxSpec{}).SetSize2(100, 400)
}

func mountScopeRead(t *testing.T, axis scene.Axis, w, h float32) (*wg.Container, *Scroll, *scopeReadProbe) {
	t.Helper()
	p := &scopeReadProbe{}
	sc := &Scroll{Axis: axis, Width: w, Height: h, Child: p}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.MountWidget(sc)
	frame(t, c)
	if p.scope == nil {
		t.Fatal("滚动内容必须读到最近 Scroll 作用域")
	}
	return c, sc, p
}

// TestScrollScopeOffsetAndScrollTo 作用域偏移读写与钳制：
// ScrollTo 与滚轮/拖条同一条 SetScrollOffset 路径，越界钳到 [0,max]。
func TestScrollScopeOffsetAndScrollTo(t *testing.T) {
	c, sc, p := mountScopeRead(t, scene.Vertical, 200, 100)
	if got := p.scope.ScrollOffset(); got != 0 {
		t.Fatalf("初始偏移 = %v，应 0", got)
	}
	p.scope.ScrollTo(150)
	frame(t, c)
	if sc.Offset != 150 || p.scope.ScrollOffset() != 150 {
		t.Fatalf("ScrollTo(150) 后 Offset=%v scope=%v", sc.Offset, p.scope.ScrollOffset())
	}
	if got := sc.view.ScrollOffset(); got != 150 {
		t.Fatalf("视口内容偏移 = %v，应 150", got)
	}
	p.scope.ScrollTo(9999)
	frame(t, c)
	if got := p.scope.ScrollOffset(); got != 300 {
		t.Fatalf("越界应钳到 max=300，实际 %v", got)
	}
	p.scope.ScrollTo(-20)
	frame(t, c)
	if got := p.scope.ScrollOffset(); got != 0 {
		t.Fatalf("负偏移应钳到 0，实际 %v", got)
	}
}

// TestScrollScopeViewportBounds ViewportBoundsInRoot = 可见视口：
// 单轴取自身，Both 取外层横向视口（与 scrollViewport 一致）。
func TestScrollScopeViewportBounds(t *testing.T) {
	// 单轴：包一层 padding，视口矩形必须含祖先偏移。
	p := &scopeReadProbe{}
	sc := &Scroll{Axis: scene.Vertical, Width: 200, Height: 100, Child: p}
	wrapper := &padBox{pad: geom.InLTRB(7, 11, 5, 3), Child: sc}
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 500)
	c.MountWidget(wrapper)
	frame(t, c)
	want := sc.view.BoundsInRoot()
	got := p.scope.ViewportBoundsInRoot()
	if !approx(got.Min.X, want.Min.X) || !approx(got.Min.Y, want.Min.Y) ||
		!approx(got.W(), want.W()) || !approx(got.H(), want.H()) {
		t.Fatalf("Vertical 视口 = %+v，应 %+v", got, want)
	}

	// Both：可见区域是外层横向视口。
	p3 := &scopeReadProbe{}
	sc3 := &Scroll{Axis: scene.Both, Width: 200, Height: 100, Child: p3}
	c3 := wg.NewHeadless(wg.DefaultOptions())
	defer c3.Close()
	c3.Resize(600, 500)
	c3.MountWidget(sc3)
	frame(t, c3)
	want3 := sc3.viewX.BoundsInRoot()
	got3 := p3.scope.ViewportBoundsInRoot()
	if !approx(got3.Min.X, want3.Min.X) || !approx(got3.Min.Y, want3.Min.Y) ||
		!approx(got3.W(), want3.W()) || !approx(got3.H(), want3.H()) {
		t.Fatalf("Both 视口 = %+v，应外层 %+v", got3, want3)
	}
}

// padBox 给子内容加 padding，验证视口矩形不丢祖先偏移。
type padBox struct {
	pad   geom.Insets
	Child ui.Widget
}

func (b *padBox) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(b.pad)
	if b.Child != nil {
		box.Add(b.Child.Build(ctx))
	}
	return box
}
