package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── 共享辅助 ────────────────────────────────────────────────────────

func statusWidget(v *widgets.TextView, label string) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		n := v.Build(ctx)
		n.SetHit(scene.HitSpec{Label: label})
		return n
	})
}

func simpleItems() []*widgets.MenuItem {
	return []*widgets.MenuItem{
		{Key: "1", Label: "选项一"},
		{Key: "2", Label: "选项二"},
		{Key: "3", Label: "选项三"},
	}
}

func mkPlacementDrops() []*widgets.Dropdown {
	specs := []struct {
		text string
		p    widgets.DropdownPlacement
	}{
		{"bottomLeft", widgets.DropdownBottomLeft},
		{"bottom 居中", widgets.DropdownBottom},
		{"bottomRight", widgets.DropdownBottomRight},
		{"topLeft", widgets.DropdownTopLeft},
		{"top 居中", widgets.DropdownTop},
		{"topRight", widgets.DropdownTopRight},
	}
	out := make([]*widgets.Dropdown, 0, len(specs))
	for _, sp := range specs {
		d := widgets.NewDropdown(widgets.NewButton(sp.text), simpleItems()...)
		d.Placement = sp.p
		out = append(out, d)
	}
	return out
}

func mkArrowDrops(center bool) []*widgets.Dropdown {
	specs := []struct {
		text string
		p    widgets.DropdownPlacement
	}{
		{"箭头 bottomLeft", widgets.DropdownBottomLeft},
		{"箭头 bottom 居中", widgets.DropdownBottom},
		{"箭头 bottomRight", widgets.DropdownBottomRight},
		{"箭头 topLeft", widgets.DropdownTopLeft},
		{"箭头 top 居中", widgets.DropdownTop},
		{"箭头 topRight", widgets.DropdownTopRight},
	}
	if center {
		for i := range specs {
			specs[i].text = "居中 " + specs[i].text[len("箭头 "):]
		}
	}
	out := make([]*widgets.Dropdown, 0, len(specs))
	for _, sp := range specs {
		d := widgets.NewDropdown(widgets.NewButton(sp.text), simpleItems()...)
		d.Placement = sp.p
		d.Arrow = true
		d.ArrowPointAtCenter = center
		out = append(out, d)
	}
	return out
}

func twoRowNode(drops []*widgets.Dropdown) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 12)
		r1 := scene.Flex(scene.Horizontal, 12)
		for _, d := range drops[:3] {
			r1.Add(d.Build(ctx))
		}
		r2 := scene.Flex(scene.Horizontal, 12)
		for _, d := range drops[3:] {
			r2.Add(d.Build(ctx))
		}
		col.Add(r1)
		col.Add(r2)
		return col
	})
}

// ── 基本（官方 basic / item / event）────────────────────────────────

var (
	basicStatus  = widgets.NewTextView("基本状态：未选择")
	basicTrigger = widgets.NewButton("悬停下拉")
	basicDrop    = func() *widgets.Dropdown {
		d := widgets.NewDropdown(basicTrigger,
			&widgets.MenuItem{Key: "copy", Label: "操作一", Icon: "copy"},
			&widgets.MenuItem{Key: "edit", Label: "操作二（禁用）", Disabled: true},
			&widgets.MenuItem{Key: "del", Label: "删除（危险）", Danger: true},
			&widgets.MenuItem{Divider: true},
			&widgets.MenuItem{Key: "shortcut", Label: "带快捷键", Icon: "setting", Extra: "⌘P"},
		)
		d.OnClick = func(key string) {
			basicStatus.SetText("基本状态：已选择 " + key)
		}
		return d
	}()
)

// ── 额外节点（官方 extra）───────────────────────────────────────────

var (
	extraStatus  = widgets.NewTextView("额外状态：未选择")
	extraTrigger = widgets.NewButton("额外节点下拉")
	extraDrop    = func() *widgets.Dropdown {
		d := widgets.NewDropdown(extraTrigger,
			&widgets.MenuItem{Key: "1", Label: "My Account", Disabled: true},
			&widgets.MenuItem{Divider: true},
			&widgets.MenuItem{Key: "2", Label: "Profile", Extra: "⌘P"},
			&widgets.MenuItem{Key: "3", Label: "Billing", Extra: "⌘B"},
			&widgets.MenuItem{Key: "4", Label: "Settings", Icon: "setting", Extra: "⌘S"},
		)
		d.OnClick = func(key string) {
			extraStatus.SetText("额外状态：已选择 " + key)
		}
		return d
	}()
)

