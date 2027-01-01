//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// cpBatchPage 是 100 个 ColorPicker 的批量页（混合：色块/文本/尺寸/
// 清除/预设）。嵌 ui.Base：深层 ColorPicker 的 MarkDirty 经
// InvalidateRoot 置根脏。
type cpBatchPage struct {
	ui.Base
	ctx   *ui.BuildContext
	items []ui.Widget
}

func (p *cpBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	col := scene.Flex(scene.Vertical, 4)
	for _, w := range p.items {
		// 槽位承载：单实例提交/悬停只重建自身 Slot 与面板 Slot，
		// 不连带重建整页 100 实例（批量探针测组件交互成本，而非
		// 无关的根槽重排；与 image/其它组件 §6A 探针同口径）。
		col.Add(ctx.Build(w))
	}
	return col
}

// cpProbeFind 在树中按标签找第 index 个节点。
func cpProbeFind(c *wg.Container, label string, index int) *scene.Node {
	var hits []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			hits = append(hits, n)
		}
		return true
	})
	if len(hits) <= index {
		return nil
	}
	return hits[index]
}

// TestProbeColorPickerPerf100 是 §6A ColorPicker 探针：100 实例 mount/
// 首帧、开面板、SV 取色提交刷新、预设组折叠。
func TestProbeColorPickerPerf100(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1200, 900)

	closed := false
	items := make([]ui.Widget, 0, 100)
	var heavy *widgets.ColorPicker
	presetColors := []string{
		"#F5222D", "#FA541C", "#FA8C16", "#FAAD14", "#FADB14",
		"#A0D911", "#52C41A", "#13C2C2", "#1677FF", "#2F54EB",
		"#722ED1", "#EB2F96", "#8C8C8C", "#595959", "#262626",
		"#FFFFFF", "#D9D9D9", "#434343", "#000000",
	}
	for i := 0; i < 100; i++ {
		cp := widgets.NewColorPicker()
		switch i % 10 {
		case 0:
			cp.ShowText = true
			cp.Size = widgets.ColorPickerSizeSmall
		case 1:
			cp.ShowText = true
			cp.Size = widgets.ColorPickerSizeLarge
		case 2:
			cp.AllowClear = true
		case 3:
			cp.ShowText = true
			cp.Presets = []widgets.ColorPreset{
				{Label: "常用", Colors: presetColors},
				{Label: "推荐", DefaultOpen: &closed, Colors: presetColors[:6]},
			}
			heavy = cp
		case 4:
			cp.Disabled = true
			cp.ShowText = true
		}
		items = append(items, cp)
	}
	page := &cpBatchPage{items: items}

	// mount 与首帧分开计时（§6A：批量项含首帧光栅，不合并）。
	began := time.Now()
	c.MountWidget(page)
	mount := time.Since(began)
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	first := time.Since(began)
	if mount > 80*time.Millisecond {
		t.Fatalf("100 实例 mount=%v，阈值 80ms", mount)
	}
	if first > 100*time.Millisecond {
		t.Fatalf("100 实例首帧=%v，阈值 100ms", first)
	}

	// 预热（字体/掩版缓存）。
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}

	// 开面板（重形态：showText + 双预设组）：best-of-3 取最小。
	openBest := time.Duration(1<<62 - 1)
	for i := 0; i < 3; i++ {
		if heavy.IsOpen() {
			heavy.Close()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		began = time.Now()
		heavy.Show(page.ctx)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(began); d < openBest {
			openBest = d
		}
		time.Sleep(20 * time.Millisecond)
	}
	if openBest > 30*time.Millisecond {
		t.Fatalf("开面板=%v，阈值 30ms", openBest)
	}

	// SV 点选取色：提交 + 面板刷新（面板保持）best-of-3。
	commitBest := time.Duration(1<<62 - 1)
	for i := 0; i < 3; i++ {
		sv := cpProbeFind(c, "color-sv", 0)
		if sv == nil {
			t.Fatal("面板应存在 color-sv")
		}
		b := sv.BoundsInRoot()
		p := geom.Pt(b.Min.X+b.W()*(0.3+0.2*float32(i)), b.Min.Y+b.H()*0.5)
		now := time.Now()
		began = time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(8 * time.Millisecond)})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(began); d < commitBest {
			commitBest = d
		}
		time.Sleep(20 * time.Millisecond)
	}
	if commitBest > 20*time.Millisecond {
		t.Fatalf("SV 取色提交帧=%v，阈值 20ms", commitBest)
	}

	// 预设组折叠：头点击 + 重建 best-of-3。
	groupBest := time.Duration(1<<62 - 1)
	for i := 0; i < 3; i++ {
		hdr := cpProbeFind(c, "color-preset-group", 1)
		if hdr == nil {
			t.Fatal("面板应存在预设分组")
		}
		b := hdr.BoundsInRoot()
		p := b.Center()
		now := time.Now()
		began = time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(8 * time.Millisecond)})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(began); d < groupBest {
			groupBest = d
		}
		time.Sleep(20 * time.Millisecond)
	}
	if groupBest > 20*time.Millisecond {
		t.Fatalf("预设组折叠帧=%v，阈值 20ms", groupBest)
	}

	t.Logf("colorpicker-perf-100 mount=%v first=%v open=%v commit=%v group=%v",
		mount, first, openBest, commitBest, groupBest)
}
