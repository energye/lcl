package ui

import "testing"

type overlayCtxKey string

// TestOverlayCtxKeepsCallerInherited 锁定浮层槽位上下文保留调用点 Inherited
// （React Portal 语义）：调用点（如 Form.Provider 内）上下文优先，未命中回退
// 槽位自身（容器全局）链，且不污染槽位上下文原值。
func TestOverlayCtxKeepsCallerInherited(t *testing.T) {
	slotCtx := &BuildContext{
		Inherited: func(k any) any {
			if k == overlayCtxKey("global") {
				return "g"
			}
			if k == overlayCtxKey("shadow") {
				return "slot"
			}
			return nil
		},
	}
	caller := &BuildContext{
		Inherited: func(k any) any {
			if k == overlayCtxKey("provider") {
				return "p"
			}
			if k == overlayCtxKey("shadow") {
				return "caller"
			}
			return nil
		},
	}
	got := OverlayCtx(slotCtx, caller)
	if got == slotCtx {
		t.Fatal("带 Inherited 的调用点应产出派生上下文")
	}
	if v := got.Inherited(overlayCtxKey("provider")); v != "p" {
		t.Fatalf("调用点 Inherited 应优先: %v", v)
	}
	if v := got.Inherited(overlayCtxKey("shadow")); v != "caller" {
		t.Fatalf("同名键应以调用点为准: %v", v)
	}
	if v := got.Inherited(overlayCtxKey("global")); v != "g" {
		t.Fatalf("调用点未命中应回退槽位继承链: %v", v)
	}
	if v := slotCtx.Inherited(overlayCtxKey("provider")); v != nil {
		t.Fatalf("槽位上下文不应被污染: %v", v)
	}
}
