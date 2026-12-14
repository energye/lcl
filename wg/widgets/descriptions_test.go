package widgets

import (
	"reflect"
	"strings"
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── 行分组（官方 useRow/getCalcRows 语义）──────────────────────────

func descSpans(rows [][]descSpanItem) [][]int {
	out := make([][]int, len(rows))
	for i, r := range rows {
		for _, s := range r {
			out[i] = append(out[i], s.Span)
		}
	}
	return out
}

func TestDescGroupRowsBasic(t *testing.T) {
	items := make([]DescriptionItem, 5)
	rows := descGroupRows(items, 3)
	want := [][]int{{1, 1, 1}, {1, 2}} // 官方行尾拉伸：末项 1→2
	if got := descSpans(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows=%v want %v", got, want)
	}
	// 项索引保持原序。
	if rows[1][1].Index != 4 || rows[0][2].Index != 2 {
		t.Fatalf("索引错位：%v", rows)
	}
}

func TestDescGroupRowsExactFill(t *testing.T) {
	items := []DescriptionItem{{Span: 2}, {}, {Span: 3}}
	rows := descGroupRows(items, 3)
	want := [][]int{{2, 1}, {3}}
	if got := descSpans(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows=%v want %v", got, want)
	}
}

func TestDescGroupRowsTruncate(t *testing.T) {
	// 行尾 span 超出 column：截断到剩余列（官方 exceed 告警情况）。
	items := []DescriptionItem{{Span: 2}, {Span: 3}}
	rows := descGroupRows(items, 3)
	want := [][]int{{2, 1}}
	if got := descSpans(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows=%v want %v", got, want)
	}
}

func TestDescGroupRowsFilled(t *testing.T) {
	items := []DescriptionItem{{}, {Filled: true}, {}, {Filled: true}, {}}
	rows := descGroupRows(items, 3)
	// filled 断行；经过行尾拉伸：行0 [1,1] 末项→2；行1 [1] 末项→3；
	// 行2 [1] 末项→3。
	want := [][]int{{1, 2}, {1, 2}, {3}}
	if got := descSpans(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows=%v want %v", got, want)
	}
}

func TestDescGroupRowsSpanClampZero(t *testing.T) {
	rows := descGroupRows([]DescriptionItem{{Span: -1}}, 2)
	if got := descSpans(rows); !reflect.DeepEqual(got, [][]int{{2}}) {
		t.Fatalf("rows=%v", got)
	}
}

// ── 列宽求解（CSS 2.1 §17.5.2 近似）────────────────────────────────

func TestDescSolveColumnsEqual(t *testing.T) {
	// 4 列，需求均一且不足目标宽：等分。
	cells := []descColCell{
		{Start: 0, Span: 1, Min: 50, Max: 50},
		{Start: 1, Span: 1, Min: 50, Max: 50},
		{Start: 2, Span: 1, Min: 50, Max: 50},
		{Start: 3, Span: 1, Min: 50, Max: 50},
	}
	w := descSolveColumns(4, cells, 400)
	for i, v := range w {
		if !approx(v, 100) {
			t.Fatalf("col%d=%v，want 100（%v）", i, v, w)
		}
	}
}

func TestDescSolveColumnsSpanDistributes(t *testing.T) {
	// 跨列内容需求超过所在列已有和：差额均摊到覆盖列。
	cells := []descColCell{
		{Start: 0, Span: 1, Min: 80, Max: 80},
		{Start: 1, Span: 3, Min: 240, Max: 240}, // 覆盖 1..3
	}
	w := descSolveColumns(4, cells, 400)
	if w[0] < 79.9 || w[1] < 79.9 || w[2] < 79.9 || w[3] < 79.9 {
		t.Fatalf("跨列均摊不足：%v", w)
	}
	if !approx(w[0]+w[1]+w[2]+w[3], 400) {
		t.Fatalf("总和 %v", w[0]+w[1]+w[2]+w[3])
	}
}

func TestDescSolveColumnsShrink(t *testing.T) {
	// 目标宽 < Σmin：按 min 比例收缩且总和精确。
	cells := []descColCell{
		{Start: 0, Span: 1, Min: 100, Max: 200},
		{Start: 1, Span: 1, Min: 100, Max: 200},
	}
	w := descSolveColumns(2, cells, 100)
	if !approx(w[0]+w[1], 100) {
		t.Fatalf("总和=%v", w[0]+w[1])
	}
}

// ── 布局几何（无头容器真布局）─────────────────────────────────────

type descTestPage struct {
	ui.Base
	d *Descriptions
}

func (p *descTestPage) Build(ctx *ui.BuildContext) *scene.Node {
	return p.d.Build(ctx)
}

func descMount(t *testing.T, d *Descriptions) *wg.Container {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(900, 900)
	c.MountWidget(&descTestPage{d: d})
	frame(t, c)
	return c
}

func descTextContains(n *scene.Node, sub string) bool {
	found := false
	n.Walk(func(ch *scene.Node) bool {
		if sp := ch.Text(); sp != nil && strings.Contains(sp.Src, sub) {
			found = true
			return false
		}
		return true
	})
	return found
}

func descFind(c *wg.Container, label, text string) *scene.Node {
	var found *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if found != nil {
			return false
		}
		if n.HitSpec().Label != label {
			return true
		}
		if text != "" && !descTextContains(n, text) {
			return true
		}
		found = n
		return false
	})
	return found
}

