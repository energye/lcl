package ui

import (
	"reflect"

	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
)

// 快捷键/意图的声明式节点修饰（04-UI-INTERACTION.md §B8）。
//
// 两者都是包装组件：Build 子组件后，把映射**增量合并**到子组件根节点的
// Handler（Dispatcher.Merge，不覆盖子组件自己的回调）。作用域 = 该子树：
// 键从焦点沿父链冒泡时命中（见 input.Dispatcher.Key）。
//
// 用法：
//
//	ui.Shortcuts{
//	    Map: map[input.Shortcut]input.Intent{
//	        {Mods: input.ModControl, Code: input.CodeS}: SaveIntent{},
//	    },
//	    Child: ui.Actions{
//	        Map:   map[reflect.Type]input.IntentAction{reflect.TypeOf(SaveIntent{}): onSave},
//	        Child: editorPage(),
//	    },
//	}

// Shortcuts 给子树挂快捷键映射。
type Shortcuts struct {
	Map   map[input.Shortcut]input.Intent
	Child Widget
}

// Build 实现 Widget。
func (s Shortcuts) Build(ctx *BuildContext) *scene.Node {
	root := buildChild(ctx, s.Child)
	if root != nil && ctx != nil && ctx.Input != nil && len(s.Map) > 0 {
		ctx.Input.Merge(root, input.Handler{Shortcut: s.Map})
	}
	return root
}

// Actions 给子树挂意图处理器（按 Intent 动态类型匹配）。
type Actions struct {
	Map   map[reflect.Type]input.IntentAction
	Child Widget
}

// Build 实现 Widget。
func (a Actions) Build(ctx *BuildContext) *scene.Node {
	root := buildChild(ctx, a.Child)
	if root != nil && ctx != nil && ctx.Input != nil && len(a.Map) > 0 {
		ctx.Input.Merge(root, input.Handler{Actions: a.Map})
	}
	return root
}

func buildChild(ctx *BuildContext, w Widget) *scene.Node {
	if w == nil || ctx == nil {
		return nil
	}
	return w.Build(ctx)
}
