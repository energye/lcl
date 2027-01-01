package overlay

import (
	"sort"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// ── 浮层宿主 ────────────────────────────────────────────────────────
//
// 浮层不新增 HWND：内容是一棵 scene 子树，宿主把它挂在层带对应的位置，
// 由 Popup 画布绘制。这样弹窗不会脱离父窗口裁剪，也不会出现
// "子窗口挡不住主窗口绘制"的一类经典问题。
//
// 宿主独占三件事（组件不该自己实现）：
//   - **定位**：首选 → 翻转 → 挤压（place.go）；
//   - **z 序**：按 (Band, 创建序) 排，不靠调用方传 z；
//   - **关闭**：OutsideClick/Esc/Timeout/AnchorGone 由引擎判定，
//     组件写自己的"全局点击监听"必然互相打架（§A5.3）。

// Handle 是浮层句柄。
type Handle uint32

// Dismiss 是关闭策略位集。
type Dismiss uint8

const (
	// DismissOutsideClick 点击浮层外部关闭（由引擎统一判定）。
	DismissOutsideClick Dismiss = 1 << iota
	// DismissOutsideKeepAnchor 与 OutsideClick 同义，但指针落在锚点矩形内
	// **不判定为外部**：事件继续下发内容树，由锚点控件决定开合。antd
	// combobox/Select 的触发区属于浮层交互域（Radix DismissableLayer
	// onInteractOutside 忽略 trigger 同款语义）。
	DismissOutsideKeepAnchor
	// DismissEsc Esc 关闭（先给最上层，未消费再下传）。
	DismissEsc
	// DismissTimeout 超时关闭（Toast）。
	DismissTimeout
	// DismissAnchorGone 锚点销毁后关闭。
	DismissAnchorGone
)

// Has 判定是否包含某策略。
func (d Dismiss) Has(v Dismiss) bool { return d&v != 0 }

// AnchorKind 是锚点类型。
type AnchorKind uint8

const (
	// AnchorNone 无锚点（居中或纯坐标）。
	AnchorNone AnchorKind = iota
	// AnchorNode 跟随节点（布局变化时重新定位）。
	AnchorNode
	// AnchorRect 固定矩形。
	AnchorRect
	// AnchorPoint 固定点（右键菜单）。
	AnchorPoint
)

// Anchor 是定位锚点。
type Anchor struct {
	Kind AnchorKind
	Node *scene.Node
	Rect geom.Rect
	Pt   geom.Point
}

// NodeAnchor 用节点做锚点。
func NodeAnchor(n *scene.Node) Anchor { return Anchor{Kind: AnchorNode, Node: n} }

// RectAnchor 用矩形做锚点。
func RectAnchor(r geom.Rect) Anchor { return Anchor{Kind: AnchorRect, Rect: r} }

// PointAnchor 用点做锚点。
func PointAnchor(p geom.Point) Anchor { return Anchor{Kind: AnchorPoint, Pt: p} }

// Rect 返回锚点在根空间的矩形。
func (a Anchor) Resolve() geom.Rect {
	switch a.Kind {
	case AnchorNode:
		if a.Node == nil {
			return geom.ZeroRect
		}
		return a.Node.LiveNode().BoundsInRoot()
	case AnchorRect:
		return a.Rect
	case AnchorPoint:
		return geom.RectXYWH(a.Pt.X, a.Pt.Y, 0, 0)
	}
	return geom.ZeroRect
}

// ContentSlot 是浮层内容的槽位运行时接口（由 ui.Slot 实现，避免 overlay
// 反向依赖 ui）。非 nil 时条目内容由槽位托管：内部状态变化只重建该槽位，
// Refresh/SetTheme 也走槽位重建而不触发页面根组件。
type ContentSlot interface {
	Node() *scene.Node
	RebuildNow() bool
	Dispose()
}

// Entry 是一个浮层的描述。
type Entry struct {
	// Band 决定 z 序（theme.BandPopup/Tooltip/Modal/Toast）。
	Band theme.Band
	// Anchor 是定位锚点。
	Anchor Anchor
	// Placement 是首选方位。
	Placement Placement
	// Offset 是相对首选位置的偏移。
	Offset geom.Point
	// Size 是期望尺寸（用于定位；内容实际尺寸可能不同）。
	Size geom.Size
	// NoAdjust 关闭视口溢出修正（antd autoAdjustOverflow=false）：
	// 保持首选方位与位置，不做翻转/挤压。
	NoAdjust bool
	// Dismiss 是关闭策略。
	Dismiss Dismiss
	// Modal 表示带遮罩并阻断下层。
	Modal bool
	// NoMask 关闭视觉遮罩（antd Drawer mask=false）：Modal 语义仍保留
	// （TrapFocus 等），但不创建遮罩节点，外侧点击穿透下层且不触发关闭。
	NoMask bool
	// TrapFocus 表示键鼠焦点限制在浮层内（Modal 通常为 true）。
	TrapFocus bool
	// FocusEscapable 与 TrapFocus 同用：仍创建焦点域让浮层内控件承接按键，
	// 但 Tab 到边界时逃逸到外层（antd focusTrap=false 语义）。
	FocusEscapable bool
	// NoAutoFocus 进入焦点域但不迁移当前焦点（antd autoFocus=false）。
	NoAutoFocus bool
	// Duration 是 DismissTimeout 的时长。
	Duration time.Duration
	// Build 构造内容节点。调用方在更高层构造，overlay 不依赖 ui。
	Build func() *scene.Node
	// BuildCtx 可选：带宿主上下文（ui.BuildContext，经 any 传递避免
	// overlay 反向依赖 ui）的内容构建，浮层内子组件据此绑定浮层槽位。
	BuildCtx func(ctx any) *scene.Node
	// ContentSlot 非 nil 时由槽位托管内容（Build 可留空）。
	ContentSlot ContentSlot
	// Tag 是诊断标签。
	Tag string
	// OnClose 在浮层被任何路径关闭后调用一次（组件自关 / Esc / 外部点击 /
	// 超时 / 锚点消失 / 强制 CloseAll）。组件用它复位自己的 handle——
	// 只在自关路径复位的话，Esc 关掉后再点打不开（--audit 实测）。
	OnClose func()
	// OnTheme 主题变更时就地刷新内容（refreshPanel 类路径：组件自己换
	// 子节点、保留滚动位与焦点）。nil 时宿主重新调用 Build 换上全新
	// 内容——Build 必须从组件当前状态 + 实时主题（ctx.ThemeOr() 活读）
	// 产出新节点，不得返回打开时缓存的旧节点。
	OnTheme func()

	// mask 是模态遮罩节点（Modal 时创建）。
	mask *scene.Node
	// content 是内容节点。
	content *scene.Node
	// theme 是构建 content 时的主题盖章（SetTheme 差分用）。
	theme *theme.Data
	// shownAt 是弹出时刻（Timeout 计时起点）。
	shownAt time.Time
	// paused 表示计时暂停（hover 时 Toast 不消失）。
	paused bool
	// scope 是焦点域（TrapFocus 时创建）。
	scope *input.FocusScope
	// placed 是最近一次定位结果。
	placed Placed
	// positioned 表示 content 已写入定位（首次/换内容后需重写）。
	positioned bool
	// anchorRect/anchorSynced 记录上次对齐时的锚点根矩形（SyncAnchors 用）。
	anchorRect   geom.Rect
	anchorSynced bool
	// id 由宿主在 Show 时写入（调用方靠它 Close）。
	id Handle
}

// ID 返回句柄（未登记时为零）。
func (e *Entry) ID() Handle { return e.id }

// Placed 返回最近一次定位结果。
func (e *Entry) Placed() Placed { return e.placed }

// Place 返回内容节点。
func (e *Entry) Content() *scene.Node { return e.content }

// Mask 返回模态遮罩节点（非模态为 nil）。
func (e *Entry) Mask() *scene.Node { return e.mask }

// setID 由宿主填写句柄。
func (e *Entry) setID(h Handle) { e.id = h }

// Options 是宿主参数。
type Options struct {
	// Viewport 返回当前可用区域（根空间）。
	Viewport func() geom.Rect
	// Focus 是焦点管理器（TrapFocus 用）。
	Focus *input.FocusManager
	// OnChange 在浮层集合变化时调用（宿主据此请求重排/重绘）。
	OnChange func()
	// Slotize 可选：把条目内容包装成槽位内容（ui.Slot 实现）。
	// 容器注入后所有浮层内容统一走 Slot 生命周期（Refresh/SetTheme/Close
	// 作用域回收与局部重建）；nil（独立 overlay 单测）保持旧路径。
	Slotize func(e *Entry) ContentSlot
	// Now 注入时钟（门禁用固定时钟）。
	Now func() time.Time
}

// Host 管理浮层集合。
type Host struct {
	opts    Options
	entries map[Handle]*Entry
	order   []Handle
	next    Handle
	root    *scene.Node
	stats   Stats
	// th 是当前主题（容器 SetTheme 时写入；Show 用它给条目盖章）。
	th *theme.Data
	// changeRects 记录自上次消费以来浮层增删/移动产生的合法伤害范围
	//（容器过度伤害判定用；与 scene damage 记账并行，不是渲染真相源）。
	changeRects []geom.Rect
}

// Stats 是宿主统计。
type Stats struct {
	Shown      int
	Closed     int
	Dismissed  int
	Escapes    int
	Timeouts   int
	Outside    int
	AnchorGone int
	Flips      int
	Shifts     int
	// Rebuilt 是主题变更触发的条目内容重建次数（诊断/门禁断言）。
	Rebuilt int
}

// New 创建宿主。
func New(opts Options) *Host {
	h := &Host{opts: opts, entries: make(map[Handle]*Entry, 8), next: 1}
	h.root = scene.Stack().SetSize2(0, 0).SetLayoutBoundary(true)
	if opts.Now == nil {
		h.opts.Now = time.Now
	}
	return h
}

// nodeDamageRect 返回单个浮层节点子树的绘制包围盒（含阴影外扩，根坐标）。
func nodeDamageRect(n *scene.Node) geom.Rect {
	if n == nil || !n.Visible() || !n.LaidOut() || n.Size().W <= 0 || n.Size().H <= 0 {
		return geom.ZeroRect
	}
	return n.SubtreePaintBoundsInRoot()
}

// entryDamageRect 返回条目当前内容的绘制包围盒（含阴影外扩，根坐标）。
func entryDamageRect(e *Entry) geom.Rect {
	if e == nil {
		return geom.ZeroRect
	}
	return nodeDamageRect(e.mask).Union(nodeDamageRect(e.content))
}

func (h *Host) allDamageRect() geom.Rect {
	var out geom.Rect
	for _, e := range h.Entries() {
		r := entryDamageRect(e)
		if r.IsEmpty() {
			continue
		}
		if out.IsEmpty() {
			out = r
		} else {
			out = out.Union(r)
		}
	}
	return out
}

func (h *Host) recordDamage(r geom.Rect) {
	if r.IsEmpty() {
		return
	}
	h.changeRects = append(h.changeRects, r)
	if h.root != nil {
		h.root.RecordDamage(r)
	}
}

// TakeChangeRects 取走并清空累计的浮层合法变更范围（容器每帧调用）。
func (h *Host) TakeChangeRects() []geom.Rect {
	if len(h.changeRects) == 0 {
		return nil
	}
	out := make([]geom.Rect, len(h.changeRects))
	copy(out, h.changeRects)
	h.changeRects = h.changeRects[:0]
	return out
}

// Root 返回浮层根节点（宿主把它挂在内容之上）。
func (h *Host) Root() *scene.Node { return h.root }

// Stats 返回统计。
func (h *Host) Stats() Stats { return h.stats }

// Count 返回当前浮层数。
func (h *Host) Count() int { return len(h.entries) }

// Entries 返回按 (Band, 创建序) 排序的浮层快照（低层带在前 = 先绘）。
//
// 排序而不是只看插入顺序：Toast 可能在 Modal 之前弹出，但必须画在它上面。
// 调用方不需要传 z —— 层带就是唯一的 z 语义。
func (h *Host) Entries() []*Entry {
	out := make([]*Entry, 0, len(h.order))
	for _, id := range h.order {
		if e, ok := h.entries[id]; ok {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Band != out[j].Band {
			return out[i].Band < out[j].Band
		}
		return out[i].id < out[j].id // 同层带按创建序，稳定可预测
	})
	return out
}

// Show 弹出一个浮层，返回句柄。
//
// Build 在 Show 内立即调用：浮层内容必须先建出来才能量尺寸定位。
// 若 Build 返回 nil，则不登记（调用方逻辑错误，但不要让引擎崩）。
func (h *Host) Show(e Entry) Handle {
	if e.Build == nil && e.BuildCtx == nil && e.ContentSlot == nil {
		return 0
	}
	if e.ContentSlot == nil && h.opts.Slotize != nil {
		if s := h.opts.Slotize(&e); s != nil {
			e.ContentSlot = s
			e.Build = nil
			e.BuildCtx = nil
		}
	}
	var content *scene.Node
	if e.ContentSlot != nil {
		content = e.ContentSlot.Node()
	} else if e.BuildCtx != nil {
		content = e.BuildCtx(nil)
	} else {
		content = e.Build()
	}
	if content == nil {
		return 0
	}
	content.SetPositionKeepSize(true)
	e.content = content
	e.theme = h.th
	e.shownAt = h.opts.Now()
	if e.Modal && !e.NoMask {
		e.mask = h.buildMask()
	}
	h.next++
	id := h.next
	e.setID(id)
	// 焦点域必须在登记**之前**建好：登记的是值副本，
	// 之后再改 e.scope 只会改到栈上的临时变量，关闭时找不到要退出的域。
	if e.TrapFocus && h.opts.Focus != nil {
		e.scope = input.NewFocusScope(e.TagOr("overlay"), focusRoot(&e))
		if e.FocusEscapable {
			e.scope.SetTrap(false)
		}
		h.opts.Focus.BindSceneScope(content, e.scope)
	}
	ep := eptr(e)
	h.entries[id] = ep
	h.order = append(h.order, id)
	h.stats.Shown++

	h.rebuild()
	h.relayout()
	h.recordDamage(entryDamageRect(ep))
	if e.scope != nil {
		if e.NoAutoFocus {
			h.opts.Focus.EnterScopeNoFocus(e.scope)
		} else {
			h.opts.Focus.EnterScope(e.scope)
		}
	}
	h.changed()
	return id
}

// replaceContent 替换条目的内容节点并迁移焦点域绑定（主题重建/Refresh）。
func (h *Host) replaceContent(e *Entry, content *scene.Node) {
	if e == nil || content == nil {
		return
	}
	if e.scope != nil && h.opts.Focus != nil && e.content != nil {
		h.opts.Focus.UnbindSceneScope(e.content)
	}
	e.content = content
	e.positioned = false
	if e.scope != nil && h.opts.Focus != nil {
		h.opts.Focus.BindSceneScope(content, e.scope)
	}
}

// Refresh 重跑条目 Build 并替换内容（对应 React 重渲染：打开状态保留，
// 内容/尺寸随组件当前字段刷新）。返回是否找到并替换成功。
func (h *Host) Refresh(id Handle) bool {
	e, ok := h.entries[id]
	if !ok || (e.Build == nil && e.BuildCtx == nil && e.ContentSlot == nil) {
		return false
	}
	var content *scene.Node
	if e.ContentSlot != nil {
		if !e.ContentSlot.RebuildNow() {
			return false
		}
		content = e.ContentSlot.Node()
	} else if e.BuildCtx != nil {
		content = e.BuildCtx(nil)
	} else {
		content = e.Build()
	}
	if content == nil {
		return false
	}
	oldMask, oldContent := nodeDamageRect(e.mask), nodeDamageRect(e.content)
	content.SetPositionKeepSize(true)
	h.replaceContent(e, content)
	h.rebuild()
	h.relayout()
	var d geom.Rect
	if nm := nodeDamageRect(e.mask); nm != oldMask {
		d = d.Union(oldMask).Union(nm)
	}
	if nc := nodeDamageRect(e.content); nc != oldContent {
		d = d.Union(oldContent).Union(nc)
	}
	h.recordDamage(d)
	h.changed()
	return true
}

// eptr 把值转成指针（Entry 登记后由宿主独占）。
func eptr(e Entry) *Entry {
	p := e
	return &p
}

// buildMask 构造模态遮罩：吞掉所有指针事件（HitSpec.Absorb）。
//
// 遮罩色是**不透明黑**，半透明靠节点 opacity——组透明度由层合成统一处理，
// 颜色里再写一次 alpha 会让遮罩比预期更淡（双重淡化）。
func (h *Host) buildMask() *scene.Node {
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 0, 0))})
	n.SetSize2(0, 0)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "overlay.mask", Absorb: true})
	n.SetOpacity(0.45)
	return n
}

