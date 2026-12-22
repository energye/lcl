// Package chrome 是 Wayland CSD（客户端装饰）的纯状态/命中模型。
//
// 不含绘制、socket、窗口对象；壳把指针事件喂给 Motion/State，Presenter
// 只消费 Snapshot。目的：把“边缘优先/标题栏按钮 hover/press/光标恢复”
// 的隐式调用顺序收敛为可单测的状态机。
package chrome

// Button 是标题栏按钮（与既有顺序一致：0=None 1=Close 2=Max 3=Min）。
type Button int

const (
	None Button = iota
	Close
	Maximize
	Minimize
)

// ButtonAt 返回标题栏 x 所在按钮（按钮宽 30 DIP，靠右排布）。
func ButtonAt(x, w int) Button {
	const bw = 30
	if w < bw*3 {
		return None
	}
	switch {
	case x >= w-bw:
		return Close
	case x >= w-bw*2:
		return Maximize
	case x >= w-bw*3:
		return Minimize
	}
	return None
}

// Edges 返回 (x,y) 命中的缩放边（xdg_toplevel resize_edge 位：
// top=1 bottom=2 left=4 right=8）。边 8px、四角 12px（GTK 语义）。
func Edges(x, y, w, h int) uint32 {
	const e = 8
	const corner = 12
	if x < 0 || y < 0 || x >= w || y >= h {
		return 0
	}
	ex, ey := e, e
	if (x < corner || x >= w-corner) && (y < corner || y >= h-corner) {
		ex, ey = corner, corner
	}
	var edges uint32
	if y < ey {
		edges |= 1
	}
	if y >= h-ey {
		edges |= 2
	}
	if x < ex {
		edges |= 4
	}
	if x >= w-ex {
		edges |= 8
	}
	return edges
}

// Motion 是一次指针位置的纯命中结果。
type Motion struct {
	Edge    uint32
	Hover   Button // 仅标题栏非边缘区有效
	InTitle bool
}

// Hit 计算指针位置的边缘/标题栏/按钮命中（边缘优先于标题栏按钮）。
func Hit(x, y, w, h, csd int) Motion {
	m := Motion{Edge: Edges(x, y, w, h)}
	m.InTitle = csd > 0 && y < csd
	if m.InTitle && m.Edge == 0 {
		m.Hover = ButtonAt(x, w)
	}
	return m
}

// State 是窗口装饰的交互状态（UI 线程独占）。
type State struct {
	Active     bool
	Tiled      bool
	Fullscreen bool
	Hover      Button
	Press      Button
	Edge       uint32
}

// Snapshot 是给 Presenter/绘制的不可变快照。
type Snapshot struct {
	Active     bool
	Tiled      bool
	Fullscreen bool
	Hover      Button
	Press      Button
	Maximized  bool
}

// Snapshot 返回当前状态快照（maximized 来自窗口对象）。
func (s State) Snapshot(maximized bool) Snapshot {
	return Snapshot{
		Active: s.Active, Tiled: s.Tiled, Fullscreen: s.Fullscreen,
		Hover: s.Hover, Press: s.Press, Maximized: maximized,
	}
}

// SetHover 更新悬停按钮；返回是否变化（Presenter 只在此刻重绘标题栏）。
func (s *State) SetHover(b Button) bool {
	if s.Hover == b {
		return false
	}
	s.Hover = b
	return true
}

// PressDown 记录按下按钮（标题栏按钮交互）。
func (s *State) PressDown(b Button) { s.Press = b }

// PressUp 清除按下并返回按下时的按钮（调用方判断是否在同一按钮内激活）。
func (s *State) PressUp() Button {
	b := s.Press
	s.Press = None
	return b
}

// SetEdge 更新当前缩放边缘（0=不在边缘）。
func (s *State) SetEdge(e uint32) { s.Edge = e }

// InEdge 报告指针是否在缩放边缘。
func (s *State) InEdge() bool { return s.Edge != 0 }
