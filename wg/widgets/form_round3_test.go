package widgets

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func r3Desc(root *scene.Node, pred func(*scene.Node) bool) *scene.Node {
	if root == nil {
		return nil
	}
	var out *scene.Node
	root.Walk(func(n *scene.Node) bool {
		if out == nil && pred(n) {
			out = n
			return false
		}
		return true
	})
	return out
}

func r3TextIn(root *scene.Node, src string) *scene.Node {
	return r3Desc(root, func(n *scene.Node) bool {
		tx := n.Text()
		return tx != nil && tx.Src == src
	})
}

func r3HasColor(img interface{ Row(int) []uint32 }, r geom.Rect, want geom.Color, tol int) bool {
	x0, y0 := int(math.Floor(float64(r.Min.X))), int(math.Floor(float64(r.Min.Y)))
	x1, y1 := int(math.Ceil(float64(r.Max.X))), int(math.Ceil(float64(r.Max.Y)))
	for y := y0; y < y1; y++ {
		row := img.Row(y)
		if row == nil {
			continue
		}
		for x := x0; x < x1; x++ {
			if x < 0 || x >= len(row) {
				continue
			}
			px := row[x]
			dr := int((px>>16)&0xFF) - int(want.R)
			dg := int((px>>8)&0xFF) - int(want.G)
			db := int(px&0xFF) - int(want.B)
			if dr*dr+dg*dg+db*db <= tol*tol {
				return true
			}
		}
	}
	return false
}

func TestFormRound3InputPrefixSuffixLayout(t *testing.T) {
	th := theme.Default()
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 14}
	rmb := &Input{Value: "50", Placeholder: "unavailable choice", HitLabel: "r3-rmb"}
	rmb.Prefix = Label{Text: "RMB"}
	pass := &Input{Password: true, VisibilityToggle: true, AllowClear: true, Value: "abc", Placeholder: "with input password", HitLabel: "r3-pass"}
	clearIn := &Input{AllowClear: true, Value: "hello", Placeholder: "with allowClear", HitLabel: "r3-clear"}
	longPh := &Input{Placeholder: "I'm the content is being validated with a very long placeholder", HitLabel: "r3-long"}
	f.Items = []FormItem{
		{Label: "RMB", ValidateStatus: FormValidateError, Child: rmb},
		{Label: "Pass", ValidateStatus: FormValidateWarning, HasFeedback: true, Child: pass},
		{Label: "Clear", ValidateStatus: FormValidateSuccess, HasFeedback: true, Child: clearIn},
		{Label: "Long", Child: longPh},
	}
	c, _ := newFormContainer(t, f, 600, 400)
	formFrames(c, 4)

	box := formFind(c, "r3-rmb")
	if box == nil {
		t.Fatal("未找到 r3-rmb")
	}
	bb := box.BoundsInRoot()
	if !formNear(bb.W(), 350, 1) {
		t.Fatalf("无 name 表单项未填满控制列：宽=%.1f 期望 350", bb.W())
	}
	pref := r3TextIn(box, "RMB")
	val := r3TextIn(box, "50")
	if pref == nil || val == nil {
		t.Fatalf("缺少 RMB 前缀/文本节点 pref=%v val=%v", pref, val)
	}
	pb, vb := pref.BoundsInRoot(), val.BoundsInRoot()
	if pb.Max.X > vb.Min.X-1 {
		t.Fatalf("RMB 前缀与文本重叠：prefix=%v text=%v", pb, vb)
	}
	if math.Abs(float64((pb.Min.Y+pb.H()/2)-(bb.Min.Y+bb.H()/2))) > 1 {
		t.Fatalf("RMB 前缀未垂直居中：prefix=%v box=%v", pb, bb)
	}
	if tx := pref.Text(); tx == nil || tx.Color != th.Color.Danger {
		t.Fatalf("错误态前缀应继承 Danger 色：%+v", tx)
	}

	// Password + allowClear + hasFeedback：后缀顺序 clear < eye < feedback，
	// feedback 最右（右内距 12，间距 8），全部垂直居中。
	pbBox := formFind(c, "r3-pass")
	if pbBox == nil {
		t.Fatal("未找到 r3-pass")
	}
	pbnd := pbBox.BoundsInRoot()
	fb := r3Desc(pbBox, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" })
	eye := r3Desc(pbBox, func(n *scene.Node) bool { return n.HitSpec().Label == "input-password-toggle" })
	clr := r3Desc(pbBox, func(n *scene.Node) bool { return n.HitSpec().Label == "input-clear" })
	if fb == nil || eye == nil || clr == nil {
		t.Fatalf("后缀节点缺失 fb=%v eye=%v clear=%v", fb, eye, clr)
	}
	fbr, eyr, clrR := fb.BoundsInRoot(), eye.BoundsInRoot(), clr.BoundsInRoot()
	if !(clrR.Max.X <= eyr.Min.X+0.5 && eyr.Max.X <= fbr.Min.X+0.5) {
		t.Fatalf("后缀顺序错误（应 clear<eye<feedback）：clear=%v eye=%v fb=%v", clrR, eyr, fbr)
	}
	if !formNear(fbr.Max.X, pbnd.Max.X-12, 1.5) {
		t.Fatalf("feedback 右内距=%.1f 期望≈12", pbnd.Max.X-fbr.Max.X)
	}
	if !formNear(fbr.Min.X-eyr.Min.X, 22, 1) {
		t.Fatalf("eye→feedback 间距=%.1f 期望 8（14+8=22）", fbr.Min.X-eyr.Min.X)
	}
	if !formNear(eyr.Min.X-clrR.Min.X, 20, 1) {
		t.Fatalf("clear→eye 间距=%.1f 期望 8（12+8=20）", eyr.Min.X-clrR.Min.X)
	}
	for name, r := range map[string]geom.Rect{"fb": fbr, "eye": eyr, "clear": clrR} {
		if math.Abs(float64((r.Min.Y+r.H()/2)-(pbnd.Min.Y+pbnd.H()/2))) > 1 {
			t.Fatalf("%s 未垂直居中：%v box=%v", name, r, pbnd)
		}
	}

	// 单行 placeholder 不折行（长占位文本保持单行省略，不撑出输入框）。
	longBox := formFind(c, "r3-long")
	if longBox == nil {
		t.Fatal("未找到 r3-long")
	}
	lb := longBox.BoundsInRoot()
	txt := r3Desc(longBox, func(n *scene.Node) bool {
		tx := n.Text()
		return tx != nil && tx.MaxLines == 1
	})
	if txt == nil {
		t.Fatal("单行输入框文本未设置 MaxLines=1")
	}
	tb := txt.BoundsInRoot()
	if tb.H() > 24 {
		t.Fatalf("长 placeholder 折行：文本高=%.1f bounds=%v", tb.H(), tb)
	}
	if tb.Max.X > lb.Max.X+0.5 {
		t.Fatalf("长 placeholder 越出输入框：text=%v box=%v", tb, lb)
	}
}

