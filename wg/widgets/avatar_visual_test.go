package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Avatar 视觉像素用例：默认色/形状/图片裁剪/组边框环带
// （BGRA32 预乘小端 → uint32 = A<<24|R<<16|G<<8|B）。

func avPix(img rasterBacking, x, y int) uint32 { return img.Row(y)[x] }

func avColor(c geom.Color) uint32 {
	return uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// rasterBacking 是帧缓冲只读视图（避免测试直接依赖 raster 包名细节）。
type rasterBacking interface {
	W() int
	H() int
	Row(int) []uint32
}

// avVisualPage 按网格绝对定位一组头像（固定 60 间距，便于像素采样）。
type avVisualPage struct {
	ui.Base
	nodes []ui.Widget
}

func (p *avVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	for i, w := range p.nodes {
		n := w.Build(ctx)
		n.SetStackPosition(geom.Pt(float32(i%4)*60+8, float32(i/4)*60+8)).SetPositionKeepSize(true)
		st.Add(n)
	}
	return st
}

func avSnapshot(t *testing.T, nodes ...ui.Widget) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(300, 300)
	c.MountWidget(&avVisualPage{nodes: nodes})
	frame(t, c)
	return c.Snapshot()
}

// TestAvatarVisualDefaultColor 默认底色 colorTextPlaceholder（#BFBFBF）；
// 圆形四角透出页面背景。
func TestAvatarVisualDefaultColor(t *testing.T) {
	th := theme.Default()
	img := avSnapshot(t, &Avatar{}, &Avatar{Text: "U"})
	if got := avPix(img, 8+16, 8+16); got != avColor(th.Color.TextPlaceholder) {
		t.Fatalf("空头像中心 = %08X，应 TextPlaceholder %08X", got, avColor(th.Color.TextPlaceholder))
	}
	// 圆形角落（1,1 距圆心 21.2 > 16）透出页面背景。
	if got := avPix(img, 8+1, 8+1); got != avColor(geom.RGBA(255, 255, 255)) {
		t.Fatalf("圆形头像角落 = %08X，应页面背景 %08X（overflow:hidden 圆裁剪）", got, avColor(geom.RGBA(255, 255, 255)))
	}
	// 文字头像左侧留白区仍是底色（"U" 14px 居中不触边）。
	if got := avPix(img, 60+8+4, 8+16); got != avColor(th.Color.TextPlaceholder) {
		t.Fatalf("文字头像留白 = %08X，应 TextPlaceholder %08X", got, avColor(th.Color.TextPlaceholder))
	}
}

// TestAvatarVisualSquare 方形形状角落填满（圆角 6 以内），圆形透底。
func TestAvatarVisualSquare(t *testing.T) {
	th := theme.Default()
	img := avSnapshot(t, &Avatar{Shape: AvatarShapeSquare})
	// (8+2, 8+2) 在圆角矩形内（角弧心 (6,6) 距离 5.66 < 6）。
	if got := avPix(img, 8+2, 8+2); got != avColor(th.Color.TextPlaceholder) {
		t.Fatalf("方形头像角落 = %08X，应填充 %08X", got, avColor(th.Color.TextPlaceholder))
	}
	// 方形最角 (0,0) 在圆角外。
	if got := avPix(img, 8, 8); got != avColor(geom.RGBA(255, 255, 255)) {
		t.Fatalf("方形圆角外 = %08X，应页面背景 %08X", got, avColor(geom.RGBA(255, 255, 255)))
	}
}

// TestAvatarVisualImage 图片头像：圆形/方形裁剪（1px border-box 内缩）。
func TestAvatarVisualImage(t *testing.T) {
	img := avSnapshot(t,
		&Avatar{Src: newTestImage(16)},
		&Avatar{Src: newTestImage(16), Shape: AvatarShapeSquare},
	)
	want := avColor(geom.RGBA(100, 120, 200))
	if got := avPix(img, 8+16, 8+16); got != want {
		t.Fatalf("图片头像中心 = %08X，应 %08X", got, want)
	}
	if got := avPix(img, 8+1, 8+1); got != avColor(geom.RGBA(255, 255, 255)) {
		t.Fatalf("图片圆形角落 = %08X，应页面背景 %08X", got, avColor(geom.RGBA(255, 255, 255)))
	}
	if got := avPix(img, 60+8+2, 8+2); got != want {
		t.Fatalf("图片方形角落 = %08X，应图片色 %08X", got, want)
	}
}

// TestAvatarVisualGroupBorder 组内 1px 白色分隔环（colorBorderBg=Surface）：
// 第二个头像左缘 1px 为白色环带，2px 内为自身底色。
func TestAvatarVisualGroupBorder(t *testing.T) {
	red := geom.RGBA(245, 106, 0)
	green := geom.RGBA(135, 208, 104)
	img := avSnapshot(t, &AvatarGroup{Children: []ui.Widget{
		&Avatar{Text: "A", Color: red},
		&Avatar{Text: "B", Color: green},
	}})
	// 组内第一个头像在 (8,8)；第二个左缘 = 8+32-8 = 32。
	if got := avPix(img, 8+16+16, 8+4); got != avColor(green) {
		t.Fatalf("第二个头像覆盖区 = %08X，应绿色 %08X（后绘者盖前者）", got, avColor(green))
	}
	// 1px 环带在亚像素相位下约 94% 白（引擎描边 AA 语义），通道距白 ≤ 12。
	if got := avPix(img, 32, 8+16); avNearWhite(got) == false {
		t.Fatalf("组边框环带 = %08X，应近白（1px 分隔环）", got)
	}
	if got := avPix(img, 32+3, 8+16); got != avColor(green) {
		t.Fatalf("环带内底色 = %08X，应绿色 %08X", got, avColor(green))
	}
}

// avNearWhite 判断像素接近白色（容差 12，覆盖 1px 描边的亚像素 AA）。
func avNearWhite(v uint32) bool {
	r, g, b := int(v>>16&0xFF), int(v>>8&0xFF), int(v&0xFF)
	return 255-r <= 12 && 255-g <= 12 && 255-b <= 12
}