// ── 弹出位置（官方 placement）───────────────────────────────────────

var placementDrops = mkPlacementDrops()

// ── 箭头 / 箭头指向（官方 arrow / arrow-center）─────────────────────

var (
	arrowDrops       = mkArrowDrops(false)
	arrowCenterDrops = mkArrowDrops(true)
)

// ── 触发方式（官方 trigger）─────────────────────────────────────────

var (
	triggerStatus  = widgets.NewTextView("触发状态：未操作")
	hoverBtn       = widgets.NewButton("悬停触发按钮")
	clickBtn       = widgets.NewButton("点击触发按钮")
	hoverDrop      = func() *widgets.Dropdown {
		d := widgets.NewDropdown(hoverBtn,
			&widgets.MenuItem{Key: "h1", Label: "悬停项一"},
			&widgets.MenuItem{Key: "h2", Label: "悬停项二"},
		)
		d.OnClick = func(key string) { triggerStatus.SetText("触发状态：悬停 " + key) }
		return d
	}()
	clickDrop = func() *widgets.Dropdown {
		d := widgets.NewDropdown(clickBtn,
			&widgets.MenuItem{Key: "c1", Label: "点击项一"},
			&widgets.MenuItem{Key: "c2", Label: "点击项二"},
		)
		d.Trigger = []widgets.DropdownTrigger{widgets.DropdownClick}
		d.OnClick = func(key string) { triggerStatus.SetText("触发状态：点击 " + key) }
		return d
	}()
)

// ── 右键菜单（官方 context-menu）────────────────────────────────────

var (
	ctxStatus = widgets.NewTextView("右键状态：未选择")
	ctxArea   = doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		box := scene.Box(scene.BoxSpec{}).SetSize2(220, 84)
		th := ctx.ThemeOr()
		box.SetBox(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.FillHover),
			Radius: th.Radius.Base,
		})
		lab := widgets.Label{Text: "右键点击此区域"}.Build(ctx)
		lab.SetMargin(geom.InLTRB(16, 30, 0, 0))
		box.Add(lab)
		box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Cursor: scene.CursorPointer, Label: "dropdown-ctx-area"})
		return box
	})
	ctxDrop = func() *widgets.Dropdown {
		d := widgets.NewDropdown(ctxArea,
			&widgets.MenuItem{Key: "c1", Label: "右键菜单一"},
			&widgets.MenuItem{Key: "c2", Label: "右键菜单二"},
			&widgets.MenuItem{Key: "c3", Label: "右键菜单三", Danger: true},
		)
		d.Trigger = []widgets.DropdownTrigger{widgets.DropdownContextMenu}
		d.OnClick = func(key string) { ctxStatus.SetText("右键状态：已选择 " + key) }
		return d
	}()
)

// ── 多级菜单（官方 sub-menu）────────────────────────────────────────

var (
	subStatus  = widgets.NewTextView("多级状态：未选择")
	subTrigger = widgets.NewButton("多级菜单")
	subDrop    = func() *widgets.Dropdown {
		d := widgets.NewDropdown(subTrigger,
			&widgets.MenuItem{Group: true, Label: "分组标题", Children: []*widgets.MenuItem{
				{Key: "g1", Label: "分组一"},
				{Key: "g2", Label: "分组二"},
			}},
			&widgets.MenuItem{Key: "sub", Label: "子菜单", Children: []*widgets.MenuItem{
				{Key: "s1", Label: "子项一"},
				{Key: "s2", Label: "子项二", Children: []*widgets.MenuItem{
					{Key: "n1", Label: "孙项"},
				}},
			}},
			&widgets.MenuItem{Key: "dsub", Label: "禁用子菜单", Disabled: true, Children: []*widgets.MenuItem{
				{Key: "dx", Label: "不可达项"},
			}},
		)
		d.OnClick = func(key string) { subStatus.SetText("多级状态：已选择 " + key) }
		return d
	}()
)

