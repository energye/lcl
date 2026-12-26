package main

import (
	"math"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func r3MountCard(t *testing.T, build func(float32) ui.Widget) *wg.Container {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1200, 2000)
	c.MountWidget(formStage(build))
	for i := 0; i < 4; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func r3Find(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func r3FindAll(c *wg.Container, label string) []*scene.Node {
	var out []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			out = append(out, n)
		}
		return true
	})
	return out
}

func r3FindText(root *scene.Node, src string) *scene.Node {
	if root == nil {
		return nil
	}
	var out *scene.Node
	root.Walk(func(n *scene.Node) bool {
		if out == nil {
			if tx := n.Text(); tx != nil && tx.Src == src {
				out = n
			}
		}
		return out == nil
	})
	return out
}

func r3FindDesc(root *scene.Node, pred func(*scene.Node) bool) *scene.Node {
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

func r3Near(a, b, tol float32) bool {
	d := a - b
	return d <= tol && d >= -tol
}

func r3CardHasColor(c *wg.Container, r geom.Rect, want geom.Color) bool {
	img := c.Snapshot()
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
			if dr*dr+dg*dg+db*db <= 100*100 {
				return true
			}
		}
	}
	return false
}

func TestFormCardRound3DisabledDebug(t *testing.T) {
	c := r3MountCard(t, func(w float32) ui.Widget { return formCol(w, 600, newDisabledDebugForm()) })
	// 所有输入（含 addon 组）右缘与表单右缘对齐（填充控制列）。
	form := r3Find(c, "form")
	if form == nil {
		t.Fatal("未找到 form")
	}
	right := form.BoundsInRoot().Max.X
	for _, lbl := range []string{"dbg-normal", "dbg-fail", "dbg-fail-disabled", "dbg-addon", "dbg-fail2", "dbg-fail-disabled2", "dbg-normal3", "dbg-fail3", "dbg-fail-disabled3"} {
		n := r3Find(c, lbl)
		if n == nil {
			t.Fatalf("未找到 %s", lbl)
		}
		bb := n.BoundsInRoot()
		if !r3Near(bb.Max.X, right, 1) {
			t.Fatalf("%s 右缘=%.1f 期望表单右缘 %.1f", lbl, bb.Max.X, right)
		}
	}
	// RMB 前缀与文本不重叠且垂直居中。
	for _, lbl := range []string{"dbg-normal3", "dbg-fail3", "dbg-fail-disabled3"} {
		box := r3Find(c, lbl)
		pref := r3FindText(box, "RMB")
		val := r3FindText(box, "50")
		if pref == nil || val == nil {
			t.Fatalf("%s 缺少 RMB/50：pref=%v val=%v", lbl, pref, val)
		}
		pb, vb, bb := pref.BoundsInRoot(), val.BoundsInRoot(), box.BoundsInRoot()
		if pb.Max.X > vb.Min.X-1 {
			t.Fatalf("%s RMB 与文本重叠：prefix=%v text=%v", lbl, pb, vb)
		}
		if math.Abs(float64((pb.Min.Y+pb.H()/2)-(bb.Min.Y+bb.H()/2))) > 1 {
			t.Fatalf("%s RMB 未垂直居中：prefix=%v box=%v", lbl, pb, bb)
		}
	}
	// Normal2/Fail2/FailDisabled2 的 addonBefore 文本垂直居中。
	for _, lbl := range []string{"dbg-addon", "dbg-fail2", "dbg-fail-disabled2"} {
		box := r3Find(c, lbl)
		if box == nil {
			t.Fatalf("未找到 %s", lbl)
		}
		row := box.Parent()
		addon := r3FindText(row, "Buggy!")
		if addon == nil {
			t.Fatalf("%s 缺少 addonBefore 文本", lbl)
		}
		ab, bb := addon.BoundsInRoot(), box.BoundsInRoot()
		if math.Abs(float64((ab.Min.Y+ab.H()/2)-(bb.Min.Y+bb.H()/2))) > 1 {
			t.Fatalf("%s addon 文本偏上/偏下：label=%v box=%v", lbl, ab, bb)
		}
	}
	// Fail2 addon 文本应随错误态转红；FailDisabled2 转禁用色。
	th := theme.Default()
	if tx := r3FindText(r3Find(c, "dbg-fail2").Parent(), "Buggy!").Text(); tx == nil || tx.Color != th.Color.Danger {
		t.Fatalf("Fail2 addon 文本色=%+v 期望 Danger", tx)
	}
	if tx := r3FindText(r3Find(c, "dbg-fail-disabled2").Parent(), "Buggy!").Text(); tx == nil || tx.Color != th.Color.TextDisabled {
		t.Fatalf("FailDisabled2 addon 文本色=%+v 期望 TextDisabled", tx)
	}
}

