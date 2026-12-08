package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Button antd 5.29.3 对齐单测（官方 UMD DOM/token 实测基准）─────────

// btnTextSrc 返回按钮内部文本节点的渲染串（button-label 锚）。
func btnTextSrc(n *scene.Node) string {
	src := ""
	n.Walk(func(c *scene.Node) bool {
		if src != "" {
			return false
		}
		if c.Kind() == scene.KindText && c.HitSpec().Label == "button-label" && c.Text() != nil {
			src = c.Text().Src
			return false
		}
		return true
	})
	return src
}

// btnLabelCenter 返回按钮文本节点的根坐标中心。
func btnLabelCenter(n *scene.Node) (geom.Point, bool) {
	var pt geom.Point
	found := false
	n.Walk(func(c *scene.Node) bool {
		if found {
			return false
		}
		if c.Kind() == scene.KindText && c.HitSpec().Label == "button-label" {
			pt = c.BoundsInRoot().Center()
			found = true
			return false
		}
		return true
	})
	return pt, found
}

func btnTestRig(t *testing.T) *controlRig {
	t.Helper()
	return newControlRig()
}

// TestButtonTwoCNChars 两字中文插入空格语义（官方 chinese-space 实测：
// string 子节点插 1 个 ASCII 空格；text/link 与带 icon 不插）。
func TestButtonTwoCNChars(t *testing.T) {
	r := btnTestRig(t)
	off := false
	cases := []struct {
		name string
		b    *Button
		want string
	}{
		{"默认自动插入空格", NewButton("确定"), "确 定"},
		{"autoInsertSpace=false 不插", &Button{Text: "确定", Size: ui.SizeMedium, AutoInsertSpace: &off}, "确定"},
		{"text 变体不插", &Button{Text: "确定", Size: ui.SizeMedium, Type: TypeText}, "确定"},
		{"link 变体不插", &Button{Text: "确定", Size: ui.SizeMedium, Type: TypeLink}, "确定"},
		{"带图标不插", &Button{Text: "确定", Size: ui.SizeMedium, Icon: NewIcon("search")}, "确定"},
		{"loading 无图标仍插", &Button{Text: "确定", Size: ui.SizeMedium, Loading: true}, "确 定"},
	}
	for _, c := range cases {
		n := c.b.Build(r.ctx)
		if got := btnTextSrc(n); got != c.want {
			t.Errorf("%s：文本 = %q，期望 %q", c.name, got, c.want)
		}
	}
	// 三字以上不插空格。
	if got := btnTextSrc(NewButton("确定吗").Build(r.ctx)); got != "确定吗" {
		t.Errorf("非两字中文不应插空格，实际 %q", got)
	}
}

