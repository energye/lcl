package widgets

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/ui"
)

func TestImageThumbnailDownscaleAndPreviewFull(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1200, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 1200; x++ {
			c := color.NRGBA{R: 220, G: 40, B: 40, A: 255}
			if x >= 600 {
				c = color.NRGBA{R: 40, G: 80, B: 220, A: 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	t1 := &Image{Src: src, Width: 100, Height: 80, HitLabel: "ds-1"}
	t2 := &Image{Src: src, Width: 100, Height: 80, HitLabel: "ds-2"}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	c.MountWidget(&imgRowStage{children: []ui.Widget{t1, t2}})
	imgFrames(t, c)
	if t1.thumbRef == nil || t1.thumbRefFull {
		t.Fatal("大源缩略图应使用降采样 ImageRef")
	}
	if t1.thumbRef.W != 100 || t1.thumbRef.H != 80 {
		t.Fatalf("缩略图引用尺寸=%d×%d，want 100×80", t1.thumbRef.W, t1.thumbRef.H)
	}
	if t1.thumbRef != t2.thumbRef {
		t.Fatal("同源同尺寸缩略图应共享降采样引用")
	}
	// 缩略图像素（左右半色）仍然正确。
	snap := c.Snapshot()
	r, _, b := imgRGB(snap.Row(30)[30])
	if r < 180 || b > 80 {
		t.Fatalf("缩略图左半像素=(%d,%d,%d)，want 红", r, 0, b)
	}
	// 打开预览取全分辨率引用（不复用缩略图），关闭后释放。
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "ds-1", 0)))
	imgFrames(t, c)
	if t1.sess == nil || t1.sess.ref == nil {
		t.Fatal("预览未取到全分辨率引用")
	}
	if t1.sess.ref == t1.thumbRef {
		t.Fatal("预览不应复用降采样缩略图引用")
	}
	if t1.sess.ref.W != 1200 || t1.sess.ref.H != 800 {
		t.Fatalf("预览引用尺寸=%d×%d，want 1200×800", t1.sess.ref.W, t1.sess.ref.H)
	}
	t1.Close()
	imgFrames(t, c)
	if t1.sess.ref != nil {
		t.Fatal("关闭预览后应释放全分辨率引用")
	}
}

func TestImagePreviewBlurCacheAcrossInteractions(t *testing.T) {
	src := makeSolid(80, 60, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
	im := &Image{Src: src, Width: 80, Height: 60, HitLabel: "blur-p1",
		Preview: &ImagePreview{Mask: &ImageMask{Blur: true}}}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	c.MountWidget(&imgCheckerPage{img: im})
	imgFrames(t, c)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "blur-p1", 0)))
	imgFrames(t, c)
	root := imgFindLabel(c, "image-preview", 0)
	mask := imgFindLabel(c, "image-preview-mask", 0)
	imgNode := imgFindLabel(c, "image-preview-img", 0)
	zi := imgFindLabel(c, "image-zoom-in", 0)
	if root == nil || mask == nil || imgNode == nil || zi == nil {
		t.Fatal("blur 预览节点缺失")
	}
	key := im.sess.blurKey
	if key == 0 {
		t.Fatal("blur 预览应分配缓存键")
	}
	// 交互（缩放/旋转/工具条 hover）不重建根与遮罩，缓存键不变。
	imgClickAt(c, zi.BoundsInRoot().Center())
	imgFrames(t, c)
	imgClickAt(c, imgFindLabel(c, "image-rotate-left", 0).BoundsInRoot().Center())
	imgFrames(t, c)
	p := imgFindLabel(c, "image-close", 0).BoundsInRoot().Center()
	beforeClose := imgRGBv(c.Snapshot().Row(int(p.Y))[int(p.X)-12])
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	imgFrames(t, c)
	afterClose := imgRGBv(c.Snapshot().Row(int(p.Y))[int(p.X)-12])
	if beforeClose == afterClose {
		t.Fatalf("blur 预览关闭钮 hover 无像素变化：%v==%v", beforeClose, afterClose)
	}
	if imgFindLabel(c, "image-preview", 0) != root || imgFindLabel(c, "image-preview-mask", 0) != mask {
		t.Fatal("hover/缩放/旋转不应重建预览根或遮罩")
	}
	if im.sess.blurKey != key {
		t.Fatalf("交互后 blur 缓存键变化：%d → %d", key, im.sess.blurKey)
	}
	if imgFindLabel(c, "image-preview-img", 0) != imgNode {
		t.Fatal("缩放/旋转不应重建默认预览图节点")
	}
	// 背景仍为模糊条纹（交互未破坏模糊结果；远端条纹对比低）。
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
		t.Fatalf("交互后 blur 条纹对比=%d，背景不再模糊", maxV-minV)
	}
	// 关闭后重开：新会话应换键（避免复用上一次打开的旧背景模糊）。
	im.Close()
	imgFrames(t, c)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "blur-p1", 0)))
	imgFrames(t, c)
	if im.sess.blurKey == key {
		t.Fatal("重新打开预览应更换 blur 缓存键")
	}
	im.Close()
	imgFrames(t, c)
}

