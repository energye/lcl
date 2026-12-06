package widgets

// ── DatePicker（M12 高级录入）──────────────────────────────────────
//
// antd：<DatePicker value onChange placeholder>
// 本轮（第一轮）：触发框（Input 形态）+ 点击弹日历面板 + 日期格选择
// （6×7 Grid）+ 月切换（‹ ›）。未实现：范围选择/年月面板/禁用日期/
// 时间联动（后续轮）。
//
// 组合复用：Icon（左右箭头）、Grid 布局通道、BandPopup+PlacementBottom
// （Dropdown 同浮层通道）。

import (
	"fmt"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// DatePicker 是日期选择器（面板骨架轮：日/月粒度）。
type DatePicker struct {
	controlBase
	Value        time.Time
	Placeholder  string
	Width        float32
	OnChange     func(t time.Time)
	Disabled     bool
	PlaceholderT string // 面板无值时显示的占位（内部）
	// Range 范围选择模式（antd RangePicker）：双触发框，面板两次点击
	// 选起止（第二击早于第一击自动交换）。
	Range         bool
	Value2        time.Time
	Placeholder2  string
	OnChangeRange func(t1, t2 time.Time)
	// DateCellRender 自定义面板日期格内容（antd cellRender 的"数字+
	// 追加"形态）：非空时该格在日期数字下方渲染返回的 Widget；返回
	// nil = 无自定义内容。每次构建调用（与单元格 Render 同款契约）。
	DateCellRender func(date time.Time) ui.Widget
	// DisabledDate 禁用日期判定（antd disabledDate）：true=该格灰置
	// 不可选（down 吞事件）。
	DisabledDate func(date time.Time) bool
	// ShowTime 启用时间联动（antd showTime）：面板底部追加时/分两列选择，
	// 选日期不关面板，点「确定」才提交并关闭。触发框显示到分钟。
	ShowTime bool
	// HourStep/MinuteStep 时间列步长（antd showTime.hourStep/minuteStep，
	// 0/1 = 每格）。
	HourStep   int
	MinuteStep int
	// OnOk 点「确定」回调（antd onOk，ShowTime 模式下确认时触发）。
	OnOk func()
	// Now 是"当前时间"注入（Calendar.Now 同款可测性）：空则 time.Now。
	// 面板打开时的默认月、"今天"高亮与时间默认值都走它。
	Now func() time.Time
	// rangeStage 范围选择进行到的阶段（0=未开始/已完成，1=已选起待选止）。
	rangeStage int
	// activeEnd 范围+时间联动时的活动端（0=起，1=止）：时间列作用于它，
	// 选日期后自动切换（antd RangePicker showTime 先起后止）。
	activeEnd int

	handle    overlay.Handle
	fb        feedbackHost
	childNode *scene.Node
	viewYear  int // 面板当前年份
	viewMonth int // 面板当前月份（1-12）
	panelOpen bool
	// panelMode 面板模式（antd mode：month 默认 / year 年面板——
	// 点标题切换，年面板点月回 month）。
	panelMode string
	// panelNode/showCtx 浮层面板根与构建 ctx（refreshPanel 原地换
	// 内容用——浮层子树不随根重建）。
	panelNode *scene.Node
	showCtx   *ui.BuildContext
	// okBtn 时间区确定按钮持久实例（Build 内新建会丢按压态）。
	okBtn *Button
}

// NewDatePicker 创建日期选择器（默认当前日期）。
func NewDatePicker() *DatePicker {
	now := time.Now()
	return &DatePicker{Value: now, Placeholder: "请选择日期", PlaceholderT: "请选择日期"}
}

// nowTime 返回注入的当前时间（空则墙钟）。
func (d *DatePicker) nowTime() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Build 实现 ui.Widget：触发框（Input 形态）。
func (d *DatePicker) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(d)
	d.showCtx = ctx
	th := ctx.ThemeOr()
	if d.Range {
		return d.buildRangeTrigger(ctx, th)
	}
	w := d.Width
	if w <= 0 {
		w = 200
	}
	h := ui.MetricsFor(th, ui.SizeMedium).Height
	display := d.displayText(d.Value)
	if d.Value.IsZero() {
		display = d.Placeholder
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	layout := text.LayoutText(display, font, text.Options{})

	n := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.Base,
	}).SetSize2(w, h)
	txtColor := th.Color.Text
	if d.Value.IsZero() {
		txtColor = th.Color.TextPlaceholder
	}
	label := scene.Text(scene.TextSpec{Src: display, Layout: layout, Color: txtColor})
	label.SetMargin(geom.InLTRB(11, (h-layout.Size.H)/2, 0, 0))
	n.Add(label)
	// 右缘日历图标（组合复用 Icon）。
	ic := (&Icon{Name: "calendar", Size: 14, Color: th.Color.TextFaint}).Build(ctx)
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(w-11-14, (h-14)/2))
	n.Add(ic)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-picker", Cursor: scene.CursorPointer, Disabled: d.Disabled})

	if ctx.Input != nil {
		anchor := n
		g := &ui.GestureDetector{OnTap: func(geom.Point) {
			if d.panelOpen {
				d.closePanel(ctx)
				return
			}
			d.openPanel(ctx, anchor, th)
		}}
		ctx.Input.Set(n, g.Handler())
	}
	d.childNode = n
	return n
}

