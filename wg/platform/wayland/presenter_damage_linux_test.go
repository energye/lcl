//go:build linux

package wayland

// 双缓冲脏区账本契约：交替缓冲时必须补上“另一块跳过”的中间脏区，
// 否则落后一帧的缓冲会被整帧呈现 → 用户实测的页面闪帧。
// （用户反馈：操作后全闪、重复几次才稳、再操作又闪。）

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

func TestPendingDamagePerBuffer(t *testing.T) {
	var p [2]geom.Rect
	d1 := geom.RectXYWH(0, 0, 10, 10)
	d2 := geom.RectXYWH(100, 100, 20, 20)

	addPendingDamage(&p, d1)
	if got := claimPendingDamage(&p, 0, false, 200, 100); got != d1 {
		t.Fatalf("buf0 首取=%v，期望 %v", got, d1)
	}
	// buf1 尚未见过 d1：下一次取必须包含 d1∪d2（补中间脏区）。
	addPendingDamage(&p, d2)
	want := d1.Union(d2)
	if got := claimPendingDamage(&p, 1, false, 200, 100); got != want {
		t.Fatalf("buf1 累计脏区=%v，期望 %v（缺中间脏区→闪帧）", got, want)
	}
	// 再次取 buf0：只剩 d2。
	if got := claimPendingDamage(&p, 0, false, 200, 100); got != d2 {
		t.Fatalf("buf0 二次=%v，期望 %v", got, d2)
	}
	// 取空=整帧（防御：dirty 与账本应同步，空账按整帧兜底）。
	fullRect := geom.RectXYWH(0, 0, 200, 100)
	if got := claimPendingDamage(&p, 1, false, 200, 100); got != fullRect {
		t.Fatalf("空账本=%v，期望整帧兜底 %v", got, fullRect)
	}
	addPendingDamage(&p, d1)
	if got := claimPendingDamage(&p, 0, true, 200, 100); got != fullRect {
		t.Fatalf("full=%v，期望 %v", got, fullRect)
	}
	if !p[0].IsEmpty() {
		t.Fatalf("full 后账本未清空: %v", p[0])
	}
}
