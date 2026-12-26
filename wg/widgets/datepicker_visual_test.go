package widgets

import (
	"math"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// dpVisualPage 把被测组件偏移到 (40,40) 便于采样边框/外环。
type dpVisualPage struct {
	ui.Base
	ctx   *ui.BuildContext
	child ui.Widget
}

func (p *dpVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	st := scene.Stack()
	n := p.child.Build(ctx)
	dpKeep(n).SetStackPosition(geom.Pt(40, 40))
	st.Add(n)
	return st
}

func dpVisualRig(t *testing.T, d *DatePicker) (*wg.Container, *ui.BuildContext) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	page := &dpVisualPage{child: d}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	return c, page.ctx
}

// dpFindLabel 在容器场景中找标签节点。
func dpFindLabel(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Scene().Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return true
	})
	return out
}

// dpFindCell 找 in-view 日期格（按文本）。
func dpFindCell(c *wg.Container, text string) *scene.Node {
	var out *scene.Node
	c.Scene().Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == "date-cell" && dpTestText(n) == text {
			out = n
		}
		return true
	})
	return out
}

// dpTwoPage 双日期框宿主页（切换场景）。
type dpTwoPage struct {
	ui.Base
	ctx *ui.BuildContext
	a   ui.Widget
	b   ui.Widget
}

func (p *dpTwoPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	st := scene.Stack()
	na := p.a.Build(ctx)
	dpKeep(na).SetStackPosition(geom.Pt(40, 40))
	nb := p.b.Build(ctx)
	// B 放在 A 面板区域之外（A 面板 y≈76..424），模拟示例页上两个卡片。
	dpKeep(nb).SetStackPosition(geom.Pt(40, 560))
	st.Add(na)
	st.Add(nb)
	return st
}

// TestDatePickerSwitchByClickingAnother 浮层外部点击穿透（web/antd 语义）：
// A 面板打开时直接点 B 的触发框 → 同一次点击关闭 A 并打开 B。
func TestDatePickerSwitchByClickingAnother(t *testing.T) {
	a := NewDatePicker()
	a.Value = time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)
	b := NewDatePicker()
	b.Value = time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	page := &dpTwoPage{a: a, b: b}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	a.Show(page.ctx)
	frame(t, c)
	frame(t, c)
	if !a.IsOpen() {
		t.Fatal("A 未打开")
	}
	p := b.Node().BoundsInRoot().Center()
	dpClickNode(c, p)
	frame(t, c)
	frame(t, c)
	if a.IsOpen() {
		t.Fatal("点 B 触发框后 A 应关闭")
	}
	if !b.IsOpen() {
		t.Fatal("点 B 触发框后 B 应打开")
	}
}

// dpScanInk 在矩形内找深色像素（文本/图标墨迹）。
func dpScanInk(img rasterBacking, r geom.Rect, max int) bool {
	for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
		if y < 0 || y >= img.H() {
			continue
		}
		for x := int(r.Min.X); x < int(r.Max.X); x++ {
			if x < 0 || x >= img.W() {
				continue
			}
			rr, gg, bb := pxRGB(img, x, y)
			if rr < max && gg < max && bb < max {
				return true
			}
		}
	}
	return false
}

