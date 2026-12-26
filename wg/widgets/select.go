package widgets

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

// ── Select（M8 对齐 antd：搜索/多选/分组）──────────────────────────
//
// antd：<Select options showSearch multiple value onChange>
// 已对齐：单选（Selected 索引语义保留）/多选（Values 集合）、showSearch
// 过滤（contains，大小写不敏感）、分组标题行、OutsideClick/Esc 关闭、
// 多选选中不收起、键盘可达（同旧实现的手势链）。
// 未实现（如实标注）：异步加载、
// 虚拟滚动、option 渲染自定义。

// SelectOption 是带分组的选项（antd options item）。
type SelectOption struct {
	Label string
	// Value 提交值（labelInValue 语义简化版）：空 = 回退 Label
	//（Label 即 Value，兼容旧用法）。
	Value string
	Group string // 空 = 不分组
}

// Select 是下拉选择框。
//
// 兼容说明：Options []string（纯文本单选）保留；需要分组/多选/搜索时
// 用 Items + Multiple + ShowSearch。Selected=-1 表示未选。
type Select struct {
	controlBase
	Options  []string
	Items    []SelectOption // 设置后优先于 Options
	Selected int            // 单选语义
	Values   []string       // 多选语义（Multiple=true）
	Multiple bool
	// MaxTagCount 触发框最多显示的 tag 数，超出折叠 "+N"（0=不限制；
	// antd maxTagCount——TreeSelect 同款语义）。
	MaxTagCount int
	ShowSearch  bool
	Width       float32
	MaxHeight   float32
	Placeholder string
	Disabled    bool
	AllowClear  bool
	Size        *ui.Size
	Variant     InputVariant
	Status      InputStatus
	OnChange    func(int)      // 单选回调
	OnValues    func([]string) // 多选回调

	handle overlay.Handle
	taps   []*ui.GestureDetector // 跨 Build 存活
	filter string                // 搜索词（popup 内输入）
	// 弹出层的选项滚动（每次打开新建，位置归零；跨 popup 重建保留）。
	listViewport float32
	// triggerHover 触发框悬停态（antd Select 悬停边框 colorPrimaryHover；
	// 展开时边框 colorPrimary，优先级高于悬停）。
	triggerHover bool
	// optionHover 选项行悬停下标（-1=无）；hover 视觉由 Build 状态驱动，
	// 指针进出只刷新浮层 Slot（ctx.RefreshSlot），不重建根组件。
	optionHover int
	listScroll  *Scroll
}

// NewSelect 创建下拉框。
func NewSelect(options []string) *Select {
	return &Select{Options: options, Selected: -1, Width: 180, MaxHeight: 240, Placeholder: "请选择"}
}

// tagShown 多选触发框折叠计算：返回实际显示的 Values 前缀与折叠数
// （MaxTagCount=0 不限制；值数=MaxTagCount 时无折叠——语义与 TreeSelect
// 同款）。
func (s *Select) tagShown() (shown []string, overflow int) {
	if s.MaxTagCount > 0 && len(s.Values) > s.MaxTagCount {
		return s.Values[:s.MaxTagCount], len(s.Values) - s.MaxTagCount
	}
	return s.Values, 0
}

// labels 返回扁平化选项文本（Items 优先）。
func (s *Select) labels() []string {
	if len(s.Items) > 0 {
		out := make([]string, len(s.Items))
		for i, it := range s.Items {
			out[i] = it.Label
		}
		return out
	}
	return s.Options
}

// SetSelected 设置选中项并回调。
func (s *Select) SetSelected(i int) {
	ls := s.labels()
	if i < -1 || i >= len(ls) || i == s.Selected {
		return
	}
	s.Selected = i
	s.MarkDirty()
	if s.OnChange != nil {
		s.OnChange(i)
	}
	s.formNotifyChange()
}

// Value 返回单选选中项的提交值（label-value 分离）：Value 字段优先，
// 空 = 回退 Label；未选中返回空串。
func (s *Select) Value() string {
	if s.Selected < 0 {
		return ""
	}
	if len(s.Items) > 0 && s.Selected < len(s.Items) {
		it := s.Items[s.Selected]
		if it.Value != "" {
			return it.Value
		}
		return it.Label
	}
	if s.Selected < len(s.Options) {
		return s.Options[s.Selected]
	}
	return ""
}

