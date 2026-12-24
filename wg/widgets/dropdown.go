package widgets

// ── Dropdown（antd 5.29.3 对齐）────────────────────────────────────
//
// antd：<Dropdown menu={...} trigger placement arrow autoAdjustOverflow
//	open onOpenChange disabled destroyOnHidden autoFocus ...>child</Dropdown>
//
// 关键语义（详见 docs/wg-engine/alignment-cards/dropdown.md）：
//   - trigger 集合（默认 hover）：hover 延迟 150ms 开 / 100ms 关（移入
//     浮层取消关闭、移出浮层重启关闭）；click 触发元素 toggle；contextMenu
//     右键以指针点为锚；disabled 禁全部触发；
//   - placement 六向（默认 bottomLeft）+ offset 4/12（箭头占 8）+ 触发器宽
//     min-width 拉伸（contextMenu 不拉伸）+ autoAdjustOverflow；
//   - arrow / pointAtCenter 箭头与面板平移；
//   - open 受控 + onOpenChange(open, source trigger|menu)；
//   - 菜单项：icon 槽 14+8 / 12、extra 右推 16 前距、danger、disabled、
//     divider、group（标题 + 左右 8 缩进）、子菜单右侧弹出（延迟开合/嵌套）；
//   - selectable/multiple/selectedKeys/defaultSelectedKeys/onSelect；
//   - autoFocus + 键盘 ↑↓/Enter/→/←/Esc（焦点归还触发控件）。

