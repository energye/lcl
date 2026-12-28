package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Icon 视觉像素契约：三主题官方路径、双色主/次色、rotate 几何、spin 帧差、
// 自定义 Shape 多色、iconfont 多源覆盖、未知占位、明暗 currentColor。

type iconVisItem struct {
	w    ui.Widget
	x, y float32
}

type iconVisualPage struct {
	ui.Base
	items []iconVisItem
	w, h  int
}

func (p *iconVisualPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	for _, it := range p.items {
		n := it.w.Build(ctx)
		n.SetStackPosition(geom.Pt(it.x, it.y)).SetPositionKeepSize(true)
		st.Add(n)
	}
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface)}, st)
	root.SetSize2(float32(p.w), float32(p.h))
	return root
}

func iconSnapshot(t *testing.T, th *theme.Data, w, h int, items ...iconVisItem) rasterBacking {
	t.Helper()
	opts := wg.DefaultOptions()
	if th != nil {
		opts.Theme = th
	}
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(w, h)
	page := &iconVisualPage{items: items, w: w, h: h}
	c.MountWidget(page)
	frame(t, c)
	return c.Snapshot()
}

func iconNear(r, g, b int, want geom.Color, tol int) bool {
	return absInt(r-int(want.R)) <= tol && absInt(g-int(want.G)) <= tol && absInt(b-int(want.B)) <= tol
}

// iconCountNearWH 统计 (x0,y0,w,h) 盒内与目标色逐通道差 <= tol 的像素数。
func iconCountNearWH(img rasterBacking, x0, y0, w, h int, want geom.Color, tol int) int {
	n := 0
	for y := y0; y < y0+h && y < img.H(); y++ {
		if y < 0 {
			continue
		}
		row := img.Row(y)
		for x := x0; x < x0+w && x < img.W(); x++ {
			if x < 0 {
				continue
			}
			px := row[x]
			if iconNear(int((px>>16)&0xff), int((px>>8)&0xff), int(px&0xff), want, tol) {
				n++
			}
		}
	}
	return n
}

// iconCountNear 统计 (x0,y0,size,size) 盒内目标色像素数。
func iconCountNear(img rasterBacking, x0, y0, size int, want geom.Color, tol int) int {
	return iconCountNearWH(img, x0, y0, size, size, want, tol)
}

// iconInkBBox 返回盒内与背景色差 > tol 的像素包围盒（无墨迹返回空矩形）。
func iconInkBBox(img rasterBacking, x0, y0, size int, bg geom.Color, tol int) geom.Rect {
	box := geom.Rect{Min: geom.Pt(1e9, 1e9), Max: geom.Pt(-1e9, -1e9)}
	found := false
	for y := y0; y < y0+size && y < img.H(); y++ {
		if y < 0 {
			continue
		}
		row := img.Row(y)
		for x := x0; x < x0+size && x < img.W(); x++ {
			if x < 0 {
				continue
			}
			px := row[x]
			r, g, b := int((px>>16)&0xff), int((px>>8)&0xff), int(px&0xff)
			if !iconNear(r, g, b, bg, tol) {
				found = true
				fx, fy := float32(x), float32(y)
				if fx < box.Min.X {
					box.Min.X = fx
				}
				if fy < box.Min.Y {
					box.Min.Y = fy
				}
				if fx+1 > box.Max.X {
					box.Max.X = fx + 1
				}
				if fy+1 > box.Max.Y {
					box.Max.Y = fy + 1
				}
			}
		}
	}
	if !found {
		return geom.ZeroRect
	}
	return box
}