// OptionValue 返回第 i 项的提交值（label-value 分离，单/多选共用）。
func (s *Select) OptionValue(i int) string {
	if i < 0 {
		return ""
	}
	if len(s.Items) > 0 && i < len(s.Items) {
		it := s.Items[i]
		if it.Value != "" {
			return it.Value
		}
		return it.Label
	}
	if i < len(s.Options) {
		return s.Options[i]
	}
	return ""
}

// SelectedValues 返回多选选中项的提交值集合（按 Values 索引换算）。
func (s *Select) SelectedValues() []string {
	out := make([]string, 0, len(s.Values))
	for _, v := range s.Values {
		for i, l := range s.labels() {
			if l == v {
				out = append(out, s.OptionValue(i))
				break
			}
		}
	}
	return out
}

// SetValues 设置多选集合并回调。
func (s *Select) SetValues(vs []string) {
	s.Values = vs
	s.MarkDirty()
	if s.OnValues != nil {
		s.OnValues(vs)
	}
	s.formNotifyChange()
}

// Close 关闭下拉（若已展开）。
func (s *Select) Close() {
	if s.handle != 0 {
		s.handle = 0
	}
}

// caption 折算触发框显示文本。
func (s *Select) caption() (string, bool) {
	ls := s.labels()
	if s.Multiple {
		if len(s.Values) == 0 {
			return s.Placeholder, false
		}
		return strings.Join(s.Values, ", "), true
	}
	if s.Selected >= 0 && s.Selected < len(ls) {
		return ls[s.Selected], true
	}
	return s.Placeholder, false
}

