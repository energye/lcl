package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
)

func galleryTestFrame(t *testing.T, c *wg.Container) {
	t.Helper()
	for i := 0; i < 4; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
}

func galleryFirstLabel(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func galleryAncestor(n *scene.Node, label string) *scene.Node {
	for p := n; p != nil; p = p.Parent() {
		if p.HitSpec().Label == label {
			return p
		}
	}
	return nil
}

func galleryAbs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestGalleryFollowsViewportResizeAndLayout 锁定反馈：卡片/图标网格随窗口
// resize 重排（非固定 900）；项高 100、图标/组件名水平居中、图标名与图标
// 间距 8px（官方 margin-xs）、名称盒宽=项宽-8。
func TestGalleryFollowsViewportResizeAndLayout(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 1100)
	c.MountWidget(doc.Page(iconMeta()))
	galleryTestFrame(t, c)

	measure := func(tag string) float32 {
		name := galleryFirstLabel(c, "icon-name")
		if name == nil {
			t.Fatalf("%s: 未找到 icon-name", tag)
		}
		tile := galleryAncestor(name, "icon-outlined")
		if tile == nil {
			t.Fatalf("%s: icon-name 未归属 icon-outlined 列表项", tag)
		}
		var glyph *scene.Node
		tile.Walk(func(n *scene.Node) bool {
			if glyph == nil && n.HitSpec().Label == "icon-glyph" {
				glyph = n
			}
			return glyph == nil
		})
		if glyph == nil {
			t.Fatalf("%s: 列表项缺少 icon-glyph", tag)
		}
		tb, nb, gb := tile.BoundsInRoot(), name.BoundsInRoot(), glyph.BoundsInRoot()
		if galleryAbs(tb.H()-100) > 1 {
			t.Fatalf("%s: 项高 %.1f，期望 100", tag, tb.H())
		}
		if galleryAbs(nb.Center().X-tb.Center().X) > 1 {
			t.Fatalf("%s: 组件名中心 x=%.1f 未对齐项中心 x=%.1f", tag, nb.Center().X, tb.Center().X)
		}
		if galleryAbs(gb.Center().X-tb.Center().X) > 1 {
			t.Fatalf("%s: 图标中心 x=%.1f 未对齐项中心 x=%.1f", tag, gb.Center().X, tb.Center().X)
		}
		if galleryAbs(nb.W()-(tb.W()-8)) > 1.5 {
			t.Fatalf("%s: 名称盒宽 %.1f，期望项宽-8=%.1f", tag, nb.W(), tb.W()-8)
		}
		if gap := nb.Min.Y - gb.Max.Y; galleryAbs(gap-8) > 1 {
			t.Fatalf("%s: 图标-组件名间距 %.1f，期望 8", tag, gap)
		}
		return tb.W()
	}

	w1 := measure("1100")
	// 6 列排布：前 6 项同一行，第 7 项换到下一行。
	var names [7]*scene.Node
	idx := 0
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "icon-name" && idx < len(names) {
			names[idx] = n
			idx++
		}
		return idx < len(names)
	})
	if idx < 7 {
		t.Fatalf("icon-name 不足 7 项：%d", idx)
	}
	y0 := names[0].BoundsInRoot().Min.Y
	for i := 1; i < 6; i++ {
		if galleryAbs(names[i].BoundsInRoot().Min.Y-y0) > 1 {
			t.Fatalf("第 %d 项未与首项同排（6 列表）：y=%.1f vs %.1f", i+1, names[i].BoundsInRoot().Min.Y, y0)
		}
	}
	if names[6].BoundsInRoot().Min.Y <= y0+1 {
		t.Fatalf("第 7 项未换行：y=%.1f vs 首行 %.1f", names[6].BoundsInRoot().Min.Y, y0)
	}
	c.Resize(1500, 1100)
	galleryTestFrame(t, c)
	w2 := measure("1500")
	c.Resize(760, 1100)
	galleryTestFrame(t, c)
	w3 := measure("760")
	if !(w2 > w1 && w1 > w3) {
		t.Fatalf("列表项宽未随窗口自适应: 1500→%.1f 1100→%.1f 760→%.1f", w2, w1, w3)
	}
}

