package main

import (
	"fmt"
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var (
	dp          = widgets.NewDatePicker()
	dpRange     = widgets.NewDatePicker()
	dpDisabled  = widgets.NewDatePicker()
	dpDisRange  = widgets.NewDatePicker()
	dpDis       = widgets.NewDatePicker()
	dpTime      = widgets.NewDatePicker()
	dpRangeTime = widgets.NewDatePicker()
	dpSmall     = widgets.NewDatePicker()
	dpMedium    = widgets.NewDatePicker()
	dpLarge     = widgets.NewDatePicker()
	dpFmtSlash  = widgets.NewDatePicker()
	dpFmtCN     = widgets.NewDatePicker()
	dpCell      = widgets.NewDatePicker()
)

// fixedNow 固定"今天"（2026-11-01 周日），面板默认月/今天高亮/此刻
// 不随系统日期漂移（审计确定性）。
func fixedNow() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }

func init() {
	dp.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	dp.Now = fixedNow

	dpRange.Range = true
	dpRange.Value = time.Time{}
	dpRange.Value2 = time.Time{}
	dpRange.Now = fixedNow

	dpDisabled.Value = time.Date(2026, 11, 7, 0, 0, 0, 0, time.Local)
	dpDisabled.Disabled = true
	dpDisabled.Now = fixedNow
	dpDisRange.Range = true
	dpDisRange.Disabled = true
	dpDisRange.Value = time.Date(2026, 11, 11, 0, 0, 0, 0, time.Local)
	dpDisRange.Value2 = time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	dpDisRange.Now = fixedNow

	// 禁用日期卡（antd disabledDate）：周末灰置不可选。
	dpDis.Value = time.Date(2026, 11, 6, 0, 0, 0, 0, time.Local)
	dpDis.Now = fixedNow
	dpDis.DisabledDate = func(date time.Time) bool {
		return date.Weekday() == time.Saturday || date.Weekday() == time.Sunday
	}

	// 日期时间卡（antd showTime）：三列时/分/秒 + 此刻/确定。
	dpTime.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	dpTime.ShowTime = true
	dpTime.Now = fixedNow

	// 区间时间卡（RangePicker showTime）：单活动端 datetime 面板。
	dpRangeTime.Range = true
	dpRangeTime.ShowTime = true
	dpRangeTime.Value = time.Time{}
	dpRangeTime.Value2 = time.Time{}
	dpRangeTime.Now = fixedNow

	// 三种大小（antd size demo）：值各异便于审计定位。
	dpSmall.Size = widgets.DatePickerSizeSmall
	dpSmall.Value = time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	dpSmall.Now = fixedNow
	dpMedium.Size = widgets.DatePickerSizeMedium
	dpMedium.Value = time.Date(2026, 11, 2, 0, 0, 0, 0, time.Local)
	dpMedium.Now = fixedNow
	dpLarge.Size = widgets.DatePickerSizeLarge
	dpLarge.Value = time.Date(2026, 11, 3, 0, 0, 0, 0, time.Local)
	dpLarge.Now = fixedNow

	// 日期格式（antd format demo）：Go 布局串。
	dpFmtSlash.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	dpFmtSlash.Format = "2006/01/02"
	dpFmtSlash.Now = fixedNow
	dpFmtCN.Value = time.Date(2026, 12, 5, 0, 0, 0, 0, time.Local)
	dpFmtCN.Format = "2006年01月02日"
	dpFmtCN.Now = fixedNow

	// 自定义单元格卡（antd Customized Cell Rendering）：1 日圆圈；
	// 其余日期返回 nil 走默认数字（覆盖语义）。官方 demo 经 cell-inner
	// 类继承选中底并以内联 radius 50% 呈实心圆——wg 覆盖语义下由圆圈
	// 自绘选中态（实心主色圆 + 白字）。
	dpCell.Value = time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	dpCell.Now = fixedNow
	dpCell.DateCellRender = func(date time.Time) ui.Widget {
		if date.Month() == time.November && date.Year() == 2026 && date.Day() == 1 {
			v := dpCell.Value
			sel := !v.IsZero() && v.Year() == date.Year() && v.Month() == date.Month() && v.Day() == date.Day()
			return dpCircleDay(date, sel)
		}
		return nil
	}
}

// dpCircleDay antd 官方 cellRender demo 形态：24×24 圆形（默认主色描边；
// 选中时实心主色圆 + 白字，同官方 cell-inner 选中形态）。
func dpCircleDay(date time.Time, selected bool) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		spec := scene.BoxSpec{
			Border: scene.Stroke(th.Color.Primary, 1),
			Radius: dpInnerSize / 2,
		}
		numColor := th.Color.Text
		if selected {
			spec.Fill = scene.Solid(th.Color.Primary)
			numColor = th.Color.OnPrimary
		}
		st := scene.Stack()
		st.SetSize2(dpInnerSize, dpInnerSize)
		st.Add(scene.Box(spec).SetSize2(dpInnerSize, dpInnerSize))
		num := fmt.Sprintf("%d", date.Day())
		l := text.LayoutText(num, ui.FontOf(th, th.Font.SizeBase), text.Options{})
		tv := scene.Text(scene.TextSpec{Src: num, Layout: l, Color: numColor})
		// 显式居中：Box/Stack 的 LooseConstraints 会把文本撑满父宽（左偏）。
		tv.SetPositionKeepSize(true)
		tv.SetStackPosition(geom.Pt((dpInnerSize-l.Size.W)/2, (dpInnerSize-l.Size.H)/2))
		st.Add(tv)
		return st
	})
}

