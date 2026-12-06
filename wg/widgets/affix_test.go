package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// boxProbe 是固定尺寸的内容探针（记录最近一次构建出的节点）。
type boxProbe struct {
	w, h float32
	node *scene.Node
}

func (p *boxProbe) Build(*ui.BuildContext) *scene.Node {
	p.node = scene.Box(scene.BoxSpec{}).SetSize2(p.w, p.h)
	return p.node
}

// newAffixPage 组装“长页 + Affix”：before/after 为占位行高。
func newAffixPage(before, after float32, a *Affix) *multiWidget {
	return &multiWidget{parts: []ui.Widget{&labelSpacer{h: before}, a, &labelSpacer{h: after}}}
}

// TestAffixFlowFixedBack 完整状态机：流内 → 固定（占位）→ 滚动保持 →
// 回滚还原；回调只在翻转时一次。
func TestAffixFlowFixedBack(t *testing.T) {
	top := float32(50)
	child := &boxProbe{w: 80, h: 20}
	a := NewAffix(child)
	a.OffsetTop = &top
	var seq []bool
	a.OnAffixChange = func(v bool) { seq = append(seq, v) }
	c, sc := mountFixed(t, scene.Vertical, 300, 200, newAffixPage(400, 600, a))
	vp := sc.view.BoundsInRoot()

	if a.Affixed() {
		t.Fatal("初始不应固定")
	}
	if got := child.node.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+400) {
		t.Fatalf("初始流内 y = %v", got)
	}
	scrollTo(t, c, sc, 351) // 占位顶越过阈值 → 翻转
	frame(t, c)             // 结构切换在下一帧重建
	if !a.Affixed() {
		t.Fatal("越过阈值应固定")
	}
	if got := child.node.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+50) {
		t.Fatalf("固定 y = %v，应 %v", got, vp.Min.Y+50)
	}
	if ph := a.Node(); ph == nil || !approx(ph.Size().H, 20) || !approx(ph.Size().W, 80) {
		t.Fatalf("占位应为流内实测 80×20，got %v", ph)
	}
	scrollTo(t, c, sc, 500) // 继续滚动：固定项不漂移
	if got := child.node.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+50) {
		t.Fatalf("滚动中固定 y 漂移 = %v", got)
	}
	scrollTo(t, c, sc, 0) // 回滚 → 翻转回流程
	frame(t, c)
	if a.Affixed() {
		t.Fatal("回滚应还原")
	}
	if got := child.node.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+400) {
		t.Fatalf("还原后流内 y = %v", got)
	}
	if len(seq) != 2 || seq[0] != true || seq[1] != false {
		t.Fatalf("回调序列 = %v，应 [true false]", seq)
	}
}

// TestAffixNilOffsetDefaults 双 nil → 顶部按 0；只设 offsetBottom → 顶部
// 不判定；双设 → 顶部优先。
func TestAffixNilOffsetDefaults(t *testing.T) {
	// 双 nil。
	a := NewAffix(&boxProbe{w: 60, h: 20})
	c, sc := mountFixed(t, scene.Vertical, 300, 200, newAffixPage(400, 600, a))
	scrollTo(t, c, sc, 400) // 占位顶 == 视口顶
	if a.Affixed() {
		t.Fatal("双 nil 等于边界不应固定")
	}
	scrollTo(t, c, sc, 401)
	frame(t, c)
	if !a.Affixed() {
		t.Fatal("双 nil 越过视口顶应固定")
	}
	c.Close()

	// 只设 offsetBottom：顶部阈值 0 不判定。
	bottom := float32(100)
	b := NewAffix(&boxProbe{w: 60, h: 20})
	b.OffsetBottom = &bottom
	c2, sc2 := mountFixed(t, scene.Vertical, 300, 200, newAffixPage(0, 600, b))
	scrollTo(t, c2, sc2, 50) // 占位顶已越过视口顶；底部条件不成立
	if b.Affixed() {
		t.Fatal("只设 offsetBottom 时顶部判定必须关闭")
	}
	c2.Close()

	// 双设：初始底部生效，顶部条件满足后顶部优先。
	top := float32(50)
	dp := &boxProbe{w: 60, h: 20}
	d := NewAffix(dp)
	d.OffsetTop, d.OffsetBottom = &top, fp(1000)
	c3, sc3 := mountFixed(t, scene.Vertical, 300, 200, newAffixPage(400, 600, d))
	vp := sc3.view.BoundsInRoot()
	frame(t, c3) // 初始底部翻转后的重建
	if !d.Affixed() {
		t.Fatal("初始应满足底部条件")
	}
	if got := dp.node.BoundsInRoot().Min.Y; !approx(got, vp.Max.Y-1000-20) {
		t.Fatalf("双设初始应按底部落位: y=%v", got)
	}
	scrollTo(t, c3, sc3, 360)
	if got := dp.node.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+50) {
		t.Fatalf("双设同时满足应顶部优先: y=%v", got)
	}
	c3.Close()
}