func descFindText(c *wg.Container, src string) *scene.Node {
	var found *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if found != nil {
			return false
		}
		if n.Kind() == scene.KindText && n.Text() != nil && n.Text().Src == src {
			found = n
			return false
		}
		return true
	})
	return found
}

func TestDescriptionsPlainGeometry(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{
		{Label: "用户名", Content: "张三"},
		{Label: "城市", Content: "杭州"},
		{Label: "电话", Content: "123"},
		{Label: "备注", Content: "跨列", Span: 2},
		{Label: "尾", Content: "x"},
	})
	d.Width = 600
	d.Columns = 3
	c := descMount(t, d)

	first := descFind(c, "desc-label", "用户名")
	if first == nil {
		t.Fatal("首个 label 格缺失")
	}
	b := first.BoundsInRoot()
	if !approx(b.W(), 200) || !approx(b.H(), 39) {
		t.Fatalf("首 label 格 %v，want 200×39（1+22+16）", b)
	}
	lt := descFindText(c, "用户名")
	if lt == nil {
		t.Fatal("label 文本缺失")
	}
	lb := lt.BoundsInRoot()
	if !approx(lb.Min.X, b.Min.X+1) || !approx(lb.Min.Y, b.Min.Y+1) {
		t.Fatalf("label 文本原点 %v，want 格+1,1（UA 内距）", lb.Min)
	}
	// 冒号是独立文本节点，content 在冒号后 8px。
	colon := descFindText(c, ":")
	if colon == nil {
		t.Fatal("冒号文本缺失（无边框默认显示）")
	}
	cb := colon.BoundsInRoot()
	if !approx(cb.Min.X, lb.Max.X+2) {
		t.Fatalf("冒号 x=%v，want label 右缘+2=%v", cb.Min.X, lb.Max.X+2)
	}
	content := descFindText(c, "张三")
	if content == nil {
		t.Fatal("content 文本缺失")
	}
	if !approx(content.BoundsInRoot().Min.X, cb.Max.X+8) {
		t.Fatalf("content x=%v，want 冒号右缘+8=%v", content.BoundsInRoot().Min.X, cb.Max.X+8)
	}
	// 第二行（备注 span=2 → 拉伸到 2？不：column=3 行 [电话,备注] 行尾
	// 拉伸备注 1→2，行占满 3）。
	row2 := descFind(c, "desc-label", "备注")
	b2 := row2.BoundsInRoot()
	if !approx(b2.Min.Y, b.Max.Y) {
		t.Fatalf("第二行 y=%v，want 首行底 %v（无行距）", b2.Min.Y, b.Max.Y)
	}
	span := descFind(c, "desc-label", "备注")
	if !approx(span.BoundsInRoot().W(), 400) {
		t.Fatalf("span2 格宽 %v，want 400（600×2/3）", span.BoundsInRoot().W())
	}
}

