//go:build !windows

package windows

import "github.com/energye/lcl/wg/input"

// Clipboard 在非 Windows 平台暂为空实现（GTK/macOS 后端落地时替换）。
type Clipboard struct{}

// NewClipboard 返回空剪贴板（ReadText 恒空、WriteText no-op）。
func NewClipboard() input.Clipboard { return Clipboard{} }

// ReadText 实现 input.Clipboard。
func (Clipboard) ReadText() (string, bool) { return "", false }

// WriteText 实现 input.Clipboard。
func (Clipboard) WriteText(string) {}