// TestIconVisualThemes 官方 Outlined/Filled/TwoTone 路径渲染与双色默认色
// （#1677ff / #e6f4ff），无橙块占位。
func TestIconVisualThemes(t *testing.T) {
	th := theme.Default()
	primary := geom.Hex(0x1677ff)
	secondary := geom.Hex(0xe6f4ff)
	img := iconSnapshot(t, th, 160, 56,
		iconVisItem{&Icon{Name: "star", Theme: IconOutlined, Size: 40, Color: primary}, 8, 8},
		iconVisItem{&Icon{Name: "star", Theme: IconFilled, Size: 40, Color: primary}, 56, 8},
		iconVisItem{&Icon{Name: "star", Theme: IconTwoTone, Size: 40}, 104, 8},
	)
	// outlined：仅 currentColor 墨迹（secondary 是主色 10% 淡色，AA 边混色
	// 会落入其容差，故以“twotone 次色实心区显著更多”判别）。
	outPrim := iconCountNear(img, 8, 8, 40, primary, 24)
	if outPrim < 20 {
		t.Fatalf("star outlined 主色像素 = %d，期望 ≥20", outPrim)
	}
	outSec := iconCountNear(img, 8, 8, 40, secondary, 24)
	// filled：实心（主色像素显著多于 outlined）。
	filledPrim := iconCountNear(img, 56, 8, 40, primary, 24)
	if filledPrim <= outPrim {
		t.Fatalf("star filled 主色像素 %d 应 > outlined %d", filledPrim, outPrim)
	}
	// twotone：默认全局主/次色都在，次色实心区显著高于 outlined 的 AA 残留。
	twoPrim := iconCountNear(img, 104, 8, 40, primary, 24)
	twoSec := iconCountNear(img, 104, 8, 40, secondary, 24)
	if twoPrim < 20 {
		t.Fatalf("star twotone 默认主色像素 = %d，期望 ≥20", twoPrim)
	}
	if twoSec < outSec*2+20 {
		t.Fatalf("star twotone 默认次色像素 = %d，期望显著 > outlined AA 残留 %d", twoSec, outSec)
	}
	// 自定义明显次色（避开淡色 AA 歧义）：次色区域像素 > 20。
	imgAlt := iconSnapshot(t,
		theme.Default(), 56, 56,
		iconVisItem{&Icon{Name: "star", Theme: IconTwoTone, Size: 40, TwoToneColor: []geom.Color{geom.Hex(0x1677ff), geom.Hex(0x123456)}}, 8, 8},
	)
	if n := iconCountNear(imgAlt, 8, 8, 40, geom.Hex(0x123456), 12); n < 20 {
		t.Fatalf("star twotone 自定义次色像素 = %d，期望 ≥20", n)
	}
	// 未知图标/未知主题：橙块占位（250,173,20）。
	orange := geom.RGBA(250, 173, 20)
	img2 := iconSnapshot(t, th, 120, 56,
		iconVisItem{&Icon{Name: "not-exists", Size: 24}, 8, 8},
		iconVisItem{&Icon{Name: "plus", Theme: IconFilled, Size: 24}, 48, 8},
	)
	if n := iconCountNear(img2, 8, 8, 24, orange, 8); n < 400 {
		t.Fatalf("未知图标橙块像素 = %d，期望填满 24²", n)
	}
	if n := iconCountNear(img2, 48, 8, 24, orange, 8); n < 400 {
		t.Fatalf("无官方 Filled 主题（plus）应橙块占位，got %d", n)
	}
}

// TestIconVisualTwoTonePerIcon 官方 two-tone demo 三色：
// Smile 默认、Heart #eb2f96/#fff0f6、CheckCircle #52c41a/#f6ffed。
func TestIconVisualTwoTonePerIcon(t *testing.T) {
	orig := GetTwoToneColor()
	defer func() { SetTwoToneColor(orig...) }()
	SetTwoToneColor(geom.Hex(0x1677ff))

	th := theme.Default()
	img := iconSnapshot(t, th, 180, 56,
		iconVisItem{&Icon{Name: "smile", Theme: IconTwoTone, Size: 40}, 8, 8},
		iconVisItem{&Icon{Name: "heart", Theme: IconTwoTone, Size: 40, TwoToneColor: []geom.Color{geom.Hex(0xeb2f96)}}, 64, 8},
		iconVisItem{&Icon{Name: "check-circle", Theme: IconTwoTone, Size: 40, TwoToneColor: []geom.Color{geom.Hex(0x52c41a)}}, 120, 8},
	)
	pinkP, pinkS := geom.Hex(0xeb2f96), geom.Hex(0xfff0f6)
	greenP, greenS := geom.Hex(0x52c41a), geom.Hex(0xf6ffed)
	if iconCountNear(img, 8, 8, 40, geom.Hex(0x1677ff), 24) < 20 ||
		iconCountNear(img, 8, 8, 40, geom.Hex(0xe6f4ff), 24) < 20 {
		t.Fatalf("smile 默认双色缺失：主=%d 次=%d",
			iconCountNear(img, 8, 8, 40, geom.Hex(0x1677ff), 24),
			iconCountNear(img, 8, 8, 40, geom.Hex(0xe6f4ff), 24))
	}
	if iconCountNear(img, 64, 8, 40, pinkP, 24) < 20 || iconCountNear(img, 64, 8, 40, pinkS, 24) < 20 {
		t.Fatalf("heart #eb2f96/#fff0f6 缺失：主=%d 次=%d",
			iconCountNear(img, 64, 8, 40, pinkP, 24),
			iconCountNear(img, 64, 8, 40, pinkS, 24))
	}
	if iconCountNear(img, 120, 8, 40, greenP, 24) < 20 || iconCountNear(img, 120, 8, 40, greenS, 24) < 20 {
		t.Fatalf("check-circle #52c41a/#f6ffed 缺失：主=%d 次=%d",
			iconCountNear(img, 120, 8, 40, greenP, 24),
			iconCountNear(img, 120, 8, 40, greenS, 24))
	}

	// 全局 set 双色影响未指定 per-icon 的 TwoTone 图标。
	SetTwoToneColor(geom.Hex(0xeb2f96), geom.Hex(0x123456))
	img2 := iconSnapshot(t, th, 100, 56, iconVisItem{&Icon{Name: "smile", Theme: IconTwoTone, Size: 40}, 8, 8})
	if iconCountNear(img2, 8, 8, 40, geom.Hex(0xeb2f96), 24) < 20 ||
		iconCountNear(img2, 8, 8, 40, geom.Hex(0x123456), 24) < 20 {
		t.Fatalf("全局双色未生效：主=%d 次=%d",
			iconCountNear(img2, 8, 8, 40, geom.Hex(0xeb2f96), 24),
			iconCountNear(img2, 8, 8, 40, geom.Hex(0x123456), 24))
	}
}

