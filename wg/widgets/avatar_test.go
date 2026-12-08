package widgets

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Avatar antd 5.29.3 语义（avatar-antd-parity）────────────────────

// avatarFindKind 返回子树内第一个指定 Kind 的节点。
func avatarFindKind(n *scene.Node, k scene.Kind) *scene.Node {
	if n == nil {
		return nil
	}
	if n.Kind() == k {
		return n
	}
	for _, ch := range n.Children() {
		if got := avatarFindKind(ch, k); got != nil {
			return got
		}
	}
	return nil
}

// avatarTextInk 返回子树内文本节点（KindText）列表。
func avatarTextInk(n *scene.Node, out *[]*scene.Node) {
	if n == nil {
		return
	}
	if n.Kind() == scene.KindText && n.Text() != nil {
		*out = append(*out, n)
	}
	for _, ch := range n.Children() {
		avatarTextInk(ch, out)
	}
}

// avatarTextAll 拼接子树全部文本（断言用）。
func avatarTextAll(n *scene.Node) string {
	var sb []byte
	var walk func(*scene.Node)
	walk = func(nd *scene.Node) {
		if nd.Kind() == scene.KindText && nd.Text() != nil {
			sb = append(sb, nd.Text().Src...)
		}
		for _, ch := range nd.Children() {
			walk(ch)
		}
	}
	walk(n)
	return string(sb)
}

// TestAvatarSizeAndFont 尺寸档与字号双通道（antd：命名尺寸文字 14、
// 图标 14/18/24；数值尺寸文字 18、图标 size/2）。
func TestAvatarSizeAndFont(t *testing.T) {
	cases := []struct {
		name    string
		av      *Avatar
		size    float32
		textPx  float32
		iconPx  float32
		hasIcon bool
	}{
		{"默认文字", &Avatar{Text: "U"}, 32, 14, 0, false},
		{"large 文字", &Avatar{Text: "U", SizePreset: AvatarSizeLarge}, 40, 14, 0, false},
		{"small 文字", &Avatar{Text: "U", SizePreset: AvatarSizeSmall}, 24, 14, 0, false},
		{"数值 48 文字", &Avatar{Text: "U", Size: 48}, 48, 18, 0, false},
		{"默认图标", &Avatar{Icon: "user"}, 32, 0, 18, true},
		{"large 图标", &Avatar{Icon: "user", SizePreset: AvatarSizeLarge}, 40, 0, 24, true},
		{"small 图标", &Avatar{Icon: "user", SizePreset: AvatarSizeSmall}, 24, 0, 14, true},
		{"数值 64 图标", &Avatar{Icon: "user", Size: 64}, 64, 0, 32, true},
	}
	for _, c := range cases {
		n := c.av.Build(testCtx())
		n.Layout(scene.Unbounded())
		if n.Size().W != c.size || n.Size().H != c.size {
			t.Fatalf("%s: 尺寸 = %v，应 %v", c.name, n.Size(), c.size)
		}
		if c.hasIcon {
			ic := avatarFindKind(n, scene.KindCustomPaint)
			if ic == nil || ic.Size().W != c.iconPx {
				t.Fatalf("%s: 图标尺寸 = %v，应 %v", c.name, ic.Size().W, c.iconPx)
			}
			continue
		}
		tn := avatarFindKind(n, scene.KindText)
		if tn == nil || tn.Text().Layout.Font.Size != c.textPx {
			t.Fatalf("%s: 文字字号 = %v，应 %v", c.name, tn.Text().Layout.Font.Size, c.textPx)
		}
	}
}

