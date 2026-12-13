package widgets

// ── DatePicker（antd 5.29.3 现有 API 对齐）─────────────────────────
//
// 对齐基准：antd 5.29.3 components/date-picker（rc-picker 4.11.3）+
// 官方 UMD 实测（.cache/antd-datepicker）。数值见
// docs/wg-engine/alignment-cards/datepicker.md。
//
// 覆盖：触发框（32/24/40、hover/open/disabled/清除/自动宽）、日期面板
// （288、头 40+1 四导航+年月视图、6×7 含邻月、36 格/24 内格、今天描边/
// 选中/区间半带/禁用/hover）、月/年/年代级联、ShowTime（右侧 169 时间
// 面板三列 56×28、秒、此刻/确定）、RangePicker（单盒双段+箭头分隔、
// 双月面板、悬停预览、排序提交、重开完整区间单击提交）。
//
// 已知缺口（台账）：键入解析/键盘编辑/焦点框；picker=week/month/quarter/
// year 独立选择器；presets/extraFooter；status/variant；suffix 自定义；
// multiple；needConfirm=false；受控 open/placement/箭头；范围分端
// disabled；showTime.format 定制；disabledTime；RTL。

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

// 面板几何（antd DatePicker token，UMD 实测）。
const (
	dpPanelW      = float32(288) // 7*36 + 2*18
	dpCellW       = float32(36)  // cellWidth = controlHeightSM*1.5
	dpCellH       = float32(36)  // cellHeight(24) + 2*pickerCellPaddingVertical(6)
	dpInner       = float32(24)  // cellHeight
	dpHeaderH     = float32(40)
	dpBodyPadX    = float32(18)
	dpBodyPadY    = float32(8)
	dpTimePanelW  = float32(169) // 3*56 + 1（左分隔）
	dpTimeColW    = float32(56)
	dpTimeCellH   = float32(28)
	dpTimeContent = float32(268) // 与日期 body 等高
	dpTimeViewH   = float32(260) // 268 - 上下 4
	dpFooterH     = float32(38)  // 日期模式页脚内容高
	dpFooterOKH   = float32(42)  // showTime 页脚内容高（ok li padding-block 2）
	dpMonthCellW  = float32(272) / 3
	dpMonthCellH  = float32(66)
	dpNavBtnW     = float32(22.4) // 1.6em
	dpSepW        = float32(32)   // swap 图标 16 + padding 0 8
)

// DatePickerSize 是触发框尺寸档（antd size：middle 默认）。
type DatePickerSize uint8

const (
	// DatePickerSizeMedium 中（32）。
	DatePickerSizeMedium DatePickerSize = iota
	// DatePickerSizeSmall 小（24）。
	DatePickerSizeSmall
	// DatePickerSizeLarge 大（40）。
	DatePickerSizeLarge
)

// dpMetrics 是触发框尺寸档度量。
type dpMetrics struct {
	h, padX, font float32
}

func dpMetricsFor(s DatePickerSize) dpMetrics {
	switch s {
	case DatePickerSizeSmall:
		return dpMetrics{h: 24, padX: 7, font: 14}
	case DatePickerSizeLarge:
		return dpMetrics{h: 40, padX: 11, font: 16}
	}
	return dpMetrics{h: 32, padX: 11, font: 14}
}

// dpInputWidth 复刻 rc-picker input 的固有宽：input size=max(12,字数+2)，
// 宽 = 29.7 + 6.44*size（14 号字实测 12→107、21→165），大字号等比。
func dpInputWidth(s string, font float32) float32 {
	n := float32(len([]rune(s)) + 2)
	if n < 12 {
		n = 12
	}
	return (29.7 + 6.44*n) * font / 14
}

// dpSingleTriggerWidth 单触发框自动宽（覆盖值 >0 优先）。
func dpSingleTriggerWidth(display string, m dpMetrics, override float32) float32 {
	if override > 0 {
		return override
	}
	return dpInputWidth(display, m.font) + 18 + 2*m.padX + 2
}

// dpRangeTriggerWidth 范围触发框自动宽（覆盖值 >0 为总宽）。
func dpRangeTriggerWidth(texts [2]string, m dpMetrics, override float32) float32 {
	if override > 0 {
		return override
	}
	return dpInputWidth(texts[0], m.font) + dpInputWidth(texts[1], m.font) +
		dpSepW + 18 + 2*m.padX + 2
}

// dpKeep 声明"保持自身尺寸"：Stack 的子节点默认按内容区紧约束铺满，
// 手动定位的文本/图标/分段必须 keepSize 才按自己的期望尺寸布局。
func dpKeep(n *scene.Node) *scene.Node { return n.SetPositionKeepSize(true) }

// DatePicker 是日期选择器（日粒度 + 范围 + 时间联动）。
type DatePicker struct {
	controlBase
	Value       time.Time
	Placeholder string
	Width       float32
	OnChange    func(t time.Time)
	Disabled    bool
	// Size 触发框尺寸档（antd size：small 24 / middle 32 / large 40）。
	Size DatePickerSize
	// Format 显示格式（Go 布局串，antd format 对应）；空 = 默认
	// YYYY-MM-DD，ShowTime 时 YYYY-MM-DD HH:mm:ss。仅影响显示。
	Format string
	// AllowClear 清除钮（antd allowClear 默认 true）：nil/true 时值存在
	// 即启用（hover 触发框显示）；false 关闭。
	AllowClear *bool
	// OnClear 点清除钮回调（清空 Value/Value2；不触发 OnChange）。
	OnClear func()

	// Range 范围选择模式（antd RangePicker）：单触发盒双段。
	Range         bool
	Value2        time.Time
	Placeholder2  string
	OnChangeRange func(t1, t2 time.Time)
	// DateCellRender 自定义面板日期格内容（数字下方追加；与 antd
	// cellRender 覆盖式的差异已在文档标注）。每次构建调用。
	DateCellRender func(date time.Time) ui.Widget
	// DisabledDate 禁用日期判定（antd disabledDate）。
	DisabledDate func(date time.Time) bool
	// ShowTime 启用时间联动（antd showTime）：右侧时间面板三列，秒常驻；
	// 选日期不关面板，「此刻/确定」提交并关闭。
	ShowTime bool
	// HourStep/MinuteStep/SecondStep 时间列步长（antd hourStep 等，0/1=每格）。
	HourStep   int
	MinuteStep int
	SecondStep int
	// OnOk 点「确定」回调（antd onOk；仅确定按钮触发）。
	OnOk func()
	// Now 是"当前时间"注入（Calendar.Now 同款可测性）：空则 time.Now。
	Now func() time.Time

	// rangeStage 范围选择阶段（0=未开始/完成，1=已选一端待另一端）。
	rangeStage int
	// activeEnd 范围活动端（0=起，1=止）。
	activeEnd int

	host      *overlay.Host
	handle    overlay.Handle
	childNode *scene.Node
	showCtx   *ui.BuildContext
	viewYear  int
	viewMonth int
	panelOpen bool
	// panelMode 面板模式："date"（默认）/ "month" / "year" / "decade"。
	panelMode string
	panelNode *scene.Node

	// 触发框引用（hover/open 原地换肤 + 清除钮可见性）。
	triggerBg    *scene.Node
	triggerTheme *theme.Data
	triggerHov   bool
	triggerText  *scene.Node
	segText      [2]*scene.Node
	suffixNode   *scene.Node
	clearNode    *scene.Node
	barNode      *scene.Node
	segNodes     [2]*scene.Node
	segX         [2]float32
	segW         [2]float32
	sepArrow     *dpSwapArrowIcon

	// 面板外壳（三叠阴影 + 固定尺寸）与内容盒。
	panelRoot    *scene.Node
	panelBox     *scene.Node
	panelShadows []*scene.Node

	// 打开会话快照：确定/今天/清除提交时清空，其余关闭路径回滚（antd
	// needConfirm 未提交即取消）。
	sessValid bool
	sessV1    time.Time
	sessV2    time.Time

	// 日期格记录（hover 预览/原地换肤）。
	dateCells     []*dpCellRec
	hasHover      bool
	hoverDay      time.Time
	previewLo     time.Time
	previewHi     time.Time
	refreshQueued bool

	okBtn *Button
}

// dpCellRec 是日期格的可变状态记录。
type dpCellRec struct {
	date      time.Time
	disabled  bool
	start     bool
	end       bool
	inRange   bool
	today     bool
	custom    bool
	cell      *scene.Node
	inner     *scene.Node
	band      *scene.Node
	txt       *scene.Node
	layout    *text.Layout
	num       string
	baseFill  geom.Color
	plainText geom.Color
}

// NewDatePicker 创建日期选择器（默认当前日期）。
func NewDatePicker() *DatePicker {
	return &DatePicker{Value: time.Now(), Placeholder: "请选择日期"}
}

// nowTime 返回注入的当前时间（空则墙钟）。
func (d *DatePicker) nowTime() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// RangeStage 返回范围选择阶段（0=未开始/完成，1=已选一端待另一端；诊断用）。
func (d *DatePicker) RangeStage() int { return d.rangeStage }

// IsOpen 返回面板是否打开。
func (d *DatePicker) IsOpen() bool { return d.panelOpen }

// allowClear 解析 AllowClear（nil=true，antd 默认）。
func (d *DatePicker) allowClear() bool {
	return d.AllowClear == nil || *d.AllowClear
}

// hasValue 任一值存在。
func (d *DatePicker) hasValue() bool {
	return !d.Value.IsZero() || (d.Range && !d.Value2.IsZero())
}

// effectiveFormat 生效显示格式。
func (d *DatePicker) effectiveFormat() string {
	if d.Format != "" {
		return d.Format
	}
	if d.ShowTime {
		return "2006-01-02 15:04:05"
	}
	return "2006-01-02"
}

// widthSampleText 触发框输入宽度的度量文本：antd/rc-picker 的 input size
// 由**格式掩码长度**决定（showTime 空值也是 21 → 165px），与当前值无关。
func (d *DatePicker) widthSampleText() string {
	ref := time.Date(2026, 11, 21, 15, 4, 5, 0, time.Local)
	return ref.Format(d.effectiveFormat())
}

// displayText 触发框显示文本。
func (d *DatePicker) displayText(t time.Time) string {
	return t.Format(d.effectiveFormat())
}

// rangePlaceholder 返回范围两端占位（未设时按起/止兜底）。
func (d *DatePicker) rangePlaceholder(i int) string {
	if i == 0 {
		if d.Placeholder != "" && d.Placeholder != "请选择日期" {
			return d.Placeholder
		}
		return "开始日期"
	}
	if d.Placeholder2 != "" {
		return d.Placeholder2
	}
	return "结束日期"
}

