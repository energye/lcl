package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// findLabelIn 在子树里找命中锚为 label 的节点（测试用）。
func findLabelIn(n *scene.Node, label string) *scene.Node {
	if n == nil {
		return nil
	}
	if n.HitSpec().Label == label {
		return n
	}
	for _, c := range n.Children() {
		if got := findLabelIn(c, label); got != nil {
			return got
		}
	}
	return nil
}

// TestDatePickerDisplayFormat 显示格式：默认/自定义/ShowTime 秒。
func TestDatePickerDisplayFormat(t *testing.T) {
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	if got := d.displayText(d.Value); got != "2026-11-18" {
		t.Fatalf("默认显示=%q", got)
	}
	d.ShowTime = true
	if got := d.displayText(d.Value); got != "2026-11-18 09:30:05" {
		t.Fatalf("ShowTime 显示=%q", got)
	}
	d.Format = "2006/01/02 15:04"
	if got := d.displayText(d.Value); got != "2026/11/18 09:30" {
		t.Fatalf("自定义格式显示=%q", got)
	}
}

// TestDatePickerInputWidth 输入固有宽模型（antd UMD：12 字符→107、21→165）。
func TestDatePickerInputWidth(t *testing.T) {
	if got := dpInputWidth("", 14); got < 106.9 || got > 107.1 {
		t.Fatalf("空文本输入宽=%v，want 107", got)
	}
	if got := dpInputWidth("2026-11-18 09:30:00", 14); got < 164.9 || got > 165.1 {
		t.Fatalf("含秒输入宽=%v，want 165", got)
	}
	if got := dpInputWidth("", 16); got < 122.2 || got > 122.5 {
		t.Fatalf("大字号空输入宽=%v，want 122.3", got)
	}
}

// TestDatePickerDayPanel 日期面板：6×7 含邻月、头部 4 导航 + 年月视图、
// 今天描边、页脚今天。
func TestDatePickerDayPanel(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 14, 9, 0, 0, 0, time.Local) }
	d.viewYear, d.viewMonth = 2026, 11
	panel := d.buildPanelContainer(dataCtx(), th)
	if findLabelIn(panel, "date-panel") == nil {
		t.Fatal("缺少 date-panel")
	}
	for _, label := range []string{"date-nav-super-prev", "date-nav-prev", "date-nav-next", "date-nav-super-next",
		"date-panel-year-btn", "date-panel-month-btn", "date-footer-today"} {
		if findLabelIn(panel, label) == nil {
			t.Fatalf("缺少锚 %s", label)
		}
	}
	inView := countLabel(panel, "date-cell")
	adjacent := countLabel(panel, "date-cell-adjacent")
	if inView+adjacent != 42 {
		t.Fatalf("日期格总数=%d（in=%d adj=%d），want 42", inView+adjacent, inView, adjacent)
	}
	if inView != 30 {
		t.Fatalf("本月格=%d，want 30", inView)
	}
	if w := d.panelWidth(); w != 288 {
		t.Fatalf("面板宽=%v，want 288", w)
	}
}

// TestDatePickerCascadePanels 月/年/年代面板 3×4 共 12 格。
func TestDatePickerCascadePanels(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	d.viewYear, d.viewMonth = 2026, 11
	for _, tc := range []struct {
		mode  string
		label string
	}{
		{"month", "date-month-cell"},
		{"year", "date-year-cell"},
		{"decade", "date-decade-cell"},
	} {
		d.panelMode = tc.mode
		panel := d.buildPanelContainer(dataCtx(), th)
		if got := countLabel(panel, tc.label); got != 12 {
			t.Fatalf("%s 面板格数=%d，want 12", tc.mode, got)
		}
	}
	d.panelMode = "month"
	panel := d.buildPanelContainer(dataCtx(), th)
	if findLabelIn(panel, "date-panel-year-btn") == nil {
		t.Fatal("月面板缺少年视图按钮")
	}
	if findLabelIn(panel, "date-nav-prev") != nil {
		t.Fatal("月面板不应有 prev 导航（antd 仅 « »）")
	}
}

