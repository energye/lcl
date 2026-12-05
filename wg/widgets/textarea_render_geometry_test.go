package widgets

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
)

// T6 自绘视觉/几何/DPI/主题矩阵：chrome（底/边框/圆角/内边距/焦点/悬停/禁用）、
// 插入符几何、选区逐行映射与半透明、命中（根/局部、滚动/hOff）、坐标不变量、
// 裁剪与滚动条占位、主题（浅/深）与 DPI（1/1.25/1.5/2 变换）矩阵。
// 不新建截图基建；像素 blit 由根包测试覆盖（容差 ≤2/255）。

func mountTATheme(t *testing.T, value string, th *theme.Data) (*controlRig, *TextArea) {
	t.Helper()
	r := newControlRig()
	r.ctx.Theme = th
	ta := NewTextArea("")
	ta.Value = value
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	return r, ta
}

func taBorderColor(ta *TextArea) geom.Color {
	if ta.bg == nil || ta.bg.Box() == nil {
		return geom.Color{}
	}
	return ta.bg.Box().Border.Color
}

// TestTextAreaGeometryChrome 背景/边框/圆角/内边距/裁剪；焦点/悬停/禁用
// token（GAP-FOCUS-STATE：与 Input 同款 hover 主色亮 / focus 主色 + 2px 光晕）；
// 文本不压滚动条。
func TestTextAreaGeometryChrome(t *testing.T) {
	th := theme.Default()
	r, ta := mountTATheme(t, "ab\ncd", th)
	// 底色/边框/圆角/尺寸。
	bg := ta.bg.Box()
	if bg == nil || bg.Fill.Color != th.Color.Surface || bg.Border.Color != th.Color.Border ||
		bg.Border.StrokeWidth != 1 || bg.Radius != 4 {
		t.Fatalf("chrome 初始: fill=%v border=%v w=%v r=%v",
			bg.Fill.Color, bg.Border.Color, bg.Border.StrokeWidth, bg.Radius)
	}
	if sz := ta.bg.Size(); sz.W != 360 || sz.H != 160 {
		t.Fatalf("背景尺寸 %v，期望 360x160", sz)
	}
	// 内边距：视口位于 (padX,padY) 且带裁剪。
	vb := ta.view.BoundsInRoot()
	if !taNear(vb.Min.X, ta.padX) || !taNear(vb.Min.Y, ta.padY) ||
		!taNear(vb.W(), ta.innerW) || !taNear(vb.H(), ta.innerH) {
		t.Fatalf("视口矩形 %v（pad=%v,%v inner=%vx%v）", vb, ta.padX, ta.padY, ta.innerW, ta.innerH)
	}
	if ta.view.Clip() == nil {
		t.Fatal("视口缺少裁剪")
	}
	// 文本不压滚动条：纵向条在视口右侧、横向条在下方。
	_, ta2 := mountTA(t, manyLines(30))
	if !ta2.sb.Visible() {
		t.Fatal("多行内容应有纵向条")
	}
	if sb := ta2.sb.BoundsInRoot(); sb.Min.X < ta2.view.BoundsInRoot().Max.X {
		t.Fatalf("纵向条压到视口: sb=%v view=%v", sb, ta2.view.BoundsInRoot())
	}
	if hb := ta2.hb; hb != nil && hb.Visible() && hb.BoundsInRoot().Max.Y < ta2.view.BoundsInRoot().Min.Y {
		t.Fatal("横向条位置异常")
	}

	// 悬停：主色亮边框；离开还原（antd：悬停优先于失焦态）。
	p := geom.Pt(20, 20)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer, Pos: p, PosRoot: p})
	if got := taBorderColor(ta); got != th.Color.PrimaryHover {
		t.Fatalf("悬停边框应为 PrimaryHover: %v", got)
	}
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Pos: p, PosRoot: p})
	if got := taBorderColor(ta); got != th.Color.Border {
		t.Fatalf("离开后边框应还原: %v", got)
	}
	// 焦点：主色边框 + 2px 主色光晕（antd Input 同款）；失焦但指针悬停时
	// 回到 PrimaryHover，移出后完全还原。
	r.click(ta.padX+2, taLineY(ta, 0))
	if got := taBorderColor(ta); got != th.Color.Primary {
		t.Fatalf("聚焦边框应为主色: %v", got)
	}
	if sh := ta.bg.Box().Shadow; sh == nil || sh.Spread != 2 || sh.Color != geom.RGBAa(22, 119, 255, 26) {
		t.Fatalf("聚焦光晕: %+v", ta.bg.Box().Shadow)
	}
	r.fm.Blur()
	if got := taBorderColor(ta); got != th.Color.PrimaryHover {
		t.Fatalf("失焦但仍悬停应为 PrimaryHover: %v", got)
	}
	if ta.bg.Box().Shadow != nil {
		t.Fatal("失焦后光晕未清除")
	}
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer, Pos: p, PosRoot: p})
	if got := taBorderColor(ta); got != th.Color.Border {
		t.Fatalf("移出后边框应还原: %v", got)
	}

	// 禁用：禁用底、无光晕。
	rd := newControlRig()
	td := NewTextArea("")
	td.Value = "fixed"
	td.Disabled = true
	td.Width, td.Height = 360, 160
	rd.mount(td)
	if td.bg.Box().Fill.Color != th.Color.SurfaceDisabled || td.bg.Box().Shadow != nil {
		t.Fatalf("禁用 chrome: fill=%v shadow=%v", td.bg.Box().Fill.Color, td.bg.Box().Shadow)
	}
}