// TestButtonGeometry antd 边框盒几何：宽=内容+双向内距+2px 边框（text/link
// 同样含透明边框）；圆钮 padding 0 + minWidth=控件高；icon-only 宽=控件高。
func TestButtonGeometry(t *testing.T) {
	th := theme.Default()
	font := ui.FontOf(th, th.Font.SizeBase)
	measure := func(s string) float32 {
		return text.LayoutText(s, font, text.Options{}).Size.W
	}
	r := btnTestRig(t)

	// 英文文本：+15×2 padding +1×2 border。
	def := NewButton("Default")
	n := r.mount(def)
	want := measure("Default") + 32
	if d := n.BoundsInRoot().W() - want; d < -0.01 || d > 0.01 {
		t.Fatalf("默认按钮宽 = %.2f，期望 %.2f（内容+32 边框盒）", n.BoundsInRoot().W(), want)
	}
	// text 变体（透明边框仍占位）。
	txt := &Button{Text: "Text", Size: ui.SizeMedium, Type: TypeText}
	tw := r.mount(txt).BoundsInRoot().W()
	if wantT := measure("Text") + 32; tw-wantT < -0.01 || tw-wantT > 0.01 {
		t.Fatalf("text 按钮宽 = %.2f，期望 %.2f", tw, wantT)
	}
	// 两字中文：插空格宽 = 紧凑宽 + 空格 advance。
	tight := &Button{Text: "确定", Size: ui.SizeMedium, AutoInsertSpace: &[]bool{false}[0]}
	spaced := NewButton("确定")
	tw2, sw2 := r.mount(tight).BoundsInRoot().W(), r.mount(spaced).BoundsInRoot().W()
	spaceAdv := measure("确 定") - measure("确定")
	if d := sw2 - tw2 - spaceAdv; d < -0.01 || d > 0.01 {
		t.Fatalf("两字中文宽差 = %.2f，期望空格 advance %.2f", sw2-tw2, spaceAdv)
	}
	// 圆钮 "A"：padding 0、minWidth=控件高。
	ca := &Button{Text: "A", Size: ui.SizeMedium, Shape: ShapeCircle}
	cn := r.mount(ca)
	b := cn.BoundsInRoot()
	if b.W() != 32 || b.H() != 32 {
		t.Fatalf("circle A = %.1fx%.1f，期望 32×32", b.W(), b.H())
	}
	// icon-only 宽=控件高。
	io := &Button{Size: ui.SizeMedium, Icon: NewIcon("plus")}
	ib := r.mount(io).BoundsInRoot()
	if ib.W() != 32 || ib.H() != 32 {
		t.Fatalf("icon-only = %.1fx%.1f，期望 32×32", ib.W(), ib.H())
	}
	// 圆角按档：small 4 / medium 6 / large 8（antd borderRadiusLG）。
	if got := (&Button{Text: "L", Size: ui.SizeLarge}).Build(r.ctx).Box().Radius; got != 8 {
		t.Fatalf("large 圆角 = %v，期望 8", got)
	}
	if got := (&Button{Text: "S", Size: ui.SizeSmall}).Build(r.ctx).Box().Radius; got != 4 {
		t.Fatalf("small 圆角 = %v，期望 4", got)
	}
	// round：视觉半高（radius=控件高，等于 h/2 的胶囊）。
	rb := (&Button{Text: "R", Size: ui.SizeMedium, Shape: ShapeRound}).Build(r.ctx).Box().Radius
	if rb != 16 {
		t.Fatalf("round 圆角 = %v，期望 16（h/2 胶囊）", rb)
	}
	// Block：宽 = 父级内容宽（CSS width:100%；纵向容器同样生效——此前的
	// flex 权重在纵向容器里分配高度，按钮会塌成 0 宽 0 高）；且内容行必须
	// 在**最终宽度**里居中（antd justify-content:center，此前手算偏移贴左）。
	col := scene.Flex(scene.Vertical, 10)
	row := scene.Flex(scene.Horizontal, 0)
	row.Add((&Button{Text: "Small", Size: ui.SizeSmall}).Build(r.ctx))
	col.Add(row)
	blkBtn := NewButton("Block 占满")
	blkBtn.Block = true
	blk := blkBtn.Build(r.ctx)
	col.Add(blk)
	colSize := col.Layout(scene.Unbounded())
	if blk.Size().W != colSize.W || blk.Size().W <= 0 {
		t.Fatalf("Block 宽 = %v，期望父内容宽 %v", blk.Size().W, colSize.W)
	}
	if blk.Size().H != 32 {
		t.Fatalf("Block 高 = %v，期望 32", blk.Size().H)
	}
	if lc, ok := btnLabelCenter(blk); !ok {
		t.Fatal("Block 缺少文本节点")
	} else {
		bc := blk.BoundsInRoot().Center()
		if d := lc.X - bc.X; d < -0.5 || d > 0.5 {
			t.Fatalf("Block 文本中心 x=%.2f，按钮中心 x=%.2f（应居中）", lc.X, bc.X)
		}
		if d := lc.Y - bc.Y; d < -1 || d > 1 {
			t.Fatalf("Block 文本中心 y=%.2f，按钮中心 y=%.2f（应垂直居中）", lc.Y, bc.Y)
		}
	}
	// 固定宽按钮：文本同样几何居中。
	fixed := r.mount(NewButton("Center"))
	if lc, ok := btnLabelCenter(fixed); !ok {
		t.Fatal("固定宽按钮缺少文本节点")
	} else if fc := fixed.BoundsInRoot().Center(); lc.X-fc.X < -0.5 || lc.X-fc.X > 0.5 {
		t.Fatalf("固定宽按钮文本中心 x=%.2f，按钮中心 x=%.2f", lc.X, fc.X)
	}
}