// TestGalleryLightCanvasMatchesAntdWhite 锁定反馈：浅色主题页面画布为
// 官方文档页白底 #FFFFFF（非 #F5F5F5 灰底）。
func TestGalleryLightCanvasMatchesAntdWhite(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 900)
	c.MountWidget(doc.Page(iconMeta()))
	galleryTestFrame(t, c)
	b := c.Snapshot()
	if b == nil {
		t.Fatal("无合成缓冲")
	}
	w := b.W()
	px := b.Pix()
	if v := px[5*w+5]; v != 0xFFFFFFFF {
		t.Fatalf("浅色页面画布 (5,5)=#%08X，期望白色 #FFFFFFFF", v)
	}
}

func galleryWheel(c *wg.Container, dy float32) {
	c.PushEvent(&input.WheelEvent{
		Pos: geom.Pt(300, 300), Delta: geom.Pt(0, dy), Time: time.Now(),
	})
}

// TestGalleryToolbarSearchFitsAndSticky 锁定反馈：搜索框不得超出父容器宽；
// 工具栏滚到视口顶部后 sticky 固定，且滚出列表容器后不再常驻顶部。
func TestGalleryToolbarSearchFitsAndSticky(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 800)
	c.MountWidget(doc.Page(iconMeta()))
	galleryTestFrame(t, c)

	bar := galleryFirstLabel(c, "gallery-bar")
	search := galleryFirstLabel(c, "gallery-search")
	track := galleryFirstLabel(c, "gallery-filter-track")
	if bar == nil || search == nil || track == nil {
		t.Fatalf("缺少锚点 bar=%v search=%v track=%v", bar != nil, search != nil, track != nil)
	}
	bb, sb, tb := bar.BoundsInRoot(), search.BoundsInRoot(), track.BoundsInRoot()
	if sb.Max.X > bb.Max.X+1 {
		t.Fatalf("搜索框右缘 %.1f 超出工具栏 %.1f", sb.Max.X, bb.Max.X)
	}
	if sb.Min.X < tb.Max.X+1 {
		t.Fatalf("搜索框左缘 %.1f 与 Segmented 右缘 %.1f 重叠", sb.Min.X, tb.Max.X)
	}

	// 向下滚到工具栏占位越过视口顶部 → 固定层里的工具栏贴视口顶。
	top0 := bb.Min.Y
	galleryWheel(c, top0+120)
	galleryTestFrame(t, c)
	var pin *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "gallery-bar" {
			b := n.BoundsInRoot()
			if galleryAbs(b.Min.Y) <= 2 {
				pin = n
			}
		}
		return pin == nil
	})
	if pin == nil {
		t.Fatal("滚动后工具栏未固定在视口顶部")
	}
	if pin.BoundsInRoot().W() != bb.W() {
		t.Fatalf("固定工具栏宽 %.1f，期望与流内一致 %.1f", pin.BoundsInRoot().W(), bb.W())
	}

	// 滚过列表容器底部：工具栏不得继续常驻视口顶。
	galleryWheel(c, 40000)
	galleryTestFrame(t, c)
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "gallery-bar" && galleryAbs(n.BoundsInRoot().Min.Y) <= 2 {
			t.Fatal("滚出列表容器后工具栏仍常驻视口顶部（缺 sticky 容器边界）")
		}
		return true
	})
}

