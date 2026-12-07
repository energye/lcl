package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// anchorPage 是测试宿主：滚动内容 = [锚点?] + [区块...]，SectionTop 读区块
// 根坐标（布局落定后调用，等价 DOM getBoundingClientRect）。
type anchorPage struct {
	a           *Anchor
	sections    []string
	secH        float32
	prefix      float32
	suffix      float32
	anchorFirst bool
	// side 为真：左列区块 + 右列锚点（官方 basic 的两栏布局，配合默认 Affix）。
	side bool
	tops map[string]*scene.Node
}

func newAnchorPage(a *Anchor, sections []string, secH float32) *anchorPage {
	p := &anchorPage{a: a, sections: sections, secH: secH}
	p.a.SectionTop = func(href string) (float32, bool) {
		n := p.tops[href]
		if n == nil {
			return 0, false
		}
		return n.BoundsInRoot().Min.Y, true
	}
	return p
}

func (p *anchorPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.tops = make(map[string]*scene.Node, len(p.sections))
	col := scene.Flex(scene.Vertical, 0)
	if p.side {
		left := scene.Flex(scene.Vertical, 0)
		for _, href := range p.sections {
			b := scene.Box(scene.BoxSpec{}).SetSize2(120, p.secH)
			p.tops[href] = b
			left.Add(b)
		}
		right := scene.Flex(scene.Vertical, 0)
		right.SetWidth(160)
		right.Add(p.a.Build(ctx))
		row := scene.Flex(scene.Horizontal, 0)
		row.Add(left)
		row.Add(right)
		return row
	}
	if p.anchorFirst {
		col.Add(p.a.Build(ctx))
	}
	if p.prefix > 0 {
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(240, p.prefix))
	}
	for _, href := range p.sections {
		b := scene.Box(scene.BoxSpec{}).SetSize2(240, p.secH)
		p.tops[href] = b
		col.Add(b)
	}
	if !p.anchorFirst {
		col.Add(p.a.Build(ctx))
	}
	if p.suffix > 0 {
		col.Add(scene.Box(scene.BoxSpec{}).SetSize2(240, p.suffix))
	}
	return col
}

func mountAnchorPage(t *testing.T, w, h float32, p *anchorPage) (*wg.Container, *Scroll) {
	t.Helper()
	sc := &Scroll{Axis: scene.Vertical, Width: w, Height: h, Child: p}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.MountWidget(sc)
	frame(t, c)
	return c, sc
}

// contentY 返回区块在滚动内容中的 y（与当前偏移无关）。
func contentY(t *testing.T, p *anchorPage, sc *Scroll, href string) float32 {
	t.Helper()
	n := p.tops[href]
	if n == nil {
		t.Fatalf("区块 %s 不存在", href)
	}
	return n.BoundsInRoot().Min.Y + sc.Offset
}

func anchorLinks(hrefs ...string) []AnchorItem {
	items := make([]AnchorItem, len(hrefs))
	for i, h := range hrefs {
		items[i] = AnchorItem{Href: h, Title: "Link " + h}
	}
	return items
}

func titleX(t *testing.T, a *Anchor, i int) float32 {
	t.Helper()
	if i >= len(a.titles) {
		t.Fatalf("标题 %d 不存在（共 %d）", i, len(a.titles))
	}
	return a.titles[i].node.BoundsInRoot().Min.X
}

