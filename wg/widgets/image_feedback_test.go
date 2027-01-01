package widgets

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func TestPreviewDragPixelsFollowPointer(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			c := color.NRGBA{R: 230, G: 30, B: 30, A: 255}
			if x >= 100 {
				c = color.NRGBA{R: 30, G: 30, B: 230, A: 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	im := &Image{Src: src, Width: 200, Height: 100, HitLabel: "drag-img"}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "drag-img", 0)))
	imgFrames(t, c)
	// 图中线在视口 (500,400)：左红右蓝。
	snap0 := c.Snapshot()
	if r, _, _ := imgRGB(snap0.Row(400)[420]); r < 180 {
		t.Fatalf("拖前左侧像素 r=%d，want 红≈230", r)
	}
	if _, _, b := imgRGB(snap0.Row(400)[580]); b < 180 {
		t.Fatalf("拖前右侧像素 b=%d，want 蓝≈230", b)
	}
	center := geom.Pt(500, 400)
	imgMoveDown(c, center)
	imgMoveTo(c, geom.Pt(560, 430), input.ButtonLeft)
	imgFrames(t, c)
	if tr := im.sess.transform; tr.X != 60 || tr.Y != 30 {
		t.Fatalf("拖拽后 transform X=%v Y=%v，want 60/30", tr.X, tr.Y)
	}
	snap1 := c.Snapshot()
	// 随指针平移 (+60,+30)：原图中线在 x=560；左半红像素移到 (470+60=480? 取 480,430)
	if r, _, _ := imgRGB(snap1.Row(430)[480]); r < 180 {
		t.Fatalf("拖拽中左侧应随指针右移：r=%d", r)
	}
	if _, _, b := imgRGB(snap1.Row(430)[640]); b < 180 {
		t.Fatalf("拖拽中右侧应随指针移动：b=%d", b)
	}
	if r, g, bl := imgRGB(snap1.Row(400)[420]); r > 180 && g < 100 && bl < 100 {
		t.Fatalf("原位置仍为图片红色=(%d,%d,%d)，图片未随指针移动", r, g, bl)
	}
	imgMoveUp(c, geom.Pt(560, 430))
	imgFrames(t, c)
}

func TestCoverPlacementHoverPixels(t *testing.T) {
	cases := []struct {
		name      string
		placement ImageCoverPlacement
		text      string
		scrimX    float32
		scrimY    float32
		clearX    float32
		clearY    float32
	}{
		{"center", ImageCoverCenter, "center", 12, 12, 12, 12},
		{"top", ImageCoverTop, "top", 8, 4, 8, 80},
		{"bottom", ImageCoverBottom, "bottom", 8, 92, 8, 12},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := makeSolid(96, 96, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
			im := &Image{Src: src, Width: 96, Height: 96, HitLabel: "cpt",
				Preview: &ImagePreview{
					Cover:          Label{Text: tc.text, Color: geom.RGBA(255, 255, 255)},
					CoverPlacement: tc.placement,
				}}
			c := imgTestStage(t, im)
			root := imgFindLabel(c, "cpt", 0)
			if root == nil {
				t.Fatal("缩略图节点缺失")
			}
			b := root.BoundsInRoot()
			px := func(x, y float32) [3]int {
				return imgRGBv(c.Snapshot().Row(int(b.Min.Y + y))[int(b.Min.X+x)])
			}
			// 初始无 hover：cover opacity=0，整图 200 灰。
			if got := px(48, 48); !nearInt(got[0], 200, 5) {
				t.Fatalf("初始像素=%v，want ≈200", got)
			}
			center := b.Center()
			move := func(p geom.Point) {
				c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
					Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
				imgFrames(t, c)
			}
			move(center)
			if cover := imgFindLabel(c, "cpt-cover", 0); cover == nil || cover.Opacity() != 1 {
				t.Fatalf("hover 后 cover=%v opacity，want 1", cover)
			}
			if got := px(tc.scrimX, tc.scrimY); !nearInt(got[0], 140, 12) {
				t.Fatalf("%s 遮罩条像素=%v，want ≈140（200×(1-.3)）", tc.name, got)
			}
			if tc.name != "center" {
				if got := px(tc.clearX, tc.clearY); !nearInt(got[0], 200, 5) {
					t.Fatalf("%s 条外像素=%v，want 200（只盖对应位置）", tc.name, got)
				}
			}
			// 鼠标在图片内继续移动：hover 不应丢失。
			move(center.Add(geom.Pt(3, 2)))
			if cover := imgFindLabel(c, "cpt-cover", 0); cover == nil || cover.Opacity() != 1 {
				t.Fatal("图片内二次移动后 cover opacity 应保持 1")
			}
		})
	}
}

// imgStripedScrollPage：Scroll 内的条纹背景 + 图片（模拟文档页滚动容器层级）。
type imgStripedScrollPage struct {
	img *Image
}

func (p *imgStripedScrollPage) Build(ctx *ui.BuildContext) *scene.Node {
	content := scene.Stack()
	content.SetSize2(1000, 800)
	bg := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		for x := 0; x < int(sz.W); x += 4 {
			c := geom.RGBA(255, 255, 255)
			if (x/4)%2 == 0 {
				c = geom.RGBA(0, 0, 0)
			}
			cv.FillRect(geom.RectXYWH(float32(x), 0, 4, sz.H), render.Fill(c))
		}
	}).SetSize2(1000, 800)
	content.Add(bg)
	n := ctx.Build(p.img)
	n.SetStackPosition(geom.Pt(40, 40))
	n.SetPositionKeepSize(true)
	content.Add(n)
	sc := scene.Scroll(scene.Vertical, content)
	sc.SetSize2(1000, 800)
	return sc
}

func TestBlurInsideScrollContainer(t *testing.T) {
	src := makeSolid(80, 60, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
	im := &Image{Src: src, Width: 80, Height: 60, HitLabel: "sblur-img",
		Preview: &ImagePreview{Mask: &ImageMask{Blur: true}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	c.MountWidget(&imgStripedScrollPage{img: im})
	imgFrames(t, c)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "sblur-img", 0)))
	imgFrames(t, c)
	snap := c.Snapshot()
	minV, maxV := 255, 0
	for x := 600; x < 616; x++ {
		r, _, _ := imgRGB(snap.Row(200)[x])
		if r < minV {
			minV = r
		}
		if r > maxV {
			maxV = r
		}
	}
	if maxV-minV > 40 {
		t.Fatalf("Scroll 容器内 blur 条纹对比=%d，背景未模糊", maxV-minV)
	}
}

func TestPreviewDragAfterZoom(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			c := color.NRGBA{R: 230, G: 30, B: 30, A: 255}
			if x >= 100 {
				c = color.NRGBA{R: 30, G: 30, B: 230, A: 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	im := &Image{Src: src, Width: 200, Height: 100, HitLabel: "dz-img"}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "dz-img", 0)))
	imgFrames(t, c)
	for i := 0; i < 2; i++ {
		imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-zoom-in", 0)))
		imgFrames(t, c)
	}
	if sc := im.sess.transform.Scale; sc <= 1.5 {
		t.Fatalf("放大后 scale=%v", sc)
	}
	center := geom.Pt(500, 400)
	imgMoveDown(c, center)
	imgMoveTo(c, geom.Pt(540, 420), input.ButtonLeft)
	imgFrames(t, c)
	if tr := im.sess.transform; tr.X != 40 || tr.Y != 20 {
		t.Fatalf("放大后拖拽 transform X=%v Y=%v，want 40/20", tr.X, tr.Y)
	}
	imgMoveUp(c, geom.Pt(540, 420))
	imgFrames(t, c)
}
