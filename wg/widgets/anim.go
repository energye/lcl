package widgets

import (
	"time"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// nodeTicker 登记"节点级动画"：逐帧只标给定节点 paint 脏——伤害区=节点
// 矩形并集、层缓存保留；节点被祖先裁剪出视口时零标脏（滚出视口零呈现）。
// 这是 BuildContext.Ticker 的推荐用法（Wave/Spin/loading 同款）。
//
// owner 是 Ticker 身份（按 owner 去重）：传入跨该次构建稳定的唯一值——
// 通常是组件状态指针（*Icon/*Anchor）或本次构建产出的节点；重建后未续
// 登记的会被容器的声明代清理。
//
// 无 Ticker 的旧宿主（独立单测）退回 SetAnimating 粗通道兜底。
func nodeTicker(ctx *ui.BuildContext, owner any, nodes []*scene.Node) {
	if ctx == nil || owner == nil {
		return
	}
	visible := func() bool {
		for _, n := range nodes {
			if n == nil || !n.VisibleInTree() {
				continue
			}
			if !n.ClipRectInRoot().IsEmpty() {
				return true
			}
		}
		return false
	}
	if ctx.Ticker != nil && ctx.AfterLayout != nil {
		// 可见性门控：静止视口无动态内容时注销 Ticker（帧泵停机 → 空闲 CPU 0%），
		// 滚动/重建帧的布局后钩子发现重新进入视口再登记。节点被裁剪出视口时
		// 不再 60Hz 空转；可见时逐帧只标节点脏（伤害区=节点矩形）。
		active := false
		tick := func(time.Duration) {
			for _, n := range nodes {
				if n == nil || !n.VisibleInTree() || n.ClipRectInRoot().IsEmpty() {
					continue
				}
				n.MarkNeedsPaint()
			}
		}
		ctx.AfterLayout(owner, func() {
			if visible() {
				if !active {
					active = true
					ctx.Ticker(owner, tick)
				}
				return
			}
			if active {
				active = false
				ctx.Ticker(owner, nil)
			}
		})
		return
	}
	if ctx.Ticker != nil {
		ctx.Ticker(owner, func(time.Duration) {
			if !visible() {
				return
			}
			for _, n := range nodes {
				if n == nil || !n.VisibleInTree() || n.ClipRectInRoot().IsEmpty() {
					continue
				}
				n.MarkNeedsPaint()
			}
		})
		return
	}
	if ctx.SetAnimating != nil {
		ctx.SetAnimating(owner, true)
	}
}

// nodeTickerOff 注销节点级动画（Ticker 与粗通道兜底都清）。
func nodeTickerOff(ctx *ui.BuildContext, owner any) {
	if ctx == nil || owner == nil {
		return
	}
	if ctx.Ticker != nil {
		ctx.Ticker(owner, nil)
	}
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(owner, nil)
	}
	if ctx.SetAnimating != nil {
		ctx.SetAnimating(owner, false)
	}
}
