package scene

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
)

// 1px 细线设备像素吸附契约：任意 DPI 下细线顶边×S 必须落在整数
// 物理像素行（WPF SnapsToDevicePixels 等价）；S=1 退化为整 DIP。
func TestSnapHairlineOffset(t *testing.T) {
	cases := []struct{ offsetDev, scale float32 }{
		{1015.57, 1}, {1015.57, 1.25}, {1269.4625, 1.25},
		{1523.355, 1.5}, {8.4, 1.5}, {0.49, 2},
	}
	for _, c := range cases {
		top := SnapHairlineOffset(c.offsetDev, 1, c.scale)
		dev := float64(top) * float64(c.scale)
		// 设备坐标经 1/64 子像素栅格（MapRectSubpixel）量化，容差取 1/64。
		if math.Abs(dev-math.Round(dev)) > 1.0/64+1e-3 {
			t.Fatalf("offsetDev=%v S=%v → 顶边 %v（dev %v）非整数", c.offsetDev, c.scale, top, dev)
		}
		if top < 0 {
			t.Fatalf("offsetDev=%v S=%v → 负顶边 %v", c.offsetDev, c.scale, top)
		}
	}
}

// 录制契约：hairline 节点的 FillRect 设备坐标在 S=1.5 下对齐整像素。
func TestHairlinePaintSnapsAtDeviceScale(t *testing.T) {
	root := Stack()
	box := Box(BoxSpec{Fill: Solid(geom.RGBA(0, 0, 0))})
	box.SetSize2(50, 1)
	box.SetHairline(true)
	box.SetStackPosition(geom.Pt(0, 10.37)).SetPositionKeepSize(true)
	root.Add(box)
	root.SetSize2(60, 20)
	root.Layout(TightConstraints(geom.Sz(60, 20)))
	root.SetDeviceScale(1.5)
	dl := render.NewDisplayList(16)
	rec := render.NewRecorder(dl)
	root.Record(rec)
	rec.Finish()
	found := false
	for _, cmd := range dl.Commands() {
		if cmd.Op != render.OpFillRect {
			continue
		}
		dev := float64(cmd.Rect.Min.Y) * 1.5
		if math.Abs(dev-math.Round(dev)) > 1.0/64+1e-3 {
			t.Fatalf("hairline 顶边设备坐标 %v 未对齐整像素", dev)
		}
		found = true
	}
	if !found {
		t.Fatal("未录到 FillRect")
	}
}
