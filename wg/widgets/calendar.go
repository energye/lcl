package widgets

// ── Calendar 日历（antd 5.29.3 全屏形态）────────────────────────────
//
// antd：<Calendar value mode validRange cellRender onSelect onChange
// onPanelChange>。全屏结构 = 页头（年 Select + 月 Select + 月/年
// Radio.Button 组，右对齐）+ 顶部 1px 分割线 + 周日历面板。
// 语义要点（官方 generateCalendar/Header 源码 + UMD 实测）：
//   - value 即视图：面板月/年 = Value 所在月/年，无独立视图状态；
//   - 未设 Value 时默认今天选中；
//   - 日期面板恒 6×7=42 格，含上/下月日期（灰置可点、视图跟随）；
//   - 三回调分流：OnSelect 每次点选（带 source）、OnChange 仅日期变化、
//     OnPanelChange 仅面板月/年变化与模式切换；
//   - 年面板 3×4，点月保持年面板（day 按 dayjs clamp）；
//   - validRange：范围外禁用，年/月 Select 选项与年选择月份按范围钳制。
// 不支持（如实标注）：fullscreen=false 迷你卡、showWeek、headerRender、
// locale 切换、农历/节假日、键盘方向键面板导航、内容区滚动条（裁剪）。

import (
	"fmt"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Calendar 是整页日历（全屏形态）。
type Calendar struct {
	controlBase
	// Value 选中日期（零值 = 初始化为今天）。面板月/年 = Value 的月/年。
	Value time.Time
	// Mode 面板模式：month 日期面板（默认）/ year 年面板（12 月格）。
	Mode string
	// ValidRange 有效范围（antd validRange）：范围外日期禁用；年/月
	// 选择按范围钳制。
	ValidRange [2]time.Time
	// DateCellRender 日期格内容（antd cellRender(date)，渲染在同格数字
	// 下方；返回 nil = 无自定义内容）。
	DateCellRender func(date time.Time) ui.Widget
	// MonthCellRender 年面板月格内容（antd cellRender type=month）。
	MonthCellRender func(date time.Time) ui.Widget
	// DateValueColor 自定义日期数字颜色（返回 false=默认色）。antd 官方
	// lunar demo 以 fullCellRender 换字体色实现"周末红字"等形态；wg 以
	// 颜色钩子等价支持。选中态仍取主色；非当月格按官方 gray 样式降
	// 40% 不透明度（与 Surface 混合）；月面板不受此钩子影响。
	DateValueColor func(date time.Time, th *theme.Data) (geom.Color, bool)
	// OnSelect 每次点选回调；source ∈ "date" / "month" / "year"
	//（antd SelectInfo.source； customize 仅 headerRender 支持）。
	OnSelect func(date time.Time, source string)
	// OnChange 选中日期（年月日）变化时回调（antd onChange）。
	OnChange func(date time.Time)
	// OnPanelChange 面板月/年变化或模式切换时回调（antd onPanelChange：
	// 值=当前日期，mode=month/year）。
	OnPanelChange func(date time.Time, mode string)
	// Width 总宽；<=0 填充父级内容宽（官方全屏日历 width:100%）。
	Width float32
	// Now 当前时刻来源（审计/回归跨天确定性注入；nil = time.Now）。
	Now func() time.Time
	// hoverKey 当前悬停格日期键（"2006-01-02"）；hover 视觉由 Build 状态驱动。
	hoverKey string

	yearSel   *Select
	monthSel  *Select
	modeGroup *RadioButtons
}

// 日历选择来源（antd SelectInfo.source）。
const (
	CalendarSourceDate  = "date"
	CalendarSourceMonth = "month"
	CalendarSourceYear  = "year"
)

// 周表头（zh，周一首；antd locale zh_CN shortWeekDays 周一起排）。
var calendarWeekdays = []string{"一", "二", "三", "四", "五", "六", "日"}

// 月格短标签（antd zh_CN shortMonths）。
var calendarShortMonths = []string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"}

// NewCalendar 创建整页日历（默认今天选中）。
func NewCalendar() *Calendar {
	return &Calendar{Mode: "month"}
}

// sizeW 设置固定宽（Width>0 定宽布局路径）或铺满父宽（Width<=0 填充路径）。
// 定宽路径下全子树每节点只布局一次（无 fillWidth 链的收敛重排）；填充
// 路径是宿主未给宽时的兜底（视觉等价，但页面级深嵌套下重排成本高）。
func (c *Calendar) sizeW(n *scene.Node, w float32) *scene.Node {
	if c.Width > 0 {
		return n.SetWidth(w)
	}
	return n.SetFillWidth(true)
}

// cellW 设置栅格单元格（定宽：Width/cols；填充：flex 等分权重）。
func (c *Calendar) cellW(n *scene.Node, cols float32) *scene.Node {
	if c.Width > 0 {
		return n.SetWidth(c.Width / cols)
	}
	return n.SetFlex(1, scene.FlexTight)
}

// innerW 盒宽（定宽路径：列宽 − 8 单元格内距）。
func (c *Calendar) innerW(cols float32) float32 {
	return c.Width/cols - 8
}

// contentW 盒内容宽（定宽路径：列宽 − 8 单元格内距 − 16 盒内距）。
func (c *Calendar) contentW(cols float32) float32 {
	return c.Width/cols - 24
}

// NowNow 当前时刻（Now 注入或 time.Now）。
func (c *Calendar) NowNow() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// panelMode 返回 rc-picker 面板类型：month 模式=date 面板，year 模式=month 面板。
func (c *Calendar) panelMode() string {
	if c.Mode == "year" {
		return "month"
	}
	return "date"
}

func calDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func calDaysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.Local).Day()
}

