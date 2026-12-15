package launcher

// 运行时 DPI 缩放工具条：app 型窗口（launcher.MainApp 系列）统一挂载在
// 内容上方。缩放本身是引擎级能力（wg.Container.SetZoom，浏览器 zoom
// 语义），工具条只是演示/测试入口——任何窗口都可以用同一 API。
//
// 形态（用户拍板）：100/125/150/175/200 按钮组 + 连续滑块（100–200%，
// 1% 步进）+ 当前百分比。拖动中每个 OnChange 只置 Container 状态，布局/
// 重建/整屏重绘由下一帧合并执行（见 Container.SetZoom）。
//
// 标签约定：zoom-btn / zoom-slider 为专属命中标签——不进审计启发式的
// 通用枚举（避免被当作普通 button/slider 逐个点击/拖动），由 spec 显式驱动；
// zoom-percent 是百分比文本锚。

import (
	"fmt"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// appThemeSeed 与文档页默认预设主色一致（antd blue #1677FF，内置主题
// seed）；浅/深切换只改明暗、保留同一 seed（themeHeader 同语义）。
var appThemeSeed = geom.RGBA(0x16, 0x77, 0xFF)

// zoomPresets 是预设档位（与 Windows 常见 DPI 档一致）。
var zoomPresets = []int{100, 125, 150, 175, 200}

// zoomBarApp 把 app 内容包成"工具条 + 内容"的纵向布局。
type zoomBarApp struct {
	ui.Base
	c      *wg.Container
	child  ui.Widget
	slider *widgets.Slider // 有状态：跨重建持有（拖动中实例不能换）
}

// wrapAppWithZoom 给 app 型窗口内容套上缩放工具条。
func wrapAppWithZoom(c *wg.Container, child ui.Widget) ui.Widget {
	return &zoomBarApp{c: c, child: child}
}

// apply 应用缩放档位（100–200%）。
func (z *zoomBarApp) apply(pct int) {
	if pct < 100 {
		pct = 100
	}
	if pct > 200 {
		pct = 200
	}
	z.c.SetZoom(float32(pct) / 100)
	z.MarkDirty() // 百分比/按钮高亮随帧刷新（SetZoom 已置根脏，这里确保本组件重 Build）
}

// zoomBarHeight 是工具条高度（DIP）：上下 padding 6×2 + small 按钮 24。
// 子内容拿到的 ViewportSize 高度要减掉它——app 型页面按
// ctx.ViewportSize() 做"整窗"尺寸推算（如 app 的 vp.H-64），包装层若
// 不折减，内容会给工具条让出的部分按满窗计算而溢出客户区底部
// （滚动极限错位：pane 底越过窗口 30px，app 审计 page[2] 实测）。
const zoomBarHeight = 36

// Build 实现 ui.Widget。
//
// 注意：Build 在容器锁内执行（MountWidget/重建），读缩放必须用无锁的
// ZoomLive——调加锁的 Zoom() 会自死锁（实测）。
func (z *zoomBarApp) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	cur := int(z.c.ZoomLive()*100 + 0.5)
	if cur < 100 {
		cur = 100
	}
	if cur > 200 {
		cur = 200
	}

	col := scene.Flex(scene.Vertical, 0)
	// 场景根 Stack 对非定位子按 Loose 测量：包装根列必须自己 fillWidth，
	// 否则宽度按内容自然宽（工具栏 ~788）收缩，body/内容区跟着半宽
	//（fillWidth+权重子在未钉宽时也不拉伸）。
	col.SetFillWidth(true)

	bar := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
	bar.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	bar.SetPadding(geom.InLTRB(16, 6, 16, 6))
	bar.SetFillWidth(true)
	bar.Add((&widgets.Label{Text: "DPI 缩放", Size: th.Font.SizeBase, Color: th.Color.TextMuted}).Build(ctx))
	for _, p := range zoomPresets {
		pct := p
		btn := &widgets.Button{
			Text: fmt.Sprintf("%d%%", pct), Size: ui.SizeSmall, HitLabel: "zoom-btn",
			OnClick: func() { z.apply(pct) },
		}
		if pct == cur {
			btn.Type = widgets.TypePrimary
		}
		bar.Add(btn.Build(ctx))
	}
	if z.slider == nil {
		z.slider = widgets.NewSlider(100, 200, float32(cur))
		z.slider.Width = 220
		z.slider.Step = 1
		z.slider.HitLabel = "zoom-slider"
		z.slider.OnChange = func(v float32) { z.apply(int(v + 0.5)) }
	} else {
		z.slider.Value = float32(cur)
	}
	bar.Add(z.slider.Build(ctx))
	pctNode := (&widgets.Label{Text: fmt.Sprintf("%d%%", cur), Color: th.Color.TextMuted}).Build(ctx)
	pctNode.SetHit(scene.HitSpec{Label: "zoom-percent"})
	bar.Add(pctNode)

	// 主题切换（与文档页 themeHeader 同款）：浅色/深色 Segmented，
	// 点击即 Container.SetTheme 整窗换肤（浮层广播/窗口底跟随由引擎处理）。
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlex(1, scene.FlexTight)
	sp.SetHeight(1)
	bar.Add(sp)
	seg := widgets.NewSegmented("浅色", "深色")
	seg.HitLabel = "theme-mode" // 专属标签：不参与审计通用枚举
	// 选中态按背景亮度判定（FromSeed 派生的暗色主题 Name 仍是 "seed"，
	// 不能用 Name=="dark" 判断）。
	if th.Color.Background.R < 128 {
		seg.Selected = 1
	}
	seg.OnChange = func(i int) {
		z.c.SetTheme(theme.FromSeed(appThemeSeed, i == 1))
		z.MarkDirty()
	}
	bar.Add(seg.Build(ctx))
	col.Add(bar)

	// 内容直接作为列的权重子项：flex=1 给**紧主高**、fillWidth 给紧宽
	//（Box/Flex 包装中间层都会按 Loose 测量子内容 → app 根收缩到自然宽
	// 787，内部 vp 推算的 pane 全错位——命中/滚动都坏）。子内容拿缩减
	// 后的可用视口（工具条占掉高度）：见 zoomBarHeight 注释。
	sub := *ctx
	if sub.Viewport.H > zoomBarHeight {
		sub.Viewport.H -= zoomBarHeight
	} else if sub.Viewport.H > 0 {
		sub.Viewport.H = 0
	}
	if n := z.child.Build(&sub); n != nil {
		n.SetFillWidth(true)
		n.SetFlex(1, scene.FlexTight)
		col.Add(n)
	}
	return col
}
