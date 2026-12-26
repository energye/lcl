package widgets

// ── AutoComplete（antd 5.29.3 combobox 对齐）────────────────────────
//
// antd：<AutoComplete options filterOption onSearch onChange onSelect
//        allowClear notFoundContent defaultActiveFirstOption backfill open>
// 本质 = rc-select `mode=combobox`（AutoComplete.tsx 经
// SECRET_COMBOBOX_MODE_DO_NOT_USE 传入）：可自由输入的文本框 + 建议浮层。
//
// 已对齐（语义均以 antd 5.29.3 + rc-select 14.16.8 源码与 5x 实测为准）：
//   - 缺省**不过滤**（Options 原样展示，使用方经 OnSearch 驱动选项）；
//     `AutoCompleteFilterContains` = antd filterOption=true 的默认过滤
//     （对 Value 大小写不敏感 contains），自定义函数同 filterOption(函数)。
//   - 点击输入框开层；开着再点不关；仅聚焦不开层；键入开层；
//     ↑↓/Enter 关闭态按下只开层；Esc/外点/选中关层。
//   - 过滤结果为空且未设 NotFoundContent → 不显示浮层（官方 FAQ）。
//   - 键盘：默认无高亮（defaultActiveFirstOption=false）；↑↓ 环绕移动、
//     跳过禁用项；↑ 从无高亮起始=倒数第二（官方 quirk，照抄）；
//     打开/变更搜索时有值则高亮值前缀匹配项；Enter/Tab 有高亮选中、
//     无高亮直接关层；Backfill 键盘移动时临时回填。
//   - 回调：OnChanged（键入/选中/清除，值变才回调）先于 OnSelect；
//     选中不触发 OnSearch；OnOpenChange 翻转回调；OnClear 清除分流。
//   - 视觉（antd select dropdown token）：浮层 Surface+圆角 8+内距 4+
//     次级阴影、无边框；行高 32/内距 5·12/字号 14/行高 22/圆角 4；
//     active 与 hover 同底 FillHover；combobox 无选中态（无 ✓/无底色）；
//     列表视口 ≤256 可滚动，高亮自动滚入。
//
// 不支持（如实标注）：children 自定义输入组件、popupRender/
// popupClassName、受控 open、virtual、getPopupContainer、onPopupScroll、
// onInputKeyDown、RTL；清除图标常显（antd select 为 hover 显示）。

