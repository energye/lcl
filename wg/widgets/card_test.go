package widgets

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Card 对齐度量（antd 5.29.3 官方 UMD 实测基线）：
// 头 56（55 行 + 1 分隔线）、正文内距 24、actions 47（1 线 + 46 行，
// li margin 12 0 + 行盒 22）、描边 1px colorBorderSecondary（wg Split）。

func cardFindByLabel(root *scene.Node, label string, index int) *scene.Node {
	if root == nil {
		return nil
	}
	var out []*scene.Node
	var walk func(n *scene.Node)
	walk = func(n *scene.Node) {
		if n.HitSpec().Label == label {
			out = append(out, n)
		}
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(root)
	if index < len(out) {
		return out[index]
	}
	return nil
}

func cardFindByText(root *scene.Node, s string) *scene.Node {
	var out *scene.Node
	var walk func(n *scene.Node)
	walk = func(n *scene.Node) {
		if out == nil && n.Kind() == scene.KindText && n.Text() != nil && n.Text().Src == s {
			out = n
			return
		}
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(root)
	return out
}

// cardRel 返回节点相对卡片左上角的位置。
func cardRel(card, n *scene.Node) geom.Point {
	return n.BoundsInRoot().Min.Sub(card.BoundsInRoot().Min)
}

func TestCardMetricsBordered(t *testing.T) {
	th := theme.Default()
	c := NewCard(&Label{Text: "正文"})
	c.Title = Label{Text: "标题", Size: th.Font.SizeLG, Weight: text.SemiBold}
	n := c.Build(testCtx())
	n.SetWidth(300)
	n.Layout(scene.Unbounded())

	bs := n.Box()
	if bs == nil {
		t.Fatal("Card 外层缺少 BoxSpec")
	}
	if bs.Fill.Style != render.StyleFill || bs.Fill.Color != th.Color.Surface || bs.Radius != th.Radius.LG {
		t.Fatalf("Card 底/圆角 = fill%+v radius%v，应 Surface/LG", bs.Fill, bs.Radius)
	}
	if bs.Shadow != nil {
		t.Fatal("outlined（默认）不应有阴影")
	}
	if bs.Border.Style != render.StyleStroke || bs.Border.StrokeWidth != 1 || bs.Border.Color != th.Color.Split {
		t.Fatalf("Card 描边 = %+v，应 1px Split（colorBorderSecondary）", bs.Border)
	}

	head := cardFindByLabel(n, "card-head", 0)
	if head == nil {
		t.Fatal("缺少 card-head")
	}
	if h := head.Size().H; h != 56 {
		t.Fatalf("头高 = %v，应 56（55 行 + 1 线）", h)
	}
	div := cardFindByLabel(n, "card-divider", 0)
	if div == nil || div.Size().H != 1 {
		t.Fatal("缺少 1px 头部分隔线")
	}
	if p := cardRel(n, div); p.Y != 56 {
		t.Fatalf("分隔线相对 y = %v，应 56（1 描边 + 55 行）", p.Y)
	}
	title := cardFindByText(n, "标题")
	if title == nil {
		t.Fatal("缺少标题节点")
	}
	if p := cardRel(n, title); p.X != 25 {
		t.Fatalf("标题 x = %v，应 25（1 描边 + 24 头内距）", p.X)
	}
	if f := title.Text().LayoutFont; f.Weight != text.SemiBold || f.Size != 16 {
		t.Fatalf("标题字 = %v/%v，应 16/SemiBold", f.Size, f.Weight)
	}
	body := cardFindByLabel(n, "card-body", 0)
	if body == nil {
		t.Fatal("缺少 card-body")
	}
	content := cardFindByText(n, "正文")
	if p := cardRel(n, content); p.X != 25 || p.Y != 80 {
		t.Fatalf("正文位置 = %v，应 (25,80)（1+24 / 1+56-1+24）", p)
	}
}

func TestCardActionsMetrics(t *testing.T) {
	th := theme.Default()
	c := NewCard(&Label{Text: "正文"})
	c.Title = Label{Text: "标题"}
	c.Actions = []ui.Widget{&Label{Text: "收藏"}, &Label{Text: "编辑"}, &Label{Text: "分享"}}
	n := c.Build(testCtx())
	n.SetWidth(300)
	n.Layout(scene.Unbounded())

	actions := cardFindByLabel(n, "card-actions", 0)
	if actions == nil {
		t.Fatal("缺少 card-actions")
	}
	if h := actions.Size().H; h != 47 {
		t.Fatalf("actions 高 = %v，应 47（1 线 + 46 行）", h)
	}
	bs := actions.Box()
	if bs == nil || bs.Corners == nil || bs.Corners.BR != th.Radius.LG || bs.Corners.BL != th.Radius.LG {
		t.Fatalf("actions 分角圆角缺失/错误: %+v", bs)
	}
	if d := cardFindByLabel(actions, "card-actions-divider", 0); d == nil || d.Size().H != 1 {
		t.Fatal("缺少 actions 顶部通栏线")
	}
	items := []*scene.Node{
		cardFindByLabel(actions, "card-action-item", 0),
		cardFindByLabel(actions, "card-action-item", 1),
		cardFindByLabel(actions, "card-action-item", 2),
	}
	w0 := items[0].BoundsInRoot().W()
	for i, it := range items {
		if it == nil {
			t.Fatalf("缺少第 %d 个操作项", i)
		}
		if d := it.BoundsInRoot().W() - w0; d < -0.01 || d > 0.01 {
			t.Fatalf("操作项宽度不等: [0]=%v [%d]=%v", w0, i, it.BoundsInRoot().W())
		}
		if it.HitSpec().Cursor != scene.CursorPointer {
			t.Fatalf("操作项光标 = %v，应 Pointer", it.HitSpec().Cursor)
		}
	}
	seps := []*scene.Node{
		cardFindByLabel(actions, "card-action-sep", 0),
		cardFindByLabel(actions, "card-action-sep", 1),
	}
	for i, sp := range seps {
		if sp == nil {
			t.Fatalf("缺少第 %d 条竖分隔线", i)
		}
		if sp.Size().W != 1 || sp.Size().H != 22 {
			t.Fatalf("竖分隔线尺寸 = %+v，应 1×22", sp.Size())
		}
	}
	// 操作项内容水平居中。
	lbl := cardFindByText(items[0], "收藏")
	if lbl == nil {
		t.Fatal("缺少操作项文字")
	}
	ib := items[0].BoundsInRoot()
	lb := lbl.BoundsInRoot()
	leftGap := lb.Min.X - ib.Min.X
	rightGap := ib.Max.X - lb.Max.X
	if d := leftGap - rightGap; d < -0.5 || d > 0.5 {
		t.Fatalf("操作项文字未居中: 左 %v 右 %v", leftGap, rightGap)
	}
}

// cardCoverProbe 是自然高 120、宽自适应的封面测试内容。
type cardCoverProbe struct{ ui.Base }

func (cardCoverProbe) Build(ctx *ui.BuildContext) *scene.Node {
	return scene.Flex(scene.Horizontal, 0).SetHeight(120)
}

func TestCardCoverBleed(t *testing.T) {
	// 有头部：cover 位于头下，左右出血 1px 盖边框，全面宽。
	c := NewCard(&Label{Text: "正文"})
	c.Title = Label{Text: "标题"}
	c.Cover = cardCoverProbe{}
	n := c.Build(testCtx())
	n.SetWidth(240)
	n.Layout(scene.Unbounded())
	cover := cardFindByLabel(n, "card-cover", 0)
	if cover == nil {
		t.Fatal("缺少 card-cover")
	}
	if cb := cover.BoundsInRoot(); cb.W() != 240 || cb.H() != 120 {
		t.Fatalf("cover 尺寸 = %v×%v，应 240×120（全面宽+出血）", cb.W(), cb.H())
	}
	if p := cardRel(n, cover); p.X != 0 {
		t.Fatalf("cover x = %v，应 0（左右 -1 出血）", p.X)
	}
	if p := cardRel(n, cover); p.Y != 56 {
		t.Fatalf("cover y = %v，应 56（1 描边 + 56 头 −1 消缝）", p.Y)
	}

	// 无头部：cover 顶部出血 1px，起点对齐卡片外缘。
	c2 := NewCard(&Label{Text: "正文"})
	c2.Cover = cardCoverProbe{}
	n2 := c2.Build(testCtx())
	n2.SetWidth(240)
	n2.Layout(scene.Unbounded())
	cover2 := cardFindByLabel(n2, "card-cover", 0)
	if p := cardRel(n2, cover2); p.X != 0 || p.Y != 0 {
		t.Fatalf("无头部 cover 起点 = %v，应 (0,0)", p)
	}
	if w := cover2.BoundsInRoot().W(); w != 240 {
		t.Fatalf("无头部 cover 宽 = %v，应 240（全面宽）", w)
	}
}

func TestCardElevatedBorderless(t *testing.T) {
	c := NewCard(&Label{Text: "正文"})
	c.Title = Label{Text: "标题"}
	c.Elevated = true
	n := c.Build(testCtx())
	n.SetWidth(300)
	n.Layout(scene.Unbounded())

	bs := n.Box()
	if bs.Border.Style == render.StyleStroke || bs.Border.Color.A != 0 {
		t.Fatalf("borderless 不应有描边: %+v", bs.Border)
	}
	if bs.Shadow == nil || bs.Shadow.Color.A == 0 {
		t.Fatal("borderless 缺少阴影（boxShadowTertiary 单层近似）")
	}
	title := cardFindByText(n, "标题")
	if p := cardRel(n, title); p.X != 24 {
		t.Fatalf("borderless 标题 x = %v，应 24（无描边让位）", p.X)
	}
	content := cardFindByText(n, "正文")
	if p := cardRel(n, content); p.X != 24 || p.Y != 79 {
		t.Fatalf("borderless 正文位置 = %v，应 (24,79)（56−1+24）", p)
	}
}