// Build 实现 ui.Widget：触发框。
func (d *DatePicker) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(d)
	d.showCtx = ctx
	th := ctx.ThemeOr()
	d.triggerTheme = th
	if d.Range {
		return d.buildRangeTrigger(ctx, th)
	}
	return d.buildSingleTrigger(ctx, th)
}

// buildSingleTrigger 单日期触发框（antd Picker 形态）。
func (d *DatePicker) buildSingleTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	m := dpMetricsFor(d.Size)
	font := ui.FontOf(th, m.font)
	hasValue := !d.Value.IsZero()
	display := d.Placeholder
	txtColor := th.Color.TextPlaceholder
	if hasValue {
		display = d.displayText(d.Value)
		txtColor = th.Color.Text
	}
	if display == "" {
		display = "请选择日期"
	}
	if d.Disabled {
		txtColor = th.Color.TextPlaceholder
	}
	layout := text.LayoutText(display, font, text.Options{})
	w := dpSingleTriggerWidth(d.widthSampleText(), m, d.Width)
	h := m.h
	root := scene.Stack()
	root.SetSize2(w, h)
	bg := scene.Box(scene.BoxSpec{}).SetSize2(w, h)
	root.Add(bg)
	tv := scene.Text(scene.TextSpec{Src: display, Layout: layout, Color: txtColor})
	dpKeep(tv).SetStackPosition(geom.Pt(m.padX+1, (h-layout.Size.H)/2))
	root.Add(tv)
	d.triggerText = tv
	d.segText = [2]*scene.Node{}
	d.suffixNode = d.buildSuffix(ctx, th, w, h, m)
	root.Add(d.suffixNode)
	d.clearNode = d.buildClear(ctx, th, w, h, m)
	root.Add(d.clearNode)
	cursor := scene.CursorPointer
	if d.Disabled {
		cursor = scene.CursorNotAllowed
	}
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-picker", Cursor: cursor, Disabled: d.Disabled})
	d.triggerBg = bg
	d.barNode = nil
	d.segNodes = [2]*scene.Node{}
	d.sepArrow = nil
	d.attach(ctx, root, input.Handler{
		Pointer: func(ev *input.PointerEvent) bool {
			if d.Disabled || !ev.Down() {
				return false
			}
			// antd：点击触发框只保证展开（onSelectorClick → open=true），
			// 不会因再次点击关闭；关闭走外部点击/Esc/选择提交。
			if !d.panelOpen {
				d.openPanel(ctx, root, th, 0)
			}
			return true
		},
		Enter: func(*input.PointerEvent) { d.setTriggerHover(true, th) },
		Leave: func(*input.PointerEvent) { d.setTriggerHover(false, th) },
	}, false)
	d.attachClearHandler(ctx)
	d.styleTrigger(th)
	d.childNode = root
	return root
}

// buildRangeTrigger 范围触发框（antd RangePicker：单盒双段 + 箭头分隔）。
func (d *DatePicker) buildRangeTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	m := dpMetricsFor(d.Size)
	font := ui.FontOf(th, m.font)
	var texts [2]string
	var vals [2]time.Time
	var segW [2]float32
	vals[0], vals[1] = d.Value, d.Value2
	for i := 0; i < 2; i++ {
		txt := d.rangePlaceholder(i)
		if !vals[i].IsZero() {
			txt = d.displayText(vals[i])
		}
		if txt == "" {
			txt = d.rangePlaceholder(i)
		}
		texts[i] = txt
		// 输入宽按格式掩码长度（antd input size 语义），与当前值/占位无关。
		segW[i] = dpInputWidth(d.widthSampleText(), m.font)
	}
	total := dpRangeTriggerWidth([2]string{d.widthSampleText(), d.widthSampleText()}, m, d.Width)
	h := m.h
	root := scene.Stack()
	root.SetSize2(total, h)
	bg := scene.Box(scene.BoxSpec{}).SetSize2(total, h)
	root.Add(bg)

	x := m.padX + 1
	for i := 0; i < 2; i++ {
		color := th.Color.TextPlaceholder
		if !vals[i].IsZero() {
			color = th.Color.Text
		}
		if d.Disabled {
			color = th.Color.TextPlaceholder
		}
		segNode := scene.Stack()
		segNode.SetSize2(segW[i], h)
		dpKeep(segNode).SetStackPosition(geom.Pt(x, 0))
		layout := text.LayoutText(texts[i], font, text.Options{})
		tv := scene.Text(scene.TextSpec{Src: texts[i], Layout: layout, Color: color})
		dpKeep(tv).SetStackPosition(geom.Pt(0, (h-layout.Size.H)/2))
		segNode.Add(tv)
		d.segText[i] = tv
		d.triggerText = nil
		label := "date-range-start"
		if i == 1 {
			label = "date-range-end"
		}
		cursor := scene.CursorPointer
		if d.Disabled {
			cursor = scene.CursorNotAllowed
		}
		segNode.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cursor, Disabled: d.Disabled})
		if ctx.Input != nil {
			idx := i
			ctx.Input.Set(segNode, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if d.Disabled || !ev.Down() {
					return false
				}
				if d.panelOpen {
					// 官方：点另一端切活动端、面板保持（KeepAnchor 不关闭）；
					// 同端点击仅聚焦，不关面板。
					if d.activeEnd != idx {
						d.activeEnd = idx
						if v := d.activeValue(); !v.IsZero() {
							d.viewYear, d.viewMonth = v.Year(), int(v.Month())
						}
						d.syncBar()
						d.requestRefresh()
					}
					return true
				}
				d.activeEnd = idx
				d.openPanel(ctx, root, th, idx)
				return true
			}})
		}
		d.segNodes[i] = segNode
		d.segX[i] = x
		d.segW[i] = segW[i]
		root.Add(segNode)
		x += segW[i]
		if i == 0 {
			sepColor := th.Color.TextPlaceholder
			arrow := newSwapArrow(&sepColor)
			dpKeep(arrow.node).SetStackPosition(geom.Pt(x+8, (h-16)/2))
			root.Add(arrow.node)
			d.sepArrow = arrow
			x += dpSepW
		}
	}
	d.suffixNode = d.buildSuffix(ctx, th, total, h, m)
	root.Add(d.suffixNode)
	d.clearNode = d.buildClear(ctx, th, total, h, m)
	root.Add(d.clearNode)
	// 活动段下边条（2px 主色，仅开面板时显示）。
	bar := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary)}).SetSize2(segW[0], 2)
	dpKeep(bar).SetStackPosition(geom.Pt(m.padX+2, h-2))
	bar.SetVisible(false)
	d.barNode = bar
	root.Add(bar)
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-range", Cursor: scene.CursorPointer, Disabled: d.Disabled})
	d.triggerBg = bg
	d.attach(ctx, root, input.Handler{
		Pointer: func(ev *input.PointerEvent) bool {
			if d.Disabled || !ev.Down() {
				return false
			}
			// 官方 RangePicker：点击范围触发框（分隔/后缀区）只保证展开。
			if !d.panelOpen {
				d.openPanel(ctx, root, th, d.activeEnd)
			}
			return true
		},
		Enter: func(*input.PointerEvent) { d.setTriggerHover(true, th) },
		Leave: func(*input.PointerEvent) { d.setTriggerHover(false, th) },
	}, false)
	d.attachClearHandler(ctx)
	d.styleTrigger(th)
	d.syncBar()
	d.childNode = root
	return root
}

// buildSuffix 右缘日历图标（antd CalendarOutlined 14，色 .25）。
func (d *DatePicker) buildSuffix(ctx *ui.BuildContext, th *theme.Data, w, h float32, m dpMetrics) *scene.Node {
	wrap := scene.Stack()
	wrap.SetSize2(14, 14)
	dpKeep(wrap).SetStackPosition(geom.Pt(w-m.padX-15, (h-14)/2))
	wrap.Add(dpCalendarIcon(th.Color.TextPlaceholder, 14))
	wrap.SetHit(scene.HitSpec{Label: "date-suffix"})
	return wrap
}

// buildClear 右缘清除钮（antd CloseCircleFilled 14，色 .25；hover 才显示）。
func (d *DatePicker) buildClear(ctx *ui.BuildContext, th *theme.Data, w, h float32, m dpMetrics) *scene.Node {
	wrap := scene.Stack()
	wrap.SetSize2(14, 14)
	dpKeep(wrap).SetStackPosition(geom.Pt(w-m.padX-15, (h-14)/2))
	wrap.Add(dpCloseCircleIcon(th, 14))
	wrap.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-clear", Cursor: scene.CursorPointer})
	wrap.SetVisible(false)
	return wrap
}

// attachClearHandler 清除钮点击（消费事件，不触发开关面板）。
func (d *DatePicker) attachClearHandler(ctx *ui.BuildContext) {
	if d.clearNode == nil || ctx.Input == nil {
		return
	}
	ctx.Input.Set(d.clearNode, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
		if !ev.Down() {
			return false
		}
		d.clearValues()
		return true
	}})
}

// clearValues 清空值并关闭面板（OnClear；antd onChange(null) 无对应签名）。
func (d *DatePicker) clearValues() {
	d.sessValid = false
	d.Value = time.Time{}
	d.Value2 = time.Time{}
	d.rangeStage = 0
	d.activeEnd = 0
	d.syncTriggerText()
	d.closeOverlay()
	if d.OnClear != nil {
		d.OnClear()
	}
}

// styleTrigger 触发框外观（hover #4096FF / 开态主色+2px controlOutline 环 /
// disabled 底 .04）。
func (d *DatePicker) styleTrigger(th *theme.Data) {
	n := d.triggerBg
	if n == nil || th == nil {
		return
	}
	border := th.Color.Border
	fill := th.Color.Surface
	var shadow *scene.ShadowSpec
	if d.Disabled {
		fill = th.Color.SurfaceDisabled
	} else if d.panelOpen {
		border = th.Color.Primary
		shadow = &scene.ShadowSpec{Spread: 2, Color: th.Color.ControlOutline}
	} else if d.triggerHov {
		border = th.Color.PrimaryHover
	}
	n.SetBox(scene.BoxSpec{Fill: scene.Solid(fill), Border: scene.Stroke(border, 1), Radius: th.Radius.Base, Shadow: shadow})
	n.MarkNeedsPaint()
	// 范围分隔箭头：聚焦/开面板时转 .45（antd .ant-picker-focused separator）。
	if d.sepArrow != nil {
		c := th.Color.TextPlaceholder
		if d.panelOpen {
			c = th.Color.Icon
		}
		*d.sepArrow.color = c
		d.sepArrow.node.MarkNeedsPaint()
	}
}