// TestTextAreaCaretGeometry 插入符：每列位置、行首/行尾/空行/末尾、宽高、
// 失焦/禁用隐藏、水平滚动后位置正确。
func TestTextAreaCaretGeometry(t *testing.T) {
	r, ta := mountTA(t, "abcdef\n\nxy")
	e := ta.Editor()
	r.click(ta.padX+2, taLineY(ta, 0))
	lineH := ta.lineH
	if sz := ta.caret.Size(); sz.W != 2 || !taNear(sz.H, lineH*0.9) {
		t.Fatalf("插入符尺寸 %v，期望 2x%v", sz, lineH*0.9)
	}
	if !ta.caret.Visible() {
		t.Fatal("聚焦后插入符应可见")
	}
	vmin := ta.view.BoundsInRoot().Min
	_, cum := ta.hLine(0)
	for col := int32(0); col <= 6; col++ {
		taCaret(ta, col)
		b := ta.caret.BoundsInRoot()
		if !taNear(b.Min.X, vmin.X+cum[col]) || !taNear(b.Min.Y, vmin.Y) {
			t.Fatalf("列 %d 插入符 %v，期望 (%v,%v)", col, b.Min, vmin.X+cum[col], vmin.Y)
		}
	}
	// 空行：行首、Y 下一行。
	taCaret(ta, e.LineStart(1))
	if b := ta.caret.BoundsInRoot(); !taNear(b.Min.X, vmin.X) || !taNear(b.Min.Y, vmin.Y+lineH) {
		t.Fatalf("空行插入符 %v", b.Min)
	}
	// 行尾（末行文末）。
	taCaret(ta, e.Len())
	if b := ta.caret.BoundsInRoot(); !taNear(b.Min.X, vmin.X+textWidth("xy", 2, ta.font)) {
		t.Fatalf("文末插入符 X=%v", b.Min.X)
	}
	// 失焦隐藏。
	r.fm.Blur()
	if ta.caret.Visible() {
		t.Fatal("失焦后插入符应隐藏")
	}
	// 禁用隐藏。
	rd := newControlRig()
	td := NewTextArea("")
	td.Value = "abc"
	td.Disabled = true
	td.Width, td.Height = 360, 160
	rd.mount(td)
	rd.click(td.padX+2, taLineY(td, 0))
	if td.caret.Visible() {
		t.Fatal("禁用控件插入符应隐藏")
	}
	// 水平滚动后位置正确：长行 End → 贴右缘内侧。
	r2, ta2 := mountTA(t, longLine())
	rr2 := r2
	rr2.click(ta2.padX+2, taLineY(ta2, 0))
	taKey(r2, input.CodeEnd, input.ModControl)
	if ta2.hOff <= 0 {
		t.Fatalf("End 后应横向滚动: %v", ta2.hOff)
	}
	v2 := ta2.view.BoundsInRoot()
	if b := ta2.caret.BoundsInRoot(); !taNear(b.Min.X, v2.Max.X-3) {
		t.Fatalf("长行行尾插入符 X=%v，期望贴右缘内侧 %v", b.Min.X, v2.Max.X-3)
	}
}

