package textinput

// KeyInput 是后端可见的中性按键（宿主把平台事件换算后询问输入法）。
//
// 字段语义与平台键符号体系对齐（X11 keysym / IBus keyval 同一编码）；
// 与 input.KeyEvent 解耦是 C17 契约（textinput 只依赖 geom）。
type KeyInput struct {
	// KeyVal 是平台键符号（X11 keysym / IBus keyval）。
	KeyVal uint32
	// KeyCode 是物理键码（X11 keycode / evdev keycode；0 表示未知）。
	KeyCode uint32
	// State 是修饰位（IBus modifier 位：1=Shift,4=Control,8=Mod1,1<<6=Mod4,
	// 1<<30=release）。宿主按后端约定换算。
	State uint32
	// Down 表示按下（State 的 release 位由 FilterKey 实现方换算）。
	Down bool
}

// KeyFilter 由能同步裁决按键归属的输入法后端实现（IBus/GTK 等）。
//
// 返回 true 表示输入法已消费该键：宿主不得再把按键送入引擎键链（"IME
// 先行"，与 Windows TSF/GTK filter_keypress 同语义）。后端在裁决过程中
// 通过 Client 回调推组合/提交。
type KeyFilter interface {
	FilterKey(winID uintptr, in KeyInput) bool
}

// FilterKey 询问当前后端的输入法是否消费该键（无后端/KFA 假后端返回 false）。
func (s *Service) FilterKey(winID uintptr, in KeyInput) bool {
	s.mu.Lock()
	m := s.method
	s.mu.Unlock()
	if f, ok := m.(KeyFilter); ok {
		return f.FilterKey(winID, in)
	}
	return false
}

// HostScreen 由能提供窗口屏幕原点的宿主实现（候选窗摆位用；可选）。
type HostScreen interface {
	// ScreenOrigin 返回窗口客户区左上角的屏幕像素坐标。
	ScreenOrigin(winID uintptr) (x, y int, ok bool)
}

// HostUIA 由能异步投递到 UI 线程的宿主实现（异步 IME 后端用）。
//
// IME 的 D-Bus 泵在专属 goroutine；组合/提交等 Client 回调必须切回
// UI 线程执行（Client 契约）。RunOnUI 在 UI 线程调用时可直接执行。
type HostUIA interface {
	RunOnUI(winID uintptr, fn func())
}

// HostKeyForwarder 由宿主实现：把输入法未消费的按键原样送回引擎键链
// （GTK/Qt 在 Wayland 的 ForwardKeyEvent 等价路径；异步 IME 必需）。
type HostKeyForwarder interface {
	ForwardKey(winID uintptr, in KeyInput)
}

// HostChrome 由宿主实现：返回窗口客户区左上角相对 surface 的偏移
// （CSD 标题条；Wayland 候选定位用 surface 局部坐标时必须计入）。
type HostChrome interface {
	ChromeOffset(winID uintptr) (x, y int)
}