func TestTintForegroundAndPrefixIconColor(t *testing.T) {
	th := theme.Default()
	ic := &Icon{Name: "smile", Size: 14}
	got := tintForeground(ic, th.Color.Warning)
	gi, ok := got.(*Icon)
	if !ok || gi.Color != th.Color.Warning || ic.Color != (geom.Color{}) {
		t.Fatalf("Icon 着色应返回副本且不改原实例：%+v orig=%+v", got, ic)
	}
	lb := Label{Text: "RMB"}
	gl, ok := tintForeground(lb, th.Color.Danger).(Label)
	if !ok || gl.Color != th.Color.Danger {
		t.Fatalf("Label 着色失败：%+v", gl)
	}
	// Warning 输入框前缀图标：垂直居中 + 状态色像素。
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 14}
	in := &Input{Placeholder: "Warning", HitLabel: "r3-warn", Prefix: &Icon{Name: "smile", Size: 14}}
	f.Items = []FormItem{{Label: "Warning", ValidateStatus: FormValidateWarning, Child: in}}
	c, _ := newFormContainer(t, f, 600, 120)
	formFrames(c, 4)
	box := formFind(c, "r3-warn")
	if box == nil {
		t.Fatal("未找到 r3-warn")
	}
	bb := box.BoundsInRoot()
	icon := r3Desc(box, func(n *scene.Node) bool { return n.HitSpec().Label == "icon" })
	if icon == nil {
		t.Fatal("未找到前缀图标")
	}
	ib := icon.BoundsInRoot()
	if math.Abs(float64((ib.Min.Y+ib.H()/2)-(bb.Min.Y+bb.H()/2))) > 1 {
		t.Fatalf("前缀图标未垂直居中：icon=%v box=%v", ib, bb)
	}
	if !r3HasColor(c.Snapshot(), ib, th.Color.Warning, 100) {
		t.Fatalf("Warning 前缀图标未使用 Warning 色：%v", ib)
	}
}

func TestFormRound3AddonAlignColorsAndWidth(t *testing.T) {
	th := theme.Default()
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 14}
	normal := &Input{Placeholder: "unavailable choice", HitLabel: "r3-addon-n"}
	normal.AddonBefore = Label{Text: "Buggy!"}
	fail := &Input{Placeholder: "unavailable choice", HitLabel: "r3-addon-e"}
	fail.AddonBefore = Label{Text: "Buggy!"}
	dis := &Input{Placeholder: "unavailable choice", Disabled: true, HitLabel: "r3-addon-d"}
	dis.AddonBefore = Label{Text: "Buggy!"}
	f.Items = []FormItem{
		{Label: "Normal2", Child: normal},
		{Label: "Fail2", ValidateStatus: FormValidateError, Help: "Buggy!", Child: fail},
		{Label: "FailDisabled2", ValidateStatus: FormValidateError, Help: "Buggy!", Child: dis},
	}
	c, _ := newFormContainer(t, f, 600, 260)
	formFrames(c, 4)
	right := float32(-1)
	for _, tc := range []struct {
		label string
		fg    geom.Color
		bdr   geom.Color
		fill  geom.Color
	}{
		{"r3-addon-n", th.Color.Text, th.Color.Border, th.Color.SurfaceSunken},
		{"r3-addon-e", th.Color.Danger, th.Color.Danger, th.Color.SurfaceSunken},
		{"r3-addon-d", th.Color.TextDisabled, th.Color.Border, th.Color.SurfaceDisabled},
	} {
		box := formFind(c, tc.label)
		if box == nil {
			t.Fatalf("未找到 %s", tc.label)
		}
		bb := box.BoundsInRoot()
		row := box.Parent()
		lbl := r3TextIn(row, "Buggy!")
		if lbl == nil {
			t.Fatalf("%s 未找到 addon 文本", tc.label)
		}
		lr := lbl.BoundsInRoot()
		if math.Abs(float64((lr.Min.Y+lr.H()/2)-(bb.Min.Y+bb.H()/2))) > 1 {
			t.Fatalf("%s addon 文本未垂直居中：label=%v box=%v", tc.label, lr, bb)
		}
		if tx := lbl.Text(); tx == nil || tx.Color != tc.fg {
			t.Fatalf("%s addon 文本色=%v 期望 %v", tc.label, tx, tc.fg)
		}
		addonBox := r3Desc(row, func(n *scene.Node) bool {
			if n == box || n.Box() == nil {
				return false
			}
			return n.Box().Border.StrokeWidth > 0 && n.Box().Border.Color == tc.bdr
		})
		if addonBox == nil {
			t.Fatalf("%s addon 盒边框色未命中 %v", tc.label, tc.bdr)
		}
		if addonBox.Box().Fill.Color != tc.fill {
			t.Fatalf("%s addon 底色=%v 期望 %v", tc.label, addonBox.Box().Fill.Color, tc.fill)
		}
		if right < 0 {
			right = bb.Max.X
		} else if !formNear(bb.Max.X, right, 1) {
			t.Fatalf("%s 输入框右缘=%.1f 与其它行不一致(%.1f)", tc.label, bb.Max.X, right)
		}
		// 整组（addon+input）总宽应等于控制列宽 350。
		if ab := addonBox.BoundsInRoot(); !formNear(bb.Max.X-ab.Min.X, 350, 1) {
			t.Fatalf("%s 组宽=%.1f 期望 350（addon=%v input=%v）", tc.label, bb.Max.X-ab.Min.X, ab, bb)
		}
	}
}

