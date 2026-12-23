package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

type ddVisualPage struct {
	ctx   *ui.BuildContext
	child ui.Widget
}

func (p *ddVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	th := ctx.ThemeOr()
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Background)}).SetSize2(800, 600)
	n := p.child.Build(ctx)
	n.SetPositionKeepSize(true)
	n.SetStackPosition(geom.Pt(80, 80))
	box.Add(n)
	return box
}

func ddVisualOpen(t *testing.T, th *theme.Data, d *Dropdown) (*wg.Container, rasterBacking) {
	t.Helper()
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(800, 600)
	p := &ddVisualPage{child: d}
	c.MountWidget(p)
	frame(t, c)
	if p.ctx == nil {
		t.Fatal("未捕获 BuildContext")
	}
	d.Show(p.ctx)
	frame(t, c)
	frame(t, c)
	return c, c.Snapshot()
}

// TestDropdownVisualElevatedSelectedDanger 像素验证：面板 Elevated 底、
// 选中 PrimaryBg、危险 hover 红底白字（dark token 同键换值）。
func TestDropdownVisualElevatedSelectedDanger(t *testing.T) {
	for _, tc := range []struct {
		name string
		th   *theme.Data
	}{
		{"light", theme.Light()},
		{"dark", theme.Dark()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDropdown(NewButton("Trigger"),
				&MenuItem{Key: "a", Label: "Normal"},
				&MenuItem{Key: "s", Label: "Selected"},
				&MenuItem{Key: "c", Label: "Danger", Danger: true},
			)
			d.Trigger = []DropdownTrigger{DropdownClick}
			d.Selectable = true
			d.SelectedKeys = []string{"s"}
			c, img := ddVisualOpen(t, tc.th, d)
			panel := ddFind(c, "dropdown-menu").BoundsInRoot()
			rowA := ddRowByText(c.Overlay().Root(), "Normal").BoundsInRoot()
			rowS := ddRowByText(c.Overlay().Root(), "Selected").BoundsInRoot()
			rowC := ddRowByText(c.Overlay().Root(), "Danger").BoundsInRoot()
			// 行右侧留白区（避开文字）：面板底 / 选中底。
			sample := func(r geom.Rect) uint32 {
				return avPix(img, int(r.Max.X)-16, int(r.Center().Y))
			}
			if got := avPix(img, int(panel.Max.X)-6, int(panel.Center().Y)); got != avColor(tc.th.Color.Elevated) && got != avColor(tc.th.Color.PrimaryBg) {
				t.Fatalf("面板底像素=%08X，期望 Elevated/A↑ 之一", got)
			}
			if got := sample(rowA); got != avColor(tc.th.Color.Elevated) {
				t.Fatalf("普通行底=%08X，want Elevated %08X", got, avColor(tc.th.Color.Elevated))
			}
			if got := sample(rowS); got != avColor(tc.th.Color.PrimaryBg) {
				t.Fatalf("选中行底=%08X，want PrimaryBg %08X", got, avColor(tc.th.Color.PrimaryBg))
			}
			// 危险项 hover：行底转 Danger，文字转 OnPrimary(白)。
			ddMove(c, rowC.Center())
			frame(t, c)
			img = c.Snapshot()
			rowC = ddRowByText(c.Overlay().Root(), "Danger").BoundsInRoot()
			if got := sample(rowC); got != avColor(tc.th.Color.Danger) {
				t.Fatalf("danger hover 行底=%08X，want Danger %08X", got, avColor(tc.th.Color.Danger))
			}
			white := avColor(geom.RGBA(255, 255, 255))
			foundWhite := false
			for y := int(rowC.Min.Y) + 2; y < int(rowC.Max.Y)-2 && !foundWhite; y++ {
				inRow := img.Row(y)
				for x := int(rowC.Min.X); x < int(rowC.Max.X); x++ {
					if inRow[x] == white {
						foundWhite = true
						break
					}
				}
			}
			if !foundWhite {
				t.Fatal("danger hover 文字应为白色（OnPrimary），未找到纯白像素")
			}
			d.Close()
			frame(t, c)
		})
	}
}

