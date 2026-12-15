package wg

// HiDPI 物理 backing 契约（tasks/hidpi-device-scale T4）：
//   - 细线：设备缩放 S 下占 max(1,round(S)) 个整物理行、行内实色、相邻行
//     无 AA 残行（WPF SnapsToDevicePixels 等价，scene.HairlineSize）；
//   - 文字：物理字高 ≈ S×（掩版按物理字号栅格，位置随矩阵 ×S，防双缩放）；
//   - 命中：DIP 注入坐标在 S≠1 下命中同一场景目标，且设备墨迹 = DIP×S；
//   - 滚动：S≠1 禁用 blit（每帧整屏伤害），且开/关 blit 逐字节相等；
//   - 后端：DrawScaled(scale=1) 与 Draw 逐位一致（S=1 零变化契约）。

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/software"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// hidpiHairlinePage 是细线页：白块(分数高度) + 黑色 1px Divider + 白块。
// 分数布局坐标保证 hairline 吸附路径真实生效（21.7 非整数行）。
type hidpiHairlinePage struct{}

func (hidpiHairlinePage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	top := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 255, 255))})
	top.SetHeight(21.7)
	top.SetFillWidth(true)
	col.Add(top)
	d := widgets.NewDivider()
	d.Color = geom.RGBA(0, 0, 0)
	col.Add(d.Build(ctx))
	bottom := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 255, 255))})
	bottom.SetHeight(80)
	bottom.SetFillWidth(true)
	col.Add(bottom)
	return col
}

// inkRows 返回 [y0,y1) 行范围内"中心横带存在暗像素"的行号。
func inkRows(t *testing.T, b *raster.Backing, x0, x1, y0, y1 int) []int {
	t.Helper()
	var out []int
	if x0 < 0 {
		x0 = 0
	}
	if x1 > b.W() {
		x1 = b.W()
	}
	for y := y0; y < y1; y++ {
		if y < 0 || y >= b.H() {
			continue
		}
		row := b.Row(y)
		dark := false
		for x := x0; x < x1; x++ {
			v := row[x]
			r := int((v >> 16) & 0xFF)
			g := int((v >> 8) & 0xFF)
			bb := int(v & 0xFF)
			if r < 128 && g < 128 && bb < 128 {
				dark = true
				break
			}
		}
		if dark {
			out = append(out, y)
		}
	}
	return out
}

// TestDeviceScaleHairlineRows 锁定细线物理厚度契约：
// 1px 线在 S 下占 max(1,round(S)) 个整物理行，行内实色、邻行无残墨。
func TestDeviceScaleHairlineRows(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		t.Run(fmt.Sprintf("scale%.2f", scale), func(t *testing.T) {
			opts := DefaultOptions()
			opts.Scale = scale
			c := NewHeadless(opts)
			defer c.Close()
			c.Resize(400, 300)
			c.MountWidget(hidpiHairlinePage{})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			var line *scene.Node
			c.Walk(func(n *scene.Node) bool {
				if n.HitSpec().Label == "divider" {
					line = n
					return false
				}
				return true
			})
			if line == nil {
				t.Fatal("未找到 divider 节点")
			}
			b := c.Snapshot()
			if b == nil {
				t.Fatal("无合成缓冲")
			}
			// 设备空间的线带：DIP bounds ×S，外扩 3px 找墨迹行。
			bnd := line.BoundsInRoot()
			devTop := int(math.Floor(float64(bnd.Min.Y*scale))) - 3
			devBot := int(math.Ceil(float64(bnd.Max.Y*scale))) + 3
			x0 := int(bnd.Min.X*scale) + 10
			x1 := int(bnd.Max.X*scale) - 10
			rows := inkRows(t, b, x0, x1, devTop, devBot)
			want := int(math.Round(float64(1 * scale)))
			if want < 1 {
				want = 1
			}
			if len(rows) != want {
				t.Fatalf("S=%v 线墨行数=%d（%v），期望 %d", scale, len(rows), rows, want)
			}
			// 行内实色：中心像素必须是纯黑（容差 4，1/64 栅格量化残差）。
			for _, y := range rows {
				v := b.Row(y)[(x0+x1)/2]
				r := int((v >> 16) & 0xFF)
				g := int((v >> 8) & 0xFF)
				bb := int(v & 0xFF)
				if r > 4 || g > 4 || bb > 4 {
					t.Fatalf("S=%v 行 %d 非实色 rgb=(%d,%d,%d)", scale, y, r, g, bb)
				}
			}
			// 相邻行无 AA 残墨：上行/下行必须是背景级亮度。
			for _, y := range []int{rows[0] - 1, rows[len(rows)-1] + 1} {
				if y < 0 || y >= b.H() {
					continue
				}
				v := b.Row(y)[(x0+x1)/2]
				r := int((v >> 16) & 0xFF)
				if r < 200 {
					t.Fatalf("S=%v 邻行 %d 有 AA 残墨 r=%d（应为背景 ~245）", scale, y, r)
				}
			}
		})
	}
}

