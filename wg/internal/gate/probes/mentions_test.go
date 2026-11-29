//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// TestProbeMentionsPanel 覆盖 §6A：Mentions 改动（panelOpen/handle 自愈、
// openPanel 重开语义）后的 Build / 弹面板 / 关-重开计时。
//
// 阈值：Build ≤16ms、弹面板 ≤16ms、关后重开 ≤16ms（自愈路径）。
func TestProbeMentionsPanel(t *testing.T) {
	root := scene.Stack().SetSize2(400, 300)
	root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))
	ov := overlay.New(overlay.Options{
		Viewport: func() geom.Rect { return geom.RectXYWH(0, 0, 400, 300) },
		Focus:    input.NewFocusManager(input.NewFocusNode(false)),
		Now:      time.Now,
	})
	ctx := &ui.BuildContext{
		Theme:   theme.Default(),
		Input:   input.NewDispatcher(root),
		Overlay: ov,
	}

	m := widgets.NewMentions([]string{"afc", "antd", "uikit", "bluetooth"})

	// Build（首次 + 预热吸收字体缓存）。
	m.Build(ctx)
	began := time.Now()
	n := m.Build(ctx)
	if n == nil {
		t.Fatal("Mentions 未构建")
	}
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("Mentions Build=%v，阈值 16ms", d)
	}
	root.Add(n)
	root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))

	// 弹面板（Show 程序化触发，等价键入 @ 后的 openPanel）。
	began = time.Now()
	m.Show(ctx)
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("Mentions 弹面板=%v，阈值 16ms", d)
	}
	if ov.Count() != 1 || !m.IsOpen() {
		t.Fatalf("弹面板后 overlay=%d open=%v", ov.Count(), m.IsOpen())
	}

	// 关闭：走浮层宿主关闭（OnClose 复位 handle/panelOpen——真实路径）。
	ov.CloseAll(theme.BandPopup)
	if ov.Count() != 0 || m.IsOpen() {
		t.Fatalf("关闭后 overlay=%d open=%v", ov.Count(), m.IsOpen())
	}

	// 自愈重开：handle 归零后再次 Show 必须能重开（本轮修复的路径）。
	began = time.Now()
	m.Show(ctx)
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("Mentions 重开=%v，阈值 16ms", d)
	}
	if ov.Count() != 1 || !m.IsOpen() {
		t.Fatalf("重开后 overlay=%d open=%v", ov.Count(), m.IsOpen())
	}
}
