package chrome

import "testing"

func TestEdgesEightDirections(t *testing.T) {
	const w, h = 800, 600
	cases := []struct {
		name string
		x, y int
		want uint32
	}{
		{"left", 2, 300, 4},
		{"right", 798, 300, 8},
		{"top", 400, 2, 1},
		{"bottom", 400, 598, 2},
		{"top-left", 2, 2, 1 | 4},
		{"top-right", 798, 2, 1 | 8},
		{"bottom-left", 2, 598, 2 | 4},
		{"bottom-right", 798, 598, 2 | 8},
		{"inside", 400, 300, 0},
		{"outside", -1, 300, 0},
	}
	for _, c := range cases {
		if got := Edges(c.x, c.y, w, h); got != c.want {
			t.Fatalf("%s: edges(%d,%d)=%#x want %#x", c.name, c.x, c.y, got, c.want)
		}
	}
}

func TestButtonAt(t *testing.T) {
	const w = 800
	cases := []struct {
		x    int
		want Button
	}{
		{w - 15, Close},
		{w - 45, Maximize},
		{w - 75, Minimize},
		{w - 100, None},
		{0, None},
	}
	for _, c := range cases {
		if got := ButtonAt(c.x, w); got != c.want {
			t.Fatalf("ButtonAt(%d)=%v want %v", c.x, got, c.want)
		}
	}
	if ButtonAt(10, 80) != None {
		t.Fatal("窄窗不应命中按钮")
	}
}

// TestHitPrecedence 锁定：边缘优先于标题栏按钮；标题栏内非边缘才 hover 按钮；
// 客户区边缘仍返回 resize edge。
func TestHitPrecedence(t *testing.T) {
	const w, h, csd = 800, 600, 30
	if m := Hit(400, 2, w, h, csd); m.Edge != 1 || m.Hover != None || !m.InTitle {
		t.Fatalf("标题栏上边缘应 resize 且不 hover: %+v", m)
	}
	if m := Hit(w-15, 15, w, h, csd); m.Edge != 0 || m.Hover != Close || !m.InTitle {
		t.Fatalf("标题栏按钮 hover 错误: %+v", m)
	}
	if m := Hit(400, 15, w, h, csd); m.Edge != 0 || m.Hover != None || !m.InTitle {
		t.Fatalf("标题空白区不应 hover: %+v", m)
	}
	if m := Hit(2, 300, w, h, csd); m.Edge != 4 || m.Hover != None || m.InTitle {
		t.Fatalf("客户区左边缘应 resize: %+v", m)
	}
	if m := Hit(400, 300, w, h, csd); m.Edge != 0 || m.InTitle {
		t.Fatalf("客户区内部无命中: %+v", m)
	}
}

func TestStateTransitions(t *testing.T) {
	var s State
	if s.SetHover(Close) != true || s.Hover != Close {
		t.Fatal("hover 首次应变化")
	}
	if s.SetHover(Close) != false {
		t.Fatal("同 hover 不应重复变化")
	}
	s.PressDown(Close)
	if s.Press != Close {
		t.Fatal("press 未记录")
	}
	if got := s.PressUp(); got != Close || s.Press != None {
		t.Fatalf("press release 错误: %v %v", got, s.Press)
	}
	s.SetEdge(1 | 8)
	if !s.InEdge() {
		t.Fatal("edge 状态丢失")
	}
	s.SetEdge(0)
	if s.InEdge() {
		t.Fatal("edge 应清除")
	}
	snap := State{Active: true, Tiled: true, Fullscreen: true, Hover: Minimize, Press: Maximize}.Snapshot(true)
	if !snap.Active || !snap.Tiled || !snap.Fullscreen || !snap.Maximized ||
		snap.Hover != Minimize || snap.Press != Maximize {
		t.Fatalf("snapshot 错误: %+v", snap)
	}
}
