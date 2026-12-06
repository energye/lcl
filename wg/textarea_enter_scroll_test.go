package wg

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/widgets"
)

// TestTextAreaEnterAfterHScrollPixelEqual 真帧链路上的"横滚后回车"首帧
// 必须与同状态整树重绘逐像素一致（反馈 textarea-enter-hscroll-frame：
// 用户复现序列 = 旧多行内容 → Ctrl+A → 粘贴长行 → 水平条拖到中段 →
// 点击中段 → Enter；首帧文字/插入符错位，滚动一次才恢复）。
//
// 两个被此用例暴露的缓存缺陷：
//   - moveLine 把 invalidateH 清空后的 nodeX 缺失项按 0 比较，旧水平
//     偏移残留在行节点上（FIX-TA-NODEX-CACHE）；
//   - lastCaret 跨 Build 未重置，重建后的新插入符节点停在第一行左上
//     （FIX-TA-CARET-CACHE）。
func TestTextAreaEnterAfterHScrollPixelEqual(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(900, 700)
	ta := &widgets.TextArea{Width: 760, Height: 140}
	ta.Value = taDoc(13)
	c.MountWidget(ta)
	frame := func() {
		t.Helper()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		frame()
	}
	long := "第 00001 行：" + strings.Repeat("长行文本虚拟化布局abcdefg0123456789;", 60)
	clip := input.NewMemoryClipboard()
	clip.WriteText(long)
	ta.Editor().Clipboard = clip
	pushClick := func(p geom.Point) {
		t0 := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: t0})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: t0.Add(10 * time.Millisecond)})
	}
	key := func(code input.KeyCode, mods input.Modifiers) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: code, Mods: mods, Time: time.Now()})
		c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: code, Mods: mods, Time: time.Now()})
	}
	// 聚焦 → Ctrl+A 全选旧多行内容 → 粘贴长行（替换为单行）。
	pushClick(geom.Pt(200, 60))
	frame()
	key(input.CodeA, input.ModControl)
	key(input.CodeV, input.ModControl)
	frame()
	if ta.Editor().LineCount() != 1 {
		t.Fatalf("全选粘贴后应为单行: %d", ta.Editor().LineCount())
	}
	// 水平滚轮滚到中段。
	for i := 0; i < 120; i++ {
		c.PushEvent(&input.WheelEvent{Pos: geom.Pt(200, 60), Delta: geom.Pt(60, 0), Time: time.Now()})
	}
	frame()
	// 中段点击定位插入符后回车（真实序列：KeyDown → WM_CHAR '\r'）。
	pushClick(geom.Pt(400, 60))
	frame()
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnter, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: input.CodeEnter, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "\r", Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: input.CodeEnter, Time: time.Now()})
	frame()
	if ta.Editor().LineCount() != 2 {
		t.Fatalf("回车后应为两行: %d", ta.Editor().LineCount())
	}
	first := backingBytes(c.Backing())
	// oracle：同状态强制整树重建（不改布局/内容），得到全量重绘帧。
	ta.MarkDirty()
	frame()
	second := backingBytes(c.Backing())
	const w = 900
	diff := 0
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for j := 0; j+3 < len(first) && j+3 < len(second); j += 4 {
		d := int(first[j]) - int(second[j])
		if d < 0 {
			d = -d
		}
		if d > taPixelTol {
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
		t.Fatalf("横滚后回车首帧与全量重绘不一致: diff=%d bbox=(%d,%d)-(%d,%d)",
			diff, minX, minY, maxX, maxY)
	}
}
