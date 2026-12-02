package host

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// countIME 统计候选窗/组合窗摆位次数（platformIME 替身）。
type countIME struct{ sets int }

func (c *countIME) Attach() bool { return true }
func (c *countIME) Detach()      {}
func (c *countIME) HandleMessage(uint32, uintptr, uintptr) ([]input.Event, bool) {
	return nil, false
}
func (c *countIME) SetCandidates(geom.Rect) { c.sets++ }

// TestIMECaretDedupesUntilChanged 锁定组合期 IMM 摆位去重语义：
// 同一光标矩形只在第一次下发（每个 WM_IME_COMPOSITION 都重摆位实测
// 1–6.7ms 的 IMM 跨线程往返，是中文组合输入卡顿的主因）；
// STARTCOMPOSITION/SETCONTEXT 的默认处理会重置窗口位置，必须强制重摆。
func TestIMECaretDedupesUntilChanged(t *testing.T) {
	ci := &countIME{}
	r := NewRouter(nil, nil)
	r.SetIME(ci, nil)
	b := &Binder{router: r}

	a := geom.RectXYWH(10, 20, 2, 16)
	b.SetIMECaret(a)
	b.SetIMECaret(a) // 光标未动：不重复下发
	if ci.sets != 1 {
		t.Fatalf("同矩形下发 %d 次，期望 1", ci.sets)
	}
	// DefWindowProc 重置后强制重摆（同矩形也要下发）。
	b.repostIMECaret()
	if ci.sets != 2 {
		t.Fatalf("repost 后下发 %d 次，期望 2", ci.sets)
	}
	// 光标移动：重新下发。
	b.SetIMECaret(geom.RectXYWH(40, 20, 2, 16))
	if ci.sets != 3 {
		t.Fatalf("光标变化后下发 %d 次，期望 3", ci.sets)
	}
	// 回到与最近一次相同的矩形：仍视为未变化（IME 窗口已在该位置）。
	b.SetIMECaret(geom.RectXYWH(40, 20, 2, 16))
	if ci.sets != 3 {
		t.Fatalf("重复矩形下发 %d 次，期望 3", ci.sets)
	}
}

// TestIMECaretToPixels 锁定 DIP→客户区像素换算：IMM 只认客户区像素，
// 96 DPI 两者相等，150% 时不换算组合窗/候选窗整体错位。
func TestIMECaretToPixels(t *testing.T) {
	r := geom.RectXYWH(100, 200, 2, 16)
	if got := imeCaretToPixels(r, 1); got != r {
		t.Fatalf("scale=1 换算发生了变化: %v -> %v", r, got)
	}
	if got := imeCaretToPixels(r, 0); got != r {
		t.Fatalf("scale=0 应原样返回: %v", got)
	}
	want := geom.RectXYWH(150, 300, 3, 24)
	if got := imeCaretToPixels(r, 1.5); got != want {
		t.Fatalf("scale=1.5 换算 = %v，期望 %v", got, want)
	}
}