// buildRangeTrigger 构建范围选择双触发框（起框 ~ 止框，antd RangePicker）。
func (d *DatePicker) buildRangeTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	w := d.Width
	if w <= 0 {
		w = 130
	}
	h := ui.MetricsFor(th, ui.SizeMedium).Height
	row := scene.Flex(scene.Horizontal, th.Space.XS).SetCrossAlign(scene.CrossCenter)
	sep := text.LayoutText("~", ui.FontOf(th, th.Font.SizeBase), text.Options{})
	row.Add(scene.Text(scene.TextSpec{Src: "~", Layout: sep, Color: th.Color.TextFaint}))
	for i, seg := range []struct {
		val time.Time
		ph  string
	}{
		{d.Value, d.Placeholder},
		{d.Value2, d.Placeholder2},
	} {
		display := d.displayText(seg.val)
		txtColor := th.Color.Text
		if seg.val.IsZero() {
			// 无值才显示占位；占位未设时按框位兜底（起/止各自的默认文案，
			// 且绝不覆盖已选日期——此前硬编码无条件覆盖是本轮探针抓出的 bug）。
			display = seg.ph
			if display == "" {
				if i == 0 {
					display = "开始日期"
				} else {
					display = "结束日期"
				}
			}
			txtColor = th.Color.TextPlaceholder
		}
		font := ui.FontOf(th, th.Font.SizeBase)
		layout := text.LayoutText(display, font, text.Options{})
		n := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Border: scene.Stroke(th.Color.Border, 1),
			Radius: th.Radius.Base,
		}).SetSize2(w, h)
		label := scene.Text(scene.TextSpec{Src: display, Layout: layout, Color: txtColor})
		label.SetMargin(geom.InLTRB(11, (h-layout.Size.H)/2, 0, 0))
		n.Add(label)
		ic := (&Icon{Name: "calendar", Size: 14, Color: th.Color.TextFaint}).Build(ctx)
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt(w-11-14, (h-14)/2))
		n.Add(ic)
		// 范围双框用全窗唯一标签：页面上常与单选 DatePicker 共存，
		// 撞 "date-picker" 会让审计锚点点到单选实例（本轮真窗实测踩坑）。
		hitLabel := "date-range-end"
		if i == 0 {
			hitLabel = "date-range-start"
		}
		n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			anchor := n
			g := &ui.GestureDetector{OnTap: func(geom.Point) {
				d.openPanel(ctx, anchor, th)
			}}
			ctx.Input.Set(n, g.Handler())
		}
		row.Add(n)
	}
	d.childNode = row
	return row
}