// hidpiTextPage 是白底 + 单行黑色文字页（固定 DIP 位置，度量物理字高）。
type hidpiTextPage struct{}

func (hidpiTextPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 255, 255))})
	box.SetHeight(80)
	box.SetFillWidth(true)
	box.SetPadding(geom.InLTRB(20, 20, 0, 0))
	font := text.DefaultFont(20)
	lay := text.LayoutText("Hg中", font, text.Options{})
	box.Add(scene.Text(scene.TextSpec{Src: "Hg中", Layout: lay, Color: geom.RGBA(0, 0, 0), LayoutFont: font}))
	col.Add(box)
	return col
}

// textInkBox 返回文字节点周围扩展带内的墨迹包围盒（设备像素）。
func textInkBox(t *testing.T, b *raster.Backing, bnd geom.Rect, scale float32) (top, h int, ok bool) {
	t.Helper()
	dev := geom.RectLTRB(bnd.Min.X*scale, bnd.Min.Y*scale, bnd.Max.X*scale, bnd.Max.Y*scale)
	x0 := int(dev.Min.X) - 2
	x1 := int(math.Ceil(float64(dev.Max.X))) + 2
	y0 := int(dev.Min.Y) - 2
	y1 := int(math.Ceil(float64(dev.Max.Y))) + 2
	rows := inkRows(t, b, x0, x1, y0, y1)
	if len(rows) == 0 {
		return 0, 0, false
	}
	return rows[0], rows[len(rows)-1] - rows[0] + 1, true
}

// TestDeviceScaleTextPhysicalSize 锁定文字防双缩放：S 下物理字高 ≈ S×DIP
// 字高、墨迹顶部位置随布局 ×S（掩版按 sizePx=Font.Size×S 栅格）。
func TestDeviceScaleTextPhysicalSize(t *testing.T) {
	measure := func(scale float32) (top, h int, bnd geom.Rect, ok bool) {
		opts := DefaultOptions()
		opts.Scale = scale
		c := NewHeadless(opts)
		defer c.Close()
		c.Resize(400, 300)
		c.MountWidget(hidpiTextPage{})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var tn *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if sp := n.Text(); sp != nil && sp.Src == "Hg中" {
				tn = n
				return false
			}
			return true
		})
		if tn == nil {
			t.Fatal("未找到文字节点")
		}
		b := c.Snapshot()
		if b == nil {
			t.Fatal("无合成缓冲")
		}
		top, h, ok = textInkBox(t, b, tn.BoundsInRoot(), scale)
		return top, h, tn.BoundsInRoot(), ok
	}
	top1, h1, _, ok1 := measure(1)
	if !ok1 || h1 == 0 {
		t.Skip("无平台字形后端（非 Windows 或 DirectWrite 不可用）")
	}
	top15, h15, _, ok15 := measure(1.5)
	if !ok15 {
		t.Fatal("S=1.5 无文字墨迹（文字未随缩放绘制？）")
	}
	if d := math.Abs(float64(h15) - 1.5*float64(h1)); d > 2 {
		t.Fatalf("S=1.5 物理字高 %d，期望 ≈1.5×%d=%.1f（Δ≤2）", h15, h1, 1.5*float64(h1))
	}
	if d := math.Abs(float64(top15) - 1.5*float64(top1)); d > 2 {
		t.Fatalf("S=1.5 墨迹顶部 %d，期望 ≈1.5×%d=%.1f（Δ≤2）", top15, top1, 1.5*float64(top1))
	}
}

// hidpiShadowTextPage 是记录 BuildContext 的页面（消息浮层回归用）。
type hidpiShadowTextPage struct {
	ctx *ui.BuildContext
}

func (p *hidpiShadowTextPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	col := scene.Flex(scene.Vertical, 0)
	spacer := scene.Box(scene.BoxSpec{})
	spacer.SetSize2(200, 120)
	col.Add(spacer)
	return col
}

