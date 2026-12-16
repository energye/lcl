//go:build windows

package imm_test

import (
	"go/build"
	"strings"
	"testing"
)

// TestImportsAreHostFree 锁定 IMM 后端的依赖边界：只允许标准库、
// wg/geom 与 wg/textinput 契约，不得 import LCL/场景树/输入层。
func TestImportsAreHostFree(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("ImportDir: %v", err)
	}
	check := func(list []string, kind string) {
		for _, p := range list {
			if p == "github.com/energye/lcl/wg/geom" || p == "github.com/energye/lcl/wg/textinput" {
				continue
			}
			if strings.HasPrefix(p, "github.com/energye/lcl/") {
				t.Errorf("%s import %q 越界", kind, p)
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
