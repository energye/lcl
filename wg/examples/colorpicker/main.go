package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 实例必须包级持有（教训⑨）。
var (
	cpBase       = widgets.NewColorPicker()
	cpEcho       = widgets.NewButton("当前：#1677FF")
	cpSm         = widgets.NewColorPicker()
	cpMd         = widgets.NewColorPicker()
	cpLg         = widgets.NewColorPicker()
	cpSmText     = widgets.NewColorPicker()
	cpMdText     = widgets.NewColorPicker()
	cpLgText     = widgets.NewColorPicker()
	cpDisabled   = widgets.NewColorPicker()
	cpClear      = widgets.NewColorPicker()
	cpFmtHex     = widgets.NewColorPicker()
	cpFmtHsb     = widgets.NewColorPicker()
	cpFmtRgb     = widgets.NewColorPicker()
	cpFmtEchoHex = widgets.NewButton("HEX：#1677FF")
	cpFmtEchoHsb = widgets.NewButton("HSB：#1677FF")
	cpFmtEchoRgb = widgets.NewButton("RGB：#1677FF")
	cpPresets    = widgets.NewColorPicker()
	cpText       = widgets.NewColorPicker()
	cpTextClear  = widgets.NewColorPicker()
)

func init() {
	cpBase.OnChange = func(hex string) {
		cpEcho.Text = "当前：" + hex
		cpEcho.MarkDirty()
	}
	cpSm.Size = widgets.ColorPickerSizeSmall
	cpMd.Size = widgets.ColorPickerSizeMiddle
	cpLg.Size = widgets.ColorPickerSizeLarge
	cpSmText.Size = widgets.ColorPickerSizeSmall
	cpSmText.ShowText = true
	cpMdText.Size = widgets.ColorPickerSizeMiddle
	cpMdText.ShowText = true
	cpLgText.Size = widgets.ColorPickerSizeLarge
	cpLgText.ShowText = true

	cpDisabled.ShowText = true
	cpDisabled.Disabled = true

	cpClear.AllowClear = true

	cpFmtHex.Format = "hex"
	cpFmtHsb.Format = "hsb"
	cpFmtHsb.Value = "#1677FF"
	cpFmtRgb.Format = "rgb"
	cpFmtRgb.ShowText = true
	cpFmtHex.ShowText = true
	cpFmtHsb.ShowText = true
	cpFmtHex.OnChange = func(hex string) {
		cpFmtEchoHex.Text = "HEX：" + hex
		cpFmtEchoHex.MarkDirty()
	}
	cpFmtHsb.OnChange = func(hex string) {
		cpFmtEchoHsb.Text = "HSB：" + hex
		cpFmtEchoHsb.MarkDirty()
	}
	cpFmtRgb.OnChange = func(hex string) {
		cpFmtEchoRgb.Text = "RGB：" + hex
		cpFmtEchoRgb.MarkDirty()
	}

	fold := false
	cpPresets.Presets = []widgets.ColorPreset{
		{Label: "常用", Colors: []string{
			"#F5222D", "#FA541C", "#FA8C16", "#FAAD14", "#FADB14",
			"#A0D911", "#52C41A", "#13C2C2", "#1677FF", "#2F54EB",
			"#722ED1", "#EB2F96", "#8C8C8C", "#595959", "#262626",
			"#FFFFFF", "#D9D9D9", "#434343", "#000000",
		}},
		{Label: "推荐", DefaultOpen: &fold, Colors: []string{
			"#E6F4FF", "#BAE0FF", "#91CAFF", "#69B1FF", "#4096FF", "#1677FF",
		}},
	}

	cpText.ShowText = true
	cpTextClear.ShowText = true
	cpTextClear.AllowClear = true
}

func hrow(gap float32, kids ...*scene.Node) *scene.Node {
	n := scene.Flex(scene.Horizontal, gap)
	n.SetCrossAlign(scene.CrossCenter)
	n.Add(kids...)
	return n
}

func vcol(gap float32, kids ...*scene.Node) *scene.Node {
	n := scene.Flex(scene.Vertical, gap)
	n.Add(kids...)
	return n
}

// scopeLabels 给子树命中标签加卡前缀（多卡同组件定位隔离；浮层不在子树内）。
func scopeLabels(n *scene.Node, prefix string) *scene.Node {
	var walk func(*scene.Node)
	walk = func(x *scene.Node) {
		if l := x.HitSpec().Label; l != "" {
			x.SetHitLabel(prefix + l)
		}
		for _, ch := range x.Children() {
			walk(ch)
		}
	}
	walk(n)
	return n
}

