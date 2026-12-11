package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// TestCarouselStep 箭头循环切换：越界回绕。
func TestCarouselStep(t *testing.T) {
	c := NewCarousel([]ui.Widget{&Label{Text: "a"}, &Label{Text: "b"}, &Label{Text: "c"}})
	ctx := dataCtx()

	// 初始 0，右箭头 → 1。
	c.step(1, ctx)
	if c.cur != 1 {
		t.Fatalf("右移后 cur=%d，want 1", c.cur)
	}
	// 继续右移 → 2。
	c.step(1, ctx)
	if c.cur != 2 {
		t.Fatalf("再右移 cur=%d，want 2", c.cur)
	}
	// 越界右移 → 回绕 0。
	c.step(1, ctx)
	if c.cur != 0 {
		t.Fatalf("越界右移 cur=%d，want 0（回绕）", c.cur)
	}
	// 越界左移 → 回绕末尾 2。
	c.step(-1, ctx)
	if c.cur != 2 {
		t.Fatalf("越界左移 cur=%d，want 2（回绕）", c.cur)
	}
}

// TestCarouselFadeState fade 启动后 fading=true，动画推进到位后复位。
func TestCarouselFadeState(t *testing.T) {
	c := NewCarousel([]ui.Widget{&Label{Text: "a"}, &Label{Text: "b"}})
	c.Fade = true
	ctx := dataCtx()

	c.startFade(ctx, 0)
	if !c.fading {
		t.Fatal("startFade 后 fading 应为 true")
	}
	// 非 Fade 时 startFade 不应启动。
	c2 := NewCarousel([]ui.Widget{&Label{Text: "a"}})
	c2.startFade(ctx, 0)
	if c2.fading {
		t.Fatal("Fade=false 时不应启动 fade")
	}
}

// carouselPages 返回树序中的页节点（label carousel-page）。
func carouselPages(root *scene.Node) []*scene.Node {
	var pages []*scene.Node
	root.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "carousel-page" {
			pages = append(pages, n)
		}
		return true
	})
	return pages
}

// TestCarouselFadeCross 验证 fade 为双向交叉：半程两页同显且透明度互补，
// 结束后旧页隐藏、新页不透明；进入页始终叠在旧页之上。
func TestCarouselFadeCross(t *testing.T) {
	c := NewCarousel([]ui.Widget{&Label{Text: "a"}, &Label{Text: "b"}})
	c.Fade = true
	now := time.Duration(0)
	ctx := &ui.BuildContext{
		Theme:    theme.Default(),
		FrameNow: func() time.Duration { return now },
	}
	c.Build(ctx)

	c.step(1, ctx)
	root := c.Build(ctx) // t=0：进入页 opacity 0、旧页 1
	pages := carouselPages(root)
	if len(pages) != 2 {
		t.Fatalf("页节点 = %d，want 2", len(pages))
	}
	// fade 叠放顺序：旧页在前、进入页最后（进入页在上）。
	last := pages[len(pages)-1]
	if !last.Visible() || last.Opacity() != 0 {
		t.Fatalf("t=0 进入页应可见且 opacity=0（实际 v=%v op=%v）", last.Visible(), last.Opacity())
	}
	if !pages[0].Visible() || pages[0].Opacity() != 1 {
		t.Fatalf("t=0 旧页应可见且 opacity=1（实际 v=%v op=%v）", pages[0].Visible(), pages[0].Opacity())
	}

	now = 250 * time.Millisecond
	c.Build(ctx)        // 推进控制器到半程
	root = c.Build(ctx) // 渲染半程值
	pages = carouselPages(root)
	want := carouselEase(0.5)
	if d := pages[0].Opacity() - (1 - want); d > 0.02 || d < -0.02 {
		t.Fatalf("半程旧页 opacity=%v，want %v", pages[0].Opacity(), 1-want)
	}
	if d := pages[len(pages)-1].Opacity() - want; d > 0.02 || d < -0.02 {
		t.Fatalf("半程进入页 opacity=%v，want %v", pages[len(pages)-1].Opacity(), want)
	}

	now = 600 * time.Millisecond
	c.Build(ctx)        // 推进到终点并复位 fading
	root = c.Build(ctx) // 终态
	pages = carouselPages(root)
	if pages[0].Visible() {
		t.Fatal("fade 结束后旧页应隐藏")
	}
	last = pages[len(pages)-1]
	if !last.Visible() || last.Opacity() != 1 {
		t.Fatalf("fade 结束后进入页应可见且 opacity=1（实际 v=%v op=%v）", last.Visible(), last.Opacity())
	}
}