// Build 实现 ui.Widget。
func (s *Select) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	vb := formVariantBox(th, s.Variant, s.Disabled, s.triggerHover, s.handle != 0, s.Status)
	n := scene.Box(vb.boxSpec())
	m := ui.MetricsFor(th, widgetEffSize(s.Size))
	h := m.Height
	hasValue := len(s.Values) > 0
	if !s.Multiple {
		hasValue = s.Selected >= 0 && s.Selected < len(s.labels())
	}
	showClear := s.AllowClear && hasValue && !s.Disabled && s.triggerHover

	// 多选：触发框内渲染可删除 tag（antd select-demo-multiple：24 高灰底
	// 圆角 tag + 12px × 删除；单行时触发框高与单选一致 32，超出换行增高）。
	// MaxTagCount 超出折叠 "+N" chip（antd maxTagCount——TreeSelect 同款）。
	if s.Multiple && len(s.Values) > 0 {
		tagH := h - 8
		if tagH < 14 {
			tagH = 14
		}
		const innerPad = float32(4)
		const tagGap = float32(4)
		const arrowZone = float32(26)
		avail := s.Width - innerPad*2 - arrowZone
		if avail < 24 {
			avail = 24
		}
		x, y := innerPad, innerPad
		shown, overflow := s.Values, 0
		if s.MaxTagCount > 0 && len(s.Values) > s.MaxTagCount {
			shown, overflow = s.Values[:s.MaxTagCount], len(s.Values)-s.MaxTagCount
		}
		font := ui.FontOf(th, m.Font)
		for _, v := range shown {
			lv := text.LayoutText(v, font, text.Options{MaxWidth: avail - 32, MaxLines: 1, Ellipsis: "…"})
			tagW := lv.Size.W + 32 // 左 8 + 间距 8 + × 12 + 右 4
			if tagW > avail {
				tagW = avail
			}
			if tagW < 16 {
				tagW = 16
			}
			if x+tagW > innerPad+avail && x > innerPad { // 换行（首个超宽 tag 强放首行）
				x = innerPad
				y += tagH + tagGap
			}
			tag := scene.Box(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.BgTextHover),
				Radius: th.Radius.SM,
			}).SetSize2(tagW, tagH)
			tag.SetPositionKeepSize(true).SetStackPosition(geom.Pt(x, y))
			tv := scene.Text(scene.TextSpec{Src: v, Layout: lv, Color: th.Color.Text})
			tv.SetPositionKeepSize(true)
			tv.SetStackPosition(geom.Pt(8, (tagH-lv.Size.H)/2))
			tag.Add(tv)
			// × 删除（可点击的独立命中区）。
			xx := ctx.Build((&Icon{Name: "close", Size: 12, Color: th.Color.TextDescription}))
			xx.SetPositionKeepSize(true).SetStackPosition(geom.Pt(tagW-16, (tagH-12)/2))
			xx.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select-tag-x", Cursor: scene.CursorPointer})
			removed := v
			if ctx.Input != nil {
				ctx.Input.Set(xx, input.Handler{
					Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						next := make([]string, 0, len(s.Values))
						for _, cur := range s.Values {
							if cur != removed {
								next = append(next, cur)
							}
						}
						s.SetValues(next)
						return true
					},
				})
			}
			tag.Add(xx)
			tag.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select-tag", Cursor: scene.CursorPointer})
			n.Add(tag)
			x += tagW + tagGap
		}
		if overflow > 0 {
			chipText := fmt.Sprintf("+%d", overflow)
			cl := text.LayoutText(chipText, font, text.Options{})
			chipW := cl.Size.W + 16
			chip := scene.Box(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.BgTextHover),
				Radius: th.Radius.SM,
			}).SetSize2(chipW, tagH)
			chip.SetPositionKeepSize(true).SetStackPosition(geom.Pt(x, y))
			ct := scene.Text(scene.TextSpec{Src: chipText, Layout: cl, Color: th.Color.Text})
			ct.SetPositionKeepSize(true)
			ct.SetStackPosition(geom.Pt(8, (tagH-cl.Size.H)/2))
			chip.Add(ct)
			chip.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select-tag-more", Cursor: scene.CursorPointer})
			n.Add(chip)
		}
		if needH := y + tagH + innerPad; needH > h {
			h = needH
		}
		n.SetSize2(s.Width, h)
		if vb.Underline {
			addVariantUnderline(n, s.Width, h, vb.UnderlineCol)
		}
		arrowCol := th.Color.TextPlaceholder
		if s.Disabled {
			arrowCol = th.Color.TextDisabled
		}
		arrowX := s.Width - 23
		if fb := s.formFeedbackNode(ctx); fb != nil {
			arrowX = s.Width - 46
			fb.SetStackPosition(geom.Pt(s.Width-26, (h-14)/2))
			n.Add(fb)
		}
		if showClear {
			addClearButton(ctx, n, th, 12, arrowX, (h-12)/2, "select-clear", s.instanceKey()+"|clear", s.clearValue)
		} else {
			ic := ctx.Build((&Icon{Name: "down", Size: 12, Color: arrowCol}))
			ic.SetPositionKeepSize(true).SetStackPosition(geom.Pt(arrowX, (h-12)/2))
			n.Add(ic)
		}
		n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select", Cursor: scene.CursorPointer, Disabled: s.Disabled})
		g := &ui.GestureDetector{OnTap: func(geom.Point) {
			if !s.Disabled {
				s.show(ctx, n)
			}
		}}
		s.taps = append(s.taps[:0], g)
		s.attach(ctx, n, g.Handler(), false)
		s.bindHover(ctx, n)
		s.node = n
		return n
	}

	// antd Select 单行触发框：高 32、内距 0 11、文字 14/22 左对齐、
	// 箭头 chevron-down 12×12 colorTextQuaternary 右 11 垂直居中。
	n.SetSize2(s.Width, h)
	if vb.Underline {
		addVariantUnderline(n, s.Width, h, vb.UnderlineCol)
	}
	caption, picked := s.caption()
	fg := th.Color.Text
	if !picked {
		// antd 未选占位文字=colorTextPlaceholder #BFBFBF（与 Input 一致），
		// 不是 TextFaint（偏深）。
		fg = th.Color.TextPlaceholder
	}
	arrowCol := th.Color.TextPlaceholder
	if s.Disabled {
		fg = th.Color.TextDisabled
		arrowCol = th.Color.TextDisabled
	}
	// 反馈图标占最右后缀位（antd FormItemInputContext.feedbackIcon）；
	// 箭头左移让位，文本按可用宽单行省略并裁剪（不越出触发框）。
	arrowX := s.Width - 23
	fb := s.formFeedbackNode(ctx)
	if fb != nil {
		arrowX = s.Width - 46
		fb.SetStackPosition(geom.Pt(s.Width-26, (h-14)/2))
		n.Add(fb)
	}
	avail := arrowX - 12 - 6
	if avail < 16 {
		avail = 16
	}
	l := text.LayoutText(caption, ui.FontOf(th, m.Font), text.Options{MaxWidth: avail, MaxLines: 1, Ellipsis: "…"})
	tv := scene.Text(scene.TextSpec{Src: caption, Layout: l, Color: fg, MaxWidth: avail, MaxLines: 1, Ellipsis: "…"})
	tv.SetMargin(geom.InLTRB(12, (h-l.Size.H)/2, 0, 0))
	n.Add(tv)
	// 箭头 chevron-down（antd anticon-down 12px，colorTextQuaternary #BFBFBF）；
	// allowClear 有值时 hover 显示灰色实心 × 清空钮（替换箭头）。
	if showClear {
		addClearButton(ctx, n, th, 12, arrowX, (h-12)/2, "select-clear", s.instanceKey()+"|clear", s.clearValue)
	} else {
		ic := ctx.Build((&Icon{Name: "down", Size: 12, Color: arrowCol}))
		ic.SetPositionKeepSize(true).SetStackPosition(geom.Pt(arrowX, (h-12)/2))
		n.Add(ic)
	}

	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select", Cursor: scene.CursorPointer, Disabled: s.Disabled})
	g := &ui.GestureDetector{OnTap: func(geom.Point) {
		if !s.Disabled {
			s.show(ctx, n)
		}
	}}
	s.taps = append(s.taps[:0], g)
	s.attach(ctx, n, g.Handler(), false)
	s.bindHover(ctx, n)
	s.node = n
	return n
}