import (
	"fmt"
	"strings"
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

// DropdownTrigger 是触发方式（antd trigger 数组元素）。
type DropdownTrigger uint8

const (
	// DropdownHover 悬停（默认）：延迟开/关，浮层内移动保持。
	DropdownHover DropdownTrigger = iota
	// DropdownClick 点击触发元素 toggle。
	DropdownClick
	// DropdownContextMenu 右键以指针点为锚打开。
	DropdownContextMenu
)

// DropdownPlacement 是菜单弹出位置（antd placement 六向）。
// 零值 DropdownBottomLeft 对齐 Dropdown 默认；Dropdown.Button 默认
// bottomRight 在组件里显式指定。
type DropdownPlacement uint8

const (
	// DropdownBottomLeft 锚点下方左对齐（默认）。
	DropdownBottomLeft DropdownPlacement = iota
	DropdownBottom
	DropdownBottomRight
	DropdownTopLeft
	DropdownTop
	DropdownTopRight
)

// DropdownOpenSource 是 onOpenChange 的来源（antd info.source）。
type DropdownOpenSource uint8

const (
	// DropdownSourceTrigger 触发元素 / 外部点击 / Esc。
	DropdownSourceTrigger DropdownOpenSource = iota
	// DropdownSourceMenu 菜单项点击导致的关闭。
	DropdownSourceMenu
)

const (
	dropdownDefaultEnterDelay = 150 * time.Millisecond
	dropdownDefaultLeaveDelay = 100 * time.Millisecond
	dropdownDefaultSubDelay   = 100 * time.Millisecond
	dropdownRowH              = float32(32)
	dropdownMenuPad           = float32(4)
	dropdownItemPadX          = float32(12)
	dropdownArrowW            = float32(16)
	dropdownArrowH            = float32(8)
	dropdownArrowEdge         = float32(12)
	dropdownArrowInset        = float32(20) // 箭头边距 12 + 半宽 8：箭头尖端距面板边
	dropdownGap               = float32(4)
	dropdownArrowGap          = float32(12) // 4 + 半箭头 8
)

// Dropdown 是下拉菜单（触发元素 + BandPopup 浮层菜单）。
type Dropdown struct {
	ui.Base

	// Child 触发元素（Button 等）。
	Child ui.Widget
	// Items 菜单项（复用 MenuItem：Key/Label/Icon/Children/Group + Extra/
	// Disabled/Danger/Divider）。
	Items []*MenuItem
	// OnClick 菜单项点击回调（antd menu.onClick）。
	OnClick func(key string)
	// Trigger 触发方式集合；nil = [hover]；空切片 = 不触发。
	Trigger []DropdownTrigger
	// Placement 弹出位置（默认 bottomLeft）。
	Placement DropdownPlacement
	// Arrow 显示箭头；ArrowPointAtCenter 箭头指向锚点中心（antd
	// arrow={{pointAtCenter:true}}）。
	Arrow              bool
	ArrowPointAtCenter bool
	// AutoAdjustOverflow 溢出自动翻转/挤压（nil = true）。
	AutoAdjustOverflow *bool
	// AutoFocus 打开后聚焦菜单（↑↓/Enter/Esc 键盘可用）。
	AutoFocus bool
	// Disabled 禁用菜单触发（*Button 子控件同步禁用外观）。
	Disabled bool
	// DestroyOnHidden 语义等价：内置菜单无隐藏 DOM 状态，关闭即销毁、
	// 重开按当前状态重建（true/false 无可见差异）。
	DestroyOnHidden bool
	// Open 受控打开状态；nil = 不受控。
	Open *bool
	// OnOpenChange 打开状态变化回调（source 指明触发/Cmd 菜单来源）。
	OnOpenChange func(open bool, source DropdownOpenSource)
	// MouseEnterDelay / MouseLeaveDelay hover 延迟（nil=150/100ms）。
	MouseEnterDelay *time.Duration
	MouseLeaveDelay *time.Duration
	// SubMenuOpenDelay / SubMenuCloseDelay 子菜单悬停延迟（nil=100ms）。
	SubMenuOpenDelay  *time.Duration
	SubMenuCloseDelay *time.Duration
	// Selectable 菜单项可选中（antd menu.selectable；Dropdown 默认 false）。
	Selectable bool
	// Multiple 多选（仅 Selectable 时生效）；selected&&multiple 点项不关层。
	Multiple bool
	// SelectedKeys 受控选中键集合；nil 用内部状态（DefaultSelectedKeys 初始化）。
	SelectedKeys        []string
	DefaultSelectedKeys []string
	// OnSelect 选中/取消回调（antd menu.onSelect/onDeselect 简化）。
	OnSelect func(key string, selected bool)

	// ── 内部状态 ──────────────────────────────────────────────────
	handle       overlay.Handle
	host         *overlay.Host
	ctx          *ui.BuildContext
	childNode    *scene.Node
	showTimer    *time.Timer
	hideTimer    *time.Timer
	clickArm     bool
	closing      bool
	rootRows     map[string]*scene.Node
	subAnchors   map[string]*scene.Node
	subs         map[string]*dropdownSub
	focus        *input.FocusNode
	focusKey     string
	hoverKey     string
	selInit      bool
	sel          map[string]bool
	openPlace    overlay.Placement
	arrowPlace   overlay.Placement
	openPoint    geom.Point
	hasOpenPoint bool
	childForced  bool
}

type dropdownSub struct {
	path       string
	parentPath string
	item       *MenuItem
	anchor     *scene.Node
	handle     overlay.Handle
	openTimer  *time.Timer
	closeTimer *time.Timer
}

// NewDropdown 创建下拉菜单。
func NewDropdown(child ui.Widget, items ...*MenuItem) *Dropdown {
	return &Dropdown{Child: child, Items: items}
}

// ── 配置取值 ────────────────────────────────────────────────────────

func (d *Dropdown) triggers() []DropdownTrigger {
	if d.Trigger == nil {
		return []DropdownTrigger{DropdownHover}
	}
	return d.Trigger
}

func (d *Dropdown) hasTrigger(t DropdownTrigger) bool {
	for _, x := range d.triggers() {
		if x == t {
			return true
		}
	}
	return false
}

func (d *Dropdown) enterDelay() time.Duration {
	if d.MouseEnterDelay != nil {
		return *d.MouseEnterDelay
	}
	return dropdownDefaultEnterDelay
}

func (d *Dropdown) leaveDelay() time.Duration {
	if d.MouseLeaveDelay != nil {
		return *d.MouseLeaveDelay
	}
	return dropdownDefaultLeaveDelay
}

func (d *Dropdown) subOpenDelay() time.Duration {
	if d.SubMenuOpenDelay != nil {
		return *d.SubMenuOpenDelay
	}
	return dropdownDefaultSubDelay
}

func (d *Dropdown) subCloseDelay() time.Duration {
	if d.SubMenuCloseDelay != nil {
		return *d.SubMenuCloseDelay
	}
	return dropdownDefaultSubDelay
}

func (d *Dropdown) autoAdjust() bool {
	return d.AutoAdjustOverflow == nil || *d.AutoAdjustOverflow
}

func (d *Dropdown) overlayPlacement(contextMenu bool) overlay.Placement {
	if contextMenu {
		return overlay.PlacementPoint
	}
	switch d.Placement {
	case DropdownBottom:
		return overlay.PlacementBottom
	case DropdownBottomRight:
		return overlay.PlacementBottomEnd
	case DropdownTopLeft:
		return overlay.PlacementTopStart
	case DropdownTop:
		return overlay.PlacementTop
	case DropdownTopRight:
		return overlay.PlacementTopEnd
	}
	return overlay.PlacementBottomStart
}

func (d *Dropdown) effectiveOpen() bool {
	if d.Open != nil {
		return *d.Open
	}
	return d.handle != 0
}

func dropdownStopTimer(slot **time.Timer) {
	if *slot != nil {
		(*slot).Stop()
		*slot = nil
	}
}

func (d *Dropdown) stopTimers() {
	dropdownStopTimer(&d.showTimer)
	dropdownStopTimer(&d.hideTimer)
}

// schedule 排定延时回调：delay<=0 或无 PostUI（headless 单测）时同步执行；
// 否则走 uiTimer（到点经 PostUI 投递到 UI 线程）。
func (d *Dropdown) schedule(ctx *ui.BuildContext, slot **time.Timer, delay time.Duration, fn func()) {
	if delay <= 0 || ctx == nil || ctx.PostUI == nil {
		dropdownStopTimer(slot)
		fn()
		return
	}
	uiTimer(ctx, slot, delay, fn)
}

// ── 选择状态 ────────────────────────────────────────────────────────

func (d *Dropdown) ensureSelection() {
	if d.selInit {
		return
	}
	d.selInit = true
	d.sel = make(map[string]bool, len(d.DefaultSelectedKeys))
	for _, k := range d.DefaultSelectedKeys {
		d.sel[k] = true
	}
}

func (d *Dropdown) isSelected(key string) bool {
	if !d.Selectable || key == "" {
		return false
	}
	if d.SelectedKeys != nil {
		for _, k := range d.SelectedKeys {
			if k == key {
				return true
			}
		}
		return false
	}
	d.ensureSelection()
	return d.sel[key]
}

func (d *Dropdown) subtreeSelected(it *MenuItem) bool {
	if it == nil {
		return false
	}
	if it.Key != "" && d.isSelected(it.Key) {
		return true
	}
	for _, c := range it.Children {
		if d.subtreeSelected(c) {
			return true
		}
	}
	return false
}

// toggleSelect 内部状态切换（SelectedKeys 受控时不改显示集）。
func (d *Dropdown) toggleSelect(key string) (nowSelected bool) {
	if d.SelectedKeys != nil {
		return !d.isSelected(key)
	}
	d.ensureSelection()
	if d.Multiple {
		d.sel[key] = !d.sel[key]
		return d.sel[key]
	}
	d.sel = map[string]bool{key: true}
	return true
}

// ── 生命周期/回调 ───────────────────────────────────────────────────

func (d *Dropdown) notifyOpen(open bool, source DropdownOpenSource) {
	if d.OnOpenChange != nil {
		d.OnOpenChange(open, source)
	}
	if d.Open != nil {
		d.MarkDirty()
	}
}

func (d *Dropdown) returnChildFocus(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Focus == nil {
		return
	}
	if cw, ok := d.Child.(interface{ focusNode() *input.FocusNode }); ok {
		if fn := cw.focusNode(); fn != nil {
			ctx.Focus.Focus(fn)
			return
		}
	}
	ctx.Focus.Blur()
}

// Build 实现 ui.Widget。
func (d *Dropdown) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(d)
	d.ctx = ctx
	if b, ok := d.Child.(*Button); ok {
		if d.Disabled {
			if !d.childForced {
				d.childForced = true
				b.Disabled = true
			}
		} else if d.childForced {
			d.childForced = false
			b.Disabled = false
		}
	}
	child := buildChild(ctx, d.Child)
	if child == nil {
		return scene.Empty()
	}
	// 重建换节点：打开的浮层（含子面板锚点）改锚到新触发节点，随后
	// 由 overlay 的 SyncAnchors 每帧跟随根坐标。
	if d.childNode != nil && d.childNode != child && ctx.Overlay != nil {
		ctx.Overlay.RetargetAnchors(d.childNode, child)
	}
	d.childNode = child
	d.installTriggers(ctx, child)
	if d.Open != nil && ctx.AfterLayout != nil {
		ctx.AfterLayout(d, d.syncControlled)
	}
	return child
}

