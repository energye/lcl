package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

type flexVisBlock struct {
	w, h float32
	fill geom.Color
}

func (b flexVisBlock) Build(*ui.BuildContext) *scene.Node {
	return scene.Box(scene.BoxSpec{Fill: scene.Solid(b.fill)}).SetSize2(b.w, b.h)
}

type flexVisPage struct{ ui.Base }

func (p *flexVisPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Stack()
	root.SetSize2(400, 200)
	root.SetBox(scene.BoxSpec{Fill: scene.Solid(theme.Light().Color.Surface)})
	f := Flex{
		Width:   300,
		Height:  100,
		Justify: FlexJustifySpaceBetween,
		Align:   FlexAlignCenter,
		Children: []ui.Widget{
			flexVisBlock{60, 30, geom.RGBA(255, 0, 0)},
			flexVisBlock{60, 50, geom.RGBA(0, 255, 0)},
			flexVisBlock{60, 20, geom.RGBA(0, 0, 255)},
		},
	}.Build(ctx)
	f.SetStackPosition(geom.Pt(20, 20)).SetPositionKeepSize(true)
	root.Add(f)
	return root
}

func TestFlexVisualPixels(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 200)
	c.MountWidget(&flexVisPage{})
	frame(t, c)
	img := c.Snapshot()
	red := avColor(geom.RGBA(255, 0, 0))
	green := avColor(geom.RGBA(0, 255, 0))
	blue := avColor(geom.RGBA(0, 0, 255))
	white := avColor(theme.Light().Color.Surface)
	if got := avPix(img, 50, 70); got != red {
		t.Fatalf("red block pixel = %08X, want %08X", got, red)
	}
	if got := avPix(img, 170, 70); got != green {
		t.Fatalf("green block pixel = %08X, want %08X", got, green)
	}
	if got := avPix(img, 290, 70); got != blue {
		t.Fatalf("blue block pixel = %08X, want %08X", got, blue)
	}
	if got := avPix(img, 110, 70); got != white {
		t.Fatalf("gap pixel = %08X, want background %08X", got, white)
	}
}
