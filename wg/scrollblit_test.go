package wg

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

// richScrollContent 造一个文字+色块混合的可滚动内容（文字是滚动帧的主要成本，
// 也最考验 blit 的像素等价性）。
type richScrollContent struct{ rows int }

func (r richScrollContent) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 6)
	for i := 0; i < r.rows; i++ {
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(uint8(40*i), 120, 200))})
		box.SetPadding(geom.InLTRB(8, 6, 8, 6))
		box.Add((&widgets.Label{Text: fmt.Sprintf("第 %02d 行 内容文字 ABC", i+1)}).Build(ctx))
		col.Add(box)
	}
	return col
}

// backingBytes 复制 backing 的像素字节，用于逐字节比较。
func backingBytes(b interface {
	W() int
	H() int
	Row(int) []uint32
}) []byte {
	if b == nil {
		return nil
	}
	w, h := b.W(), b.H()
	out := make([]byte, 0, w*h*4)
	for y := 0; y < h; y++ {
		row := b.Row(y)
		for x := 0; x < w; x++ {
			p := row[x]
			out = append(out, byte(p), byte(p>>8), byte(p>>16), byte(p>>24))
		}
	}
	return out
}

// TestScrollBlitPixelEqual 验证滚动 blit 与全量重画**逐像素一致**。
//
// 同一段滚动序列跑两遍：一遍开 blit，一遍关 blit，每一步的 backing 必须
// 字节相同。任何花屏/残影/错位都会在这里暴露——这是 scroll-blit 上线的
// 硬门禁（软件渲染没有"看起来差不多"，必须完全相同）。
func TestScrollBlitPixelEqual(t *testing.T) {
	run := func(disableBlit bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(240, 200)
		c.disableScrollBlit = disableBlit

		s := &widgets.Scroll{Axis: scene.Vertical, Width: 200, Height: 160}
		s.Child = richScrollContent{rows: 30}
		c.MountWidget(&ipPage{child: s})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		pt := geom.Pt(50, 40)
		// 逐次滚轮向下滚动（走真实滚轮路径：Scroll.Offset + 视图偏移）。
		for step := 0; step < 10; step++ {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 40), Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		return frames
	}

	withBlit := run(false)
	noBlit := run(true)
	if len(withBlit) != len(noBlit) || len(withBlit) == 0 {
		t.Fatalf("帧数不一致: blit=%d noBlit=%d", len(withBlit), len(noBlit))
	}
	for i := range withBlit {
		a, b := withBlit[i], noBlit[i]
		if len(a) != len(b) {
			t.Fatalf("第 %d 帧字节数不一致", i)
		}
		for j := range a {
			if a[j] != b[j] {
				t.Fatalf("第 %d 帧第 %d 字节不同: blit=%d noBlit=%d（blit 与全量重画不一致）", i, j, a[j], b[j])
			}
		}
	}
}

// wideContent 造一个横向很宽的内容（横向滚动测试用）。
type wideContent struct{ cols int }

func (r wideContent) Build(ctx *ui.BuildContext) *scene.Node {
	row := scene.Flex(scene.Horizontal, 6)
	for i := 0; i < r.cols; i++ {
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, uint8(30*i), 90))})
		box.SetSize2(60, 120)
		box.SetPadding(geom.InLTRB(6, 6, 6, 6))
		box.Add((&widgets.Label{Text: fmt.Sprintf("列%d", i+1)}).Build(ctx))
		row.Add(box)
	}
	return row
}

// TestScrollBlitHorizontalPixelEqual 横向滚动 blit 与全量重画逐像素一致。
func TestScrollBlitHorizontalPixelEqual(t *testing.T) {
	run := func(disableBlit bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(240, 200)
		c.disableScrollBlit = disableBlit
		s := &widgets.Scroll{Axis: scene.Horizontal, Width: 200, Height: 160}
		s.Child = wideContent{cols: 20}
		c.MountWidget(&ipPage{child: s})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		pt := geom.Pt(50, 40)
		for step := 0; step < 8; step++ {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(40, 0), Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		return frames
	}
	a, b := run(false), run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			t.Fatalf("第 %d 帧长度不一致", i)
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				t.Fatalf("第 %d 帧第 %d 字节不同: blit=%d noBlit=%d", i, j, a[i][j], b[i][j])
			}
		}
	}
}