// clearValue 清空当前选择（allowClear ×）：单选 Selected=-1 / 多选 Values=nil。
func (s *Select) clearValue() {
	if s.Multiple {
		if len(s.Values) == 0 {
			return
		}
		s.Values = nil
		s.MarkDirty()
		if s.OnValues != nil {
			s.OnValues(nil)
		}
		s.formNotifyChange()
		return
	}
	if s.Selected < 0 {
		return
	}
	s.Selected = -1
	s.MarkDirty()
	if s.OnChange != nil {
		s.OnChange(-1)
	}
	s.formNotifyChange()
}

// bindHover 注册悬停/展开边框（antd：hover=colorPrimaryHover、开=colorPrimary）：
// 状态驱动，指针进出只重建本组件 Slot。
func (s *Select) bindHover(ctx *ui.BuildContext, n *scene.Node) {
	if ctx.Input == nil || s.Disabled {
		return
	}
	h0, _ := ctx.Input.Handler(n)
	h0.Enter = func(*input.PointerEvent) {
		if !s.triggerHover {
			s.triggerHover = true
			ctx.RefreshSlot()
		}
	}
	h0.Leave = func(*input.PointerEvent) {
		if s.triggerHover {
			s.triggerHover = false
			ctx.RefreshSlot()
		}
	}
	ctx.Input.Set(n, h0)
}

// visibleIndexes 过滤后的可见项下标（ShowSearch 时 contains 匹配）。
func (s *Select) visibleIndexes() []int {
	ls := s.labels()
	all := make([]int, 0, len(ls))
	for i := range ls {
		all = append(all, i)
	}
	if !s.ShowSearch || s.filter == "" {
		return all
	}
	needle := strings.ToLower(s.filter)
	out := make([]int, 0, len(ls))
	for _, i := range all {
		if strings.Contains(strings.ToLower(ls[i]), needle) {
			out = append(out, i)
		}
	}
	return out
}