// Show 程序化打开面板（锚=最近构建的触发框节点；测试/自动化用）。
func (d *DatePicker) Show(ctx *ui.BuildContext) {
	if d.childNode == nil {
		return
	}
	th := ctx.ThemeOr()
	d.openPanel(ctx, d.childNode, th)
}

// IsOpen 返回面板是否打开。
func (d *DatePicker) IsOpen() bool { return d.panelOpen }

// RangeStage 返回范围选择阶段（0=未开始/完成，1=已选起待选止；诊断用）。
func (d *DatePicker) RangeStage() int { return d.rangeStage }

// displayText 触发框显示文本：普通日期 YYYY-MM-DD，ShowTime 时到分钟。
func (d *DatePicker) displayText(t time.Time) string {
	if d.ShowTime {
		return t.Format("2006-01-02 15:04")
	}
	return t.Format("2006-01-02")
}

// timeSteps 时间列可取值（按步长过滤；步长 <=1 时为全部）。
func timeSteps(max int, step int) []int {
	if step <= 1 {
		out := make([]int, max)
		for i := 0; i < max; i++ {
			out[i] = i
		}
		return out
	}
	var out []int
	for i := 0; i < max; i += step {
		out = append(out, i)
	}
	return out
}

// buildTimePanel 面板底部时间区（antd showTime：时/分两列 + 确定按钮）。
// 点格子直接改 d.Value 的时分并原地刷新（不关面板）。
func (d *DatePicker) buildTimePanel(ctx *ui.BuildContext, th *theme.Data, panelW float32) *scene.Node {
	box := scene.Flex(scene.Vertical, 0).SetWidth(panelW)
	box.SetHit(scene.HitSpec{Label: "date-time-panel"})
	// 顶部分隔线（antd footer 上边线 colorSplit）。
	box.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Border)}).SetSize2(panelW, 1))

	cols := scene.Flex(scene.Horizontal, th.Space.SM).SetCrossAlign(scene.CrossStart)
	cols.SetPadding(geom.InLTRB(0, th.Space.SM, 0, 0))
	colW := (panelW - th.Space.SM) / 2

	// 时间列作用于活动端：Range 模式按 activeEnd 取起/止时间，单选取 Value。
	activeVal := d.Value
	if d.Range && d.activeEnd == 1 {
		activeVal = d.Value2
	}
	curHour, curMinute := 0, 0
	if !activeVal.IsZero() {
		curHour, curMinute = activeVal.Hour(), activeVal.Minute()
	}
	// setActiveTime 把时/分写回活动端（日期部分保留；无值取今天）。
	setActiveTime := func(hh, mm int) {
		base := d.Value
		if d.Range && d.activeEnd == 1 {
			base = d.Value2
		}
		if base.IsZero() {
			base = d.nowTime()
		}
		t := time.Date(base.Year(), base.Month(), base.Day(), hh, mm, 0, 0, time.Local)
		if d.Range && d.activeEnd == 1 {
			d.Value2 = t
		} else {
			d.Value = t
		}
	}

	mkColumn := func(label, cellLabel string, values []int, selected int, apply func(v int)) *scene.Node {
		const cellH = float32(26)
		const viewH = float32(168) // 约 6 格可视（antd 时间列固定高可滚动）
		col := scene.Flex(scene.Vertical, 0).SetWidth(colW)
		for _, v := range values {
			v := v
			sel := v == selected
			row := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossCenter)
			row.SetWidth(colW).SetHeight(cellH)
			row.SetPadding(geom.InLTRB(8, 0, 8, 0))
			if sel {
				row.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg), Radius: th.Radius.SM})
			}
			fg := th.Color.Text
			if sel {
				fg = th.Color.Primary
			}
			txt := fmt.Sprintf("%02d", v)
			l := text.LayoutText(txt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
			row.Add(scene.Text(scene.TextSpec{Src: txt, Layout: l, Color: fg}))
			row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: cellLabel, Cursor: scene.CursorPointer})
			if ctx.Input != nil {
				ctx.Input.Set(row, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					apply(v)
					uiPost(d.showCtx, d.refreshPanel)
					return true
				}})
			}
			col.Add(row)
		}
		// 固定高滚动视口：24 小时全展开会把面板撑到上千像素、确定按钮被
		// 挤出屏幕（实测 1805px）。选中项滚到视口中部。
		scroll := &Scroll{Axis: scene.Vertical, Width: colW, Height: viewH,
			Child: nodeFn(func(*ui.BuildContext) *scene.Node { return col })}
		if selected >= 0 {
			// selected 是值；步长过滤后找索引算滚动偏移。
			idx := -1
			for i, v := range values {
				if v == selected {
					idx = i
					break
				}
			}
			if idx >= 0 {
				off := float32(idx)*cellH - (viewH-cellH)/2
				if off < 0 {
					off = 0
				}
				scroll.Offset = off
			}
		}
		wrap := scene.Flex(scene.Vertical, 0)
		wrap.Add(scroll.Build(ctx))
		wrap.SetHit(scene.HitSpec{Label: cellLabel + "-col"})
		_ = label
		return wrap
	}

	hours := timeSteps(24, d.HourStep)
	minutes := timeSteps(60, d.MinuteStep)
	cols.Add(mkColumn("时", "date-time-hour", hours, curHour, func(v int) {
		mm := 0
		if !activeVal.IsZero() {
			mm = activeVal.Minute()
		}
		setActiveTime(v, mm)
	}))
	cols.Add(mkColumn("分", "date-time-minute", minutes, curMinute, func(v int) {
		hh := 0
		if !activeVal.IsZero() {
			hh = activeVal.Hour()
		}
		setActiveTime(hh, v)
	}))
	box.Add(cols)

	// 确定按钮行（antd showTime 默认显示 OK）。
	// Button 自带 hit label 会撞全页 button，且其内部 handler 会消费点击
	// 使外层包裹的 handler 不执行——故按钮外包被动锚 + 用 OnClick 回调
	// （持久实例，避免 Build 内新建丢按压态）。
	okRow := scene.Flex(scene.Horizontal, 0).SetMainAlign(scene.MainEnd)
	okRow.SetPadding(geom.InLTRB(0, th.Space.SM, 0, 0))
	if d.okBtn == nil {
		d.okBtn = &Button{Text: "确定", Type: TypePrimary, Size: ui.SizeSmall}
	}
	d.okBtn.OnClick = func() {
		d.MarkDirty()
		if d.OnOk != nil {
			d.OnOk()
		}
		if d.Range {
			// 区间提交：起止都已选才回调（antd RangePicker onChange 语义）。
			if !d.Value.IsZero() && !d.Value2.IsZero() {
				if d.Value2.Before(d.Value) {
					d.Value, d.Value2 = d.Value2, d.Value
				}
				d.rangeStage = 0
				if d.OnChangeRange != nil {
					d.OnChangeRange(d.Value, d.Value2)
				}
			}
		} else if d.OnChange != nil && !d.Value.IsZero() {
			d.OnChange(d.Value)
		}
		if ctx.Overlay != nil && d.handle != 0 {
			ctx.Overlay.Close(d.handle)
		}
		d.handle = 0
		d.panelOpen = false
	}
	okWrap := scene.Flex(scene.Horizontal, 0)
	okWrap.Add(d.okBtn.Build(ctx))
	okWrap.SetHit(scene.HitSpec{Label: "date-time-ok"})
	okRow.Add(okWrap)
	box.Add(okRow)
	return box
}