// TagOr 返回诊断标签（空则用默认名）。
func (e *Entry) TagOr(def string) string {
	if e.Tag != "" {
		return e.Tag
	}
	return def
}

// PlacedRect 返回最近一次定位的根坐标矩形（诊断/测试用）。
func (e *Entry) PlacedRect() geom.Rect { return e.placed.Rect }

// Close 关闭指定浮层。
func (h *Host) Close(id Handle) bool {
	e, ok := h.entries[id]
	if !ok {
		return false
	}
	h.closeEntry(e)
	return true
}

// SetOffset 更新某浮层的相对偏移并重新定位（Message 堆叠按序下移用）。
// 返回是否找到该句柄。
func (h *Host) SetOffset(id Handle, offset geom.Point) bool {
	e, ok := h.entries[id]
	if !ok {
		return false
	}
	old := entryDamageRect(e)
	e.Offset = offset
	h.relayout()
	h.recordDamage(old.Union(entryDamageRect(e)))
	h.changed()
	return true
}

// SetSize 更新某浮层的期望尺寸并重新定位（内容自适应尺寸变化用：
// Cascader 展开列/搜索宽度随内容变化，不 close+reopen 也能改宽高）。
// 返回是否找到该句柄。
func (h *Host) SetSize(id Handle, size geom.Size) bool {
	e, ok := h.entries[id]
	if !ok {
		return false
	}
	old := entryDamageRect(e)
	e.Size = size
	h.relayout()
	h.recordDamage(old.Union(entryDamageRect(e)))
	h.changed()
	return true
}