import (
	"fmt"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// AutoCompleteOption 是自动完成选项（antd options item）。
// 分组：连续相同 Group 的选项归为一组，组标题按首次出现顺序渲染
// （antd options 嵌套组 `{label, options}` 的扁平等价；组标题不参与
// FilterOption——过滤只作用于叶子项，组随有剩余子项而显示）。
type AutoCompleteOption struct {
	Label    string // 显示文本（空 = 回退 Value）
	Value    string // 提交值（也是缺省过滤键）
	Group    string // 分组标题（空 = 不分组）
	Disabled bool   // 禁用：不可高亮/选择，灰置
}

// AutoCompleteFilterContains 是 antd filterOption=true 的官方默认过滤：
// 对 Value 做大小写不敏感 contains（rc-select useFilterOptions 语义）。
func AutoCompleteFilterContains(inputValue string, opt AutoCompleteOption) bool {
	return strings.Contains(strings.ToLower(opt.Value), strings.ToLower(inputValue))
}

// AutoComplete 是自动完成输入框（antd combobox 语义）。
type AutoComplete struct {
	controlBase
	Options      []AutoCompleteOption
	FilterOption func(input string, opt AutoCompleteOption) bool // nil=不过滤（antd combobox 缺省）
	Value        string
	Width        float32
	HitLabel     string
	Disabled     bool
	Placeholder  string
	// NotFoundContent 非空时：过滤结果为空仍显示浮层与该文案（antd
	// notFoundContent）；空 = combobox 缺省（空结果不显示浮层）。
	NotFoundContent string
	// PopupWidth 是浮层宽（antd popupMatchSelectWidth 数值形态）：
	// 0 = 跟随输入框宽；小于输入框宽时按输入框宽（官方 min-width 语义）。
	PopupWidth float32
	AllowClear bool
	Size       ui.Size
	Variant    InputVariant
	Status     InputStatus
	// DefaultActiveFirstOption 打开/过滤变化时默认高亮第一个可用项
	// （antd combobox 缺省 false；文档表写 true 与实现不符）。
	DefaultActiveFirstOption bool
	// Backfill 键盘移动高亮时把高亮项 Value 临时回填到输入框
	// （鼠标悬停不回填；关层/继续输入复原）。
	Backfill     bool
	OnChanged    func(string)                     // 键入/选中/清除（值变才回调）
	OnSearch     func(string)                     // 键入/清除（选中不触发——官方 FAQ）
	OnSelect     func(string, AutoCompleteOption) // 选中（总是触发）
	OnClear      func()
	OnOpenChange func(open bool)

	handle overlay.Handle
	input  *Input
	// open 是逻辑开（antd innerOpen）：过滤空结果时浮层隐藏但逻辑开保持
	// （antd emptyListContent 语义）；翻转才回调 OnOpenChange。
	open bool
	// applying 抑制程序化 SetValue 触发的编辑回调（选中/回填/复原）。
	applying bool
	// replacing 标记内部「关旧开新」刷新（OnClose 只复位句柄，不语义关闭）。
	replacing bool
	// clearing 标记清除链路（clear 触发的 OnChanged 不自动开层）。
	clearing bool
	// backfillActive 表示输入框当前显示的是回填文本（未提交）。
	backfillActive bool

	activeIdx int
	items     []AutoCompleteOption
	rowNodes  []*scene.Node
	list      *Scroll
	curTh     *theme.Data
	curCtx    *ui.BuildContext
	// panelCtx 浮层槽位上下文（高亮迁移只刷新浮层 Slot）。
	panelCtx  *ui.BuildContext
	curW      float32          // 最近一次物化浮层的行容器宽（宽度变化需重建）
	curAnchor *scene.Node      // 最近一次锚定的输入框节点（重建换节点需重锚）
	buildCtx  *ui.BuildContext // 最近一次 Build 上下文（Focus 方法用）
	// winStart 是虚拟窗口首行的绝对下标（rowNodes 与之对齐）。
	// 弹层列表与 antd rc-virtual-list 同款窗口化：只物化可视区 + 2 行
	// overscan，上下用等高占位块保持总高——1000 项过滤也只重建 ~12 行。
	winStart  int
	scrollOff float32
	rowsCol   *scene.Node
	// rows 是弹层显示行（组标题/选项）；键盘高亮与窗口化下标都按显示行
	// 计（antd rc-select flattenOptions 语义，组标题占位但不参与导航）。
	rows []acRow
}

// acRow 是弹层显示行：组标题（group=true，无交互）或选项。
type acRow struct {
	group bool
	label string
	opt   AutoCompleteOption
}

// acFlatten 把过滤后的选项扁平化为显示行：连续相同 Group 插入一个组标题。
func acFlatten(items []AutoCompleteOption) []acRow {
	rows := make([]acRow, 0, len(items)+4)
	prev := ""
	for _, o := range items {
		if o.Group != "" && o.Group != prev {
			rows = append(rows, acRow{group: true, label: o.Group})
		}
		prev = o.Group
		label := o.Label
		if label == "" {
			label = o.Value
		}
		rows = append(rows, acRow{label: label, opt: o})
	}
	return rows
}

// NewAutoComplete 创建自动完成（suggestions 生成 label=value 选项）。
func NewAutoComplete(suggestions []string) *AutoComplete {
	opts := make([]AutoCompleteOption, len(suggestions))
	for i, s := range suggestions {
		opts[i] = AutoCompleteOption{Label: s, Value: s}
	}
	return &AutoComplete{Options: opts, Width: 240, Size: ui.SizeMedium}
}

// IsOpen 返回浮层逻辑是否打开（antd open 状态）。
func (a *AutoComplete) IsOpen() bool { return a.open }

// Items 返回当前浮层候选（诊断/探针用；未开层时为空）。
func (a *AutoComplete) Items() []AutoCompleteOption { return a.items }

// Focus 把焦点移到输入框（antd 方法 focus()）：焦点管理器 + 平台输入法
// 绑定同步，供外部按钮等组合控件在动作后归还焦点（Input.Search 点搜索
// 回焦输入框的官方行为）。
func (a *AutoComplete) Focus() {
	if a.input == nil || a.Disabled || a.buildCtx == nil {
		return
	}
	ctx := a.buildCtx
	if ctx.Focus != nil {
		ctx.Focus.Focus(a.input.FocusNode())
	}
	if ctx.TextInput != nil && !a.input.ReadOnly {
		ctx.TextInput.Focus(input.TextInputClientOf(a.input.Editor()), a.input.inputType())
	}
	a.input.MarkDirty()
}

// filtered 返回当前候选（antd useFilterOptions 语义：空搜索或 nil 过滤器
// 原样返回；禁用项照常参与）。
func (a *AutoComplete) filtered() []AutoCompleteOption {
	if a.FilterOption == nil || a.Value == "" || len(a.Options) == 0 {
		return a.Options
	}
	out := make([]AutoCompleteOption, 0, len(a.Options))
	for _, o := range a.Options {
		if a.FilterOption(a.Value, o) {
			out = append(out, o)
		}
	}
	return out
}

// Build 实现 ui.Widget。
func (a *AutoComplete) Build(ctx *ui.BuildContext) *scene.Node {
	if a.input == nil {
		a.input = NewInput("")
	}
	w := a.Width
	if w <= 0 {
		w = 240
	}
	// 高度按 Size 度量（ui.Size 零值=Small：构造缺省 Medium 已在上层兜底，
	// NewInput 的 32 固定高会盖掉 large/small，这里显式同步）。
	if a.input.syncHostProps(hostInputProps{
		width: w, height: ui.MetricsFor(ctx.ThemeOr(), a.Size).Height,
		placeholder: a.Placeholder, keepPlaceholder: true,
		disabled: a.Disabled, allowClear: a.AllowClear, hitLabel: a.HitLabel,
		size: a.Size, variant: a.Variant, status: a.Status,
		fbIcon: a.formFeedbackIcon, fbColor: a.formFeedbackColor, fbSpin: a.formFeedbackSpin,
	}) {
		a.input.MarkDirty()
	}
	// 重建时放弃临时回填显示，恢复提交值（否则 Value→编辑器同步会把
	// 回填文本当成用户输入写进 Value）。
	if a.backfillActive {
		a.applying = true
		a.input.Editor().SetValue(inputEditing(a.Value))
		a.applying = false
		a.backfillActive = false
	}
	a.input.Value = a.Value
	a.input.OnChanged = func(s string) {
		if a.applying {
			return
		}
		if s == a.Value {
			// 光标/选区等非文本变更也会走编辑回调；antd onChange 只在
			// input 值真变化时触发——文本没变一律忽略。
			return
		}
		wasClearing := a.clearing
		a.clearing = false
		a.backfillActive = false
		prev := a.Value
		a.Value = s
		if a.AllowClear && (prev == "") != (s == "") {
			// 空↔非空切换会改变清除图标可见性：重建同步（Input 的
			// 原地刷新只画文本，不重算 showClear）；未开 AllowClear 无需。
			a.MarkDirty()
		}
		if a.OnChanged != nil {
			a.OnChanged(s)
		}
		a.formNotifyChange()
		if a.OnSearch != nil {
			a.OnSearch(s)
		}
		// 键入开层；清除不开层（antd clear 走 effect 搜索，不触发 toggle）。
		if !a.open && !a.Disabled && !wasClearing {
			a.setOpen(true)
		}
		if a.open {
			a.present(ctx)
		}
	}
	a.input.OnPointerDown = func() {
		// 点击开层；开着再点不关（antd combobox 特例）。
		if a.Disabled || a.open {
			return
		}
		a.setOpen(true)
		a.present(ctx)
	}
	a.input.OnClear = func() {
		a.clearing = true
		if a.OnClear != nil {
			a.OnClear()
		}
	}
	a.input.OnKey = func(ev *input.KeyEvent) bool {
		return a.handleKey(ctx, ev)
	}
	a.buildCtx = ctx
	n := ctx.Build(a.input)
	// 只做状态接线，不能走 controlBase.attach：它会用空 Handler 覆盖
	// 同一节点上 Input 已注册的处理器（点击不再聚焦/键盘无输入）。
	a.node = n
	ctx.BindState(a)
	// 重建换节点后重新锚定浮层：旧锚点虽仍 VisibleInTree（overlay 已知
	// 边界），但位置不再随布局更新；在此基础上重新 present 把浮层换到
	// 新节点，避免后续 relayout 用陈旧坐标定位。
	if a.open && ctx.Overlay != nil {
		a.present(ctx)
	}
	return n
}

// setOpen 更新逻辑开合并回调（翻转才触发）。
func (a *AutoComplete) setOpen(open bool) {
	if a.open == open {
		return
	}
	a.open = open
	if a.OnOpenChange != nil {
		a.OnOpenChange(open)
	}
}

// hide 关闭可见浮层；notify 表示走语义关闭（OnOpenChange(false)）。
// 逻辑开不变时（过滤空结果路径）保留列表状态：删回匹配文本可直接续用。
func (a *AutoComplete) hide(ctx *ui.BuildContext, notify bool) {
	if a.handle != 0 && ctx != nil && ctx.Overlay != nil {
		a.replacing = true
		ctx.Overlay.Close(a.handle)
		a.replacing = false
	}
	a.handle = 0
	a.rowNodes, a.list, a.rowsCol = nil, nil, nil
	a.items, a.rows = nil, nil
	a.activeIdx = -1
	if notify && a.open {
		a.setOpen(false)
	}
}

// 弹层列表几何（antd select dropdown：行 32、listHeight 256）。
const (
	acRowH     = float32(32)
	acListMax  = float32(256)
	acOverscan = 2
)

// acWindowStart 计算虚拟窗口首行：滚动偏移换算成行号，向上留 overscan。
func acWindowStart(off float32, n int) int {
	visible := int(acListMax / acRowH)
	count := visible + 2*acOverscan
	start := int(off/acRowH) - acOverscan
	if start < 0 {
		start = 0
	}
	if max := n - count; start > max {
		start = max
	}
	if start < 0 {
		start = 0
	}
	return start
}

// buildRow 物化第 abs 显示行（组标题或选项；窗口内）。
func (a *AutoComplete) buildRow(ctx *ui.BuildContext, th *theme.Data, abs int, width float32) *scene.Node {
	r := a.rows[abs]
	row := scene.Box(scene.BoxSpec{}).SetWidth(width).SetHeight(acRowH)
	row.SetKey(fmt.Sprintf("%s|ac-row|%d|%s", a.instanceKey(), abs, r.label))
	if r.group {
		// 组标题（antd -item-group：fontSizeSM/colorTextDescription，32 高）。
		l := text.LayoutText(r.label, ui.FontOf(th, th.Font.SizeSM), text.Options{})
		t := scene.Text(scene.TextSpec{Src: r.label, Layout: l, Color: th.Color.TextFaint})
		t.SetMargin(geom.InLTRB(12, (acRowH-l.Size.H)/2, 0, 0))
		row.Add(t)
		row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "autocomplete-group"})
		return row
	}
	opt := r.opt
	l := text.LayoutText(r.label, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	fg := th.Color.Text
	if opt.Disabled {
		fg = th.Color.TextPlaceholder
	} else if abs == a.activeIdx {
		row.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.FillHover)})
	}
	t := scene.Text(scene.TextSpec{Src: r.label, Layout: l, Color: fg})
	t.SetMargin(geom.InLTRB(12, (acRowH-l.Size.H)/2, 0, 0))
	row.Add(t)
	if opt.Disabled {
		row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "autocomplete-item-disabled"})
	} else {
		row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "autocomplete-item", Cursor: scene.CursorPointer})
		idx := abs
		if ctx.Input != nil {
			ctx.Input.Set(row, input.Handler{
				// hover 即高亮（antd onMouseMove → setActive；鼠标源不回填）。
				Enter: func(*input.PointerEvent) { a.setActive(ctx, idx, false) },
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					a.pick(ctx, a.rows[idx].opt)
					return true
				},
			})
		}
	}
	return row
}

