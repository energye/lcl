package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// pgPage 是进度条像素测试的最小宿主。
type pgPage struct {
	ui.Base
	w ui.Widget
}

func (p *pgPage) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(p.w.Build(ctx))
	return box
}

// TestProgressRailColor railColor 解析：自定义优先，零值回退 SurfaceActive。
func TestProgressRailColor(t *testing.T) {
	th := theme.Default()

	// 零值：回退 SurfaceActive。
	p := Progress{Value: 0.4}
	if got := p.railColor(th); got != th.Color.SurfaceActive {
		t.Fatalf("零值 railColor=%v，want SurfaceActive", got)
	}

	// 自定义：优先。
	custom := geom.RGBA(186, 224, 255)
	p2 := Progress{Value: 0.4, RailColor: custom}
	if got := p2.railColor(th); got != custom {
		t.Fatalf("自定义 railColor=%v，want %v", got, custom)
	}

	// 线形与圆环共用同一 railColor（构建不 panic，锚存在）。
	for _, shape := range []ProgressShape{ProgressLine, ProgressCircle, ProgressDashboard} {
		pp := Progress{Value: 0.4, Shape: shape, RailColor: custom}
		if n := pp.Build(dataCtx()); n == nil {
			t.Fatalf("shape=%d 构建失败", shape)
		}
	}
}

// TestProgressLineClipsFillToPill 低进度：填充必须被轨道药丸裁剪
// （等价 antd .ant-progress-inner 的 overflow:hidden + border-radius），
// 不能自己另起小圆角戳出轨道（动画起点“竖线”缺陷的组件侧回归）。
func TestProgressLineClipsFillToPill(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(260, 40)
	c.MountWidget(&pgPage{w: &Progress{Value: 0.03, Width: 200}})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var prog *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "progress" {
			prog = n
			return false
		}
		return true
	})
	if prog == nil {
		t.Fatal("progress 未渲染")
	}
	rc := prog.BoundsInRoot()
	radius := rc.H() / 2
	pillInside := func(x, y int) bool {
		cx, cy := float32(x)+0.5, float32(y)+0.5
		if cx < rc.Min.X || cx > rc.Max.X || cy < rc.Min.Y || cy > rc.Max.Y {
			return false
		}
		nx := cx
		if nx < rc.Min.X+radius {
			nx = rc.Min.X + radius
		} else if nx > rc.Max.X-radius {
			nx = rc.Max.X - radius
		}
		ny := cy
		if ny < rc.Min.Y+radius {
			ny = rc.Min.Y + radius
		} else if ny > rc.Max.Y-radius {
			ny = rc.Max.Y - radius
		}
		dx, dy := cx-nx, cy-ny
		return dx*dx+dy*dy <= radius*radius+1
	}
	b := c.Backing()
	if b == nil {
		t.Fatal("headless backing 缺失")
	}
	fill, outside := 0, 0
	for y := int(rc.Min.Y) - 2; y <= int(rc.Max.Y)+2; y++ {
		if y < 0 || y >= b.H() {
			continue
		}
		row := b.Row(y)
		for x := int(rc.Min.X) - 2; x <= int(rc.Max.X)+2; x++ {
			if x < 0 || x >= b.W() {
				continue
			}
			px := row[x]
			r8, g8, b8 := (px>>16)&0xff, (px>>8)&0xff, px&0xff
			if r8 < 80 && g8 > 80 && g8 < 160 && b8 > 200 { // Primary #1677FF
				fill++
				if !pillInside(x, y) {
					outside++
				}
			}
		}
	}
	if fill == 0 {
		t.Fatal("未找到进度填充像素")
	}
	if outside != 0 {
		t.Fatalf("药丸轮廓外有 %d 个填充像素（未裁剪）", outside)
	}
}