// setTriggerHover 悬停态切换（paint-only；同时控制清除钮可见性）。
func (d *DatePicker) setTriggerHover(hover bool, th *theme.Data) {
	if d.Disabled || d.triggerHov == hover {
		return
	}
	d.triggerHov = hover
	d.styleTrigger(th)
	d.updateClearVis()
}

// updateClearVis 清除/后缀可见性（hover 且有值时才显示清除）。
func (d *DatePicker) updateClearVis() {
	if d.clearNode == nil || d.suffixNode == nil {
		return
	}
	show := d.allowClear() && d.hasValue() && !d.Disabled
	d.clearNode.SetVisible(show && d.triggerHov)
	d.suffixNode.SetVisible(!(show && d.triggerHov))
}

// syncTriggerText 值变化后的原地文本同步（不触发根重建）。
func (d *DatePicker) syncTriggerText() {
	if d.triggerTheme == nil {
		return
	}
	d.clearHoverInput(d.triggerTheme)
	d.updateClearVis()
}

// syncBar 范围活动条（位置/宽度/可见性）。
func (d *DatePicker) syncBar() {
	if d.barNode == nil {
		return
	}
	d.barNode.SetVisible(d.panelOpen)
	if !d.panelOpen {
		return
	}
	d.barNode.SetStackPositionPaint(geom.Pt(d.segX[d.activeEnd]+1, dpMetricsFor(d.Size).h-2))
	d.barNode.SetFixedSizePaint(d.segW[d.activeEnd], 2)
	d.barNode.MarkNeedsPaint()
}

// Show 程序化打开面板（锚=最近构建的触发框节点；测试/自动化用）。
func (d *DatePicker) Show(ctx *ui.BuildContext) {
	if d.childNode == nil || d.Disabled {
		return
	}
	d.openPanel(ctx, d.childNode, ctx.ThemeOr(), d.activeEnd)
}

// Close 关闭面板（取消未提交的临时值）。
func (d *DatePicker) Close() {
	if d.host != nil && d.handle != 0 {
		d.host.Close(d.handle)
	}
}

// openPanel 打开面板。
func (d *DatePicker) openPanel(ctx *ui.BuildContext, anchor *scene.Node, th *theme.Data, activeEnd int) {
	if d.Disabled || d.handle != 0 || ctx == nil || ctx.Overlay == nil {
		return
	}
	d.host = ctx.Overlay
	d.showCtx = ctx
	d.panelOpen = true
	d.panelMode = "date"
	d.sessValid = true
	d.sessV1, d.sessV2 = d.Value, d.Value2
	if d.Range {
		if activeEnd == 1 && !d.Value2.IsZero() {
			d.activeEnd = 1
		} else if activeEnd == 0 {
			d.activeEnd = 0
		} else if activeEnd == 1 {
			d.activeEnd = 1
		}
	} else {
		d.activeEnd = 0
	}
	// 面板起始月：活动端值 → 另一端 → 今天。
	base := time.Time{}
	if d.Range {
		if d.activeEnd == 1 {
			base = d.Value2
		}
		if base.IsZero() {
			base = d.Value
		}
		if base.IsZero() {
			base = d.Value2
		}
	} else {
		base = d.Value
	}
	if base.IsZero() {
		base = d.nowTime()
	}
	d.viewYear, d.viewMonth = base.Year(), int(base.Month())
	d.updateRangeStage()

	panel := d.buildPanelContainer(ctx, th)
	offsetY := float32(4)
	if d.Range {
		// antd 范围浮层：dropdown-range 上下留 13.33（箭头）+ 4 偏移。
		offsetY = 15
	}
	d.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Offset:    geom.Pt(0, offsetY),
		Size:      geom.Size{W: d.panelWidth(), H: d.panelHeight()},
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor | overlay.DismissEsc,
		Tag:       "datepicker",
		OnTheme:   d.refreshPanel, // 主题变更就地重建面板（保留活动端/悬停态）
		OnClose: func() {
			if d.sessValid {
				d.Value, d.Value2 = d.sessV1, d.sessV2
				d.sessValid = false
				d.updateRangeStage()
				d.syncTriggerText()
			}
			d.clearHoverInput(th)
			d.handle = 0
			d.panelOpen = false
			d.hasHover = false
			d.styleTrigger(th)
			d.syncBar()
		},
		Build: func() *scene.Node { return panel },
	})
	d.styleTrigger(th)
	d.syncBar()
}

// closeOverlay 关闭面板（提交语义：不触发回滚）。
func (d *DatePicker) closeOverlay() {
	d.sessValid = false
	if d.showCtx != nil {
		d.clearHoverInput(d.showCtx.ThemeOr())
	}
	if d.host != nil && d.handle != 0 {
		d.host.Close(d.handle)
	}
	d.handle = 0
	d.panelOpen = false
	d.hasHover = false
}

// panelWidth 当前面板宽（单 288 / 双月 576 / datetime 457）。
func (d *DatePicker) panelWidth() float32 {
	if d.ShowTime {
		return dpPanelW + dpTimePanelW
	}
	if d.Range {
		return dpPanelW * 2
	}
	return dpPanelW
}

// panelHeight 当前面板高（antd：日期 348 / datetime 352 / 双月 309 /
// 月·年·年代 305）。
func (d *DatePicker) panelHeight() float32 {
	if d.panelMode == "month" || d.panelMode == "year" || d.panelMode == "decade" {
		return dpHeaderH + 1 + 4*dpMonthCellH // 305
	}
	base := dpHeaderH + 1 + dpTimeContent // 309
	if d.ShowTime {
		return base + 1 + dpFooterOKH // 352
	}
	if d.Range {
		return base // 309
	}
	return base + 1 + dpFooterH // 348
}

// dpPanelShadowLayers antd boxShadowSecondary 的三层投影在软件光栅下
// 逐层模糊代价过高（457 面板冷开 ~50ms，§6A 阈值 30ms）。按 Chromium
// 合成语义等价近似为单层：0 6 16 / rgba(0,0,0,.10)（视觉半径与浓度
// 取三层包络，见 alignment-cards/datepicker.md）。
func dpPanelShadowLayers() []scene.ShadowSpec {
	return []scene.ShadowSpec{
		{Dx: 0, Dy: 6, Blur: 16, Color: geom.RGBAa(0, 0, 0, 26)},
	}
}

// refreshPanel 原地重建面板内容（浮层子树不随根重建）。
func (d *DatePicker) refreshPanel() {
	ctx := d.showCtx
	if ctx == nil || ctx.Overlay == nil || d.panelNode == nil {
		return
	}
	th := ctx.ThemeOr()
	d.clearHoverInput(th)
	d.dateCells = d.dateCells[:0]
	d.hasHover = false
	w, h := d.panelWidth(), d.panelHeight()
	if d.panelRoot != nil {
		d.panelRoot.SetSize2(w, h)
	}
	for _, s := range d.panelShadows {
		s.SetSize2(w, h)
	}
	d.panelNode.SetSize2(w, h)
	d.panelNode.RemoveAll()
	d.buildPanelInto(ctx, th, d.panelNode)
	d.panelNode.MarkNeedsLayout()
	ctx.Overlay.Relayout()
}

// requestRefresh 合并调度一次面板重建（事件分发内不直接换树）。
func (d *DatePicker) requestRefresh() {
	if d.refreshQueued {
		return
	}
	d.refreshQueued = true
	uiPost(d.showCtx, func() {
		d.refreshQueued = false
		d.refreshPanel()
	})
}

// updateRangeStage 由值推导范围阶段（恰一端有值 = 1）。
func (d *DatePicker) updateRangeStage() {
	if !d.Range {
		d.rangeStage = 0
		return
	}
	if d.Value.IsZero() != d.Value2.IsZero() {
		d.rangeStage = 1
	} else {
		d.rangeStage = 0
	}
}

// activeValue 范围活动端的值（单值恒 Value）。
func (d *DatePicker) activeValue() time.Time {
	if d.Range && d.activeEnd == 1 {
		return d.Value2
	}
	return d.Value
}

// previewAnchor 范围悬停预览的另一端：活动端为待替换端，锚=另一端。
func (d *DatePicker) previewAnchor() (time.Time, bool) {
	if !d.Range {
		return time.Time{}, false
	}
	other := d.Value2
	if d.activeEnd == 1 {
		other = d.Value
	}
	return other, !other.IsZero()
}

// dateHoverValue 日期格悬停值：showTime 下保留活动端时分秒（无值取 Now，
// 同 defaultOpenValue）。
func (d *DatePicker) dateHoverValue(date time.Time) time.Time {
	if !d.ShowTime {
		return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.Local)
	}
	base := d.activeValue()
	if base.IsZero() {
		base = d.nowTime()
	}
	return time.Date(date.Year(), date.Month(), date.Day(), base.Hour(), base.Minute(), base.Second(), 0, time.Local)
}

// timeHoverValue 时间列悬停值（triggerDateTmpl = value || pickerValue || now）。
func (d *DatePicker) timeHoverValue(colIdx, v int) time.Time {
	base := d.activeValue()
	if base.IsZero() {
		base = d.nowTime()
	}
	hh, mm, ss := base.Hour(), base.Minute(), base.Second()
	switch colIdx {
	case 0:
		hh = v
	case 1:
		mm = v
	case 2:
		ss = v
	}
	return time.Date(base.Year(), base.Month(), base.Day(), hh, mm, ss, 0, time.Local)
}

// bigCellHoverValue 月/年/年代格悬停值：沿用基准日期的月/日（越界钳制），
// 与 rc-picker baseDate 保留月日语义一致。
func (d *DatePicker) bigCellHoverValue(kind string, y, m, ds int) time.Time {
	base := d.activeValue()
	if base.IsZero() {
		base = d.nowTime()
	}
	hh, mm, ss := 0, 0, 0
	if d.ShowTime {
		hh, mm, ss = base.Hour(), base.Minute(), base.Second()
	}
	clampDay := func(year, month int) int {
		day := base.Day()
		last := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.Local).Day()
		if day > last {
			day = last
		}
		return day
	}
	switch kind {
	case "month":
		return time.Date(y, time.Month(m), clampDay(y, m), hh, mm, ss, 0, time.Local)
	case "year":
		mo := int(base.Month())
		return time.Date(y, time.Month(mo), clampDay(y, mo), hh, mm, ss, 0, time.Local)
	}
	mo := int(base.Month())
	return time.Date(ds, time.Month(mo), clampDay(ds, mo), hh, mm, ss, 0, time.Local)
}