// acWindowLen 是单屏物化行数（可视 8 行 + 上下 overscan）。
func acWindowLen() int { return int(acListMax/acRowH) + 2*acOverscan }

// fillRows 以第 start 行为窗口首行重建 rowsCol 内容：上下等高占位 +
// 物化 [start, end) 行。rowNodes 与 start 对齐（paintRow 用 winStart 换算）。
func (a *AutoComplete) fillRows(ctx *ui.BuildContext, th *theme.Data, start, end int, innerW float32) {
	a.rowsCol.RemoveAll()
	a.rowNodes = a.rowNodes[:0]
	a.winStart = start
	n := len(a.rows)
	if start > 0 {
		a.rowsCol.Add(scene.Box(scene.BoxSpec{}).SetWidth(innerW).SetHeight(float32(start) * acRowH))
	}
	for i := start; i < end; i++ {
		row := a.buildRow(ctx, th, i, innerW)
		a.rowsCol.Add(row)
		a.rowNodes = append(a.rowNodes, row)
	}
	if end < n {
		a.rowsCol.Add(scene.Box(scene.BoxSpec{}).SetWidth(innerW).SetHeight(float32(n-end) * acRowH))
	}
}

// rebuildWindow 按当前 scrollOff 重排虚拟窗口（滚动回调路径；原地）。
func (a *AutoComplete) rebuildWindow() {
	if a.rowsCol == nil || a.curCtx == nil || a.curTh == nil {
		return
	}
	innerW := a.input.Width - 8
	if innerW <= 0 {
		innerW = 232
	}
	start := acWindowStart(a.scrollOff, len(a.rows))
	end := start + acWindowLen()
	if end > len(a.rows) {
		end = len(a.rows)
	}
	a.fillRows(a.curCtx, a.curTh, start, end, innerW)
	a.rowsCol.MarkNeedsLayout()
	if a.curCtx.RequestFrame != nil {
		a.curCtx.RequestFrame()
	}
}