func TestFormRound3LabelWidgetOnlyAndUnnamedFill(t *testing.T) {
	f := NewForm()
	f.LabelCol = FormCol{Span: 24}
	f.WrapperCol = FormCol{Span: 24}
	in := &Input{Placeholder: "x", HitLabel: "r3-lw"}
	f.Items = []FormItem{{LabelWidget: Label{Text: "#36459"}, Child: in}}
	c, _ := newFormContainer(t, f, 600, 160)
	formFrames(c, 4)
	box := formFind(c, "r3-lw")
	if box == nil {
		t.Fatal("未找到 r3-lw")
	}
	lb := r3TextIn(c.Scene(), "#36459")
	if lb == nil {
		t.Fatal("LabelWidget-only 标签未渲染")
	}
	if lb.BoundsInRoot().Min.Y >= box.BoundsInRoot().Min.Y {
		t.Fatalf("标签应在控件上方：label=%v input=%v", lb.BoundsInRoot(), box.BoundsInRoot())
	}
	if !formNear(in.Width, 600, 1) {
		t.Fatalf("无 name 表单项未填满控制列：Width=%.1f 期望 600", in.Width)
	}
}

func TestFormRound3SelectMultipleHeightAndStaleAnchor(t *testing.T) {
	items := []SelectOption{{Label: "Bamboo", Value: "bamboo"}, {Label: "Little", Value: "little"}}
	withVal := &Select{Multiple: true, Width: 350, Items: items, Values: []string{"Bamboo"}}
	empty := &Select{Multiple: true, Width: 350, Items: items, Placeholder: ""}
	f := NewForm()
	f.Items = []FormItem{{Label: "A", Child: withVal}, {Label: "B", Child: empty}}
	c, _ := newFormContainer(t, f, 600, 260)
	formFrames(c, 4)
	sels := formAll(c, "select")
	if len(sels) != 2 {
		t.Fatalf("select 数=%d 期望 2", len(sels))
	}
	for i, s := range sels {
		if !formNear(s.BoundsInRoot().H(), 32, 0.5) {
			t.Fatalf("多选 Select #%d 高=%.1f 期望 32（有/无内容应一致）", i, s.BoundsInRoot().H())
		}
	}
	tag := r3Desc(sels[0], func(n *scene.Node) bool { return n.HitSpec().Label == "select-tag" })
	if tag == nil {
		t.Fatal("未找到 select-tag")
	}
	tb := tag.BoundsInRoot()
	sb := sels[0].BoundsInRoot()
	if tb.Min.Y < sb.Min.Y+3 || tb.Max.Y > sb.Max.Y-3 {
		t.Fatalf("tag 未在 32 高触发框内留上下 4px：tag=%v box=%v", tb, sb)
	}
	tt := r3TextIn(tag, "Bamboo")
	if tt == nil || tt.BoundsInRoot().Max.X > tb.Max.X+0.5 {
		t.Fatalf("tag 文本越出 tag：text=%v tag=%v", tt, tb)
	}

	// 单选框：悬停重建落在 down/up 之间时，弹层仍锚定触发框（不得跑到左上角）。
	sel := &Select{Items: []SelectOption{{Label: "One", Value: "1"}, {Label: "Two", Value: "2"}}, Width: 300, Placeholder: "pick"}
	ff := NewForm()
	ff.Items = []FormItem{{Label: "X", Child: sel}}
	c2, _ := newFormContainer(t, ff, 500, 240)
	formFrames(c2, 3)
	n := formFind(c2, "select")
	if n == nil {
		t.Fatal("未找到单选框")
	}
	r := n.BoundsInRoot()
	p := geom.Pt(r.Min.X+r.W()/2, r.Min.Y+r.H()/2)
	now := time.Now()
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now.Add(2 * time.Millisecond)})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if n2 := formFind(c2, "select"); n2 == n {
		t.Fatal("悬停未触发 Slot 重建（测试前提失效）")
	}
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	opts := formAll(c2, "select-option")
	if len(opts) < 2 {
		t.Fatalf("弹层未打开：options=%d", len(opts))
	}
	ob := opts[0].BoundsInRoot()
	if ob.Min.X < r.Min.X-1 || ob.Min.X > r.Max.X || ob.Min.Y <= r.Max.Y {
		t.Fatalf("弹层定位错误（应贴触发框下方）：option=%v trigger=%v", ob, r)
	}
}

func TestFormRound3InputNumberSteppersHiddenAndNoOverlap(t *testing.T) {
	f := NewForm()
	num := &InputNumber{Min: 0, Max: 100, Width: 350, Size: ui.SizeMedium, HitLabel: "r3-num"}
	f.Items = []FormItem{{Label: "Num", ValidateStatus: FormValidateSuccess, HasFeedback: true, Child: num}}
	c, _ := newFormContainer(t, f, 600, 140)
	formFrames(c, 4)
	box := formFind(c, "r3-num")
	if box == nil {
		t.Fatal("未找到 r3-num")
	}
	bb := box.BoundsInRoot()
	if formFind(c, "r3-num-up") != nil || formFind(c, "r3-num-down") != nil {
		t.Fatal("InputNumber 步进器默认应隐藏（antd 6 仅 hover/focus 展开）")
	}
	fb := formFind(c, "form-feedback")
	if fb == nil {
		t.Fatal("缺少反馈图标")
	}
	fbr := fb.BoundsInRoot()
	if !formNear(fbr.Max.X, bb.Max.X-12, 1.5) {
		t.Fatalf("反馈图标右内距=%.1f 期望≈12", bb.Max.X-fbr.Max.X)
	}
	if math.Abs(float64((fbr.Min.Y+fbr.H()/2)-(bb.Min.Y+bb.H()/2))) > 1 {
		t.Fatalf("反馈图标未垂直居中：%v box=%v", fbr, bb)
	}
	// hover 展开步进器：不得与反馈图标重叠。
	p := geom.Pt(bb.Min.X+bb.W()/2, bb.Min.Y+bb.H()/2)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	up := formFind(c, "r3-num-up")
	down := formFind(c, "r3-num-down")
	if up == nil || down == nil {
		t.Fatal("hover 后步进器未展开")
	}
	fb2 := formFind(c, "form-feedback")
	if fb2 == nil {
		t.Fatal("hover 后反馈图标丢失")
	}
	ub, f2 := up.BoundsInRoot(), fb2.BoundsInRoot()
	if f2.Max.X > ub.Min.X+0.5 {
		t.Fatalf("步进器与反馈图标重叠：fb=%v up=%v", f2, ub)
	}
	if ub.Max.X > bb.Max.X+0.5 || down.BoundsInRoot().Max.Y > bb.Max.Y+0.5 {
		t.Fatalf("步进器越出控件盒：up=%v box=%v", ub, bb)
	}
}

