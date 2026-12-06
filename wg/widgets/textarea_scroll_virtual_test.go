package widgets

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
)

// T5 滚动/虚拟化/缓存边界矩阵：滚轮（整格与高精度）、滚动条可见性/占位/
// 两趟收敛、拖动与轨道翻页、像素偏移与末行完整、插入符滚入、深跳行映射、
// 缓存上限（GAP-CACHE-JUMP）、长行窗口 guard。像素 blit 由根包
// TestTextArea*PixelEqual 覆盖（本文件不重复渲染基建）。

func taWheel(r *controlRig, dx, dy float32, mods input.Modifiers) bool {
	return r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(dx, dy), Mods: mods, Pos: geom.Pt(20, 20)})
}

// taCaretVisible 断言插入符整行在视口内。
func taCaretVisible(t *testing.T, ta *TextArea) {
	t.Helper()
	e := ta.Editor()
	cy := float32(e.LineOf(e.FocusPosition())) * ta.lineH
	if cy < ta.scrollPx-0.5 || cy+ta.lineH > ta.scrollPx+ta.innerH+0.5 {
		t.Fatalf("插入符行未整行可见: cy=%v view=[%v,%v]", cy, ta.scrollPx, ta.scrollPx+ta.innerH)
	}
}

// TestTextAreaWheelMatrix 滚轮：方向/整格步长、顶底 clamp 无 overscroll、
// 高精度 delta 累积不跳变（GAP-WHEEL-HIPREC）、纵向不改 hOff、不动 caret、
// 横向/Shift+滚轮、滚轮归属（文本框消费不冒泡）。
func TestTextAreaWheelMatrix(t *testing.T) {
	r, ta := mountAt(t, manyLines(300), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	caret0 := e.FocusPosition()

	// 60 像素 = 3 行（既有整格契约）。
	taWheel(r, 0, 60, 0)
	if ta.scrollPx != 3*ta.lineH {
		t.Fatalf("整格滚轮步长 %v，期望 %v", ta.scrollPx, 3*ta.lineH)
	}
	if ta.hOff != 0 || e.FocusPosition() != caret0 {
		t.Fatalf("纵向滚轮改了 hOff/caret: h=%v pos=%d", ta.hOff, e.FocusPosition())
	}
	// 顶部 clamp：无负偏移。
	for i := 0; i < 3; i++ {
		taWheel(r, 0, -120, 0)
	}
	if ta.scrollPx != 0 || ta.TopLine() != 0 || ta.scroller.Value != 0 {
		t.Fatalf("顶部 clamp: px=%v top=%d val=%v", ta.scrollPx, ta.TopLine(), ta.scroller.Value)
	}
	// 底部 clamp：不越界。
	for i := 0; i < 200; i++ {
		taWheel(r, 0, 60, 0)
	}
	if want := maxScrollPx(ta); ta.scrollPx != want || ta.scroller.Value != ta.scroller.Max {
		t.Fatalf("底部 clamp: px=%v want=%v val=%v/%v", ta.scrollPx, want, ta.scroller.Value, ta.scroller.Max)
	}

	// 高精度：亚半步 delta 不得被放大成 ±3 行（GAP-WHEEL-HIPREC）。
	r2, ta2 := mountAt(t, manyLines(60), 360, 140)
	focusTA(r2, ta2)
	taWheel(r2, 0, 10, 0)
	if ta2.scrollPx != 0 {
		t.Fatalf("10px 滚轮不应跳行: scrollPx=%v", ta2.scrollPx)
	}
	taWheel(r2, 0, 10, 0) // 累计 20 ≈ 一行
	if ta2.scrollPx != ta2.lineH {
		t.Fatalf("累计 20px 应滚一行: %v", ta2.scrollPx)
	}
	taWheel(r2, 0, -10, 0) // 累计余量 -11 ≈ 回退一行
	if ta2.scrollPx != 0 {
		t.Fatalf("反向 10px 应回退一行: %v", ta2.scrollPx)
	}

	// 横向滚轮与 Shift+滚轮；纵向滚轮不改 hOff。
	r3, ta3 := mountAt(t, longLine(), 360, 140)
	focusTA(r3, ta3)
	ta3.refresh()
	taWheel(r3, 60, 0, 0)
	if ta3.hOff <= 0 {
		t.Fatalf("横向滚轮未推进 hOff: %v", ta3.hOff)
	}
	hoff := ta3.hOff
	taWheel(r3, 0, -60, 0) // 纵向（内容单行不溢出，检查 hOff 不变）
	if ta3.hOff != hoff {
		t.Fatalf("纵向滚轮改了 hOff: %v -> %v", hoff, ta3.hOff)
	}
	taWheel(r3, 0, 60, input.ModShift)
	if ta3.hOff <= hoff {
		t.Fatalf("Shift+滚轮未推进 hOff: %v", ta3.hOff)
	}
	for i := 0; i < int(maxHOff(ta3)/60)+5; i++ {
		taWheel(r3, 60, 0, 0)
	}
	if ta3.hOff != maxHOff(ta3) {
		t.Fatalf("横向 clamp: %v want %v", ta3.hOff, maxHOff(ta3))
	}

	// 归属：文本框消费滚轮，事件不冒泡到父容器。
	parentCalls := 0
	r4, ta4 := mountAt(t, manyLines(60), 360, 140)
	taNode := ta4.rootNode
	r4.root.Remove(taNode)
	outer := scene.Stack().SetSize2(400, 260)
	outer.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "outer"})
	outer.Add(taNode)
	r4.root.Add(outer)
	r4.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))
	r4.disp.Set(outer, input.Handler{Wheel: func(*input.WheelEvent) bool {
		parentCalls++
		return true
	}})
	if !taWheel(r4, 0, 60, 0) {
		t.Fatal("文本框未消费滚轮")
	}
	if parentCalls != 0 {
		t.Fatalf("文本框滚动冒泡到父容器 %d 次", parentCalls)
	}
	// 文本框外、父容器内的滚轮由父容器消费。
	r4.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, 60), Pos: geom.Pt(380, 20)})
	if parentCalls != 1 {
		t.Fatalf("父容器未收到外部滚轮: %d", parentCalls)
	}
}

