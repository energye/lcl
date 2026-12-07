package software

import (
	"bytes"
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// rec 是测试辅助：录一条指令表。
func rec(fn func(c *render.Recorder)) *render.DisplayList {
	r := render.NewRecorder(render.NewDisplayList(16))
	fn(r)
	return r.Finish()
}

func newDst(w, h int) *raster.Backing {
	b := raster.NewBacking(w, h)
	if b == nil {
		panic("backing alloc failed")
	}
	return b
}

func draw(dl *render.DisplayList, b *raster.Backing) raster.Stats {
	be := New(Options{})
	return be.Draw(b, dl, b.Bounds())
}

func TestFillRectExact(t *testing.T) {
	b := newDst(40, 40)
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(10, 10, 20, 20), render.Fill(geom.RGBA(255, 0, 0)))
	})
	st := draw(dl, b)
	if st.Degraded != 0 {
		t.Fatalf("不应有降级: %+v", st)
	}
	if got := raster.AlphaBounds(b); got != geom.RectLTRB(10, 10, 30, 30) {
		t.Fatalf("包围盒 = %v", got)
	}
	if px := b.Pix()[15*40+15]; px>>24 != 255 {
		t.Fatalf("内部像素 alpha = %d", px>>24)
	}
	if px := b.Pix()[5*40+5]; px != 0 {
		t.Fatalf("外部像素 = %#08x", px)
	}
	if !b.Opaque() {
		// 局部填充不会让整块变成不透明
		t.Log("整块仍标记为非不透明（正确）")
	}
}

func TestFillRectFractionalAA(t *testing.T) {
	b := newDst(20, 20)
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(4.5, 4.5, 5, 5), render.Fill(geom.RGBA(0, 0, 0)))
	})
	draw(dl, b)
	// 左边缘半个像素覆盖
	edge := b.Pix()[6*20+4] >> 24
	if edge < 100 || edge > 155 {
		t.Fatalf("边缘覆盖率 = %d，期望约 128", edge)
	}
	// 内部全不透明
	if a := b.Pix()[7*20+7] >> 24; a != 255 {
		t.Fatalf("内部 alpha = %d", a)
	}
}

func TestFillRectClips(t *testing.T) {
	b := newDst(20, 20)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.ClipRect(geom.RectXYWH(0, 0, 10, 20))
		c.FillRect(geom.RectXYWH(0, 0, 20, 20), render.Fill(geom.RGBA(255, 0, 0)))
		c.Restore()
	})
	draw(dl, b)
	if got := raster.AlphaBounds(b); got != geom.RectLTRB(0, 0, 10, 20) {
		t.Fatalf("裁剪后包围盒 = %v", got)
	}
}

func TestFillOval(t *testing.T) {
	b := newDst(60, 60)
	dl := rec(func(c *render.Recorder) {
		c.FillOval(geom.RectXYWH(10, 10, 40, 40), render.Fill(geom.RGBA(0, 128, 255)))
	})
	draw(dl, b)
	got := raster.AlphaBounds(b)
	// 圆的包围盒应贴合 10..50（±1px）
	if math.Abs(float64(got.Min.X)-10) > 1 || math.Abs(float64(got.Max.X)-50) > 1 {
		t.Fatalf("椭圆包围盒 = %v", got)
	}
	// 四角必须空
	if b.Pix()[10*60+10]>>24 != 0 {
		t.Fatal("左上角应透明（椭圆不覆盖角）")
	}
	// 圆心必须实
	if b.Pix()[30*60+30]>>24 != 255 {
		t.Fatal("圆心应为实心")
	}
}

func TestEvenOddDonut(t *testing.T) {
	b := newDst(60, 60)
	p := render.NewPath().AddCircle(30, 30, 20).AddCircle(30, 30, 10)
	dl := rec(func(c *render.Recorder) {
		paint := render.Fill(geom.RGBA(0, 0, 0)).WithFillRule(render.EvenOdd)
		c.FillPath(p, paint)
	})
	draw(dl, b)
	if a := b.Pix()[30*60+30] >> 24; a != 0 {
		t.Fatalf("圆心应镂空，alpha = %d", a)
	}
	if a := b.Pix()[30*60+15] >> 24; a != 255 {
		t.Fatalf("环体应实心，alpha = %d", a)
	}
}

