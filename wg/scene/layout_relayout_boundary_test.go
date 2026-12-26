package scene

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// CSS flex 的子项在测量阶段会拿到"按内容算出的紧约束"（主轴 lo=hi）。
// 这类紧约束不代表内容尺寸固定：内容变高必须继续向上冒泡重排，父容器
// （如文档卡）才会随内容增高；否则父级保持旧高、子内容溢出重叠。
// 回归：动态 Form.List 增行后示例卡不增高、内容溢出到下方卡片。
func TestCSSFlexAutoHeightChildGrowthNotBlockedBySlot(t *testing.T) {
	page := Box(BoxSpec{}).SetSize2(400, 600)
	col := Flex(Vertical, 0)
	col.SetCSSFlexContainer(true)
	col.SetFillWidth(true)

	content := Flex(Vertical, 0)
	content.SetFillWidth(true)
	content.Add(Box(BoxSpec{}).SetSize2(200, 20))

	slot := Slot(content)
	col.Add(slot)
	page.Add(col)

	page.Layout(TightConstraints(geom.Sz(400, 600)))
	if got := slot.Size().H; got != 20 {
		t.Fatalf("初始 slot 高 = %v，期望 20", got)
	}
	if got := col.Size().H; got != 20 {
		t.Fatalf("初始 col 高 = %v，期望 20", got)
	}

	// 内容增高（模拟 Slot 内 Form.List 增行）：只标内容脏，父链应全部重排。
	content.Add(Box(BoxSpec{}).SetSize2(200, 30))
	page.LayoutDirty(TightConstraints(geom.Sz(400, 600)))

	if got := slot.Size().H; got != 50 {
		t.Fatalf("增行后 slot 高 = %v，期望 50（紧约束子项被误当布局边界）", got)
	}
	if got := col.Size().H; got != 50 {
		t.Fatalf("增行后 col 高 = %v，期望 50（父容器未随内容增高）", got)
	}
}

// 浮层锚点若位于被整体替换的旧子树内部，应沿替换链映射到新子树对应节点
// （优先稳定 Key，其次结构路径），避免旧节点脱树后按 (0,0) 定位到左上角。
func TestLiveNodeMapsNestedReplacedSubtree(t *testing.T) {
	host := Box(BoxSpec{})
	oldRoot := Box(BoxSpec{})
	oldMid := Box(BoxSpec{})
	oldLeaf := Box(BoxSpec{})
	oldMid.Add(oldLeaf)
	oldRoot.Add(oldMid)
	host.Add(oldRoot)

	newRoot := Box(BoxSpec{})
	newMid := Box(BoxSpec{})
	newLeaf := Box(BoxSpec{})
	newMid.Add(newLeaf)
	newRoot.Add(newMid)
	host.ReplaceChild(oldRoot, newRoot)

	if got := oldLeaf.LiveNode(); got != newLeaf {
		t.Fatalf("嵌套旧节点应映射到新子树同路径节点，得到 %p 期望 %p", got, newLeaf)
	}

	// 稳定 Key 优先于结构路径（重建后子节点顺序变化仍能映射）。
	oldA := Box(BoxSpec{}).SetKey("anchor-a")
	oldB := Box(BoxSpec{}).SetKey("anchor-b")
	oldRoot2 := Box(BoxSpec{})
	oldGroup := Box(BoxSpec{})
	oldGroup.Add(oldA, oldB)
	oldRoot2.Add(oldGroup)
	host.Add(oldRoot2)

	newA := Box(BoxSpec{}).SetKey("anchor-a")
	newB := Box(BoxSpec{}).SetKey("anchor-b")
	newRoot2 := Box(BoxSpec{})
	newGroup := Box(BoxSpec{})
	newGroup.Add(newB, newA)
	newRoot2.Add(newGroup)
	host.ReplaceChild(oldRoot2, newRoot2)

	if got := oldA.LiveNode(); got != newA {
		t.Fatalf("带 Key 的嵌套旧节点应映射到新 Key 节点，得到 %p 期望 %p", got, newA)
	}
}