// TestDatePickerShowTimePanel ShowTime：右侧时间面板三列 + 此刻/确定。
func TestDatePickerShowTimePanel(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	d.ShowTime = true
	d.viewYear, d.viewMonth = 2026, 11
	panel := d.buildPanelContainer(dataCtx(), th)
	if findLabelIn(panel, "date-time-panel") == nil {
		t.Fatal("缺少 date-time-panel")
	}
	for _, label := range []string{"date-time-hour", "date-time-minute", "date-time-second", "date-footer-now", "date-footer-ok"} {
		if findLabelIn(panel, label) == nil {
			t.Fatalf("缺少锚 %s", label)
		}
	}
	if got := countLabel(panel, "date-time-hour"); got != 24 {
		t.Fatalf("小时格=%d，want 24", got)
	}
	if got := countLabel(panel, "date-time-minute"); got != 60 {
		t.Fatalf("分钟格=%d，want 60", got)
	}
	if got := countLabel(panel, "date-time-second"); got != 60 {
		t.Fatalf("秒格=%d，want 60", got)
	}
	// 面板总宽 288+169=457。
	if w := d.panelWidth(); w != 457 {
		t.Fatalf("ShowTime 面板宽=%v，want 457", w)
	}
	// 步长过滤。
	d.HourStep, d.MinuteStep, d.SecondStep = 6, 15, 30
	panel = d.buildPanelContainer(dataCtx(), th)
	if got := countLabel(panel, "date-time-hour"); got != 4 {
		t.Fatalf("小时步长 6 格数=%d，want 4", got)
	}
	if got := countLabel(panel, "date-time-minute"); got != 4 {
		t.Fatalf("分钟步长 15 格数=%d，want 4", got)
	}
	if got := countLabel(panel, "date-time-second"); got != 2 {
		t.Fatalf("秒步长 30 格数=%d，want 2", got)
	}
}

// TestDatePickerShowTimeDefaultFromNow 无值时选日期默认时分秒=Now
// （antd showTime.defaultOpenValue 默认 dayjs()）。
func TestDatePickerShowTimeDefaultFromNow(t *testing.T) {
	d := NewDatePicker()
	d.ShowTime = true
	d.Value = time.Time{}
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 8, 7, 0, time.Local) }
	d.selectDate(time.Date(2026, 11, 5, 12, 0, 0, 0, time.Local))
	want := time.Date(2026, 11, 5, 9, 8, 7, 0, time.Local)
	if !d.Value.Equal(want) {
		t.Fatalf("默认时分秒=%v，want %v", d.Value, want)
	}
}

// TestDatePickerShowTimeActiveSideHeader 范围+时间：时间面板头部/选中
// 跟随活动端（止端 18:45:30）。
func TestDatePickerShowTimeActiveSideHeader(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Range, d.ShowTime = true, true
	d.Value = time.Date(2026, 11, 10, 9, 30, 5, 0, time.Local)
	d.Value2 = time.Date(2026, 11, 20, 18, 45, 30, 0, time.Local)
	d.activeEnd = 1
	d.viewYear, d.viewMonth = 2026, 11
	panel := d.buildPanelContainer(dataCtx(), th)
	head := findLabelIn(panel, "date-time-head")
	if head == nil {
		t.Fatal("缺少 date-time-head")
	}
	if got := dpTestText(head); !strings.Contains(got, "18:45:30") {
		t.Fatalf("活动端时间头=%q，want 18:45:30", got)
	}
}

// dpTestText 拼接子树文本（测试用）。
func dpTestText(n *scene.Node) string {
	if n == nil {
		return ""
	}
	s := ""
	if sp := n.Text(); sp != nil {
		s = sp.Src
	}
	for _, c := range n.Children() {
		s += dpTestText(c)
	}
	return s
}