// setHoverInput 悬停时把触发框对应输入显示为悬停值（antd helped →
// 占位色淡灰），活动端/单值；非活动端保持原值。
func (d *DatePicker) setHoverInput(th *theme.Data, hv time.Time) {
	m := dpMetricsFor(d.Size)
	font := ui.FontOf(th, m.font)
	src := d.displayText(hv)
	l := text.LayoutText(src, font, text.Options{})
	if d.Range {
		node := d.segText[d.activeEnd]
		if node == nil {
			return
		}
		node.SetTextPaint(scene.TextSpec{Src: src, Layout: l, Color: th.Color.TextPlaceholder})
		return
	}
	if d.triggerText == nil {
		return
	}
	d.triggerText.SetTextPaint(scene.TextSpec{Src: src, Layout: l, Color: th.Color.TextPlaceholder})
}

// clearHoverInput 还原触发框文本（离开/关闭/刷新时）。
func (d *DatePicker) clearHoverInput(th *theme.Data) {
	if th == nil {
		return
	}
	m := dpMetricsFor(d.Size)
	font := ui.FontOf(th, m.font)
	if d.Range {
		for i := 0; i < 2; i++ {
			node := d.segText[i]
			if node == nil {
				continue
			}
			val := d.Value
			if i == 1 {
				val = d.Value2
			}
			src, color := d.rangePlaceholder(i), th.Color.TextPlaceholder
			if !val.IsZero() {
				src, color = d.displayText(val), th.Color.Text
			}
			if d.Disabled {
				color = th.Color.TextPlaceholder
			}
			l := text.LayoutText(src, font, text.Options{})
			node.SetTextPaint(scene.TextSpec{Src: src, Layout: l, Color: color})
		}
		return
	}
	if d.triggerText == nil {
		return
	}
	src := d.Placeholder
	if src == "" {
		src = "请选择日期"
	}
	color := th.Color.TextPlaceholder
	if !d.Value.IsZero() {
		src, color = d.displayText(d.Value), th.Color.Text
	}
	if d.Disabled {
		color = th.Color.TextPlaceholder
	}
	l := text.LayoutText(src, font, text.Options{})
	d.triggerText.SetTextPaint(scene.TextSpec{Src: src, Layout: l, Color: color})
}

// buildPanelContainer 构建浮层根（三叠阴影 + 面板 + 范围箭头）。
func (d *DatePicker) buildPanelContainer(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	w, h := d.panelWidth(), d.panelHeight()
	root := scene.Stack()
	root.SetSize2(w, h)
	d.panelRoot = root
	d.panelShadows = d.panelShadows[:0]
	for _, layer := range dpPanelShadowLayers() {
		sp := layer
		s := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.Surface),
			Radius: th.Radius.LG,
			Shadow: &sp,
		}).SetSize2(w, h)
		d.panelShadows = append(d.panelShadows, s)
		root.Add(s)
	}
	panel := scene.Box(scene.BoxSpec{})
	panel.SetSize2(w, h)
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-panel"})
	d.panelBox = panel
	d.panelNode = panel
	root.Add(panel)
	if d.Range {
		arrow := dpRangeArrowNode(th)
		dpKeep(arrow).SetStackPosition(geom.Pt(28.5, -8))
		root.Add(arrow)
	}
	d.buildPanelInto(ctx, th, panel)
	return root
}

// buildPanelInto 把当前模式的面板+页脚填进内容盒。
func (d *DatePicker) buildPanelInto(ctx *ui.BuildContext, th *theme.Data, outer *scene.Node) {
	outer.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: th.Radius.LG})

	content := scene.Flex(scene.Vertical, 0)
	row := scene.Flex(scene.Horizontal, 0)
	if d.ShowTime {
		// 单 datetime 面板：面板序号恒 0（活动端只决定数据，不做月份偏移）。
		row.Add(d.buildDatePanel(ctx, th, 0))
		row.Add(d.buildTimePanel(ctx, th))
	} else if d.Range {
		row.Add(d.buildDatePanel(ctx, th, 0))
		row.Add(d.buildDatePanel(ctx, th, 1))
	} else {
		row.Add(d.buildDatePanel(ctx, th, 0))
	}
	content.Add(row)
	if f := d.buildFooter(ctx, th); f != nil {
		content.Add(f)
	}
	outer.Add(content)
}

// panelMonth 第 idx 面板的月份（范围第二面板 +1 月）。
func (d *DatePicker) panelMonth(idx int) (int, int) {
	y, m := d.viewYear, d.viewMonth+idx
	for m > 12 {
		m -= 12
		y++
	}
	for m < 1 {
		m += 12
		y--
	}
	return y, m
}

// buildDatePanel 构建 1 个 288 宽面板（按 panelMode 分派）。
func (d *DatePicker) buildDatePanel(ctx *ui.BuildContext, th *theme.Data, idx int) *scene.Node {
	switch d.panelMode {
	case "month":
		return d.buildMonthPanel(ctx, th, idx)
	case "year":
		return d.buildYearPanel(ctx, th, idx)
	case "decade":
		return d.buildDecadePanel(ctx, th, idx)
	}
	return d.buildDayPanel(ctx, th, idx)
}

// panelHeader 通用头部（40 高 + 底边 1px split）。
func (d *DatePicker) panelHeader(ctx *ui.BuildContext, th *theme.Data, idx int, view *scene.Node, kind string) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	head := scene.Flex(scene.Horizontal, 0)
	head.SetSize2(dpPanelW, dpHeaderH)
	head.SetPadding(geom.InLTRB(8, 0, 8, 0))
	head.SetCrossAlign(scene.CrossCenter)
	hidePrev := d.Range && !d.ShowTime && idx == 1
	hideNext := d.Range && !d.ShowTime && idx == 0
	addNav := func(dir int, double bool, label string, hidden bool, action func()) {
		btn := scene.Stack()
		btn.SetSize2(dpNavBtnW, dpHeaderH)
		// 每个图标独立颜色（共享变量会让悬停一个箭头时全部变色）。
		icColor := th.Color.Icon
		ic := newChevronIcon(&icColor, dir, double)
		if hidden {
			ic.node.SetVisible(false)
		} else {
			btn.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer})
			if ctx.Input != nil {
				ctx.Input.Set(btn, input.Handler{
					Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						action()
						return true
					},
					Enter: func(*input.PointerEvent) { icColor = th.Color.Text; ic.node.MarkNeedsPaint() },
					Leave: func(*input.PointerEvent) { icColor = th.Color.Icon; ic.node.MarkNeedsPaint() },
				})
			}
		}
		btn.Add(ic.node)
		head.Add(btn)
	}
	if kind == "date" {
		addNav(-1, true, "date-nav-super-prev", hidePrev, func() { d.shiftView(-1, idx) })
		addNav(-1, false, "date-nav-prev", hidePrev, func() { d.shiftView(-2, idx) })
	} else {
		addNav(-1, true, "date-nav-super-prev", hidePrev, func() { d.shiftView(-1, idx) })
	}
	head.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
	if view != nil {
		head.Add(view)
	}
	head.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
	if kind == "date" {
		addNav(1, false, "date-nav-next", hideNext, func() { d.shiftView(2, idx) })
		addNav(1, true, "date-nav-super-next", hideNext, func() { d.shiftView(1, idx) })
	} else {
		addNav(1, true, "date-nav-super-next", hideNext, func() { d.shiftView(1, idx) })
	}
	col.Add(head)
	col.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(dpPanelW, 1))
	return col
}

// shiftView 面板导航（±1 超级（年/十年/世纪），±2 月份）。
func (d *DatePicker) shiftView(step, idx int) {
	switch d.panelMode {
	case "month":
		d.viewYear += step
	case "year":
		d.viewYear += step * 10
	case "decade":
		d.viewYear += step * 100
	default:
		if step == 2 || step == -2 {
			d.viewYear, d.viewMonth = d.panelMonth(idx)
			d.viewMonth += step / 2
			for d.viewMonth > 12 {
				d.viewMonth -= 12
				d.viewYear++
			}
			for d.viewMonth < 1 {
				d.viewMonth += 12
				d.viewYear--
			}
		} else {
			d.viewYear += step
		}
	}
	d.requestRefresh()
}

// viewBtn 头部视图按钮（年月/年/十年区间文本，hover 主色）。
func (d *DatePicker) viewBtn(ctx *ui.BuildContext, th *theme.Data, label, txt string, action func()) *scene.Node {
	font := ui.FontOf(th, th.Font.SizeBase)
	font.Weight = text.SemiBold
	layout := text.LayoutText(txt, font, text.Options{})
	n := scene.Stack()
	n.SetSize2(layout.Size.W, dpHeaderH)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer})
	tv := scene.Text(scene.TextSpec{Src: txt, Layout: layout, Color: th.Color.Text})
	dpKeep(tv).SetStackPosition(geom.Pt(0, (dpHeaderH-layout.Size.H)/2))
	n.Add(tv)
	if ctx.Input != nil {
		ctx.Input.Set(n, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				action()
				return true
			},
			Enter: func(*input.PointerEvent) {
				tv.SetTextPaint(scene.TextSpec{Src: txt, Layout: layout, Color: th.Color.Primary})
			},
			Leave: func(*input.PointerEvent) {
				tv.SetTextPaint(scene.TextSpec{Src: txt, Layout: layout, Color: th.Color.Text})
			},
		})
	}
	return n
}