// calClampDay dayjs setter 语义：目标月天数不足时钳到月末（01-31 设 2 月
// → 02-28，非 JS Date 溢出 03-03）。
func calClampDay(y int, m time.Month, d int) time.Time {
	if dm := calDaysIn(y, m); d > dm {
		d = dm
	}
	return calDate(y, m, d)
}

func calSameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

func calSameMonth(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month()
}

func calSameYear(a, b time.Time) bool {
	return a.Year() == b.Year()
}

// rangeSet 返回有效范围（双端均已设置才算启用）。
func (c *Calendar) rangeSet() (time.Time, time.Time, bool) {
	s, e := c.ValidRange[0], c.ValidRange[1]
	if s.IsZero() || e.IsZero() {
		return s, e, false
	}
	return s, e, true
}

// outOfRange 日期是否在 validRange 之外。
func (c *Calendar) outOfRange(date time.Time) bool {
	s, e, ok := c.rangeSet()
	if !ok {
		return false
	}
	return date.Before(s) || date.After(e)
}

// triggerChange 官方 triggerChange：日期变化才发 OnChange；面板月/年
// 变化时先发 OnPanelChange（值=新日期，mode=当前模式）。
func (c *Calendar) triggerChange(date time.Time) {
	if !calSameDate(c.Value, date) {
		panel := c.panelMode()
		needPanel := false
		if panel == "date" && !calSameMonth(c.Value, date) {
			needPanel = true
		}
		if panel == "month" && !calSameYear(c.Value, date) {
			needPanel = true
		}
		if needPanel && c.OnPanelChange != nil {
			c.OnPanelChange(date, c.Mode)
		}
		c.Value = date
		if c.OnChange != nil {
			c.OnChange(date)
		}
	}
}

// onInternalSelect 官方 onInternalSelect：triggerChange + OnSelect(source)。
func (c *Calendar) onInternalSelect(date time.Time, source string) {
	c.triggerChange(date)
	if c.OnSelect != nil {
		c.OnSelect(date, source)
	}
	c.MarkDirty()
}

// switchMode 模式切换：只发 OnPanelChange(Value, newMode)。
func (c *Calendar) switchMode(mode string) {
	c.Mode = mode
	c.MarkDirty()
	if c.OnPanelChange != nil {
		c.OnPanelChange(c.Value, mode)
	}
}

// selectYear 年 Select 变更（含 validRange 边界钳制，dayjs clamp 语义）。
func (c *Calendar) selectYear(year int) {
	nd := calClampDay(year, c.Value.Month(), c.Value.Day())
	if s, e, ok := c.rangeSet(); ok {
		if year == e.Year() && int(nd.Month()) > int(e.Month()) {
			nd = calClampDay(year, e.Month(), nd.Day())
		}
		if year == s.Year() && int(nd.Month()) < int(s.Month()) {
			nd = calClampDay(year, s.Month(), nd.Day())
		}
	}
	c.onInternalSelect(nd, CalendarSourceYear)
}