// TestDatePickerCellRenderReplaces antd cellRender 覆盖语义：返回内容替换
// 默认数字；返回 nil 保持默认。
func TestDatePickerCellRenderReplaces(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	d.viewYear, d.viewMonth = 2026, 11
	d.DateCellRender = func(date time.Time) ui.Widget {
		if date.Day() == 5 && date.Month() == time.November {
			return nodeFn(func(*ui.BuildContext) *scene.Node {
				b := scene.Box(scene.BoxSpec{Border: scene.Stroke(th.Color.Primary, 1), Radius: 12}).SetSize2(24, 24)
				b.SetHit(scene.HitSpec{Label: "custom-day"})
				return b
			})
		}
		return nil
	}
	panel := d.buildPanelContainer(dataCtx(), th)
	if got := countLabel(panel, "date-cell-render"); got != 1 {
		t.Fatalf("自定义内格=%d，want 1", got)
	}
	var foundCustom bool
	var five *scene.Node
	var customCell *scene.Node
	var customWrap *scene.Node
	var visit func(*scene.Node)
	visit = func(n *scene.Node) {
		if n.HitSpec().Label == "date-cell" {
			if dpTestText(n) == "5" {
				five = n
			}
			if w := findLabelIn(n, "date-cell-render"); w != nil {
				foundCustom = true
				customCell = n
				customWrap = w
			}
		}
		for _, c := range n.Children() {
			visit(c)
		}
	}
	visit(panel)
	if !foundCustom {
		t.Fatal("未找到自定义内格")
	}
	if five != nil {
		t.Fatal("自定义格仍显示默认数字 5（应为替换语义）")
	}
	// 自定义内容必须居中（Flex 包裹；Build 期 Size()=0 会整体搓位）。
	panel.Layout(scene.TightConstraints(geom.Size{W: d.panelWidth(), H: d.panelHeight()}))
	cb, wb := customCell.BoundsInRoot(), customWrap.BoundsInRoot()
	if dx := wb.Center().X - cb.Center().X; dx < -0.6 || dx > 0.6 {
		t.Fatalf("自定义内容水平中心 %.1f，应≈%.1f（Δ%.1f）", wb.Center().X, cb.Center().X, dx)
	}
	if dy := wb.Center().Y - cb.Center().Y; dy < -0.6 || dy > 0.6 {
		t.Fatalf("自定义内容垂直中心 %.1f，应≈%.1f（Δ%.1f）", wb.Center().Y, cb.Center().Y, dy)
	}
}

// TestDatePickerCustomCellNoDefaultPaint 自定义格不再绘制默认选中底/今天
// 描边/hover 底（官方 demo 经 cell-inner 类继承并内联 radius 50% 呈实心圆；
// wg 覆盖语义下由自定义内容自绘）。用户反馈「圆圈格上方形与圆形同时出现」
// 根修——今天与圆圈重合、选中圆圈日都不应出现默认方框。
func TestDatePickerCustomCellNoDefaultPaint(t *testing.T) {
	th := theme.Default()
	circle := func(dates ...int) func(time.Time) ui.Widget {
		return func(date time.Time) ui.Widget {
			for _, day := range dates {
				if date.Day() == day && date.Month() == time.November {
					return nodeFn(func(*ui.BuildContext) *scene.Node {
						return scene.Box(scene.BoxSpec{Border: scene.Stroke(th.Color.Primary, 1), Radius: 12}).SetSize2(24, 24)
					})
				}
			}
			return nil
		}
	}
	innerOf := func(panel *scene.Node, text string) *scene.Node {
		var cell *scene.Node
		var visit func(*scene.Node)
		visit = func(n *scene.Node) {
			if cell == nil && n.HitSpec().Label == "date-cell" && dpTestText(n) == text {
				cell = n
			}
			for _, c := range n.Children() {
				visit(c)
			}
		}
		visit(panel)
		if cell == nil {
			return nil
		}
		for _, c := range cell.Children() {
			if c.Kind() == scene.KindStack {
				return c
			}
		}
		return nil
	}

	// 场景 1：圆圈日 = 今天 + 选中 → 内格不得有今天描边/选中底。
	emptyPaint := func(b *scene.BoxSpec) bool {
		if b == nil {
			return true
		}
		return b.Fill.Color.A == 0 && b.Border.StrokeWidth == 0
	}
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 1, 12, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	d.viewYear, d.viewMonth = 2026, 11
	d.DateCellRender = circle(1)
	panel := d.buildPanelContainer(dataCtx(), th)
	wrap := findLabelIn(panel, "date-cell-render")
	if wrap == nil {
		t.Fatal("场景 1 缺少自定义格锚")
	}
	inner := wrap.Parent()
	if inner == nil {
		t.Fatal("场景 1 自定义格缺少内格")
	}
	if !emptyPaint(inner.Box()) {
		t.Fatalf("今天+选中的自定义格不应绘制默认底/描边，got %+v", *inner.Box())
	}

	// 场景 2：非选中自定义日 hover → 内格不得绘制 hover 方底。
	d2 := NewDatePicker()
	d2.viewYear, d2.viewMonth = 2026, 11
	d2.DateCellRender = circle(3)
	d2.buildPanelContainer(dataCtx(), th)
	if rec := findRec(d2.dateCells, 3); rec != nil {
		d2.hoverDayKey = rec.key
		d2.hoverDay = rec.date
		d2.buildPanelContainer(dataCtx(), th)
		rec2 := findRec(d2.dateCells, 3)
		if rec2 == nil {
			t.Fatal("场景 2 重建后未找到 3 日记录")
		}
		if !emptyPaint(rec2.inner.Box()) {
			t.Fatalf("hover 自定义格不应绘制方底，got %+v", *rec2.inner.Box())
		}
	} else {
		t.Fatal("场景 2 未找到 3 日记录")
	}

	// 对照：非自定义的今天格仍保留今天描边（覆盖语义只作用于自定义格）。
	d3 := NewDatePicker()
	d3.Now = func() time.Time { return time.Date(2026, 11, 15, 9, 0, 0, 0, time.Local) }
	d3.viewYear, d3.viewMonth = 2026, 11
	panel3 := d3.buildPanelContainer(dataCtx(), th)
	inner3 := innerOf(panel3, "15")
	if inner3 == nil {
		t.Fatal("对照今天格缺失")
	}
	b3 := inner3.Box()
	if b3 == nil || b3.Border.StrokeWidth <= 0 {
		t.Fatalf("对照今天格应保留今天描边，got %+v", b3)
	}
}

