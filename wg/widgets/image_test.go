package widgets

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// ── Image 测试辅助 ──────────────────────────────────────────────────

func makeSolid(w, h int, c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func imgF32(v float32) *float32 { return &v }

func imgRGBv(px uint32) [3]int {
	r, g, b := imgRGB(px)
	return [3]int{r, g, b}
}

func imgRGB(px uint32) (int, int, int) {
	return int((px >> 16) & 0xff), int((px >> 8) & 0xff), int(px & 0xff)
}

func nearInt(got, want, tol int) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d <= tol
}

// imgStage 把被测组件放在 1000×800 白底舞台左上（避免根组件被紧约束拉伸）。
type imgStage struct {
	child ui.Widget
}

func (p *imgStage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface)})
	root.SetSize2(1000, 800)
	row := scene.Flex(scene.Horizontal, 0)
	row.SetCrossAlign(scene.CrossStart)
	if ch := buildChild(ctx, p.child); ch != nil {
		row.Add(ch)
	}
	root.Add(row)
	return root
}

func imgTestStage(t *testing.T, w ui.Widget) *wg.Container {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	c.MountWidget(&imgStage{child: w})
	imgFrames(t, c)
	return c
}

func imgFrames(t *testing.T, c *wg.Container) {
	t.Helper()
	for i := 0; i < 3; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
}

func imgFindLabel(c *wg.Container, label string, idx int) *scene.Node {
	var found *scene.Node
	done := false
	n := 0
	c.Walk(func(nd *scene.Node) bool {
		if done {
			return false
		}
		if nd.HitSpec().Label == label {
			if n == idx {
				found = nd
				done = true
				return false
			}
			n++
		}
		return true
	})
	return found
}

func imgCountLabel(c *wg.Container, label string) int {
	n := 0
	c.Walk(func(nd *scene.Node) bool {
		if nd.HitSpec().Label == label {
			n++
		}
		return true
	})
	return n
}

func imgClickAt(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
}

func imgNodeCenter(n *scene.Node) geom.Point { return n.BoundsInRoot().Center() }

func imgMoveDown(c *wg.Container, p geom.Point) {
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 1, Pos: p, PosRoot: p, Time: now})
}

func imgMoveTo(c *wg.Container, p geom.Point, btns input.Buttons) {
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: btns, Pos: p, PosRoot: p, Time: time.Now()})
}

func imgMoveUp(c *wg.Container, p geom.Point) {
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: time.Now()})
}

func TestImageThumbnailDimensions(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 120, 90))
	c := imgTestStage(t, NewImage(src, 200, 0))
	root := imgFindLabel(c, "image", 0)
	if root == nil {
		t.Fatal("缺少 image 根节点")
	}
	r := root.BoundsInRoot()
	if r.W() != 200 || r.H() != 150 {
		t.Fatalf("width=200 单独尺寸 = %v×%v，want 200×150（自然比例 120×90）", r.W(), r.H())
	}

	c2 := imgTestStage(t, NewImage(src, 200, 100))
	r2 := imgFindLabel(c2, "image", 0).BoundsInRoot()
	if r2.W() != 200 || r2.H() != 100 {
		t.Fatalf("width/height 显式 = %v×%v，want 200×100", r2.W(), r2.H())
	}

	c3 := imgTestStage(t, NewImage(src, 0, 0))
	r3 := imgFindLabel(c3, "image", 0).BoundsInRoot()
	if r3.W() != 120 || r3.H() != 90 {
		t.Fatalf("无显式尺寸 = %v×%v，want 120×90（自然尺寸）", r3.W(), r3.H())
	}
}

