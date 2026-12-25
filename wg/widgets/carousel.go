package widgets

// ── Carousel 走马灯（antd 5.29.3 现有 API 收口）──────────────────
//
// 官方语义（源码 + UMD 实测）：
//   - 圆点：覆盖在内容底部的 16×3 白色条，间距 8、底距 12；激活宽 24；
//     非激活透明度 0.2、hover 0.75、激活 1；宽度迁移 0.3s ease。
//   - 箭头：16×16 透明按钮，白色 chevron，距边 8、垂直居中；
//     透明度 0.4、hover 1（官方 0.3s 过渡未做，终态一致）。
//   - fade：双向交叉淡入淡出 500ms（react-slick speed/cssEase=ease），
//     进入页叠在旧页之上；scrollx 的轨道滑动动画未实现（台账标注）。
//   - autoplay：autoplaySpeed=3000 + react-slick 的 +50ms 调度；
//     悬停整卡暂停（pauseOnHover）；手动切页重置定时。
//   - 组件不给页内容加任何装饰（官方由 children 自负视觉）。

import (
	"fmt"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// 官方 5.29.3 Carousel 组件 token（components/carousel/style/index.ts
// prepareComponentToken）。
const (
	carouselDotWidth       float32 = 16
	carouselDotActiveWidth float32 = 24
	carouselDotHeight      float32 = 3
	carouselDotGap         float32 = 8 // marginXXS 4 ×2
	carouselDotOffset      float32 = 12
	carouselDotHitPad      float32 = 4 // 官方 button::after inset -4
	carouselArrowSize      float32 = 16
	carouselArrowOffset    float32 = 8 // marginXS
)

const (
	// react-slick 默认 speed=500ms；antd 的 easing prop 未接线，实际
	// cssEase 为 react-slick 默认的 CSS ease。
	carouselFadeSpeed = 500 * time.Millisecond
	// react-slick 的 autoplay 定时器实际间隔是 autoplaySpeed+50ms。
	carouselAutoplaySlack = 50 * time.Millisecond
)

// carouselEase 是 CSS `ease`（cubic-bezier(.25,.1,.25,1)）。
var carouselEase = theme.CubicBezier(0.25, 0.1, 0.25, 1)

// Carousel 走马灯。
type Carousel struct {
	controlBase
	// Slides 每页内容（Widget 列表）。
	Slides []ui.Widget
	// Autoplay 自动轮播间隔毫秒（0=关闭）。合并表达官方
	// autoplay + autoplaySpeed：>0 即开启，间隔为该值（实际调度
	// 另有 react-slick 的 +50ms）。
	Autoplay int
	Width    float32
	Height   float32
	// Arrows 显示左右切换箭头（antd arrows，5.17.0）。
	Arrows bool
	// Fade 交叉淡入淡出过渡（antd effect="fade"）。
	Fade bool

	cur     int
	showCtx *ui.BuildContext

	fadeAnim *ui.Controller
	fadeFrom int
	fading   bool
	fadeTm   *time.Timer

	dotAnim      []*ui.Controller // 圆点宽度迁移（0=16px，1=24px）
	dotAnimating bool
	dotTm        *time.Timer
	dotWraps     []*scene.Node // 圆点动画原地更新节点（避免每帧重建）
	dotBars      []*scene.Node
	pageNodes    []*scene.Node // fade 动画原地改透明度（避免每帧重建）

	hoverArrow int // -1 无，0 prev，1 next
	hoverDot   int // -1 无

	autoplay        *time.Timer
	autoplayRunning bool
	autoplayPaused  bool
	autoplayValue   int
}

// NewCarousel 创建走马灯。
func NewCarousel(slides []ui.Widget) *Carousel {
	return &Carousel{Slides: slides, fadeFrom: -1, hoverArrow: -1, hoverDot: -1}
}

// Build 实现 ui.Widget。
func (c *Carousel) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	c.showCtx = ctx
	th := ctx.ThemeOr()
	w := c.Width
	if w <= 0 {
		w = 480
	}
	h := c.Height
	if h <= 0 {
		h = 180
	}
	if len(c.Slides) == 0 {
		c.cur = 0
	} else if c.cur >= len(c.Slides) {
		c.cur = 0
	}
	if !c.Fade {
		c.fading = false
		c.fadeFrom = -1
	}
	c.ensureDotAnims()

	root := scene.Stack().SetSize2(w, h)
	root.SetKey(c.instanceKey() + "|root")
	root.SetHit(scene.HitSpec{Label: "carousel"})
	if ctx.Input != nil {
		// 官方 pauseOnHover：悬停整卡暂停 autoplay，移出恢复。
		ctx.Input.Set(root, input.Handler{
			Enter: func(*input.PointerEvent) { c.setAutoplayPaused(true) },
			Leave: func(*input.PointerEvent) { c.setAutoplayPaused(false) },
		})
	}

	// 页层：溢出裁剪（官方 .slick-list overflow:hidden）。
	list := scene.Stack().SetSize2(w, h)
	list.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "carousel-slides"})
	list.SetClip(&scene.ClipSpec{})
	c.pageNodes = make([]*scene.Node, len(c.Slides))
	for _, i := range c.pageOrder() {
		page := c.buildPage(ctx, i, w, h)
		if i >= 0 && i < len(c.pageNodes) {
			c.pageNodes[i] = page
		}
		list.Add(page)
	}
	root.Add(list)

	c.buildArrows(ctx, root, w, h)
	c.buildDots(ctx, root, th, w, h)

	if c.fading {
		c.driveFade()
	}
	if c.dotAnimating {
		c.driveDotAnim()
	}
	c.ensureAutoplay()
	return root
}

