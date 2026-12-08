package ui

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// ── Base ────────────────────────────────────────────────────────────

func TestSetStateMarksDirtyAndInvalidates(t *testing.T) {
	b := &Base{}
	frames := 0
	b.Attach(func() { frames++ })
	if b.Dirty() {
		t.Fatal("新组件不该是脏的")
	}
	b.SetState(func() {})
	if !b.Dirty() {
		t.Fatal("SetState 未标脏")
	}
	if frames != 1 {
		t.Fatalf("请求帧 %d 次", frames)
	}
	b.Rebuild()
	if b.Dirty() {
		t.Fatal("Rebuild 后仍是脏的")
	}
	if b.Builds() != 1 {
		t.Fatalf("重建计数 = %d", b.Builds())
	}
}

func TestSetStateWithoutAttachDoesNotPanic(t *testing.T) {
	b := &Base{}
	b.SetState(func() {})
	if !b.Dirty() {
		t.Fatal("未挂载时也应标脏")
	}
}

func TestBaseDetachStopsInvalidate(t *testing.T) {
	b := &Base{}
	frames := 0
	b.Attach(func() { frames++ })
	b.Detach()
	b.SetState(func() {})
	if frames != 0 {
		t.Fatal("解挂后仍请求帧")
	}
}

func TestBuildContextDefaults(t *testing.T) {
	var c *BuildContext
	if c.ThemeOr() == nil {
		t.Fatal("nil ctx 应返回默认主题")
	}
	if got := c.Motion(200); got != 200 {
		t.Fatalf("Motion = %v", got)
	}
	c = &BuildContext{Media: MediaQuery{ReduceMotion: true}}
	if got := c.Motion(200); got != 0 {
		t.Fatal("减少动效时时长应归零")
	}
}

// ── 样式 ────────────────────────────────────────────────────────────

func TestStateSetStatusPriority(t *testing.T) {
	// 禁用的选中项被 hover：应显示禁用，否则用户以为能点。
	s := StateDisabled | StateSelected | StateHover
	if s.Status() != StatusDisabled {
		t.Fatalf("Status = %v", s.Status())
	}
	if (StateHover | StateSelected).Status() != StatusHover {
		t.Fatal("hover 应优先于 selected")
	}
	if StateSet(0).Status() != StatusNormal {
		t.Fatal("空集应为常态")
	}
}

func TestResolveStyleVariants(t *testing.T) {
	th := theme.Default()
	c := th.Color

	solid := ResolveStyle(th, VariantSolid, StatusNormal)
	if solid.Background != c.Primary || solid.Foreground != c.OnPrimary {
		t.Fatalf("实心配色错误: %+v", solid)
	}
	if solid.Opacity != 1 {
		t.Fatalf("常态不透明度 = %v", solid.Opacity)
	}

	hover := ResolveStyle(th, VariantSolid, StatusHover)
	if hover.Background == solid.Background {
		t.Fatal("hover 背景与常态相同")
	}

	// M8 对齐 antd：禁用不再用透明度降维，改用 disabled 专色
	//（bg=colorBgContainerDisabled #F5F5F5、文字 rgba(0,0,0,.25) 实色等价）。
	disabled := ResolveStyle(th, VariantSolid, StatusDisabled)
	if disabled.Opacity != 1 {
		t.Fatal("antd 禁用态不降不透明度（用专色）")
	}
	if disabled.Background != c.SurfaceDisabled || disabled.Foreground != c.BorderStrong {
		t.Fatalf("禁用专色错误: %+v", disabled)
	}

	outline := ResolveStyle(th, VariantOutline, StatusNormal)
	if outline.BorderWidth == 0 {
		t.Fatal("描边变体必须有边框宽度")
	}

	ghost := ResolveStyle(th, VariantGhost, StatusNormal)
	if ghost.BorderWidth != 0 {
		t.Fatal("幽灵变体不该有边框")
	}
}

