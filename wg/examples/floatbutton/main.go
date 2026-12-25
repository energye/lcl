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

func f32(v float32) *float32 { return &v }

// stage 把 demo 内容放进 360 高、StageWidth 宽的 Scroll 视口（等价 antd 文档
// 的 demo iframe 视口）：FloatButton 的 position:fixed 落在最近 Scroll 视口
// 右下角，多张卡互不重叠。label 是本卡唯一舞台标签。静态 demo 卡不显示滚动
// 条（ShowScrollbar=false）；可滚动 demo（回到顶部/进度环）用 stageScrollable
// 按内容溢出自动显示滚动条，等价官方 iframe 的页面滚动条。
func stage(ctx *ui.BuildContext, label string, content ui.Widget) ui.Widget {
	return stageWithScrollbar(ctx, label, content, false)
}

func stageScrollable(ctx *ui.BuildContext, label string, content ui.Widget) ui.Widget {
	return stageWithScrollbar(ctx, label, content, true)
}

func stageWithScrollbar(ctx *ui.BuildContext, label string, content ui.Widget, scrollbar bool) ui.Widget {
	w := doc.StageWidth(ctx)
	return doc.Node(func(c *ui.BuildContext) *scene.Node {
		var show *bool
		if !scrollbar {
			f := false
			show = &f
		}
		sc := &widgets.Scroll{Axis: scene.Vertical, Width: w, Height: 360, ShowScrollbar: show, Child: content}
		n := c.Build(sc)
		box := scene.Box(scene.BoxSpec{}, n)
		box.SetHit(scene.HitSpec{Label: label})
		return box
	})
}

// pinned 把若干固定按钮/组放进舞台（它们 Build 返回 0×0，不占流）。
func pinned(children ...ui.Widget) ui.Widget {
	return doc.Node(func(c *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 0)
		for _, ch := range children {
			col.Add(c.Build(ch))
		}
		return col
	})
}

// ── 1. 基本 ─────────────────────────────────────────────────────────
var (
	basicClicks int
	basicStatus = doc.NewStatusLabel("basic-status", "点击次数：0")
	basicFB     = &widgets.FloatButton{HitLabel: "basic-button", OnClick: func() {
		basicClicks++
		basicStatus.SetText(fmt.Sprintf("点击次数：%d", basicClicks))
	}}
	basicContent = doc.Node(func(c *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 0)
		head := scene.Box(scene.BoxSpec{})
		head.SetPadding(geom.InLTRB(12, 12, 0, 0))
		head.Add(c.Build(basicStatus))
		col.Add(head)
		col.Add(c.Build(basicFB))
		return col
	})
)

// ── 2. 类型 ─────────────────────────────────────────────────────────
var (
	typePrimaryFB = &widgets.FloatButton{HitLabel: "type-primary", Icon: "question-circle", Type: widgets.FloatPrimary, InsetEnd: f32(24)}
	typeDefaultFB = &widgets.FloatButton{HitLabel: "type-default", Icon: "question-circle", Type: widgets.FloatDefault, InsetEnd: f32(94)}
	typeContent   = pinned(typePrimaryFB, typeDefaultFB)
)

// ── 3. 形状 ─────────────────────────────────────────────────────────
var (
	shapeCircleFB = &widgets.FloatButton{HitLabel: "shape-circle", Shape: widgets.FloatShapeCircle, Type: widgets.FloatPrimary, Icon: "customer-service", InsetEnd: f32(94)}
	shapeSquareFB = &widgets.FloatButton{HitLabel: "shape-square", Shape: widgets.FloatShapeSquare, Type: widgets.FloatPrimary, Icon: "customer-service", InsetEnd: f32(24)}
	shapeContent  = pinned(shapeCircleFB, shapeSquareFB)
)

// ── 4. 描述（6.7.5 官方 demo 名 content）────────────────────────────
var (
	descLongFB  = &widgets.FloatButton{HitLabel: "desc-icon-long", Shape: widgets.FloatShapeSquare, Icon: "file-text", Content: "HELP INFO", InsetEnd: f32(24)}
	descOnlyFB  = &widgets.FloatButton{HitLabel: "desc-only-long", Shape: widgets.FloatShapeSquare, Content: "HELP INFO", InsetEnd: f32(94)}
	descShortFB = &widgets.FloatButton{HitLabel: "desc-icon-short", Shape: widgets.FloatShapeSquare, Icon: "file-text", Description: "HELP", InsetEnd: f32(164)}
	descContent = pinned(descLongFB, descOnlyFB, descShortFB)
)