func TestDescriptionsBorderedGeometry(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{
		{Label: "用户名", Content: "张三"},
		{Label: "城市", Content: "杭州"},
		{Label: "电话", Content: "123"},
		{Label: "备注", Content: "无"},
	})
	d.Width = 600
	d.Columns = 2
	d.Bordered = true
	d.Title = "用户信息"
	c := descMount(t, d)

	title := descFind(c, "descriptions-title", "")
	if title == nil {
		t.Fatal("标题缺失")
	}
	tb := title.BoundsInRoot()
	// 标题 16/24，header 高 24；view 顶 = 标题底 + 20。
	view := descFind(c, "descriptions-view", "")
	if view == nil {
		t.Fatal("view 缺失")
	}
	vb := view.BoundsInRoot()
	if !approx(vb.Min.Y, tb.Max.Y+20) {
		t.Fatalf("view 顶 %v，want 标题底+20=%v", vb.Min.Y, tb.Max.Y+20)
	}
	if !approx(vb.W(), 600) {
		t.Fatalf("view 宽 %v，want 600（border-box）", vb.W())
	}
	label := descFind(c, "desc-label", "用户名")
	if label == nil {
		t.Fatal("label 格缺失")
	}
	lb := label.BoundsInRoot()
	if !approx(lb.H(), 54) { // 16+22+16
		t.Fatalf("bordered 行高 %v，want 54", lb.H())
	}
	text := descFindText(c, "用户名")
	tb2 := text.BoundsInRoot()
	if !approx(tb2.Min.X, lb.Min.X+24) || !approx(tb2.Min.Y, lb.Min.Y+16) {
		t.Fatalf("label 文本原点 %v，want 格+24,16", tb2.Min)
	}
	// 冒号在 bordered 隐藏。
	if colon := descFindText(c, ":"); colon != nil && colon.BoundsInRoot().Max.Y > vb.Min.Y-1 && colon.BoundsInRoot().Min.Y >= vb.Min.Y {
		t.Fatalf("bordered 不应渲染冒号：%v", colon.BoundsInRoot())
	}
	// 内容格在 label 格右侧（中间 1px 分隔线）。
	content := descFind(c, "desc-value", "张三")
	cb := content.BoundsInRoot()
	if !approx(cb.Min.X, lb.Max.X+1) {
		t.Fatalf("content 格 x=%v，want label 右+1（分隔线）=%v", cb.Min.X, lb.Max.X+1)
	}
	// 第二行在首行下 1px 线之后。
	label2 := descFind(c, "desc-label", "电话")
	if !approx(label2.BoundsInRoot().Min.Y, lb.Max.Y+1) {
		t.Fatalf("第二行 y=%v，want %v", label2.BoundsInRoot().Min.Y, lb.Max.Y+1)
	}
}

func TestDescriptionsVertical(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{
		{Label: "实例", Content: "i-1"},
		{Label: "规格", Content: "8C"},
	})
	d.Width = 600
	d.Columns = 2
	d.Vertical = true
	c := descMount(t, d)

	l1 := descFind(c, "desc-label", "实例")
	v1 := descFind(c, "desc-value", "i-1")
	lb, vb := l1.BoundsInRoot(), v1.BoundsInRoot()
	if !(vb.Min.Y >= lb.Max.Y) {
		t.Fatalf("竖排 content 应在 label 下方：label %v content %v", lb, vb)
	}
	if !approx(lb.W(), 300) || !approx(vb.W(), 300) {
		t.Fatalf("竖排列宽 label=%v content=%v，want 300（600/2）", lb.W(), vb.W())
	}
	// 竖排无边框冒号可见。
	if descFindText(c, ":") == nil {
		t.Fatal("竖排无边框冒号缺失")
	}
}

func TestDescriptionsVerticalBordered(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{
		{Label: "实例", Content: "i-1"},
	})
	d.Width = 600
	d.Columns = 1
	d.Vertical = true
	d.Bordered = true
	c := descMount(t, d)

	l := descFind(c, "desc-label", "实例")
	v := descFind(c, "desc-value", "i-1")
	if !approx(l.BoundsInRoot().H(), 54) || !approx(v.BoundsInRoot().H(), 54) {
		t.Fatalf("竖排 bordered 行高 label=%v content=%v，want 54", l.BoundsInRoot().H(), v.BoundsInRoot().H())
	}
	if v.BoundsInRoot().Min.Y < l.BoundsInRoot().Max.Y {
		t.Fatalf("content 行应在 label 行下：%v / %v", l.BoundsInRoot(), v.BoundsInRoot())
	}
	if descFindText(c, ":") != nil {
		t.Fatal("竖排 bordered 不应渲染冒号")
	}
}