// TestAvatarTextScale 完整文本 + gap 缩放（antd setScaleParam：
// (size-2×gap)/文字宽，transform 绕中心）。
func TestAvatarTextScale(t *testing.T) {
	// 数值 40 → 文字 18px，"USER" 自然宽 44 → scale=32/44。
	av := &Avatar{Text: "USER", Size: 40}
	n := av.Build(testCtx())
	n.Layout(scene.Unbounded())
	if n.Size().W != 40 {
		t.Fatalf("头像尺寸 = %v", n.Size())
	}
	tn := avatarFindKind(n, scene.KindText)
	if tn == nil {
		t.Fatal("无文本节点")
	}
	if tn.Text().Src != "USER" {
		t.Fatalf("文本被截断: %q（antd 完整渲染 children）", tn.Text().Src)
	}
	if got := tn.Text().Layout.Font.Size; got != 18 {
		t.Fatalf("数值尺寸文字字号 = %v，应 18", got)
	}
	w := tn.Text().Layout.Size.W
	tr := avatarFindKind(n, scene.KindTransform)
	if tr == nil {
		t.Fatalf("文字宽 %v > 32 时应包 Transform 缩放层", w)
	}
	want := (float32(40) - 8) / w
	if math.Abs(float64(tr.Transform().A-want)) > 1e-4 {
		t.Fatalf("缩放 = %v，应 %v（(40-2×4)/%v）", tr.Transform().A, want, w)
	}
	// 默认 32 的 "U"（14px 宽 ~10 < 24）不缩放。
	n2 := (&Avatar{Text: "U"}).Build(testCtx())
	n2.Layout(scene.Unbounded())
	if avatarFindKind(n2, scene.KindTransform) != nil {
		t.Fatal("未超宽文本不应有缩放层")
	}
	// 命名 large "Edward"（14px 宽 46 > 32）缩放。
	n3 := (&Avatar{Text: "Edward", SizePreset: AvatarSizeLarge}).Build(testCtx())
	n3.Layout(scene.Unbounded())
	if avatarFindKind(n3, scene.KindTransform) == nil {
		t.Fatal("命名尺寸超宽文本应有缩放层")
	}
}

// TestAvatarColors 默认色（avatarBg=colorTextPlaceholder / avatarColor=colorTextLightSolid）。
func TestAvatarColors(t *testing.T) {
	th := theme.Default()
	n := (&Avatar{Text: "U"}).Build(testCtx())
	n.Layout(scene.Unbounded())
	if n.Box() == nil || n.Box().Fill.Color != th.Color.TextPlaceholder {
		t.Fatalf("默认底色 = %+v，应 TextPlaceholder %+v", n.Box(), th.Color.TextPlaceholder)
	}
	tn := avatarFindKind(n, scene.KindText)
	if tn.Text().Color != th.Color.OnPrimary {
		t.Fatalf("默认字色 = %+v，应 OnPrimary %+v", tn.Text().Color, th.Color.OnPrimary)
	}
	// 显式底色不自动反色（antd 由宿主 style 指定 color）。
	custom := (&Avatar{Text: "U", Color: geom.RGBA(253, 227, 207), TextColor: geom.RGBA(245, 106, 0)}).Build(testCtx())
	custom.Layout(scene.Unbounded())
	if custom.Box().Fill.Color != (geom.RGBA(253, 227, 207)) {
		t.Fatalf("自定义底 = %+v", custom.Box().Fill.Color)
	}
	if tn := avatarFindKind(custom, scene.KindText); tn.Text().Color != (geom.RGBA(245, 106, 0)) {
		t.Fatalf("自定义字 = %+v", tn.Text().Color)
	}
}

// TestAvatarShape 形状圆角（圆 50%；方 6/8/4；数值恒 6）。
func TestAvatarShape(t *testing.T) {
	cases := []struct {
		name   string
		av     *Avatar
		radius float32
	}{
		{"圆默认", &Avatar{Text: "U"}, 16},
		{"方默认", &Avatar{Text: "U", Shape: AvatarShapeSquare}, 6},
		{"方 large", &Avatar{Text: "U", Shape: AvatarShapeSquare, SizePreset: AvatarSizeLarge}, 8},
		{"方 small", &Avatar{Text: "U", Shape: AvatarShapeSquare, SizePreset: AvatarSizeSmall}, 4},
		{"方数值 64", &Avatar{Text: "U", Shape: AvatarShapeSquare, Size: 64}, 6},
	}
	for _, c := range cases {
		n := c.av.Build(testCtx())
		n.Layout(scene.Unbounded())
		if n.Box() == nil || n.Box().Radius != c.radius {
			t.Fatalf("%s: 圆角 = %v，应 %v", c.name, n.Box().Radius, c.radius)
		}
	}
}

// TestAvatarPriority 优先级 Src > Icon > Text。
func TestAvatarPriority(t *testing.T) {
	img := newTestImage(8)
	n := (&Avatar{Text: "U", Icon: "user", Src: img}).Build(testCtx())
	n.Layout(scene.Unbounded())
	if n.Kind() != scene.KindCustomPaint {
		t.Fatalf("Src 优先应走图片绘制，实际 Kind=%v", n.Kind())
	}
	n2 := (&Avatar{Text: "U", Icon: "user"}).Build(testCtx())
	n2.Layout(scene.Unbounded())
	if len(n2.Children()) != 1 || n2.Children()[0].HitSpec().Label != "icon" {
		t.Fatalf("Icon 应优先于 Text: children=%d", len(n2.Children()))
	}
}

