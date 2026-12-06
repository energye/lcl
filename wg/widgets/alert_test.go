package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func alertBool(v bool) *bool { return &v }

// alertLayout 在独立根里构建并布局一个 Alert（测试用）。
func alertLayout(t *testing.T, a *Alert, ctx *ui.BuildContext, w, h float32) (*scene.Node, *scene.Node) {
	t.Helper()
	if ctx == nil {
		ctx = &ui.BuildContext{Theme: theme.Default()}
	}
	n := a.Build(ctx)
	root := scene.Stack().SetSize2(w, h)
	root.Add(n)
	root.Layout(scene.TightConstraints(geom.Size{W: w, H: h}))
	return n, root
}

// alertBox 返回根节点的盒描述（缺省失败）。
func alertBox(t *testing.T, n *scene.Node) *scene.BoxSpec {
	t.Helper()
	b := n.Box()
	if b == nil {
		t.Fatal("Alert 根缺少盒描述")
	}
	return b
}

// TestAlertDefaultsBannerType 零值 type=未指定：默认 info；banner 默认
// warning，且 banner 未指定 showIcon 时默认显示图标。
func TestAlertDefaultsBannerType(t *testing.T) {
	th := theme.Default()

	a := &Alert{Message: "提示", Width: 300}
	n, _ := alertLayout(t, a, nil, 400, 300)
	if got := alertBox(t, n).Fill.Color; got != th.Color.InfoBg {
		t.Fatalf("默认 type 底色 = %v，应 InfoBg", got)
	}
	if findLabelIn(n, "alert-icon") != nil {
		t.Fatal("默认 showIcon 未指定且非 banner，不应显示图标")
	}

	b := &Alert{Message: "公告", Banner: true, Width: 300}
	nb, _ := alertLayout(t, b, nil, 400, 300)
	bb := alertBox(t, nb)
	if bb.Fill.Color != th.Color.WarningBg {
		t.Fatalf("banner 默认 type 底色 = %v，应 WarningBg", bb.Fill.Color)
	}
	if bb.Border.StrokeWidth != 0 {
		t.Fatalf("banner 不应有边框，width=%v", bb.Border.StrokeWidth)
	}
	if bb.Radius != 0 {
		t.Fatalf("banner 不应有圆角，radius=%v", bb.Radius)
	}
	if findLabelIn(nb, "alert-icon") == nil {
		t.Fatal("banner 未指定 showIcon 时应默认显示图标")
	}

	// 显式 showIcon=false 关闭 banner 默认图标。
	off := &Alert{Message: "公告", Banner: true, ShowIcon: alertBool(false), Width: 300}
	no, _ := alertLayout(t, off, nil, 400, 300)
	if findLabelIn(no, "alert-icon") != nil {
		t.Fatal("banner + showIcon=false 不应显示图标")
	}

	// banner + 显式 type 以显式值为准。
	be := &Alert{Message: "错误公告", Banner: true, Type: AlertError, Width: 300}
	ne, _ := alertLayout(t, be, nil, 400, 300)
	if got := alertBox(t, ne).Fill.Color; got != th.Color.DangerBg {
		t.Fatalf("banner + type=error 底色 = %v，应 DangerBg", got)
	}
}

