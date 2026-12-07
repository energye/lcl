package ui

import (
	"time"

	"github.com/energye/lcl/wg/theme"
)

// ── 动画 ────────────────────────────────────────────────────────────
//
// 语义锚点：antd 的动画基底是 CSS Transitions（本期以 antd 5.29.3 motion
// token 为时长/曲线来源），因此 Controller 的行为按 CSS 过渡定义：
//   - 中断/反向从**当前值**出发重定向，时长按**全时长**（不是剩余距离）；
//   - 目标未变且正在动画 → no-op（重设相同值不重启过渡）；
//   - 时长 0（含“减少动效”= antd `motion:false`）→ 同帧落终值并完成；
//   - 曲线输出允许过冲（motionEaseOutBack 等），终帧严格钳到目标。
//
// 三条硬规则（§A4）：
//   - 只由帧时钟驱动，组件**禁止**自开 time.Ticker/TTimer（C15）；
//   - 相位来自**墙钟**差值，不是帧计数——否则掉帧时动画变慢；
//   - 尊重"减少动效"：时长归零但状态变更照走。

// animClockOrigin 是 ui.Now 在无帧宿主（裸 BuildContext/独立单测）下的时基。
var animClockOrigin = time.Now()

// Now 返回动画时钟读数（单调、绝对、可跨帧比较）。
//
// 优先取 BuildContext.FrameNow：容器每帧在布局前取一次快照，同一帧内的
// 所有动画读到**同一时间**（Flutter frame timestamp 语义；manual 时钟下
// 完全确定可复现）。无宿主时退回包级单调时基。
func Now(ctx *BuildContext) time.Duration {
	if ctx != nil && ctx.FrameNow != nil {
		return ctx.FrameNow()
	}
	return time.Since(animClockOrigin)
}

// AnimStatus 是动画状态。
type AnimStatus uint8

const (
	// AnimIdle 静止。
	AnimIdle AnimStatus = iota
	// AnimForward 正向播放。
	AnimForward
	// AnimReverse 反向播放。
	AnimReverse
	// AnimCompleted 已完成（停在终值）。
	AnimCompleted
)

// String 返回可读名。
func (s AnimStatus) String() string {
	switch s {
	case AnimIdle:
		return "idle"
	case AnimForward:
		return "forward"
	case AnimReverse:
		return "reverse"
	case AnimCompleted:
		return "completed"
	}
	return "unknown"
}

// Controller 是 0..1 的动画控制器。
type Controller struct {
	from, to float32
	value    float32
	dur      time.Duration
	curve    theme.Curve
	status   AnimStatus

	// start 是本段动画的起始帧时钟（毫秒）。
	start  time.Duration
	inited bool

	// OnUpdate 在值变化时调用。
	OnUpdate func(float32)
}

// NewController 创建控制器（初值 0；curve 为 nil 时取主题默认 Easing）。
func NewController(dur time.Duration, curve theme.Curve) *Controller {
	if curve == nil {
		curve = theme.Default().Motion.Easing
	}
	return &Controller{dur: dur, curve: curve, value: 0, status: AnimIdle}
}

// SetDuration 设置时长（0 表示瞬间完成）。
func (c *Controller) SetDuration(d time.Duration) *Controller {
	if d < 0 {
		d = 0
	}
	c.dur = d
	return c
}

// SetCurve 设置曲线。
func (c *Controller) SetCurve(curve theme.Curve) *Controller {
	if curve != nil {
		c.curve = curve
	}
	return c
}

// Status 返回状态。
func (c *Controller) Status() AnimStatus { return c.status }

// Value 返回当前值（0..1）。
func (c *Controller) Value() float32 { return c.value }

// Animating 表示是否还在动。
func (c *Controller) Animating() bool {
	return c.status == AnimForward || c.status == AnimReverse
}

// Forward 正向播放（从当前值到 1）。
func (c *Controller) Forward(now time.Duration) { c.play(1, AnimForward, now) }

// Reverse 反向播放（从当前值到 0）。
func (c *Controller) Reverse(now time.Duration) { c.play(0, AnimReverse, now) }

// To 播放到指定值（超界钳到 0..1）。
func (c *Controller) To(target float32, now time.Duration) {
	if target < 0 {
		target = 0
	}
	if target > 1 {
		target = 1
	}
	st := AnimForward
	if target < c.value {
		st = AnimReverse
	}
	c.play(target, st, now)
}