func TestStrokeLineWidth(t *testing.T) {
	b := newDst(40, 40)
	dl := rec(func(c *render.Recorder) {
		c.DrawLine(5, 20, 35, 20, render.Stroke(geom.RGBA(0, 0, 0), 4))
	})
	draw(dl, b)
	got := raster.AlphaBounds(b)
	// 线宽 4 → 高 4（18..22），长 30（5..35）
	if math.Abs(float64(got.H())-4) > 1 {
		t.Fatalf("线高 = %v，期望约 4", got.H())
	}
	if math.Abs(float64(got.W())-30) > 1 {
		t.Fatalf("线长 = %v，期望约 30", got.W())
	}
}

func TestStrokeRectBorder(t *testing.T) {
	b := newDst(60, 60)
	dl := rec(func(c *render.Recorder) {
		p := render.NewPath().AddRect(geom.RectXYWH(10, 10, 40, 40))
		c.StrokePath(p, render.Stroke(geom.RGBA(0, 0, 0), 2))
	})
	draw(dl, b)
	// 中心必须是空的（没有填充）
	if a := b.Pix()[30*60+30] >> 24; a != 0 {
		t.Fatalf("描边矩形中心应透明，alpha = %d", a)
	}
	// 边框上必须是实的
	if a := b.Pix()[10*60+30] >> 24; a != 255 {
		t.Fatalf("上边框 alpha = %d", a)
	}
}

func TestStrokeRoundCapExtends(t *testing.T) {
	b := newDst(40, 40)
	dl := rec(func(c *render.Recorder) {
		c.DrawLine(15, 20, 25, 20, render.Stroke(geom.RGBA(0, 0, 0), 6).WithCap(render.CapRound))
	})
	draw(dl, b)
	got := raster.AlphaBounds(b)
	// 圆头会向两端各延伸 3，总长 10+6=16
	if math.Abs(float64(got.W())-16) > 1.5 {
		t.Fatalf("圆头长度 = %v，期望约 16", got.W())
	}
}

func TestDashCreatesGaps(t *testing.T) {
	b := newDst(60, 20)
	dl := rec(func(c *render.Recorder) {
		c.DrawLine(5, 10, 55, 10, render.Dashed(geom.RGBA(0, 0, 0), 2, 5, 5))
	})
	draw(dl, b)
	// 沿中线统计非透明像素，虚线应明显少于实线
	n := 0
	for x := 0; x < 60; x++ {
		if b.Pix()[10*60+x]>>24 != 0 {
			n++
		}
	}
	if n < 20 || n > 35 {
		t.Fatalf("虚线覆盖像素 = %d，期望约 25（50%% 占空比）", n)
	}
}

func TestLinearGradient(t *testing.T) {
	b := newDst(40, 10)
	g := render.NewLinearGradient(geom.Pt(0, 0), geom.Pt(40, 0),
		render.Stop{Offset: 0, Color: geom.RGBA(255, 0, 0)},
		render.Stop{Offset: 1, Color: geom.RGBA(0, 0, 255)},
	)
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(0, 0, 40, 10), render.FillWith(g))
	})
	draw(dl, b)
	left := b.Pix()[5*40+0]
	right := b.Pix()[5*40+39]
	if (left>>16)&0xFF < 200 {
		t.Fatalf("左端应偏红: %#08x", left)
	}
	if right&0xFF < 200 {
		t.Fatalf("右端应偏蓝: %#08x", right)
	}
}

func TestRadialGradient(t *testing.T) {
	b := newDst(40, 40)
	g := render.NewRadialGradient(geom.Pt(20, 20), 20,
		render.Stop{Offset: 0, Color: geom.RGBA(255, 255, 255)},
		render.Stop{Offset: 1, Color: geom.RGBA(0, 0, 0)},
	)
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(0, 0, 40, 40), render.FillWith(g))
	})
	draw(dl, b)
	center := (b.Pix()[20*40+20] >> 16) & 0xFF
	corner := (b.Pix()[0] >> 16) & 0xFF
	if center <= corner {
		t.Fatalf("圆心应比角落亮: center=%d corner=%d", center, corner)
	}
}