// pageOrder 是页节点的叠放顺序。fade 过渡中把旧页紧贴进入页之前加入，
// 保证进入页始终画在旧页之上（官方 zIndex 999/998 语义）。
func (c *Carousel) pageOrder() []int {
	n := len(c.Slides)
	order := make([]int, 0, n)
	if c.fading && c.fadeFrom >= 0 && c.fadeFrom < n && c.fadeFrom != c.cur {
		for i := 0; i < n; i++ {
			if i != c.cur && i != c.fadeFrom {
				order = append(order, i)
			}
		}
		return append(order, c.fadeFrom, c.cur)
	}
	for i := 0; i < n; i++ {
		order = append(order, i)
	}
	return order
}

func (c *Carousel) buildPage(ctx *ui.BuildContext, i int, w, h float32) *scene.Node {
	page := scene.Stack().SetSize2(w, h)
	// 页是命中面：交互但保持系统箭头（antd 轮播无手形）。
	page.SetHit(scene.HitSpec{Label: "carousel-page", Cursor: scene.CursorArrow})
	if i < len(c.Slides) {
		if inner := ctx.Build(c.Slides[i]); inner != nil {
			page.Add(inner)
		}
	}
	switch {
	case i == c.cur:
		if c.fading && c.fadeAnim != nil {
			page.SetOpacity(c.fadeAnim.Value())
		}
	case c.fading && i == c.fadeFrom && c.fadeAnim != nil:
		page.SetOpacity(1 - c.fadeAnim.Value())
	default:
		page.SetVisible(false)
	}
	return page
}

func (c *Carousel) buildArrows(ctx *ui.BuildContext, root *scene.Node, w, h float32) {
	if !c.Arrows {
		return
	}
	add := func(prev bool, label string, delta int) {
		arrow := scene.CustomPaintNode(func(cv render.Canvas, _ geom.Size) {
			const inset = 1.2 // 官方 2px 边框内缘的近似
			p := render.NewPath()
			p.MoveTo(8, inset)
			if prev {
				p.LineTo(inset, 8)
			} else {
				p.LineTo(carouselArrowSize-inset, 8)
			}
			p.LineTo(8, carouselArrowSize-inset)
			// 官方 over #fff、2px 边框、转角 radius 1。
			cv.StrokePath(p, render.Stroke(geom.RGBA(255, 255, 255), 2).
				WithJoin(render.JoinRound))
		}).SetSize2(carouselArrowSize, carouselArrowSize)
		arrow.SetKey(c.instanceKey() + "|arrow|" + label)
		op := float32(0.4)
		if (prev && c.hoverArrow == 0) || (!prev && c.hoverArrow == 1) {
			op = 1
		}
		arrow.SetOpacity(op)
		arrow.SetHit(scene.HitSpec{
			Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer,
		})
		if ctx.Input != nil {
			idx := 1
			if prev {
				idx = 0
			}
			ctx.Input.Set(arrow, input.Handler{
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					c.step(delta, ctx)
					return true
				},
				Enter: func(*input.PointerEvent) { c.setArrowHover(idx, true) },
				Leave: func(*input.PointerEvent) { c.setArrowHover(idx, false) },
			})
		}
		x := carouselArrowOffset
		if !prev {
			x = w - carouselArrowOffset - carouselArrowSize
		}
		arrow.SetPositionKeepSize(true)
		arrow.SetStackPosition(geom.Pt(x, (h-carouselArrowSize)/2))
		root.Add(arrow)
	}
	add(true, "carousel-prev", -1)
	add(false, "carousel-next", 1)
}

