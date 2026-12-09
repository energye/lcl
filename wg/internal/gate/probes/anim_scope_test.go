//go:build gateprobe

package probes

import (
	"testing"

	"github.com/energye/lcl/wg"
	framepkg "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// TestProbeAnimScopeSweep 验证全部稳态动画组件走 Ticker 节点级通道：
// 动画帧伤害 ≤视觉包围盒 1.5×；动画体被滚动视口裁剪时零呈现。
// 覆盖 Skeleton.Animated（含元素变体）、Spin、Icon{Spin}（Button loading
// 由 TestProbeButtonLoadingAnim 单独覆盖）。
func TestProbeAnimScopeSweep(t *testing.T) {
	type animCase struct {
		name  string
		label string
		build func(ctx *ui.BuildContext) *scene.Node
	}
	cases := []animCase{
		{"skeleton-animated", "skeleton", func(ctx *ui.BuildContext) *scene.Node {
			return widgets.Skeleton{Width: 240, Height: 12, Rows: 3, Animated: true}.Build(ctx)
		}},
		{"skeleton-button", "skeleton-button", func(ctx *ui.BuildContext) *scene.Node {
			return widgets.SkeletonButton{Shape: widgets.SkelShapeRound, Animated: true}.Build(ctx)
		}},
		{"spin", "spin", func(ctx *ui.BuildContext) *scene.Node {
			return widgets.Spin{Size: 28, Spin: true}.Build(ctx)
		}},
		{"icon-spin", "icon", func(ctx *ui.BuildContext) *scene.Node {
			return (&widgets.Icon{Name: "loading", Size: 20, Spin: true}).Build(ctx)
		}},
	}
	for _, ac := range cases {
		ac := ac
		t.Run(ac.name, func(t *testing.T) {
			c := wg.NewHeadless(wg.DefaultOptions())
			defer c.Close()
			c.Resize(400, 260)
			clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
			c.SetClock(clk)
			c.MountWidget(pageOf(func(ctx *ui.BuildContext) *scene.Node {
				root := scene.Box(scene.BoxSpec{}, ac.build(ctx))
				root.SetPadding(geom.InLTRB(20, 20, 20, 20))
				return root
			}))
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			clk.Advance()
			var body *scene.Node
			c.Walk(func(n *scene.Node) bool {
				if body == nil && n.HitSpec().Label == ac.label {
					body = n
				}
				return body == nil
			})
			if body == nil {
				t.Fatalf("未找到动画体锚 %q", ac.label)
			}
			bw, bh := body.Size().W, body.Size().H
			var maxArea float32
			for i := 0; i < 8; i++ {
				st, err := c.FrameOnce()
				if err != nil {
					t.Fatal(err)
				}
				clk.Advance()
				if !st.Presented {
					t.Fatalf("动画帧 %d 未呈现（期望节点级重画）", i)
				}
				if st.DamageArea > maxArea {
					maxArea = st.DamageArea
				}
			}
			if maxArea > bw*bh*1.5 {
				t.Fatalf("%s 动画帧伤害 %.0f > 1.5×包围盒(%.0f×%.0f)", ac.name, maxArea, bw, bh)
			}
			t.Logf("%s: bbox=%.0f×%.0f maxDamage=%.0f", ac.name, bw, bh, maxArea)
		})
	}

	// 滚出视口：动画体放在 120 高视口下方 → 零呈现。
	t.Run("offscreen", func(t *testing.T) {
		c := wg.NewHeadless(wg.DefaultOptions())
		defer c.Close()
		c.Resize(420, 260)
		clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
		c.SetClock(clk)
		c.MountWidget(&offscreenAnimPage{})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		presented := 0
		for i := 0; i < 10; i++ {
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			clk.Advance()
			if st.Presented {
				presented++
			}
		}
		if presented != 0 {
			t.Fatalf("动画体滚出视口后仍有 %d 帧呈现（应零伤害）", presented)
		}
	})
}

type pageOf func(*ui.BuildContext) *scene.Node

func (p pageOf) Build(ctx *ui.BuildContext) *scene.Node { return p(ctx) }

type offscreenAnimPage struct{ ui.Base }

func (p *offscreenAnimPage) Build(ctx *ui.BuildContext) *scene.Node {
	spacer := scene.Box(scene.BoxSpec{}).SetHeight(300)
	col := scene.Flex(scene.Vertical, 12)
	col.Add(spacer)
	col.Add(widgets.Spin{Size: 28, Spin: true}.Build(ctx))
	col.Add(widgets.Skeleton{Width: 200, Rows: 2, Animated: true}.Build(ctx))
	col.Add((&widgets.Icon{Name: "loading", Size: 20, Spin: true}).Build(ctx))
	scr := &widgets.Scroll{Axis: scene.Vertical, Width: 380, Height: 120}
	scr.Child = nodeWidget{n: col}
	root := scene.Box(scene.BoxSpec{}, scr.Build(ctx))
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}