func TestImageRealPNGJPEGDecodeAndRender(t *testing.T) {
	// 真实 PNG 字节（红色 40×30）
	srcImg := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			srcImg.SetNRGBA(x, y, color.NRGBA{R: 220, G: 40, B: 40, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, srcImg); err != nil {
		t.Fatal(err)
	}
	decoded, err := render.DecodeImage(bytes.NewReader(pngBuf.Bytes()))
	if err != nil {
		t.Fatalf("DecodeImage PNG: %v", err)
	}
	c := imgTestStage(t, NewImage(decoded, 80, 60))
	imgFrames(t, c)
	snap := c.Snapshot()
	px := snap.Row(30)[40]
	rr, gg, bb := imgRGB(px)
	if !nearInt(rr, 220, 4) || !nearInt(gg, 40, 4) || !nearInt(bb, 40, 4) {
		t.Fatalf("真实 PNG 渲染像素=(%d,%d,%d)，want ≈(220,40,40)", rr, gg, bb)
	}

	// 真实 JPEG 文件读取（蓝色 40×30）
	blue := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			blue.SetNRGBA(x, y, color.NRGBA{R: 20, G: 60, B: 220, A: 255})
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, blue, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "blue.jpg")
	if err := os.WriteFile(path, jpgBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := render.LoadImageFile(path)
	if err != nil {
		t.Fatalf("LoadImageFile: %v", err)
	}
	if loaded.Bounds().Dx() != 40 || loaded.Bounds().Dy() != 30 {
		t.Fatalf("JPEG 尺寸 = %v", loaded.Bounds())
	}
	c2 := imgTestStage(t, NewImage(loaded, 80, 60))
	imgFrames(t, c2)
	rr, gg, bb = imgRGB(c2.Snapshot().Row(30)[40])
	if !nearInt(rr, 20, 30) || !nearInt(gg, 60, 30) || !nearInt(bb, 220, 30) {
		t.Fatalf("真实 JPEG 渲染像素=(%d,%d,%d)，want ≈(20,60,220)", rr, gg, bb)
	}
}

func TestImageFallbackAndOnError(t *testing.T) {
	fallback := image.NewNRGBA(image.Rect(0, 0, 100, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 100; x++ {
			fallback.SetNRGBA(x, y, color.NRGBA{R: 30, G: 180, B: 60, A: 255})
		}
	}
	errs := 0
	im := &Image{Src: nil, Fallback: fallback, Width: 100, Height: 80, OnError: func() { errs++ }}
	c := imgTestStage(t, im)
	imgFrames(t, c)
	rr, gg, bb := imgRGB(c.Snapshot().Row(40)[50])
	if !nearInt(rr, 30, 5) || !nearInt(gg, 180, 5) || !nearInt(bb, 60, 5) {
		t.Fatalf("fallback 图渲染像素=(%d,%d,%d)，want (30,180,60)", rr, gg, bb)
	}
	if errs != 1 {
		t.Fatalf("OnError 触发 %d 次，want 1", errs)
	}
	imgFrames(t, c)
	if errs != 1 {
		t.Fatalf("同错误态重复重建 OnError 应为 1 次，实际 %d", errs)
	}

	// 无 fallback：broken 态显示 alt 文本/图标且不崩溃。
	c2 := imgTestStage(t, &Image{Src: nil, Alt: "failed", Width: 100, Height: 80})
	imgFrames(t, c2)
	if imgFindLabel(c2, "image", 0) == nil {
		t.Fatal("无 fallback 的 broken 态应仍产出 image 根")
	}
	foundText := false
	c2.Walk(func(n *scene.Node) bool {
		if sp := n.Text(); sp != nil && sp.Src == "failed" {
			foundText = true
			return false
		}
		return true
	})
	if !foundText {
		t.Fatal("broken 态应渲染 Alt 文本")
	}
}

func TestImageCoverHover(t *testing.T) {
	src := makeSolid(100, 80, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
	im := NewImage(src, 100, 80)
	c := imgTestStage(t, im)
	base := [3]int{}
	base[0], base[1], base[2] = imgRGB(c.Snapshot().Row(40)[50])
	if !nearInt(base[0], 200, 4) {
		t.Fatalf("缩略图初始像素=%v", base)
	}
	cover := imgFindLabel(c, "image-cover", 0)
	if cover == nil {
		t.Fatal("默认 cover 遮罩应存在")
	}
	if cover.Opacity() != 0 {
		t.Fatalf("未 hover cover opacity=%v，want 0", cover.Opacity())
	}
	center := imgFindLabel(c, "image", 0).BoundsInRoot().Center()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: center, PosRoot: center, Time: time.Now()})
	imgFrames(t, c)
	cover2 := imgFindLabel(c, "image-cover", 0)
	if cover2 == nil || cover2.Opacity() != 1 {
		t.Fatalf("hover 后 cover opacity=%v，want 1", cover2.Opacity())
	}
	h := [3]int{}
	h[0], h[1], h[2] = imgRGB(c.Snapshot().Row(40)[50])
	// 200 * (1-0.3) = 140（黑 30% 蒙层）
	if !nearInt(h[0], 140, 8) {
		t.Fatalf("hover 蒙层像素=%v，want ≈140（rgba(0,0,0,.3)）", h)
	}
	// 移出恢复
	c.PushEvent(&input.PointerEvent{Kind: input.PointerLeave, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Time: time.Now()})
	imgFrames(t, c)
	if cover3 := imgFindLabel(c, "image-cover", 0); cover3 == nil || cover3.Opacity() != 0 {
		t.Fatal("指针移出后 cover 应恢复 opacity 0")
	}
}

func TestImagePlaceholderProgress(t *testing.T) {
	pct := float32(50)
	im := &Image{
		Src:    image.NewNRGBA(image.Rect(0, 0, 10, 10)),
		Width:  200,
		Height: 200,
		Placeholder: &ImagePlaceholder{
			Progress: &ImageProgressConfig{Percent: &pct},
		},
	}
	c := imgTestStage(t, im)
	imgFrames(t, c)
	if imgFindLabel(c, "image-preview-img", 0) != nil {
		t.Fatal("progress 占位态不应渲染图片")
	}
	root := imgFindLabel(c, "image", 0)
	if root == nil {
		t.Fatal("缺少 progress wrapper 根")
	}
	if r := root.BoundsInRoot(); r.W() != 200 || r.H() != 200 {
		t.Fatalf("占位尺寸=%v×%v，want 200×200", r.W(), r.H())
	}
	rail := imgFindLabel(c, "image-rail", 0)
	if rail == nil {
		t.Fatal("缺少进度条 rail")
	}
	if rb := rail.BoundsInRoot(); rb.W() != 152 || rb.H() != 6 {
		t.Fatalf("rail 尺寸=%v×%v，want 152×6（宽减左右 24）", rb.W(), rb.H())
	}
	ind := imgFindLabel(c, "image-indicator", 0)
	if ind == nil {
		t.Fatal("缺少百分比文本")
	}
	if sp := ind.Text(); sp == nil || sp.Src != "50%" {
		t.Fatalf("indicator 文本=%v，want 50%%", sp)
	}
	if imgFindLabel(c, "image-ink", 0) == nil {
		t.Fatal("缺少水墨背景层")
	}
}

func TestImagePreviewOpenCloseAndToolbar(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 300; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 100, G: 120, B: 200, A: 255})
		}
	}
	im := NewImage(src, 150, 100)
	var transforms []ImageTransformAction
	var openChanges []bool
	im.Preview = &ImagePreview{
		OnOpenChange: func(open bool, current int) { openChanges = append(openChanges, open) },
		OnTransform:  func(_ ImageTransform, a ImageTransformAction) { transforms = append(transforms, a) },
	}
	c := imgTestStage(t, im)
	thumb := imgFindLabel(c, "image", 0)
	imgClickAt(c, imgNodeCenter(thumb))
	imgFrames(t, c)

	if c.Overlay().Count() != 1 {
		t.Fatalf("点击缩略图后 overlay 数=%d，want 1", c.Overlay().Count())
	}
	if !im.IsOpen() {
		t.Fatal("IsOpen 应为 true")
	}
	root := imgFindLabel(c, "image-preview", 0)
	if root == nil {
		t.Fatal("缺少 image-preview 根")
	}
	if b := root.BoundsInRoot(); b.W() != 1000 || b.H() != 800 {
		t.Fatalf("预览根应铺满视口 1000×800，实际 %v×%v", b.W(), b.H())
	}
	closeBtn := imgFindLabel(c, "image-close", 0)
	if closeBtn == nil {
		t.Fatal("缺少关闭钮")
	}
	cb := closeBtn.BoundsInRoot()
	if cb.W() != 42 || cb.H() != 42 {
		t.Fatalf("关闭钮尺寸=%v×%v，want 42×42", cb.W(), cb.H())
	}
	if cb.Min.X != 1000-12-42 || cb.Min.Y != 12 {
		t.Fatalf("关闭钮位置=(%v,%v)，want (%v,12)", cb.Min.X, cb.Min.Y, 1000-12-42)
	}
	actions := imgFindLabel(c, "image-actions", 0)
	if actions == nil {
		t.Fatal("缺少工具条 actions")
	}
	ab := actions.BoundsInRoot()
	if ab.H() != 42 || ab.W() != 360 {
		t.Fatalf("actions 尺寸=%v×%v，want 360×42", ab.W(), ab.H())
	}
	footer := imgFindLabel(c, "image-preview-footer", 0)
	if footer == nil {
		t.Fatal("缺少 footer")
	}
	fb := footer.BoundsInRoot()
	if fb.Max.Y != 800-32 {
		t.Fatalf("footer 底距=%v，want 32（MaxY=%v）", 800-fb.Max.Y, fb.Max.Y)
	}
	// 默认 zoom-out 禁用（scale==1），zoom-in 可用。
	if zo := imgFindLabel(c, "image-zoom-out", 0); zo == nil || !zo.HitSpec().Disabled {
		t.Fatal("初始 zoom-out 应禁用")
	}
	if zi := imgFindLabel(c, "image-zoom-in", 0); zi == nil || zi.HitSpec().Disabled {
		t.Fatal("初始 zoom-in 应可用")
	}
	// 放大：scale 1.5，zoom-out 变为可用。
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-zoom-in", 0)))
	imgFrames(t, c)
	if im.sess.transform.Scale != 1.5 {
		t.Fatalf("放大后 scale=%v，want 1.5", im.sess.transform.Scale)
	}
	if zo := imgFindLabel(c, "image-zoom-out", 0); zo == nil || zo.HitSpec().Disabled {
		t.Fatal("放大后 zoom-out 应可用")
	}
	// 旋转与翻转。
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-rotate-left", 0)))
	imgFrames(t, c)
	if im.sess.transform.Rotate != -90 {
		t.Fatalf("左转后 rotate=%v，want -90", im.sess.transform.Rotate)
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-flip-x", 0)))
	imgFrames(t, c)
	if !im.sess.transform.FlipX {
		t.Fatal("flipX 应为 true")
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-flip-y", 0)))
	imgFrames(t, c)
	if !im.sess.transform.FlipY {
		t.Fatal("flipY 应为 true")
	}
	// 关闭钮关闭。
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-close", 0)))
	imgFrames(t, c)
	if c.Overlay().Count() != 0 || im.IsOpen() {
		t.Fatalf("点关闭钮后 overlay=%d open=%v，want 0/false", c.Overlay().Count(), im.IsOpen())
	}
	if len(openChanges) != 2 || openChanges[0] != true || openChanges[1] != false {
		t.Fatalf("OnOpenChange 序列=%v，want [true false]", openChanges)
	}
	if len(transforms) < 3 {
		t.Fatalf("OnTransform 回调次数=%d，want >=3", len(transforms))
	}
	if transforms[0] != ImageActionZoomIn {
		t.Fatalf("首条 OnTransform=%s，want zoomIn", transforms[0])
	}
}

func TestImagePreviewWheelDoubleClickAndDrag(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 300; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 80, G: 160, B: 120, A: 255})
		}
	}
	im := &Image{Src: src, Width: 150, Height: 100, Preview: &ImagePreview{}}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)

	// 滚轮向上：放大
	center := geom.Pt(500, 400)
	c.PushEvent(&input.WheelEvent{Pos: center, Delta: geom.Pt(0, -100), Time: time.Now()})
	imgFrames(t, c)
	if s := im.sess.transform.Scale; !(s > 1 && s <= 1.5001) {
		t.Fatalf("滚轮向上后 scale=%v，want 1.5", s)
	}
	// 双击复位 scale->1
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, ClickCount: 2, Pos: center, PosRoot: center, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: center, PosRoot: center, Time: now.Add(16 * time.Millisecond)})
	imgFrames(t, c)
	if im.sess.transform.Scale != 1 || im.sess.transform.X != 0 || im.sess.transform.Y != 0 {
		t.Fatalf("双击后 transform=%+v，want scale=1 x=y=0", im.sess.transform)
	}
	// 放大到 2.25x 后拖拽：图片 300×200*2.25=675×450 仍小于视口 1000×800，
	// 拖拽抬起后应按 rc-image getFixScaleEleTransPosition 回弹到 (0,0)。
	for i := 0; i < 2; i++ {
		imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-zoom-in", 0)))
		imgFrames(t, c)
	}
	scale := im.sess.transform.Scale
	if scale <= 1.5 {
		t.Fatalf("两次放大后 scale=%v", scale)
	}
	// 拖动 (100,20)
	imgMoveDown(c, center)
	imgMoveTo(c, geom.Pt(600, 420), input.ButtonLeft)
	imgMoveUp(c, geom.Pt(600, 420))
	imgFrames(t, c)
	if im.sess.transform.X != 0 || im.sess.transform.Y != 0 {
		t.Fatalf("小图拖拽抬起后应回弹到 0，实际 (%v,%v)", im.sess.transform.X, im.sess.transform.Y)
	}
}

