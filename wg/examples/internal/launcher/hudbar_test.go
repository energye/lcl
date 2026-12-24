package launcher

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type hudProbeChild struct {
	ui.Base
	vpH float32
}

func (p *hudProbeChild) Build(ctx *ui.BuildContext) *scene.Node {
	p.vpH = ctx.ViewportSize().H
	return scene.Box(scene.BoxSpec{}).SetSize2(100, 40)
}

func TestHudBarLayoutAndNormalState(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 320)
	child := &hudProbeChild{}
	wrap := wrapWithHud(c, child)
	c.MountWidget(wrap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if want := float32(320 - hudBarHeight); child.vpH != want {
		t.Fatalf("子内容视口高=%v，期望扣除状态条后的 %v", child.vpH, want)
	}
	app := wrap.(*hudBarApp)
	if app.status.snap.HasViolation {
		t.Fatalf("正常首帧状态条不应显示违规: %+v", app.status.snap)
	}
	if seq := c.RouteViolationSeq(); seq != 0 {
		t.Fatalf("正常首帧不应有违规: seq=%d %+v", seq, c.RouteViolationsSince(0))
	}
}

func TestHudBarReactsToViolationWithoutSelfPollution(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 320)
	wrap := wrapWithHud(c, &hudProbeChild{})
	app := wrap.(*hudBarApp)
	c.MountWidget(wrap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 触发非白名单根重建（根组件自身 MarkDirty）：应先被引擎记违规。
	app.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if seq := c.RouteViolationSeq(); seq != 1 {
		t.Fatalf("根重建违规序号=%d，期望 1: %+v", seq, c.RouteViolationsSince(0))
	}
	// 状态条经 AfterLayout 同步 + 自身 Slot 重绘（最多数帧）。
	for i := 0; i < 6 && !app.status.snap.HasViolation; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if !app.status.snap.HasViolation {
		t.Fatal("状态条未感知违规快照")
	}
	if app.status.snap.RootViolations != 1 || app.status.snap.FullViolations != 0 {
		t.Fatalf("状态条快照计数异常: %+v", app.status.snap)
	}
	// 状态条自身刷新与后续静止帧不得追加违规。
	for i := 0; i < 8; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if seq := c.RouteViolationSeq(); seq != 1 {
		t.Fatalf("状态条自身刷新污染违规记录: seq=%d %+v", seq, c.RouteViolationsSince(0))
	}
}

func TestHudCauseTextOverDamage(t *testing.T) {
	v := wg.RouteViolation{Kind: wg.RouteOverDamage, SpillRatio: 0.876}
	if got := hudCauseText(v); got != "过度伤害(溢出 88%)" {
		t.Fatalf("过度伤害文案=%q", got)
	}
}