// findRec 取指定日的日格记录。
func findRec(recs []*dpCellRec, day int) *dpCellRec {
	for _, r := range recs {
		if r.date.Day() == day && r.date.Month() == time.November {
			return r
		}
	}
	return nil
}

// TestDatePickerHoverInputGray 悬停单元格时触发框显示悬停值且为占位灰
// （antd helped → -input-placeholder），离开还原。
func TestDatePickerHoverInputGray(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.ShowTime = true
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	d.buildSingleTrigger(dataCtx(), th)
	if d.triggerText == nil {
		t.Fatal("缺少触发文本节点")
	}
	hv := time.Date(2026, 11, 15, 9, 30, 5, 0, time.Local)
	d.setHoverInput(th, hv)
	d.buildSingleTrigger(dataCtx(), th)
	if got := dpTestText(d.triggerText); got != "2026-11-15 09:30:05" {
		t.Fatalf("悬停文本=%q", got)
	}
	if c := d.triggerText.Text().Color; c != th.Color.TextPlaceholder {
		t.Fatalf("悬停文本应占位灰，got %v", c)
	}
	d.clearHoverInput(th)
	d.buildSingleTrigger(dataCtx(), th)
	if got := dpTestText(d.triggerText); got != "2026-11-18 09:30:05" {
		t.Fatalf("还原文本=%q", got)
	}
	if c := d.triggerText.Text().Color; c != th.Color.Text {
		t.Fatalf("还原文本应正文色，got %v", c)
	}

	// 范围：只改活动端段，另一端不变。
	d2 := NewDatePicker()
	d2.Range = true
	d2.Value = time.Date(2026, 11, 11, 0, 0, 0, 0, time.Local)
	d2.Value2 = time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	d2.activeEnd = 1
	d2.buildRangeTrigger(dataCtx(), th)
	d2.setHoverInput(th, time.Date(2026, 11, 13, 0, 0, 0, 0, time.Local))
	d2.buildRangeTrigger(dataCtx(), th)
	if got := dpTestText(d2.segText[1]); got != "2026-11-13" {
		t.Fatalf("活动端悬停文本=%q", got)
	}
	if got := dpTestText(d2.segText[0]); got != "2026-11-11" {
		t.Fatalf("非活动端不应变，got %q", got)
	}
	if c := d2.segText[1].Text().Color; c != th.Color.TextPlaceholder {
		t.Fatalf("活动端悬停应占位灰")
	}
	d2.clearHoverInput(th)
	d2.buildRangeTrigger(dataCtx(), th)
	if got := dpTestText(d2.segText[1]); got != "2026-11-15" {
		t.Fatalf("活动端还原=%q", got)
	}
}