// TestDeviceScaleTextInsidePaddedGroup 锁定"滤镜离屏组（pad>0）内文字的
// 层内落点"：真实场景 = 消息浮层（圆角+模糊阴影，ReasonFilter 层）。
//
// 回归背景：S=1 时 Draw 与文字通道必须共用同一个 OffsetBy 视图；曾经把
// 偏移只并进后端绘制路径，文字漏掉层设备偏移（消息文字整体上移 pad 行）。
// 判据：文字墨迹必须落在浮层盒内（暗色主题下浮层与页面黑底可分）。
func TestDeviceScaleTextInsidePaddedGroup(t *testing.T) {
	for _, scale := range []float32{1, 1.25} {
		t.Run(fmt.Sprintf("scale%.2f", scale), func(t *testing.T) {
			opts := DefaultOptions()
			opts.Theme = theme.Dark()
			opts.Background = theme.Dark().Color.Background
			opts.Scale = scale
			c := NewHeadless(opts)
			defer c.Close()
			c.Resize(1080, 1100)
			p := &hidpiShadowTextPage{}
			c.MountWidget(p)
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			m := &widgets.Message{Text: "信息提示", Duration: time.Hour}
			m.Show(p.ctx)
			for i := 0; i < 8; i++ {
				c.TickTime(time.Now().Add(time.Duration(i) * 20 * time.Millisecond))
				if _, err := c.FrameOnce(); err != nil {
					t.Fatal(err)
				}
			}
			var msg *scene.Node
			c.Walk(func(n *scene.Node) bool {
				if n.HitSpec().Label == "message" {
					msg = n
					return false
				}
				return true
			})
			if msg == nil {
				t.Fatal("未找到消息浮层节点")
			}
			bb := msg.BoundsInRoot()
			b := c.Snapshot()
			if b == nil {
				t.Fatal("无合成缓冲")
			}
			boxTop := float32(int(math.Floor(float64(bb.Min.Y * scale))))
			boxBottom := float32(int(math.Ceil(float64(bb.Max.Y * scale))))
			x0 := int(bb.Min.X*scale) + 2
			x1 := int(math.Ceil(float64(bb.Max.X*scale))) - 2
			// 暗色主题：页面/浮层底都近黑，文字是亮灰——按"亮像素行"找墨迹。
			brightRows := func(y0, y1 int) []int {
				var out []int
				for y := y0; y < y1; y++ {
					if y < 0 || y >= b.H() {
						continue
					}
					row := b.Row(y)
					hit := false
					for x := x0; x < x1 && x < b.W(); x++ {
						if x < 0 {
							continue
						}
						if (row[x]>>16)&0xFF > 150 && (row[x]>>8)&0xFF > 150 {
							hit = true
							break
						}
					}
					if hit {
						out = append(out, y)
					}
				}
				return out
			}
			// 宽扫描（±60）：错位墨迹在盒外，窄带会被误判"无字形后端"。
			rows := brightRows(int(boxTop)-60, int(boxBottom)+60)
			if len(rows) == 0 {
				t.Skip("无平台字形后端")
			}
			top := float32(rows[0])
			bottom := float32(rows[len(rows)-1] + 1)
			if top <= boxTop+2 || bottom >= boxBottom-2 {
				t.Fatalf("S=%v 消息文字墨迹 [%.0f,%.0f) 越出浮层盒 (%.0f,%.0f)——层内落点偏移缺失？",
					scale, top, bottom, boxTop, boxBottom)
			}
		})
	}
}

// hidpiHitPage 是 Stack 定位的红色命中块（DIP 点击计数）。
type hidpiHitPage struct {
	clicks *int
}

func (p hidpiHitPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	st.SetSize2(300, 200)
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(220, 30, 30))})
	box.SetSize2(40, 30)
	box.SetStackPosition(geom.Pt(50.3, 40.7)).SetPositionKeepSize(true)
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "hidpi-hit", Cursor: scene.CursorPointer})
	clicks := p.clicks
	if ctx.Input != nil {
		ctx.Input.Set(box, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if ev.Kind == input.PointerDown {
				*clicks++
			}
			return true
		}})
	}
	st.Add(box)
	return st
}