// TestButtonDangerStates danger 交互态照官方 5.29.3（禁用优先；outlined
// hover 边框 colorErrorBorderHover；text hover/active 底色与 active 前景 quirk）。
func TestButtonDangerStates(t *testing.T) {
	th := theme.Default()
	r := btnTestRig(t)
	boxOf := func(n *scene.Node) *scene.BoxSpec { return n.Box() }
	fillOf := func(n *scene.Node) geom.Color { return boxOf(n).Fill.Color }
	labelColor := func(n *scene.Node) geom.Color {
		var col geom.Color
		n.Walk(func(c *scene.Node) bool {
			if col.A != 0 {
				return false
			}
			if c.Kind() == scene.KindText && c.HitSpec().Label == "button-label" {
				col = c.Text().Color
				return false
			}
			return true
		})
		return col
	}

	// 禁用优先于 danger：实心/描边/虚线禁用灰；text 仅前景（无底无框）。
	for _, typ := range []ButtonType{TypePrimary, TypeDefault, TypeDashed, TypeText} {
		b := &Button{Text: "D", Size: ui.SizeMedium, Type: typ, Danger: true, Disabled: true}
		n := b.Build(r.ctx)
		if labelColor(n) != th.Color.BorderStrong {
			t.Fatalf("type=%v danger+disabled 文字 = %v，期望 %v", typ, labelColor(n), th.Color.BorderStrong)
		}
		if typ == TypeText {
			if fillOf(n).A != 0 {
				t.Fatalf("text danger+disabled 不应有底色，实际 %v", fillOf(n))
			}
			if boxOf(n).Border.StrokeWidth != 0 {
				t.Fatalf("text danger+disabled 不应有边框，实际 %v", boxOf(n).Border.StrokeWidth)
			}
			continue
		}
		if fillOf(n) != th.Color.SurfaceDisabled {
			t.Fatalf("type=%v danger+disabled 底 = %v，期望禁用灰 %v", typ, fillOf(n), th.Color.SurfaceDisabled)
		}
		if boxOf(n).Border.StrokeWidth != 1 || boxOf(n).Border.Color != th.Color.Border {
			t.Fatalf("type=%v danger+disabled 边框 = %v/%v，期望灰 1px", typ, boxOf(n).Border.StrokeWidth, boxOf(n).Border.Color)
		}
	}

	// outlined：hover 底白、边框 colorErrorBorderHover、前景 colorErrorHover。
	od := &Button{Text: "D", Size: ui.SizeMedium, Danger: true}
	od.hover = true
	n := od.Build(r.ctx)
	if fillOf(n) != th.Color.Surface {
		t.Fatalf("danger outlined hover 底 = %v，期望白 %v", fillOf(n), th.Color.Surface)
	}
	if boxOf(n).Border.Color != th.Color.DangerBorderHover {
		t.Fatalf("danger outlined hover 边框 = %v，期望 %v", boxOf(n).Border.Color, th.Color.DangerBorderHover)
	}
	if labelColor(n) != th.Color.DangerHover {
		t.Fatalf("danger outlined hover 文字 = %v，期望 %v", labelColor(n), th.Color.DangerHover)
	}
	od.hover = false
	od.pressed = true
	n = od.Build(r.ctx)
	if boxOf(n).Border.Color != th.Color.DangerActive || labelColor(n) != th.Color.DangerActive {
		t.Fatalf("danger outlined active 边框/文字 = %v/%v，期望 %v", boxOf(n).Border.Color, labelColor(n), th.Color.DangerActive)
	}

	// text：hover 底 colorErrorBg；active 底 colorErrorBgActive 且前景保持
	// colorErrorHover（官方 quirk）。
	dt := &Button{Text: "D", Size: ui.SizeMedium, Type: TypeText, Danger: true}
	dt.hover = true
	n = dt.Build(r.ctx)
	if fillOf(n) != th.Color.DangerBg || labelColor(n) != th.Color.DangerHover {
		t.Fatalf("danger text hover 底/文字 = %v/%v，期望 %v/%v", fillOf(n), labelColor(n), th.Color.DangerBg, th.Color.DangerHover)
	}
	dt.hover, dt.pressed = false, true
	n = dt.Build(r.ctx)
	if fillOf(n) != th.Color.DangerBgActive {
		t.Fatalf("danger text active 底 = %v，期望 %v", fillOf(n), th.Color.DangerBgActive)
	}
	if labelColor(n) != th.Color.DangerHover {
		t.Fatalf("danger text active 文字 = %v，期望保持 hover 色 %v（官方 quirk）", labelColor(n), th.Color.DangerHover)
	}

	// link：hover/active 仅前景变化，无底色。
	dl := &Button{Text: "D", Size: ui.SizeMedium, Type: TypeLink, Danger: true}
	dl.hover = true
	n = dl.Build(r.ctx)
	if labelColor(n) != th.Color.DangerHover || fillOf(n).A != 0 {
		t.Fatalf("danger link hover 文字/底 = %v/%v，期望仅前景", labelColor(n), fillOf(n))
	}
	dl.hover, dl.pressed = false, true
	n = dl.Build(r.ctx)
	if labelColor(n) != th.Color.DangerActive {
		t.Fatalf("danger link active 文字 = %v，期望 %v", labelColor(n), th.Color.DangerActive)
	}
}

