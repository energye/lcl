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
		// 走 ctx.Build：每个 Carousel 拥有独立 Slot（真实组件使用形态）。
		// 直接 c.Build(ctx) 会把 100 个组件都挂到页面根槽，单车轮切页
		// MarkDirty 会误触发整页重建，测量结果失真。
		col.Add(ctx.Build(c))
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

	// 切页帧：Next → 重建帧。墙钟单拍在门禁尾部负载下会被调度尖峰
	// 打穿（2026-12-14 实测 25.4ms vs 16ms）；沿用 Button/Collapse 的
	// best-of-3 口径（阈值不变）。两页轮转：3 次 Next 终态仍为 1。
	base := cars[0]
	var switchBest time.Duration
	afterFirst := -1
	for round := 0; round < 3; round++ {
		base.Next()
		if round == 0 {
			afterFirst = base.Current()
		}
		began = time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if cost := time.Since(began); round == 0 || cost < switchBest {
			switchBest = cost
		}
	}
	if switchBest > 16*time.Millisecond {
		t.Fatalf("切页帧 best=%v，阈值 16ms", switchBest)
	}
	if afterFirst != 1 {
		t.Fatalf("切页后 cur=%d，want 1", afterFirst)
	}

	// 圆点点击帧 + 宽度迁移（车 0 的第三圆点）。
	dot := find("carousel-dot", 2)
	if dot == nil {
		t.Fatal("未找到圆点命中节点")
	}
	p := dot.BoundsInRoot().Center()
	// 圆点点击帧同样 best-of-3（三次点同一圆点，终态 cur=2 不变）。
	var dotBest time.Duration
	for round := 0; round < 3; round++ {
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
		if cost := time.Since(began); round == 0 || cost < dotBest {
			dotBest = cost
		}
	}
	if dotBest > 16*time.Millisecond {
		t.Fatalf("圆点点击帧 best=%v，阈值 16ms", dotBest)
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
	//
	// 测量口径：每轮按帧序记录 FrameOnce 耗时，3 轮逐帧槽取最优（过滤
	// OS 调度尖峰，保留每个动画阶段的真实最坏成本），再对各槽取最大与
	// 16ms 预算比较；结构断言（双页/中间透明度）每轮都必须观测到。轮间
	// 落定回静止态，避免上一轮动画污染下一轮。
	fadeCar := cars[2]
	var fadeRounds [][]time.Duration
	for round := 0; round < 3; round++ {
		fadeCar.Next()
		var roundFrames []time.Duration
		sawDual, sawMidFade := false, false
		deadline := time.Now().Add(1200 * time.Millisecond)
		for time.Now().Before(deadline) {
			began = time.Now()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			roundFrames = append(roundFrames, time.Since(began))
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
			t.Fatalf("fade 过程未观测到双页/中间透明度（round=%d dual=%v mid=%v）", round, sawDual, sawMidFade)
		}
		fadeRounds = append(fadeRounds, roundFrames)
		// 落定本轮 fade（500ms 动画 + 余量），再进下一轮。
		for i := 0; i < 30; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	minLen := len(fadeRounds[0])
	for _, round := range fadeRounds[1:] {
		if len(round) < minLen {
			minLen = len(round)
		}
	}
	if minLen == 0 {
		t.Fatal("fade 未采集到帧样本")
	}
	var fadeWorst time.Duration
	for i := 0; i < minLen; i++ {
		best := fadeRounds[0][i]
		for _, round := range fadeRounds[1:] {
			if round[i] < best {
				best = round[i]
			}
		}
		if best > fadeWorst {
			fadeWorst = best
		}
	}
	if fadeWorst > 16*time.Millisecond {
		t.Fatalf("fade 逐帧槽最优最大值=%v（best-of-3 逐槽），阈值 16ms", fadeWorst)
	}
	t.Logf("fade 逐帧槽最优最大=%v（%d 槽 × 3 轮）", fadeWorst, minLen)
}
