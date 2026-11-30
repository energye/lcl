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