func (d *Dropdown) installTriggers(ctx *ui.BuildContext, child *scene.Node) {
	if ctx.Input == nil {
		return
	}
	h := input.Handler{}
	hover := d.hasTrigger(DropdownHover)
	click := d.hasTrigger(DropdownClick)
	cmenu := d.hasTrigger(DropdownContextMenu)
	if hover {
		h.Enter = func(e *input.PointerEvent) {
			if !d.Disabled {
				d.onHoverEnter(ctx)
			}
		}
		h.Leave = func(e *input.PointerEvent) {
			if !d.Disabled {
				d.onHoverLeave(ctx)
			}
		}
	}
	if click || cmenu {
		h.Pointer = func(ev *input.PointerEvent) bool {
			if ev != nil && cmenu && ev.Down() && ev.Buttons.Has(input.ButtonRight) {
				if !d.Disabled {
					d.openContextMenu(ctx, ev.PosRoot)
				}
				return true
			}
			if ev != nil && cmenu && !click && ev.Down() && ev.Buttons.Has(input.ButtonLeft) && d.handle != 0 && !d.Disabled {
				// contextMenu 的 hideAction=['click']：左键点在触发元素上也关闭。
				d.requestClose(ctx, DropdownSourceTrigger)
			}
			if ev != nil && click && !d.Disabled {
				switch {
				case ev.Down() && ev.Buttons.Has(input.ButtonLeft):
					d.clickArm = true
				case ev.Up() && d.clickArm:
					d.clickArm = false
					d.clickToggle(ctx)
					return true
				case ev.Cancel():
					d.clickArm = false
				}
			}
			return false
		}
	}
	ctx.Input.Set(child, h)
}

// syncControlled 在布局落定后按受控 Open 同步浮层（Build 登记的钩子）。
func (d *Dropdown) syncControlled() {
	if d.Open == nil || d.ctx == nil {
		return
	}
	want := *d.Open
	if want {
		if d.handle != 0 {
			return
		}
		if d.hasOpenPoint {
			d.showMenu(d.ctx, overlay.PointAnchor(d.openPoint), 0, true)
			return
		}
		if d.childNode != nil {
			d.showMenu(d.ctx, overlay.NodeAnchor(d.childNode), d.childNode.BoundsInRoot().W(), false)
		}
		return
	}
	if d.handle != 0 {
		d.closeOverlay()
	}
}

// ── 触发事件 ────────────────────────────────────────────────────────

func (d *Dropdown) onHoverEnter(ctx *ui.BuildContext) {
	dropdownStopTimer(&d.hideTimer)
	if d.handle != 0 || (d.Open != nil && *d.Open) {
		return
	}
	dropdownStopTimer(&d.showTimer)
	d.schedule(ctx, &d.showTimer, d.enterDelay(), func() {
		if d.Disabled {
			return
		}
		d.hasOpenPoint = false
		d.requestOpen(ctx, DropdownSourceTrigger)
	})
}

func (d *Dropdown) onHoverLeave(ctx *ui.BuildContext) {
	dropdownStopTimer(&d.showTimer)
	if !d.effectiveOpen() {
		return
	}
	dropdownStopTimer(&d.hideTimer)
	d.schedule(ctx, &d.hideTimer, d.leaveDelay(), func() {
		if d.Disabled {
			return
		}
		d.requestClose(ctx, DropdownSourceTrigger)
	})
}

func (d *Dropdown) clickToggle(ctx *ui.BuildContext) {
	if d.effectiveOpen() {
		d.requestClose(ctx, DropdownSourceTrigger)
		return
	}
	d.hasOpenPoint = false
	d.requestOpen(ctx, DropdownSourceTrigger)
}

func (d *Dropdown) openContextMenu(ctx *ui.BuildContext, pt geom.Point) {
	if len(d.Items) == 0 {
		return
	}
	d.cancelHoverTimers()
	if d.Open != nil {
		d.openPoint, d.hasOpenPoint = pt, true
		if !*d.Open {
			d.notifyOpen(true, DropdownSourceTrigger)
		}
		return
	}
	wasOpen := d.handle != 0
	if wasOpen {
		d.closeOverlay()
	}
	d.openPoint, d.hasOpenPoint = pt, true
	if !wasOpen {
		d.notifyOpen(true, DropdownSourceTrigger)
	}
	d.showMenu(ctx, overlay.PointAnchor(pt), 0, true)
}

func (d *Dropdown) cancelHoverTimers() {
	dropdownStopTimer(&d.showTimer)
	dropdownStopTimer(&d.hideTimer)
}

// requestOpen 打开浮层（受控模式只回调 OnOpenChange 并等待 Open 同步）。
func (d *Dropdown) requestOpen(ctx *ui.BuildContext, source DropdownOpenSource) {
	if d.Disabled || len(d.Items) == 0 || ctx == nil {
		return
	}
	if d.Open != nil {
		if *d.Open {
			return
		}
		d.notifyOpen(true, source)
		return
	}
	if d.handle != 0 {
		return
	}
	d.notifyOpen(true, source)
	anchor := d.childNode
	if anchor == nil {
		return
	}
	d.showMenu(ctx, overlay.NodeAnchor(anchor), anchor.BoundsInRoot().W(), false)
}

// requestClose 关闭浮层（受控模式只回调 OnOpenChange 并等待 Open 同步）。
func (d *Dropdown) requestClose(ctx *ui.BuildContext, source DropdownOpenSource) {
	if d.handle == 0 && !d.effectiveOpen() {
		return
	}
	d.cancelHoverTimers()
	d.hoverKey, d.focusKey = "", ""
	d.notifyOpen(false, source)
	if d.Open == nil {
		d.closeOverlay()
	}
}

func (d *Dropdown) closeOverlay() {
	h := d.handle
	if h == 0 {
		return
	}
	host := d.host
	if host == nil && d.ctx != nil {
		host = d.ctx.Overlay
	}
	if host == nil {
		d.onOverlayClosed()
		return
	}
	d.closing = true
	host.Close(h)
	d.closing = false
}

// onOverlayClosed 是 Entry.OnClose：复位状态；非组件主动关闭时视为
// 触发来源关闭（外部点击/Esc/锚点消失）回调 OnOpenChange(false)。
func (d *Dropdown) onOverlayClosed() {
	wasClosing := d.closing
	d.handle = 0
	d.rootRows = nil
	d.subAnchors = nil
	d.hoverKey, d.focusKey = "", ""
	dropdownStopTimer(&d.showTimer)
	dropdownStopTimer(&d.hideTimer)
	d.closeAllSubs()
	if d.focus != nil {
		if d.focus.Focused() {
			d.returnChildFocus(d.ctx)
		}
		d.focus.CanFocus = false
	}
	if !wasClosing {
		d.notifyOpen(false, DropdownSourceTrigger)
	}
}

