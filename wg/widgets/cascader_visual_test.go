package widgets

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Cascader antd 对齐视觉用例：触发框边框/开态主色环/清除钮/面板列宽
// 与分隔线/激活浅底/悬浮浅底/多选 tag 与复选框半选/搜索面板宽。

// casPixelPage 把被测控件放在 (20,20)，便于边框/环带按绝对像素采样。
type casPixelPage struct {
	ui.Base
	child ui.Widget
	x, y  float32
}

func (p *casPixelPage) Build(ctx *ui.BuildContext) *scene.Node {
	st := scene.Stack()
	n := p.child.Build(ctx)
	n.SetPositionKeepSize(true)
	n.SetStackPosition(geom.Pt(p.x, p.y))
	st.Add(n)
	return st
}

func newCascaderPixelRig(t *testing.T, cd *Cascader) *wg.Container {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.MountWidget(&casPixelPage{child: cd, x: 20, y: 20})
	frame(t, c)
	frame(t, c)
	return c
}

// casClick 在根坐标注入一次按下+抬起。
func casClick(t *testing.T, c *wg.Container, p geom.Point) {
	t.Helper()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	frame(t, c)
	frame(t, c)
}

// casHover 注入悬停移动。
func casHover(t *testing.T, c *wg.Container, p geom.Point) {
	t.Helper()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerHover, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: time.Now()})
	frame(t, c)
	frame(t, c)
}

// casFindText 在子树里按文本找节点。
func casFindText(c *wg.Container, label, text string) *scene.Node {
	var hit *scene.Node
	c.Scene().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label != label {
			return true
		}
		var b strings.Builder
		var walk func(x *scene.Node)
		walk = func(x *scene.Node) {
			if x.Text() != nil {
				b.WriteString(x.Text().Src)
			}
			for _, ch := range x.Children() {
				walk(ch)
			}
		}
		walk(n)
		if strings.Contains(b.String(), text) {
			hit = n
			return false
		}
		return true
	})
	return hit
}

// TestCascaderVisualTriggerStates 触发框 184×32、边框 #D9D9D9、
// hover #4096FF、开态 #1677FF + 2px rgba(5,145,255,.1) 环。
func TestCascaderVisualTriggerStates(t *testing.T) {
	cd := NewCascader()
	cd.Options = casTestOptions()
	c := newCascaderPixelRig(t, cd)
	root := crFind(c, "cascader")[0]
	b := root.BoundsInRoot()
	if !approx(b.Min.X, 20) || !approx(b.Min.Y, 20) || !approx(b.W(), 184) || !approx(b.H(), 32) {
		t.Fatalf("触发框几何 = %v，want (20,20,184,32)", b)
	}
	img := c.Snapshot()
	if r, g, bl := pxRGB(img, 112, 20); !near(r, 217, 4) || !near(g, 217, 4) || !near(bl, 217, 4) {
		t.Fatalf("默认边框像素 = (%d,%d,%d)，want #D9D9D9", r, g, bl)
	}
	casHover(t, c, geom.Pt(112, 36))
	img = c.Snapshot()
	if r, g, bl := pxRGB(img, 112, 20); !near(r, 64, 6) || !near(g, 150, 6) || !near(bl, 255, 6) {
		t.Fatalf("hover 边框像素 = (%d,%d,%d)，want #4096FF", r, g, bl)
	}
	casClick(t, c, geom.Pt(112, 36))
	if !cd.IsOpen() {
		t.Fatal("点击触发框应打开面板")
	}
	if len(crFind(c, "cascader-panel")) != 1 {
		t.Fatal("面板未渲染")
	}
	img = c.Snapshot()
	if r, g, bl := pxRGB(img, 112, 20); !near(r, 22, 6) || !near(g, 119, 6) || !near(bl, 255, 6) {
		t.Fatalf("开态边框像素 = (%d,%d,%d)，want #1677FF", r, g, bl)
	}
	// 环带画在节点外 2px（y=18/19），rgba(5,145,255,.1) 叠页面底 #F5F5F5。
	if r, g, bl := pxRGB(img, 112, 19); !near(r, 221, 8) || !near(g, 235, 6) || !near(bl, 246, 4) {
		t.Fatalf("开态环带像素 = (%d,%d,%d)，want ≈(221,235,246)", r, g, bl)
	}
}

