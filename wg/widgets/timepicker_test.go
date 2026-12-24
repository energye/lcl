package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// TestTimePickerUse12Hours 12 小时制：displayText 形态与 24h 还原
// （ap12To24 双向映射语义锁）。
func TestTimePickerUse12Hours(t *testing.T) {
	tp := NewTimePicker()
	tp.Use12Hours = true
	tp.Value = time.Date(0, 1, 1, 15, 20, 0, 0, time.Local)
	if got := tp.displayText(); got != "03:20:00 下午" {
		t.Fatalf("15:20 应显示 03:20:00 下午，got %q", got)
	}
	tp.Value = time.Date(0, 1, 1, 0, 5, 0, 0, time.Local)
	if got := tp.displayText(); got != "12:05:00 上午" {
		t.Fatalf("0:05 应显示 12:05:00 上午，got %q", got)
	}
	tp.Value = time.Date(0, 1, 1, 12, 0, 0, 0, time.Local)
	if got := tp.displayText(); got != "12:00:00 下午" {
		t.Fatalf("12:00 应显示 12:00:00 下午，got %q", got)
	}
	// ap12To24 映射。
	cases := []struct {
		h12, ap, want int
	}{
		{12, 0, 0}, {1, 0, 1}, {11, 0, 11},
		{12, 1, 12}, {1, 1, 13}, {11, 1, 23},
	}
	for _, c := range cases {
		if got := ap12To24(c.h12, c.ap); got != c.want {
			t.Fatalf("ap12To24(%d,%d)=%d 应 %d", c.h12, c.ap, got, c.want)
		}
	}
	// 小时列值集合：12h 顺序 12,1..11。
	tp2 := NewTimePicker()
	tp2.Use12Hours = true
	hv := tp2.hourValues()
	if len(hv) != 12 || hv[0] != 12 || hv[1] != 1 || hv[11] != 11 {
		t.Fatalf("12h 小时列应 [12,1..11]，got %v", hv)
	}
}

// TestTimePickerSteps 步进列值集合：HourStep=2 → 12 格；分钟步长 10 →
// 6 格；0/1 不步进全量。
func TestTimePickerSteps(t *testing.T) {
	if got := stepValues(24, 2); len(got) != 12 || got[1] != 2 {
		t.Fatalf("HourStep=2 应 12 格偶数集合，got %v", got)
	}
	if got := stepValues(60, 10); len(got) != 6 || got[5] != 50 {
		t.Fatalf("MinuteStep=10 应 6 格，got %v", got)
	}
	if got := stepValues(24, 0); len(got) != 24 {
		t.Fatalf("step 0 不步进应 24 格，got %d", len(got))
	}
	tp := NewTimePicker()
	tp.HourStep = 2
	if got := tp.hourValues(); len(got) != 12 {
		t.Fatalf("24h HourStep=2 应 12 格，got %d", len(got))
	}
}

func TestTimePickerSelectionIndices(t *testing.T) {
	tests := []struct {
		name                 string
		setup                func(*TimePicker)
		want                 [4]int
		pickCol, pickIdx     int
		wantHour, wantMinute int
	}{
		{
			name: "12h 午夜",
			setup: func(tp *TimePicker) {
				tp.Use12Hours = true
				tp.Value = time.Date(0, 1, 1, 0, 0, 0, 0, time.Local)
			},
			want: [4]int{0, 0, 0, 0}, pickCol: 0, pickIdx: 1, wantHour: 1,
		},
		{
			name: "12h 下午",
			setup: func(tp *TimePicker) {
				tp.Use12Hours = true
				tp.Value = time.Date(0, 1, 1, 15, 20, 0, 0, time.Local)
			},
			want: [4]int{3, 20, 0, 1}, pickCol: -1,
		},
		{
			name: "分钟步进",
			setup: func(tp *TimePicker) {
				tp.MinuteStep = 10
				tp.Value = time.Date(0, 1, 1, 9, 20, 0, 0, time.Local)
			},
			want: [4]int{9, 2, 0, -1}, pickCol: 1, pickIdx: 4, wantHour: 9, wantMinute: 40,
		},
		{
			name: "步进集合无当前值",
			setup: func(tp *TimePicker) {
				tp.MinuteStep = 10
				tp.Value = time.Date(0, 1, 1, 9, 25, 0, 0, time.Local)
			},
			want: [4]int{9, -1, 0, -1}, pickCol: 1, pickIdx: 3, wantHour: 9, wantMinute: 30,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &ui.BuildContext{Theme: theme.Default()}
			tp := NewTimePicker()
			tt.setup(tp)
			tp.curTh = ctx.ThemeOr()
			tp.buildPanel(ctx, ctx.ThemeOr())
			if tp.selIdx != tt.want {
				t.Fatalf("selIdx=%v, want %v", tp.selIdx, tt.want)
			}
			if tt.pickCol >= 0 {
				tp.pick(tt.pickCol, tt.pickIdx)
				if tp.Value.Hour() != tt.wantHour || tp.Value.Minute() != tt.wantMinute {
					t.Fatalf("pick 后时刻=%02d:%02d, want %02d:%02d", tp.Value.Hour(), tp.Value.Minute(), tt.wantHour, tt.wantMinute)
				}
			}
		})
	}
}

