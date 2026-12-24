package audit

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type routeAuditRoot struct {
	ui.Base
}

func (w *routeAuditRoot) Build(ctx *ui.BuildContext) *scene.Node {
	return scene.Box(scene.BoxSpec{}).SetSize2(80, 40)
}

func TestReportRouteFailsOnViolation(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(240, 160)
	root := &routeAuditRoot{}
	c.MountWidget(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	rep := &Report{Findings: []Finding{}}
	r := &specRunner{c: c, rep: rep, covered: map[string]bool{}}
	cursor := c.RouteViolationSeq()
	r.reportRoute("用例A", "准备", &cursor)
	if len(rep.Findings) != 0 || rep.SpecFailed != 0 {
		t.Fatalf("无违规不应产生失败: %+v", rep.Findings)
	}
	// 合成一次非白名单根重建（根组件自身 MarkDirty）。
	root.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	r.reportRoute("用例A", "操作1(click)", &cursor)
	if len(rep.Findings) != 1 || rep.SpecFailed != 1 || rep.Failed != 1 {
		t.Fatalf("违规应产生一条失败 finding: findings=%+v specFailed=%d failed=%d",
			rep.Findings, rep.SpecFailed, rep.Failed)
	}
	fd := rep.Findings[0]
	if fd.OK || fd.Check != "局部路径" || fd.Element != "用例A" {
		t.Fatalf("finding 字段异常: %+v", fd)
	}
	for _, want := range []string{"step=操作1(click)", "根重建 1", "cause=root-widget", "routeAuditRoot"} {
		if !strings.Contains(fd.Detail, want) {
			t.Fatalf("detail 缺少 %q: %s", want, fd.Detail)
		}
	}
	// 同一游标推进后不应重复报告。
	r.reportRoute("用例A", "操作1(click)", &cursor)
	if len(rep.Findings) != 1 || rep.SpecFailed != 1 {
		t.Fatalf("游标推进后不应重复报告: %+v", rep.Findings)
	}
}

func TestSpecActionLabel(t *testing.T) {
	cases := []struct {
		a    SpecAction
		want string
	}{
		{SpecAction{Click: &SpecClick{}}, "click"},
		{SpecAction{Hover: &SpecClick{}}, "hover"},
		{SpecAction{TypeText: "abc"}, "typeText"},
		{SpecAction{Key: "Enter"}, "key(Enter)"},
		{SpecAction{Wait: 300}, "wait(300ms)"},
		{SpecAction{}, "action"},
	}
	for _, c := range cases {
		if got := specActionLabel(c.a); got != c.want {
			t.Fatalf("label=%q，期望 %q", got, c.want)
		}
	}
}