// TestTextAreaScrollbarVisibility Auto/Always/Never 的显示、占位与
// 恰好/1px 溢出边界；纵横双条两趟收敛与清空回填。
func TestTextAreaScrollbarVisibility(t *testing.T) {
	lineH := float32(21)
	// 恰好满屏（4 行 = 84 = baseH）：纵向条隐藏。
	exactH := 2*6 + 4*lineH
	_, ta := mountAt(t, "l1\nl2\nl3\nl4", 360, exactH)
	if ta.sb.Visible() || ta.needV {
		t.Fatalf("恰好满屏应隐藏纵向条: innerH=%v content=%v", ta.innerH, 4*ta.lineH)
	}
	if ta.innerW != ta.Width-2*ta.padX {
		t.Fatalf("无条时应铺满内边距: %v", ta.innerW)
	}
	// +1 行溢出：显示并占位。
	_, ta2 := mountAt(t, "l1\nl2\nl3\nl4\nl5", 360, exactH)
	if !ta2.sb.Visible() || !ta2.needV {
		t.Fatal("溢出一行应显示纵向条")
	}
	barT := ta2.scroller.ThicknessPx()
	if want := ta2.Width - 2*ta2.padX - (barT + taBarGap); ta2.innerW != want {
		t.Fatalf("纵向条占位 innerW=%v want %v", ta2.innerW, want)
	}

	// Always：短内容也显示并占位；Never：溢出也不显示不占位。
	r3 := newControlRig()
	ta3 := NewTextArea("")
	ta3.Value = "short"
	ta3.Width, ta3.Height = 360, 160
	ta3.VScrollbar = ScrollbarAlways
	r3.mount(ta3)
	if !ta3.sb.Visible() || ta3.innerW != 360-2*ta3.padX-(ta3.scroller.ThicknessPx()+taBarGap) {
		t.Fatalf("Always 应显示并占位: vis=%v innerW=%v", ta3.sb.Visible(), ta3.innerW)
	}
	r4, ta4 := mountAt(t, manyLines(60), 360, 140)
	ta4.VScrollbar, ta4.HScrollbar = ScrollbarNever, ScrollbarNever
	ta4.Build(r4.ctx) // 策略在 Build 期生效
	if ta4.sb.Visible() || ta4.hb.Visible() || ta4.innerW != 360-2*ta4.padX {
		t.Fatalf("Never 不应显示/占位: sb=%v hb=%v innerW=%v",
			ta4.sb.Visible(), ta4.hb.Visible(), ta4.innerW)
	}

	// 横向恰好/1px：按逐字 advance 精确构造边界。
	font := text.DefaultFont(14)
	rs := make([]rune, 40)
	for i := range rs {
		rs[i] = 'i'
	}
	adv := text.RunAdvances(rs, font)
	lineW := float32(0)
	for _, a := range adv {
		lineW += a
	}
	r5 := newControlRig()
	ta5 := NewTextArea("")
	ta5.Width = lineW + 2*11 // padX=11：内宽恰好等于行宽
	ta5.Height = 160
	ta5.Value = string(rs)
	r5.mount(ta5)
	if ta5.hb.Visible() || ta5.needH {
		t.Fatalf("横向恰好应隐藏: maxW=%v innerW=%v", ta5.maxLineW, ta5.innerW)
	}
	r6 := newControlRig()
	ta6 := NewTextArea("")
	ta6.Width = lineW + 2*11
	ta6.Height = 160
	ta6.Value = string(rs) + "i" // 超 1 个字宽
	r6.mount(ta6)
	if !ta6.hb.Visible() || !ta6.needH {
		t.Fatal("横向溢出应显示横向条")
	}

	// 纵横双条两趟收敛。
	_, ta7 := mountAt(t, fmt.Sprintf("%s\n%s", longLine(), manyLines(20)), 240, 90)
	if !ta7.needV || !ta7.needH || !ta7.sb.Visible() || !ta7.hb.Visible() {
		t.Fatalf("双轴溢出应同时显示两条: v=%v h=%v", ta7.needV, ta7.needH)
	}
	vT, hT := ta7.scroller.ThicknessPx(), ta7.hscroller.ThicknessPx()
	if want := 240 - 2*ta7.padX - (vT + taBarGap); ta7.innerW != want {
		t.Fatalf("双条 innerW=%v want %v", ta7.innerW, want)
	}
	if want := 90 - 2*ta7.padY - (hT + taBarGap); ta7.innerH != want {
		t.Fatalf("双条 innerH=%v want %v", ta7.innerH, want)
	}
	// 清空：两条隐藏、内边距回填。
	ta7.Editor().SelectAll()
	ta7.Editor().DeleteBackward()
	ta7.refresh()
	if ta7.sb.Visible() || ta7.hb.Visible() || ta7.innerW != 240-2*ta7.padX || ta7.innerH != 90-2*ta7.padY {
		t.Fatalf("清空后条/占位未回填: v=%v h=%v inner=%vx%v",
			ta7.sb.Visible(), ta7.hb.Visible(), ta7.innerW, ta7.innerH)
	}
}

