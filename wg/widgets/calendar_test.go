package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── 测试装配 ────────────────────────────────────────────────────────

type calRig struct {
	cal  *Calendar
	root *scene.Node
	disp *input.Dispatcher
	ctx  *ui.BuildContext
}

func calTestNow() time.Time {
	return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
}

func newCalRig(t *testing.T, cal *Calendar) *calRig {
	t.Helper()
	if cal.Now == nil {
		cal.Now = calTestNow
	}
	root := scene.Stack().SetSize2(920, 1100)
	disp := input.NewDispatcher(root)
	ctx := &ui.BuildContext{Theme: theme.Default(), Input: disp}
	r := &calRig{cal: cal, root: root, disp: disp, ctx: ctx}
	n := cal.Build(ctx)
	root.Add(n)
	root.Layout(scene.TightConstraints(geom.Size{W: 920, H: 1100}))
	return r
}

// rebuild 重建并重排（状态变化后刷新）。
func (r *calRig) rebuild() {
	r.root.RemoveAll()
	n := r.cal.Build(r.ctx)
	r.root.Add(n)
	r.root.Layout(scene.TightConstraints(geom.Size{W: 920, H: 1100}))
}

// findCell 按命中标签 + 子树文本定位节点。
func findCell(root *scene.Node, label, text string) *scene.Node {
	var out *scene.Node
	contains := func(n *scene.Node) bool {
		found := false
		n.Walk(func(ch *scene.Node) bool {
			if sp := ch.Text(); sp != nil && strings.Contains(sp.Src, text) {
				found = true
			}
			return !found
		})
		return found
	}
	root.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label && (text == "" || contains(n)) {
			out = n
			return false
		}
		return true
	})
	return out
}

func countLabel(root *scene.Node, label string) int {
	n := 0
	root.Walk(func(nd *scene.Node) bool {
		if nd.HitSpec().Label == label {
			n++
		}
		return true
	})
	return n
}

func (r *calRig) clickNode(n *scene.Node) {
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Pos: n.BoundsInRoot().Center(), PosRoot: n.BoundsInRoot().Center()})
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: n.BoundsInRoot().Center(), PosRoot: n.BoundsInRoot().Center()})
}

// ── 用例 ────────────────────────────────────────────────────────────

// 默认值 = 今天（选中态）；42 格 = 30 当月 + 12 相邻月。
func TestCalendarDefaultTodayAndGrid(t *testing.T) {
	c := NewCalendar()
	r := newCalRig(t, c)
	if !calSameDate(c.Value, calTestNow()) {
		t.Fatalf("默认 Value 应为今天，got %v", c.Value)
	}
	if got := countLabel(r.root, "calendar-cell"); got != 30 {
		t.Fatalf("11 月当月格 = %d，应 30", got)
	}
	if got := countLabel(r.root, "calendar-cell-out"); got != 12 {
		t.Fatalf("相邻月格 = %d，应 12", got)
	}
	// 相邻月文本为零填充日期（11 月视图尾随 12 月 01~06）。
	out := findCell(r.root, "calendar-cell-out", "01")
	if out == nil {
		t.Fatal("缺少相邻月 01 格")
	}
	if num := findCell(r.root, "calendar-cell", "15"); num == nil {
		t.Fatal("缺少当月 15 格")
	}
}

// 点击日期：OnSelect(source=date) 每次；OnChange 仅日期变化；同月不发 OnPanelChange。
func TestCalendarClickDate(t *testing.T) {
	c := NewCalendar()
	var sources []string
	var changes, panels int
	c.OnSelect = func(date time.Time, source string) { sources = append(sources, source) }
	c.OnChange = func(date time.Time) { changes++ }
	c.OnPanelChange = func(date time.Time, mode string) { panels++ }
	r := newCalRig(t, c)

	day15 := findCell(r.root, "calendar-cell", "15")
	if day15 == nil {
		t.Fatal("缺少 15 日格")
	}
	r.clickNode(day15)
	if !calSameDate(c.Value, calDate(2026, 11, 15)) {
		t.Fatalf("Value = %v，应 2026-11-15", c.Value)
	}
	if len(sources) != 1 || sources[0] != CalendarSourceDate {
		t.Fatalf("OnSelect source = %v，应 [date]", sources)
	}
	if changes != 1 || panels != 0 {
		t.Fatalf("OnChange=%d OnPanelChange=%d，应 1/0", changes, panels)
	}
	// 重复点同一天：只发 OnSelect，不发 OnChange。
	r.clickNode(day15)
	if len(sources) != 2 || changes != 1 || panels != 0 {
		t.Fatalf("重复点选 select=%d change=%d panel=%d，应 2/1/0", len(sources), changes, panels)
	}
}