func TestTransformAndRotation(t *testing.T) {
	b := newDst(40, 40)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.Translate(20, 20)
		c.Rotate(math.Pi / 4)
		c.FillRect(geom.RectXYWH(-5, -5, 10, 10), render.Fill(geom.RGBA(0, 200, 0)))
		c.Restore()
	})
	draw(dl, b)
	got := raster.AlphaBounds(b)
	// 旋转 45° 的 10×10 方块，包围盒约 14.1×14.1
	if got.W() < 12 || got.W() > 16 {
		t.Fatalf("旋转后宽度 = %v，期望约 14", got.W())
	}
	if math.Abs(float64(got.Center().X)-20) > 1 {
		t.Fatalf("旋转中心偏移: %v", got.Center())
	}
}

func TestNoAAGivesHardEdges(t *testing.T) {
	b := newDst(20, 20)
	be := New(Options{DisableAA: true})
	dl := rec(func(c *render.Recorder) {
		c.FillRect(geom.RectXYWH(4.5, 4.5, 5, 5), render.Fill(geom.RGBA(0, 0, 0)))
	})
	be.Draw(b, dl, b.Bounds())
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			a := b.Pix()[y*20+x] >> 24
			if a != 0 && a != 255 {
				t.Fatalf("关闭 AA 后不应出现半透明像素: (%d,%d) alpha=%d", x, y, a)
			}
		}
	}
}

// TestDrawImagePaints：位图绘制必须真的落像素，且不是降级。
// 曾经后端把 OpDrawImage 一律计 degraded，导致只画文字的场景"看起来通过"，
// 位图本身完全不可见（真窗表现为空白框）。
func TestDrawImagePaints(t *testing.T) {
	b := newDst(20, 20)
	img := render.NewImageRef(4, 4)
	for i := range img.Pix {
		img.Pix[i] = geom.RGBA(220, 40, 40).PremulBGRA()
	}
	dl := rec(func(c *render.Recorder) {
		c.DrawImage(img, geom.RectXYWH(2, 2, 10, 10), render.ImageBilinear)
	})
	st := draw(dl, b)
	if st.Degraded != 0 {
		t.Fatalf("位图绘制不应降级，实际 degraded=%d", st.Degraded)
	}
	if st.Pixels < 90 {
		t.Fatalf("位图覆盖像素过少: %d", st.Pixels)
	}
	// 采样中心应为不透明红。
	p := b.Pix()[7*20+7]
	if r := (p >> 16) & 0xFF; r < 200 {
		t.Fatalf("位图像素颜色不对: %08X", p)
	}
	if a := p >> 24; a != 255 {
		t.Fatalf("不透明位图 alpha 应为 255，实际 %d", a)
	}
	// 目标矩形外必须干净。
	if p := b.Pix()[0]; p != 0 {
		t.Fatalf("位图溢出到目标矩形外: %08X", p)
	}
}

// TestDrawImageNearestVsBilinear：三档采样都要能画，且 Nearest 保持硬边。
func TestDrawImageNearestVsBilinear(t *testing.T) {
	img := render.NewImageRef(2, 1)
	img.Pix[0] = geom.RGBA(255, 0, 0).PremulBGRA()
	img.Pix[1] = geom.RGBA(0, 0, 255).PremulBGRA()

	for _, q := range []render.ImageQuality{render.ImageNearest, render.ImageBilinear, render.ImageMipmap} {
		b := newDst(16, 8)
		dl := rec(func(c *render.Recorder) {
			c.DrawImage(img, geom.RectXYWH(0, 0, 16, 8), q)
		})
		st := draw(dl, b)
		if st.Degraded != 0 || st.Pixels == 0 {
			t.Fatalf("quality=%d degraded=%d pixels=%d", q, st.Degraded, st.Pixels)
		}
	}
}

func TestEmptyDisplayList(t *testing.T) {
	b := newDst(10, 10)
	st := draw(render.NewDisplayList(0).Freeze(), b)
	if st.Ops != 0 {
		t.Fatalf("空指令表 Ops = %d", st.Ops)
	}
	if got := raster.AlphaBounds(b); !got.IsEmpty() {
		t.Fatalf("空指令表不应画出内容: %v", got)
	}
}