// TestTextAreaScrollbarDragMatrix 拖动滑块（含拖出轨道 clamp）、轨道翻页、
// 滚动条操作不改选区/焦点/插入符。
func TestTextAreaScrollbarDragMatrix(t *testing.T) {
	r, ta := mountAt(t, manyLines(100), 360, 140)
	e := ta.Editor()
	e.SetSelection(input.RangeOf(e.LineStart(2), e.LineStart(3)))
	r.fm.Focus(ta.focus)
	sel, pos := e.Selection(), e.FocusPosition()
	bar := ta.scroller
	// 拖出轨道下端：夹到底。
	dragBarBy(r, bar, 0, (bar.trackLen-bar.thumbLen)*3)
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("拖出轨道未夹到底: %v want %v", ta.scrollPx, maxScrollPx(ta))
	}
	// 拖出轨道上端：夹到顶。
	dragBarBy(r, bar, 0, -(bar.trackLen-bar.thumbLen)*3)
	if ta.scrollPx != 0 {
		t.Fatalf("拖出轨道未夹到顶: %v", ta.scrollPx)
	}
	// 横向拖出轨道：夹到行尾。
	r2, ta2 := mountAt(t, longLine(), 360, 140)
	ta2.refresh()
	h := ta2.hscroller
	dragBarBy(r2, h, (h.trackLen-h.thumbLen)*3, 0)
	if ta2.hOff != maxHOff(ta2) {
		t.Fatalf("横向拖出轨道未夹到行尾: %v want %v", ta2.hOff, maxHOff(ta2))
	}
	// 选区/插入符/焦点均未被滚动条操作改变。
	if e.Selection() != sel || e.FocusPosition() != pos || r.fm.Current() != ta.focus {
		t.Fatalf("滚动条操作改了选区/焦点: sel=%v pos=%d focus=%v",
			e.Selection(), e.FocusPosition(), r.fm.Current())
	}
	// 点轨道翻页方向正确（顶部向下翻）。
	r3, ta3 := mountAt(t, manyLines(200), 360, 140)
	ta3.refresh()
	track := ta3.sb.BoundsInRoot()
	px, py := track.Min.X+track.W()/2, track.Max.Y-6
	t0 := time.Now()
	r3.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0})
	r3.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: geom.Pt(px, py), PosRoot: geom.Pt(px, py), Time: t0.Add(16 * time.Millisecond)})
	if ta3.scrollPx <= 0 {
		t.Fatalf("轨道下方点击未翻页: %v", ta3.scrollPx)
	}
	if ta3.scroller.Value != ta3.scrollPx {
		t.Fatalf("翻页后滑块值不同步: %v/%v", ta3.scroller.Value, ta3.scrollPx)
	}
}