// TestDropdownVisualArrowAndTextLCD 箭头像素（Elevated 凸出面板）与面板文字 LCD。
func TestDropdownVisualArrowAndTextLCD(t *testing.T) {
	th := theme.Light()
	d := NewDropdown(NewButton("Trigger"),
		&MenuItem{Key: "a", Label: "Arrow item"},
		&MenuItem{Key: "b", Label: "Second item"},
	)
	d.Trigger = []DropdownTrigger{DropdownClick}
	d.Arrow = true
	c, img := ddVisualOpen(t, th, d)
	arrow := ddFind(c, "dropdown-arrow").BoundsInRoot()
	want := avColor(th.Color.Elevated)
	found := false
	for y := int(arrow.Min.Y); y < int(arrow.Max.Y); y++ {
		for x := int(arrow.Min.X); x < int(arrow.Max.X); x++ {
			if avPix(img, x, y) == want {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("箭头区域内未找到 Elevated 像素 %08X（bounds=%v）", want, arrow)
	}
	// 面板文字 LCD：行文字墨迹内应有子像素彩边。
	row := ddRowByText(c.Overlay().Root(), "Arrow item").BoundsInRoot()
	ink, skew := 0, 0
	for y := int(row.Min.Y); y < int(row.Max.Y); y++ {
		for x := int(row.Min.X); x < int(row.Max.X); x++ {
			r, g, b := pxRGB(img, x, y)
			m := r
			if g > m {
				m = g
			}
			if b > m {
				m = b
			}
			if m < 180 {
				ink++
				if r != g || g != b {
					skew++
				}
			}
		}
	}
	if ink < 30 {
		t.Fatalf("菜单行文字墨迹过少 ink=%d", ink)
	}
	if skew == 0 {
		t.Fatal("菜单面板文字无子像素彩边（应走 LCD contents_opaque）")
	}
	d.Close()
	frame(t, c)
}

// TestDropdownButtonCompactShadowCorners Dropdown.Button 组合按钮硬阴影：
//   - 跟随分角圆角（右钮底影左下角直角延续到中缝，不被统一圆角削掉）；
//   - 左钮 loading（opacity .65）时右钮底影同倍率减淡，左右底影连成一体
//     （修复右侧 “...” 底投影相对左侧过重/断层）。
func TestDropdownButtonCompactShadowCorners(t *testing.T) {
	render := func(t *testing.T, loading bool) (*wg.Container, rasterBacking) {
		th := theme.Light()
		db := NewDropdownButton("加载", &MenuItem{Key: "1", Label: "项"})
		db.Type = TypePrimary
		db.Loading = loading
		opts := wg.DefaultOptions()
		opts.Theme = th
		c := wg.NewHeadless(opts)
		t.Cleanup(c.Close)
		c.Resize(400, 200)
		page := &ddVisualPage{child: db}
		c.MountWidget(page)
		frame(t, c)
		frame(t, c)
		return c, c.Snapshot()
	}
	blend := func(th *theme.Data, factor float64) [3]int {
		sh := th.Color.ControlOutline
		bg := th.Color.Background
		a := float64(sh.A) / 255.0 * factor
		b := func(s, bg uint8) int {
			return int(float64(s)*a + float64(bg)*(1-a) + 0.5)
		}
		return [3]int{b(sh.R, bg.R), b(sh.G, bg.G), b(sh.B, bg.B)}
	}
	check := func(t *testing.T, loading bool, leftFactor, rightFactor float64) {
		th := theme.Light()
		c, img := render(t, loading)
		left := ddFind(c, "button").BoundsInRoot()
		right := ddFind(c, "dropdown-trigger").BoundsInRoot()
		y := int(right.Max.Y) + 1 // 底影最后一行
		lx := int(left.Max.X) - 4 // 左钮贴中缝阴影
		rx := int(right.Min.X) + 2
		lr, lg, lb := pxRGB(img, lx, y)
		rr, rg, rb := pxRGB(img, rx, y)
		if abs3(rr-lr) > 6 || abs3(rg-lg) > 6 || abs3(rb-lb) > 6 {
			if leftFactor == rightFactor {
				t.Fatalf("左右底影不连续：left=(%d,%d,%d) right=(%d,%d,%d)", lr, lg, lb, rr, rg, rb)
			}
		}
		wantL := blend(th, leftFactor)
		if abs3(lr-wantL[0]) > 6 || abs3(lg-wantL[1]) > 6 || abs3(lb-wantL[2]) > 6 {
			t.Fatalf("左钮底影像素=(%d,%d,%d)，期望 ≈%v（factor=%.2f）", lr, lg, lb, wantL, leftFactor)
		}
		wantR := blend(th, rightFactor)
		if abs3(rr-wantR[0]) > 6 || abs3(rg-wantR[1]) > 6 || abs3(rb-wantR[2]) > 6 {
			t.Fatalf("右钮底影像素=(%d,%d,%d)，期望 ≈%v（factor=%.2f）", rr, rg, rb, wantR, rightFactor)
		}
	}
	t.Run("normal", func(t *testing.T) { check(t, false, 1, 1) })
	// antd loading 只给左钮 .65 opacity；右钮保持不透明，其底投影也是
	// 原始 0.1 alpha（不人为减淡；否则与官方加载态不一致）。
	t.Run("loading", func(t *testing.T) { check(t, true, 0.65, 1) })
}

// TestDropdownButtonLoadingSubpixelAligned 分数 y 位置下加载态 Dropdown.Button：
// 左钮（opacity 离屏层）与右钮（直接绘制）必须同一像素相位；底影两行左右
// 一致且亚像素底边保留蓝色调（不能被半透明二次预乘压成灰线）。
func TestDropdownButtonLoadingSubpixelAligned(t *testing.T) {
	th := theme.Light()
	db := NewDropdownButton("Submit", &MenuItem{Key: "1", Label: "项"})
	db.Type = TypePrimary
	db.Loading = true
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	defer c.Close()
	c.Resize(400, 100)
	page := &ddOffsetPage{child: db, x: 5, y: 8.55}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	img := c.Snapshot()
	left := ddFind(c, "button").BoundsInRoot()
	right := ddFind(c, "dropdown-trigger").BoundsInRoot()
	xL, xR := int(left.Center().X), int(right.Center().X)
	// 1) 左右按钮顶部/底部 AA 所在行一致。
	topL, botL := -1, -1
	topR, botR := -1, -1
	bgR, bgG, bgB := pxRGB(img, 2, 50)
	for y := 0; y < 90; y++ {
		r, g, b := pxRGB(img, xL, y)
		if abs3(r-bgR) > 2 || abs3(g-bgG) > 2 || abs3(b-bgB) > 2 {
			if topL < 0 {
				topL = y
			}
			botL = y
		}
		r, g, b = pxRGB(img, xR, y)
		if abs3(r-bgR) > 2 || abs3(g-bgG) > 2 || abs3(b-bgB) > 2 {
			if topR < 0 {
				topR = y
			}
			botR = y
		}
	}
	if topL != topR || botL != botR {
		t.Fatalf("加载态左右按钮纵向像素范围不一致：left=%d..%d right=%d..%d", topL, botL, topR, botR)
	}
	// 2) 底影行左右两侧都必须保留蓝色调：加载态左钮整层 opacity .65、
	// 右钮不透明（antd 语义），但亚像素底边均不能被半透明二次预乘压成
	// 中性灰线。
	for y := int(right.Max.Y) + 1; y <= int(right.Max.Y)+2; y++ {
		for _, x := range []int{xL, xR} {
			r, g, b := pxRGB(img, x, y)
			if r == bgR && g == bgG && b == bgB {
				continue
			}
			if !(b >= r && b > r+3) {
				t.Fatalf("y=%d x=%d 底影像素=%d,%d,%d 失去蓝色调（疑似二次预乘偏灰）", y, x, r, g, b)
			}
		}
	}
	// 加载态 left opacity .65 比右钮完整投影更淡（R 通道更接近背景）。
	lr, _, _ := pxRGB(img, xL, int(right.Max.Y)+1)
	rr, _, _ := pxRGB(img, xR, int(right.Max.Y)+1)
	if lr <= rr {
		t.Fatalf("加载态左钮底影应比右钮淡：leftR=%d rightR=%d", lr, rr)
	}
}

type ddOffsetPage struct {
	child ui.Widget
	x, y  float32
}

func (p *ddOffsetPage) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceSunken)}).SetSize2(400, 100)
	n := p.child.Build(ctx)
	n.SetPositionKeepSize(true)
	n.SetStackPosition(geom.Pt(p.x, p.y))
	box.Add(n)
	return box
}