// dpInnerSize 与 widgets 面板内格一致（24）。
const dpInnerSize = float32(24)

func main() {
	launcher.Main(doc.Meta{
		ID: "datepicker", Title: "DatePicker 日期选择", Group: doc.GroupControl,
		What: []string{
			"触发框 antd 形态：32/24/40 高、hover #4096FF、开态主色 + 2px 环、禁用底 .04、hover 清除钮",
			"面板 288：头 40+1（« ‹ 年月 › »）+ 星期行 + 6×7 含邻月；今天描边/选中主色/区间半带/禁用带",
			"月面板（点月视图）→ 年面板（点年视图）→ 年代面板；列表 3×4、60×24 内格",
			"ShowTime：右侧 169 时间面板三列（时/分/秒，56×28），选日期不关面板，此刻/确定提交",
			"RangePicker：单盒双段 + 箭头分隔；无时间双月面板、有时间单活动端；悬停区间预览、升序提交",
			"DateCellRender（cellRender 覆盖语义）替换日期格内容（返回 nil=默认）；DisabledDate 禁用日期；Size/Format/AllowClear",
		},
		Demos: []doc.Demo{
			{Title: "日期选择", Note: "点击触发框弹面板；‹ › 切月、« » 切年；点标题年月进入级联面板；页脚今天", Build: func(ctx *ui.BuildContext) ui.Widget {
				return dp
			}},
			{Title: "范围选择", Note: "单盒双段：首击起点（悬停预览区间）、二击终点升序提交；无页脚", Build: func(ctx *ui.BuildContext) ui.Widget {
				return dpRange
			}},
			{Title: "禁用", Note: "Disabled：单值与范围触发框均 .04 底、.25 字、not-allowed，点击不弹面板", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 8)
				col.Add(dpDisabled.Build(ctx))
				col.Add(dpDisRange.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "禁用日期", Note: "DisabledDate：周末灰置 + .04 全格带（date-cell-disabled 锚）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return dpDis
			}},
			{Title: "日期时间", Note: "ShowTime：右侧时/分/秒三列（56×28），选日期不关面板；此刻/确定页脚", Build: func(ctx *ui.BuildContext) ui.Widget {
				return dpTime
			}},
			{Title: "区间时间", Note: "Range+ShowTime：单活动端 datetime 面板；点另一端切活动端，确定提交区间", Build: func(ctx *ui.BuildContext) ui.Widget {
				return dpRangeTime
			}},
			{Title: "三种大小", Note: "Size：small 24 / medium 32 / large 40（值 11-01/11-02/11-03 定位）", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 12)
				row.Add(dpSmall.Build(ctx))
				row.Add(dpMedium.Build(ctx))
				row.Add(dpLarge.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "日期格式", Note: "Format：Go 布局串（2026/11/21 与 2026年12月05日）", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 12)
				row.Add(dpFmtSlash.Build(ctx))
				row.Add(dpFmtCN.Build(ctx))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "自定义单元格", Note: "DateCellRender（antd cellRender 覆盖语义）：11 月 1 日返回主色圆圈 + 数字，其余返回 nil 走默认", Build: func(ctx *ui.BuildContext) ui.Widget {
				return dpCell
			}},
		},
		API: []doc.APIRow{
			{Name: "NewDatePicker", Type: "func() *DatePicker", Desc: "构造（默认当前日期）"},
			{Name: "Value / OnChange", Type: "time.Time / func(t time.Time)", Desc: "选中日期 / 选择回调（单选提交后关闭）"},
			{Name: "Range / Value2 / OnChangeRange", Type: "bool / time.Time / func(t1,t2)", Desc: "范围模式（单盒双段）/ 结束值 / 区间回调（升序）"},
			{Name: "Placeholder / Placeholder2", Type: "string", Default: "请选择日期", Desc: "占位文本（范围默认 开始日期/结束日期）"},
			{Name: "ShowTime / HourStep / MinuteStep / SecondStep", Type: "bool / int / int / int", Default: "false", Desc: "时间联动（右侧三列、秒常驻）/ 列步长"},
			{Name: "OnOk / Now", Type: "func() / func() time.Time", Desc: "确定回调 / 当前时间注入（可测性）"},
			{Name: "DisabledDate", Type: "func(date time.Time) bool", Desc: "禁用日期（灰置 + .04 带，不可选）"},
			{Name: "DateCellRender", Type: "func(date time.Time) ui.Widget", Desc: "自定义日期格内容（antd cellRender：替换内格；nil=默认数字）"},
			{Name: "Size", Type: "DatePickerSize", Default: "Medium", Desc: "触发框尺寸：Small 24 / Medium 32 / Large 40"},
			{Name: "Format", Type: "string", Default: "2006-01-02", Desc: "显示格式（Go 布局；ShowTime 默认到秒）"},
			{Name: "AllowClear / OnClear", Type: "*bool / func()", Default: "true", Desc: "清除钮（hover 显示）/ 清除回调"},
			{Name: "Show / Close / IsOpen / RangeStage / Width", Type: "func(...)", Desc: "程序化开关 / 状态查询 / 触发框宽（0=内容自宽）"},
		},
	})
}