// TestTextAreaScrollPixelMatrix 像素偏移：maxScrollPx、末行完整可见、整像素
// 偏移；增删行与 resize 后量程收敛；顶部插入无内容锚定（编辑必拉回插入符）。
func TestTextAreaScrollPixelMatrix(t *testing.T) {
	r, ta := mountAt(t, manyLines(200), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	taKey(r, input.CodeEnd, input.ModControl)
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("Ctrl+End 未到底: %v want %v", ta.scrollPx, maxScrollPx(ta))
	}
	if ta.scrollPx != float32(int(ta.scrollPx)) {
		t.Fatalf("滚动偏移非整像素: %v", ta.scrollPx)
	}
	last := e.LineCount() - 1
	cy := float32(last) * ta.lineH
	if cy < ta.scrollPx-0.5 || cy+ta.lineH > ta.scrollPx+ta.innerH+0.5 {
		t.Fatalf("末行未完整可见: cy=%v view=[%v,%v]", cy, ta.scrollPx, ta.scrollPx+ta.innerH)
	}
	// 深位换行：量程增大、偏移跟随插入符夹紧。
	oldMax := maxScrollPx(ta)
	typeEnter(r)
	if e.LineCount() != 202 {
		t.Fatalf("深位换行行数 %d", e.LineCount())
	}
	if maxScrollPx(ta) != oldMax+ta.lineH {
		t.Fatalf("增行后量程 %v want %v", maxScrollPx(ta), oldMax+ta.lineH)
	}
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("增行后偏移未跟随到底: %v", ta.scrollPx)
	}
	// 全选删除：量程归零、条隐藏。
	e.SelectAll()
	taKey(r, input.CodeDelete, 0)
	if ta.scrollPx != 0 || ta.scroller.Max != 0 || ta.sb.Visible() {
		t.Fatalf("清空后量程/偏移/条: px=%v max=%v vis=%v", ta.scrollPx, ta.scroller.Max, ta.sb.Visible())
	}

	// resize（容器重建）：高度缩小后量程收敛、旧偏移被夹紧。
	r2, ta2 := mountAt(t, manyLines(100), 360, 200)
	focusTA(r2, ta2)
	taKey(r2, input.CodeEnd, input.ModControl)
	ta2.Height = 60
	ta2.Build(r2.ctx) // 容器 resize 走重建
	if got, want := maxScrollPx(ta2), float32(ta2.Editor().LineCount())*ta2.lineH-ta2.innerH; got != want {
		t.Fatalf("resize 后量程 %v want %v", got, want)
	}
	if ta2.scrollPx < 0 || ta2.scrollPx > maxScrollPx(ta2) {
		t.Fatalf("resize 后偏移越界: %v/%v", ta2.scrollPx, maxScrollPx(ta2))
	}
	// 宽度缩小触发横向条（双轴两趟）：滚动后偏移仍在量程内。
	ta2.Width = 120
	ta2.Build(r2.ctx)
	if maxW := ta2.maxLineW; maxW > 0 && ta2.hOff > maxHOff(ta2)+0.5 {
		t.Fatalf("resize 后横向偏移越界: %v/%v", ta2.hOff, maxHOff(ta2))
	}

	// 顶部插入锚定契约：无内容锚定——编辑必把插入符（顶部）拉回视口。
	r3, ta3 := mountAt(t, manyLines(60), 360, 100)
	focusTA(r3, ta3)
	for i := 0; i < 10; i++ {
		taWheel(r3, 0, 60, 0)
	}
	if ta3.scrollPx == 0 {
		t.Fatal("滚轮未离开顶部")
	}
	taType(r3, "x", 0) // 插入符仍在文首
	if ta3.scrollPx != 0 {
		t.Fatalf("编辑后应拉回插入符（无内容锚定）: %v", ta3.scrollPx)
	}
}

