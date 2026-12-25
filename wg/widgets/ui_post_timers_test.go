package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/ui"
)

// 组件定时器统一契约（反馈 carousel-dropdown-timer-ui-post）：time.AfterFunc
// 回调只允许经 BuildContext.PostUI 投递，组件/场景状态在 UI 线程修改；
// 定时器 goroutine 直接改场景会与 UI 线程并发读写（TextArea P0 实证）。

// TestCarouselAutoplayPostsToUI 自动轮播切页必须投递到 UI 线程后执行。
func TestCarouselAutoplayPostsToUI(t *testing.T) {
	r := newControlRig()
	posted := make(chan func(), 4)
	r.ctx.PostUI = func(fn func()) { posted <- fn }
	c := NewCarousel([]ui.Widget{&Label{Text: "a"}, &Label{Text: "b"}})
	c.Autoplay = 1
	r.mount(c)
	defer func() {
		if c.autoplay != nil {
			c.autoplay.Stop()
		}
	}()
	select {
	case fn := <-posted:
		if got := c.Current(); got != 0 {
			t.Fatalf("定时器线程直接切页（竞态根因）: cur=%d", got)
		}
		fn()
		if got := c.Current(); got != 1 {
			t.Fatalf("投递回调执行后应切到第 1 页: %d", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("自动轮播未投递到 UI 线程（定时器线程直接执行会与场景并发）")
	}
}

// TestCarouselFadeTickPostsToUI 淡入续帧（递归 AfterFunc）只允许投递到
// UI 线程推进动画；动画期原地改节点透明度，不重建整个 Carousel。
func TestCarouselFadeTickPostsToUI(t *testing.T) {
	r := newControlRig()
	posted := make(chan func(), 4)
	r.ctx.PostUI = func(fn func()) { posted <- fn }
	req := 0
	r.ctx.RequestFrame = func() { req++ }
	var now time.Duration
	r.ctx.FrameNow = func() time.Duration { return now }
	c := NewCarousel([]ui.Widget{&Label{Text: "a"}, &Label{Text: "b"}})
	c.Fade = true
	r.mount(c)
	c.startFade(r.ctx, 0) // fading=true，动画刚开始
	if !c.fading {
		t.Fatal("startFade 后 fading 应为 true")
	}
	c.driveFade() // 一步仍在动画中 → 定时器续帧
	select {
	case fn := <-posted:
		before := c.fadeAnim.Value()
		now = 120 * time.Millisecond
		fn()
		if c.fadeAnim.Value() <= before {
			t.Fatalf("投递回调执行后应推进 fade: %v -> %v", before, c.fadeAnim.Value())
		}
		if req == 0 {
			t.Fatal("fade 续帧应请求下一帧（原地改透明度，不重建组件）")
		}
		if c.Dirty() {
			t.Fatal("fade 续帧应原地改透明度，不得 MarkDirty 重建组件")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("淡入续帧未投递到 UI 线程")
	}
}

// TestDropdownHideTimerPostsToUI 下拉延时隐藏只允许投递，不得在定时器
// 线程直接关闭浮层。
func TestDropdownHideTimerPostsToUI(t *testing.T) {
	r := newControlRig()
	h := overlay.New(overlay.Options{})
	r.ctx.Overlay = h
	posted := make(chan func(), 4)
	r.ctx.PostUI = func(fn func()) { posted <- fn }
	d := NewDropdown(NewButton("更多"), &MenuItem{Key: "a", Label: "操作一"})
	n := r.mount(d)
	p := n.BoundsInRoot().Center()
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer, Pos: p, PosRoot: p})
	if h.Count() != 0 {
		t.Fatalf("hover 开层延迟 150ms：回调执行前不应展开浮层: %d", h.Count())
	}
	select {
	case fn := <-posted:
		fn()
		if h.Count() != 1 {
			t.Fatalf("开层投递回调执行后应展开浮层: %d", h.Count())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("下拉悬停开层延时未投递到 UI 线程")
	}
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Pos: p, PosRoot: p})
	select {
	case fn := <-posted:
		if h.Count() != 1 {
			t.Fatal("定时器线程直接关闭了浮层（竞态根因）")
		}
		fn()
		if h.Count() != 0 {
			t.Fatalf("投递回调执行后应关闭浮层: %d", h.Count())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("下拉隐藏延时未投递到 UI 线程")
	}
}
