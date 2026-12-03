package ui

import (
	"reflect"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
)

// stubWidget 产出固定节点并可选注册 Key 回调。
type stubWidget struct {
	n   *scene.Node
	key bool
}

func (s stubWidget) Build(ctx *BuildContext) *scene.Node {
	if s.key {
		ctx.Input.Set(s.n, input.Handler{Key: func(*input.KeyEvent) bool { return false }})
	}
	return s.n
}

// TestShortcutsWrapperMerges 断言包装组件把快捷键增量合并到子节点
// Handler，且不覆盖子组件自己的 Key 回调。
func TestShortcutsWrapperMerges(t *testing.T) {
	n := scene.Box(scene.BoxSpec{Fill: render.Fill(geom.RGBA(1, 2, 3))}).SetSize2(10, 10)
	d := input.NewDispatcher(n)
	ctx := &BuildContext{Input: d}

	w := Shortcuts{
		Map:   map[input.Shortcut]input.Intent{{Mods: input.ModControl, Code: input.CodeS}: struct{}{}},
		Child: stubWidget{n: n, key: true},
	}
	out := w.Build(ctx)
	h, ok := d.Handler(out)
	if !ok || h.Key == nil || len(h.Shortcut) != 1 {
		t.Fatalf("合并后 handler=%+v ok=%v", h, ok)
	}

	w2 := Actions{
		Map: map[reflect.Type]input.IntentAction{
			reflect.TypeOf(struct{}{}): func(*input.ActionContext, input.Intent) {},
		},
		Child: stubWidget{n: out},
	}
	w2.Build(ctx)
	h2, _ := d.Handler(out)
	if len(h2.Actions) != 1 || h2.Key == nil || len(h2.Shortcut) != 1 {
		t.Fatalf("Actions 合并失败: %+v", h2)
	}
}