func TestImagePreviewMaskAndEsc(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 150))
	im := &Image{
		Src: src, Width: 100, Height: 75,
		Preview: &ImagePreview{Mask: &ImageMask{Closable: boolPtr(false)}},
	}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("预览未打开")
	}
	// mask.closable=false：点遮罩不关闭
	imgClickAt(c, geom.Pt(5, 5))
	imgFrames(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatal("mask.closable=false 时点遮罩不应关闭")
	}
	// Esc 关闭
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape, Time: time.Now()})
	imgFrames(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatal("Esc 应关闭预览")
	}

	// 默认 maskClosable=true：点遮罩关闭
	im2 := &Image{Src: src, Width: 100, Height: 75}
	c2 := imgTestStage(t, im2)
	imgClickAt(c2, imgNodeCenter(imgFindLabel(c2, "image", 0)))
	imgFrames(t, c2)
	if imgFindLabel(c2, "image-preview-mask", 0) == nil {
		t.Fatal("默认应渲染遮罩节点")
	}
	imgClickAt(c2, geom.Pt(5, 5))
	imgFrames(t, c2)
	if c2.Overlay().Count() != 0 {
		t.Fatal("默认点遮罩应关闭预览")
	}

	// mask.enabled=false：无遮罩节点，点外侧不关闭
	im3 := &Image{Src: src, Width: 100, Height: 75, Preview: &ImagePreview{Mask: &ImageMask{Enabled: boolPtr(false)}}}
	c3 := imgTestStage(t, im3)
	imgClickAt(c3, imgNodeCenter(imgFindLabel(c3, "image", 0)))
	imgFrames(t, c3)
	if imgFindLabel(c3, "image-preview-mask", 0) != nil {
		t.Fatal("mask=false 不应渲染遮罩节点")
	}
	imgClickAt(c3, geom.Pt(5, 5))
	imgFrames(t, c3)
	if c3.Overlay().Count() != 1 {
		t.Fatal("mask=false 时点外侧不应关闭")
	}
}