// TestDatePickerTriggerPixels 触发框真实栅格：边 #D9D9D9、hover #4096FF、
// 开态主色 + controlOutline 环、日历/清除图标墨迹。
func TestDatePickerTriggerPixels(t *testing.T) {
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	img := c.Backing()
	if img == nil {
		t.Fatal("无帧缓冲")
	}
	b := d.Node().BoundsInRoot()
	if b.W() < 148 || b.W() > 150 || b.H() != 32 {
		t.Fatalf("触发框=%v×%v，应 149×32", b.W(), b.H())
	}
	// 右边框 1px（按 recordBox 整像素吸附：按盒中心取整外框并保留宽高）。
	iw := float32(math.Round(float64(b.W())))
	ih := float32(math.Round(float64(b.H())))
	ox := float32(math.Round(float64(b.Min.X + b.W()*0.5 - iw*0.5)))
	_ = ih
	bx := int(ox + iw - 1)
	by := int(b.Center().Y)
	if r, g, bb := pxRGB(img, bx, by); !near(r, 0xD9, 3) || !near(g, 0xD9, 3) || !near(bb, 0xD9, 3) {
		t.Fatalf("边框色=(%d,%d,%d)，应 #D9D9D9", r, g, bb)
	}
	// 文本墨迹（输入区左侧）。
	if !dpScanInk(img, geom.RectXYWH(b.Min.X+12, b.Min.Y+8, 88, 16), 120) {
		t.Fatal("触发文本无墨迹")
	}
	suf := dpFindLabel(c, "date-suffix")
	if suf == nil || !dpScanInk(img, suf.BoundsInRoot(), 215) {
		t.Fatal("日历后缀无墨迹")
	}
	// 日历内部镂空应透出触发框白底（非实心块）。
	sb := suf.BoundsInRoot()
	if r, g, bb := pxRGB(img, int(sb.Center().X), int(sb.Center().Y)); !near(r, 255, 6) || !near(g, 255, 6) || !near(bb, 255, 6) {
		t.Fatalf("日历经内部色=(%d,%d,%d)，应白色镂空", r, g, bb)
	}
	// hover 边框 #4096FF。
	p := b.Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	frame(t, c)
	img = c.Backing()
	if r, g, bb := pxRGB(img, bx, by); !near(r, 0x40, 5) || !near(g, 0x96, 5) || !near(bb, 0xFF, 5) {
		t.Fatalf("hover 边框色=(%d,%d,%d)，应 #4096FF", r, g, bb)
	}
	// hover 显示清除钮：圆面 .25 → 约 (63,63,63)，X 洞为白。
	clr := dpFindLabel(c, "date-clear")
	if clr == nil {
		t.Fatal("缺少清除锚")
	}
	cb := clr.BoundsInRoot()
	cx, cy := int(cb.Center().X), int(cb.Center().Y)
	if r, g, bb := pxRGB(img, cx, cy-5); !near(r, 191, 14) || !near(g, 191, 14) || !near(bb, 191, 14) {
		t.Fatalf("清除圆面色=(%d,%d,%d)，应≈#BFBFBF（colorTextQuaternary .25）", r, g, bb)
	}
	// 圆心为 X 镂空（白）。
	if r, g, bb := pxRGB(img, cx, cy); !near(r, 255, 6) || !near(g, 255, 6) || !near(bb, 255, 6) {
		t.Fatalf("清除 X 洞色=(%d,%d,%d)，应白色", r, g, bb)
	}
	// 开面板：主色边 + 2px controlOutline 环（页面底合成 ≈216,230,241）。
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	if !d.IsOpen() {
		t.Fatal("Show 应开面板")
	}
	img = c.Backing()
	if r, g, bb := pxRGB(img, bx, by); !near(r, 0x16, 12) || !near(g, 0x77, 12) || !near(bb, 0xFF, 12) {
		t.Fatalf("开态边框色=(%d,%d,%d)，应 #1677FF", r, g, bb)
	}
	ringX := int(b.Max.X) + 1
	// 页面底 #F5F5F5 上合成 controlOutline(.1)，与触发框外沿 AA 混合后
	// 实测 ≈ (216,230,241)。
	if r, g, bb := pxRGB(img, ringX, by); !near(r, 216, 8) || !near(g, 230, 8) || !near(bb, 241, 6) {
		t.Fatalf("开态外环色=(%d,%d,%d)，应≈(216,230,241)", r, g, bb)
	}
}

