package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Button 视觉像素用例：投影条带、danger 交互底色、禁用叠加。
// 复用 avatar_visual_test.go 的 rasterBacking/avPix/avColor 设施。

// btnVisualPage 垂直摆放一组按钮（行距 80，便于像素采样）。
type btnVisualPage struct {
	ui.Base
	nodes []ui.Widget
}

func (p *btnVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	for i, w := range p.nodes {
		n := w.Build(ctx)
		n.SetStackPosition(geom.Pt(8, float32(i)*80+8)).SetPositionKeepSize(true)
		st.Add(n)
	}
	return st
}

func btnSnapshot(t *testing.T, nodes ...ui.Widget) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(280, 500)
	c.MountWidget(&btnVisualPage{nodes: nodes})
	frame(t, c)
	return c.Snapshot()
}

func btnRGB(v uint32) (int, int, int) {
	return int((v >> 16) & 255), int((v >> 8) & 255), int(v & 255)
}

func btnNear(t *testing.T, name string, got uint32, want [3]int, tol int) {
	t.Helper()
	r, g, b := btnRGB(got)
	if absInt(r-want[0]) > tol || absInt(g-want[1]) > tol || absInt(b-want[2]) > tol {
		t.Fatalf("%s = (%d,%d,%d)，期望 (%d,%d,%d)±%d", name, r, g, b, want[0], want[1], want[2], tol)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestButtonVisualShadow 三类 2px 实心底边投影（官方 box-shadow 0 2px 0）。
// 按钮位于 (8, 8+80i)，高 32；投影条带在底缘下 1px（y0+33）。
func TestButtonVisualShadow(t *testing.T) {
	img := btnSnapshot(t,
		&Button{Text: "P", Size: ui.SizeMedium, Type: TypePrimary},
		NewButton("P"),
		&Button{Text: "P", Size: ui.SizeMedium, Danger: true},
	)
	// primary：rgba(5,145,255,.1) 叠页面底 #F5F5F5 ≈ (221,235,246)。
	btnNear(t, "primary 投影", avPix(img, 30, 8+33), [3]int{221, 235, 246}, 2)
	// default：rgba(0,0,0,.02) 叠页面底 #F5F5F5 ≈ (240,240,240)。
	btnNear(t, "default 投影", avPix(img, 30, 88+33), [3]int{240, 240, 240}, 2)
	// danger：rgba(255,38,5,.06) 叠页面底 #F5F5F5 ≈ (246,233,231)。
	btnNear(t, "danger 投影", avPix(img, 30, 168+33), [3]int{246, 233, 231}, 2)
	// 投影条带之外（底缘下 6px）回到页面底色 #F5F5F5。
	btnNear(t, "投影带外", avPix(img, 30, 8+38), [3]int{245, 245, 245}, 2)
}

// TestButtonVisualDangerBg danger 交互底色（官方 5.29.3）：
// text hover = colorErrorBg；text active = colorErrorBgActive。
func TestButtonVisualDangerBg(t *testing.T) {
	th := theme.Default()
	hover := &Button{Text: "D", Size: ui.SizeMedium, Type: TypeText, Danger: true}
	hover.hover = true
	pressed := &Button{Text: "D", Size: ui.SizeMedium, Type: TypeText, Danger: true}
	pressed.pressed = true
	img := btnSnapshot(t, hover, pressed)
	// 顶带（y0+4）是纯底色，避开文字墨迹。
	btnNear(t, "danger text hover 底", avPix(img, 30, 12), [3]int{255, 242, 240}, 1)
	btnNear(t, "danger text active 底", avPix(img, 30, 92), [3]int{255, 204, 199}, 1)
	// 前景保持 colorErrorHover（官方 quirk）——取文字中心附近的采样只作
	// 参考，色值断言由单测 Text().Color 承担。
	_ = th
}

// TestButtonVisualDisabledDanger danger+disabled 走禁用灰（danger 不覆盖）。
func TestButtonVisualDisabledDanger(t *testing.T) {
	th := theme.Default()
	img := btnSnapshot(t, &Button{Text: "D", Size: ui.SizeMedium, Type: TypePrimary, Danger: true, Disabled: true})
	if got := avPix(img, 30, 12); got != avColor(th.Color.SurfaceDisabled) {
		t.Fatalf("danger+disabled 底 = %08X，期望禁用灰 %08X", got, avColor(th.Color.SurfaceDisabled))
	}
}

// zzIconOnlyPage 把图标单独摆出（14px 图标 + 24px 对照）用于墨迹质心测量。
type zzIconOnlyPage struct {
	ui.Base
}

func (p *zzIconOnlyPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	ic := (&Icon{Name: "plus", Size: 24}).Build(ctx)
	ic.SetStackPosition(geom.Pt(8, 8)).SetPositionKeepSize(true)
	st.Add(ic)
	return st
}

// TestButtonVisualIconCentered "+" 墨迹几何居中：24px 视口图标曾误带
// Translate(1,1)（缩放前生效，24px 时 +0.5px 偏右下；icon-only 按钮上
// 肉眼可辨）。质心偏离中心 >0.35px 即判回归。
func TestButtonVisualIconCentered(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(80, 60)
	c.MountWidget(&zzIconOnlyPage{})
	frame(t, c)
	img := c.Snapshot()
	var sx, sy float64
	n := 0
	for y := 8; y < 32; y++ {
		for x := 8; x < 32; x++ {
			r, g, b := btnRGB(avPix(img, x, y))
			if r < 200 || g < 200 || b < 200 { // 深色墨迹（白底）
				sx += float64(x - 8)
				sy += float64(y - 8)
				n++
			}
		}
	}
	if n < 10 {
		t.Fatalf("墨迹像素过少 n=%d，无法判定居中", n)
	}
	cx, cy := sx/float64(n), sy/float64(n)
	// 像素 i 覆盖 [i,i+1)，几何中心 12 对应像素坐标质心 11.5。
	t.Logf("plus24 墨迹质心 = (%.2f,%.2f)，期望 (11.5,11.5)", cx, cy)
	if absFloat(cx-11.5) > 0.3 || absFloat(cy-11.5) > 0.3 {
		t.Fatalf("plus 墨迹质心 = (%.2f,%.2f)，期望 (11.5,11.5)±0.3（Translate(1,1) 回归为 12.5）", cx, cy)
	}
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