func TestImageGroupPreviewItemsCache(t *testing.T) {
	thumbs := make([]*Image, 0, 40)
	for i := 0; i < 40; i++ {
		thumbs = append(thumbs, &Image{Src: makeSolid(8, 8, color.NRGBA{R: 100, G: 100, B: 100, A: 255}), Width: 8, Height: 8})
	}
	g := NewImageGroup(thumbs...)
	c := imgTestStage(t, g)
	_ = c
	items := g.previewItems()
	if len(items) != 40 {
		t.Fatalf("previewItems=%d，want 40", len(items))
	}
	if g.previewCache == nil || len(g.previewCache) != 40 {
		t.Fatal("Build 应填充预览项缓存")
	}
	items2 := g.previewItems()
	if len(items2) != len(items) || &items2[0] != &items[0] {
		t.Fatal("previewItems 应复用同一缓存切片（无重复分配）")
	}
}

func TestImagePreviewChromeHoverAndZoomInPlace(t *testing.T) {
	src := makeSolid(200, 150, color.NRGBA{R: 60, G: 140, B: 200, A: 255})
	im := &Image{Src: src, Width: 100, Height: 75, HitLabel: "p1-img"}
	c := imgTestStage(t, im)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "p1-img", 0)))
	imgFrames(t, c)
	root := imgFindLabel(c, "image-preview", 0)
	closeN := imgFindLabel(c, "image-close", 0)
	zoomIn := imgFindLabel(c, "image-zoom-in", 0)
	zoomOut := imgFindLabel(c, "image-zoom-out", 0)
	imgNode := imgFindLabel(c, "image-preview-img", 0)
	if root == nil || closeN == nil || zoomIn == nil || zoomOut == nil || imgNode == nil {
		t.Fatal("预览节点缺失")
	}
	// 关闭钮 hover：原地切换可见层，节点不重建，产生像素变化。
	p := closeN.BoundsInRoot().Center()
	before := imgRGBv(c.Snapshot().Row(int(p.Y))[int(p.X)-12])
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	imgFrames(t, c)
	after := imgRGBv(c.Snapshot().Row(int(p.Y))[int(p.X)-12])
	if imgFindLabel(c, "image-close", 0) != closeN {
		t.Fatal("hover 不应重建关闭钮节点")
	}
	if before == after {
		t.Fatalf("关闭钮 hover 无像素变化：before=%v after=%v", before, after)
	}
	if imgFindLabel(c, "image-preview", 0) != root {
		t.Fatal("hover 不应重建预览根")
	}
	// 缩放按钮：只更新图像变换 + zoom-out 禁用态，节点不重建。
	zi := zoomIn.BoundsInRoot().Center()
	imgClickAt(c, zi)
	imgFrames(t, c)
	if imgFindLabel(c, "image-preview-img", 0) != imgNode {
		t.Fatal("缩放不应重建预览图节点")
	}
	if imgFindLabel(c, "image-preview", 0) != root {
		t.Fatal("缩放不应重建预览根")
	}
	if zo := imgFindLabel(c, "image-zoom-out", 0); zo == nil || zo.HitSpec().Disabled {
		t.Fatal("缩放后 zoom-out 应原地更新为可用")
	}
	if im.sess.transform.Scale != 1.5 {
		t.Fatalf("缩放后 scale=%v，want 1.5", im.sess.transform.Scale)
	}
	// 点击仍可用（原地禁用态更新后交互正常）。
	zo := imgFindLabel(c, "image-zoom-out", 0)
	imgClickAt(c, zo.BoundsInRoot().Center())
	imgFrames(t, c)
	if im.sess.transform.Scale != 1 {
		t.Fatalf("zoom-out 后 scale=%v，want 1", im.sess.transform.Scale)
	}
	if zi2 := imgFindLabel(c, "image-zoom-out", 0); zi2 == nil || !zi2.HitSpec().Disabled {
		t.Fatal("缩回 1 后 zoom-out 应原地恢复禁用")
	}
	// 缩放后 hover 关闭钮仍原地生效（不被 SetHit 影响 hover 链）。
	p2 := closeN.BoundsInRoot().Center()
	before2 := imgRGBv(c.Snapshot().Row(int(p2.Y))[int(p2.X)-12])
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p2, PosRoot: p2, Time: time.Now()})
	imgFrames(t, c)
	after2 := imgRGBv(c.Snapshot().Row(int(p2.Y))[int(p2.X)-12])
	if before2 == after2 {
		t.Fatalf("缩放后关闭钮 hover 无像素变化：before=%v after=%v", before2, after2)
	}
	// 鼠标移出预览根后 hover 复原（leave 也走原地显隐）。
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: geom.Pt(5, 5), PosRoot: geom.Pt(5, 5), Time: time.Now()})
	imgFrames(t, c)
}