// TestClipPathIsExact：路径裁剪必须精确，不能退化成包围盒。
// 曾经 ClipPath 只记包围盒并计 degraded，异形裁剪会把内容画到路径外。
func TestClipPathIsExact(t *testing.T) {
	b := newDst(40, 40)
	tri := render.NewPath().MoveTo(20, 2).LineTo(38, 38).LineTo(2, 38).Close()
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.ClipPath(tri)
		c.FillRect(geom.RectXYWH(0, 0, 40, 40), render.Fill(geom.RGBA(0, 0, 0)))
		c.Restore()
	})
	st := draw(dl, b)
	if st.Degraded != 0 {
		t.Fatalf("路径裁剪不应再降级: %d", st.Degraded)
	}
	// 左上角在三角形之外。
	if a := b.Pix()[3*40+3] >> 24; a != 0 {
		t.Fatalf("路径外像素未裁掉: alpha=%d", a)
	}
	// 三角形重心附近必须在。
	if a := b.Pix()[30*40+20] >> 24; a < 200 {
		t.Fatalf("路径内像素被误裁: alpha=%d", a)
	}
}

// TestClipPathRestoresOnRestore：Save/Restore 必须恢复蒙版，
// 否则一次路径裁剪会污染后续所有指令。
func TestClipPathRestoresOnRestore(t *testing.T) {
	b := newDst(40, 40)
	tri := render.NewPath().MoveTo(20, 2).LineTo(38, 38).LineTo(2, 38).Close()
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.ClipPath(tri)
		c.Restore()
		c.FillRect(geom.RectXYWH(0, 0, 40, 40), render.Fill(geom.RGBA(0, 0, 0)))
	})
	draw(dl, b)
	if a := b.Pix()[3*40+3] >> 24; a < 200 {
		t.Fatalf("Restore 后蒙版未清除: alpha=%d", a)
	}
}

// pillInside 判定像素中心是否落在圆角矩形内（测试用几何真值）。
func pillInside(x, y int, rc geom.Rect, radius float32) bool {
	cx, cy := float32(x)+0.5, float32(y)+0.5
	if cx < rc.Min.X || cx > rc.Max.X || cy < rc.Min.Y || cy > rc.Max.Y {
		return false
	}
	nx := cx
	if nx < rc.Min.X+radius {
		nx = rc.Min.X + radius
	} else if nx > rc.Max.X-radius {
		nx = rc.Max.X - radius
	}
	ny := cy
	if ny < rc.Min.Y+radius {
		ny = rc.Min.Y + radius
	} else if ny > rc.Max.Y-radius {
		ny = rc.Max.Y - radius
	}
	dx, dy := cx-nx, cy-ny
	return dx*dx+dy*dy <= radius*radius+1
}

// TestClipRRectIsExact：圆角裁剪必须精确——窄填充被药丸轮廓裁掉
// （等价 antd overflow:hidden + border-radius），药丸外零像素；
// 且与 ClipPath(AddRRect) 逐字节一致（同一覆盖率语义）。
func TestClipRRectIsExact(t *testing.T) {
	const W, H = 150, 70
	pill := geom.RectXYWH(10, 12, 120, 44)
	fill := geom.RectXYWH(10, 12, 4, 44) // 小于 2×半径：旧实现会戳出药丸
	blue := geom.RGBA(70, 130, 220)
	build := func(useRRect bool) *raster.Backing {
		b := newDst(W, H)
		dl := rec(func(c *render.Recorder) {
			c.Save()
			if useRRect {
				c.ClipRRect(pill, 8)
			} else {
				c.ClipPath(render.NewPath().AddRRect(pill, 8))
			}
			c.FillRRect(fill, 8, render.Fill(blue))
			c.Restore()
		})
		if st := draw(dl, b); st.Degraded != 0 {
			t.Fatalf("圆角裁剪不应降级: %+v", st)
		}
		return b
	}
	b := build(true)
	if !bytes.Equal(b.Bytes(), build(false).Bytes()) {
		t.Fatal("ClipRRect 与 ClipPath(AddRRect) 像素不一致")
	}
	in, outside := 0, 0
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			px := b.Pix()[y*W+x]
			if (px>>16)&0xff < 120 && (px>>8)&0xff > 100 && px&0xff > 180 {
				in++
				if !pillInside(x, y, pill, 8) {
					outside++
				}
			}
		}
	}
	if in == 0 {
		t.Fatal("裁剪后填充全被裁掉（应为左端一小块）")
	}
	if outside != 0 {
		t.Fatalf("药丸轮廓外仍有 %d 个填充像素（未裁剪）", outside)
	}
}