func TestFormRound3MentionsAndTextAreaGeometry(t *testing.T) {
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 14}
	men := &Mentions{Placeholder: ""}
	area := &Input{Multiline: true, Height: 54, AllowClear: true, Count: true, HitLabel: "r3-area"}
	f.Items = []FormItem{
		{Label: "Fail", ValidateStatus: FormValidateError, HasFeedback: true, Child: men},
		{Label: "Fail", ValidateStatus: FormValidateError, HasFeedback: true, Help: "Should have something", Child: area},
	}
	c, _ := newFormContainer(t, f, 600, 260)
	formFrames(c, 4)

	menBox := formFind(c, "mentions-input")
	if menBox == nil {
		t.Fatal("未找到 mentions-input")
	}
	mb := menBox.BoundsInRoot()
	if !formNear(mb.H(), 32, 0.5) || !formNear(mb.W(), 350, 1) {
		t.Fatalf("Mentions 尺寸=%.1fx%.1f 期望 350x32", mb.W(), mb.H())
	}
	fb := r3Desc(menBox, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" })
	if fb == nil {
		t.Fatal("Mentions 缺少反馈图标")
	}
	fbr := fb.BoundsInRoot()
	if !formNear(fbr.Max.X, mb.Max.X-12, 1.5) || math.Abs(float64((fbr.Min.Y+fbr.H()/2)-(mb.Min.Y+mb.H()/2))) > 1 {
		t.Fatalf("Mentions 反馈图标位置错误：%v box=%v", fbr, mb)
	}

	ab := formFind(c, "r3-area")
	if ab == nil {
		t.Fatal("未找到 r3-area")
	}
	arb := ab.BoundsInRoot()
	if !formNear(arb.H(), 54, 0.5) || !formNear(arb.W(), 350, 1) {
		t.Fatalf("TextArea 尺寸=%.1fx%.1f 期望 350x54", arb.W(), arb.H())
	}
	afb := r3Desc(ab, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" })
	if afb == nil {
		t.Fatal("TextArea 缺少反馈图标")
	}
	afbr := afb.BoundsInRoot()
	if !formNear(afbr.Max.X, arb.Max.X-12, 1.5) || math.Abs(float64((afbr.Min.Y+afbr.H()/2)-(arb.Min.Y+arb.H()/2))) > 1 {
		t.Fatalf("TextArea 反馈图标位置错误：%v box=%v", afbr, arb)
	}
	// 多行文本顶部对齐（antd textarea padding 4px）。
	line := r3Desc(ab, func(n *scene.Node) bool {
		tx := n.Text()
		return tx != nil && tx.Src == ""
	})
	if line == nil || line.BoundsInRoot().Min.Y > arb.Min.Y+8 {
		t.Fatalf("TextArea 文本未顶部对齐：line=%v box=%v", line, arb)
	}
	// 字数行绝对定位在右下（不占布局高度）；帮助文案紧跟控件下沿。
	stage := ab.Parent()
	cnt := r3TextIn(stage, "0")
	if cnt == nil {
		t.Fatal("TextArea 缺少字数节点")
	}
	cb := cnt.BoundsInRoot()
	if cb.Min.Y < arb.Max.Y-2 || !formNear(cb.Max.X, arb.Max.X-1, 1.5) {
		t.Fatalf("TextArea 字数未贴右下：count=%v box=%v", cb, arb)
	}
	help := formFind(c, "form-help")
	if help == nil {
		t.Fatal("缺少帮助文案")
	}
	if help.BoundsInRoot().Min.Y > arb.Max.Y+2 {
		t.Fatalf("字数行撑高了布局：help=%v box=%v", help.BoundsInRoot(), arb)
	}
}

func TestFormRound3OTPInteractiveStatuses(t *testing.T) {
	th := theme.Default()
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 14}
	ok := &OTP{HitLabel: "r3-otp-ok"}
	warn := &OTP{HitLabel: "r3-otp-warn"}
	bad := &OTP{HitLabel: "r3-otp-bad"}
	f.Items = []FormItem{
		{Label: "Success", ValidateStatus: FormValidateSuccess, HasFeedback: true, Child: ok},
		{Label: "Warning", ValidateStatus: FormValidateWarning, HasFeedback: true, Child: warn},
		{Label: "Error", ValidateStatus: FormValidateError, HasFeedback: true, Child: bad},
	}
	c, _ := newFormContainer(t, f, 600, 220)
	formFrames(c, 4)
	if got := formAll(c, "form-feedback"); len(got) != 0 {
		t.Fatalf("OTP 与官方一致不应渲染反馈图标（hasFeedback 被忽略），实际=%d", len(got))
	}
	for _, tc := range []struct {
		label string
		bdr   geom.Color
	}{
		{"r3-otp-ok", th.Color.Border},
		{"r3-otp-warn", th.Color.Warning},
		{"r3-otp-bad", th.Color.Danger},
	} {
		n := formFind(c, tc.label)
		if n == nil {
			t.Fatalf("未找到 %s", tc.label)
		}
		b := n.BoundsInRoot()
		if !formNear(b.W(), 316, 1) || !formNear(b.H(), 32, 0.5) {
			t.Fatalf("%s 尺寸=%.1fx%.1f 期望 316x32", tc.label, b.W(), b.H())
		}
		var cells []*scene.Node
		for _, ch := range n.Children() {
			if ch.Box() != nil && formNear(ch.Size().W, 46, 0.5) && formNear(ch.Size().H, 32, 0.5) {
				cells = append(cells, ch)
			}
		}
		if len(cells) != 6 {
			t.Fatalf("%s 格数=%d 期望 6", tc.label, len(cells))
		}
		if cells[0].Box().Border.Color != tc.bdr {
			t.Fatalf("%s 边框色=%v 期望 %v", tc.label, cells[0].Box().Border.Color, tc.bdr)
		}
		// 间距 8（46+8=54）
		if d := cells[1].BoundsInRoot().Min.X - cells[0].BoundsInRoot().Min.X; !formNear(d, 54, 0.5) {
			t.Fatalf("%s 格间距=%.1f 期望 54（46+8）", tc.label, d)
		}
	}
	// 点击第一格聚焦并顺序键入 1..6：仅在全部格子填满时提交 Value。
	n := formFind(c, "r3-otp-bad")
	r := n.BoundsInRoot()
	p := geom.Pt(r.Min.X+20, r.Min.Y+r.H()/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []string{"1", "2"} {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: ch, Time: time.Now()})
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	n = formFind(c, "r3-otp-bad")
	if r3TextIn(n, "1") == nil || r3TextIn(n, "2") == nil {
		t.Fatal("OTP 键入字符未渲染到方框")
	}
	if bad.Value != "" {
		t.Fatalf("未填满时不应提交 Value（官方语义），实际 %q", bad.Value)
	}
	for _, ch := range []string{"3", "4", "5", "6"} {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: ch, Time: time.Now()})
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if bad.Value != "123456" {
		t.Fatalf("OTP 填满后 Value=%q 期望 \"123456\"", bad.Value)
	}
	// 退格清空当前格不左移其它格；未填满不触发 onChange（Value 保持上一完整值）。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeBackspace, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	n = formFind(c, "r3-otp-bad")
	if r3TextIn(n, "6") != nil {
		t.Fatal("退格未清空当前格")
	}
	if r3TextIn(n, "5") == nil {
		t.Fatal("退格不应把前一位左移")
	}
	if bad.Value != "123456" {
		t.Fatalf("未填满时 Value 应保持上一完整值，实际 %q", bad.Value)
	}
}