// selectMonth 月 Select 变更。
func (c *Calendar) selectMonth(month time.Month) {
	c.onInternalSelect(calClampDay(c.Value.Year(), month, c.Value.Day()), CalendarSourceMonth)
}

// 面板固定高度：页头 56（Select/RadioButtons 高 32 + 上下 padding 12）+ 1px
// 分割线 + 主体（上下 padding 8 + 星期表头 22 + 行高 116 × 行数）。高度与
// 内容无关（DateCellRender 在固定 86 高内容区裁剪），显式定高让日历成为
// 布局边界：局部状态重建（如 hover）只重排本日历，不向整页冒泡。
const (
	calendarHeadH      = float32(56)
	calendarDividerH   = float32(1)
	calendarBodyPadY   = float32(16)
	calendarWeekHeadH  = float32(22)
	calendarRowH       = float32(116)
	calendarMonthModeH = calendarHeadH + calendarDividerH + calendarBodyPadY + calendarWeekHeadH + 6*calendarRowH
	calendarYearModeH  = calendarHeadH + calendarDividerH + calendarBodyPadY + 4*calendarRowH
)

// Build 实现 ui.Widget。
func (c *Calendar) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	th := ctx.ThemeOr()
	now := c.NowNow()
	if c.Value.IsZero() {
		c.Value = calDate(now.Year(), now.Month(), now.Day())
	}
	if c.Mode != "year" {
		c.Mode = "month"
	}

	root := scene.Flex(scene.Vertical, 0)
	c.sizeW(root, c.Width)
	if c.Mode == "year" {
		root.SetHeight(calendarYearModeH)
	} else {
		root.SetHeight(calendarMonthModeH)
	}
	root.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	root.SetHit(scene.HitSpec{Label: "calendar"})

	root.Add(c.buildHeader(ctx, th))
	// 面板顶部 1px 分割线（antd calendar-full panel border-top colorSplit）。
	root.Add(c.sizeW(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetHeight(1), c.Width))

	body := scene.Flex(scene.Vertical, 0)
	c.sizeW(body, c.Width)
	body.SetPadding(geom.InLTRB(0, 8, 0, 8))
	if c.Mode == "year" {
		body.Add(c.buildMonthPanel(ctx, th))
	} else {
		body.Add(c.buildWeekHead(ctx, th))
		body.Add(c.buildDateGrid(ctx, th))
	}
	root.Add(body)
	return root
}

// buildHeader 页头：右对齐（justify-end），padding 12 0。
func (c *Calendar) buildHeader(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	head := scene.Flex(scene.Horizontal, 0).SetMainAlign(scene.MainEnd)
	c.sizeW(head, c.Width)
	head.SetPadding(geom.InLTRB(0, 12, 0, 12))
	head.SetHit(scene.HitSpec{Label: "calendar-header"})

	// 年 Select：无范围 = value±10（20 项）；有范围 = 范围年。
	year := c.Value.Year()
	start, end := year-10, year+10
	if s, e, ok := c.rangeSet(); ok {
		start, end = s.Year(), e.Year()+1
	}
	opts := make([]string, 0, end-start)
	for y := start; y < end; y++ {
		opts = append(opts, fmt.Sprintf("%d年", y))
	}
	label := fmt.Sprintf("%d年", year)
	yw := text.LayoutText(label, ui.FontOf(th, th.Font.SizeBase), text.Options{}).Size.W + 42
	if yw < 80 {
		yw = 80
	}
	if c.yearSel == nil {
		c.yearSel = &Select{}
	}
	ys := c.yearSel
	ys.OnChange = func(i int) { c.selectYear(start + i) }
	ys.Options = opts
	ys.Selected = year - start
	ys.Width = yw
	ys.MaxHeight = 256
	// 池化子组件 props 已变（Options/Selected/Width）：标脏确保重建。
	ys.MarkDirty()
	head.Add(ctx.Build(ys))

	// 月 Select（仅月模式）：12 项按短月名；边界年按范围钳制选项。
	if c.Mode != "year" {
		mStart, mEnd := 0, 11
		if s, e, ok := c.rangeSet(); ok {
			if e.Year() == year {
				mEnd = int(e.Month()) - 1
			}
			if s.Year() == year {
				mStart = int(s.Month()) - 1
			}
		}
		mOpts := calendarShortMonths[mStart : mEnd+1]
		mlabel := calendarShortMonths[int(c.Value.Month())-1]
		mw := text.LayoutText(mlabel, ui.FontOf(th, th.Font.SizeBase), text.Options{}).Size.W + 42
		if mw < 70 {
			mw = 70
		}
		if c.monthSel == nil {
			c.monthSel = &Select{}
		}
		ms := c.monthSel
		ms.OnChange = func(i int) { c.selectMonth(time.Month(mStart + i + 1)) }
		ms.Options = mOpts
		ms.Selected = int(c.Value.Month()) - 1 - mStart
		ms.Width = mw
		ms.MaxHeight = 256
		ms.MarkDirty()
		mn := ctx.Build(ms)
		mn.SetMargin(geom.InLTRB(8, 0, 0, 0))
		head.Add(mn)
	}

	// 模式组：Radio.Button「月 / 年」（outline，选中白底主色边字）。
	if c.modeGroup == nil {
		c.modeGroup = NewRadioButtons("月", "年")
		c.modeGroup.OnChange = func(i int) {
			if i == 0 {
				c.switchMode("month")
			} else {
				c.switchMode("year")
			}
		}
	}
	mg := c.modeGroup
	if c.Mode == "year" {
		mg.Value = 1
	} else {
		mg.Value = 0
	}
	mg.MarkDirty()
	gn := ctx.Build(mg)
	gn.SetMargin(geom.InLTRB(8, 0, 0, 0))
	head.Add(gn)
	return head
}

