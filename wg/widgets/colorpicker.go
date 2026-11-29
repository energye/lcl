package widgets

// ── ColorPicker 颜色选择（M12 高级录入）──────────────────────────
//
// antd：<ColorPicker value onChange presets> 默认触发器：
// 圆角色块 + HEX 文本；面板：SV 饱和度/亮度渐变面板 + 色相条 +
// 预设色板 + HEX 显示。
// 渐变直接用 render.NewLinearGradient（BoxSpec.Fill 持 Shader——
// scene.Solid 即 render.Fill，同族）；点击取色经事件节点坐标换算
// （x→s、y→1-v；hue 条 x→h·360）。down 即执行（浮层结论复用）。
//
// 未实现（如实标注）：RGB/HSB 输入切换、format 定制、disabledAlpha、
// 自定义触发器/panelRender、拖拽连续取色（仅点击单点取色）、child 触发器。
// Alpha 通道已交付（第一百三十三轮，antd showAlpha）：alpha 条（棋盘
// 底+白→纯色横渐变，点击取透明度）+ Value 形态 #RRGGBBAA（alpha=1 时
// 6 位兼容）+ 触发框色块半透明合成（白底格上叠色）。

import (
	"fmt"
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ColorPicker 是颜色选择器（HSV 状态机）。
type ColorPicker struct {
	controlBase
	Value    string // 当前 hex（#RRGGBB；alpha<1 时 #RRGGBBAA）
	Defaults string // 无值时初始色（antd defaultValue）
	Presets  []string
	OnChange func(hex string)
	Width    float32 // 触发框宽（默认 0=仅色块形态 42）
	// ShowAlpha 透明度通道（antd showAlpha）：面板加 alpha 条，Value
	// 输出 #RRGGBBAA（alpha=1 时 6 位）。
	ShowAlpha bool

	handle    overlay.Handle
	fb        feedbackHost
	childNode *scene.Node
	panelOpen bool
	// panelNode 面板根（浮层子树不随根重建——Entry.Build 只在 Show 时调一次；
	// 取色/换色相后经 refreshPanel 原地换内容刷新 SV/色相/滑块指示）。
	panelNode *scene.Node
	showCtx   *ui.BuildContext

	h, s, v   float32 // HSV：h 0-360、s/v 0-1
	alpha     float32 // 0-1（默认 1）
	curTh     *theme.Data
}

// NewColorPicker 创建颜色选择器（默认 #1677FF，alpha 不透明）。
func NewColorPicker() *ColorPicker {
	return &ColorPicker{Value: "#1677FF", alpha: 1}
}

// hsvToHexA HSV(0-360,0-1,0-1,alpha) → hex；alpha=1 输出 #RRGGBB，
// alpha<1 输出 #RRGGBBAA（antd showAlpha 的 rgba 等价形态）。
func hsvToHexA(h, s, v, a float32) string {
	base := hsvToHex(h, s, v)
	if a >= 1 {
		return base
	}
	av := uint8(a*255 + 0.5)
	return base + fmt.Sprintf("%02X", av)
}

// hsvToHex HSV(0-360,0-1,0-1) → #RRGGBB。
func hsvToHex(h, s, v float32) string {
	c := v * s
	x := c * (1 - float32(math.Abs(float64(math.Mod(float64(h/60), 2)-1))))
	m := v - c
	var r, g, b float32
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return fmt.Sprintf("#%02X%02X%02X",
		uint8((r+m)*255+0.5), uint8((g+m)*255+0.5), uint8((b+m)*255+0.5))
}

// hueColor hue(0-360) 的纯色（s=v=1）。
func hueColor(h float32) geom.Color {
	hex := hsvToHex(h, 1, 1)
	r, g, b := parseHex(hex)
	return geom.RGBA(r, g, b)
}

// parseHex #RRGGBB（8 位 #RRGGBBAA 时取前 6 位）→ (r,g,b)；失败返回黑。
func parseHex(hex string) (uint8, uint8, uint8) {
	if (len(hex) != 7 && len(hex) != 9) || hex[0] != '#' {
		return 0, 0, 0
	}
	v := uint32(0)
	for i := 1; i < 7; i++ {
		c := hex[i]
		var d uint32
		switch {
		case c >= '0' && c <= '9':
			d = uint32(c - '0')
		case c >= 'A' && c <= 'F':
			d = uint32(c-'A') + 10
		case c >= 'a' && c <= 'f':
			d = uint32(c-'a') + 10
		default:
			return 0, 0, 0
		}
		v = v<<4 | d
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v)
}

// parseHexAlpha #RRGGBBAA 末两位 → alpha 0-1（6 位/失败返回 1）。
func parseHexAlpha(hex string) float32 {
	if len(hex) != 9 || hex[0] != '#' {
		return 1
	}
	v := uint32(0)
	for i := 7; i < 9; i++ {
		c := hex[i]
		var d uint32
		switch {
		case c >= '0' && c <= '9':
			d = uint32(c - '0')
		case c >= 'A' && c <= 'F':
			d = uint32(c-'A') + 10
		case c >= 'a' && c <= 'f':
			d = uint32(c-'a') + 10
		default:
			return 1
		}
		v = v<<4 | d
	}
	return float32(v) / 255
}

// Build 实现 ui.Widget：触发框（圆角色块+HEX 文本）。
func (c *ColorPicker) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	th := ctx.ThemeOr()
	c.curTh = th
	w := c.Width
	if w <= 0 {
		w = 42
	}

	// 无值时用 Defaults 初始化 HSV。
	if c.Value == "" && c.Defaults != "" {
		c.Value = c.Defaults
	}
	if c.Value == "" {
		c.Value = "#1677FF"
	}
	// alpha 未设（零值结构体）时按不透明——否则默认走半透明棋盘分支，
	// 色块显示成"带白边/发虚"的样子（实测色块左上白边、不像一个色块）。
	if c.alpha == 0 {
		c.alpha = 1
	}
	hr, hg, hb := parseHex(c.Value)
	blockColor := geom.RGBAa(hr, hg, hb, uint8(c.alpha*255+0.5))

	// 触发框：antd ColorPicker 是**输入框形态**（边框盒内：小色块 + HEX 文本）。
	// 此前色块与文本各自裸露、色块带独立描边看起来像"左上白边、不像一个
	// 控件"。改为统一边框盒包住 色块+文本（整盒可点开面板）。
	hex := c.Value
	hl := text.LayoutText(hex, text.DefaultFont(th.Font.SizeBase), text.Options{})
	const swatch = float32(20)
	const padX = float32(8)
	const boxH = float32(32)
	contentW := padX + swatch + th.Space.XS + hl.Size.W + padX
	if contentW < w {
		contentW = w
	}
	row := scene.Flex(scene.Horizontal, th.Space.XS).SetCrossAlign(scene.CrossCenter)
	row.SetSize2(contentW, boxH)
	row.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.SM,
	})
	// 只用左右内边距 + 交叉轴居中（CrossCenter 负责垂直居中）；此前上下
	// 也给了 (boxH-swatch)/2 的 padding，与 CrossCenter 叠加把色块挤偏。
	row.SetPadding(geom.InLTRB(padX, 0, padX, 0))
	// 色块：圆角实色方块（alpha<1 时棋盘底上叠色）。不加自身描边——antd
	// 输入框内色块无描边；此前 1px 边框在圆角处 AA 发白，视觉上像"左上白边"。
	var block *scene.Node
	if c.alpha < 1 {
		bgc := scene.Box(scene.BoxSpec{
			Fill: render.FillWith(render.NewLinearGradient(
				geom.Pt(0, 0), geom.Pt(swatch, swatch),
				render.Stop{Offset: 0, Color: geom.RGBA(204, 204, 204)},
				render.Stop{Offset: 1, Color: geom.RGBA(255, 255, 255)},
			)),
			Radius: th.Radius.SM,
		}).SetSize2(swatch, swatch)
		ov := scene.Box(scene.BoxSpec{Fill: scene.Solid(blockColor), Radius: th.Radius.SM}).SetSize2(swatch, swatch)
		bgc.Add(ov)
		block = bgc
	} else {
		block = scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(blockColor),
			Radius: th.Radius.SM,
		}).SetSize2(swatch, swatch)
	}
	block.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-swatch", Cursor: scene.CursorPointer})
	row.Add(block)
	hexText := scene.Text(scene.TextSpec{Src: hex, Layout: hl, Color: th.Color.Text})
	hexText.SetHit(scene.HitSpec{Label: "color-hex"})
	row.Add(hexText)

	row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-picker", Cursor: scene.CursorPointer})
	// 触发框整体（含色块）点击开关面板。色块是 HitOpaque 子节点会吞掉点击、
	// 不让事件冒泡到 row 的手势——所以色块必须**自己**挂同一个开关手势，
	// 否则"点色块没反应，必须点颜色值才弹面板"（实测）。
	if ctx.Input != nil {
		anchor := row
		toggle := func() {
			if c.panelOpen {
				c.closePanel(ctx)
				return
			}
			c.openPanel(ctx, anchor, th)
		}
		g := &ui.GestureDetector{OnTap: func(geom.Point) { toggle() }}
		ctx.Input.Set(row, g.Handler())
		g2 := &ui.GestureDetector{OnTap: func(geom.Point) { toggle() }}
		ctx.Input.Set(block, g2.Handler())
	}
	c.childNode = row
	return row
}