func TestFormRound3OTPFormBinding(t *testing.T) {
	f := NewForm()
	otp := &OTP{HitLabel: "r3-otp-form"}
	f.Items = []FormItem{{Name: "code", Label: "Code", Child: otp}}
	c, _ := newFormContainer(t, f, 500, 120)
	formFrames(c, 4)
	n := formFind(c, "r3-otp-form")
	if n == nil {
		t.Fatal("未找到 r3-otp-form")
	}
	r := n.BoundsInRoot()
	p := geom.Pt(r.Min.X+20, r.Min.Y+r.H()/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []string{"4", "5", "6", "7", "8", "9"} {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: ch, Time: time.Now()})
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := f.GetFieldValue("code"); got != "456789" {
		t.Fatalf("OTP 填满后表单值=%v 期望 \"456789\"", got)
	}
	f.SetFieldsValue(map[string]any{"code": "987"})
	formFrames(c, 2)
	if otp.Value != "987" {
		t.Fatalf("SetFieldsValue 后 OTP.Value=%q 期望 \"987\"", otp.Value)
	}
	n = formFind(c, "r3-otp-form")
	if r3TextIn(n, "9") == nil || r3TextIn(n, "8") == nil || r3TextIn(n, "7") == nil {
		t.Fatal("SetFieldsValue 后 OTP 未呈现 987")
	}
}

func TestFormRound3OTPInputDeleteModify(t *testing.T) {
	f := NewForm()
	otp := &OTP{HitLabel: "r3-otp-edit"}
	f.Items = []FormItem{{Label: "Code", Child: otp}}
	c, _ := newFormContainer(t, f, 500, 120)
	formFrames(c, 4)
	rootNode := func() *scene.Node { return formFind(c, "r3-otp-edit") }
	cellRect := func(i int) geom.Rect {
		b := rootNode().BoundsInRoot()
		return geom.RectXYWH(b.Min.X+float32(i)*54, b.Min.Y, 46, 32)
	}
	clickCell := func(i int) {
		r := cellRect(i)
		p := geom.Pt(r.Min.X+r.W()/2, r.Min.Y+r.H()/2)
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
		formFrames(c, 2)
	}
	press := func(code input.KeyCode) {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: code, Time: time.Now()})
		formFrames(c, 2)
	}
	typeText := func(s string) {
		for _, r := range s {
			c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: string(r), Time: time.Now()})
		}
		formFrames(c, 2)
	}
	findLabel := func(lbl string) *scene.Node {
		return r3Desc(rootNode(), func(n *scene.Node) bool { return n.HitSpec().Label == lbl })
	}
	cellTexts := func() string {
		root := rootNode()
		var out [6]string
		ci := 0
		for _, ch := range root.Children() {
			if ch.Box() == nil || !formNear(ch.Size().W, 46, 0.5) || !formNear(ch.Size().H, 32, 0.5) {
				continue
			}
			if ci < 6 {
				if tx := r3Desc(ch, func(n *scene.Node) bool { return n.Text() != nil }); tx != nil {
					out[ci] = tx.Text().Src
				}
			}
			ci++
		}
		return strings.Join(out[:], "|")
	}
	checkCaret := func(box int) {
		t.Helper()
		car := findLabel("otp-caret")
		if car == nil {
			t.Fatalf("第 %d 格应显示光标", box)
		}
		cb, cr := car.BoundsInRoot(), cellRect(box)
		if cb.Min.X < cr.Min.X-1 || cb.Max.X > cr.Max.X+1 {
			t.Fatalf("光标应在第 %d 格：caret=%v cell=%v", box, cb, cr)
		}
		if findLabel("otp-selection") != nil {
			t.Fatalf("空活动格不应显示选中高亮（第 %d 格）", box)
		}
	}
	checkSelected := func(box int) {
		t.Helper()
		sn := findLabel("otp-selection")
		if sn == nil {
			t.Fatalf("第 %d 格应显示选中高亮", box)
		}
		sb, cr := sn.BoundsInRoot(), cellRect(box)
		if sb.Min.X < cr.Min.X || sb.Max.X > cr.Max.X || sb.Min.Y < cr.Min.Y || sb.Max.Y > cr.Max.Y {
			t.Fatalf("选中高亮应在第 %d 格内：sel=%v cell=%v", box, sb, cr)
		}
		if findLabel("otp-caret") != nil {
			t.Fatalf("非空选中格不应同时显示光标（第 %d 格）", box)
		}
	}

	clickCell(0)
	checkCaret(0)
	typeText("12")
	if got := cellTexts(); got != "1|2||||" {
		t.Fatalf("顺序输入后格子=%q 期望 1|2||||", got)
	}
	if otp.Value != "" {
		t.Fatalf("未填满时 Value 应为空（官方仅在填满时 onChange），实际 %q", otp.Value)
	}
	checkCaret(2)

	// 点击非空格：选中该格；键入替换该格后焦点移到下一格并选中其内容。
	clickCell(0)
	checkSelected(0)
	typeText("9")
	if got := cellTexts(); got != "9|2||||" {
		t.Fatalf("替换第 1 格后=%q 期望 9|2||||", got)
	}
	checkSelected(1)
	typeText("3")
	if got := cellTexts(); got != "9|3||||" {
		t.Fatalf("连续替换第 2 格后=%q 期望 9|3||||", got)
	}
	checkCaret(2)

	typeText("4567")
	if got := cellTexts(); got != "9|3|4|5|6|7" {
		t.Fatalf("填满后格子=%q", got)
	}
	if otp.Value != "934567" {
		t.Fatalf("填满后 Value=%q 期望 934567", otp.Value)
	}
	checkSelected(5)

	// 修改中间格：点击选中，键入替换，焦点移到下一格选中。
	clickCell(2)
	checkSelected(2)
	typeText("x")
	if got := cellTexts(); got != "9|3|x|5|6|7" {
		t.Fatalf("修改第 3 格后=%q", got)
	}
	if otp.Value != "93x567" {
		t.Fatalf("修改后 Value=%q 期望 93x567", otp.Value)
	}
	checkSelected(3)

	// 退格删除当前选中格：只清当前格，不移位；未填满不提交新 Value。
	press(input.CodeBackspace)
	if got := cellTexts(); got != "9|3|x||6|7" {
		t.Fatalf("退格清格后=%q 期望 9|3|x||6|7", got)
	}
	if otp.Value != "93x567" {
		t.Fatalf("退格后未填满，Value 应保持上一完整值，实际 %q", otp.Value)
	}
	checkCaret(3)
	// 空活动格再退格：焦点移回上一格并选中，不继续删除。
	press(input.CodeBackspace)
	if got := cellTexts(); got != "9|3|x||6|7" {
		t.Fatalf("空框退格不应删除字符：%q", got)
	}
	checkSelected(2)
	// 再退格删除选中的 'x'。
	press(input.CodeBackspace)
	if got := cellTexts(); got != "9|3|||6|7" {
		t.Fatalf("删除选中格后=%q 期望 9|3|||6|7", got)
	}
	checkCaret(2)

	// 方向键移动：右移到空框（光标）再右移到非空格（选中），Delete 清格。
	press(input.CodeRight)
	checkCaret(3)
	press(input.CodeRight)
	checkSelected(4)
	press(input.CodeDelete)
	if got := cellTexts(); got != "9|3||||7" {
		t.Fatalf("Delete 清格后=%q 期望 9|3||||7", got)
	}
	checkCaret(4)

	// 补空位（含跳格）：填满后整体重新提交新完整值。
	typeText("8")
	if got := cellTexts(); got != "9|3|||8|7" {
		t.Fatalf("补第 5 格后=%q", got)
	}
	if otp.Value != "93x567" {
		t.Fatalf("未填满 Value 应保持旧值，实际 %q", otp.Value)
	}
	clickCell(2)
	checkCaret(2)
	typeText("ab")
	if got := cellTexts(); got != "9|3|a|b|8|7" {
		t.Fatalf("补齐空位后=%q 期望 9|3|a|b|8|7", got)
	}
	if otp.Value != "93ab87" {
		t.Fatalf("重新填满 Value=%q 期望 93ab87", otp.Value)
	}
	checkSelected(4)
}

