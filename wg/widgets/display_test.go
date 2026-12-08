package widgets

import (
	"testing"
	"time"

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
	c.Elevated = false
	n := c.Build(testCtx())
	n.Layout(scene.Unbounded())
	if len(n.Children()) != 1 {
		t.Fatalf("Card 应包含一个纵向 Flex，实际 %d 个子节点", len(n.Children()))
	}
	col := n.Children()[0]
	// 标题 + 分隔线 + 内容 + 底部 = 4
	if got := len(col.Children()); got != 4 {
		t.Fatalf("Card 主体子节点 = %d，应为 4", got)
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
	e := (&Empty{Text: "空空如也", Subtext: "试试新建", Width: 260}).Build(testCtx())
	e.Layout(scene.Unbounded())
	if e.Size().W != 260 || e.Size().H != 96 {
		t.Fatalf("Empty 尺寸 = %+v", e.Size())
	}
	if got := len(e.Children()); got != 3 {
		t.Fatalf("Empty 子节点 = %d（图标+主文案+副文案应为 3）", got)
	}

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

func TestCollapseToggle(t *testing.T) {
	// 展开：初始全收起，点第一项表头应展开并带出内容
	r := newControlRig()
	c := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}},
		CollapsePanel{Title: "面板二", Content: Spacer{Width: 30, Height: 10}},
	)
	changed := -2
	c.OnChange = func(i int) { changed = i }
	r.mount(c)
	if got := len(c.Node().Children()); got != 2 {
		t.Fatalf("折叠组节点数 = %d，应含两个纵向项", got)
	}
	if got := len(c.Node().Children()[0].Children()); got != 1 {
		t.Fatalf("收起态应只含表头，实际 %d 个子节点", got)
	}
	r.click(20, 12)
	if c.Open != 0 || changed != 0 {
		t.Fatalf("展开失败: open=%d changed=%d", c.Open, changed)
	}
	// headless 下 MarkDirty 不自动重建，手动重建验证展开态
	// 新结构：collapse 根 → 面板容器（Box）→ 内容根（表头+内容包装）。
	rebuilt := c.Build(r.ctx)
	panel := rebuilt.Children()[0].Children()[0]
	if got := len(panel.Children()); got != 2 {
		t.Fatalf("展开后应含表头+内容两个子节点，实际 %d", got)
	}

	// 收起：初始就展开第一项，再点应收回
	r2 := newControlRig()
	c2 := NewCollapse(
		CollapsePanel{Title: "面板一", Content: Spacer{Width: 30, Height: 10}},
	)
	c2.Open = 0
	changed2 := -2
	c2.OnChange = func(i int) { changed2 = i }
	r2.mount(c2)
	r2.click(20, 12)
	if c2.Open != -1 || changed2 != -1 {
		t.Fatalf("收起失败: open=%d changed=%d", c2.Open, changed2)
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
