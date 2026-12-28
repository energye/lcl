package composite

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/software"
	"github.com/energye/lcl/wg/render"
)

// orderedFakeText 实现 TextPainter + OrderedTextPainter：按命令矩形画实心色块。
type orderedFakeText struct {
	ordered int
}

func (p *orderedFakeText) paintCmd(dst *raster.Backing, dl *render.DisplayList, cmd render.Command, clip geom.Rect, scale float32, dx, dy int) int {
	item := dl.Text(cmd.Text)
	if item == nil || item.Layout.Empty() {
		return 0
	}
	area := cmd.Rect
	if scale != 1 || dx != 0 || dy != 0 {
		dev := geom.Translate(float32(dx), float32(dy)).Concat(geom.ScaleUniform(scale))
		area = dev.MapRectSubpixel(area)
	}
	area = area.Intersect(clip).RoundOut()
	x0, y0 := maxi(int(area.Min.X), 0), maxi(int(area.Min.Y), 0)
	x1, y1 := mini(int(area.Max.X), dst.W()), mini(int(area.Max.Y), dst.H())
	px := item.Color.PremulBGRA()
	for y := y0; y < y1; y++ {
		row := dst.Row(y)
		for x := x0; x < x1; x++ {
			row[x] = px
		}
	}
	return 1
}

func (p *orderedFakeText) PaintText(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool) int {
	if dst == nil || dl == nil || !dl.HasText() {
		return 0
	}
	n := 0
	for _, cmd := range dl.Commands() {
		if cmd.Op == render.OpDrawText {
			n += p.paintCmd(dst, dl, cmd, clip, 1, 0, 0)
		}
	}
	return n
}

func (p *orderedFakeText) PaintCommand(dst *raster.Backing, dl *render.DisplayList, cmd render.Command, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int {
	if dst == nil || dl == nil || cmd.Op != render.OpDrawText {
		return 0
	}
	p.ordered++
	return p.paintCmd(dst, dl, cmd, clip, scale, dx, dy)
}

func newOrderedComp(t *testing.T, w, h int) (*Compositor, *orderedFakeText) {
	t.Helper()
	tp := &orderedFakeText{}
	c, err := New(Options{
		Backend:    software.New(software.Options{}),
		Text:       tp,
		Width:      w,
		Height:     h,
		Background: geom.RGBA(0, 0, 0),
	})
	if err != nil {
		t.Fatalf("创建合成器失败: %v", err)
	}
	return c, tp
}

// TestOrderedTextRespectsLaterOpaqueFill 锁定反馈：文字必须与形状按指令流
// 顺序回放——文字之后的填充覆盖文字，不能被统一文字二遍叠回填充之上。
func TestOrderedTextRespectsLaterOpaqueFill(t *testing.T) {
	c, tp := newOrderedComp(t, 40, 40)
	dl := dlOf(func(r *render.Recorder) {
		r.DrawText(testLayout(), geom.Pt(4, 4), geom.RGBA(255, 255, 255))
		r.FillRect(geom.RectXYWH(10, 10, 10, 10), render.Fill(geom.RGBA(255, 0, 0)))
	})
	if _, err := c.Draw(dl); err != nil {
		t.Fatal(err)
	}
	if tp.ordered == 0 {
		t.Fatal("文字通道未走有序回放路径")
	}
	px := c.Backing().Pix()[15*40+15]
	if (px>>16)&0xFF != 255 || (px>>8)&0xFF != 0 || px&0xFF != 0 {
		t.Fatalf("文字后绘制的红色填充被文字覆盖: %#08x", px)
	}
}

// TestOrderedTextKeepsTextAboveEarlierFill 锁定反向顺序：先填充后文字，
// 文字仍应画在填充之上。
func TestOrderedTextKeepsTextAboveEarlierFill(t *testing.T) {
	c, tp := newOrderedComp(t, 40, 40)
	dl := dlOf(func(r *render.Recorder) {
		r.FillRect(geom.RectXYWH(0, 0, 40, 40), render.Fill(geom.RGBA(0, 0, 255)))
		r.DrawText(testLayout(), geom.Pt(4, 4), geom.RGBA(255, 255, 0))
	})
	if _, err := c.Draw(dl); err != nil {
		t.Fatal(err)
	}
	if tp.ordered == 0 {
		t.Fatal("文字通道未走有序回放路径")
	}
	px := c.Backing().Pix()[8*40+8]
	if (px>>16)&0xFF != 255 || (px>>8)&0xFF != 255 || px&0xFF != 0 {
		t.Fatalf("先填充后文字的顺序被破坏: %#08x", px)
	}
}

// TestOrderedTextScaledRespectsOrder 锁定设备缩放下有序回放同样保持 z 序。
func TestOrderedTextScaledRespectsOrder(t *testing.T) {
	c, tp := newOrderedComp(t, 80, 80)
	c.SetDeviceScale(2)
	dl := dlOf(func(r *render.Recorder) {
		r.DrawText(testLayout(), geom.Pt(4, 4), geom.RGBA(255, 255, 255))
		r.FillRect(geom.RectXYWH(4, 4, 20, 20), render.Fill(geom.RGBA(0, 255, 0)))
	})
	c.InvalidateAll()
	if _, err := c.Draw(dl); err != nil {
		t.Fatal(err)
	}
	if tp.ordered == 0 {
		t.Fatal("缩放下文字通道未走有序回放路径")
	}
	px := c.Backing().Pix()[12*80+12]
	if (px>>16)&0xFF != 0 || (px>>8)&0xFF != 255 || px&0xFF != 0 {
		t.Fatalf("缩放下文字后绘制的绿色填充被文字覆盖: %#08x", px)
	}
}