func TestMetricsForSizes(t *testing.T) {
	th := theme.Default()
	s, m, l := MetricsFor(th, SizeSmall), MetricsFor(th, SizeMedium), MetricsFor(th, SizeLarge)
	if !(s.Height < m.Height && m.Height < l.Height) {
		t.Fatalf("高度不递增: %v %v %v", s.Height, m.Height, l.Height)
	}
	// antd contentFontSizeSM 默认等于 fontSize：small 只收窄高度/内边距，
	// 正文字号与 medium 一致；large 用 fontSizeLG。
	if s.Font != m.Font {
		t.Fatalf("small 与 medium 字号应一致: %v %v", s.Font, m.Font)
	}
	if !(m.Font < l.Font) {
		t.Fatalf("large 字号应更大: %v %v", m.Font, l.Font)
	}
}

func TestStyleOfCombines(t *testing.T) {
	th := theme.Default()
	st := StyleOf(th, VariantOutline, SizeSmall, StateHover|StateFocus)
	if st.Padding.Left() <= 0 {
		t.Fatal("缺少内边距")
	}
	if st.Radius != th.Radius.SM {
		t.Fatalf("小尺寸圆角 = %v", st.Radius)
	}
	// antd borderRadius 按档：large 走 borderRadiusLG(8)，此前误用 Base(6)。
	if lg := StyleOf(th, VariantOutline, SizeLarge, 0); lg.Radius != th.Radius.LG {
		t.Fatalf("大尺寸圆角 = %v，应 BorderRadiusLG %v", lg.Radius, th.Radius.LG)
	}
	// antd 5.29.3：default 按钮 hover 是文字/边框转 colorPrimaryHover，底色不变。
	if st.Border != th.Color.PrimaryHover || st.Foreground != th.Color.PrimaryHover {
		t.Fatalf("outline hover 应转 colorPrimaryHover: %+v", st)
	}
}

// ── 动画 ────────────────────────────────────────────────────────────

func TestControllerWallClock(t *testing.T) {
	c := NewController(100*time.Millisecond, func(p float32) float32 { return p }) // 线性
	c.Forward(0)
	c.Step(0) // 首帧锚定起点（Ticker 语义，progress 0）
	if !c.Step(50 * time.Millisecond) {
		t.Fatal("半程应仍在动")
	}
	if v := c.Value(); v < 0.49 || v > 0.51 {
		t.Fatalf("50ms 时值 = %v", v)
	}
	// 掉帧：直接跳到 150ms（超出时长）→ 必须落到终值，而不是"按帧计数走一半"。
	if c.Step(150 * time.Millisecond) {
		t.Fatal("超时长应结束")
	}
	if c.Value() != 1 || c.Status() != AnimCompleted {
		t.Fatalf("终值 = %v 状态 = %v", c.Value(), c.Status())
	}
}

// TestControllerStartAnchorsOnFirstTick 起点由首个 Step 的帧采样锚定：
// 事件到首帧之间的调度延迟不产生开场跳变（Flutter Ticker 语义）。
func TestControllerStartAnchorsOnFirstTick(t *testing.T) {
	c := NewController(100*time.Millisecond, func(p float32) float32 { return p })
	c.Forward(500 * time.Millisecond) // 事件时刻（例如上一帧快照）
	if c.Value() != 0 {
		t.Fatalf("起播即改变值：%v", c.Value())
	}
	c.Step(600 * time.Millisecond) // 首帧：锚定 600ms，progress 0
	if c.Value() != 0 {
		t.Fatalf("首帧值 = %v，应 0（起点锚定）", c.Value())
	}
	c.Step(650 * time.Millisecond) // 半程
	if v := c.Value(); v < 0.49 || v > 0.51 {
		t.Fatalf("半程 = %v", v)
	}
}