// TestTextAreaCaretRevealMatrix 插入符自动滚入：PageUp/Down 导航、深位
// 回车/粘贴/IME 提交；滚轮/滚动条不拽回插入符。
func TestTextAreaCaretRevealMatrix(t *testing.T) {
	r, ta := mountAt(t, manyLines(80), 360, 100)
	e := ta.Editor()
	focusTA(r, ta)
	// PageDown 导航：插入符滚入。
	for i := 0; i < 3; i++ {
		taKey(r, input.CodePageDown, 0)
	}
	taCaretVisible(t, ta)
	// Ctrl+End：底部、末行完整。
	taKey(r, input.CodeEnd, input.ModControl)
	taCaretVisible(t, ta)
	if ta.scrollPx != maxScrollPx(ta) {
		t.Fatalf("Ctrl+End 未到底: %v", ta.scrollPx)
	}
	// 滚轮离开：不拽回插入符。
	caret := e.FocusPosition()
	for i := 0; i < 40; i++ {
		taWheel(r, 0, -120, 0)
	}
	if e.FocusPosition() != caret {
		t.Fatalf("滚轮移动了插入符: %d -> %d", caret, e.FocusPosition())
	}
	if ta.TopLine() != 0 {
		t.Fatalf("滚轮回顶失败: top=%d", ta.TopLine())
	}
	// 深位回车：插入符滚回。
	e.SetSelection(input.RangeAt(e.LineStart(70)))
	for i := 0; i < 20; i++ {
		taWheel(r, 0, -120, 0)
	}
	typeEnter(r)
	taCaretVisible(t, ta)
	// 深位粘贴：插入符滚回。
	clip := input.NewMemoryClipboard()
	e.Clipboard = clip
	clip.WriteText("paste")
	for i := 0; i < 20; i++ {
		taWheel(r, 0, -120, 0)
	}
	taClipKeys(r, input.CodeV, input.ModControl)
	taCaretVisible(t, ta)
	// 深位 IME 提交：插入符滚回。
	p := e.FocusPosition()
	e.SetComposingRegion(p, p, "ni")
	for i := 0; i < 20; i++ {
		taWheel(r, 0, -120, 0)
	}
	e.CommitComposingWith("你")
	taCaretVisible(t, ta)
	// 滚动条拖动：不拽回插入符。
	bar := ta.scroller
	caret = e.FocusPosition()
	dragBarBy(r, bar, 0, (bar.trackLen-bar.thumbLen)*2)
	if e.FocusPosition() != caret {
		t.Fatalf("拖动滚动条移动了插入符: %d -> %d", caret, e.FocusPosition())
	}
}