// buildDayPanel 日期面板（6×7 含邻月）。
func (d *DatePicker) buildDayPanel(ctx *ui.BuildContext, th *theme.Data, idx int) *scene.Node {
	y, m := d.panelMonth(idx)
	yearTxt := fmt.Sprintf("%d年", y)
	monthTxt := fmt.Sprintf("%d月", m)
	yearBtn := d.viewBtn(ctx, th, "date-panel-year-btn", yearTxt, func() {
		d.panelMode = "year"
		d.requestRefresh()
	})
	monthBtn := d.viewBtn(ctx, th, "date-panel-month-btn", monthTxt, func() {
		d.panelMode = "month"
		d.requestRefresh()
	})
	monthBtn.SetMargin(geom.InLTRB(8, 0, 0, 0))
	view := scene.Flex(scene.Horizontal, 0)
	view.SetCrossAlign(scene.CrossCenter)
	view.Add(yearBtn)
	view.Add(monthBtn)
	wrap := scene.Flex(scene.Vertical, 0)
	wrap.Add(d.panelHeader(ctx, th, idx, view, "date"))

	body := scene.Flex(scene.Vertical, 0)
	body.SetPadding(geom.InLTRB(dpBodyPadX, dpBodyPadY, dpBodyPadX, dpBodyPadY))
	week := scene.Flex(scene.Horizontal, 0)
	for _, w := range []string{"一", "二", "三", "四", "五", "六", "日"} {
		cell := scene.Stack()
		cell.SetSize2(dpCellW, dpCellW)
		l := text.LayoutText(w, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tv := scene.Text(scene.TextSpec{Src: w, Layout: l, Color: th.Color.Text})
		dpKeep(tv).SetStackPosition(geom.Pt((dpCellW-l.Size.W)/2, (dpCellW-l.Size.H)/2))
		cell.Add(tv)
		week.Add(cell)
	}
	body.Add(week)
	first := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local)
	offset := (int(first.Weekday()) + 6) % 7
	start := first.AddDate(0, 0, -offset)
	today := d.nowTime()
	for r := 0; r < 6; r++ {
		rowRow := scene.Flex(scene.Horizontal, 0)
		for c := 0; c < 7; c++ {
			date := start.AddDate(0, 0, r*7+c)
			rowRow.Add(d.buildDayCell(ctx, th, date, date.Month() == first.Month(), today))
		}
		body.Add(rowRow)
	}
	wrap.Add(body)
	return wrap
}

// buildDayCell 单个日期格（36×36，含 36×24 区间带 + 24×24 内格）。
func (d *DatePicker) buildDayCell(ctx *ui.BuildContext, th *theme.Data, date time.Time, inView bool, today time.Time) *scene.Node {
	rec := &dpCellRec{date: date}
	disabled := d.DisabledDate != nil && d.DisabledDate(date)
	rec.disabled = disabled
	rec.today = inView && dpSameDay(date, today)

	var startV, endV time.Time
	if d.Range {
		startV, endV = d.Value, d.Value2
	} else {
		startV = d.Value
	}
	rec.start = !startV.IsZero() && dpSameDay(date, startV)
	rec.end = d.Range && !endV.IsZero() && dpSameDay(date, endV)
	if d.Range && !startV.IsZero() && !endV.IsZero() {
		lo, hi := startV, endV
		if hi.Before(lo) {
			lo, hi = hi, lo
		}
		rec.inRange = dpDayAfter(date, lo) && dpDayAfter(hi, date)
	}
	selected := rec.start || rec.end

	band := scene.Box(scene.BoxSpec{}).SetSize2(dpCellW, dpInner)
	dpKeep(band).SetStackPosition(geom.Pt(0, (dpCellH-dpInner)/2))
	band.SetVisible(false)
	rec.band = band

	inner := scene.Stack()
	inner.SetSize2(dpInner, dpInner)
	dpKeep(inner).SetStackPosition(geom.Pt((dpCellW-dpInner)/2, (dpCellH-dpInner)/2))
	rec.inner = inner
	// antd cellRender：返回内容**替换**默认内格内容（nil=默认数字）；
	// 自定义内容按 24×24 内格居中（官方 demo 复用 cell-inner 尺寸）。
	// 自定义格不绘制默认选中底/今天描边/hover 底（dpInnerPaint）——官方
	// 通过 cell-inner 类继承这些样式，演示里内联 radius 50% 使选中呈实心
	// 圆；wg 无类样式通道，按覆盖语义由自定义内容自绘，避免默认方框与
	// 圆形叠加。
	var custom ui.Widget
	if d.DateCellRender != nil {
		custom = d.DateCellRender(date)
	}
	rec.custom = custom != nil
	fill := geom.Color{}
	if selected {
		if disabled {
			fill = th.Color.BgTextHover
		} else {
			fill = th.Color.Primary
		}
	}
	rec.baseFill = fill
	inner.SetBox(d.dpInnerPaint(rec, d.cellInnerSpec(th, rec, fill)))

	num := fmt.Sprintf("%d", date.Day())
	plain := th.Color.Text
	if !inView || disabled {
		plain = th.Color.TextPlaceholder
	}
	fg := plain
	if selected && !disabled {
		fg = th.Color.OnPrimary
	}
	rec.num = num
	rec.plainText = plain
	// 文本一律 keepSize + 显式中点定位（Flex 的交叉轴有界测量会把文本
	// 撑满父宽，导致选中主色块内数字左偏——真窗反馈根因）。
	if custom != nil {
		// Flex 包裹自然居中（Build 期自定义节点的 Size() 未布局=0，
		// 不能用它算偏移——否则圆圈整体右下错位、数字出框）。
		wrap := scene.Flex(scene.Vertical, 0)
		wrap.SetSize2(dpInner, dpInner)
		wrap.SetMainAlign(scene.MainCenter)
		wrap.SetCrossAlign(scene.CrossCenter)
		wrap.SetHit(scene.HitSpec{Label: "date-cell-render"})
		wrap.Add(custom.Build(ctx))
		inner.Add(wrap)
	} else {
		l := text.LayoutText(num, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tv := scene.Text(scene.TextSpec{Src: num, Layout: l, Color: fg})
		dpKeep(tv).SetStackPosition(geom.Pt((dpInner-l.Size.W)/2, (dpInner-l.Size.H)/2))
		rec.layout = l
		rec.txt = tv
		inner.Add(tv)
	}

	cell := scene.Stack()
	cell.SetSize2(dpCellW, dpCellH)
	cell.Add(band)
	cell.Add(inner)
	rec.cell = cell

	label := "date-cell-adjacent"
	if disabled {
		label = "date-cell-disabled"
	} else if inView {
		label = "date-cell"
	}
	cursor := scene.CursorPointer
	if disabled {
		cursor = scene.CursorNotAllowed
	}
	rec.cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cursor, Disabled: disabled})
	d.dateCells = append(d.dateCells, rec)

	if !disabled && ctx.Input != nil {
		ctx.Input.Set(rec.cell, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				d.selectDate(date)
				return true
			},
			Enter: func(*input.PointerEvent) {
				d.setHoverInput(th, d.dateHoverValue(date))
				d.hoverCell(rec, th, true)
			},
			Leave: func(*input.PointerEvent) {
				d.clearHoverInput(th)
				d.hoverCell(rec, th, false)
			},
		})
	}
	d.applyStaticCell(th, rec)
	return rec.cell
}

// cellInnerSpec 内格盒子（选中/今天/区间端点分角）。
// cellInnerSpecFor 内格样式（committed 与 hover 预览共用同一几何规则）。
func (d *DatePicker) cellInnerSpecFor(th *theme.Data, today, disabled, startSel, endSel bool, fill geom.Color) scene.BoxSpec {
	spec := scene.BoxSpec{Fill: scene.Solid(fill)}
	if d.Range && (startSel || endSel) && !(startSel && endSel) {
		r := th.Radius.SM
		if startSel {
			spec.Corners = &scene.Corners{TL: r, BL: r}
		} else {
			spec.Corners = &scene.Corners{TR: r, BR: r}
		}
	} else {
		spec.Radius = th.Radius.SM
	}
	if today && !startSel && !endSel {
		c := th.Color.Primary
		if disabled {
			c = th.Color.TextPlaceholder
		}
		spec.Border = scene.Stroke(c, 1)
	}
	return spec
}

// cellInnerSpec 已提交状态的 rec 样式。
func (d *DatePicker) cellInnerSpec(th *theme.Data, rec *dpCellRec, fill geom.Color) scene.BoxSpec {
	return d.cellInnerSpecFor(th, rec.today, rec.disabled, rec.start, rec.end, fill)
}

// dpInnerPaint 内格样式：自定义格为空样式——选中底/今天描边/hover 底全部
// 由自定义内容自绘（官方 demo 经 cell-inner 类继承这些样式并以内联
// radius 50% 呈实心圆；wg 无类样式通道，按覆盖语义交给自定义内容，
// 避免默认方框与圆形叠加）。
func (d *DatePicker) dpInnerPaint(rec *dpCellRec, spec scene.BoxSpec) scene.BoxSpec {
	if rec.custom {
		return scene.BoxSpec{}
	}
	return spec
}

// dpSameDay 同日（忽略时刻）。
func dpSameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// dpDayAfter b 在 a 之后（日期粒度，严格）。
func dpDayAfter(a, b time.Time) bool {
	aa := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, a.Location())
	bb := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, b.Location())
	return aa.After(bb)
}

// dpSetBand 统一区间带（committed/preview 共用；半带按端点方向）。
func dpSetBand(th *theme.Data, band *scene.Node, disabled, bandStart, bandEnd, inRange, sameRange bool) {
	if band == nil {
		return
	}
	if disabled {
		band.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceDisabled)})
		band.SetStackPosition(geom.Pt(0, (dpCellH-dpInner)/2))
		band.SetFixedSizePaint(dpCellW, dpInner)
		band.SetVisible(true)
		return
	}
	if sameRange || (!bandStart && !bandEnd && !inRange) {
		band.SetVisible(false)
		return
	}
	band.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg)})
	band.SetStackPosition(geom.Pt(0, (dpCellH-dpInner)/2))
	switch {
	case bandStart:
		band.SetStackPosition(geom.Pt(dpCellW/2, (dpCellH-dpInner)/2))
		band.SetFixedSizePaint(dpCellW/2, dpInner)
	case bandEnd:
		band.SetFixedSizePaint(dpCellW/2, dpInner)
	default:
		band.SetFixedSizePaint(dpCellW, dpInner)
	}
	band.SetVisible(true)
}

// applyStaticCell 已提交状态（band/inner/text 全量还原）。
func (d *DatePicker) applyStaticCell(th *theme.Data, rec *dpCellRec) {
	fill := geom.Color{}
	if rec.start || rec.end {
		if rec.disabled {
			fill = th.Color.BgTextHover
		} else {
			fill = th.Color.Primary
		}
	}
	rec.baseFill = fill
	rec.inner.SetBox(d.dpInnerPaint(rec, d.cellInnerSpec(th, rec, fill)))
	rec.inner.MarkNeedsPaint()
	if rec.txt != nil {
		tc := rec.plainText
		if (rec.start || rec.end) && !rec.disabled {
			tc = th.Color.OnPrimary
		}
		rec.txt.SetTextPaint(scene.TextSpec{Src: rec.num, Layout: rec.layout, Color: tc})
	}
	bs, be, br := false, false, false
	same := false
	if d.Range {
		bs, be, br = rec.start, rec.end, rec.inRange
		if !d.Value.IsZero() && !d.Value2.IsZero() {
			same = dpSameDay(d.Value, d.Value2)
		}
	}
	dpSetBand(th, rec.band, rec.disabled, bs, be, br, same)
}

