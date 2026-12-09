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
	if ctx.Ticker != nil {
		ctx.Ticker(owner, func(time.Duration) {
			for _, n := range nodes {
				if n == nil || !n.VisibleInTree() {
					continue
				}
				if r := n.ClipRectInRoot(); r.IsEmpty() {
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
	if ctx.SetAnimating != nil {
		ctx.SetAnimating(owner, false)
	}
}
