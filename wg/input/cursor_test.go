package input

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

// TestCursorDisabledOverridesToNotAllowed 锁定禁用态光标语义（antd）：
// 命中节点 Disabled 时统一 NotAllowed，即使它没写 Cursor（也不能从祖先
// 继承 Pointer——否则禁用按钮看起来仍"可点"）。
func TestCursorDisabledOverridesToNotAllowed(t *testing.T) {
	root := scene.Stack().SetSize2(100, 100)
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Cursor: scene.CursorPointer, Label: "root"})
	child := box(40, 40, "child")
	child.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "child", Disabled: true})
	child.SetPositionKeepSize(true).SetStackPosition(geom.Pt(10, 10))
	root.Add(child)
	root.Layout(scene.Unbounded())
	d := NewDispatcher(root)

	d.Pointer(ev(PointerHover, 20, 20)) // 命中禁用子节点
	if d.Cursor() != scene.CursorNotAllowed {
		t.Fatalf("禁用节点光标 = %v，期望 CursorNotAllowed", d.Cursor())
	}
	d.Pointer(ev(PointerHover, 90, 90)) // 移到父节点空白区
	if d.Cursor() != scene.CursorPointer {
		t.Fatalf("父节点光标 = %v，期望 CursorPointer", d.Cursor())
	}

	// 显式 Pointer + Disabled 同样覆盖为 NotAllowed（组件不用逐处改）。
	child.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "child", Cursor: scene.CursorPointer, Disabled: true})
	root.Layout(scene.Unbounded())
	d.Pointer(ev(PointerHover, 20, 20))
	if d.Cursor() != scene.CursorNotAllowed {
		t.Fatalf("显式 Pointer + Disabled 光标 = %v，期望 CursorNotAllowed", d.Cursor())
	}
}

// TestRefreshCursorAfterSceneChange 锁定"光标是指针位置的纯函数"：
// 场景变化（节点删除/替换）后即使指针没有移动，也必须按新命中刷新
// 光标（Win32 WM_SETCURSOR 语义）；捕获期间沿用捕获目标的光标。
func TestRefreshCursorAfterSceneChange(t *testing.T) {
	root := scene.Stack().SetSize2(100, 100)
	child := box(40, 40, "child")
	child.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "child", Cursor: scene.CursorPointer})
	root.Add(child)
	root.Layout(scene.Unbounded())
	d := NewDispatcher(root)

	d.Pointer(ev(PointerHover, 10, 10))
	if d.Cursor() != scene.CursorPointer {
		t.Fatalf("悬停 child 光标 = %v，期望 Pointer", d.Cursor())
	}
	// 节点被移除（如浮层关闭/行删除），指针不动 → 光标回落默认。
	root.Remove(child)
	root.Layout(scene.Unbounded())
	d.RefreshCursorAt(geom.Pt(10, 10))
	if d.Cursor() != scene.CursorDefault {
		t.Fatalf("节点移除后光标 = %v，期望 Default", d.Cursor())
	}
	// 捕获期间（拖动）：即使命中变化，光标钉在按下目标上。
	child2 := box(40, 40, "child2")
	child2.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "child2", Cursor: scene.CursorText})
	child2.SetPositionKeepSize(true).SetStackPosition(geom.Pt(50, 50))
	root.Add(child2)
	root.Layout(scene.Unbounded())
	d.Pointer(ev(PointerDown, 60, 60)) // 捕获 child2（I-beam）
	d.Pointer(ev(PointerMove, 10, 10)) // 拖到空白
	if d.Cursor() != scene.CursorText {
		t.Fatalf("捕获期间光标 = %v，期望 CursorText", d.Cursor())
	}
}