func TestImageCoverPlacementsAndHide(t *testing.T) {
	src := makeSolid(300, 200, color.NRGBA{R: 180, G: 180, B: 180, A: 255})
	mk := func(hit string, placement ImageCoverPlacement, hide bool) *Image {
		return &Image{Src: src, Width: 96, Height: 96, HitLabel: hit,
			Preview: &ImagePreview{
				Cover:          Label{Text: "cover-text", Color: geom.RGBA(255, 255, 255)},
				CoverPlacement: placement,
				HideCover:      hide,
			}}
	}
	c := imgTestStage(t, mk("cx", ImageCoverCenter, false))
	cc := imgFindLabel(c, "cx-cover", 0)
	if cc == nil {
		t.Fatal("center cover 缺失")
	}
	if b := cc.BoundsInRoot(); b.W() != 96 || b.H() != 96 {
		t.Fatalf("center cover 尺寸=%v×%v，want 96×96", b.W(), b.H())
	}
	// center cover 锚满根
	geoOK := func(n *scene.Node, w, h float32) bool {
		return n != nil && n.BoundsInRoot().W() == w && n.BoundsInRoot().H() == h
	}
	if !geoOK(cc, 96, 96) {
		t.Fatal("center cover 几何不符")
	}

	ct := imgTestStage(t, mk("tx", ImageCoverTop, false))
	tc := imgFindLabel(ct, "tx-cover", 0)
	if tc == nil {
		t.Fatal("top cover 缺失")
	}
	tb := tc.BoundsInRoot()
	if tb.W() != 96 || tb.H() <= 0 || tb.H() > 40 {
		t.Fatalf("top cover 尺寸=%v×%v，want 宽 96 高随内容", tb.W(), tb.H())
	}
	root := imgFindLabel(ct, "tx", 0).BoundsInRoot()
	if tb.Min.Y != root.Min.Y {
		t.Fatalf("top cover y=%v，want 根顶 %v", tb.Min.Y, root.Min.Y)
	}

	cbStage := imgTestStage(t, mk("bx", ImageCoverBottom, false))
	bc := imgFindLabel(cbStage, "bx-cover", 0)
	br := imgFindLabel(cbStage, "bx", 0).BoundsInRoot()
	if bc == nil {
		t.Fatal("bottom cover 缺失")
	}
	bb := bc.BoundsInRoot()
	if bb.Max.Y != br.Max.Y {
		t.Fatalf("bottom cover 底=%v，want 根底 %v", bb.Max.Y, br.Max.Y)
	}

	ch := imgTestStage(t, mk("hx", ImageCoverCenter, true))
	if imgFindLabel(ch, "hx-cover", 0) != nil {
		t.Fatal("HideCover 不应渲染 cover")
	}
}

func TestImagePreviewSizingLargeAndMaskPixel(t *testing.T) {
	// 2000×1000 大图：按视口 1000×800 缩到 maxW=1000/maxH=560 → 1000×500 居中 y=150。
	src := makeSolid(2000, 1000, color.NRGBA{R: 30, G: 160, B: 90, A: 255})
	im := &Image{Src: src, Width: 200, Height: 100}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	imgN := imgFindLabel(c, "image-preview-img", 0)
	if imgN == nil {
		t.Fatal("缺少 preview img")
	}
	ib := imgN.BoundsInRoot()
	if !approxf(ib.W(), 1000, 1) || !approxf(ib.H(), 500, 1) || !approxf(ib.Min.Y, 150, 1) {
		t.Fatalf("大图预览尺寸=%v×%v y=%v，want 1000×500 y=150", ib.W(), ib.H(), ib.Min.Y)
	}
	snap := c.Snapshot()
	cr, cg, cb := imgRGB(snap.Row(400)[500])
	if !nearInt(cr, 30, 4) || !nearInt(cg, 160, 4) || !nearInt(cb, 90, 4) {
		t.Fatalf("预览中心像素=(%d,%d,%d)，want ≈(30,160,90)", cr, cg, cb)
	}
	// 图片外区域为遮罩 rgba(0,0,0,.45) 叠白底（(800,40) 在白色舞台上方）→ ≈140 灰。
	mr, mg, mb := imgRGB(snap.Row(40)[800])
	if !nearInt(mr, 140, 6) || !nearInt(mg, 140, 6) || !nearInt(mb, 140, 6) {
		t.Fatalf("预览遮罩像素=(%d,%d,%d)，want ≈(140,140,140)", mr, mg, mb)
	}
}

func approxf(got, want, tol float32) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d <= tol
}

func TestImagePreviewSmallImageMaskPixel(t *testing.T) {
	src := makeSolid(100, 80, color.NRGBA{R: 220, G: 30, B: 30, A: 255})
	im := &Image{Src: src, Width: 100, Height: 80}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	ib := imgFindLabel(c, "image-preview-img", 0).BoundsInRoot()
	if ib.W() != 100 || ib.H() != 80 || !approxf(ib.Min.X, 450, 0.5) || !approxf(ib.Min.Y, 360, 0.5) {
		t.Fatalf("小图预览几何=%v，want 100×80 @(450,360)", ib)
	}
	snap := c.Snapshot()
	rr, gg, bb := imgRGB(snap.Row(400)[500])
	if !nearInt(rr, 220, 4) || !nearInt(gg, 30, 4) || !nearInt(bb, 30, 4) {
		t.Fatalf("小图预览中心像素=(%d,%d,%d)", rr, gg, bb)
	}
}