// onListScroll 是 Scroll.OnScroll 回调：偏移变化后重排虚拟窗口。
func (a *AutoComplete) onListScroll(off float32) {
	if off == a.scrollOff {
		return
	}
	a.scrollOff = off
	a.rebuildWindow()
}

// acOptionsEqual 判断两次过滤结果是否同一组选项（决定能否只挪高亮不重建）。
func acOptionsEqual(a, b []AutoCompleteOption) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// present 按当前过滤结果重建并展示浮层（关旧开新；高亮按 antd 规则归位）。
func (a *AutoComplete) present(ctx *ui.BuildContext) {
	if ctx == nil || ctx.Overlay == nil || a.input == nil || a.input.node == nil {
		return
	}
	if a.Disabled || !a.open {
		return
	}
	items := a.filtered()
	th := ctx.ThemeOr()
	w := a.input.Width
	if w <= 0 {
		w = 240
	}
	popupW := w
	if a.PopupWidth > popupW {
		popupW = a.PopupWidth
	}
	innerW := popupW - 8
	if a.handle != 0 && a.rowsCol != nil && a.curAnchor == a.input.node &&
		a.curTh == th && a.curW == innerW && acOptionsEqual(a.items, items) {
		// 过滤/主题/宽度都没变（如缺省不过滤下继续键入）：只归位高亮，
		// 不重建浮层。antd 的 [open, searchValue] effect 语义——搜索变化
		// 即重设活动项。
		a.items = items
		a.setActive(ctx, a.initialActive(), false)
		return
	}
	a.items = items
	if len(items) == 0 && a.NotFoundContent == "" {
		// 空结果不显示浮层（官方 FAQ），逻辑开保持不变。
		a.hide(ctx, false)
		return
	}
	a.curTh = th
	a.curCtx = ctx
	a.curW = innerW
	a.curAnchor = a.input.node
	a.rows = acFlatten(items)
	a.activeIdx = a.initialActive()

	a.replacing = true
	if a.handle != 0 {
		ctx.Overlay.Close(a.handle)
		a.handle = 0
	}
	a.replacing = false
	a.handle = ctx.Overlay.Show(overlay.Entry{
		Offset:    geom.Pt(0, 4),
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(a.input.node),
		Placement: overlay.PlacementBottomStart,
		Size:      geom.Size{W: popupW, H: float32(len(a.rows))*acRowH + 8},
		// 点击浮层外或按 Esc 关闭；锚点（输入框）随重建消失时关闭。
		// KeepAnchor：点击输入框本身不判外部（antd combobox 触发区属于
		// 浮层交互域，点击保持展开）。
		Dismiss: overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor |
			overlay.DismissEsc | overlay.DismissAnchorGone,
		Tag: "autocomplete",
		OnClose: func() {
			a.handle = 0
			if a.replacing {
				return
			}
			a.rowNodes, a.list, a.rowsCol = nil, nil, nil
			a.items, a.rows = nil, nil
			a.curAnchor = nil
			a.panelCtx = nil
			a.winStart, a.scrollOff = 0, 0
			a.restoreBackfill()
			if a.open {
				a.setOpen(false)
			}
		},
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			a.panelCtx = sc
			return a.buildPopup(sc, th, items, popupW, innerW)
		},
	})
}

