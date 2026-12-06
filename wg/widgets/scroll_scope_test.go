package widgets

import (
	"testing"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// scopeProbe 记录 Build 期间看到的滚动作用域并向其登记一个固定项。
type scopeProbe struct {
	seen    []ui.ScrollScope
	nilSeen bool
}

func (p *scopeProbe) Build(ctx *ui.BuildContext) *scene.Node {
	if ctx.Scroll == nil {
		p.nilSeen = true
		return scene.Empty()
	}
	p.seen = append(p.seen, ctx.Scroll)
	ctx.Scroll.RegisterFixed(ui.FixedItem{Placeholder: scene.Empty()})
	return scene.Empty()
}

// multiWidget 顺序构建多个子组件（共享同一 ctx，用于观察作用域栈）。
type multiWidget struct{ parts []ui.Widget }

func (m *multiWidget) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	for _, p := range m.parts {
		col.Add(p.Build(ctx))
	}
	return col
}

// TestScrollScopeNearestWinsAndRestores 嵌套 Scroll 时内层作用域覆盖外层，
// Build 结束后恢复外层/父级作用域；固定项登记到最近的 Scroll。
func TestScrollScopeNearestWinsAndRestores(t *testing.T) {
	for _, axis := range []scene.Axis{scene.Vertical, scene.Both} {
		outerProbe := &scopeProbe{}
		innerProbe := &scopeProbe{}
		afterInner := &scopeProbe{}
		inner := &Scroll{Axis: scene.Vertical, Width: 120, Height: 60, Child: innerProbe}
		outer := &Scroll{Axis: axis, Width: 200, Height: 100,
			Child: &multiWidget{parts: []ui.Widget{outerProbe, inner, afterInner}}}

		ctx := testCtx()
		outer.Build(ctx)
		if ctx.Scroll != nil {
			t.Fatalf("axis=%v Build 结束作用域未恢复为 nil", axis)
		}
		if outerProbe.nilSeen || innerProbe.nilSeen || afterInner.nilSeen {
			t.Fatalf("axis=%v 作用域内不应为 nil: outer=%v inner=%v after=%v",
				axis, outerProbe.nilSeen, innerProbe.nilSeen, afterInner.nilSeen)
		}
		if len(outerProbe.seen) != 1 || len(innerProbe.seen) != 1 || len(afterInner.seen) != 1 {
			t.Fatalf("axis=%v 作用域登记次数异常", axis)
		}
		if outerProbe.seen[0] != afterInner.seen[0] {
			t.Fatalf("axis=%v 内层之后的兄弟应看到外层作用域", axis)
		}
		if outerProbe.seen[0] == innerProbe.seen[0] {
			t.Fatalf("axis=%v 内层应使用自己的作用域", axis)
		}
		if got := len(inner.fixedItems); got != 1 {
			t.Fatalf("axis=%v 内层固定项 = %d，应 1", axis, got)
		}
		if got := len(outer.fixedItems); got != 2 {
			t.Fatalf("axis=%v 外层固定项 = %d，应 2", axis, got)
		}
	}
}

// TestScrollScopeNoneWithoutAncestor 无 Scroll 祖先时作用域为 nil（Affix
// 惰性渲染的判定依据）。
func TestScrollScopeNoneWithoutAncestor(t *testing.T) {
	p := &scopeProbe{}
	p.Build(testCtx())
	if p.nilSeen && len(p.seen) == 0 {
		return
	}
	t.Fatalf("无 Scroll 祖先时作用域应为 nil")
}