// TestDatePickerPanelPixels 面板真实栅格：选中主色、页脚今天主色墨迹、
// 头部 1px 线、面板下方三叠阴影。
func TestDatePickerPanelPixels(t *testing.T) {
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	img := c.Backing()
	panel := dpFindLabel(c, "date-panel")
	if panel == nil {
		t.Fatal("缺少 date-panel")
	}
	pb := panel.BoundsInRoot()
	if pb.W() < 287 || pb.W() > 289 || pb.H() < 346 || pb.H() > 350 {
		t.Fatalf("面板=%v×%v，应 288×348", pb.W(), pb.H())
	}
	// 选中格 21：内格顶部（24 内格 y6..30，顶部 6..8 无字墨）。
	cell := dpFindCell(c, "21")
	if cell == nil {
		t.Fatal("缺少 21 格")
	}
	cb := cell.BoundsInRoot()
	sx := int(cb.Min.X + cb.W()*0.3)
	sy := int(cb.Min.Y + cb.H()*0.2)
	if r, g, bb := pxRGB(img, sx, sy); !near(r, 0x16, 8) || !near(g, 0x77, 8) || !near(bb, 0xFF, 8) {
		t.Fatalf("选中格色=(%d,%d,%d)，应 #1677FF", r, g, bb)
	}
	// 选中格数字必须在 24×24 内格正中（真窗反馈：文本左偏）。
	var numText *scene.Node
	cell.Walk(func(n *scene.Node) bool {
		if numText == nil && n.Kind() == scene.KindText {
			numText = n
		}
		return true
	})
	if numText == nil {
		t.Fatal("选中格缺少数字节点")
	}
	tb := numText.BoundsInRoot()
	wantX := cb.Min.X + cb.W()/2
	wantY := cb.Min.Y + cb.H()/2
	if d := float64(tb.Center().X - wantX); d < -0.6 || d > 0.6 {
		t.Fatalf("数字文本水平中心 %.1f，应≈%.1f（Δ%.1f）", tb.Center().X, wantX, d)
	}
	if d := float64(tb.Center().Y - wantY); d < -0.6 || d > 0.6 {
		t.Fatalf("数字文本垂直中心 %.1f，应≈%.1f（Δ%.1f）", tb.Center().Y, wantY, d)
	}
	// 头部导航箭头墨迹（.45 ≈ #737373）。
	if nav := dpFindLabel(c, "date-nav-next"); nav != nil {
		nb := nav.BoundsInRoot()
		if !dpScanInk(img, nb, 180) {
			t.Fatal("头部导航箭头无墨迹")
		}
	}
	// 页脚今天：主色墨迹。
	today := dpFindLabel(c, "date-footer-today")
	if today == nil {
		t.Fatal("缺少页脚今天")
	}
	todayBox := today.BoundsInRoot()
	primaryInk := false
	for y := int(todayBox.Min.Y); y < int(todayBox.Max.Y) && !primaryInk; y++ {
		for x := int(todayBox.Min.X); x < int(todayBox.Max.X); x++ {
			r, g, bb := pxRGB(img, x, y)
			if r > 8 && r < 40 && g > 100 && g < 140 && bb > 235 {
				primaryInk = true
				break
			}
		}
	}
	if !primaryInk {
		t.Fatal("页脚今天无主色墨迹")
	}
	// 头部底线 1px colorSplit ≈ #F0F0F0。
	hx := int(pb.Center().X)
	hy := int(pb.Min.Y) + 40
	if r, g, bb := pxRGB(img, hx, hy); !near(r, 0xF0, 8) || !near(g, 0xF0, 8) || !near(bb, 0xF0, 8) {
		t.Fatalf("头部底线色=(%d,%d,%d)，应≈#F0F0F0", r, g, bb)
	}
	// 面板下方阴影：白底上应有浅灰（非纯白）。
	shY := int(pb.Max.Y) + 6
	if shY >= img.H() {
		t.Fatal("阴影采样越界")
	}
	r, g, bb := pxRGB(img, int(pb.Center().X), shY)
	if r >= 254 && g >= 254 && bb >= 254 {
		t.Fatalf("面板下方无阴影（%d,%d,%d，应为浅灰）", r, g, bb)
	}
}

// TestDatePickerRangeArrowPixels 范围浮层箭头：白色圆丘 16×8 位于面板
// 顶缘（面板与触发框间距 15，箭头 x=面板左缘+28.5）。
func TestDatePickerRangeArrowPixels(t *testing.T) {
	d := NewDatePicker()
	d.Range = true
	d.Value = time.Date(2026, 11, 11, 0, 0, 0, 0, time.Local)
	d.Value2 = time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	img := c.Backing()
	trig := dpFindLabel(c, "date-range")
	panel := dpFindLabel(c, "date-panel")
	arrow := dpFindLabel(c, "date-range-arrow")
	if trig == nil || panel == nil || arrow == nil {
		t.Fatal("缺少范围触发/面板/箭头锚")
	}
	tb, pb, ab := trig.BoundsInRoot(), panel.BoundsInRoot(), arrow.BoundsInRoot()
	if gap := pb.Min.Y - tb.Max.Y; gap < 14 || gap > 16 {
		t.Fatalf("范围面板与触发框间距=%v，应 15", gap)
	}
	if ab.Max.Y < pb.Min.Y-1 || ab.Max.Y > pb.Min.Y+1 {
		t.Fatalf("箭头底边=%v，应贴面板顶 %v", ab.Max.Y, pb.Min.Y)
	}
	if ab.Min.X < pb.Min.X+27 || ab.Min.X > pb.Min.X+30 {
		t.Fatalf("箭头左缘=%v，应≈面板左+28.5", ab.Min.X-pb.Min.X)
	}
	ax := int(ab.Center().X)
	ay := int(ab.Min.Y + 5)
	if r, g, bb := pxRGB(img, ax, ay); !near(r, 255, 4) || !near(g, 255, 4) || !near(bb, 255, 4) {
		t.Fatalf("箭头体色=(%d,%d,%d)，应白色（页面底 245）", r, g, bb)
	}
}