func TestDescriptionsColonOff(t *testing.T) {
	off := false
	d := NewDescriptions([]DescriptionItem{{Label: "用户名", Content: "张三"}})
	d.Width = 600
	d.Columns = 1
	d.Colon = &off
	c := descMount(t, d)
	if descFindText(c, ":") != nil {
		t.Fatal("Colon=false 仍渲染冒号")
	}
	// 官方 item-no-colon 只把字形置空，2/8 边距仍在：content 起点 =
	// label 右缘 + 2 + 0 + 8。
	lt := descFindText(c, "用户名")
	ct := descFindText(c, "张三")
	if !approx(ct.BoundsInRoot().Min.X, lt.BoundsInRoot().Max.X+2+8) {
		t.Fatalf("content x=%v，want label 右+10=%v", ct.BoundsInRoot().Min.X, lt.BoundsInRoot().Max.X+10)
	}
}

func TestDescriptionsSize(t *testing.T) {
	mk := func(size DescriptionsSize, bordered bool) *scene.Node {
		d := NewDescriptions([]DescriptionItem{{Label: "a", Content: "b"}, {Label: "c", Content: "d"}})
		d.Width = 400
		d.Columns = 1
		d.Size = size
		d.Bordered = bordered
		c := descMount(t, d)
		return descFind(c, "desc-label", "a")
	}
	if h := mk(DescSizeDefault, true).BoundsInRoot().H(); !approx(h, 54) {
		t.Fatalf("bordered default 行高 %v，want 54", h)
	}
	if h := mk(DescSizeMiddle, true).BoundsInRoot().H(); !approx(h, 46) {
		t.Fatalf("bordered middle 行高 %v，want 46（12+22+12）", h)
	}
	if h := mk(DescSizeSmall, true).BoundsInRoot().H(); !approx(h, 38) {
		t.Fatalf("bordered small 行高 %v，want 38（8+22+8）", h)
	}
	if h := mk(DescSizeDefault, false).BoundsInRoot().H(); !approx(h, 39) {
		t.Fatalf("plain default 行高 %v，want 39", h)
	}
	if h := mk(DescSizeMiddle, false).BoundsInRoot().H(); !approx(h, 35) {
		t.Fatalf("plain middle 行高 %v，want 35（1+22+12）", h)
	}
	if h := mk(DescSizeSmall, false).BoundsInRoot().H(); !approx(h, 31) {
		t.Fatalf("plain small 行高 %v，want 31（1+22+8）", h)
	}
}

func TestDescriptionsWrapHeight(t *testing.T) {
	// 长内容在窄格内换行 → 行高随内容（不再固定 34）。
	d := NewDescriptions([]DescriptionItem{
		{Label: "备注", Content: "loooooooooooooooooooooooooooooooooooooong"},
	})
	d.Width = 200
	d.Columns = 1
	c := descMount(t, d)
	label := descFind(c, "desc-label", "备注")
	if label.BoundsInRoot().H() < 39 {
		t.Fatalf("换行行高 %v，应 > 单行 39", label.BoundsInRoot().H())
	}
}

func TestDescriptionsFilledFullRow(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{
		{Label: "a", Content: "1"},
		{Label: "live", Content: "整行", Filled: true},
	})
	d.Width = 600
	d.Columns = 3
	d.Bordered = true
	c := descMount(t, d)
	v := descFind(c, "desc-value", "整行")
	if v == nil {
		t.Fatal("filled 项缺失")
	}
	// filled 项留在当前行并补满剩余列：与同行的 span1 项同一 y，
	// 且 content 格比 span1 项更宽。
	la := descFind(c, "desc-label", "a")
	ll := descFind(c, "desc-label", "live")
	if ll == nil || la == nil {
		t.Fatal("label 缺失")
	}
	if !approx(ll.BoundsInRoot().Min.Y, la.BoundsInRoot().Min.Y) {
		t.Fatalf("filled 项应与首项同排：%v vs %v", ll.BoundsInRoot(), la.BoundsInRoot())
	}
	one := descFind(c, "desc-value", "1")
	if !(v.BoundsInRoot().W() > one.BoundsInRoot().W()+40) {
		t.Fatalf("filled content 宽 %v 应显著大于 span1 content %v", v.BoundsInRoot().W(), one.BoundsInRoot().W())
	}
	// 行宽铺满 598（最后格右缘 = view 内缘）。
	view := descFind(c, "descriptions-view", "")
	if !approx(v.BoundsInRoot().Max.X, view.BoundsInRoot().Max.X-1) {
		t.Fatalf("filled content 右缘 %v，want view 内缘 %v", v.BoundsInRoot().Max.X, view.BoundsInRoot().Max.X-1)
	}
}

