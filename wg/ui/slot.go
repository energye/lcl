package ui

import (
	"reflect"
	"sync/atomic"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

// SlotRuntime 由宿主（容器）向槽位运行时注入的原始能力回调。
//
// 与 BuildContext 上的同名字段不同：这里的回调是**未按槽位作用域包装**
// 的宿主入口，槽位上下文每次构建都以它重设包装，避免嵌套 Slot 把作用域
// 键层层套在父槽位上。
type SlotRuntime struct {
	Dirty          func(*Slot)
	AfterLayout    func(owner any, fn func())
	Ticker         func(owner any, fn func(time.Duration))
	SetAnimating   func(id any, on bool)
	ReportIMECaret func(owner any, n *scene.Node, local geom.Rect)
	ReportCaret    func(owner any, n *scene.Node)
}

// slotScopeKey 是宿主资源表的槽位作用域键：slot+owner 组合保证不同 Slot
// 上同一组件指针的登记互相独立（重建/卸载可精确回收）。
type slotScopeKey struct {
	slot  *Slot
	owner any
}

// Slot 是组件槽位运行时记录（与 scene.KindSlot 节点一一对应）。
//
// 生命周期：父组件构建时由 BuildContext.Build(w) 取得/创建；状态变化
// （Base.MarkDirty/SetState）只标记所属 Slot 脏并排队，帧首只重建脏
// Slot 的内容，父/根组件不重建；被移除的 Slot 连同其资源域一起释放。
type Slot struct {
	node   *scene.Node
	child  *scene.Node
	widget Widget
	// buildFn 非 nil 时以槽位作用域上下文构建内容（浮层/闭包内容 Slot）。
	buildFn func(ctx *BuildContext) *scene.Node
	key     Key
	pos     int
	parent  *Slot
	depth   int
	tpl     *BuildContext
	rt      *SlotRuntime

	alive atomic.Bool
	dirty atomic.Bool

	builds int

	// 子 Slot 复用表（跨重建稳定）
	children   []*Slot
	childByKey map[Key]*Slot
	posSlots   map[int]*Slot

	// 本次构建中的子收集状态
	building bool
	buildPos int
	seen     map[*Slot]bool
	curByKey map[Key]*Slot
	curByPos map[int]*Slot
	curOrder []*Slot

	// 本 Slot 自身构建登记的作用域资源（owner → 清理回调）
	hooks   map[any]func()
	tickers map[any]func()
	anim    map[any]func()
	ime     map[any]func()
	caret   map[any]func()

	// decorators 是内容后置装饰（父级包装器/作用域命中标签等）：每次
	// 内容重建后运行，并自动下传到子槽位，保证子槽位局部重建后仍生效。
	decorators []slotDecorator
}

// slotDecorator 是一条按 key 去重的槽位内容后置装饰。
type slotDecorator struct {
	key string
	fn  func(*scene.Node)
}

// NewRootSlot 创建根组件槽位并完成首次构建（容器挂载声明式根组件用）。
func NewRootSlot(w Widget, tpl *BuildContext) *Slot {
	s := &Slot{
		node:   scene.Slot(nil),
		widget: w,
		tpl:    cloneSlotTemplate(tpl),
		rt:     tpl.SlotRuntime,
	}
	s.alive.Store(true)
	s.rebuildContent()
	return s
}

// WidgetFunc 把构建闭包适配成独立 Widget（浮层宿主包装旧 Build 闭包用）。
type WidgetFunc func(ctx *BuildContext) *scene.Node

func (f WidgetFunc) Build(ctx *BuildContext) *scene.Node { return f(ctx) }

// NewSlotFromTemplate 用宿主模板创建独立槽位（浮层内容 Slot 化）。
func NewSlotFromTemplate(tpl *BuildContext, build func() *scene.Node) *Slot {
	if build == nil {
		return nil
	}
	return NewSlotBuild(tpl, func(*BuildContext) *scene.Node { return build() })
}

// NewSlotBuild 用宿主模板创建独立槽位，内容构建收到槽位作用域上下文
// （浮层内子组件 ctx.Build 只登记浮层自身 Slot）。
func NewSlotBuild(tpl *BuildContext, build func(ctx *BuildContext) *scene.Node) *Slot {
	if build == nil {
		return nil
	}
	if tpl == nil {
		tpl = &BuildContext{}
	}
	s := &Slot{
		node:    scene.Slot(nil),
		buildFn: build,
		tpl:     cloneSlotTemplate(tpl),
		rt:      tpl.SlotRuntime,
	}
	s.alive.Store(true)
	s.rebuildContent()
	return s
}

// NewSlot 创建独立槽位（浮层内容等宿主），使用当前构建上下文模板构建。
func (ctx *BuildContext) NewSlot(w Widget) *Slot {
	if ctx == nil || w == nil {
		return nil
	}
	s := &Slot{
		node:   scene.Slot(nil),
		widget: w,
		tpl:    cloneSlotTemplate(ctx),
		rt:     ctx.SlotRuntime,
	}
	s.alive.Store(true)
	s.rebuildContent()
	return s
}

// Node 返回槽位对应的场景透明节点（稳定身份，内容重建不替换它）。
func (s *Slot) Node() *scene.Node {
	if s == nil {
		return nil
	}
	return s.node
}

// Child 返回当前内容根节点。
func (s *Slot) Child() *scene.Node {
	if s == nil {
		return nil
	}
	return s.child
}

// Widget 返回槽位关联的组件实例。
func (s *Slot) Widget() Widget {
	if s == nil {
		return nil
	}
	return s.widget
}

// Builds 返回该槽位内容重建次数（诊断用）。
func (s *Slot) Builds() int {
	if s == nil {
		return 0
	}
	return s.builds
}

// Depth 返回槽位深度（根为 0；同帧脏槽按深度由浅到深处理）。
func (s *Slot) Depth() int {
	if s == nil {
		return 0
	}
	return s.depth
}

// Alive 报告槽位仍挂载/有效。
func (s *Slot) Alive() bool { return s != nil && s.alive.Load() }

// Dirty 报告槽位已标脏待重建。
func (s *Slot) Dirty() bool { return s != nil && s.dirty.Load() }

// MarkDirty 标记槽位脏并请求帧（组件状态变化的最小入口）。
func (s *Slot) MarkDirty() { s.markDirty() }

// OverlayCtx 取浮层 BuildCtx 回调传入的槽位作用域上下文；宿主未注入
// 槽位（独立 overlay 单测）时退回调用方捕获的页面上下文。
func OverlayCtx(c any, fallback *BuildContext) *BuildContext {
	if ctx, ok := c.(*BuildContext); ok && ctx != nil {
		if fallback == nil || fallback.Inherited == nil {
			return ctx
		}
		// 浮层面板槽位模板来自容器级模板，会丢调用点组件链上的 Inherited
		// （Form.Provider / 表单上下文等）。按 React Portal 语义：浮层内容
		// 保留调用点上下文，fallback 未命中再回到槽位自身（容器全局）链。
		slotInherited := ctx.Inherited
		outer := fallback.Inherited
		cp := *ctx
		cp.Inherited = func(k any) any {
			if v := outer(k); v != nil {
				return v
			}
			if slotInherited != nil {
				return slotInherited(k)
			}
			return nil
		}
		return &cp
	}
	return fallback
}

// RefreshSlot 标记当前构建所属槽位脏并请求帧：组件在事件回调里改完状态
// 后调用它，只重建当前 Slot（浮层内即浮层 Slot，页面内即组件 Slot），
// 不触发根组件/父组件重建。无槽位宿主（独立单测）退回请求帧。
func (ctx *BuildContext) RefreshSlot() {
	if ctx == nil {
		return
	}
	if ctx.slot != nil && ctx.slot.Alive() {
		ctx.slot.markDirty()
		return
	}
	if ctx.RequestFrame != nil {
		ctx.RequestFrame()
	}
}

// InSlot 报告当前构建上下文是否绑定在活跃槽位上（浮层/组件槽位重建路径）。
func (ctx *BuildContext) InSlot() bool {
	return ctx != nil && ctx.slot != nil && ctx.slot.Alive()
}

// Decorate 为当前槽位注册内容后置装饰（key 去重）：每次本槽位内容重建后
// 运行，并自动下传到子槽位（子槽位局部重建后装饰仍生效）。
func (ctx *BuildContext) Decorate(key string, fn func(*scene.Node)) {
	if ctx == nil || fn == nil || ctx.slot == nil {
		return
	}
	ctx.slot.addDecorator(key, fn)
}

func (s *Slot) addDecorator(key string, fn func(*scene.Node)) {
	if s == nil || !s.alive.Load() || fn == nil {
		return
	}
	for _, d := range s.decorators {
		if key != "" && d.key == key {
			return
		}
	}
	s.decorators = append(s.decorators, slotDecorator{key: key, fn: fn})
	if s.child != nil {
		fn(s.child)
	}
	for _, c := range s.children {
		c.addDecorator(key, fn)
	}
}

func (s *Slot) inheritDecorators(parent *Slot) {
	if s == nil || parent == nil {
		return
	}
	for _, d := range parent.decorators {
		s.addDecorator(d.key, d.fn)
	}
}

func (s *Slot) applyDecorators() {
	if s == nil || s.child == nil {
		return
	}
	for _, d := range s.decorators {
		d.fn(s.child)
	}
}

// RebuildSlotNow 立即重建当前构建所属槽位内容（同步；浮层需要新尺寸
// 同步落位时用，如面板展开列数变化）。无槽位宿主返回 false。
func (ctx *BuildContext) RebuildSlotNow() bool {
	if ctx == nil || ctx.slot == nil || !ctx.slot.Alive() {
		return false
	}
	return ctx.slot.RebuildNow()
}

// MarkDirtyOnly 只置脏位（不通知宿主；容器回收/强制全树重建时用）。
func (s *Slot) MarkDirtyOnly() {
	if s != nil && s.alive.Load() {
		s.dirty.Store(true)
	}
}

// Visit 前序遍历本槽位子树（含自身）。
func (s *Slot) Visit(fn func(*Slot)) {
	if s == nil || fn == nil {
		return
	}
	fn(s)
	for _, c := range s.children {
		c.Visit(fn)
	}
}

// MarkDirtyTree 递归标记整棵槽位子树脏（主题/DPI/视口等全局语义变更）。
func (s *Slot) MarkDirtyTree() {
	if s == nil || !s.alive.Load() {
		return
	}
	s.markDirty()
	for _, c := range s.children {
		c.MarkDirtyTree()
	}
}

// markDirtyTreeOnly 递归置脏位但不通知宿主（避免逐个入队重复重建）。
func (s *Slot) markDirtyTreeOnly() {
	if s == nil || !s.alive.Load() {
		return
	}
	s.dirty.Store(true)
	for _, c := range s.children {
		c.markDirtyTreeOnly()
	}
}

// RebuildTreeNow 立即重建本槽位及其全部子槽位（主题等全局语义变化：
// 子槽位可能复用同值 widget，但依赖实时主题，必须逐个重建）。
func (s *Slot) RebuildTreeNow() bool {
	if s == nil || !s.alive.Load() {
		return false
	}
	for _, c := range s.children {
		c.markDirtyTreeOnly()
	}
	return s.RebuildNow()
}

// ConsumeDirty 取走并清除脏标记（帧首脏队列用）。
func (s *Slot) ConsumeDirty() bool {
	if s == nil || !s.alive.Load() {
		return false
	}
	return s.dirty.Swap(false)
}

// RebuildNow 立即重建槽位内容（浮层 Refresh/主题跟随或帧首脏队列用）。
func (s *Slot) RebuildNow() bool {
	if s == nil || !s.alive.Load() {
		return false
	}
	s.dirty.Store(false)
	s.rebuildContent()
	return true
}

// RefreshTemplate 刷新槽位构建上下文模板（容器全局语义变化：主题/DPI/
// 视口/动效偏好；根槽位重建前由宿主调用）。
func (s *Slot) RefreshTemplate(tpl *BuildContext) {
	if s == nil || tpl == nil {
		return
	}
	s.tpl = cloneSlotTemplate(tpl)
	s.rt = tpl.SlotRuntime
}

func (s *Slot) registerWidget() {
	if s == nil || s.widget == nil {
		return
	}
	if a, ok := s.widget.(interface{ attachSlot(*Slot) }); ok {
		a.attachSlot(s)
	}
}

func (s *Slot) unregisterWidget() {
	if s == nil || s.widget == nil {
		return
	}
	if a, ok := s.widget.(interface{ detachSlot(*Slot) }); ok {
		a.detachSlot(s)
	}
}

// Dispose 释放槽位及其子槽位的作用域资源并摘除旧内容 handler（浮层关闭/
// 整体替换旧根时调用；场景节点树由调用方负责摘除）。
func (s *Slot) Dispose() {
	if s == nil || !s.alive.Swap(false) {
		return
	}
	s.unregisterWidget()
	s.resetResources()
	s.disposeChildren()
	if s.child != nil && s.tpl != nil && s.tpl.Input != nil {
		s.tpl.Input.ForgetTree(s.child)
	}
	s.dirty.Store(false)
}

func (s *Slot) markDirty() {
	if s == nil || !s.alive.Load() {
		return
	}
	s.dirty.Store(true)
	if s.rt != nil && s.rt.Dirty != nil {
		s.rt.Dirty(s)
		return
	}
	if s.tpl != nil && s.tpl.RequestFrame != nil {
		s.tpl.RequestFrame()
	}
}

func cloneSlotTemplate(ctx *BuildContext) *BuildContext {
	if ctx == nil {
		return &BuildContext{}
	}
	cp := *ctx
	cp.slot = nil
	if rt := ctx.SlotRuntime; rt != nil {
		// 还原为宿主原始回调（剥离父槽位包装）。
		cp.AfterLayout = nil
		cp.Ticker = nil
		cp.SetAnimating = nil
		cp.ReportIMECaret = nil
		cp.ReportCaret = nil
		cp.InvalidateRoot = nil
		if rt.AfterLayout != nil {
			cp.AfterLayout = rt.AfterLayout
		}
		if rt.Ticker != nil {
			cp.Ticker = rt.Ticker
		}
		if rt.SetAnimating != nil {
			cp.SetAnimating = rt.SetAnimating
		}
		if rt.ReportIMECaret != nil {
			cp.ReportIMECaret = rt.ReportIMECaret
		}
		if rt.ReportCaret != nil {
			cp.ReportCaret = rt.ReportCaret
		}
	}
	return &cp
}

// makeContext 生成当前 Slot 的构建上下文：所有状态/资源通道都绑定到本槽位。
func (s *Slot) makeContext() *BuildContext {
	base := cloneSlotTemplate(s.tpl)
	base.slot = s
	base.SlotRuntime = s.rt
	base.InvalidateRoot = s.markDirty
	if s.rt != nil {
		base.AfterLayout = func(owner any, fn func()) { s.bindAfterLayout(owner, fn) }
		base.Ticker = func(owner any, fn func(time.Duration)) { s.bindTicker(owner, fn) }
		base.SetAnimating = func(id any, on bool) { s.bindAnimating(id, on) }
		base.ReportIMECaret = func(owner any, n *scene.Node, local geom.Rect) {
			s.bindIMECaret(owner, n, local)
		}
		base.ReportCaret = func(owner any, n *scene.Node) { s.bindCaret(owner, n) }
	}
	return base
}

func (s *Slot) rebuildContent() *scene.Node {
	if s == nil || !s.alive.Load() {
		return nil
	}
	s.resetResources()
	old := s.child
	s.beginChildrenBuild()
	ctx := s.makeContext()
	var node *scene.Node
	if s.buildFn != nil {
		node = s.buildFn(ctx)
	} else if s.widget != nil {
		node = s.widget.Build(ctx)
		if a, ok := s.widget.(interface{ Attach(func()) }); ok {
			a.Attach(s.markDirty)
		}
		s.registerWidget()
	}
	if node != nil {
		s.node.InheritSlotContentProps(node)
	}
	s.finishChildrenBuild()
	if old != node {
		s.node.ReplaceChild(old, node)
		s.child = node
		if old != nil {
			if ctx.Overlay != nil && node != nil {
				ctx.Overlay.RetargetAnchors(old, node)
			}
			// 旧内容根已被新内容接管/搬移（如 Affix 固定层 wrap 接管子槽位
			// 节点）时仍存活在树上，不得清理其 handler（活节点点击会静默
			// 丢失）；真正被替换卸载（父已为空）才清理登记。
			if ctx.Input != nil && old.Parent() == nil {
				ctx.Input.ForgetTree(old)
			}
		}
	}
	s.applyDecorators()
	s.builds++
	if r, ok := s.widget.(interface{ Rebuild() }); ok {
		r.Rebuild()
	}
	return node
}

// ── 子槽位构建与复用 ───────────────────────────────────────────────

func widgetKey(w Widget) Key {
	if k, ok := w.(interface{ Key() Key }); ok {
		return k.Key()
	}
	return ""
}

func sameWidget(a, b Widget) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta := reflect.TypeOf(a)
	if ta != reflect.TypeOf(b) || !ta.Comparable() {
		return false
	}
	// 含 interface 字段的可比较类型仍可能因动态值不可比较而 panic
	//（如 Padding{Child: Row}）：以动态值递归可比较性为准。
	if !reflect.ValueOf(a).Comparable() || !reflect.ValueOf(b).Comparable() {
		return false
	}
	return a == b
}