func (c *Carousel) buildDots(ctx *ui.BuildContext, root *scene.Node, th *theme.Data, w, h float32) {
	if len(c.Slides) == 0 {
		return
	}
	rowH := carouselDotHeight + 2*carouselDotHitPad
	row := scene.Flex(scene.Horizontal, 0)
	row.SetSize2(w, rowH)
	row.SetMainAlign(scene.MainCenter)
	row.SetHit(scene.HitSpec{Label: "carousel-dots"})
	c.dotWraps = make([]*scene.Node, len(c.Slides))
	c.dotBars = make([]*scene.Node, len(c.Slides))
	for i := range c.Slides {
		i := i
		bw := carouselDotWidth + (carouselDotActiveWidth-carouselDotWidth)*c.dotAnim[i].Value()
		wrapper := scene.Stack().SetSize2(bw+2*carouselDotHitPad, rowH)
		wrapper.SetKey(fmt.Sprintf("%s|dot|%d", c.instanceKey(), i))
		wrapper.SetHit(scene.HitSpec{
			Behavior: scene.HitOpaque, Label: "carousel-dot", Cursor: scene.CursorPointer,
		})
		bar := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Radius: carouselDotHeight / 2,
		}).SetSize2(bw, carouselDotHeight)
		// 几何/取色锚（官方 li 视觉条）：默认 HitDeferToChild 不可点击。
		bar.SetHit(scene.HitSpec{Label: "carousel-dot-bar"})
		bar.SetOpacity(c.dotOpacity(i))
		bar.SetPositionKeepSize(true)
		bar.SetStackPosition(geom.Pt(carouselDotHitPad, carouselDotHitPad))
		wrapper.Add(bar)
		c.dotWraps[i], c.dotBars[i] = wrapper, bar
		if ctx.Input != nil {
			ctx.Input.Set(wrapper, input.Handler{
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					c.goTo(i, ctx)
					return true
				},
				Enter: func(*input.PointerEvent) { c.setDotHover(i, true) },
				Leave: func(*input.PointerEvent) { c.setDotHover(i, false) },
			})
		}
		row.Add(wrapper)
	}
	row.SetPositionKeepSize(true)
	row.SetStackPosition(geom.Pt(0, h-carouselDotOffset-carouselDotHeight-carouselDotHitPad))
	root.Add(row)
}

// Next 切到下一页（antd next，循环）。
func (c *Carousel) Next() { c.step(1, c.showCtx) }

// Prev 切到上一页（antd prev，循环）。
func (c *Carousel) Prev() { c.step(-1, c.showCtx) }

// GoTo 切到第 i 页（antd goTo）。
func (c *Carousel) GoTo(i int) { c.goTo(i, c.showCtx) }

// Current 返回当前页索引（诊断/断言用）。
func (c *Carousel) Current() int { return c.cur }

// step 按 delta 循环切换（箭头用）。
func (c *Carousel) step(delta int, ctx *ui.BuildContext) {
	if len(c.Slides) == 0 {
		return
	}
	old := c.cur
	c.cur = (old + delta + len(c.Slides)) % len(c.Slides)
	c.switchVisual(ctx, old)
	c.restartAutoplay()
}

// goTo 切到第 i 页（圆点/公开方法用）。
func (c *Carousel) goTo(i int, ctx *ui.BuildContext) {
	if i < 0 || i >= len(c.Slides) || i == c.cur {
		return
	}
	old := c.cur
	c.cur = i
	c.switchVisual(ctx, old)
	c.restartAutoplay()
}

// switchVisual 启动切页视觉：fade 交叉 + 圆点宽度迁移 + 重建。
func (c *Carousel) switchVisual(ctx *ui.BuildContext, old int) {
	if ctx == nil {
		ctx = c.showCtx
	}
	c.startFade(ctx, old)
	c.startDotAnim(ctx)
	c.MarkDirty()
}