// buildWeekHead 星期表头：th 高 22（行高 18 + 底部 4），右对齐、右侧 12。
func (c *Calendar) buildWeekHead(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	row := scene.Flex(scene.Horizontal, 0)
	c.sizeW(row, c.Width)
	row.SetHit(scene.HitSpec{Label: "calendar-week"})
	font := ui.FontOf(th, th.Font.SizeBase)
	for _, wd := range calendarWeekdays {
		cell := scene.Flex(scene.Horizontal, 0).SetMainAlign(scene.MainEnd)
		c.cellW(cell, 7)
		cell.SetHeight(22)
		cell.SetPadding(geom.InLTRB(0, 0, 12, 4))
		l := text.LayoutText(wd, font, text.Options{LineHeight: 18.0 / th.Font.SizeBase})
		cell.Add(scene.Text(scene.TextSpec{Src: wd, Layout: l, Color: th.Color.Text}))
		row.Add(cell)
	}
	return row
}

// buildDateGrid 日期面板：恒 6 行 × 7 列（含相邻月日期）。
func (c *Calendar) buildDateGrid(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	grid := scene.Flex(scene.Vertical, 0)
	c.sizeW(grid, c.Width)
	y, m := c.Value.Year(), c.Value.Month()
	first := calDate(y, m, 1)
	offset := (int(first.Weekday()) + 6) % 7 // 周一首
	startDate := first.AddDate(0, 0, -offset)
	for w := 0; w < 6; w++ {
		row := scene.Flex(scene.Horizontal, 0)
		c.sizeW(row, c.Width)
		row.SetHeight(116)
		for d := 0; d < 7; d++ {
			date := startDate.AddDate(0, 0, w*7+d)
			inMonth := date.Year() == y && date.Month() == m
			row.Add(c.buildDateCell(ctx, th, date, inMonth))
		}
		grid.Add(row)
	}
	return grid
}