// ── 5. 含有气泡卡片的悬浮按钮 ───────────────────────────────────────
var (
	tipPropsFB = &widgets.FloatButton{
		HitLabel: "tip-props", Tooltip: "Since 5.25.0+", TooltipPlacement: widgets.FloatTooltipTop,
		TooltipColor: geom.RGBA(22, 119, 255), InsetBottom: f32(108),
	}
	tipTextFB  = &widgets.FloatButton{HitLabel: "tip-text", Tooltip: "Documents"}
	tipContent = pinned(tipPropsFB, tipTextFB)
)

// ── 6. 浮动按钮组 ───────────────────────────────────────────────────
var (
	groupBT1    = &widgets.FloatButtonBackTop{HitLabel: "grp-backtop", VisibilityHeight: f32(0)}
	groupBT2    = &widgets.FloatButtonBackTop{HitLabel: "grp-backtop", VisibilityHeight: f32(0)}
	groupCircle = &widgets.FloatButtonGroup{HitLabel: "grp-circle", Shape: widgets.FloatShapeCircle, InsetEnd: f32(24), Children: []ui.Widget{
		&widgets.FloatButton{HitLabel: "grp-item", Icon: "question-circle"},
		&widgets.FloatButton{HitLabel: "grp-item"},
		groupBT1,
	}}
	groupSquare = &widgets.FloatButtonGroup{HitLabel: "grp-square", Shape: widgets.FloatShapeSquare, InsetEnd: f32(94), Children: []ui.Widget{
		&widgets.FloatButton{HitLabel: "grp-item", Icon: "question-circle"},
		&widgets.FloatButton{HitLabel: "grp-item"},
		&widgets.FloatButton{HitLabel: "grp-item", Icon: "sync"},
		groupBT2,
	}}
	groupContent = pinned(groupCircle, groupSquare)
)

// ── 7. 菜单模式 ─────────────────────────────────────────────────────
var (
	menuClickStatus = doc.NewStatusLabel("menu-click-status", "click: closed")
	menuHoverStatus = doc.NewStatusLabel("menu-hover-status", "hover: closed")
	menuClickGroup  = &widgets.FloatButtonGroup{
		HitLabel: "menu-click", Trigger: widgets.FloatGroupTriggerClick, Type: widgets.FloatPrimary,
		Icon: "customer-service", InsetEnd: f32(24),
		Children: []ui.Widget{
			&widgets.FloatButton{HitLabel: "menu-item"},
			&widgets.FloatButton{HitLabel: "menu-item", Icon: "comment"},
		},
		OnOpenChange: func(open bool) {
			if open {
				menuClickStatus.SetText("click: opened")
			} else {
				menuClickStatus.SetText("click: closed")
			}
		},
	}
	menuHoverGroup = &widgets.FloatButtonGroup{
		HitLabel: "menu-hover", Trigger: widgets.FloatGroupTriggerHover, Type: widgets.FloatPrimary,
		Icon: "customer-service", InsetEnd: f32(94),
		Children: []ui.Widget{
			&widgets.FloatButton{HitLabel: "menu-item"},
			&widgets.FloatButton{HitLabel: "menu-item", Icon: "comment"},
		},
		OnOpenChange: func(open bool) {
			if open {
				menuHoverStatus.SetText("hover: opened")
			} else {
				menuHoverStatus.SetText("hover: closed")
			}
		},
	}
	menuContent = doc.Node(func(c *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 0)
		head := scene.Box(scene.BoxSpec{})
		head.SetPadding(geom.InLTRB(12, 12, 0, 0))
		statuses := scene.Flex(scene.Vertical, 4)
		statuses.Add(c.Build(menuClickStatus))
		statuses.Add(c.Build(menuHoverStatus))
		head.Add(statuses)
		col.Add(head)
		col.Add(c.Build(menuClickGroup))
		col.Add(c.Build(menuHoverGroup))
		return col
	})
)