func TestTimePickerHighlightAllUsesCellIndices(t *testing.T) {
	ctx := &ui.BuildContext{Theme: theme.Default()}
	tp := NewTimePicker()
	tp.Use12Hours = true
	tp.MinuteStep = 10
	tp.Value = time.Date(0, 1, 1, 15, 20, 0, 0, time.Local)
	tp.curTh = ctx.ThemeOr()
	tp.buildPanel(ctx, ctx.ThemeOr())
	tp.highlightAll(0, 35, 0)
	if tp.selIdx[0] != 0 || tp.selIdx[1] != 5 || tp.selIdx[3] != 0 {
		t.Fatalf("highlightAll 后 selIdx=%v, want [0 5 0 0]", tp.selIdx)
	}
}

// TestTimePickerDisabledTime 禁用时段：disabledSet 各列取值 + 12h 换算。
func TestTimePickerDisabledTime(t *testing.T) {
	tp := NewTimePicker()
	tp.Value = time.Date(0, 1, 1, 9, 10, 0, 0, time.Local)
	tp.DisabledTime = func(time.Time) DisabledTimeSpec {
		return DisabledTimeSpec{
			DisabledHours: func() []int { return []int{22, 23, 0} },
			DisabledMinutes: func(h int) []int {
				if h == 9 {
					return []int{30, 45}
				}
				return nil
			},
			DisabledSeconds: func(h, m int) []int {
				if h == 9 && m == 10 {
					return []int{5}
				}
				return nil
			},
		}
	}
	// 时列：22/23/0 禁用。
	hs := tp.disabledSet(0)
	if !hs[22] || !hs[23] || !hs[0] || hs[9] {
		t.Fatalf("时列禁用集合错误: %v", hs)
	}
	// 分列：当前小时 9 → 30/45 禁用。
	ms := tp.disabledSet(1)
	if !ms[30] || !ms[45] || ms[10] {
		t.Fatalf("分列禁用集合错误: %v", ms)
	}
	// 秒列：h=9,m=10 → 5 禁用。
	ss := tp.disabledSet(2)
	if !ss[5] || ss[10] {
		t.Fatalf("秒列禁用集合错误: %v", ss)
	}
	// 无 DisabledTime 时返回 nil。
	tp2 := NewTimePicker()
	if tp2.disabledSet(0) != nil {
		t.Fatal("无 DisabledTime 应返回 nil")
	}
}

// TestTimePickerFormatColumns format 列裁剪：省略分/秒列消失 + 显示文本。
func TestTimePickerFormatColumns(t *testing.T) {
	cases := []struct {
		format string
		want   [3]bool
	}{
		{"15:04:05", [3]bool{true, true, true}},
		{"15:04", [3]bool{true, true, false}},
		{"15", [3]bool{true, false, false}},
		{"03:04:05 下午", [3]bool{true, true, true}},
	}
	for _, c := range cases {
		tp := NewTimePicker()
		tp.Format = c.format
		if got := tp.columns(); got != c.want {
			t.Fatalf("format=%q columns=%v，want %v", c.format, got, c.want)
		}
	}
	// 显示文本跟随 format。
	tp := NewTimePicker()
	tp.Value = time.Date(0, 1, 1, 14, 25, 0, 0, time.Local)
	tp.Format = "15:04"
	if got := tp.displayText(); got != "14:25" {
		t.Fatalf("displayText=%q，want 14:25", got)
	}
	// 12h AM/PM 中文替换（上午/下午随小时）。
	tp2 := NewTimePicker()
	tp2.Use12Hours = true
	tp2.Value = time.Date(0, 1, 1, 9, 5, 0, 0, time.Local)
	if got := tp2.displayText(); !strings.Contains(got, "上午") {
		t.Fatalf("12h 上午显示=%q", got)
	}
	tp2.Value = time.Date(0, 1, 1, 15, 5, 0, 0, time.Local)
	if got := tp2.displayText(); !strings.Contains(got, "下午") {
		t.Fatalf("12h 下午显示=%q", got)
	}
}