// TestIconVisualRotate rotate 90° 绕中心旋转：right 图标横 → 竖，中心不变。
func TestIconVisualRotate(t *testing.T) {
	th := theme.Default()
	bg := th.Color.Surface
	img := iconSnapshot(t, th, 120, 56,
		iconVisItem{&Icon{Name: "minus", Size: 40}, 8, 8},
		iconVisItem{&Icon{Name: "minus", Size: 40, Rotate: 90}, 64, 8},
	)
	b0 := iconInkBBox(img, 8, 8, 40, bg, 60)
	b90 := iconInkBBox(img, 64, 8, 40, bg, 60)
	if b0.IsEmpty() || b90.IsEmpty() {
		t.Fatalf("rotate 墨迹为空：0°=%+v 90°=%+v", b0, b90)
	}
	if !(b0.W() > b0.H()*1.3) {
		t.Fatalf("minus 0° 墨迹 %.1f×%.1f 应横宽", b0.W(), b0.H())
	}
	if !(b90.H() > b90.W()*1.3) {
		t.Fatalf("minus 90° 墨迹 %.1f×%.1f 应竖高", b90.W(), b90.H())
	}
	c0 := b0.Center()
	c90 := b90.Center()
	if iconAbsInt(int((c0.X-8)*2)-40) > 4 || iconAbsInt(int((c0.Y-8)*2)-40) > 4 ||
		iconAbsInt(int((c90.X-64)*2)-40) > 4 || iconAbsInt(int((c90.Y-8)*2)-40) > 4 {
		t.Fatalf("旋转中心漂移：0°=%+v 90°=%+v（期望盒中心 8+20 / 64+20）", c0, c90)
	}
}

func iconAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestIconVisualSpin loading 名自动旋转（无 Spin）帧差；WG_FREEZE_SPIN 冻结确定性。
func TestIconVisualSpin(t *testing.T) {
	oldFrozen := spinFrozen
	defer func() { spinFrozen = oldFrozen }()

	// 非冻结：睡 250ms 后下一帧墨迹应变化（120° 相位差）。
	spinFrozen = false
	th := theme.Default()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(100, 100)
	page := &iconVisualPage{items: []iconVisItem{{&Icon{Name: "loading", Size: 56}, 8, 8}}, w: 100, h: 100}
	c.MountWidget(page)
	frame(t, c)
	img0 := c.Snapshot()
	time.Sleep(250 * time.Millisecond)
	frame(t, c)
	img1 := c.Snapshot()
	changed := 0
	for y := 8; y < 64; y++ {
		row0, row1 := img0.Row(y), img1.Row(y)
		for x := 8; x < 64; x++ {
			if row0[x] != row1[x] {
				changed++
			}
		}
	}
	if changed < 20 {
		t.Fatalf("loading 自动旋转 250ms 后变化像素 = %d，期望 ≥20（应持续旋转）", changed)
	}

	// 冻结：同相位，跨时间逐像素一致。
	spinFrozen = true
	c2 := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c2.Close)
	c2.Resize(100, 100)
	c2.MountWidget(&iconVisualPage{items: []iconVisItem{{&Icon{Name: "loading", Size: 56}, 8, 8}}, w: 100, h: 100})
	frame(t, c2)
	f0 := c2.Snapshot()
	time.Sleep(120 * time.Millisecond)
	frame(t, c2)
	f1 := c2.Snapshot()
	for y := 8; y < 64; y++ {
		r0, r1 := f0.Row(y), f1.Row(y)
		for x := 8; x < 64; x++ {
			if r0[x] != r1[x] {
				t.Fatalf("WG_FREEZE_SPIN 冻结后像素变化 at (%d,%d)", x, y)
			}
		}
	}
	_ = th
}