// Show 程序化显示下拉浮层（anchor 取 Child 最近构建节点）。
func (d *Dropdown) Show(ctx *ui.BuildContext) {
	if d.childNode == nil {
		return
	}
	d.showMenu(ctx, overlay.NodeAnchor(d.childNode), d.childNode.BoundsInRoot().W(), false)
}

// ShowAt 程序化显示下拉浮层（显式锚——Table 列筛选漏斗等无 Child 场景）。
func (d *Dropdown) ShowAt(ctx *ui.BuildContext, anchor *scene.Node) {
	if anchor == nil {
		return
	}
	d.showMenu(ctx, overlay.NodeAnchor(anchor), 0, false)
}

// Close 立即关闭浮层。
func (d *Dropdown) Close() {
	dropdownStopTimer(&d.showTimer)
	dropdownStopTimer(&d.hideTimer)
	d.closeOverlay()
}

// IsOpen 返回浮层是否打开。
func (d *Dropdown) IsOpen() bool { return d.handle != 0 }

// ── 浮层显示 ────────────────────────────────────────────────────────

func (d *Dropdown) showMenu(ctx *ui.BuildContext, anchor overlay.Anchor, anchorW float32, contextMenu bool) {
	if ctx == nil || ctx.Overlay == nil || d.handle != 0 || len(d.Items) == 0 {
		return
	}
	th := ctx.ThemeOr()
	natural := dropdownItemsWidth(th, d.Items) + dropdownMenuPad*2
	w := natural
	if !contextMenu && anchorW > w {
		w = anchorW
	}
	pl := d.overlayPlacement(contextMenu)
	d.openPlace = pl
	d.arrowPlace = pl
	gap := dropdownGap
	if d.Arrow {
		gap = dropdownArrowGap
	}
	off := geom.Point{}
	switch pl {
	case overlay.PlacementBottomStart, overlay.PlacementBottom, overlay.PlacementBottomEnd,
		overlay.PlacementTopStart, overlay.PlacementTop, overlay.PlacementTopEnd,
		overlay.PlacementPoint:
		off.Y = gap
	}
	if d.Arrow && d.ArrowPointAtCenter && !contextMenu && anchorW > 0 {
		switch pl {
		case overlay.PlacementBottomStart, overlay.PlacementTopStart:
			off.X = anchorW/2 - dropdownArrowInset
		case overlay.PlacementBottomEnd, overlay.PlacementTopEnd:
			off.X = dropdownArrowInset - anchorW/2
		}
	}
	dismiss := overlay.DismissOutsideClick | overlay.DismissEsc | overlay.DismissAnchorGone |
		overlay.DismissOutsideKeepAnchor
	d.host = ctx.Overlay
	d.stopTimers()
	d.hoverKey, d.focusKey = "", ""
	d.ensureSelection()
	noAdjust := !d.autoAdjust()
	buildCtx := ctx
	d.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    anchor,
		Placement: pl,
		Offset:    off,
		Size:      geom.Size{W: w, H: 0},
		Dismiss:   dismiss,
		NoAdjust:  noAdjust,
		Tag:       "dropdown",
		OnClose:   d.onOverlayClosed,
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, buildCtx)
			return d.buildPanel(sc, d.Items, w, "", true)
		},
	})
	if d.handle == 0 {
		return
	}
	// 溢出翻转后箭头朝向要跟随实际落点（antd placement 类切换箭头边）。
	if d.Arrow {
		for _, e := range ctx.Overlay.Entries() {
			if e.ID() == d.handle && e.Placed().Placement != d.arrowPlace {
				d.arrowPlace = e.Placed().Placement
				ctx.Overlay.Refresh(d.handle)
				break
			}
		}
	}
	if d.AutoFocus {
		d.focusMenu(ctx)
	}
}

// ── 尺寸计算 ────────────────────────────────────────────────────────

func dropdownItemsWidth(th *theme.Data, items []*MenuItem) float32 {
	maxW := float32(0)
	font := ui.FontOf(th, th.Font.SizeBase)
	extraFont := ui.FontOf(th, th.Font.SizeSM)
	for _, it := range items {
		if it == nil || it.Divider {
			continue
		}
		if it.Group {
			if w := float32(24) + text.LayoutText(it.Label, font, text.Options{}).Size.W; w > maxW {
				maxW = w
			}
			if len(it.Children) > 0 {
				if w := 16 + dropdownItemsWidth(th, it.Children); w > maxW {
					maxW = w
				}
			}
			continue
		}
		labelW := text.LayoutText(it.Label, font, text.Options{}).Size.W
		var w float32
		if len(it.Children) > 0 {
			w = dropdownItemPadX + 24 // 左 12 + 右 24（箭头让位）
		} else {
			w = dropdownItemPadX * 2
		}
		if it.Icon != "" {
			w += 14 + 8
		}
		w += labelW
		if it.Extra != "" {
			w += 16 + text.LayoutText(it.Extra, extraFont, text.Options{}).Size.W
		}
		if w > maxW {
			maxW = w
		}
	}
	return maxW
}

func dropdownItemsHeight(items []*MenuItem) float32 {
	h := float32(0)
	for _, it := range items {
		if it == nil {
			continue
		}
		if it.Divider {
			h += 9 // 1px 线 + 上下 4
			continue
		}
		if it.Group {
			h += dropdownRowH + dropdownItemsHeight(it.Children)
			continue
		}
		h += dropdownRowH
	}
	return h
}

// ── 菜单面板构建 ────────────────────────────────────────────────────

func dropdownShadowOf(th *theme.Data) *scene.ShadowSpec {
	if len(th.Elevation) > 1 {
		e := th.Elevation[1]
		return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
	}
	return nil
}