// ── 8. 受控模式 ─────────────────────────────────────────────────────
var (
	ctrlOpen   = true
	ctrlStatus = doc.NewStatusLabel("ctrl-status", "open: true")
	ctrlSwitch = widgets.NewSwitch(true)
	ctrlCircle = &widgets.FloatButtonGroup{
		HitLabel: "ctrl-circle", Trigger: widgets.FloatGroupTriggerClick, Open: &ctrlOpen, Type: widgets.FloatPrimary,
		Icon: "customer-service", InsetEnd: f32(24),
		Children: []ui.Widget{
			&widgets.FloatButton{HitLabel: "ctrl-item"},
			&widgets.FloatButton{HitLabel: "ctrl-item"},
			&widgets.FloatButton{HitLabel: "ctrl-item", Icon: "comment"},
		},
	}
	ctrlSquare = &widgets.FloatButtonGroup{
		HitLabel: "ctrl-square", Trigger: widgets.FloatGroupTriggerClick, Open: &ctrlOpen, Shape: widgets.FloatShapeSquare,
		Icon: "customer-service", InsetEnd: f32(88),
		Children: []ui.Widget{
			&widgets.FloatButton{HitLabel: "ctrl-item"},
			&widgets.FloatButton{HitLabel: "ctrl-item"},
			&widgets.FloatButton{HitLabel: "ctrl-item", Icon: "comment"},
		},
	}
	ctrlContent = doc.Node(func(c *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 8)
		row := scene.Box(scene.BoxSpec{})
		row.SetPadding(geom.InLTRB(16, 16, 0, 0))
		row.Add(c.Build(ctrlSwitch))
		col.Add(row)
		st := scene.Box(scene.BoxSpec{})
		st.SetPadding(geom.InLTRB(16, 0, 0, 0))
		st.Add(c.Build(ctrlStatus))
		col.Add(st)
		col.Add(c.Build(ctrlCircle))
		col.Add(c.Build(ctrlSquare))
		return col
	})
)

func init() {
	ctrlSwitch.OnChange = func(on bool) {
		ctrlOpen = on
		if on {
			ctrlStatus.SetText("open: true")
		} else {
			ctrlStatus.SetText("open: false")
		}
		ctrlCircle.MarkDirty()
		ctrlSquare.MarkDirty()
	}
}

// ── 9. 弹出方向 ─────────────────────────────────────────────────────
var (
	placeTop = &widgets.FloatButtonGroup{
		HitLabel: "place-top", Trigger: widgets.FloatGroupTriggerClick, Placement: widgets.FloatGroupPlacementTop,
		Icon: "up", InsetEnd: f32(30), InsetBottom: f32(80),
		Children: []ui.Widget{&widgets.FloatButton{HitLabel: "place-item"}, &widgets.FloatButton{HitLabel: "place-item", Icon: "comment"}},
	}
	placeRight = &widgets.FloatButtonGroup{
		HitLabel: "place-right", Trigger: widgets.FloatGroupTriggerClick, Placement: widgets.FloatGroupPlacementRight,
		Icon: "right", InsetEnd: f32(-20), InsetBottom: f32(30),
		Children: []ui.Widget{&widgets.FloatButton{HitLabel: "place-item"}, &widgets.FloatButton{HitLabel: "place-item", Icon: "comment"}},
	}
	placeBottom = &widgets.FloatButtonGroup{
		HitLabel: "place-bottom", Trigger: widgets.FloatGroupTriggerClick, Placement: widgets.FloatGroupPlacementBottom,
		Icon: "down", InsetEnd: f32(30), InsetBottom: f32(-20),
		Children: []ui.Widget{&widgets.FloatButton{HitLabel: "place-item"}, &widgets.FloatButton{HitLabel: "place-item", Icon: "comment"}},
	}
	placeLeft = &widgets.FloatButtonGroup{
		HitLabel: "place-left", Trigger: widgets.FloatGroupTriggerClick, Placement: widgets.FloatGroupPlacementLeft,
		Icon: "left", InsetEnd: f32(80), InsetBottom: f32(30),
		Children: []ui.Widget{&widgets.FloatButton{HitLabel: "place-item"}, &widgets.FloatButton{HitLabel: "place-item", Icon: "comment"}},
	}
	placeContent = doc.Node(func(c *ui.BuildContext) *scene.Node {
		w := doc.StageWidth(c)
		row := scene.Flex(scene.Horizontal, 0)
		row.SetMainAlign(scene.MainCenter)
		row.SetCrossAlign(scene.CrossCenter)
		row.SetSize2(w, 360)
		// 官方 placement demo：四组 absolute 定位在居中的 100×100 相对盒
		// （盒本身不可见）；这里用 100×100 内层 Scroll 视口复刻 relative
		// 定位上下文，偏移与官方数组一致（insetEnd 30/-20/30/80，bottom
		// 80/30/-20/30）。
		show := false
		sc := &widgets.Scroll{
			Axis: scene.Vertical, Width: 100, Height: 100, ShowScrollbar: &show,
			Child: pinned(placeTop, placeRight, placeBottom, placeLeft),
		}
		box := scene.Box(scene.BoxSpec{}, c.Build(sc))
		box.SetSize2(100, 100)
		box.SetHit(scene.HitSpec{Label: "place-box"})
		row.Add(box)
		return row
	})
)