// buildDateCell 单个日期格：td 116 高，date 盒 margin 0 4、顶边 2、
// 数字行 24 右对齐、内容区 86。
func (c *Calendar) buildDateCell(ctx *ui.BuildContext, th *theme.Data, date time.Time, inMonth bool) *scene.Node {
	selected := calSameDate(c.Value, date)
	today := calSameDate(c.NowNow(), date)
	outRange := c.outOfRange(date)

	cell := scene.Flex(scene.Horizontal, 0).SetHeight(116)
	c.cellW(cell, 7)
	// antd date 盒 margin 0 4：横向内缩用单元格 padding 表达（fillWidth
	// 是 width:100% 语义不扣 margin，margin+fillWidth 会外溢 4px/侧）。
	cell.SetPadding(geom.InLTRB(4, 0, 4, 0))
	label, cursor := "calendar-cell", scene.CursorPointer
	switch {
	case !inMonth:
		// 相邻月格优先标 out（其中也可能因 validRange 禁用，点击数同禁）。
		label = "calendar-cell-out"
		if outRange {
			cursor = scene.CursorNotAllowed
		}
	case outRange:
		label, cursor = "calendar-cell-disabled", scene.CursorNotAllowed
	}
	cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cursor, Disabled: outRange})

	baseFill := func() render.Paint {
		if selected {
			return scene.Solid(th.Color.InfoBg)
		}
		return render.Paint{}
	}
	cellKey := date.Format("2006-01-02")
	cell.SetKey(c.instanceKey() + "|cal-day|" + cellKey)
	if !selected && c.hoverKey == cellKey {
		baseFill = func() render.Paint { return scene.Solid(th.Color.FillHover) }
	}
	bw := c.innerW(7) // 盒宽 = 列宽-8
	box := scene.Flex(scene.Vertical, 0)
	c.sizeW(box, bw)
	box.SetHeight(116)
	box.SetBox(scene.BoxSpec{Fill: baseFill()})
	// 顶边 2：今天 = 主色，其余 = colorSplit（选中不改顶边）。
	barColor := th.Color.Split
	if today {
		barColor = th.Color.Primary
	}
	box.Add(c.sizeW(scene.Box(scene.BoxSpec{Fill: scene.Solid(barColor)}).SetHeight(2), bw))

	// 内层：盒内距 4 8 0（值行/内容区左右各 8），数字右对齐靠 MainEnd。
	inner := scene.Flex(scene.Vertical, 0)
	c.sizeW(inner, bw)
	inner.SetPadding(geom.InLTRB(8, 4, 8, 0))
	valueRow := scene.Flex(scene.Horizontal, 0).SetMainAlign(scene.MainEnd)
	c.sizeW(valueRow, c.contentW(7))
	valueRow.SetHeight(24)
	num := fmt.Sprintf("%02d", date.Day())
	fg := th.Color.Text
	hooked := false
	if c.DateValueColor != nil {
		if col, ok := c.DateValueColor(date, th); ok {
			fg, hooked = col, true
			if !inMonth {
				// 官方 gray 样式：opacity .4（叠加在格底上）。
				fg = calBlendOver(col, th.Color.Surface, 0.4)
			}
		}
	}
	if !hooked && (outRange || !inMonth) {
		fg = th.Color.TextPlaceholder // antd colorTextDisabled rgba(0,0,0,.25)
	}
	if selected {
		fg = th.Color.Primary
	}
	l := text.LayoutText(num, ui.FontOf(th, th.Font.SizeBase), text.Options{LineHeight: 24.0 / th.Font.SizeBase})
	valueRow.Add(scene.Text(scene.TextSpec{Src: num, Layout: l, Color: fg}))
	inner.Add(valueRow)

	// 内容区：固定 86 高、左对齐、裁剪溢出（antd overflow-y:auto，见 D10）。
	content := scene.Box(scene.BoxSpec{})
	c.sizeW(content, c.contentW(7))
	content.SetHeight(86)
	content.SetClip(&scene.ClipSpec{})
	if c.DateCellRender != nil {
		if w := c.DateCellRender(date); w != nil {
			content.Add(ctx.Build(w))
		}
	}
	inner.Add(content)
	box.Add(inner)
	cell.Add(box)

	if ctx.Input != nil {
		ctx.Input.Set(cell, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				if outRange {
					return true
				}
				c.onInternalSelect(date, CalendarSourceDate)
				return true
			},
			// antd 全屏格悬停：非选中格 date 盒转 controlItemBgHover
			//（官方选择器未排除禁用格，禁用格同样有灰底——quirk 照抄）。
			Enter: func(*input.PointerEvent) {
				if !selected && c.hoverKey != cellKey {
					c.hoverKey = cellKey
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.hoverKey == cellKey {
					c.hoverKey = ""
					ctx.RefreshSlot()
				}
			},
		})
	}
	return cell
}

