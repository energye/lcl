//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// fbBatchPage 是 100 个混合 FloatButton 实例（单按钮/方形描述/角标/
// circle·square 组/菜单组/BackTop）嵌在一个 1200×900 的 Scroll 视口内，
// 每个实例有独立贴边位置避免完全重叠。嵌 ui.Base：深层 MarkDirty 经
// InvalidateRoot 置根脏。
type fbBatchPage struct {
	ui.Base
	items  []ui.Widget
	builds int
}

func (p *fbBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	show := false
	sc := &widgets.Scroll{
		Axis: scene.Vertical, Width: 1200, Height: 900, ShowScrollbar: &show,
		Child: ui.WidgetFunc(func(c *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 0)
			for _, it := range p.items {
				col.Add(c.Build(it))
			}
			return col
		}),
	}
	return ctx.Build(sc)
}

func fbPtr(v float32) *float32 { return &v }

// TestProbeFloatButton100 是 §6A FloatButton 探针：满屏 100 实例混合形态。
// 覆盖 mount+首帧、稳态帧、100 项全量失效重绘、菜单开合 0.3s 动画帧。
func TestProbeFloatButton100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	menuOpen := false
	var menuGroup *widgets.FloatButtonGroup
	items := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		col, row := i%10, i/10
		end := float32(20 + col*110)
		bot := float32(20 + row*85)
		child := func(k int, icon string) *widgets.FloatButton {
			return &widgets.FloatButton{Icon: icon, Badge: &widgets.FloatButtonBadge{Count: k}}
		}
		var w ui.Widget
		switch col {
		case 0:
			g := &widgets.FloatButtonGroup{
				Trigger: widgets.FloatGroupTriggerClick, Type: widgets.FloatPrimary,
				Icon: "customer-service", InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
				Children: []ui.Widget{
					&widgets.FloatButton{Icon: "plus"},
					&widgets.FloatButton{Icon: "comment"},
				},
			}
			if menuGroup == nil {
				menuGroup = g
				g.Open = &menuOpen
			}
			w = g
		case 1:
			w = &widgets.FloatButtonBackTop{
				VisibilityHeight: fbPtr(0), ShowProgress: true, InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
				Type: widgets.FloatPrimary,
			}
		case 2:
			w = &widgets.FloatButtonBackTop{
				VisibilityHeight: fbPtr(0), InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
				Type: widgets.FloatPrimary,
			}
		case 3, 4:
			w = &widgets.FloatButtonGroup{
				Shape: widgets.FloatShapeCircle, InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
				Children: []ui.Widget{child(1, "plus"), child(2, "minus")},
			}
		case 5, 6:
			w = &widgets.FloatButtonGroup{
				Shape: widgets.FloatShapeSquare, InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
				Children: []ui.Widget{child(3, "plus"), child(4, "minus")},
			}
		case 7:
			w = &widgets.FloatButton{
				Shape: widgets.FloatShapeSquare, Icon: "file-text", Description: "HELP INFO",
				InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
			}
		case 8:
			w = &widgets.FloatButton{
				Type: widgets.FloatPrimary, Icon: "plus",
				Badge:    &widgets.FloatButtonBadge{Count: i},
				InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
			}
		default:
			w = &widgets.FloatButton{
				Icon: "edit", Badge: &widgets.FloatButtonBadge{Dot: true},
				InsetEnd: fbPtr(end), InsetBottom: fbPtr(bot),
			}
		}
		items = append(items, w)
	}
	page := &fbBatchPage{items: items}

	begin := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 250*time.Millisecond {
		t.Fatalf("100 实例挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ {
		clk.Advance()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}

	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		clk.Advance()
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		steady = append(steady, st.FrameDuration)
	}

	// 单实例失效重绘（hover/click 只重建目标 Slot；含角标+阴影重录）。
	var invalBest time.Duration
	var invalAll []time.Duration
	targetFB, _ := items[8].(*widgets.FloatButton)
	for k := 0; k < 3; k++ {
		targetFB.Badge = &widgets.FloatButtonBadge{Count: 100 + k}
		targetFB.MarkDirty()
		beginI := time.Now()
		clk.Advance()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		d := time.Since(beginI)
		invalAll = append(invalAll, d)
		if invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("单实例失效重绘 best=%v（%v），阈值 30ms", invalBest, invalAll)
	}
	if page.builds != 1 {
		t.Fatalf("100 实例局部重建不应重建根页壳: builds=%d", page.builds)
	}

	// 菜单开合动画帧（0.3s，20 帧开 + 20 帧关）。
	anim := make([]time.Duration, 0, 40)
	runFrames := func() {
		for i := 0; i < 20; i++ {
			clk.Advance()
			beginF := time.Now()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			anim = append(anim, time.Since(beginF))
		}
	}
	menuOpen = true
	menuGroup.MarkDirty()
	clk.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	runFrames()
	menuOpen = false
	menuGroup.MarkDirty()
	clk.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	runFrames()

	p95Steady := frame.Percentile(steady, 95)
	p95Anim := frame.Percentile(anim, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	if p95Anim > 16*time.Millisecond {
		t.Fatalf("菜单动画帧 P95=%v，阈值 16ms（%v）", p95Anim, anim)
	}
	t.Logf("floatbutton100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v animP95=%v animAll=%v rebuilds=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, p95Anim, anim, page.builds)
}
