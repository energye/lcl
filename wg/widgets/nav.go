package widgets

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Tabs ───────────────────────────────────────────────────────────

// Tab 是一页签。Content 为 nil 时只渲染标签条（内容由外部按 Active 自己切）。
type Tab struct {
	Key     ui.Key
	Label   string
	Content ui.Widget
	// Closable 页签可关闭（antd closable）：右侧 × 图标，点击触发
	// Tabs.OnEdit（action="remove"）。
	Closable bool
}

// TabsType 是页签风格（antd tabs type）。
type TabsType uint8

const (
	// TabsLine 线型（默认）：无底色文字页签 + 选中底部主色指示条。
	TabsLine TabsType = iota
	// TabsCard 卡片型（antd type="card"）：灰底描边方块页签、选中白底 +
	// 顶部主色线。
	TabsCard
)

// Tabs 是标签页。它是有状态组件：Active 改变后由 MarkDirty 触发重建。
type Tabs struct {
	ui.Base
	Items    []Tab
	Active   int
	OnChange func(int)
	// Type 页签风格（默认 TabsLine）。
	Type TabsType
	// OnEdit 页签编辑回调（antd onEdit）——closable 页签的 × 触发，
	// action="remove"；调用方在回调里自行修改 Items 并 MarkDirty。

	OnEdit func(tabKey ui.Key, action string)

	// headers 跨重建持有：页签的 hover 态与手势实例必须稳定，
	// 每帧新建会让 hover 高亮闪烁、按住期间的重建丢失手势（--audit 实测）。
	headers []*tabHeader
	taps    []*ui.GestureDetector // × 关闭/切换手势实例池（跨重建持有）
	node    *scene.Node

	// prevActive/lastActive 动画起止页签下标（startIndicatorAnim 记录）。
	prevActive int
	lastActive int

	// 指示条切换动画（antd ink-bar：motionDurationSlow 0.3s + CSS 默认
	// ease——官方 transition 未指定 timing-function）。动画期用 CustomPaint
	// 覆盖层按**帧时钟**插值绘制（Spin 同款）：
	// SetAnimating 驱动 60Hz 重录、零重建、零每帧定时器、与帧泵天然同步。
	animating bool
	animStart time.Duration // 帧时钟起点（首个动画帧锚定，Ticker 语义）
	animDur   time.Duration // 动画时长（ReduceMotion 为 0）
	// animPending 表示起点待首个动画帧锚定（事件到首帧的延迟不产生跳变）。
	animPending bool
	// indicator 静止态定位 Box（spec 断言其终态几何）。
	indicator *scene.Node
	indY      float32 // 指示条 y（bar 高-2）
}

// animGeom 是指示条几何（相对 bar）。
type animGeom struct {
	x, w float32
}

// headerWidth 计算第 i 页签宽（Build 与动画插值共用一份几何）。
func (t *Tabs) headerWidth(i int, m ui.Metrics) float32 {
	font := text.DefaultFont(m.Font)
	layout := text.LayoutText(t.Items[i].Label, font, text.Options{})
	w := layout.Size.W + m.Padding.Min.X + m.Padding.Max.X
	if t.Items[i].Closable {
		w += 14
	}
	return w
}

// barGeometry 计算第 i 页签的指示条几何（相对 bar；含页签间距）。
func (t *Tabs) barGeometry(i int, gap float32, m ui.Metrics) animGeom {
	x := float32(0)
	for k := 0; k < i; k++ {
		x += t.headerWidth(k, m) + gap
	}
	return animGeom{x: x, w: t.headerWidth(i, m)}
}

// NewTabs 创建标签页。
func NewTabs(items ...Tab) *Tabs { return &Tabs{Items: items} }

// Node 返回最近一次构建的根节点（诊断/自动化点击用）。
func (t *Tabs) Node() *scene.Node { return t.node }

