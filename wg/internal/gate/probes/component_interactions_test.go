//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
	"github.com/energye/lcl/wg/widgets/chart"
)

// TestProbeComponentInteractions 覆盖 §6A：本轮修复交互/弹层/动画的组件
// （ColorPicker/Tabs/TreeSelect/图表）的 mount/首帧与批量构建计时。
func TestProbeComponentInteractions(t *testing.T) {
	ctx := &ui.BuildContext{}
	mk := func() []ui.Widget {
		return []ui.Widget{
			widgets.NewColorPicker(),
			widgets.NewTabs(
				widgets.Tab{Key: "a", Label: "页一", Content: widgets.Label{Text: "A"}},
				widgets.Tab{Key: "b", Label: "页二", Content: widgets.Label{Text: "B"}},
			),
			widgets.NewTreeSelect([]widgets.TreeNode{
				{Key: "r", Label: "根", Children: []widgets.TreeNode{{Key: "c", Label: "叶"}}},
			}),
			&chart.BarChart{Groups: [][]float64{{1, 2}, {3, 4}, {5, 6}}, Width: 300, Height: 160},
			&chart.PieChart{Values: []float64{3, 5, 2}, Labels: []string{"a", "b", "c"}, Width: 260, Height: 200},
			widgets.NewDropdown(widgets.NewButton("更多"),
				&widgets.MenuItem{Key: "a", Label: "操作一"},
				&widgets.MenuItem{Key: "b", Label: "操作二"},
			),
			func() ui.Widget {
				c := widgets.NewCascader()
				c.Options = []*widgets.CascaderOption{
					{Value: "zj", Label: "浙江", Children: []*widgets.CascaderOption{{Value: "hz", Label: "杭州"}}},
					{Value: "js", Label: "江苏", Children: []*widgets.CascaderOption{{Value: "nj", Label: "南京"}}},
				}
				c.ShowSearch = true
				return c
			}(),
		}
	}
	// 预热（字体/缓存冷启动不计）。
	for _, w := range mk() {
		w.Build(ctx)
	}

	// 首帧：headless 挂载一组，整体出帧 ≤50ms。
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1000, 700)
	col := scene.Flex(scene.Vertical, 8)
	for _, w := range mk() {
		col.Add(w.Build(ctx))
	}
	c.MountWidget(probeNode{col})
	began := time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 50*time.Millisecond {
		t.Fatalf("组件首帧=%v，阈值 50ms", d)
	}

	// 批量：100 个图表实例 mount ≤50ms。
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(1200, 900)
	grid := scene.Flex(scene.Vertical, 4)
	for i := 0; i < 100; i++ {
		grid.Add((&chart.BarChart{Groups: [][]float64{{1}, {2}, {3}}, Width: 120, Height: 60}).Build(ctx))
	}
	c2.MountWidget(probeNode{grid})
	began = time.Now()
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 50*time.Millisecond {
		t.Fatalf("100 图表实例 mount=%v，阈值 50ms", d)
	}
}