// TestDatePickerMonthCellCenter 月面板数字必须在 60×24 内格正中
// （LooseConstraints 文本回填会左偏——真窗反馈根因回归）。
func TestDatePickerMonthCellCenter(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	d.viewYear, d.viewMonth = 2026, 11
	d.panelMode = "month"
	panel := d.buildPanelContainer(dataCtx(), th)
	panel.Layout(scene.TightConstraints(geom.Size{W: d.panelWidth(), H: d.panelHeight()}))
	var cell *scene.Node
	panel.Walk(func(n *scene.Node) bool {
		if cell == nil && n.HitSpec().Label == "date-month-cell" && dpTestText(n) == "11月" {
			cell = n
		}
		return true
	})
	if cell == nil {
		t.Fatal("未找到 11 月格")
	}
	var num *scene.Node
	cell.Walk(func(n *scene.Node) bool {
		if num == nil && n.Kind() == scene.KindText {
			num = n
		}
		return true
	})
	if num == nil {
		t.Fatal("月格缺少文本")
	}
	cb, nb := cell.BoundsInRoot(), num.BoundsInRoot()
	if dx := nb.Center().X - cb.Center().X; dx < -0.6 || dx > 0.6 {
		t.Fatalf("月格文本水平中心 %.1f，应≈%.1f（Δ%.1f）", nb.Center().X, cb.Center().X, dx)
	}
	if dy := nb.Center().Y - cb.Center().Y; dy < -0.6 || dy > 0.6 {
		t.Fatalf("月格文本垂直中心 %.1f，应≈%.1f（Δ%.1f）", nb.Center().Y, cb.Center().Y, dy)
	}
}

// TestDatePickerRangePanels Range 无时间双月、有时间单 datetime 面板。
func TestDatePickerRangePanels(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Range = true
	d.Value = time.Date(2026, 11, 11, 0, 0, 0, 0, time.Local)
	d.Value2 = time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	d.viewYear, d.viewMonth = 2026, 11
	panel := d.buildPanelContainer(dataCtx(), th)
	if got := countLabel(panel, "date-cell") + countLabel(panel, "date-cell-adjacent"); got != 84 {
		t.Fatalf("双月格数=%d，want 84", got)
	}
	if findLabelIn(panel, "date-footer-today") != nil || findLabelIn(panel, "date-footer-ok") != nil {
		t.Fatal("Range 无 showTime 不应有页脚")
	}
	if w := d.panelWidth(); w != 576 {
		t.Fatalf("双月面板宽=%v，want 576", w)
	}
	// showTime：单 datetime 面板 + 确定（无此刻）。
	d.ShowTime = true
	panel = d.buildPanelContainer(dataCtx(), th)
	if got := countLabel(panel, "date-cell"); got != 30 {
		t.Fatalf("ShowTime 单面板本月格=%d，want 30", got)
	}
	if findLabelIn(panel, "date-footer-ok") == nil {
		t.Fatal("Range ShowTime 缺少确定")
	}
	if findLabelIn(panel, "date-footer-now") != nil {
		t.Fatal("Range ShowTime 不应有此刻（antd footer now 仅单值）")
	}
	if w := d.panelWidth(); w != 457 {
		t.Fatalf("Range ShowTime 面板宽=%v，want 457", w)
	}
}

// TestDatePickerAllowClear 清除语义：默认允许、显式关闭、清空回调。
func TestDatePickerAllowClear(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	trig := d.buildSingleTrigger(dataCtx(), th)
	if findLabelIn(trig, "date-clear") == nil {
		t.Fatal("缺少清除锚")
	}
	if got := findLabelIn(trig, "date-clear").Visible(); got {
		t.Fatal("清除钮默认应隐藏（hover 才显示）")
	}
	off := false
	d.AllowClear = &off
	trig = d.buildSingleTrigger(dataCtx(), th)
	if findLabelIn(trig, "date-clear").Visible() {
		t.Fatal("AllowClear=false 时清除钮不应显示")
	}
	cleared := false
	d.OnClear = func() { cleared = true }
	d.AllowClear = nil
	d.clearValues()
	if !d.Value.IsZero() || !cleared {
		t.Fatal("清除未清空值或未回调")
	}
}

