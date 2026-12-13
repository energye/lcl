package wg

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 真窗回归（2026-12-13 用户反馈）：打开浮层后页头文字消失。
//
// 机理：页头行（标题 + Segmented，选中项带阴影）在节点树第 8 层开层；
// gather 曾按节点深度判 hasLayer 漏标记，父级被子树缓存当成"无层"回存，
// 但录制期 boundary 的 closePicture→Restart 换表让快照截残；浮层打开触发
// 结构脏 → 整屏重画 → 缓存重放丢掉标题文字。
// 本测试锁定"组件树不重建、仅浮层结构变化"路径下的文字保留。
type zzShadowHeaderPage struct {
	ui.Base
}

func (p *zzShadowHeaderPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 8)
	col.SetPadding(geom.InLTRB(40, 24, 40, 32))
	row := scene.Flex(scene.Horizontal, 8)
	row.Add(widgets.Label{Text: "页头标题ABC", Size: 20}.Build(ctx))
	// 复刻 Segmented 选中项：深层嵌套 + 模糊阴影（在节点树第 9 层开层）。
	cur := row
	for i := 0; i < 6; i++ {
		n := scene.Flex(scene.Horizontal, 0)
		cur.Add(n)
		cur = n
	}
	slider := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.RGBA(255, 255, 255)),
		Shadow: &scene.ShadowSpec{Dx: 0, Dy: 1, Blur: 3, Color: geom.RGBAa(0, 0, 0, 40)},
	})
	slider.SetSize2(40, 26)
	cur.Add(slider)
	// 阴影层之后的连续绘制（真实页头里 Segmented 之后还有预设色块行等）：
	// 保证 boundary Restart 后的新表长度超过旧 Mark 索引——截残快照非空
	// 才会被回存，从而复刻"重放丢文字"的完整链路。
	for i := 0; i < 6; i++ {
		row.Add(widgets.Label{Text: "尾注", Size: 14}.Build(ctx))
	}
	col.Add(row)
	return col
}

func TestSubtreeCacheKeepsTextAcrossOverlayOpen(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	c.MountWidget(&zzShadowHeaderPage{})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var title *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if title == nil {
			if sp := n.Text(); sp != nil && sp.Src == "页头标题ABC" {
				title = n
			}
		}
		return true
	})
	if title == nil {
		t.Fatal("找不到标题文本节点")
	}
	bandAvg := func() float64 {
		r := title.BoundsInRoot()
		sum, n := 0.0, 0
		for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
			for x := int(r.Min.X); x < int(r.Max.X); x++ {
				v := c.Backing().Pix()[y*c.Backing().W()+x]
				sum += float64(v >> 16 & 0xFF)
				n++
			}
		}
		if n == 0 {
			return -1
		}
		return sum / float64(n)
	}
	before := bandAvg()
	if before >= 244 {
		t.Fatalf("标题无墨迹（avg=%.1f），场景搭建有误", before)
	}

	// 组件树不重建：仅打开浮层（scene 结构脏 → 整屏重画 + 子树缓存重放）。
	ov := c.Overlay()
	if ov == nil {
		t.Fatal("overlay 未就绪")
	}
	if h := ov.Show(overlay.Entry{
		Band:   theme.BandPopup,
		Anchor: overlay.RectAnchor(geom.RectXYWH(200, 150, 80, 80)),
		Build: func() *scene.Node {
			b := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, 220, 240))})
			b.SetSize2(80, 80)
			return b
		},
	}); h == 0 {
		t.Fatal("浮层未打开")
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if after := bandAvg(); after >= 244 {
		t.Fatalf("打开浮层后页头文字丢失（avg before=%.1f after=%.1f）——子树缓存快照截残", before, after)
	}
}