// TestClipRRectRestoresOnRestore：Save/Restore 必须恢复圆角蒙版。
func TestClipRRectRestoresOnRestore(t *testing.T) {
	b := newDst(60, 60)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.ClipRRect(geom.RectXYWH(10, 10, 40, 40), 8)
		c.Restore()
		c.FillRect(geom.RectXYWH(0, 0, 60, 60), render.Fill(geom.RGBA(0, 0, 0)))
	})
	draw(dl, b)
	if a := b.Pix()[3*60+3] >> 24; a < 200 {
		t.Fatalf("Restore 后圆角蒙版未清除: alpha=%d", a)
	}
}

// TestClipRRectEmptyScissorDoesNotPoisonCache 空 scissor 帧（滚动带/局部脏
// 不覆盖药丸）不得把空蒙版写进缓存：否则之后的正常帧会命中空蒙版，填充
// 整块被裁掉（真窗表现：滚动往返后暂停帧变“未播放”、点击播放偶发无效果）。
func TestClipRRectEmptyScissorDoesNotPoisonCache(t *testing.T) {
	pill := geom.RectXYWH(20, 20, 120, 44)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.ClipRRect(pill, 12)
		c.FillRRect(pill, 12, render.Fill(geom.RGBA(70, 130, 220)))
		c.Restore()
	})
	be := New(Options{})
	// 1) 与药丸不相交的 scissor：本帧画不出东西，但不得污染蒙版缓存。
	b1 := newDst(200, 100)
	be.Draw(b1, dl, geom.RectXYWH(160, 0, 30, 100))
	// 2) 完整 scissor：同一后端必须正常画出填充。
	b2 := newDst(200, 100)
	be.Draw(b2, dl, geom.ZeroRect)
	fillCount := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			px := b2.Pix()[y*200+x]
			r8, g8, b8 := (px>>16)&0xff, (px>>8)&0xff, px&0xff
			if r8 < 120 && g8 > 100 && b8 > 180 {
				fillCount++
			}
		}
	}
	if fillCount == 0 {
		t.Fatal("空 scissor 帧污染了圆角蒙版缓存：后续正常帧填充消失")
	}
	// 3) 与全新后端逐字节一致。
	ref := newDst(200, 100)
	New(Options{}).Draw(ref, dl, geom.ZeroRect)
	if !bytes.Equal(b2.Bytes(), ref.Bytes()) {
		t.Fatal("蒙版缓存复用结果与全新绘制不一致")
	}
}

// TestMaskedFillRectHonorsMatrix 蒙版激活时 FillRect 不能二次应用矩阵
// （DPI≠100% 时整块填充错位；r 已设备化，fillPath 会再乘 m）。
func TestMaskedFillRectHonorsMatrix(t *testing.T) {
	b := newDst(80, 80)
	dl := rec(func(c *render.Recorder) {
		c.Scale(2, 2) // 用户 0..40 → 设备 0..80
		c.Save()
		c.ClipRRect(geom.RectXYWH(0, 0, 20, 10), 4) // 设备 (0,0)-(40,20)
		c.FillRect(geom.RectXYWH(0, 0, 20, 10), render.Fill(geom.RGBA(0, 0, 0)))
		c.Restore()
	})
	draw(dl, b)
	if a := b.Pix()[5*80+5] >> 24; a < 200 {
		t.Fatalf("蒙版内 FillRect 未绘制（矩阵二次应用）: alpha=%d", a)
	}
	if a := b.Pix()[30*80+30] >> 24; a != 0 {
		t.Fatalf("设备(30,30) 在药丸+填充外却有像素: alpha=%d", a)
	}
}

// TestFillPathRespectsHalfOpenClip 路径填充在整数裁剪边界不得越界 1px。
//
// 曾经的实现在与裁剪求交后对 Max 做 int()+1：裁剪边恰好是整数时多画
// 一列/一行，增量重绘每帧往裁剪外沿叠一层 AA（滚动帧中静态圆角边框
// 逐帧变深的实证）。裁剪是半开语义，写入必须停在 [Min,Max)。
func TestFillPathRespectsHalfOpenClip(t *testing.T) {
	b := newDst(30, 30)
	dl := rec(func(c *render.Recorder) {
		c.Save()
		c.ClipRect(geom.RectXYWH(0, 0, 10, 30))
		c.FillRRect(geom.RectXYWH(0, 5, 20, 10), 4, render.Fill(geom.RGBA(255, 0, 0)))
		c.Restore()
	})
	draw(dl, b)
	if got := raster.AlphaBounds(b); got.Max.X > 10 {
		t.Fatalf("裁剪越界: alpha 包围盒 %v（应在 x<10）", got)
	}
}