// redBBox 返回红色像素包围盒（设备像素）。
func redBBox(b *raster.Backing) (geom.Rect, bool) {
	minX, minY, maxX, maxY := b.W(), b.H(), -1, -1
	for y := 0; y < b.H(); y++ {
		row := b.Row(y)
		for x := 0; x < b.W(); x++ {
			v := row[x]
			r := int((v >> 16) & 0xFF)
			g := int((v >> 8) & 0xFF)
			bb := int(v & 0xFF)
			if r > 180 && g < 80 && bb < 80 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < 0 {
		return geom.ZeroRect, false
	}
	return geom.RectLTRB(float32(minX), float32(minY), float32(maxX+1), float32(maxY+1)), true
}

// TestDeviceScaleHitAndGeometry 锁定 DIP 命中 + 设备几何：
// 点击注入是 DIP（场景坐标），设备墨迹 = DIP bounds×S（±2px 取整/AA）。
func TestDeviceScaleHitAndGeometry(t *testing.T) {
	for _, scale := range []float32{1, 1.25} {
		t.Run(fmt.Sprintf("scale%.2f", scale), func(t *testing.T) {
			clicks := 0
			opts := DefaultOptions()
			opts.Scale = scale
			c := NewHeadless(opts)
			defer c.Close()
			c.Resize(400, 300)
			c.MountWidget(hidpiHitPage{clicks: &clicks})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			var box *scene.Node
			c.Walk(func(n *scene.Node) bool {
				if n.HitSpec().Label == "hidpi-hit" {
					box = n
					return false
				}
				return true
			})
			if box == nil {
				t.Fatal("未找到命中块")
			}
			bnd := box.BoundsInRoot()
			// DIP 点击：中心命中同一目标（输入层在 DIP，与 S 无关）。
			pt := bnd.Center()
			c.PushEvent(&input.PointerEvent{
				Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse,
				Buttons: input.ButtonLeft, ClickCount: 1, Pos: pt, PosRoot: pt, Time: time.Now(),
			})
			c.PushEvent(&input.PointerEvent{
				Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse,
				Buttons: input.ButtonLeft, Pos: pt, PosRoot: pt, Time: time.Now(),
			})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			if clicks != 1 {
				t.Fatalf("S=%v DIP 中心点击命中 %d 次，期望 1", scale, clicks)
			}
			b := c.Snapshot()
			rect, ok := redBBox(b)
			if !ok {
				t.Fatal("未找到红色墨迹")
			}
			wantMinX := bnd.Min.X * scale
			wantMinY := bnd.Min.Y * scale
			wantMaxX := bnd.Max.X * scale
			wantMaxY := bnd.Max.Y * scale
			tol := float32(2)
			if math.Abs(float64(rect.Min.X-wantMinX)) > float64(tol) ||
				math.Abs(float64(rect.Min.Y-wantMinY)) > float64(tol) ||
				math.Abs(float64(rect.Max.X-wantMaxX)) > float64(tol) ||
				math.Abs(float64(rect.Max.Y-wantMaxY)) > float64(tol) {
				t.Fatalf("S=%v 设备墨迹 %v 与 DIP×S %v 不符（±2）", scale, rect,
					geom.RectLTRB(wantMinX, wantMinY, wantMaxX, wantMaxY))
			}
		})
	}
}

// TestDeviceScaleScrollNoBlit 锁定 S≠1 滚动正确性：
//  1. 纯滚动帧 blit 必须禁用——每帧 damage 覆盖整块物理 backing；
//  2. 开/关 blit 的整帧序列逐字节相等（不存在缩放下错位的 blit 路径）。
func TestDeviceScaleScrollNoBlit(t *testing.T) {
	const scale = 1.25
	run := func(disableBlit bool) ([][]byte, []float32) {
		opts := DefaultOptions()
		opts.Scale = scale
		c := NewHeadless(opts)
		defer c.Close()
		c.Resize(400, 300)
		c.disableScrollBlit = disableBlit
		s := &widgets.Scroll{Axis: scene.Vertical, Width: 300, Height: 200,
			Child: blitStripes{rows: 30, h: 40, w: 280, base: 40}}
		c.MountWidget(&ipPage{child: s})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		var damages []float32
		pt := geom.Pt(80, 60)
		for i := 0; i < 6; i++ {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, 40), Time: time.Now()})
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			if !st.Presented {
				t.Fatalf("第 %d 个滚动帧未提交", i)
			}
			damages = append(damages, st.DamageArea)
			frames = append(frames, backingBytes(c.Backing()))
		}
		return frames, damages
	}
	withBlit, damages := run(false)
	noBlit, _ := run(true)
	// 视口物理面积（300×200 DIP × S²）；S≠1 时滚动帧必须整视口重绘，
	// blit 帧的伤害只剩"新暴露边条 + 滚动条带"（约占视口一小部分）。
	view := float32(300 * 200 * scale * scale)
	for i, d := range damages {
		if d < view*0.9 {
			t.Fatalf("第 %d 个滚动帧 damage=%.0f < 0.9×视口 %.0f（blit 未被禁用？）", i, d, view)
		}
	}
	if len(withBlit) != len(noBlit) {
		t.Fatalf("帧数不一致 %d vs %d", len(withBlit), len(noBlit))
	}
	for i := range withBlit {
		a, b := withBlit[i], noBlit[i]
		if len(a) != len(b) {
			t.Fatalf("第 %d 帧字节数不一致", i)
		}
		for j := range a {
			if a[j] != b[j] {
				t.Fatalf("第 %d 帧 blit 开/关不一致（首差 @%d）", i, j)
			}
		}
	}
}