// applyPreviewCell 悬停预览态：锚点保持主色（外侧圆角），hover 端仅半带。
// 活动端旧的起止态在预览期不再显示（antd hoverValues 替换语义）。
func (d *DatePicker) applyPreviewCell(th *theme.Data, rec *dpCellRec, anchor, lo, hi time.Time) {
	if rec.disabled {
		d.applyStaticCell(th, rec)
		return
	}
	sameRange := dpSameDay(lo, hi)
	in := dpDayAfter(rec.date, lo) && dpDayAfter(hi, rec.date)
	isAnchor := dpSameDay(rec.date, anchor)
	startSel := isAnchor && !sameRange && dpSameDay(rec.date, lo)
	endSel := isAnchor && !sameRange && dpSameDay(rec.date, hi)
	fill := geom.Color{}
	if isAnchor {
		fill = th.Color.Primary
	}
	rec.inner.SetBox(d.dpInnerPaint(rec, d.cellInnerSpecFor(th, rec.today, false, startSel, endSel, fill)))
	rec.inner.MarkNeedsPaint()
	if rec.txt != nil {
		tc := rec.plainText
		if isAnchor {
			tc = th.Color.OnPrimary
		}
		rec.txt.SetTextPaint(scene.TextSpec{Src: rec.num, Layout: rec.layout, Color: tc})
	}
	dpSetBand(th, rec.band, false,
		!sameRange && dpSameDay(rec.date, lo),
		!sameRange && dpSameDay(rec.date, hi), in, sameRange)
}

// hoverCell 悬停：范围预览（锚=活动端另一端；完整区间重选同样跟随）
// + 单格底色。
func (d *DatePicker) hoverCell(rec *dpCellRec, th *theme.Data, enter bool) {
	if rec.disabled {
		return
	}
	if enter {
		if anchor, ok := d.previewAnchor(); ok {
			lo, hi := anchor, rec.date
			if hi.Before(lo) {
				lo, hi = hi, lo
			}
			if !d.hasHover {
				for _, r := range d.dateCells {
					d.applyPreviewCell(th, r, anchor, lo, hi)
				}
			} else {
				// 增量：只重画进出区间的格、旧/新端点与 hover 格、锚点格。
				oldLo, oldHi, oldHover := d.previewLo, d.previewHi, d.hoverDay
				for _, r := range d.dateCells {
					inOld := dpDayInRange(r.date, oldLo, oldHi)
					inNew := dpDayInRange(r.date, lo, hi)
					affected := inOld != inNew ||
						dpSameDay(r.date, oldLo) || dpSameDay(r.date, oldHi) ||
						dpSameDay(r.date, lo) || dpSameDay(r.date, hi) ||
						dpSameDay(r.date, oldHover) || dpSameDay(r.date, rec.date) ||
						dpSameDay(r.date, anchor)
					if affected {
						d.applyPreviewCell(th, r, anchor, lo, hi)
					}
				}
			}
			d.previewLo, d.previewHi = lo, hi
			d.hasHover = true
			d.hoverDay = rec.date
			if !dpSameDay(rec.date, anchor) {
				rec.inner.SetBox(d.dpInnerPaint(rec, d.cellInnerSpecFor(th, rec.today, false, false, false, th.Color.SurfaceDisabled)))
				rec.inner.MarkNeedsPaint()
			}
			return
		}
		if !rec.start && !rec.end {
			rec.inner.SetBox(d.dpInnerPaint(rec, d.cellInnerSpecFor(th, rec.today, false, false, false, th.Color.SurfaceDisabled)))
			rec.inner.MarkNeedsPaint()
		}
		return
	}
	if d.Range && d.hasHover {
		d.hasHover = false
		for _, r := range d.dateCells {
			d.applyStaticCell(th, r)
		}
		return
	}
	d.applyStaticCell(th, rec)
}

// dpDayInRange 日期是否落在 [lo,hi]（日期粒度，含端点）。
func dpDayInRange(d, lo, hi time.Time) bool {
	dd := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location())
	ll := time.Date(lo.Year(), lo.Month(), lo.Day(), 0, 0, 0, 0, lo.Location())
	hh := time.Date(hi.Year(), hi.Month(), hi.Day(), 0, 0, 0, 0, hi.Location())
	return !dd.Before(ll) && !dd.After(hh)
}

// selectDate 日期格点击（单选提交 / 范围两击语义）。
func (d *DatePicker) selectDate(date time.Time) {
	if d.Disabled {
		return
	}
	t := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.Local)
	if d.ShowTime {
		// 保留活动端时分秒；无值用 defaultOpenValue（antd 默认 dayjs()=Now）。
		base := d.activeValue()
		if base.IsZero() {
			base = d.nowTime()
		}
		t = time.Date(date.Year(), date.Month(), date.Day(), base.Hour(), base.Minute(), base.Second(), 0, time.Local)
	}
	if d.Range {
		if d.activeEnd == 0 {
			d.Value = t
		} else {
			d.Value2 = t
		}
		d.updateRangeStage()
		d.syncTriggerText()
		if !d.ShowTime {
			if !d.Value.IsZero() && !d.Value2.IsZero() {
				d.commitRange()
				return
			}
			d.activeEnd = 1
			d.syncBar()
		}
		d.requestRefresh()
		return
	}
	d.Value = t
	d.syncTriggerText()
	if d.ShowTime {
		d.requestRefresh()
		return
	}
	d.commitSingle()
}

// sortRange 区间升序（antd orderDates 语义 = 自动交换）。
func (d *DatePicker) sortRange() {
	if !d.Value.IsZero() && !d.Value2.IsZero() && d.Value2.Before(d.Value) {
		d.Value, d.Value2 = d.Value2, d.Value
	}
}

// commitSingle 单值提交并关闭。
func (d *DatePicker) commitSingle() {
	if d.Value.IsZero() {
		return
	}
	if d.OnChange != nil {
		d.OnChange(d.Value)
	}
	d.closeOverlay()
}

// commitRange 区间提交并关闭。
func (d *DatePicker) commitRange() {
	if d.Value.IsZero() || d.Value2.IsZero() {
		return
	}
	d.sortRange()
	d.rangeStage = 0
	if d.OnChangeRange != nil {
		d.OnChangeRange(d.Value, d.Value2)
	}
	d.closeOverlay()
}

// buildMonthPanel 月面板（antd MonthPanel：3×4、60×24 内格）。
func (d *DatePicker) buildMonthPanel(ctx *ui.BuildContext, th *theme.Data, idx int) *scene.Node {
	y, _ := d.panelMonth(idx)
	yearTxt := fmt.Sprintf("%d年", y)
	view := d.viewBtn(ctx, th, "date-panel-year-btn", yearTxt, func() {
		d.panelMode = "year"
		d.requestRefresh()
	})
	wrap := scene.Flex(scene.Vertical, 0)
	wrap.Add(d.panelHeader(ctx, th, idx, view, "month"))
	body := scene.Flex(scene.Vertical, 0)
	body.SetPadding(geom.InLTRB(8, 0, 8, 0))
	for r := 0; r < 4; r++ {
		row := scene.Flex(scene.Horizontal, 0)
		for c := 0; c < 3; c++ {
			row.Add(d.buildMonthCell(ctx, th, idx, y, r*3+c+1))
		}
		body.Add(row)
	}
	wrap.Add(body)
	return wrap
}

// buildMonthCell 月格（90.67×66，内格 60×24）。点击后：左面板 m、右面板
// m-1 —— 两面板共享基准月，保证所点月落在被点的面板上（rc 分端 pickerValue）。
func (d *DatePicker) buildMonthCell(ctx *ui.BuildContext, th *theme.Data, idx, y, m int) *scene.Node {
	start := !d.Value.IsZero() && d.Value.Year() == y && int(d.Value.Month()) == m
	end := d.Range && !d.Value2.IsZero() && d.Value2.Year() == y && int(d.Value2.Month()) == m
	inRange := false
	if d.Range && !d.Value.IsZero() && !d.Value2.IsZero() {
		lo, hi := d.Value, d.Value2
		if hi.Before(lo) {
			lo, hi = hi, lo
		}
		idxCur := y*12 + m
		loIdx := lo.Year()*12 + int(lo.Month())
		hiIdx := hi.Year()*12 + int(hi.Month())
		inRange = idxCur > loIdx && idxCur < hiIdx
	}
	disabled := d.DisabledDate != nil &&
		d.DisabledDate(time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local)) &&
		d.DisabledDate(time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.Local))
	action := func() {
		d.viewYear = y
		d.viewMonth = m - idx
		for d.viewMonth < 1 {
			d.viewMonth += 12
			d.viewYear--
		}
		d.panelMode = "date"
		d.requestRefresh()
	}
	hover := d.bigCellHoverValue("month", y, m, 0)
	return d.buildBigCell(ctx, th, fmt.Sprintf("%d月", m), true, start || end, disabled,
		start, end, inRange, hover, "date-month-cell", action)
}

// buildYearPanel 年面板（3×4，十年区间）。
func (d *DatePicker) buildYearPanel(ctx *ui.BuildContext, th *theme.Data, idx int) *scene.Node {
	y, _ := d.panelMonth(idx)
	start := (y / 10) * 10
	txt := fmt.Sprintf("%d-%d", start, start+9)
	view := d.viewBtn(ctx, th, "date-panel-decade-btn", txt, func() {
		d.panelMode = "decade"
		d.requestRefresh()
	})
	wrap := scene.Flex(scene.Vertical, 0)
	wrap.Add(d.panelHeader(ctx, th, idx, view, "year"))
	body := scene.Flex(scene.Vertical, 0)
	body.SetPadding(geom.InLTRB(8, 0, 8, 0))
	for r := 0; r < 4; r++ {
		row := scene.Flex(scene.Horizontal, 0)
		for c := 0; c < 3; c++ {
			year := start - 1 + r*3 + c
			disabled := false
			if d.DisabledDate != nil {
				disabled = d.DisabledDate(time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)) &&
					d.DisabledDate(time.Date(year, 12, 31, 0, 0, 0, 0, time.Local))
			}
			ys := !d.Value.IsZero() && d.Value.Year() == year
			ye := d.Range && !d.Value2.IsZero() && d.Value2.Year() == year
			yin := false
			if d.Range && !d.Value.IsZero() && !d.Value2.IsZero() {
				lo, hi := d.Value.Year(), d.Value2.Year()
				if hi < lo {
					lo, hi = hi, lo
				}
				yin = year > lo && year < hi
			}
			row.Add(d.buildBigCell(ctx, th, fmt.Sprintf("%d", year), year >= start && year <= start+9,
				ys || ye, disabled, ys, ye, yin, d.bigCellHoverValue("year", year, 0, 0), "date-year-cell", func() {
					d.viewYear = year
					d.panelMode = "month"
					d.requestRefresh()
				}))
		}
		body.Add(row)
	}
	wrap.Add(body)
	return wrap
}