func (s *Slot) beginChildrenBuild() {
	s.building = true
	s.buildPos = 0
	s.seen = make(map[*Slot]bool, len(s.children)+4)
	s.curByKey = make(map[Key]*Slot, len(s.children)+4)
	s.curByPos = make(map[int]*Slot, len(s.children)+4)
	s.curOrder = s.curOrder[:0]
}

func (s *Slot) finishChildrenBuild() {
	for _, old := range s.children {
		if !s.seen[old] {
			old.alive.Store(false)
			old.unregisterWidget()
			old.resetResources()
			old.disposeChildren()
			old.dirty.Store(false)
		}
	}
	s.childByKey = s.curByKey
	s.posSlots = s.curByPos
	s.children = append(s.children[:0], s.curOrder...)
	s.curOrder = nil
	s.curByKey = nil
	s.curByPos = nil
	s.seen = nil
	s.building = false
}

func (s *Slot) disposeChildren() {
	for _, c := range s.children {
		c.Dispose()
	}
	s.children = nil
	s.childByKey = nil
	s.posSlots = nil
}

// Build 为子组件取得/创建 Slot 并返回 Slot 节点（父级装饰与布局挂在其上）。
func (ctx *BuildContext) Build(w Widget) *scene.Node {
	if ctx == nil || w == nil {
		return nil
	}
	if ctx.slot != nil {
		if !ctx.slot.building {
			// 非槽位构建期（旧浮层 Build 闭包/事件回调里用页面上下文建树）：
			// 退回直接构建，避免污染父槽位子表（T4 迁移浮层内容 Slot 后消失）。
			return w.Build(ctx)
		}
		return ctx.slot.buildChild(ctx, w)
	}
	// 独立单测/无槽位宿主：退回原始建树（保持旧调用方的节点形态）。
	return w.Build(ctx)
}

