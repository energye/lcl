package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// anchorTitleText 返回标题行盒内的文本节点（颜色断言用）。
func anchorTitleText(n *scene.Node) *scene.Node {
	var out *scene.Node
	n.Walk(func(x *scene.Node) bool {
		if x.Text() != nil {
			out = x
			return false
		}
		return true
	})
	return out
}

func mountAnchorPageTheme(t *testing.T, th *theme.Data, w, h float32, p *anchorPage) (*wg.Container, *Scroll) {
	t.Helper()
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(400, 300)
	sc := &Scroll{Axis: scene.Vertical, Width: w, Height: h, Child: p}
	c.MountWidget(sc)
	frame(t, c)
	return c, sc
}

// TestAnchorVisualColors 轨/墨条/标题颜色与"无行底/无包裹装饰"的像素证据
// （antd 5.29.3：colorSplit 轨、primary 墨条、active 标题 primary、无背景）。
func TestAnchorVisualColors(t *testing.T) {
	cases := []struct {
		name string
		th   *theme.Data
	}{
		{"light", theme.Light()},
		{"dark", theme.Dark()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAnchor(anchorLinks("#a", "#b", "#c")...)
			p := newAnchorPage(a, []string{"#a", "#b", "#c"}, 100)
			p.side = true // 官方 basic 两栏：左区块右锚点（默认 Affix 钉顶）
			c, sc := mountAnchorPageTheme(t, tc.th, 300, 120, p)
			scrollTo(t, c, sc, 150) // active #b
			frame(t, c)             // 固定切换 + 高亮重建帧
			frame(t, c)
			if a.ActiveHref() != "#b" {
				t.Fatalf("高亮 = %q，应 #b", a.ActiveHref())
			}
			bk := c.Backing()
			if bk == nil {
				t.Fatal("无帧缓冲")
			}
			ink := a.ink.BoundsInRoot()
			rail := a.rail.BoundsInRoot()
			root := a.root.BoundsInRoot()
			ix, iy := int(ink.Min.X+1), int((ink.Min.Y+ink.Max.Y)/2)
			if got, want := bk.Row(iy)[ix], tc.th.Color.Primary.PremulBGRA(); got != want {
				t.Fatalf("墨条像素 %08x，应主色 %08x", got, want)
			}
			rx, ry := int(rail.Min.X+1), int(ink.Max.Y+10)
			if got, want := bk.Row(ry)[rx], tc.th.Color.Split.PremulBGRA(); got != want {
				t.Fatalf("左轨像素 %08x，应 colorSplit %08x", got, want)
			}
			// 行内空白（标题右侧）必须保持页面底色：无行底/无包裹装饰。
			bg := bk.Row(5)[5]
			bx, by := int(root.Max.X-4), int(a.titles[0].node.BoundsInRoot().Min.Y+11)
			if got := bk.Row(by)[bx]; got != bg {
				t.Fatalf("行内空白像素 %08x ≠ 背景 %08x（存在行底/包裹装饰）", got, bg)
			}
			// active 标题主色，其余 colorText。
			if got, want := anchorTitleText(a.titles[1].node).Text().Color, tc.th.Color.Primary; got != want {
				t.Fatalf("active 标题色 %v，应 %v", got, want)
			}
			if got, want := anchorTitleText(a.titles[0].node).Text().Color, tc.th.Color.Text; got != want {
				t.Fatalf("普通标题色 %v，应 %v", got, want)
			}
		})
	}
}