func TestDatePickerTimePanelPixels(t *testing.T) {
	d := NewDatePicker()
	d.ShowTime = true
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	img := c.Backing()
	// 选中小时格 09：内格右侧（文字在左 14 起）InfoBg。
	var hour *scene.Node
	c.Scene().Walk(func(n *scene.Node) bool {
		if hour == nil && n.HitSpec().Label == "date-time-hour" && dpTestText(n) == "09" {
			hour = n
		}
		return true
	})
	if hour == nil {
		t.Fatal("缺少小时格 09")
	}
	hb := hour.BoundsInRoot()
	hx := int(hb.Min.X + hb.W()*0.78)
	hy := int(hb.Center().Y)
	if r, g, bb := pxRGB(img, hx, hy); !near(r, 230, 10) || !near(g, 244, 10) || !near(bb, 255, 6) {
		t.Fatalf("选中小时色=(%d,%d,%d)，应 #E6F4FF", r, g, bb)
	}
	// 列右缘：无滚动条（白）。
	col := dpFindLabel(c, "date-time-hour-col")
	if col == nil {
		t.Fatal("缺少小时列")
	}
	cb := col.BoundsInRoot()
	ex := int(cb.Max.X) - 2
	ey := int(cb.Min.Y + cb.H()*0.5)
	if r, g, bb := pxRGB(img, ex, ey); !near(r, 255, 4) || !near(g, 255, 4) || !near(bb, 255, 4) {
		t.Fatalf("列右缘色=(%d,%d,%d)，应白色（无滚动条）", r, g, bb)
	}
	// 时间面板左分隔线。
	tp := dpFindLabel(c, "date-time-panel")
	if tp == nil {
		t.Fatal("缺少时间面板")
	}
	tb := tp.BoundsInRoot()
	sx := int(tb.Min.X)
	sy := int(tb.Center().Y)
	if r, g, bb := pxRGB(img, sx, sy); !near(r, 0xF0, 10) || !near(g, 0xF0, 10) || !near(bb, 0xF0, 10) {
		t.Fatalf("时间面板左线色=(%d,%d,%d)，应≈#F0F0F0", r, g, bb)
	}
}

// dpInkBox 在矩形内扫描墨迹（<max），返回 bbox 与最小通道值。
func dpInkBox(img rasterBacking, r geom.Rect, max int) (minX, minY, maxX, maxY, minVal int, ok bool) {
	minX, minY, maxX, maxY, minVal = 1<<30, 1<<30, -1, -1, 255
	for y := int(r.Min.Y); y < int(r.Max.Y); y++ {
		if y < 0 || y >= img.H() {
			continue
		}
		for x := int(r.Min.X); x < int(r.Max.X); x++ {
			if x < 0 || x >= img.W() {
				continue
			}
			rr, gg, bb := pxRGB(img, x, y)
			m := rr
			if gg < m {
				m = gg
			}
			if bb < m {
				m = bb
			}
			if m < max {
				ok = true
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
				if m < minVal {
					minVal = m
				}
			}
		}
	}
	return
}

