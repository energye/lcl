package wg

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/widgets"
)

// taPixelTol 是 blit 帧与全量重画帧允许的单通道差（/255）。
//
// 增量重绘按脏矩形裁剪回放，圆角边框/插入符/字形在脏区边界上的 AA
// 覆盖会与整屏重绘有 1–2 级的取整差（不可见）；真正的花屏/残影/切行
// 是整块像素级差异，远超该容差。此口径下 bbox 与计数仍会打印。
const taPixelTol = 2

// taDoc 造 n 行满宽文档（行首编号用于可见行完整性断言）。
func taDoc(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "第 %05d 行：虚拟化布局，仅视口行参与排版与重绘\n", i+1)
	}
	return sb.String()
}

// TestTextAreaScrollBlitPixelEqual 万行 TextArea 的滚动帧与全量重画
// **逐像素一致**（blit + 增量重绘的硬门禁）。
//
// 覆盖：聚焦（插入符在内容层随滚）、向下 40 步、回滚 10 步、中段大跳转
// 后再滚——任何"切行/花屏/残影/滑块错位"都会在这里逐字节暴露。
func TestTextAreaScrollBlitPixelEqual(t *testing.T) {
	run := func(disableBlit bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(1000, 700)
		c.disableScrollBlit = disableBlit
		ta := &widgets.TextArea{Value: taDoc(10000), Width: 960, Height: 600}
		c.MountWidget(ta)
		for i := 0; i < 3; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		// 聚焦（插入符进入内容层，纯滚动帧里它只能靠 blit 搬运）。
		pt := geom.Pt(400, 300)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: pt, PosRoot: pt, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now().Add(time.Millisecond)})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		step := func(dy float32) {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dy), Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		for i := 0; i < 40; i++ {
			step(60)
		}
		for i := 0; i < 10; i++ {
			step(-60)
		}
		ta.Editor().SetSelection(input.RangeAt(ta.Editor().LineStart(5000)))
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, backingBytes(c.Backing()))
		for i := 0; i < 10; i++ {
			step(60)
		}
		for i := 0; i < 5; i++ {
			step(-60)
		}
		return frames
	}
	a, b := run(false), run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致 blit=%d noBlit=%d", len(a), len(b))
	}
	w := 1000
	for i := range a {
		if len(a[i]) != len(b[i]) {
			t.Fatalf("第 %d 帧字节数不一致", i)
		}
		diff := 0
		minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
		over := func(a, b byte) bool {
			d := int(a) - int(b)
			if d < 0 {
				d = -d
			}
			return d > taPixelTol
		}
		for j := 0; j+3 < len(a[i]); j += 4 {
			if over(a[i][j], b[i][j]) || over(a[i][j+1], b[i][j+1]) || over(a[i][j+2], b[i][j+2]) {
				diff++
				px, py := (j/4)%w, (j/4)/w
				if px < minX {
					minX = px
				}
				if px > maxX {
					maxX = px
				}
				if py < minY {
					minY = py
				}
				if py > maxY {
					maxY = py
				}
			}
		}
		if diff > 0 {
			shown := 0
			for j := 0; j+3 < len(a[i]) && shown < 8; j += 4 {
				if over(a[i][j], b[i][j]) || over(a[i][j+1], b[i][j+1]) || over(a[i][j+2], b[i][j+2]) {
					shown++
					t.Logf("帧%d (%d,%d) blit=%02x%02x%02x no=%02x%02x%02x",
						i, (j/4)%w, (j/4)/w, a[i][j], a[i][j+1], a[i][j+2], b[i][j], b[i][j+1], b[i][j+2])
				}
			}
			t.Fatalf("第 %d 帧 %d 像素超差 bbox=(%d,%d)-(%d,%d)（blit≠全量：花屏/残影）",
				i, diff, minX, minY, maxX, maxY)
		}
	}
}