func TestFormCardRound3Col24(t *testing.T) {
	defs := layoutDemos()
	var build func(float32) ui.Widget
	for _, d := range defs {
		if d.title == "col-24-debug · 列宽调试" {
			build = d.build
		}
	}
	if build == nil {
		t.Fatal("未找到 col-24-debug 卡")
	}
	c := r3MountCard(t, build)
	// LabelWidget-only 标签（#36459）两处都渲染。
	links := r3FindAll(c, "col24-link")
	linkC := r3FindAll(c, "col24-link-c")
	if len(links) != 1 || len(linkC) != 1 {
		t.Fatalf("LabelWidget 链接标签缺失：link=%d link-c=%d", len(links), len(linkC))
	}
	sels := r3FindAll(c, "select")
	if len(sels) != 2 {
		t.Fatalf("col-24 多选 Select 数=%d 期望 2", len(sels))
	}
	for i, s := range sels {
		b := s.BoundsInRoot()
		if !r3Near(b.H(), 32, 0.5) {
			t.Fatalf("Select #%d 高=%.1f 期望 32（有内容态）", i, b.H())
		}
	}
	// FormA maxWidth 600 → 70% = 420。
	if w := sels[0].BoundsInRoot().W(); !r3Near(w, 420, 1) {
		t.Fatalf("FormA 多选宽=%.1f 期望 420（70%%×600）", w)
	}
	// 悬停重建落在 down/up 之间时，多选弹层仍贴触发框下方。
	r := sels[0].BoundsInRoot()
	p := geom.Pt(r.Min.X+r.W()/2, r.Min.Y+r.H()/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now.Add(2 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if n2 := r3FindAll(c, "select")[0]; n2 == sels[0] {
		t.Fatal("多选悬停未触发 Slot 重建（测试前提失效）")
	}
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	opts := r3FindAll(c, "select-option")
	if len(opts) < 3 {
		t.Fatalf("多选弹层未打开：options=%d", len(opts))
	}
	ob := opts[0].BoundsInRoot()
	if ob.Min.X < r.Min.X-1 || ob.Min.X > r.Max.X || ob.Min.Y <= r.Max.Y {
		t.Fatalf("多选弹层定位错误：option=%v trigger=%v", ob, r)
	}
	// 清空 Values 后高度仍为 32。
	// （通过点击 tag 的 × 清除）
	x := r3FindDesc(sels[0].Parent(), func(n *scene.Node) bool { return n.HitSpec().Label == "select-tag-x" })
	if x == nil {
		// 重建后重新找
		x = r3Find(c, "select-tag-x")
	}
	if x != nil {
		xb := x.BoundsInRoot()
		q := geom.Pt(xb.Min.X+xb.W()/2, xb.Min.Y+xb.H()/2)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: q, PosRoot: q, Buttons: input.ButtonLeft, ClickCount: 1, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: q, PosRoot: q, Time: time.Now().Add(5 * time.Millisecond)})
		for i := 0; i < 3; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
		}
		for i, s := range r3FindAll(c, "select") {
			if !r3Near(s.BoundsInRoot().H(), 32, 0.5) {
				t.Fatalf("Select #%d 清空后高=%.1f 期望 32", i, s.BoundsInRoot().H())
			}
		}
	}
}

func TestFormCardRound3ValidateStaticSelectClear(t *testing.T) {
	c := r3MountCard(t, func(w float32) ui.Widget { return formCol(w, 600, vsForm) })
	sel := r3Find(c, "select")
	if sel == nil {
		t.Fatal("未找到 validate-static Select")
	}
	b := sel.BoundsInRoot()
	p := geom.Pt(b.Min.X+b.W()/2, b.Min.Y+b.H()/2)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	sel = r3Find(c, "select")
	clr := r3FindDesc(sel, func(n *scene.Node) bool {
		return n.HitSpec().Label == "select-clear" && n.VisibleInTree()
	})
	if clr == nil {
		t.Fatal("validate-static Select hover 后未显示清空按钮")
	}
	cb := clr.BoundsInRoot()
	q := geom.Pt(cb.Min.X+cb.W()/2, cb.Min.Y+cb.H()/2)
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: q, PosRoot: q, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: q, PosRoot: q, Time: now.Add(5 * time.Millisecond)})
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	sel = r3Find(c, "select")
	if r3FindText(sel, "Option 1") != nil {
		t.Fatal("Select 清空后仍显示原选项")
	}
	if r3FindText(sel, "I'm Select") == nil {
		t.Fatal("Select 清空后未恢复占位文案")
	}
	// 复位全局示例控件，避免影响同包其它测试。
	vsForm.Items[9].Child.(*widgets.Select).Selected = 0
	vsForm.MarkDirty()
}

