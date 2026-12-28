package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	frameclk "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── 纯展示组件的构建 ──────────────────────────────────────────────

func TestCardComposition(t *testing.T) {
	c := NewCard(Spacer{Width: 100, Height: 20})
	c.Title = Label{Text: "标题"}
	c.Footer = Label{Text: "底部"}
	n := c.Build(testCtx())
	n.Layout(scene.Unbounded())
	if len(n.Children()) != 1 {
		t.Fatalf("Card 应包含一个纵向 Flex，实际 %d 个子节点", len(n.Children()))
	}
	col := n.Children()[0]
	// 官方分段结构：头段 + 正文段 = 2。
	if got := len(col.Children()); got != 2 {
		t.Fatalf("Card 分段子节点 = %d，应为 2（head+body）", got)
	}
	if n.Size().W < 100 || n.Size().H < 20 {
		t.Fatalf("Card 固有尺寸未覆盖内容: %+v", n.Size())
	}
}

func TestBadgeTagAvatar(t *testing.T) {
	dot := (&Badge{Dot: true}).Build(testCtx())
	dot.Layout(scene.Unbounded())
	if dot.Size().W != 8 || dot.Size().H != 8 {
		t.Fatalf("圆点角标尺寸 = %+v", dot.Size())
	}
	num := (&Badge{Count: 42}).Build(testCtx())
	num.Layout(scene.Unbounded())
	if num.Size().W < 16 || num.Size().H < 16 {
		t.Fatalf("数字角标尺寸异常: %+v", num.Size())
	}

	tag := (&Tag{Text: "标签"}).Build(testCtx())
	tag.Layout(scene.Unbounded())
	if len(tag.Children()) != 1 || tag.Size().W <= 0 {
		t.Fatalf("Tag 结构/尺寸异常: children=%d size=%+v", len(tag.Children()), tag.Size())
	}

	av := (&Avatar{Text: "中文名字", Size: 40}).Build(testCtx())
	av.Layout(scene.Unbounded())
	if av.Size().W != 40 || av.Size().H != 40 || len(av.Children()) != 1 {
		t.Fatalf("Avatar 异常: size=%+v children=%d", av.Size(), len(av.Children()))
	}
}

func TestEmptySkeletonSpin(t *testing.T) {
	s := (&Skeleton{Rows: 4, Width: 200, Height: 10}).Build(testCtx())
	s.Layout(scene.Unbounded())
	if got := len(s.Children()); got != 4 {
		t.Fatalf("Skeleton 行数 = %d，应为 4", got)
	}

	sp := (&Spin{Size: 24, Phase: 0.25}).Build(testCtx())
	sp.Layout(scene.Unbounded())
	if sp.Size().W != 24 || sp.Size().H != 24 {
		t.Fatalf("Spin 尺寸 = %+v", sp.Size())
	}
}

func TestSteps(t *testing.T) {
	n := (&Steps{Labels: []string{"第一步", "第二步", "第三步"}, Current: 1}).Build(testCtx())
	n.Layout(scene.Unbounded())
	// 新结构：根节点 = 步骤列与连接线交替（3 步 → 5 个子节点）。
	steps, connectors := 0, 0
	for _, ch := range n.Children() {
		if len(ch.Children()) >= 2 {
			steps++
		} else {
			connectors++
		}
	}
	if steps != 3 || connectors != 2 {
		t.Fatalf("Steps 步数 = %d（应 3），连接线 = %d（应 2）", steps, connectors)
	}
	if got := len(n.Children()[0].Children()); got != 2 {
		t.Fatalf("每一步应有圆形序号+标签两个子节点，实际 %d", got)
	}
}

// TestStepsIcons 自定义图标：32×32 容器+Icon 子节点（icon 即内容不叠
// 数字/对勾），未设图标步维持 20×20 默认圆点。
func TestStepsIcons(t *testing.T) {
	s := &Steps{Labels: []string{"账户", "设置", "支付", "完成"}, Current: 2,
		Icons: []string{"user", "setting", "shopping-cart", "check-circle"}}
	n := s.Build(testCtx())
	n.Layout(scene.Unbounded())
	for i, ch := range n.Children() {
		if i%2 == 1 {
			continue // 连接线
		}
		// 步节点首个子节点是图标容器。
		iconNode := ch.Children()[0]
		sz := iconNode.Size()
		if sz.W != 32 || sz.H != 32 {
			t.Fatalf("icon 步 %d 容器应 32×32，got %.0fx%.0f", i/2, sz.W, sz.H)
		}
		if len(iconNode.Children()) != 1 {
			t.Fatalf("icon 步 %d 容器应只含 1 个 Icon 子节点，got %d", i/2, len(iconNode.Children()))
		}
	}
	if s.iconOf(1) != "setting" || s.iconOf(4) != "" {
		t.Fatalf("iconOf 取值错误: %q %q", s.iconOf(1), s.iconOf(4))
	}
	// 未设图标：容器回到 32×32 默认圆点（与图标容器同尺寸，antd 统一）。
	d := (&Steps{Labels: []string{"a", "b"}, Current: 0}).Build(testCtx())
	d.Layout(scene.Unbounded())
	sz := d.Children()[0].Children()[0].Size()
	if sz.W != 32 || sz.H != 32 {
		t.Fatalf("默认圆点应 32×32，got %.0fx%.0f", sz.W, sz.H)
	}
}

// ── 交互组件的点击 ────────────────────────────────────────────────

func TestSegmentedClick(t *testing.T) {
	r := newControlRig()
	seg := NewSegmented("日", "周", "月")
	changed := -1
	seg.OnChange = func(i int) { changed = i }
	r.mount(seg)
	r.click(15, 12)
	if seg.Selected != 0 || changed != -1 {
		t.Fatalf("点中已选段不该回调: selected=%d changed=%d", seg.Selected, changed)
	}
	// 第二段起点在首段右侧（root 是 Box，其 child[0] 才是 Flex 行）
	second := seg.Node().Children()[0].Children()[1].Bounds()
	r.click((second.Min.X+second.Max.X)/2, (second.Min.Y+second.Max.Y)/2)
	if seg.Selected != 1 || changed != 1 {
		t.Fatalf("第二段点击失败: selected=%d changed=%d", seg.Selected, changed)
	}
}