func (d *Dropdown) buildPanel(ctx *ui.BuildContext, items []*MenuItem, width float32, path string, root bool) *scene.Node {
	th := ctx.ThemeOr()
	innerW := width - dropdownMenuPad*2
	if innerW < 0 {
		innerW = 0
	}
	label := "dropdown-submenu"
	if root {
		label = "dropdown-menu"
	}
	panel := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Elevated),
		Radius: th.Radius.LG,
		Shadow: dropdownShadowOf(th),
	})
	panel.SetWidth(width)
	panel.SetPadding(geom.InLTRB(dropdownMenuPad, dropdownMenuPad, dropdownMenuPad, dropdownMenuPad))
	panel.SetKey(fmt.Sprintf("dropdown|%p|panel|%s|%v", d, path, root))
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label})

	content := scene.Flex(scene.Vertical, 0)
	content.SetWidth(innerW)
	if root {
		d.rootRows = map[string]*scene.Node{}
	}
	d.buildItems(ctx, content, items, innerW, path, root, th)
	panel.Add(content)

	var out *scene.Node = panel
	if root && d.Arrow {
		up := true
		arrowX := dropdownArrowEdge
		ap := d.arrowPlace
		switch ap {
		case overlay.PlacementTopStart, overlay.PlacementTop, overlay.PlacementTopEnd:
			up = false
		}
		switch ap {
		case overlay.PlacementBottomEnd, overlay.PlacementTopEnd:
			arrowX = width - dropdownArrowEdge - dropdownArrowW
		case overlay.PlacementBottom, overlay.PlacementTop:
			arrowX = (width - dropdownArrowW) / 2
		}
		panelH := dropdownMenuPad*2 + dropdownItemsHeight(items)
		arrowYOuter := float32(-dropdownArrowH)
		if !up {
			arrowYOuter = panelH
		}
		ar := dropdownArrowNode(th, up)
		ar.SetPositionKeepSize(true)
		ar.SetStackPosition(geom.Pt(arrowX, arrowYOuter))
		ar.SetHit(scene.HitSpec{Label: "dropdown-arrow"})
		// 箭头放在面板外层 Stack 的兄弟位：不进入面板阴影离屏层的
		// bounds，面板 opaqueContent 成立（文字保持 LCD 子像素 AA）。
		wrap := scene.Stack(panel)
		wrap.Add(ar)
		out = wrap
	}

	if ctx.Input != nil {
		if root {
			h := input.Handler{}
			if d.hasTrigger(DropdownHover) {
				h.Enter = func(*input.PointerEvent) { dropdownStopTimer(&d.hideTimer) }
				h.Leave = func(*input.PointerEvent) { d.onHoverLeave(ctx) }
			}
			h.Key = func(ev *input.KeyEvent) bool {
				if ev.Kind == input.KeyUp {
					return false
				}
				if d.handleMenuKey(ctx, ev) {
					return true
				}
				return ctx.Focus != nil && ctx.Focus.HandleKey(ev)
			}
			ctx.Input.Set(panel, h)
		} else {
			ctx.Input.Set(panel, input.Handler{
				Enter: func(*input.PointerEvent) {
					dropdownStopTimer(&d.hideTimer)
					d.cancelSubClose(path)
				},
				Leave: func(*input.PointerEvent) {
					d.scheduleSubClose(ctx, path)
					if d.hasTrigger(DropdownHover) {
						d.onHoverLeave(ctx)
					}
				},
			})
		}
	}
	if root {
		d.bindFocus(ctx, panel)
	}
	return out
}

func (d *Dropdown) buildItems(ctx *ui.BuildContext, col *scene.Node, items []*MenuItem, width float32, path string, root bool, th *theme.Data) {
	for _, it := range items {
		if it == nil {
			continue
		}
		if it.Divider {
			col.Add(dropdownDividerNode(width, th))
			continue
		}
		if it.Group {
			col.Add(dropdownGroupTitleNode(ctx, it, width, th))
			if len(it.Children) > 0 {
				list := scene.Flex(scene.Vertical, 0)
				list.SetWidth(width)
				list.SetPadding(geom.InLTRB(8, 0, 8, 0))
				d.buildItems(ctx, list, it.Children, width-16, path, root, th)
				col.Add(list)
			}
			continue
		}
		itemPath := it.Key
		if path != "" {
			itemPath = path + "/" + it.Key
		}
		if len(it.Children) > 0 {
			row := d.buildSubmenuTitle(ctx, it, width, itemPath, root, th)
			if root && d.rootRows != nil {
				d.rootRows[it.Key] = row
			}
			col.Add(row)
			continue
		}
		col.Add(d.buildLeafItem(ctx, it, width, th, itemPath))
	}
}

func (d *Dropdown) visualColors(th *theme.Data, it *MenuItem, selected bool, hover bool) (bg, fg geom.Color) {
	fg = th.Color.Text
	if selected {
		bg = th.Color.PrimaryBg
		fg = th.Color.Primary
	}
	if it.Danger {
		fg = th.Color.Danger
	}
	if it.Disabled {
		fg = th.Color.TextDisabled
		return bg, fg
	}
	if hover {
		if it.Danger {
			bg = th.Color.Danger
			fg = th.Color.OnPrimary
		} else {
			fg = th.Color.Text
			if selected {
				bg = th.Color.PrimaryBgHover
				fg = th.Color.Primary
			} else {
				bg = th.Color.FillHover
			}
		}
	}
	return bg, fg
}

func dropdownBoxWithFill(bg geom.Color, radius float32) scene.BoxSpec {
	spec := scene.BoxSpec{Radius: radius}
	if bg != (geom.Color{}) {
		spec.Fill = scene.Solid(bg)
	}
	return spec
}