// TestAnchorInitialAndScrollSync 初始高亮 + 滚动越区块翻转（官方最大 top 规则）。
func TestAnchorInitialAndScrollSync(t *testing.T) {
	a := NewAnchor(anchorLinks("#a", "#b", "#c")...)
	a.Affix = boolPtr(false)
	var changes []string
	a.OnChange = func(h string) { changes = append(changes, h) }
	p := newAnchorPage(a, []string{"#a", "#b", "#c"}, 100)
	c, sc := mountAnchorPage(t, 300, 120, p)

	if a.ActiveHref() != "#a" {
		t.Fatalf("初始高亮 = %q，应 #a", a.ActiveHref())
	}
	if len(changes) != 1 || changes[0] != "#a" {
		t.Fatalf("初始回调 = %v，应 [#a]", changes)
	}
	if !a.ink.Visible() || a.ink.Size().H != 22 || a.ink.Size().W != 2 {
		t.Fatalf("墨条 = visible:%v size:%v，应 2×22", a.ink.Visible(), a.ink.Size())
	}
	if got, want := a.ink.BoundsInRoot().Min.Y, a.titles[0].node.BoundsInRoot().Min.Y; !approx(got, want) {
		t.Fatalf("墨条 y = %v，应贴标题顶 %v", got, want)
	}

	scrollTo(t, c, sc, 150)
	if a.ActiveHref() != "#b" {
		t.Fatalf("滚动 150 高亮 = %q，应 #b", a.ActiveHref())
	}
	scrollTo(t, c, sc, 210)
	if a.ActiveHref() != "#c" {
		t.Fatalf("滚动 210 高亮 = %q，应 #c", a.ActiveHref())
	}
	scrollTo(t, c, sc, 0)
	if a.ActiveHref() != "#a" {
		t.Fatalf("回顶高亮 = %q，应 #a", a.ActiveHref())
	}
	want := []string{"#a", "#b", "#c", "#a"}
	if len(changes) != len(want) {
		t.Fatalf("回调序列 = %v，应 %v", changes, want)
	}
	for i := range want {
		if changes[i] != want[i] {
			t.Fatalf("回调序列 = %v，应 %v", changes, want)
		}
	}
}

// TestAnchorThresholdBoundary 阈值 = OffsetTop + Bounds；等于触发，越出清除。
func TestAnchorThresholdBoundary(t *testing.T) {
	a := NewAnchor(anchorLinks("#a")...)
	a.Affix = boolPtr(false)
	a.OffsetTop = 10
	a.Bounds = 5
	var changes []string
	a.OnChange = func(h string) { changes = append(changes, h) }
	p := newAnchorPage(a, []string{"#a"}, 300)
	p.prefix = 100
	p.anchorFirst = true
	c, sc := mountAnchorPage(t, 300, 120, p)

	base := contentY(t, p, sc, "#a")
	scrollTo(t, c, sc, base-15) // 区块顶在视口内 -15：阈值 15 边界内
	if a.ActiveHref() != "#a" {
		t.Fatalf("阈值内应高亮，实际 %q", a.ActiveHref())
	}
	scrollTo(t, c, sc, base-14) // 视口内 -14，仍 <= 15
	if a.ActiveHref() != "#a" {
		t.Fatal("边界内仍应高亮")
	}
	scrollTo(t, c, sc, base-16) // 视口内 -16 > 15 → 无候选
	if a.ActiveHref() != "" {
		t.Fatalf("越出阈值应清除高亮，实际 %q", a.ActiveHref())
	}
	if a.ink.Visible() {
		t.Fatal("无高亮时墨条必须隐藏")
	}
	if len(changes) != 2 || changes[0] != "#a" || changes[1] != "" {
		t.Fatalf("回调 = %v，应 [#a, 空]", changes)
	}
}

// TestAnchorTargetOffsetOverridesOffsetTop 官方：targetOffset 已设时阈值用它，
// 未设才回退 offsetTop。
func TestAnchorTargetOffsetOverridesOffsetTop(t *testing.T) {
	zero := float32(0)
	a := NewAnchor(anchorLinks("#a")...)
	a.Affix = boolPtr(false)
	a.OffsetTop = 50
	a.TargetOffset = &zero // 偏移阈值 = 0 + bounds 5
	p := newAnchorPage(a, []string{"#a"}, 300)
	p.prefix = 100
	p.anchorFirst = true
	c, sc := mountAnchorPage(t, 300, 120, p)
	base := contentY(t, p, sc, "#a")
	scrollTo(t, c, sc, base-5) // 视口内 5 <= 5
	if a.ActiveHref() != "#a" {
		t.Fatalf("targetOffset=0 时阈值应为 5，实际高亮 %q", a.ActiveHref())
	}
	scrollTo(t, c, sc, base-6) // 视口内 6 > 5
	if a.ActiveHref() != "" {
		t.Fatalf("阈值外应清除，实际 %q", a.ActiveHref())
	}

	b := NewAnchor(anchorLinks("#a")...)
	b.Affix = boolPtr(false)
	b.OffsetTop = 50 // 未设 targetOffset → 阈值 55
	p2 := newAnchorPage(b, []string{"#a"}, 100)
	p2.prefix = 100
	p2.anchorFirst = true
	c2, sc2 := mountAnchorPage(t, 300, 120, p2)
	base2 := contentY(t, p2, sc2, "#a")
	scrollTo(t, c2, sc2, base2-56) // 视口内 56 > 55
	if b.ActiveHref() != "" {
		t.Fatalf("offsetTop=50 阈值 55 外应清除，实际 %q", b.ActiveHref())
	}
	scrollTo(t, c2, sc2, base2-55) // 视口内 55 <= 55
	if b.ActiveHref() != "#a" {
		t.Fatalf("offsetTop 阈值内应高亮，实际 %q", b.ActiveHref())
	}
}