// 点相邻月日期：视图跟随（OnPanelChange(date, month) 先于 OnChange/OnSelect）。
func TestCalendarClickAdjacent(t *testing.T) {
	c := NewCalendar()
	var order []string
	c.OnPanelChange = func(date time.Time, mode string) {
		order = append(order, "panel:"+mode)
	}
	c.OnChange = func(date time.Time) { order = append(order, "change") }
	c.OnSelect = func(date time.Time, source string) { order = append(order, "select:"+source) }
	r := newCalRig(t, c)

	adj := findCell(r.root, "calendar-cell-out", "01") // 12-01
	if adj == nil {
		t.Fatal("缺少相邻月 01 格")
	}
	r.clickNode(adj)
	if !calSameDate(c.Value, calDate(2026, 12, 1)) {
		t.Fatalf("Value = %v，应 2026-12-01", c.Value)
	}
	want := []string{"panel:month", "change", "select:date"}
	if len(order) != len(want) {
		t.Fatalf("回调序列 = %v，应 %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("回调序列 = %v，应 %v", order, want)
		}
	}
}

// 月选择：dayjs clamp（01-31 设 2 月 → 02-28）+ source=month。
func TestCalendarMonthSelectClamp(t *testing.T) {
	c := NewCalendar()
	c.Value = calDate(2026, 1, 31)
	var sources []string
	var panels int
	c.OnSelect = func(date time.Time, source string) { sources = append(sources, source) }
	c.OnPanelChange = func(date time.Time, mode string) { panels++ }
	newCalRig(t, c)

	c.selectMonth(time.February)
	if want := calDate(2026, 2, 28); !calSameDate(c.Value, want) {
		t.Fatalf("Value = %v，应 %v（dayjs clamp）", c.Value, want)
	}
	if len(sources) != 1 || sources[0] != CalendarSourceMonth {
		t.Fatalf("source = %v，应 [month]", sources)
	}
	if panels != 1 {
		t.Fatalf("OnPanelChange = %d，应 1", panels)
	}
}

// 年选择 + validRange：边界年月份钳制 + 年份选项限定范围。
func TestCalendarYearSelectRangeClamp(t *testing.T) {
	c := NewCalendar()
	c.Value = calDate(2025, 12, 10)
	c.ValidRange = [2]time.Time{calDate(2026, 11, 5), calDate(2026, 11, 25)}
	var sources []string
	c.OnSelect = func(date time.Time, source string) { sources = append(sources, source) }
	r := newCalRig(t, c)

	if got := c.yearSel.Options; len(got) != 1 || got[0] != "2026年" {
		t.Fatalf("年选项 = %v，应 [2026年]", got)
	}
	c.selectYear(2026)
	if want := calDate(2026, 11, 10); !calSameDate(c.Value, want) {
		t.Fatalf("Value = %v，应 %v（边界年钳月）", c.Value, want)
	}
	if len(sources) != 1 || sources[0] != CalendarSourceYear {
		t.Fatalf("source = %v，应 [year]", sources)
	}
	_ = r
}

// 模式切换：只发 OnPanelChange(Value, mode)，不发 OnChange/OnSelect。
func TestCalendarModeSwitch(t *testing.T) {
	c := NewCalendar()
	var selectCnt, changeCnt, panelCnt int
	var panelMode string
	c.OnSelect = func(time.Time, string) { selectCnt++ }
	c.OnChange = func(time.Time) { changeCnt++ }
	c.OnPanelChange = func(date time.Time, mode string) {
		panelCnt++
		panelMode = mode
	}
	newCalRig(t, c)

	c.switchMode("year")
	if c.Mode != "year" || panelCnt != 1 || panelMode != "year" {
		t.Fatalf("Mode=%s panel=%d/%s，应 year/1/year", c.Mode, panelCnt, panelMode)
	}
	if selectCnt != 0 || changeCnt != 0 {
		t.Fatalf("模式切换不应发 OnSelect/OnChange：%d/%d", selectCnt, changeCnt)
	}
}