// Build 实现 ui.Widget。
func (t *Tabs) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(t)
	th := ctx.ThemeOr()
	if len(t.Items) == 0 {
		return scene.Empty()
	}
	if t.Active < 0 {
		t.Active = 0
	}
	if t.Active >= len(t.Items) {
		t.Active = len(t.Items) - 1
	}
	m := ui.MetricsFor(th, ui.SizeMedium)
	if len(t.headers) != len(t.Items) {
		t.headers = make([]*tabHeader, len(t.Items))
		for i := range t.headers {
			t.headers[i] = &tabHeader{index: i, tabs: t}
		}
	}
	for i, item := range t.Items {
		t.headers[i].label = item.Label
		t.headers[i].metrics = m
	}
	headers := make([]ui.Widget, len(t.headers))
	for i, hdr := range t.headers {
		headers[i] = hdr
	}
	bar := scene.Flex(scene.Horizontal, th.Space.SM, buildChildren(ctx, headers)...)
	gap := th.Space.SM
	// line 型：指示条提升到 bar 层单一元素（antd 真实形态——切换时在
	// 页签间平滑滑动）。动画进行中 OnUpdate 原地迁移几何；静止时直落
	// 当前 Active 位置。
	if t.Type == TabsLine {
		geomTo := t.barGeometry(t.Active, gap, m)
		barW := t.barTotalWidth(gap, m)
		t.indY = m.Height - 2
		// 动画进行中：用**全条宽 CustomPaint 覆盖层**按帧时钟插值绘制滑动
		// 指示条。Ticker 逐帧回调只标覆盖层自身脏（伤害区=指示条矩形、
		// 层缓存保留），结束按帧时钟判定并重建落终态（零每帧定时器）。
		if t.animating {
			if t.animPending {
				t.animStart = ui.Now(ctx) // 首个动画帧锚定起点
				t.animPending = false
			}
			from := t.barGeometry(t.prevActive, gap, m)
			to := geomTo
			start := t.animStart
			dur := t.animDur
			color := th.Color.Primary
			anim := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
				v := float32(1)
				if dur > 0 {
					v = float32(ui.Now(ctx)-start) / float32(dur)
					if v < 0 {
						v = 0
					}
					if v > 1 {
						v = 1
					}
					v = tabsInkEase(v)
				}
				x := ui.Lerp(from.x, to.x, v)
				w := ui.Lerp(from.w, to.w, v)
				cv.FillRect(geom.RectXYWH(x, sz.H-2, w, 2), render.Fill(color))
			}).SetSize2(barW, m.Height)
			anim.SetPositionKeepSize(true)
			anim.SetStackPositionPaint(geom.Pt(0, 0))
			anim.SetHit(scene.HitSpec{Label: "tabs-indicator-anim"})
			bar = scene.Stack(bar, anim)
			bar.SetHit(scene.HitSpec{Label: "tabs-bar"})
			if ctx.Ticker != nil {
				overlay := anim
				ctx.Ticker(t, func(now time.Duration) {
					if !t.animating {
						return
					}
					if now-t.animStart >= dur {
						// 帧时钟判定结束：释放回调并重建（Box 指示条落终态）。
						t.animating = false
						ctx.Ticker(t, nil)
						t.MarkDirty()
						return
					}
					overlay.MarkNeedsPaint()
				})
			}
		} else {
			ind := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary)}).SetSize2(geomTo.w, 2)
			ind.SetPositionKeepSize(true)
			ind.SetStackPositionPaint(geom.Pt(geomTo.x, m.Height-2))
			ind.SetHit(scene.HitSpec{Label: "tabs-indicator"})
			t.indicator = ind
			bar = scene.Stack(bar, ind)
			bar.SetHit(scene.HitSpec{Label: "tabs-bar"})
		}
	}
	col := scene.Flex(scene.Vertical, th.Space.MD, bar)
	if c := buildChild(ctx, t.Items[t.Active].Content); c != nil {
		col.Add(c)
	}
	t.node = col
	return col
}

// barTotalWidth 计算整条页签栏宽（含页签间距），用于动画覆盖层尺寸。
func (t *Tabs) barTotalWidth(gap float32, m ui.Metrics) float32 {
	w := float32(0)
	for i := range t.Items {
		w += t.headerWidth(i, m)
		if i > 0 {
			w += gap
		}
	}
	return w
}

// startIndicatorAnim 启动指示条切换动画（Active 已改后调用）。
// 只置标志与时长；起点由首个动画帧锚定（Ticker 语义），Build 里登记
// Ticker 逐帧标覆盖层脏并在帧时钟越过时长时落终态。
func (t *Tabs) startIndicatorAnim(ctx *ui.BuildContext) {
	if ctx == nil {
		return
	}
	t.prevActive = t.lastActive
	t.lastActive = t.Active
	t.animating = true
	t.animPending = true
	t.animDur = ctx.Motion(ctx.ThemeOr().Motion.Slow) // 官方 0.3s；ReduceMotion 归零直落
	if t.animDur <= 0 {
		t.animating = false // 减少动效：直接落终态
	}
	if ctx.Scheduler != nil {
		ctx.Scheduler.RequestFrame()
	}
}

// tabsInkEase 是 antd ink-bar 过渡的曲线：官方
// `transition: width/left/right 0.3s`（未指定 timing-function）→ CSS
// 默认 ease = cubic-bezier(0.25, 0.1, 0.25, 1)。
var tabsInkEase = theme.CubicBezier(0.25, 0.1, 0.25, 1)

// tabHeader 是单个页签（内部组件，不导出）。
type tabHeader struct {
	controlBase
	index   int
	label   string
	style   ui.Style
	metrics ui.Metrics
	tabs    *Tabs
}

