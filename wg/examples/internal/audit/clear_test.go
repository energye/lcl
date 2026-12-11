package audit

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// clearTallPage 把目标控件放在长页中部，使节点中心初始落在视口外。
type clearTallPage struct {
	ui.Base
	child ui.Widget
}

func (p *clearTallPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(800, 300))
	col.Add(p.child.Build(ctx))
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(800, 400))
	return col
}

// TestClearTargetTallTarget 是 audit clear 的机制回归（A/B）：
//   - 目标中心在视口外时，旧路径按 bounds 中心注入不会聚焦（键序列会
//     静默丢给旧焦点——门禁 flake 的失败类）；
//   - clearTarget 通过 clickPointIntoView 滚动 + 焦点自校验聚焦目标；
//   - 随后 Ctrl+A/Delete 真正清空文本。
func TestClearTargetTallTarget(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(800, 600)

	changed := make(chan string, 4)
	ta := &widgets.TextArea{
		Width: 600, Height: 900, Value: "hello",
		OnChanged: func(s string) { changed <- s },
	}
	sc := &widgets.Scroll{
		Axis: scene.Vertical, Width: 800, Height: 600,
		Child: &clearTallPage{child: ta},
	}
	c.MountWidget(sc)
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}

	r := &specRunner{c: c, rep: &Report{Findings: []Finding{}}, covered: map[string]bool{}}
	target := SpecTarget{Label: "textarea"}
	n, ok := r.locate(target)
	if !ok {
		t.Fatal("未找到 textarea 目标")
	}
	b := n.BoundsInRoot()
	if b.Center().Y <= 600 {
		t.Fatalf("目标中心 y=%.0f 未在视口外，用例构造失效", b.Center().Y)
	}

	// 旧路径 A/B：按 bounds 中心直接注入（视口外），不得聚焦。
	p := clickPoint(b, nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	settleFrames(r.c, 300*time.Millisecond)
	time.Sleep(120 * time.Millisecond)
	if r.focusWithin(target) {
		t.Fatal("旧路径（视口外中心点击）不应聚焦目标；A/B 前提失效")
	}

	// 新路径：滚动 + 焦点自校验。
	if !r.clearTarget(target) {
		t.Fatal("clearTarget 未聚焦目标（应滚动到可注入点并校验焦点）")
	}
	if !r.focusWithin(target) {
		t.Fatal("clearTarget 返回 true 但焦点不在目标子树")
	}

	// 键序列必须真正清空文本（OnChanged 收到空串）。
	r.sendClearKeys()
	select {
	case s := <-changed:
		if s != "" {
			t.Fatalf("clear 后 OnChanged=%q，want 空串", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("clear 键序列未生效（OnChanged 未触发）")
	}
}