func (d *Dropdown) buildLeafItem(ctx *ui.BuildContext, it *MenuItem, width float32, th *theme.Data, itemPath string) *scene.Node {
	selected := d.isSelected(it.Key)
	hoverOn := d.hoverKey == itemPath
	focusOn := d.focus != nil && d.focus.Focused() && d.focusKey == it.Key
	baseBg, baseFg := d.visualColors(th, it, selected, focusOn || hoverOn)
	row := scene.Box(dropdownBoxWithFill(baseBg, th.Radius.SM))
	row.SetKey(fmt.Sprintf("dropdown|%p|item|%s", d, itemPath))
	row.SetWidth(width).SetHeight(dropdownRowH).SetPadding(geom.InLTRB(dropdownItemPadX, 5, dropdownItemPadX, 5))

	content := scene.Flex(scene.Horizontal, 0)
	content.SetCrossAlign(scene.CrossCenter)
	content.SetHeight(22)
	content.SetFillWidth(true)

	fgRef := baseFg
	if it.Icon != "" {
		iconBox := scene.Stack().SetSize2(14, 22)
		ic := dropdownIconNode(it.Icon, 12, &fgRef)
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt(0, 5))
		iconBox.Add(ic)
		iconBox.SetMargin(geom.InLTRB(0, 0, 8, 0))
		content.Add(iconBox)
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	layout := text.LayoutText(it.Label, font, text.Options{})
	label := scene.Text(scene.TextSpec{Src: it.Label, Layout: layout, Color: baseFg})
	content.Add(label)
	if it.Extra != "" {
		content.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
		extraLayout := text.LayoutText(it.Extra, ui.FontOf(th, th.Font.SizeSM), text.Options{})
		ex := scene.Text(scene.TextSpec{Src: it.Extra, Layout: extraLayout, Color: th.Color.TextDescription})
		ex.SetMargin(geom.InLTRB(16, 0, 0, 0))
		ex.SetHit(scene.HitSpec{Label: "dropdown-item-extra"})
		content.Add(ex)
	}
	row.Add(content)

	hit := scene.HitSpec{Behavior: scene.HitOpaque, Label: "dropdown-item", Cursor: scene.CursorPointer, Disabled: it.Disabled}
	if it.Disabled {
		hit.Cursor = scene.CursorNotAllowed
	}
	row.SetHit(hit)

	if ctx.Input != nil {
		h := input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if ev == nil || !ev.Down() {
				return false
			}
			if it.Disabled {
				return true
			}
			d.activateLeaf(ctx, it)
			return true
		}}
		if !it.Disabled {
			// 悬停态由 Build 状态驱动：指针进出只刷新浮层 Slot。
			h.Enter = func(*input.PointerEvent) {
				dropdownStopTimer(&d.hideTimer)
				if d.hoverKey != itemPath {
					d.hoverKey = itemPath
					ctx.RefreshSlot()
				}
			}
			h.Leave = func(*input.PointerEvent) {
				if d.hoverKey == itemPath {
					d.hoverKey = ""
					ctx.RefreshSlot()
				}
			}
		}
		ctx.Input.Set(row, h)
	}
	return row
}

func dropdownGroupTitleNode(ctx *ui.BuildContext, it *MenuItem, width float32, th *theme.Data) *scene.Node {
	row := scene.Box(scene.BoxSpec{})
	row.SetWidth(width).SetHeight(dropdownRowH)
	row.SetPadding(geom.InLTRB(dropdownItemPadX, 5, dropdownItemPadX, 5))
	row.SetHit(scene.HitSpec{Label: "dropdown-group-title"})
	content := scene.Flex(scene.Horizontal, 0)
	content.SetCrossAlign(scene.CrossCenter)
	content.SetHeight(22)
	content.SetFillWidth(true)
	layout := text.LayoutText(it.Label, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	content.Add(scene.Text(scene.TextSpec{Src: it.Label, Layout: layout, Color: th.Color.TextDescription}))
	row.Add(content)
	return row
}

func dropdownDividerNode(width float32, th *theme.Data) *scene.Node {
	row := scene.Box(scene.BoxSpec{})
	row.SetWidth(width).SetHeight(9)
	row.SetHit(scene.HitSpec{Label: "dropdown-divider"})
	line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(width, 1)
	line.SetPositionKeepSize(true)
	line.SetStackPosition(geom.Pt(0, 4))
	row.Add(line)
	return row
}

func (d *Dropdown) buildSubmenuTitle(ctx *ui.BuildContext, it *MenuItem, width float32, path string, root bool, th *theme.Data) *scene.Node {
	selected := d.Selectable && d.subtreeSelected(it)
	hoverOn := d.hoverKey == path
	focusOn := root && d.focus != nil && d.focus.Focused() && d.focusKey == it.Key
	baseBg, baseFg := d.visualColors(th, it, selected, focusOn || hoverOn)
	if it.Disabled {
		baseFg = th.Color.TextDisabled
	}
	row := scene.Box(dropdownBoxWithFill(baseBg, th.Radius.SM))
	row.SetKey(fmt.Sprintf("dropdown|%p|sub|%s", d, path))
	row.SetWidth(width).SetHeight(dropdownRowH).SetPadding(geom.InLTRB(dropdownItemPadX, 5, 24, 5))

	content := scene.Flex(scene.Horizontal, 0)
	content.SetCrossAlign(scene.CrossCenter)
	content.SetHeight(22)
	content.SetFillWidth(true)
	fgRef := baseFg
	if it.Icon != "" {
		iconBox := scene.Stack().SetSize2(14, 22)
		ic := dropdownIconNode(it.Icon, 12, &fgRef)
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt(0, 5))
		iconBox.Add(ic)
		iconBox.SetMargin(geom.InLTRB(0, 0, 8, 0))
		content.Add(iconBox)
	}
	layout := text.LayoutText(it.Label, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	label := scene.Text(scene.TextSpec{Src: it.Label, Layout: layout, Color: baseFg})
	content.Add(label)
	row.Add(content)

	arrowColor := th.Color.Icon
	if it.Disabled {
		arrowColor = th.Color.TextDisabled
	}
	ar := dropdownIconNode("right", 12, &arrowColor)
	ar.SetPositionKeepSize(true)
	ar.SetStackPosition(geom.Pt(width-32, 5))
	row.Add(ar)

	hit := scene.HitSpec{Behavior: scene.HitOpaque, Label: "dropdown-submenu-title", Cursor: scene.CursorPointer, Disabled: it.Disabled}
	if it.Disabled {
		hit.Cursor = scene.CursorNotAllowed
	}
	row.SetHit(hit)
	// 子菜单锚点登记：面板槽位重建会替换行节点，延迟打开/已开子菜单
	// 必须锚到最新节点（旧节点脱离场景树，定位会落到原点）。
	if d.subAnchors == nil {
		d.subAnchors = map[string]*scene.Node{}
	}
	d.subAnchors[path] = row
	if st := d.subs[path]; st != nil && st.handle != 0 && st.anchor != row {
		if d.host != nil {
			d.host.RetargetAnchors(st.anchor, row)
		}
		st.anchor = row
	}

	if ctx.Input != nil {
		h := input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if ev == nil || !ev.Down() {
					return false
				}
				if it.Disabled {
					return true
				}
				dropdownStopTimer(&d.hideTimer)
				if st := d.subs[path]; st != nil && st.handle != 0 {
					d.closeSubTree(path)
				} else {
					d.cancelSubOpen(path)
					d.openSubNow(ctx, it, row, path)
				}
				return true
			},
		}
		if !it.Disabled {
			h.Enter = func(*input.PointerEvent) {
				dropdownStopTimer(&d.hideTimer)
				if d.hoverKey != path {
					d.hoverKey = path
					ctx.RefreshSlot()
				}
				d.scheduleSubOpen(ctx, it, row, path)
			}
			h.Leave = func(*input.PointerEvent) {
				if d.hoverKey == path {
					d.hoverKey = ""
					ctx.RefreshSlot()
				}
				d.onSubTitleLeave(ctx, path)
			}
		}
		ctx.Input.Set(row, h)
	}
	return row
}