// buildDecadePanel 年代面板（3×4，世纪区间）。
func (d *DatePicker) buildDecadePanel(ctx *ui.BuildContext, th *theme.Data, idx int) *scene.Node {
	y, _ := d.panelMonth(idx)
	start := (y / 100) * 100
	viewTxt := fmt.Sprintf("%d-%d", start, start+99)
	viewFont := ui.FontOf(th, th.Font.SizeBase)
	viewFont.Weight = text.SemiBold
	vl := text.LayoutText(viewTxt, viewFont, text.Options{})
	view := scene.Stack()
	view.SetSize2(vl.Size.W, dpHeaderH)
	tvHead := scene.Text(scene.TextSpec{Src: viewTxt, Layout: vl, Color: th.Color.Text})
	dpKeep(tvHead).SetStackPosition(geom.Pt(0, (dpHeaderH-vl.Size.H)/2))
	view.Add(tvHead)
	wrap := scene.Flex(scene.Vertical, 0)
	wrap.Add(d.panelHeader(ctx, th, idx, view, "decade"))
	body := scene.Flex(scene.Vertical, 0)
	body.SetPadding(geom.InLTRB(8, 0, 8, 0))
	for r := 0; r < 4; r++ {
		row := scene.Flex(scene.Horizontal, 0)
		for c := 0; c < 3; c++ {
			ds := start - 10 + (r*3+c)*10
			txt := fmt.Sprintf("%d-%d", ds, ds+9)
			dsSel := !d.Value.IsZero() && d.Value.Year() >= ds && d.Value.Year() <= ds+9
			deSel := d.Range && !d.Value2.IsZero() && d.Value2.Year() >= ds && d.Value2.Year() <= ds+9
			din := false
			if d.Range && !d.Value.IsZero() && !d.Value2.IsZero() {
				lo, hi := d.Value.Year(), d.Value2.Year()
				if hi < lo {
					lo, hi = hi, lo
				}
				din = ds > lo/10*10 && ds < hi/10*10
			}
			disabled := false
			if d.DisabledDate != nil {
				disabled = d.DisabledDate(time.Date(ds, 1, 1, 0, 0, 0, 0, time.Local)) &&
					d.DisabledDate(time.Date(ds+9, 12, 31, 0, 0, 0, 0, time.Local))
			}
			row.Add(d.buildBigCell(ctx, th, txt, ds >= start && ds <= start+90,
				dsSel || deSel, disabled, dsSel, deSel, din, d.bigCellHoverValue("decade", 0, 0, ds), "date-decade-cell", func() {
					d.viewYear = ds
					d.panelMode = "year"
					d.requestRefresh()
				}))
		}
		body.Add(row)
	}
	wrap.Add(body)
	return wrap
}

// buildBigCell 月/年/年代共用格（90.67×66，内格 60×24）；范围模式带
// 区间带与起止半带/外侧圆角（与日格同构）。
func (d *DatePicker) buildBigCell(ctx *ui.BuildContext, th *theme.Data, txt string, inView, selected, disabled, start, end, inRange bool, hover time.Time, label string, action func()) *scene.Node {
	cell := scene.Stack()
	cell.SetSize2(dpMonthCellW, dpMonthCellH)
	needBand := disabled || (d.Range && !(start && end) && (start || end || inRange))
	if needBand {
		band := scene.Box(scene.BoxSpec{}).SetSize2(dpMonthCellW, dpInner)
		dpKeep(band).SetStackPosition(geom.Pt(0, (dpMonthCellH-dpInner)/2))
		cell.Add(band)
		if disabled {
			band.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceDisabled)})
		} else {
			band.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg)})
			if start {
				dpKeep(band).SetStackPosition(geom.Pt(dpMonthCellW/2, (dpMonthCellH-dpInner)/2))
				band.SetFixedSizePaint(dpMonthCellW/2, dpInner)
			} else if end {
				band.SetFixedSizePaint(dpMonthCellW/2, dpInner)
			}
		}
	}

	l := text.LayoutText(txt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	fg := th.Color.Text
	if !inView {
		fg = th.Color.TextPlaceholder
	}
	if selected {
		fg = th.Color.OnPrimary
	}
	if disabled {
		fg = th.Color.TextPlaceholder
	}
	inner := scene.Stack()
	inner.SetSize2(60, dpInner)
	dpKeep(inner).SetStackPosition(geom.Pt((dpMonthCellW-60)/2, (dpMonthCellH-dpInner)/2))
	spec := scene.BoxSpec{}
	if d.Range && (start || end) && !(start && end) && !disabled {
		r := th.Radius.SM
		if start {
			spec.Corners = &scene.Corners{TL: r, BL: r}
		} else {
			spec.Corners = &scene.Corners{TR: r, BR: r}
		}
	} else {
		spec.Radius = th.Radius.SM
	}
	if selected && !disabled {
		spec.Fill = scene.Solid(th.Color.Primary)
	} else if selected && disabled {
		spec.Fill = scene.Solid(th.Color.BgTextHover)
	}
	inner.SetBox(spec)
	tv := scene.Text(scene.TextSpec{Src: txt, Layout: l, Color: fg})
	dpKeep(tv).SetStackPosition(geom.Pt((60-l.Size.W)/2, (dpInner-l.Size.H)/2))
	inner.Add(tv)
	cell.Add(inner)
	cursor := scene.CursorPointer
	if disabled {
		cursor = scene.CursorNotAllowed
	}
	cell.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: cursor, Disabled: disabled})
	if !disabled && ctx.Input != nil {
		ctx.Input.Set(cell, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				action()
				return true
			},
			Enter: func(*input.PointerEvent) {
				d.setHoverInput(th, hover)
				if !selected {
					inner.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceDisabled), Radius: th.Radius.SM})
					inner.MarkNeedsPaint()
				}
			},
			Leave: func(*input.PointerEvent) {
				d.clearHoverInput(th)
				inner.SetBox(spec)
				inner.MarkNeedsPaint()
			},
		})
	}
	return cell
}

// buildTimePanel 右侧时间面板（169 宽：header 41 + 3 列 56×260）。
func (d *DatePicker) buildTimePanel(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	panel := scene.Stack()
	panel.SetSize2(dpTimePanelW, dpTimeContent+dpHeaderH)
	panel.SetHit(scene.HitSpec{Label: "date-time-panel"})
	panel.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(1, dpTimeContent+dpHeaderH))

	inner := scene.Flex(scene.Vertical, 0)
	inner.SetSize2(dpTimePanelW-1, dpTimeContent+dpHeaderH)
	dpKeep(inner).SetStackPosition(geom.Pt(1, 0))
	panel.Add(inner)

	headTxt := "\u00A0"
	curVal := d.activeValue()
	if !curVal.IsZero() {
		headTxt = curVal.Format("15:04:05")
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	font.Weight = text.SemiBold
	hl := text.LayoutText(headTxt, font, text.Options{})
	headBox := scene.Stack()
	headBox.SetSize2(dpTimePanelW-1, dpHeaderH)
	headBox.SetHit(scene.HitSpec{Label: "date-time-head"})
	tv := scene.Text(scene.TextSpec{Src: headTxt, Layout: hl, Color: th.Color.Text})
	dpKeep(tv).SetStackPosition(geom.Pt((dpTimePanelW-1-hl.Size.W)/2, (dpHeaderH-hl.Size.H)/2))
	headBox.Add(tv)
	inner.Add(headBox)
	inner.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(dpTimePanelW-1, 1))

	cols := scene.Stack()
	cols.SetSize2(dpTimePanelW-1, dpTimeContent)
	row := scene.Flex(scene.Horizontal, 0)
	row.SetSize2(dpTimePanelW-1, dpTimeContent)
	specs := []struct {
		vals  []int
		label string
		cur   int
	}{
		{timeSteps(24, d.HourStep), "date-time-hour", -1},
		{timeSteps(60, d.MinuteStep), "date-time-minute", -1},
		{timeSteps(60, d.SecondStep), "date-time-second", -1},
	}
	if !curVal.IsZero() {
		specs[0].cur = curVal.Hour()
		specs[1].cur = curVal.Minute()
		specs[2].cur = curVal.Second()
	}
	for i := range specs {
		row.Add(d.buildTimeColumn(ctx, th, specs[i].vals, specs[i].label, i, specs[i].cur))
		if i < 2 {
			line := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(1, dpTimeViewH)
			dpKeep(line).SetStackPosition(geom.Pt(float32(i+1)*dpTimeColW, 4))
			cols.Add(line)
		}
	}
	cols.Add(row)
	inner.Add(cols)
	return panel
}