// TestAlertPaletteTokens 四类型 × 亮暗主题的底色/边框/图标色 token 接线。
func TestAlertPaletteTokens(t *testing.T) {
	light, dark := theme.Light(), theme.Dark()
	type want struct {
		typ  AlertType
		icon string
		bg   func(*theme.Data) geom.Color
		bd   func(*theme.Data) geom.Color
		fg   func(*theme.Data) geom.Color
	}
	cases := []want{
		{AlertInfo, "info-circle",
			func(th *theme.Data) geom.Color { return th.Color.InfoBg },
			func(th *theme.Data) geom.Color { return th.Color.InfoBorder },
			func(th *theme.Data) geom.Color { return th.Color.Info }},
		{AlertSuccess, "check-circle",
			func(th *theme.Data) geom.Color { return th.Color.SuccessBg },
			func(th *theme.Data) geom.Color { return th.Color.SuccessBorder },
			func(th *theme.Data) geom.Color { return th.Color.Success }},
		{AlertWarning, "warning-circle",
			func(th *theme.Data) geom.Color { return th.Color.WarningBg },
			func(th *theme.Data) geom.Color { return th.Color.WarningBorder },
			func(th *theme.Data) geom.Color { return th.Color.Warning }},
		{AlertError, "close-circle",
			func(th *theme.Data) geom.Color { return th.Color.DangerBg },
			func(th *theme.Data) geom.Color { return th.Color.DangerBorder },
			func(th *theme.Data) geom.Color { return th.Color.Danger }},
	}
	for _, tc := range cases {
		for _, th := range []*theme.Data{light, dark} {
			bg, bd, fg, icon := alertPalette(th, tc.typ)
			if bg != tc.bg(th) || bd != tc.bd(th) || fg != tc.fg(th) {
				t.Fatalf("%s/%s palette 错: bg=%v bd=%v fg=%v", th.Name, tc.icon, bg, bd, fg)
			}
			if icon != tc.icon {
				t.Fatalf("type=%d 默认图标 = %q，应 %q", tc.typ, icon, tc.icon)
			}
		}
	}
}

// TestAlertGeometryDefault 默认布局：8×12 内距、radius 8、边框 1、
// message 14（行高 21）、内容列换行。
func TestAlertGeometryDefault(t *testing.T) {
	th := theme.Default()
	a := &Alert{Message: "提示内容", Width: 300}
	n, _ := alertLayout(t, a, nil, 400, 300)
	root := findLabelIn(n, "alert")
	if root == nil {
		t.Fatal("缺少 alert 根锚")
	}
	rb := root.BoundsInRoot()
	if !approx(rb.W(), 300) || !approx(rb.H(), 37) {
		t.Fatalf("默认根几何 = %.1fx%.1f，应 300x37（8+21+8）", rb.W(), rb.H())
	}
	bb := alertBox(t, root)
	if bb.Radius != th.Radius.LG || bb.Border.StrokeWidth != 1 || bb.Border.Color != th.Color.InfoBorder {
		t.Fatalf("根盒 = radius %v border %v/%v，应 8/1/InfoBorder", bb.Radius, bb.Border.StrokeWidth, bb.Border.Color)
	}
	msg := findLabelIn(n, "alert-message")
	if msg == nil {
		t.Fatal("缺少 message 锚")
	}
	mb := msg.BoundsInRoot()
	if !approx(mb.Min.X-rb.Min.X, 12) || !approx(mb.Min.Y-rb.Min.Y, 8) || !approx(mb.H(), 21) {
		t.Fatalf("message 几何 = x%.1f y%.1f h%.1f，应 12/8/21", mb.Min.X-rb.Min.X, mb.Min.Y-rb.Min.Y, mb.H())
	}
	if sp := msg.Text(); sp == nil || sp.Color != th.Color.Text {
		t.Fatalf("message 颜色应 Text，got %+v", sp)
	}
	// 文本字号 14（行高 21 = 14×1.5）。
	if sp := msg.Text(); sp == nil || !approx(sp.Layout.Size.H, 21) {
		t.Fatalf("message 行高 = %v，应 21", sp.Layout.Size.H)
	}
}