// SetTheme 记录当前主题并让已开浮层跟随（容器 SetTheme 的广播入口）。
//
// 语义：主题是全局环境，已开浮层必须跟随（antd ConfigProvider 变更后
// 弹出层 rerender；Flutter InheritedWidget 依赖失效重建）。组件两种
// 配合方式：
//   - 注册 OnTheme 就地刷新（refreshPanel 类路径，保留滚动位/焦点）；
//   - 让 Build 从组件当前状态 + 实时主题（ctx.ThemeOr() 活读）产出全新
//     节点，宿主替换 content。
//
// 返回重建的条目数（诊断/门禁断言）。
func (h *Host) SetTheme(th *theme.Data) int {
	if h.th == th {
		return 0
	}
	h.th = th
	if len(h.entries) == 0 {
		return 0
	}
	old := h.allDamageRect()
	rebuilt := 0
	for _, e := range h.Entries() {
		if e.theme == th {
			continue
		}
		e.theme = th
		rebuilt++
		if e.OnTheme != nil {
			e.OnTheme()
			continue
		}
		if e.ContentSlot != nil {
			if rt, ok := e.ContentSlot.(interface{ RebuildTreeNow() bool }); ok {
				rt.RebuildTreeNow()
			} else {
				e.ContentSlot.RebuildNow()
			}
			continue
		}
		if e.Build == nil && e.BuildCtx == nil {
			continue
		}
		var content *scene.Node
		if e.BuildCtx != nil {
			content = e.BuildCtx(nil)
		} else {
			content = e.Build()
		}
		if content == nil || content == e.content {
			continue
		}
		content.SetPositionKeepSize(true)
		h.replaceContent(e, content)
	}
	if rebuilt > 0 {
		h.stats.Rebuilt += rebuilt
		h.rebuild()
		h.relayout()
		h.recordDamage(old.Union(h.allDamageRect()))
		h.changed()
	}
	return rebuilt
}