// TestButtonShadow 三类 2px 实心底边投影（官方 DOM 实测），text/link/ghost/
// disabled 无投影。
func TestButtonShadow(t *testing.T) {
	th := theme.Default()
	r := btnTestRig(t)
	shadowOf := func(b *Button) *scene.ShadowSpec { return b.Build(r.ctx).Box().Shadow }

	d := shadowOf(NewButton("D"))
	if d == nil || d.Dy != 2 || d.Blur != 0 || d.Spread != 0 || d.Color != th.Color.ControlTmpOutline {
		t.Fatalf("default 投影 = %+v，期望 dy2/0blur ControlTmpOutline", d)
	}
	p := shadowOf(&Button{Text: "P", Size: ui.SizeMedium, Type: TypePrimary})
	if p == nil || p.Color != th.Color.ControlOutline {
		t.Fatalf("primary 投影 = %+v，期望 ControlOutline", p)
	}
	dg := shadowOf(&Button{Text: "G", Size: ui.SizeMedium, Danger: true})
	if dg == nil || dg.Color != th.Color.ErrorOutline {
		t.Fatalf("danger 投影 = %+v，期望 ErrorOutline", dg)
	}
	for _, b := range []*Button{
		{Text: "T", Size: ui.SizeMedium, Type: TypeText},
		{Text: "L", Size: ui.SizeMedium, Type: TypeLink},
		{Text: "G", Size: ui.SizeMedium, Type: TypePrimary, Ghost: true},
		{Text: "X", Size: ui.SizeMedium, Type: TypePrimary, Disabled: true},
	} {
		if sh := shadowOf(b); sh != nil {
			t.Fatalf("type=%v ghost=%v disabled=%v 不应有投影，实际 %+v", b.Type, b.Ghost, b.Disabled, sh)
		}
	}
}

// TestButtonLoadingDelay antd loading.delay：延迟窗内不显示指示且可点击；
// 到点后显示并抑制点击。
func TestButtonLoadingDelay(t *testing.T) {
	r := btnTestRig(t)
	clicks := 0
	b := NewButton("延迟点击")
	b.Loading = true
	b.LoadingDelay = 30 * time.Millisecond
	b.OnClick = func() { clicks++ }
	n := r.mount(b)
	if b.loadingNow() {
		t.Fatal("延迟窗内不应显示旋转指示")
	}
	contentRow := func(node *scene.Node) *scene.Node {
		for _, ch := range node.Children() {
			if ch.Kind() == scene.KindFlex {
				return ch
			}
		}
		t.Fatalf("按钮缺少内容行（children=%d）", len(node.Children()))
		return nil
	}
	if got := len(contentRow(n).Children()); got != 1 {
		t.Fatalf("延迟窗内容行子节点 = %d，期望仅文本 1", got)
	}
	// 延迟窗内点击有效（官方 innerLoading 语义）。
	r.click(20, 16)
	if clicks != 1 {
		t.Fatalf("延迟窗内点击次数 = %d，期望 1", clicks)
	}
	time.Sleep(40 * time.Millisecond)
	if !b.loadingNow() {
		t.Fatal("到点后应显示旋转指示")
	}
	n2 := r.mount(b)
	if got := len(contentRow(n2).Children()); got != 2 {
		t.Fatalf("到点内容行子节点 = %d，期望 文本+指示 2", got)
	}
	r.click(20, 16)
	if clicks != 1 {
		t.Fatalf("加载中应抑制点击，实际次数 = %d", clicks)
	}
	// 关闭 loading 复位延迟窗。
	b.Loading = false
	if b.loadingNow() {
		t.Fatal("Loading=false 后不应处于加载态")
	}
	_ = b.Build(r.ctx)
	if !b.loadAt.IsZero() {
		t.Fatal("Loading=false 后延迟起点应复位")
	}
}