// startFade 启动交叉淡入（旧页 fadeFrom 1→0，进入页 0→1）。
func (c *Carousel) startFade(ctx *ui.BuildContext, from int) {
	if !c.Fade || ctx == nil || len(c.Slides) < 2 {
		return
	}
	if c.fadeAnim == nil {
		c.fadeAnim = ui.NewController(0, carouselEase)
	}
	c.fadeAnim.SetCurve(carouselEase).SetDuration(carouselFadeSpeed)
	c.fadeAnim.SetValue(0)
	c.fadeFrom = from
	c.fading = true
	c.fadeAnim.Forward(ui.Now(ctx))
	if ctx.Scheduler != nil {
		ctx.Scheduler.RequestFrame()
	}
}

// requestRepaint 请求下一帧（定时器/动画内原地改属性后不重建组件）。
func (c *Carousel) requestRepaint() {
	if c.showCtx == nil {
		return
	}
	if c.showCtx.RequestFrame != nil {
		c.showCtx.RequestFrame()
		return
	}
	if c.showCtx.Scheduler != nil {
		c.showCtx.Scheduler.RequestFrame()
	}
}

// applyFadeOpacity 把当前 fade 进度原地写到进入/离开页节点透明度。
func (c *Carousel) applyFadeOpacity() {
	if c.fadeAnim == nil {
		return
	}
	v := c.fadeAnim.Value()
	for i, node := range c.pageNodes {
		if node == nil {
			continue
		}
		switch {
		case i == c.cur:
			node.SetOpacity(v)
		case c.fading && i == c.fadeFrom && c.fadeFrom != c.cur:
			node.SetOpacity(1 - v)
		}
	}
}

// finishFade 落终态：进入页不透明可见、离开页隐藏；不触发整组件重建，
// 下一次切页由 switchVisual 的显式 MarkDirty 重建页序。
func (c *Carousel) finishFade() {
	if c.cur >= 0 && c.cur < len(c.pageNodes) {
		if n := c.pageNodes[c.cur]; n != nil {
			n.SetOpacity(1)
			n.SetVisible(true)
		}
	}
	if c.fadeFrom >= 0 && c.fadeFrom < len(c.pageNodes) && c.fadeFrom != c.cur {
		if n := c.pageNodes[c.fadeFrom]; n != nil {
			n.SetOpacity(0)
			n.SetVisible(false)
		}
	}
	c.fading = false
	c.fadeFrom = -1
	c.requestRepaint()
}

// driveFade 推进 fade 一帧（16ms 续帧）；动画期只原地更新页透明度，
// 不 MarkDirty 重建组件/页面（避免每帧重建导致 100 实例探针超预算）。
func (c *Carousel) driveFade() {
	if c.fadeAnim == nil {
		c.fading = false
		c.fadeFrom = -1
		return
	}
	if c.fadeAnim.Step(ui.Now(c.showCtx)) {
		c.applyFadeOpacity()
		c.requestRepaint()
		uiTimer(c.showCtx, &c.fadeTm, 16*time.Millisecond, func() {
			if c.fading {
				c.driveFade()
			}
		})
		return
	}
	c.finishFade()
}

// ensureDotAnims 按页数维护圆点宽度控制器；初次/页数变化时按当前页
// 直接落终值（首帧无过渡）。
func (c *Carousel) ensureDotAnims() {
	if len(c.dotAnim) == len(c.Slides) {
		return
	}
	c.dotAnim = make([]*ui.Controller, len(c.Slides))
	for i := range c.dotAnim {
		ctr := ui.NewController(0, carouselEase)
		if i == c.cur {
			ctr.SetValue(1)
		}
		c.dotAnim[i] = ctr
	}
	c.dotAnimating = false
}

// startDotAnim 把圆点宽度迁到新终态（官方 transition all 0.3s ease）。
func (c *Carousel) startDotAnim(ctx *ui.BuildContext) {
	if ctx == nil {
		ctx = c.showCtx
	}
	for i, ctr := range c.dotAnim {
		target := float32(0)
		if i == c.cur {
			target = 1
		}
		if ctr.Value() == target {
			continue
		}
		if ctx == nil {
			ctr.SetValue(target)
			continue
		}
		ctr.SetCurve(carouselEase).SetDuration(ctx.ThemeOr().Motion.Slow)
		ctr.To(target, ui.Now(ctx))
		c.dotAnimating = true
	}
	if c.dotAnimating && ctx != nil && ctx.Scheduler != nil {
		ctx.Scheduler.RequestFrame()
	}
}