// StatsRebuilt 返回主题重建累计次数（诊断用）。
func (h *Host) StatsRebuilt() int { return h.stats.Rebuilt }

// CloseAll 关闭某层带的全部浮层（band 为零值表示全部）。
func (h *Host) CloseAll(band theme.Band) int {
	n := 0
	for _, id := range append([]Handle(nil), h.order...) {
		e, ok := h.entries[id]
		if !ok {
			continue
		}
		if band != 0 && e.Band != band {
			continue
		}
		h.closeEntry(e)
		n++
	}
	return n
}

// closeEntry 真正移除并做清理。
func (h *Host) closeEntry(e *Entry) {
	old := entryDamageRect(e)
	if e.scope != nil && h.opts.Focus != nil {
		h.opts.Focus.UnbindSceneScope(e.content)
		// 退出焦点域会还原打开前的焦点（§A5.4）。
		if h.opts.Focus.ActiveScope() == e.scope {
			h.opts.Focus.ExitScope()
		}
		e.scope = nil
	}
	delete(h.entries, e.id)
	for i, id := range h.order {
		if id == e.id {
			h.order = append(h.order[:i], h.order[i+1:]...)
			break
		}
	}
	if e.OnClose != nil {
		e.OnClose()
	}
	h.stats.Closed++
	h.rebuild()
	if e.ContentSlot != nil {
		e.ContentSlot.Dispose()
	}
	h.recordDamage(old)
	h.changed()
}