func TestSegmentedOptionIcons(t *testing.T) {
	r := newControlRig()
	seg := NewSegmented("全部", "线框")
	seg.Icons = []string{"appstore"}
	seg.OptionIcons = []ui.Widget{
		nil,
		&Icon{Custom: &IconShape{
			ViewBox: geom.RectXYWH(0, 0, 1024, 1024),
			Paths:   []IconPath{{D: "M0 0h1024v1024H0z"}},
		}, Size: 14, HitLabel: "seg-opt-icon"},
	}
	r.mount(seg)
	builtin, custom := 0, 0
	seg.Node().Walk(func(n *scene.Node) bool {
		switch n.HitSpec().Label {
		case "icon":
			builtin++
		case "seg-opt-icon":
			custom++
		}
		return true
	})
	if builtin != 1 || custom != 1 {
		t.Fatalf("图标节点计数 builtin=%d custom=%d，want 1/1", builtin, custom)
	}
	// 图标与文字不得重叠，且内容相对分段盒左右对称：图标+间距 6（antd
	// margin-sm/2）+文字；旧实现 label 固定 margin-left 压在图标上。
	item := seg.Node().Children()[0].Children()[1]
	if len(item.Children()) != 2 {
		t.Fatalf("自定义图标分段子节点 = %d，应为 2（图标+文字）", len(item.Children()))
	}
	ib := item.Children()[0].BoundsInRoot()
	lb := item.Children()[1].BoundsInRoot()
	tb := item.BoundsInRoot()
	if gap := lb.Min.X - ib.Max.X; gap < 5.5 || gap > 6.5 {
		t.Fatalf("分段图标→文字间距 = %.2f，应 6", gap)
	}
	if left, right := ib.Min.X-tb.Min.X, tb.Max.X-lb.Max.X; left < 0 || right < 0 || absf(left-right) > 1 {
		t.Fatalf("分段内容未左右居中：左 %.2f 右 %.2f", left, right)
	}
	// 自定义图标项仍需可点击切换（与 Icons 同名项行为一致）。
	second := item.Bounds()
	r.click((second.Min.X+second.Max.X)/2, (second.Min.Y+second.Max.Y)/2)
	if seg.Selected != 1 {
		t.Fatalf("自定义图标分段点击失败: selected=%d", seg.Selected)
	}
	// 带图标段宽于纯文字段（图标占位计入轨道宽度）。
	base := NewSegmented("全部", "线框")
	bn := base.Build(testCtx())
	bn.Layout(scene.Unbounded())
	withIconW := seg.Node().Children()[0].Children()[0].Bounds().W()
	plainW := bn.Children()[0].Children()[0].Bounds().W()
	if withIconW <= plainW {
		t.Fatalf("带图标段宽 %.0f 应大于纯文字段 %.0f", withIconW, plainW)
	}
}

func TestPaginationPagesAndClick(t *testing.T) {
	p := NewPagination(1, 20)
	// ellipsis 语义：首末恒显 + 窗口 ±2 + 间隙省略号（pageCell）。
	got := p.visiblePages()
	if len(got) != 5 || got[0].page != 1 || got[0].ellipsis != 0 ||
		got[3].ellipsis != 5 || got[4].page != 20 {
		t.Fatalf("首页可见序列 = %+v", got)
	}
	p.Page = 10
	got = p.visiblePages()
	if len(got) != 9 || got[1].ellipsis != -5 || got[7].ellipsis != 5 || got[8].page != 20 {
		t.Fatalf("中间页可见序列 = %+v", got)
	}
	p.Page = 20
	got = p.visiblePages()
	if got[len(got)-1].page != 20 || got[1].ellipsis != -5 {
		t.Fatalf("末页可见序列 = %+v", got)
	}
	p.Page = 1

	r := newControlRig()
	changed := -1
	p.OnChange = func(i int) { changed = i }
	r.mount(p)
	// 第二页按钮中心
	second := p.Node().Children()[1].Bounds()
	r.click((second.Min.X+second.Max.X)/2, (second.Min.Y+second.Max.Y)/2)
	if p.Page != 2 || changed != 2 {
		t.Fatalf("翻页失败: page=%d changed=%d", p.Page, changed)
	}
}

func TestBreadcrumbClick(t *testing.T) {
	r := newControlRig()
	bc := &Breadcrumb{Items: []string{"首页", "列表", "详情"}}
	clicked := -1
	bc.OnClick = func(i int) { clicked = i }
	r.mount(bc)
	if len(r.root.Children()) == 0 {
		t.Fatal("Breadcrumb 未挂载")
	}
	// 第一项在 x≈0；最后一项（当前页）不可点。
	r.click(8, 10)
	if clicked != 0 {
		t.Fatalf("面包屑点击回调 = %d，应为 0", clicked)
	}
	clicked = -1
	last := bc.Node().Children()[4].Bounds() // 4 = 项0,/ ,项1,/ ,项2
	r.click((last.Min.X+last.Max.X)/2, (last.Min.Y+last.Max.Y)/2)
	if clicked != -1 {
		t.Fatal("最后一项（当前页）不该响应点击")
	}
}

// TestBreadcrumbSeparator 锁定 antd 分隔符语义：默认 "/"、可自定义、
// colorTextDescription 色、两侧 margin-inline 8。
func TestBreadcrumbSeparator(t *testing.T) {
	r := newControlRig()
	bc := &Breadcrumb{Items: []string{"首页", "资源管理", "渲染引擎"}, OnClick: func(int) {}}
	r.mount(bc)
	ch := bc.Node().Children()
	if len(ch) != 5 {
		t.Fatalf("子节点 = %d，应为 项/分隔符 交替 5 个", len(ch))
	}
	th := theme.Default()
	sep := ch[1]
	if sep.Text() != nil || sep.Children()[0].Text() == nil || sep.Children()[0].Text().Src != "/" {
		t.Fatalf("默认分隔符 = %+v，应为 /", sep.Children()[0].Text())
	}
	if sep.Children()[0].Text().Color != th.Color.TextDescription {
		t.Fatalf("分隔符色 = %v，应 TextDescription", sep.Children()[0].Text().Color)
	}
	// 可点项盒内文本自然位（x=0 起）→ 分隔符 8 → 下一项文本 8。
	t0 := ch[0].Children()[0].Children()[0].BoundsInRoot()
	sb := sep.BoundsInRoot()
	tn1 := ch[2].Children()[0].Children()[0].BoundsInRoot()
	if d := sb.Min.X - t0.Max.X; d < 7.5 || d > 8.5 {
		t.Fatalf("项文本→分隔符间距 = %.2f，应 8", d)
	}
	if d := tn1.Min.X - sb.Max.X; d < 7.5 || d > 8.5 {
		t.Fatalf("分隔符→项文本间距 = %.2f，应 8", d)
	}
	// 可点项文本色 colorTextDescription（0.45）；末项 colorText（0.88）。
	if ch[0].Children()[0].Children()[0].Text().Color != th.Color.TextDescription {
		t.Fatalf("可点项色 = %v，应 TextDescription", ch[0].Children()[0].Children()[0].Text().Color)
	}
	if ch[4].Children()[0].Children()[0].Text().Color != th.Color.Text {
		t.Fatalf("末项色 = %v，应 Text", ch[4].Children()[0].Children()[0].Text().Color)
	}
	// 自定义分隔符。
	bc.Separator = ">"
	rebuilt := bc.Build(r.ctx)
	sep2 := rebuilt.Children()[1].Children()[0]
	if sep2.Text() == nil || sep2.Text().Src != ">" {
		t.Fatalf("自定义分隔符 = %+v，应为 >", sep2.Text())
	}
}

