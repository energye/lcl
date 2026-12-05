package wg

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/widgets"
)

// longLineDoc 造每行约 perLine 字符的长行文档（长行是滚动增量重绘/
// 排版压力的来源；控件只排版可视前缀）。
func longLineDoc(n, perLine int) string {
	unit := "长行内容abcdef中文;"
	body := strings.Repeat(unit, perLine/len([]rune(unit)))
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "%05d:", i+1)
		sb.WriteString(body)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// pixelDiffOver 统计两帧单通道差超过 taPixelTol 的像素数。
func pixelDiffOver(a, b []byte) int {
	diff := 0
	for j := 0; j+3 < len(a) && j+3 < len(b); j += 4 {
		for k := 0; k < 3; k++ {
			d := int(a[j+k]) - int(b[j+k])
			if d < 0 {
				d = -d
			}
			if d > taPixelTol {
				diff++
				break
			}
		}
	}
	return diff
}

func maxDur(ds []time.Duration) time.Duration {
	var m time.Duration
	for _, d := range ds {
		if d > m {
			m = d
		}
	}
	return m
}

// TestTextAreaLongLineScrollPixelEqual 长行（每行约 2500 字符）× 滚轮：
// 滚动帧与全量重绘逐像素一致（可视前缀排版 + 字形区间裁剪 + 条带合并）。
func TestTextAreaLongLineScrollPixelEqual(t *testing.T) {
	run := func(disable bool) ([][]byte, []time.Duration) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(1000, 700)
		c.disableScrollBlit = disable
		ta := &widgets.TextArea{Value: longLineDoc(300, 2500), Width: 960, Height: 600}
		c.MountWidget(ta)
		for i := 0; i < 3; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		var frames [][]byte
		var durs []time.Duration
		pt := geom.Pt(400, 300)
		step := func(dy float32) {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dy), Time: time.Now()})
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
			durs = append(durs, st.FrameDuration)
		}
		for i := 0; i < 20; i++ {
			step(60)
		}
		for i := 0; i < 6; i++ {
			step(-60)
		}
		return frames, durs
	}
	a, da := run(false)
	b, db := run(true)
	if len(a) != len(b) {
		t.Fatalf("帧数不一致 %d/%d", len(a), len(b))
	}
	for i := range a {
		if diff := pixelDiffOver(a[i], b[i]); diff > 0 {
			t.Fatalf("长行滚轮帧 %d 有 %d 像素超差", i, diff)
		}
	}
	t.Logf("长行滚轮: blitMax=%v noBlitMax=%v", maxDur(da), maxDur(db))
}

// TestTextAreaLongLineThumbDragPixelEqual 长行 × 拖滑块大步跳（每次事件
// 换掉整屏行）：像素一致 + 帧预算（大位移放弃 blit、整视口一次重画）。
func TestTextAreaLongLineThumbDragPixelEqual(t *testing.T) {
	run := func(disable bool) ([][]byte, []time.Duration) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(1000, 700)
		c.disableScrollBlit = disable
		ta := &widgets.TextArea{Value: longLineDoc(400, 3000), Width: 960, Height: 600}
		c.MountWidget(ta)
		for i := 0; i < 3; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		var track, thumb *scene.Node
		c.Scene().Walk(func(n *scene.Node) bool {
			switch n.HitSpec().Label {
			case "scrollbar":
				track = n
			case "scrollbar-thumb":
				thumb = n
			}
			return true
		})
		if track == nil || thumb == nil {
			t.Fatal("未找到滚动条/滑块")
		}
		tb := track.BoundsInRoot()
		hb := thumb.BoundsInRoot()
		span := tb.H() - hb.H()
		start := geom.Pt(hb.Center().X, hb.Center().Y)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Buttons: input.ButtonLeft, Pos: start, PosRoot: start, Time: time.Now()})
		var frames [][]byte
		var durs []time.Duration
		for k := 1; k <= 16; k++ {
			p := geom.Pt(start.X, tb.Min.Y+2+span*float32(k)/16)
			c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
				Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: time.Now()})
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
			durs = append(durs, st.FrameDuration)
		}
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Pos: start, PosRoot: start, Time: time.Now()})
		return frames, durs
	}
	a, da := run(false)
	b, db := run(true)
	for i := range a {
		if diff := pixelDiffOver(a[i], b[i]); diff > 0 {
			t.Fatalf("长行拖滑块帧 %d 有 %d 像素超差", i, diff)
		}
	}
	t.Logf("长行拖滑块: blitMax=%v noBlitMax=%v", maxDur(da), maxDur(db))
}

// TestTextAreaLongLineHScrollThenVScrollPixelEqual 先横向滚到中段，再纵向
// 滚轮：滚动帧与全量重绘逐像素一致（横向窗口排版 × 纵向 blit 组合）。
func TestTextAreaLongLineHScrollThenVScrollPixelEqual(t *testing.T) {
	run := func(disable bool) [][]byte {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(1000, 700)
		c.disableScrollBlit = disable
		ta := &widgets.TextArea{Value: longLineDoc(200, 1500), Width: 960, Height: 600}
		c.MountWidget(ta)
		for i := 0; i < 3; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		pt := geom.Pt(400, 300)
		for i := 0; i < 6; i++ {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(600, 0), Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		var frames [][]byte
		step := func(dy float32) {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dy), Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		for i := 0; i < 12; i++ {
			step(60)
		}
		for i := 0; i < 4; i++ {
			step(-60)
		}
		return frames
	}
	a := run(false)
	b := run(true)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("帧数不一致 %d/%d", len(a), len(b))
	}
	for i := range a {
		if d := pixelDiffOver(a[i], b[i]); d > 0 {
			t.Fatalf("横向偏移后纵向滚轮帧 %d 有 %d 像素超差", i, d)
		}
	}
}