func (s *Slot) buildChild(parentCtx *BuildContext, w Widget) *scene.Node {
	if s == nil || !s.alive.Load() || w == nil {
		return nil
	}
	pos := s.buildPos
	s.buildPos++
	key := widgetKey(w)

	var found *Slot
	if key != "" && s.childByKey != nil {
		if c := s.childByKey[key]; c != nil && !s.seen[c] {
			found = c
		}
	}
	if found == nil && key == "" && s.posSlots != nil {
		if c := s.posSlots[pos]; c != nil && c.key == "" && !s.seen[c] {
			found = c
		}
	}
	if found != nil {
		found.parent = s
		found.key = key
		found.pos = pos
		found.depth = s.depth + 1
		found.tpl = cloneSlotTemplate(parentCtx)
		found.rt = s.rt
		found.seenInBuild(s, pos, key)
		found.inheritDecorators(s)
		rebuild := !sameWidget(found.widget, w)
		if !rebuild {
			if found.Dirty() {
				rebuild = true
			} else if d, ok := w.(interface{ Dirty() bool }); ok && d.Dirty() {
				rebuild = true
			}
		}
		if rebuild {
			if !sameWidget(found.widget, w) {
				found.unregisterWidget()
				// 换了组件实例：旧父级装饰属于旧组件角色，清掉再由本轮父级
				// Build 重新装饰（否则旧 flex/盒覆盖/命中标签残留到新组件）。
				found.node.ResetSlotDecorations()
			}
			found.widget = w
			found.dirty.Store(false)
			found.rebuildContent()
			if found.child == nil {
				// 组件本次构建产出 nil：视作移除。
				found.detachFrom(s, pos, key)
				found.Dispose()
				return nil
			}
		}
		return found.node
	}
	child := &Slot{
		node:   scene.Slot(nil),
		widget: w,
		key:    key,
		pos:    pos,
		parent: s,
		depth:  s.depth + 1,
		tpl:    cloneSlotTemplate(parentCtx),
		rt:     s.rt,
	}
	child.alive.Store(true)
	child.inheritDecorators(s)
	child.rebuildContent()
	if child.child == nil {
		child.alive.Store(false)
		child.resetResources()
		return nil
	}
	child.seenInBuild(s, pos, key)
	return child.node
}

