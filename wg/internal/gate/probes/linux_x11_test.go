//go:build gateprobe

package probes

// Linux X11 壳（backend-linux-x11 P2）改动路径的跨平台探针：
//
//  1. 交叉编译检查：Linux 原生壳全子树在最终形态下可编译（纯 Go、无 cgo）；
//  2. 字体输入时序不变量：平台字体输入先于 Build，任何后置同值下发不得
//     使场景中已烘焙布局的物理 face 失配（FaceLocation 全可定位）。
//
// 真窗语义（Xvfb 双显示 shot/审计/XTEST/剪贴板）在 VM 内验证，配方见
// docs/wg-engine/08-VM-LINUX-HARNESS.md。

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// TestProbeLinuxX11Build 交叉编译 Linux 壳子树（Windows 门禁环境执行）。
func TestProbeLinuxX11Build(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("交叉编译检查在 Windows 门禁环境执行")
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("定位仓库根: %v", err)
	}
	dir := string(root[:len(root)-1])
	cmd := exec.Command("go", "build", "-tags", "wgxtest",
		"./wg/platform/x11", "./wg/platform/linux", "./wg/platform/freetype",
		"./wg/platform/default", "./wg/cmd/wg-xtest")
	cmd.Dir = filepath.Clean(dir)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=linux 交叉编译失败: %v\n%s", err, out)
	}
}

// probeTextWidget 是排版子树的探针组件（Build 期立即排版，复刻
// MountWidget 立即 Build 的场景）。
type probeTextWidget struct{ ui.Base }

func (w *probeTextWidget) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 8)
	for _, s := range []string{"字体时序探针 Text 文本 123", "第二行 second line"} {
		lay := text.LayoutText(s, text.DefaultFont(14), text.Options{})
		col.Add(scene.Text(scene.TextSpec{Src: s, Layout: lay, Color: th.Color.Text}))
	}
	return col
}

// TestProbeTextFaceInvariant 校验字体输入时序不变量。
//
// 回归背景：MountWidget 立即 Build，布局对象引用解析器生成的物理 face；
// 平台字体输入若晚于 Build 下发且族名变化（Linux SystemUIFont≠默认族名），
// 解析器重建会让场景里所有 Layout 的 FaceLocation 失配（整页无字）。
// 不变量：NewContainer 已在任何排版前下发与 binder 相同的输入，binder
// 阶段的同值重发必须是无操作，场景 glyph 的物理 face 必须持续可定位。
func TestProbeTextFaceInvariant(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(420, 200)

	// binder 阶段的同值重发（与 Container.Start→win.Start→binder 相同来源）。
	resend := func() {
		svc := c.Window().Services()
		text.SetPlatformInputs(text.PlatformInputs{
			UIFamily: svc.SystemUIFont(),
			DPIScale: c.Window().Scale(),
		})
	}
	resend()

	c.MountWidget(&probeTextWidget{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatalf("出帧: %v", err)
	}
	resend() // 平台 Start 阶段 = Build 之后、必须以无操作收尾

	glyphs, located := 0, 0
	c.Walk(func(n *scene.Node) bool {
		spec := n.Text()
		if spec == nil || spec.Layout == nil {
			return true
		}
		for _, line := range spec.Layout.Lines {
			for _, g := range line.Glyphs {
				if g.Face == nil {
					continue
				}
				glyphs++
				if _, _, ok := text.FaceLocation(g.Face); ok {
					located++
				}
			}
		}
		return true
	})
	if glyphs == 0 {
		t.Fatal("场景中没有文字字形（探针页面排版异常）")
	}
	if located != glyphs {
		t.Fatalf("FaceLocation 失配: %d/%d 字形可定位（字体输入时序回归）", located, glyphs)
	}
}
