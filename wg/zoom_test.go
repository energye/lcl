package wg

// 运行时 DPI 缩放（Container.SetZoom）契约：浏览器 zoom 语义——物理窗口
// 不动，DIP 视口 = 客户区 ÷ S；布局/文字/命中自动跟随；帧内合并（拖动
// 60Hz 事件每帧最多一次重建）；往返往返像素等价。

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// zoomPage 是缩放契约页：红命中块 + 若干文字行（重建计数用）。
type zoomPage struct {
	ui.Base
	clicks *int
	builds int
}

func (p *zoomPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 0)
	hit := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(220, 30, 30))})
	hit.SetSize2(120, 40)
	hit.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "zoom-hit", Cursor: scene.CursorPointer})
	clicks := p.clicks
	if ctx.Input != nil && clicks != nil {
		ctx.Input.Set(hit, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if ev.Kind == input.PointerDown {
				*clicks++
			}
			return true
		}})
	}
	col.Add(hit)
	for i := 0; i < 6; i++ {
		col.Add((&widgets.Label{Text: fmt.Sprintf("缩放行 %02d 文本", i+1)}).Build(ctx))
	}
	return col
}

// TestSetZoomBrowserSemantics 锁定 SetZoom 的浏览器语义与命中跟随。
func TestSetZoomBrowserSemantics(t *testing.T) {
	clicks := 0
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	p := &zoomPage{clicks: &clicks}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := c.Zoom(); got != 1 {
		t.Fatalf("初始 Zoom=%v，应为 1", got)
	}
	c.SetZoom(1.5)
	if _, err := c.FrameOnce(); err != nil { // SetZoom 帧内合并：本帧统一执行
		t.Fatal(err)
	}
	if got := c.Zoom(); got != 1.5 {
		t.Fatalf("SetZoom 后 Zoom=%v，应为 1.5", got)
	}
	// 浏览器语义：物理窗口不动 → DIP 视口 = 物理 ÷ S（400/1.5=267, 300/1.5=200）。
	sz := c.Scene().Size()
	if sz.W != 267 || sz.H != 200 {
		t.Fatalf("DIP 视口 %v×%v，期望 267×200（物理 400×300 ÷ 1.5）", sz.W, sz.H)
	}
	// 命中仍按 DIP：点击命中块 DIP 中心必须生效。
	var hit *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "zoom-hit" {
			hit = n
			return false
		}
		return true
	})
	if hit == nil {
		t.Fatal("未找到命中块")
	}
	pt := hit.BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Buttons: input.ButtonLeft, ClickCount: 1, Pos: pt, PosRoot: pt, Time: time.Now(),
	})
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Buttons: input.ButtonLeft, Pos: pt, PosRoot: pt, Time: time.Now(),
	})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("S=1.5 下 DIP 点击命中 %d 次，期望 1", clicks)
	}
	// SetZoom(0) 清除覆盖 → 回落（无 host/opts → 1）。
	c.SetZoom(0)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := c.Zoom(); got != 1 {
		t.Fatalf("SetZoom(0) 后 Zoom=%v，应为 1", got)
	}
}

// TestSetZoomCoalescesPerFrame 锁定帧内合并：一帧内多次 SetZoom 只重建一次。
func TestSetZoomCoalescesPerFrame(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	p := &zoomPage{}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	base := p.builds
	c.SetZoom(1.25)
	c.SetZoom(1.5)
	c.SetZoom(1.75)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.builds != base+1 {
		t.Fatalf("三连 SetZoom 后重建 %d 次（基线 %d），期望 1 次（帧内合并）", p.builds-base, base)
	}
	if got := c.Zoom(); got != 1.75 {
		t.Fatalf("合并后 Zoom=%v，应为最后一次 1.75", got)
	}
}

// TestSetZoomRoundTripPixels 锁定往返像素等价：1→1.5→1 后的画面与
// 全新渲染逐字节一致（浏览器 zoom 语义下缩放不改变稳态像素）。
func TestSetZoomRoundTripPixels(t *testing.T) {
	fresh := func() []byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(400, 300)
		c.MountWidget(&zoomPage{})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		return backingBytes(c.Backing())
	}
	base := fresh()

	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	c.MountWidget(&zoomPage{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	c.SetZoom(1.5)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	c.SetZoom(1)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	got := backingBytes(c.Backing())
	if len(got) != len(base) {
		t.Fatalf("往返后帧字节数 %d ≠ 基线 %d", len(got), len(base))
	}
	for i := range base {
		if got[i] != base[i] {
			t.Fatalf("往返后与全新渲染不一致（首差 @%d）", i)
		}
	}
}
