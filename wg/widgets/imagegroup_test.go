package widgets

import (
	"image"
	"image/color"
	"strconv"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func mkTestImg(r, g, b uint8) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 15))
	for y := 0; y < 15; y++ {
		for x := 0; x < 20; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func imgFindText(c interface{ Walk(func(*scene.Node) bool) }, src string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if sp := n.Text(); sp != nil && sp.Src == src {
			out = n
			return false
		}
		return true
	})
	return out
}

func TestImageGroupLinearSwitchAndCallbacks(t *testing.T) {
	changes := [][2]int{}
	opens := [][2]int{}
	g := NewImageGroup(
		NewImage(mkTestImg(220, 40, 40), 100, 75),
		NewImage(mkTestImg(40, 220, 40), 100, 75),
		NewImage(mkTestImg(40, 40, 220), 100, 75),
	)
	g.Preview = &ImagePreview{
		OnChange:     func(cur, prev int) { changes = append(changes, [2]int{cur, prev}) },
		OnOpenChange: func(open bool, cur int) { opens = append(opens, [2]int{b2i(open), cur}) },
	}
	c := imgTestStage(t, g)
	if n := imgCountLabel(c, "image-group-thumb"); n != 3 {
		t.Fatalf("缩略图数量=%d，want 3", n)
	}
	// 点第一张打开
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	if c.Overlay().Count() != 1 || !g.IsOpen() {
		t.Fatalf("点击缩略图未打开预览 overlay=%d open=%v", c.Overlay().Count(), g.IsOpen())
	}
	if imgFindText(c, "1 / 3") == nil {
		t.Fatal("计数应为 1 / 3（1-based，斜杠两侧空格）")
	}
	if prev := imgFindLabel(c, "image-prev", 0); prev == nil || !prev.HitSpec().Disabled {
		t.Fatal("首张时 prev 应禁用")
	}
	if next := imgFindLabel(c, "image-next", 0); next == nil || next.HitSpec().Disabled {
		t.Fatal("首张时 next 应可用")
	}

	// 点右切到 2/3
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-next", 0)))
	imgFrames(t, c)
	if imgFindText(c, "2 / 3") == nil {
		t.Fatal("右切后计数应为 2 / 3")
	}
	if len(changes) != 1 || changes[0] != [2]int{1, 0} {
		t.Fatalf("OnChange=%v，want [[1 0]]", changes)
	}
	// 再右切到 3/3，next 禁用
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-next", 0)))
	imgFrames(t, c)
	if imgFindText(c, "3 / 3") == nil {
		t.Fatal("再右切后计数应为 3 / 3")
	}
	if next := imgFindLabel(c, "image-next", 0); next == nil || !next.HitSpec().Disabled {
		t.Fatal("末张时 next 应禁用")
	}
	// 末端继续点 next：不循环
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-next", 0)))
	imgFrames(t, c)
	if imgFindText(c, "3 / 3") == nil || g.Current() != 2 {
		t.Fatalf("末端 next 应 no-op，当前=%d", g.Current())
	}
	if len(changes) != 2 {
		t.Fatalf("边界点击不应触发 OnChange，实际 %d 次", len(changes))
	}

	// 键盘 ← 切回 2/3（预览根可聚焦承接按键）
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeLeft, Time: time.Now()})
	imgFrames(t, c)
	if imgFindText(c, "2 / 3") == nil {
		t.Fatal("键盘 ← 应切回 2 / 3")
	}
	// 键盘 → 再回 3/3；→ 在末端 no-op
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeRight, Time: time.Now()})
	imgFrames(t, c)
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeRight, Time: time.Now()})
	imgFrames(t, c)
	if g.Current() != 2 {
		t.Fatalf("键盘右切末端应保持 2，实际 %d", g.Current())
	}
	// Esc 关闭 → OnOpenChange(false, current)
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape, Time: time.Now()})
	imgFrames(t, c)
	if c.Overlay().Count() != 0 || g.IsOpen() {
		t.Fatal("Esc 应关闭组预览")
	}
	if len(opens) != 2 || opens[0] != [2]int{1, 0} || opens[1] != [2]int{0, 2} {
		t.Fatalf("OnOpenChange=%v，want [[1 0] [0 2]]", opens)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestImageGroupItemsAlbumMode(t *testing.T) {
	thumb := NewImage(mkTestImg(220, 40, 40), 100, 75)
	items := []*Image{
		NewImage(mkTestImg(220, 40, 40), 100, 75),
		NewImage(mkTestImg(40, 220, 40), 100, 75),
		NewImage(mkTestImg(40, 40, 220), 100, 75),
	}
	g := &ImageGroup{Thumbs: []*Image{thumb}, Items: items, Gap: 8}
	changes := 0
	g.Preview = &ImagePreview{OnChange: func(int, int) { changes++ }}
	c := imgTestStage(t, g)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	if imgFindText(c, "1 / 3") == nil {
		t.Fatal("相册模式应显示 1 / 3（items 长度）")
	}
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-next", 0)))
	imgFrames(t, c)
	if imgFindText(c, "2 / 3") == nil || changes != 1 {
		t.Fatalf("相册切图失败 text=%v changes=%d", imgFindText(c, "2 / 3") != nil, changes)
	}
}

func TestImageGroupControlledCurrentAndCountRender(t *testing.T) {
	cur := 1
	changes := [][2]int{}
	g := &ImageGroup{
		Thumbs: []*Image{
			NewImage(mkTestImg(200, 0, 0), 80, 60),
			NewImage(mkTestImg(0, 200, 0), 80, 60),
			NewImage(mkTestImg(0, 0, 200), 80, 60),
		},
		Preview: &ImagePreview{
			Current:     &cur,
			CountRender: func(c, total int) string { return "Current " + strconv.Itoa(c) + " / Total " + strconv.Itoa(total) },
			OnChange:    func(n, p int) { changes = append(changes, [2]int{n, p}) },
			Open:        boolPtr(true),
		},
	}
	c := imgTestStage(t, g)
	imgFrames(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("受控 open=true 应自动打开预览，overlay=%d", c.Overlay().Count())
	}
	if imgFindText(c, "Current 2 / Total 3") == nil {
		t.Fatal("CountRender 应收到 1-based current（2）与 total（3）")
	}
	// 点击 next：受控 Current 不变 → 显示仍 2/3，但 OnChange 收到 (2,1)
	if next := imgFindLabel(c, "image-next", 0); next == nil {
		t.Fatal("缺少 next")
	} else {
		imgClickAt(c, imgNodeCenter(next))
	}
	imgFrames(t, c)
	if imgFindText(c, "Current 2 / Total 3") == nil {
		t.Fatal("受控 Current=1 时点击 next 应保持显示 2/3")
	}
	if len(changes) != 1 || changes[0] != [2]int{2, 1} {
		t.Fatalf("OnChange=%v，want [[2 1]]", changes)
	}
	// 受控 open 变 false → 自动关闭
	g.Preview.Open = boolPtr(false)
	g.MarkDirty()
	imgFrames(t, c)
	if c.Overlay().Count() != 0 || g.IsOpen() {
		t.Fatalf("受控 open=false 应关闭预览 overlay=%d", c.Overlay().Count())
	}
}

func TestImageGroupTokensAndImageRender(t *testing.T) {
	g := &ImageGroup{
		Thumbs: []*Image{
			NewImage(mkTestImg(200, 0, 0), 80, 60),
			NewImage(mkTestImg(0, 200, 0), 80, 60),
		},
		Tokens: &ImageTokens{PreviewOperationSize: 20},
	}
	var renderInfoCurrent int
	g.Preview = &ImagePreview{
		ImageRender: func(original ui.Widget, info ImageRenderInfo) ui.Widget {
			renderInfoCurrent = info.Current
			return Label{Text: "custom-preview"}
		},
	}
	c := imgTestStage(t, g)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	// ImageRender 替换预览体：出现 custom-preview，且没有 preview-img
	if imgFindText(c, "custom-preview") == nil {
		t.Fatal("ImageRender 自定义内容未渲染")
	}
	if renderInfoCurrent != 0 {
		t.Fatalf("ImageRender info.Current=%d，want 0", renderInfoCurrent)
	}
	// Token 影响按钮尺寸：20+24=44；关闭钮 44×44；actions 宽=48+6*44+5*12=372
	closeBtn := imgFindLabel(c, "image-close", 0)
	if closeBtn == nil || closeBtn.BoundsInRoot().W() != 44 {
		t.Fatalf("token 下关闭钮宽=%v，want 44", func() float32 {
			if closeBtn == nil {
				return -1
			}
			return closeBtn.BoundsInRoot().W()
		}())
	}
	actions := imgFindLabel(c, "image-actions", 0)
	if actions == nil || actions.BoundsInRoot().W() != 372 {
		t.Fatalf("token 下 actions 宽=%v，want 372", func() float32 {
			if actions == nil {
				return -1
			}
			return actions.BoundsInRoot().W()
		}())
	}
}

func TestImageGroupRefCacheAndFallback(t *testing.T) {
	// 无红色源但组 Fallback 为绿色：预览体使用 Fallback 绘制。
	fallback := makeSolid(40, 30, color.NRGBA{R: 20, G: 210, B: 40, A: 255})
	g := &ImageGroup{
		Thumbs:   []*Image{NewImage(nil, 80, 60), NewImage(nil, 80, 60)},
		Fallback: fallback,
		Preview:  &ImagePreview{},
	}
	c := imgTestStage(t, g)
	imgClickAt(c, imgNodeCenter(imgFindLabel(c, "image-group-thumb", 0)))
	imgFrames(t, c)
	if imgFindLabel(c, "image-preview-img", 0) == nil {
		t.Fatal("组预览应渲染 image-preview-img（fallback 源）")
	}
	// 预览图中心像素 ≈ fallback 绿色
	snap := c.Snapshot()
	px := snap.Row(400)[500]
	rr, gg, bb := imgRGB(px)
	if !nearInt(rr, 20, 8) || !nearInt(gg, 210, 8) || !nearInt(bb, 40, 8) {
		t.Fatalf("组 fallback 预览中心像素=(%d,%d,%d)，want ≈(20,210,40)", rr, gg, bb)
	}
	_ = geom.Pt
}