// ── 10. 回到顶部 ────────────────────────────────────────────────────
var (
	btStatus = doc.NewStatusLabel("bt-status", "offset=0 visible=false")
	btFB     = &widgets.FloatButtonBackTop{HitLabel: "bt-button"}
	btBody   = doc.Node(func(c *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 8)
		for i := 0; i < 10; i++ {
			col.Add(c.Build(widgets.Label{Text: "Scroll to bottom"}))
		}
		col.Add(c.Build(btFB))
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 600))
		return col
	})
)

func backTopDemo(ctx *ui.BuildContext) ui.Widget {
	w := doc.StageWidth(ctx)
	return doc.Node(func(c *ui.BuildContext) *scene.Node {
		// 内容溢出自动显示滚动条（等价官方 demo 页面滚动条）。
		sc := &widgets.Scroll{Axis: scene.Vertical, Width: w, Height: 360, Child: btBody}
		sc.OnScroll = func(off float32) {
			if off >= 400 {
				btStatus.SetText(fmt.Sprintf("offset=%.0f visible=true", off))
			} else {
				btStatus.SetText(fmt.Sprintf("offset=%.0f visible=false", off))
			}
		}
		col := scene.Flex(scene.Vertical, 8)
		col.Add(c.Build(btStatus))
		sn := c.Build(sc)
		stageBox := scene.Box(scene.BoxSpec{}, sn)
		stageBox.SetHit(scene.HitSpec{Label: "bt-stage"})
		col.Add(stageBox)
		return col
	})
}

// ── 10b. 进度环（6.7.5 官方 progress-ring demo）──────────────────────
var (
	progressCircle = &widgets.FloatButtonBackTop{
		HitLabel: "progress-circle", ShowProgress: true, VisibilityHeight: f32(0), InsetEnd: f32(24),
	}
	progressSquare = &widgets.FloatButtonBackTop{
		HitLabel: "progress-square", ShowProgress: true, VisibilityHeight: f32(0),
		Shape: widgets.FloatShapeSquare, InsetEnd: f32(88),
	}
	progressBody = doc.Node(func(c *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 8)
		for i := 0; i < 20; i++ {
			col.Add(c.Build(widgets.Label{Text: "Scroll to bottom"}))
		}
		col.Add(c.Build(progressCircle))
		col.Add(c.Build(progressSquare))
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(10, 1200))
		return col
	})
)