// openPanel 打开日历面板（BandPopup+PlacementBottomStart，Dropdown 同通道）。
func (d *DatePicker) openPanel(ctx *ui.BuildContext, anchor *scene.Node, th *theme.Data) {
	if d.handle != 0 {
		return
	}
	if d.Value.IsZero() {
		now := d.nowTime()
		d.viewYear, d.viewMonth = now.Year(), int(now.Month())
	} else {
		d.viewYear, d.viewMonth = d.Value.Year(), int(d.Value.Month())
	}
	// 每次开面板重置范围/活动端：区间从头选（起→止）。
	d.rangeStage = 0
	d.activeEnd = 0
	d.panelOpen = true
	panel := d.buildPanel(ctx, th)
	// panelNode 持有面板根（**Entry.Build 只在 Show 时调一次**——浮层
	// 子树不随根重建；模式切换/月切换经 refreshPanel 原地换内容，
	// TreeSelect 手法）。
	d.panelNode = panel
	d.showCtx = ctx
	d.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Size:      geom.Size{W: 280, H: 0}, // 高度自适应
		Dismiss:   overlay.DismissOutsideClick,
		Tag:       "datepicker",
		OnClose: func() {
			d.handle = 0
			d.panelOpen = false
		},
		Build: func() *scene.Node { return panel },
	})
}

