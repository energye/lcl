package textinput_test

import (
	"go/build"
	"strings"
	"testing"
)

// TestPackageImportsAreHostFree 锁定 R1 边界：wg/textinput 只能依赖标准库
// 与 wg/geom，不得 import LCL、场景树、输入层或任何外部模块。
func TestPackageImportsAreHostFree(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("ImportDir: %v", err)
	}
	check := func(list []string, kind string) {
		for _, p := range list {
			// geom 是纯几何；internal/prewarmwin 是本包的平台预激活实现
			// （Windows COM，unsafe 只在该子包内，契约本身保持宿主无关）。
			if p == "github.com/energye/lcl/wg/geom" ||
				p == "github.com/energye/lcl/wg/textinput/internal/prewarmwin" {
				continue
			}
			if strings.HasPrefix(p, "github.com/energye/lcl/") {
				t.Errorf("%s import %q 越界（仅允许 wg/geom）", kind, p)
				continue
			}
			if strings.Contains(p, ".") {
				t.Errorf("%s import 外部模块 %q", kind, p)
			}
		}
	}
	check(pkg.Imports, "package")
	check(pkg.TestImports, "test")
}