func TestControllerZeroDurationStillCompletes(t *testing.T) {
	// "减少动效"把时长归零：值立刻到位，但状态必须是完成——
	// 否则依赖"动画结束"的逻辑永远等不到。
	c := NewController(0, nil)
	c.Forward(0)
	if c.Value() != 1 {
		t.Fatalf("值 = %v", c.Value())
	}
	if c.Status() != AnimCompleted {
		t.Fatalf("状态 = %v", c.Status())
	}
}

func TestControllerReverse(t *testing.T) {
	c := NewController(100*time.Millisecond, nil)
	c.SetValue(1)
	c.Reverse(0)
	c.Step(0)
	c.Step(100 * time.Millisecond)
	if c.Value() != 0 {
		t.Fatalf("反向终值 = %v", c.Value())
	}
}

func TestControllerCurveApplied(t *testing.T) {
	ease := func(p float32) float32 { return p * p } // 慢进
	c := NewController(100*time.Millisecond, ease)
	c.Forward(0)
	c.Step(0)
	c.Step(50 * time.Millisecond)
	if v := c.Value(); v < 0.24 || v > 0.26 {
		t.Fatalf("曲线后值 = %v（线性会是 0.5）", v)
	}
}

func TestTweenAt(t *testing.T) {
	tw := Tween{From: 10, To: 20}
	if got := tw.At(0); got != 10 {
		t.Fatalf("起点 = %v", got)
	}
	if got := tw.At(1); got != 20 {
		t.Fatalf("终点 = %v", got)
	}
	if got := tw.At(0.5); got != 15 {
		t.Fatalf("中点 = %v", got)
	}
}

func TestImplicitDoesNotRestartOnSameTarget(t *testing.T) {
	im := NewImplicit(100*time.Millisecond, nil, 0)
	im.To(1, 0)
	im.Step(0)
	im.Step(50 * time.Millisecond)
	mid := im.Value()
	im.To(1, 50*time.Millisecond) // 目标没变：不该重启
	if im.Controller().Status() == AnimCompleted {
		t.Fatal("目标未变却重启了动画")
	}
	if im.Value() != mid {
		t.Fatalf("值被重置: %v → %v", mid, im.Value())
	}
	im.Step(100 * time.Millisecond)
	if im.Value() != 1 {
		t.Fatalf("终值 = %v", im.Value())
	}
}

// ── CSS 过渡语义补充（antd 动画基底）────────────────────────────────

// TestControllerSameTargetNoRestart：动画中重设相同目标不重启（否则每次
// Forward 都按全时长重新计时，动画被拉长）。
func TestControllerSameTargetNoRestart(t *testing.T) {
	c := NewController(100*time.Millisecond, theme.Linear)
	c.Forward(0)
	c.Step(0)
	c.Step(60 * time.Millisecond)
	v := c.Value()
	c.Forward(60 * time.Millisecond) // 同目标：no-op
	if c.Status() != AnimForward || c.Value() != v {
		t.Fatalf("同目标重设改变了状态：%v/%v，应保持 %v", c.Status(), c.Value(), v)
	}
	c.Step(100 * time.Millisecond) // 仍按原始起点计满 100ms
	if c.Value() != 1 || c.Status() != AnimCompleted {
		t.Fatalf("终态 = %v/%v，应 1/completed", c.Value(), c.Status())
	}
}