// TestBreadcrumbBoxModel 锁定 antd 盒模型：链接 22 高、padding 0 4、
// margin-inline -4、radius 4、22 行盒半行距；hover 底 colorBgTextHover +
// 前景 colorText。
func TestBreadcrumbBoxModel(t *testing.T) {
	r := newControlRig()
	bc := &Breadcrumb{Items: []string{"首页", "资源管理", "渲染引擎"}, OnClick: func(int) {}}
	r.mount(bc)
	th := theme.Default()
	box := bc.Node().Children()[0]
	b := box.BoundsInRoot()
	if b.H() != 22 {
		t.Fatalf("链接盒高 = %.1f，应 22（antd fontHeight）", b.H())
	}
	if b.Min.X != -4 {
		t.Fatalf("链接盒 x = %.1f，应 -4（margin-inline -4）", b.Min.X)
	}
	if box.Box() == nil || box.Box().Radius != 4 {
		t.Fatalf("链接盒 radius = %+v，应 4", box.Box())
	}
	tn := box.Children()[0].Children()[0]
	if lead := tn.BoundsInRoot().Min.Y - b.Min.Y; lead < 2.0 || lead > 2.2 {
		t.Fatalf("文本半行距 = %.2f，应 ≈2.11（(22-17.78)/2）", lead)
	}
	// 悬停：指针移入 → hover 置脏（headless 手动重建）→ 底色/前景。
	p := geom.Pt((b.Min.X+b.Max.X)/2, b.Min.Y+11)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	if !bc.items[0].hover {
		t.Fatal("指针移入后 hover 未置位")
	}
	rebuilt := bc.Build(r.ctx)
	box2 := rebuilt.Children()[0]
	if box2.Box().Fill.Color != th.Color.BgTextHover {
		t.Fatalf("hover 底 = %v，应 BgTextHover", box2.Box().Fill.Color)
	}
	if box2.Children()[0].Children()[0].Text().Color != th.Color.Text {
		t.Fatalf("hover 前景 = %v，应 Text", box2.Children()[0].Children()[0].Text().Color)
	}
	// 移出还原。
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: geom.Pt(390, 280), PosRoot: geom.Pt(390, 280), Time: time.Now()})
	if bc.items[0].hover {
		t.Fatal("指针移出后 hover 未清除")
	}
}

// TestBreadcrumbMenu 下拉菜单：menuOf 取值/越界、末项菜单渲染、
// OnMenuClick 回调签名。
func TestBreadcrumbMenu(t *testing.T) {
	r := newControlRig()
	bc := &Breadcrumb{
		Items: []string{"控制台", "应用中心"},
		Menus: [][]string{{"General", "Layout"}, nil},
	}
	var got [2]int
	var labels []string
	bc.OnMenuClick = func(itemIndex int, label string) {
		got[itemIndex]++
		labels = append(labels, label)
	}
	r.mount(bc)
	if bc.menuOf(0) == nil || len(bc.menuOf(0)) != 2 {
		t.Fatal("menuOf(0) 应返回菜单列表")
	}
	if bc.menuOf(1) != nil {
		t.Fatal("menuOf(1) 空列表应返回 nil")
	}
	if bc.menuOf(5) != nil || bc.menuOf(-1) != nil {
		t.Fatal("menuOf 越界应返回 nil")
	}
	// 带菜单项渲染内容行（文本 + down 图标 12px），整块为链接锚。
	wrap := bc.Node().Children()[0]
	if wrap.HitSpec().Label != "breadcrumb" || wrap.HitSpec().Behavior != scene.HitOpaque {
		t.Fatalf("菜单项锚 = %+v，应为 breadcrumb/HitOpaque", wrap.HitSpec())
	}
	content := wrap.Children()[0]
	if n := len(content.Children()); n != 2 {
		t.Fatalf("菜单项内容 = %d，应为 文本 + 图标", n)
	}
	if ib := content.Children()[1].Bounds(); ib.W() != 12 || ib.H() != 12 {
		t.Fatalf("down 图标 = %.1fx%.1f，应 12x12（fontSizeIcon）", ib.W(), ib.H())
	}
	// 回调签名锁定（headless 无 Overlay，浮层行为由 spec 审计覆盖）。
	bc.OnMenuClick(0, "Layout")
	if got[0] != 1 || len(labels) != 1 || labels[0] != "Layout" {
		t.Fatalf("OnMenuClick 回调错误: %v %v", got, labels)
	}
	// 末项菜单：antd 允许（separator=''，overlay-link 照常渲染）。
	bc2 := &Breadcrumb{Items: []string{"首页", "路由管理"}, Menus: [][]string{nil, {"Layer", "Frame"}}}
	r2 := newControlRig()
	r2.mount(bc2)
	ch := bc2.Node().Children()
	if len(ch) != 3 {
		t.Fatalf("末项菜单子节点 = %d，应为 项0/分隔符/末项菜单 3 个（末项后无分隔符）", len(ch))
	}
	if ch[2].HitSpec().Label != "breadcrumb" {
		t.Fatalf("末项菜单锚 = %+v，应 breadcrumb", ch[2].HitSpec())
	}
}

// TestBreadcrumbWrap antd `ol{flex-wrap:wrap}`：窄容器自动换行。
func TestBreadcrumbWrap(t *testing.T) {
	r := newControlRig() // 根 400 宽
	items := make([]string, 6)
	for i := range items {
		items[i] = "资源管理"
	}
	bc := &Breadcrumb{Items: items, OnClick: func(int) {}}
	r.mount(bc)
	// 5 项 + 4 分隔符 = 5*56 + 4*22 = 368 ≤ 400；第 6 项换行 → 高 44。
	if h := bc.Node().Bounds().H(); h != 44 {
		t.Fatalf("换行后行高 = %.1f，应 44（两行 22）", h)
	}
	ch := bc.Node().Children()
	if ch[0].BoundsInRoot().Min.Y == ch[10].BoundsInRoot().Min.Y {
		t.Fatal("第 6 项应与首行不同 y")
	}
}

// TestBreadcrumbIcons 前置图标（antd items[].icon / withIcon demo）：
// 14px 继承字色、图标在文本前间距 4、纯图标项（标题空）、末项图标深色。
func TestBreadcrumbIcons(t *testing.T) {
	r := newControlRig()
	bc := &Breadcrumb{
		Items: []string{"", "Application List", "Application"},
		Icons: []string{"home", "user"},
	}
	bc.OnClick = func(int) {}
	r.mount(bc)
	ch := bc.Node().Children()
	// 项 0：纯图标链接（标题空）。
	content0 := ch[0].Children()[0]
	if n := len(content0.Children()); n != 1 {
		t.Fatalf("纯图标项内容 = %d，应仅图标", n)
	}
	icon0 := content0.Children()[0]
	if ib := icon0.Bounds(); ib.W() != 14 || ib.H() != 14 {
		t.Fatalf("前置图标 = %.1fx%.1f，应 14x14（iconFontSize）", ib.W(), ib.H())
	}
	if icon0.HitSpec().Label != "breadcrumb-icon" {
		t.Fatalf("图标锚 = %+v，应 breadcrumb-icon", icon0.HitSpec())
	}
	// 垂直居中：图标中心 = 盒中心。
	box0 := ch[0].BoundsInRoot()
	ib0 := icon0.BoundsInRoot()
	if cy := (ib0.Min.Y + ib0.Max.Y) / 2; cy < box0.Min.Y+10.5 || cy > box0.Min.Y+11.5 {
		t.Fatalf("图标中心 y = %.1f，应盒中心 %.1f", cy, box0.Min.Y+11)
	}
	// 项 1：图标 + 文本，间距 4。
	content1 := ch[2].Children()[0]
	if n := len(content1.Children()); n != 2 {
		t.Fatalf("图标+文本项内容 = %d，应 2", n)
	}
	if d := content1.Children()[1].Bounds().Min.X - content1.Children()[0].Bounds().Max.X; d < 3.5 || d > 4.5 {
		t.Fatalf("图标与文本间距 = %.2f，应 4（marginXXS）", d)
	}
	if got := content1.Children()[1].Text().Src; got != "Application List" {
		t.Fatalf("项 1 文本 = %q", got)
	}
	// 末项图标色 = colorText（当前页）。
	lastContent := ch[4].Children()[0]
	if got := lastContent.Children()[0].Text().Color; got != theme.Default().Color.Text {
		t.Fatalf("末项文本色 = %v，应 Text", got)
	}
	if bc.iconOf(-1) != "" || bc.iconOf(9) != "" {
		t.Fatal("iconOf 越界应返回空")
	}
}