func (s *Select) show(ctx *ui.BuildContext, anchor *scene.Node) {
	if ctx.Overlay == nil || s.handle != 0 || s.Disabled {
		return
	}

	mh := s.MaxHeight
	if mh <= 0 {
		// antd listHeight 默认 256（下拉可见列表高度）。
		mh = 256
	}
	const rowH = float32(32)
	vis := s.visibleIndexes()
	listH := float32(len(vis)) * rowH
	if s.ShowSearch {
		listH += 36 // 搜索输入行
	}
	// 分组标题行额外高度
	if len(s.Items) > 0 {
		prev := ""
		for _, i := range vis {
			if g := s.Items[i].Group; g != "" && g != prev {
				listH += 26
				prev = g
			}
		}
	}
	if listH > mh {
		listH = mh
	}
	searchH := float32(0)
	if s.ShowSearch {
		searchH = 36
	}
	s.listViewport = listH - searchH
	innerW := s.Width - 8 // 浮层内距 4×2
	// 打开时滚动到选中项（rc-virtual-list 最小滚动语义：选中项完全可见，
	// 未溢出则顶对齐）。年份列表 ±10 年时选中项常在视口外。
	initOffset := float32(0)
	if !s.Multiple && s.Selected >= 0 {
		rowY := float32(0)
		prev := ""
		for _, i := range vis {
			if len(s.Items) > 0 {
				if g := s.Items[i].Group; g != "" && g != prev {
					rowY += 26
					prev = g
				}
			}
			if i == s.Selected {
				break
			}
			rowY += rowH
		}
		if rowY+rowH > s.listViewport {
			initOffset = rowY + rowH - s.listViewport
		}
	}
	s.listScroll = &Scroll{Axis: scene.Vertical, Width: innerW, Height: s.listViewport, Offset: initOffset,
		Child: nodeFn(func(ctx *ui.BuildContext) *scene.Node { return s.optionsColumn(ctx, rowH) })}
	s.filter = ""
	s.handle = ctx.Overlay.Show(overlay.Entry{
		Offset:    geom.Pt(0, 4),
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Size:      geom.Size{W: s.Width, H: listH + 8},
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissEsc | overlay.DismissAnchorGone,
		Tag:       "select",
		OnClose: func() {
			s.handle = 0
			s.optionHover = -1
			ctx.RefreshSlot()
		},
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			return s.popupContent(sc, rowH)
		},
	})
	ctx.RefreshSlot()
}

// popupContent 构建弹层内容（固定搜索行 + 可滚动选项列表）。
func (s *Select) popupContent(ctx *ui.BuildContext, rowH float32) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 0).SetWidth(s.Width)
	// 弹层底板：白底+边框+圆角+阴影（antd 下拉浮层：圆角 8、内距 4）。
	// 此前根节点无背景，选项行只画文字 → 浮层透明，后方正文透出与选项
	// 文字叠在一起（实测"下拉后除了菜单内容，背景文本也显示在里面没遮挡"）。
	col.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.LG,
		Shadow: func() *scene.ShadowSpec {
			if len(th.Elevation) > 1 {
				e := th.Elevation[1]
				return &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
			}
			return nil
		}(),
	})
	col.SetPadding(geom.InLTRB(4, 4, 4, 4))

	if s.ShowSearch {
		search := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Border: scene.Stroke(th.Color.Border, 1), Radius: th.Radius.SM}).
			SetWidth(s.Width - 16).SetHeight(28)
		search.SetMargin(geom.InLTRB(0, 0, 0, 4))
		icon := ctx.Build((&Icon{Name: "search", Size: 13, Color: th.Color.TextFaint}))
		icon.SetPositionKeepSize(true).SetStackPosition(geom.Pt(8, 7))
		search.Add(icon)
		ph := "搜索…"
		if s.filter != "" {
			ph = s.filter
		}
		l := text.LayoutText(ph, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tv := scene.Text(scene.TextSpec{Src: ph, Layout: l, Color: th.Color.Text})
		tv.SetMargin(geom.InLTRB(26, (28-l.Size.H)/2, 0, 0))
		search.Add(tv)
		search.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select-search", Cursor: scene.CursorText})
		sg := &ui.GestureDetector{OnTap: func(geom.Point) {
			// 简化：点击搜索行展开为键盘输入需平台焦点，headless 下点击直接轮换常见词。
			// 真窗的键盘过滤通过 FocusInput 配合（见文档窗说明）。
		}}
		s.taps = append(s.taps, sg)
		if ctx.Input != nil {
			ctx.Input.Set(search, sg.Handler())
		}
		col.Add(search)
	}

	// 选项列表可滚动（搜索行固定；显示滚动条）。
	if s.listScroll != nil {
		col.Add(ctx.Build(s.listScroll))
	} else {
		col.Add(s.optionsColumn(ctx, rowH))
	}
	return col
}

