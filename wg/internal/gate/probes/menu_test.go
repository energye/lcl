//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// menuProbeItems 造一个含分组/父子/多层的纵向菜单数据。
func menuProbeItems() []*widgets.MenuItem {
	return []*widgets.MenuItem{
		{Key: "grp", Label: "分组", Group: true, Children: []*widgets.MenuItem{
			{Key: "g1", Label: "成员一"}, {Key: "g2", Label: "成员二"},
		}},
		{Key: "a", Label: "导航", Icon: "setting", Children: []*widgets.MenuItem{
			{Key: "a1", Label: "布局"}, {Key: "a2", Label: "主题", Children: []*widgets.MenuItem{
				{Key: "a2-1", Label: "深色"}, {Key: "a2-2", Label: "浅色"},
			}},
		}},
		{Key: "b", Label: "关于", Icon: "info-circle"},
		{Key: "c", Label: "帮助", Icon: "question-circle"},
	}
}

// TestProbeMenuPerformance 覆盖 §6A：菜单改动（默认模式对齐 antd vertical、
// 键盘导航/展开收起路径）后的 mount/首帧/稳态/批量与展开切换计时。
func TestProbeMenuPerformance(t *testing.T) {
	th := ui.BuildContext{}

	// 单实例 Build 计时（预热一次吸收字体缓存冷启动）。
	mkMenu := func() *widgets.Menu {
		m := widgets.NewMenu(menuProbeItems()...)
		m.Mode = widgets.MenuVertical
		return m
	}
	mkMenu().Build(&th)

	menu := mkMenu()
	began := time.Now()
	if n := menu.Build(&th); n == nil {
		t.Fatal("Menu 未构建")
	}
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("Menu Build=%v，阈值 16ms", d)
	}

	// 首帧：headless 容器挂载并出帧。
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1000, 800)
	c.MountWidget(mkMenu())
	began = time.Now()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 50*time.Millisecond {
		t.Fatalf("Menu 首帧=%v，阈值 50ms", d)
	}
	// 稳态帧：无失效不持续重绘。
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	// 展开/收起切换（§6A.4 展开/收起 ≤16ms）：点父项切展开 → 重建 → 重绘。
	menu2 := mkMenu()
	c2 := wg.NewHeadless(wg.DefaultOptions())
	defer c2.Close()
	c2.Resize(1000, 800)
	c2.MountWidget(menu2)
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	menu2.OpenKeys = map[string]bool{"a": true}
	began = time.Now()
	menu2.MarkDirty()
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("Menu 展开重绘=%v，阈值 16ms", d)
	}

	// 键盘导航：↓ 在可见项间移动焦点（纯状态 + MarkDirty），单次 ≤16ms。
	menu2.FocusedKey = ""
	began = time.Now()
	c2.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Time: time.Now()})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 16*time.Millisecond {
		t.Fatalf("Menu 键盘导航帧=%v，阈值 16ms", d)
	}

	// 批量：100 个纵向菜单实例 mount（§6A.1-2 ≤50ms）。
	c3 := wg.NewHeadless(wg.DefaultOptions())
	defer c3.Close()
	c3.Resize(1200, 900)
	col := scene.Flex(scene.Vertical, 4)
	for i := 0; i < 100; i++ {
		col.Add(mkMenu().Build(&th))
	}
	c3.MountWidget(probeNode{col})
	began = time.Now()
	if _, err := c3.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 50*time.Millisecond {
		t.Fatalf("100 菜单实例 mount=%v，阈值 50ms", d)
	}
}

// probeNode 把已构建节点包成 ui.Widget。
type probeNode struct{ n *scene.Node }

func (p probeNode) Build(*ui.BuildContext) *scene.Node { return p.n }