// TestAlertGeometryDescription 带描述：20×24 内距、message 16+8 间距、
// 描述 14、图标 24、顶对齐。
func TestAlertGeometryDescription(t *testing.T) {
	th := theme.Default()
	a := &Alert{Message: "标题", Description: "描述文字", ShowIcon: alertBool(true), Width: 300}
	n, _ := alertLayout(t, a, nil, 400, 300)
	root := findLabelIn(n, "alert")
	rb := root.BoundsInRoot()
	if !approx(rb.W(), 300) || !approx(rb.H(), 93) {
		t.Fatalf("带描述根几何 = %.1fx%.1f，应 300x93（20+24+8+21+20）", rb.W(), rb.H())
	}
	icon := findLabelIn(n, "alert-icon")
	if icon == nil || !approx(icon.Size().W, 24) || !approx(icon.Size().H, 24) {
		t.Fatalf("带描述图标应 24×24，got %v", icon)
	}
	ib := icon.BoundsInRoot()
	if !approx(ib.Min.X-rb.Min.X, 24) || !approx(ib.Min.Y-rb.Min.Y, 20) {
		t.Fatalf("图标位置 = x%.1f y%.1f，应 24/20", ib.Min.X-rb.Min.X, ib.Min.Y-rb.Min.Y)
	}
	msg := findLabelIn(n, "alert-message")
	mb := msg.BoundsInRoot()
	if !approx(mb.Min.X-rb.Min.X, 60) || !approx(mb.Min.Y-rb.Min.Y, 20) || !approx(mb.H(), 24) {
		t.Fatalf("带描述 message = x%.1f y%.1f h%.1f，应 60/20/24", mb.Min.X-rb.Min.X, mb.Min.Y-rb.Min.Y, mb.H())
	}
	if sp := msg.Text(); sp == nil || !approx(sp.Layout.Size.H, 24) {
		t.Fatalf("带描述 message 行高应 24（16×1.5）")
	}
	desc := findLabelIn(n, "alert-description")
	db := desc.BoundsInRoot()
	if !approx(db.Min.X-rb.Min.X, 60) || !approx(db.Min.Y-rb.Min.Y, 52) || !approx(db.H(), 21) {
		t.Fatalf("description = x%.1f y%.1f h%.1f，应 60/52/21", db.Min.X-rb.Min.X, db.Min.Y-rb.Min.Y, db.H())
	}
	if sp := desc.Text(); sp == nil || sp.Color != th.Color.Text {
		t.Fatalf("description 颜色应 Text（antd colorText），got %+v", sp)
	}
}

// TestAlertCloseGeometry 关闭按钮 12、右贴内距、左距 8；默认垂直居中，
// 带描述时顶对齐。
func TestAlertCloseGeometry(t *testing.T) {
	a := &Alert{Message: "提示", Closable: true, Width: 300}
	n, _ := alertLayout(t, a, nil, 400, 300)
	root := findLabelIn(n, "alert")
	rb := root.BoundsInRoot()
	closeN := findLabelIn(n, "alert-close")
	if closeN == nil {
		t.Fatal("缺少关闭锚")
	}
	cb := closeN.BoundsInRoot()
	if !approx(cb.W(), 12) || !approx(cb.H(), 12) {
		t.Fatalf("关闭图标 = %.1fx%.1f，应 12×12", cb.W(), cb.H())
	}
	if !approx(cb.Max.X, rb.Max.X-12) {
		t.Fatalf("关闭右缘 = %.1f，应 %0.1f（内距 12）", cb.Max.X, rb.Max.X-12)
	}
	if !approx((cb.Min.Y+cb.Max.Y)/2, (rb.Min.Y+rb.Max.Y)/2) {
		t.Fatalf("默认关闭应垂直居中")
	}

	// 带描述：关闭顶对齐（y = padding 20）。
	b := &Alert{Message: "标题", Description: "描述", Closable: true, ShowIcon: alertBool(true), Width: 300}
	nb, _ := alertLayout(t, b, nil, 400, 300)
	rb2 := findLabelIn(nb, "alert").BoundsInRoot()
	cb2 := findLabelIn(nb, "alert-close").BoundsInRoot()
	if !approx(cb2.Min.Y-rb2.Min.Y, 20) {
		t.Fatalf("带描述关闭 y = %.1f，应 20", cb2.Min.Y-rb2.Min.Y)
	}
}