// TestScrollBlitBothPixelEqual 双轴滚动（Both）逐像素一致。
func TestScrollBlitBothPixelEqual(t *testing.T) {
	run := func(disableBlit bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(240, 200)
		c.disableScrollBlit = disableBlit
		s := &widgets.Scroll{Axis: scene.Both, Width: 200, Height: 160}
		s.Child = bothRichContent{}
		c.MountWidget(&ipPage{child: s})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		pt := geom.Pt(50, 40)
		for step := 0; step < 8; step++ {
			// 交替纵向、横向滚。
			if step%2 == 0 {
				c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 30), Time: time.Now()})
			} else {
				c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(30, 0), Time: time.Now()})
			}
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		return frames
	}
	a, b := run(false), run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			t.Fatalf("第 %d 帧长度不一致", i)
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				t.Fatalf("第 %d 帧第 %d 字节不同: blit=%d noBlit=%d", i, j, a[i][j], b[i][j])
			}
		}
	}
}

// bothRichContent 双轴都溢出的内容（网格）。
type bothRichContent struct{}

func (bothRichContent) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 6)
	for r := 0; r < 20; r++ {
		row := scene.Flex(scene.Horizontal, 6)
		for i := 0; i < 12; i++ {
			box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(uint8(20*r), uint8(15*i), 150))})
			box.SetSize2(50, 26)
			row.Add(box)
		}
		col.Add(row)
	}
	return col
}

// TestScrollBlitDragPixelEqual 拖动滑块（paint-only 滑块位移）与全量重画逐像素一致。
//
// 拖动走 syncThumbPaint（只改 offset），与滚轮（syncThumb，走布局）是两条路径；
// 这里直接改 Scroll.Offset 并 SetScrollOffset，模拟拖动后的视图偏移，
// 校验 blit 帧与全量重画帧字节一致。
func TestScrollBlitDragPixelEqual(t *testing.T) {
	run := func(disableBlit bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(240, 200)
		c.disableScrollBlit = disableBlit
		s := &widgets.Scroll{Axis: scene.Vertical, Width: 200, Height: 160}
		s.Child = richScrollContent{rows: 30}
		c.MountWidget(&ipPage{child: s})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		vbar, _ := s.Bar()
		var frames [][]byte
		for step := 0; step < 10; step++ {
			v := vbar.Max * float32(step+1) / 10
			vbar.SetValue(v)
			if vbar.OnChange != nil {
				vbar.OnChange(v)
			}
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		return frames
	}
	a, b := run(false), run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			t.Fatalf("第 %d 帧长度不一致", i)
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				t.Fatalf("第 %d 帧第 %d 字节不同: blit=%d noBlit=%d", i, j, a[i][j], b[i][j])
			}
		}
	}
}

// scrollPresentPage 用固定场景树模拟"滚动条在视口外侧"的虚拟化列表
// （TextArea 同构）。
type scrollPresentPage struct {
	ui.Base
	root *scene.Node
}

func (p *scrollPresentPage) Build(*ui.BuildContext) *scene.Node { return p.root }

// TestScrollBlitPresentCoversView 锁定"blit 改写的整块视口必须进入呈现区"。
//
// Presenter 只按 LastPresented 外包转换/上屏。纯滚动帧的重绘 damage 只有
// 新暴露边条；若滚动条不与视口相交（TextArea 的条在视口右侧），damage
// 外包不再覆盖视口上沿——blit 改写的上沿像素永远不上屏，滚动后屏幕残留
// 旧帧，直到一次整窗重绘才恢复（真窗滚轮残影根因）。
func TestScrollBlitPresentCoversView(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(240, 200)

	content := scene.Stack().SetSize2(200, 1200)
	for i := 0; i < 30; i++ {
		row := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(uint8(10*i+20), 80, 160))})
		row.SetSize2(200, 40)
		row.SetStackPosition(geom.Pt(0, float32(i*40)))
		content.Add(row)
	}
	view := scene.Scroll(scene.Vertical, content).SetSize2(200, 160)
	view.SetPositionKeepSize(true)
	view.SetScrollPaintContent(true)
	bar := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(90, 90, 90))})
	bar.SetSize2(8, 160)
	bar.SetStackPosition(geom.Pt(204, 0))
	bar.SetPositionKeepSize(true)
	bar.SetScrollBar(true)
	root := scene.Stack().SetSize2(220, 200)
	root.Add(view)
	root.Add(bar)

	c.MountWidget(&scrollPresentPage{root: root})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	viewRect := geom.RectXYWH(0, 0, 200, 160)
	for step := 0; step < 3; step++ {
		view.SetScrollOffset(view.ScrollOffset() + 40)
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		if !st.Presented {
			t.Fatalf("第 %d 步未呈现", step)
		}
		d := st.Damage
		covered := d.Min.X <= viewRect.Min.X && d.Min.Y <= viewRect.Min.Y &&
			d.Max.X >= viewRect.Max.X && d.Max.Y >= viewRect.Max.Y
		if !covered {
			t.Fatalf("第 %d 步呈现外包 %v 未覆盖 blit 视口 %v（上沿像素不会上屏）", step, d, viewRect)
		}
		if d.Min.X <= 0 && d.Min.Y <= 0 && d.Max.X >= 240 && d.Max.Y >= 200 {
			t.Fatalf("第 %d 步 damage 退化为整画布 %v，测试失去 blit 意义", step, d)
		}
	}
}