// changed 通知外部。
func (h *Host) changed() {
	if h.opts.OnChange != nil {
		h.opts.OnChange()
	}
}

// rebuild 按 (Band, 创建序) 增量替换根节点子表。
//
// 浮层根是绝对定位层（子节点落点/尺寸由 relayout 显式管理）：只替换
// 子节点表，不走 scene 的布局脏传播——否则每次弹层/关闭都会把整棵
// 场景树标成布局脏，触发整屏重绘（真窗悬停卡顿实测）。旧/新覆盖区域
// 由各入口 recordDamage 局部记账，合成只重画浮层范围。
func (h *Host) rebuild() {
	ents := h.Entries()
	children := make([]*scene.Node, 0, len(ents)*2)
	for _, e := range ents {
		if e.mask != nil {
			children = append(children, e.mask)
		}
		children = append(children, e.content)
	}
	h.root.ReplaceChildren(children...)
}

// relayout 重新定位全部浮层（viewport/anchor 变化时调用）。
func (h *Host) relayout() {
	vp := geom.ZeroRect
	if h.opts.Viewport != nil {
		vp = h.opts.Viewport()
	}
	h.root.SetFixedSizeSilent(vp.W(), vp.H())
	for _, e := range h.Entries() {
		anchor := e.Anchor.Resolve()
		// 高度 0 = 高度自适应：按内容根的自然高度定位（antd 对话框形态——
		// 高度随内容；固定 220 会截断多内容）。宽度仍用 Entry.Size。
		// content 若还没走过布局（Show 当帧），先按视口宽松约束测一次。
		size := e.Size
		if size.H <= 0 && e.content != nil {
			if e.content.Size().H <= 0 {
				e.content.Layout(scene.LooseConstraints(geom.Sz(e.Size.W, vp.H())))
			}
			if e.content.Size().H > 0 {
				size.H = e.content.Size().H
			}
		}
		// 宽度 0 = 宽度自适应（Message 按文本宽）：无锚点贴边定位需要真实
		// 宽才能算居中/贴右，否则按 0 宽算出的居中位置偏左半宽。
		if size.W <= 0 && e.content != nil {
			if e.content.Size().W <= 0 {
				e.content.Layout(scene.LooseConstraints(geom.Sz(vp.W(), vp.H())))
			}
			if e.content.Size().W > 0 {
				size.W = e.content.Size().W
			}
		}
		var p Placed
		if e.NoAdjust {
			p = Placed{Rect: Place(e.Placement, anchor, size, e.Offset), Placement: e.Placement}
		} else {
			p = Resolve(e.Placement, anchor, size, e.Offset, vp)
		}
		// AnchorNone 是"视口相对"定位：Placement 指贴视口哪条边（Message 的
		// Top=顶部居中、Notification 的 TopEnd=右上、Drawer 的 RightStart=右侧
		// 通栏、Modal 的 Center=正中）。此前方位靠"零矩形锚点"算，负坐标再被
		// Resolve 挤压到左上角（实测消息/通知/抽屉贴左上角）。改为直接按视口
		// 矩形定位（带默认边距），仍走 flip/shift 兜底。
		if e.Anchor.Kind == AnchorNone && !vp.IsEmpty() {
			p = placeViewport(e.Placement, vp, size, e.Offset)
		}
		if p.Flipped {
			h.stats.Flips++
		}
		if p.Shifted {
			h.stats.Shifts++
		}
		oldPlaced := e.placed
		e.placed = p
		e.anchorRect, e.anchorSynced = anchor, true
		if e.mask != nil {
			want := geom.Sz(vp.W(), vp.H())
			if e.mask.Size() != want {
				e.mask.SetFixedSizePaint(want.W, want.H)
				e.mask.SetStackPositionPaintFresh(geom.Pt(0, 0))
				e.mask.Layout(scene.TightConstraints(want))
			} else if !e.mask.LaidOut() || e.mask.NeedsLayout() {
				e.mask.Layout(scene.TightConstraints(want))
			}
		}
		// 浮层由定位决定位置、由内容决定尺寸，不能按 Stack 默认的紧约束拉满。
		if !e.content.KeepSize() {
			e.content.SetPositionKeepSize(true)
		}
		// 只有位置/尺寸或内容本身需要布局时才重排：无关的页面布局变化
		// （局部 Slot 重建等）不得触发全部浮层重排/整屏伤害。
		moved := !e.positioned || p.Rect.Min != oldPlaced.Rect.Min
		resized := p.Rect.W() != oldPlaced.Rect.W() || p.Rect.H() != oldPlaced.Rect.H()
		if moved {
			// SetStackPositionPaint **同步**写 offset（含 parent.ContentOrigin），
			// 定位当帧坐标即刻正确且不冒泡布局脏（弹层只脏覆盖区域）。
			e.content.SetStackPositionPaintFresh(p.Rect.Min)
			e.positioned = true
		}
		if moved || resized || !e.content.LaidOut() || e.content.NeedsLayout() {
			// content 子树的 positioned 节点（modal 关闭钮等 Stack 内绝对
			// 定位）offset 仍依赖一次布局折算：强制重排整子树让折算与新原点一致。
			e.content.Relayout(scene.LooseConstraints(geom.Sz(size.W, size.H)))
		}
	}
}