func TestFormCardRound3ValidateStatic(t *testing.T) {
	c := r3MountCard(t, func(w float32) ui.Widget { return formCol(w, 600, vsForm) })
	// 16 个 hasFeedback 项各有 1 个反馈图标；OTP 三项与官方一致无图标。
	if fbs := r3FindAll(c, "form-feedback"); len(fbs) != 16 {
		t.Fatalf("validate-static 反馈图标数=%d 期望 16", len(fbs))
	}
	for _, lbl := range []string{"vs-otp-success", "vs-otp-warning", "vs-otp-error"} {
		otp := r3Find(c, lbl)
		if otp == nil {
			t.Fatalf("未找到 %s", lbl)
		}
		if r3FindDesc(otp, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" }) != nil {
			t.Fatalf("%s 不应有反馈图标（官方 Input.OTP 忽略 hasFeedback）", lbl)
		}
	}
	// InputNumber 静态态只显示反馈图标，不显示步进器。
	if r3Find(c, "input-number-up") != nil || r3Find(c, "input-number-down") != nil {
		t.Fatal("InputNumber 静态态不应显示步进器（官方 hover/focus 才展开）")
	}
	// Warning 前缀图标垂直居中（不再贴底）。
	th := theme.Default()
	warn := r3Find(c, "vs-warn")
	if warn == nil {
		t.Fatal("未找到 vs-warn")
	}
	ic := r3FindDesc(warn, func(n *scene.Node) bool { return n.HitSpec().Label == "icon" })
	if ic == nil {
		t.Fatal("vs-warn 缺少前缀图标")
	}
	wb, ib := warn.BoundsInRoot(), ic.BoundsInRoot()
	if math.Abs(float64((ib.Min.Y+ib.H()/2)-(wb.Min.Y+wb.H()/2))) > 1 {
		t.Fatalf("vs-warn 前缀图标未垂直居中：icon=%v box=%v", ib, wb)
	}
	// 长 placeholder 单行不折行。
	vb := r3Find(c, "vs-validating")
	if vb == nil {
		t.Fatal("未找到 vs-validating")
	}
	ph := r3FindDesc(vb, func(n *scene.Node) bool {
		tx := n.Text()
		return tx != nil && tx.MaxLines == 1
	})
	if ph == nil || ph.BoundsInRoot().H() > 24 {
		t.Fatalf("长 placeholder 折行：%v", ph)
	}
	// 所有主要控件填满控制列（350）。
	for _, lbl := range []string{"vs-fail", "vs-validating", "vs-clear", "vs-warn-pass", "vs-err-pass", "mentions-input", "vs-area"} {
		n := r3Find(c, lbl)
		if n == nil {
			t.Fatalf("未找到 %s", lbl)
		}
		if !r3Near(n.BoundsInRoot().W(), 350, 1) {
			t.Fatalf("%s 宽=%.1f 期望 350", lbl, n.BoundsInRoot().W())
		}
	}
	// 后缀图标顺序：clear < eye < feedback；feedback 右内距 12。
	pass := r3Find(c, "vs-err-pass")
	fb := r3FindDesc(pass, func(n *scene.Node) bool { return n.HitSpec().Label == "form-feedback" })
	eye := r3FindDesc(pass, func(n *scene.Node) bool { return n.HitSpec().Label == "input-password-toggle" })
	if fb == nil || eye == nil {
		t.Fatalf("vs-err-pass 后缀缺失 fb=%v eye=%v", fb, eye)
	}
	pb, fbr, er := pass.BoundsInRoot(), fb.BoundsInRoot(), eye.BoundsInRoot()
	if !(er.Max.X <= fbr.Min.X+0.5) || !r3Near(fbr.Max.X, pb.Max.X-12, 1.5) {
		t.Fatalf("vs-err-pass 后缀顺序/右内距错误：box=%v eye=%v fb=%v", pb, er, fbr)
	}
	// OTP 三态：可点击键入。
	for _, tc := range []struct {
		lbl  string
		text string
	}{
		{"vs-otp-success", "12"},
		{"vs-otp-warning", "34"},
		{"vs-otp-error", "56"},
	} {
		otp := r3Find(c, tc.lbl)
		ob := otp.BoundsInRoot()
		p := geom.Pt(ob.Min.X+20, ob.Min.Y+ob.H()/2)
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Buttons: input.ButtonLeft, ClickCount: 1, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(5 * time.Millisecond)})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		for _, ch := range tc.text {
			c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: string(ch), Time: time.Now()})
		}
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		otp = r3Find(c, tc.lbl)
		if !r3Near(otp.BoundsInRoot().W(), 316, 1) || r3FindText(otp, string(tc.text[0])) == nil {
			t.Fatalf("%s 键入 %q 未生效", tc.lbl, tc.text)
		}
	}
	// 图标颜色：Warning 前缀/时钟 Warning、Error 日历 Danger。
	if !r3CardHasColor(c, ic.BoundsInRoot(), th.Color.Warning) {
		t.Fatal("vs-warn 前缀图标未使用 Warning 色")
	}
}