// TestAnchorSectionMissingIgnored 无区块的链接不参与候选，也不滚动。
func TestAnchorSectionMissingIgnored(t *testing.T) {
	a := NewAnchor(anchorLinks("#a", "#missing", "#c")...)
	a.Affix = boolPtr(false)
	p := newAnchorPage(a, []string{"#a", "#c"}, 100)
	c, sc := mountAnchorPage(t, 300, 120, p)
	scrollTo(t, c, sc, 110)
	if a.ActiveHref() != "#c" {
		t.Fatalf("缺失区块应被跳过，高亮 = %q，应 #c", a.ActiveHref())
	}
	before := sc.Offset
	a.activate("#missing")
	frame(t, c)
	if sc.Offset != before {
		t.Fatalf("缺失区块点击不应滚动：%v → %v", before, sc.Offset)
	}
	if a.ActiveHref() != "#missing" {
		t.Fatalf("点击仍应置高亮（官方语义），实际 %q", a.ActiveHref())
	}
}

// TestAnchorClickScrollAnimation 点击真实滚动：450ms 墙钟动画、终点贴区块顶、
// 动画期高亮不因中间滚动翻转。
func TestAnchorClickScrollAnimation(t *testing.T) {
	a := NewAnchor(anchorLinks("#a", "#b", "#c")...)
	a.Affix = boolPtr(false)
	var changes []string
	a.OnChange = func(h string) { changes = append(changes, h) }
	p := newAnchorPage(a, []string{"#a", "#b", "#c"}, 200)
	c, sc := mountAnchorPage(t, 300, 100, p)

	a.activate("#c")
	if a.ActiveHref() != "#c" {
		t.Fatalf("点击后高亮 = %q，应 #c", a.ActiveHref())
	}
	frame(t, c) // t≈0：动画刚起步
	if sc.Offset > 1 {
		t.Fatalf("动画首帧不应跳变，offset=%v", sc.Offset)
	}
	if !c.Animating() {
		t.Fatal("动画期必须声明帧泵")
	}
	// 墙钟推进到中点（不 sleep）：位移应严格处于两端之间，高亮保持 #c。
	a.animStart = a.now() - 225*time.Millisecond
	frame(t, c)
	if sc.Offset <= 0 || sc.Offset >= 400 {
		t.Fatalf("动画中点 offset=%v，应在 (0,400)", sc.Offset)
	}
	if a.ActiveHref() != "#c" {
		t.Fatalf("动画期高亮被中间滚动翻转：%q", a.ActiveHref())
	}
	// 越过时长：落终值、释放动画声明、只回调一次（#c）。
	a.animStart = a.now() - time.Second
	frame(t, c)
	if sc.Offset != 400 {
		t.Fatalf("动画终点 offset=%v，应 400", sc.Offset)
	}
	if c.Animating() {
		t.Fatal("动画结束必须释放 60Hz 声明")
	}
	if len(changes) != 2 || changes[0] != "#a" || changes[1] != "#c" {
		t.Fatalf("回调 = %v，应 [#a, #c]", changes)
	}
}