// TestAlertWrap 长文本按内容列分配宽重排（不只一行）。
func TestAlertWrap(t *testing.T) {
	a := &Alert{Message: "这是一段需要换行的很长提示文本用于验证内容列按分配宽度重新排版", Width: 200}
	n, _ := alertLayout(t, a, nil, 400, 300)
	msg := findLabelIn(n, "alert-message")
	if msg == nil {
		t.Fatal("缺少 message")
	}
	if !(msg.BoundsInRoot().H() > 21) {
		t.Fatalf("200 宽长文本应换行（h=%.1f > 21）", msg.BoundsInRoot().H())
	}
	root := findLabelIn(n, "alert")
	if root.BoundsInRoot().H() < 37 {
		t.Fatalf("根高度应随换行增长，got %.1f", root.BoundsInRoot().H())
	}
}

// TestAlertCloseFlow 关闭：tap → OnClose 一次 → 中间帧高度/内距/透明度
// 折叠 → finishClose → AfterClose 一次且渲染 0 高。
func TestAlertCloseFlow(t *testing.T) {
	r := newControlRig()
	a := &Alert{Message: "提示", Closable: true, Width: 300}
	on, after := 0, 0
	a.OnClose = func() { on++ }
	a.AfterClose = func() { after++ }
	n := r.mount(a)
	closeN := findLabelIn(n, "alert-close")
	if closeN == nil {
		t.Fatal("缺少关闭锚")
	}
	cb := closeN.BoundsInRoot()
	r.click((cb.Min.X+cb.Max.X)/2, (cb.Min.Y+cb.Max.Y)/2)
	if !a.closing || a.closed {
		t.Fatalf("点击后应 closing（closing=%v closed=%v）", a.closing, a.closed)
	}
	if on != 1 || after != 0 {
		t.Fatalf("OnClose/AfterClose = %d/%d，应 1/0", on, after)
	}

	// 中间帧：50% 时高度 18.5、上下内距 4、透明度 0.5。
	a.closeAnim.SetValue(0.5)
	n2 := a.Build(r.ctx)
	r.root.Add(n2)
	r.root.Layout(scene.TightConstraints(geom.Size{W: 400, H: 300}))
	root2 := findLabelIn(n2, "alert")
	if got := root2.Size().H; !approx(got, 37*0.5) {
		t.Fatalf("50%% 高度 = %.2f，应 18.5", got)
	}
	if got := root2.Opacity(); !approx(got, 0.5) {
		t.Fatalf("50%% 透明度 = %.2f，应 0.5", got)
	}
	if msg := findLabelIn(n2, "alert-message"); msg == nil {
		t.Fatal("动画中内容应仍在（由裁剪折叠）")
	}

	a.finishClose()
	if !a.closed || a.closing || after != 1 || on != 1 {
		t.Fatalf("finishClose 后状态错：closed=%v closing=%v on=%d after=%d", a.closed, a.closing, on, after)
	}
	n3 := a.Build(r.ctx)
	if n3.Size().H != 0 {
		t.Fatalf("关闭后应 0 高，got %.1f", n3.Size().H)
	}
}

// TestAlertCloseReducedMotion 减少动效：无中间帧，同帧回调 AfterClose。
func TestAlertCloseReducedMotion(t *testing.T) {
	ctx := &ui.BuildContext{Theme: theme.Default(), Media: ui.MediaQuery{ReduceMotion: true}}
	a := &Alert{Message: "提示", Closable: true, Width: 300}
	on, after := 0, 0
	a.OnClose = func() { on++ }
	a.AfterClose = func() { after++ }
	alertLayout(t, a, ctx, 400, 300)
	a.startClose()
	if on != 1 || after != 1 || !a.closed || a.closing {
		t.Fatalf("减少动效应瞬完：on=%d after=%d closed=%v closing=%v", on, after, a.closed, a.closing)
	}
}

