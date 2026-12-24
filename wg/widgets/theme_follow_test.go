package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// 主题跟随（P1 验收）：已开浮层在 SetTheme 广播后立即换色。
//
// 两条机制分别覆盖：
//   - 宿主重建（Build 活读主题）→ 内容节点整体替换；
//   - 组件就地刷新（OnTheme = refreshPanel 类路径）→ 内容节点不变。

// liveThemeCtx 构造与容器同款接线：Theme 字段是打开时快照，ThemeLive 活读。
func liveThemeCtx(cur func() *theme.Data, h *overlay.Host) *ui.BuildContext {
	return &ui.BuildContext{
		Theme:     cur(),
		Overlay:   h,
		ThemeLive: cur,
	}
}

func hasTextColor(n *scene.Node, c geom.Color) bool {
	if n.Text() != nil && n.Text().Color == c {
		return true
	}
	for _, ch := range n.Children() {
		if hasTextColor(ch, c) {
			return true
		}
	}
	return false
}

// TestOverlayFollowRebuild：Build 产出全新内容（popover 路径）。
func TestOverlayFollowRebuild(t *testing.T) {
	h := overlay.New(overlay.Options{})
	light, dark := theme.Light(), theme.Dark()
	cur := light
	h.SetTheme(light)
	ctx := liveThemeCtx(func() *theme.Data { return cur }, h)

	p := &Popover{Title: "主题标题", Content: Label{Text: "内容"}}
	p.show(ctx, scene.Empty())
	if h.Count() != 1 {
		t.Fatalf("popover 未打开: count=%d", h.Count())
	}
	oldContent := h.Entries()[0].Content()
	if !hasTextColor(oldContent, light.Color.Text) {
		t.Fatalf("浅色面板缺少正文色文本（Text=%v）", light.Color.Text)
	}

	cur = dark
	if n := h.SetTheme(dark); n != 1 {
		t.Fatalf("SetTheme 重建条目数 = %d，期望 1", n)
	}
	newContent := h.Entries()[0].Content()
	if newContent == oldContent {
		t.Fatal("主题变更应替换浮层内容节点")
	}
	if hasTextColor(newContent, light.Color.Text) {
		t.Fatal("重建后的浮层仍含浅色正文（未跟随主题）")
	}
	if !hasTextColor(newContent, dark.Color.Text) {
		t.Fatalf("重建后的浮层缺少暗色正文（Text=%v）", dark.Color.Text)
	}
	if h.StatsRebuilt() != 1 {
		t.Fatalf("StatsRebuilt = %d，期望 1", h.StatsRebuilt())
	}

	// 同一主题指针重复广播不重建；新开条目已盖章，也不重建。
	if n := h.SetTheme(dark); n != 0 {
		t.Fatalf("同主题重复广播重建 %d 条，期望 0", n)
	}
	p2 := &Popover{Title: "再开", Content: Label{Text: "x"}}
	p2.show(ctx, scene.Empty())
	if n := h.SetTheme(dark); n != 0 {
		t.Fatalf("新开条目不应被同主题广播重建（%d 条）", n)
	}
	// 切回浅色：两条都应更新。
	if n := h.SetTheme(light); n != 2 {
		t.Fatalf("切回浅色重建 %d 条，期望 2", n)
	}
}

// TestOverlayFollowInPlace：OnTheme 就地刷新（refreshPanel 类路径）。
func TestOverlayFollowInPlace(t *testing.T) {
	h := overlay.New(overlay.Options{})
	light, dark := theme.Light(), theme.Dark()
	cur := light
	h.SetTheme(light)
	ctx := liveThemeCtx(func() *theme.Data { return cur }, h)

	content := scene.Flex(scene.Vertical, 0)
	content.Add(scene.Text(scene.TextSpec{Src: "面板文本", Color: ctx.ThemeOr().Color.Text}))
	refresh := 0
	h.Show(overlay.Entry{
		Band:    theme.BandPopup,
		Tag:     "in-place",
		Build:   func() *scene.Node { return content },
		OnTheme: func() { refresh++ },
	})
	cur = dark
	if n := h.SetTheme(dark); n != 1 {
		t.Fatalf("SetTheme 条目数 = %d，期望 1", n)
	}
	if refresh != 1 {
		t.Fatalf("OnTheme 调用 = %d，期望 1", refresh)
	}
	if h.Entries()[0].Content() != content {
		t.Fatal("OnTheme 就地刷新不应替换内容节点")
	}
}

// themeFollowPage 捕获容器槽位上下文（浮层内容由 Slot 托管）。
type themeFollowPage struct {
	ui.Base
	child ui.Widget
	ctx   *ui.BuildContext
}

func (p *themeFollowPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.ctx = ctx
	return ctx.Build(p.child)
}

// TestDatePickerPanelFollowsTheme：日期面板开着切主题立即换色（浮层 Slot 路径）。
func TestDatePickerPanelFollowsTheme(t *testing.T) {
	light, dark := theme.Light(), theme.Dark()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(600, 500)
	c.SetTheme(light)
	d := NewDatePicker()
	page := &themeFollowPage{child: d}
	c.MountWidget(page)
	frame(t, c)
	frame(t, c)
	if page.ctx == nil {
		t.Fatal("未捕获构建上下文")
	}
	ctx := page.ctx
	d.openPanel(ctx, scene.Empty(), ctx.ThemeOr(), 0)
	h := ctx.Overlay
	if h == nil || h.Count() != 1 {
		t.Fatalf("日期面板未打开: %v", h)
	}
	content := h.Entries()[0].Content()
	if !hasTextColor(content, light.Color.Text) {
		t.Fatal("浅色日期面板缺少正文色文本")
	}

	c.SetTheme(dark)
	frame(t, c)
	if h.Count() != 1 {
		t.Fatalf("SetTheme 后条目数 = %d，期望 1", h.Count())
	}
	if h.Entries()[0].Content() != content {
		t.Fatal("日期面板应槽位局部刷新（内容槽位节点不变）")
	}
	if hasTextColor(content, light.Color.Text) {
		t.Fatal("日期面板仍含浅色正文（未跟随主题）")
	}
	if !hasTextColor(content, dark.Color.Text) {
		t.Fatalf("日期面板缺少暗色正文（Text=%v）", dark.Color.Text)
	}
}
