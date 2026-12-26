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

type fmCap struct {
	child ui.Widget
	ctx   *ui.BuildContext
}

func (c *fmCap) Build(ctx *ui.BuildContext) *scene.Node { c.ctx = ctx; return c.child.Build(ctx) }

// TestProbeFormLayout 三形态 100 表单项批量 mount 耗时。
func TestProbeFormLayout(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1000, 900)
	col := scene.Flex(scene.Vertical, 6)
	cap := &fmCap{child: skelWidget(func(ctx *ui.BuildContext) *scene.Node {
		for i := 0; i < 33; i++ {
			v := widgets.FormItem{Label: "垂直", Child: widgets.NewInput(""), Layout: widgets.FormItemLayoutVertical}
			col.Add(v.Build(ctx))
			h := widgets.FormItem{Label: "水平", Child: widgets.NewInput(""), LabelCol: widgets.FormColSpan(6), WrapperCol: widgets.FormColSpan(18)}
			col.Add(h.Build(ctx))
			fb := widgets.FormItem{Label: "反馈", Child: widgets.NewInput(""), ValidateStatus: widgets.FormValidateSuccess, HasFeedback: true}
			col.Add(fb.Build(ctx))
		}
		return col
	})}
	began := time.Now()
	c.MountWidget(cap)
	mountDur := time.Since(began)
	tFrame := time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	frameDur := time.Since(tFrame)
	// mount 与首帧分开计时（§6A 规范两项）：MountWidget 只做 widget 构建，
	// 首帧才含布局+光栅+GDI 文字。合并计时会让首帧光栅拖累 mount 判定。
	// 阈值给 80ms：99 项含首次字体度量冷启动（与机器状态相关，实测 30~80ms
	// 波动），P1 前合并计时 94~115ms 仍会被抓出——保留回归检测力。
	if mountDur > 80*time.Millisecond {
		t.Fatalf("99 表单项 mount=%v，阈值 80ms", mountDur)
	}
	if frameDur > 100*time.Millisecond {
		t.Fatalf("99 表单项首帧=%v，阈值 100ms", frameDur)
	}
}
