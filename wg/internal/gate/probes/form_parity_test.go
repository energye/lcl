//go:build gateprobe

package probes

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type formBatchPage struct {
	ui.Base
	btn    *widgets.Button
	forms  []*widgets.Form
	builds int
}

func (p *formBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 12)
	col.SetWidth(1000)
	if p.btn != nil {
		col.Add(ctx.Build(p.btn))
	}
	for _, f := range p.forms {
		col.Add(ctx.Build(f))
	}
	return col
}

// TestProbeFormParity100 是 §6A Form 探针：25 个表单 × 4 项 = 100 FormItem
// 实例，覆盖 mount+首帧、稳态帧、校验错误整页失效重绘、值变更校验路径与
// 鼠标点击提交链路计时。
func TestProbeFormParity100(t *testing.T) {
	const vw, vh = 1200, 900
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	forms := make([]*widgets.Form, 0, 25)
	var inputs []*widgets.Input
	for i := 0; i < 25; i++ {
		f := widgets.NewForm()
		f.LabelCol = widgets.FormColSpan(6)
		f.WrapperCol = widgets.FormColSpan(18)
		for j := 0; j < 4; j++ {
			in := &widgets.Input{Placeholder: "请输入"}
			inputs = append(inputs, in)
			f.Items = append(f.Items, widgets.FormItem{
				Name:  fmt.Sprintf("f%d", j),
				Label: fmt.Sprintf("字段%d", j),
				Rules: []widgets.FormRule{{Required: true, Min: 2}},
				Child: in,
			})
		}
		forms = append(forms, f)
	}
	btn := widgets.NewButton("提交")
	btn.OnClick = func() { forms[0].Submit() }
	page := &formBatchPage{btn: btn, forms: forms}

	begin := time.Now()
	c.MountWidget(page)
	mountDur := time.Since(begin)
	tFrame := time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	frameDur := time.Since(tFrame)
	clk.Advance()
	if mountDur > 50*time.Millisecond {
		t.Fatalf("100 FormItem mount=%v，阈值 50ms", mountDur)
	}
	if frameDur > 50*time.Millisecond {
		t.Fatalf("100 FormItem 首帧=%v，阈值 50ms", frameDur)
	}
	for i := 0; i < 3; i++ { // 字形/布局缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		steady = append(steady, st.FrameDuration)
	}

	// 功能点：全部表单校验失败后的错误态失效重绘（100 项错误文案 + 红边）。
	var invalBest time.Duration
	var invalAll []time.Duration
	for i := 0; i < 3; i++ {
		for _, f := range forms {
			f.ResetFields()
		}
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		for _, f := range forms {
			f.ValidateFields()
		}
		beginI := time.Now()
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginI)
		invalAll = append(invalAll, d)
		if invalBest == 0 || d < invalBest {
			invalBest = d
		}
	}
	if invalBest > 30*time.Millisecond {
		t.Fatalf("100 项校验错误失效重绘 best=%v（%v），阈值 30ms", invalBest, invalAll)
	}

	// 功能点：单字段值变更 → 校验 → 局部重绘。
	for _, in := range inputs {
		in.Editor().SetValue(input.EditingValue{Text: "abc"})
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	var editBest time.Duration
	var editAll []time.Duration
	for i := 0; i < 5; i++ {
		txt := "ab" + fmt.Sprint(i%2)
		beginE := time.Now()
		inputs[0].Editor().SetValue(input.EditingValue{Text: txt})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginE)
		editAll = append(editAll, d)
		if editBest == 0 || d < editBest {
			editBest = d
		}
	}
	if editBest > 30*time.Millisecond {
		t.Fatalf("字段变更校验重绘 best=%v（%v），阈值 30ms", editBest, editAll)
	}

	// 鼠标操作链路：真实指针点击提交按钮 → Submit 校验 → 落帧。
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	bn := btn.Node()
	if bn == nil {
		t.Fatal("提交按钮节点缺失")
	}
	pt := bn.BoundsInRoot().Center()
	var clickBest time.Duration
	var clickAll []time.Duration
	for i := 0; i < 5; i++ {
		now := time.Now()
		beginC := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
			Pos: pt, PosRoot: pt, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Buttons: input.ButtonLeft, Pos: pt, PosRoot: pt, Time: now.Add(time.Millisecond)})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Pos: pt, PosRoot: pt, Time: now.Add(2 * time.Millisecond)})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		d := time.Since(beginC)
		clickAll = append(clickAll, d)
		if clickBest == 0 || d < clickBest {
			clickBest = d
		}
	}
	if clickBest > 30*time.Millisecond {
		t.Fatalf("点击提交链路 best=%v（%v），阈值 30ms", clickBest, clickAll)
	}

	p95Steady := frame.Percentile(steady, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 FormItem 稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	t.Logf("form100@%dx%d: mount=%v frame=%v steadyP95=%v invalBest=%v invalAll=%v editBest=%v editAll=%v clickBest=%v clickAll=%v rebuilds=%d",
		vw, vh, mountDur, frameDur, p95Steady, invalBest, invalAll, editBest, editAll, clickBest, clickAll, page.builds)
}
