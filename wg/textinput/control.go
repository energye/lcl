package textinput

// Property 是输入法框架的输入属性项（IBus property：中英/全半角等）。
type Property struct {
	// ID 是唯一键（如 InputMode / mode.full_punct）。
	ID string
	// Label 是当前显示名（本地化）。
	Label string
	// Active 是当前激活态（checkbox/radio 类属性）。
	Active bool
	// Enabled 是是否可操作。
	Enabled bool
}

// PropertyController 由后端实现：输入属性列表与激活（菜单展示/切换）。
type PropertyController interface {
	Properties() []Property
	ActivateProperty(id string) error
}

// CandidateController 由后端实现：候选列表导航/点选。
//
// 服务端面板（GTK/IBus 面板、fcitx classicui）场景下这是可编程接口；
// 客户端自绘面板场景下用它驱动 UI（本项目不做自绘面板）。
type CandidateController interface {
	PrevPage() error
	NextPage() error
	SelectCandidate(index int) error
	// ClickCandidate 上报候选点击（index/button/state 与 IBus 同义）。
	ClickCandidate(index, button, state int) error
}