// Relayout 供宿主在 resize/滚动后调用：只记录实际变化节点的旧/新伤害
// （未变化的遮罩/内容不纳入，局部布局变化不得整屏重绘）。
func (h *Host) Relayout() {
	ents := h.Entries()
	oldMask := make([]geom.Rect, len(ents))
	oldContent := make([]geom.Rect, len(ents))
	for i, e := range ents {
		oldMask[i] = nodeDamageRect(e.mask)
		oldContent[i] = nodeDamageRect(e.content)
	}
	h.relayout()
	var d geom.Rect
	for i, e := range ents {
		if nm := nodeDamageRect(e.mask); nm != oldMask[i] {
			d = d.Union(oldMask[i]).Union(nm)
		}
		if nc := nodeDamageRect(e.content); nc != oldContent[i] {
			d = d.Union(oldContent[i]).Union(nc)
		}
	}
	h.recordDamage(d)
	h.changed()
}

// RetargetAnchors 把锚定在 old（或其子树内节点）上的浮层改锚到 new 子树
// 的对应节点：根节点直接映射；子树内节点按稳定 Key 在新子树中查找。
// 控件/槽位重建会用新节点替换旧子树，浮层借此在重建后继续跟随锚点
// （rc-trigger 的 trigger 跟随语义）；返回改锚的浮层数，位置在下一帧
// SyncAnchors 中按新锚点重算。
func (h *Host) RetargetAnchors(old, new *scene.Node) int {
	if old == nil || new == nil || old == new {
		return 0
	}
	var index map[string]*scene.Node
	n := 0
	for _, e := range h.Entries() {
		if e.Anchor.Kind != AnchorNode {
			continue
		}
		cur := e.Anchor.Node
		if cur == nil {
			continue
		}
		if cur == old {
			e.Anchor.Node = new
			e.anchorSynced = false
			n++
			continue
		}
		if !nodeWithin(cur, old) {
			continue
		}
		key := cur.Key()
		if key == "" {
			continue
		}
		if index == nil {
			index = map[string]*scene.Node{}
			new.Walk(func(x *scene.Node) bool {
				if k := x.Key(); k != "" {
					if _, dup := index[k]; !dup {
						index[k] = x
					}
				}
				return true
			})
		}
		if repl := index[key]; repl != nil {
			e.Anchor.Node = repl
			e.anchorSynced = false
			n++
		}
	}
	return n
}

