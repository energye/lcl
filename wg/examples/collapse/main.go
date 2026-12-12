package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── 演示辅助 ───────────────────────────────────────────────────────

// stageWidth 把块级组件撑到演示舞台内容宽（官方 Collapse 默认
// width:auto=100%；文档舞台是横向收缩容器，需显式给宽）。
type stageWidth struct{ child ui.Widget }

func (s stageWidth) Build(ctx *ui.BuildContext) *scene.Node {
	n := s.child.Build(ctx)
	n.SetWidth(doc.StageWidth(ctx))
	return n
}

// tapIcon 是演示用可点击图标（官方 extra 的 SettingOutlined；wg 的 Icon
// 是纯展示，这里补最小命中壳）。命中盒 22 高，点击不冒泡到表头。
type tapIcon struct {
	name  string
	onTap func()
	tap   *ui.GestureDetector
}

func (t *tapIcon) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	box.SetHeight(22)
	box.SetAlign(scene.CenterLeft)
	box.Add((&widgets.Icon{Name: t.name, Size: 14}).Build(ctx))
	if t.tap == nil {
		t.tap = &ui.GestureDetector{}
	}
	g := t.tap
	g.OnTap = func(geom.Point) {
		if t.onTap != nil {
			t.onTap()
		}
		if ctx.InvalidateRoot != nil {
			ctx.InvalidateRoot()
		}
	}
	h := g.Handler()
	if ctx.Input != nil {
		ctx.Input.Set(box, h)
	}
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "collapse-extra-icon", Cursor: scene.CursorPointer})
	return box
}

// ── 实例 ──────────────────────────────────────────────────────────

// collapseWidgets 是一页文档所需的全部控件实例。
//
// 每次 pageMeta() 新建一份并由页内闭包持有：同一进程可并存多页
// （像素 oracle 的 A/B 双容器、多窗）而互不串状态。
type collapseWidgets struct {
	basic, sizeDefault, sizeSmall, sizeLarge  *widgets.Collapse
	accordion                                 *widgets.Collapse
	nested, mix                               *widgets.Collapse
	borderless, custom, noArrow, extra, ghost *widgets.Collapse
	headerOnly, iconOnly, disabled            *widgets.Collapse
	extraPosition                             *widgets.Select
	extraStatus                               *widgets.Label
}