// collapseRebuild 在 headless rig 上重建折叠组（MarkDirty 无 InvalidateRoot
// 时不会自动重建）。
func collapseRebuild(r *controlRig, c *Collapse) *scene.Node {
	r.root.RemoveAll()
	return r.mount(c)
}

// collapsePanels 构建三面板测试组（内容为固定尺寸 Spacer，规避字体度量）。
func collapsePanels() []CollapsePanel {
	return []CollapsePanel{
		{Title: "面板一", Content: Spacer{Width: 30, Height: 10}},
		{Title: "面板二", Content: Spacer{Width: 30, Height: 10}},
		{Title: "面板三", Content: Spacer{Width: 30, Height: 10}},
	}
}

// TestCollapseDefaultMulti 默认多开（antd accordion=false）：点击追加/移除，
// activeKeys 顺序 = 激活先后。
func TestCollapseDefaultMulti(t *testing.T) {
	r := newControlRig()
	c := NewCollapse(collapsePanels()...)
	var changed [][]int
	c.OnChange = func(keys []int) { changed = append(changed, append([]int(nil), keys...)) }
	r.mount(c)
	if c.Accordion {
		t.Fatal("默认应为多开（Accordion=false，antd 默认）")
	}
	// 表头 0 中心：根内距 1 + 表头 46 的中心（12+11）。
	r.click(24, 24)
	if len(c.ActiveKeys) != 1 || c.ActiveKeys[0] != 0 {
		t.Fatalf("点击表头 0 后 ActiveKeys = %v，应 [0]", c.ActiveKeys)
	}
	if len(changed) != 1 || len(changed[0]) != 1 || changed[0][0] != 0 {
		t.Fatalf("OnChange = %v，应 [[0]]", changed)
	}
	n := collapseRebuild(r, c)
	// 面板 0 展开：item0 = [表头, 内容, 项间线]。
	item0 := n.Children()[0].Children()[0]
	if got := len(item0.Children()); got != 3 {
		t.Fatalf("展开项子节点 = %d，应 [表头 内容 分隔线]", got)
	}
	// 表头 1 下移：1 + 46 + 内容(1+16+10+16=43) + 1 线 = 91；中心 +23。
	r.click(24, 91+23)
	if len(c.ActiveKeys) != 2 || c.ActiveKeys[0] != 0 || c.ActiveKeys[1] != 1 {
		t.Fatalf("再开表头 1 后 ActiveKeys = %v，应 [0 1]（追加序）", c.ActiveKeys)
	}
	// 关掉表头 0，保留表头 1。
	r.click(24, 24)
	if len(c.ActiveKeys) != 1 || c.ActiveKeys[0] != 1 {
		t.Fatalf("关表头 0 后 ActiveKeys = %v，应 [1]", c.ActiveKeys)
	}
	if len(changed) != 3 || len(changed[2]) != 1 || changed[2][0] != 1 {
		t.Fatalf("第三次 OnChange = %v，应 [1]", changed)
	}
}

// TestCollapseAccordion 手风琴：独占单开；点击已开项全收。
func TestCollapseAccordion(t *testing.T) {
	r := newControlRig()
	c := NewCollapse(collapsePanels()...)
	c.Accordion = true
	c.ActiveKeys = []int{0}
	var changed [][]int
	c.OnChange = func(keys []int) { changed = append(changed, append([]int(nil), keys...)) }
	n := r.mount(c)
	item0 := n.Children()[0].Children()[0]
	if got := len(item0.Children()); got != 3 {
		t.Fatalf("初始展开项子节点 = %d，应 [表头 内容 分隔线]", got)
	}
	// 表头 1 中心：1 + 46 + (1+16+10+16) + 1 + 23 = 93。
	r.click(24, 93)
	if len(c.ActiveKeys) != 1 || c.ActiveKeys[0] != 1 {
		t.Fatalf("手风琴点开表头 1 后 ActiveKeys = %v，应 [1]（独占）", c.ActiveKeys)
	}
	if len(changed) != 1 || len(changed[0]) != 1 || changed[0][0] != 1 {
		t.Fatalf("OnChange = %v，应 [[1]]", changed)
	}
	n = collapseRebuild(r, c)
	// 面板 0 应收起：item0 只含 [表头, 分隔线]。
	if got := len(n.Children()[0].Children()[0].Children()); got != 2 {
		t.Fatalf("互斥后面板 0 子节点 = %d，应收起为 [表头 分隔线]", got)
	}
	// 再点已开的表头 1 全收（表头 1 现在位于 1+46+1=48 起）。
	r.click(24, 48+23)
	if len(c.ActiveKeys) != 0 {
		t.Fatalf("点已开项后 ActiveKeys = %v，应全收 []", c.ActiveKeys)
	}
	if len(changed) != 2 || len(changed[1]) != 0 {
		t.Fatalf("OnChange = %v，应 [[1] []]", changed)
	}
}

// TestCollapseActivationOrder activeKeys 数组序 = 点击激活先后（antd 语义）。
func TestCollapseActivationOrder(t *testing.T) {
	r := newControlRig()
	c := NewCollapse(collapsePanels()...)
	r.mount(c)
	r.click(24, 24) // 开 0
	collapseRebuild(r, c)
	// 开 2：y = 1 + [46+43+1] + [46+1] + 23 = 161。
	r.click(24, 161)
	if len(c.ActiveKeys) != 2 || c.ActiveKeys[0] != 0 || c.ActiveKeys[1] != 2 {
		t.Fatalf("激活序 = %v，应 [0 2]", c.ActiveKeys)
	}
}

// TestCollapseKeyboardEnter 表头 Tab 可聚焦、Enter 切换、Space 不触发。
func TestCollapseKeyboardEnter(t *testing.T) {
	r := newControlRig()
	c := NewCollapse(collapsePanels()...)
	r.mount(c)
	root := r.fm.Root()
	if root.ChildCount() != 3 {
		t.Fatalf("焦点链长度 = %d，应三个表头均可聚焦", root.ChildCount())
	}
	r.fm.SetCurrent(root.Children()[0])
	r.disp.Key(&input.KeyEvent{Code: input.CodeEnter})
	if len(c.ActiveKeys) != 1 || c.ActiveKeys[0] != 0 {
		t.Fatalf("Enter 后 ActiveKeys = %v，应 [0]", c.ActiveKeys)
	}
	// Space 不触发（rc-collapse 仅 Enter）。
	r.disp.Key(&input.KeyEvent{Code: input.CodeSpace})
	if len(c.ActiveKeys) != 1 {
		t.Fatalf("Space 不应切换，ActiveKeys = %v", c.ActiveKeys)
	}
}