func TestFormRound3DatePickerSuffixStatusColorAndGap(t *testing.T) {
	th := theme.Default()
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 14}
	dp := &DatePicker{Width: 350, Placeholder: "", HitLabel: "r3-dp"}
	tp := &TimePicker{Width: 350, Placeholder: "", HitLabel: "r3-tp"}
	f.Items = []FormItem{
		{Label: "Error", ValidateStatus: FormValidateError, HasFeedback: true, Child: dp},
		{Label: "Warning", ValidateStatus: FormValidateWarning, HasFeedback: true, Child: tp},
	}
	c, _ := newFormContainer(t, f, 600, 180)
	formFrames(c, 4)
	dBox := formFind(c, "r3-dp")
	if dBox == nil {
		t.Fatal("未找到 r3-dp")
	}
	db := dBox.BoundsInRoot()
	sfx := r3Desc(dBox, func(n *scene.Node) bool { return n.HitSpec().Label == "date-suffix" })
	fb := r3Desc(dBox, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" })
	if sfx == nil || fb == nil {
		t.Fatalf("DatePicker 后缀缺失 suffix=%v fb=%v", sfx, fb)
	}
	sr, fr := sfx.BoundsInRoot(), fb.BoundsInRoot()
	if !formNear(fr.Min.X-sr.Min.X, 22, 1) || !formNear(fr.Max.X, db.Max.X-12, 1.5) {
		t.Fatalf("DatePicker 后缀间距/右内距错误：suffix=%v fb=%v box=%v", sr, fr, db)
	}
	ic := r3Desc(sfx, func(n *scene.Node) bool { return n.HitSpec().Label == "icon" })
	if ic == nil || !r3HasColor(c.Snapshot(), ic.BoundsInRoot(), th.Color.Danger, 100) {
		t.Fatalf("Error DatePicker 日历图标未使用 Danger 色：%v", ic)
	}
	tBox := formFind(c, "r3-tp")
	if tBox == nil {
		t.Fatal("未找到 r3-tp")
	}
	tb := tBox.BoundsInRoot()
	tfb := r3Desc(tBox, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" })
	tic := r3Desc(tBox, func(n *scene.Node) bool { return n.HitSpec().Label == "icon" })
	if tfb == nil || tic == nil {
		t.Fatalf("TimePicker 图标缺失 fb=%v icon=%v", tfb, tic)
	}
	tfr, tir := tfb.BoundsInRoot(), tic.BoundsInRoot()
	if !formNear(tfr.Min.X-tir.Min.X, 22, 1) || !formNear(tfr.Max.X, tb.Max.X-12, 1.5) {
		t.Fatalf("TimePicker 时钟/反馈间距错误：clock=%v fb=%v box=%v", tir, tfr, tb)
	}
	if !r3HasColor(c.Snapshot(), tir, th.Color.Warning, 100) {
		t.Fatalf("Warning TimePicker 时钟图标未使用 Warning 色：%v", tir)
	}
}

func r3ClickNode(c *wg.Container, n *scene.Node) {
	r := n.BoundsInRoot()
	p := geom.Pt(r.Min.X+r.W()/2, r.Min.Y+r.H()/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
}

func TestFormRound3ClearButtonsClickable(t *testing.T) {
	f := NewForm()
	in := &Input{AllowClear: true, Value: "hello", Placeholder: "with allowClear", HitLabel: "clr-in"}
	area := &Input{Multiline: true, Height: 54, AllowClear: true, Value: "area", Count: true, HitLabel: "clr-area"}
	pwd := &Input{Password: true, VisibilityToggle: true, AllowClear: true, Value: "pwd", HitLabel: "clr-pwd"}
	men := &Mentions{AllowClear: true, Value: "men", Placeholder: ""}
	ac := &AutoComplete{AllowClear: true, Value: "auto", Width: 300, HitLabel: "clr-ac"}
	dp := &DatePicker{Width: 350, HitLabel: "clr-dp"}
	dp.Value = time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local)
	tp := &TimePicker{Width: 350, HitLabel: "clr-tp"}
	tp.Value = time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	dp2 := &DatePicker{Width: 350, Range: true, HitLabel: "clr-range"}
	dp2.Value = time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local)
	dp2.Value2 = time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local)
	f.Items = []FormItem{
		{Label: "In", Child: in},
		{Label: "Area", Child: area},
		{Label: "Pwd", Child: pwd},
		{Label: "Men", Child: men},
		{Label: "Ac", Child: ac},
		{Label: "Dp", Child: dp},
		{Label: "Tp", Child: tp},
		{Label: "Range", Child: dp2},
	}
	c, _ := newFormContainer(t, f, 600, 580)
	formFrames(c, 4)
	clickClear := func(box *scene.Node, label string) {
		t.Helper()
		clr := r3Desc(box, func(n *scene.Node) bool { return n.HitSpec().Label == label && n.Visible() })
		if clr == nil {
			t.Fatalf("未找到可见清空按钮 %s（box=%v）", label, box.BoundsInRoot())
		}
		r3ClickNode(c, clr)
		formFrames(c, 3)
	}
	// Input / TextArea / Password
	clickClear(formFind(c, "clr-in"), "input-clear")
	if in.Value != "" || r3TextIn(formFind(c, "clr-in"), "hello") != nil {
		t.Fatalf("Input 清空失败：Value=%q", in.Value)
	}
	clickClear(formFind(c, "clr-area"), "input-clear")
	if area.Value != "" {
		t.Fatalf("TextArea 清空失败：Value=%q", area.Value)
	}
	clickClear(formFind(c, "clr-pwd"), "input-clear")
	if pwd.Value != "" {
		t.Fatalf("Password 清空失败：Value=%q", pwd.Value)
	}
	// Mentions
	menBox := formFind(c, "mentions-input")
	if menBox == nil {
		t.Fatal("未找到 mentions-input")
	}
	clickClear(menBox, "input-clear")
	if men.Value != "" {
		t.Fatalf("Mentions 清空失败：Value=%q", men.Value)
	}
	// AutoComplete
	acBox := formFind(c, "clr-ac")
	if acBox == nil {
		acBox = formFind(c, "autocomplete")
	}
	if acBox == nil {
		t.Fatal("未找到 AutoComplete 输入框")
	}
	clickClear(acBox, "input-clear")
	if ac.Value != "" {
		t.Fatalf("AutoComplete 清空失败：Value=%q", ac.Value)
	}
	// DatePicker / RangePicker：清空按钮 hover 才显示。
	hoverAndClear := func(box *scene.Node, label, clearLabel string) {
		t.Helper()
		b := box.BoundsInRoot()
		p := geom.Pt(b.Min.X+b.W()/2, b.Min.Y+b.H()/2)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
		formFrames(c, 2)
		box = formFind(c, label)
		clickClear(box, clearLabel)
	}
	hoverAndClear(formFind(c, "clr-dp"), "clr-dp", "date-clear")
	if !dp.Value.IsZero() {
		t.Fatalf("DatePicker 清空失败：Value=%v", dp.Value)
	}
	hoverAndClear(formFind(c, "clr-tp"), "clr-tp", "time-clear")
	if !tp.Value.IsZero() {
		t.Fatalf("TimePicker 清空失败：Value=%v", tp.Value)
	}
	hoverAndClear(formFind(c, "clr-range"), "clr-range", "date-clear")
	if !dp2.Value.IsZero() || !dp2.Value2.IsZero() {
		t.Fatalf("RangePicker 清空失败：%v %v", dp2.Value, dp2.Value2)
	}
}