func (h *tabHeader) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	card := h.tabs.Type == TabsCard
	closable := h.tabs.Items[h.index].Closable
	font := text.DefaultFont(h.metrics.Font)
	layout := text.LayoutText(h.label, font, text.Options{})
	w := layout.Size.W + h.metrics.Padding.Min.X + h.metrics.Padding.Max.X
	if closable {
		w += 14 // × 图标热区
	}
	active := h.index == h.tabs.Active

	var n *scene.Node
	var fill, borderColor geom.Color
	if card {
		// antd card 型页签：灰底（colorFillTertiary 系）+ 描边方块；
		// 选中白底 + 顶部主色线（与内容区拼接的"活页"形态）。
		fill, borderColor = th.Color.SurfaceActive, th.Color.Border
		if active {
			fill = th.Color.Surface
		} else if h.hover {
			fill = th.Color.SurfaceHover
		}
		n = scene.Box(scene.BoxSpec{
			Fill: scene.Solid(fill), Border: scene.Stroke(borderColor, 1),
			Radius: th.Radius.SM,
		}).SetSize2(w, h.metrics.Height)
		if active {
			ind := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary)}).SetSize2(w, 2)
			ind.SetPositionKeepSize(true).SetStackPosition(geom.Pt(0, 0))
			n.Add(ind)
		}
	} else {
		// antd line 型页签：无底色按钮盒，文字色区分选中/悬停；指示条
		// 已提升到 bar 层（切换平滑滑动——antd 真实形态），页签内不画。
		n = scene.Box(scene.BoxSpec{}).SetSize2(w, h.metrics.Height)
	}
	col := th.Color.Text
	if active {
		col = th.Color.Primary
	} else if h.hover {
		col = th.Color.PrimaryHover
	}
	label := scene.Text(scene.TextSpec{Src: h.label, Layout: layout, Color: col})
	label.SetMargin(geom.InLTRB(h.metrics.Padding.Min.X, (h.metrics.Height-layout.Size.H)/2, 0, 0))
	n.Add(label)
	// × 关闭热区：复用 Icon close 图元（组合复用），右缘贴齐。
	if closable {
		ix := ctx.Build((&Icon{Name: "close", Size: 12, Color: th.Color.TextFaint}))
		ix.SetMargin(geom.InLTRB(0, (h.metrics.Height-12)/2, 2, 0))
		n.Add(ix)
		ix.SetHit(scene.HitSpec{Label: "tab-close", Cursor: scene.CursorPointer})
	}
	// 命中与手势：**根节点统一 HitOpaque，单手势按局部坐标分流**（Tag 轮
	// 结论——× 手势绑子节点+根 DeferToChild 穿透在本引擎实测不可靠）；
	// × 热区=右缘 14px，其余区域归页签切换。
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "tab", Cursor: scene.CursorPointer})
	tabs, index := h.tabs, h.index
	hd := h.tapHandler(ctx, false, func() {})
	{
		g := &ui.GestureDetector{OnTap: func(p geom.Point) {
			if closable && p.X > w-14 {
				if tabs.OnEdit != nil {
					tabs.OnEdit(tabs.Items[index].Key, "remove")
				}
				return
			}
			if tabs.Active == index {
				return
			}
			tabs.prevActive = tabs.Active
			tabs.Active = index
			tabs.startIndicatorAnim(ctx)
			tabs.MarkDirty()
			if tabs.OnChange != nil {
				tabs.OnChange(index)
			}
		}}
		h.tabs.taps = append(h.tabs.taps, g)
		hd = g.Handler()
	}
	h.attach(ctx, n, hd, true)
	return n
}

// ── Tooltip ────────────────────────────────────────────────────────

// Tooltip 给子组件挂一个悬停提示。
//
// 浮层的定位/关闭/z 序全部交给 overlay.Host；这里只负责
// "何时显示、显示什么"，不在组件里写全局鼠标监听或计时器。
type Tooltip struct {
	Child ui.Widget
	// Text 提示文本（antd Tooltip title——纯文本短提示，多行可用 \n）。
	// **富内容形态已拆分至 Popover**（白底 Title/Content——antd 语义
	// 边界：Tooltip 深底短文本、Popover 白底富内容，M9 尾轮）。
	Text      string
	Placement overlay.Placement
	// Color 自定义底色（antd Tooltip color：预设色/自定义色统一为显式色值）；
	// 零值取默认深底 Spotlight（文字始终 OnDark 白）。
	Color  geom.Color
	handle overlay.Handle
}

// Build 实现 ui.Widget。
func (t *Tooltip) Build(ctx *ui.BuildContext) *scene.Node {
	child := buildChild(ctx, t.Child)
	if child == nil {
		return scene.Empty()
	}
	return t.wrapNode(ctx, child)
}