// TestCollapseGeometry 默认档几何：根内距 1、表头 46、标题缩进 41、
// 箭头 12×12 @x17、内容顶线 + 16 内距 + 白底、项间线。
func TestCollapseGeometry(t *testing.T) {
	th := theme.Default()
	c := NewCollapse(collapsePanels()...)
	c.ActiveKeys = []int{0}
	n := c.Build(testCtx())
	n.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
	root := n
	if root.Size().W != 400 {
		t.Fatalf("根宽 = %v，应铺满 400", root.Size().W)
	}
	item0 := root.Children()[0].Children()[0]
	header := item0.Children()[0]
	if h := header.BoundsInRoot().H(); !approx(h, 46) {
		t.Fatalf("表头高 = %v，应 46（12+22+12）", h)
	}
	title := findLabel(n, "collapse-title")
	if title == nil {
		t.Fatal("缺少 collapse-title 锚")
	}
	if x := title.BoundsInRoot().Min.X; !approx(x, 41) {
		t.Fatalf("标题 x = %v，应 41（1 描边 + 16 内距 + 24 图标）", x)
	}
	arrow := findLabel(n, "collapse-arrow")
	if arrow == nil {
		t.Fatal("缺少 collapse-arrow 锚")
	}
	ab := arrow.BoundsInRoot()
	if !approx(ab.Min.X, 17) || !approx(ab.W(), 12) || !approx(ab.H(), 12) {
		t.Fatalf("箭头 bounds = %+v，应 12×12 @x17", ab)
	}
	if y := ab.Min.Y; !approx(y, 18) {
		t.Fatalf("箭头 y = %v，应 18（1+12+5 居中）", y)
	}
	// 展开态箭头旋转 90°（官方 svg rotate(90deg)；右图标旋转后即下箭头）。
	if v := arrow.Transform().MapVector(geom.Pt(1, 0)); !approx(v.X, 0) || !approx(v.Y, 1) {
		t.Fatalf("展开箭头方向 = %+v，应 (0,1)（旋转 90°）", v)
	}
	content := findLabel(n, "collapse-content")
	if content == nil {
		t.Fatal("缺少 collapse-content 锚")
	}
	cb := content.BoundsInRoot()
	// 内容 = 1 顶线 + 16 + 10 + 16 = 43；顶 y = 1+46 = 47。
	if !approx(cb.H(), 43) || !approx(cb.Min.Y, 47) {
		t.Fatalf("内容 bounds = %+v，应高 43 @y47", cb)
	}
	if got := content.Box(); got == nil || got.Fill.Color != th.Color.Surface {
		t.Fatalf("内容底色应 Surface")
	}
	line := findLabel(n, "collapse-content-line")
	if line == nil || !approx(line.BoundsInRoot().H(), 1) {
		t.Fatal("内容顶线应存在且高 1")
	}
	// 全收起态总高 = 2 内距 + 3×46 + 2 项间线 = 142。
	c2 := NewCollapse(collapsePanels()...)
	n2 := c2.Build(testCtx())
	n2.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
	if h := n2.Size().H; !approx(h, 142) {
		t.Fatalf("全收起高 = %v，应 142", h)
	}
	if closed := findLabel(n2, "collapse-arrow"); closed != nil {
		if v := closed.Transform().MapVector(geom.Pt(1, 0)); !approx(v.X, 1) || !approx(v.Y, 0) {
			t.Fatalf("收起箭头方向 = %+v，应 (1,0)（0°）", v)
		}
	} else {
		t.Fatal("缺少收起态 collapse-arrow 锚")
	}
	// 根底色 fillAlter + 描边 Border。
	rb := root.Box()
	if rb == nil || rb.Fill.Color != th.Color.SurfaceSunken {
		t.Fatal("根底色应 SurfaceSunken（colorFillAlter 等价）")
	}
	if rb.Border.Color != th.Color.Border || !approx(rb.Border.StrokeWidth, 1) {
		t.Fatal("根描边应 1px Border")
	}
}

// TestCollapseLastContentCorners 末项内容底角 = 8（官方内容区
// border-radius 0 0 8 8；非末项无底角）。
func TestCollapseLastContentCorners(t *testing.T) {
	c := NewCollapse(
		CollapsePanel{Title: "一", Content: Spacer{Width: 30, Height: 10}},
		CollapsePanel{Title: "二", Content: Spacer{Width: 30, Height: 10}},
	)
	c.ActiveKeys = []int{1}
	n := c.Build(testCtx())
	n.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
	var contents []*scene.Node
	collectLabels(n, "collapse-content", &contents)
	if len(contents) != 1 {
		t.Fatalf("展开内容节点 = %d，应 1（仅末项展开）", len(contents))
	}
	b := contents[0].Box()
	if b == nil || b.Corners == nil || !approx(b.Corners.BL, 8) || !approx(b.Corners.BR, 8) {
		t.Fatalf("末项内容分角 = %+v，应 BL/BR=8", b)
	}
	// 首项展开时无底角（官方仅 :last-child 施加）。
	c2 := NewCollapse(
		CollapsePanel{Title: "一", Content: Spacer{Width: 30, Height: 10}},
		CollapsePanel{Title: "二", Content: Spacer{Width: 30, Height: 10}},
	)
	c2.ActiveKeys = []int{0}
	n2 := c2.Build(testCtx())
	n2.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
	var contents2 []*scene.Node
	collectLabels(n2, "collapse-content", &contents2)
	if len(contents2) != 1 || contents2[0].Box().Corners != nil {
		t.Fatalf("首项内容不应有底角")
	}
}

// collectLabels 收集子树中指定标签的全部节点。
func collectLabels(n *scene.Node, label string, out *[]*scene.Node) {
	if n.HitSpec().Label == label {
		*out = append(*out, n)
	}
	for _, ch := range n.Children() {
		collectLabels(ch, label, out)
	}
}

// TestCollapseAnimation 0.2s 高度动画：中间帧半高、结束落定、
// 收起结束重建移除内容；内容盒始终不透明、自然高（文字与静止态逐像素一致）。
// Ticker 由测试捕获驱动。
func TestCollapseAnimation(t *testing.T) {
	r := newControlRig()
	var tick func(time.Duration)
	r.ctx.Ticker = func(owner any, fn func(now time.Duration)) { tick = fn }
	c := NewCollapse(collapsePanels()...)
	r.mount(c)
	if tick != nil {
		t.Fatal("无动画时不应登记 Ticker")
	}
	clickAndBuild := func(y float32) {
		r.click(24, y)
		collapseRebuild(r, c)
	}
	clickAndBuild(24)
	if tick == nil {
		t.Fatal("展开应登记 Ticker")
	}
	st := c.items[0]
	natural := st.natural
	if natural <= 20 {
		t.Fatalf("自然高 = %v，应 >20", natural)
	}
	t0 := time.Duration(1000)
	advance := func(d time.Duration) {
		tick(t0 + d)
		r.root.Layout(scene.TightConstraints(geom.Sz(400, 300)))
	}
	advance(0) // 首帧锚定起点
	advance(100 * time.Millisecond)
	// motionEaseInOut 非对称：100ms（归一进度 0.5）的曲线值由 token 计算。
	// 动效结构：高度动画只在裁剪盒上；内容盒自然高且始终不透明（文字不进
	// 透明层，避免灰度 AA 切换导致动效期字形变化）。
	mid := theme.Default().Motion.EaseInOut(0.5)
	if h := st.wrap.Size().H; !approx(h, natural*mid) {
		t.Fatalf("100ms 裁剪盒高 = %v，应 ≈%v（曲线值 %.4f）", h, natural*mid, mid)
	}
	if h := st.content.Size().H; !approx(h, natural) {
		t.Fatalf("动效期内容盒应保持自然高 %v，实际 %v", natural, h)
	}
	if o := st.content.Opacity(); !approx(o, 1) {
		t.Fatalf("动效期内容盒不透明度 = %v，应恒为 1", o)
	}
	advance(250 * time.Millisecond)
	if h := st.wrap.Size().H; !approx(h, natural) {
		t.Fatalf("结束高 = %v，应 %v", h, natural)
	}
	// 收起：高度回 0，结束后内容从树中移除。
	clickAndBuild(24)
	advance(300 * time.Millisecond)
	advance(400 * time.Millisecond)
	advance(700 * time.Millisecond)
	if tick != nil {
		t.Fatal("动画结束应注销 Ticker")
	}
	n := collapseRebuild(r, c)
	if got := len(n.Children()[0].Children()[0].Children()); got != 2 {
		t.Fatalf("收起后 item0 子节点 = %d，应 [表头 分隔线]", got)
	}
}