// TestTextAreaSelectionPaintMatrix 选区逐行映射（含空行）、半透明色、
// 高对比（深色主题）与组合分段映射/清除。
func TestTextAreaSelectionPaintMatrix(t *testing.T) {
	th := theme.Default()
	r, ta := mountTATheme(t, "abcdef\n\nghij\nkl", th)
	e := ta.Editor()
	r.click(ta.padX+2, taLineY(ta, 0))
	e.SetSelection(input.RangeOf(2, 11)) // 行0 [2,6)、行1 空、行2 [8,11)、行3 无
	want := []struct{ s, en int32 }{{2, 6}, {0, 0}, {0, 3}, {0, 0}}
	for line, w := range want {
		n := ta.nodes[int32(line)]
		if n == nil || n.Text() == nil {
			t.Fatalf("行 %d 无节点", line)
		}
		if s := n.Text(); s.SelStart != w.s || s.SelEnd != w.en {
			t.Fatalf("行 %d 选区 [%d,%d)，期望 [%d,%d)", line, s.SelStart, s.SelEnd, w.s, w.en)
		}
		if n.Text().SelectionColor != th.Color.Primary.WithAlpha(0x40) {
			t.Fatalf("行 %d 选区色 %v", line, n.Text().SelectionColor)
		}
	}
	// 深色主题：同一选区仍为主色 25% 半透明（高对比可辨）。
	r2, ta2 := mountTATheme(t, "abcdef\n\nghij\nkl", theme.Dark())
	e2 := ta2.Editor()
	r2.click(ta2.padX+2, taLineY(ta2, 0))
	e2.SetSelection(input.RangeOf(2, 11))
	if got := ta2.nodes[0].Text().SelectionColor; got != theme.Dark().Color.Primary.WithAlpha(0x40) {
		t.Fatalf("深色主题选区色 %v", got)
	}
	// 组合分段映射：Input/Converted/Target 三种 Kind 原样映射到行节点。
	e.SetSelection(input.RangeAt(0))
	clauses := []input.CompClause{
		{Range: input.RangeOf(0, 2), Kind: input.CompClauseInput},
		{Range: input.RangeOf(2, 4), Kind: input.CompClauseConverted},
		{Range: input.RangeOf(4, 6), Kind: input.CompClauseTarget},
	}
	e.SetComposingRegionStyled(0, 0, "abcdef", clauses)
	spec := ta.nodes[0].Text()
	if spec.ComposingStart != 0 || spec.ComposingEnd != 6 || len(spec.ComposingClauses) != 3 {
		t.Fatalf("组合区间/分段: [%d,%d) len=%d", spec.ComposingStart, spec.ComposingEnd, len(spec.ComposingClauses))
	}
	wantKinds := []scene.TextClauseKind{scene.TextClauseInput, scene.TextClauseConverted, scene.TextClauseTarget}
	for i, cl := range spec.ComposingClauses {
		if cl.Start != int32(2*i) || cl.End != int32(2*i+2) || cl.Kind != wantKinds[i] {
			t.Fatalf("分段 %d: %+v", i, cl)
		}
	}
	e.CommitComposingWith("abcdef")
	if spec := ta.nodes[0].Text(); spec.ComposingEnd != 0 || len(spec.ComposingClauses) != 0 {
		t.Fatalf("提交后分段未清除: %+v", spec)
	}
}

