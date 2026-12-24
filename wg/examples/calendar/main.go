package main

// Calendar 示例：官方 antd 5.29.3 demo 映射。
// 采用：basic（基础日历）/ notice-calendar（事件日历）/ select（受控值）。
// 另加 validRange 能力演示（官方 API 能力，无独立 demo）。
// 不适用（见对齐卡）：week（showWeek）/ customize-header / card（迷你卡）/
// component-token / lunar。

import (
	"fmt"
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// fixedNow 固定“今天”为 2026-11-21（跨天确定性；官方 demo 默认值=真实今天）。
func fixedNow() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local) }

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// ── 基础日历（官方 basic）──────────────────────────────────────────

var basicLog = ""

var basicStatus = doc.NewStatusLabel("calendar-basic-log", basicLog)

var calBasic = func() *widgets.Calendar {
	c := widgets.NewCalendar()
	c.Now = fixedNow
	c.OnSelect = func(date time.Time, source string) {
		basicLog = fmt.Sprintf("select %s %04d-%02d-%02d", source, date.Year(), date.Month(), date.Day())
		basicStatus.SetText(basicLog)
	}
	c.OnPanelChange = func(date time.Time, mode string) {
		basicLog = fmt.Sprintf("panelChange %s %04d-%02d-%02d", mode, date.Year(), date.Month(), date.Day())
		basicStatus.SetText(basicLog)
	}
	return c
}()

// ── 事件日历（官方 notice-calendar）────────────────────────────────

var noticeBadges = map[int][]string{
	8:  {"评审提醒", "例行发布"},
	10: {"评审提醒", "例行发布", "故障复盘"},
	15: {"评审提醒", "例行发布", "故障复盘"},
}

var calNotice = func() *widgets.Calendar {
	c := widgets.NewCalendar()
	c.Now = fixedNow
	c.DateCellRender = func(date time.Time) ui.Widget {
		if date.Year() != 2026 || date.Month() != time.November {
			return nil
		}
		evs := noticeBadges[date.Day()]
		if len(evs) == 0 {
			return nil
		}
		return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			th := ctx.ThemeOr()
			col := scene.Flex(scene.Vertical, 0)
			for i, ev := range evs {
				b := &widgets.Badge{Text: ev}
				switch i {
				case 0:
					b.Color = th.Color.Warning // antd warning 金
				case 1:
					b.Status = widgets.BadgeStatusSuccess
				default:
					b.Status = widgets.BadgeStatusError
				}
				col.Add(ctx.Build(b))
			}
			return col
		})
	}
	c.MonthCellRender = func(date time.Time) ui.Widget {
		if date.Year() != 2026 || date.Month() != time.September {
			return nil
		}
		return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 2)
			col.Add(ctx.Build((&widgets.Label{Text: "1394", Size: 20})))
			col.Add(ctx.Build((&widgets.Label{Text: "Backlog number", Size: 12, Color: geom.RGBA(140, 140, 140)})))
			return col
		})
	}
	return c
}()

// ── 受控值（官方 select）──────────────────────────────────────────

var selDate = "2026-11-21"

var selAlert = &widgets.Alert{
	Type:     widgets.AlertSuccess,
	Message:  "已选日期：" + selDate,
	ShowIcon: boolPtr(true),
}

var calSelect = func() *widgets.Calendar {
	c := widgets.NewCalendar()
	c.Now = fixedNow
	c.OnSelect = func(date time.Time, source string) {
		selDate = fmt.Sprintf("%04d-%02d-%02d", date.Year(), date.Month(), date.Day())
		selAlert.Message = "已选日期：" + selDate
		selAlert.MarkDirty()
	}
	return c
}()

// ── 农历（官方 lunar demo 内容对齐）──────────────────────────────

// lunarLabel 居中弱化小字（antd colorTextTertiary / fontSizeSM）。
func lunarLabel(textStr string) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		row := scene.Flex(scene.Horizontal, 0).SetMainAlign(scene.MainCenter)
		row.SetFillWidth(true)
		l := text.LayoutText(textStr, ui.FontOf(th, th.Font.SizeSM), text.Options{})
		row.Add(scene.Text(scene.TextSpec{Src: textStr, Layout: l, Color: th.Color.TextFaint}))
		return row
	})
}