// buildPopup 构建浮层内容（按 activeIdx 渲染行底；槽位重建路径）。
func (a *AutoComplete) buildPopup(ctx *ui.BuildContext, th *theme.Data, items []AutoCompleteOption, popupW, innerW float32) *scene.Node {
	contentH := float32(len(a.rows)) * acRowH
	a.list = nil
	a.rowsCol = nil
	a.winStart = 0
	a.rowNodes = nil
	var body *scene.Node
	switch {
	case len(items) == 0:
		// NotFoundContent 空态行（antd -item-empty：5·12 内距/禁用文字色）。
		rowsCol := scene.Flex(scene.Vertical, 0).SetWidth(innerW)
		l := text.LayoutText(a.NotFoundContent, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		t := scene.Text(scene.TextSpec{Src: a.NotFoundContent, Layout: l, Color: th.Color.TextPlaceholder})
		t.SetMargin(geom.InLTRB(12, (acRowH-l.Size.H)/2, 0, 0))
		row := scene.Box(scene.BoxSpec{}).SetWidth(innerW).SetHeight(acRowH)
		row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "autocomplete-empty"})
		row.Add(t)
		rowsCol.Add(row)
		contentH = acRowH
		body = rowsCol
	case contentH > acListMax:
		// 窗口化列表（antd rc-virtual-list 同款）：只物化可视区 + overscan，
		// 上下等高占位保持总高；滚动经 Scroll.OnScroll 原地重排窗口。
		if a.activeIdx >= 0 {
			a.scrollOff = a.scrollOffsetFor(a.activeIdx, acListMax)
		} else if a.scrollOff > contentH-acListMax {
			a.scrollOff = contentH - acListMax
		}
		if a.scrollOff < 0 {
			a.scrollOff = 0
		}
		a.rowsCol = scene.Flex(scene.Vertical, 0).SetWidth(innerW)
		start := acWindowStart(a.scrollOff, len(a.rows))
		end := start + acWindowLen()
		if end > len(a.rows) {
			end = len(a.rows)
		}
		a.fillRows(ctx, th, start, end, innerW)
		list := &Scroll{Axis: scene.Vertical, Width: innerW, Height: acListMax,
			Child:    nodeFn(func(*ui.BuildContext) *scene.Node { return a.rowsCol }),
			OnScroll: func(off float32) { a.onListScroll(off) }}
		list.Offset = a.scrollOff
		a.list = list
		body = ctx.Build(list)
		a.scrollOff = list.Offset // Build 会按真实量程钳制
		contentH = acListMax
	default:
		a.rowsCol = scene.Flex(scene.Vertical, 0).SetWidth(innerW)
		a.fillRows(ctx, th, 0, len(a.rows), innerW)
		body = a.rowsCol
	}
	_ = contentH

	elev := th.ElevationAt(1)
	col := scene.Flex(scene.Vertical, 0).SetWidth(popupW)
	col.SetPadding(geom.InLTRB(4, 4, 4, 4))
	col.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Radius: th.Radius.LG,
		Shadow: &scene.ShadowSpec{Dx: elev.Dx, Dy: elev.Dy, Blur: elev.Blur, Color: elev.Color},
	})
	col.Add(body)
	return col
}

