package doc

import (
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── 演示编写用的共享助手 ────────────────────────────────────────────
//
// 功能窗是独立的 package main，彼此不能共享代码；这些助手放在 doc 包里
// 供所有窗口复用，避免每个 main.go 各抄一份。

// Box 造一块带文字的实色矩形（演示占位块）。
func Box(ctx *ui.BuildContext, label string, color geom.Color, w, h float32) *scene.Node {
	n := scene.Box(scene.BoxSpec{Fill: scene.Solid(color)},
		ctx.Build((&widgets.Label{Text: label, Color: geom.RGBA(255, 255, 255)})))
	if w > 0 || h > 0 {
		n.SetSize2(w, h)
	}
	return n
}

// Note 产出一行小号说明文字（演示块内的补充说明）。
func Note(ctx *ui.BuildContext, text string) *scene.Node {
	return ctx.Build((&widgets.Label{Text: text, Size: ctx.ThemeOr().Font.SizeSM}))
}

// nodeWidget 把一段构建函数包装成 ui.Widget（demo 返回值用）。
type nodeWidget struct {
	build func(*ui.BuildContext) *scene.Node
}

func (w nodeWidget) Build(ctx *ui.BuildContext) *scene.Node { return w.build(ctx) }

// Node 把 scene 构建函数包装成 Demo.Build 可返回的 ui.Widget。
func Node(build func(*ui.BuildContext) *scene.Node) ui.Widget {
	return nodeWidget{build: build}
}

// PrefixHitLabels 给子树内命中标签加前缀（跳过嵌套 Slot 子树：嵌套槽位
// 通过槽位装饰下传同一前缀，避免不同槽位重复加前缀）。
func PrefixHitLabels(n *scene.Node, prefix string) {
	if n == nil || prefix == "" {
		return
	}
	n.Walk(func(x *scene.Node) bool {
		if x.Kind() == scene.KindSlot {
			return false
		}
		if l := x.HitSpec().Label; l != "" && !strings.HasPrefix(l, prefix) {
			x.SetHitLabel(prefix + l)
		}
		return true
	})
}

// Scoped 把子组件包进命中标签前缀作用域：前缀经槽位装饰绑定到子组件
// 槽位树，子槽位局部重建后标签前缀仍保持。
func Scoped(prefix string, child ui.Widget) ui.Widget {
	return scopedWidget{prefix: prefix, child: child}
}

type scopedWidget struct {
	prefix string
	child  ui.Widget
}

func (s scopedWidget) Build(ctx *ui.BuildContext) *scene.Node {
	p := s.prefix
	ctx.Decorate("doc:hit-prefix:"+p, func(root *scene.Node) { PrefixHitLabels(root, p) })
	return ctx.Build(s.child)
}

// StatusLabel 是局部可重建的状态文本组件：SetText 只置本组件 Slot 脏，
// 状态变化落到子 Slot（不触发页面根壳重建）。
type StatusLabel struct {
	ui.Base
	Text  string
	Label string // 命中标签（空 = 沿用 Label 默认 "label"）
}

// NewStatusLabel 创建状态文本组件。
func NewStatusLabel(label, text string) *StatusLabel {
	return &StatusLabel{Label: label, Text: text}
}

// SetText 更新状态文本并只重建自身槽位。
func (s *StatusLabel) SetText(text string) {
	if s == nil || s.Text == text {
		return
	}
	s.Text = text
	s.MarkDirty()
}

// Build 实现 ui.Widget。
func (s *StatusLabel) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(s)
	n := ctx.Build(widgets.Label{Text: s.Text})
	if s.Label != "" && n != nil {
		n.SetHitLabel(s.Label)
	}
	return n
}

// CaptureCtx 在 Build 时记下上下文，供后续点击回调打开浮层。
// 上下文里的 Overlay/Input/Theme 指针由 Container 长期持有，跨帧有效。
func CaptureCtx(slot **ui.BuildContext, ctx *ui.BuildContext) { *slot = ctx }

// CustomPaint 造一个固定尺寸的自绘节点（C17 允许的录制通道）。
func CustomPaint(fn func(cv render.Canvas, sz geom.Size), w, h float32) *scene.Node {
	n := scene.CustomPaintNode(fn).SetSize2(w, h)
	// 被动定位锚（HitDeferToChild 不影响交互）：演示窗的色占比断言用。
	n.SetHit(scene.HitSpec{Label: "custom-canvas"})
	return n
}
