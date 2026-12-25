package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// scrollScope 是 Scroll 在 Build 子内容期间安装到 BuildContext.Scroll 的
// 视口作用域：嵌套时内层覆盖外层，Build 结束恢复。
type scrollScope struct{ owner *Scroll }

// RegisterFixed 实现 ui.ScrollScope。同一 Key 再次登记（子槽位局部重建）
// 原地更新，不重复累积条目。
func (sc *scrollScope) RegisterFixed(item ui.FixedItem) {
	if item.Key != nil {
		for i := range sc.owner.fixedItems {
			if sc.owner.fixedItems[i].Key == item.Key {
				sc.owner.fixedItems[i] = item
				return
			}
		}
	}
	sc.owner.fixedItems = append(sc.owner.fixedItems, item)
}

// ScrollOffset 实现 ui.ScrollScope。
func (sc *scrollScope) ScrollOffset() float32 { return sc.owner.Offset }

// ScrollTo 实现 ui.ScrollScope。
func (sc *scrollScope) ScrollTo(offset float32) { sc.owner.ScrollTo(offset) }

// ScrollMax 实现 ui.ScrollScope（bar.Max 在最近一轮 Scroll.Build 更新）。
func (sc *scrollScope) ScrollMax() float32 {
	if sc.owner == nil || sc.owner.bar == nil {
		return 0
	}
	return sc.owner.bar.Max
}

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
// 子内容 Slot 未被重建时，保留上次登记（子槽位局部重建会原地更新）。
func (s *Scroll) buildScopedChild(ctx *ui.BuildContext) *scene.Node {
	oldItems := s.fixedItems
	oldChild := s.scopedChild
	s.fixedItems = nil
	prev := ctx.Scroll
	ctx.Scroll = &scrollScope{owner: s}
	defer func() { ctx.Scroll = prev }()
	child := buildChild(ctx, s.Child)
	s.scopedChild = child
	if len(s.fixedItems) == 0 && len(oldItems) > 0 && child == oldChild {
		s.fixedItems = oldItems
	}
	return child
}