func TestDescriptionsWidgetContent(t *testing.T) {
	d := NewDescriptions([]DescriptionItem{
		{Label: "状态", Widget: &Tag{Text: "活跃", Color: geom.RGBA(82, 196, 26)}},
	})
	d.Width = 400
	d.Columns = 1
	d.Bordered = true
	c := descMount(t, d)
	tag := descFind(c, "tag", "")
	if tag == nil {
		t.Fatal("Widget 内容（Tag）缺失")
	}
	label := descFind(c, "desc-label", "状态")
	if tag.BoundsInRoot().Min.Y < label.BoundsInRoot().Min.Y+16 {
		t.Fatalf("Widget 顶 %v，应 ≥ 格顶+内距", tag.BoundsInRoot().Min.Y)
	}
}

func TestDescriptionsResponsiveDefaultColumns(t *testing.T) {
	// 视口 900 → ≥768 → 3 列（官方 DEFAULT_COLUMN_MAP）。
	d := NewDescriptions([]DescriptionItem{{}, {}, {}, {}, {}})
	d.Width = 600
	c := descMount(t, d)
	first := descFind(c, "desc-label", "")
	if first == nil {
		t.Fatal("首格缺失")
	}
	if !approx(first.BoundsInRoot().W(), 200) {
		t.Fatalf("默认列宽 %v，want 200（600/3）", first.BoundsInRoot().W())
	}
}

func TestDescDemandMinContent(t *testing.T) {
	th := theme.Default()
	f := ui.FontOf(th, th.Font.SizeBase)
	min, max := descCellDemand("hello world", f, 24)
	if min >= max {
		t.Fatalf("min=%v max=%v（min 应小于单行 max）", min, max)
	}
	if min < text.Measure("hello", f).W+47.9 {
		t.Fatalf("min=%v，应含最长词宽+2×pad", min)
	}
}

// ── 响应式断点与组件 token（antd column/span screens + ComponentToken）──

func descMountAt(t *testing.T, d *Descriptions, w, h float32) *wg.Container {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(int(w), int(h))
	c.MountWidget(&descTestPage{d: d})
	frame(t, c)
	return c
}

func TestDescriptionsColumnScreens(t *testing.T) {
	items := []DescriptionItem{{}, {}, {}, {}}
	// 视口 1080 → lg；用户覆盖 lg→2（默认 md+ 为 3）。
	d := NewDescriptions(items)
	d.Width = 900
	d.ColumnScreens = map[string]int{"lg": 2}
	c := descMountAt(t, d, 1080, 700)
	cell := descFind(c, "desc-label", "")
	if !approx(cell.BoundsInRoot().W(), 450) {
		t.Fatalf("lg 覆盖列宽 %v，want 450（900/2）", cell.BoundsInRoot().W())
	}
	// 视口 1300 → xl：用户表无 xl → 官方合并默认（xl→3）。
	d2 := NewDescriptions(items)
	d2.Width = 900
	d2.ColumnScreens = map[string]int{"lg": 2, "xl": 4}
	c2 := descMountAt(t, d2, 1300, 700)
	cell2 := descFind(c2, "desc-label", "")
	if !approx(cell2.BoundsInRoot().W(), 225) {
		t.Fatalf("xl 覆盖列宽 %v，want 225（900/4）", cell2.BoundsInRoot().W())
	}
	// 断点带：575→xs=1、576..767→sm=2、768..991→md=3。
	d3 := NewDescriptions(items)
	d3.Width = 600
	for _, tc := range []struct {
		vw   float32
		want float32
	}{{575, 600}, {700, 300}, {800, 200}} {
		c3 := descMountAt(t, d3, tc.vw, 700)
		got := descFind(c3, "desc-label", "").BoundsInRoot().W()
		if !approx(got, tc.want) {
			t.Fatalf("视口 %v 默认列宽 %v，want %v", tc.vw, got, tc.want)
		}
	}
}