func TestFormRound3SelectTreeCascaderClearButtons(t *testing.T) {
	sel := &Select{AllowClear: true, Width: 350, Items: []SelectOption{{Label: "A", Value: "a"}, {Label: "B", Value: "b"}}, Selected: 0}
	tree := &TreeSelect{AllowClear: true, Width: 350, Nodes: []TreeNode{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}, Value: "a"}
	casc := &Cascader{Width: 350, Options: []*CascaderOption{{Value: "zj", Label: "Zhejiang", Children: []*CascaderOption{{Value: "hz", Label: "Hangzhou"}}}}, Value: []string{"zj", "hz"}}
	f := NewForm()
	f.Items = []FormItem{{Label: "Sel", Child: sel}, {Label: "Tree", Child: tree}, {Label: "Casc", Child: casc}}
	c, _ := newFormContainer(t, f, 600, 260)
	formFrames(c, 4)
	clearByHover := func(triggerLabel, clearLabel string) {
		t.Helper()
		box := formFind(c, triggerLabel)
		if box == nil {
			t.Fatalf("未找到 %s", triggerLabel)
		}
		b := box.BoundsInRoot()
		p := geom.Pt(b.Min.X+b.W()/2, b.Min.Y+b.H()/2)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
		formFrames(c, 2)
		box = formFind(c, triggerLabel)
		clr := r3Desc(box, func(n *scene.Node) bool { return n.HitSpec().Label == clearLabel && n.Visible() })
		if clr == nil {
			t.Fatalf("%s hover 后未找到可见 %s", triggerLabel, clearLabel)
		}
		r3ClickNode(c, clr)
		formFrames(c, 3)
	}
	clearByHover("select", "select-clear")
	if sel.Selected != -1 {
		t.Fatalf("Select 清空失败：Selected=%d", sel.Selected)
	}
	clearByHover("tree-select", "treeselect-clear")
	if tree.Value != "" {
		t.Fatalf("TreeSelect 清空失败：Value=%q", tree.Value)
	}
	clearByHover("cascader", "cascader-clear")
	if len(casc.Value) != 0 {
		t.Fatalf("Cascader 清空失败：Value=%v", casc.Value)
	}
}

