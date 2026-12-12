package main

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	frameclk "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 本文件是三个反馈问题的端到端回归（真页 + 帧泵 + 像素证据）：
//  1. 自定义展开图标 "−" 在滚动后的局部重绘帧消失（零高路径包围盒被
//     MapRect 折叠成原点空矩形，被视口裁剪误丢）；
//  2. borderless/carded 动效期内容文字发粗（透明离屏层内的 LCD 子像素
//     掩版；动画帧必须为灰度 AA：三通道相等）；
//  3. 嵌套面板内层重开后外层内容高度过期（内容盒高度自动随内容）。

func regressionPage(t *testing.T) (*wg.Container, *frameclk.ManualTicker) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1920, 1080)
	c.MountWidget(doc.Page(pageMeta()))
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	tk := c.RunManual(clk)
	if tk == nil {
		t.Fatal("RunManual 失败")
	}
	for i := 0; i < 3; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	return c, tk
}

func regressionHeader(n *scene.Node, title string) *scene.Node {
	if n.HitSpec().Label == "collapse" {
		found := false
		var scan func(*scene.Node)
		scan = func(z *scene.Node) {
			if tt := z.Text(); tt != nil && strings.Contains(tt.Src, title) {
				found = true
			}
			for _, ch := range z.Children() {
				scan(ch)
			}
		}
		scan(n)
		if found {
			return n
		}
	}
	for _, ch := range n.Children() {
		if r := regressionHeader(ch, title); r != nil {
			return r
		}
	}
	return nil
}

func regressionText(n *scene.Node, sub string) *scene.Node {
	if tt := n.Text(); tt != nil && strings.Contains(tt.Src, sub) {
		return n
	}
	for _, ch := range n.Children() {
		if r := regressionText(ch, sub); r != nil {
			return r
		}
	}
	return nil
}

func regressionClick(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
}

func regressionInk(img interface{ Row(int) []uint32 }, r geom.Rect, bg uint32) int {
	n := 0
	for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
		row := img.Row(y)
		if row == nil {
			continue
		}
		for x := int(r.Min.X); x < int(r.Max.X); x++ {
			if x < 0 || x >= len(row) {
				continue
			}
			if row[x] != bg {
				n++
			}
		}
	}
	return n
}

// TestCollapseMinusIconAfterScroll 是问题 1 的端到端回归：滚动入场后
// 展开态自定义图标（水平单笔画 "−"）必须仍有墨迹。修复前局部重绘帧
// 该图标整块空白（描边设备矩形落在原点被裁剪丢弃）。
func TestCollapseMinusIconAfterScroll(t *testing.T) {
	c, tk := regressionPage(t)
	var scroll *scene.Node
	var find func(*scene.Node)
	find = func(n *scene.Node) {
		if n.HitSpec().Label == "scroll-both-v" && scroll == nil {
			scroll = n
		}
		for _, ch := range n.Children() {
			find(ch)
		}
	}
	find(c.Scene())
	if scroll == nil {
		t.Fatal("找不到页面滚动容器")
	}
	hdr := regressionHeader(c.Scene(), "自定义 · 第一节")
	if hdr == nil {
		t.Fatal("自定义 · 第一节表头不存在")
	}
	scroll.SetScrollOffset(scroll.ScrollOffset() + hdr.BoundsInRoot().Min.Y - 200)
	for i := 0; i < 10; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	img := c.Snapshot()
	if img == nil {
		t.Fatal("快照为空")
	}
	var marks []*scene.Node
	var collect func(*scene.Node)
	collect = func(n *scene.Node) {
		if n.HitSpec().Label == "custom-arrow-mark" {
			marks = append(marks, n)
		}
		for _, ch := range n.Children() {
			collect(ch)
		}
	}
	collect(c.Scene())
	if len(marks) == 0 {
		t.Fatal("找不到自定义展开图标")
	}
	r := marks[0].BoundsInRoot()
	if int(r.Min.Y)-3 < 0 || int(r.Min.Y)-3 >= img.H() || int(r.Min.X)+20 >= img.W() {
		t.Fatalf("图标不在视口内: %v", r)
	}
	bg := img.Row(int(r.Min.Y) - 3)[int(r.Min.X)+20]
	ink := regressionInk(img, r, bg)
	if ink == 0 {
		t.Fatalf("滚动入场后展开态图标无墨迹（“−”消失）: bounds=%v bg=%08X", r, bg)
	}
}