// TestAnchorClickReduceMotion 动效关闭（时长 0）：点击直落目标，不起动画声明。
func TestAnchorClickReduceMotion(t *testing.T) {
	a := NewAnchor(anchorLinks("#a", "#b")...)
	a.Affix = boolPtr(false)
	p := newAnchorPage(a, []string{"#a", "#b"}, 200)
	c, sc := mountAnchorPage(t, 300, 100, p)
	a.animDur = 0 // ctx.Motion(450ms) 在 ReduceMotion 下返回 0 的等价
	a.activate("#b")
	frame(t, c)
	if sc.Offset != 200 {
		t.Fatalf("直落终点 offset=%v，应 200", sc.Offset)
	}
	if c.Animating() {
		t.Fatal("时长 0 不应声明动画")
	}
}

// TestAnchorClickSameNoChangeButScrolls 点击当前项：不回调但仍滚动到位。
func TestAnchorClickSameNoChangeButScrolls(t *testing.T) {
	a := NewAnchor(anchorLinks("#a", "#b")...)
	a.Affix = boolPtr(false)
	var n int
	a.OnChange = func(string) { n++ }
	p := newAnchorPage(a, []string{"#a", "#b"}, 200)
	c, sc := mountAnchorPage(t, 300, 100, p)
	scrollTo(t, c, sc, 100) // #a 仍在阈值内（top=-100+? 区块顶 0 → -100）
	base := n
	a.activate("#a")
	a.animPending = false // 跳过首帧锚定，直接注入推进后的起点
	a.animStart = a.now() - time.Second
	frame(t, c)
	if sc.Offset != 0 {
		t.Fatalf("同项点击应滚回区块顶 0，实际 %v", sc.Offset)
	}
	if n != base {
		t.Fatalf("同项点击不应回调，n %d → %d", base, n)
	}
}

// TestAnchorGetCurrentAnchorDisplaysOnly 自定义高亮只影响显示与 ink，
// OnChange 仍回报计算值。
func TestAnchorGetCurrentAnchorDisplaysOnly(t *testing.T) {
	a := NewAnchor(anchorLinks("#a", "#b", "#c")...)
	a.Affix = boolPtr(false)
	a.GetCurrentAnchor = func(string) string { return "#c" }
	var changes []string
	a.OnChange = func(h string) { changes = append(changes, h) }
	p := newAnchorPage(a, []string{"#a", "#b", "#c"}, 100)
	c, sc := mountAnchorPage(t, 300, 120, p)
	if a.ActiveHref() != "#c" {
		t.Fatalf("显示高亮 = %q，应自定义 #c", a.ActiveHref())
	}
	if len(changes) != 1 || changes[0] != "#a" {
		t.Fatalf("OnChange 应回报计算值 [#a]，实际 %v", changes)
	}
	if !a.ink.Visible() || !approx(a.ink.BoundsInRoot().Min.Y, a.titles[2].node.BoundsInRoot().Min.Y) {
		t.Fatal("墨条应落在自定义高亮项")
	}
	scrollTo(t, c, sc, 150)
	if len(changes) != 2 || changes[1] != "#b" {
		t.Fatalf("滚动后 OnChange 应回报 #b，实际 %v", changes)
	}
	if a.ActiveHref() != "#c" {
		t.Fatalf("显示高亮应保持 #c，实际 %q", a.ActiveHref())
	}
}

// TestAnchorAffixDefaultPins 默认 affix=true：滚过占位后钉在视口顶 + offsetTop。
func TestAnchorAffixDefaultPins(t *testing.T) {
	a := NewAnchor(anchorLinks("#a")...)
	a.OffsetTop = 20
	p := newAnchorPage(a, nil, 0)
	p.prefix = 400
	p.suffix = 400
	p.anchorFirst = false
	c, sc := mountAnchorPage(t, 300, 150, p)
	if a.affix == nil || a.affix.Affixed() {
		t.Fatal("初始不应固定（affix 应已创建）")
	}
	scrollTo(t, c, sc, 420)
	frame(t, c) // 固定结构切换在下一帧重建完成
	if !a.affix.Affixed() {
		t.Fatal("滚过占位后应固定")
	}
	vp := sc.view.BoundsInRoot()
	if got := a.root.BoundsInRoot().Min.Y; !approx(got, vp.Min.Y+20) {
		t.Fatalf("固定 y = %v，应视口顶+20 = %v", got, vp.Min.Y+20)
	}
	scrollTo(t, c, sc, 0)
	frame(t, c)
	if a.affix.Affixed() {
		t.Fatal("回滚应还原未固定")
	}
}