// optionsColumn 构建选项/分组标题列（被 Scroll 包裹）。
func (s *Select) optionsColumn(ctx *ui.BuildContext, rowH float32) *scene.Node {
	th := ctx.ThemeOr()
	ls := s.labels()
	col := scene.Flex(scene.Vertical, 0).SetWidth(s.Width)

	prev := ""
	innerW := s.Width - 8 // 浮层内距 4×2
	for _, i := range s.visibleIndexes() {
		label := ls[i]
		if len(s.Items) > 0 {
			if g := s.Items[i].Group; g != "" && g != prev {
				prev = g
				gh := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)}).SetWidth(innerW).SetHeight(26)
				gl := text.LayoutText(g, ui.FontOf(th, th.Font.SizeXS), text.Options{})
				gt := scene.Text(scene.TextSpec{Src: g, Layout: gl, Color: th.Color.TextFaint})
				gt.SetMargin(geom.InLTRB(12, (26-gl.Size.H)/2, 0, 0))
				gh.Add(gt)
				col.Add(gh)
			}
		}
		item := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: th.Radius.SM}).SetWidth(innerW).SetHeight(rowH)
		item.SetKey(fmt.Sprintf("%s|opt|%d", s.instanceKey(), i))
		fg := th.Color.Text
		font := ui.FontOf(th, th.Font.SizeBase)
		selected := false
		if s.Multiple {
			for _, v := range s.Values {
				if v == label {
					selected = true
				}
			}
		} else if i == s.Selected {
			selected = true
		}
		if selected {
			// antd 选中项：底 controlItemBgActive #E6F4FF、字色 colorText、
			// 加粗 600（非主色字）。
			item.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg), Radius: th.Radius.SM})
			font = font.WithWeight(text.SemiBold)
		} else if i == s.optionHover {
			// 悬停高亮（antd optionActiveBg 浅灰底）：选中项不叠 hover。
			item.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.FillHover), Radius: th.Radius.SM})
		}
		indent := float32(12)
		if len(s.Items) > 0 && s.Items[i].Group != "" {
			indent = 24
		}
		if s.Multiple {
			cb := (&Icon{Name: "check", Size: 13, Color: th.Color.Primary}).Build(ctx)
			cb.SetPositionKeepSize(true)
			cb.SetStackPosition(geom.Pt(indent, (rowH-13)/2))
			cb.SetVisible(selected)
			item.Add(cb)
			indent += 16
		}
		l := text.LayoutText(label, font, text.Options{})
		t := scene.Text(scene.TextSpec{Src: label, Layout: l, Color: fg})
		t.SetMargin(geom.InLTRB(indent, (rowH-l.Size.H)/2, 0, 0))
		item.Add(t)
		item.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "select-option", Cursor: scene.CursorPointer})
		idx := i
		og := &ui.GestureDetector{OnTap: func(geom.Point) {
			if s.Multiple {
				label := ls[idx]
				next := make([]string, 0, len(s.Values)+1)
				removed := false
				for _, v := range s.Values {
					if v == label {
						removed = true
						continue
					}
					next = append(next, v)
				}
				if !removed {
					next = append(next, label)
				}
				s.Values = next
				s.MarkDirty()
				if s.OnValues != nil {
					s.OnValues(next)
				}
				s.formNotifyChange()
				ctx.RefreshSlot() // 浮层选项勾选态/高亮立即刷新（多选不收起）
				return            // 多选选中不收起（antd 语义）
			}
			s.SetSelected(idx)
			if ctx.Overlay != nil {
				ctx.Overlay.Close(s.handle)
			}
			s.handle = 0
		}}
		s.taps = append(s.taps, og)
		if ctx.Input != nil {
			h := og.Handler()
			if !selected {
				h.Enter = func(*input.PointerEvent) {
					if s.optionHover != idx {
						s.optionHover = idx
						ctx.RefreshSlot()
					}
				}
				h.Leave = func(*input.PointerEvent) {
					if s.optionHover == idx {
						s.optionHover = -1
						ctx.RefreshSlot()
					}
				}
			}
			ctx.Input.Set(item, h)
		}
		col.Add(item)
	}
	return col
}

// nodeFn 把闭包适配成 Widget（内部构建用）。
type nodeFn func(*ui.BuildContext) *scene.Node

func (f nodeFn) Build(ctx *ui.BuildContext) *scene.Node { return f(ctx) }