// initialActive 活动项归位（rc OptionList 两个 effect 的合并语义）：
// 有提交值时高亮 Value 前缀匹配项（startsWith 大小写敏感）；否则
// DefaultActiveFirstOption 时高亮首个可用项；缺省无高亮。组标题行不参与。
func (a *AutoComplete) initialActive() int {
	idx := -1
	if a.DefaultActiveFirstOption {
		for i, r := range a.rows {
			if !r.group && !r.opt.Disabled {
				idx = i
				break
			}
		}
	}
	if a.Value != "" {
		for i, r := range a.rows {
			if !r.group && strings.HasPrefix(r.opt.Value, a.Value) {
				idx = i
				break
			}
		}
	}
	return idx
}

// handleKey 键盘导航（Input.OnKey 外置钩子；打开时优先消费）。
func (a *AutoComplete) handleKey(ctx *ui.BuildContext, ev *input.KeyEvent) bool {
	if ev == nil || ev.Kind == input.KeyUp || a.Disabled {
		return false
	}
	switch ev.Code {
	case input.CodeDown, input.CodeUp:
		if !a.open {
			// 关闭态只开层（antd 同一事件内不移动高亮），光标照动。
			a.setOpen(true)
			a.present(ctx)
			return false
		}
		delta := 1
		if ev.Code == input.CodeUp {
			delta = -1
		}
		a.moveActive(ctx, delta)
		return true
	case input.CodeEnter:
		if !a.open {
			a.setOpen(true)
			a.present(ctx)
			return true
		}
		a.commitActive(ctx)
		return true
	case input.CodeTab:
		if !a.open {
			return false
		}
		a.commitActive(ctx)
		return true
	}
	return false
}