// TestAffixNoScrollAncestor 无 Scroll 祖先：惰性渲染子内容。
func TestAffixNoScrollAncestor(t *testing.T) {
	p := &boxProbe{w: 60, h: 20}
	a := NewAffix(p)
	n := a.Build(testCtx())
	if n != p.node || a.Affixed() {
		t.Fatal("无滚动祖先时应原样渲染子内容且不固定")
	}
}

// TestAffixRebuildKeepsState 固定态下无关重建：状态保持、回调不重复、
// 落位不变。
func TestAffixRebuildKeepsState(t *testing.T) {
	top := float32(50)
	child := &boxProbe{w: 80, h: 20}
	a := NewAffix(child)
	a.OffsetTop = &top
	var calls int
	a.OnAffixChange = func(bool) { calls++ }
	c, sc := mountFixed(t, scene.Vertical, 300, 200, newAffixPage(400, 600, a))
	scrollTo(t, c, sc, 360)
	frame(t, c)
	if !a.Affixed() || calls != 1 {
		t.Fatalf("固定失败: affixed=%v calls=%d", a.Affixed(), calls)
	}
	y := child.node.BoundsInRoot().Min.Y
	a.MarkDirty()
	frame(t, c)
	if !a.Affixed() || calls != 1 {
		t.Fatalf("重建后状态丢失/回调重复: affixed=%v calls=%d", a.Affixed(), calls)
	}
	if got := child.node.BoundsInRoot().Min.Y; !approx(got, y) {
		t.Fatalf("重建后落位漂移: %v → %v", y, got)
	}
}

// TestAffixChildStateAcrossToggle 子控件实例状态跨固定/还原保持（值、焦点）。
func TestAffixChildStateAcrossToggle(t *testing.T) {
	top := float32(50)
	in := &Input{Value: "abc", Width: 120}
	a := NewAffix(in)
	a.OffsetTop = &top
	c, sc := mountFixed(t, scene.Vertical, 300, 200, newAffixPage(400, 600, a))
	scrollTo(t, c, sc, 300) // 输入框可见且未到阈值
	b := in.node.BoundsInRoot()
	p := geom.Pt(b.Min.X+10, b.Min.Y+5)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: p, PosRoot: p, Time: now.Add(10 * time.Millisecond)})
	frame(t, c)
	if in.focus == nil || !in.focus.Focused() {
		t.Fatal("点击后输入框应聚焦")
	}
	scrollTo(t, c, sc, 360)
	frame(t, c)
	if !a.Affixed() {
		t.Fatal("应固定")
	}
	if in.Value != "abc" || in.focus == nil || !in.focus.Focused() {
		t.Fatalf("固定后子控件状态丢失: value=%q focused=%v", in.Value,
			in.focus != nil && in.focus.Focused())
	}
	scrollTo(t, c, sc, 300)
	frame(t, c)
	if a.Affixed() {
		t.Fatal("应还原")
	}
	if in.Value != "abc" || in.focus == nil || !in.focus.Focused() {
		t.Fatalf("还原后子控件状态丢失: value=%q focused=%v", in.Value,
			in.focus != nil && in.focus.Focused())
	}
}