// TestTextAreaCaretAndEditNoGhost 插入符跨行移动、键入/退格、跨行选区的
// 增量重绘与"整屏重画"逐像素一致（残影 oracle）。
func TestTextAreaCaretAndEditNoGhost(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(800, 300)
	ta := &widgets.TextArea{Value: "aaa\nbbb\nccc", Width: 760, Height: 200}
	c.MountWidget(ta)
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	frame := func() {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(x, y float32) {
		p := geom.Pt(x, y)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now().Add(time.Millisecond)})
		frame()
	}
	// 控件内部行高/内边距（14pt × 1.5、pad 11/6）——点击定位用。
	const ln, px, py = float32(21), float32(11), float32(6)
	click(px+1, py+ln*0.5) // 第 1 行
	click(px+1, py+ln*2.5) // 第 3 行（旧插入符不能残留）
	click(px+1, py+ln*1.5) // 回第 2 行
	// 键入 + 退格：文本变长/变短（旧字形的覆盖）。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "XXXX", Time: time.Now()})
	frame()
	for i := 0; i < 4; i++ {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace, Time: time.Now()})
		frame()
	}
	// 跨行 Shift 扩选（行级选区高亮子区间）。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Mods: input.ModShift, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModShift, Time: time.Now()})
	frame()

	before := backingBytes(c.Backing())
	c.Scene().MarkNeedsPaint() // 根标脏 → 整屏失效：作为正确画面 oracle
	frame()
	after := backingBytes(c.Backing())
	w := c.Backing().W()
	diff := 0
	for j := 0; j+3 < len(before) && j+3 < len(after); j += 4 {
		da := int(before[j]) - int(after[j])
		dg := int(before[j+1]) - int(after[j+1])
		db := int(before[j+2]) - int(after[j+2])
		if da < 0 {
			da = -da
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		if da > taPixelTol || dg > taPixelTol || db > taPixelTol {
			diff++
			if diff <= 8 {
				t.Logf("残影像素(%d,%d) 增量=%02x%02x%02x 全量=%02x%02x%02x",
					(j/4)%w, (j/4)/w, before[j], before[j+1], before[j+2], after[j], after[j+1], after[j+2])
			}
		}
	}
	if diff > 0 {
		t.Fatalf("增量重绘存在 %d 个残影像素（与整屏重画不一致）", diff)
	}
}

// TestTextAreaOverlayScrollPixelEqual 选区高亮与 IME 组合下划线不是静态
// 装饰：它们在内容层随滚动被 blit 搬运/按行重画，必须与全量重绘一致。
func TestTextAreaOverlayScrollPixelEqual(t *testing.T) {
	run := func(disableBlit bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(900, 500)
		c.disableScrollBlit = disableBlit
		ta := &widgets.TextArea{Value: taDoc(2000), Width: 860, Height: 400}
		c.MountWidget(ta)
		for i := 0; i < 3; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		pt := geom.Pt(300, 100)
		down := func() {
			c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
				Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: pt, PosRoot: pt, Time: time.Now()})
			c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
				Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now().Add(time.Millisecond)})
		}
		down()
		var frames [][]byte
		capture := func() {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		capture()
		// 跨行 Shift 扩展选区（高亮覆盖多行）。
		for i := 0; i < 5; i++ {
			c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Mods: input.ModShift, Time: time.Now()})
		}
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnd, Mods: input.ModShift, Time: time.Now()})
		capture()
		// 带选区滚动（高亮像素随 blit 搬运）。
		step := func(dy float32) {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dy), Time: time.Now()})
			capture()
		}
		for i := 0; i < 12; i++ {
			step(60)
		}
		for i := 0; i < 4; i++ {
			step(-60)
		}
		// IME 组合串逐键更新（下划线），再滚动搬运。
		e := ta.Editor()
		for _, s := range []string{"n", "ni", "nihao"} {
			p := e.FocusPosition()
			e.SetComposingRegion(p, p, s)
			capture()
		}
		for i := 0; i < 6; i++ {
			step(60)
		}
		e.CommitComposingWith("你好")
		capture()
		for i := 0; i < 3; i++ {
			step(-60)
		}
		return frames
	}
	a, b := run(false), run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致 blit=%d noBlit=%d", len(a), len(b))
	}
	w := 900
	for i := range a {
		if len(a[i]) != len(b[i]) {
			t.Fatalf("第 %d 帧字节数不一致", i)
		}
		diff := 0
		minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
		for j := 0; j+3 < len(a[i]); j += 4 {
			da := int(a[i][j]) - int(b[i][j])
			dg := int(a[i][j+1]) - int(b[i][j+1])
			db := int(a[i][j+2]) - int(b[i][j+2])
			if da < 0 {
				da = -da
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			if da > taPixelTol || dg > taPixelTol || db > taPixelTol {
				diff++
				px, py := (j/4)%w, (j/4)/w
				if px < minX {
					minX = px
				}
				if px > maxX {
					maxX = px
				}
				if py < minY {
					minY = py
				}
				if py > maxY {
					maxY = py
				}
			}
		}
		if diff > 0 {
			t.Fatalf("第 %d 帧 %d 像素超差 bbox=(%d,%d)-(%d,%d)（选区/组合滚动≠全量）",
				i, diff, minX, minY, maxX, maxY)
		}
	}
}
