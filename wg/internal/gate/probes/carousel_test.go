//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type crCap struct {
	child ui.Widget
	ctx   *ui.BuildContext
}

func (c *crCap) Build(ctx *ui.BuildContext) *scene.Node { c.ctx = ctx; return c.child.Build(ctx) }

// TestProbeCarouselArrowsFade 箭头+fade 首帧 + 切页重绘耗时。
func TestProbeCarouselArrowsFade(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(800, 600)
	cr := widgets.NewCarousel([]ui.Widget{
		&widgets.Label{Text: "A"}, &widgets.Label{Text: "B"}, &widgets.Label{Text: "C"},
	})
	cr.Arrows = true
	cr.Fade = true
	cap := &crCap{child: cr}
	began := time.Now()
	c.MountWidget(cap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(began); elapsed > 50*time.Millisecond {
		t.Fatalf("Carousel mount+首帧=%v，阈值 50ms", elapsed)
	}
	// 切页重绘。
	cr.Next()
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(began); elapsed > 16*time.Millisecond {
		t.Fatalf("Carousel 切页=%v，阈值 16ms", elapsed)
	}
}

// crParityPage 是 100 个 Carousel 的批量页（mix：基本/箭头/fade）。
type crParityPage struct {
	ui.Base
	cars []ui.Widget
}

func (p *crParityPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 4)
	for _, c := range p.cars {
		col.Add(c.Build(ctx))
	}
	return col
}

// TestProbeCarouselParity 是 §6A Carousel antd 对齐轮探针：100 实例挂载、
// 切页/圆点点击/箭头 hover 帧、fade 逐帧、圆点宽度迁移。
func TestProbeCarouselParity(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1000, 900)

	cars := make([]*widgets.Carousel, 0, 100)
	pageWidgets := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		cr := widgets.NewCarousel([]ui.Widget{
			&widgets.Label{Text: "a"}, &widgets.Label{Text: "b"}, &widgets.Label{Text: "c"},
		})
		cr.Width, cr.Height = 200, 80
		switch i % 4 {
		case 1:
			cr.Arrows = true
		case 2:
			cr.Fade = true
		}
		cars = append(cars, cr)
		pageWidgets = append(pageWidgets, cr)
	}
	page := &crParityPage{cars: pageWidgets}

	began := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if cost := time.Since(began); cost > 50*time.Millisecond {
		t.Fatalf("100 实例 mount+首帧=%v，阈值 50ms", cost)
	}
	for i := 0; i < 3; i++ { // 字体/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}

	find := func(label string, index int) *scene.Node {
		var hits []*scene.Node
		c.Scene().Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == label {
				hits = append(hits, n)
			}
			return true
		})
		if len(hits) <= index {
			return nil
		}
		return hits[index]
	}

	// 切页帧：Next → 重建帧。
	base := cars[0]
	base.Next()
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if cost := time.Since(began); cost > 16*time.Millisecond {
		t.Fatalf("切页帧=%v，阈值 16ms", cost)
	}
	if base.Current() != 1 {
		t.Fatalf("切页后 cur=%d，want 1", base.Current())
	}

	// 圆点点击帧 + 宽度迁移（车 0 的第三圆点）。
	dot := find("carousel-dot", 2)
	if dot == nil {
		t.Fatal("未找到圆点命中节点")
	}
	p := dot.BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: p, PosRoot: p, Time: time.Now(),
	})
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: p, PosRoot: p, Time: time.Now().Add(16 * time.Millisecond),
	})
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if cost := time.Since(began); cost > 16*time.Millisecond {
		t.Fatalf("圆点点击帧=%v，阈值 16ms", cost)
	}
	if base.Current() != 2 {
		t.Fatalf("点第三圆点后 cur=%d，want 2", base.Current())
	}

	// 箭头 hover 帧：透明度 0.4 → 1（车 1 的 next）。
	arrow := find("carousel-next", 0)
	if arrow == nil {
		t.Fatal("未找到箭头节点")
	}
	ap := arrow.BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: ap, PosRoot: ap, Time: time.Now(),
	})
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if cost := time.Since(began); cost > 16*time.Millisecond {
		t.Fatalf("箭头 hover 帧=%v，阈值 16ms", cost)
	}
	if got := find("carousel-next", 0); got == nil || got.Opacity() != 1 {
		t.Fatalf("hover 后箭头 opacity=%v，want 1", func() float32 {
			if got == nil {
				return -1
			}
			return got.Opacity()
		}())
	}

	// fade 逐帧：切页后过程帧 ≤16ms，出现过 101 个可见页（旧页+进入页）。
	fadeCar := cars[2]
	fadeCar.Next()
	sawDual, sawMidFade := false, false
	deadline := time.Now().Add(1200 * time.Millisecond)
	for time.Now().Before(deadline) {
		began = time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if cost := time.Since(began); cost > 16*time.Millisecond {
			t.Fatalf("fade 帧=%v，阈值 16ms", cost)
		}
		visible, mid := 0, false
		c.Scene().Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "carousel-page" && n.Visible() {
				visible++
				if n.Opacity() > 0.05 && n.Opacity() < 0.95 {
					mid = true
				}
			}
			return true
		})
		if visible > 100 {
			sawDual = true
		}
		if mid {
			sawMidFade = true
		}
		if sawDual && sawMidFade {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !sawDual || !sawMidFade {
		t.Fatalf("fade 过程未观测到双页/中间透明度（dual=%v mid=%v）", sawDual, sawMidFade)
	}
}