// TestControllerRetargetFromCurrent：中断/反向从当前值出发，按全时长
// 重定向（CSS transition 语义，不是剩余时长）。
func TestControllerRetargetFromCurrent(t *testing.T) {
	c := NewController(100*time.Millisecond, theme.Linear)
	c.Forward(0)
	c.Step(0)
	c.Step(40 * time.Millisecond) // 0 → 0.4
	c.To(0, 40*time.Millisecond)  // 反向：0.4 → 0，全时长 100ms
	if c.Status() != AnimReverse {
		t.Fatalf("状态 = %v，应 reverse", c.Status())
	}
	c.Step(40 * time.Millisecond) // 反向首帧锚定起点（值保持 0.4）
	if v := c.Value(); v < 0.39 || v > 0.41 {
		t.Fatalf("反向首帧值 = %v，应 0.4（起点锚定）", v)
	}
	c.Step(90 * time.Millisecond) // 反向 50ms / 100ms → 0.4 * 0.5
	if v := c.Value(); v < 0.19 || v > 0.21 {
		t.Fatalf("反向中点值 = %v，应 ≈0.2（从当前值全时长）", v)
	}
	c.Step(140 * time.Millisecond)
	if c.Value() != 0 {
		t.Fatalf("反向终值 = %v，应 0", c.Value())
	}
}

// TestControllerNoUpdateWhenUnchanged：值不变不重复回调（CSS 无过渡不发
// transitionend；调用方依赖 OnUpdate 的计数不能被空播放污染）。
func TestControllerNoUpdateWhenUnchanged(t *testing.T) {
	c := NewController(100*time.Millisecond, theme.Linear)
	n := 0
	c.OnUpdate = func(float32) { n++ }
	c.Forward(0) // 起播不立刻回调（首个值由 Step 产出）
	if n != 0 {
		t.Fatalf("起播回调 %d 次，应 0", n)
	}
	c.Step(0) // 首帧锚定，值未变
	if n != 0 {
		t.Fatalf("首帧值未变仍回调，累计 %d 次", n)
	}
	c.Step(100 * time.Millisecond) // 完成回调一次
	if n != 1 {
		t.Fatalf("完成回调 %d 次，应 1", n)
	}
	c.Forward(100 * time.Millisecond) // 已在 1：目标=当前值
	if n != 1 {
		t.Fatalf("值未变仍回调，累计 %d 次", n)
	}
	c.SetDuration(0)
	c.Forward(200 * time.Millisecond)
	if n != 1 || c.Status() != AnimCompleted {
		t.Fatalf("零时长同值播放：回调 %d 状态 %v", n, c.Status())
	}
}

// TestControllerOvershootSnapsToTarget：Back 曲线中间帧允许过冲，终帧
// 必须严格落在目标（CSS 终态）。
func TestControllerOvershootSnapsToTarget(t *testing.T) {
	c := NewController(100*time.Millisecond, theme.EaseOutBack)
	c.Forward(0)
	c.Step(0)
	c.Step(50 * time.Millisecond)
	if c.Value() <= 1.0 {
		t.Fatalf("EaseOutBack 中点值 = %v，应过冲 >1", c.Value())
	}
	c.Step(100 * time.Millisecond)
	if c.Value() != 1 || c.Status() != AnimCompleted {
		t.Fatalf("终态 = %v/%v，应严格 1/completed", c.Value(), c.Status())
	}
}

// TestImplicitReduceMotion：ReduceMotion 归零 → To 同帧落目标并完成。
func TestImplicitReduceMotion(t *testing.T) {
	im := NewImplicit(0, theme.EaseOut, 0)
	im.To(1, 0)
	if im.Value() != 1 {
		t.Fatalf("值 = %v，应直落 1", im.Value())
	}
	if im.Controller().Status() != AnimCompleted {
		t.Fatalf("状态 = %v，应 completed", im.Controller().Status())
	}
	if im.Step(0) {
		t.Fatal("零时长不应继续动画")
	}
}

// TestTweenCurveOvershoot：Tween 透传曲线过冲（Back 曲线是特性）。
func TestTweenCurveOvershoot(t *testing.T) {
	tw := Tween{From: 0, To: 10, Curve: theme.EaseOutBack}
	if got := tw.At(0.5); got <= 10 {
		t.Fatalf("Tween.At(0.5) = %v，EaseOutBack 应过冲 >10", got)
	}
	if tw.At(1) != 10 {
		t.Fatalf("Tween.At(1) = %v，应 10", tw.At(1))
	}
}