// TestCollapseContainerAnimation 真实帧泵（RunManual）驱动展开/收起动画：
// Ticker → 布局前改高 → 同帧重排，中途帧高介于 0..自然高，结束落定，
// 收起后内容从树中移除。
func TestCollapseContainerAnimation(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(400, 400)
	col := NewCollapse(collapsePanels()...)
	c.MountWidget(col)
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	tk := c.RunManual(clk)
	if tk == nil {
		t.Fatal("RunManual 失败")
	}
	tk.Advance(frameclk.DefaultStep) // 首帧
	col.toggle(0)
	tk.Advance(frameclk.DefaultStep) // 重建帧（登记 Ticker/动画起点）
	st := col.items[0]
	natural := st.natural
	if natural <= 20 || st.content == nil {
		t.Fatalf("自然高 = %v / content = %v，应已进入展开动画", natural, st.content)
	}
	mid := false
	for i := 0; i < 12; i++ {
		tk.Advance(frameclk.DefaultStep)
		if h := st.wrap.Size().H; h > natural*0.1 && h < natural*0.9 {
			mid = true
		}
	}
	if !mid {
		t.Fatalf("展开过程未见中间帧（每帧高未落在 0..%v 之间）", natural)
	}
	for i := 0; i < 20; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	if h := st.wrap.Size().H; !approx(h, natural) {
		t.Fatalf("展开落定高 = %v，应 %v", h, natural)
	}
	// 收起：动画结束后内容从树中移除。
	col.toggle(0)
	removed := false
	for i := 0; i < 40; i++ {
		tk.Advance(frameclk.DefaultStep)
		if n := col.Node(); n != nil {
			if it := n.Children()[0].Children()[0]; len(it.Children()) == 2 {
				removed = true
				break
			}
		}
	}
	if !removed {
		t.Fatal("收起动画结束后内容应从树中移除（[表头 分隔线]）")
	}
}

// TestCollapseNestedContentTracksInner 嵌套面板：内层收起再展开落定后，
// 外层内容盒必须随内层实际高度自动恢复（层高曾停留在"内层收起"快照，
// 子面板下半被父内容裁掉，需要重建父面板才恢复）。
func TestCollapseNestedContentTracksInner(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(600, 800)
	inner := NewCollapse(CollapsePanel{Title: "内层标题", Content: &Label{Text: "内层内容文本"}})
	inner.ActiveKeys = []int{0}
	outer := NewCollapse(CollapsePanel{Title: "外层标题", Content: &Column{Gap: 8, Children: []ui.Widget{
		&Label{Text: "外层说明"},
		inner,
	}}})
	outer.ActiveKeys = []int{0}
	c.MountWidget(outer)
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	tk := c.RunManual(clk)
	if tk == nil {
		t.Fatal("RunManual 失败")
	}
	for i := 0; i < 4; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	outerItem := outer.items[0]
	innerItem := inner.items[0]
	if outerItem.content == nil || innerItem.content == nil {
		t.Fatal("初始状态内容盒应已构建")
	}
	outerFull := outerItem.content.Size().H
	innerFull := innerItem.content.Size().H
	if outerFull <= innerFull {
		t.Fatalf("外层内容高 %v 应大于内层 %v", outerFull, innerFull)
	}
	// 收起内层 → 落定（这个落定会重建页面并把外层量成"内层收起"高）。
	inner.toggle(0)
	for i := 0; i < 40; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	if h := outerItem.content.Size().H; h >= outerFull-1 {
		t.Fatalf("内层收起后外层内容盒应缩矮，实际 %v（满 %v）", h, outerFull)
	}
	// 内层重新展开 → 落定：外层无需重建就必须回到满高。
	inner.toggle(0)
	for i := 0; i < 40; i++ {
		tk.Advance(frameclk.DefaultStep)
	}
	if h := outerItem.content.Size().H; !approx(h, outerFull) {
		t.Fatalf("内层重开后外层内容盒高 = %v，应恢复 %v（下半被裁根因）", h, outerFull)
	}
	if h := outerItem.wrap.Size().H; !approx(h, outerFull) {
		t.Fatalf("内层重开后外层裁剪盒高 = %v，应恢复 %v", h, outerFull)
	}
	if h := innerItem.content.Size().H; !approx(h, innerFull) {
		t.Fatalf("内层内容盒高 = %v，应 %v", h, innerFull)
	}
}

// TestCollapseReduceMotion 减少动效：直达终态、无中间帧。
func TestCollapseReduceMotion(t *testing.T) {
	r := newControlRig()
	r.ctx.Media.ReduceMotion = true
	var tick func(time.Duration)
	r.ctx.Ticker = func(owner any, fn func(now time.Duration)) { tick = fn }
	c := NewCollapse(collapsePanels()...)
	r.mount(c)
	r.click(24, 24)
	n := collapseRebuild(r, c)
	if tick != nil {
		t.Fatal("ReduceMotion 不应登记 Ticker")
	}
	item0 := n.Children()[0].Children()[0]
	if got := len(item0.Children()); got != 3 {
		t.Fatalf("ReduceMotion 展开项子节点 = %d，应立即含内容", got)
	}
	if st := c.items[0]; !approx(st.wrap.Size().H, st.natural) {
		t.Fatalf("ReduceMotion 裁剪盒高 = %v，应自然高 %v", st.wrap.Size().H, st.natural)
	}
}

// TestCollapseHoverNoRebuild 表头无 hover 视觉：指针进出不得触发重建。
func TestCollapseHoverNoRebuild(t *testing.T) {
	r := newControlRig()
	invalidates := 0
	r.ctx.InvalidateRoot = func() { invalidates++ }
	c := NewCollapse(collapsePanels()...)
	r.mount(c)
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Pos: geom.Pt(24, 24), PosRoot: geom.Pt(24, 24)})
	if invalidates != 0 {
		t.Fatalf("hover 进入触发重建 %d 次，应为 0", invalidates)
	}
	r.disp.Pointer(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
		Pos: geom.Pt(24, 200), PosRoot: geom.Pt(24, 200)})
	if invalidates != 0 {
		t.Fatalf("hover 离开触发重建 %d 次，应为 0", invalidates)
	}
}

