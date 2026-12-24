package wg

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

type routeChild struct {
	ui.Base
	builds int
}

func (w *routeChild) Build(ctx *ui.BuildContext) *scene.Node {
	w.builds++
	n := scene.Box(scene.BoxSpec{}).SetSize2(40, 20)
	n.SetHit(scene.HitSpec{Label: "route-child"})
	return n
}

type routeRoot struct {
	ui.Base
	builds int
	child  *routeChild
}

func (w *routeRoot) Build(ctx *ui.BuildContext) *scene.Node {
	w.builds++
	col := scene.Flex(scene.Vertical, 4)
	col.Add(ctx.Build(w.child))
	return col
}

func newRouteTestContainer(t *testing.T) (*Container, *routeRoot) {
	t.Helper()
	c := NewHeadless(DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(320, 200)
	root := &routeRoot{child: &routeChild{}}
	c.MountWidget(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	return c, root
}

func TestRouteChildSlotRebuildNotViolation(t *testing.T) {
	c, root := newRouteTestContainer(t)
	if vs := c.RouteViolationsSince(0); len(vs) != 0 {
		t.Fatalf("挂载首帧不应产生违规: %+v", vs)
	}
	if root.builds != 1 || root.child.builds != 1 {
		t.Fatalf("首帧构建次数 root=%d child=%d", root.builds, root.child.builds)
	}
	root.child.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if root.builds != 1 || root.child.builds != 2 {
		t.Fatalf("子槽重建越界: root=%d child=%d", root.builds, root.child.builds)
	}
	if vs := c.RouteViolationsSince(0); len(vs) != 0 {
		t.Fatalf("子槽局部重建不应违规: %+v", vs)
	}
	if snap := c.RouteSnapshot(); snap.HasViolation || snap.Violations != 0 {
		t.Fatalf("快照应无违规: %+v", snap)
	}
}

func TestRouteRootRebuildViolationRecorded(t *testing.T) {
	c, root := newRouteTestContainer(t)
	root.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if root.builds != 2 {
		t.Fatalf("根未重建: builds=%d", root.builds)
	}
	seq := c.RouteViolationSeq()
	if seq != 1 {
		t.Fatalf("违规序号=%d，期望 1", seq)
	}
	vs := c.RouteViolationsSince(0)
	if len(vs) != 1 {
		t.Fatalf("违规条数=%d，期望 1", len(vs))
	}
	v := vs[0]
	if v.Kind&RouteRootRebuild == 0 {
		t.Fatalf("违规类型=%v，应含 root-rebuild", v.Kind)
	}
	if v.Kind&RouteFullInvalidate != 0 {
		t.Fatalf("根重建不应同时报整屏失效: %v", v.Kind)
	}
	if v.Cause != "root-widget" {
		t.Fatalf("原因=%q，期望 root-widget", v.Cause)
	}
	if !strings.Contains(v.RootWidget, "routeRoot") {
		t.Fatalf("根组件类型=%q", v.RootWidget)
	}
	if v.DamageArea <= 0 || v.ViewportArea <= 0 || v.DamageRatio <= 0 {
		t.Fatalf("伤害数值异常: area=%v vp=%v ratio=%v", v.DamageArea, v.ViewportArea, v.DamageRatio)
	}
	if v.Frame != 1 {
		t.Fatalf("违规帧号=%d，期望 1", v.Frame)
	}
	snap := c.RouteSnapshot()
	if !snap.HasViolation || snap.Violations != 1 || snap.RootViolations != 1 || snap.FullViolations != 0 {
		t.Fatalf("快照字段异常: %+v", snap)
	}
	if snap.LastViolation != v {
		t.Fatalf("快照最近违规与明细不一致: %+v vs %+v", snap.LastViolation, v)
	}
	if got := c.RouteViolationsSince(1); len(got) != 0 {
		t.Fatalf("游标 1 之后不应再有违规: %+v", got)
	}
	// 尾随帧（HUD 刷新用）本身不得再产生违规。
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if c.RouteViolationSeq() != 1 {
		t.Fatalf("尾随帧不应追加违规: seq=%d", c.RouteViolationSeq())
	}
}

func TestRouteGlobalCausesAllowed(t *testing.T) {
	c, root := newRouteTestContainer(t)
	step := func(tag string) {
		t.Helper()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatalf("%s: %v", tag, err)
		}
	}
	seq := c.RouteViolationSeq()
	// 主题切换：整树重建 + 整屏失效（全局语义，白名单）。
	th := theme.Default()
	th.Font.SizeBase = 18
	c.SetTheme(th)
	step("theme")
	if root.builds < 2 {
		t.Fatalf("主题切换应重建根: builds=%d", root.builds)
	}
	if got := c.RouteViolationSeq(); got != seq {
		t.Fatalf("主题切换不应违规: seq=%d→%d %+v", seq, got, c.RouteViolationsSince(seq))
	}
	// 窗口尺寸变化。
	c.Resize(360, 220)
	step("resize")
	if got := c.RouteViolationSeq(); got != seq {
		t.Fatalf("resize 不应违规: %+v", c.RouteViolationsSince(seq))
	}
	// 运行时缩放（整树重建 + 整屏复位）。
	c.SetZoom(1.25)
	step("zoom")
	if got := c.RouteViolationSeq(); got != seq {
		t.Fatalf("zoom 不应违规: %+v", c.RouteViolationsSince(seq))
	}
	c.SetZoom(0)
	step("zoom-reset")
	if got := c.RouteViolationSeq(); got != seq {
		t.Fatalf("zoom 复位不应违规: %+v", c.RouteViolationsSince(seq))
	}
	// 动效偏好切换（整树重建，非整屏）。
	c.SetReduceMotion(true)
	step("reduce-motion")
	if got := c.RouteViolationSeq(); got != seq {
		t.Fatalf("reduce-motion 不应违规: %+v", c.RouteViolationsSince(seq))
	}
	c.SetReduceMotion(false)
	step("reduce-motion-reset")
	// 平台显式整屏重绘（RequestFullRepaint）。
	c.RequestFullRepaint()
	step("full-repaint")
	if got := c.RouteViolationSeq(); got != seq {
		t.Fatalf("RequestFullRepaint 不应违规: %+v", c.RouteViolationsSince(seq))
	}
	if snap := c.RouteSnapshot(); snap.HasViolation {
		t.Fatalf("全局语义快照不应有违规: %+v", snap)
	}
}

func TestRouteUnallowedFullInvalidateRecorded(t *testing.T) {
	c, _ := newRouteTestContainer(t)
	if c.host == nil || c.host.Root() == nil {
		t.Skip("headless 无宿主根画布")
	}
	c.host.Root().MarkStructureDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	vs := c.RouteViolationsSince(0)
	if len(vs) != 1 {
		t.Fatalf("违规条数=%d，期望 1: %+v", len(vs), vs)
	}
	v := vs[0]
	if v.Kind&RouteFullInvalidate == 0 || v.Kind&RouteRootRebuild != 0 {
		t.Fatalf("违规类型=%v，期望仅 full-invalidate", v.Kind)
	}
	if v.Cause != "structureDirty" {
		t.Fatalf("原因=%q，期望 structureDirty", v.Cause)
	}
	snap := c.RouteSnapshot()
	if snap.Violations != 1 || snap.FullViolations != 1 || snap.RootViolations != 0 {
		t.Fatalf("快照计数异常: %+v", snap)
	}
}

func TestRouteOverDamageRecorded(t *testing.T) {
	c, root := newRouteTestContainer(t)
	seq := c.RouteViolationSeq()
	root.child.MarkDirty()
	// 合成一次超出合法变更范围的过度失效（模拟绕过局部伤害的整屏标脏）。
	if c.comp == nil || c.host == nil {
		t.Fatal("缺少合成器/宿主")
	}
	c.comp.Invalidate(c.host.Root().LocalBounds())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	vs := c.RouteViolationsSince(seq)
	if len(vs) != 1 {
		t.Fatalf("过度伤害违规条数=%d，期望 1: %+v", len(vs), vs)
	}
	v := vs[0]
	if v.Kind != RouteOverDamage {
		t.Fatalf("违规类型=%v，期望仅 over-damage", v.Kind)
	}
	if v.Cause != "unexplained-damage" {
		t.Fatalf("原因=%q", v.Cause)
	}
	if v.SpillArea <= 0 || v.SpillRects == 0 || v.SpillRatio <= 0 {
		t.Fatalf("溢出数值异常: spill=%v rects=%d ratio=%v", v.SpillArea, v.SpillRects, v.SpillRatio)
	}
	if v.DamageRatio <= v.SpillRatio {
		t.Fatalf("总伤害比例应大于溢出比例: damage=%v spill=%v", v.DamageRatio, v.SpillRatio)
	}
	snap := c.RouteSnapshot()
	if !snap.HasViolation || snap.OverViolations != 1 || snap.Violations != 1 ||
		snap.FullViolations != 0 || snap.RootViolations != 0 {
		t.Fatalf("快照计数异常: %+v", snap)
	}
}

func TestRouteDamageSpillArea(t *testing.T) {
	r := func(x, y, w, h float32) geom.Rect { return geom.RectXYWH(x, y, w, h) }
	area, rects := routeDamageSpillArea(
		[]geom.Rect{r(0, 0, 100, 100)},
		[]geom.Rect{r(0, 0, 10, 10), r(90, 90, 10, 10)},
	)
	if area != 9800 || rects != 1 {
		t.Fatalf("角覆盖溢出=%v/%d，期望 9800/1", area, rects)
	}
	area, rects = routeDamageSpillArea(
		[]geom.Rect{r(0, 0, 60, 100), r(40, 0, 60, 100)},
		[]geom.Rect{r(0, 0, 100, 100)},
	)
	if area != 0 || rects != 0 {
		t.Fatalf("完整覆盖溢出=%v/%d，期望 0/0", area, rects)
	}
	area, rects = routeDamageSpillArea(
		[]geom.Rect{r(0, 0, 20, 10), r(50, 50, 20, 20)},
		[]geom.Rect{r(0, 0, 30, 20)},
	)
	if area != 400 || rects != 1 {
		t.Fatalf("部分覆盖溢出=%v/%d，期望 400/1", area, rects)
	}
}

func TestRouteAuditFocusIsolation(t *testing.T) {
	c, _ := newRouteTestContainer(t)
	fm := c.Focus()
	if fm == nil {
		t.Fatal("缺少焦点管理器")
	}
	fn := input.NewFocusNode(true)
	if !fm.Focus(fn) {
		t.Fatal("聚焦失败")
	}
	c.SetIgnorePlatformInput(true)
	c.BlurFocus()
	if fm.Current() != fn {
		t.Fatal("审计输入隔离时窗口失活不应清焦点")
	}
	c.SetIgnorePlatformInput(false)
	c.BlurFocus()
	if fm.Current() != nil {
		t.Fatal("非审计模式窗口失活应清焦点")
	}
}