// TestDrawScaledIdentityEqualsDraw 锁定 S=1 零变化：软件后端 DrawScaled(1)
// 与 Draw 逐位一致（含路径/描边/裁剪/渐变），且缩放回放的几何按 S 映射。
func TestDrawScaledIdentityEqualsDraw(t *testing.T) {
	be := software.New(software.Options{})
	dl := render.NewDisplayList(32)
	rec := render.NewRecorder(dl)
	rec.FillRect(geom.RectXYWH(4, 4, 30.4, 20.8), render.Fill(geom.RGBA(30, 120, 220)))
	rec.FillRRect(geom.RectXYWH(8, 30, 40, 18), 6, render.Fill(geom.RGBA(220, 30, 30)))
	rec.Save()
	rec.ClipRRect(geom.RectXYWH(0, 0, 60, 60), 10)
	rec.DrawLine(2, 50, 58, 50, render.Stroke(geom.RGBA(0, 0, 0), 2))
	rec.FillPath(render.NewPath().AddOval(geom.RectXYWH(20, 8, 24, 24)),
		render.FillWith(render.NewLinearGradient(geom.Pt(20, 8), geom.Pt(44, 32),
			render.Stop{Offset: 0, Color: geom.RGBA(0, 0, 0)},
			render.Stop{Offset: 1, Color: geom.RGBA(255, 255, 255)})))
	rec.Restore()
	frozen := rec.Finish()

	a := raster.NewBacking(120, 80)
	b := raster.NewBacking(120, 80)
	if a == nil || b == nil {
		t.Fatal("缓冲分配失败")
	}
	st1 := be.Draw(a, frozen, a.Bounds())
	st2 := be.DrawScaled(b, frozen, b.Bounds(), 1, 0, 0)
	if st1.Ops != st2.Ops || st1.Degraded != st2.Degraded {
		t.Fatalf("统计不一致 Draw=%+v DrawScaled=%+v", st1, st2)
	}
	pa, pb := a.Pix(), b.Pix()
	for i := range pa {
		if pa[i] != pb[i] {
			t.Fatalf("S=1 DrawScaled 与 Draw 不一致（首差 @%d: %08x vs %08x）", i, pa[i], pb[i])
		}
	}

	// 几何契约：S=1.25 时设备墨迹 = DIP×S（独立 DL 只含一块矩形）。
	dl2 := render.NewDisplayList(4)
	rec2 := render.NewRecorder(dl2)
	rec2.FillRect(geom.RectXYWH(4, 4, 30.4, 20.8), render.Fill(geom.RGBA(30, 120, 220)))
	frozen2 := rec2.Finish()
	scaled := raster.NewBacking(120, 80)
	be.DrawScaled(scaled, frozen2, scaled.Bounds(), 1.25, 0, 0)
	box := raster.AlphaBounds(scaled)
	// DIP (4,4,34.4,24.8) ×1.25 = 设备 (5,5,43,31)。
	if math.Abs(float64(box.Min.X-5)) > 1.5 || math.Abs(float64(box.Min.Y-5)) > 1.5 ||
		math.Abs(float64(box.Max.X-43)) > 1.5 || math.Abs(float64(box.Max.Y-31)) > 1.5 {
		t.Fatalf("S=1.25 墨迹 %v，期望 ≈(5,5,43,31)", box)
	}
}