func TestDescriptionsSpanScreens(t *testing.T) {
	mk := func() *Descriptions {
		d := NewDescriptions([]DescriptionItem{
			{Label: "a", Content: "1", SpanScreens: map[string]int{"lg": 2}},
			{Label: "b", Content: "2"},
			{Label: "c", Content: "3"},
		})
		d.Width = 900
		d.Columns = 3
		return d
	}
	// 1080 → lg 命中：a 占 2 列（600）。
	c := descMountAt(t, mk(), 1080, 700)
	if got := descFind(c, "desc-label", "a").BoundsInRoot().W(); !approx(got, 600) {
		t.Fatalf("lg span2 宽 %v，want 600", got)
	}
	// 800 → md 未定义、sm 未定义、xs 未定义 → span 回退 1（300）。
	c2 := descMountAt(t, mk(), 800, 700)
	if got := descFind(c2, "desc-label", "a").BoundsInRoot().W(); !approx(got, 300) {
		t.Fatalf("md span 回退宽 %v，want 300", got)
	}
}

func TestDescriptionsTokens(t *testing.T) {
	red := geom.RGBA(255, 0, 0)
	green := geom.RGBA(0, 128, 0)
	blue := geom.RGBA(0, 0, 255)
	f := func(v float32) *float32 { return &v }
	d := NewDescriptions([]DescriptionItem{
		{Label: "名", Content: "值"},
		{Label: "尾一", Content: "x"},
		{Label: "尾二", Content: "y"},
		{Label: "尾三", Content: "z"},
	})
	d.Width = 600
	d.Columns = 2
	d.Title = "令牌"
	d.Tokens = &DescriptionsTokens{
		LabelColor: &red, ContentColor: &green, TitleColor: &blue,
		TitleMarginBottom: f(8), ItemPaddingBottom: f(8), ItemPaddingEnd: f(8),
		ColonMarginLeft: f(20), ColonMarginRight: f(10),
	}
	c := descMountAt(t, d, 1080, 700)
	title := descFind(c, "descriptions-title", "")
	view := descFind(c, "descriptions-view", "")
	_ = view
	// titleMarginBottom=8：首 label 格顶 = 标题底 + 8。
	first := descFind(c, "desc-label", "名")
	if !approx(first.BoundsInRoot().Min.Y, title.BoundsInRoot().Max.Y+8) {
		t.Fatalf("标题底距 %v，want 8（%v→%v）", first.BoundsInRoot().Min.Y-title.BoundsInRoot().Max.Y, title.BoundsInRoot(), first.BoundsInRoot())
	}
	// itemPaddingBottom=8（默认档）：行高 1+22+8=31。
	if !approx(first.BoundsInRoot().H(), 31) {
		t.Fatalf("plain 行高 %v，want 31", first.BoundsInRoot().H())
	}
	// 字色 token。
	lt := descFindText(c, "名")
	if lt == nil || lt.Text().Color != red {
		t.Fatalf("label 字色 token 未生效")
	}
	ct := descFindText(c, "值")
	if ct == nil || ct.Text().Color != green {
		t.Fatalf("content 字色 token 未生效")
	}
	tt := descFindText(c, "令牌")
	if tt == nil || tt.Text().Color != blue {
		t.Fatalf("title 字色 token 未生效")
	}
	// colonMarginLeft=20 / Right=10：content x = label 右 + 20 + 冒号宽 + 10。
	colon := descFindText(c, ":")
	want := colon.BoundsInRoot().Max.X + 10
	if !approx(ct.BoundsInRoot().Min.X, want) {
		t.Fatalf("content x=%v，want 冒号右+10=%v", ct.BoundsInRoot().Min.X, want)
	}
	if !approx(colon.BoundsInRoot().Min.X, lt.BoundsInRoot().Max.X+20) {
		t.Fatalf("冒号 x=%v，want label 右+20=%v", colon.BoundsInRoot().Min.X, lt.BoundsInRoot().Max.X+20)
	}
	// itemPaddingEnd=8：cell 内右距收窄（content body 右缘 = 格右-8）。
	body := descFind(c, "desc-value", "值")
	if !approx(body.BoundsInRoot().Max.X, first.BoundsInRoot().Max.X-8) {
		t.Fatalf("body 右缘 %v，want 格右-8=%v", body.BoundsInRoot().Max.X, first.BoundsInRoot().Max.X-8)
	}
	// labelBg token：bordered label 底色。
	d2 := NewDescriptions([]DescriptionItem{{Label: "名", Content: "值"}})
	d2.Width = 400
	d2.Columns = 1
	d2.Bordered = true
	d2.Tokens = &DescriptionsTokens{LabelBg: &red}
	c2 := descMountAt(t, d2, 1080, 700)
	cell := descFind(c2, "desc-label", "名")
	if cell == nil || cell.Box() == nil || cell.Box().Fill.Color != red {
		t.Fatalf("labelBg token 未生效")
	}
}