func newCollapseWidgets() *collapseWidgets {
	w := &collapseWidgets{}
	w.basic = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "第一节 · 渲染管线", Content: &widgets.Label{Text: "RenderNode → Canvas → DisplayList → Layer → damage"}},
		widgets.CollapsePanel{Title: "第二节 · 交互链路", Content: &widgets.Label{Text: "命中路径 → Dispatcher → GestureArena → 回调"}},
		widgets.CollapsePanel{Title: "第三节 · 输入与 IME", Content: &widgets.Label{Text: "C28：TextKeyHandler 与 IME 结果分离"}},
	)
	w.sizeDefault = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "默认尺寸 · 面板", Content: &widgets.Label{Text: "默认尺寸 · 内容"}},
	)
	w.sizeSmall = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "小尺寸 · 面板", Content: &widgets.Label{Text: "小尺寸 · 内容"}},
	)
	w.sizeLarge = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "大尺寸 · 面板", Content: &widgets.Label{Text: "大尺寸 · 内容", Size: 16}},
	)
	w.accordion = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "手风琴 · 第一节", Content: &widgets.Label{Text: "手风琴 · 第一节内容"}},
		widgets.CollapsePanel{Title: "手风琴 · 第二节", Content: &widgets.Label{Text: "手风琴 · 第二节内容"}},
		widgets.CollapsePanel{Title: "手风琴 · 第三节", Content: &widgets.Label{Text: "手风琴 · 第三节内容"}},
	)
	w.nested = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "嵌套面板 · 内层", Content: &widgets.Label{Text: "嵌套面板 · 内层内容"}},
	)
	w.mix = widgets.NewCollapse(
		widgets.CollapsePanel{
			Title: "嵌套 · 第一节",
			Content: widgets.Column{Gap: 8, Children: []ui.Widget{
				&widgets.Label{Text: "嵌套 · 第一节内容（外层面板内嵌折叠面板）"},
				w.nested,
			}},
		},
		widgets.CollapsePanel{Title: "嵌套 · 第二节", Content: &widgets.Label{Text: "嵌套 · 第二节内容"}},
		widgets.CollapsePanel{Title: "嵌套 · 第三节", Content: &widgets.Label{Text: "嵌套 · 第三节内容"}},
	)
	w.borderless = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "简洁 · 第一节", Content: &widgets.Label{Text: "简洁 · 第一节内容"}},
		widgets.CollapsePanel{Title: "简洁 · 第二节", Content: &widgets.Label{Text: "简洁 · 第二节内容"}},
		widgets.CollapsePanel{Title: "简洁 · 第三节", Content: &widgets.Label{Text: "简洁 · 第三节内容"}},
	)
	w.custom = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "自定义 · 第一节", Content: &widgets.Label{Text: "自定义 · 第一节内容"}},
		widgets.CollapsePanel{Title: "自定义 · 第二节", Content: &widgets.Label{Text: "自定义 · 第二节内容"}},
		widgets.CollapsePanel{Title: "自定义 · 第三节", Content: &widgets.Label{Text: "自定义 · 第三节内容"}},
	)
	w.noArrow = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "有箭头 · 面板", Content: &widgets.Label{Text: "有箭头 · 内容"}},
		widgets.CollapsePanel{Title: "无箭头 · 面板", Content: &widgets.Label{Text: "无箭头 · 内容"}, ShowArrow: boolPtr(false)},
	)
	w.extraStatus = &widgets.Label{Text: "设置点击 0 次"}
	w.extra = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "额外 · 第一节", Content: &widgets.Label{Text: "额外 · 第一节内容"}},
		widgets.CollapsePanel{Title: "额外 · 第二节", Content: &widgets.Label{Text: "额外 · 第二节内容"}},
		widgets.CollapsePanel{Title: "额外 · 第三节", Content: &widgets.Label{Text: "额外 · 第三节内容"}},
	)
	w.extraPosition = widgets.NewSelect([]string{"start", "end"})
	w.ghost = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "幽灵 · 第一节", Content: &widgets.Label{Text: "幽灵 · 第一节内容"}},
		widgets.CollapsePanel{Title: "幽灵 · 第二节", Content: &widgets.Label{Text: "幽灵 · 第二节内容"}},
		widgets.CollapsePanel{Title: "幽灵 · 第三节", Content: &widgets.Label{Text: "幽灵 · 第三节内容"}},
	)
	w.headerOnly = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "可通过标题或图标折叠", Content: &widgets.Label{Text: "触发区域 · 内容一"}},
	)
	w.iconOnly = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "仅点击图标可折叠", Content: &widgets.Label{Text: "触发区域 · 内容二"}},
	)
	w.disabled = widgets.NewCollapse(
		widgets.CollapsePanel{Title: "禁用面板不可折叠", Content: &widgets.Label{Text: "触发区域 · 内容三"}},
	)

	// 尺寸档：小/大实例设置 Size（默认档保持 middle）。
	w.sizeSmall.Size = widgets.CollapseSizeSmall
	w.sizeLarge.Size = widgets.CollapseSizeLarge
	// antd 默认多开：初始展开第一节（defaultActiveKey={['1']} 等价）。
	w.basic.ActiveKeys = []int{0}
	// 手风琴：独占单开。
	w.accordion.Accordion = true
	// 嵌套：外层第一节 + 内层面板初始展开。
	w.mix.ActiveKeys = []int{0}
	w.nested.ActiveKeys = []int{0}
	// 简洁风格 / 自定义面板 / 幽灵：初始展开第一节。
	w.borderless.ActiveKeys = []int{0}
	w.borderless.Borderless = true
	w.custom.ActiveKeys = []int{0}
	w.custom.Borderless = true
	w.custom.Carded = true
	w.custom.ExpandIcon = func(open bool) ui.Widget {
		name := "plus"
		if open {
			name = "minus"
		}
		return markIcon{name: name}
	}
	w.ghost.ActiveKeys = []int{0}
	w.ghost.Ghost = true
	// 无箭头：第一节初始展开。
	w.noArrow.ActiveKeys = []int{0}
	// 额外节点：三节 extra 图标 + 位置选择（官方 expandIconPosition）。
	w.extra.ActiveKeys = []int{0}
	clicks := 0
	countExtraClick := func() {
		clicks++
		w.extraStatus.Text = fmt.Sprintf("设置点击 %d 次", clicks)
	}
	w.extra.Panels[0].Extra = &tapIcon{name: "setting", onTap: countExtraClick}
	w.extra.Panels[1].Extra = &tapIcon{name: "setting", onTap: countExtraClick}
	w.extra.Panels[2].Extra = &tapIcon{name: "setting", onTap: countExtraClick}
	w.extraPosition.Width = 110
	w.extraPosition.Selected = 0
	w.extraPosition.OnChange = func(i int) {
		if i == 1 {
			w.extra.ExpandIconPosition = widgets.CollapseIconEnd
		} else {
			w.extra.ExpandIconPosition = widgets.CollapseIconStart
		}
	}
	// 可折叠触发区域：header/icon 初始展开，禁用保持收起。
	w.headerOnly.ActiveKeys = []int{0}
	w.headerOnly.Collapsible = widgets.CollapseCollapsibleHeader
	w.iconOnly.ActiveKeys = []int{0}
	w.iconOnly.Collapsible = widgets.CollapseCollapsibleIcon
	w.disabled.Collapsible = widgets.CollapseCollapsibleDisabled
	return w
}

