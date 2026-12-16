//go:build windows

package textdraw

import (
	"os"
	"testing"

	"github.com/energye/lcl/wg/platform/windows/dwrite"
)

// TestMain 注入 Windows 平台默认字形后端（DirectWrite）。
//
// 引擎不再 import 平台实现（C17）：默认后端由组合根/测试显式接线。
// 测试文件不参与 C17 规则判定，这里直接接 platform/windows/dwrite。
func TestMain(m *testing.M) {
	SetDefaultMaskProvider(dwrite.New())
	os.Exit(m.Run())
}
