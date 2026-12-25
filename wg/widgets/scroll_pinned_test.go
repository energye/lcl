package widgets

import (
	"bytes"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// pinProbe 模拟 FloatButton 的贴边固定登记：流内返回 0×0（fixed 不占位），
// 固定内容注册到最近 Scroll 的固定层。
type pinProbe struct {
	ui.Base
	w, h     float32
	end, bot float32
	label    string
	fill     geom.Color
	content  *scene.Node
	builds   int
	register bool
}

func (p *pinProbe) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	ctx.BindState(p)
	if p.register && ctx.Scroll != nil {
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(p.fill)}).SetSize2(p.w, p.h)
		if p.label != "" {
			box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: p.label})
		}
		p.content = box
		ctx.Scroll.RegisterFixed(ui.FixedItem{
			Content: box, Key: p, Pin: &ui.PinSpec{InsetEnd: p.end, InsetBottom: p.bot},
		})
	}
	return scene.Empty()
}

func pinFind(t *testing.T, c *wg.Container, label string) *scene.Node {
	t.Helper()
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func pinBytes(img rasterBacking) []byte {
	out := make([]byte, 0, img.W()*img.H()*4)
	for y := 0; y < img.H(); y++ {
		row := img.Row(y)
		for x := 0; x < img.W(); x++ {
			v := row[x]
			out = append(out, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		}
	}
	return out
}

// TestScrollPinnedBottomRight 贴边固定项：不占流、按视口右下内缩定位、
// 滚动时保持原位（position:fixed 语义）。
func TestScrollPinnedBottomRight(t *testing.T) {
	p := &pinProbe{w: 40, h: 40, end: 24, bot: 48, label: "pin-box", fill: geom.RGBA(255, 0, 0), register: true}
	page := &multiWidget{parts: []ui.Widget{
		&labelSpacer{h: 900},
		p,
	}}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, page)
	vp := sc.view.BoundsInRoot()
	if p.content == nil {
		t.Fatal("固定内容未登记")
	}
	b := p.content.BoundsInRoot()
	if !approx(b.Min.X, vp.Max.X-24-40) || !approx(b.Min.Y, vp.Max.Y-48-40) {
		t.Fatalf("贴边位置 = %v，期望 (%v,%v)", b, vp.Max.X-24-40, vp.Max.Y-48-40)
	}
	if p.builds != 1 {
		t.Fatalf("builds=%d", p.builds)
	}
	// 滚动内容：固定项位置不变、命中仍在。
	scrollTo(t, c, sc, 180)
	b2 := p.content.BoundsInRoot()
	if b2 != b {
		t.Fatalf("滚动后贴边项漂移: %v → %v", b, b2)
	}
	hit := input.HitTest(c.Scene(), b.Center()).Target()
	if hit != p.content {
		t.Fatalf("贴边项未命中: got %v", hit)
	}
}

// TestScrollPinnedNegativeAndResize 负内缩越出视口 + 视口/内容尺寸变化重定位。
func TestScrollPinnedNegativeAndResize(t *testing.T) {
	p := &pinProbe{w: 40, h: 40, end: -20, bot: -10, label: "pin-neg", fill: geom.RGBA(0, 128, 255), register: true}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, p)
	vp := sc.view.BoundsInRoot()
	b := p.content.BoundsInRoot()
	if !approx(b.Min.X, vp.Max.X+20-40) || !approx(b.Min.Y, vp.Max.Y+10-40) {
		t.Fatalf("负内缩位置 = %v，期望 (%v,%v)", b, vp.Max.X-20, vp.Max.Y-30)
	}
	// 视口尺寸变化后重新落位。
	sc.Width, sc.Height = 360, 240
	sc.MarkDirty()
	frame(t, c)
	vp2 := sc.view.BoundsInRoot()
	b2 := p.content.BoundsInRoot()
	if !approx(b2.Min.X, vp2.Max.X+20-40) || !approx(b2.Min.Y, vp2.Max.Y+10-40) {
		t.Fatalf("resize 后位置 = %v，期望 (%v,%v)", b2, vp2.Max.X-20, vp2.Max.Y-30)
	}
	// 内容尺寸变化（重建换新节点）后重新落位。
	p.w, p.h = 60, 30
	p.MarkDirty()
	frame(t, c)
	b3 := p.content.BoundsInRoot()
	if !approx(b3.W(), 60) || !approx(b3.H(), 30) || !approx(b3.Min.X, vp2.Max.X+20-60) || !approx(b3.Min.Y, vp2.Max.Y+10-30) {
		t.Fatalf("尺寸变化后位置 = %v", b3)
	}
}

