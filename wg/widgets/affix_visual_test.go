package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// affixImg 是帧缓冲的只读像素视图。
type affixImg interface {
	W() int
	H() int
	Row(int) []uint32
}

func affixRect(r geom.Rect) (int, int, int, int) {
	return int(r.Min.X + 0.5), int(r.Min.Y + 0.5), int(r.Max.X + 0.5), int(r.Max.Y + 0.5)
}

// affixPixelDiff 统计两图在矩形内的不同像素数。
func affixPixelDiff(a, b affixImg, r geom.Rect) int {
	x0, y0, x1, y1 := affixRect(r)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > a.W() {
		x1 = a.W()
	}
	if y1 > a.H() {
		y1 = a.H()
	}
	diff := 0
	for y := y0; y < y1; y++ {
		ra, rb := a.Row(y), b.Row(y)
		for x := x0; x < x1; x++ {
			if ra[x] != rb[x] {
				diff++
			}
		}
	}
	return diff
}

// affixNonBg 统计矩形内与背景色不同的像素数（防止“两张空白图相等”假通过）。
func affixNonBg(img affixImg, r geom.Rect, bg uint32) int {
	x0, y0, x1, y1 := affixRect(r)
	n := 0
	for y := y0; y < y1; y++ {
		row := img.Row(y)
		for x := x0; x < x1; x++ {
			if row[x] != bg {
				n++
			}
		}
	}
	return n
}

// affixMountFixed 挂载“长页 + 固定 Affix”场景并滚到固定态（含重建帧）。
func affixMountFixed(t *testing.T, th *theme.Data, a *Affix, page ui.Widget) (*wg.Container, *Scroll) {
	t.Helper()
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(400, 300)
	sc := &Scroll{Axis: scene.Vertical, Width: 300, Height: 200, Child: page}
	c.MountWidget(sc)
	for i := 0; i < 2; i++ {
		frame(t, c)
	}
	scrollTo(t, c, sc, 360) // 占位顶 = 视口顶 + 40 → 越过 offsetTop=50? 占位顶=40<50 → 固定
	frame(t, c)             // 翻转后的重建帧（全量重绘）
	if !a.Affixed() {
		t.Fatal("应固定")
	}
	return c, sc
}

// TestAffixFixedPixelMatchesFlow 固定内容与同主题同状态的流内渲染逐像素一致
// （证明无边框/底色/角标等包裹装饰、几何取实测），覆盖明暗主题与禁用态。
func TestAffixFixedPixelMatchesFlow(t *testing.T) {
	cases := []struct {
		name     string
		theme    *theme.Data
		disabled bool
	}{
		{"light", theme.Default(), false},
		{"light-disabled", theme.Default(), true},
		{"dark", theme.Dark(), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			top := float32(50)
			fixedBtn := &Button{Text: "Affix", Disabled: tc.disabled}
			a := NewAffix(fixedBtn)
			a.OffsetTop = &top
			page := &multiWidget{parts: []ui.Widget{
				&labelSpacer{h: 400}, a, &labelSpacer{h: 800},
			}}
			fixedC, _ := affixMountFixed(t, tc.theme, a, page)

			// 克隆：同一按钮直接放在流内，屏幕位置 = 固定态落位。
			cloneBtn := &Button{Text: "Affix", Disabled: tc.disabled}
			clonePage := &multiWidget{parts: []ui.Widget{
				&labelSpacer{h: 50}, cloneBtn, &labelSpacer{h: 800},
			}}
			opts := wg.DefaultOptions()
			opts.Theme = tc.theme
			cloneC := wg.NewHeadless(opts)
			defer cloneC.Close()
			cloneC.Resize(400, 300)
			cloneC.MountWidget(&Scroll{Axis: scene.Vertical, Width: 300, Height: 200, Child: clonePage})
			frame(t, cloneC)

			fr := fixedBtn.Node().BoundsInRoot()
			cr := cloneBtn.Node().BoundsInRoot()
			if d := fr.Min.Y - cr.Min.Y; d > 0.5 || d < -0.5 {
				t.Fatalf("固定落位 y = %v，克隆流内 y = %v", fr.Min.Y, cr.Min.Y)
			}
			if fr.W() != cr.W() || fr.H() != cr.H() {
				t.Fatalf("固定尺寸 %v×%v ≠ 流内 %v×%v", fr.W(), fr.H(), cr.W(), cr.H())
			}
			fi, ci := fixedC.Backing(), cloneC.Backing()
			if fi == nil || ci == nil {
				t.Fatal("无帧缓冲")
			}
			bg := fi.Row(5)[5]
			if n := affixNonBg(fi, fr, bg); n < 20 {
				t.Fatalf("固定内容区域内非背景像素仅 %d，疑似未绘制", n)
			}
			if d := affixPixelDiff(fi, ci, fr); d != 0 {
				t.Fatalf("固定内容与流内渲染存在 %d 个不同像素（尺寸 %v×%v，起点 %v）",
					d, fr.W(), fr.H(), fr.Min)
			}
		})
	}
}