// TestAvatarOnClick 点击回调（antd onClick）。
func TestAvatarOnClick(t *testing.T) {
	r := newControlRig()
	calls := 0
	n := r.mount(&Avatar{Text: "A", OnClick: func() { calls++ }})
	c := n.BoundsInRoot().Center()
	r.click(c.X, c.Y)
	if calls != 1 {
		t.Fatalf("点击回调 = %d 次，应 1", calls)
	}
}

// TestAvatarGroupOverlap 组内 -8 重叠（antd groupOverlapping=-marginXS）。
func TestAvatarGroupOverlap(t *testing.T) {
	g := &AvatarGroup{Children: []ui.Widget{
		&Avatar{Text: "张"}, &Avatar{Text: "李"}, &Avatar{Text: "王"},
	}}
	n := g.Build(testCtx())
	n.Layout(scene.Unbounded())
	ch := n.Children()
	if len(ch) != 3 {
		t.Fatalf("组内头像 = %d，应 3", len(ch))
	}
	x0 := ch[0].BoundsInRoot().Min.X
	for i, want := range []float32{0, 24, 48} {
		if got := ch[i].BoundsInRoot().Min.X - x0; got != want {
			t.Fatalf("第 %d 项 x = %v，应 %v（重叠 8）", i, got, want)
		}
	}
	if w := n.Size().W; w != 80 {
		t.Fatalf("组宽 = %v，应 80（32+24+24）", w)
	}
}

// TestAvatarGroupContext 组上下文（尺寸/形状/1px 组边框）+ 子覆盖。
func TestAvatarGroupContext(t *testing.T) {
	th := theme.Default()
	g := &AvatarGroup{
		Children: []ui.Widget{
			&Avatar{Text: "张"},
			&Avatar{Text: "李", Size: 20},
		},
		SizePreset: AvatarSizeLarge,
		Shape:      AvatarShapeSquare,
	}
	n := g.Build(testCtx())
	n.Layout(scene.Unbounded())
	ch := n.Children()
	if w := ch[0].Size().W; w != 40 {
		t.Fatalf("组上下文尺寸 = %v，应 large 40", w)
	}
	if r := ch[0].Box().Radius; r != 8 {
		t.Fatalf("组上下文方形圆角 = %v，应 8（large）", r)
	}
	if b := ch[0].Box().Border; b.StrokeWidth != 1 || b.Color != th.Color.Surface {
		t.Fatalf("组边框 = %+v，应 1px Surface", b)
	}
	if w := ch[1].Size().W; w != 20 {
		t.Fatalf("子头像自身尺寸应覆盖组上下文: %v", w)
	}
	if r := ch[1].Box().Radius; r != 6 {
		t.Fatalf("子数值尺寸方形圆角 = %v，应 6", r)
	}
}

// TestAvatarGroupMax 截断 + 尾项（antd max.count/常见语义）。
func TestAvatarGroupMax(t *testing.T) {
	avs := make([]ui.Widget, 5)
	for i, name := range []string{"张", "李", "王", "赵", "钱"} {
		avs[i] = &Avatar{Text: name}
	}
	g := &AvatarGroup{Children: avs, Max: 3, MaxColor: geom.RGBA(253, 227, 207), MaxTextColor: geom.RGBA(245, 106, 0)}
	n := g.Build(testCtx())
	n.Layout(scene.Unbounded())
	ch := n.Children()
	if len(ch) != 4 {
		t.Fatalf("Max=3 行数 = %d，应 4（3+尾项）", len(ch))
	}
	tail := ch[3]
	var inks []*scene.Node
	avatarTextInk(tail, &inks)
	if len(inks) != 1 || inks[0].Text().Src != "+2" {
		t.Fatalf("尾项文本 = %v，应 +2", inks)
	}
	if tail.Box().Fill.Color != (geom.RGBA(253, 227, 207)) {
		t.Fatalf("尾项底色 = %+v", tail.Box().Fill.Color)
	}
	if inks[0].Text().Color != (geom.RGBA(245, 106, 0)) {
		t.Fatalf("尾项字色 = %+v", inks[0].Text().Color)
	}
	// Max=0 或 >=n 不截断。
	if n2 := (&AvatarGroup{Children: avs}).Build(testCtx()); len(n2.Children()) != 5 {
		t.Fatalf("Max=0 行数 = %d，应 5", len(n2.Children()))
	}
	if n3 := (&AvatarGroup{Children: avs, Max: 9}).Build(testCtx()); len(n3.Children()) != 5 {
		t.Fatalf("Max>=n 行数 = %d，应 5", len(n3.Children()))
	}
}

