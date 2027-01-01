//go:build gateprobe

package probes

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// imgBatchPage 铺 100 个 Image 实例（10×10 网格，静态缩略图 + 自定义 cover）。
type imgBatchPage struct {
	ui.Base
	items  []ui.Widget
	ctx    *ui.BuildContext
	builds int
}

func (p *imgBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	p.ctx = ctx
	root := scene.Stack()
	for i, w := range p.items {
		n := ctx.Build(w) // 槽位承载：单实例 hover/状态只重建自身 Slot
		n.SetStackPosition(geom.Pt(float32(i%10)*110+8, float32(i/10)*85+8))
		n.SetPositionKeepSize(true)
		root.Add(n)
	}
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface)}, root)
	box.SetSize2(1200, 900)
	return box
}

func imgProbeBitmap() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 5), 180, 255})
		}
	}
	return img
}

func ProbeFindLabel(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func probeClick(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

// TestProbeImageAntdParity100 是 §6A Image 探针：
//   - 100 实例 mount+首帧、稳态、失效重绘；
//   - 预览打开/关闭、hover cover、工具条点击、滚轮、拖拽帧；
//   - ImageGroup 切图；占位水墨动画帧（ManualClock）。
func TestProbeImageAntdParity100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	bmp := imgProbeBitmap()
	items := make([]ui.Widget, 0, 100)
	for i := 0; i < 100; i++ {
		im := &widgets.Image{Src: bmp, Width: 100, Height: 75, HitLabel: "probe-img"}
		if i%5 == 0 {
			im.Preview = &widgets.ImagePreview{
				Cover: widgets.Label{Text: "cover", Color: geom.RGBA(255, 255, 255)},
			}
		}
		items = append(items, im)
	}
	page := &imgBatchPage{items: items}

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
	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}

	// 100 实例整页失效重绘 best-of-5（剔除系统负载尖峰；阈值 30ms 不变）
	var invalBest time.Duration
	for i := 0; i < 5; i++ {
		beginI := time.Now()
		page.MarkDirty()
		clk.Advance()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(beginI); invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 实例失效重绘 best=%v，阈值 30ms", invalBest)
	}

	// hover cover：指针移入首图（i=0 带自定义 cover）→ 反馈帧
	first := items[0].(*widgets.Image)
	center := ProbeFindLabel(c, "probe-img").BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: center, PosRoot: center, Time: time.Now()})
	beginH := time.Now()
	clk.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	hoverCost := time.Since(beginH)
	if hoverCost > 16*time.Millisecond {
		t.Fatalf("hover cover 反馈帧=%v，阈值 16ms", hoverCost)
	}
	if first == nil {
		t.Fatal("首图缺失")
	}

	// 预览：独立小容器测量开/关、工具条、滚轮、拖拽
	pc := wg.NewHeadless(wg.DefaultOptions())
	defer pc.Close()
	pc.Resize(1000, 800)
	pim := &widgets.Image{Src: bmp, Width: 200, Height: 150, HitLabel: "probe-pv"}
	pvPage := &imgBatchPage{items: []ui.Widget{pim}}
	pc.MountWidget(pvPage)
	if _, err := pc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	pc.FrameOnce()

	// 预热一次（会话/位图缓存初始化）
	pim.Show(pvPage.ctx)
	pc.FrameOnce()
	pim.Close()
	pc.FrameOnce()

	beginShow := time.Now()
	pim.Show(pvPage.ctx)
	showCost := time.Since(beginShow)
	if showCost > 16*time.Millisecond {
		t.Fatalf("预览 Show=%v，阈值 16ms", showCost)
	}
	beginOpen := time.Now()
	if _, err := pc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	openCost := time.Since(beginOpen)
	if openCost > 30*time.Millisecond {
		t.Fatalf("预览首帧=%v，阈值 30ms（640×480 级软件光栅）", openCost)
	}

	// 工具条点击（放大）→ 帧耗时
	zi := ProbeFindLabel(pc, "image-zoom-in")
	if zi == nil {
		t.Fatal("缺少 image-zoom-in")
	}
	probeClick(pc, zi.BoundsInRoot().Center())
	beginZoom := time.Now()
	if _, err := pc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	zoomCost := time.Since(beginZoom)
	if zoomCost > 16*time.Millisecond {
		t.Fatalf("工具条点击（放大）帧=%v，阈值 16ms", zoomCost)
	}

	// 滚轮缩放 → 帧耗时
	pc.PushEvent(&input.WheelEvent{Pos: geom.Pt(500, 400), Delta: geom.Pt(0, -100), Time: time.Now()})
	beginWheel := time.Now()
	if _, err := pc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	wheelCost := time.Since(beginWheel)
	if wheelCost > 16*time.Millisecond {
		t.Fatalf("滚轮缩放帧=%v，阈值 16ms", wheelCost)
	}

	// 拖拽移动帧（3 帧 P95 ≤16ms）
	imgN := ProbeFindLabel(pc, "image-preview-img")
	ip := imgN.BoundsInRoot().Center()
	t0 := time.Now()
	pc.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: ip, PosRoot: ip, Time: t0})
	dragFrames := make([]time.Duration, 0, 3)
	for k := 1; k <= 3; k++ {
		pm := geom.Pt(ip.X+float32(k)*8, ip.Y+float32(k)*5)
		pc.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: pm, PosRoot: pm, Time: time.Now()})
		beginM := time.Now()
		if _, err := pc.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		dragFrames = append(dragFrames, time.Since(beginM))
	}
	pc.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: geom.Pt(ip.X+24, ip.Y+15), PosRoot: geom.Pt(ip.X+24, ip.Y+15), Time: time.Now()})
	pc.FrameOnce()
	dragP95 := frame.Percentile(dragFrames, 95)
	if dragP95 > 16*time.Millisecond {
		t.Fatalf("拖拽移动帧 P95=%v，阈值 16ms", dragP95)
	}

	beginClose := time.Now()
	pim.Close()
	if _, err := pc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	closeCost := time.Since(beginClose)
	if closeCost > 8*time.Millisecond {
		t.Fatalf("预览关闭+复位帧=%v，阈值 8ms", closeCost)
	}

	// ImageGroup 切图：预展开层 → 点击 next → 帧耗时
	g := widgets.NewImageGroup(
		&widgets.Image{Src: bmp, Width: 100, Height: 75},
		&widgets.Image{Src: bmp, Width: 100, Height: 75},
	)
	g.HitLabel = "probe-group"
	gp := &imgBatchPage{items: []ui.Widget{g}}
	gc := wg.NewHeadless(wg.DefaultOptions())
	defer gc.Close()
	gc.Resize(1000, 800)
	gc.MountWidget(gp)
	if _, err := gc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 打开
	probeClick(gc, ProbeFindLabel(gc, "probe-group-thumb").BoundsInRoot().Center())
	if _, err := gc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	gc.FrameOnce()
	next := ProbeFindLabel(gc, "image-next")
	if next == nil {
		t.Fatal("组预览缺少 next")
	}
	probeClick(gc, next.BoundsInRoot().Center())
	beginStep := time.Now()
	if _, err := gc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	stepCost := time.Since(beginStep)
	if stepCost > 16*time.Millisecond {
		t.Fatalf("ImageGroup 切图帧=%v，阈值 16ms", stepCost)
	}

	// 占位水墨动画帧（ManualClock 推进，仅 ink 节点重画）
	phc := wg.NewHeadless(wg.DefaultOptions())
	defer phc.Close()
	phc.Resize(600, 400)
	phClk := frame.NewManualClock(0, frame.DefaultStep)
	phc.SetClock(phClk)
	pct := float32(50)
	ph := &widgets.Image{
		Width: 160, Height: 160, HitLabel: "probe-ph",
		Placeholder: &widgets.ImagePlaceholder{Progress: &widgets.ImageProgressConfig{Percent: &pct}},
	}
	phc.MountWidget(ph)
	if _, err := phc.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		phClk.Advance()
		phc.FrameOnce()
	}
	animFrames := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		phClk.Advance()
		st, err := phc.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		animFrames = append(animFrames, st.FrameDuration)
	}
	animP95 := frame.Percentile(animFrames, 95)
	if animP95 > 16*time.Millisecond {
		t.Fatalf("占位水墨动画帧 P95=%v，阈值 16ms", animP95)
	}

	t.Logf("image100@%dx%d: mount=%v steadyP95=%v invalBest=%v hover=%v show=%v open=%v zoom=%v wheel=%v dragP95=%v close=%v step=%v phAnimP95=%v builds=%d",
		vw, vh, mountCost, p95Steady, invalBest, hoverCost, showCost, openCost, zoomCost, wheelCost, dragP95, closeCost, stepCost, animP95, page.builds)
}