// closePanel 关闭面板。
func (d *DatePicker) closePanel(ctx *ui.BuildContext) {
	if d.handle != 0 && d.fb.host != nil {
		d.fb.host.Close(d.handle)
	}
	d.handle = 0
	d.panelOpen = false
}

// refreshPanel 原地重建浮层面板子树（模式切换/月切换后换内容）。
// 浮层子树不随根重建（Entry.Build 只在 Show 时调一次）——不重开
// Entry：内容节点同一批，Overlay.Relayout 重算面板高度（TreeSelect
// 手法；真窗 down 分发中途重开丢内容——探针实证）。
func (d *DatePicker) refreshPanel() {
	ctx := d.showCtx
	if ctx == nil || ctx.Overlay == nil || d.panelNode == nil {
		return
	}
	th := ctx.ThemeOr()
	d.panelNode.RemoveAll()
	d.panelNode.Add(d.buildPanel(ctx, th))
	d.panelNode.MarkNeedsLayout()
	ctx.Overlay.Relayout()
}

// buildPanel 构建日历面板：月标题+切换箭头+星期行+6×7 日期格。
// panelMode="year" 时构建年面板（4×3 月格，点月回 month）。
func (d *DatePicker) buildPanel(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	if d.panelMode == "year" {
		return d.buildYearPanel(ctx, th)
	}
	panel := scene.Flex(scene.Vertical, th.Space.XS).SetWidth(280)
	panel.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.Base,
	})
	panel.SetPadding(geom.InLTRB(th.Space.SM, th.Space.SM, th.Space.SM, th.Space.SM))
	// 交叉轴拉伸：标题行/星期行/日期网格都铺满面板内容宽（否则标题行只按
	// 内容收窄、挤在左侧，日期网格右侧留白——"日期年月日靠左没居中"）。
	panel.SetCrossAlign(scene.CrossStretch)

	// 日期列宽：7 列正好铺满内容宽（280-16=264 → 264/7≈37.7），
	// 保证网格整体居中、不因 38×7=266 溢出右移（此前靠左/溢出）。
	const dateColW = float32(264.0 / 7.0)

	// 月标题行：‹ 2026年11月 ›（切换箭头用 Icon 组件组合复用）。
	// 标题**可点**：切年面板（antd 点月标题弹年选择层语义）。
	head := scene.Flex(scene.Horizontal, th.Space.SM).SetCrossAlign(scene.CrossCenter)
	head.SetHit(scene.HitSpec{Label: "date-panel-head"})
	title := fmt.Sprintf("%d年%d月", d.viewYear, d.viewMonth)
	tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	ht := scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text})
	ht.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-panel-title", Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		// 浮层内 tap 配对永不触发（DatePicker 轮结论）——标题切年用
		// down 即执行（date-cell 同款）。
		ctx.Input.Set(ht, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			d.panelMode = "year"
			uiPost(d.showCtx, d.refreshPanel)
			return true
		}})
	}
	head.Add(ht)
	sp := scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight)
	head.Add(sp)
	for _, dir := range []struct {
		icon string
		dx   int
	}{
		{"right", -1}, // ‹ 上一月（图标向右箭头旋转无——直接用 right 表示向前后退）
		{"left", 1},   // › 下一月
	} {
		ic := (&Icon{Name: dir.icon, Size: 14, Color: th.Color.TextMuted}).Build(ctx)
		ic.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-nav", Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			mv := dir.dx
			g := &ui.GestureDetector{OnTap: func(geom.Point) {
				d.shiftMonth(mv)
			}}
			ctx.Input.Set(ic, g.Handler())
		}
		head.Add(ic)
	}
	panel.Add(head)

	// 星期行（一~日）。
	week := scene.Flex(scene.Horizontal, 0)
	for _, w := range []string{"一", "二", "三", "四", "五", "六", "日"} {
		cell := scene.Flex(scene.Vertical, 0).SetCrossAlign(scene.CrossCenter).SetWidth(dateColW)
		l := text.LayoutText(w, ui.FontOf(th, th.Font.SizeXS), text.Options{})
		cell.Add(scene.Text(scene.TextSpec{Src: w, Layout: l, Color: th.Color.TextFaint}))
		week.Add(cell)
	}
	panel.Add(week)

	// 日期格 6×7：Grid 等分（组合复用 Grid 通道）。
	first := time.Date(d.viewYear, time.Month(d.viewMonth), 1, 0, 0, 0, 0, time.Local)
	// 周一为首：offset=(weekday+6)%7
	offset := (int(first.Weekday()) + 6) % 7
	daysInMonth := time.Date(d.viewYear, time.Month(d.viewMonth)+1, 0, 0, 0, 0, 0, time.Local).Day()
	today := d.nowTime()
	// 日期区：每周一行 Flex（绕开 Grid——Grid(7,0) 在浮层内实测
	// dump 探针 60s 超时+锚定位失败，Flex 行是零歧义通道）。
	grid := scene.Flex(scene.Vertical, 0)
	weekRow := scene.Flex(scene.Horizontal, 0)
	for i := 0; i < offset; i++ {
		weekRow.Add(scene.Empty())
	}
	daysThisRow := offset
	flushRow := func() {
		if daysThisRow > 0 {
			grid.Add(weekRow)
		}
		weekRow = scene.Flex(scene.Horizontal, 0)
		daysThisRow = 0
	}
	for day := 1; day <= daysInMonth; day++ {
		day := day
		t := time.Date(d.viewYear, time.Month(d.viewMonth), day, 0, 0, 0, 0, time.Local)
		selected := !d.Value.IsZero() &&
			d.Value.Year() == t.Year() && d.Value.Month() == t.Month() && d.Value.Day() == t.Day()
		isToday := today.Year() == t.Year() && today.Month() == t.Month() && today.Day() == t.Day()
		// DisabledDate 禁用判定：灰置（TextFaint）不可选。
		disabled := d.DisabledDate != nil && d.DisabledDate(t)
		cell := scene.Flex(scene.Vertical, 0).SetCrossAlign(scene.CrossCenter).SetWidth(dateColW).SetHeight(28)
		bg := geom.Color{}
		fg := th.Color.Text
		inRange := d.Range && !d.Value.IsZero() && !t.Before(d.Value) && !d.Value2.Before(t)
		if selected {
			bg, fg = th.Color.Primary, th.Color.OnPrimary
		} else if disabled {
			fg = th.Color.TextFaint
		} else if inRange && d.Value != d.Value2 {
			bg = th.Color.InfoBg // 区间内浅主色底（antd RangePicker 高亮带）
		} else if isToday {
			fg = th.Color.Primary
		}
		cell.SetBox(scene.BoxSpec{Fill: scene.Solid(bg), Radius: th.Radius.SM})
		l := text.LayoutText(fmt.Sprintf("%d", day), ui.FontOf(th, th.Font.SizeBase), text.Options{})
		txt := scene.Text(scene.TextSpec{Src: fmt.Sprintf("%d", day), Layout: l, Color: fg})
		txt.SetMargin(geom.InLTRB(0, (28-l.Size.H)/2, 0, 0))
		cell.Add(txt)
		// 自定义面板日期格内容：数字下方追加（antd cellRender 语义）。
		if d.DateCellRender != nil {
			if wgt := d.DateCellRender(t); wgt != nil {
				wn := wgt.Build(ctx)
				wn.SetMargin(geom.InLTRB(0, 0, 0, 0))
				cell.Add(wn)
			}
		}
		if disabled {
			// 禁用格：锚改 disabled 标记（审计断言用），无点击手势；
			// Disabled 让分发器统一给 not-allowed 光标（antd 语义）。
			cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-cell-disabled", Disabled: true})
			weekRow.Add(cell)
			daysThisRow++
			if daysThisRow == 7 {
				flushRow()
			}
			continue
		}
		cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-cell", Cursor: scene.CursorPointer})
		weekRow.Add(cell)
		daysThisRow++
		if daysThisRow == 7 {
			flushRow()
		}
		if ctx.Input != nil {
			// **down 即执行**（Dropdown 轮结论：浮层内 tap 配对永不触发）。
			ctx.Input.Set(cell, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				if d.Range {
					if d.ShowTime {
						// 区间+时间联动：日期写入活动端（保留该端时分，无值 00:00），
						// 不关面板；选完起端切到止端（antd RangePicker showTime）。
						hh, mm := 0, 0
						cur := d.Value
						if d.activeEnd == 1 {
							cur = d.Value2
						}
						if !cur.IsZero() {
							hh, mm = cur.Hour(), cur.Minute()
						}
						nt := time.Date(t.Year(), t.Month(), t.Day(), hh, mm, 0, 0, time.Local)
						if d.activeEnd == 1 {
							if nt.Before(d.Value) {
								// 止早于起：交换语义（区间自动校正）。
								d.Value, d.Value2 = nt, d.Value
							} else {
								d.Value2 = nt
							}
							d.rangeStage = 0
							d.activeEnd = 0
						} else {
							d.Value = nt
							d.Value2 = nt
							d.rangeStage = 1
							d.activeEnd = 1
						}
						d.MarkDirty()
						uiPost(d.showCtx, d.refreshPanel)
						return true
					}
					// 范围模式：两击选起止（第二击早于第一击自动交换），
					// 期间面板保持打开（区间高亮实时刷新）。
					if d.rangeStage == 0 {
						d.Value, d.Value2 = t, t
						d.rangeStage = 1
					} else {
						if t.Before(d.Value) {
							d.Value, d.Value2 = t, d.Value
						} else {
							d.Value2 = t
						}
						d.rangeStage = 0
						if d.OnChangeRange != nil {
							d.OnChangeRange(d.Value, d.Value2)
						}
					}
					uiPost(d.showCtx, d.refreshPanel)
					d.MarkDirty() // 触发框文档流文本同步（浮层内不重开 Entry，文本随根重建）
					return true
				}
				if d.ShowTime {
					// 时间联动：保留已选时分（无值取 00:00），不关面板，
					// 等「确定」提交（antd showTime 语义）。
					hh, mm := 0, 0
					if !d.Value.IsZero() {
						hh, mm = d.Value.Hour(), d.Value.Minute()
					}
					d.Value = time.Date(t.Year(), t.Month(), t.Day(), hh, mm, 0, 0, time.Local)
					d.MarkDirty()
					uiPost(d.showCtx, d.refreshPanel)
					return true
				}
				d.Value = t
				d.MarkDirty()
				// 关面板**直接用 ctx.Overlay**（d.fb.host 在该链路为 nil——
				// captureHost 依赖 Build 期 ctx.Overlay 注入，浮层 cell 的
				// down 闭包捕获的 ctx 同源但实测 host=nil，根因待查；
				// ctx.Overlay 直关是同对象、必有效）。
				if ctx.Overlay != nil && d.handle != 0 {
					ctx.Overlay.Close(d.handle)
				}
				d.handle = 0
				d.panelOpen = false
				if d.OnChange != nil {
					d.OnChange(t)
				}
				return true
			}})
			// 悬停高亮（antd date cell hover = colorPrimaryBg 浅主色底）：
			// 选中/区间/今日格保持自身底，不叠 hover；原地刷不重建。
			if !selected && !(inRange && d.Value != d.Value2) {
				h, _ := ctx.Input.Handler(cell)
				h.Enter = func(*input.PointerEvent) {
					cell.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg), Radius: th.Radius.SM})
					cell.MarkNeedsPaint()
				}
				h.Leave = func(*input.PointerEvent) {
					cell.SetBox(scene.BoxSpec{Fill: scene.Solid(bg), Radius: th.Radius.SM})
					cell.MarkNeedsPaint()
				}
				ctx.Input.Set(cell, h)
			}
		}
	}
	flushRow() // 尾行（最后不满 7 天的一周）
	panel.Add(grid)
	if d.ShowTime {
		panel.Add(d.buildTimePanel(ctx, th, 280-2*th.Space.SM))
	}
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-panel"})
	return panel
}

