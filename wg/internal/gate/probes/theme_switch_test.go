//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// §6A：主题切换帧成本 + 已开浮层跟随（theme-switching 任务）。
//
// 场景：100 个 ColorSwatch 的页面 + 开着的 Popover（宿主重建路径）与
// DatePicker 面板（就地刷新路径）+ Modal。浅↔暗切换各 best-of-3 取
// 最小帧耗时（整树重建 + 浮层广播 + 重绘一帧），并做浮层跟随的结构断言。

type tsCapture struct {
	ui.Base
	child ui.Widget
	ctx   *ui.BuildContext
}

func (c *tsCapture) Build(ctx *ui.BuildContext) *scene.Node {
	c.ctx = ctx
	return c.child.Build(ctx)
}

// popoverContentRoot 返回内容根（槽位宿主下 Entry.Content() 是稳定槽位
// 节点，真正的内容根是子树内 label=popover 的节点）。
func popoverContentRoot(n *scene.Node) *scene.Node {
	var out *scene.Node
	if n == nil {
		return nil
	}
	n.Walk(func(x *scene.Node) bool {
		if x.HitSpec().Label == "popover" {
			out = x
			return false
		}
		return true
	})
	return out
}

func tsTextColors(n *scene.Node, out map[geom.Color]bool) {
	if sp := n.Text(); sp != nil {
		out[sp.Color] = true
	}
	for _, ch := range n.Children() {
		tsTextColors(ch, out)
	}
}

func TestProbeThemeSwitch(t *testing.T) {
	light, dark := theme.Light(), theme.Dark()

	swatches := make([]ui.Widget, 0, 100)
	for _, pc := range theme.Presets {
		for i := 0; i < 8; i++ {
			swatches = append(swatches, &widgets.ColorSwatch{Color: pc.Seed, Size: 18})
		}
	}
	swatches = append(swatches, &widgets.ColorSwatch{Color: theme.Presets[0].Seed, Size: 18, Selected: true})
	pop := &widgets.Popover{Title: "浮层标题", Content: widgets.Label{Text: "浮层内容"},
		Child: widgets.NewButton("打开浮层")}
	modal := widgets.NewModal("模态标题", widgets.Label{Text: "模态内容"})

	capture := &tsCapture{child: widgets.Column{Children: []ui.Widget{
		widgets.Row{Gap: 2, Children: swatches},
		pop,
	}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	c.Resize(1080, 1100)
	c.MountWidget(capture)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	ctx := capture.ctx
	if ctx == nil || ctx.Overlay == nil {
		t.Fatal("BuildContext/Overlay 未就绪")
	}

	// 打开 Popover（点击其触发器）与 DatePicker/Modal 两个浮层。
	clickNode := func(n *scene.Node) {
		b := n.BoundsInRoot()
		p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
		c.HandlePointer(&input.PointerEvent{
			Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse,
			Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: time.Now(),
		})
		c.HandlePointer(&input.PointerEvent{
			Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse,
			Pos: p, PosRoot: p, Time: time.Now(),
		})
	}
	var trigger *scene.Node
	var walk func(n *scene.Node)
	walk = func(n *scene.Node) {
		if trigger != nil {
			return
		}
		if n.HitSpec().Label == "button" {
			trigger = n
			return
		}
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(c.Scene())
	if trigger == nil {
		t.Fatal("Popover 触发器未枚举到")
	}
	clickNode(trigger)
	modal.Show(ctx)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	entries := ctx.Overlay.Entries()
	if len(entries) != 2 {
		t.Fatalf("浮层数 = %d，期望 2（popover+modal）", len(entries))
	}

	popIdx := -1
	for i, e := range entries {
		if e.Tag == "popover" {
			popIdx = i
		}
	}
	if popIdx < 0 {
		t.Fatalf("未找到 popover 条目: %d", len(entries))
	}
	popNode := entries[popIdx].Content()
	if popNode == nil {
		t.Fatal("popover 内容缺失")
	}
	popRoot := popoverContentRoot(popNode)
	if popRoot == nil {
		t.Fatal("popover 内容根未找到")
	}

	// best-of-3：暗切换与亮切换各取最小帧耗时。
	switchFrame := func(to *theme.Data) time.Duration {
		began := time.Now()
		c.SetTheme(to)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		return time.Since(began)
	}
	bestDark, bestLight := time.Duration(1<<62-1), time.Duration(1<<62-1)
	rebuilt0 := ctx.Overlay.StatsRebuilt()
	for i := 0; i < 3; i++ {
		if d := switchFrame(dark); d < bestDark {
			bestDark = d
		}
		if d := switchFrame(light); d < bestLight {
			bestLight = d
		}
	}
	if bestDark > 80*time.Millisecond || bestLight > 80*time.Millisecond {
		t.Fatalf("切换帧耗时 dark=%v light=%v，阈值 80ms", bestDark, bestLight)
	}
	if got := ctx.Overlay.StatsRebuilt() - rebuilt0; got < 3*2 {
		t.Fatalf("6 次切换的重建条目数 = %d，期望 ≥6（浮层未全部跟随）", got)
	}
	// 浮层跟随：暗色下 popover 内容应为暗色正文；亮色下回到亮色正文。
	c.SetTheme(dark)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	newPop := ctx.Overlay.Entries()[popIdx].Content()
	newRoot := popoverContentRoot(newPop)
	if newRoot == nil || newRoot == popRoot {
		t.Fatal("popover 内容未随主题替换")
	}
	colors := map[geom.Color]bool{}
	tsTextColors(newPop, colors)
	if colors[light.Color.Text] {
		t.Fatal("暗色下 popover 仍含亮色正文")
	}
	if !colors[dark.Color.Text] {
		t.Fatalf("暗色下 popover 缺暗色正文（Text=%v）", dark.Color.Text)
	}
	c.SetTheme(light)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	colors = map[geom.Color]bool{}
	tsTextColors(ctx.Overlay.Entries()[popIdx].Content(), colors)
	if !colors[light.Color.Text] {
		t.Fatal("切回亮色后 popover 缺亮色正文")
	}
}