// clippedScrollPage 模拟"滚动视口被祖先裁剪"（页面视口切掉文本区下半截）。
// 祖先裁剪之外铺一块彩色底，任何越界清屏都会破坏它。
type clippedScrollPage struct {
	ui.Base
	rows int
}

func (p *clippedScrollPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Stack().SetSize2(240, 200)
	bg := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(10, 200, 20))}).SetSize2(240, 200)
	root.Add(bg)
	inner := &widgets.Scroll{Axis: scene.Vertical, Width: 200, Height: 160}
	inner.Child = richScrollContent{rows: p.rows}
	child := inner.Build(ctx)
	clip := scene.Clip(scene.ClipSpec{Rect: geom.RectXYWH(0, 0, 200, 120)}, child).SetSize2(200, 120)
	root.Add(clip)
	return root
}

// TestScrollBlitClipsToAncestor 锁定"滚动 blit 必须以有效视口（自身矩形
// 与祖先裁剪求交）为界"。
//
// 祖先视口（页面视口）之外没有文字回放；若 blit/清屏越界，彩色底会被
// 清成白色条带，并随滚动逐帧上移，形成真窗"空白槽/细条"残影。
func TestScrollBlitClipsToAncestor(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(240, 200)
	c.MountWidget(&clippedScrollPage{rows: 30})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	snap := func() []byte { return backingBytes(c.Backing()) }
	before := snap()
	c.PushEvent(&input.WheelEvent{Pos: geom.Pt(50, 40), Delta: geom.Pt(0, 40), Time: time.Now()})
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	after := snap()
	// 裁剪线以下（y ≥ 120）属于页面底：滚动帧不得改写。
	w := c.Backing().W()
	for y := 120; y < 160; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * 4
			if before[off] != after[off] || before[off+1] != after[off+1] || before[off+2] != after[off+2] {
				t.Fatalf("祖先裁剪外像素被滚动帧改写 (%d,%d)", x, y)
			}
		}
	}
	if st.Damage.Max.Y > 121.5 {
		t.Fatalf("呈现外包 %v 越过祖先裁剪（应 ≤ 120 + bleed）", st.Damage)
	}
}

// layeredScrollPage 把滚动视口包在圆角裁剪层里（祖先会开离屏层）。
type layeredScrollPage struct {
	ui.Base
	rows int
}

func (p *layeredScrollPage) Build(ctx *ui.BuildContext) *scene.Node {
	inner := &widgets.Scroll{Axis: scene.Vertical, Width: 200, Height: 160}
	inner.Child = richScrollContent{rows: p.rows}
	child := inner.Build(ctx)
	root := scene.Stack().SetSize2(220, 180)
	clip := scene.Clip(scene.ClipSpec{Rect: geom.RectXYWH(0, 0, 200, 160), Radius: 8}, child).SetSize2(200, 160)
	root.Add(clip)
	return root
}

// TestScrollBlitDisabledUnderLayerAncestor 锁定"层祖先禁 blit"门禁。
//
// 圆角/路径裁剪会开离屏层，层内容是独立栅格化/缓存对象；根缓冲上的
// blit 搬运语义不成立，必须退回整有效视口重绘。帧像素须与禁用 blit
// 的整重绘路径逐字节一致。
func TestScrollBlitDisabledUnderLayerAncestor(t *testing.T) {
	run := func(disableBlit bool) ([][]byte, []geom.Rect) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(240, 200)
		c.disableScrollBlit = disableBlit
		c.MountWidget(&layeredScrollPage{rows: 30})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		var damages []geom.Rect
		pt := geom.Pt(50, 40)
		for step := 0; step < 4; step++ {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 40), Time: time.Now()})
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
			damages = append(damages, st.Damage)
		}
		return frames, damages
	}
	a, dmg := run(false)
	b, _ := run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致: %d vs %d", len(a), len(b))
	}
	view := geom.RectXYWH(0, 0, 200, 160)
	for i := range a {
		if len(a[i]) != len(b[i]) {
			t.Fatalf("第 %d 帧长度不一致", i)
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				t.Fatalf("第 %d 帧第 %d 字节不同: blit=%d 全量=%d（层祖先下仍走了 blit）", i, j, a[i][j], b[i][j])
			}
		}
		d := dmg[i]
		if d.Min.X > view.Min.X || d.Min.Y > view.Min.Y || d.Max.X < view.Max.X || d.Max.Y < view.Max.Y {
			t.Fatalf("第 %d 帧 damage %v 未覆盖有效视口 %v（层祖先回退未生效）", i, d, view)
		}
	}
}
