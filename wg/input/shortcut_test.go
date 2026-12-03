package input

import (
	"reflect"
	"testing"
)

type saveIntent struct{}

func ctrlS() *KeyEvent { return &KeyEvent{Kind: KeyDown, Code: CodeS, Mods: ModControl} }

func saveAction(ran *int) IntentAction {
	return func(_ *ActionContext, in Intent) {
		if _, ok := in.(saveIntent); ok {
			*ran++
		}
	}
}

// 子树快捷键命中 → Intent 向上找到 Action 执行并消费。
func TestSubtreeShortcutActions(t *testing.T) {
	root, child := tree()
	d := NewDispatcher(root)
	d.SetFocus(child)
	ran := 0
	d.Merge(root, Handler{
		Shortcut: map[Shortcut]Intent{{Mods: ModControl, Code: CodeS}: saveIntent{}},
		Actions:  map[reflect.Type]IntentAction{reflect.TypeOf(saveIntent{}): saveAction(&ran)},
	})
	if !d.Key(ctrlS()) {
		t.Fatal("子树快捷键应消费按键")
	}
	if ran != 1 {
		t.Fatalf("action ran=%d", ran)
	}
	if d.Key(&KeyEvent{Kind: KeyUp, Code: CodeS, Mods: ModControl}) {
		t.Fatal("KeyUp 不应触发快捷键")
	}
	if d.Key(&KeyEvent{Kind: KeyDown, Code: CodeS}) {
		t.Fatal("无修饰不应命中")
	}
}

// 焦点节点 Key 回调优先于快捷键：控件自己处理过的键不得再触发动作。
func TestLeafKeyBeatsShortcut(t *testing.T) {
	root, child := tree()
	d := NewDispatcher(root)
	d.SetFocus(child)
	leaf, shortcut := 0, 0
	d.Set(child, Handler{Key: func(*KeyEvent) bool { leaf++; return true }})
	d.Merge(root, Handler{
		Shortcut: map[Shortcut]Intent{{Mods: ModControl, Code: CodeS}: saveIntent{}},
		Actions:  map[reflect.Type]IntentAction{reflect.TypeOf(saveIntent{}): saveAction(&shortcut)},
	})
	if !d.Key(ctrlS()) {
		t.Fatal("应被叶子 Key 消费")
	}
	if leaf != 1 || shortcut != 0 {
		t.Fatalf("leaf=%d shortcut=%d", leaf, shortcut)
	}
}

// 子树未命中 → 应用级快捷键兜底；子树命中时应用级不执行。
func TestAppShortcutFallback(t *testing.T) {
	root, child := tree()
	d := NewDispatcher(root)
	d.SetFocus(child)
	appRan, subRan := 0, 0
	d.AppShortcut(Shortcut{Mods: ModControl, Code: CodeS}, saveIntent{})
	d.AppAction(reflect.TypeOf(saveIntent{}), func(_ *ActionContext, in Intent) { appRan++ })
	if !d.Key(ctrlS()) || appRan != 1 {
		t.Fatalf("应用级应兜底 appRan=%d", appRan)
	}
	d.Merge(root, Handler{
		Shortcut: map[Shortcut]Intent{{Mods: ModControl, Code: CodeS}: saveIntent{}},
		Actions:  map[reflect.Type]IntentAction{reflect.TypeOf(saveIntent{}): func(*ActionContext, Intent) { subRan++ }},
	})
	d.Key(ctrlS())
	if subRan != 1 || appRan != 1 {
		t.Fatalf("子树应优先 subRan=%d appRan=%d", subRan, appRan)
	}
}

// 快捷键命中但没有任何 Action：仍消费（不得落成字符/继续冒泡）。
func TestIntentWithoutActionConsumed(t *testing.T) {
	root, child := tree()
	d := NewDispatcher(root)
	d.SetFocus(child)
	d.Merge(root, Handler{Shortcut: map[Shortcut]Intent{{Mods: ModControl, Code: CodeS}: saveIntent{}}})
	if !d.Key(ctrlS()) {
		t.Fatal("命中快捷键即应消费")
	}
}
