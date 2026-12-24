package launcher

// 局部路径状态条：交互示例窗口底部的统一监测条。
//
// 数据来源是引擎的违规快照（wg.Container.RouteSnapshot）：非白名单整屏失效
// 或根槽位重建时变红并累计违规次数/最近原因；正常态绿点。只在示例交互模式
// 挂载（--audit/--selfcheck/headless/--shot 不挂载，不影响像素基线与审计采样）。
//
// 状态条是包装根组件下的独立子 Slot：自身刷新只重建状态条 Slot，不触发根
// 重建或整屏失效，因此不会自污染违规判定。

import (
	"fmt"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// hudBarHeight 是状态条高度（DIP）：内容视口高度扣除它（同 zoomBar 语义）。
const hudBarHeight = 24

// hudBarApp 把示例内容包成"内容 + 底部局部路径状态条"的纵向布局。
type hudBarApp struct {
	ui.Base
	c      *wg.Container
	child  ui.Widget
	status *hudStatus
}

// wrapWithHud 给交互窗口内容套上统一状态条。
func wrapWithHud(c *wg.Container, child ui.Widget) ui.Widget {
	return &hudBarApp{c: c, child: child, status: &hudStatus{c: c}}
}

// wrapInteractive 给交互窗口加状态条；审计/截图模式保持原样（不污染
// 像素基线与审计采样）。
func wrapInteractive(c *wg.Container, child ui.Widget, o options) ui.Widget {
	if o.audit || o.shot != "" {
		return child
	}
	return wrapWithHud(c, child)
}

// Build 实现 ui.Widget。
func (h *hudBarApp) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	col.SetFillWidth(true)
	// 子内容拿扣除状态条后的视口（同 zoomBar：文档页按 ViewportSize 推算
	// 窗体级滚动视口高度，不折减会把内容按满窗排版溢出底部）。
	sub := *ctx
	if sub.Viewport.H > hudBarHeight {
		sub.Viewport.H -= hudBarHeight
	} else if sub.Viewport.H > 0 {
		sub.Viewport.H = 0
	}
	if n := sub.Build(h.child); n != nil {
		n.SetFillWidth(true)
		n.SetFlex(1, scene.FlexTight)
		col.Add(n)
	}
	col.Add(ctx.Build(h.status))
	return col
}

// hudStatus 是状态条内容（独立子 Slot，状态变化只重建自身）。
type hudStatus struct {
	ui.Base
	c    *wg.Container
	snap wg.RouteSnapshot
}

// Build 实现 ui.Widget。
func (h *hudStatus) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	// 首帧/根重建时同步一次（后续帧由 AfterLayout 钩子差分刷新）。
	if snap := h.c.RouteSnapshot(); snap != h.snap {
		h.snap = snap
	}
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(h, h.sync)
	}
	bar := scene.Flex(scene.Horizontal, 8)
	bar.SetCrossAlign(scene.CrossCenter)
	bar.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Split, 1),
	})
	bar.SetPadding(geom.InLTRB(12, 0, 12, 0))
	bar.SetFillWidth(true)
	bar.SetHeight(hudBarHeight)
	bar.SetHit(scene.HitSpec{Label: "route-hud"})

	dotColor := th.Color.Success
	textColor := th.Color.TextMuted
	msg := "局部路径正常 · 违规 0 · 整屏失效 0 · 根重建 0 · 过度伤害 0"
	if h.snap.HasViolation {
		dotColor = th.Color.Danger
		textColor = th.Color.Danger
		msg = fmt.Sprintf("局部路径违规 %d：整屏失效 %d · 根重建 %d · 过度伤害 %d · 最近 %s",
			h.snap.Violations, h.snap.FullViolations, h.snap.RootViolations, h.snap.OverViolations,
			hudCauseText(h.snap.LastViolation))
	}
	dot := scene.Box(scene.BoxSpec{Fill: scene.Solid(dotColor), Radius: 4}).SetSize2(8, 8)
	dot.SetHit(scene.HitSpec{Label: "route-hud-dot"})
	bar.Add(dot)
	bar.Add(ctx.Build(&widgets.Label{Text: msg, Size: th.Font.SizeSM, Color: textColor}))
	return bar
}

// sync 是 AfterLayout 钩子：快照变化才刷新自身 Slot（不自动跳变）。
func (h *hudStatus) sync() {
	if h == nil || h.c == nil {
		return
	}
	snap := h.c.RouteSnapshot()
	if snap == h.snap {
		return
	}
	h.snap = snap
	h.MarkDirty()
}

// hudCauseText 把违规原因翻成状态条可读文案。
func hudCauseText(v wg.RouteViolation) string {
	switch v.Kind {
	case wg.RouteFullInvalidate:
		return "整屏失效(" + v.Cause + ")"
	case wg.RouteRootRebuild:
		return "根重建(" + v.Cause + ")"
	case wg.RouteOverDamage:
		return fmt.Sprintf("过度伤害(溢出 %.0f%%)", v.SpillRatio*100)
	}
	return "整屏失效+根重建(" + v.Cause + ")"
}