func TestImagePreviewWheelPivotAndLimits(t *testing.T) {
	src := makeSolid(300, 200, color.NRGBA{R: 50, G: 120, B: 210, A: 255})
	im := &Image{Src: src, Width: 150, Height: 100,
		Preview: &ImagePreview{MinScale: 1, MaxScale: 2}}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	// 滚轮在 (600,400)：u=100 → x'=1.5*0+(1-1.5)*100=-50，y'=0
	c.PushEvent(&input.WheelEvent{Pos: geom.Pt(600, 400), Delta: geom.Pt(0, -100), Time: time.Now()})
	imgFrames(t, c)
	tr := im.sess.transform
	if !approxf(tr.Scale, 1.5, 0.001) || !approxf(tr.X, -50, 0.5) || !approxf(tr.Y, 0, 0.5) {
		t.Fatalf("wheel zoom transform=%+v，want scale=1.5 x=-50 y=0", tr)
	}
	// 再放大撞上限 2，zoomIn 禁用
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-zoom-in", 0)))
	imgFrames(t, c)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-zoom-in", 0)))
	imgFrames(t, c)
	if tr = im.sess.transform; !approxf(tr.Scale, 2, 0.001) {
		t.Fatalf("上限钳制后 scale=%v，want 2", tr.Scale)
	}
	if n := imgFindLabel(c, "image-zoom-in", 0); n == nil || !n.HitSpec().Disabled {
		t.Fatal("scale==maxScale 时 zoomIn 应禁用")
	}
	// 向下滚轮缩小，最终回到 1 并归位 x=y=0
	c.PushEvent(&input.WheelEvent{Pos: geom.Pt(600, 400), Delta: geom.Pt(0, 100), Time: time.Now()})
	imgFrames(t, c)
	c.PushEvent(&input.WheelEvent{Pos: geom.Pt(600, 400), Delta: geom.Pt(0, 100), Time: time.Now()})
	imgFrames(t, c)
	if tr = im.sess.transform; !approxf(tr.Scale, 1, 0.001) || tr.X != 0 || tr.Y != 0 {
		t.Fatalf("缩回 1 后 transform=%+v，want scale=1 x=y=0", tr)
	}
}

func TestImagePreviewReboundOversized(t *testing.T) {
	src := makeSolid(300, 200, color.NRGBA{R: 10, G: 30, B: 200, A: 255})
	im := &Image{Src: src, Width: 150, Height: 100}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	for i := 0; i < 3; i++ {
		imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-zoom-in", 0)))
		imgFrames(t, c)
	}
	// scale=3.375 → 1012.5×675（宽超视口 1000，高未超 800）
	if !approxf(im.sess.transform.Scale, 3.375, 0.01) {
		t.Fatalf("scale=%v", im.sess.transform.Scale)
	}
	imgMoveDown(c, geom.Pt(500, 400))
	imgMoveTo(c, geom.Pt(600, 420), input.ButtonLeft)
	imgMoveUp(c, geom.Pt(600, 420))
	imgFrames(t, c)
	tr := im.sess.transform
	// x 回弹到 (1012.5-1000)/2 = 6.25；y=20 未越界保持（rc-image 原公式）。
	if !approxf(tr.X, 6.25, 0.6) || !approxf(tr.Y, 20, 0.6) {
		t.Fatalf("超宽图拖拽回弹=(%v,%v)，want (6.25,20)", tr.X, tr.Y)
	}
}