// TestCascaderVisualPanelColumns 面板一行高一列 111、分隔线 #F0F0F0、
// 展开第二列、激活项 #E6F4FF、hover 项 rgba(0,0,0,.04) 叠白。
func TestCascaderVisualPanelColumns(t *testing.T) {
	cd := NewCascader()
	cd.Options = casTestOptions()
	c := newCascaderPixelRig(t, cd)
	casClick(t, c, geom.Pt(112, 36))
	panel := crFind(c, "cascader-panel")[0]
	pb := panel.BoundsInRoot()
	if !approx(pb.W(), 111) || !approx(pb.H(), 180) || !approx(pb.Min.Y, 56) {
		t.Fatalf("单列面板 = %v，want w111 h180 下距 4", pb)
	}
	items := crFind(c, "cascader-item")
	if len(items) != 2 {
		t.Fatalf("首列条目 = %d，want 2", len(items))
	}
	// 点第一项展开：活动路径底色 #E6F4FF。
	casClick(t, c, items[0].BoundsInRoot().Center())
	panel = crFind(c, "cascader-panel")[0]
	pb = panel.BoundsInRoot()
	if pb.W() <= 112 {
		t.Fatalf("展开后应出现第二列，面板宽 = %v", pb.W())
	}
	cols := crFind(c, "cascader-col")
	if len(cols) != 2 {
		t.Fatalf("展开后列数 = %d，want 2", len(cols))
	}
	if w := cols[0].BoundsInRoot().W(); !approx(w, 111) {
		t.Fatalf("首列宽 = %v，want 111", w)
	}
	img := c.Snapshot()
	// 分隔线在首列右缘（1px Split）。
	sx := int(cols[0].BoundsInRoot().Max.X)
	sy := int(pb.Min.Y + 90)
	if r, g, bl := pxRGB(img, sx, sy); !near(r, 240, 5) || !near(g, 240, 5) || !near(bl, 240, 5) {
		t.Fatalf("分隔线像素 = (%d,%d,%d)，want #F0F0F0", r, g, bl)
	}
	// 激活项左侧留白处采样（避开文字墨迹）。
	active := casFindText(c, "cascader-item", "浙江")
	if active == nil {
		t.Fatal("未找到浙江条目")
	}
	ab := active.BoundsInRoot()
	if r, g, bl := pxRGB(img, int(ab.Min.X)+4, int(ab.Min.Y+16)); !near(r, 230, 4) || !near(g, 244, 4) || !near(bl, 255, 3) {
		t.Fatalf("激活项底色 = (%d,%d,%d)，want #E6F4FF", r, g, bl)
	}
	// 悬停江苏条目 → rgba(0,0,0,.04) 叠白 = #F5F5F5。
	hover := casFindText(c, "cascader-item", "江苏")
	casHover(t, c, hover.BoundsInRoot().Center())
	img = c.Snapshot()
	hb := hover.BoundsInRoot()
	if r, g, bl := pxRGB(img, int(hb.Min.X)+4, int(hb.Min.Y+16)); !near(r, 245, 4) || !near(g, 245, 4) || !near(bl, 245, 4) {
		t.Fatalf("hover 项底色 = (%d,%d,%d)，want #F5F5F5", r, g, bl)
	}
}

