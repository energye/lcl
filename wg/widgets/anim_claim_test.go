package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type animSwapPage struct {
	ui.Base
	showSpin bool
	showSk   bool
}

func (p *animSwapPage) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	if p.showSpin {
		box.Add(Spin{Spin: true}.Build(ctx))
	}
	if p.showSk {
		box.Add(Skeleton{Animated: true}.Build(ctx))
	}
	return box
}

// TestAnimClaimReleasedOnRemove 动画组件被移除后必须释放 60Hz 声明
// （否则帧泵永久空转耗 CPU——Tabs/Spin 同类生命周期 bug）。
func TestAnimClaimReleasedOnRemove(t *testing.T) {
	cases := []struct {
		name string
		set  func(*animSwapPage, bool)
	}{
		{"Spin", func(p *animSwapPage, on bool) { p.showSpin = on }},
		{"Skeleton", func(p *animSwapPage, on bool) { p.showSk = on }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := wg.NewHeadless(wg.DefaultOptions())
			defer c.Close()
			c.Resize(200, 200)
			p := &animSwapPage{}
			tc.set(p, true)
			c.MountWidget(p)
			c.FrameOnce()
			if !c.Animating() {
				t.Fatalf("%s 可见时应声明动画", tc.name)
			}
			// 移除
			tc.set(p, false)
			p.MarkDirty()
			c.FrameOnce()
			c.FrameOnce()
			if c.Animating() {
				t.Fatalf("%s 移除后动画声明未释放（帧泵空转）", tc.name)
			}
		})
	}
}