// ── 菜单隐藏方式（官方 overlay-open：受控 open）─────────────────────

var (
	controlledOpen   = false
	controlledStatus = widgets.NewTextView("受控状态：未选择")
	controlledBtn    = widgets.NewButton("受控下拉")
	controlledDrop   = func() *widgets.Dropdown {
		d := widgets.NewDropdown(controlledBtn,
			&widgets.MenuItem{Key: "1", Label: "点击不关闭一"},
			&widgets.MenuItem{Key: "2", Label: "点击不关闭二"},
			&widgets.MenuItem{Key: "3", Label: "点击关闭"},
		)
		d.Open = &controlledOpen
		d.OnOpenChange = func(open bool, source widgets.DropdownOpenSource) {
			if source == widgets.DropdownSourceTrigger || open {
				controlledOpen = open
			}
		}
		d.OnClick = func(key string) {
			if key == "3" {
				controlledOpen = false
			}
			controlledStatus.SetText("受控状态：已选择 " + key)
		}
		return d
	}()
)

// ── 带下拉框的按钮（官方 dropdown-button）───────────────────────────

var (
	buttonStatus     = widgets.NewTextView("按钮状态：未操作")
	dropBtnDefault   = func() *widgets.DropdownButton {
		db := widgets.NewDropdownButton("Dropdown",
			&widgets.MenuItem{Key: "1", Label: "按钮菜单一", Icon: "user"},
			&widgets.MenuItem{Key: "2", Label: "按钮菜单二", Icon: "user"},
			&widgets.MenuItem{Key: "3", Label: "危险菜单", Icon: "user", Danger: true},
		)
		db.HitLabel = "ddbtn-trigger"
		db.OnClick = func() { buttonStatus.SetText("按钮状态：左侧点击") }
		db.OnMenuClick = func(key string) { buttonStatus.SetText("按钮状态：菜单 " + key) }
		return db
	}()
	dropBtnCustom = func() *widgets.DropdownButton {
		db := widgets.NewDropdownButton("自定义图标",
			&widgets.MenuItem{Key: "1", Label: "自定义一"},
			&widgets.MenuItem{Key: "2", Label: "自定义二"},
		)
		db.Icon = "user"
		db.HitLabel = "ddbtn-icon-trigger"
		return db
	}()
	dropBtnDisabled = func() *widgets.DropdownButton {
		db := widgets.NewDropdownButton("禁用按钮",
			&widgets.MenuItem{Key: "1", Label: "禁用菜单项"},
		)
		db.Disabled = true
		db.HitLabel = "ddbtn-disabled-trigger"
		return db
	}()
	dropBtnDanger = func() *widgets.DropdownButton {
		db := widgets.NewDropdownButton("危险按钮",
			&widgets.MenuItem{Key: "1", Label: "危险按钮菜单"},
		)
		db.Danger = true
		db.HitLabel = "ddbtn-danger-trigger"
		return db
	}()
)

// ── 加载中状态（官方 loading）───────────────────────────────────────

var (
	loadingStatus = widgets.NewTextView("加载状态：未操作")
	dropBtnLoad   = func() *widgets.DropdownButton {
		db := widgets.NewDropdownButton("Submit",
			&widgets.MenuItem{Key: "1", Label: "Submit and continue"},
		)
		db.Type = widgets.TypePrimary
		db.Loading = true
		db.HitLabel = "ddbtn-load-trigger"
		db.OnMenuClick = func(key string) { loadingStatus.SetText("加载状态：已提交 " + key) }
		return db
	}()
	dropBtnLoadSmall = func() *widgets.DropdownButton {
		db := widgets.NewDropdownButton("Submit",
			&widgets.MenuItem{Key: "1", Label: "Submit and continue"},
		)
		db.Type = widgets.TypePrimary
		db.Size = widgets.DropdownButtonSizeSmall
		db.Loading = true
		db.HitLabel = "ddbtn-load-small-trigger"
		db.OnMenuClick = func(key string) { loadingStatus.SetText("加载状态：小号提交 " + key) }
		return db
	}()
)