// 年面板点月：选中该月日期并保持年面板；source=month；无 OnPanelChange。
func TestCalendarYearPanelMonthClick(t *testing.T) {
	c := NewCalendar()
	c.Mode = "year"
	var sources []string
	var panels int
	c.OnSelect = func(date time.Time, source string) { sources = append(sources, source) }
	c.OnPanelChange = func(date time.Time, mode string) { panels++ }
	r := newCalRig(t, c)

	if got := countLabel(r.root, "calendar-month-cell"); got != 12 {
		t.Fatalf("年面板月格 = %d，应 12", got)
	}
	dec := findCell(r.root, "calendar-month-cell", "12月")
	if dec == nil {
		t.Fatal("缺少 12月 格")
	}
	r.clickNode(dec)
	if want := calDate(2026, 12, 21); !calSameDate(c.Value, want) {
		t.Fatalf("Value = %v，应 %v（保留 day）", c.Value, want)
	}
	if c.Mode != "year" {
		t.Fatalf("点月后 Mode = %s，应保持 year", c.Mode)
	}
	if len(sources) != 1 || sources[0] != CalendarSourceMonth {
		t.Fatalf("source = %v，应 [month]", sources)
	}
	if panels != 0 {
		t.Fatalf("同年点月不应发 OnPanelChange：%d", panels)
	}
}

// validRange：范围外禁用（点击无效果），当月禁用格数量正确。
func TestCalendarValidRangeDisabled(t *testing.T) {
	c := NewCalendar()
	c.Value = calDate(2026, 11, 15)
	c.ValidRange = [2]time.Time{calDate(2026, 11, 5), calDate(2026, 11, 25)}
	selects := 0
	c.OnSelect = func(time.Time, string) { selects++ }
	r := newCalRig(t, c)

	if got := countLabel(r.root, "calendar-cell-disabled"); got != 9 {
		t.Fatalf("范围外格 = %d，应 9（1-4/26-30）", got)
	}
	dis := findCell(r.root, "calendar-cell-disabled", "01")
	if dis == nil {
		t.Fatal("缺少禁用 01 格")
	}
	r.clickNode(dis)
	if !calSameDate(c.Value, calDate(2026, 11, 15)) {
		t.Fatalf("点禁用格后 Value = %v，应不变", c.Value)
	}
	if selects != 0 {
		t.Fatalf("禁用格不应触发 OnSelect：%d", selects)
	}
	// 月选项钳制（仅 11 月）。
	if got := c.monthSel.Options; len(got) != 1 || got[0] != "11月" {
		t.Fatalf("月选项 = %v，应 [11月]", got)
	}
}

// DateCellRender 覆盖全部 42 格（含相邻月）；MonthCellRender 覆盖 12 月格。
func TestCalendarCellRenderCoverage(t *testing.T) {
	c := NewCalendar()
	dateCalls := map[string]bool{}
	c.DateCellRender = func(date time.Time) ui.Widget {
		dateCalls[date.Format("2006-01-02")] = true
		return nil
	}
	monthCalls := 0
	c.MonthCellRender = func(date time.Time) ui.Widget {
		monthCalls++
		return nil
	}
	r := newCalRig(t, c)
	if len(dateCalls) != 42 {
		t.Fatalf("DateCellRender 覆盖 = %d，应 42（含相邻月）", len(dateCalls))
	}

	c.Mode = "year"
	r.rebuild()
	if monthCalls != 12 {
		t.Fatalf("MonthCellRender 覆盖 = %d，应 12", monthCalls)
	}
}