// wrapNode 给已构建的节点挂悬停提示（合并节点已有 Enter/Leave 处理器）。
// FloatButton 等自管节点树的组件用它复用 Tooltip，无需再套一层子槽位。
func (t *Tooltip) wrapNode(ctx *ui.BuildContext, child *scene.Node) *scene.Node {
	if child == nil {
		return scene.Empty()
	}
	// 裸 Icon/Label 子节点的命中原为 DeferToChild（无深层命中区），悬停
	// 事件会穿透到父级（如 Form 的 form-label 整行）导致 Tooltip 永不触发；
	// 无命中子节点时把包装节点升为 HitOpaque（不占已有命中锚标签）。
	if child.HitSpec().Behavior != scene.HitOpaque && !nodeHasOpaqueHit(child) {
		hs := child.HitSpec()
		hs.Behavior = scene.HitOpaque
		if hs.Label == "" {
			hs.Label = "tooltip-trigger"
		}
		child.SetHit(hs)
	}
	// 合并而不是覆盖：子组件（比如 Button）已经注册了指针处理器。
	h := input.Handler{}
	if ctx.Input != nil {
		if old, ok := ctx.Input.Handler(child); ok {
			h = old
		}
	}
	show := func() { t.show(ctx, child) }
	hide := func() { t.hide(ctx) }
	oldEnter, oldLeave := h.Enter, h.Leave
	h.Enter = func(e *input.PointerEvent) {
		if oldEnter != nil {
			oldEnter(e)
		}
		show()
	}
	h.Leave = func(e *input.PointerEvent) {
		hide()
		if oldLeave != nil {
			oldLeave(e)
		}
	}
	if ctx.Input != nil {
		ctx.Input.Set(child, h)
	}
	return child
}

// nodeHasOpaqueHit 判断节点子树内是否存在独立命中区（不含自身）。
func nodeHasOpaqueHit(n *scene.Node) bool {
	if n == nil {
		return false
	}
	found := false
	for _, ch := range n.Children() {
		ch.Walk(func(x *scene.Node) bool {
			if x.HitSpec().Behavior == scene.HitOpaque {
				found = true
				return false
			}
			return !found
		})
		if found {
			break
		}
	}
	return found
}

func (t *Tooltip) show(ctx *ui.BuildContext, anchor *scene.Node) {
	if ctx.Overlay == nil || t.handle != 0 {
		return
	}
	th := ctx.ThemeOr()
	if t.Text == "" {
		return
	}
	text := t.Text
	placement := t.Placement
	color := t.Color
	m := ui.MetricsFor(th, ui.SizeSmall)
	layout := textLayout(text, m.Font)
	w := layout.Size.W + 16
	t.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandTooltip,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: placement,
		// 宽度按文字排版实测（rune×13 估算对宽字符/中西混排会溢出）。
		Size: geom.Size{W: w, H: 30},
		// 不用 OutsideClick：那会让"先悬停再点按钮"的第二次点击被
		// 关闭浮层吃掉（浮层吞掉的那次点击不下传，按钮看起来失灵）。
		// Tooltip 只由 Enter/Leave 管，永远不参与点击路由。
		Dismiss: overlay.Dismiss(0),
		Tag:     "tooltip",
		OnClose: func() { t.handle = 0 },
		BuildCtx: func(oc any) *scene.Node {
			ctx := ui.OverlayCtx(oc, ctx)
			th := ctx.ThemeOr() // 活读：主题变更重建走新色
			// antd Tooltip：深色底（colorBgSpotlight：亮 #1F1F1F / 暗
			// #424242）+ 白字，无边框。不能用 Text 代替——暗色下 Text
			// 是浅色，Tooltip 会变白底白字（P4-B 暗色抽样实测）。
			// color 显式时底色跟随（文字保持白，同 antd Tooltip color）。
			fill := th.Color.Spotlight
			if color != (geom.Color{}) {
				fill = color
			}
			n := scene.Box(scene.BoxSpec{
				Fill:   scene.Solid(fill),
				Radius: th.Radius.Base,
			}).SetSize2(w, 30)
			label := scene.Text(scene.TextSpec{Src: text, Layout: layout, Color: th.Color.OnDark})
			label.SetMargin(geom.InLTRB(8, (30-layout.Size.H)/2, 0, 0))
			n.Add(label)
			n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "tooltip"})
			return n
		},
	})
}

func (t *Tooltip) hide(ctx *ui.BuildContext) {
	if ctx.Overlay == nil || t.handle == 0 {
		return
	}
	ctx.Overlay.Close(t.handle)
	t.handle = 0
}

// textLayout 复用了 Label 的排版参数，但避免在这里引入 ui.Widget 递归。
func textLayout(s string, size float32) *text.Layout {
	return text.LayoutText(s, text.DefaultFont(size), text.Options{})
}
