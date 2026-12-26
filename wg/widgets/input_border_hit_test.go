package widgets

import (
	"math"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// borderPage 把输入框放在带小数偏移的页面上（模拟文档布局的 .2/.5 尾数）。
type borderPage struct {
	ui.Base
	left float32
	top  float32
	w    ui.Widget
}

func (p *borderPage) Build(ctx *ui.BuildContext) *scene.Node {
	b := scene.Box(scene.BoxSpec{})
	b.SetPadding(geom.InLTRB(p.left, p.top, 16, 16))
	b.Add(p.w.Build(ctx))
	return b
}

// TestInputBorderHoverHitAtPaintedRow 锁定边框命中与描边几何的一致性：
// 描边设备对齐后，画出来的下/右边框行必须落在节点命中区内——悬停在那
// 条可见边框行上要能命中输入框，并且该行像素就是 hover 边框色。
// 回归背景：Min 对齐公式多偏 1 行 + Max 沿用原宽高，整圈边框被推右下，
// 右/下边画在盒外，真窗表现为"悬停下/右边框没有边框高亮"。
func TestInputBorderHoverHitAtPaintedRow(t *testing.T) {
	for _, off := range []float32{0, 0.2, 0.5} {
		top, left := 100+off, 16+off
		c := wg.NewHeadless(wg.DefaultOptions())
		c.Resize(500, 300)
		in := NewInput("hi")
		in.Width = 300
		c.MountWidget(&borderPage{left: left, top: top, w: in})
		c.FrameOnce()

		var node *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "input" {
				node = n
				return false
			}
			return true
		})
		if node == nil {
			t.Fatalf("top=%.1f: input 节点未找到", top)
		}
		b := node.BoundsInRoot()
		cx, cy := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
		// 描边框按盒中心取整到整像素并保留盒宽高（recordBox 吸附公式）：
		// 外框整像素行 = round(center-half) .. +size，描边覆盖末行/末列。
		iw := float32(math.Round(float64(b.W())))
		ih := float32(math.Round(float64(b.H())))
		ox := float32(math.Round(float64(b.Min.X + b.W()*0.5 - iw*0.5)))
		oy := float32(math.Round(float64(b.Min.Y + b.H()*0.5 - ih*0.5)))
		bottomRow := oy + ih - 1
		rightCol := ox + iw - 1
		// 平台指针坐标是像素**行号**（WM_MOUSEMOVE 整数 → DIP），不是行中心。
		pts := map[string]geom.Point{
			"下边框行": {X: cx, Y: bottomRow},
			"右边框列": {X: rightCol, Y: cy},
		}
		for name, p := range pts {
			if p.X < b.Min.X || p.X >= b.Max.X || p.Y < b.Min.Y || p.Y >= b.Max.Y {
				t.Fatalf("top=%.1f %s 采样点 (%.2f,%.2f) 不在盒内 bounds=%v", top, name, p.X, p.Y, b)
			}
			c.PushEvent(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer,
				Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
			hit := false
			for _, hn := range c.Dispatcher().HoverChain() {
				if hn == node || (node.Key() != "" && hn.Key() == node.Key()) {
					hit = true
				}
			}
			if !hit {
				t.Fatalf("top=%.1f %s (%.2f,%.2f) 悬停未命中输入框 bounds=%v", top, name, p.X, p.Y, b)
			}
			c.FrameOnce()
			bk := c.Backing()
			if bk == nil {
				t.Fatalf("无合成缓冲")
			}
			// 该点所在像素必须已被 hover 边框色覆盖（#4096FF）。
			px := bk.Row(int(p.Y))[int(p.X)]
			r, g, bl := (px>>16)&0xFF, (px>>8)&0xFF, px&0xFF
			if absI(int(r)-0x40) > 32 || absI(int(g)-0x96) > 32 || absI(int(bl)-0xFF) > 32 {
				t.Fatalf("top=%.1f %s 像素 (%d,%d)=#%02X%02X%02X 期望 hover 边框色 #4096FF",
					top, name, int(p.X), int(p.Y), r, g, bl)
			}
		}
		c.Close()
	}
}

func absI(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