// 几何对齐官方度量：页头 56（padding 12 0 + 32）、Select 32 高、
// 模式组按钮（文本+32）×32、周表头 22、日期格 116（bar 2 + 值行 24 +
// 内容区 86）、右对齐贴父宽右缘、月/模式组左边距 8。
func TestCalendarGeometry(t *testing.T) {
	c := NewCalendar()
	r := newCalRig(t, c)
	th := theme.Default()
	font := ui.FontOf(th, th.Font.SizeBase)

	findFirst := func(label string) *scene.Node {
		var out *scene.Node
		r.root.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == label {
				out = n
				return false
			}
			return true
		})
		return out
	}
	head := findFirst("calendar-header")
	if head == nil {
		t.Fatal("缺少页头")
	}
	if h := head.BoundsInRoot().H(); h != 56 {
		t.Fatalf("页头高 = %.1f，应 56", h)
	}

	var selects []*scene.Node
	r.root.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "select" {
			selects = append(selects, n)
		}
		return true
	})
	if len(selects) != 2 {
		t.Fatalf("页头 Select = %d，应 2", len(selects))
	}
	yw := text.LayoutText("2026年", font, text.Options{}).Size.W
	ywant := float32(80)
	if yw+42 > ywant {
		ywant = yw + 42
	}
	if got := selects[0].BoundsInRoot().W(); got != ywant {
		t.Fatalf("年 Select 宽 = %.1f，应 %.1f", got, ywant)
	}
	if h := selects[0].BoundsInRoot().H(); h != 32 {
		t.Fatalf("年 Select 高 = %.1f，应 32", h)
	}
	mw := text.LayoutText("11月", font, text.Options{}).Size.W
	mwant := float32(70)
	if mw+42 > mwant {
		mwant = mw + 42
	}
	if got := selects[1].BoundsInRoot().W(); got != mwant {
		t.Fatalf("月 Select 宽 = %.1f，应 %.1f", got, mwant)
	}
	if gap := selects[1].BoundsInRoot().Min.X - selects[0].BoundsInRoot().Max.X; gap != 8 {
		t.Fatalf("月 Select 左边距 = %.1f，应 8", gap)
	}

	group := findFirst("radio-buttons")
	if group == nil {
		t.Fatal("缺少模式组")
	}
	bw := func(s string) float32 { return text.LayoutText(s, font, text.Options{}).Size.W + 32 }
	if want := bw("月") + bw("年") - 1; group.BoundsInRoot().W() != want {
		t.Fatalf("模式组宽 = %.1f，应 %.1f", group.BoundsInRoot().W(), want)
	}
	if h := group.BoundsInRoot().H(); h != 32 {
		t.Fatalf("模式组高 = %.1f，应 32", h)
	}
	if gap := group.BoundsInRoot().Min.X - selects[1].BoundsInRoot().Max.X; gap != 8 {
		t.Fatalf("模式组左边距 = %.1f，应 8", gap)
	}
	if right := r.root.BoundsInRoot().Max.X; group.BoundsInRoot().Max.X != right {
		t.Fatalf("模式组右缘 %.1f ≠ 根右缘 %.1f（右对齐失效）", group.BoundsInRoot().Max.X, right)
	}

	week := findFirst("calendar-week")
	if week == nil || week.BoundsInRoot().H() != 22 {
		t.Fatalf("周表头高 = %v，应 22", week)
	}

	cell := findCell(r.root, "calendar-cell", "15")
	if cell == nil {
		t.Fatal("缺少 15 日格")
	}
	if h := cell.BoundsInRoot().H(); h != 116 {
		t.Fatalf("日期格高 = %.1f，应 116", h)
	}
	// date 盒：单元格 padding 0 4（antd margin 0 4 的等价表达），
	// 盒宽 = 格宽 - 8、左缘 +4、右缘 -4；内层左右各 8（padding 4 8 0）。
	cellB := cell.BoundsInRoot()
	box := cell.Children()[0]
	boxB := box.BoundsInRoot()
	if boxB.W() != cellB.W()-8 {
		t.Fatalf("date 盒宽 = %.1f，应 格宽-8=%.1f", boxB.W(), cellB.W()-8)
	}
	if boxB.Min.X != cellB.Min.X+4 || boxB.Max.X != cellB.Max.X-4 {
		t.Fatalf("date 盒水平内缩 = [%.1f,%.1f]，应 [4,格宽-4]", boxB.Min.X-cellB.Min.X, boxB.Max.X-cellB.Min.X)
	}
	if len(box.Children()) != 2 {
		t.Fatalf("date 盒节点 = %d，应 2（bar/内层）", len(box.Children()))
	}
	bar := box.Children()[0]
	inner := box.Children()[1]
	if bar.BoundsInRoot().W() != boxB.W() {
		t.Fatalf("顶边宽 = %.1f，应铺满盒宽 %.1f", bar.BoundsInRoot().W(), boxB.W())
	}
	parts := inner.Children()
	if len(parts) != 2 {
		t.Fatalf("内层节点 = %d，应 2（值行/内容区）", len(parts))
	}
	if h := bar.BoundsInRoot().H(); h != 2 {
		t.Fatalf("顶边高 = %.1f，应 2", h)
	}
	if h := parts[0].BoundsInRoot().H(); h != 24 {
		t.Fatalf("值行高 = %.1f，应 24", h)
	}
	if h := parts[1].BoundsInRoot().H(); h != 86 {
		t.Fatalf("内容区高 = %.1f，应 86", h)
	}
	for i, p := range parts {
		pb := p.BoundsInRoot()
		if pb.W() != boxB.W()-16 {
			t.Fatalf("内层第 %d 节点宽 = %.1f，应 盒宽-16=%.1f", i, pb.W(), boxB.W()-16)
		}
		if pb.Min.X != boxB.Min.X+8 || pb.Max.X != boxB.Max.X-8 {
			t.Fatalf("内层第 %d 节点水平内缩 = [%.1f,%.1f]，应 [8,盒宽-8]", i, pb.Min.X-boxB.Min.X, pb.Max.X-boxB.Min.X)
		}
	}
	// 数字右对齐：值文本右缘贴值行右缘（MainEnd）。
	var numNode *scene.Node
	parts[0].Walk(func(n *scene.Node) bool {
		if sp := n.Text(); sp != nil && sp.Src == "15" {
			numNode = n
			return false
		}
		return true
	})
	if numNode == nil {
		t.Fatal("缺少值文本 15")
	}
	if numNode.BoundsInRoot().Max.X != parts[0].BoundsInRoot().Max.X {
		t.Fatalf("数字右缘 %.1f ≠ 值行右缘 %.1f（右对齐失效）",
			numNode.BoundsInRoot().Max.X, parts[0].BoundsInRoot().Max.X)
	}
	// 最右列（11-22 周日）：盒不越出日历右缘。
	last := findCell(r.root, "calendar-cell", "22")
	if last == nil {
		t.Fatal("缺少最右列 22 日格")
	}
	calRight := findFirst("calendar").BoundsInRoot().Max.X
	if dx := last.Children()[0].BoundsInRoot().Max.X - (calRight - 4); dx > 0.51 || dx < -0.51 {
		t.Fatalf("最右列 date 盒右缘 %.1f，应 日历右缘-4=%.1f", last.Children()[0].BoundsInRoot().Max.X, calRight-4)
	}
}

