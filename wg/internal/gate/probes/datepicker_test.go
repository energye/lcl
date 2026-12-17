//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type dpCap struct {
	ui.Base
	child ui.Widget
	ctx   *ui.BuildContext
}

func (c *dpCap) Build(ctx *ui.BuildContext) *scene.Node { c.ctx = ctx; return c.child.Build(ctx) }

// dpOpenBest 预热一次后 best-of-6 测「开面板 + 首帧」耗时。
//
// N=6：门禁并行负载下曾出现 35.9ms 的单一离群（阈值 30ms 不动；
// 时间型探针连撞→扩 best-of-N 的既有纪律）。
func dpOpenBest(t *testing.T, c *wg.Container, d *widgets.DatePicker, cap *dpCap) (time.Duration, *scene.Node) {
	t.Helper()
	open := func() time.Duration {
		began := time.Now()
		d.Show(cap.ctx)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		return time.Since(began)
	}
	open()
	d.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	best := time.Duration(1<<62 - 1)
	for i := 0; i < 6; i++ {
		if el := open(); el < best {
			best = el
		}
		d.Close()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	// 再开一次拿结构（最后一次 Close 后重新打开）。
	d.Show(cap.ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	entries := cap.ctx.Overlay.Entries()
	if len(entries) != 1 {
		t.Fatalf("overlay=%d，want 1", len(entries))
	}
	return best, entries[0].Content()
}

// TestProbeDatePickerShowTime 覆盖 §6A：ShowTime 面板打开首帧耗时 +
// 时间列滚动视口不撑高面板（antd 对齐后 datetime 面板 457×352）。
func TestProbeDatePickerShowTime(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1200, 800)
	d := widgets.NewDatePicker()
	d.Value = time.Date(2026, 11, 18, 9, 30, 0, 0, time.Local)
	d.ShowTime = true
	cap := &dpCap{child: d}
	c.MountWidget(cap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	best, content := dpOpenBest(t, c, d, cap)
	if best > 30*time.Millisecond {
		t.Fatalf("ShowTime 面板首帧=%v，阈值 30ms", best)
	}
	size := content.Size()
	if size.W < 456 || size.W > 458 {
		t.Fatalf("ShowTime 面板宽=%v，want 457", size.W)
	}
	if size.H < 350 || size.H > 380 {
		t.Fatalf("ShowTime 面板高=%v，want ≈352（时间列滚动裁剪）", size.H)
	}
}

// TestProbeDatePickerRangeShowTime 区间+时间联动：单 datetime 面板 +
// 高度受控 + 首帧达标。
func TestProbeDatePickerRangeShowTime(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1200, 800)
	d := widgets.NewDatePicker()
	d.Range = true
	d.ShowTime = true
	d.Value = time.Date(2026, 11, 10, 8, 15, 0, 0, time.Local)
	d.Value2 = time.Date(2026, 11, 20, 18, 45, 0, 0, time.Local)
	cap := &dpCap{child: d}
	c.MountWidget(cap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	best, content := dpOpenBest(t, c, d, cap)
	if best > 30*time.Millisecond {
		t.Fatalf("区间时间面板首帧=%v，阈值 30ms", best)
	}
	size := content.Size()
	if size.W < 456 || size.W > 458 {
		t.Fatalf("区间时间面板宽=%v，want 457（单活动端）", size.W)
	}
	if size.H < 350 || size.H > 380 {
		t.Fatalf("区间时间面板高=%v，want ≈352", size.H)
	}
}