// TestNowFallback：无帧宿主的 Now 单调；有 FrameNow 时严格取快照。
func TestNowFallback(t *testing.T) {
	a := Now(nil)
	b := Now(nil)
	if b < a {
		t.Fatalf("Now 回退不单调：%v → %v", a, b)
	}
	ctx := &BuildContext{FrameNow: func() time.Duration { return 42 * time.Second }}
	if got := Now(ctx); got != 42*time.Second {
		t.Fatalf("Now(ctx) = %v，应取 FrameNow 快照", got)
	}
}

// ── KeyedList ───────────────────────────────────────────────────────

func TestDiffKeys(t *testing.T) {
	old := []Key{"a", "b", "c"}
	next := []Key{"a", "c", "d"}
	d := DiffKeys(old, next)
	if d.Reused != 2 || d.Created != 1 || d.Removed != 1 {
		t.Fatalf("%s", d)
	}
}

func TestDiffKeysReorder(t *testing.T) {
	d := DiffKeys([]Key{"a", "b", "c"}, []Key{"c", "a", "b"})
	if d.Reused != 3 || d.Moved == 0 {
		t.Fatalf("重排未识别: %s", d)
	}
}

func TestDiffKeysFromEmpty(t *testing.T) {
	d := DiffKeys(nil, []Key{"a", "b"})
	if d.Created != 2 || d.Reused != 0 {
		t.Fatalf("%s", d)
	}
}

func TestKeyedListReusesByKey(t *testing.T) {
	type item struct {
		ID   Key
		Name string
	}
	items := []item{{"a", "A"}, {"b", "B"}}
	var built []*scene.Node
	nodes, keys, _ := KeyedList(items, func(it item) Key { return it.ID }, nil, nil,
		func(it item, i int, reuse *scene.Node) *scene.Node {
			n := scene.Box(scene.BoxSpec{}).SetSize2(10, 10)
			built = append(built, n)
			return n
		})
	if len(nodes) != 2 || len(keys) != 2 {
		t.Fatalf("产出 %d 节点 %d key", len(nodes), len(keys))
	}

	// 插入一项到中间：首尾节点必须被复用（同指针），只有新项是新的。
	items2 := []item{{"a", "A"}, {"x", "X"}, {"b", "B"}}
	built = nil
	nodes2, keys2, d := KeyedList(items2, func(it item) Key { return it.ID }, nodes, keys,
		func(it item, i int, reuse *scene.Node) *scene.Node {
			if reuse != nil {
				return reuse
			}
			n := scene.Box(scene.BoxSpec{}).SetSize2(10, 10)
			built = append(built, n)
			return n
		})
	if len(built) != 1 {
		t.Fatalf("应只新建 1 个节点，实际 %d", len(built))
	}
	if nodes2[0] != nodes[0] || nodes2[2] != nodes[1] {
		t.Fatal("同 Key 节点未被复用")
	}
	if d.Created != 1 || d.Reused != 2 || d.Removed != 0 {
		t.Fatalf("diff = %s", d)
	}
	if keys2[1] != "x" {
		t.Fatalf("keys = %v", keys2)
	}
}

func TestKeyedListPositionalWhenNoKey(t *testing.T) {
	// 无 Key 时按位置复用：长度变化只在尾部增删。
	old := []*scene.Node{scene.Box(scene.BoxSpec{}), scene.Box(scene.BoxSpec{})}
	items := []int{1, 2, 3}
	nodes, _, _ := KeyedList(items, func(int) Key { return "" }, old, []Key{"", ""},
		func(v int, i int, reuse *scene.Node) *scene.Node {
			if reuse != nil {
				return reuse
			}
			return scene.Box(scene.BoxSpec{})
		})
	if len(nodes) != 3 || nodes[0] != old[0] || nodes[1] != old[1] {
		t.Fatal("按位置复用失败")
	}
}