// findLabel 按 HitSpec 标签在子树中查找节点（命中不可见的被动锚也返回）。
func findLabel(n *scene.Node, label string) *scene.Node {
	if n.HitSpec().Label == label {
		return n
	}
	for _, ch := range n.Children() {
		if got := findLabel(ch, label); got != nil {
			return got
		}
	}
	return nil
}

// hasLabel 报告子树中是否存在指定标签节点。
func hasLabel(n *scene.Node, label string) bool { return findLabel(n, label) != nil }

// TestCollapseFillWidth 根节点块级宽度：定宽容器内撑满可用宽（官方
// width:auto=100%；修复前收缩到内容最小宽、收起后标题被裁）。
func TestCollapseFillWidth(t *testing.T) {
	c := NewCollapse(collapsePanels()...)
	n := c.Build(testCtx())
	parent := scene.Box(scene.BoxSpec{})
	parent.SetWidth(500)
	parent.Add(n)
	parent.Layout(scene.Unbounded())
	if !approx(n.Size().W, 500) {
		t.Fatalf("定宽容器内根宽 = %v，应撑满 500（非最小宽）", n.Size().W)
	}
}

// TestCollapseSizes 尺寸档：表头 38/46/57.14、内容内距 12/16/24。
func TestCollapseSizes(t *testing.T) {
	cases := []struct {
		size   CollapseSize
		header float32
		pad    float32
	}{
		{CollapseSizeMiddle, 46, 16},
		{CollapseSizeSmall, 38, 12},
		{CollapseSizeLarge, 57.1429, 24},
	}
	for _, tc := range cases {
		c := NewCollapse(CollapsePanel{Title: "面板", Content: Spacer{Width: 30, Height: 10}})
		c.Size = tc.size
		c.ActiveKeys = []int{0}
		n := c.Build(testCtx())
		n.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
		header := n.Children()[0].Children()[0].Children()[0]
		if h := header.BoundsInRoot().H(); !approx(h, tc.header) {
			t.Fatalf("size=%v 表头高 = %v，应 %v", tc.size, h, tc.header)
		}
		content := findLabel(n, "collapse-content")
		want := 1 + tc.pad*2 + 10 // 顶线 + 内距 + Spacer
		if content == nil || !approx(content.Size().H, want) {
			t.Fatalf("size=%v 内容高 = %v，应 %v", tc.size, content.Size().H, want)
		}
	}
}

// TestCollapseIconEnd 图标末尾：箭头右缘 = 表头右缘 − 内距 16。
func TestCollapseIconEnd(t *testing.T) {
	c := NewCollapse(CollapsePanel{Title: "面板", Content: Spacer{Width: 30, Height: 10}})
	c.ExpandIconPosition = CollapseIconEnd
	c.ActiveKeys = []int{0}
	n := c.Build(testCtx())
	n.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
	header := n.Children()[0].Children()[0].Children()[0]
	arrow := findLabel(n, "collapse-arrow")
	if arrow == nil {
		t.Fatal("缺少 collapse-arrow")
	}
	if d := header.BoundsInRoot().Max.X - arrow.BoundsInRoot().Max.X; !approx(d, 16) {
		t.Fatalf("箭头右缘距表头右缘 = %v，应 16（内距）", d)
	}
}

// TestCollapseShowArrowFalse 隐藏箭头：该面板无箭头节点，整行仍可切换。
func TestCollapseShowArrowFalse(t *testing.T) {
	r := newControlRig()
	off := false
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}},
		CollapsePanel{Title: "面板二", Content: Spacer{Width: 30, Height: 10}, ShowArrow: &off},
	)
	r.mount(c)
	col := c.Node().Children()[0]
	item1 := col.Children()[1]
	if hasLabel(item1, "collapse-arrow") {
		t.Fatal("ShowArrow=false 面板不应有箭头")
	}
	if !hasLabel(col.Children()[0], "collapse-arrow") {
		t.Fatal("默认面板应有箭头")
	}
	hb := item1.Children()[0].BoundsInRoot()
	r.click(hb.Center().X, hb.Center().Y)
	if len(c.ActiveKeys) != 1 || c.ActiveKeys[0] != 1 {
		t.Fatalf("点击无箭头面板后 ActiveKeys = %v，应 [1]", c.ActiveKeys)
	}
}

// TestCollapseExtraDoesNotToggle 点击 extra 只触发自身回调，不切换面板。
func TestCollapseExtraDoesNotToggle(t *testing.T) {
	r := newControlRig()
	clicked := 0
	btn := &Button{Text: "E", Size: ui.SizeSmall, OnClick: func() { clicked++ }}
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}, Extra: btn},
	)
	r.mount(c)
	eb := findLabel(c.Node(), "collapse-extra")
	if eb == nil {
		t.Fatal("缺少 collapse-extra 锚")
	}
	b := eb.BoundsInRoot()
	r.click(b.Center().X, b.Center().Y)
	if clicked != 1 {
		t.Fatalf("extra 点击次数 = %d，应 1", clicked)
	}
	if len(c.ActiveKeys) != 0 {
		t.Fatalf("extra 点击不应切换面板，ActiveKeys = %v", c.ActiveKeys)
	}
}

// TestCollapseCollapsibleModes 触发区域三种模式。
func TestCollapseCollapsibleModes(t *testing.T) {
	// header：仅标题/图标可点，表头内距区不响应。
	r := newControlRig()
	hm := CollapseCollapsibleHeader
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}, Collapsible: &hm},
	)
	r.mount(c)
	item := c.Node().Children()[0].Children()[0]
	hb := item.Children()[0].BoundsInRoot()
	r.click(hb.Min.X+100, hb.Min.Y+2) // 顶部内距区
	if len(c.ActiveKeys) != 0 {
		t.Fatalf("header 模式点内距区切换了面板：%v", c.ActiveKeys)
	}
	tb := findLabel(c.Node(), "collapse-title").BoundsInRoot()
	r.click(tb.Center().X, tb.Center().Y)
	if len(c.ActiveKeys) != 1 || c.ActiveKeys[0] != 0 {
		t.Fatalf("header 模式点标题后 ActiveKeys = %v，应 [0]", c.ActiveKeys)
	}

	// icon：仅图标可点，标题不响应。
	r2 := newControlRig()
	im := CollapseCollapsibleIcon
	c2 := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}, Collapsible: &im},
	)
	r2.mount(c2)
	tb2 := findLabel(c2.Node(), "collapse-title").BoundsInRoot()
	r2.click(tb2.Center().X, tb2.Center().Y)
	if len(c2.ActiveKeys) != 0 {
		t.Fatalf("icon 模式点标题切换了面板：%v", c2.ActiveKeys)
	}
	ab := findLabel(c2.Node(), "collapse-arrow").BoundsInRoot()
	r2.click(ab.Center().X, ab.Center().Y)
	if len(c2.ActiveKeys) != 1 || c2.ActiveKeys[0] != 0 {
		t.Fatalf("icon 模式点图标后 ActiveKeys = %v，应 [0]", c2.ActiveKeys)
	}

	// disabled：不响应且命中标注禁用。
	r3 := newControlRig()
	dm := CollapseCollapsibleDisabled
	c3 := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}, Collapsible: &dm},
	)
	r3.mount(c3)
	header := c3.Node().Children()[0].Children()[0].Children()[0]
	if !header.HitSpec().Disabled {
		t.Fatal("disabled 面板表头应标注禁用")
	}
	hb3 := header.BoundsInRoot()
	r3.click(hb3.Center().X, hb3.Center().Y)
	if len(c3.ActiveKeys) != 0 {
		t.Fatalf("disabled 面板点击后 ActiveKeys = %v，应 []", c3.ActiveKeys)
	}
	if r3.fm.Root().ChildCount() != 0 {
		t.Fatalf("disabled 面板不应进入焦点链，实际 %d", r3.fm.Root().ChildCount())
	}
}