// TestAlertCloseTextAndCustom 关闭文字优先于图标；自定义关闭图标可用。
func TestAlertCloseTextAndCustom(t *testing.T) {
	a := &Alert{Message: "提示", CloseText: "关闭", Width: 300}
	n, _ := alertLayout(t, a, nil, 400, 300)
	cn := findLabelIn(n, "alert-close")
	if cn == nil || cn.Kind() != scene.KindText || cn.Text().Src != "关闭" {
		t.Fatalf("CloseText 应渲染文字节点，got %+v", cn)
	}

	b := &Alert{Message: "提示", CloseIcon: "info-circle", Width: 300}
	nb, _ := alertLayout(t, b, nil, 400, 300)
	if findLabelIn(nb, "alert-close") == nil {
		t.Fatal("CloseIcon 应渲染关闭锚")
	}
}

// TestAlertCustomIcon 自定义图标替换默认图标。
func TestAlertCustomIcon(t *testing.T) {
	a := &Alert{Message: "提示", ShowIcon: alertBool(true), Icon: "smile", Width: 300}
	n, _ := alertLayout(t, a, nil, 400, 300)
	if findLabelIn(n, "alert-icon") == nil {
		t.Fatal("自定义图标未渲染")
	}
	// 默认图标未指定时不创建（图标节点里只有自绘，无文本可查）；用类型默认
	// 图标的像素回退不可行，这里以“节点存在且尺寸 14”锁定。
	if ic := findLabelIn(n, "alert-icon"); !approx(ic.Size().W, 14) {
		t.Fatalf("默认尺寸应 14，got %v", ic.Size().W)
	}
}

// TestAlertAction action 位于内容之后、关闭之前（左距 8）。
func TestAlertAction(t *testing.T) {
	r := newControlRig()
	a := &Alert{Message: "提示", Closable: true, Width: 300, Action: &Label{Text: "撤销"}}
	n := r.mount(a)
	msg := findLabelIn(n, "alert-message")
	act := findLabelIn(n, "alert-action")
	closeN := findLabelIn(n, "alert-close")
	if act == nil || closeN == nil {
		t.Fatal("action/close 锚缺失")
	}
	if act.BoundsInRoot().Min.X < msg.BoundsInRoot().Max.X {
		t.Fatalf("action 应在内容之后：action.x=%.1f msg.max=%.1f", act.BoundsInRoot().Min.X, msg.BoundsInRoot().Max.X)
	}
	if closeN.BoundsInRoot().Min.X < act.BoundsInRoot().Max.X {
		t.Fatalf("close 应在 action 之后：close.x=%.1f action.max=%.1f", closeN.BoundsInRoot().Min.X, act.BoundsInRoot().Max.X)
	}
	if !approx(act.BoundsInRoot().Min.X-msg.BoundsInRoot().Max.X, 8) {
		t.Fatalf("action 左距应 8，got %.1f", act.BoundsInRoot().Min.X-msg.BoundsInRoot().Max.X)
	}
}

// TestAlertCloseHoverToggles 关闭按钮悬停态翻转（颜色由 Build 按 hover 取
// IconHover；像素级由示例 audit 断言）。
func TestAlertCloseHoverToggles(t *testing.T) {
	r := newControlRig()
	a := &Alert{Message: "提示", Closable: true, Width: 300}
	n := r.mount(a)
	cn := findLabelIn(n, "alert-close")
	cb := cn.BoundsInRoot()
	p := geom.Pt((cb.Min.X+cb.Max.X)/2, (cb.Min.Y+cb.Max.Y)/2)
	r.disp.Pointer(&input.PointerEvent{
		Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: p, PosRoot: p, Time: time.Now(),
	})
	if !a.hover {
		t.Fatal("悬停关闭按钮后 hover 应为 true")
	}
	r.disp.Pointer(&input.PointerEvent{
		Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: geom.Pt(1, 1), PosRoot: geom.Pt(1, 1), Time: time.Now(),
	})
	if a.hover {
		t.Fatal("移出后 hover 应复位")
	}
}