// TestDatePickerNavIconGeometry antd 7×7 旋转边框几何：prev 视觉偏左、
// next 偏右；hover 只改当前箭头颜色（.45→.88）。
func TestDatePickerNavIconGeometry(t *testing.T) {
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	img := c.Backing()
	prev := dpFindLabel(c, "date-nav-prev")
	next := dpFindLabel(c, "date-nav-next")
	if prev == nil || next == nil {
		t.Fatal("缺少 nav 锚")
	}
	pb, nb := prev.BoundsInRoot(), next.BoundsInRoot()
	pminX, _, pmaxX, _, pmin, pok := dpInkBox(img, pb, 220)
	nminX, _, nmaxX, _, nmin, nok := dpInkBox(img, nb, 220)
	if !pok || !nok {
		t.Fatal("nav 图标无墨迹")
	}
	pOff := (float32(pminX+pmaxX)/2 - pb.Min.X)
	nOff := (float32(nminX+nmaxX)/2 - nb.Min.X)
	if pOff < 8 || pOff > 11 {
		t.Fatalf("prev 图标中心偏移=%.1f，应≈9.5（antd 旋转盒偏左）", pOff)
	}
	if nOff < 11.5 || nOff > 14.5 {
		t.Fatalf("next 图标中心偏移=%.1f，应≈12.9（antd 旋转盒偏右）", nOff)
	}
	if !near(pmin, 140, 24) || !near(nmin, 140, 24) {
		t.Fatalf("nav 默认色应≈#8C8C8C，prev=%d next=%d", pmin, nmin)
	}
	// hover prev：仅 prev 变深（.88 ≈ 31），next 保持 .45。
	p := pb.Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	frame(t, c)
	img = c.Backing()
	_, _, _, _, pmin2, _ := dpInkBox(img, pb, 220)
	_, _, _, _, nmin2, _ := dpInkBox(img, nb, 220)
	if pmin2 > 80 {
		t.Fatalf("hover prev 未变深：min=%d", pmin2)
	}
	if nmin2 < 110 {
		t.Fatalf("hover prev 不应影响 next：min=%d", nmin2)
	}
}

// TestDatePickerHoverGrayPixels 悬停日期时触发框文本为占位灰（≈191），
// 离开恢复正文色（≈31）。
func TestDatePickerHoverGrayPixels(t *testing.T) {
	d := NewDatePicker()
	d.ShowTime = true
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	cell := dpFindCell(c, "15")
	if cell == nil {
		t.Fatal("缺少 15 格")
	}
	b := d.Node().BoundsInRoot()
	textRect := geom.RectXYWH(b.Min.X+12, b.Center().Y-8, 110, 16)
	now := time.Now()
	cp := cell.BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: cp, PosRoot: cp, Time: now})
	frame(t, c)
	img := c.Backing()
	_, _, _, _, grayMin, ok := dpInkBox(img, textRect, 240)
	if !ok || grayMin < 150 {
		t.Fatalf("悬停文本应为占位灰（min≥150），got %d ok=%v", grayMin, ok)
	}
	// 移出到触发框：还原正文色。
	tp := b.Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: tp, PosRoot: tp, Time: now.Add(10 * time.Millisecond)})
	frame(t, c)
	img = c.Backing()
	_, _, _, _, darkMin, ok2 := dpInkBox(img, textRect, 240)
	if !ok2 || darkMin > 80 {
		t.Fatalf("离开后文本应恢复正文色（min≤80），got %d ok=%v", darkMin, ok2)
	}
}

// TestDatePickerTimeScrollbarPixels hover 时间列显示滚动条（#8C8C8C），
// 静态隐藏。
func TestDatePickerTimeScrollbarPixels(t *testing.T) {
	d := NewDatePicker()
	d.ShowTime = true
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	col := dpFindLabel(c, "date-time-hour-col")
	if col == nil {
		t.Fatal("缺少小时列")
	}
	cb := col.BoundsInRoot()
	now := time.Now()
	p := cb.Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	frame(t, c)
	img := c.Backing()
	bar := dpFindLabel(c, "date-time-bar")
	if bar == nil {
		t.Fatal("缺少时间列滚动条")
	}
	bb := bar.BoundsInRoot()
	bx := int(bb.Center().X)
	by := int(bb.Center().Y)
	if r, g, bl := pxRGB(img, bx, by); !near(r, 140, 30) || !near(g, 140, 30) || !near(bl, 140, 30) {
		t.Fatalf("滚动条色=(%d,%d,%d)，应≈#8C8C8C", r, g, bl)
	}
	// 移出列：滚动条隐藏（同一位置不再是 140 灰）。
	tp := d.Node().BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: tp, PosRoot: tp, Time: now.Add(10 * time.Millisecond)})
	frame(t, c)
	img = c.Backing()
	if r, g, bl := pxRGB(img, bx, by); near(r, 140, 12) && near(g, 140, 12) && near(bl, 140, 12) {
		t.Fatalf("离开列后滚动条仍可见=(%d,%d,%d)", r, g, bl)
	}
}