var calLunar = func() *widgets.Calendar {
	c := widgets.NewCalendar()
	c.Now = fixedNow
	// 官方优先级：法定节假日当日名 > 节气 > 农历日名。
	c.DateCellRender = func(date time.Time) ui.Widget {
		if txt, ok := lunarCellText(date); ok {
			return lunarLabel(txt)
		}
		return nil
	}
	// 月格：公历月首日的农历月名（官方月格语义）。
	c.MonthCellRender = func(date time.Time) ui.Widget {
		if txt, ok := lunarMonthCellText(date); ok {
			return lunarLabel(txt)
		}
		return nil
	}
	// 周末红字（官方 lunar demo：周六/周日数字 colorError；非当月按官方
	// gray 样式 40% 淡化，选中态主色优先——淡化由组件统一处理）。
	c.DateValueColor = func(date time.Time, th *theme.Data) (geom.Color, bool) {
		switch date.Weekday() {
		case time.Saturday, time.Sunday:
			return th.Color.Danger, true
		}
		return geom.Color{}, false
	}
	return c
}()

var lunarStatus = doc.NewStatusLabel("calendar-lunar-status", "农历："+lunarYearLabel(fixedNow()))

func init() {
	// OnSelect 依赖 lunarStatus（其初值又依赖 calLunar.Value），放到 init
	// 打破包级初始化环。
	calLunar.OnSelect = func(date time.Time, source string) {
		lunarStatus.SetText("农历：" + lunarYearLabel(date))
	}
}

// ── 有效范围（validRange 能力演示）─────────────────────────────────

var calRange = func() *widgets.Calendar {
	c := widgets.NewCalendar()
	c.Now = fixedNow
	c.Value = day(2026, time.November, 15)
	c.ValidRange = [2]time.Time{
		day(2026, time.November, 5),
		day(2026, time.November, 25),
	}
	return c
}()

var (
	noticeStatus = doc.NewStatusLabel("calendar-notice-log", "事件：8/10/15 日（Badge 列表）；年面板 9 月 Backlog 1394")
	rangeStatus  = doc.NewStatusLabel("calendar-range-log", "有效范围：2026-11-05 ~ 2026-11-25")
)

// demoStack 组合 [状态行 + 日历]（状态行展示回调结果，供真窗/审计读取）。
// 多日历同页：给子树命中标签加 demo 前缀，审计按前缀隔离定位。
func demoStack(status *doc.StatusLabel, prefix string, cal *widgets.Calendar) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		// 块级组件定宽路径：取演示舞台内容宽（与 antd 日历撑满容器等效，
		// 同时让内部布局走定宽单遍路径——填充路径在深嵌套页面下重排昂贵）。
		w := doc.StageWidth(ctx)
		cal.Width = w
		col := scene.Flex(scene.Vertical, 12)
		col.SetWidth(w)
		col.Add(ctx.Build(status))
		col.Add(ctx.Build(doc.Scoped(prefix, cal)))
		return col
	})
}