// TestTextAreaDeepJumpMatrix 深跳（Ctrl+End/拖滑块/点击深行）后可见行
// 与模型逐行一致。
func TestTextAreaDeepJumpMatrix(t *testing.T) {
	r, ta := mountAt(t, manyLines(800), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	check := func() {
		t.Helper()
		top := ta.TopLine()
		last := top + ta.rowsVisible
		if n := e.LineCount(); last > n {
			last = n
		}
		for line := top; line < last; line++ {
			n := ta.nodes[line]
			if n == nil || n.Text() == nil || n.Text().Src != e.LineText(line) {
				t.Fatalf("深跳后行 %d 文本不一致（top=%d）", line, top)
			}
		}
	}
	taKey(r, input.CodeEnd, input.ModControl)
	if ta.TopLine() == 0 {
		t.Fatal("Ctrl+End 后未跳到底部")
	}
	check()
	// 拖滑块到中段（从底部向上拖半程）。
	bar := ta.scroller
	dragBarBy(r, bar, 0, -(bar.trackLen-bar.thumbLen)*0.5)
	mid := ta.TopLine()
	if mid < 100 || mid > 700 {
		t.Fatalf("拖滑块到中段 top=%d", mid)
	}
	check()
	// 点击可见第 3 行：落点行号 = top+2。
	r.click(ta.padX+2, taLineY(ta, 2))
	if got, want := e.LineOf(e.FocusPosition()), ta.TopLine()+2; got != want {
		t.Fatalf("深跳点击落行 %d，期望 %d", got, want)
	}
	check()
	// Ctrl+Home 回顶。
	taKey(r, input.CodeHome, input.ModControl)
	if ta.TopLine() != 0 {
		t.Fatalf("Ctrl+Home 未回顶: %d", ta.TopLine())
	}
	check()
}

// TestTextAreaCacheBound 缓存上限（GAP-CACHE-JUMP）：逐步下跳再逐步上跳、
// 顶底反复往返后 CachedLines 仍有界（≤700）。
func TestTextAreaCacheBound(t *testing.T) {
	r, ta := mountAt(t, manyLines(5000), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	// 逐步向下跳（每 100 行）再逐步回跳：下行时 prune 裁上方，上行时
	// 旧的下方行不能被无限保留。
	for k := int32(100); k <= 5000; k += 100 {
		e.SetSelection(input.RangeAt(e.LineStart(k)))
	}
	for k := int32(4900); k >= 0; k -= 100 {
		e.SetSelection(input.RangeAt(e.LineStart(k)))
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("顶底往返后行缓存失控: %d（GAP-CACHE-JUMP）", n)
	}
	// 顶底反复跳 5 轮：仍有界，可见行仍与模型一致。
	for i := 0; i < 5; i++ {
		e.SetSelection(input.RangeAt(e.LineStart(4999)))
		e.SetSelection(input.RangeAt(0))
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("反复顶底跳后行缓存失控: %d", n)
	}
	top := ta.TopLine()
	for line := top; line <= top+ta.rowsVisible && line < e.LineCount(); line++ {
		if n := ta.nodes[line]; n == nil || n.Text() == nil || n.Text().Src != e.LineText(line) {
			t.Fatalf("缓存裁剪后行 %d 内容错误", line)
		}
	}
}

// TestTextAreaHorizontalWindowMatrix 长行窗口：只排可视前缀、窗口含左 guard、
// 不切字形、中段插入符横向滚入、点击按 hOff。
func TestTextAreaHorizontalWindowMatrix(t *testing.T) {
	r, ta := mountAt(t, longLine(), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	taKey(r, input.CodeEnd, input.ModControl) // 文末：横向滚到行尾
	if ta.hOff != maxHOff(ta) || ta.hOff <= 0 {
		t.Fatalf("End 后 hOff=%v want %v", ta.hOff, maxHOff(ta))
	}
	rs, cum := ta.hLine(0)
	span := ta.winSpan[0]
	if int(span[1]-span[0]) >= len(rs) {
		t.Fatalf("长行不应整行排版: shown=%d total=%d", span[1]-span[0], len(rs))
	}
	// 左 guard：窗口起点从视口左缘之前开始（不是从 hOff 处硬切）。
	if span[0] > 0 && cum[span[0]] > ta.hOff {
		t.Fatalf("窗口起点未含左保护: cum[%d]=%v hOff=%v", span[0], cum[span[0]], ta.hOff)
	}
	// 节点向左延伸到 guard 内、向右延伸出视口（视口边缘裁切而不是节点内切字）。
	if ta.nodeX[0] > 0 || ta.nodeX[0] < -2*taHGuard {
		t.Fatalf("节点 X 越出 guard 范围: %v", ta.nodeX[0])
	}
	if span[1] < int32(len(rs)) && cum[span[1]]-ta.hOff < ta.innerW {
		t.Fatalf("窗口右缘未覆盖视口: cum=%v hOff=%v innerW=%v", cum[span[1]], ta.hOff, ta.innerW)
	}
	// 中段插入符：横向滚入视口（不是行首/行尾）。
	mid := e.LineEnd(0) / 2
	e.SetSelection(input.RangeAt(mid))
	ta.refresh()
	if ta.hOff <= 0 || ta.hOff >= maxHOff(ta) {
		t.Fatalf("中段插入符应把 hOff 滚入中间: %v/%v", ta.hOff, maxHOff(ta))
	}
	_, cumM := ta.hLine(0)
	cx := cumM[mid] - ta.hOff
	if cx < -0.5 || cx > ta.innerW+0.5 {
		t.Fatalf("中段插入符横向越界: cx=%v innerW=%v", cx, ta.innerW)
	}
	// 点击按 hOff：视口左缘点击列 > 0 且与窗口起点一致。
	r.click(ta.padX+1, taLineY(ta, 0))
	col := e.FocusPosition() - e.LineStart(0)
	if col <= 0 {
		t.Fatalf("横向滚动后点击左缘列应 > 0: %d", col)
	}
	_, cum2 := ta.hLine(0)
	if colX := cum2[col]; colX < ta.hOff-1 || colX > ta.hOff+2*10 {
		t.Fatalf("点击列 %d 的绝对 X=%v 与 hOff=%v 不匹配", col, colX, ta.hOff)
	}
	// Home 回左缘。
	taKey(r, input.CodeHome, input.ModControl)
	if ta.hOff != 0 {
		t.Fatalf("Home 后横向未归零: %v", ta.hOff)
	}
}

// TestTextAreaEnterAfterHScrollResetsNodeX 横滚后回车：行节点的水平位置
// 必须按新的 hOff 重设（FIX-TA-NODEX-CACHE：invalidateH 清空 nodeX 表后，
// 缺失项按 0 比较会把"应挪到 0"误判成未变，旧水平偏移残留在节点上）。
func TestTextAreaEnterAfterHScrollResetsNodeX(t *testing.T) {
	r, ta := mountAt(t, longLine(), 360, 140)
	focusTA(r, ta)
	taKey(r, input.CodeEnd, input.ModControl) // 横滚到行尾
	if ta.hOff <= 0 {
		t.Fatalf("End 后应横向滚动: %v", ta.hOff)
	}
	typeEnter(r)
	if ta.hOff != 0 {
		t.Fatalf("回车后 hOff 应归零: %v", ta.hOff)
	}
	viewMin := ta.view.BoundsInRoot().Min.X
	if b := ta.nodes[0].BoundsInRoot(); !taNear(b.Min.X, viewMin) {
		t.Fatalf("行0 节点未按新 hOff 重定位: X=%v want %v", b.Min.X, viewMin)
	}
}

// TestTextAreaRebuildCaretKeepsCaretLine 重建后插入符必须仍在当前光标行
// （FIX-TA-CARET-CACHE：lastCaret 跨 Build 未重置，新插入符节点停在
// 首行左上——resize/主题重建后光标位置错）。
func TestTextAreaRebuildCaretKeepsCaretLine(t *testing.T) {
	r, ta := mountTA(t, manyLines(6))
	e := ta.Editor()
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(e.LineStart(2)))
	wantX := ta.view.BoundsInRoot().Min.X
	wantY := ta.view.BoundsInRoot().Min.Y + 2*ta.lineH
	taRebuild(r, ta)
	if !ta.caret.Visible() {
		t.Fatal("重建后插入符应可见")
	}
	if b := ta.caret.BoundsInRoot(); !taNear(b.Min.X, wantX) || !taNear(b.Min.Y, wantY) {
		t.Fatalf("重建后插入符位置 (%v,%v)，期望 (%v,%v)", b.Min.X, b.Min.Y, wantX, wantY)
	}
}
