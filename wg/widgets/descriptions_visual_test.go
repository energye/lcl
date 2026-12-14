package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Descriptions 视觉像素用例（BGRA32 预乘小端）：bordered 外框/网格线
// = Split、label 底 = FillAlter（白底合成 #FAFAFA）、外圆角外透页背景、
// 无边框零底色。几何数值断言在 descriptions_test.go。

type descVisualPage struct {
	ui.Base
	d  *Descriptions
	at geom.Point
}

func (p *descVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	n := p.d.Build(ctx)
	n.SetStackPosition(p.at).SetPositionKeepSize(true)
	st.Add(n)
	// 页面底用 Background（#F5F5F5）：bordered view 必须自带 Surface 容器底，
	// content 格才是白（官方白容器），label 底 #FAFAFA 才与内容格可区分。
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(theme.Default().Color.Background)}, st)
	root.SetSize2(460, 360)
	return root
}

func descPix(img rasterBacking, x, y int) uint32 { return img.Row(y)[x] }

func descNearPix(img rasterBacking, x, y int, want [3]int, tol int) bool {
	v := descPix(img, x, y)
	r, g, b := int(v>>16&0xFF), int(v>>8&0xFF), int(v&0xFF)
	dr, dg, db := r-want[0], g-want[1], b-want[2]
	if dr < 0 {
		dr = -dr
	}
	if dg < 0 {
		dg = -dg
	}
	if db < 0 {
		db = -db
	}
	return dr <= tol && dg <= tol && db <= tol
}

func descVisualSnap(t *testing.T, d *Descriptions, at geom.Point) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(460, 360)
	c.MountWidget(&descVisualPage{d: d, at: at})
	frame(t, c)
	return c.Snapshot()
}

func TestDescriptionsVisualBordered(t *testing.T) {
	th := theme.Default()
	d := NewDescriptions([]DescriptionItem{{Label: "名", Content: "值"}})
	d.Columns = 1
	d.Bordered = true
	d.Width = 300
	img := descVisualSnap(t, d, geom.Pt(20, 20))

	split := [3]int{int(th.Color.Split.R), int(th.Color.Split.G), int(th.Color.Split.B)}
	white := [3]int{255, 255, 255}
	// 外框顶边（避开圆角）：(20,20) 是圆角外 → 页背景白。
	if !descNearPix(img, 120, 20, split, 3) {
		t.Fatalf("view 顶边框像素 %08X，应 Split", descPix(img, 120, 20))
	}
	pageBg := [3]int{int(th.Color.Background.R), int(th.Color.Background.G), int(th.Color.Background.B)}
	if !descNearPix(img, 20, 20, pageBg, 2) {
		t.Fatalf("圆角外像素 %08X，应透页背景", descPix(img, 20, 20))
	}
	// label 底 = FillAlter(0,0,0,.02) 叠白 = #FAFAFA（文字起点 45,37 之外）。
	if !descNearPix(img, 30, 30, [3]int{250, 250, 250}, 3) {
		t.Fatalf("label 底色像素 %08X，应 ≈#FAFAFA", descPix(img, 30, 30))
	}
	// 定位 label 格与 content 格换列：格右缘附近存在 Split 分隔线
	// （浮点列宽可能跨两像素 AA，取邻近窗口任意命中，容差放宽）。
	label := descFindByLabel(t, d, "desc-label")
	lb := label.BoundsInRoot()
	lineHit := false
	for x := int(lb.Max.X) - 2; x <= int(lb.Max.X)+2; x++ {
		if descNearPix(img, x, 30, split, 60) {
			lineHit = true
			break
		}
	}
	if !lineHit {
		t.Fatalf("列分隔线缺失（label 右缘 %.1f 附近）", lb.Max.X)
	}
	contentX := int(lb.Max.X) + 4
	if !descNearPix(img, contentX, 30, white, 0) {
		t.Fatalf("content 格应为容器白（表头/内容双色），实测 %08X", descPix(img, contentX, 30))
	}
	// 单行（同时是末行）：底边框存在、行间无第二条底线。
	if !descNearPix(img, 120, 20+int(lb.H())+1, split, 3) {
		t.Fatalf("view 底边框像素 %08X，应 Split", descPix(img, 120, 20+int(lb.H())+1))
	}
}

func TestDescriptionsVisualPlain(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{{Label: "名", Content: "值"}})
	d.Columns = 1
	d.Width = 300
	img := descVisualSnap(t, d, geom.Pt(20, 20))

	// 无边框：零底色（透页背景），无外框/无分隔线。
	bg := [3]int{int(theme.Default().Color.Background.R), int(theme.Default().Color.Background.G), int(theme.Default().Color.Background.B)}
	if !descNearPix(img, 150, 30, bg, 0) {
		t.Fatalf("plain 格内底色 %08X，应透页背景", descPix(img, 150, 30))
	}
	if !descNearPix(img, 120, 20, bg, 0) {
		t.Fatalf("plain 顶部像素 %08X，不应有外框", descPix(img, 120, 20))
	}
	label := descFindByLabel(t, d, "desc-label")
	lb := label.BoundsInRoot()
	midX := int(lb.Max.X) - 2
	if !descNearPix(img, midX, 30, bg, 0) {
		t.Fatalf("plain 格内像素 %08X，应透页背景", descPix(img, midX, 30))
	}
}

// descFindByLabel 重新挂载并返回首个 label 节点（像素坐标用）。
func descFindByLabel(t *testing.T, d *Descriptions, label string) *scene.Node {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(460, 360)
	c.MountWidget(&descVisualPage{d: d, at: geom.Pt(20, 20)})
	frame(t, c)
	var found *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if found != nil {
			return false
		}
		if n.HitSpec().Label == label {
			found = n
		}
		return true
	})
	if found == nil {
		t.Fatalf("未找到 %s", label)
	}
	return found
}
