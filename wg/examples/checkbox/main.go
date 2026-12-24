package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 官方 demo 映射（antd 5.29.3 check-all 语义由示例宿主聚合）：
// 基本用法 / 不可用 / 受控的 Checkbox / Checkbox 组 / 全选 / 布局（选项换行）。

var basic = widgets.NewCheckbox("Checkbox", false)

var (
	disOff = widgets.NewCheckbox("", false)
	disMid = widgets.NewCheckbox("", false)
	disOn  = widgets.NewCheckbox("", true)
)

type ctrlDemo struct {
	checked  bool
	disabled bool
	cb       *widgets.Checkbox
	toggle   *widgets.Button
	disable  *widgets.Button
}

var ctrl ctrlDemo

func (c *ctrlDemo) label() string {
	state, dis := "Unchecked", "Enabled"
	if c.checked {
		state = "Checked"
	}
	if c.disabled {
		dis = "Disabled"
	}
	return fmt.Sprintf("%s-%s", state, dis)
}

// sync 把宿主状态写回池化控件（官方受控语义：value/disabled 驱动渲染）。
func (c *ctrlDemo) sync() {
	c.cb.Checked = c.checked
	c.cb.Disabled = c.disabled
	c.cb.Label = c.label()
}

var groupDemo struct {
	g1, g2, g3 *widgets.CheckboxGroup
}

type checkAllDemo struct {
	parent *widgets.Checkbox
	group  *widgets.CheckboxGroup
	values []string
}

var checkAll checkAllDemo

func (ca *checkAllDemo) sync() {
	all := len(ca.group.Options)
	ca.parent.Checked = len(ca.values) == all
	ca.parent.Indeterminate = len(ca.values) > 0 && len(ca.values) < all
}

var layoutGroup *widgets.CheckboxGroup

func init() {
	disOff.Disabled = true
	disMid.Disabled, disMid.Indeterminate = true, true
	disOn.Disabled = true

	ctrl.checked = true
	ctrl.cb = widgets.NewCheckbox(ctrl.label(), true)
	ctrl.cb.OnChange = func(v bool) {
		ctrl.checked = v
		ctrl.cb.Label = ctrl.label()
		ctrl.cb.MarkDirty()
	}
	ctrl.toggle = widgets.NewButton("切换勾选")
	ctrl.toggle.Size = ui.SizeMedium
	ctrl.toggle.OnClick = func() {
		ctrl.checked = !ctrl.checked
		ctrl.sync()
		ctrl.cb.MarkDirty()
	}
	ctrl.disable = widgets.NewButton("切换禁用")
	ctrl.disable.Size = ui.SizeMedium
	ctrl.disable.OnClick = func() {
		ctrl.disabled = !ctrl.disabled
		ctrl.sync()
		ctrl.cb.MarkDirty()
	}

	groupDemo.g1 = &widgets.CheckboxGroup{Options: []string{"Apple", "Pear", "Orange"}, Values: []string{"Apple"}}
	groupDemo.g2 = &widgets.CheckboxGroup{Options: []string{"Apple", "Pear", "Orange"}, Values: []string{"Pear"}}
	groupDemo.g3 = &widgets.CheckboxGroup{Options: []string{"Apple", "Pear", "Orange"}, Values: []string{"Apple"}, Disabled: true}

	checkAll.group = &widgets.CheckboxGroup{Options: []string{"Apple", "Pear", "Orange"}}
	checkAll.values = []string{"Apple", "Orange"}
	checkAll.group.Values = append([]string(nil), checkAll.values...)
	checkAll.parent = widgets.NewCheckbox("Check all", false)
	checkAll.sync()
	checkAll.group.OnChange = func(vs []string) {
		checkAll.values = append([]string(nil), vs...)
		checkAll.sync()
		checkAll.parent.MarkDirty()
	}
	checkAll.parent.OnChange = func(on bool) {
		if on {
			checkAll.values = append([]string(nil), checkAll.group.Options...)
		} else {
			checkAll.values = nil
		}
		checkAll.group.Values = append([]string(nil), checkAll.values...)
		checkAll.sync()
		checkAll.parent.MarkDirty()
		checkAll.group.MarkDirty()
	}

	layoutGroup = &widgets.CheckboxGroup{Options: []string{"L1", "L2", "L3", "L4", "L5"}}
}