// TestTextAreaHitGeometry 命中：控件偏移后的根坐标映射、字符中点、行尾右侧、
// 空行、内边距、外部；滚动/hOff 换算；caret/selection/IME/hit 四点一致。
func TestTextAreaHitGeometry(t *testing.T) {
	r, ta := mountTA(t, "abcdef\n\nghij\nkl")
	e := ta.Editor()
	// 控件偏移到 (40,30)：根坐标 = 偏移 + 局部。
	ta.rootNode.SetStackPosition(geom.Pt(40, 30))
	r.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))
	b := ta.rootNode.BoundsInRoot()
	if !taNear(b.Min.X, 40) || !taNear(b.Min.Y, 30) {
		t.Fatalf("控件偏移 %v", b.Min)
	}
	_, cum := ta.hLine(0)
	hit := func(lx, ly float32) (int32, bool) {
		return e.HitTestACP(geom.Pt(b.Min.X+lx, b.Min.Y+ly))
	}
	// 字符中点 → 该列。
	mid := (cum[3] + cum[4]) / 2
	if off, ok := hit(ta.padX+mid, ta.padY+taLineY(ta, 0)-ta.padY); !ok || off != 3 {
		t.Fatalf("字符中点命中 %d %v，期望 3", off, ok)
	}
	// 行尾右侧 → 行尾。
	if off, ok := hit(ta.padX+330, taLineY(ta, 0)); !ok || off != e.LineEnd(0) {
		t.Fatalf("行尾右侧命中 %d %v", off, ok)
	}
	// 空行 → 行首。
	if off, ok := hit(ta.padX+8, taLineY(ta, 1)); !ok || off != e.LineStart(1) {
		t.Fatalf("空行命中 %d %v", off, ok)
	}
	// 内边距在文本视口外：ACP 命中为 false（点击仍可靠 offsetAt 钳到文首）。
	if _, ok := hit(1, 1); ok {
		t.Fatal("内边距不应产生 ACP 命中")
	}
	if _, ok := hit(-20, 10); ok {
		t.Fatal("控件外不应命中")
	}
	// 纵向滚动后：屏幕第 0 行 = 文档新顶部行。
	r2, ta2 := mountTA(t, manyLines(80))
	e2 := ta2.Editor()
	taWheel(r2, 0, 60, 0) // 3 行
	b2 := ta2.rootNode.BoundsInRoot()
	off, ok := e2.HitTestACP(geom.Pt(b2.Min.X+ta2.padX+2, b2.Min.Y+taLineY(ta2, 0)))
	if !ok || e2.LineOf(off) != ta2.TopLine() {
		t.Fatalf("滚动后命中行 %d，期望 top=%d", e2.LineOf(off), ta2.TopLine())
	}
	// hOff：长行滚到行尾后，左缘命中列 > 0。
	r3, ta3 := mountTA(t, longLine())
	e3 := ta3.Editor()
	focusTA(r3, ta3)
	taKey(r3, input.CodeEnd, input.ModControl)
	b3 := ta3.rootNode.BoundsInRoot()
	off3, ok := e3.HitTestACP(geom.Pt(b3.Min.X+ta3.padX+1, b3.Min.Y+taLineY(ta3, 0)))
	if !ok || off3-e3.LineStart(0) <= 0 {
		t.Fatalf("hOff 后左缘命中列 %d", off3-e3.LineStart(0))
	}

	// 四点一致：caret 节点 / 选区映射 / IME 锚点 / 命中点（插入符在选区 End 端）。
	r4, ta4, rep := mountTAIME(t, "abcdef")
	e4 := ta4.Editor()
	r4.click(ta4.padX+2, taLineY(ta4, 0))
	e4.SetSelection(input.RangeOf(2, 3))
	car := ta4.caret.BoundsInRoot()
	_, cum4 := ta4.hLine(0)
	if !taNear(car.Min.X, ta4.view.BoundsInRoot().Min.X+cum4[3]) {
		t.Fatalf("caret X=%v want %v", car.Min.X, cum4[3])
	}
	if spec := ta4.nodes[0].Text(); spec.SelStart != 2 || spec.SelEnd != 3 {
		t.Fatalf("选区映射 [%d,%d)", spec.SelStart, spec.SelEnd)
	}
	if !taNear(rep.rect.Min.X, ta4.padX+cum4[3]) {
		t.Fatalf("IME 锚点 X=%v want %v", rep.rect.Min.X, ta4.padX+cum4[3])
	}
	if off, ok := e4.HitTestACP(geom.Pt(rep.rect.Min.X+1, rep.rect.Min.Y+rep.rect.H()/2)); !ok || off != 3 {
		t.Fatalf("锚点处命中 %d %v，期望 3", off, ok)
	}
}

