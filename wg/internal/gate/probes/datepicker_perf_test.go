//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// dpPerfPage 是 100 个 DatePicker 的批量页（单/范围/时间/禁用/单元格混合）。
type dpPerfPage struct {
	ui.Base
	ctx   *ui.BuildContext
	items []ui.Widget
}

func (p *dpPerfPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	col := scene.Flex(scene.Vertical, 4)
	for _, w := range p.items {
		col.Add(w.Build(ctx))
	}
	return col
}

// dpPerfFind 按标签找第 index 个节点（诊断/点击用）。
func dpPerfFind(c *wg.Container, label string, index int) *scene.Node {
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

// dpPerfClick 在节点中心注入一次真实点击序列。
func dpPerfClick(c *wg.Container, n *scene.Node) {
	p := n.BoundsInRoot().Center()
	t := time.Now()
	for _, k := range []input.PointerKind{input.PointerEnter, input.PointerHover, input.PointerDown, input.PointerUp} {
		c.PushEvent(&input.PointerEvent{Kind: k, Pointer: input.MousePointer, Device: input.DeviceMouse,
			Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: t})
	}
}

// dpPerfHover 向节点中心注入悬停（Enter+Hover）。
func dpPerfHover(c *wg.Container, n *scene.Node) {
	p := n.BoundsInRoot().Center()
	t := time.Now()
	for _, k := range []input.PointerKind{input.PointerEnter, input.PointerHover} {
		c.PushEvent(&input.PointerEvent{Kind: k, Pointer: input.MousePointer, Device: input.DeviceMouse,
			Pos: p, PosRoot: p, Time: t})
	}
}

// TestProbeDatePickerPerf100 是 §6A DatePicker 探针：100 实例 mount/
// 首帧、重度 ShowTime 面板开启、月面板切换、范围双月开启、时间列选择帧。
func TestProbeDatePickerPerf100(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1200, 900)

	now := func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	items := make([]ui.Widget, 0, 100)
	var heavy, month, dual *widgets.DatePicker
	for i := 0; i < 100; i++ {
		d := widgets.NewDatePicker()
		d.Now = now
		switch i % 10 {
		case 0, 1, 2:
			d.Value = time.Date(2026, 11, 5+i, 0, 0, 0, 0, time.Local)
		case 3:
			d.Range = true
			d.Value2 = time.Time{}
			d.Value = time.Time{}
		case 4:
			d.Range = true
			d.Value = time.Date(2026, 11, 5, 0, 0, 0, 0, time.Local)
			d.Value2 = time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
			dual = d
		case 5:
			d.ShowTime = true
			d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
			heavy = d
		case 6:
			d.Disabled = true
		case 7:
			d.DateCellRender = func(date time.Time) ui.Widget {
				if date.Day() == 15 {
					return &widgets.Badge{Text: "事件"}
				}
				return nil
			}
		case 8:
			d.Size = widgets.DatePickerSizeSmall
		case 9:
			d.Size = widgets.DatePickerSizeLarge
		}
		items = append(items, d)
		if month == nil {
			month = d
		}
	}
	page := &dpPerfPage{items: items}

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
	if first > 120*time.Millisecond {
		t.Fatalf("100 实例首帧=%v，阈值 120ms", first)
	}
	t.Logf("100 实例 mount=%v 首帧=%v", mount, first)
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}

	measureOpen := func(d *widgets.DatePicker) time.Duration {
		t.Helper()
		if d.IsOpen() {
			d.Close()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		d.Show(page.ctx)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		d.Close()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		best := time.Duration(1<<62 - 1)
		for i := 0; i < 3; i++ {
			began := time.Now()
			d.Show(page.ctx)
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			if el := time.Since(began); el < best {
				best = el
			}
			d.Close()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		return best
	}

	// 重度：ShowTime 单实例（457 宽、三列 144 格）。
	openHeavy := measureOpen(heavy)
	if openHeavy > 30*time.Millisecond {
		t.Fatalf("ShowTime 面板首帧=%v，阈值 30ms", openHeavy)
	}
	t.Logf("ShowTime 面板首帧=%v", openHeavy)
	heavy.Show(page.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if entries := page.ctx.Overlay.Entries(); len(entries) != 1 || entries[0].Content().Size().W < 456 {
		t.Fatalf("ShowTime 面板结构异常（overlay=%d）", len(entries))
	}
	// 时间列选择帧（选小时 10/11/12，best-of-3 抗调度抖动）。
	selBest := time.Duration(1<<62 - 1)
	for i := 0; i < 3; i++ {
		hour := dpPerfFind(c, "date-time-hour", 10+i)
		if hour == nil {
			heavy.Close()
			t.Fatalf("未找到小时格 %d", 10+i)
		}
		began = time.Now()
		dpPerfClick(c, hour)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if el := time.Since(began); el < selBest {
			selBest = el
		}
	}
	sel := selBest
	if sel > 20*time.Millisecond {
		t.Fatalf("时间列选择提交帧=%v，阈值 20ms", sel)
	}
	t.Logf("时间列选择提交帧=%v（best-of-3）", sel)
	heavy.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	// 范围双月开启（576 宽、84 格）。
	if openDual := measureOpen(dual); openDual > 30*time.Millisecond {
		t.Fatalf("范围双月面板首帧=%v，阈值 30ms", openDual)
	} else {
		t.Logf("范围双月面板首帧=%v", openDual)
	}
	// 范围悬停预览帧（锚=另一端，增量重画；best-of-5）。
	dual.Show(page.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	hoverBest := time.Duration(1<<62 - 1)
	for i := 0; i < 5; i++ {
		cell := dpPerfFind(c, "date-cell", 16+i)
		if cell == nil {
			dual.Close()
			t.Fatalf("缺少悬停日期格 %d", 16+i)
		}
		began = time.Now()
		dpPerfHover(c, cell)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if el := time.Since(began); el < hoverBest {
			hoverBest = el
		}
	}
	if hoverBest > 20*time.Millisecond {
		dual.Close()
		t.Fatalf("范围悬停预览帧=%v，阈值 20ms", hoverBest)
	}
	t.Logf("范围悬停预览帧=%v（best-of-5）", hoverBest)
	dual.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 月面板切换（单实例：打开后点月视图）。
	month.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	month.Show(page.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	btn := dpPerfFind(c, "date-panel-month-btn", 0)
	if btn == nil {
		month.Close()
		t.Fatal("未找到月视图按钮")
	}
	// 预热一次切换。
	dpPerfClick(c, btn)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if dpPerfFind(c, "date-month-cell", 0) == nil {
		month.Close()
		t.Fatal("月面板未出现")
	}
	month.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	best := time.Duration(1<<62 - 1)
	for i := 0; i < 5; i++ {
		month.Show(page.ctx)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		b := dpPerfFind(c, "date-panel-month-btn", 0)
		if b == nil {
			month.Close()
			t.Fatal("月视图按钮缺失")
		}
		began = time.Now()
		dpPerfClick(c, b)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if el := time.Since(began); el < best {
			best = el
		}
		month.Close()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if best > 20*time.Millisecond {
		t.Fatalf("月面板切换帧=%v，阈值 20ms", best)
	}
	t.Logf("月面板切换帧=%v", best)
}