// DateValueColor 钩子：周末红字、非当月 40% 淡化（官方 gray 样式）、
// 选中态主色优先；未命中钩子的格保持默认色。
func TestCalendarDateValueColor(t *testing.T) {
	red := geom.RGBA(255, 77, 79)
	mk := func() *Calendar {
		c := NewCalendar()
		c.DateValueColor = func(d time.Time, th *theme.Data) (geom.Color, bool) {
			if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
				return red, true
			}
			return geom.Color{}, false
		}
		return c
	}
	findNum := func(root *scene.Node, label, text string) geom.Color {
		cell := findCell(root, label, text)
		if cell == nil {
			t.Fatalf("缺少 %s[%s] 格", label, text)
		}
		var out geom.Color
		cell.Walk(func(n *scene.Node) bool {
			if sp := n.Text(); sp != nil && sp.Src == text {
				out = sp.Color
				return false
			}
			return true
		})
		return out
	}
	r := newCalRig(t, mk())
	// 2026-11-07 周六 → 红。
	if got := findNum(r.root, "calendar-cell", "07"); got != red {
		t.Fatalf("周末 07 数字色 = %v，应红 %v", got, red)
	}
	// 2026-11-15 周日（在当月）→ 红；2026-11-16 周一 → 默认色。
	if got := findNum(r.root, "calendar-cell", "15"); got != red {
		t.Fatalf("周日 15 数字色 = %v，应红", got)
	}
	if got := findNum(r.root, "calendar-cell", "16"); got != theme.Default().Color.Text {
		t.Fatalf("周一 16 数字色 = %v，应默认 Text", got)
	}
	// 相邻月周六 2026-12-05 → 40% 淡化。
	faded := calBlendOver(red, theme.Default().Color.Surface, 0.4)
	if got := findNum(r.root, "calendar-cell-out", "05"); got != faded {
		t.Fatalf("相邻月周六 05 数字色 = %v，应淡化 %v", got, faded)
	}
	// 选中周末 → 主色优先。
	c2 := mk()
	c2.Value = calDate(2026, 11, 7)
	r2 := newCalRig(t, c2)
	if got := findNum(r2.root, "calendar-cell", "07"); got != theme.Default().Color.Primary {
		t.Fatalf("选中周末 07 数字色 = %v，应主色", got)
	}
}