// ── 菜单可选选择（官方 selectable）──────────────────────────────────

var (
	selectStatus = widgets.NewTextView("可选状态：未选择")
	selectBtn    = widgets.NewButton("可选下拉")
	selectDrop   = func() *widgets.Dropdown {
		d := widgets.NewDropdown(selectBtn,
			&widgets.MenuItem{Key: "1", Label: "可选一"},
			&widgets.MenuItem{Key: "2", Label: "可选二"},
			&widgets.MenuItem{Key: "3", Label: "可选三"},
		)
		d.Selectable = true
		d.DefaultSelectedKeys = []string{"3"}
		d.OnClick = func(key string) { selectStatus.SetText("可选状态：已选 " + key) }
		return d
	}()
)

func main() {
	launcher.Main(doc.Meta{
		ID: "dropdown", Title: "Dropdown 下拉菜单", Group: doc.GroupControl,
		What: []string{
			"向下弹出的命令列表：trigger 支持 hover（默认，150/100ms 延迟）/ click / contextMenu 组合；disabled 禁触发",
			"placement 六向（默认 bottomLeft）+ 4px 垂直间距；arrow 箭头（Show 时占 8px）/ pointAtCenter 面板平移；autoAdjustOverflow 溢出翻转/挤压",
			"菜单项：icon 槽 14+8 / extra 右推 / danger / disabled / divider / 分组 / 子菜单右侧弹出（多层） / selectable·multiple·selectedKeys",
			"open 受控 + onOpenChange(open, source trigger|menu)；autoFocus 聚焦菜单支持 ↑↓/Enter/→/←/Esc 并把焦点还给触发控件",
			"Dropdown.Button：左标准按钮 + 右 32×32 图标触发（默认 bottomRight、more 图标），compact 分角圆角与 1px 重叠",
			"官方 18 demo 映射 12 卡；popupRender/render-panel/sub-menu-debug/icon-debug/menu-full 为 N/A（见对齐卡）",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "悬停展开；图标/禁用/危险/分割线/extra；点击项回调状态（官方 basic/item/event）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					basicDrop,
					statusWidget(basicStatus, "dropdown-basic-status"),
				}}
			}},
			{Title: "额外节点", Note: "extra 右对齐（16 前距 / 12 字号 / 描述色；官方 extra）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					extraDrop,
					statusWidget(extraStatus, "dropdown-extra-status"),
				}}
			}},
			{Title: "弹出位置", Note: "六向 placement：bottomLeft（默认）/bottom/bottomRight/topLeft/top/topRight（官方 placement）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return twoRowNode(placementDrops)
			}},
			{Title: "箭头", Note: "arrow=true：16×8 箭头凸出面板 8px，面板间距 12px（官方 arrow）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return twoRowNode(arrowDrops)
			}},
			{Title: "箭头指向", Note: "arrow.pointAtCenter：箭头尖端指向触发元素中心，面板按 antd 公式平移（官方 arrow-center）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return twoRowNode(arrowCenterDrops)
			}},
			{Title: "触发方式", Note: "hover 默认与 click 切换；点击触发支持外点/Esc/再次点击关闭（官方 trigger）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					widgets.Row{Gap: 12, CrossAlign: scene.CrossCenter, Children: []ui.Widget{hoverDrop, clickDrop}},
					statusWidget(triggerStatus, "dropdown-trigger-status"),
				}}
			}},
			{Title: "右键菜单", Note: "trigger=contextMenu：以指针点为锚弹出（+4px），左键/外点关闭（官方 context-menu）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					ctxDrop,
					statusWidget(ctxStatus, "dropdown-ctx-status"),
				}}
			}},
			{Title: "多级菜单", Note: "分组标题 + 列表缩进 8 + 子菜单右侧弹出/嵌套/禁用不展开（官方 sub-menu）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					subDrop,
					statusWidget(subStatus, "dropdown-sub-status"),
				}}
			}},
			{Title: "菜单隐藏方式", Note: "受控 open：菜单项 1/2 的关闭回调被忽略保持打开；项 3 在 OnClick 置 open=false 关闭（官方 overlay-open）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					controlledDrop,
					statusWidget(controlledStatus, "dropdown-controlled-status"),
				}}
			}},
			{Title: "带下拉框的按钮", Note: "Dropdown.Button：默认/自定义图标/禁用/危险；默认 placement=bottomRight（官方 dropdown-button）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					widgets.Row{Gap: 12, CrossAlign: scene.CrossCenter, Children: []ui.Widget{
						dropBtnDefault, dropBtnCustom, dropBtnDisabled, dropBtnDanger,
					}},
					statusWidget(buttonStatus, "dropdown-button-status"),
				}}
			}},
			{Title: "加载中状态", Note: "Dropdown.Button loading 只作用于左按钮（右钮仍可展开菜单；官方 loading）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					widgets.Row{Gap: 12, CrossAlign: scene.CrossCenter, Children: []ui.Widget{
						dropBtnLoad, dropBtnLoadSmall,
					}},
					statusWidget(loadingStatus, "dropdown-loading-status"),
				}}
			}},
			{Title: "菜单可选选择", Note: "selectable + defaultSelectedKeys=['3']：选中项主色文字 + PrimaryBg 底（官方 selectable）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					selectDrop,
					statusWidget(selectStatus, "dropdown-select-status"),
				}}
			}},
		},
		API: []doc.APIRow{
			{Name: "NewDropdown / Child", Type: "func(child ui.Widget, items ...*MenuItem) *Dropdown", Desc: "触发控件 + 初始菜单项"},
			{Name: "Items / MenuItem", Type: "[]*MenuItem", Desc: "Key/Label/Icon/Extra/Disabled/Danger/Divider/Group/Children（子菜单）"},
			{Name: "Trigger", Type: "[]DropdownTrigger", Default: "[Hover]", Desc: "Hover（默认，150/100ms 延迟）/ Click / ContextMenu，可组合"},
			{Name: "Placement", Type: "DropdownPlacement", Default: "BottomLeft", Desc: "六向：BottomLeft/Bottom/BottomRight/TopLeft/Top/TopRight；offset 4/12"},
			{Name: "Arrow / ArrowPointAtCenter", Type: "bool / bool", Default: "false / false", Desc: "16×8 箭头凸出 8px；指向中心时面板平移（锚中心 ±20）"},
			{Name: "AutoAdjustOverflow / Disabled", Type: "*bool / bool", Default: "nil(true) / false", Desc: "溢出翻转/挤压；禁用触发（Button 子控件同步置灰）"},
			{Name: "Open / OnOpenChange", Type: "*bool / func(open bool, source DropdownOpenSource)", Desc: "受控开合；source=Trigger（触发/外点/Esc）或 Menu（项点击）"},
			{Name: "AutoFocus / MouseEnterDelay / MouseLeaveDelay", Type: "bool / *time.Duration / *time.Duration", Default: "false / 150ms / 100ms", Desc: "聚焦菜单（↑↓ Enter →← Esc 焦点归还）；悬停延迟"},
			{Name: "Selectable / Multiple / SelectedKeys / DefaultSelectedKeys / OnSelect", Type: "bool / bool / []string / []string / func(key string, selected bool)", Desc: "选中态（Primary 文字+PrimaryBg 底）；多选点项不关闭；受控集合只读显示"},
			{Name: "SubMenuOpenDelay / SubMenuCloseDelay", Type: "*time.Duration", Default: "100ms", Desc: "子菜单悬停延迟；多层递归右侧弹出；禁用不展开"},
			{Name: "NewDropdownButton / Dropdown.Button", Type: "func(text string, items ...*MenuItem) *DropdownButton", Desc: "Text/Type/Size/Danger/Loading/LoadingDelay/LoadingIcon/Disabled/Icon/OnClick/HitLabel + Dropdown 配置（Placement 默认 BottomRight，OnMenuClick）"},
			{Name: "Show / ShowAt / Close / IsOpen / DestroyOnHidden", Type: "方法 / bool", Desc: "程序化开合；Table 筛选显式锚；内置菜单关闭即销毁（无隐藏 DOM 态）"},
		},
	})
}