// TestButtonLoadingIcon 自定义 loading 图标（官方 loading={{icon}}）与
// currentColor：图标颜色恒取当帧前景。
func TestButtonLoadingIcon(t *testing.T) {
	r := btnTestRig(t)
	fg := geom.RGBA(1, 2, 3)
	b := NewButton("同步")
	b.Loading = true
	b.LoadingIcon = &Icon{Name: "redo", Spin: true}
	ic := b.iconFor(r.ctx, true, fg)
	if ic.Name != "redo" || !ic.Spin || ic.Color != fg {
		t.Fatalf("自定义 loading 图标 = %+v，期望 redo/spin/前景色", ic)
	}
	if ic.Size != ui.MetricsFor(theme.Default(), ui.SizeMedium).Font {
		t.Fatalf("自定义图标尺寸 = %v，期望 1em", ic.Size)
	}
	// 默认指示。
	def := (&Button{Text: "x", Size: ui.SizeMedium, Loading: true}).iconFor(r.ctx, true, fg)
	if def.Name != "loading" || !def.Spin || def.Color != fg {
		t.Fatalf("默认 loading 指示 = %+v", def)
	}
	// 普通图标颜色随前景（danger hover 等场景）。
	ib := &Button{Text: "x", Size: ui.SizeMedium, Icon: NewIcon("search")}
	if got := ib.iconFor(r.ctx, false, fg); got.Name != "search" || got.Color != fg {
		t.Fatalf("普通图标 = %+v，期望 search/前景色", got)
	}
}

// TestButtonGhostColors ghost 配色：默认白、主色、danger；禁用专色；
// loading 仅降透明度不换鬼影色。
func TestButtonGhostColors(t *testing.T) {
	th := theme.Default()
	r := btnTestRig(t)
	fgOf := func(b *Button) geom.Color {
		var col geom.Color
		b.Build(r.ctx).Walk(func(c *scene.Node) bool {
			if col.A != 0 {
				return false
			}
			if c.Kind() == scene.KindText && c.HitSpec().Label == "button-label" {
				col = c.Text().Color
				return false
			}
			return true
		})
		return col
	}
	if got := fgOf(&Button{Text: "G", Size: ui.SizeMedium, Ghost: true}); got != th.Color.Surface {
		t.Fatalf("default ghost 前景 = %v，期望白 %v", got, th.Color.Surface)
	}
	if got := fgOf(&Button{Text: "G", Size: ui.SizeMedium, Type: TypePrimary, Ghost: true}); got != th.Color.Primary {
		t.Fatalf("primary ghost 前景 = %v，期望主色", got)
	}
	gb := &Button{Text: "G", Size: ui.SizeMedium, Type: TypePrimary, Ghost: true}
	gb.hover = true
	if got := fgOf(gb); got != th.Color.PrimaryHover {
		t.Fatalf("primary ghost hover 前景 = %v，期望 %v", got, th.Color.PrimaryHover)
	}
	// loading 不改变 ghost 配色（仅 opacity）。
	gl := &Button{Text: "G", Size: ui.SizeMedium, Type: TypePrimary, Ghost: true, Loading: true}
	if got := fgOf(gl); got != th.Color.Primary {
		t.Fatalf("loading ghost 前景 = %v，期望主色（loading 不套禁用色）", got)
	}
}

// TestButtonHitStates 命中语义：disabled/loading 点击抑制、光标映射
// （loading=默认箭头；disabled=NotAllowed 由输入层覆盖）。
func TestButtonHitStates(t *testing.T) {
	r := btnTestRig(t)
	normal := NewButton("N")
	if h := normal.Build(r.ctx).HitSpec(); h.Cursor != scene.CursorPointer || h.Disabled {
		t.Fatalf("常态命中 = %+v", h)
	}
	loading := &Button{Text: "L", Size: ui.SizeMedium, Loading: true}
	if h := loading.Build(r.ctx).HitSpec(); h.Cursor != scene.CursorArrow || h.Disabled {
		t.Fatalf("loading 命中 = %+v，期望显式箭头（CursorArrow）且非 disabled 标记", h)
	}
	disabled := &Button{Text: "D", Size: ui.SizeMedium, Disabled: true}
	if h := disabled.Build(r.ctx).HitSpec(); !h.Disabled {
		t.Fatal("disabled 命中应标记 Disabled")
	}
	// 文本里有空格渲染（两字中文）必须保持单文本节点。
	if got := strings.Count(btnTextSrc(NewButton("确定").Build(r.ctx)), " "); got != 1 {
		t.Fatalf("两字中文空格数 = %d，期望 1", got)
	}
}
