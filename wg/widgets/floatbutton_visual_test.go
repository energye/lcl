package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func fbBlendOver(top, bottom geom.Color) [3]int {
	ta := float32(top.A) / 255
	ba := float32(bottom.A) / 255
	// source-over 到不透明底
	a := ta + ba*(1-ta)
	ch := func(t, b uint8) int {
		v := (float32(t)*ta + float32(b)*ba*(1-ta)) / a
		if a == 0 {
			return 0
		}
		return int(v + 0.5)
	}
	return [3]int{ch(top.R, bottom.R), ch(top.G, bottom.G), ch(top.B, bottom.B)}
}

func TestFloatButtonVisualColors(t *testing.T) {
	// 单按钮 40×40 固定在 (336,212)（舞台 400×300）；采样 (8,20) 避开图标，
	// 左侧边缘 (0,20) 采 1px 描边。
	const sx, sy = 336 + 8, 212 + 20
	const bx, by = 336 + 0, 212 + 20
	img := func(f *FloatButton, th *theme.Data) rasterBacking {
		c, _, _ := fbStage(t, th, f, 400, 300)
		return c.Snapshot()
	}
	light := theme.Light()
	btnNear(t, "default 底", avPix(img(&FloatButton{}, light), sx, sy), [3]int{255, 255, 255}, 2)
	btnNear(t, "default 描边", avPix(img(&FloatButton{}, light), bx, by), [3]int{217, 217, 217}, 8)
	btnNear(t, "primary 底", avPix(img(&FloatButton{Type: FloatPrimary}, light), sx, sy), [3]int{22, 119, 255}, 2)

	dark := theme.Dark()
	btnNear(t, "dark default 底", avPix(img(&FloatButton{}, dark), sx, sy), [3]int{31, 31, 31}, 2)
	btnNear(t, "dark default 描边", avPix(img(&FloatButton{}, dark), bx, by), [3]int{48, 48, 48}, 8)
	btnNear(t, "dark primary 底", avPix(img(&FloatButton{Type: FloatPrimary}, dark), sx, sy), [3]int{22, 104, 220}, 2)

	// hover（antd 6.7.5 Button 语义）：default 底不变、描边转 PrimaryHover；
	// primary 底转 PrimaryHover。
	c, _, clk := fbStage(t, light, &FloatButton{}, 400, 300)
	center := fbFind(c, "float-button").BoundsInRoot().Center()
	fbMove(t, c, center)
	fbFrame(t, c, clk)
	imgH := c.Snapshot()
	btnNear(t, "default hover 底不变", avPix(imgH, sx, sy), [3]int{255, 255, 255}, 2)
	btnNear(t, "default hover 描边", avPix(imgH, bx, by), [3]int{64, 150, 255}, 10)

	c2, _, clk2 := fbStage(t, light, &FloatButton{Type: FloatPrimary}, 400, 300)
	center = fbFind(c2, "float-button").BoundsInRoot().Center()
	fbMove(t, c2, center)
	fbFrame(t, c2, clk2)
	imgH2 := c2.Snapshot()
	btnNear(t, "primary hover 底", avPix(imgH2, sx, sy), [3]int{64, 150, 255}, 2)

	// active（按下未抬起）：default 描边转 PrimaryActive、底不变；
	// primary 底转 PrimaryActive。
	press := func(c *wg.Container, p geom.Point) {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: time.Now()})
	}
	c3, _, clk3 := fbStage(t, light, &FloatButton{}, 400, 300)
	center = fbFind(c3, "float-button").BoundsInRoot().Center()
	fbMove(t, c3, center)
	fbFrame(t, c3, clk3)
	press(c3, center)
	fbFrame(t, c3, clk3)
	imgA := c3.Snapshot()
	btnNear(t, "default active 底不变", avPix(imgA, sx, sy), [3]int{255, 255, 255}, 2)
	btnNear(t, "default active 描边", avPix(imgA, bx, by), [3]int{9, 88, 217}, 10)

	c4, _, clk4 := fbStage(t, light, &FloatButton{Type: FloatPrimary}, 400, 300)
	center = fbFind(c4, "float-button").BoundsInRoot().Center()
	fbMove(t, c4, center)
	fbFrame(t, c4, clk4)
	press(c4, center)
	fbFrame(t, c4, clk4)
	btnNear(t, "primary active 底", avPix(c4.Snapshot(), sx, sy), [3]int{9, 88, 217}, 2)
}

func TestFloatButtonVisualBadgeAndSquarePanel(t *testing.T) {
	light := theme.Light()
	// 角标红底（dot / count）
	c, _, _ := fbStage(t, light, &FloatButton{Badge: &FloatButtonBadge{Dot: true}}, 400, 300)
	dot := fbFind(c, "float-button-badge").BoundsInRoot()
	btnNear(t, "dot 色", avPix(c.Snapshot(), int(dot.Center().X), int(dot.Center().Y)), [3]int{255, 77, 79}, 3)

	c2, _, _ := fbStage(t, light, &FloatButton{Badge: &FloatButtonBadge{Count: 5}}, 400, 300)
	cnt := fbFind(c2, "float-button-badge").BoundsInRoot()
	btnNear(t, "count 底", avPix(c2.Snapshot(), int(cnt.Min.X)+3, int(cnt.Center().Y)), [3]int{255, 77, 79}, 3)

	// 方组面板：分隔线 1px Split；首项外角圆（采样角外为页面底）
	g := &FloatButtonGroup{Shape: FloatShapeSquare, Children: []ui.Widget{
		&FloatButton{Icon: "plus"},
		&FloatButton{Icon: "minus"},
	}}
	c3, _, _ := fbStage(t, light, g, 400, 300)
	root := fbFind(c3, "float-button-group")
	gb := root.BoundsInRoot()
	img := c3.Snapshot()
	// 两项 41+40=81；分隔线在第一项底边 y=gb.Min.Y+40
	sepY := int(gb.Min.Y + 40)
	btnNear(t, "方组分隔线", avPix(img, int(gb.Min.X)+20, sepY), [3]int{240, 240, 240}, 3)
	// 首项顶部外角 8：左上角像素在圆角外（非按钮白底，带组阴影）
	cr, cg, cb := btnRGB(avPix(img, int(gb.Min.X)+1, int(gb.Min.Y)+1))
	if cr >= 248 && cg >= 248 && cb >= 248 {
		t.Fatalf("方组首项左上角应为圆角外（非白），实测 (%d,%d,%d)", cr, cg, cb)
	}
	// 中部按钮内容区为白
	btnNear(t, "方组首项内部", avPix(img, int(gb.Min.X)+6, int(gb.Min.Y)+6), [3]int{255, 255, 255}, 2)
}