func TestImagePreviewControlledOpenAndAliases(t *testing.T) {
	src := makeSolid(100, 80, color.NRGBA{R: 90, G: 90, B: 90, A: 255})
	open := false
	var changes []bool
	im := &Image{Src: src, Width: 100, Height: 80,
		Preview: &ImagePreview{
			Open:         &open,
			OnOpenChange: func(o bool, _ int) { changes = append(changes, o); open = o },
		}}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	if c.Overlay().Count() != 1 || !im.IsOpen() {
		t.Fatalf("受控 Open=false 点击经回调置 true 后应打开 overlay=%d", c.Overlay().Count())
	}
	if len(changes) != 1 || !changes[0] {
		t.Fatalf("OnOpenChange=%v", changes)
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-close", 0)))
	imgFrames(t, c)
	if c.Overlay().Count() != 0 || open {
		t.Fatalf("关闭后 overlay=%d open=%v", c.Overlay().Count(), open)
	}
	if len(changes) != 2 || changes[1] {
		t.Fatalf("关闭 OnOpenChange=%v", changes)
	}
	// 外部受控置 true 自动打开，置 false 自动关闭
	open = true
	imgFrames(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("外部 open=true 应自动打开，overlay=%d", c.Overlay().Count())
	}
	open = false
	imgFrames(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatalf("外部 open=false 应自动关闭，overlay=%d", c.Overlay().Count())
	}

	// Visible 别名 + OnVisibleChange 回调
	vis := false
	var visCalls [][2]bool
	im2 := &Image{Src: src, Width: 100, Height: 80,
		Preview: &ImagePreview{
			Visible: &vis,
			OnVisibleChange: func(v, prev bool, _ int) {
				visCalls = append(visCalls, [2]bool{v, prev})
				vis = v
			},
		}}
	c2 := imgTestStage(t, im2)
	imgClickAt(c2, imgNodeCenter(imgFindLabel(c2, "image", 0)))
	imgFrames(t, c2)
	if c2.Overlay().Count() != 1 {
		t.Fatal("Visible 别名应生效")
	}
	if len(visCalls) != 1 || visCalls[0] != [2]bool{true, false} {
		t.Fatalf("OnVisibleChange=%v", visCalls)
	}
}

func TestImagePreviewSrcAndPixel(t *testing.T) {
	thumb := makeSolid(40, 30, color.NRGBA{R: 220, G: 20, B: 20, A: 255})
	prev := makeSolid(80, 40, color.NRGBA{R: 20, G: 220, B: 20, A: 255})
	im := &Image{Src: thumb, PreviewSrc: prev, Width: 40, Height: 30}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	ib := imgFindLabel(c, "image-preview-img", 0).BoundsInRoot()
	if ib.W() != 80 || ib.H() != 40 {
		t.Fatalf("PreviewSrc 预览尺寸=%v×%v，want 80×40", ib.W(), ib.H())
	}
	pv := imgRGBv(c.Snapshot().Row(400)[500])
	rr, gg, bb := pv[0], pv[1], pv[2]
	if !nearInt(rr, 20, 4) || !nearInt(gg, 220, 4) || !nearInt(bb, 20, 4) {
		t.Fatalf("PreviewSrc 中心像素=(%d,%d,%d)，want (20,220,20)", rr, gg, bb)
	}
}

func TestImagePlaceholderVariants(t *testing.T) {
	// progress true 且 Src 非空：官方 showProgressOverlay 恒走占位壳。
	im := &Image{Src: makeSolid(10, 10, color.NRGBA{R: 200, A: 255}), Width: 100, Height: 100,
		HitLabel: "p-true", Placeholder: &ImagePlaceholder{Progress: &ImageProgressConfig{}}}
	c := imgTestStage(t, im)
	if imgFindLabel(c, "p-true-ink", 0) == nil {
		t.Fatal("progress=true 应有水墨层")
	}
	if imgFindLabel(c, "p-true-rail", 0) != nil {
		t.Fatal("无 percent 不应有 rail")
	}

	// percent 越界钳制与 render 参数
	var gotPct int
	var gotRail bool
	im2 := &Image{Src: nil, Width: 200, Height: 120, HitLabel: "p-render",
		Placeholder: &ImagePlaceholder{Progress: &ImageProgressConfig{
			Percent: imgF32(250),
			Render: func(progress ui.Widget, pct int) ui.Widget {
				gotPct = pct
				gotRail = progress != nil
				return Label{Text: "custom-render"}
			},
		}}}
	c2 := imgTestStage(t, im2)
	if imgFindLabel(c2, "p-render-content", 0) == nil {
		t.Fatal("render 内容层缺失")
	}
	ind := imgFindText(c2, "custom-render")
	if ind == nil {
		t.Fatal("render 自定义文本缺失")
	}
	if gotPct != 100 || !gotRail {
		t.Fatalf("render 参数 pct=%d rail=%v，want 100/true（越界钳制）", gotPct, gotRail)
	}

	// render 无 percent：progress 为 nil、pct=0
	var gotNilRail = false
	im3 := &Image{Src: nil, Width: 100, Height: 100, HitLabel: "p-render0",
		Placeholder: &ImagePlaceholder{Progress: &ImageProgressConfig{
			Render: func(progress ui.Widget, pct int) ui.Widget {
				gotNilRail = progress == nil
				return Label{Text: "loading"}
			},
		}}}
	c3 := imgTestStage(t, im3)
	if !gotNilRail {
		t.Fatal("无 percent 时 render 的 progress 应为 nil")
	}
	if imgFindText(c3, "loading") == nil {
		t.Fatal("render 文本 loading 缺失")
	}

	// 自定义节点 + 无 src → 占位壳 + 节点
	im4 := &Image{Src: nil, Width: 100, Height: 100, HitLabel: "p-node",
		Placeholder: &ImagePlaceholder{Node: Label{Text: "node-text"}}}
	c4 := imgTestStage(t, im4)
	if imgFindLabel(c4, "p-node-ink", 0) == nil || imgFindText(c4, "node-text") == nil {
		t.Fatal("自定义占位节点应渲染在水墨占位壳内")
	}

	// Loading + Src + Node → 图片 + image-placeholder 覆盖
	im5 := &Image{Src: makeSolid(100, 80, color.NRGBA{R: 30, G: 200, B: 60, A: 255}), Width: 100, Height: 80,
		HitLabel: "p-load", Loading: true,
		Placeholder: &ImagePlaceholder{Node: Label{Text: "加载中"}}}
	c5 := imgTestStage(t, im5)
	if imgFindLabel(c5, "p-load-placeholder", 0) == nil {
		t.Fatal("Loading 应渲染 image-placeholder 覆盖层")
	}
	// 图片角落仍可见（覆盖层仅居中内容，不遮角）
	rr, gg, bb := imgRGB(c5.Snapshot().Row(4)[4])
	if !nearInt(rr, 30, 6) || !nearInt(gg, 200, 6) || !nearInt(bb, 60, 6) {
		t.Fatalf("Loading 下缩略图角落像素=(%d,%d,%d)", rr, gg, bb)
	}
}

func TestImagePreviewRenderHooks(t *testing.T) {
	src := makeSolid(100, 80, color.NRGBA{R: 40, G: 140, B: 220, A: 255})
	var gotToolbar ImageToolbarInfo
	var gotRender ImageRenderInfo
	customCalls := 0
	im := &Image{Src: src, Width: 100, Height: 80, Alt: "pic", HitLabel: "hook-img",
		Preview: &ImagePreview{
			ImageRender: func(original ui.Widget, info ImageRenderInfo) ui.Widget {
				gotRender = info
				return Label{Text: "render-info"}
			},
			ToolbarRender: func(original ui.Widget, info ImageToolbarInfo) ui.Widget {
				customCalls++
				gotToolbar = info
				return Label{Text: "toolbar-info", Color: geom.RGBA(255, 255, 255)}
			},
		}}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "hook-img", 0)))
	imgFrames(t, c)
	if imgFindText(c, "render-info") == nil || imgFindText(c, "toolbar-info") == nil {
		t.Fatal("ImageRender/ToolbarRender 自定义内容未渲染")
	}
	if gotRender.Image.Alt != "pic" || gotRender.Image.Width != 100 || gotRender.Image.Height != 80 {
		t.Fatalf("ImageRender info.Image=%+v", gotRender.Image)
	}
	if gotToolbar.Current != 0 || gotToolbar.Total != 1 || gotToolbar.Image.Alt != "pic" {
		t.Fatalf("ToolbarRender info=%+v", gotToolbar)
	}
	if gotToolbar.Actions.OnClose == nil || gotToolbar.Actions.OnReset == nil {
		t.Fatal("ToolbarRender actions 回调缺失")
	}
	// 关闭后重开重新调用 ToolbarRender/ImageRender
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-close", 0)))
	imgFrames(t, c)
	if c.Overlay().Count() != 0 {
		t.Fatal("关闭钮应关闭预览")
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "hook-img", 0)))
	imgFrames(t, c)
	if customCalls < 2 {
		t.Fatalf("重开后自定义工具栏调用次数=%d，want >=2", customCalls)
	}
}

func TestImageFocusTrapFalseStillReceivesKeys(t *testing.T) {
	src := makeSolid(100, 80, color.NRGBA{R: 40, G: 140, B: 220, A: 255})
	group := NewImageGroup(
		NewImage(src, 60, 48),
		NewImage(makeSolid(100, 80, color.NRGBA{R: 220, G: 40, B: 40, A: 255}), 60, 48),
	)
	ft := false
	group.Preview = &ImagePreview{FocusTrap: &ft}
	c := imgTestStage(t, group)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeRight, Time: time.Now()})
	imgFrames(t, c)
	if imgFindText(c, "2 / 2") == nil {
		t.Fatal("FocusTrap=false 时预览根仍应承接 → 切图")
	}
}

