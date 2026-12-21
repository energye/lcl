//go:build linux

package wayland

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
)

func TestCSDEdges(t *testing.T) {
	cases := []struct {
		x, y, w, h int
		want       uint32
	}{
		{50, 50, 200, 100, 0},
		{0, 50, 200, 100, 4},       // left
		{199, 50, 200, 100, 8},     // right
		{50, 0, 200, 100, 1},       // top
		{50, 99, 200, 100, 2},      // bottom
		{0, 0, 200, 100, 1 | 4},    // top-left
		{199, 99, 200, 100, 2 | 8}, // bottom-right
		{-1, 0, 200, 100, 0},       // 越界
	}
	for _, c := range cases {
		if got := csdEdges(c.x, c.y, c.w, c.h); got != c.want {
			t.Fatalf("csdEdges(%d,%d,%d,%d)=%d want %d", c.x, c.y, c.w, c.h, got, c.want)
		}
	}
}

func TestCSDButtonAt(t *testing.T) {
	const w = 300
	if got := csdButtonAt(w-10, w); got != csdClose {
		t.Fatalf("右端=%v want close", got)
	}
	if got := csdButtonAt(w-csdButtonWidth-10, w); got != csdMaximize {
		t.Fatalf("中间=%v want maximize", got)
	}
	if got := csdButtonAt(w-csdButtonWidth*2-10, w); got != csdMinimize {
		t.Fatalf("左侧=%v want minimize", got)
	}
	if got := csdButtonAt(10, w); got != csdNone {
		t.Fatalf("标题区=%v want none", got)
	}
	if got := csdButtonAt(10, 80); got != csdNone {
		t.Fatalf("窄窗=%v want none", got)
	}
}

func TestDrawCSD(t *testing.T) {
	const w, th = 160, 30
	buf := make([]byte, w*4*(th+5))
	bar := csdBarColor(geom.RGBA(255, 255, 255))
	fg := csdFgColor(bar)
	win := &Window{}
	win.drawCSD(buf, w, th, bar, fg, "wg-test", false, csdNone, csdNone)
	px := func(x, y int) (byte, byte, byte) {
		o := (y*w + x) * 4
		return buf[o], buf[o+1], buf[o+2]
	}
	// 标题条整行铺底色。
	if b, g, r := px(3, 3); r != bar.R || g != bar.G || b != bar.B {
		t.Fatalf("标题底色=%d,%d,%d want %d,%d,%d", r, g, b, bar.R, bar.G, bar.B)
	}
	// 标题文字有墨迹（真字体 AA 或回退位图；不要求精确前景色）。
	textPix := 0
	for x := 8; x < 80; x++ {
		for y := 2; y < 26; y++ {
			if b, g, r := px(x, y); r != bar.R || g != bar.G || b != bar.B {
				textPix++
			}
		}
	}
	if textPix < 10 {
		t.Fatalf("标题文字像素=%d too few", textPix)
	}
	// 关闭按钮（最右 30px）有前景墨迹（矢量字形可能为抗锯齿灰阶，
	// 不要求精确等于前景色）。
	closePix := 0
	for x := w - csdButtonWidth; x < w; x++ {
		for y := 2; y < 26; y++ {
			if b, g, r := px(x, y); r != bar.R || g != bar.G || b != bar.B {
				closePix++
			}
		}
	}
	if closePix < 10 {
		t.Fatalf("关闭按钮像素=%d too few", closePix)
	}
	// 标题条以下不得被改写。
	for x := 0; x < w; x++ {
		if b, g, r := px(x, th); r != 0 || g != 0 || b != 0 {
			t.Fatalf("标题条下方被改写 x=%d", x)
		}
	}
}

func TestPresenterSubmitCSDOffset(t *testing.T) {
	const cw, ch, th = 100, 50, 30
	b := raster.NewBacking(cw, ch)
	b.Fill(geom.RGBA(1, 2, 3))
	p := &Presenter{win: &Window{}, inflight: -1}
	p.SetSuppressPost(true)
	p.SetChrome(th, "wg")
	p.Submit(b, geom.Rect{})
	if p.sw != cw || p.sh != ch+th {
		t.Fatalf("staged=%dx%d want %dx%d", p.sw, p.sh, cw, ch+th)
	}
	px := func(x, y int) (byte, byte, byte) {
		o := (y*p.sw + x) * 4
		return p.staged[o], p.staged[o+1], p.staged[o+2]
	}
	// 客户区内容落到标题条下方（BGRA）。
	if bb, gg, rr := px(5, th+5); rr != 1 || gg != 2 || bb != 3 {
		t.Fatalf("内容偏移后像素=%d,%d,%d", rr, gg, bb)
	}
	// 标题条已绘制，不再是透明 0。
	if bb, gg, rr := px(5, 5); rr == 0 && gg == 0 && bb == 0 {
		t.Fatalf("标题条未绘制")
	}
	// 两缓冲累计脏区覆盖整帧（首帧含标题条）。
	if p.pending[0].IsEmpty() || p.pending[1].IsEmpty() {
		t.Fatalf("pending 应累计整帧")
	}
}
