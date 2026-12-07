package main

import (
	"fmt"
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var (
	barTrack = geom.RGBA(210, 215, 225) // #D2D7E1（spec 像素断言底色）
	barFill  = geom.RGBA(70, 130, 220)  // #4682DC（spec 像素断言填充色）
)

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// fillPill 在圆角轨道内画进度填充：先把填充裁到轨道圆角轮廓（等价 antd
// .ant-progress-inner 的 overflow:hidden + border-radius）。小进度时填充
// 贴着药丸左端圆角“长出来”，而不是自己另起一个小圆角戳出轨道。
func fillPill(cv render.Canvas, track geom.Rect, radius, frac float32, color geom.Color) {
	cv.Save()
	cv.ClipRRect(track, radius)
	if fw := track.W() * clamp01(frac); fw > 0 {
		cv.FillRRect(geom.RectXYWH(track.Min.X, track.Min.Y, fw, track.H()), radius, render.Fill(color))
	}
	cv.Restore()
}

// motionTokenDemo 三档时长循环演示：0.1/0.2/0.3s 并排，三条进度条
// 按 antd motionDurationFast/Mid/Slow 各自跑完后整组重放。
//
// 帧驱动：Ticker 逐帧回调推进控制器并只标进度条节点 paint 脏
// （伤害区收敛到画布矩形、层缓存保留）；不用 SetAnimating 的整窗标脏。
type motionTokenDemo struct {
	fast, mid, slow *ui.Controller
	loop            bool
	barsNode        *scene.Node
	play, stop      *widgets.Button
}

func (d *motionTokenDemo) Build(ctx *ui.BuildContext) ui.Widget {
	th := ctx.ThemeOr()
	dFast, dMid, dSlow := th.Motion.Fast, th.Motion.Mid, th.Motion.Slow
	if d.fast == nil {
		d.fast = ui.NewController(0, th.Motion.EaseOut)
		d.mid = ui.NewController(0, th.Motion.EaseOut)
		d.slow = ui.NewController(0, th.Motion.EaseOut)
		d.play = widgets.NewButton("循环播放")
		d.stop = widgets.NewButton("停止")
	}
	d.fast.SetDuration(ctx.Motion(dFast))
	d.mid.SetDuration(ctx.Motion(dMid))
	d.slow.SetDuration(ctx.Motion(dSlow))
	replay := func(now time.Duration) {
		for _, c := range []*ui.Controller{d.fast, d.mid, d.slow} {
			c.SetValue(0)
			c.Forward(now)
		}
	}
	tick := func(now time.Duration) {
		if !d.loop {
			if ctx.Ticker != nil {
				ctx.Ticker(d, nil)
			}
			return
		}
		cs := []*ui.Controller{d.fast, d.mid, d.slow}
		moving := false
		for _, c := range cs {
			if c.Animating() {
				c.Step(now)
			}
			if c.Animating() {
				moving = true
			}
		}
		if !moving {
			replay(now) // 循环：三档都跑完即整组重放
		}
		if d.barsNode != nil {
			d.barsNode.MarkNeedsPaint()
		}
	}
	start := func() {
		if ctx.Ticker != nil {
			ctx.Ticker(d, tick)
		}
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
	}
	d.play.OnClick = func() {
		d.loop = true
		replay(ui.Now(ctx))
		start()
	}
	d.stop.OnClick = func() {
		d.loop = false
		if ctx.Ticker != nil {
			ctx.Ticker(d, nil)
		}
		if ctx.InvalidateRoot != nil {
			ctx.InvalidateRoot() // 重画静止终态
		}
	}
	bars := doc.CustomPaint(func(cv render.Canvas, sz geom.Size) {
		cs := []*ui.Controller{d.fast, d.mid, d.slow}
		for i, c := range cs {
			y := float32(10 + i*46)
			track := geom.RectXYWH(0, y, sz.W, 24)
			cv.FillRRect(track, 12, render.Fill(barTrack))
			fillPill(cv, track, 12, c.Value(), barFill)
		}
	}, 430, 148)
	bars.SetHit(scene.HitSpec{Label: "motion-duration-bars"})
	d.barsNode = bars

	curves := doc.CustomPaint(func(cv render.Canvas, sz geom.Size) {
		list := []theme.Curve{
			th.Motion.EaseOut, th.Motion.EaseInOut, th.Motion.EaseOutCirc, th.Motion.EaseInOutCirc,
			th.Motion.EaseOutQuint, th.Motion.EaseInQuint, th.Motion.EaseOutBack, th.Motion.EaseInBack,
		}
		cw, ch := sz.W/4, sz.H/2
		for i, c := range list {
			ox, oy := float32(i%4)*cw, float32(i/4)*ch
			cv.FillRect(geom.RectXYWH(ox+2, oy+2, cw-4, ch-4), render.Fill(geom.RGBA(248, 249, 252)))
			prev := geom.Pt(ox+8, oy+ch-10)
			for k := 1; k <= 40; k++ {
				t := float32(k) / 40
				// y 映射 [-0.2,1.2]：过冲曲线（Back）在小区间里可见。
				y := oy + ch - 10 - (c(t)+0.2)/1.4*(ch-20)
				pt := geom.Pt(ox+8+t*(cw-16), y)
				cv.DrawLine(prev.X, prev.Y, pt.X, pt.Y, render.Stroke(barFill, 2))
				prev = pt
			}
		}
	}, 430, 132)
	curves.SetHit(scene.HitSpec{Label: "motion-curve-board"})

	row := scene.Flex(scene.Horizontal, 8)
	row.Add(d.play.Build(ctx))
	row.Add(d.stop.Build(ctx))
	col := scene.Flex(scene.Vertical, 8)
	col.Add(bars)
	col.Add(row)
	col.Add(curves)
	col.Add(doc.Note(ctx, fmt.Sprintf("Fast=%v Mid=%v Slow=%v（antd motionDurationFast/Mid/Slow）", dFast, dMid, dSlow)))
	col.Add(doc.Note(ctx, "曲线与 antd seed 的 8 条 cubic-bezier 逐值一致：上 EaseOut/EaseInOut/EaseOutCirc/EaseInOutCirc，下 EaseOutQuint/EaseInQuint/EaseOutBack/EaseInBack"))
	if d.loop && ctx.Ticker != nil {
		// 重建后续登记（未续登记的 ticker 会被清掉）。
		ctx.Ticker(d, tick)
	}
	return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
}

// interruptDemoDur 只用于放大观察中断语义（审计点击自带 720ms 落定等待，
// token 时长 0.2s/0.3s 会在下一次点击前跑完）。不是动效 token。
const interruptDemoDur = 3 * time.Second

// interruptDemo 中断/反向/目标：从当前值出发、按全时长重定向
// （CSS Transitions 语义；同目标重设 no-op）。
type interruptDemo struct {
	c                      *ui.Controller
	barNode                *scene.Node
	forward, reverse, to30 *widgets.Button
}

func (d *interruptDemo) Build(ctx *ui.BuildContext) ui.Widget {
	th := ctx.ThemeOr()
	if d.c == nil {
		d.c = ui.NewController(interruptDemoDur, th.Motion.EaseInOut)
		d.forward = widgets.NewButton("正向 3s")
		d.reverse = widgets.NewButton("反向 3s")
		d.to30 = widgets.NewButton("到 30%")
	}
	d.c.SetDuration(ctx.Motion(interruptDemoDur))
	tick := func(now time.Duration) {
		if !d.c.Animating() {
			if d.barNode != nil {
				d.barNode.MarkNeedsPaint() // 终帧
			}
			if ctx.Ticker != nil {
				ctx.Ticker(d, nil)
			}
			return
		}
		d.c.Step(now)
		if d.barNode != nil {
			d.barNode.MarkNeedsPaint()
		}
	}
	start := func() {
		if ctx.Ticker != nil {
			ctx.Ticker(d, tick)
		}
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
	}
	d.forward.OnClick = func() { d.c.SetValue(0); d.c.Forward(ui.Now(ctx)); start() }
	d.reverse.OnClick = func() { d.c.Reverse(ui.Now(ctx)); start() }
	d.to30.OnClick = func() { d.c.To(0.3, ui.Now(ctx)); start() }
	bar := doc.CustomPaint(func(cv render.Canvas, sz geom.Size) {
		track := geom.RectXYWH(0, 0, sz.W, sz.H)
		cv.FillRRect(track, 8, render.Fill(barTrack))
		fillPill(cv, track, 8, d.c.Value(), barFill)
	}, 430, 44)
	bar.SetHit(scene.HitSpec{Label: "interrupt-bar"})
	d.barNode = bar
	row := scene.Flex(scene.Horizontal, 8)
	row.Add(d.forward.Build(ctx))
	row.Add(d.reverse.Build(ctx))
	row.Add(d.to30.Build(ctx))
	col := scene.Flex(scene.Vertical, 8)
	col.Add(bar)
	col.Add(row)
	col.Add(doc.Note(ctx, "正向→中途反向：从当前值按全时长反向（不是剩余时长）；重复设同目标不重启动画。3s 仅为本演示放大观察，非 token。"))
	if d.c.Animating() && ctx.Ticker != nil {
		ctx.Ticker(d, tick)
	}
	return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
}

// implicitDemo Implicit/Tween：Tween 纯区间插值（过冲曲线可见），
// Implicit 目标渐近（token 时长）。
type implicitDemo struct {
	im     *ui.Implicit
	target float32
	node   *scene.Node
	toggle *widgets.Button
}

func (d *implicitDemo) Build(ctx *ui.BuildContext) ui.Widget {
	th := ctx.ThemeOr()
	dur := ctx.Motion(th.Motion.Mid)
	if d.im == nil {
		d.im = ui.NewImplicit(dur, th.Motion.EaseOut, 0)
		d.im.To(1, ui.Now(ctx)) // 首帧渐入（Ticker 驱动至完成）
		d.target = 1
		d.toggle = widgets.NewButton("切换目标")
	}
	d.im.Controller().SetDuration(dur)
	tick := func(now time.Duration) {
		if !d.im.Step(now) {
			if d.node != nil {
				d.node.MarkNeedsPaint()
			}
			if ctx.Ticker != nil {
				ctx.Ticker(d, nil)
			}
			return
		}
		if d.node != nil {
			d.node.MarkNeedsPaint()
		}
	}
	d.toggle.OnClick = func() {
		if d.target == 0 {
			d.target = 1
		} else {
			d.target = 0
		}
		d.im.To(d.target, ui.Now(ctx))
		if ctx.Ticker != nil {
			ctx.Ticker(d, tick)
		}
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
		if ctx.InvalidateRoot != nil {
			ctx.InvalidateRoot() // 同步 Target 文案
		}
	}
	tween := ui.Tween{From: 40, To: 200, Curve: th.Motion.EaseInOut}
	canvas := doc.CustomPaint(func(cv render.Canvas, sz geom.Size) {
		cv.FillRect(geom.RectXYWH(10, 12, tween.At(0.5), 24), render.Fill(barFill))
		track := geom.RectXYWH(10, 50, 340, 24)
		cv.FillRRect(track, 12, render.Fill(barTrack))
		fillPill(cv, track, 12, d.im.Value(), geom.RGBA(230, 120, 70))
	}, 370, 90)
	canvas.SetHit(scene.HitSpec{Label: "implicit-bar"})
	d.node = canvas
	col := scene.Flex(scene.Vertical, 8)
	col.Add(canvas)
	col.Add(d.toggle.Build(ctx))
	col.Add(doc.Note(ctx, fmt.Sprintf("Tween(0.5)=%.1f Implicit.Target=%.1f（隐式动画：目标变化后按 token 时长渐近）", tween.At(0.5), d.im.Target())))
	if d.im.Controller().Animating() && ctx.Ticker != nil {
		ctx.Ticker(d, tick)
	}
	return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
}

// reduceDemo ReduceMotion 语义：ctx.Motion(token) 归零（antd motion:false），
// 状态变更与完成照走（无中间帧）。
type reduceDemo struct {
	c    *ui.Controller
	node *scene.Node
	play *widgets.Button
}

func (d *reduceDemo) Build(ctx *ui.BuildContext) ui.Widget {
	th := ctx.ThemeOr()
	if d.c == nil {
		d.c = ui.NewController(0, th.Motion.EaseOut)
		d.play = widgets.NewButton("播放 Slow")
	}
	dur := ctx.Motion(th.Motion.Slow)
	d.c.SetDuration(dur)
	tick := func(now time.Duration) {
		if !d.c.Animating() {
			if d.node != nil {
				d.node.MarkNeedsPaint()
			}
			if ctx.Ticker != nil {
				ctx.Ticker(d, nil)
			}
			return
		}
		d.c.Step(now)
		if d.node != nil {
			d.node.MarkNeedsPaint()
		}
	}
	d.play.OnClick = func() {
		d.c.SetValue(0)
		d.c.Forward(ui.Now(ctx))
		if ctx.Ticker != nil {
			ctx.Ticker(d, tick)
		}
		if ctx.RequestFrame != nil {
			ctx.RequestFrame()
		}
	}
	bar := doc.CustomPaint(func(cv render.Canvas, sz geom.Size) {
		track := geom.RectXYWH(0, 0, sz.W, 24)
		cv.FillRRect(track, 12, render.Fill(barTrack))
		fillPill(cv, track, 12, d.c.Value(), barFill)
	}, 430, 24)
	bar.SetHit(scene.HitSpec{Label: "reduce-bar"})
	d.node = bar
	col := scene.Flex(scene.Vertical, 8)
	col.Add(bar)
	col.Add(d.play.Build(ctx))
	col.Add(doc.Note(ctx, fmt.Sprintf("ReduceMotion=%v；ctx.Motion(Slow)=%v（antd motion:false ≡ 三档时长归零，状态变更照走）", ctx.Media.ReduceMotion, dur)))
	col.Add(doc.Note(ctx, "WG_REDUCE_MOTION=1/0 可强制开关；系统“显示动画”关闭时自动生效"))
	if d.c.Animating() && ctx.Ticker != nil {
		ctx.Ticker(d, tick)
	}
	return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
}

var (
	tokenDemo     = &motionTokenDemo{}
	interruptView = &interruptDemo{}
	implicitView  = &implicitDemo{}
	reduceView    = &reduceDemo{}
)

func main() {
	launcher.Main(doc.Meta{
		ID: "animation", Title: "动画能力（Motion token / Controller / ReduceMotion）", Group: doc.GroupVisual,
		What: []string{
			"Motion token 与 antd 5.29.3 seed 逐值一致：0.1/0.2/0.3s + 8 条 cubic-bezier（浏览器真值校验）",
			"Controller 按 CSS Transitions 语义：中断从当前值、全时长重定向、同目标 no-op、零时长同帧完成；起点在首个帧采样落定",
			"帧驱动：ctx.Ticker 逐帧回调只标动画节点自身脏（伤害区重画、层缓存保留）；ui.Now(ctx) 是每帧时钟快照",
			"ReduceMotion：系统显示动画关闭或 WG_REDUCE_MOTION → ctx.Motion 归零（等价 antd motion:false）",
		},
		Demos: []doc.Demo{
			{Title: "Motion Token 时长与曲线", Note: "三档时长循环播放 + 8 条官方缓动曲线（纵轴映射 [-0.2,1.2]，过冲可见）", Build: tokenDemo.Build},
			{Title: "Controller 中断与反向", Note: "正向中途反向/改目标：从当前值出发、按全时长重定向", Build: interruptView.Build},
			{Title: "Implicit / Tween", Note: "Tween 纯区间插值；Implicit 目标变化后按 token 时长渐近", Build: implicitView.Build},
			{Title: "ReduceMotion 语义", Note: "ctx.Motion(token)=0 时同帧落终态，状态变更照走", Build: reduceView.Build},
		},
		API: []doc.APIRow{
			{Name: "theme.CubicBezier", Type: "func(x1,y1,x2,y2 float64) Curve", Desc: "CSS cubic-bezier 求值（输入钳制/输出可过冲）"},
			{Name: "theme.MotionTokens", Type: "Fast/Mid/Slow + 8 曲线", Desc: "antd 5.29.3 逐值：0.1/0.2/0.3s + motionEase*"},
			{Name: "ui.NewController", Type: "func(d, ease) *Controller", Desc: "动画控制器（CSS 过渡语义，首帧锚定起点）"},
			{Name: "Controller.Forward/Reverse/To", Type: "func(now Duration)", Desc: "播放/反向/目标（中断从当前值）"},
			{Name: "Controller.Step/Status/Animating/Value", Type: "推进/查询", Desc: "帧时钟推进与状态"},
			{Name: "ui.NewImplicit", Type: "func(d, ease, init) *Implicit", Desc: "隐式动画：To 设目标，值渐近"},
			{Name: "ui.Tween / Lerp", Type: "{From,To,Curve}.At(t)", Desc: "区间插值原语（曲线可过冲）"},
			{Name: "ui.Now(ctx)", Type: "func(*BuildContext) Duration", Desc: "本帧时钟快照（同帧恒定，manual 时钟确定性）"},
			{Name: "ctx.Ticker(owner, fn)", Type: "func(any, func(Duration))", Desc: "逐帧动画回调：标动画节点脏（伤害区重画）"},
			{Name: "ctx.Motion(d)", Type: "func(Duration) Duration", Desc: "ReduceMotion 归零（antd motion:false）"},
		},
	})
}