// buildTimeColumn 单列（56 宽 Scroll 260 视口 + 28 格格子）。
func (d *DatePicker) buildTimeColumn(ctx *ui.BuildContext, th *theme.Data, vals []int, label string, colIdx, selected int) *scene.Node {
	wrap := scene.Stack()
	wrap.SetSize2(dpTimeColW, dpTimeContent)
	wrap.SetHit(scene.HitSpec{Label: label + "-col"})
	bg := scene.Box(scene.BoxSpec{}).SetSize2(dpTimeColW, dpTimeViewH)
	dpKeep(bg).SetStackPosition(geom.Pt(0, 4))
	wrap.Add(bg)

	col := scene.Flex(scene.Vertical, 0)
	for _, v := range vals {
		v := v
		sel := selected >= 0 && v == selected
		rowBox := scene.Stack()
		rowBox.SetSize2(dpTimeColW, dpTimeCellH)
		inner := scene.Flex(scene.Horizontal, 0)
		inner.SetSize2(dpTimeColW-8, dpTimeCellH)
		dpKeep(inner).SetStackPosition(geom.Pt(4, 0))
		inner.SetCrossAlign(scene.CrossCenter)
		spec := scene.BoxSpec{Radius: th.Radius.SM}
		if sel {
			spec.Fill = scene.Solid(th.Color.InfoBg)
		}
		inner.SetBox(spec)
		txt := fmt.Sprintf("%02d", v)
		l := text.LayoutText(txt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tv := scene.Text(scene.TextSpec{Src: txt, Layout: l, Color: th.Color.Text})
		tv.SetMargin(geom.InLTRB(14, 0, 0, 0))
		inner.Add(tv)
		rowBox.Add(inner)
		rowBox.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			value := v
			ctx.Input.Set(rowBox, input.Handler{
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					d.selectTimeValue(colIdx, value)
					return true
				},
				Enter: func(*input.PointerEvent) {
					d.setHoverInput(th, d.timeHoverValue(colIdx, value))
					if !sel {
						inner.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceDisabled), Radius: th.Radius.SM})
						inner.MarkNeedsPaint()
					}
				},
				Leave: func(*input.PointerEvent) {
					d.clearHoverInput(th)
					inner.SetBox(spec)
					inner.MarkNeedsPaint()
				},
			})
		}
		col.Add(rowBox)
	}
	noBar := false
	scroll := &Scroll{Axis: scene.Vertical, Width: dpTimeColW, Height: dpTimeViewH, ShowScrollbar: &noBar,
		Child: nodeFn(func(*ui.BuildContext) *scene.Node { return col })}
	contentH := float32(len(vals)) * dpTimeCellH
	maxOff := contentH - dpTimeViewH
	curOff := float32(0)
	if selected >= 0 {
		idx := -1
		for i, v := range vals {
			if v == selected {
				idx = i
				break
			}
		}
		if idx >= 0 {
			curOff = float32(idx)*dpTimeCellH - (dpTimeViewH-dpTimeCellH)/2
			if curOff < 0 {
				curOff = 0
			}
			if curOff > maxOff && maxOff > 0 {
				curOff = maxOff
			}
			scroll.Offset = curOff
		}
	}
	// antd 时间列滚动条：静态隐藏、列 hover 显示、可拖。
	var thumb *scene.Node
	var updateThumb func(float32)
	thumbH := float32(0)
	if maxOff > 0 {
		thumbH = dpTimeViewH * dpTimeViewH / contentH
		if thumbH < 20 {
			thumbH = 20
		}
		thumb = scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Icon), Radius: 4}).SetSize2(8, thumbH)
		dpKeep(thumb).SetStackPosition(geom.Pt(dpTimeColW-8, 4))
		thumb.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-time-bar", Cursor: scene.CursorPointer})
		thumb.SetVisible(false)
		updateThumb = func(off float32) {
			if maxOff <= 0 {
				return
			}
			y := 4 + off/maxOff*(dpTimeViewH-thumbH)
			thumb.SetStackPositionPaint(geom.Pt(dpTimeColW-8, y))
		}
		scroll.OnScroll = func(off float32) {
			curOff = off
			updateThumb(off)
		}
		updateThumb(curOff)
	}
	sn := scroll.Build(ctx)
	dpKeep(sn).SetStackPosition(geom.Pt(0, 4))
	wrap.Add(sn)
	if thumb != nil {
		if ctx.Input != nil {
			startY, startOff := float32(0), float32(0)
			ctx.Input.Set(thumb, input.Handler{
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() {
						return false
					}
					startY, startOff = ev.PosRoot.Y, curOff
					return true
				},
				Capture: func(ev *input.PointerEvent) bool {
					if !ev.Drag() {
						return false
					}
					dy := ev.PosRoot.Y - startY
					scroll.ScrollTo(startOff + dy*maxOff/(dpTimeViewH-thumbH))
					return true
				},
			})
		}
		wrap.Add(thumb)
	}
	// 活动列底色（antd controlItemBgActive 20%）+ hover 显示滚动条。
	if ctx.Input != nil {
		ctx.Input.Set(wrap, input.Handler{
			Enter: func(*input.PointerEvent) {
				bg.SetBox(scene.BoxSpec{Fill: scene.Solid(geom.RGBAa(230, 244, 255, 51))})
				bg.MarkNeedsPaint()
				if thumb != nil {
					thumb.SetVisible(true)
				}
			},
			Leave: func(*input.PointerEvent) {
				bg.SetBox(scene.BoxSpec{})
				bg.MarkNeedsPaint()
				if thumb != nil {
					thumb.SetVisible(false)
				}
			},
		})
	}
	return wrap
}

// selectTimeValue 时间列选择（保留日期，无值取今天）。
func (d *DatePicker) selectTimeValue(colIdx, v int) {
	base := d.Value
	if d.Range && d.activeEnd == 1 {
		base = d.Value2
	}
	if base.IsZero() {
		base = d.nowTime()
	}
	hh, mm, ss := base.Hour(), base.Minute(), base.Second()
	switch colIdx {
	case 0:
		hh = v
	case 1:
		mm = v
	case 2:
		ss = v
	}
	t := time.Date(base.Year(), base.Month(), base.Day(), hh, mm, ss, 0, time.Local)
	if d.Range && d.activeEnd == 1 {
		d.Value2 = t
	} else {
		d.Value = t
	}
	d.updateRangeStage()
	d.syncTriggerText()
	d.requestRefresh()
}

// timeSteps 时间列可取值（步长过滤；<=1 全量）。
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

// buildFooter 页脚（日期：今天；showTime：此刻/确定）。
func (d *DatePicker) buildFooter(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	if d.panelMode != "" && d.panelMode != "date" {
		return nil
	}
	if d.Range && !d.ShowTime {
		return nil
	}
	nowDisabled := d.DisabledDate != nil && d.DisabledDate(d.nowTime())
	w := d.panelWidth()
	col := scene.Flex(scene.Vertical, 0)
	col.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(w, 1))
	row := scene.Flex(scene.Horizontal, 0)
	row.SetCrossAlign(scene.CrossCenter)
	row.SetPadding(geom.InLTRB(12, 0, 12, 0))
	if !d.ShowTime {
		nowTxt := "今天"
		l := text.LayoutText(nowTxt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		fg := th.Color.Primary
		if nowDisabled {
			fg = th.Color.TextPlaceholder
		}
		tv := scene.Text(scene.TextSpec{Src: nowTxt, Layout: l, Color: fg})
		hit := scene.Stack()
		hit.SetSize2(l.Size.W, dpFooterH)
		hit.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-footer-today", Cursor: scene.CursorPointer, Disabled: nowDisabled})
		dpKeep(tv).SetStackPosition(geom.Pt(0, (dpFooterH-l.Size.H)/2))
		hit.Add(tv)
		row.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
		row.Add(hit)
		row.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
		row.SetSize2(w, dpFooterH)
		if ctx.Input != nil && !nowDisabled {
			ctx.Input.Set(hit, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				d.submitNow()
				return true
			}})
		}
		col.Add(row)
		return col
	}
	row.SetSize2(w, dpFooterOKH)
	nowTxt := "此刻"
	l := text.LayoutText(nowTxt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
	fg := th.Color.Primary
	if nowDisabled {
		fg = th.Color.TextPlaceholder
	}
	tv := scene.Text(scene.TextSpec{Src: nowTxt, Layout: l, Color: fg})
	nowHit := scene.Stack()
	nowHit.SetSize2(l.Size.W, dpFooterOKH)
	nowHit.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "date-footer-now", Cursor: scene.CursorPointer, Disabled: nowDisabled})
	dpKeep(tv).SetStackPosition(geom.Pt(0, (dpFooterOKH-l.Size.H)/2))
	nowHit.Add(tv)
	if !d.Range {
		row.Add(nowHit)
		if ctx.Input != nil && !nowDisabled {
			ctx.Input.Set(nowHit, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				d.submitNow()
				return true
			}})
		}
	}
	row.Add(scene.Box(scene.BoxSpec{}).SetFlex(1, scene.FlexTight))
	if d.okBtn == nil {
		d.okBtn = &Button{Type: TypePrimary, Size: ui.SizeSmall}
		d.okBtn.OnClick = func() { d.submitOK() }
	}
	d.okBtn.Text = "确定"
	d.okBtn.Disabled = d.okDisabled()
	btn := d.okBtn.Build(ctx)
	invalid := d.okDisabled()
	// Flex 包裹（不能用 Build 期 Size()——布局前为 0，按钮会被摆到面板外）。
	okWrap := scene.Flex(scene.Horizontal, 0)
	okWrap.SetCrossAlign(scene.CrossCenter)
	okWrap.SetHit(scene.HitSpec{Label: "date-footer-ok", Disabled: invalid})
	okWrap.Add(btn)
	row.Add(okWrap)
	col.Add(row)
	return col
}

// submitNow 「今天/此刻」提交（单：提交并关闭；范围：写活动端，另一端
// 为空则切到该端保持面板，两端齐才提交）。
func (d *DatePicker) submitNow() {
	now := d.nowTime()
	if d.Range {
		if d.activeEnd == 0 {
			d.Value = now
		} else {
			d.Value2 = now
		}
		if !d.Value.IsZero() && !d.Value2.IsZero() {
			d.commitRange()
			return
		}
		// 官方 nextActiveIndex：填完活动端后聚焦空端。
		if d.Value.IsZero() {
			d.activeEnd = 0
		} else {
			d.activeEnd = 1
		}
		d.updateRangeStage()
		d.syncTriggerText()
		d.syncBar()
		d.requestRefresh()
		return
	}
	d.Value = now
	d.syncTriggerText()
	d.closeOverlay()
	if d.OnChange != nil {
		d.OnChange(now)
	}
}

// okDisabled 确定按钮禁用。官方 rc-picker Footer（5.29.3）：只看活动端
// ——活动端无值（footerSubmitValue 空）或为禁用日期时不可提交，空另一端
// 不算无效。
func (d *DatePicker) okDisabled() bool {
	active := d.activeValue()
	if active.IsZero() {
		return true
	}
	return d.DisabledDate != nil && d.DisabledDate(active)
}

// submitOK 确定按钮（官方 onSubmit→triggerPartConfirm）：先 onOk；范围仅
// 一端有值时切到空端并保持面板（不提交），两端齐才升序提交关闭。
func (d *DatePicker) submitOK() {
	if d.okDisabled() {
		return
	}
	if d.OnOk != nil {
		d.OnOk()
	}
	if d.Range {
		if d.Value.IsZero() || d.Value2.IsZero() {
			if d.Value.IsZero() {
				d.activeEnd = 0
			} else {
				d.activeEnd = 1
			}
			d.syncBar()
			d.requestRefresh()
			return
		}
		d.commitRange()
		return
	}
	d.commitSingle()
}
