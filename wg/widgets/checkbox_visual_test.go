package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Checkbox 视觉像素用例（BGRA32 预乘小端）：官方 UMD 实测基线——
// 勾形折线 A(12.608,5.400)→B(6.852,11.156)→C(3.526,7.830)（2px、方头）、
// 半选 8×8 主色方块居中 + 灰边、已选 hover 底 #4096FF。

type cbVisualPage struct {
	ui.Base
	nodes []ui.Widget
}

func (p *cbVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	// 页面底用中性深灰：圆角外的透底像素不参与白色勾形 bbox 判定。
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(120, 120, 120))}, st)
	root.SetSize2(240, 100)
	for i, w := range p.nodes {
		n := w.Build(ctx)
		n.SetStackPosition(geom.Pt(float32(i%4)*55+10, float32(i/4)*40+10)).SetPositionKeepSize(true)
		st.Add(n)
	}
	return root
}

func cbSnapshot(t *testing.T, nodes ...ui.Widget) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(240, 100)
	c.MountWidget(&cbVisualPage{nodes: nodes})
	frame(t, c)
	return c.Snapshot()
}

// cbPixel 读取以盒左上角 (x0,y0) 为原点的盒内坐标像素（取整到像素中心）。
func cbPixel(img rasterBacking, x0, y0 int, fx, fy float64) uint32 {
	return avPix(img, x0+int(fx), y0+int(fy))
}

func cbNear(got, want uint32, tol int) bool {
	for shift := uint(0); shift <= 16; shift += 8 {
		if diff := int(got>>shift&0xFF) - int(want>>shift&0xFF); diff > tol || diff < -tol {
			return false
		}
	}
	return true
}

// TestCheckboxVisualCheckedMark 勾形几何：白色墨迹 bbox 与官方折线包络
// （[2.819,13.315]×[4.693,12.570]）各边 ±1.5px；三处笔画中点为白、
// 折线外侧空白为主色。
func TestCheckboxVisualCheckedMark(t *testing.T) {
	th := theme.Default()
	cb := NewCheckbox("", true)
	img := cbSnapshot(t, cb)
	const x0, y0 = 10, 10
	primary := avColor(th.Color.Primary)
	white := avColor(th.Color.OnPrimary)

	minX, maxX, minY, maxY := 99, -1, 99, -1
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			// 白勾与主色底的 AA 混合：三通道 ≥150 视为"偏白"（覆盖过半）。
			p := cbPixel(img, x0, y0, float64(x), float64(y))
			if int(p>>16&0xFF) >= 150 && int(p>>8&0xFF) >= 150 && int(p>>0&0xFF) >= 150 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < 0 {
		t.Fatal("盒内未找到白色勾形像素")
	}
	want := [4]float64{2.819, 13.315, 4.693, 12.570}
	got := [4]float64{float64(minX), float64(maxX), float64(minY), float64(maxY)}
	// 尖角端帽（miter/butt）在 AA 下覆盖率低，白色墨迹 bbox 每边容许 2px
	// 收缩；旧手绘路径的 bbox（顶≈2.5、右≈14.5）会被此包络拒绝。
	const tol = 2.0
	for i := range want {
		if d := got[i] - want[i]; d > tol || d < -tol {
			t.Fatalf("勾形 bbox = %v，官方 %v（边 %d 偏差 %.2f > %.1f）", got, want, i, d, tol)
		}
	}
	// 笔画中点（盒内坐标）：长臂 (9.73,8.28)、短臂 (5.19,9.49)、
	// 拐点上方长臂内 (7.75,10.26)（避开尖角低覆盖区）。
	for _, p := range [][2]float64{{9.73, 8.28}, {5.19, 9.49}, {7.75, 10.26}} {
		if got := cbPixel(img, x0, y0, p[0], p[1]); !cbNear(got, white, 8) {
			t.Fatalf("笔画中点 (%.2f,%.2f) 像素 %08X，应白 %08X", p[0], p[1], got, white)
		}
	}
	// 折线外侧：左上 (2,2)、右下 (11,11)、左下 (4,13) 应为主色底。
	for _, p := range [][2]float64{{2, 2}, {11, 11}, {4, 13}} {
		if got := cbPixel(img, x0, y0, p[0], p[1]); !cbNear(got, primary, 4) {
			t.Fatalf("空白点 (%.2f,%.2f) 像素 %08X，应主色 %08X", p[0], p[1], got, primary)
		}
	}
}