func (c *Slot) seenInBuild(parent *Slot, pos int, key Key) {
	parent.seen[c] = true
	parent.curOrder = append(parent.curOrder, c)
	parent.curByPos[pos] = c
	if key != "" {
		parent.curByKey[key] = c
	}
}

func (c *Slot) detachFrom(parent *Slot, pos int, key Key) {
	if parent == nil {
		return
	}
	delete(parent.seen, c)
	if parent.curByPos[pos] == c {
		delete(parent.curByPos, pos)
	}
	if key != "" && parent.curByKey[key] == c {
		delete(parent.curByKey, key)
	}
	out := parent.curOrder[:0]
	for _, x := range parent.curOrder {
		if x != c {
			out = append(out, x)
		}
	}
	parent.curOrder = out
}

// ── 作用域资源绑定与回收 ───────────────────────────────────────────

func (s *Slot) bindAfterLayout(owner any, fn func()) {
	if owner == nil {
		return
	}
	if !s.alive.Load() {
		return
	}
	rt := s.rt
	if rt == nil || rt.AfterLayout == nil {
		return
	}
	key := slotScopeKey{slot: s, owner: owner}
	if fn == nil {
		rt.AfterLayout(key, nil)
		delete(s.hooks, owner)
		return
	}
	rt.AfterLayout(key, fn)
	if s.hooks == nil {
		s.hooks = map[any]func(){}
	}
	s.hooks[owner] = func() { rt.AfterLayout(key, nil) }
}