// TestGalleryStickyToolbarOpaque 锁定滚动/切换类型时固定工具栏必须完全遮盖
// 后方图标文本：吸顶工具栏与流内工具栏逐像素一致，且切换过滤重建后无残影。
func TestGalleryStickyToolbarOpaque(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 1000)
	c.MountWidget(doc.Page(iconMeta()))
	galleryTestFrame(t, c)
	bar0 := galleryFirstLabel(c, "gallery-bar")
	if bar0 == nil {
		t.Fatal("缺少 gallery-bar")
	}
	barTop := bar0.BoundsInRoot().Min.Y

	capture := func(tag string, pinned bool) ([]uint32, int, int) {
		var bar *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "gallery-bar" {
				y := n.BoundsInRoot().Min.Y
				if pinned && galleryAbs(y) <= 2 {
					bar = n
				}
				if !pinned && galleryAbs(y-barTop) <= 2 {
					bar = n
				}
			}
			return bar == nil
		})
		if bar == nil {
			t.Fatalf("%s: 未找到工具栏（pinned=%v）", tag, pinned)
		}
		b := bar.BoundsInRoot()
		snap := c.Snapshot()
		if snap == nil {
			t.Fatalf("%s: 无合成缓冲", tag)
		}
		px := snap.Pix()
		sw := snap.W()
		x0, x1 := int(b.Min.X)+2, int(b.Max.X)-2
		y0, y1 := int(b.Min.Y)+2, int(b.Min.Y)+46
		out := make([]uint32, 0, (x1-x0)*(y1-y0))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				out = append(out, px[y*sw+x])
			}
		}
		return out, x1 - x0, y1 - y0
	}
	cmp := func(tag string, a, b []uint32) {
		if len(a) != len(b) {
			t.Fatalf("%s: 工具栏尺寸变化 %d vs %d", tag, len(a), len(b))
		}
		bad := 0
		for i := range a {
			if a[i] != b[i] {
				bad++
			}
		}
		if bad > 0 {
			t.Fatalf("%s: 吸顶工具栏与流内像素不一致 %d 处（后方文本/残影穿透）", tag, bad)
		}
	}

	// 全偏移扫描：37px 步长覆盖吸顶后的多个亚像素相位，逐位比较固定工具栏
	// 裁剪与流内参考（防止某偏移下文字二遍/层展平导致后方文字穿透）。
	scanPinned := func(tag string, ref []uint32) {
		galleryWheel(c, -100000)
		galleryTestFrame(t, c)
		for i := 1; i <= 24; i++ {
			galleryWheel(c, 37)
			galleryTestFrame(t, c)
			var pinned *scene.Node
			c.Walk(func(n *scene.Node) bool {
				if n.HitSpec().Label == "gallery-bar" && galleryAbs(n.BoundsInRoot().Min.Y) <= 2 {
					pinned = n
				}
				return pinned == nil
			})
			if pinned == nil {
				continue
			}
			got, _, _ := capture(tag, true)
			cmp(fmt.Sprintf("%s@%d", tag, i), ref, got)
		}
	}

	flow0, _, _ := capture("初始流内", false)
	galleryWheel(c, barTop+120)
	galleryTestFrame(t, c)
	pinned0, _, _ := capture("滚动吸顶", true)
	cmp("滚动吸顶", flow0, pinned0)
	scanPinned("滚动全偏移", flow0)

	// 切换类型标签（触发列表重建 + 固定工具栏重建）后仍须与流内逐像素一致。
	iconListDemo.theme = 2
	iconListDemo.MarkDirty()
	galleryTestFrame(t, c)
	galleryWheel(c, -100000)
	galleryTestFrame(t, c)
	flow2, _, _ := capture("切换后流内", false)
	galleryWheel(c, barTop+120)
	galleryTestFrame(t, c)
	pinned2, _, _ := capture("切换后吸顶", true)
	cmp("切换实底风格后", flow2, pinned2)
	scanPinned("切换全偏移", flow2)

	iconListDemo.theme = 0
	iconListDemo.MarkDirty()
	galleryTestFrame(t, c)
	galleryWheel(c, -100000)
	galleryTestFrame(t, c)
	flow0b, _, _ := capture("恢复流内", false)
	galleryWheel(c, barTop+120)
	galleryTestFrame(t, c)
	pinned0b, _, _ := capture("恢复吸顶", true)
	cmp("恢复全部后", flow0b, pinned0b)
}

// TestSpinTickerOnlyWhenVisible 锁定 CPU 反馈：旋转图标在视口外时不得保持
// 60Hz 帧泵（空闲 CPU 0%）；滚入视口才启动动画，滚出后停止。
func TestSpinTickerOnlyWhenVisible(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(1100, 800)
	c.MountWidget(doc.Page(iconMeta()))
	galleryTestFrame(t, c)

	if c.Animating() {
		t.Fatal("首屏为图标列表（旋转图标在视口外），不应有动画帧泵")
	}
	syncIcon := galleryFirstLabel(c, "icon-sync")
	if syncIcon == nil {
		t.Fatal("缺少 icon-sync")
	}
	// 把旋转图标滚入视口（在列表下方代码演示区）。
	galleryWheel(c, syncIcon.BoundsInRoot().Min.Y-200)
	galleryTestFrame(t, c)
	if b := syncIcon.BoundsInRoot(); b.Min.Y < 0 || b.Max.Y > 800 {
		t.Fatalf("滚动后 icon-sync 未进入视口: %v", b)
	}
	galleryTestFrame(t, c)
	if !c.Animating() {
		t.Fatal("旋转图标可见时动画帧泵未启动")
	}
	// 滚回列表顶部：旋转图标出视口，帧泵应停机。
	galleryWheel(c, -syncIcon.BoundsInRoot().Min.Y+2000)
	galleryTestFrame(t, c)
	galleryTestFrame(t, c)
	if c.Animating() {
		t.Fatal("旋转图标滚出视口后动画帧泵未停止")
	}
}
