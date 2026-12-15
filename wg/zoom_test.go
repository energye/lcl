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

// zoomCtxPage 记录 BuildContext（浮层放置测试用）。
type zoomCtxPage struct {
	ui.Base
	ctx *ui.BuildContext
}

func (p *zoomCtxPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	col := scene.Flex(scene.Vertical, 0)
	sp := scene.Box(scene.BoxSpec{})
	sp.SetSize2(120, 60)
	col.Add(sp)
	return col
}

// TestZoomOverlayPlacementDIP 锁定浮层视口契约（DIP）：PlacementTop 居中
// 必须按 DIP 视口宽（客户区 ÷ S）；zoom 后已打开的提示消息随 Relayout
// 重新居中（曾按物理宽当 DIP → 150% 右偏 480 DIP）。
func TestZoomOverlayPlacementDIP(t *testing.T) {
	newEnv := func() (*Container, *zoomCtxPage) {
		c := NewHeadless(DefaultOptions())
		p := &zoomCtxPage{}
		c.Resize(400, 300)
		c.MountWidget(p)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		return c, p
	}
	msgX := func(c *Container) (float32, float32) {
		var n *scene.Node
		c.Walk(func(nd *scene.Node) bool {
			if nd.HitSpec().Label == "message" {
				n = nd
				return false
			}
			return true
		})
		if n == nil {
			t.Fatal("未找到 message 浮层")
		}
		b := n.BoundsInRoot()
		return b.Min.X + b.W()/2, b.W()
	}
	c, p := newEnv()
	defer c.Close()
	m := &widgets.Message{Text: "放置测试", Duration: time.Hour}
	m.Show(p.ctx)
	for i := 0; i < 4; i++ {
		c.TickTime(time.Now().Add(time.Duration(i) * 20 * time.Millisecond))
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	cx1, _ := msgX(c)
	if d := cx1 - 200; d > 2 || d < -2 {
		t.Fatalf("S=1 消息中心 x=%v，期望 200（±2）", cx1)
	}
	// zoom 后已打开的消息必须重新居中到 DIP 视口（400/1.25=320 → 160）。
	c.SetZoom(1.25)
	for i := 0; i < 3; i++ {
		c.TickTime(time.Now().Add(time.Duration(i) * 20 * time.Millisecond))
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	cx2, _ := msgX(c)
	if d := cx2 - 160; d > 2 || d < -2 {
		t.Fatalf("S=1.25 消息中心 x=%v，期望 160（DIP 视口 320 的中线，±2）", cx2)
	}
}

// TestZoomInputBasisFrozen 锁定"手势坐标基准冻结"：指针按下期间输入
// 归一化缩放保持按下时刻基准；全部抬起后恢复当帧缩放。
func TestZoomInputBasisFrozen(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	c.MountWidget(&zoomPage{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	pt := geom.Pt(30, 30)
	down := func() {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: pt, PosRoot: pt, Time: time.Now()})
	}
	up := func() {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: pt, PosRoot: pt, Time: time.Now()})
	}
	down()
	c.SetZoom(1.5)
	if got := c.inputScaleFor(1.5); got != 1 {
		t.Fatalf("拖动期间输入基准=%v，应为按下时的 1（冻结）", got)
	}
	// 双键：抬起一个仍冻结。
	down()
	up()
	if got := c.inputScaleFor(1.5); got != 1 {
		t.Fatalf("仍有一个键按住，输入基准=%v，应保持 1", got)
	}
	up()
	if got := c.inputScaleFor(1.5); got != 1.5 {
		t.Fatalf("全部抬起后输入基准=%v，应恢复当帧缩放 1.5", got)
	}
	// 取消/离开立即解冻。
	down()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Time: time.Now()})
	if got := c.inputScaleFor(1.5); got != 1.5 {
		t.Fatalf("Leave 后输入基准=%v，应恢复 1.5", got)
	}
}