// carouselTestPage 把固定尺寸组件放进可占满容器的页（MountWidget 顶层是
// 紧约束，会拉伸根节点，几何断言需要松约束页）。
type carouselTestPage struct {
	ui.Base
	child ui.Widget
}

func (p *carouselTestPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Stack().SetSize2(600, 300)
	root.Add(p.child.Build(ctx))
	return root
}

// TestCarouselDotsOverlay 验证官方圆点几何：16×3、激活 24、间距 8、
// 底距 12 且覆盖在页内容之上（不占布局高度）。
func TestCarouselDotsOverlay(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 300)
	cr := NewCarousel([]ui.Widget{
		&Label{Text: "a"}, &Label{Text: "b"}, &Label{Text: "c"},
	})
	cr.Width, cr.Height = 480, 160
	c.MountWidget(&carouselTestPage{child: cr})
	for i := 0; i < 2; i++ {
		frame(t, c)
	}

	var root *scene.Node
	var bars []*scene.Node
	c.Scene().Walk(func(n *scene.Node) bool {
		switch n.HitSpec().Label {
		case "carousel":
			root = n
		case "carousel-dot-bar":
			bars = append(bars, n)
		}
		return true
	})
	if root == nil || len(bars) != 3 {
		t.Fatalf("根=%v 圆点数=%d，want 3", root != nil, len(bars))
	}
	rb := root.BoundsInRoot()
	if rb.H() != 160 {
		t.Fatalf("根高=%v，want 160（圆点覆盖不占布局）", rb.H())
	}
	b0 := bars[0].BoundsInRoot()
	b1 := bars[1].BoundsInRoot()
	b2 := bars[2].BoundsInRoot()
	if d := b0.W() - 24; d > 0.5 || d < -0.5 {
		t.Fatalf("激活圆点宽=%v，want 24", b0.W())
	}
	for i, b := range []float32{b1.W(), b2.W()} {
		if d := b - 16; d > 0.5 || d < -0.5 {
			t.Fatalf("非激活圆点[%d]宽=%v，want 16", i, b)
		}
	}
	if d := b0.H() - 3; d > 0.5 || d < -0.5 {
		t.Fatalf("圆点高=%v，want 3", b0.H())
	}
	if gap := b1.Min.X - b0.Max.X; gap < 7.5 || gap > 8.5 {
		t.Fatalf("圆点间距=%v，want 8", gap)
	}
	if bottom := rb.Max.Y - (b0.Min.Y + b0.H()); bottom < 11.5 || bottom > 12.5 {
		t.Fatalf("圆点底距=%v，want 12", bottom)
	}
}

// TestCarouselAutoplayPause 自动轮播按 Autoplay+50ms 推进；悬停暂停、
// 移出恢复（分发路径由探针覆盖，这里验证状态机）。
func TestCarouselAutoplayPause(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 300)
	cr := NewCarousel([]ui.Widget{
		&Label{Text: "a"}, &Label{Text: "b"}, &Label{Text: "c"},
	})
	cr.Autoplay = 20
	cr.Width, cr.Height = 480, 160
	c.MountWidget(cr)
	frame(t, c)
	waitCurrent := func(want int) bool {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if cr.Current() == want {
				return true
			}
			time.Sleep(5 * time.Millisecond)
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		return cr.Current() == want
	}
	if !waitCurrent(1) {
		t.Fatalf("autoplay 未推进：cur=%d", cr.Current())
	}
	cr.setAutoplayPaused(true)
	paused := cr.Current()
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if cr.Current() != paused {
		t.Fatalf("悬停暂停期间仍切页：%d → %d", paused, cr.Current())
	}
	cr.setAutoplayPaused(false)
	if !waitCurrent((paused + 1) % 3) {
		t.Fatalf("移出后未恢复轮播：cur=%d", cr.Current())
	}
}
