package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	wframe "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/host"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// scrollPausePage 是"滚动视口 + Ticker 动画画布"的最小页面：用于回归
// 暂停后滚动往返（blit/局部脏帧）把圆角填充弄丢的缓存污染问题。
type scrollPausePage struct {
	ui.Base
	fast, mid, slow *ui.Controller
	canvas          *scene.Node
	ctx             *ui.BuildContext
	running         bool
}

func (p *scrollPausePage) tick(now time.Duration) {
	if !p.running {
		return
	}
	for _, c := range []*ui.Controller{p.fast, p.mid, p.slow} {
		if c.Animating() {
			c.Step(now)
		}
		if !c.Animating() {
			c.SetValue(0)
			c.Forward(now)
		}
	}
	if p.canvas != nil {
		p.canvas.MarkNeedsPaint()
	}
}

func (p *scrollPausePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	if p.fast == nil {
		p.fast = ui.NewController(100*time.Millisecond, theme.EaseOut)
		p.mid = ui.NewController(200*time.Millisecond, theme.EaseOut)
		p.slow = ui.NewController(300*time.Millisecond, theme.EaseOut)
	}
	canvas := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		for i, c := range []*ui.Controller{p.fast, p.mid, p.slow} {
			y := float32(10 + i*46)
			track := geom.RectXYWH(0, y, sz.W, 24)
			cv.FillRRect(track, 12, render.Fill(geom.RGBA(210, 215, 225)))
			cv.Save()
			cv.ClipRRect(track, 12)
			if w := sz.W * c.Value(); w > 0 {
				cv.FillRRect(geom.RectXYWH(0, y, w, 24), 12, render.Fill(geom.RGBA(70, 130, 220)))
			}
			cv.Restore()
		}
	}).SetSize2(430, 148)
	p.canvas = canvas
	col := scene.Flex(scene.Vertical, 8)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(430, 140))
	card := scene.Box(scene.BoxSpec{}).SetSize2(470, 180)
	card.Add(canvas)
	col.Add(card)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(430, 1200))
	scroll := &Scroll{Axis: scene.Vertical, Width: 700, Height: 450}
	scroll.Child = scrollPauseContent(func(*ui.BuildContext) *scene.Node { return col })
	if p.running {
		ctx.Ticker(p, p.tick)
	}
	root := scene.Box(scene.BoxSpec{}, scroll.Build(ctx))
	root.SetPadding(geom.InLTRB(24, 16, 24, 16))
	return root
}

type scrollPauseContent func(*ui.BuildContext) *scene.Node

func (f scrollPauseContent) Build(ctx *ui.BuildContext) *scene.Node { return f(ctx) }

func (p *scrollPausePage) play() {
	p.running = true
	for _, c := range []*ui.Controller{p.fast, p.mid, p.slow} {
		c.SetValue(0)
		c.Forward(ui.Now(p.ctx))
	}
	p.ctx.Ticker(p, p.tick)
	p.ctx.RequestFrame()
}

func (p *scrollPausePage) stop() {
	p.running = false
	p.ctx.Ticker(p, nil)
	p.ctx.InvalidateRoot()
}

func bluePixels(pix []uint32, w int, r geom.Rect) int {
	n := 0
	for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
		for x := int(r.Min.X); x < int(r.Max.X); x++ {
			px := pix[y*w+x]
			r8, g8, b8 := (px>>16)&0xff, (px>>8)&0xff, px&0xff
			if r8 < 120 && g8 > 100 && b8 > 180 {
				n++
			}
		}
	}
	return n
}

// TestScrollRoundTripKeepsPausedAnimation 暂停动画后滚出/滚回：暂停帧的
// 圆角填充必须原样保留（空 scissor 帧不得污染圆角蒙版缓存）。
func TestScrollRoundTripKeepsPausedAnimation(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(800, 600)
	clk := wframe.NewManualClock(0, wframe.DefaultStep)
	c.SetClock(clk)
	p := &scrollPausePage{}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	step := func(n int) {
		for i := 0; i < n; i++ {
			clk.Advance()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.play()
	step(9) // 循环中段
	p.stop()
	step(3)
	b := c.Backing()
	r := p.canvas.BoundsInRoot().Intersect(b.Bounds())
	if r.IsEmpty() || bluePixels(b.Pix(), b.W(), r) == 0 {
		t.Fatal("暂停帧缺失填充")
	}
	snap := append([]uint32(nil), b.Pix()...)
	wheel := func(notch float32, n int) {
		for i := 0; i < n; i++ {
			c.PushEvent(&input.WheelEvent{
				Pos:   geom.Pt(400, 300),
				Delta: geom.Pt(0, -notch*host.WheelStep),
				Time:  time.Now(),
			})
			step(1)
		}
	}
	wheel(-3, 4) // 滚出可视区
	wheel(3, 4)  // 滚回
	step(2)
	if got := bluePixels(b.Pix(), b.W(), r); got == 0 {
		t.Fatal("滚动往返后暂停帧填充消失（圆角蒙版缓存被空 scissor 帧污染）")
	}
	bad := 0
	for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
		for x := int(r.Min.X); x < int(r.Max.X); x++ {
			i := y*b.W() + x
			if b.Pix()[i] != snap[i] {
				bad++
			}
		}
	}
	if bad != 0 {
		t.Fatalf("滚动往返后暂停帧有 %d 个像素变化", bad)
	}
}