// shiftMonth 切换面板月份（dx=±1），跨年自动进退位。
func (d *DatePicker) shiftMonth(dx int) {
	m := d.viewMonth + dx
	if m < 1 {
		m = 12
		d.viewYear--
	} else if m > 12 {
		m = 1
		d.viewYear++
	}
	d.viewMonth = m
	uiPost(d.showCtx, d.refreshPanel)
}

// buildYearPanel 年面板（antd 点标题弹年选择）：4×3 月格，点月回
// month 面板；页头年份+返回。
func (d *DatePicker) buildYearPanel(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	panel := scene.Flex(scene.Vertical, th.Space.XS).SetWidth(280)
	panel.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.Base,
	})
	panel.SetPadding(geom.InLTRB(th.Space.SM, th.Space.SM, th.Space.SM, th.Space.SM))

	head := scene.Flex(scene.Horizontal, th.Space.SM).SetCrossAlign(scene.CrossCenter)
	head.SetHit(scene.HitSpec{Label: "date-panel-head"})
	title := fmt.Sprintf("%d年", d.viewYear)
	tl := text.LayoutText(title, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	ht := scene.Text(scene.TextSpec{Src: title, Layout: tl, Color: th.Color.Text})
	ht.SetHit(scene.HitSpec{Label: "date-year-title"})
	head.Add(ht)
	sp := scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight)
	head.Add(sp)
	back := text.LayoutText("返回", ui.FontOf(th, th.Font.SizeSM), text.Options{})
	bt := scene.Text(scene.TextSpec{Src: "返回", Layout: back, Color: th.Color.Primary})
	bt.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-year-back", Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		g := &ui.GestureDetector{OnTap: func(geom.Point) {
			d.panelMode = "month"
			d.refreshPanel()
		}}
		ctx.Input.Set(bt, g.Handler())
	}
	head.Add(bt)
	panel.Add(head)

	// 4×3 月格。
	grid := scene.Grid(4, th.Space.XS)
	for m := 1; m <= 12; m++ {
		m := m
		cell := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Border: scene.Stroke(th.Color.Border, 1),
		}).SetHeight(56)
		isCur := m == d.viewMonth
		txtColor := th.Color.Text
		if isCur {
			txtColor = th.Color.Primary
		}
		l := text.LayoutText(fmt.Sprintf("%d月", m), ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tv := scene.Text(scene.TextSpec{Src: fmt.Sprintf("%d月", m), Layout: l, Color: txtColor})
		tv.SetMargin(geom.InLTRB(14, (56-l.Size.H)/2, 0, 0))
		cell.Add(tv)
		cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-month-cell", Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			ctx.Input.Set(cell, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				d.viewMonth = m
				d.panelMode = "month" // 点月回日历面板
				uiPost(d.showCtx, d.refreshPanel)
				return true
			}})
		}
		grid.Add(cell)
	}
	panel.Add(grid)
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-panel"})
	return panel
}

// Close 关闭面板。
func (d *DatePicker) Close() {
	if d.fb.host != nil {
		d.closePanel(nil)
	}
}
