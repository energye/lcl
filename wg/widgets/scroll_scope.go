package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// scrollScope 是 Scroll 在 Build 子内容期间安装到 BuildContext.Scroll 的
// 视口作用域：嵌套时内层覆盖外层，Build 结束恢复。
type scrollScope struct{ owner *Scroll }

// RegisterFixed 实现 ui.ScrollScope。
func (sc *scrollScope) RegisterFixed(item ui.FixedItem) {
	sc.owner.fixedItems = append(sc.owner.fixedItems, item)
}

// ScrollOffset 实现 ui.ScrollScope。
func (sc *scrollScope) ScrollOffset() float32 { return sc.owner.Offset }

// ScrollTo 实现 ui.ScrollScope。
func (sc *scrollScope) ScrollTo(offset float32) { sc.owner.ScrollTo(offset) }

// ViewportBoundsInRoot 实现 ui.ScrollScope。
func (sc *scrollScope) ViewportBoundsInRoot() geom.Rect {
	vp := sc.owner.scrollViewport()
	if vp == nil {
		return geom.Rect{}
	}
	return vp.BoundsInRoot()
}

// buildScopedChild 在滚动作用域内构建子内容。每轮 Build 重置本轮固定项
// 登记——组件每轮重新登记，未登记即撤销（与 ui.ScrollScope 契约一致）。
func (s *Scroll) buildScopedChild(ctx *ui.BuildContext) *scene.Node {
	s.fixedItems = nil
	prev := ctx.Scroll
	ctx.Scroll = &scrollScope{owner: s}
	defer func() { ctx.Scroll = prev }()
	return buildChild(ctx, s.Child)
}