func TestFormRound3SelectMultipleToggleAndCheckCentered(t *testing.T) {
	sel := &Select{Multiple: true, Width: 350,
		Items:  []SelectOption{{Label: "Bamboo", Value: "bamboo"}, {Label: "Little", Value: "little"}},
		Values: []string{"Bamboo"}}
	f := NewForm()
	f.Items = []FormItem{{Label: "S", Child: sel}}
	c, _ := newFormContainer(t, f, 500, 220)
	formFrames(c, 4)
	trig := formFind(c, "select")
	if trig == nil {
		t.Fatal("未找到 select")
	}
	r3ClickNode(c, trig)
	formFrames(c, 3)
	opts := formAll(c, "select-option")
	if len(opts) != 2 {
		t.Fatalf("选项数=%d 期望 2", len(opts))
	}
	// 选中项对号垂直居中且可见；未选中项对号隐藏。
	checkOf := func(opt *scene.Node) *scene.Node {
		return r3Desc(opt, func(n *scene.Node) bool { return n.HitSpec().Label == "icon" })
	}
	chk0 := checkOf(opts[0])
	if chk0 == nil || !chk0.VisibleInTree() {
		t.Fatal("选中项未显示对号")
	}
	ob := opts[0].BoundsInRoot()
	cb := chk0.BoundsInRoot()
	if math.Abs(float64((cb.Min.Y+cb.H()/2)-(ob.Min.Y+ob.H()/2))) > 1 {
		t.Fatalf("对号未垂直居中：check=%v option=%v", cb, ob)
	}
	if chk1 := checkOf(opts[1]); chk1 != nil && chk1.VisibleInTree() {
		t.Fatal("未选中项不应显示对号")
	}
	// 再次点击已选项：取消选中，弹层保持打开且对号/高亮立即刷新。
	r3ClickNode(c, opts[0])
	formFrames(c, 3)
	opts = formAll(c, "select-option")
	if len(opts) != 2 {
		t.Fatalf("多选取消后弹层应保持打开：options=%d", len(opts))
	}
	if len(sel.Values) != 0 {
		t.Fatalf("取消选中失败：Values=%v", sel.Values)
	}
	if chk := checkOf(opts[0]); chk != nil && chk.VisibleInTree() {
		t.Fatal("取消选中后对号仍可见")
	}
	// 再次点击：重新选中。
	r3ClickNode(c, opts[0])
	formFrames(c, 3)
	opts = formAll(c, "select-option")
	if len(sel.Values) != 1 || sel.Values[0] != "Bamboo" {
		t.Fatalf("重新选中失败：Values=%v", sel.Values)
	}
	if chk := checkOf(opts[0]); chk == nil || !chk.VisibleInTree() {
		t.Fatal("重新选中后对号未恢复")
	}
}

func TestFormRound3OTPFocusCaretAndSelection(t *testing.T) {
	f := NewForm()
	otp := &OTP{HitLabel: "r3-otp-focus"}
	f.Items = []FormItem{{Label: "Code", Child: otp}}
	c, _ := newFormContainer(t, f, 500, 120)
	formFrames(c, 4)
	box := formFind(c, "r3-otp-focus")
	if box == nil {
		t.Fatal("未找到 OTP")
	}
	cell := func(i int) geom.Rect {
		b := formFind(c, "r3-otp-focus").BoundsInRoot()
		return geom.RectXYWH(b.Min.X+float32(i)*54, b.Min.Y, 46, 32)
	}
	clickCell := func(i int) {
		r := cell(i)
		p := geom.Pt(r.Min.X+r.W()/2, r.Min.Y+r.H()/2)
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
		formFrames(c, 2)
	}
	findLabel := func(lbl string) *scene.Node {
		return r3Desc(formFind(c, "r3-otp-focus"), func(n *scene.Node) bool { return n.HitSpec().Label == lbl })
	}
	// 空框聚焦：显示光标，无选中高亮。
	clickCell(0)
	if findLabel("otp-caret") == nil {
		t.Fatal("空 OTP 聚焦后应显示光标")
	}
	if findLabel("otp-selection") != nil {
		t.Fatal("空 OTP 不应显示选中高亮")
	}
	// 键入两位：光标应落在下一个空框（第 3 格），无选中高亮。
	for _, ch := range []string{"1", "2"} {
		c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: ch, Time: time.Now()})
		formFrames(c, 2)
	}
	if otp.Value != "" {
		t.Fatalf("未填满不应提交 Value（官方语义），实际 %q", otp.Value)
	}
	caret := findLabel("otp-caret")
	if caret == nil {
		t.Fatal("键入后下一个空框应显示光标")
	}
	cb := caret.BoundsInRoot()
	c2 := cell(2)
	if cb.Min.X < c2.Min.X-1 || cb.Max.X > c2.Max.X+1 {
		t.Fatalf("光标应位于第 3 个空框：caret=%v cell=%v", cb, c2)
	}
	if findLabel("otp-selection") != nil {
		t.Fatal("空框聚焦不应显示选中高亮")
	}
	// 点击已有字符的格：应显示选中高亮而非光标。
	clickCell(0)
	selNode := findLabel("otp-selection")
	if selNode == nil {
		t.Fatal("点击非空格应显示选中高亮")
	}
	sb := selNode.BoundsInRoot()
	c0 := cell(0)
	if sb.Min.X < c0.Min.X || sb.Max.X > c0.Max.X || sb.Min.Y < c0.Min.Y || sb.Max.Y > c0.Max.Y {
		t.Fatalf("选中高亮应在第 1 格内：sel=%v cell=%v", sb, c0)
	}
	if findLabel("otp-caret") != nil {
		t.Fatal("非空格选中时不应同时显示光标")
	}
	// 选中高亮必须可见（Primary 25% 叠白底 ≈ 197,221,255），不是仅节点存在。
	if !r3HasColor(c.Snapshot(), sb, geom.RGBA(197, 221, 255), 30) {
		t.Fatalf("选中高亮未实际绘制：%v", sb)
	}
	// 点击后续空框：回到光标态。
	clickCell(3)
	if findLabel("otp-selection") != nil {
		t.Fatal("空框不应显示选中高亮")
	}
	if findLabel("otp-caret") == nil {
		t.Fatal("空框应显示光标")
	}
}
