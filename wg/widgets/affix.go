package widgets

// ── Affix 固钉（antd 对齐）────────────────────────────────────────
//
// 官方语义（antd 5.29.3 components/affix）：
//   - 未固定：子内容在文档流正常绘制；
//   - 固定：子内容转 position:fixed，原位置留等高占位；触发条件按
//     “占位相对滚动视口的位置”判定（顶部 offsetTop / 底部 offsetBottom）；
//   - offsetTop/offsetBottom 可选：都没设时顶部按 0，只设底部时顶部不判定；
//   - onChange 只在固定态翻转时回调一次。
//
// wg 落地：最近的 Scroll 祖先提供视口（BuildContext.Scroll 作用域），
// Scroll 在布局落定后按官方公式结算并绘制固定层（scroll_fixed.go）。
// 无 Scroll 祖先时惰性（无滚动即无固定需求）。

import (
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// Affix 是固钉（滚动越过阈值后把子内容钉在滚动视口）。
type Affix struct {
	controlBase
	Child ui.Widget
	// OffsetTop 顶部阈值（占位顶进入视口顶后该距离内固定）；nil 按官方
	// undefined 语义：与 OffsetBottom 同时为 nil 时按 0，否则不参与顶部判定。
	OffsetTop *float32
	// OffsetBottom 底部阈值（占位底越过视口底上方该距离时吸底）；nil 不参与。
	OffsetBottom *float32
	// OnAffixChange 固定态翻转回调（每次翻转一次）。
	OnAffixChange func(affixed bool)
	// Bound 非 nil 时是固定项的活动容器（CSS position:sticky 包含块）：
	// 顶部固定内容不会越过该节点底边，随容器一起滚出视口。
	Bound *scene.Node

	affixed bool
	// lastW/lastH 是流内实测尺寸：固定帧用它生成等高占位与固定宽。
	lastW, lastH float32
}

// NewAffix 创建固钉。
func NewAffix(child ui.Widget) *Affix {
	return &Affix{Child: child}
}

// Affixed 返回当前是否固定态。
func (a *Affix) Affixed() bool { return a.affixed }

// Build 实现 ui.Widget。
func (a *Affix) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(a)
	scope := ctx.Scroll
	if scope == nil {
		// 无滚动祖先：惰性。祖先消失时清掉可能残留的固定态。
		a.affixed = false
		a.node = buildChild(ctx, a.Child)
		return a.node
	}
	if a.affixed {
		return a.buildFixed(ctx, scope)
	}
	child := buildChild(ctx, a.Child)
	if child == nil {
		child = scene.Empty()
	}
	scope.RegisterFixed(ui.FixedItem{
		Placeholder: child, OffsetTop: a.OffsetTop, OffsetBottom: a.OffsetBottom,
		Bound: a.Bound, Affixed: false, Key: a, OnChange: a.onAffixed,
	})
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(a, func() {
			if s := child.Size(); s.W > 0 && s.H > 0 {
				a.lastW, a.lastH = s.W, s.H
			}
		})
	}
	a.node = child
	return child
}

// buildFixed 构建固定帧：内容交给 Scroll 固定层，流内返回等高占位。
func (a *Affix) buildFixed(ctx *ui.BuildContext, scope ui.ScrollScope) *scene.Node {
	child := buildChild(ctx, a.Child)
	if child == nil {
		child = scene.Empty()
	}
	w := a.lastW
	if w <= 0 {
		w = child.Size().W
	}
	// 固定内容锁宽到流内实测宽：同一宽度下自然高度与流内一致（antd 的
	// fixed 宽 = 占位宽；子内容在固定框内按原宽换行）。
	wrap := scene.Box(scene.BoxSpec{})
	if w > 0 {
		wrap.SetWidth(w)
	}
	wrap.Add(child)
	cs := scene.Unbounded()
	if w > 0 {
		cs = scene.NewConstraints(w, w, 0, scene.Inf)
	}
	h := wrap.Layout(cs).H
	if h <= 0 {
		h = a.lastH
	}
	ph := scene.Box(scene.BoxSpec{}).SetSize2(w, h)
	scope.RegisterFixed(ui.FixedItem{
		Placeholder: ph, Content: wrap,
		OffsetTop: a.OffsetTop, OffsetBottom: a.OffsetBottom,
		Bound: a.Bound, Affixed: true, Key: a, OnChange: a.onAffixed,
	})
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(a, func() {
			// 布局后的真实尺寸回写占位（内容重排/字体变化时保持等高）。
			if s := wrap.Size(); s.W > 0 && s.H > 0 {
				a.lastW, a.lastH = s.W, s.H
				if diffF(ph.Size().H, s.H) > 0.5 || diffF(ph.Size().W, s.W) > 0.5 {
					ph.SetSize2(s.W, s.H)
				}
			}
		})
	}
	a.node = ph
	return ph
}

// onAffixed 由 Scroll 结算在翻转时调用（UI 线程、布局落定后）。
func (a *Affix) onAffixed(v bool) {
	if a.affixed == v {
		return
	}
	a.affixed = v
	if a.OnAffixChange != nil {
		a.OnAffixChange(v)
	}
	a.MarkDirty() // 结构切换（流内 ↔ 占位/固定层）在下一帧重建完成
}

func diffF(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}
