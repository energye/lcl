package textinput

// Engine 是输入法框架内的一个引擎条目（IBus engine / fcitx 输入法）。
type Engine struct {
	// ID 是唯一名（IBus engine name / fcitx uniqueName），SetEngine 用它。
	ID string
	// Name 是显示名（本地化）。
	Name string
	// Language 是语言代码（可能为空）。
	Language string
}

// EngineController 由后端实现：引擎列表/当前引擎/切换/激活开关。
//
// 语义对齐成熟客户端的输入法菜单（IBus bus 全局引擎 / fcitx Controller1）；
// 切换是框架级全局行为，热生效于后续按键，不重建会话。
type EngineController interface {
	// Engines 返回框架内可用引擎（含键盘布局条目）。不支持时返回 nil。
	Engines() []Engine
	// CurrentEngine 返回当前引擎唯一名（未知时为空）。
	CurrentEngine() string
	// SetEngine 切换当前引擎（全局语义：框架及其它应用同步生效）。
	SetEngine(id string) error
	// Toggle 激活/停用输入法（Ctrl+Space 语义；框架自带快捷键时可为
	// no-op）。
	Toggle() error
}