// nodeWithin 报告 n 是否为 anc 自身或其子树内节点。
func nodeWithin(n, anc *scene.Node) bool {
	for x := n; x != nil; x = x.Parent() {
		if x == anc {
			return true
		}
	}
	return false
}

// SyncAnchors 在帧内（布局之后）把锚在场景节点上的浮层重新对齐到锚点
// 当前根坐标。纯滚动/blit 不产生布局脏，浮层若不在此同步会停在旧位置
// （真窗实测：滚动页面时下拉菜单不跟随触发框）。锚点矩形未变的条目
// 零开销早退，本方法自身不请求帧（重定位产生的伤害由所在帧消化）。
func (h *Host) SyncAnchors() int {
	if len(h.order) == 0 {
		return 0
	}
	vp := geom.ZeroRect
	if h.opts.Viewport != nil {
		vp = h.opts.Viewport()
	}
	moved := 0
	for _, e := range h.Entries() {
		if e.Anchor.Kind != AnchorNode || e.content == nil {
			continue
		}
		rect := e.Anchor.Resolve()
		if e.anchorSynced && rect == e.anchorRect {
			continue
		}
		e.anchorRect, e.anchorSynced = rect, true
		size := e.Size
		if size.H <= 0 && e.content.Size().H > 0 {
			size.H = e.content.Size().H
		}
		if size.W <= 0 && e.content.Size().W > 0 {
			size.W = e.content.Size().W
		}
		var p Placed
		if e.NoAdjust {
			p = Placed{Rect: Place(e.Placement, rect, size, e.Offset), Placement: e.Placement}
		} else {
			p = Resolve(e.Placement, rect, size, e.Offset, vp)
		}
		if p.Flipped {
			h.stats.Flips++
		}
		if p.Shifted {
			h.stats.Shifts++
		}
		e.placed = p
		e.content.SetStackPositionPaintFresh(p.Rect.Min)
		moved++
	}
	return moved
}

// Tick 推进时间（Timeout / AnchorGone 策略）。
//
// 单一入口而不是每个 Toast 自己开定时器：定时器要额外线程与取消逻辑，
// 而调度器本来就每帧推进时间（与长按识别器同样的理由）。
//
// AnchorGone 也走这里而不是监听节点销毁：scene.Node 没有"析构回调"，
// 挂在上面的监听在节点被摘下的那一刻没人调，浮层就悬空留在原地。
func (h *Host) Tick(now time.Time) int {
	n := 0
	for _, e := range h.Entries() {
		if e.Dismiss.Has(DismissAnchorGone) && h.anchorGone(e) {
			h.stats.AnchorGone++
			h.stats.Dismissed++
			h.closeEntry(e)
			n++
			continue
		}
		if !e.Dismiss.Has(DismissTimeout) || e.Duration <= 0 || e.paused {
			continue
		}
		if now.Sub(e.shownAt) >= e.Duration {
			h.stats.Timeouts++
			h.stats.Dismissed++
			h.closeEntry(e)
			n++
		}
	}
	return n
}

// NextTimeout 返回最近一条待超时浮层的剩余时长（无挂起超时返回 -1）。
//
// 帧泵是"按需装填"的（C14）：静止窗不持续出帧，而 DismissTimeout 只在
// Tick 里判定——没有这一句，空闲窗里的 Message 到点也不会消失。容器据此
// 在到期时刻申请一帧（与插入符闪烁同款"到期帧"机制）。
func (h *Host) NextTimeout(now time.Time) time.Duration {
	best := time.Duration(-1)
	for _, e := range h.Entries() {
		if !e.Dismiss.Has(DismissTimeout) || e.Duration <= 0 || e.paused {
			continue
		}
		remain := e.Duration - now.Sub(e.shownAt)
		if remain < 0 {
			remain = 0
		}
		if best < 0 || remain < best {
			best = remain
		}
	}
	return best
}

// anchorGone 判定锚点是否已不可用。
// 只对 AnchorNode 有意义（固定矩形/点不会自己消失）。判据是"整条祖先链可见"：
// 行被移出列表时组件会 SetVisible(false)，这条链就断了。
// 已知边界：节点被原地摘下但未置不可见时察觉不到——那种情况下浮层会留在
// 旧位置，所以移除锚点前必须先隐藏它（widget 卸载路径统一这么做）。
func (h *Host) anchorGone(e *Entry) bool {
	if e.Anchor.Kind != AnchorNode {
		return false
	}
	if e.Anchor.Node == nil {
		return true
	}
	return !e.Anchor.Node.LiveNode().VisibleInTree()
}