// calBlendOver 把 fg 以 alpha 不透明度叠到 bg 上（官方 gray 样式
// opacity .4 的实色等价；主题同源，仅作用于副语言色）。
func calBlendOver(fg, bg geom.Color, alpha float32) geom.Color {
	mix := func(a, b uint8) uint8 {
		return uint8(float32(a)*alpha + float32(b)*(1-alpha) + 0.5)
	}
	return geom.RGBA(mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B))
}

// buildMonthPanel 年面板：3 列 × 4 行月格（格几何同日期格）。
func (c *Calendar) buildMonthPanel(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	grid := scene.Flex(scene.Vertical, 0)
	c.sizeW(grid, c.Width)
	y := c.Value.Year()
	now := c.NowNow()
	for row := 0; row < 4; row++ {
		r := scene.Flex(scene.Horizontal, 0)
		c.sizeW(r, c.Width)
		r.SetHeight(116)
		for col := 0; col < 3; col++ {
			m := time.Month(row*3 + col + 1)
			date := calClampDay(y, m, c.Value.Day())
			selected := calSameMonth(c.Value, date)
			today := calSameYear(now, date) && now.Month() == m
			outRange := c.outOfRange(date)

			cell := scene.Flex(scene.Horizontal, 0).SetHeight(116)
			c.cellW(cell, 3)
			cell.SetPadding(geom.InLTRB(4, 0, 4, 0))
			label, cursor := "calendar-month-cell", scene.CursorPointer
			if outRange {
				cursor = scene.CursorNotAllowed
			}
			cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cursor, Disabled: outRange})

			baseFill := func() render.Paint {
				if selected {
					return scene.Solid(th.Color.InfoBg)
				}
				return render.Paint{}
			}
			cellKey := date.Format("2006-01-02")
			cell.SetKey(c.instanceKey() + "|cal-month|" + cellKey)
			if !selected && c.hoverKey == cellKey {
				baseFill = func() render.Paint { return scene.Solid(th.Color.FillHover) }
			}
			bw := c.innerW(3)
			box := scene.Flex(scene.Vertical, 0)
			c.sizeW(box, bw)
			box.SetHeight(116)
			box.SetBox(scene.BoxSpec{Fill: baseFill()})
			barColor := th.Color.Split
			if today {
				barColor = th.Color.Primary
			}
			box.Add(c.sizeW(scene.Box(scene.BoxSpec{Fill: scene.Solid(barColor)}).SetHeight(2), bw))

			inner := scene.Flex(scene.Vertical, 0)
			c.sizeW(inner, bw)
			inner.SetPadding(geom.InLTRB(8, 4, 8, 0))
			valueRow := scene.Flex(scene.Horizontal, 0).SetMainAlign(scene.MainEnd)
			c.sizeW(valueRow, c.contentW(3))
			valueRow.SetHeight(24)
			txt := calendarShortMonths[int(m)-1]
			fg := th.Color.Text
			switch {
			case outRange:
				fg = th.Color.TextPlaceholder
			case selected:
				fg = th.Color.Primary
			}
			l := text.LayoutText(txt, ui.FontOf(th, th.Font.SizeBase), text.Options{LineHeight: 24.0 / th.Font.SizeBase})
			valueRow.Add(scene.Text(scene.TextSpec{Src: txt, Layout: l, Color: fg}))
			inner.Add(valueRow)

			content := scene.Box(scene.BoxSpec{})
			c.sizeW(content, c.contentW(3))
			content.SetHeight(86)
			content.SetClip(&scene.ClipSpec{})
			if c.MonthCellRender != nil {
				if w := c.MonthCellRender(date); w != nil {
					content.Add(ctx.Build(w))
				}
			}
			inner.Add(content)
			box.Add(inner)
			cell.Add(box)

			if ctx.Input != nil {
				ctx.Input.Set(cell, input.Handler{
					Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						if outRange {
							return true
						}
						// 官方年面板点月：选中该月日期并**保持年面板**。
						c.onInternalSelect(date, CalendarSourceMonth)
						return true
					},
					Enter: func(*input.PointerEvent) {
						if !selected && c.hoverKey != cellKey {
							c.hoverKey = cellKey
							ctx.RefreshSlot()
						}
					},
					Leave: func(*input.PointerEvent) {
						if c.hoverKey == cellKey {
							c.hoverKey = ""
							ctx.RefreshSlot()
						}
					},
				})
			}
			r.Add(cell)
		}
		grid.Add(r)
	}
	return grid
}