// underlayPage 在 Affix 流内容下方垫一块纯红（固定落位处），用于层级像素验证。
type underlayPage struct {
	a   *Affix
	red *scene.Node
}

func (p *underlayPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(120, 400))
	col.Add(p.a.Build(ctx))
	col.Add(scene.Box(scene.BoxSpec{}).SetSize2(120, 800))
	st := scene.Stack()
	st.Add(col)
	p.red = scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 0, 0))}).SetSize2(200, 40)
	p.red.SetPositionKeepSize(true)
	p.red.SetStackPosition(geom.Pt(0, 410)) // scroll 360 后位于根坐标 y=50..90（固定落位）
	st.Add(p.red)
	return st
}

// TestAffixFixedPaintsAboveContent 固定内容必须在下方内容之上绘制：固定项
// 中心像素与无垫底的流内同位置按钮一致（而不是红色）。
func TestAffixFixedPaintsAboveContent(t *testing.T) {
	top := float32(50)
	btn := &Button{Text: "Affix"}
	a := NewAffix(btn)
	a.OffsetTop = &top
	page := &underlayPage{a: a}
	fixedC, _ := affixMountFixed(t, theme.Default(), a, page)

	cloneBtn := &Button{Text: "Affix"}
	cloneC := wg.NewHeadless(wg.DefaultOptions())
	defer cloneC.Close()
	cloneC.Resize(400, 300)
	cloneC.MountWidget(&Scroll{Axis: scene.Vertical, Width: 300, Height: 200,
		Child: &multiWidget{parts: []ui.Widget{
			&labelSpacer{h: 50}, cloneBtn, &labelSpacer{h: 800},
		}}})
	frame(t, cloneC)

	fr := btn.Node().BoundsInRoot()
	x0, y0, x1, y1 := affixRect(fr)
	cx, cy := (x0+x1)/2, (y0+y1)/2
	fi, ci := fixedC.Backing(), cloneC.Backing()
	if fi == nil || ci == nil {
		t.Fatal("无帧缓冲")
	}
	if fp, cp := fi.Row(cy)[cx], ci.Row(cy)[cx]; fp != cp {
		t.Fatalf("固定内容中心像素 %08x ≠ 流内 %08x（被下层红色覆盖？）", fp, cp)
	}
	if d := affixPixelDiff(fi, ci, fr); d != 0 {
		// 固定项四角是圆角混合像素：下方垫底（红）与克隆页背景不同，
		// 边圈允许差异；内圈必须逐像素一致（覆盖正常）。
		inner := geom.Rect{Min: geom.Pt(fr.Min.X+4, fr.Min.Y+4), Max: geom.Pt(fr.Max.X-4, fr.Max.Y-4)}
		if inner.W() > 0 && inner.H() > 0 {
			if d2 := affixPixelDiff(fi, ci, inner); d2 != 0 {
				t.Fatalf("固定内容内圈与流内渲染存在 %d 个不同像素（覆盖异常）", d2)
			}
		}
	}
}