func TestImagePlaceholderInkRendered(t *testing.T) {
	im := &Image{Width: 160, Height: 160, Placeholder: &ImagePlaceholder{Progress: &ImageProgressConfig{}}}
	c := imgTestStage(t, im)
	imgFrames(t, c)
	snap := c.Snapshot()
	colored, total := 0, 0
	maxDiff := 0
	for y := 0; y < 160; y += 4 {
		for x := 0; x < 160; x += 4 {
			r, g, b := imgRGB(snap.Row(y)[x])
			d := r
			if g > d {
				d = g
			}
			if b > d {
				d = b
			}
			m := r
			if g < m {
				m = g
			}
			if b < m {
				m = b
			}
			if d-m > 12 {
				colored++
			}
			if d-m > maxDiff {
				maxDiff = d - m
			}
			total++
		}
	}
	if colored*100/total < 25 {
		t.Fatalf("水墨占位彩色像素占比=%d/%d maxDiff=%d，预期 >=25%%（水墨层未绘制）", colored, total, maxDiff)
	}
}

func imgQuadImage() image.Image {
	// 100×50 四象限：TL 红 / TR 绿 / BL 蓝 / BR 黄（无 alpha）
	img := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			c := color.NRGBA{A: 255}
			switch {
			case x < 50 && y < 25:
				c.R, c.G, c.B = 255, 0, 0
			case x >= 50 && y < 25:
				c.R, c.G, c.B = 0, 255, 0
			case x < 50 && y >= 25:
				c.R, c.G, c.B = 0, 0, 255
			default:
				c.R, c.G, c.B = 255, 255, 0
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func imgNearRGB(px uint32, want [3]int, tol int) bool {
	r, g, b := imgRGB(px)
	return nearInt(r, want[0], tol) && nearInt(g, want[1], tol) && nearInt(b, want[2], tol)
}

// TestImagePreviewRotateFlipPixels 旋转/翻转必须作用到像素（软件后端
// DrawImage 按逆矩阵采样，不再只拉伸包围盒）。
func TestImagePreviewRotateFlipPixels(t *testing.T) {
	im := &Image{Src: imgQuadImage(), Width: 100, Height: 50}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	// 初始 100×50 居中：中心 (500,400)；象限采样 TL(485,390)/TR(515,390)/BL(485,410)/BR(515,410)
	snap := c.Snapshot()
	if !imgNearRGB(snap.Row(390)[485], [3]int{255, 0, 0}, 5) {
		t.Fatalf("初始 TL=%v，want 红", imgRGBv(snap.Row(390)[485]))
	}
	if !imgNearRGB(snap.Row(390)[515], [3]int{0, 255, 0}, 5) {
		t.Fatalf("初始 TR=%v，want 绿", imgRGBv(snap.Row(390)[515]))
	}
	// flipX：左右镜像（TL 绿 / TR 红 / BL 黄 / BR 蓝）
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-flip-x", 0)))
	imgFrames(t, c)
	snap = c.Snapshot()
	if !imgNearRGB(snap.Row(390)[485], [3]int{0, 255, 0}, 5) ||
		!imgNearRGB(snap.Row(390)[515], [3]int{255, 0, 0}, 5) ||
		!imgNearRGB(snap.Row(410)[485], [3]int{255, 255, 0}, 5) ||
		!imgNearRGB(snap.Row(410)[515], [3]int{0, 0, 255}, 5) {
		t.Fatalf("flipX 像素未镜像: TL=%v TR=%v BL=%v BR=%v",
			imgRGBv(snap.Row(390)[485]), imgRGBv(snap.Row(390)[515]),
			imgRGBv(snap.Row(410)[485]), imgRGBv(snap.Row(410)[515]))
	}
	// 再 flipY：上下镜像（TL 黄 / TR 蓝 / BL 绿 / BR 红）
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-flip-y", 0)))
	imgFrames(t, c)
	snap = c.Snapshot()
	if !imgNearRGB(snap.Row(390)[485], [3]int{255, 255, 0}, 5) ||
		!imgNearRGB(snap.Row(410)[515], [3]int{255, 0, 0}, 5) {
		t.Fatalf("flipY 像素未镜像: TL=%v BR=%v",
			imgRGBv(snap.Row(390)[485]), imgRGBv(snap.Row(410)[515]))
	}

	// 全新实例验证旋转左 90（-90）：右半蓝→上、左半红→下。
	half := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			cc := color.NRGBA{R: 255, A: 255}
			if x >= 50 {
				cc = color.NRGBA{B: 255, A: 255}
			}
			half.SetNRGBA(x, y, cc)
		}
	}
	im2 := &Image{Src: half, Width: 100, Height: 50}
	c2 := imgTestStage(t, im2)
	imgClickAt(c2, imgNodeCenter(imgFindLabel(c2, "image", 0)))
	imgFrames(t, c2)
	imgClickAt(c2, imgNodeCenter(imgFindLabel(c2, "image-rotate-left", 0)))
	imgFrames(t, c2)
	snap = c2.Snapshot()
	// 旋转后 50×100 居中：上半蓝、下半红
	if !imgNearRGB(snap.Row(380)[500], [3]int{0, 0, 255}, 5) {
		t.Fatalf("rotate-left 上半=%v，want 蓝", imgRGBv(snap.Row(380)[500]))
	}
	if !imgNearRGB(snap.Row(420)[500], [3]int{255, 0, 0}, 5) {
		t.Fatalf("rotate-left 下半=%v，want 红", imgRGBv(snap.Row(420)[500]))
	}
	// 旋转右 90 两次（-90→+90）：左半蓝→上，右半红→下→ 上红下蓝
	imgClickAt(c2, imgNodeCenter(imgFindLabel(c2, "image-rotate-right", 0)))
	imgFrames(t, c2)
	imgClickAt(c2, imgNodeCenter(imgFindLabel(c2, "image-rotate-right", 0)))
	imgFrames(t, c2)
	snap = c2.Snapshot()
	if !imgNearRGB(snap.Row(380)[500], [3]int{255, 0, 0}, 5) ||
		!imgNearRGB(snap.Row(420)[500], [3]int{0, 0, 255}, 5) {
		t.Fatalf("rotate-right 结果上=%v 下=%v，want 红/蓝",
			imgRGBv(snap.Row(380)[500]), imgRGBv(snap.Row(420)[500]))
	}
}