func (s *Slot) bindTicker(owner any, fn func(time.Duration)) {
	if owner == nil {
		return
	}
	if !s.alive.Load() {
		return
	}
	rt := s.rt
	if rt == nil || rt.Ticker == nil {
		return
	}
	key := slotScopeKey{slot: s, owner: owner}
	if fn == nil {
		rt.Ticker(key, nil)
		delete(s.tickers, owner)
		return
	}
	rt.Ticker(key, fn)
	if s.tickers == nil {
		s.tickers = map[any]func(){}
	}
	s.tickers[owner] = func() { rt.Ticker(key, nil) }
}

func (s *Slot) bindAnimating(id any, on bool) {
	if id == nil {
		return
	}
	if !s.alive.Load() {
		return
	}
	rt := s.rt
	if rt == nil || rt.SetAnimating == nil {
		return
	}
	key := slotScopeKey{slot: s, owner: id}
	if !on {
		rt.SetAnimating(key, false)
		delete(s.anim, id)
		return
	}
	rt.SetAnimating(key, true)
	if s.anim == nil {
		s.anim = map[any]func(){}
	}
	s.anim[id] = func() { rt.SetAnimating(key, false) }
}

func (s *Slot) bindIMECaret(owner any, n *scene.Node, local geom.Rect) {
	if !s.alive.Load() {
		return
	}
	rt := s.rt
	if rt == nil || rt.ReportIMECaret == nil {
		return
	}
	if owner == nil {
		rt.ReportIMECaret(nil, n, local)
		return
	}
	key := slotScopeKey{slot: s, owner: owner}
	rt.ReportIMECaret(key, n, local)
	if n == nil {
		if cl := s.ime[owner]; cl != nil {
			cl()
			delete(s.ime, owner)
		}
		return
	}
	if s.ime == nil {
		s.ime = map[any]func(){}
	}
	s.ime[owner] = func() { rt.ReportIMECaret(key, nil, geom.Rect{}) }
}

func (s *Slot) bindCaret(owner any, n *scene.Node) {
	if !s.alive.Load() {
		return
	}
	rt := s.rt
	if rt == nil || rt.ReportCaret == nil {
		return
	}
	if owner == nil {
		rt.ReportCaret(nil, n)
		return
	}
	key := slotScopeKey{slot: s, owner: owner}
	rt.ReportCaret(key, n)
	if n == nil {
		if cl := s.caret[owner]; cl != nil {
			cl()
			delete(s.caret, owner)
		}
		return
	}
	if s.caret == nil {
		s.caret = map[any]func(){}
	}
	s.caret[owner] = func() { rt.ReportCaret(key, nil) }
}

func (s *Slot) resetResources() {
	for k, cl := range s.hooks {
		cl()
		delete(s.hooks, k)
	}
	for k, cl := range s.tickers {
		cl()
		delete(s.tickers, k)
	}
	for k, cl := range s.anim {
		cl()
		delete(s.anim, k)
	}
	for k, cl := range s.ime {
		cl()
		delete(s.ime, k)
	}
	for k, cl := range s.caret {
		cl()
		delete(s.caret, k)
	}
	s.hooks, s.tickers, s.anim, s.ime, s.caret = nil, nil, nil, nil, nil
}