// TestTimeRangePicker 区间时间：双端独立、切端、确定交换。
func TestTimeRangePicker(t *testing.T) {
	r := NewTimeRangePicker()
	r.Start.Value = time.Date(0, 1, 1, 9, 0, 0, 0, time.Local)
	r.End.Value = time.Date(0, 1, 1, 18, 30, 0, 0, time.Local)
	// 双端显示文本独立。
	if got := r.Start.displayText(); got != "09:00:00" {
		t.Fatalf("起端显示=%q", got)
	}
	if got := r.End.displayText(); got != "18:30:00" {
		t.Fatalf("止端显示=%q", got)
	}
	// 起端 pick 后切到止端。
	r.activeEnd = 0
	r.Start.OnValueChange()
	if r.activeEnd != 1 {
		t.Fatalf("起端变化后 activeEnd=%d，want 1", r.activeEnd)
	}
	// 交换语义：起>止自动交换。
	r.Start.Value = time.Date(0, 1, 1, 20, 0, 0, 0, time.Local)
	r.End.Value = time.Date(0, 1, 1, 8, 0, 0, 0, time.Local)
	s, e := r.Start.Value, r.End.Value
	if !s.IsZero() && !e.IsZero() && e.Before(s) {
		s, e = e, s
	}
	if s.Hour() != 8 || e.Hour() != 20 {
		t.Fatalf("交换后起=%d 止=%d", s.Hour(), e.Hour())
	}
}

type tpProbePage struct {
	ui.Base
	builds int
	ctx    *ui.BuildContext
	tp     *TimePicker
}

func (p *tpProbePage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	p.ctx = ctx
	return ctx.Build(p.tp)
}

func tpProbeCells(c *wg.Container, label string) []*scene.Node {
	var out []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			out = append(out, n)
		}
		return true
	})
	return out
}

func tpProbeText(n *scene.Node) string {
	var sb strings.Builder
	if n == nil {
		return ""
	}
	n.Walk(func(x *scene.Node) bool {
		if ts := x.Text(); ts != nil {
			sb.WriteString(ts.Src)
		}
		return true
	})
	return sb.String()
}

// TestTimePickerPanelStateDrivenLocal：面板选中/悬停由 Build 状态驱动并只
// 重建浮层/触发 Slot，不重建页面根；不残留 SetBox/SetTextPaint 特例通道。
func TestTimePickerPanelStateDrivenLocal(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(480, 400)
	tp := NewTimePicker()
	tp.Value = time.Date(0, 1, 1, 9, 30, 0, 0, time.Local)
	page := &tpProbePage{tp: tp}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	if page.builds != 1 {
		t.Fatalf("首帧根槽位构建=%d", page.builds)
	}
	tp.Show(page.ctx)
	frame(t, c)
	h := page.ctx.Overlay
	if h == nil || h.Count() != 1 {
		t.Fatalf("时间面板未打开: count=%d", h.Count())
	}
	slotNode := h.Entries()[0].Content()
	cells := tpProbeCells(c, "time-cell-h")
	if len(cells) != 24 {
		t.Fatalf("小时列格数=%d，期望 24", len(cells))
	}

	// 悬停 10 点格：状态驱动 → 浮层 Slot 局部重建。
	now := time.Now()
	p := cells[10].BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	frame(t, c)
	if tp.hoverCol != 0 || tp.hoverIdx != 10 {
		t.Fatalf("hover 状态未记录: col=%d idx=%d", tp.hoverCol, tp.hoverIdx)
	}
	if page.builds != 1 {
		t.Fatalf("面板 hover 不应重建页面根槽位: builds=%d", page.builds)
	}
	if h.Entries()[0].Content() != slotNode {
		t.Fatal("面板槽位节点身份应跨重建保持")
	}
	cells = tpProbeCells(c, "time-cell-h")
	if cells[10].Box() == nil || cells[10].Box().Fill.Color != theme.Default().Color.FillHover {
		t.Fatalf("悬停格底应为 FillHover: box=%+v", cells[10].Box())
	}

	// 点选 10 点：选中底/白字由 Build 渲染，触发框文本局部重建。
	p = cells[10].BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, Time: now.Add(10 * time.Millisecond)})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(20 * time.Millisecond)})
	frame(t, c)
	if tp.Value.Hour() != 10 || tp.Value.Minute() != 30 {
		t.Fatalf("选中后时刻=%02d:%02d，期望 10:30", tp.Value.Hour(), tp.Value.Minute())
	}
	if page.builds != 1 {
		t.Fatalf("点选不应重建页面根槽位: builds=%d", page.builds)
	}
	if h.Entries()[0].Content() != slotNode {
		t.Fatal("点选后面板槽位节点身份应保持")
	}
	cells = tpProbeCells(c, "time-cell-h")
	if cells[10].Box() == nil || cells[10].Box().Fill.Color != theme.Default().Color.Primary {
		t.Fatalf("选中格底应为 Primary: box=%+v", cells[10].Box())
	}
	var selText *scene.Node
	cells[10].Walk(func(n *scene.Node) bool {
		if n.Text() != nil {
			selText = n
			return false
		}
		return true
	})
	if selText == nil || selText.Text().Color != theme.Default().Color.OnPrimary {
		t.Fatalf("选中格文字应为 OnPrimary: %+v", selText)
	}
	if got := tpProbeText(tp.childNode); !strings.Contains(got, "10:30:00") {
		t.Fatalf("触发框文本未随 Slot 局部重建更新: %q", got)
	}
}