// moveActive 环绕移动（rc getEnabledActiveIndex：跳过组标题与禁用项；
// ↑ 从无高亮起始=倒数第二的官方 quirk 照抄，分母含组标题行——与 rc
// flattenOptions 的下标口径一致）。
func (a *AutoComplete) moveActive(ctx *ui.BuildContext, delta int) {
	n := len(a.rows)
	if n == 0 {
		return
	}
	from := a.activeIdx + delta
	for i := 0; i < n; i++ {
		cur := ((from+i*delta)%n + n) % n
		if r := a.rows[cur]; !r.group && !r.opt.Disabled {
			a.setActive(ctx, cur, true)
			return
		}
	}
}

// commitActive Enter/Tab：有高亮选中；无高亮直接关层（antd）。
func (a *AutoComplete) commitActive(ctx *ui.BuildContext) {
	if a.activeIdx >= 0 && a.activeIdx < len(a.rows) {
		if r := a.rows[a.activeIdx]; !r.group && !r.opt.Disabled {
			a.pick(ctx, r.opt)
			return
		}
	}
	a.hide(ctx, true)
	a.restoreBackfill()
}

// setActive 高亮迁移（刷新浮层 Slot 由 Build 按 activeIdx 渲染行底）。
// 窗口外的旧/新行无需绘制：滚入由 ScrollTo → rebuildWindow 一并完成。
func (a *AutoComplete) setActive(ctx *ui.BuildContext, idx int, keyboard bool) {
	old := a.activeIdx
	if old == idx {
		return
	}
	a.activeIdx = idx
	if a.panelCtx != nil && a.panelCtx.InSlot() {
		a.panelCtx.RefreshSlot()
	} else if a.curCtx != nil && a.curCtx.Overlay != nil && a.handle != 0 {
		// 无槽位宿主（独立 overlay 单测）：同步重建浮层内容。
		a.curCtx.Overlay.Refresh(a.handle)
	}
	if a.list != nil && idx >= 0 {
		if off := a.scrollOffsetFor(idx, a.list.Height); off != a.scrollOff {
			a.list.ScrollTo(off) // OnScroll → rebuildWindow（含高亮底）
		}
	}
	if keyboard && a.Backfill && idx >= 0 && idx < len(a.rows) {
		a.backfill(a.rows[idx].opt.Value)
	}
}