// SetPaused 设置某个浮层的计时暂停（hover 暂停 Toast）。
func (h *Host) SetPaused(id Handle, paused bool) {
	if e, ok := h.entries[id]; ok {
		e.paused = paused
		if !paused {
			// 恢复时从当前时刻重新计时：否则 hover 结束立刻消失。
			e.shownAt = h.opts.Now()
		}
	}
}

// HitEntry 返回命中点所在的浮层（不含遮罩），无命中返回 0。
//
// 用于 OutsideClick 判定：引擎统一算，组件不自己监听全局点击。
func (h *Host) HitEntry(p geom.Point) Handle {
	es := h.Entries()
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		if e.placed.Rect.Contains(p) {
			return e.id
		}
	}
	return 0
}

// ViewportRect 返回当前可用区域（根空间）；未配置视口时返回零矩形。
// 浮层组件（Drawer 等通栏形态）据此定自己的通栏尺寸。
func (h *Host) ViewportRect() geom.Rect {
	if h.opts.Viewport == nil {
		return geom.Rect{}
	}
	return h.opts.Viewport()
}

// HitContent 返回命中点所在浮层的**内容根节点**（事件只分发给该子树，
// 不透传下层内容树），无命中返回 nil。
//
// 容器据此把 PointerEvent 路由进浮层：命中浮层 ≠ 吞掉事件——浮层内的
// 可点项（autocomplete 建议、select 选项等）必须收到点击。
func (h *Host) HitContent(p geom.Point) *scene.Node {
	es := h.Entries()
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		if e.placed.Rect.Contains(p) {
			return e.content
		}
	}
	return nil
}

// HandlePointer 处理指针事件，返回是否应继续发给下层。
//
// 语义：
//   - 命中某个浮层 → 只发给它（返回 false，调用方不要再往内容树分发）；
//   - 命中模态遮罩 → 吞掉（返回 false，不穿透、不关闭下层浮层）；
//   - 未命中且存在 OutsideClick 浮层 → 关闭全部可关闭浮层后**穿透**
//     （返回 true；web/antd 语义：同一次点击既收起浮层，也照常作用于
//     被点元素——点另一个日期框触发框应立即关闭上一个并打开新的）。
func (h *Host) HandlePointer(ev *input.PointerEvent, root geom.Point) bool {
	if ev == nil || len(h.order) == 0 {
		return true
	}
	if ev.Kind != input.PointerDown {
		// 非按下事件不参与关闭判定（否则拖动经过浮层外就会关掉）。
		return h.HitEntry(root) == 0
	}
	hit := h.HitEntry(root)
	if hit != 0 {
		// 命中浮层：点击不透传到下层（浮层是"最上面的一层纸"）。
		return false
	}
	// 未命中任何浮层：从最上层向下处理。
	// - Modal 有遮罩：吞掉点击（不穿透）；若声明 DismissOutsideClick
	//   （maskClosable）则点击遮罩关闭该条目。
	// - Modal 无遮罩（NoMask）：点击穿透下层，且不关闭条目。
	// - 非 Modal：OutsideClick 关闭（保持锚点例外），点击继续下传内容树。
	es := h.Entries()
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		if e.Modal {
			if e.NoMask {
				return true
			}
			if e.Dismiss.Has(DismissOutsideClick) {
				h.stats.Outside++
				h.stats.Dismissed++
				h.closeEntry(e)
			}
			return false
		}
		if e.Dismiss.Has(DismissOutsideClick) {
			if e.Dismiss.Has(DismissOutsideKeepAnchor) &&
				e.Anchor.Resolve().Contains(root) {
				// 锚点（触发区）不属于"浮层外部"：不关闭、不吞事件，
				// 由锚点控件自己的 Pointer 处理开合（antd combobox 点击
				// 输入框保持展开；Select 触发框点击走自身 toggle）。
				continue
			}
			h.stats.Outside++
			h.stats.Dismissed++
			h.closeEntry(e)
		}
	}
	return true
}

// HandleKey 处理键盘事件（Esc），返回是否消费。
func (h *Host) HandleKey(ev *input.KeyEvent) bool {
	if ev == nil || ev.Kind == input.KeyUp || len(h.order) == 0 {
		return false
	}
	if ev.Code != input.CodeEscape {
		return false
	}
	es := h.Entries()
	for i := len(es) - 1; i >= 0; i-- {
		if es[i].Dismiss.Has(DismissEsc) {
			h.stats.Escapes++
			h.stats.Dismissed++
			h.closeEntry(es[i])
			return true
		}
	}
	return false
}

// focusRoot 构造浮层的焦点域根节点。
func focusRoot(e *Entry) *input.FocusNode {
	n := input.NewFocusNode(false)
	n.Tag = e.TagOr("overlay")
	return n
}