// TestScrollPinnedNestedViewport 嵌套 Scroll：固定项按最近（内层）视口定位，
// 外层滚动时随内层视口整体移动。
func TestScrollPinnedNestedViewport(t *testing.T) {
	p := &pinProbe{w: 30, h: 30, end: 10, bot: 20, label: "pin-inner", fill: geom.RGBA(0, 200, 0), register: true}
	inner := &Scroll{Axis: scene.Vertical, Width: 200, Height: 100, Child: &multiWidget{parts: []ui.Widget{&labelSpacer{h: 300}, p}}}
	outer := &Scroll{Axis: scene.Vertical, Width: 300, Height: 200, Child: &multiWidget{parts: []ui.Widget{&labelSpacer{h: 60}, inner}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 500)
	c.MountWidget(outer)
	frame(t, c)
	ivp := inner.view.BoundsInRoot()
	b := p.content.BoundsInRoot()
	if !approx(b.Min.X, ivp.Max.X-10-30) || !approx(b.Min.Y, ivp.Max.Y-20-30) {
		t.Fatalf("内层贴边位置 = %v，期望 (%v,%v)", b, ivp.Max.X-40, ivp.Max.Y-50)
	}
	outer.Offset = 30
	outer.view.SetScrollOffset(30)
	frame(t, c)
	ivp2 := inner.view.BoundsInRoot()
	b2 := p.content.BoundsInRoot()
	if !approx(b2.Min.X, ivp2.Max.X-40) || !approx(b2.Min.Y, ivp2.Max.Y-50) {
		t.Fatalf("外层滚动后贴边位置 = %v，期望 (%v,%v)", b2, ivp2.Max.X-40, ivp2.Max.Y-50)
	}
}

// TestScrollHiddenScrollbarWithFixedItem 隐藏滚动条（ShowScrollbar=false）
// 且存在贴边固定项时，栈里不得构建滚动条节点（FloatButton 示例舞台右侧
// 曾出现"假滚动条"）。
func TestScrollHiddenScrollbarWithFixedItem(t *testing.T) {
	p := &pinProbe{w: 40, h: 40, end: 24, bot: 48, label: "pin-red", fill: geom.RGBA(255, 0, 0), register: true}
	show := false
	sc := &Scroll{Axis: scene.Vertical, Width: 300, Height: 200, ShowScrollbar: &show,
		Child: &multiWidget{parts: []ui.Widget{&labelSpacer{h: 900}, p}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.MountWidget(sc)
	frame(t, c)
	if pinFind(t, c, "scrollbar") != nil || pinFind(t, c, "scrollbar-thumb") != nil {
		t.Fatal("ShowScrollbar=false + 固定项不应构建滚动条节点")
	}
	if p.content == nil {
		t.Fatal("固定内容未登记")
	}
	// 固定项仍正常落位。
	vp := sc.view.BoundsInRoot()
	b := p.content.BoundsInRoot()
	if !approx(b.Min.X, vp.Max.X-24-40) || !approx(b.Min.Y, vp.Max.Y-48-40) {
		t.Fatalf("贴边位置 = %v，期望 (%v,%v)", b, vp.Max.X-24-40, vp.Max.Y-48-40)
	}
}

// TestScrollAutoScrollbarWithFixedItem ShowScrollbar=nil（内容溢出自动）+
// 贴边固定项：应同时存在滚动条节点且固定项落位不受影响。
func TestScrollAutoScrollbarWithFixedItem(t *testing.T) {
	p := &pinProbe{w: 40, h: 40, end: 24, bot: 48, label: "pin-auto", fill: geom.RGBA(0, 128, 255), register: true}
	sc := &Scroll{Axis: scene.Vertical, Width: 300, Height: 200,
		Child: &multiWidget{parts: []ui.Widget{&labelSpacer{h: 900}, p}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.MountWidget(sc)
	frame(t, c)
	if pinFind(t, c, "scrollbar") == nil || pinFind(t, c, "scrollbar-thumb") == nil {
		t.Fatal("ShowScrollbar=nil + 内容溢出应显示滚动条")
	}
	vp := sc.view.BoundsInRoot()
	b := p.content.BoundsInRoot()
	if !approx(b.Min.X, vp.Max.X-24-40) || !approx(b.Min.Y, vp.Max.Y-48-40) {
		t.Fatalf("贴边位置 = %v，期望 (%v,%v)", b, vp.Max.X-24-40, vp.Max.Y-48-40)
	}
}

// TestScrollPinnedPixelOracle 纯滚动 blit 后贴边项原位重画、旧位置无残影：
// 局部帧与整屏重画逐字节一致。
func TestScrollPinnedPixelOracle(t *testing.T) {
	th := theme.Light()
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	defer c.Close()
	c.Resize(320, 240)
	sc := &Scroll{Axis: scene.Vertical, Width: 300, Height: 200, Child: &multiWidget{parts: []ui.Widget{
		&pinProbe{w: 40, h: 40, end: 24, bot: 48, label: "pin-red", fill: geom.RGBA(255, 0, 0), register: true},
		&labelSpacer{h: 900},
	}}}
	c.MountWidget(sc)
	frame(t, c)
	scrollTo(t, c, sc, 120)
	scrollTo(t, c, sc, 260)
	local := c.Snapshot()
	if local == nil {
		t.Fatal("快照为空")
	}
	// 贴边项区域内为红色（白底上整块覆盖）。
	b := pinFind(t, c, "pin-red").BoundsInRoot()
	px := local.Row(int(b.Center().Y))[int(b.Center().X)]
	if r, g, bl := (px>>16)&255, (px>>8)&255, px&255; r < 200 || g > 60 || bl > 60 {
		t.Fatalf("贴边项像素 = (%d,%d,%d)，期望红", r, g, bl)
	}
	// 整屏重画 oracle 逐字节一致（无拖影/残影）。
	c.RequestFullRepaint()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	full := c.Snapshot()
	if !bytes.Equal(pinBytes(local), pinBytes(full)) {
		t.Fatal("纯滚动后局部帧与整屏重画不一致（贴边项残影/漏画）")
	}
}