func main() {
	launcher.Main(doc.Meta{
		ID: "colorpicker", Title: "ColorPicker 颜色选择", Group: doc.GroupControl,
		What: []string{
			"触发器：默认仅色块（32 盒/24 棋盘色块），showText 显示 hex/rgb/hsb 文本；hover #4096FF、开态主色 2px 环、size/disabled/allowClear",
			"面板（258 宽）：SV 234×160 + handler 16、色相/alpha 条 8 高 + 预览 28、输入区 format 下拉 + hex/RGB/HSB/alpha 步进、presets 分组折叠 + 选中勾",
			"点击与拖拽连续取色（面板保持）；cleared 语义（清除块红斜线 + 透明文本）；format 切换联动触发文本与输入区",
		},
		Demos: []doc.Demo{
			{Title: "基础使用", Note: "默认仅色块；点击开面板，在 SV 面板/色相条/透明度条上点击或拖拽取色；OnChange 回显", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node {
					return scopeLabels(vcol(8, cpBase.Build(ctx), cpEcho.Build(ctx)), "base-")
				})
			}},
			{Title: "触发器尺寸大小", Note: "small/middle/large 三档色块（16/24/32）与盒子（24/32/40）；右列为 showText 文本档", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node {
					return hrow(24,
						vcol(8,
							scopeLabels(cpSm.Build(ctx), "sz-sm-"),
							scopeLabels(cpMd.Build(ctx), "sz-md-"),
							scopeLabels(cpLg.Build(ctx), "sz-lg-")),
						vcol(8,
							scopeLabels(cpSmText.Build(ctx), "szt-sm-"),
							scopeLabels(cpMdText.Build(ctx), "szt-md-"),
							scopeLabels(cpLgText.Build(ctx), "szt-lg-")))
				})
			}},
			{Title: "禁用", Note: "disabled：底色 rgba(0,0,0,.04)、文字 .25、光标 not-allowed，点击不弹面板", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node { return scopeLabels(cpDisabled.Build(ctx), "dis-") })
			}},
			{Title: "清除颜色", Note: "allowClear：面板右上清除钮；清除后触发区变清除块（红斜线），再取色恢复", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node { return scopeLabels(cpClear.Build(ctx), "clear-") })
			}},
			{Title: "颜色编码", Note: "format=hex/hsb/rgb：触发文本与输入区随编码切换（hex 输入、HSB/RGB 三组步进）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node {
					return vcol(12,
						hrow(12, scopeLabels(cpFmtHex.Build(ctx), "fmt-hex-"), scopeLabels(cpFmtEchoHex.Build(ctx), "fmt-hex-")),
						hrow(12, scopeLabels(cpFmtHsb.Build(ctx), "fmt-hsb-"), scopeLabels(cpFmtEchoHsb.Build(ctx), "fmt-hsb-")),
						hrow(12, scopeLabels(cpFmtRgb.Build(ctx), "fmt-rgb-"), scopeLabels(cpFmtEchoRgb.Build(ctx), "fmt-rgb-")))
				})
			}},
			{Title: "预设颜色", Note: "presets 分组（常用展开 / 推荐默认收起，点表头切换）；24 网格 gap 6，选中项白勾（亮色转深勾）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node { return scopeLabels(cpPresets.Build(ctx), "pre-") })
			}},
			{Title: "渲染触发器文本", Note: "showText：显示格式化文本；showText+allowClear 可清除为“透明”", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(*ui.BuildContext) *scene.Node {
					return vcol(12,
						scopeLabels(cpText.Build(ctx), "text-"),
						scopeLabels(cpTextClear.Build(ctx), "textclear-"))
				})
			}},
		},
		API: []doc.APIRow{
			{Name: "NewColorPicker", Type: "func() *ColorPicker", Desc: "构造（默认 #1677FF，alpha 不透明）"},
			{Name: "Value", Type: "string", Desc: "当前值 #RRGGBB；alpha<1 时 #RRGGBBAA；cleared 为空串"},
			{Name: "Defaults", Type: "string", Desc: "无值时初始色（antd defaultValue）"},
			{Name: "ShowText", Type: "bool", Default: "false", Desc: "触发框显示颜色文本（hex/rgb/hsb 随 Format）"},
			{Name: "Size", Type: "ColorPickerSize", Default: "Middle", Desc: "触发器尺寸档（Small/Middle/Large）"},
			{Name: "Disabled", Type: "bool", Default: "false", Desc: "禁用（不可开面板）"},
			{Name: "AllowClear", Type: "bool", Default: "false", Desc: "允许清除（面板清除钮 + cleared 语义）"},
			{Name: "DisabledAlpha", Type: "bool", Default: "false", Desc: "禁用透明度（隐藏 alpha 滑条/步进，提交 alpha=1）"},
			{Name: "Format", Type: "string", Default: "hex", Desc: "颜色格式 hex/rgb/hsb（antd format）"},
			{Name: "OnFormatChange", Type: "func(format string)", Desc: "格式切换回调（antd onFormatChange）"},
			{Name: "Presets", Type: "[]ColorPreset", Desc: "预设分组 {Label, Colors, DefaultOpen, Key}"},
			{Name: "OnChange", Type: "func(hex string)", Desc: "取色/输入回调（cleared 时收空串）"},
			{Name: "OnClear", Type: "func()", Desc: "清除回调（antd onClear）"},
			{Name: "Show / Close / IsOpen", Type: "func(...)", Desc: "程序化开关面板 / 状态查询"},
		},
	})
}