// liveSubAnchor 返回 path 最近一次构建的子菜单标题行节点：面板槽位重建
// 会替换行节点，延迟打开的定时器捕获的旧节点已脱离场景树。
func (d *Dropdown) liveSubAnchor(path string, fallback *scene.Node) *scene.Node {
	if n := d.subAnchors[path]; n != nil {
		return n
	}
	return fallback
}

// dropdownIconNode 是菜单内图标（12px）：颜色经指针读取，hover 变色
// 只需改 *color + MarkNeedsPaint（不重建节点）。
func dropdownIconNode(name string, size float32, color *geom.Color) *scene.Node {
	def := iconPainters[name]
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		c := *color
		if def.stroke == nil && def.fill == nil {
			cv.FillRect(geom.RectXYWH(0, 0, sz.W, sz.H), render.Fill(geom.RGBA(250, 173, 20)))
			return
		}
		k := sz.W / 24
		m := geom.Scale(k, k)
		if def.stroke != nil {
			p := render.NewPath()
			def.stroke(iconBrush{p})
			p = p.Transform(m)
			cv.StrokePath(p, render.Stroke(c, 2*k).WithCap(render.CapRound).WithJoin(render.JoinRound))
		}
		if def.fill != nil {
			p := render.NewPath()
			def.fill(iconBrush{p})
			p = p.Transform(m)
			cv.FillPath(p, render.Fill(c))
		}
	}).SetSize2(size, size)
	n.SetHit(scene.HitSpec{Label: "icon"})
	return n
}

// dropdownArrowNode 构造 16×8 可见圆角三角箭头（antd rounded arrow 近似）。
func dropdownArrowNode(th *theme.Data, up bool) *scene.Node {
	fy := func(y float32) float32 {
		if up {
			return y
		}
		return 8 - y
	}
	p := render.NewPath()
	p.MoveTo(0, fy(8))
	p.CubicTo(1.06, fy(8), 2.08, fy(7.58), 2.828, fy(6.828))
	p.LineTo(6.586, fy(3.071))
	p.QuadTo(8, fy(1.9), 9.414, fy(3.071))
	p.LineTo(13.172, fy(6.828))
	p.CubicTo(13.92, fy(7.58), 14.94, fy(8), 16, fy(8))
	p.Close()
	n := scene.PathNode(scene.PathSpec{Path: p, Paint: render.Fill(th.Color.Elevated)})
	n.SetSize2(dropdownArrowW, dropdownArrowH)
	n.SetHit(scene.HitSpec{Label: "dropdown-arrow"})
	return n
}

// ── 菜单项交互 ──────────────────────────────────────────────────────

func (d *Dropdown) activateLeaf(ctx *ui.BuildContext, it *MenuItem) {
	if it == nil || it.Disabled {
		return
	}
	dropdownStopTimer(&d.hideTimer)
	dropdownStopTimer(&d.showTimer)
	if d.Selectable {
		nowSel := d.toggleSelect(it.Key)
		if d.OnSelect != nil {
			d.OnSelect(it.Key, nowSel)
		}
	}
	if d.OnClick != nil {
		d.OnClick(it.Key)
	}
	if !(d.Selectable && d.Multiple) {
		d.requestClose(ctx, DropdownSourceMenu)
	} else {
		d.refreshRoot(ctx)
	}
}

// refreshRoot 就地重建根面板内容（选中/焦点变化；子面板随之关闭）。
func (d *Dropdown) refreshRoot(ctx *ui.BuildContext) {
	if d.host == nil || d.handle == 0 {
		return
	}
	d.closeAllSubs()
	d.host.Refresh(d.handle)
}

// ── 子菜单 ──────────────────────────────────────────────────────────

func parentPathOf(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return ""
}

func (d *Dropdown) cancelSubOpen(path string) {
	if st := d.subs[path]; st != nil {
		if st.handle == 0 {
			dropdownStopTimer(&st.openTimer)
			delete(d.subs, path)
		}
	}
}

func (d *Dropdown) cancelSubClose(path string) {
	for p := path; p != ""; p = parentPathOf(p) {
		if st := d.subs[p]; st != nil {
			dropdownStopTimer(&st.closeTimer)
		}
	}
}

func (d *Dropdown) scheduleSubOpen(ctx *ui.BuildContext, it *MenuItem, anchor *scene.Node, path string) {
	if len(it.Children) == 0 || it.Disabled {
		return
	}
	anchor = d.liveSubAnchor(path, anchor)
	if d.subs == nil {
		d.subs = map[string]*dropdownSub{}
	}
	st := d.subs[path]
	if st == nil {
		st = &dropdownSub{path: path, parentPath: parentPathOf(path), item: it, anchor: anchor}
		d.subs[path] = st
	} else {
		st.item, st.anchor = it, anchor
		dropdownStopTimer(&st.closeTimer)
	}
	if st.handle != 0 {
		return
	}
	dropdownStopTimer(&st.openTimer)
	item := it
	d.schedule(ctx, &st.openTimer, d.subOpenDelay(), func() {
		if cur := d.subs[path]; cur == st {
			d.openSubNow(ctx, item, anchor, path)
		}
	})
}

func (d *Dropdown) onSubTitleLeave(ctx *ui.BuildContext, path string) {
	st := d.subs[path]
	if st == nil {
		return
	}
	if st.handle == 0 {
		dropdownStopTimer(&st.openTimer)
		delete(d.subs, path)
		return
	}
	d.scheduleSubClose(ctx, path)
}

func (d *Dropdown) scheduleSubClose(ctx *ui.BuildContext, path string) {
	st := d.subs[path]
	if st == nil || st.handle == 0 {
		return
	}
	dropdownStopTimer(&st.closeTimer)
	d.schedule(ctx, &st.closeTimer, d.subCloseDelay(), func() {
		if cur := d.subs[path]; cur == st {
			d.closeSubTree(path)
		}
	})
}

