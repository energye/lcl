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

// avatarBatchPage 是 100 个 Avatar（混合圆/方/图标/文本缩放/图片）+ 组
// 的批量页。嵌 ui.Base：深层 Avatar 的 MarkDirty 经 InvalidateRoot 置根脏。
type avatarBatchPage struct {
	ui.Base
	avatars []ui.Widget
	builds  int
}

func (p *avatarBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	for _, a := range p.avatars {
		col.Add(a.Build(ctx))
	}
	return col
}

// TestProbeAvatar100 是 §6A Avatar 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、单实例失效重绘、组尾项浮层打开链路。
func TestProbeAvatar100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: uint8(80 + x*2), G: 100, B: 200, A: 255})
		}
	}
	avatars := make([]ui.Widget, 0, 101)
	var first *widgets.Avatar
	for i := 0; i < 100; i++ {
		var av *widgets.Avatar
		switch i % 5 {
		case 0:
			av = &widgets.Avatar{Icon: "user", SizePreset: widgets.AvatarSizeLarge}
		case 1:
			av = &widgets.Avatar{Text: "张", SizePreset: widgets.AvatarSizeLarge}
		case 2:
			av = &widgets.Avatar{Text: "USER", Size: 40} // 完整文本 + gap 缩放路径
		case 3:
			av = &widgets.Avatar{Text: "A", Shape: widgets.AvatarShapeSquare, SizePreset: widgets.AvatarSizeLarge}
		default:
			av = &widgets.Avatar{Src: img, SizePreset: widgets.AvatarSizeLarge}
		}
		if first == nil {
			first = av
		}
		avatars = append(avatars, av)
	}
	avatars = append(avatars, &widgets.AvatarGroup{
		Children: []ui.Widget{
			&widgets.Avatar{Text: "a"}, &widgets.Avatar{Text: "b"},
			&widgets.Avatar{Text: "c"}, &widgets.Avatar{Text: "d"},
		},
		Max: 2,
	})
	page := &avatarBatchPage{avatars: avatars}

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
	for i := 0; i < 3; i++ { // 字体/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	// 稳态帧（无脏源）。
	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		steady = append(steady, st.FrameDuration)
	}

	// 单实例失效重绘：MarkDirty → InvalidateRoot → 整页重建一帧。
	invalBegin := time.Now()
	first.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	invalCost := time.Since(invalBegin)
	if invalCost > 30*time.Millisecond {
		t.Fatalf("单实例失效重绘 %v，阈值 30ms", invalCost)
	}

	// 组尾项浮层打开：真实指针 Enter → 浮层首帧（§6A 浮层开 ≤16ms）。
	var tail *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "avatar" && probeTextAll(n) == "+2" {
			tail = n
			return false
		}
		return true
	})
	if tail == nil {
		t.Fatal("未找到组尾项 +2")
	}
	b := tail.BoundsInRoot()
	pt := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	buildsBefore := page.builds
	openBegin := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
	openDeadline := time.Now().Add(2 * time.Second)
	for c.Overlay().Count() == 0 && time.Now().Before(openDeadline) {
		time.Sleep(5 * time.Millisecond)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}
	openCost := time.Since(openBegin)
	if c.Overlay().Count() != 1 {
		t.Fatalf("尾项浮层未打开: count=%d", c.Overlay().Count())
	}
	if openCost > 16*time.Millisecond {
		t.Fatalf("浮层打开耗时 %v，阈值 16ms", openCost)
	}
	// 浮层内容 = 2 个隐藏成员（c/d）。
	var hidden int
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "avatar" && n != tail {
			txt := probeTextAll(n)
			if txt == "c" || txt == "d" {
				hidden++
			}
		}
		return true
	})
	if hidden != 2 {
		t.Fatalf("浮层隐藏成员 = %d，应 2", hidden)
	}

	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	t.Logf("avatar100@%dx%d: mount=%v steadyP95=%v inval=%v popoverOpen=%v rebuilds=%d",
		vw, vh, mountCost, p95Steady, invalCost, openCost, page.builds-buildsBefore)
}

// probeTextAll 拼接子树全部文本（隐藏成员断言）。
func probeTextAll(n *scene.Node) string {
	var sb []byte
	var walk func(*scene.Node)
	walk = func(nd *scene.Node) {
		if nd.Kind() == scene.KindText && nd.Text() != nil {
			sb = append(sb, nd.Text().Src...)
		}
		for _, ch := range nd.Children() {
			walk(ch)
		}
	}
	walk(n)
	return string(sb)
}