// TestIconVisualCustomShape 自定义 Shape：固定色 + currentColor 多色；viewBox 缩放。
func TestIconVisualCustomShape(t *testing.T) {
	th := theme.Default()
	red := geom.Hex(0xff0000)
	blue := geom.Hex(0x0000ff)
	shape := &IconShape{Paths: []IconPath{
		{D: "M0 0H512V1024H0Z", Fill: red},
		{D: "M512 0H1024V1024H512Z"},
	}}
	img := iconSnapshot(t, th, 64, 64, iconVisItem{&Icon{Name: "not-exists", Custom: shape, Size: 48, Color: blue}, 8, 8})
	leftRed := iconCountNearWH(img, 8, 8, 24, 48, red, 8)
	rightBlue := iconCountNearWH(img, 32, 8, 24, 48, blue, 8)
	if leftRed < 1050 || rightBlue < 1050 {
		t.Fatalf("自定义 Shape 多色 = 红 %d / 蓝 %d，期望各 ≈1152", leftRed, rightBlue)
	}
}

// TestIconVisualIconfont iconfont 多源覆盖（后者胜出）、Shape 优先、Color currentColor。
func TestIconVisualIconfont(t *testing.T) {
	th := theme.Default()
	left := IconShape{Paths: []IconPath{{D: "M0 0H512V1024H0Z"}}}
	full := IconShape{Paths: []IconPath{{D: "M0 0H1024V1024H0Z"}}}
	sources := []IconfontSource{
		{ScriptURL: "a.js", Symbols: map[string]IconShape{"icon-shop": left}},
		{ScriptURL: "b.js", Symbols: map[string]IconShape{"icon-shop": full}},
	}
	blue := geom.RGBA(0x18, 0x77, 0xf2) // 官方 facebook 色 #1877F2
	img := iconSnapshot(t, th, 90, 56,
		iconVisItem{&Iconfont{Type: "icon-shop", Sources: sources, Size: 36, Color: blue}, 8, 8},
		iconVisItem{&Iconfont{Type: "icon-missing", Sources: sources, Size: 36}, 52, 8},
	)
	if n := iconCountNear(img, 8, 8, 36, blue, 8); n < 1100 {
		t.Fatalf("iconfont 后者覆盖应填满 36²(1296)，got %d", n)
	}
	// Shape（children）优先于 type：覆盖为蓝。
	img2 := iconSnapshot(t, th, 64, 64, iconVisItem{&Iconfont{
		Type: "icon-shop", Sources: sources, Shape: &IconShape{Paths: []IconPath{{D: "M0 0H1024V1024H0Z"}}},
		Size: 32, Color: geom.Hex(0x0000ff),
	}, 8, 8})
	if n := iconCountNear(img2, 8, 8, 32, geom.Hex(0x0000ff), 8); n < 850 {
		t.Fatalf("iconfont Shape 优先应填满 32²(1024)，got %d", n)
	}
	// 缺失 type 橙块占位。
	orange := geom.RGBA(250, 173, 20)
	if n := iconCountNear(img, 52, 8, 36, orange, 8); n < 900 {
		t.Fatalf("iconfont 未解析 type 应橙块占位，got %d", n)
	}
}

// TestIconVisualCurrentColor 明暗主题：Color 零值取主题 Text（currentColor）。
func TestIconVisualCurrentColor(t *testing.T) {
	for _, th := range []*theme.Data{theme.Default(), theme.Dark()} {
		img := iconSnapshot(t, th, 64, 64, iconVisItem{&Icon{Name: "star", Size: 40}, 8, 8})
		if n := iconCountNear(img, 8, 8, 40, th.Color.Text, 24); n < 20 {
			t.Fatalf("%s 主题 currentColor 像素 = %d（期望 Text %#v），至少 20", th.Name, n, th.Color.Text)
		}
	}
}