// TestCascaderVisualMultiTag 多选：父级勾选 → tag 24 高、底 rgba(0,0,0,.06)
// 叠白 = #F0F0F0；叶子勾选 → 父级复选框半选（主色方块）。
func TestCascaderVisualMultiTag(t *testing.T) {
	cd := NewCascader()
	cd.Multiple = true
	cd.Options = casTestOptions()
	c := newCascaderPixelRig(t, cd)
	casClick(t, c, geom.Pt(112, 36))
	// 勾选浙江父级（第一个复选框）：trigger（MarkDirty）+ 面板刷新经 PostUI。
	checks := crFind(c, "cascader-check")
	if len(checks) != 2 {
		t.Fatalf("多选首列复选框 = %d，want 2", len(checks))
	}
	casClick(t, c, checks[0].BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	tags := crFind(c, "cascader-tag")
	if len(tags) != 1 {
		t.Fatalf("tag 数 = %d，want 1（父路径浙江）", len(tags))
	}
	tb := tags[0].BoundsInRoot()
	if !approx(tb.H(), 24) || !approx(tb.Min.X, 24) || !approx(tb.Min.Y, 24) {
		t.Fatalf("tag 几何 = %v，want h24 起点(24,24)", tb)
	}
	img := c.Snapshot()
	if r, g, bl := pxRGB(img, int(tb.Min.X)+3, int(tb.Min.Y)+12); !near(r, 240, 4) || !near(g, 240, 4) || !near(bl, 240, 4) {
		t.Fatalf("tag 底色 = (%d,%d,%d)，want #F0F0F0", r, g, bl)
	}
	// 再点浙江复选框取消全部；随后展开并勾一个叶子 → 父级半选。
	casClick(t, c, crFind(c, "cascader-check")[0].BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	if len(crFind(c, "cascader-tag")) != 0 {
		t.Fatal("取消父级后 tag 应清空")
	}
	zhe := casFindText(c, "cascader-item", "浙江")
	casClick(t, c, zhe.BoundsInRoot().Center())
	hz := casFindText(c, "cascader-item", "杭州")
	if hz == nil {
		t.Fatal("展开浙江后未找到杭州")
	}
	casClick(t, c, hz.BoundsInRoot().Center())
	xi := casFindText(c, "cascader-item", "西湖区")
	if xi == nil {
		t.Fatal("展开杭州后未找到西湖区")
	}
	casClick(t, c, xi.BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	half := crFind(c, "cascader-check")[0].BoundsInRoot()
	img = c.Snapshot()
	if r, g, bl := pxRGB(img, int(half.Center().X), int(half.Center().Y)); !near(r, 22, 8) || !near(g, 119, 8) || !near(bl, 255, 8) {
		t.Fatalf("半选方块像素 = (%d,%d,%d)，want #1677FF", r, g, bl)
	}
	if len(crFind(c, "cascader-tag")) != 1 {
		t.Fatalf("叶子勾选后 tag 数 = %d，want 1", len(crFind(c, "cascader-tag")))
	}
}

// TestCascaderVisualClear 清除钮：值存在时 hover 触发框显示 12×12 圆钮，
// 点击清空值并回调空切片。
func TestCascaderVisualClear(t *testing.T) {
	cd := NewCascader()
	cd.Options = casTestOptions()
	cd.Value = []string{"zj", "hz", "xihu"}
	var got []string
	called := false
	cd.OnChange = func(path []string) { called = true; got = path }
	c := newCascaderPixelRig(t, cd)
	clear := crFind(c, "cascader-clear")[0]
	if clear.Visible() {
		t.Fatal("未悬停时清除钮应隐藏")
	}
	casHover(t, c, geom.Pt(112, 36))
	clear = crFind(c, "cascader-clear")[0]
	if !clear.Visible() {
		t.Fatal("悬停后清除钮应显示")
	}
	cb := clear.BoundsInRoot()
	if !approx(cb.W(), 12) || !approx(cb.H(), 12) || !approx(cb.Max.X, 193) {
		t.Fatalf("清除钮几何 = %v，want 12×12 右距 11（右缘 193）", cb)
	}
	img := c.Snapshot()
	// 圆盘左侧（避开白色叉）应为 colorTextPlaceholder #BFBFBF。
	if r, g, bl := pxRGB(img, int(cb.Min.X)+1, int(cb.Center().Y)); !near(r, 191, 10) || !near(g, 191, 10) || !near(bl, 191, 10) {
		t.Fatalf("清除钮圆盘像素 = (%d,%d,%d)，want ≈#BFBFBF", r, g, bl)
	}
	casClick(t, c, cb.Center())
	frame(t, c)
	frame(t, c)
	if len(cd.Value) != 0 || !called || len(got) != 0 {
		t.Fatalf("清除后 Value=%v called=%v 回调=%v", cd.Value, called, got)
	}
}

// TestCascaderVisualSearchPanel 搜索面板：单列 180 高、宽度随内容（>111）、
// 完整路径行，命中段红色。
func TestCascaderVisualSearchPanel(t *testing.T) {
	cd := NewCascader()
	cd.Options = casTestOptions()
	cd.ShowSearch = true
	c := newCascaderPixelRig(t, cd)
	casClick(t, c, geom.Pt(112, 36))
	if !cd.IsOpen() {
		t.Fatal("搜索触发框点击应打开面板")
	}
	cd.search = "西湖"
	cd.refreshPanel()
	frame(t, c)
	frame(t, c)
	panel := crFind(c, "cascader-panel")[0]
	pb := panel.BoundsInRoot()
	if !approx(pb.H(), 180) {
		t.Fatalf("搜索面板高 = %v，want 180", pb.H())
	}
	if pb.W() < 111 {
		t.Fatalf("搜索面板宽 = %v，want ≥111", pb.W())
	}
	row := casFindText(c, "cascader-search-item", "浙江 / 杭州 / 西湖区")
	if row == nil {
		t.Fatal("未找到完整路径搜索结果行")
	}
	var red bool
	c.Scene().Walk(func(n *scene.Node) bool {
		if ts := n.Text(); ts != nil {
			if ts.Src == "西湖" && ts.Color == theme.Default().Color.Danger {
				red = true
			}
		}
		return true
	})
	if !red {
		t.Fatal("命中关键词未以 Danger（colorHighlight #FF4D4F）绘制")
	}
}

// casScrollOptions 20 个 Light 子项（内容超视口，滚动条可见）。
func casScrollOptions() []*CascaderOption {
	children := make([]*CascaderOption, 0, 20)
	for i := 0; i < 20; i++ {
		children = append(children, &CascaderOption{
			Value: fmt.Sprintf("n%d", i),
			Label: fmt.Sprintf("Number %02d", i),
		})
	}
	return []*CascaderOption{
		{Value: "light", Label: "Light", Children: children},
		{Value: "bamboo", Label: "Bamboo"},
	}
}

// TestCascaderVisualScrollbarHoverWheel 回归（真窗反馈）：多选面板子行
// hover / 复选框 hover / 滚轮滚动后，滚动条像素必须保持（子树缓存分叉
// 表自含裁剪栈的机制级修复，见 render/recorder_test.go）。
func TestCascaderVisualScrollbarHoverWheel(t *testing.T) {
	cd := NewCascader()
	cd.Multiple = true
	cd.Options = casScrollOptions()
	c := newCascaderPixelRig(t, cd)
	casClick(t, c, geom.Pt(112, 36))
	light := casFindText(c, "cascader-item", "Light")
	casClick(t, c, light.BoundsInRoot().Center())
	frame(t, c)

	bars := crFind(c, "scrollbar")
	if len(bars) == 0 {
		t.Fatal("溢出的 Light 子列应出现滚动条")
	}
	bb := bars[0].BoundsInRoot()
	count := func(tag string) (track, thumb int) {
		img := c.Snapshot()
		x := int(bb.Max.X) - 4
		for y := int(bb.Min.Y); y < int(bb.Max.Y); y++ {
			r, g, b := pxRGB(img, x, y)
			if near(r, 240, 5) && near(g, 240, 5) && near(b, 240, 5) {
				track++
			}
			if near(r, 140, 10) && near(g, 140, 10) && near(b, 140, 10) {
				thumb++
			}
		}
		t.Logf("%s: track=%d thumb=%d", tag, track, thumb)
		return
	}
	baseTrack, baseThumb := count("初始")
	if baseTrack < 100 || baseThumb < 30 {
		t.Fatalf("初始滚动条不完整：track=%d thumb=%d", baseTrack, baseThumb)
	}

	// 子行 hover（损坏区横跨整行、覆盖滚动条投影区）。
	if n := casFindText(c, "cascader-item", "Number 05"); n != nil {
		casHover(t, c, n.BoundsInRoot().Center())
	} else {
		t.Fatal("Number 05 未找到")
	}
	if _, thumb := count("子行hover"); thumb < baseThumb-2 {
		t.Fatalf("子行 hover 后滚动条滑块被抹掉：%d → %d", baseThumb, thumb)
	}

	// 复选框 hover。
	if ck := crFind(c, "cascader-check"); len(ck) >= 4 {
		casHover(t, c, ck[3].BoundsInRoot().Center())
	} else {
		t.Fatalf("复选框数量不足：%d", len(ck))
	}
	if _, thumb := count("复选框hover"); thumb < baseThumb-2 {
		t.Fatalf("复选框 hover 后滚动条滑块被抹掉：%d → %d", baseThumb, thumb)
	}

	// 滚轮滚动：内容位移 + 滚动条保持。
	before := casFindText(c, "cascader-item", "Number 05").BoundsInRoot().Min.Y
	p := geom.Pt(200, 150)
	c.PushEvent(&input.WheelEvent{Pos: p, Delta: geom.Pt(0, 60), Time: time.Now()})
	frame(t, c)
	frame(t, c)
	after := casFindText(c, "cascader-item", "Number 05").BoundsInRoot().Min.Y
	if after >= before {
		t.Fatalf("滚轮未滚动内容：y %v → %v", before, after)
	}
	if track, thumb := count("滚轮"); track < 100 || thumb < 30 {
		t.Fatalf("滚轮后滚动条被抹掉：track=%d thumb=%d", track, thumb)
	}
}

// TestCascaderMultiSearchBehavior 多选+搜索组合：行内输入、搜索行复选框
//（框点只勾选、行点设活动路径）、autoClearSearchValue。
func TestCascaderMultiSearchBehavior(t *testing.T) {
	cd := NewCascader()
	cd.Multiple = true
	cd.ShowSearch = true
	cd.Options = casScrollOptions()
	c := newCascaderPixelRig(t, cd)
	casClick(t, c, geom.Pt(112, 36))
	if !cd.IsOpen() {
		t.Fatal("组合触发框点击应打开面板")
	}
	cd.search = "number 05"
	cd.refreshPanel()
	frame(t, c)
	frame(t, c)
	checks := crFind(c, "cascader-check")
	if len(checks) != 1 {
		t.Fatalf("搜索结果应带 1 个复选框（Light / Number 05），got %d", len(checks))
	}
	casClick(t, c, checks[0].BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	if len(cd.Values) != 1 || !casTestPathEq(cd.Values[0], []string{"light", "n5"}) {
		t.Fatalf("复选框点击应勾选 Light/Number 05，got %v", cd.Values)
	}
	if cd.search != "" {
		t.Fatalf("勾选后应清搜索，got %q", cd.search)
	}
	if tags := crFind(c, "cascader-tag"); len(tags) != 1 {
		t.Fatalf("组合触发框应渲染 1 个 tag，got %d", len(tags))
	}
	if cols := crFind(c, "cascader-col"); len(cols) != 1 {
		t.Fatalf("复选框点击不换活动路径，应保持 1 列，got %d", len(cols))
	}
	// 行点击：设活动路径 + 清搜索 + toggle。
	cd.search = "number 15"
	cd.refreshPanel()
	frame(t, c)
	frame(t, c)
	row := casFindText(c, "cascader-search-item", "Number 15")
	if row == nil {
		t.Fatal("未找到 Number 15 搜索结果行")
	}
	casClick(t, c, row.BoundsInRoot().Center())
	frame(t, c)
	frame(t, c)
	if len(cd.Values) != 2 {
		t.Fatalf("行点击应新增勾选，got %v", cd.Values)
	}
	if len(cd.expandPath) != 2 || cd.expandPath[0] != 0 || cd.expandPath[1] != 15 {
		t.Fatalf("行点击应设活动路径 [0 15]，got %v", cd.expandPath)
	}
	if cols := crFind(c, "cascader-col"); len(cols) != 2 {
		t.Fatalf("活动路径展开后应为 2 列，got %d", len(cols))
	}
}

// TestCascaderMultiChipClickToggles 折叠 chip 被动锚：点它等同点触发框。
func TestCascaderMultiChipClickToggles(t *testing.T) {
	cd := NewCascader()
	cd.Multiple = true
	cd.MaxTagCount = 1
	cd.Options = casScrollOptions()
	cd.Values = [][]string{{"light", "n0"}, {"light", "n1"}}
	c := newCascaderPixelRig(t, cd)
	chip := casFindText(c, "cascader-tag-more", "+ 1 ...")
	if chip == nil {
		t.Fatal("未找到折叠 chip")
	}
	casClick(t, c, chip.BoundsInRoot().Center())
	if !cd.IsOpen() {
		t.Fatal("点折叠 chip 应打开面板（等同于触发框）")
	}
	chip = casFindText(c, "cascader-tag-more", "+ 1 ...")
	casClick(t, c, chip.BoundsInRoot().Center())
	if cd.IsOpen() {
		t.Fatal("再点折叠 chip 应关闭面板")
	}
}

// TestCascaderMultiCheckboxKeepsActive 列内复选框点击不换活动路径。
func TestCascaderMultiCheckboxKeepsActive(t *testing.T) {
	cd := NewCascader()
	cd.Multiple = true
	cd.Options = casScrollOptions()
	c := newCascaderPixelRig(t, cd)
	casClick(t, c, geom.Pt(112, 36))
	light := casFindText(c, "cascader-item", "Light")
	casClick(t, c, light.BoundsInRoot().Center())
	if len(cd.expandPath) != 1 || cd.expandPath[0] != 0 {
		t.Fatalf("展开 Light 后活动路径应为 [0]，got %v", cd.expandPath)
	}
	checks := crFind(c, "cascader-check")
	if len(checks) < 3 {
		t.Fatalf("应有 >=3 个复选框，got %d", len(checks))
	}
	casClick(t, c, checks[2].BoundsInRoot().Center()) // Number 0
	frame(t, c)
	frame(t, c)
	if len(cd.expandPath) != 1 || cd.expandPath[0] != 0 {
		t.Fatalf("复选框点击不应改变活动路径，got %v", cd.expandPath)
	}
	if len(cd.Values) != 1 || !casTestPathEq(cd.Values[0], []string{"light", "n0"}) {
		t.Fatalf("复选框应勾选 Number 0，got %v", cd.Values)
	}
}

// TestCascaderMultiResponsiveFold antd maxTagCount="responsive"：单行按宽度
// 折叠为 "+ N ..."（官方 rc-overflow 语义），chip 点击开合面板。
func TestCascaderMultiResponsiveFold(t *testing.T) {
	cd := NewCascader()
	cd.Multiple = true
	cd.MaxTagCountResponsive = true
	cd.Options = casScrollOptions()
	cd.Values = [][]string{{"light", "n0"}, {"light", "n1"}, {"light", "n2"}}
	c := newCascaderPixelRig(t, cd)
	tags := crFind(c, "cascader-tag")
	chips := crFind(c, "cascader-tag-more")
	if len(chips) != 1 {
		t.Fatalf("responsive 应渲染 1 个折叠 chip，got %d", len(chips))
	}
	chipText := ""
	chips[0].Walk(func(n *scene.Node) bool {
		if sp := n.Text(); sp != nil {
			chipText += sp.Src
		}
		return true
	})
	t.Logf("responsive: tags=%d chip=%q chipW=%v", len(tags), chipText, chips[0].BoundsInRoot().W())
	if chipText != "+ 2 ..." {
		t.Fatalf("3 值 responsive 应折叠为 1 tag + \"+ 2 ...\"，got tags=%d chip=%q", len(tags), chipText)
	}
	root := crFind(c, "cascader")[0].BoundsInRoot()
	if !approx(root.H(), 32) {
		t.Fatalf("responsive 折叠应保持单行 32 高，got %v", root.H())
	}
	// chip 被动锚：点它等同点触发框（开/合）。
	casClick(t, c, chips[0].BoundsInRoot().Center())
	if !cd.IsOpen() {
		t.Fatal("点折叠 chip 应打开面板")
	}
	chips = crFind(c, "cascader-tag-more")
	casClick(t, c, chips[0].BoundsInRoot().Center())
	if cd.IsOpen() {
		t.Fatal("再点折叠 chip 应关闭面板")
	}
}