// TestCollapseVariants borderless/ghost/carded 的根与内容差异。
func TestCollapseVariants(t *testing.T) {
	th := theme.Default()
	build := func(c *Collapse) *scene.Node {
		n := c.Build(testCtx())
		n.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
		return n
	}
	// borderless：无根描边、内容透明无顶线、内距 4/16/16。
	cb := NewCollapse(collapsePanels()...)
	cb.Borderless = true
	cb.ActiveKeys = []int{0}
	nb := build(cb)
	if rb := nb.Box(); rb.Border.StrokeWidth != 0 {
		t.Fatal("borderless 根不应有描边")
	}
	if hasLabel(nb, "collapse-content-line") {
		t.Fatal("borderless 内容不应有顶线")
	}
	contentB := findLabel(nb, "collapse-content")
	if contentB.Box().Fill.Color != (geom.Color{}) {
		t.Fatal("borderless 内容应透明")
	}
	if !approx(contentB.Size().H, 4+10+16) {
		t.Fatalf("borderless 内容高 = %v，应 30（4+10+16）", contentB.Size().H)
	}
	// ghost：根透明、无项间线、内容 12/16。
	cg := NewCollapse(collapsePanels()...)
	cg.Ghost = true
	cg.ActiveKeys = []int{0}
	ng := build(cg)
	if rb := ng.Box(); rb.Fill.Color != (geom.Color{}) || rb.Border.StrokeWidth != 0 {
		t.Fatal("ghost 根应透明无描边")
	}
	if hasLabel(ng, "collapse-divider") {
		t.Fatal("ghost 不应有项间线")
	}
	contentG := findLabel(ng, "collapse-content")
	if !approx(contentG.Size().H, 12+10+12) {
		t.Fatalf("ghost 内容高 = %v，应 34（12+10+12）", contentG.Size().H)
	}
	// carded：根白底、每项 fillAlter 卡片 + 24 间距。
	cc := NewCollapse(collapsePanels()...)
	cc.Carded = true
	cc.Borderless = true
	cc.ActiveKeys = []int{0}
	nc := build(cc)
	if rb := nc.Box(); rb.Fill.Color != th.Color.Surface {
		t.Fatal("carded 根应为 Surface")
	}
	items := nc.Children()[0].Children()
	if len(items) != 3 {
		t.Fatalf("carded 面板数 = %d", len(items))
	}
	if it := items[0].Box(); it == nil || it.Fill.Color != th.Color.SurfaceSunken || !approx(it.Radius, th.Radius.LG) {
		t.Fatal("carded 面板应为 fillAlter 圆角卡片")
	}
	gap := items[1].BoundsInRoot().Min.Y - items[0].BoundsInRoot().Max.Y
	if !approx(gap, 24) {
		t.Fatalf("carded 卡片间距 = %v，应 24", gap)
	}
}

// TestCollapseExpandIconCustom 自定义展开图标替换默认箭头。
func TestCollapseExpandIconCustom(t *testing.T) {
	c := NewCollapse(CollapsePanel{Title: "面板", Content: Spacer{Width: 30, Height: 10}})
	c.ExpandIcon = func(open bool) ui.Widget {
		if open {
			return &Icon{Name: "minus", Size: 12}
		}
		return &Icon{Name: "plus", Size: 12}
	}
	c.ActiveKeys = []int{0}
	n := c.Build(testCtx())
	n.Layout(scene.NewConstraints(400, 400, 0, scene.Inf))
	arrow := findLabel(n, "collapse-arrow")
	if arrow == nil {
		t.Fatal("自定义图标缺少 collapse-arrow 锚")
	}
	if arrow.Kind() != scene.KindCustomPaint {
		t.Fatalf("自定义图标应为 CustomPaint 节点，实际 %v（默认箭头为 Transform）", arrow.Kind())
	}
	if !approx(arrow.BoundsInRoot().W(), 12) {
		t.Fatalf("自定义图标宽 = %v，应 12", arrow.BoundsInRoot().W())
	}
}

// ── 类型约束：确保组件满足 Widget 接口 ────────────────────────────

var (
	_ ui.Widget = (*Card)(nil)
	_ ui.Widget = (*Badge)(nil)
	_ ui.Widget = (*Tag)(nil)
	_ ui.Widget = (*Avatar)(nil)
	_ ui.Widget = (*Empty)(nil)
	_ ui.Widget = (*Skeleton)(nil)
	_ ui.Widget = (*Spin)(nil)
	_ ui.Widget = (*Steps)(nil)
	_ ui.Widget = (*Segmented)(nil)
	_ ui.Widget = (*Pagination)(nil)
	_ ui.Widget = (*Breadcrumb)(nil)
	_ ui.Widget = (*Collapse)(nil)
)

// TestBadgeWrapCorner 包裹形态：容器=子元素自然尺寸，角标中心落在子元素
// 右上角（antd absolute top:0 right:0 translate(50%,-50%)）。
func TestBadgeWrapCorner(t *testing.T) {
	wrap := func(b Badge, child ui.Widget) (*scene.Node, *scene.Node) {
		n := b.Build(testCtx())
		n.Layout(scene.Unbounded())
		if len(n.Children()) != 2 {
			t.Fatalf("包裹形态应有子元素+角标两个节点，实际 %d", len(n.Children()))
		}
		return n, n.Children()[1]
	}
	// 计数角标 + 40 头像。
	n, badge := wrap(Badge{Count: 5, Child: &Avatar{Icon: "user", Size: 40}}, nil)
	if n.Size().W != 40 || n.Size().H != 40 {
		t.Fatalf("包裹容器尺寸 = %v，应随子元素 40×40", n.Size())
	}
	if c := badge.BoundsInRoot().Center(); !approx(c.X, 40) || !approx(c.Y, 0) {
		t.Fatalf("计数角标中心 = %v，应子元素右上角 (40,0)", c)
	}
	// 圆点角标 + 32 方形头像。
	n2, dot := wrap(Badge{Dot: true, Child: &Avatar{Icon: "user", Shape: AvatarShapeSquare}}, nil)
	if n2.Size().W != 32 || n2.Size().H != 32 {
		t.Fatalf("包裹容器尺寸 = %v，应 32×32", n2.Size())
	}
	if c := dot.BoundsInRoot().Center(); !approx(c.X, 32) || !approx(c.Y, 0) {
		t.Fatalf("圆点中心 = %v，应 (32,0)", c)
	}
}
