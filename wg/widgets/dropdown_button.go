package widgets

// ── Dropdown.Button（antd 5.29.3 对齐）─────────────────────────────
//
// 左侧标准按钮 + 右侧下拉触发按钮（Space.Compact 形态）：
//   - 右钮 32×32 icon-only（默认 more ≈ EllipsisOutlined）、左钮 margin-right −1
//     与分角圆角（左 6/0/0/6、右 0/6/6/0）；
//   - 默认 placement=bottomRight（Dropdown 默认是 bottomLeft）；
//   - disabled 同步禁用左右两钮；loading 只作用于左钮；
//   - type/size/danger 两钮共享；其余属性与 Dropdown 同语义。

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// DropdownButtonSize 是 Dropdown.Button 按钮尺寸（antd size；默认 middle）。
type DropdownButtonSize uint8

const (
	// DropdownButtonSizeMiddle 默认（32 高）。
	DropdownButtonSizeMiddle DropdownButtonSize = iota
	// DropdownButtonSizeSmall 小（24 高）。
	DropdownButtonSizeSmall
	// DropdownButtonSizeLarge 大（40 高）。
	DropdownButtonSizeLarge
)

// DropdownButton 是带下拉菜单的组合按钮（antd Dropdown.Button）。
type DropdownButton struct {
	// Text 左侧按钮文字。
	Text string
	// Type 按钮类型（默认 TypeDefault）。
	Type ButtonType
	// Size 按钮尺寸（默认 Middle）。
	Size DropdownButtonSize
	// Danger / Loading / LoadingDelay / LoadingIcon 左侧按钮状态。
	Danger       bool
	Loading      bool
	LoadingDelay time.Duration
	LoadingIcon  *Icon
	// Disabled 禁用（同步左右两钮）。
	Disabled bool
	// Icon 右侧图标名（空 = 默认 "more" ≈ EllipsisOutlined）。
	Icon string
	// HitLabel 右侧触发按钮的命中标签（空 = "dropdown-trigger"；自动化定位用）。
	HitLabel string
	// OnClick 左侧按钮点击回调。
	OnClick func()

	// 下拉菜单配置（与 Dropdown 同语义；OnMenuClick 对应 menu.onClick）。
	Items               []*MenuItem
	OnMenuClick         func(key string)
	Trigger             []DropdownTrigger
	Placement           *DropdownPlacement // nil = bottomRight
	Arrow               bool
	ArrowPointAtCenter  bool
	AutoAdjustOverflow  *bool
	AutoFocus           bool
	Open                *bool
	OnOpenChange        func(open bool, source DropdownOpenSource)
	DestroyOnHidden     bool
	MouseEnterDelay     *time.Duration
	MouseLeaveDelay     *time.Duration
	SubMenuOpenDelay    *time.Duration
	SubMenuCloseDelay   *time.Duration
	Selectable          bool
	Multiple            bool
	SelectedKeys        []string
	DefaultSelectedKeys []string
	OnSelect            func(key string, selected bool)

	drop     *Dropdown
	leftBtn  *Button
	rightBtn *Button
}

// NewDropdownButton 创建带下拉菜单的组合按钮。
func NewDropdownButton(text string, items ...*MenuItem) *DropdownButton {
	return &DropdownButton{Text: text, Items: items}
}

// Dropdown 返回内部下拉实例（诊断/自动化访问用；首次 Build 后非 nil）。
func (db *DropdownButton) Dropdown() *Dropdown {
	if db.drop == nil {
		db.drop = NewDropdown(db.rightBtn, db.Items...)
	}
	return db.drop
}

func (db *DropdownButton) ensure() {
	if db.leftBtn == nil {
		db.leftBtn = &Button{}
	}
	if db.rightBtn == nil {
		db.rightBtn = &Button{HitLabel: "dropdown-trigger"}
	}
	if db.drop == nil {
		db.drop = NewDropdown(db.rightBtn, db.Items...)
	}
}

func dropdownButtonSizeUI(s DropdownButtonSize) ui.Size {
	switch s {
	case DropdownButtonSizeSmall:
		return ui.SizeSmall
	case DropdownButtonSizeLarge:
		return ui.SizeLarge
	}
	return ui.SizeMedium
}

// Build 实现 ui.Widget。
func (db *DropdownButton) Build(ctx *ui.BuildContext) *scene.Node {
	db.ensure()
	sz := dropdownButtonSizeUI(db.Size)
	iconName := db.Icon
	if iconName == "" {
		iconName = "more"
	}
	l := db.leftBtn
	l.Text = db.Text
	l.Type = db.Type
	l.Size = sz
	l.Danger = db.Danger
	l.Loading = db.Loading
	l.LoadingDelay = db.LoadingDelay
	l.LoadingIcon = db.LoadingIcon
	l.Disabled = db.Disabled
	l.OnClick = db.OnClick
	l.HitLabel = ""

	r := db.rightBtn
	r.Text = ""
	r.Type = db.Type
	r.Size = sz
	r.Danger = db.Danger
	r.Loading = false
	r.Disabled = db.Disabled
	r.Icon = &Icon{Name: iconName}
	r.OnClick = nil
	if db.HitLabel != "" {
		r.HitLabel = db.HitLabel
	} else {
		r.HitLabel = "dropdown-trigger"
	}

	drop := db.drop
	drop.Child = r
	drop.Items = db.Items
	drop.OnClick = db.OnMenuClick
	drop.Trigger = db.Trigger
	if db.Placement != nil {
		drop.Placement = *db.Placement
	} else {
		drop.Placement = DropdownBottomRight
	}
	drop.Arrow = db.Arrow
	drop.ArrowPointAtCenter = db.ArrowPointAtCenter
	drop.AutoAdjustOverflow = db.AutoAdjustOverflow
	drop.AutoFocus = db.AutoFocus
	drop.Disabled = db.Disabled
	drop.DestroyOnHidden = db.DestroyOnHidden
	drop.Open = db.Open
	drop.OnOpenChange = db.OnOpenChange
	drop.MouseEnterDelay = db.MouseEnterDelay
	drop.MouseLeaveDelay = db.MouseLeaveDelay
	drop.SubMenuOpenDelay = db.SubMenuOpenDelay
	drop.SubMenuCloseDelay = db.SubMenuCloseDelay
	drop.Selectable = db.Selectable
	drop.Multiple = db.Multiple
	drop.SelectedKeys = db.SelectedKeys
	drop.DefaultSelectedKeys = db.DefaultSelectedKeys
	drop.OnSelect = db.OnSelect

	right := drop.Build(ctx)
	left := l.Build(ctx)
	applyCompactCorners(left, true)
	applyCompactCorners(right, false)
	left.SetMargin(geom.InLTRB(0, 0, -1, 0))
	row := scene.Flex(scene.Horizontal, 0, left, right)
	row.SetHit(scene.HitSpec{Label: "dropdown-button"})
	return row
}

// applyCompactCorners 设置组合按钮分角圆角：左钮保留左上/左下，右钮保留
// 右上/右下（中缝直角；antd Space.Compact）。
func applyCompactCorners(n *scene.Node, left bool) {
	if n == nil {
		return
	}
	b := n.Box()
	if b == nil {
		return
	}
	spec := *b
	r := spec.Radius
	if left {
		spec.Corners = &scene.Corners{TL: r, BL: r}
	} else {
		spec.Corners = &scene.Corners{TR: r, BR: r}
	}
	n.SetBox(spec)
}