// avatarGroupPage 是组浮层用例页（包 ui.Base 供 InvalidateRoot）。
type avatarGroupPage struct {
	ui.Base
	g *AvatarGroup
}

func (p *avatarGroupPage) Build(ctx *ui.BuildContext) *scene.Node {
	return p.g.Build(ctx)
}

// TestAvatarGroupPopoverHover 悬停尾项浮层显示隐藏成员（antd max.popover 默认 hover）。
func TestAvatarGroupPopoverHover(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 300)
	avs := make([]ui.Widget, 5)
	for i, name := range []string{"张", "李", "王", "赵", "钱"} {
		avs[i] = &Avatar{Text: name}
	}
	g := &AvatarGroup{Children: avs, Max: 3}
	c.MountWidget(&avatarGroupPage{g: g})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var tail *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "avatar" && avatarTextAll(n) == "+2" {
			tail = n
			return false
		}
		return true
	})
	if tail == nil {
		t.Fatal("未找到尾项头像")
	}
	b := tail.BoundsInRoot()
	pt := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if c.Overlay().Count() != 1 {
		t.Fatalf("悬停尾项浮层数 = %d，应 1", c.Overlay().Count())
	}
	// 浮层内容 = 隐藏成员（赵/钱），且不带组边框、继承默认尺寸 32。
	hiddenTexts := map[string]bool{"赵": true, "钱": true}
	var hidden []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "avatar" && n != tail && hiddenTexts[avatarTextAll(n)] {
			hidden = append(hidden, n)
		}
		return true
	})
	if len(hidden) != 2 {
		t.Fatalf("浮层隐藏成员 = %d，应 2", len(hidden))
	}
	for _, hn := range hidden {
		if hn.Size().W != 32 {
			t.Fatalf("浮层成员尺寸 = %v，应继承 32", hn.Size().W)
		}
		if hn.Box() != nil && hn.Box().Border.StrokeWidth != 0 {
			t.Fatalf("浮层成员不应带组边框: %+v", hn.Box().Border)
		}
	}
	// 离开尾项：100ms 延迟后关闭。
	c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: geom.Pt(590, 290), PosRoot: geom.Pt(590, 290), Time: time.Now()})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.Overlay().Count() != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if c.Overlay().Count() != 0 {
		t.Fatalf("离开后浮层未关闭: %d", c.Overlay().Count())
	}
}

// TestAvatarGroupPopoverClick 点击触发 toggle（antd max.popover.trigger=click）。
func TestAvatarGroupPopoverClick(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 300)
	avs := make([]ui.Widget, 4)
	for i, name := range []string{"甲", "乙", "丙", "丁"} {
		avs[i] = &Avatar{Text: name}
	}
	g := &AvatarGroup{Children: avs, Max: 2, MaxPopoverTrigger: AvatarPopoverClick}
	c.MountWidget(&avatarGroupPage{g: g})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	findTail := func() geom.Point {
		var tail *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "avatar" && avatarTextAll(n) == "+2" {
				tail = n
				return false
			}
			return true
		})
		if tail == nil {
			t.Fatal("未找到尾项头像")
		}
		b := tail.BoundsInRoot()
		return geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
	}
	click := func(pt geom.Point) {
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	click(findTail())
	if c.Overlay().Count() != 1 {
		t.Fatalf("点击尾项浮层数 = %d，应 1", c.Overlay().Count())
	}
	click(findTail())
	if c.Overlay().Count() != 0 {
		t.Fatalf("再次点击应关闭，浮层数 = %d", c.Overlay().Count())
	}
}

// newTestImage 生成 size×size 纯色测试位图。
func newTestImage(size int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, color.RGBA{R: 100, G: 120, B: 200, A: 255})
		}
	}
	return img
}