// Show 程序化打开面板（测试/自动化用）。
func (c *ColorPicker) Show(ctx *ui.BuildContext) {
	if c.childNode != nil {
		c.openPanel(ctx, c.childNode, ctx.ThemeOr())
	}
}

// IsOpen 返回面板是否打开。
func (c *ColorPicker) IsOpen() bool { return c.panelOpen }

// Close 关闭面板。
func (c *ColorPicker) Close() {
	if c.fb.host != nil {
		c.closePanel(nil)
	}
}

// openPanel 打开取色面板。
func (c *ColorPicker) openPanel(ctx *ui.BuildContext, anchor *scene.Node, th *theme.Data) {
	if c.handle != 0 {
		return
	}
	c.curTh = th
	c.panelOpen = true
	if c.h == 0 && c.s == 0 && c.v == 0 {
		r, g, b := parseHex(c.Value)
		c.setFromRGB(r, g, b)
	}
	c.alpha = parseHexAlpha(c.Value) // 每次开面板从 Value 同步 alpha
	panel := scene.Flex(scene.Vertical, th.Space.SM)
	panel.SetBox(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.Base,
	})
	panel.SetPadding(geom.InLTRB(th.Space.SM, th.Space.SM, th.Space.SM, th.Space.SM))
	panel.SetWidth(236)
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-panel"})
	c.panelNode = panel
	c.showCtx = ctx
	c.fillPanel(ctx, th, panel)

	c.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Size:      geom.Size{W: 236, H: 0}, // 高自适应
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissEsc,
		Tag:       "colorpicker",
		OnClose: func() {
			c.handle = 0
			c.panelOpen = false
		},
		Build: func() *scene.Node { return panel },
	})
}

