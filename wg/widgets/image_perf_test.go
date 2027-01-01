package widgets

import (
	"image/color"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

type imgRowStage struct {
	children []ui.Widget
}

func (p *imgRowStage) Build(ctx *ui.BuildContext) *scene.Node {
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(ctx.ThemeOr().Color.Surface)})
	root.SetSize2(1000, 800)
	row := scene.Flex(scene.Horizontal, 16)
	row.SetCrossAlign(scene.CrossStart)
	for _, w := range p.children {
		if ch := buildChild(ctx, w); ch != nil {
			row.Add(ch)
		}
	}
	root.Add(row)
	return root
}

func TestImageSharedRefPreviewReuseAndRelease(t *testing.T) {
	src := makeSolid(120, 90, color.NRGBA{R: 80, G: 140, B: 200, A: 255})
	im1 := &Image{Src: src, Width: 120, Height: 90, HitLabel: "shr-1"}
	im2 := &Image{Src: src, Width: 120, Height: 90, HitLabel: "shr-2"}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1000, 800)
	c.MountWidget(&imgRowStage{children: []ui.Widget{im1, im2}})
	imgFrames(t, c)
	// 同源共享 ImageRef：两个实例只转换/占一份像素。
	if im1.thumbRef == nil || im1.thumbRef != im2.thumbRef {
		t.Fatalf("同源实例应共享 ImageRef：im1=%p im2=%p", im1.thumbRef, im2.thumbRef)
	}
	// 预览复用缩略图引用，不重复转换。
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "shr-1", 0)))
	imgFrames(t, c)
	if im1.sess == nil || im1.sess.ref == nil || im1.sess.ref != im1.thumbRef {
		t.Fatalf("预览应复用缩略图 ImageRef：sess=%v thumb=%v", im1.sess, im1.thumbRef)
	}
	// 关闭后释放预览会话持有的引用。
	im1.Close()
	imgFrames(t, c)
	if im1.sess.ref != nil || im1.sess.refSrc != nil || im1.sess.refItem != nil {
		t.Fatal("关闭预览后会话 ImageRef 应释放")
	}
}

func TestImageGroupPreviewRefTracksCurrentAndClears(t *testing.T) {
	src1 := makeSolid(100, 80, color.NRGBA{R: 200, G: 60, B: 60, A: 255})
	src2 := makeSolid(100, 80, color.NRGBA{R: 60, G: 200, B: 60, A: 255})
	t1 := &Image{Src: src1, Width: 100, Height: 80}
	t2 := &Image{Src: src2, Width: 100, Height: 80}
	g := NewImageGroup(t1, t2)
	c := imgTestStage(t, g)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	if g.sess == nil || g.sess.ref == nil {
		t.Fatal("组预览未持有当前 ImageRef")
	}
	if g.sess.refItem != t1 || g.sess.ref != t1.thumbRef {
		t.Fatal("组预览当前引用应为首项缩略图引用")
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-next", 0)))
	imgFrames(t, c)
	if g.sess.refItem != t2 || g.sess.ref != t2.thumbRef {
		t.Fatal("切图后会话应只保留当前项引用")
	}
	g.Close()
	imgFrames(t, c)
	if g.sess.ref != nil || g.sess.refSrc != nil || g.sess.refItem != nil {
		t.Fatal("关闭组预览后会话 ImageRef 应释放")
	}
}