// calendarMeta 构建示例页元数据（main 与性能测量共用）。
func calendarMeta() doc.Meta {
	return doc.Meta{
		ID: "calendar", Title: "Calendar 日历", Group: doc.GroupData,
		What: []string{
			"全屏日历：页头（年 Select 80+ / 月 Select 70+ / 月·年 Radio.Button 组，右对齐）+ 顶部 1px 分割线 + 周一首 7 列日期面板",
			"value 即视图：面板月=选中值所在月；未设 Value 默认今天选中；恒 6×7=42 格（含上/下月日期，灰置可点、视图跟随）",
			"三回调分流（antd 语义）：OnSelect(date, source) 每次点选 / OnChange 日期变化 / OnPanelChange 面板月·年变化与模式切换",
			"DateCellRender：日期数字下方内容（Badge 事件列表）；MonthCellRender：年面板月格内容（Backlog 数字）",
			"ValidRange：范围外禁用（not-allowed）；年/月 Select 选项与年选择按范围钳制（dayjs clamp 语义）",
			"农历：日期格 法定节假日当日名 > 节气 > 农历日名（官方 lunar demo 语义）；周末红字（非当月 40% 淡化）；月格农历月名；状态行干支+生肖（数据 1900–2100，节假日名 2016–2035）",
		},
		Demos: []doc.Demo{
			{Title: "基础日历", Note: "官方 basic：默认月历；点击日期选中；月/年切换在页头模式组；回调结果实时显示。", Build: func(ctx *ui.BuildContext) ui.Widget {
				return demoStack(basicStatus, "basic-", calBasic)
			}},
			{Title: "事件日历", Note: "官方 notice-calendar：8/10/15 日挂 Badge 事件列表（DateCellRender）；切到年面板 9 月显示 Backlog 1394（MonthCellRender）。", Build: func(ctx *ui.BuildContext) ui.Widget {
				return demoStack(noticeStatus, "notice-", calNotice)
			}},
			{Title: "受控值", Note: "官方 select：Alert 展示选中日期（OnSelect 同步）；可通过页头 Select/模式组切换视图。", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					w := doc.StageWidth(c)
					calSelect.Width = w
					col := scene.Flex(scene.Vertical, 12)
					col.SetWidth(w)
					al := c.Build(selAlert)
					al.SetHit(scene.HitSpec{Label: "calendar-select-alert"})
					col.Add(al)
					col.Add(c.Build(doc.Scoped("sel-", calSelect)))
					return col
				})
			}},
			{Title: "农历", Note: "官方 lunar demo 内容对齐：日期格显示 法定节假日当日名 > 节气 > 农历日名；月格显示农历月名；状态行标注农历年（干支+生肖）。迷你卡/周末红字/整格替换样式不支持（见对齐卡）。", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					w := doc.StageWidth(c)
					calLunar.Width = w
					col := scene.Flex(scene.Vertical, 12)
					col.SetWidth(w)
					col.Add(c.Build(lunarStatus))
					col.Add(c.Build(doc.Scoped("lunar-", calLunar)))
					return col
				})
			}},
			{Title: "有效范围", Note: "ValidRange=[2026-11-05, 2026-11-25]：范围外禁用（not-allowed），年/月选项钳制。", Build: func(ctx *ui.BuildContext) ui.Widget {
				return demoStack(rangeStatus, "range-", calRange)
			}},
		},
		API: []doc.APIRow{
			{Name: "NewCalendar", Type: "func() *Calendar", Desc: "构造（默认今天选中，月面板）"},
			{Name: "Value", Type: "time.Time", Desc: "选中日期（零值 = 初始化为今天）；面板月/年 = Value 月/年"},
			{Name: "Mode", Type: "string", Default: "month", Desc: "面板模式（month 日期 / year 年面板）"},
			{Name: "ValidRange", Type: "[2]time.Time", Desc: "有效范围（范围外禁用、选择钳制）"},
			{Name: "DateCellRender", Type: "func(date time.Time) ui.Widget", Desc: "日期格内容（数字下方，antd cellRender）"},
			{Name: "MonthCellRender", Type: "func(date time.Time) ui.Widget", Desc: "年面板月格内容（antd cellRender type=month）"},
			{Name: "DateValueColor", Type: "func(date time.Time, th *theme.Data) (geom.Color, bool)", Desc: "日期数字颜色钩子（周末红字等；选中态主色优先，非当月 40% 淡化）"},
			{Name: "OnSelect", Type: "func(date time.Time, source string)", Desc: "每次点选（source: date/month/year）"},
			{Name: "OnChange", Type: "func(date time.Time)", Desc: "选中日期变化"},
			{Name: "OnPanelChange", Type: "func(date time.Time, mode string)", Desc: "面板月/年变化或模式切换"},
			{Name: "Width", Type: "float32", Default: "0（填充父宽）", Desc: "总宽；>0 定宽（推荐，线性布局）；<=0 填充父宽（兜底）"},
			{Name: "Now", Type: "func() time.Time", Desc: "当前时刻来源（审计注入；nil=time.Now）"},
		},
	}
}

func main() {
	launcher.Main(calendarMeta())
}

func boolPtr(v bool) *bool { return &v }