func (d *Dropdown) openSubNow(ctx *ui.BuildContext, it *MenuItem, anchor *scene.Node, path string) {
	if ctx == nil || ctx.Overlay == nil || anchor == nil || it == nil || it.Disabled || len(it.Children) == 0 {
		return
	}
	anchor = d.liveSubAnchor(path, anchor)
	if d.host == nil {
		d.host = ctx.Overlay
	}
	st := d.subs[path]
	if st == nil {
		st = &dropdownSub{path: path, parentPath: parentPathOf(path), item: it, anchor: anchor}
		d.subs[path] = st
	}
	if st.handle != 0 {
		return
	}
	dropdownStopTimer(&st.openTimer)
	// 同父级兄弟菜单互斥：关闭其它分支。
	parent := parentPathOf(path)
	var others []string
	for p, other := range d.subs {
		if p != path && other.parentPath == parent {
			others = append(others, p)
		}
	}
	for _, p := range others {
		d.closeSubTree(p)
	}
	th := ctx.ThemeOr()
	w := dropdownItemsWidth(th, it.Children) + dropdownMenuPad*2
	if w < dropdownMenuPad*2 {
		w = dropdownMenuPad * 2
	}
	st.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementRightStart,
		Size:      geom.Size{W: w, H: 0},
		Dismiss:   overlay.DismissAnchorGone,
		Tag:       "dropdown-sub",
		OnClose: func() {
			if cur := d.subs[path]; cur == st {
				delete(d.subs, path)
			}
			dropdownStopTimer(&st.openTimer)
			dropdownStopTimer(&st.closeTimer)
		},
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			return d.buildPanel(sc, it.Children, w, path, false)
		},
	})
}

// closeSubTree 关闭 path 及其全部后代子菜单。
func (d *Dropdown) closeSubTree(path string) {
	if len(d.subs) == 0 {
		return
	}
	prefix := path + "/"
	var handles []overlay.Handle
	for p, st := range d.subs {
		if p != path && !strings.HasPrefix(p, prefix) {
			continue
		}
		dropdownStopTimer(&st.openTimer)
		dropdownStopTimer(&st.closeTimer)
		if st.handle != 0 {
			handles = append(handles, st.handle)
		}
		delete(d.subs, p)
	}
	if d.host != nil {
		for _, h := range handles {
			d.host.Close(h)
		}
	}
}

func (d *Dropdown) closeAllSubs() {
	if len(d.subs) == 0 {
		return
	}
	var handles []overlay.Handle
	for p, st := range d.subs {
		dropdownStopTimer(&st.openTimer)
		dropdownStopTimer(&st.closeTimer)
		if st.handle != 0 {
			handles = append(handles, st.handle)
		}
		delete(d.subs, p)
	}
	if d.host != nil {
		for _, h := range handles {
			d.host.Close(h)
		}
	}
}

func (d *Dropdown) closeDeepestSub() bool {
	best := ""
	for p, st := range d.subs {
		if st.handle == 0 {
			continue
		}
		if len(p) >= len(best) {
			best = p
		}
	}
	if best == "" {
		return false
	}
	d.closeSubTree(best)
	return true
}

// ── 焦点与键盘 ──────────────────────────────────────────────────────

func (d *Dropdown) bindFocus(ctx *ui.BuildContext, panel *scene.Node) {
	if d.focus == nil {
		d.focus = input.NewFocusNode(true)
		d.focus.Tag = "dropdown-menu"
	}
	old := d.focus.Node
	d.focus.CanFocus = true
	d.focus.Node = panel
	if ctx.Focus != nil && d.focus.Parent == nil {
		root := ctx.Focus.Root()
		if root == nil {
			root = input.NewFocusNode(false)
			ctx.Focus.SetRoot(root)
		}
		root.AddChild(d.focus)
	}
	if old != panel && ctx.Input != nil && d.focus.Focused() {
		ctx.Input.ReplaceFocus(panel)
	}
}

func (d *Dropdown) focusMenu(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Focus == nil || d.focus == nil {
		return
	}
	d.focus.CanFocus = true
	ctx.Focus.Focus(d.focus)
}

type dropNavItem struct {
	key  string
	path string
	item *MenuItem
	sub  bool
}

func dropdownNavItems(items []*MenuItem, prefix string) []dropNavItem {
	var out []dropNavItem
	var walk func([]*MenuItem, string)
	walk = func(its []*MenuItem, p string) {
		for _, it := range its {
			if it == nil || it.Divider || it.Group {
				if it != nil && it.Group {
					walk(it.Children, p)
				}
				continue
			}
			if it.Disabled {
				continue
			}
			path := it.Key
			if p != "" {
				path = p + "/" + it.Key
			}
			out = append(out, dropNavItem{key: it.Key, path: path, item: it, sub: len(it.Children) > 0})
		}
	}
	walk(items, prefix)
	return out
}

func (d *Dropdown) handleMenuKey(ctx *ui.BuildContext, ev *input.KeyEvent) bool {
	nav := dropdownNavItems(d.Items, "")
	if len(nav) == 0 {
		return false
	}
	idx := -1
	for i, n := range nav {
		if n.key == d.focusKey {
			idx = i
			break
		}
	}
	switch ev.Code {
	case input.CodeDown:
		next := 0
		if idx >= 0 && idx < len(nav)-1 {
			next = idx + 1
		} else if idx >= 0 {
			next = idx
		}
		if d.focusKey != nav[next].key {
			d.focusKey = nav[next].key
			d.refreshRoot(ctx)
		}
		return true
	case input.CodeUp:
		next := 0
		if idx > 0 {
			next = idx - 1
		}
		if d.focusKey != nav[next].key {
			d.focusKey = nav[next].key
			d.refreshRoot(ctx)
		}
		return true
	case input.CodeRight:
		if idx < 0 || !nav[idx].sub {
			return false
		}
		if st := d.subs[nav[idx].path]; st == nil || st.handle == 0 {
			if anchor := d.rootRows[nav[idx].key]; anchor != nil {
				d.openSubNow(ctx, nav[idx].item, anchor, nav[idx].path)
			}
		}
		return true
	case input.CodeLeft:
		if d.closeDeepestSub() {
			return true
		}
		return false
	case input.CodeEnter:
		if idx < 0 {
			return false
		}
		if nav[idx].sub {
			path := nav[idx].path
			if st := d.subs[path]; st != nil && st.handle != 0 {
				d.closeSubTree(path)
			} else if anchor := d.rootRows[nav[idx].key]; anchor != nil {
				d.openSubNow(ctx, nav[idx].item, anchor, path)
			}
			return true
		}
		d.activateLeaf(ctx, nav[idx].item)
		return true
	case input.CodeEscape:
		d.returnChildFocus(ctx)
		d.requestClose(ctx, DropdownSourceTrigger)
		return true
	}
	return false
}