// refreshPanel 原地重建面板内容（取色/换色相后刷新 SV/色相/滑块指示）。
// 浮层子树不随根重建——Entry.Build 只在 Show 时调一次；不重开 Entry，
// 改内容后 Relayout 重算高度（DatePicker/TreeSelect 手法）。
func (c *ColorPicker) refreshPanel() {
	ctx := c.showCtx
	if ctx == nil || ctx.Overlay == nil || c.panelNode == nil {
		return
	}
	th := ctx.ThemeOr()
	c.panelNode.RemoveAll()
	c.fillPanel(ctx, th, c.panelNode)
	c.panelNode.MarkNeedsLayout()
	ctx.Overlay.Relayout()
}

// fillPanel 把 SV 面板/色相条/alpha 条/预设色板填进面板容器。
func (c *ColorPicker) fillPanel(ctx *ui.BuildContext, th *theme.Data, panel *scene.Node) {
	hueBg := hueColor(c.h)
	sv := scene.Stack()
	sv.SetSize2(220, 160)
	sv.SetBox(scene.BoxSpec{Fill: scene.Solid(hueBg)})
	sv.Add(scene.Box(scene.BoxSpec{
		Fill: render.FillWith(render.NewLinearGradient(
			geom.Pt(0, 0), geom.Pt(220, 0),
			render.Stop{Offset: 0, Color: geom.RGBAa(255, 255, 255, 255)},
			render.Stop{Offset: 1, Color: geom.RGBAa(255, 255, 255, 0)},
		)),
	}).SetSize2(220, 160))
	sv.Add(scene.Box(scene.BoxSpec{
		Fill: render.FillWith(render.NewLinearGradient(
			geom.Pt(0, 0), geom.Pt(0, 160),
			render.Stop{Offset: 0, Color: geom.RGBAa(0, 0, 0, 0)},
			render.Stop{Offset: 1, Color: geom.RGBAa(0, 0, 0, 255)},
		)),
	}).SetSize2(220, 160))
	sv.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-sv", Cursor: scene.CursorPointer})
	// 取色指示点（antd 光标环）：随 s/v 移动，给用户"色彩条有效"的即时反馈。
	tx := clamp01(c.s) * 220
	ty := (1 - clamp01(c.v)) * 160
	thumb := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.RGBA(255, 255, 255)),
		Border: scene.Stroke(geom.RGBA(0, 0, 0), 2),
		Radius: 6,
	}).SetSize2(12, 12)
	thumb.SetPositionKeepSize(true)
	thumb.SetStackPosition(geom.Pt(tx-6, ty-6))
	sv.Add(thumb)
	if ctx.Input != nil {
		ctx.Input.Set(sv, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			// down 即执行；Pos 已是节点空间：x→s、y→1-v。
			s := clamp01(ev.Pos.X / 220)
			v := clamp01(1 - ev.Pos.Y/160)
			c.s, c.v = s, v
			c.commit(ctx)
			return true
		}})
	}
	panel.Add(sv)

	// 色相条：红→黄→绿→青→蓝→紫→红 渐变。
	hue := scene.Box(scene.BoxSpec{
		Fill: render.FillWith(render.NewLinearGradient(
			geom.Pt(0, 0), geom.Pt(220, 0),
			render.Stop{Offset: 0, Color: geom.RGBA(255, 0, 0)},
			render.Stop{Offset: 1.0 / 6, Color: geom.RGBA(255, 255, 0)},
			render.Stop{Offset: 2.0 / 6, Color: geom.RGBA(0, 255, 0)},
			render.Stop{Offset: 3.0 / 6, Color: geom.RGBA(0, 255, 255)},
			render.Stop{Offset: 4.0 / 6, Color: geom.RGBA(0, 0, 255)},
			render.Stop{Offset: 5.0 / 6, Color: geom.RGBA(255, 0, 255)},
			render.Stop{Offset: 1, Color: geom.RGBA(255, 0, 0)},
		)),
		Radius: th.Radius.SM,
	}).SetSize2(220, 14)
	hue.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-hue", Cursor: scene.CursorPointer})
	// 色相滑块指示（白色圆角竖条，随 hue 移动）。
	hx := clamp01(c.h/360) * 220
	hth := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.RGBA(255, 255, 255)),
		Border: scene.Stroke(geom.RGBA(0, 0, 0), 1),
		Radius: 2,
	}).SetSize2(4, 16)
	hth.SetPositionKeepSize(true)
	hth.SetStackPosition(geom.Pt(hx-2, -1))
	hue.Add(hth)
	if ctx.Input != nil {
		ctx.Input.Set(hue, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			c.h = clamp01(ev.Pos.X/220) * 360
			c.commit(ctx)
			return true
		}})
	}
	panel.Add(hue)

	// alpha 条（antd showAlpha）：棋盘底 + 当前色透明→不透明横渐变，
	// 点击 x→alpha。位于色相条下方。
	if c.ShowAlpha {
		// 棋盘底（简化双渐变近似——antd 实际为方格 pattern）。
		abg := scene.Stack()
		abg.SetSize2(220, 14)
		abg.Add(scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 255, 255))}).SetSize2(220, 14))
		abg.Add(scene.Box(scene.BoxSpec{Fill: render.FillWith(render.NewLinearGradient(
			geom.Pt(0, 0), geom.Pt(220, 14),
			render.Stop{Offset: 0, Color: geom.RGBA(180, 180, 180)},
			render.Stop{Offset: 1, Color: geom.RGBA(255, 255, 255)},
		))}).SetSize2(220, 14))
		r2, g2, b2 := parseHex(hsvToHex(c.h, c.s, c.v))
		abg.Add(scene.Box(scene.BoxSpec{Fill: render.FillWith(render.NewLinearGradient(
			geom.Pt(0, 0), geom.Pt(220, 0),
			render.Stop{Offset: 0, Color: geom.RGBAa(r2, g2, b2, 0)},
			render.Stop{Offset: 1, Color: geom.RGBAa(r2, g2, b2, 255)},
		))}).SetSize2(220, 14))
		abg.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-alpha", Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			ctx.Input.Set(abg, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				c.alpha = clamp01(ev.Pos.X / 220)
				c.commit(ctx)
				return true
			}})
		}
		panel.Add(abg)
	}

	// 预设色板（网格）。
	if len(c.Presets) > 0 {
		grid := scene.Flex(scene.Vertical, 4)
		const perRow = 10
		for i := 0; i < len(c.Presets); i += perRow {
			grow := scene.Flex(scene.Horizontal, 4)
			for j := i; j < i+perRow && j < len(c.Presets); j++ {
				hexP := c.Presets[j]
				pr, pg, pb := parseHex(hexP)
				swatch := scene.Box(scene.BoxSpec{
					Fill:   scene.Solid(geom.RGBA(pr, pg, pb)),
					Radius: th.Radius.SM,
				}).SetSize2(20, 20)
				swatch.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "color-preset", Cursor: scene.CursorPointer})
				if ctx.Input != nil {
					ctx.Input.Set(swatch, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						r2, g2, b2 := parseHex(hexP)
						c.setFromRGB(r2, g2, b2)
						c.commit(ctx)
						return true
					}})
				}
				grow.Add(swatch)
			}
			grid.Add(grow)
		}
		panel.Add(grid)
	}
}