// TestAnchorNoScrollAncestorLazy 无 Scroll 祖先：不监听、不固定、内容照常绘制。
func TestAnchorNoScrollAncestorLazy(t *testing.T) {
	for _, withAffix := range []bool{false, true} {
		a := NewAnchor(anchorLinks("#a")...)
		if !withAffix {
			a.Affix = boolPtr(false)
		}
		var changes int
		a.OnChange = func(string) { changes++ }
		a.SectionTop = func(string) (float32, bool) { return 0, true }
		c := wg.NewHeadless(wg.DefaultOptions())
		c.Resize(400, 300)
		c.MountWidget(a)
		frame(t, c)
		frame(t, c)
		if changes != 0 || a.ActiveHref() != "" {
			t.Fatalf("affix=%v 无滚动祖先不应有高亮回调，changes=%d active=%q", withAffix, changes, a.ActiveHref())
		}
		if a.root == nil || len(a.titles) == 0 {
			t.Fatalf("affix=%v 内容必须照常绘制", withAffix)
		}
		if a.ink.Visible() {
			t.Fatalf("affix=%v 无高亮时墨条应隐藏", withAffix)
		}
		if withAffix && a.affix != nil && a.affix.Affixed() {
			t.Fatalf("无 Scroll 祖先不应固定")
		}
		c.Close()
	}
}

// TestAnchorVerticalNestedGeometry 嵌套缩进/行高/行距按 5.29.3 实测。
func TestAnchorVerticalNestedGeometry(t *testing.T) {
	a := NewAnchor(
		AnchorItem{Href: "#a", Title: "A", Children: []AnchorItem{
			{Href: "#a1", Title: "A1"},
			{Href: "#a2", Title: "A2"},
		}},
		AnchorItem{Href: "#b", Title: "B"},
	)
	a.Affix = boolPtr(false)
	p := newAnchorPage(a, []string{"#a", "#a1", "#a2", "#b"}, 100)
	_, _ = mountAnchorPage(t, 320, 120, p)
	if len(a.titles) != 4 {
		t.Fatalf("标题数 = %d，应 4（含嵌套）", len(a.titles))
	}
	root := a.root
	ox := root.AbsOrigin().X
	if got := titleX(t, a, 0) - ox; !approx(got, 18) {
		t.Fatalf("顶层标题 x = %v，应 2+16=18", got)
	}
	if got := titleX(t, a, 1) - ox; !approx(got, 34) {
		t.Fatalf("嵌套标题 x = %v，应 2+16+16=34", got)
	}
	if got := titleX(t, a, 3) - ox; !approx(got, 18) {
		t.Fatalf("第二顶层标题 x = %v，应 18", got)
	}
	// 行高 22；父项行高 = 4+22+3+26+26+4 = 85；根高 = 85+30 = 115。
	if got := a.titles[0].node.Size().H; !approx(got, 22) {
		t.Fatalf("标题行高 = %v，应 22", got)
	}
	if got := root.Size().H; !approx(got, 115) {
		t.Fatalf("根高 = %v，应 115", got)
	}
	// 首项 active：ink 贴标题顶、高 22、x=根内容原点。
	ink := a.ink.BoundsInRoot()
	title := a.titles[0].node.BoundsInRoot()
	if !approx(ink.Min.Y, title.Min.Y) || !approx(ink.H(), 22) || !approx(ink.Min.X, root.BoundsInRoot().Min.X) {
		t.Fatalf("墨条 = %+v，标题 = %+v，根 = %+v", ink, title, root.BoundsInRoot())
	}
}

