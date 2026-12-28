//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// iconBatchPage 铺 100 个混合 Icon（三主题/自定义/iconfont/旋转；静态无动画）。
type iconBatchPage struct {
	ui.Base
	items  []ui.Widget
	builds int
}

func (p *iconBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	root := scene.Stack()
	for i, w := range p.items {
		n := w.Build(ctx)
		n.SetStackPosition(geom.Pt(float32(i%20)*40+8, float32(i/20)*40+8)).SetPositionKeepSize(true)
		root.Add(n)
	}
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface)}, root)
	box.SetSize2(840, 300)
	return box
}

// TestProbeIconParity100 是 §6A Icon 探针：
//   - 100 个混合主题/自定义/iconfont 图标 mount+首帧、稳态、整页失效重绘；
//   - 100 个自动旋转 loading（Name=loading 无 Spin）动画帧 P95 与伤害区。
func TestProbeIconParity100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	names := []string{"star", "home", "check-circle", "smile", "heart", "setting", "info-circle", "bell"}
	themes := []widgets.IconTheme{widgets.IconOutlined, widgets.IconFilled, widgets.IconTwoTone}
	custom := &widgets.IconShape{Paths: []widgets.IconPath{
		{D: "M0 0H512V1024H0Z"},
		{D: "M512 0H1024V1024H512Z"},
	}}
	symbols := map[string]widgets.IconShape{
		"icon-symbol": {Paths: []widgets.IconPath{{D: "M64 64H960V960H64Z"}}},
	}
	sources := []widgets.IconfontSource{{ScriptURL: "probe.js", Symbols: symbols}}

	items := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		switch i % 10 {
		case 3:
			items = append(items, &widgets.Icon{Name: "not-exists", Custom: custom, Size: 24})
		case 7:
			items = append(items, &widgets.Iconfont{Type: "icon-symbol", Sources: sources, Size: 24})
		default:
			ic := &widgets.Icon{
				Name:  names[i%len(names)],
				Theme: themes[i%len(themes)],
				Size:  24,
				Rotate: float32((i % 4) * 45),
			}
			if ic.Theme == widgets.IconTwoTone {
				ic.TwoToneColor = []geom.Color{geom.Hex(0xeb2f96)}
			}
			items = append(items, ic)
		}
	}
	page := &iconBatchPage{items: items}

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
	for i := 0; i < 3; i++ { // 路径栅格/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		steady = append(steady, st.FrameDuration)
	}
	var invalBest time.Duration
	var invalAll []time.Duration
	for i := 0; i < 3; i++ {
		beginI := time.Now()
		page.MarkDirty()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginI)
		invalAll = append(invalAll, d)
		if invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 实例失效重绘 best=%v（%v），阈值 30ms", invalBest, invalAll)
	}
	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}

	// ── 100 个自动旋转 loading（Name=loading 无 Spin）动画帧 ──
	spinItems := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		spinItems = append(spinItems, &widgets.Icon{Name: "loading", Size: 24})
	}
	spinPage := &iconBatchPage{items: spinItems}
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(vw, vh)
	clk2 := frame.NewManualClock(0, frame.DefaultStep)
	c2.SetClock(clk2)
	begin2 := time.Now()
	c2.MountWidget(spinPage)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	spinMount := time.Since(begin2)
	clk2.Advance()
	if spinMount > 250*time.Millisecond {
		t.Fatalf("100 spin 实例挂载首帧 %v，阈值 250ms", spinMount)
	}
	for i := 0; i < 2; i++ { // 预热
		if _, err := c2.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk2.Advance()
	}
	spinFrames := make([]time.Duration, 0, 20)
	var maxDamage uint64
	for i := 0; i < 20; i++ {
		st, err := c2.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk2.Advance()
		spinFrames = append(spinFrames, st.FrameDuration)
		if i >= 2 && uint64(st.DamageArea) > maxDamage {
			maxDamage = uint64(st.DamageArea)
		}
	}
	p95Spin := frame.Percentile(spinFrames, 95)
	if p95Spin > 16*time.Millisecond {
		t.Fatalf("100 spin 实例动画帧 P95=%v，阈值 16ms", p95Spin)
	}
	// 动画伤害只落在 100 个 24² 图标（按 DPI backing 倍率+AA 外溢留 4× 逻辑面积上限）。
	if maxDamage > 100*24*24*4 {
		t.Fatalf("100 spin 实例单帧伤害面积 %d > 4×100×24²", maxDamage)
	}
	t.Logf("icon100@%dx%d: mount=%v steadyP95=%v invalBest=%v invalAll=%v rebuilds=%d | spin mount=%v spinP95=%v maxDamage=%d",
		vw, vh, mountCost, p95Steady, invalBest, invalAll, page.builds, spinMount, p95Spin, maxDamage)
}