// TestDatePickerRangeTrigger Range 单盒双段触发框。
func TestDatePickerRangeTrigger(t *testing.T) {
	th := theme.Default()
	d := NewDatePicker()
	d.Range = true
	d.Value = time.Date(2026, 11, 11, 0, 0, 0, 0, time.Local)
	trig := d.buildRangeTrigger(dataCtx(), th)
	for _, label := range []string{"date-range", "date-range-start", "date-range-end"} {
		if findLabelIn(trig, label) == nil {
			t.Fatalf("缺少锚 %s", label)
		}
	}
	// 宽度按格式掩码（antd input size）：日期 288/149；含秒 404/207，
	// 与当前值无关（空 showTime 也是 207）。
	m := dpMetricsFor(DatePickerSizeMedium)
	near := func(got, want float32) bool { d := got - want; return d > -0.2 && d < 0.2 }
	dateSample := "2026-11-21"
	dtSample := "2026-11-21 15:04:05"
	if got := dpRangeTriggerWidth([2]string{dateSample, dateSample}, m, 0); !near(got, 288) {
		t.Fatalf("空区间触发宽=%v，want 288", got)
	}
	if got := dpRangeTriggerWidth([2]string{dtSample, dtSample}, m, 0); !near(got, 404) {
		t.Fatalf("含秒区间触发宽=%v，want 404", got)
	}
	// 单触发框：日期 149；含秒 207。
	if got := dpSingleTriggerWidth(dateSample, m, 0); !near(got, 149) {
		t.Fatalf("单触发宽=%v，want 149", got)
	}
	if got := dpSingleTriggerWidth(dtSample, m, 0); !near(got, 207) {
		t.Fatalf("含秒单触发宽=%v，want 207", got)
	}
	// 空 showTime 触发框同样 207（值/占位不参与宽度）。
	dEmpty := NewDatePicker()
	dEmpty.ShowTime = true
	dEmpty.Value = time.Time{}
	if got := dpSingleTriggerWidth(dEmpty.widthSampleText(), m, 0); !near(got, 207) {
		t.Fatalf("空 ShowTime 触发宽=%v，want 207", got)
	}
	// 显式覆盖值优先。
	if got := dpSingleTriggerWidth("x", m, 300); got != 300 {
		t.Fatalf("覆盖宽=%v，want 300", got)
	}
}

// TestDatePickerTimeSteps 步长过滤。
func TestDatePickerTimeSteps(t *testing.T) {
	if got := timeSteps(24, 1); len(got) != 24 {
		t.Fatalf("24 小时步长 1 应有 24 格，got %d", len(got))
	}
	if got := timeSteps(24, 6); len(got) != 4 || got[0] != 0 || got[3] != 18 {
		t.Fatalf("步长 6 应得 [0 6 12 18]，got %v", got)
	}
	if got := timeSteps(60, 15); len(got) != 4 || got[3] != 45 {
		t.Fatalf("分钟步长 15 应得 [0 15 30 45]，got %v", got)
	}
}

// TestDatePickerRangeSort 区间排序与阶段。
func TestDatePickerRangeSort(t *testing.T) {
	d := NewDatePicker()
	d.Range = true
	d.Value = time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	d.Value2 = time.Date(2026, 11, 12, 0, 0, 0, 0, time.Local)
	d.sortRange()
	if !d.Value.Equal(time.Date(2026, 11, 12, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("排序后起点=%v", d.Value)
	}
	d.Value2 = time.Time{}
	d.updateRangeStage()
	if d.rangeStage != 1 || d.RangeStage() != 1 {
		t.Fatalf("单端阶段=%d，want 1", d.rangeStage)
	}
}

// TestDatePickerPlaceholders 范围占位默认与实际文案。
func TestDatePickerPlaceholders(t *testing.T) {
	d := NewDatePicker()
	d.Range = true
	if got := d.rangePlaceholder(0); got != "开始日期" {
		t.Fatalf("起点占位=%q", got)
	}
	if got := d.rangePlaceholder(1); got != "结束日期" {
		t.Fatalf("止点占位=%q", got)
	}
	d.Placeholder = "起"
	d.Placeholder2 = "止"
	if d.rangePlaceholder(0) != "起" || d.rangePlaceholder(1) != "止" {
		t.Fatal("自定义占位未生效")
	}
}
