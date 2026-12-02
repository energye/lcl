package textinput

import "github.com/energye/lcl/wg/geom"

// Host 是 Method 可见的最小宿主能力（不透明窗口句柄，不依赖 LCL）。
//
// 未来原生宿主（win32/cocoa/wayland/x11）实现同一接口；移动端原生宿主
// 按平台扩展。
type Host interface {
	// Scale 返回窗口的 DIP→设备像素比例（候选窗摆位换算用）。
	Scale(winID uintptr) float32
	// RequestFrame 请求宿主尽快出一帧（组合串变化后刷新）。
	RequestFrame()
}

// Method 是平台输入法后端。
//
// 生命周期：Start 每 UI 线程一次；Attach 每窗口一次；Stop 在 UI 线程尾部。
// 所有方法都在 UI 线程调用（异步后端在内部排队）。
type Method interface {
	// Start 初始化线程级状态（Windows：TSF 线程管理器/键管理；GTK：IM context）。
	Start(host Host) error
	// Prewarm 把昂贵的 IME 初始化前移到用户输入之前调用。
	//
	// Windows 时机契约（R0 实测）：
	//   - 仅预激活、保留 CUAS：必须在首个窗口创建前调用；
	//   - TSF 文档模式：在窗口显示后、首个按键前调用。
	Prewarm() error
	// Attach 为窗口创建会话绑定（Windows：文档/上下文；GTK：绑定 widget）。
	Attach(winID uintptr) (Binding, error)
	// Stop 释放线程级状态，按平台契约顺序销毁（TSF：Unadvise→Pop→Release→Deactivate）。
	Stop()
}

// Binding 是 Method 为单个窗口维护的会话。
type Binding interface {
	// Focus 把文本存储/文档切到 c；密码等敏感类型必须禁用 IME。
	Focus(c Client, t InputType) error
	// Blur 结束平台侧组合（取消，不提交），并解除焦点。
	Blur()
	// SetCaret 上报光标矩形（DIP，客户区坐标）；后端负责换算像素。
	SetCaret(rect geom.Rect)
	// Detach 释放窗口级资源。
	Detach()
}

// MessageHandler 由消费原生窗口消息的后端实现（Windows IMM/TSF）。
//
// 返回 true 表示消息已被后端消费（宿主不得再进引擎键链）。
type MessageHandler interface {
	HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool
}

// PostMessageHandler 由需要在 DefWindowProc 之后重新摆位组合窗/候选窗的
// 后端实现（系统默认处理会把 IME 窗口挪回默认位置）。
type PostMessageHandler interface {
	HandleMessageAfterDefault(winID uintptr, msg uint32, wParam, lParam uintptr)
}

// CommitCharSuppressor 由在提交结果串后需要抑制系统补发 WM_CHAR 的后端实现。
//
// Windows IMM 路径透传 WM_IME_COMPOSITION 后，系统会为 GCS_RESULTSTR 逐码元
// 补发 WM_CHAR；结果串已写入 Client，不吞会二次上屏。
type CommitCharSuppressor interface {
	TakeCommitChar(winID uintptr, code uint16) bool
	ClearSuppressed(winID uintptr)
}