// TestCheckboxVisualIndeterminate 半选：8×8 主色实心方块居中、白底 +
// colorBorder 灰边（非主色）。
func TestCheckboxVisualIndeterminate(t *testing.T) {
	th := theme.Default()
	cb := NewCheckbox("", false)
	cb.Indeterminate = true
	img := cbSnapshot(t, cb)
	const x0, y0 = 10, 10
	if got := cbPixel(img, x0, y0, 8, 8); got != avColor(th.Color.Primary) {
		t.Fatalf("方块中心 = %08X，应 Primary %08X", got, avColor(th.Color.Primary))
	}
	if got := cbPixel(img, x0, y0, 2, 8); got != avColor(th.Color.Surface) {
		t.Fatalf("方块左侧 = %08X，应白底 %08X", got, avColor(th.Color.Surface))
	}
	if got := cbPixel(img, x0, y0, 8, 3); got != avColor(th.Color.Surface) {
		t.Fatalf("方块上方 = %08X，应白底 %08X", got, avColor(th.Color.Surface))
	}
	if got := cbPixel(img, x0, y0, 0, 8); got != avColor(th.Color.Border) {
		t.Fatalf("半选边框 = %08X，应 Border %08X（官方灰边）", got, avColor(th.Color.Border))
	}
}

// TestCheckboxVisualDisabledStates 禁用：底 SurfaceDisabled、边 Border、
// 半选方块 BorderStrong。
func TestCheckboxVisualDisabledStates(t *testing.T) {
	th := theme.Default()
	off := NewCheckbox("", false)
	off.Disabled = true
	mid := NewCheckbox("", false)
	mid.Disabled, mid.Indeterminate = true, true
	img := cbSnapshot(t, off, mid)
	const x0, y0 = 10, 10
	if got := cbPixel(img, x0, y0, 8, 8); got != avColor(th.Color.SurfaceDisabled) {
		t.Fatalf("禁用底 = %08X，应 SurfaceDisabled %08X", got, avColor(th.Color.SurfaceDisabled))
	}
	if got := cbPixel(img, x0, y0, 0, 8); got != avColor(th.Color.Border) {
		t.Fatalf("禁用边 = %08X，应 Border %08X", got, avColor(th.Color.Border))
	}
	const x1 = 65 // 第二实例（55 间距）
	if got := cbPixel(img, x1, y0, 8, 8); got != avColor(th.Color.BorderStrong) {
		t.Fatalf("禁用半选方块 = %08X，应 BorderStrong %08X", got, avColor(th.Color.BorderStrong))
	}
	if got := cbPixel(img, x1, y0, 2, 8); got != avColor(th.Color.SurfaceDisabled) {
		t.Fatalf("禁用半选底 = %08X，应 SurfaceDisabled %08X", got, avColor(th.Color.SurfaceDisabled))
	}
}

// TestCheckboxVisualHoverStates 未选 hover 边 Primary；已选 hover 底/边
// PrimaryHover（官方边 transparent，背景垫底视觉等价）。
func TestCheckboxVisualHoverStates(t *testing.T) {
	th := theme.Default()
	unchecked := NewCheckbox("", false)
	unchecked.hover = true
	checked := NewCheckbox("", true)
	checked.hover = true
	img := cbSnapshot(t, unchecked, checked)
	const x0, y0 = 10, 10
	if got := cbPixel(img, x0, y0, 0, 8); got != avColor(th.Color.Primary) {
		t.Fatalf("未选 hover 边 = %08X，应 Primary %08X", got, avColor(th.Color.Primary))
	}
	const x1 = 65
	if got := cbPixel(img, x1, y0, 2, 2); got != avColor(th.Color.PrimaryHover) {
		t.Fatalf("已选 hover 底 = %08X，应 PrimaryHover %08X", got, avColor(th.Color.PrimaryHover))
	}
	if got := cbPixel(img, x1, y0, 0, 8); got != avColor(th.Color.PrimaryHover) {
		t.Fatalf("已选 hover 边 = %08X，应 PrimaryHover %08X", got, avColor(th.Color.PrimaryHover))
	}
}
