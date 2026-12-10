//go:build gateprobe

package probes

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	framepkg "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// rebuildLeakPage 复刻"卡片闭包每次 Build 新建控件"的页面形态（button
// 示例的真实结构）：每次重建产出全新控件 + 全新场景节点。
type rebuildLeakPage struct {
	ui.Base
	rows   int
	builds int
}

func (p *rebuildLeakPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 12)
	for k := 0; k < p.rows; k++ {
		row := scene.Flex(scene.Horizontal, 8)
		for j := 0; j < 4; j++ {
			row.Add(widgets.NewButton(fmt.Sprintf("按钮 %d-%d", k, j)).Build(ctx))
		}
		col.Add(row)
	}
	block := widgets.NewButton("Block 占满")
	block.Block = true
	col.Add(block.Build(ctx))
	root := scene.Box(scene.BoxSpec{}, col)
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	return root
}

// TestProbeRebuildLeakFree 反复点击触发整树重建，断言输入/焦点登记表不泄漏。
//
// 背景（2026-12-10 真窗实测）：button 示例连点 "Block 占满"（每次点击触发
// 根重建）工作集 58→143MB 线性增长。两类 id 登记表在换树后残留：
//  1. Dispatcher.handlers：换树只清理"被移除树"的登记，更早树留在
//     hover/capture keep 集里的条目无人清扫——每个条目闭包指向当时的
//     瞬时控件，控件→节点→parent 链整棵钉住旧场景树（~250KB/击）；
//  2. FocusManager 焦点树：瞬时控件的 FocusNode 挂根后永不摘除，且
//     FocusNode.Node 同样钉住旧树（~47KB/击）。
//
// 修复后断言三项（全部负载无关、确定性）：
//   - 120 次点击 + 根重建后，GC 后 HeapAlloc 增量 ≤512KB（修复前 ~6MB+）；
//   - HeapObjects 增量 ≤1024（修复前 ~+18000）；
//   - 焦点树根子节点数 ≤40（存活控件 21；修复前随点击线性增长）。
func TestProbeRebuildLeakFree(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1200, 900)
	clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
	c.SetClock(clk)
	page := &rebuildLeakPage{rows: 5}
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	// Block 按钮 = 第 6 行（前 5 行各 32 高 + 12 间隙，页 padding 20）。
	pt := geom.Pt(100, 20+5*(32+12)+16)
	click := func() {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Buttons: input.ButtonLeft, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
	}
	b0 := page.builds
	click()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	if page.builds <= b0 {
		t.Fatalf("点击未被受理（builds %d→%d）", b0, page.builds)
	}
	heapNow := func() (uint64, uint64) {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc, ms.HeapObjects
	}
	baseAlloc, baseObj := heapNow()
	const clicks = 120
	for i := 0; i < clicks; i++ {
		click()
		for k := 0; k < 3; k++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			clk.Advance()
		}
	}
	alloc, obj := heapNow()
	dAlloc := int64(alloc) - int64(baseAlloc)
	dObj := int64(obj) - int64(baseObj)
	if dAlloc > 512<<10 {
		t.Fatalf("%d 次连点重建后 GC 堆增长 %dKB > 512KB（输入/焦点登记表泄漏回归）", clicks, dAlloc>>10)
	}
	if dObj > 1024 {
		t.Fatalf("%d 次连点重建后对象数增长 %d > 1024", clicks, dObj)
	}
	if fm := c.Focus(); fm != nil && fm.Root() != nil {
		if n := fm.Root().ChildCount(); n > 40 {
			t.Fatalf("焦点树根子节点 %d > 40（瞬时控件 FocusNode 未剪枝）", n)
		}
	}
	t.Logf("clicks=%d dAlloc=%dKB dObj=%d builds=%d", clicks, dAlloc>>10, dObj, page.builds)
}
