package widgets

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// 选中圆点必须与圆环同心：描边像素对齐不得改变圆环墨迹尺寸/中心
// （分数坐标下 16×16 圆环曾被吸附成 15 高，8×8 圆点视觉偏右下）。
type radioDotPage struct {
	ui.Base
	off float32
}

func (p *radioDotPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Box(scene.BoxSpec{})
	root.SetSize2(120, 120)
	r := ctx.Build(NewRadio("", true))
	r.SetStackPosition(geom.Pt(20+p.off, 20+p.off)).SetPositionKeepSize(true)
	root.Add(r)
	return root
}

func TestRadioSelectedDotCentered(t *testing.T) {
	th := theme.Default()
	prim := th.Color.Primary
	// 覆盖率（0..1）：白底与主色混合近似按红通道线性换算。
	cover := func(px uint32) float64 {
		r := float64((px >> 16) & 0xFF)
		return (255 - r) / (255 - float64(prim.R))
	}
	for _, off := range []float32{0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 0.64} {
		c := wg.NewHeadless(wg.DefaultOptions())
		c.Resize(120, 120)
		c.MountWidget(&radioDotPage{off: off})
		for i := 0; i < 2; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		var box *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "radio-box" {
				box = n
				return false
			}
			return true
		})
		if box == nil {
			t.Fatalf("off=%.2f: 未找到 radio-box", off)
		}
		b := box.BoundsInRoot()
		img := c.Snapshot()
		x0, y0 := int(math.Floor(float64(b.Min.X)))-1, int(math.Floor(float64(b.Min.Y)))-1
		x1, y1 := int(math.Ceil(float64(b.Max.X)))+1, int(math.Ceil(float64(b.Max.Y)))+1
		ringMinX, ringMinY, ringMaxX, ringMaxY := 9999, 9999, -1, -1
		// 内域测圆点（覆盖 >=0.5），外环统计整体墨迹包围盒。
		dotMinX, dotMinY, dotMaxX, dotMaxY := 9999, 9999, -1, -1
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				cov := cover(img.Row(y)[x])
				if cov < 0.5 {
					continue
				}
				if x < ringMinX {
					ringMinX = x
				}
				if x > ringMaxX {
					ringMaxX = x
				}
				if y < ringMinY {
					ringMinY = y
				}
				if y > ringMaxY {
					ringMaxY = y
				}
				// 内域：排除外环带（距盒边 >=3px 且距中心 <=4.5px）。
				cx, cy := float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2
				if math.Abs(float64(x)+0.5-cx) <= 4.0 && math.Abs(float64(y)+0.5-cy) <= 4.0 {
					if x < dotMinX {
						dotMinX = x
					}
					if x > dotMaxX {
						dotMaxX = x
					}
					if y < dotMinY {
						dotMinY = y
					}
					if y > dotMaxY {
						dotMaxY = y
					}
				}
			}
		}
		if ringMaxX < 0 || dotMaxX < 0 {
			t.Fatalf("off=%.2f: 缺少墨迹 ring=%v dot=%v", off, ringMaxX, dotMaxX)
		}
		ringW, ringH := ringMaxX-ringMinX+1, ringMaxY-ringMinY+1
		dotW, dotH := dotMaxX-dotMinX+1, dotMaxY-dotMinY+1
		ringCX, ringCY := float64(ringMinX+ringMaxX+1)/2, float64(ringMinY+ringMaxY+1)/2
		dotCX, dotCY := float64(dotMinX+dotMaxX+1)/2, float64(dotMinY+dotMaxY+1)/2
		// 圆环外框应保持 16×16 整像素（吸附不得吃掉一行/列），圆点 8×8。
		if ringW != 16 || ringH != 16 {
			t.Fatalf("off=%.2f: 圆环墨迹 %dx%d，期望 16x16", off, ringW, ringH)
		}
		if dotW != 8 || dotH != 8 {
			t.Fatalf("off=%.2f: 圆点墨迹 %dx%d，期望 8x8", off, dotW, dotH)
		}
		if ringCX != dotCX || ringCY != dotCY {
			t.Fatalf("off=%.2f: 圆点未同心 ring=(%.1f,%.1f) dot=(%.1f,%.1f)", off, ringCX, ringCY, dotCX, dotCY)
		}
		c.Close()
	}
}