// animPage 是单组件页壳：嵌 ui.Base 提供 BindState/InvalidateRoot，
// 深层 MarkDirty 才能置根脏（直接 MountWidget 原始控件时状态不落根）。
type animPage struct {
	ui.Base
	child ui.Widget
}

func (p *animPage) Build(ctx *ui.BuildContext) *scene.Node { return p.child.Build(ctx) }

// TestCollapseAnimationTextStable 是问题 2 的端到端回归：折叠动效期间
// 内容文字必须与静止态**逐像素一致**（内容不进透明离屏层，高度裁剪动画
// 不改变字形 AA；曾因组透明度强制灰度 AA 导致动效期变细）。覆盖
// borderless 与 carded 两个透明内容变体。
func TestCollapseAnimationTextStable(t *testing.T) {
	cases := []struct {
		name string
		text string
		pick func(*collapseWidgets) *widgets.Collapse
	}{
		{"carded", "自定义 · 第二节内容", func(w *collapseWidgets) *widgets.Collapse { return w.custom }},
		{"borderless", "简洁 · 第二节内容", func(w *collapseWidgets) *widgets.Collapse { return w.borderless }},
		{"bordered", "命中路径 → Dispatcher", func(w *collapseWidgets) *widgets.Collapse { return w.basic }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newCollapseWidgets()
			c := wg.NewHeadless(wg.DefaultOptions())
			defer c.Close()
			c.Resize(1200, 600)
			c.MountWidget(&animPage{child: stageWidth{tc.pick(w)}})
			clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
			tk := c.RunManual(clk)
			for i := 0; i < 5; i++ {
				tk.Advance(frameclk.DefaultStep)
			}
			var hdrs []*scene.Node
			var collect func(*scene.Node)
			collect = func(n *scene.Node) {
				if n.HitSpec().Label == "collapse" {
					hdrs = append(hdrs, n)
				}
				for _, ch := range n.Children() {
					collect(ch)
				}
			}
			collect(c.Scene())
			if len(hdrs) < 2 {
				t.Fatal("表头不足")
			}
			regressionClick(c, hdrs[1].BoundsInRoot().Center())
			patch := func() (geom.Rect, []uint32, int) {
				txt := regressionText(c.Scene(), tc.text)
				if txt == nil {
					return geom.Rect{}, nil, 0
				}
				b := txt.BoundsInRoot()
				img := c.Snapshot()
				if img == nil || int(b.Min.Y)+6 > img.H() || int(b.Max.X) > img.W() {
					return geom.Rect{}, nil, 0
				}
				r := geom.RectLTRB(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+6)
				var pix []uint32
				ink := 0
				for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
					row := img.Row(y)[int(r.Min.X):int(r.Max.X)]
					pix = append(pix, row...)
					for _, px := range row {
						if (px>>16)&0xFF < 235 && (px>>8)&0xFF < 235 && px&0xFF < 235 {
							ink++
						}
					}
				}
				return r, pix, ink
			}
			// 动效后段（≈96–176ms，仍在 200ms 动画内）取已显露的文字顶行。
			var animPix []uint32
			var animRect geom.Rect
			for i := 0; i < 12; i++ {
				tk.Advance(frameclk.DefaultStep)
				if i >= 6 && i <= 11 {
					if r, pix, ink := patch(); ink > 4 {
						animRect, animPix = r, pix
					}
				}
			}
			if len(animPix) == 0 {
				t.Fatal("动效期未见文字墨迹（采样窗口异常）")
			}
			for i := 0; i < 25; i++ {
				tk.Advance(frameclk.DefaultStep)
			}
			r, settlePix, _ := patch()
			if r != animRect || len(settlePix) != len(animPix) {
				t.Fatalf("动效与落定采样区不一致: anim=%v settle=%v", animRect, r)
			}
			diff := 0
			for i := range animPix {
				if animPix[i] != settlePix[i] {
					diff++
				}
			}
			if diff != 0 {
				t.Fatalf("动效期文字与静止态不一致：%d 像素差异（字形/不透明度发生了变化）", diff)
			}
		})
	}
}