func TestImageGroupSwitchPixels(t *testing.T) {
	red := makeSolid(100, 80, color.NRGBA{R: 230, G: 20, B: 20, A: 255})
	blue := makeSolid(100, 80, color.NRGBA{R: 20, G: 20, B: 230, A: 255})
	g := NewImageGroup(NewImage(red, 80, 64), NewImage(blue, 80, 64))
	c := imgTestStage(t, g)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	if !imgNearRGB(c.Snapshot().Row(400)[500], [3]int{230, 20, 20}, 6) {
		t.Fatalf("组首图预览像素=%v，want 红", imgRGBv(c.Snapshot().Row(400)[500]))
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-next", 0)))
	imgFrames(t, c)
	if !imgNearRGB(c.Snapshot().Row(400)[500], [3]int{20, 20, 230}, 6) {
		t.Fatalf("组切图后预览像素=%v，want 蓝", imgRGBv(c.Snapshot().Row(400)[500]))
	}
}

func TestImagePreviewViewportLiveAndResize(t *testing.T) {
	src := makeSolid(300, 200, color.NRGBA{R: 80, G: 120, B: 200, A: 255})
	im := &Image{Src: src, Width: 100, Height: 75}
	c := imgTestStage(t, im)
	// 打开前先调整容器尺寸（不重建组件/不刷新 Build 视口快照）：预览须用实时视口
	c.Resize(1200, 900)
	imgFrames(t, c)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image", 0)))
	imgFrames(t, c)
	root := imgFindLabel(c, "image-preview", 0)
	mask := imgFindLabel(c, "image-preview-mask", 0)
	if root == nil || mask == nil {
		t.Fatal("缺少预览根/遮罩")
	}
	rb, mb := root.BoundsInRoot(), mask.BoundsInRoot()
	if rb.W() != 1200 || rb.H() != 900 || mb.W() != 1200 || mb.H() != 900 {
		t.Fatalf("预览根=%v×%v 遮罩=%v×%v，want 1200×900 铺满", rb.W(), rb.H(), mb.W(), mb.H())
	}
	closeN := imgFindLabel(c, "image-close", 0)
	if cb := closeN.BoundsInRoot(); cb.Min.X != 1200-12-42 || cb.Min.Y != 12 {
		t.Fatalf("开前调整后关闭钮位置=(%v,%v)，want (%v,12)", cb.Min.X, cb.Min.Y, 1200-12-42)
	}
	// 打开后再次调整尺寸：遮罩/控件同步铺满新视口（1200×900 -> 1400×1000）
	c.Resize(1400, 1000)
	imgFrames(t, c)
	root2 := imgFindLabel(c, "image-preview", 0)
	mask2 := imgFindLabel(c, "image-preview-mask", 0)
	if root2 == nil || mask2 == nil {
		t.Fatal("resize 后预览根/遮罩丢失")
	}
	rb2, mb2 := root2.BoundsInRoot(), mask2.BoundsInRoot()
	if rb2.W() != 1400 || rb2.H() != 1000 || mb2.W() != 1400 || mb2.H() != 1000 {
		t.Fatalf("resize 后预览根=%v×%v 遮罩=%v×%v，want 1400×1000 铺满", rb2.W(), rb2.H(), mb2.W(), mb2.H())
	}
	cb2 := imgFindLabel(c, "image-close", 0).BoundsInRoot()
	if cb2.Min.X != 1400-12-42 || cb2.Min.Y != 12 {
		t.Fatalf("resize 后关闭钮位置=(%v,%v)，want (%v,12)", cb2.Min.X, cb2.Min.Y, 1400-12-42)
	}
}

// imgCheckerPage 背景为 4px 灰度条纹 + 左上角图像，用于 backdrop blur 像素断言。
type imgCheckerPage struct {
	ui.Base
	img *Image
}

func (p *imgCheckerPage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Stack()
	root.SetSize2(1000, 800)
	bg := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		for x := 0; x < int(sz.W); x += 4 {
			c := geom.RGBA(255, 255, 255)
			if (x/4)%2 == 0 {
				c = geom.RGBA(0, 0, 0)
			}
			cv.FillRect(geom.RectXYWH(float32(x), 0, 4, sz.H), render.Fill(c))
		}
	}).SetSize2(1000, 800)
	root.Add(bg)
	n := ctx.Build(p.img)
	n.SetStackPosition(geom.Pt(40, 40))
	n.SetPositionKeepSize(true)
	root.Add(n)
	return root
}

func TestImageMaskBackdropBlurPixel(t *testing.T) {
	src := makeSolid(80, 60, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
	openBlur := func(blur bool) (*wg.Container, *Image) {
		im := &Image{Src: src, Width: 80, Height: 60, HitLabel: "blur-img",
			Preview: &ImagePreview{Mask: &ImageMask{Blur: blur}}}
		c := wg.NewHeadless(wg.DefaultOptions())
		t.Cleanup(c.Close)
		c.Resize(1000, 800)
		page := &imgCheckerPage{img: im}
		c.MountWidget(page)
		imgFrames(t, c)
		imgClickAt(c, imgNodeCenter(imgFindLabel(c, "blur-img", 0)))
		imgFrames(t, c)
		return c, im
	}
	stripeContrast := func(c *wg.Container) int {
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
		return maxV - minV
	}
	cClear, _ := openBlur(false)
	clearContrast := stripeContrast(cClear)
	cBlur, imBlur := openBlur(true)
	blurContrast := stripeContrast(cBlur)
	if clearContrast < 80 {
		t.Fatalf("无模糊遮罩下 4px 条纹对比=%d，基线异常", clearContrast)
	}
	if blurContrast > 40 {
		t.Fatalf("blur 遮罩下条纹对比=%d，未发生背景模糊（无模糊=%d）", blurContrast, clearContrast)
	}
	// 遮罩仍保留 45% 压暗：模糊后条纹均值应明显暗于背景均值 127
	snap := cBlur.Snapshot()
	sum, n := 0, 0
	for x := 600; x < 640; x++ {
		r, _, _ := imgRGB(snap.Row(200)[x])
		sum += r
		n++
	}
	avg := sum / n
	if avg > 100 || avg < 30 {
		t.Fatalf("模糊遮罩区域均值=%d，want ≈70（45%% 黑罩）", avg)
	}
	if imBlur.sess == nil || !imBlur.IsOpen() {
		t.Fatal("blur 预览未保持打开")
	}
}