// TestTextAreaThemeMatrix 浅/深两主题的 token 应用与切换重建；字体回退
// （CJK/emoji 有非零 advance，不产生零宽字形）。
func TestTextAreaThemeMatrix(t *testing.T) {
	type themeCase struct {
		name string
		th   *theme.Data
	}
	cases := []themeCase{{"light", theme.Default()}, {"dark", theme.Dark()}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newControlRig()
			r.ctx.Theme = c.th
			ta := NewTextArea("请输入")
			ta.Value = ""
			ta.Width, ta.Height = 360, 160
			r.mount(ta)
			if got := ta.bg.Box().Fill.Color; got != c.th.Color.Surface {
				t.Fatalf("底色 %v want %v", got, c.th.Color.Surface)
			}
			if got := taBorderColor(ta); got != c.th.Color.Border {
				t.Fatalf("边框 %v want %v", got, c.th.Color.Border)
			}
			if spec := ta.nodes[0].Text(); spec == nil || spec.Color != c.th.Color.TextPlaceholder {
				t.Fatalf("占位色 %v want %v", spec.Color, c.th.Color.TextPlaceholder)
			}
			r.click(ta.padX+2, taLineY(ta, 0))
			if ta.caret == nil || ta.caret.Box() == nil || ta.caret.Box().Fill.Color != c.th.Color.Text {
				t.Fatal("插入符颜色未取主题 Text")
			}
		})
	}
	// 主题切换：浅→深重建后 token 更新、文本保留。
	light, dark := theme.Default(), theme.Dark()
	r, ta := mountTATheme(t, "keep me", light)
	ta.Editor().SetSelection(input.RangeOf(0, 4))
	if ta.bg.Box().Fill.Color != light.Color.Surface {
		t.Fatal("初始主题不是浅色")
	}
	r.ctx.Theme = dark
	ta.Build(r.ctx)
	if ta.bg.Box().Fill.Color != dark.Color.Surface || taBorderColor(ta) != dark.Color.Border {
		t.Fatalf("切换深色后 chrome 未更新: fill=%v border=%v",
			ta.bg.Box().Fill.Color, taBorderColor(ta))
	}
	if got := ta.nodes[0].Text().Color; got != dark.Color.Text {
		t.Fatalf("切换后文字色 %v want %v", got, dark.Color.Text)
	}
	if ta.Editor().Value().Text != "keep me" || ta.Editor().Selection() != input.RangeOf(0, 4) {
		t.Fatalf("主题切换丢失文本/选区: %q %v", ta.Editor().Value().Text, ta.Editor().Selection())
	}
	// 字体回退：CJK/emoji 均有非零 advance（缺字不得变成零宽）。
	f := text.DefaultFont(14)
	for _, s := range []string{"中", "😀", "é"} {
		adv := text.RunAdvances([]rune(s), f)
		if len(adv) != 1 || adv[0] <= 0 {
			t.Fatalf("%q advance=%v（字体回退/缺字异常）", s, adv)
		}
	}
}

// TestTextAreaDPIMatrix DPI 变换矩阵：1/1.25/1.5/2 × 浅/深主题下，
// 根坐标（缩放后的像素）命中映射到相同 DIP 插入符，插入符 DIP 尺寸不变、
// chrome token 随主题。TextArea 全部以 DIP 工作，DPI 由宿主缩放兑现。
func TestTextAreaDPIMatrix(t *testing.T) {
	scales := []float32{1, 1.25, 1.5, 2}
	themes := []*theme.Data{theme.Default(), theme.Dark()}
	for _, scale := range scales {
		for _, th := range themes {
			// 独立 rig：外层 Stack 以 scale 变换模拟宿主 DPI 放大。
			r := newControlRig()
			r.ctx.Theme = th
			ta := NewTextArea("")
			ta.Value = "abcdef\nghij"
			ta.Width, ta.Height = 360, 160
			outer := scene.Stack().SetSize2(360, 160)
			outer.SetTransform(geom.ScaleUniform(scale))
			r.root.Add(outer)
			outer.Add(ta.Build(r.ctx))
			r.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))

			_, cum := ta.hLine(0)
			dipX := ta.padX + cum[3] + 1 // 第 3 列附近（DIP 局部坐标）
			dipY := ta.padY + ta.lineH*0.5
			// 场景变换默认绕节点中心缩放：宿主像素坐标按同一支点换算。
			pivot := geom.Pt(ta.Width/2, ta.Height/2)
			p := geom.Pt(pivot.X+scale*(dipX-pivot.X), pivot.Y+scale*(dipY-pivot.Y))
			r.disp.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
				Buttons: input.ButtonLeft, Pos: p, PosRoot: p})
			r.disp.Pointer(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p})
			e := ta.Editor()
			if got := e.FocusPosition(); got != 3 {
				t.Fatalf("scale=%v theme=%s 命中列 %d，期望 3（pivot=%v p=%v）", scale, th.Name, got, pivot, p)
			}
			// 插入符 DIP 尺寸不变；根空间（像素）尺寸按 scale 放大。
			sz := ta.caret.Size()
			if sz.W != 2 || !taNear(sz.H, ta.lineH*0.9) {
				t.Fatalf("scale=%v 插入符 DIP 尺寸 %v", scale, sz)
			}
			rb := ta.caret.BoundsInRoot()
			if !taNear(rb.W(), 2*scale) || !taNear(rb.H(), ta.lineH*0.9*scale) {
				t.Fatalf("scale=%v 插入符像素尺寸 %v x %v", scale, rb.W(), rb.H())
			}
			// chrome token 随主题（且不随 DPI 变）。
			if ta.bg.Box().Fill.Color != th.Color.Surface || taBorderColor(ta) != th.Color.Primary {
				t.Fatalf("scale=%v theme=%s chrome fill=%v border=%v",
					scale, th.Name, ta.bg.Box().Fill.Color, taBorderColor(ta))
			}
			_ = r
		}
	}
}