// TestDatePickerCustomCircleCentered 官方 cellRender 圆圈 demo 形态：
// 圆圈与数字都必须居中（自定义内容 Flex 包裹 + 圆圈内显式居中）。
func TestDatePickerCustomCircleCentered(t *testing.T) {
	d := NewDatePicker()
	d.Value = time.Date(2026, 11, 21, 0, 0, 0, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	d.DateCellRender = func(date time.Time) ui.Widget {
		if date.Day() != 5 || date.Month() != time.November {
			return nil
		}
		return nodeFn(func(ctx *ui.BuildContext) *scene.Node {
			th := ctx.ThemeOr()
			st := scene.Stack()
			st.SetSize2(24, 24)
			st.Add(scene.Box(scene.BoxSpec{
				Border: scene.Stroke(th.Color.Primary, 1),
				Radius: 12,
			}).SetSize2(24, 24))
			l := text.LayoutText("5", ui.FontOf(th, th.Font.SizeBase), text.Options{})
			tv := scene.Text(scene.TextSpec{Src: "5", Layout: l, Color: th.Color.Text})
			tv.SetPositionKeepSize(true)
			tv.SetStackPosition(geom.Pt((24-l.Size.W)/2, (24-l.Size.H)/2))
			st.Add(tv)
			return st
		})
	}
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	img := c.Backing()
	wrap := dpFindLabel(c, "date-cell-render")
	if wrap == nil {
		t.Fatal("缺少 date-cell-render")
	}
	wb := wrap.BoundsInRoot()
	// 去掉 1px 主色圆环，只扫内部数字墨迹。
	inner := geom.RectXYWH(wb.Min.X+3, wb.Min.Y+3, wb.W()-6, wb.H()-6)
	ix0, iy0, ix1, iy1, _, ok := dpInkBox(img, inner, 120)
	if !ok {
		t.Fatal("圆圈内数字无墨迹（日期未显示）")
	}
	icx := (float32(ix0+ix1) / 2)
	icy := (float32(iy0+iy1) / 2)
	if dx := icx - wb.Center().X; dx < -1.5 || dx > 1.5 {
		t.Fatalf("圆圈数字水平中心 %.1f，应≈%.1f（Δ%.1f）", icx, wb.Center().X, dx)
	}
	if dy := icy - wb.Center().Y; dy < -1.5 || dy > 1.5 {
		t.Fatalf("圆圈数字垂直中心 %.1f，应≈%.1f（Δ%.1f）", icy, wb.Center().Y, dy)
	}
}

func TestDatePickerOKInsidePanel(t *testing.T) {
	d := NewDatePicker()
	d.ShowTime = true
	d.Value = time.Date(2026, 11, 18, 9, 30, 5, 0, time.Local)
	d.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local) }
	c, ctx := dpVisualRig(t, d)
	d.Show(ctx)
	frame(t, c)
	frame(t, c)
	panel := dpFindLabel(c, "date-panel")
	okBtn := dpFindLabel(c, "date-footer-ok")
	if panel == nil || okBtn == nil {
		t.Fatal("缺少面板/确定锚")
	}
	pb, ob := panel.BoundsInRoot(), okBtn.BoundsInRoot()
	if ob.W() < 30 {
		t.Fatalf("确定按钮宽=%.1f，应≥30（0 宽说明按布局前 Size 摆放）", ob.W())
	}
	if ob.Max.X > pb.Max.X-6 {
		t.Fatalf("确定按钮右缘=%.1f，应≤面板右缘-6（%.1f）", ob.Max.X, pb.Max.X-6)
	}
	if ob.Max.Y > pb.Max.Y-2 {
		t.Fatalf("确定按钮底缘=%.1f，应在面板内（%.1f）", ob.Max.Y, pb.Max.Y)
	}
}
