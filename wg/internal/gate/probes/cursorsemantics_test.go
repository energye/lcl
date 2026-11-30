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

// cursorSemanticsPage 把代表性控件摆在一页里（光标语义矩阵用）。
type cursorSemanticsPage struct{ ui.Base }

func (p *cursorSemanticsPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Box(scene.BoxSpec{})
	root.SetPadding(geom.InLTRB(12, 12, 12, 12))
	col := scene.Flex(scene.Vertical, 12)
	col.Add((&widgets.Button{Text: "普通"}).Build(ctx))
	col.Add((&widgets.Button{Text: "禁用", Disabled: true}).Build(ctx))
	col.Add((&widgets.Input{Width: 200}).Build(ctx))
	col.Add(widgets.NewCheckbox("勾选", false).Build(ctx))
	col.Add(widgets.NewSlider(0, 100, 30).Build(ctx))
	col.Add((&widgets.Tag{Text: "可选", Checkable: true}).Build(ctx))
	col.Add(widgets.NewCarousel([]ui.Widget{
		&widgets.Label{Text: "轮播一"},
		&widgets.Label{Text: "轮播二"},
	}).Build(ctx))
	col.Add(widgets.NewTabs(
		widgets.Tab{Key: "a", Label: "页签一", Content: &widgets.Label{Text: "内容"}},
		widgets.Tab{Key: "b", Label: "页签二"},
	).Build(ctx))
	col.Add((&widgets.Pagination{Page: 1, Total: 50, PageSize: 10}).Build(ctx))
	h := widgets.NewSplitter(
		widgets.SplitterPanel{DefaultSize: 120, Resizable: true},
		widgets.SplitterPanel{DefaultSize: 120, Resizable: true},
	)
	h.Width, h.Height = 320, 80
	h.Orientation = widgets.SplitHorizontal
	col.Add(h.Build(ctx))
	v := widgets.NewSplitter(
		widgets.SplitterPanel{DefaultSize: 60, Resizable: true},
		widgets.SplitterPanel{DefaultSize: 60, Resizable: true},
	)
	v.Width, v.Height = 320, 140
	v.Orientation = widgets.SplitVertical
	col.Add(v.Build(ctx))
	root.Add(col)
	return root
}

// cursorViolationPage 故意留一个"有 Pointer 处理器但无光标语义"的节点，
// 验证交互自检确实能抓住漏项（防止门禁形同虚设）。
type cursorViolationPage struct{ ui.Base }

func (p *cursorViolationPage) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{}).SetSize2(80, 40)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "no-cursor"})
	if ctx.Input != nil {
		ctx.Input.Set(n, input.Handler{Pointer: func(*input.PointerEvent) bool { return true }})
	}
	return n
}

func walkLabel(root *scene.Node, label string, disabled *bool) []*scene.Node {
	var out []*scene.Node
	root.Walk(func(n *scene.Node) bool {
		h := n.HitSpec()
		if h.Label != label {
			return true
		}
		if disabled != nil && h.Disabled != *disabled {
			return true
		}
		out = append(out, n)
		return true
	})
	return out
}

// TestProbeCursorSemantics 覆盖 antd 光标语义矩阵（headless 分发链路）：
// 可点=Pointer、输入=I-beam、禁用=NotAllowed、分隔条=Resize（按方向）。
func TestProbeCursorSemantics(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(720, 900)
	c.MountWidget(&cursorSemanticsPage{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	sceneRoot := c.Scene()
	no := false
	yes := true

	hoverCursor := func(n *scene.Node) scene.Cursor {
		b := n.BoundsInRoot()
		p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
		c.PushEvent(&input.PointerEvent{
			Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse,
			Pos: p, PosRoot: p, Time: time.Now(),
		})
		return c.Dispatcher().Cursor()
	}
	expect := func(name string, n *scene.Node, want scene.Cursor) {
		if n == nil {
			t.Fatalf("%s：命中的节点不存在", name)
		}
		if got := hoverCursor(n); got != want {
			t.Fatalf("%s：光标 = %v，期望 %v（rect=%v）", name, got, want, n.BoundsInRoot())
		}
	}

	btnsEnabled := walkLabel(sceneRoot, "button", &no)
	expect("Button", btnsEnabled[0], scene.CursorPointer)
	btnsDisabled := walkLabel(sceneRoot, "button", &yes)
	expect("Button(disabled)", btnsDisabled[0], scene.CursorNotAllowed)
	expect("Input", walkLabel(sceneRoot, "input", nil)[0], scene.CursorText)
	expect("Checkbox", walkLabel(sceneRoot, "checkbox", nil)[0], scene.CursorPointer)
	expect("Slider", walkLabel(sceneRoot, "slider", nil)[0], scene.CursorPointer)
	expect("Tag(checkable)", walkLabel(sceneRoot, "tag", nil)[0], scene.CursorPointer)
	expect("Tab", walkLabel(sceneRoot, "tab", nil)[0], scene.CursorPointer)
	expect("Pagination", walkLabel(sceneRoot, "page", nil)[0], scene.CursorPointer)
	// 轮播页：交互但保持系统箭头（显式 CursorArrow 语义）。
	// 页是滑动容器（Defer 链节），光标声明以它与子内容的语义为准，因此这里校验声明而非悬停命中。
	if n := walkLabel(sceneRoot, "carousel-page", nil); len(n) == 0 || n[0].HitSpec().Cursor != scene.CursorArrow {
		t.Fatalf("轮播页未声明 CursorArrow（nodes=%d）", len(n))
	}

	// 交互自检：本页所有带 Pointer 处理器的节点都必须声明光标语义。
	if v := c.ValidateInteractivity(); len(v) > 0 {
		t.Fatalf("交互节点缺少光标语义: %v", v)
	}

	// 免移动刷新：光标是指针位置的纯函数——按任意位置重算即可，
	// 不依赖鼠标移动（浮层弹出/关闭、行删除等场景变化靠它）。
	d := c.Dispatcher()
	d.RefreshCursorAt(geom.Pt(1, 1))
	if d.Cursor() != scene.CursorDefault {
		t.Fatalf("空白点重算光标 = %v，期望 Default", d.Cursor())
	}
	bb := btnsEnabled[0].BoundsInRoot()
	d.RefreshCursorAt(geom.Pt((bb.Min.X+bb.Max.X)/2, (bb.Min.Y+bb.Max.Y)/2))
	if d.Cursor() != scene.CursorPointer {
		t.Fatalf("按钮中心重算光标 = %v，期望 Pointer", d.Cursor())
	}

	// 负向自检：漏声明的页面必须被 ValidateInteractivity 报告。
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(200, 120)
	c2.MountWidget(&cursorViolationPage{})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if v := c2.ValidateInteractivity(); len(v) == 0 {
		t.Fatal("交互自检未发现漏声明光标的节点")
	}

	draggers := walkLabel(sceneRoot, "split-dragger", nil)
	if len(draggers) < 2 {
		t.Fatalf("split-dragger 数量 = %d，期望 ≥2", len(draggers))
	}
	expect("Splitter(horizontal)", draggers[0], scene.CursorResizeEW)
	expect("Splitter(vertical)", draggers[1], scene.CursorResizeNS)
}
