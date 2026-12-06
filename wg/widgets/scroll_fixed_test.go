package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// fixedProbe 模拟 Affix 的登记行为：文档流内占位 + 固定层内容 + 阈值，
// 状态跨重建保持（固化 Affixed 是“登记时当前态”的契约）。
type fixedProbe struct {
	before, after float32
	w, h          float32
	top, bottom   *float32
	affixed       bool
	transitions   []bool
	placeholder   *scene.Node
	content       *scene.Node
	afterNode     *scene.Node
	vpInner       geom.Rect
}

func (p *fixedProbe) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	if p.before > 0 {
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(120, p.before))
	}
	p.placeholder = scene.Box(scene.BoxSpec{}).SetSize2(p.w, p.h)
	col.Add(p.placeholder)
	if p.after > 0 {
		p.afterNode = scene.Box(scene.BoxSpec{}).SetSize2(120, p.after)
		col.Add(p.afterNode)
	}
	if ctx.Scroll != nil {
		p.content = scene.Box(scene.BoxSpec{}).SetSize2(p.w, p.h)
		ctx.Scroll.RegisterFixed(ui.FixedItem{
			Placeholder: p.placeholder, Content: p.content,
			OffsetTop: p.top, OffsetBottom: p.bottom,
			Affixed: p.affixed,
			OnChange: func(v bool) {
				p.affixed = v
				p.transitions = append(p.transitions, v)
			},
			Key: p,
		})
	}
	return col
}

func fp(v float32) *float32 { return &v }

func mountFixed(t *testing.T, axis scene.Axis, w, h float32, child ui.Widget) (*wg.Container, *Scroll) {
	t.Helper()
	sc := &Scroll{Axis: axis, Width: w, Height: h, Child: child}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.MountWidget(sc)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	return c, sc
}

func frame(t *testing.T, c *wg.Container) {
	t.Helper()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
}

// scrollTo 驱动真实滚动偏移（与滚轮/拖条同一条 SetScrollOffset 路径）。
func scrollTo(t *testing.T, c *wg.Container, sc *Scroll, v float32) {
	t.Helper()
	sc.Offset = v
	sc.view.SetScrollOffset(v)
	frame(t, c)
}

func approx(a, b float32) bool { d := a - b; return d < 0.5 && d > -0.5 }

// TestScrollFixedTopThreshold 顶部阈值边界：占位顶进入视口 offsetTop 内
// 才固定；越过/等于边界的语义按官方 getFixedTop。
func TestScrollFixedTopThreshold(t *testing.T) {
	p := &fixedProbe{before: 400, after: 600, w: 100, h: 20, top: fp(50)}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, p)
	vp := sc.view.BoundsInRoot()
	if p.affixed || p.content.Visible() {
		t.Fatal("初始占位在阈值外，不应固定")
	}
	scrollTo(t, c, sc, 350) // 占位顶 = 视口顶 + 50（等于边界，不触发）
	if p.affixed {
		t.Fatal("占位顶 == 视口顶+offsetTop 不应固定")
	}
	scrollTo(t, c, sc, 351) // 占位顶 = 视口顶 + 49
	if !p.affixed || !p.content.Visible() {
		t.Fatal("越过阈值应固定并显示固定内容")
	}
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+50) {
		t.Fatalf("固定 y = %v，应 %v", got, vp.Min.Y+50)
	}
	scrollTo(t, c, sc, 500) // 继续滚动：固定项保持原位
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+50) {
		t.Fatalf("滚动中固定 y 漂移 = %v", got)
	}
	if len(p.transitions) != 1 || p.transitions[0] != true {
		t.Fatalf("回调序列 = %v，应 [true]", p.transitions)
	}
	scrollTo(t, c, sc, 0)
	if p.affixed || p.content.Visible() {
		t.Fatal("回滚应还原")
	}
	if len(p.transitions) != 2 || p.transitions[1] != false {
		t.Fatalf("回滚回调序列 = %v", p.transitions)
	}
}

// TestScrollFixedBottomThreshold 底部阈值边界：占位底越过视口底-offsetBottom
// 时吸底，滚回后还原。
func TestScrollFixedBottomThreshold(t *testing.T) {
	p := &fixedProbe{before: 900, after: 600, w: 100, h: 20, bottom: fp(100)}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, p)
	vp := sc.view.BoundsInRoot()
	if !p.affixed || !p.content.Visible() {
		t.Fatal("占位在视口下方，应吸底固定")
	}
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, vp.Max.Y-100-20) {
		t.Fatalf("吸底 y = %v，应 %v", got, vp.Max.Y-100-20)
	}
	scrollTo(t, c, sc, 820) // 占位底 = 视口底-100（等于边界，不触发）
	if p.affixed {
		t.Fatal("占位底 == 视口底-offsetBottom 不应吸底")
	}
	scrollTo(t, c, sc, 819) // 占位底 = 视口底-99
	if !p.affixed {
		t.Fatal("占位底越过阈值应吸底")
	}
	scrollTo(t, c, sc, 900)
	if p.affixed {
		t.Fatal("滚过占位后应还原")
	}
}