// TestAnchorHorizontalGeometry 横排：行高 30、底线、ink 贴 active 标题。
func TestAnchorHorizontalGeometry(t *testing.T) {
	a := NewAnchor(
		AnchorItem{Href: "#a", Title: "Part 1", Children: []AnchorItem{{Href: "#x", Title: "X"}}},
		AnchorItem{Href: "#b", Title: "Part 2"},
		AnchorItem{Href: "#c", Title: "Part 3"},
	)
	a.Direction = AnchorHorizontal
	a.Affix = boolPtr(false)
	p := newAnchorPage(a, []string{"#a", "#b", "#c"}, 100)
	c, _ := mountAnchorPage(t, 320, 120, p)
	if len(a.titles) != 3 {
		t.Fatalf("横排标题数 = %d，应 3（忽略 children）", len(a.titles))
	}
	root := a.root
	if got := root.Size().H; !approx(got, 30) {
		t.Fatalf("横排根高 = %v，应 30", got)
	}
	if !a.ink.Visible() {
		t.Fatal("首项应高亮")
	}
	if got := titleX(t, a, 0) - root.AbsOrigin().X; !approx(got, 2) {
		t.Fatalf("横排首项标题 x = %v，应 2（.ant-anchor 左内距）", got)
	}
	ink := a.ink.BoundsInRoot()
	title := a.titles[0].node.BoundsInRoot()
	if !approx(ink.Min.X, title.Min.X) || !approx(ink.W(), title.W()) || !approx(ink.H(), 2) {
		t.Fatalf("横排墨条 = %+v，标题 = %+v", ink, title)
	}
	if got := ink.Max.Y; !approx(got, root.BoundsInRoot().Max.Y) {
		t.Fatalf("横排墨条应贴底：ink.Max.Y=%v root.Max.Y=%v", got, root.BoundsInRoot().Max.Y)
	}
	if a.line == nil || !approx(a.line.Size().W, root.Size().W) || !approx(a.line.Size().H, 1) {
		t.Fatalf("底部分割线 = %+v", a.line.Size())
	}
	// 点击 Part 2 → ink 平移到第二项。
	a.activate("#b")
	a.animStart = a.now() - time.Second
	frame(t, c)
	ink = a.ink.BoundsInRoot()
	title = a.titles[1].node.BoundsInRoot()
	if !approx(ink.Min.X, title.Min.X) || !approx(ink.W(), title.W()) {
		t.Fatalf("切换后墨条 = %+v，标题 = %+v", ink, title)
	}
}

// TestAnchorHorizontalOverflowScroll 横排内容溢出：隐藏滚动条、滚轮可横移。
func TestAnchorHorizontalOverflowScroll(t *testing.T) {
	a := NewAnchor(
		AnchorItem{Href: "#a", Title: "A very long first anchor title"},
		AnchorItem{Href: "#b", Title: "A very long second anchor title"},
		AnchorItem{Href: "#c", Title: "A very long third anchor title"},
	)
	a.Direction = AnchorHorizontal
	a.Affix = boolPtr(false)
	p := newAnchorPage(a, []string{"#a", "#b", "#c"}, 100)
	p.anchorFirst = true
	c, _ := mountAnchorPage(t, 200, 120, p)
	var view *scene.Node
	for _, ch := range a.root.Children() {
		if ch.HitSpec().Label == a.label("-hscroll") {
			view = ch
		}
	}
	if view == nil {
		t.Fatal("横排必须使用横向滚动视口")
	}
	if view.ScrollOffset() != 0 {
		t.Fatalf("初始横向偏移 = %v", view.ScrollOffset())
	}
	vp := view.BoundsInRoot()
	c.PushEvent(&input.WheelEvent{
		Pos:   geom.Pt((vp.Min.X+vp.Max.X)/2, (vp.Min.Y+vp.Max.Y)/2),
		Delta: geom.Pt(120, 0), Time: time.Now(),
	})
	frame(t, c)
	if view.ScrollOffset() <= 0 {
		t.Fatalf("滚轮 X 应横移溢出内容，offset=%v", view.ScrollOffset())
	}
}

// boolPtr 是 *bool 字面量辅助。
func boolPtr(v bool) *bool { return &v }

// TestAnchorDirectionBoundsDefault 零值 Anchor 的 Bounds 默认 5。
func TestAnchorDirectionBoundsDefault(t *testing.T) {
	a := &Anchor{Items: anchorLinks("#a")}
	if got := a.bounds(); !approx(got, 5) {
		t.Fatalf("零值 Bounds 默认 = %v，应 5", got)
	}
}