// fixedWidth 复现官方 layout demo 的受限宽度容器（Row/Col 不支持，演示 Wrap）。
func fixedWidth(w float32, c ui.Widget) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		n := ctx.Build(c)
		n.SetWidth(w)
		return n
	})
}

func main() {
	launcher.Main(doc.Meta{
		ID: "checkbox", Title: "Checkbox 复选框", Group: doc.GroupControl,
		What: []string{
			"多选/状态标记：点击或按 Space 切换；antd 5.29.3 对齐（勾形矩阵几何、半选 8×8 方块、hover 三态、波浪）",
			"Checkbox.Group：column-gap 8 + 自动换行，选中集合按 options 顺序回报（antd onChange 语义）",
			"indeterminate 只负责样式：点击只切换 checked，聚合态由宿主在 OnChange 里派生（官方 check-all demo 同构）",
		},
		Demos: []doc.Demo{
			{Title: "基本用法", Note: "官方 basic：Box 16×16/圆角 4；勾选主色实底+2px 白勾（官方 inner::after 矩阵几何）；未选 hover 边框转主色", Build: func(ctx *ui.BuildContext) ui.Widget {
				return basic
			}},
			{Title: "不可用", Note: "官方 disabled 三态：未选/半选/已选；底 colorBgContainerDisabled、记号与 label 转 colorTextDisabled，无 hover/波纹", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 8)
				col.Add(ctx.Build(disOff))
				col.Add(ctx.Build(disMid))
				col.Add(ctx.Build(disOn))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "受控的 Checkbox", Note: "官方 controller：宿主状态驱动 checked/disabled，按钮切换；label 文案同步 Checked/Unchecked-Disabled/Enabled", Build: func(ctx *ui.BuildContext) ui.Widget {
				ctrl.sync()
				col := scene.Flex(scene.Vertical, 12)
				col.Add(ctx.Build(ctrl.cb))
				row := scene.Flex(scene.Horizontal, 10)
				row.Add(ctx.Build(ctrl.toggle))
				row.Add(ctx.Build(ctrl.disable))
				col.Add(row)
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "Checkbox 组", Note: "官方 group：三组（默认/另选/整组禁用）；列间距 8、可换行；选中集合按 options 顺序回报", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 16)
				col.Add(ctx.Build(groupDemo.g1))
				col.Add(ctx.Build(groupDemo.g2))
				col.Add(ctx.Build(groupDemo.g3))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "全选", Note: "官方 check-all：父级 indeterminate/checked 由选中集合派生；点父级全选/清空，点组项回写聚合态", Build: func(ctx *ui.BuildContext) ui.Widget {
				checkAll.sync()
				checkAll.group.Values = append([]string(nil), checkAll.values...)
				col := scene.Flex(scene.Vertical, 12)
				col.Add(ctx.Build(checkAll.parent))
				line := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Split)}).SetHeight(1)
				line.SetWidth(220)
				col.Add(line)
				col.Add(ctx.Build(checkAll.group))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "布局（选项换行）", Note: "官方 layout 用 Row/Col + Group children（不支持）：以定宽 160 容器演示 Group 的 flex-wrap 语义（3/2 两行）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return fixedWidth(160, layoutGroup)
			}},
		},
		API: []doc.APIRow{
			{Name: "NewCheckbox", Type: "func(label string, checked bool) *Checkbox", Desc: "构造"},
			{Name: "Checked", Type: "bool", Desc: "勾选状态（受控字段：点击 toggle 后触发 OnChange）"},
			{Name: "Indeterminate", Type: "bool", Default: "false", Desc: "半选（只负责样式）：白底灰边 + 8×8 主色方块；点击只切换 Checked"},
			{Name: "Disabled", Type: "bool", Default: "false", Desc: "禁用态（专色、无 hover/波纹/点击）"},
			{Name: "Label", Type: "string", Desc: "文字（行尾留 8 内距，整行可点）"},
			{Name: "OnChange", Type: "func(bool)", Desc: "切换回调（新 Checked 值）"},
			{Name: "CheckboxGroup", Type: "struct{Options, Values, Disabled, OnChange}", Desc: "组：Wrap 列间距 8；Values 受控同步；OnChange 按 options 顺序回报"},
		},
	})
}