// ── 11. 徽标数 ──────────────────────────────────────────────────────
var (
	badgeDotFB     = &widgets.FloatButton{HitLabel: "badge-dot", InsetEnd: f32(164), Badge: &widgets.FloatButtonBadge{Dot: true}}
	badgeBlueFB    = &widgets.FloatButton{HitLabel: "badge-blue", Tooltip: "custom badge color", Badge: &widgets.FloatButtonBadge{Count: 5, Color: geom.RGBA(22, 119, 255)}}
	badgeCount5FB  = &widgets.FloatButton{HitLabel: "badge-count5", Badge: &widgets.FloatButtonBadge{Count: 5}}
	badgeGroup1    = &widgets.FloatButtonGroup{HitLabel: "badge-group-blue", Shape: widgets.FloatShapeCircle, InsetEnd: f32(94), Children: []ui.Widget{badgeBlueFB, badgeCount5FB}}
	badgeCount12FB = &widgets.FloatButton{HitLabel: "badge-count12", Icon: "question-circle", Badge: &widgets.FloatButtonBadge{Count: 12}}
	badgeCount123  = &widgets.FloatButton{HitLabel: "badge-count123", Badge: &widgets.FloatButtonBadge{Count: 123, OverflowCount: 999}}
	badgeBT        = &widgets.FloatButtonBackTop{HitLabel: "badge-backtop", VisibilityHeight: f32(0)}
	badgeGroup2    = &widgets.FloatButtonGroup{HitLabel: "badge-group-count", Shape: widgets.FloatShapeCircle, InsetEnd: f32(24), Children: []ui.Widget{badgeCount12FB, badgeCount123, badgeBT}}
	badgeContent   = pinned(badgeDotFB, badgeGroup1, badgeGroup2)
)

func demoStage(stageLabel string, content ui.Widget) func(ctx *ui.BuildContext) ui.Widget {
	return func(ctx *ui.BuildContext) ui.Widget {
		return stage(ctx, stageLabel, content)
	}
}

func demoScrollStage(stageLabel string, content ui.Widget) func(ctx *ui.BuildContext) ui.Widget {
	return func(ctx *ui.BuildContext) ui.Widget {
		return stageScrollable(ctx, stageLabel, content)
	}
}

