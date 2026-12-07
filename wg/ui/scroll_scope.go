package ui

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

// ScrollScope 是组件树中最近滚动视口的契约。
//
// Scroll 组件在 Build 子内容期间把它安装到 BuildContext.Scroll：嵌套时
// 内层覆盖外层，Build 结束后恢复。固定项注册随该轮 Build 生效——组件
// 每轮重新登记，未登记即撤销。
type ScrollScope interface {
	RegisterFixed(item FixedItem)
	// ScrollOffset 返回纵向滚动偏移（DIP；单轴横向模式即该轴偏移）。
	ScrollOffset() float32
	// ScrollTo 把纵向偏移设到 offset（钳制到当前量程），立即应用到视口
	// 与滚动条，与滚轮/拖条同一条 SetScrollOffset 路径。
	ScrollTo(offset float32)
	// ViewportBoundsInRoot 返回可见视口在根坐标系的矩形：单轴取自身，
	// Both 取外层可见区域（内容是否溢出都以它为准）。
	ViewportBoundsInRoot() geom.Rect
}

// FixedItem 是滚动视口内一个“固定项”的登记描述（Affix 等组件用）。
//
// Placeholder 在文档流内占位，结算据此判断阈值；Content 是固定后绘制的
// 内容节点（nil = 只监听激活，不绘制固定内容）。阈值 nil 对应 antd
// offsetTop/offsetBottom undefined 语义；Affixed 是登记时的当前态，
// OnChange 只在结算翻转时回调一次。
type FixedItem struct {
	Placeholder  *scene.Node
	Content      *scene.Node
	OffsetTop    *float32
	OffsetBottom *float32
	Affixed      bool
	OnChange     func(affixed bool)
	// Key 是跨重建稳定的固定项身份（通常传组件自身）：结算用它保存
	// 进入固定时的水平锚点（官方 fixed 无 left，水平滚动不跟随）。
	// nil = 每次按占位当前位置锚定。
	Key any
}