// scrollOffsetFor 最小滚动量：让第 idx 行完整落在视口 [0,viewH]。
func (a *AutoComplete) scrollOffsetFor(idx int, viewH float32) float32 {
	off := a.scrollOff
	top := float32(idx) * acRowH
	if top < off {
		off = top
	}
	if top+acRowH > off+viewH {
		off = top + acRowH - viewH
	}
	if off < 0 {
		off = 0
	}
	return off
}

// backfill 键盘移动时的临时回填（不改 Value、不触发编辑回调）。
func (a *AutoComplete) backfill(v string) {
	if a.input == nil {
		return
	}
	a.applying = true
	a.input.Editor().SetValue(inputEditing(v))
	a.applying = false
	a.backfillActive = true
}

// restoreBackfill 复原回填前的提交值显示。
func (a *AutoComplete) restoreBackfill() {
	if !a.backfillActive || a.input == nil {
		return
	}
	a.backfillActive = false
	a.applying = true
	a.input.Editor().SetValue(inputEditing(a.Value))
	a.applying = false
}

// pick 选中选项：回填 Value、回调（OnChanged 先于 OnSelect）、关层。
func (a *AutoComplete) pick(ctx *ui.BuildContext, opt AutoCompleteOption) {
	if opt.Disabled {
		return
	}
	changed := a.Value != opt.Value
	a.Value = opt.Value
	a.input.Value = opt.Value
	a.applying = true
	a.input.Editor().SetValue(inputEditing(opt.Value))
	a.applying = false
	a.backfillActive = false
	a.MarkDirty()
	if changed && a.OnChanged != nil {
		a.OnChanged(opt.Value)
	}
	if changed {
		a.formNotifyChange()
	}
	if a.OnSelect != nil {
		a.OnSelect(opt.Value, opt)
	}
	a.hide(ctx, true)
}

// inputEditing 构造编辑值（光标在末尾）。
func inputEditing(s string) input.EditingValue {
	return input.EditingValue{Text: s, Selection: input.RangeAt(input.RuneLen(s))}
}
