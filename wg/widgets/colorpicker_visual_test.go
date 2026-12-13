package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// cpVisualPage 是像素测试宿主页。
type cpVisualPage struct {
	ui.Base
	ctx   *ui.BuildContext
	child ui.Widget
}

func (p *cpVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	holder := scene.Stack()
	holder.Add(p.child.Build(ctx))
	return holder
}

func cpVisualRig(t *testing.T, cp *ColorPicker) (*wg.Container, *ui.BuildContext) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 700)
	page := &cpVisualPage{child: cp}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	return c, page.ctx
}

// TestColorPickerTriggerPixels 触发框真实栅格：32 盒、#D9D9D9 边、
// #1677FF 色块、hover #4096FF、开态主色边+2px controlOutline 环。
func TestColorPickerTriggerPixels(t *testing.T) {
	cp := NewColorPicker()
	c, _ := cpVisualRig(t, cp)
	img := c.Backing()
	if img == nil {
		t.Fatal("无帧缓冲")
	}
	b := cp.Node().BoundsInRoot()
	if b.W() != 32 || b.H() != 32 {
		t.Fatalf("触发盒=%v×%v，应 32×32", b.W(), b.H())
	}
	// 右边框（1px）中心。
	bx := int(b.Max.X) - 1
	by := int(b.Center().Y)
	if r, g, bb := pxRGB(img, bx, by); !near(r, 0xD9, 3) || !near(g, 0xD9, 3) || !near(bb, 0xD9, 3) {
		t.Fatalf("边框色=(%d,%d,%d)，应 #D9D9D9", r, g, bb)
	}
	// 色块中心。
	cx, cy := int(b.Center().X), int(b.Center().Y)
	if r, g, bb := pxRGB(img, cx, cy); !near(r, 0x16, 3) || !near(g, 0x77, 3) || !near(bb, 0xFF, 3) {
		t.Fatalf("色块色=(%d,%d,%d)，应 #1677FF", r, g, bb)
	}
	// hover：边框转 #4096FF。
	p := b.Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	frame(t, c)
	if r, g, bb := pxRGB(img, bx, by); !near(r, 0x40, 4) || !near(g, 0x96, 4) || !near(bb, 0xFF, 4) {
		t.Fatalf("hover 边框色=(%d,%d,%d)，应 #4096FF", r, g, bb)
	}
	// 点击开面板：边框主色 + 外 2px controlOutline 环（页面底合成 ≈221,235,246）。
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(10 * time.Millisecond)})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(20 * time.Millisecond)})
	frame(t, c)
	frame(t, c)
	if !cp.IsOpen() {
		t.Fatal("点击应开面板")
	}
	img = c.Backing()
	if r, g, bb := pxRGB(img, bx, by); !near(r, 0x16, 4) || !near(g, 0x77, 4) || !near(bb, 0xFF, 4) {
		t.Fatalf("开态边框色=(%d,%d,%d)，应 #1677FF", r, g, bb)
	}
	ringX := int(b.Max.X) + 1
	// 页面底 #F5F5F5（主题 colorBgLayout）上合成 controlOutline(.1) ≈ (221,235,246)。
	if r, g, bb := pxRGB(img, ringX, by); !near(r, 221, 6) || !near(g, 235, 6) || !near(bb, 246, 4) {
		t.Fatalf("开态外环色=(%d,%d,%d)，应≈(221,235,246)", r, g, bb)
	}
}

// TestColorPickerDisabledPixels disabled 底 rgba(0,0,0,.04) → #F5F5F5。
func TestColorPickerDisabledPixels(t *testing.T) {
	cp := NewColorPicker()
	cp.Disabled = true
	c, _ := cpVisualRig(t, cp)
	img := c.Backing()
	b := cp.Node().BoundsInRoot()
	x := int(b.Min.X) + 10
	y := int(b.Min.Y) + 2
	if r, g, bb := pxRGB(img, x, y); !near(r, 0xF5, 3) || !near(g, 0xF5, 3) || !near(bb, 0xF5, 3) {
		t.Fatalf("disabled 底=(%d,%d,%d)，应 #F5F5F5", r, g, bb)
	}
}

// TestColorPickerClearSlashPixels cleared 触发块：中心红斜线 #F5222D。
func TestColorPickerClearSlashPixels(t *testing.T) {
	cp := NewColorPicker()
	cp.AllowClear = true
	c, ctx := cpVisualRig(t, cp)
	cp.Show(ctx)
	frame(t, c)
	if cpFind(c, "color-clear", 0) == nil {
		t.Fatal("面板应有清除钮")
	}
	cpClickNode(t, c, "color-clear", 0, 0.5, 0.5)
	img := c.Backing()
	b := cp.Node().BoundsInRoot()
	cx, cy := int(b.Center().X), int(b.Center().Y)
	// 斜线 2px 带 AA：在中心 5×5 内取最红像素（R 显著高于 G/B）。
	bestR, bestG, bestB, bestScore := 0, 0, 0, -1000
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			r, g, bb := pxRGB(img, cx+dx, cy+dy)
			score := r - g
			if bb > g {
				score = r - bb
			}
			if score > bestScore {
				bestScore, bestR, bestG, bestB = score, r, g, bb
			}
		}
	}
	if bestScore < 100 || bestR < 200 {
		t.Fatalf("cleared 中心斜线最红像素=(%d,%d,%d)，应红斜线 #F5222D 的 AA 混合",
			bestR, bestG, bestB)
	}
}