func boolPtr(v bool) *bool { return &v }

func main() {
	launcher.Main(pageMeta())
}

func pageMeta() doc.Meta {
	w := newCollapseWidgets()
	return doc.Meta{
		ID: "collapse", Title: "Collapse 折叠面板", Group: doc.GroupDisplay,
		What: []string{
			"antd 5.29.3 对齐：整组描边圆角容器 + 项间 1px 线；表头 46（12/16 内距 + 22 行盒）、箭头 12×12 旋转；内容白底 + 顶线 + 16 内距",
			"默认多开（ActiveKeys 顺序=激活先后）；Accordion=true 手风琴独占；展开/收起 0.2s 高度裁剪动画（内容不透明度恒定，动效期文字与静止态逐像素一致）；表头 Enter 可切换",
			"尺寸档 size：small 38 / middle 46 / large 57.14（16 字 ×1.5714 行盒、内容 24 内距）",
			"形态变体：borderless（bordered=false）/ ghost / carded（官方 custom demo 的 per-item style 等价）；extra、showArrow、collapse 触发区域（header/icon/disabled）、自定义 expandIcon 与起始/末尾位置",
		},
		Demos: []doc.Demo{
			{Title: "基础多开", Note: "默认多开：点击表头切换，可同时展开多节（初始展开第一节）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.basic}
			}},
			{Title: "面板尺寸", Note: "size=small / middle / large：表头 38/46/57.14，内容内距 12/16/24", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 10, Children: []ui.Widget{
					&widgets.Label{Text: "默认尺寸", Size: 12, Color: mutedColor(ctx)},
					stageWidth{w.sizeDefault},
					&widgets.Label{Text: "小尺寸", Size: 12, Color: mutedColor(ctx)},
					stageWidth{w.sizeSmall},
					&widgets.Label{Text: "大尺寸", Size: 12, Color: mutedColor(ctx)},
					stageWidth{w.sizeLarge},
				}}
			}},
			{Title: "手风琴", Note: "Accordion=true：独占单开，点击已展开项全部收起", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.accordion}
			}},
			{Title: "面板嵌套", Note: "折叠面板内容里再嵌套折叠面板（初始外层第一节与内层均展开）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.mix}
			}},
			{Title: "简洁风格", Note: "Borderless（antd bordered=false）：无根描边，项间线与透明内容区", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.borderless}
			}},
			{Title: "自定义面板", Note: "Carded+Borderless+自定义 expandIcon：每项独立 fillAlter 圆角卡片（官方 custom demo）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.custom}
			}},
			{Title: "隐藏箭头", Note: "第二节 ShowArrow=false：整行仍可点击展开", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.noArrow}
			}},
			{Title: "额外节点", Note: "每节右上角 extra 图标（点击不切换面板）；下方切换 expandIconPosition", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 10, Children: []ui.Widget{
					stageWidth{w.extra},
					widgets.Row{Gap: 8, CrossAlign: scene.CrossCenter, Children: []ui.Widget{
						&widgets.Label{Text: "展开图标位置："},
						w.extraPosition,
					}},
					w.extraStatus,
				}}
			}},
			{Title: "幽灵折叠面板", Note: "Ghost：透明无边框，内容区透明（12/16 内距）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return stageWidth{w.ghost}
			}},
			{Title: "可折叠触发区域", Note: "collapsible=header / icon / disabled 三种触发区域", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					stageWidth{w.headerOnly},
					stageWidth{w.iconOnly},
					stageWidth{w.disabled},
				}}
			}},
		},
		API: []doc.APIRow{
			{Name: "NewCollapse", Type: "func(panels ...CollapsePanel) *Collapse", Desc: "构造；默认多开、全收起"},
			{Name: "Panels", Type: "[]CollapsePanel", Desc: "面板集合（Title/Content/Extra/ShowArrow/Collapsible）"},
			{Name: "Accordion", Type: "bool", Default: "false", Desc: "手风琴独占单开；点击已展开项全收"},
			{Name: "ActiveKeys", Type: "[]int", Desc: "展开面板下标；顺序=激活先后（antd activeKey）"},
			{Name: "OnChange", Type: "func(keys []int)", Desc: "切换后回调最新下标数组（全收为空）"},
			{Name: "Size", Type: "CollapseSize", Default: "Middle", Desc: "small 38 / middle 46 / large 57.14 表头高"},
			{Name: "Borderless", Type: "bool", Default: "false", Desc: "antd bordered=false：无根描边、透明内容、4/16/16 内距"},
			{Name: "Ghost", Type: "bool", Default: "false", Desc: "antd ghost：根透明无边框、项无线、内容 12/16 内距"},
			{Name: "Carded", Type: "bool", Default: "false", Desc: "wg 扩展：每项独立圆角卡片+24 间距（官方 custom demo 等价）"},
			{Name: "ExpandIconPosition", Type: "CollapseIconPosition", Default: "Start", Desc: "图标在标题前/末尾"},
			{Name: "ExpandIcon", Type: "func(open bool) ui.Widget", Desc: "自定义展开图标（nil=内置右箭头，带旋转过渡）"},
			{Name: "Collapsible", Type: "CollapseCollapsible", Default: "Default", Desc: "触发区域：Default/Header/Icon/Disabled（面板级可覆盖）"},
		},
	}
}

func mutedColor(ctx *ui.BuildContext) geom.Color { return ctx.ThemeOr().Color.TextMuted }

// markIcon 是自定义展开图标的测试锚包装：组件会把返回根节点的标签改写为
// collapse-arrow，内层图标保留 custom-arrow-mark（审计选择器用）。
type markIcon struct{ name string }

func (m markIcon) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{})
	ic := (&widgets.Icon{Name: m.name, Size: 14}).Build(ctx)
	ic.SetHitLabel("custom-arrow-mark")
	box.Add(ic)
	return box
}