func meta() doc.Meta {
	return doc.Meta{
		ID: "floatbutton", Title: "FloatButton 悬浮按钮", Group: doc.GroupControl,
		What: []string{
			"antd 6.7.5 语义：40×40 圆形/方形悬浮按钮，position:fixed 贴视口右下（右 24 / 下 48）；内部等价 Button size=large：默认 1px 描边 + 点击波纹（Wave），default hover/active 描边与图标转 PrimaryHover/PrimaryActive，primary hover/active 底色转 PrimaryHover/PrimaryActive",
			"icon/content（description 兼容别名）：无图标无内容默认 FileTextOutlined；内容 12/16 限宽 32 换行；disabled 仅吞点击",
			"FloatButton.Group：circle 纵排 gap 16；square 统一面板（radius 8 + 阴影、body 32×32、首末圆角与 1px Split 分隔线）；trigger=click/hover 菜单模式（open 受控、closeIcon、placement 四向、0.3s 位移+淡入淡出、外点关闭穿透）",
			"FloatButton.BackTop：visibilityHeight 默认 400（0 恒显）、0.2s fade 显隐、点击 450ms easeInOutCubic 真实回顶、target 最近 Scroll 或显式容器；showProgress（6.6.0+）在按钮边缘显示 2px 滚动进度环（conic colorPrimary/colorBorderSecondary，12 点顺时针）",
			"Badge 角标（count/dot/overflow/color/showZero/small）按官方几何叠加；Tooltip 复用 Tooltip 组件（文本 + placement/color）",
			"wg 落地：视口=最近 Scroll 祖先（舞台 360 高 Scroll 等价 antd demo iframe）；无 Scroll 祖先退化为流内静态；HitLabel 为 wg 诊断/自动化扩展",
			"未支持（N/A）：CSS 类/DOM 元素属性（className/rootClassName/prefixCls/style/aria/restProps、classNames/styles 语义样式、href/target/htmlType 浏览器与 HTML 表单语义）、富 ReactNode（以 string/ui.Widget 表达）、RTL/ConfigProvider 组件级配置/PurePanel 内部组件、draggable 第三方拖拽 demo、badge-debug 调试 demo",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "默认按钮（无 icon/description 默认 file-text），点击更新状态文案", Build: demoStage("basic-stage", basicContent)},
			{Title: "类型", Note: "primary（主色实底白图标）与 default（抬升面底深图标），右内缩 24 / 94", Build: demoStage("type-stage", typeContent)},
			{Title: "形状", Note: "circle（radius 50%）与 square（radius 8），主色", Build: demoStage("shape-stage", shapeContent)},
			{Title: "描述", Note: "square（6.7.5 content demo）：icon+HELP INFO（两行 → 高 54）/ 仅 HELP INFO / icon+HELP（单行 → 高 40）；Content 优先，Description 为兼容别名", Build: demoStage("desc-stage", descContent)},
			{Title: "含有气泡卡片的悬浮按钮", Note: "蓝色 top Tooltip（TooltipProps title/color/placement）+ 默认文本 Tooltip；第一个按钮上移 108", Build: demoStage("tip-stage", tipContent)},
			{Title: "浮动按钮组", Note: "circle 组 gap 16（高 152）/ square 组统一面板（高 163，分隔线与首末圆角），含 BackTop", Build: demoStage("grp-stage", groupContent)},
			{Title: "菜单模式", Note: "click 触发（左）与 hover 触发（右）菜单：展开换 closeIcon、0.3s 位移+淡入淡出、外点/离开关闭；状态文案同步", Build: demoStage("menu-stage", menuContent)},
			{Title: "受控模式", Note: "Switch 控制 open：两个组（circle 右 24 / square 右 88）同时展开/收起", Build: demoStage("ctrl-stage", ctrlContent)},
			{Title: "弹出方向", Note: "官方 6.7.5 布局：四向菜单按钮环绕居中不可见 100×100 定位盒（absolute 偏移 insetEnd 30/-20/30/80、bottom 80/30/-20/30）；wrap 相对 trigger 间距 16、偏移 56", Build: demoStage("place-stage", placeContent)},
			{Title: "回到顶部", Note: "舞台内真滚动（内容溢出自动显示右侧滚动条）：滚动偏移 >=400 显示 BackTop（0.2s fade），点击 450ms 回顶并隐藏；状态文案显示偏移", Build: backTopDemo},
			{Title: "进度环", Note: "showProgress（6.7.5 官方 progress-ring）：舞台内真滚动（自动滚动条）时按钮边缘 2px 环形进度（Primary/Split，12 点顺时针）；circle 右 24 / square 右 88，visibilityHeight 0 恒显", Build: demoScrollStage("progress-stage", progressBody)},
			{Title: "徽标数", Note: "dot / count 5（自定义蓝色）/ 12 / 123（overflowCount 999），组内叠加位置与普通按钮一致", Build: demoStage("badge-stage", badgeContent)},
		},
		API: []doc.APIRow{
			{Name: "Icon", Type: "string", Default: "—", Desc: "图标名（内置 Icon 集）；空且无 Content/Description 时默认 file-text，有内容时无图标（富 ReactNode N/A）"},
			{Name: "Content", Type: "string", Default: "—", Desc: "副文案（6.7.5 新字段，非空优先于 Description）：12/16 限宽 32 换行；square 高度随内容增长（富 ReactNode N/A）"},
			{Name: "Description", Type: "string", Default: "—", Desc: "副文案（6.7.5 起官方 deprecated，仍兼容；Content 为空时生效）"},
			{Name: "Type", Type: "FloatButtonType", Default: "FloatDefault", Desc: "FloatDefault 抬升面底 / FloatPrimary 主色实底白图标；hover/active 对齐 Button（默认转描边+前景主色，primary 转底色）"},
			{Name: "Shape", Type: "FloatButtonShape", Default: "FloatShapeCircle", Desc: "FloatShapeCircle（50%）/ FloatShapeSquare（radius 8）；组 Shape 覆盖子项"},
			{Name: "Tooltip", Type: "string", Default: "—", Desc: "悬停提示文本（antd tooltip title；富 Node N/A）"},
			{Name: "TooltipPlacement", Type: "FloatButtonTooltipPlacement", Default: "FloatTooltipTop", Desc: "Top / Left / Right / Bottom（antd TooltipProps placement）"},
			{Name: "TooltipColor", Type: "geom.Color", Default: "—", Desc: "提示底色（antd TooltipProps color；零值取 Tooltip 默认 Spotlight）"},
			{Name: "Badge", Type: "*FloatButtonBadge", Default: "nil", Desc: "角标：Count/Dot/OverflowCount/Color/ShowZero/Offset/Small（antd BadgeProps 子集）"},
			{Name: "Disabled", Type: "bool", Default: "false", Desc: "吞掉点击且不触发波纹/按压态（disabled 视觉保持常态）"},
			{Name: "OnClick", Type: "func()", Default: "—", Desc: "点击回调"},
			{Name: "InsetEnd / InsetBottom", Type: "*float32", Default: "24 / 48", Desc: "距视口右/下内缩（antd style insetInlineEnd/bottom；可负，wg 定位扩展）"},
			{Name: "HitLabel", Type: "string", Default: "—", Desc: "命中标签（wg 诊断/自动化扩展；空 = float-button，角标 = 标签+-badge）"},
			{Name: "Group.Children", Type: "[]ui.Widget", Default: "—", Desc: "子按钮（FloatButton / FloatButtonBackTop；富 Node 以 widget 组合）"},
			{Name: "Group.Shape", Type: "FloatButtonShape", Default: "FloatShapeCircle", Desc: "组形状上下文：覆盖所有子项 Shape；square 渲染统一面板"},
			{Name: "Group.Trigger", Type: "FloatButtonGroupTrigger", Default: "None", Desc: "None 非菜单 / Click / Hover（菜单模式）"},
			{Name: "Group.Open", Type: "*bool", Default: "nil", Desc: "受控展开（nil 非受控；配合 Trigger）"},
			{Name: "Group.CloseIcon", Type: "string", Default: "\"close\"", Desc: "展开态触发按钮图标名（默认 CloseOutlined → close）"},
			{Name: "Group.Placement", Type: "FloatButtonGroupPlacement", Default: "Top", Desc: "菜单弹出方向 Top / Left / Right / Bottom"},
			{Name: "Group.OnOpenChange", Type: "func(bool)", Default: "—", Desc: "展开收起回调（配合 Trigger）"},
			{Name: "Group.OnClick", Type: "func()", Default: "—", Desc: "触发按钮点击回调（仅菜单模式有效）"},
			{Name: "Group 共用字段", Type: "Type/Icon/Content/Description/Tooltip*/Badge/Disabled", Default: "—", Desc: "菜单模式触发按钮复用 FloatButton 字段（默认 Icon=file-text）；Group.HitLabel 前缀加 -trigger/-wrap"},
			{Name: "BackTop.VisibilityHeight", Type: "*float32", Default: "400", Desc: "滚动偏移 >= 阈值才显示；指向 0 恒显"},
			{Name: "BackTop.ShowProgress", Type: "bool", Default: "false", Desc: "6.6.0+：按钮边缘显示滚动进度环（2px，conic Primary/Split，12 点顺时针）"},
			{Name: "BackTop.Duration", Type: "time.Duration", Default: "450ms", Desc: "回顶动画时长（0 取官方默认 450ms；easeInOutCubic）"},
			{Name: "BackTop.Target", Type: "*Scroll", Default: "nil", Desc: "监听/滚动的容器（nil = 最近 Scroll 祖先，等价官方 window）"},
			{Name: "BackTop.OnClick", Type: "func()", Default: "—", Desc: "点击回调（启动回顶后同步调用）"},
			{Name: "旧自创字段", Type: "Size/Gap/ShapeGroup/Buttons/Pressed", Default: "—", Desc: "已删除（破坏性收口：官方无尺寸档/按压态，组用 Children/Shape）"},
			{Name: "className/rootClassName/prefixCls/style/aria/restProps", Type: "N/A", Default: "—", Desc: "CSS 类/DOM 元素属性（定位由 InsetEnd/InsetBottom 扩展覆盖）"},
			{Name: "href / target / htmlType", Type: "N/A", Default: "—", Desc: "DOM `<a>`/`<button>` 原生语义；wg 无浏览器地址导航/HTML 表单，OnClick 为动作通道"},
			{Name: "富 ReactNode（icon/description/tooltip/closeIcon/children）", Type: "N/A", Default: "—", Desc: "wg 以 string / ui.Widget 表达"},
			{Name: "RTL / ConfigProvider 组件级配置 / PurePanel / badge-debug", Type: "N/A", Default: "—", Desc: "wg 仅主题 / 内部组件 / debug demo"},
		},
	}
}

func main() {
	launcher.Main(meta())
}