// ── GestureDetector ─────────────────────────────────────────────────

func TestGestureDetectorTap(t *testing.T) {
	var taps int
	var ended []bool
	g := &GestureDetector{OnTap: func(geom.Point) { taps++ },
		OnTapEnd: func(ok bool) { ended = append(ended, ok) }}
	h := g.Handler()

	h.Pointer(down(10, 10))
	h.Pointer(up(10, 10))
	if taps != 1 {
		t.Fatalf("tap 次数 = %d", taps)
	}
	if len(ended) != 1 || !ended[0] {
		t.Fatalf("结束回调 = %v", ended)
	}
}

func TestGestureDetectorPan(t *testing.T) {
	var starts, moves int
	var lastVel geom.Point
	g := &GestureDetector{
		OnPanStart: func(geom.Point) { starts++ },
		OnPan:      func(pos, d geom.Point) { moves++ },
		OnPanEnd:   func(pos, v geom.Point) { lastVel = v },
	}
	h := g.Handler()
	h.Pointer(down(10, 10))
	h.Pointer(move(30, 10))
	h.Pointer(move(60, 10))
	h.Pointer(up(60, 10))
	if starts != 1 || moves == 0 {
		t.Fatalf("start=%d move=%d", starts, moves)
	}
	if lastVel.Len() == 0 {
		t.Fatal("结束速度为空")
	}
}

func TestGestureDetectorTapLosesToPan(t *testing.T) {
	var taps int
	var tapEnd []bool
	g := &GestureDetector{
		OnTap:    func(geom.Point) { taps++ },
		OnTapEnd: func(ok bool) { tapEnd = append(tapEnd, ok) },
		OnPan:    func(pos, d geom.Point) {},
	}
	h := g.Handler()
	h.Pointer(down(10, 10))
	h.Pointer(move(40, 10)) // 超过 slop → pan 胜
	h.Pointer(up(40, 10))
	if taps != 0 {
		t.Fatal("拖动后不该触发点击")
	}
	if len(tapEnd) != 1 || tapEnd[0] {
		t.Fatalf("点击应收到 accepted=false 以便回滚: %v", tapEnd)
	}
}

func TestGestureDetectorLongPressNeedsTick(t *testing.T) {
	var lp int
	g := &GestureDetector{OnLongPress: func(geom.Point) { lp++ }}
	h := g.Handler()
	h.Pointer(down(10, 10))
	if g.Tick(t0(400)) {
		t.Fatal("400ms 不该判定")
	}
	if !g.Tick(t0(600)) {
		t.Fatal("600ms 应判定")
	}
	if lp != 1 {
		t.Fatalf("长按回调 %d 次", lp)
	}
}

func TestGestureDetectorRegistersOnlyConfigured(t *testing.T) {
	g := &GestureDetector{OnTap: func(geom.Point) {}}
	g.Handler().Pointer(down(1, 1))
	if len(g.members) != 1 {
		t.Fatalf("只配了 tap，成员数 = %d", len(g.members))
	}
	g2 := &GestureDetector{}
	g2.Handler().Pointer(down(1, 1))
	if g2.Active() {
		t.Fatal("什么都没配却有活动手势")
	}
}

// ── 测试辅助 ────────────────────────────────────────────────────────

// t0 是固定时钟（非零，避免被当作"无时间戳"）。
func t0(ms int) time.Time {
	return time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC).Add(time.Duration(ms) * time.Millisecond)
}

// down / move / up 造指针事件。
func down(x, y float32) *input.PointerEvent {
	p := geom.Pt(x, y)
	return &input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: t0(0)}
}

func move(x, y float32) *input.PointerEvent {
	e := down(x, y)
	e.Kind = input.PointerMove
	e.Time = t0(16)
	return e
}

func up(x, y float32) *input.PointerEvent {
	e := down(x, y)
	e.Kind = input.PointerUp
	e.Time = t0(32)
	return e
}
