package input

// Clipboard 是系统剪贴板的文本读写契约（L0 系统服务，宿主注入）。
//
// 引擎只依赖这两个方法；平台实现（Windows CF_UNICODETEXT、GTK
// GdkClipboard、macOS NSPasteboard、Android ClipboardManager）在 host 层，
// headless/单测可注入内存实现。文本域之外的剪贴板格式（图片/富文本）
// 不在本契约范围内。
type Clipboard interface {
	// ReadText 读取纯文本；无文本或打开失败返回 ok=false。
	ReadText() (text string, ok bool)
	// WriteText 写入纯文本（覆盖原内容）。
	WriteText(text string)
}

// defaultClipboard 是编辑器默认使用的剪贴板（宿主在 UI 线程启动时注入）。
//
// 全局单例与成熟框架一致（QClipboard/NSPasteboard 都是进程级）；测试可
// 用 SetClipboard 换内存实现，TextEditor.Clipboard 可做单实例覆写。
var defaultClipboard Clipboard

// SetClipboard 注入默认剪贴板实现（nil 表示禁用剪贴板命令）。
func SetClipboard(c Clipboard) { defaultClipboard = c }

// DefaultClipboard 返回当前默认剪贴板（可能为 nil）。
func DefaultClipboard() Clipboard { return defaultClipboard }

// memoryClipboard 是测试/headless 用的内存剪贴板。
type memoryClipboard struct{ text string }

func (m *memoryClipboard) ReadText() (string, bool) { return m.text, m.text != "" }
func (m *memoryClipboard) WriteText(s string)       { m.text = s }

// NewMemoryClipboard 创建内存剪贴板（headless 契约测试/自检用）。
func NewMemoryClipboard() Clipboard { return &memoryClipboard{} }