// setFromRGB RGB → HSV。
func (c *ColorPicker) setFromRGB(r, g, b uint8) {
	rf, gf, bf := float32(r)/255, float32(g)/255, float32(b)/255
	max, min := rf, rf
	if gf > max {
		max = gf
	}
	if bf > max {
		max = bf
	}
	if gf < min {
		min = gf
	}
	if bf < min {
		min = bf
	}
	if max == min {
		c.h, c.s, c.v = 0, 0, max
		return
	}
	d := max - min
	c.s = d / max
	c.v = max
	var h float32
	switch max {
	case rf:
		h = 60 * float32(math.Mod(float64((gf-bf)/d), 6))
	case gf:
		h = 60 * ((bf-rf)/d + 2)
	default:
		h = 60 * ((rf-gf)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	c.h = h
}

// commit HSV → hex：更新 Value、回调。**不关面板**（antd 连续调色
// 语义——SV/色相/预设点击后面板保持，外点/Esc/再点触发框关闭）。
// ShowAlpha 时输出 #RRGGBBAA（alpha=1 时 6 位——hsvToHexA）。
func (c *ColorPicker) commit(ctx *ui.BuildContext) {
	if c.ShowAlpha {
		c.Value = hsvToHexA(c.h, c.s, c.v, c.alpha)
	} else {
		c.Value = hsvToHex(c.h, c.s, c.v)
	}
	c.MarkDirty() // 触发框色块/HEX 随根重建刷新
	c.refreshPanel() // 面板 SV/色相/滑块指示原地刷新（浮层不随根重建）
	if c.OnChange != nil {
		c.OnChange(c.Value)
	}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// closePanel 关闭面板。
func (c *ColorPicker) closePanel(ctx *ui.BuildContext) {
	if c.handle != 0 && c.fb.host != nil {
		c.fb.host.Close(c.handle)
	}
	c.handle = 0
	c.panelOpen = false
}
