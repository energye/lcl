package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Calendar 视觉像素用例：选中底/今天顶边/悬停底/年面板选中月底。

type calVisualPage struct {
	ui.Base
	cal *Calendar
}

func (p *calVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	return p.cal.Build(ctx)
}

func calSnapshot(t *testing.T, cal *Calendar) (*wg.Container, rasterBacking) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(700, 1100)
	c.MountWidget(&calVisualPage{cal: cal})
	frame(t, c)
	return c, c.Snapshot()
}

func calPixAt(img rasterBacking, x, y int) (uint8, uint8, uint8) {
	p := avPix(img, x, y)
	return uint8(p >> 16), uint8(p >> 8), uint8(p)
}

func calNear(t *testing.T, img rasterBacking, x, y int, want geom.Color, tol int, what string) {
	t.Helper()
	r, g, b := calPixAt(img, x, y)
	dr, dg, db := int(r)-int(want.R), int(g)-int(want.G), int(b)-int(want.B)
	if dr < 0 {
		dr = -dr
	}
	if dg < 0 {
		dg = -dg
	}
	if db < 0 {
		db = -db
	}
	if dr > tol || dg > tol || db > tol {
		t.Fatalf("%s 像素 (%d,%d) = #%02X%02X%02X，期望 #%02X%02X%02X（Δ≤%d）",
			what, x, y, r, g, b, want.R, want.G, want.B, tol)
	}
}

// 日期面板：今天+选中格（21 日）浅蓝底 + 顶部 2px 主色；其它格白底。
// 700 宽：列宽 100、日期区顶 87，11-21 位于第 4 行第 6 列（x 500..600）。
func TestCalendarVisualSelectedAndToday(t *testing.T) {
	th := theme.Default()
	cal := NewCalendar()
	cal.Now = func() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local) }
	cal.Width = 700
	_, img := calSnapshot(t, cal)

	// 选中格内容区（#E6F4FF）。
	calNear(t, img, 550, 520, th.Color.InfoBg, 2, "选中格底色")
	// 今天顶边 2px 主色（y=435..437）。
	calNear(t, img, 550, 436, th.Color.Primary, 6, "今天顶边")
	// 相邻普通格（11-16 位于第 3 行第 4 列 x300..400，y 319..435）白底。
	calNear(t, img, 350, 420, th.Color.Surface, 2, "普通格底色")
	// 相邻月格（10-26 为面板首格）数字区左侧白底。
	calNear(t, img, 20, 100, th.Color.Surface, 2, "相邻月格底色")
}

// 悬停：指针进入普通格 → controlItemBgHover 底（rgba(0,0,0,.04)≈#F5F5F5）；
// 移出恢复白底。
func TestCalendarVisualHover(t *testing.T) {
	th := theme.Default()
	cal := NewCalendar()
	cal.Now = func() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local) }
	cal.Width = 700
	c, img := calSnapshot(t, cal)
	calNear(t, img, 350, 420, th.Color.Surface, 2, "悬停前")

	// 11-16 格（第 3 行第 4 列）中心。
	pt := geom.Pt(350, 380)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Pos: pt, PosRoot: pt, Time: time.Now()})
	frame(t, c)
	img = c.Snapshot()
	hover := th.Color.FillHover
	// FillHover 为半透明 4% 黑，合成到白底 ≈ #F5F5F5；容差 2 吸收取整。
	blend := geom.RGBA(
		uint8((uint16(hover.R)*uint16(hover.A)+uint16(255)*uint16(255-hover.A))/255),
		uint8((uint16(hover.G)*uint16(hover.A)+uint16(255)*uint16(255-hover.A))/255),
		uint8((uint16(hover.B)*uint16(hover.A)+uint16(255)*uint16(255-hover.A))/255))
	calNear(t, img, 350, 420, blend, 2, "悬停灰底")

	// 移出到面板外恢复。
	out := geom.Pt(690, 5)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Pos: out, PosRoot: out, Time: time.Now()})
	frame(t, c)
	img = c.Snapshot()
	calNear(t, img, 350, 420, th.Color.Surface, 2, "移出恢复")
}

// 年面板：选中月（11 月）浅蓝底；今月（12 月）顶边主色；其余白底。
// 700 宽：月格 3 列（233.33），行高 116、日期区顶 65。
func TestCalendarVisualYearPanel(t *testing.T) {
	th := theme.Default()
	cal := NewCalendar()
	cal.Now = func() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local) }
	cal.Mode = "year"
	cal.Width = 700
	_, img := calSnapshot(t, cal)

	// 11 月格：第 4 行第 2 列（x 233..466，y 413..529）内容区；今月=11 月，
	// 选中+今天：浅蓝底 + 顶边主色。
	calNear(t, img, 350, 480, th.Color.InfoBg, 2, "选中月底色")
	calNear(t, img, 350, 414, th.Color.Primary, 6, "今月顶边")
	// 12 月格：第 4 行第 3 列（x 466..700）普通顶边 colorSplit
	//（rgba(5,5,5,.06) 合成白底 ≈ #F0F0F0）。
	split := th.Color.Split
	splitBlend := geom.RGBA(
		uint8((uint16(split.R)*uint16(split.A)+uint16(255)*uint16(255-split.A))/255),
		uint8((uint16(split.G)*uint16(split.A)+uint16(255)*uint16(255-split.A))/255),
		uint8((uint16(split.B)*uint16(split.A)+uint16(255)*uint16(255-split.A))/255))
	calNear(t, img, 580, 414, splitBlend, 2, "普通月顶边")
	// 1 月格：第 1 行第 1 列（x 0..233，y 65..181）白底。
	calNear(t, img, 110, 140, th.Color.Surface, 2, "普通月底色")
}