// TestScrollFixedDefaults 默认语义：双 nil 顶部按 0；只设 offsetBottom 时
// 顶部不判定；双设时顶部优先。
func TestScrollFixedDefaults(t *testing.T) {
	// 双 nil → 顶部 0。
	p := &fixedProbe{before: 400, after: 600, w: 100, h: 20}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, p)
	scrollTo(t, c, sc, 400) // 占位顶 = 视口顶（等于 0 边界）
	if p.affixed {
		t.Fatal("双 nil 在占位顶未过视口顶时不应固定")
	}
	scrollTo(t, c, sc, 401)
	if !p.affixed {
		t.Fatal("双 nil 占位顶越过视口顶应固定")
	}
	c.Close()

	// 只设 offsetBottom → 顶部禁用。
	p2 := &fixedProbe{before: 0, after: 600, w: 100, h: 20, bottom: fp(100)}
	c2, sc2 := mountFixed(t, scene.Vertical, 300, 200, p2)
	scrollTo(t, c2, sc2, 50) // 占位顶已越过视口顶；底部条件不成立
	if p2.affixed {
		t.Fatal("只设 offsetBottom 时顶部判定必须关闭")
	}
	c2.Close()

	// 双设且同时满足 → 顶部优先。
	p3 := &fixedProbe{before: 400, after: 600, w: 100, h: 20, top: fp(50), bottom: fp(1000)}
	c3, sc3 := mountFixed(t, scene.Vertical, 300, 200, p3)
	vp := sc3.view.BoundsInRoot()
	// 初始即同时满足：占位在下方（底部条件）且顶部阈值未到 → 底部生效。
	if !p3.affixed {
		t.Fatal("初始应满足底部条件")
	}
	if got := p3.content.BoundsInRoot().Min.Y; !approx(got, vp.Max.Y-1000-20) {
		t.Fatalf("双阈值应先按底部生效: y=%v", got)
	}
	scrollTo(t, c3, sc3, 360) // 顶部条件也满足 → 顶部优先
	if got := p3.content.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+50) {
		t.Fatalf("双阈值同时满足应顶部优先: y=%v", got)
	}
}

// TestScrollFixedNestedViewport 嵌套 Scroll：内层固定项按内层视口结算，
// 外层滚动时整体跟随。
func TestScrollFixedNestedViewport(t *testing.T) {
	p := &fixedProbe{before: 100, after: 300, w: 80, h: 20, top: fp(30)}
	inner := &Scroll{Axis: scene.Vertical, Width: 200, Height: 100, Child: p}
	outer := &Scroll{Axis: scene.Vertical, Width: 300, Height: 200,
		Child: &multiWidget{parts: []ui.Widget{
			&labelSpacer{h: 50}, inner,
		}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 500)
	c.MountWidget(outer)
	frame(t, c)
	if p.affixed {
		t.Fatal("内层未滚动前不应固定")
	}
	p.vpInner = inner.view.BoundsInRoot()
	inner.Offset = 80
	inner.view.SetScrollOffset(80)
	frame(t, c)
	if !p.affixed {
		t.Fatal("内层越过阈值应固定")
	}
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, p.vpInner.Min.Y+30) {
		t.Fatalf("嵌套固定 y = %v，应内层视口顶+30 = %v", got, p.vpInner.Min.Y+30)
	}
	// 外层滚动：整个内层滚出视口，固定项随视口移动（targetRect 跟随语义）。
	outer.Offset = 25
	outer.view.SetScrollOffset(25)
	frame(t, c)
	vp2 := inner.view.BoundsInRoot()
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, vp2.Min.Y+30) {
		t.Fatalf("外层滚动后固定 y = %v，应 %v", got, vp2.Min.Y+30)
	}
}

// labelSpacer 是固定高度的占位行。
type labelSpacer struct{ h float32 }

func (s *labelSpacer) Build(*ui.BuildContext) *scene.Node {
	return scene.Box(scene.BoxSpec{}).SetSize2(120, s.h)
}

// TestScrollFixedPlaceholderKeepsSpace 固定/还原不改变流内占位与兄弟位置。
func TestScrollFixedPlaceholderKeepsSpace(t *testing.T) {
	p := &fixedProbe{before: 400, after: 600, w: 100, h: 20, top: fp(50)}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, p)
	phY0 := p.placeholder.BoundsInRoot().Min.Y - sc.view.BoundsInRoot().Min.Y
	afterY0 := p.afterNode.BoundsInRoot().Min.Y
	scrollTo(t, c, sc, 360)
	scrollTo(t, c, sc, 0)
	if got := p.placeholder.BoundsInRoot().Min.Y - sc.view.BoundsInRoot().Min.Y; !approx(got, phY0) {
		t.Fatalf("占位位置漂移: %v → %v", phY0, got)
	}
	if got := p.afterNode.BoundsInRoot().Min.Y; !approx(got, afterY0) {
		t.Fatalf("兄弟位置漂移: %v → %v", afterY0, got)
	}
}

// TestScrollFixedResize 视口尺寸变化后重新结算（替代 ResizeObserver）。
func TestScrollFixedResize(t *testing.T) {
	p := &fixedProbe{before: 900, after: 600, w: 100, h: 20, bottom: fp(100)}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, p)
	vp := sc.view.BoundsInRoot()
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, vp.Max.Y-100-20) {
		t.Fatalf("初始吸底 y = %v", got)
	}
	sc.Height = 300
	sc.MarkDirty()
	frame(t, c)
	vp2 := sc.view.BoundsInRoot()
	if got := p.content.BoundsInRoot().Min.Y; !approx(got, vp2.Max.Y-100-20) {
		t.Fatalf("resize 后吸底 y = %v，应 %v", got, vp2.Max.Y-100-20)
	}
}