// play 开始一段动画（CSS 过渡语义：中断从当前值、全时长重定向）。
//
// 起点不在此刻落定：记 pending，由**首次 Step 的帧采样**锚定（Flutter
// Ticker 语义）。事件到首帧之间的调度延迟因此不会变成开场跳变。
func (c *Controller) play(target float32, st AnimStatus, now time.Duration) {
	if target < 0 {
		target = 0
	}
	if target > 1 {
		target = 1
	}
	// 重设相同目标不重启：否则每次 Forward 都按全时长重新计时，
	// 连续调用会让动画越来越“慢”（CSS 属性值未变时不产生新过渡）。
	if c.Animating() && target == c.to {
		return
	}
	from := c.value
	c.from, c.to = from, target
	c.start = now
	c.inited = false
	if c.dur <= 0 || from == target {
		// 时长为 0（含"减少动效"）：直接落在终值，状态仍然完成——
		// 只是没有中间帧，不能让依赖"动画结束"的逻辑永远等不到。
		// 值未变则不回调（与 CSS 不产生过渡一致）。
		c.value = target
		c.status = AnimCompleted
		c.inited = true
		if from != target && c.OnUpdate != nil {
			c.OnUpdate(c.value)
		}
		return
	}
	c.status = st
}

// Stop 停在当前位置。
func (c *Controller) Stop() {
	c.status = AnimIdle
	c.inited = true
}

// SetValue 直接设值（不带动画）。
func (c *Controller) SetValue(v float32) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	c.value = v
	c.status = AnimIdle
	if c.OnUpdate != nil {
		c.OnUpdate(v)
	}
}

// Step 推进到帧时钟 now（同一帧内应使用同一快照，见 Now），返回是否仍在动。
//
// 用墙钟而不是"每帧加固定步长"：后者在掉帧时会变慢，在 120Hz 屏上会变快，
// 同一个 200ms 动画在不同机器上不一致（这也是 C15 的内容）。
func (c *Controller) Step(now time.Duration) bool {
	if !c.Animating() {
		return false
	}
	if !c.inited {
		c.start = now
		c.inited = true
	}
	elapsed := now - c.start
	var p float32
	if c.dur <= 0 {
		p = 1
	} else {
		p = float32(elapsed) / float32(c.dur)
		if p < 0 {
			p = 0
		}
		if p > 1 {
			p = 1
		}
	}
	eased := c.curve(p)
	old := c.value
	c.value = c.from + (c.to-c.from)*eased
	if p >= 1 {
		// CSS 终态：落点严格等于目标（Back 曲线的过冲只存在于中间帧）。
		c.value = c.to
		c.status = AnimCompleted
	}
	if c.value != old && c.OnUpdate != nil {
		c.OnUpdate(c.value)
	}
	return c.Animating()
}

// Tween 是区间插值。Curve 可为 nil（线性）；Back 类曲线允许输出过冲。
type Tween struct {
	From, To float32
	Curve    theme.Curve
}

// At 按进度 p（0..1）返回插值结果。
func (t Tween) At(p float32) float32 {
	if t.Curve != nil {
		p = t.Curve(p)
	}
	return t.From + (t.To-t.From)*p
}

// Lerp 是线性插值（无曲线）。
func Lerp(a, b, p float32) float32 { return a + (b-a)*p }

// Implicit 是隐式动画：目标值变了就朝新目标走一段。
//
// 用途：hover 高亮从 0 到 1、进度条从 30% 到 45%。手写这些很啰嗦，
// 而且每次都要重复"目标变了就重启动画"的判断。
type Implicit struct {
	cur    *Controller
	target float32
	dur    time.Duration
	curve  theme.Curve
}

// NewImplicit 创建隐式动画。
func NewImplicit(dur time.Duration, curve theme.Curve, initial float32) *Implicit {
	im := &Implicit{dur: dur, curve: curve, target: initial}
	im.cur = NewController(dur, curve)
	im.cur.SetValue(initial)
	return im
}

// To 设置目标值。值未变时不重启动画（避免每帧重置）。
func (im *Implicit) To(target float32, now time.Duration) *Implicit {
	if target == im.target && im.cur.Animating() {
		return im
	}
	if target == im.target && im.cur.Value() == target {
		return im
	}
	im.target = target
	im.cur.To(target, now)
	return im
}

// Step 推进。
func (im *Implicit) Step(now time.Duration) bool { return im.cur.Step(now) }

// Value 返回当前值。
func (im *Implicit) Value() float32 { return im.cur.Value() }

// Target 返回目标值。
func (im *Implicit) Target() float32 { return im.target }

// Controller 返回内部控制器。
func (im *Implicit) Controller() *Controller { return im.cur }