// driveDotAnim 推进圆点宽度迁移一帧；完成后落终态，不做每帧整组件重建。
func (c *Carousel) driveDotAnim() {
	now := ui.Now(c.showCtx)
	any := false
	for _, ctr := range c.dotAnim {
		if ctr.Step(now) {
			any = true
		}
	}
	for i, ctr := range c.dotAnim {
		bw := carouselDotWidth + (carouselDotActiveWidth-carouselDotWidth)*ctr.Value()
		if i < len(c.dotWraps) && c.dotWraps[i] != nil {
			c.dotWraps[i].SetWidth(bw + 2*carouselDotHitPad)
		}
		if i < len(c.dotBars) && c.dotBars[i] != nil {
			c.dotBars[i].SetWidth(bw)
		}
	}
	c.requestRepaint()
	if any {
		uiTimer(c.showCtx, &c.dotTm, 16*time.Millisecond, func() {
			if c.dotAnimating {
				c.driveDotAnim()
			}
		})
		return
	}
	c.dotAnimating = false
}

func (c *Carousel) dotOpacity(i int) float32 {
	if i == c.cur {
		return 1
	}
	if c.hoverDot == i {
		return 0.75
	}
	return 0.2
}

func (c *Carousel) setArrowHover(idx int, on bool) {
	if on {
		if c.hoverArrow == idx {
			return
		}
		c.hoverArrow = idx
	} else {
		if c.hoverArrow != idx {
			return
		}
		c.hoverArrow = -1
	}
	c.MarkDirty()
}

func (c *Carousel) setDotHover(i int, on bool) {
	if on {
		if c.hoverDot == i {
			return
		}
		c.hoverDot = i
	} else {
		if c.hoverDot != i {
			return
		}
		c.hoverDot = -1
	}
	c.MarkDirty()
}

func (c *Carousel) setAutoplayPaused(paused bool) {
	if c.autoplayPaused == paused {
		return
	}
	c.autoplayPaused = paused
	if paused {
		c.stopAutoplay()
		return
	}
	c.restartAutoplay()
}

func (c *Carousel) stopAutoplay() {
	if c.autoplay != nil {
		c.autoplay.Stop()
		c.autoplay = nil
	}
	c.autoplayRunning = false
}

// ensureAutoplay 在 Build 里兜底：开启/关闭、参数变化、悬停恢复。
func (c *Carousel) ensureAutoplay() {
	if c.Autoplay <= 0 || len(c.Slides) == 0 || c.autoplayPaused {
		c.stopAutoplay()
		return
	}
	if c.autoplayRunning && c.autoplayValue != c.Autoplay {
		c.stopAutoplay()
	}
	if !c.autoplayRunning {
		c.scheduleAutoplay()
	}
}

// restartAutoplay 重置自动轮播定时（官方手动切页 autoPlay("update")）。
func (c *Carousel) restartAutoplay() {
	if c.Autoplay <= 0 || c.autoplayPaused {
		return
	}
	c.stopAutoplay()
	c.scheduleAutoplay()
}

// scheduleAutoplay 排下一次自动切页；间隔 = Autoplay + 50ms
// （react-slick autoplaySpeed+50 实测语义）。
func (c *Carousel) scheduleAutoplay() {
	if c.Autoplay <= 0 || len(c.Slides) == 0 || c.autoplayPaused || c.showCtx == nil {
		return
	}
	c.autoplayRunning = true
	c.autoplayValue = c.Autoplay
	d := time.Duration(c.Autoplay)*time.Millisecond + carouselAutoplaySlack
	uiTimer(c.showCtx, &c.autoplay, d, func() {
		c.autoplayRunning = false
		if c.Autoplay <= 0 || len(c.Slides) == 0 || c.autoplayPaused {
			return
		}
		old := c.cur
		c.cur = (old + 1) % len(c.Slides)
		c.switchVisual(c.showCtx, old)
		c.scheduleAutoplay()
	})
}
