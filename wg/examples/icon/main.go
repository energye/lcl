package main

import (
	"strings"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 官方 custom demo 的两个自定义 SVG（icon-cn.md 内联 HeartSvg / PandaSvg，
// viewBox 0 0 1024 1024）；wg 以 IconShape（SVG path + fill）等价表达 component。
var (
	customHeartShape = &widgets.IconShape{
		ViewBox: geom.RectXYWH(0, 0, 1024, 1024),
		Paths: []widgets.IconPath{
			{D: `M923 283.6c-13.4-31.1-32.6-58.9-56.9-82.8-24.3-23.8-52.5-42.4-84-55.5-32.5-13.5-66.9-20.3-102.4-20.3-49.3 0-97.4 13.5-139.2 39-10 6.1-19.5 12.8-28.5 20.1-9-7.3-18.5-14-28.5-20.1-41.8-25.5-89.9-39-139.2-39-35.5 0-69.9 6.8-102.4 20.3-31.4 13-59.7 31.7-84 55.5-24.4 23.9-43.5 51.7-56.9 82.8-13.9 32.3-21 66.6-21 101.9 0 33.3 6.8 68 20.3 103.3 11.3 29.5 27.5 60.1 48.2 91 32.8 48.9 77.9 99.9 133.9 151.6 92.8 85.7 184.7 144.9 188.6 147.3l23.7 15.2c10.5 6.7 24 6.7 34.5 0l23.7-15.2c3.9-2.5 95.7-61.6 188.6-147.3 56-51.7 101.1-102.7 133.9-151.6 20.7-30.9 37-61.5 48.2-91 13.5-35.3 20.3-70 20.3-103.3 0.1-35.3-7-69.6-20.9-101.9z`},
		},
	}
	customPandaShape = &widgets.IconShape{
		ViewBox: geom.RectXYWH(0, 0, 1024, 1024),
		Paths: []widgets.IconPath{
			{D: `M99.096 315.634s-82.58-64.032-82.58-132.13c0-66.064 33.032-165.162 148.646-148.646 83.37 11.91 99.096 165.162 99.096 165.162l-165.162 115.614zM924.906 315.634s82.58-64.032 82.58-132.13c0-66.064-33.032-165.162-148.646-148.646-83.37 11.91-99.096 165.162-99.096 165.162l165.162 115.614z`, Fill: geom.Hex(0x6B676E)},
			{D: `M1024 561.548c0 264.526-229.23 429.42-512.002 429.42S0 826.076 0 561.548 283.96 66.064 512.002 66.064 1024 297.022 1024 561.548z`, Fill: geom.Hex(0xFFEBD2)},
			{D: `M330.324 842.126c0 82.096 81.34 148.646 181.678 148.646s181.678-66.55 181.678-148.646H330.324z`, Fill: geom.Hex(0xE9D7C3)},
			{D: `M644.13 611.098C594.582 528.516 561.55 512 512.002 512c-49.548 0-82.58 16.516-132.13 99.096-42.488 70.814-78.73 211.264-49.548 247.742 66.064 82.58 165.162 33.032 181.678 33.032 16.516 0 115.614 49.548 181.678-33.032 29.18-36.476-7.064-176.93-49.55-247.74z`, Fill: geom.Hex(0xFFFFFF)},
			{D: `M611.098 495.484c0-45.608 36.974-82.58 82.58-82.58 49.548 0 198.194 99.098 198.194 165.162s-79.934 144.904-148.646 99.096c-49.548-33.032-132.128-148.646-132.128-181.678zM412.904 495.484c0-45.608-36.974-82.58-82.58-82.58-49.548 0-198.194 99.098-198.194 165.162s79.934 144.904 148.646 99.096c49.548-33.032 132.128-148.646 132.128-181.678z`, Fill: geom.Hex(0x6B676E)},
			{D: `M512.002 726.622c-30.06 0-115.614 5.668-115.614 33.032 0 49.638 105.484 85.24 115.614 82.58 10.128 2.66 115.614-32.944 115.614-82.58-0.002-27.366-85.556-33.032-115.614-33.032z`, Fill: geom.Hex(0x464655)},
			{D: `M330.324 495.484m-33.032 0a33.032 33.032 0 1 0 66.064 0 33.032 33.032 0 1 0-66.064 0Z`, Fill: geom.Hex(0x464655)},
			{D: `M693.678 495.484m-33.032 0a33.032 33.032 0 1 0 66.064 0 33.032 33.032 0 1 0-66.064 0Z`, Fill: geom.Hex(0x464655)},
		},
	}
)

// 宿主注入的 iconfont 符号集合（wg 无 DOM/网络脚本加载；等价 iconfont.cn
// scriptUrl 定义的 <symbol id="icon-x">；图形取自官方 @ant-design/icons-svg
// 4.6.0：Logout/FacebookFilled/Twitter/JavaScript/Java/Shopping/ShoppingCart/Python，
// 见 symbols.go）。
var (
	iconfontSymbols = map[string]widgets.IconShape{
		"icon-tuichu":   symbolLogout,
		"icon-facebook": symbolFacebook,
		"icon-twitter":  symbolTwitter,
	}
	iconfontSources = []widgets.IconfontSource{{ScriptURL: "//at.alicdn.com/t/font_8d5l8fzk5b87iudi.js", Symbols: iconfontSymbols}}

	// scripturl 多资源：数组后者覆盖前者重名符号
	//（icon-shoppingcart 第一资源为 ShoppingOutlined 购物袋，第二资源覆盖为
	// 官方 ShoppingCartOutlined 购物车）。
	iconfontMultiSources = []widgets.IconfontSource{
		{ScriptURL: "//at.alicdn.com/t/font_1788044_0dwu4guekcwr.js", Symbols: map[string]widgets.IconShape{
			"icon-javascript":   symbolJavaScript,
			"icon-java":         symbolJava,
			"icon-shoppingcart": symbolShopping,
		}},
		{ScriptURL: "//at.alicdn.com/t/font_1788592_a5xf2bdic3u.js", Symbols: map[string]widgets.IconShape{
			"icon-shoppingcart": symbolShoppingCart,
			"icon-python":       symbolPython,
		}},
	}
)

// iconComponentName 把 (基名,主题) 映射回官方组件名（StarOutlined/StarFilled/
// StarTwoTone；如 open-a-i→OpenAIFilled、deep-seek→DeepSeekFilled）。
func iconComponentName(ref widgets.IconRef) string {
	parts := strings.Split(ref.Name, "-")
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	switch ref.Theme {
	case widgets.IconFilled:
		b.WriteString("Filled")
	case widgets.IconTwoTone:
		b.WriteString("TwoTone")
	default:
		b.WriteString("Outlined")
	}
	return b.String()
}

func main() {
	launcher.Main(iconMeta())
}

// iconMeta 返回 Icon 示例页元数据（供主入口与页面回归测试共用）。
func iconMeta() doc.Meta {
	return doc.Meta{
		ID: "icon", Title: "Icon 图标", Group: doc.GroupBasic,
		What: []string{
			"按 antd 6.7.5 / @ant-design/icons 6.x 全量对齐官方图标集：路径数据烘焙自官方 @ant-design/icons-svg 4.6.0——498 个基名 / 848 个 name×theme 定义（Outlined 447 / Filled 251 / TwoTone 150）",
			"官方三主题：Theme=Outlined（零值默认）/Filled/TwoTone（对应 *Outlined/*Filled/*TwoTone）；IconNames 返回 498 个 kebab 基名，IconCatalog 返回 848 个 (Name,Theme) 组件等价；旧 wg 别名保留（clock→clock-circle、warning-circle→exclamation-circle、image→picture、tag-o→tag、info-body→info；alert-fill/close-square-fill 为 Filled 旧别名）",
			"1em 语义：Size<=0 取主题基础字号 14；Color 零值取主题 Text（currentColor 继承）",
			"rotate（deg 顺时针，绕盒中心）与 spin（官方 loadingCircle 1s linear；Name=loading 等价 icon.name==='loading' 自动旋转）",
			"TwoToneColor []geom.Color（1 色=主色+generate 次色；2 色=主+次）+ 全局 Set/GetTwoToneColor（默认 #1677ff/#e6f4ff，次色=@ant-design/colors generate(主色)[0]）",
			"自定义图标：Custom *IconShape（SVG path/viewBox/fill，等价 Icon component）；iconfont：Iconfont{Type,Sources,Shape}（Sources 后者覆盖重名符号，Shape=children 优先于 type；宿主注入符号集合等价 scriptUrl，wg 不加载网络脚本）",
			"未支持（N/A）：CSS className/prefixCls/style（仅 fontSize/color 映射 Size/Color 的其余样式）、DOM restProps（role/aria/tabIndex/onClick 等事件属性）、富 Node children、RTL、iconfont.cn 在线脚本加载（改宿主注入 Symbols）；官方路径特殊项已烘焙（DotNet fill-opacity .88、XFilled 路径 evenodd）",
		},
		Demos: []doc.Demo{
			{Title: "图标列表", Note: "对齐 ant.design/components/icon 排版与交互：Segmented 过滤（全部/线框风格/实底风格/双色风格）+ 搜索（占位「在此搜索 498 个图标，点击图标可复制代码」，按基名/组件名子串过滤）；官方 6 分类（方向性图标 91 / 提示建议性图标 54 / 编辑类图标 45 / 数据类图标 21 / 品牌和标识 151 / 网站通用图标 486，共 848 定义；官方 SSR 列表 842 项 + 补 6 项 CopyrightCircle*/DollarCircle*）官方顺序 6 列响应式等分网格（宽随窗口）；项高 100、图标 36px（上下 margin 8）、等宽组件名 12px 居中完整；hover 主色底白字 + 图标 scale1.3（0.3s ease-in-out；TwoTone hover #8ecafe）；工具栏滚动时悬浮固定在视口顶部（限定列表容器内）；点击项写入剪贴板 `<ComponentName />` 并显示 Copied! 2s", Build: func(*ui.BuildContext) ui.Widget {
				return iconListDemo
			}},
			{Title: "基本用法", Note: "官方 basic（Space gap 8，默认 1em=14）：HomeOutlined / SettingFilled / SmileOutlined / SyncOutlined spin / SmileOutlined rotate=180 / LoadingOutlined（无 spin 也自动旋转）", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
				for _, ic := range []*widgets.Icon{
					{Name: "home", Theme: widgets.IconOutlined, HitLabel: "icon-home"},
					{Name: "setting", Theme: widgets.IconFilled, HitLabel: "icon-setting"},
					{Name: "smile", Theme: widgets.IconOutlined, HitLabel: "icon-smile"},
					{Name: "sync", Theme: widgets.IconOutlined, Spin: true, HitLabel: "icon-sync"},
					{Name: "smile", Theme: widgets.IconOutlined, Rotate: 180, HitLabel: "icon-smile-rot"},
					{Name: "loading", Theme: widgets.IconOutlined, HitLabel: "icon-loading"},
				} {
					row.Add(ctx.Build(ic))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "多色图标", Note: "官方 two-tone（Space gap 8，默认 14）：SmileTwoTone 默认全局双色 #1677ff/#e6f4ff；HeartTwoTone twoToneColor=#eb2f96；CheckCircleTwoTone twoToneColor=#52c41a", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
				for _, ic := range []*widgets.Icon{
					{Name: "smile", Theme: widgets.IconTwoTone, HitLabel: "icon-smile-two"},
					{Name: "heart", Theme: widgets.IconTwoTone, TwoToneColor: []geom.Color{geom.Hex(0xeb2f96)}, HitLabel: "icon-heart-two"},
					{Name: "check-circle", Theme: widgets.IconTwoTone, TwoToneColor: []geom.Color{geom.Hex(0x52c41a)}, HitLabel: "icon-check-two"},
				} {
					row.Add(ctx.Build(ic))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "自定义图标", Note: "官方 custom（Space gap 8）：HeartSvg hotpink（默认 14）/ PandaSvg 32px 多色固定 fill / Icon component={HomeOutlined} 等价内置 Home", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
				row.Add(ctx.Build(&widgets.Icon{
					Name: "not-exists", Custom: customHeartShape,
					Color: geom.Hex(0xFF69B4), HitLabel: "icon-custom-heart",
				}))
				row.Add(ctx.Build(&widgets.Icon{
					Name: "not-exists", Custom: customPandaShape, Size: 32, HitLabel: "icon-custom-panda",
				}))
				// <Icon component={HomeOutlined}/> 与 <HomeOutlined/> 等价：均用内置 Home。
				row.Add(ctx.Build(&widgets.Icon{Name: "home", HitLabel: "icon-custom-home"}))
				row.Add(ctx.Build(&widgets.Icon{Name: "home", HitLabel: "icon-custom-home"}))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "使用 iconfont.cn", Note: "官方 iconfont demo（Space gap 8，默认 14）：宿主注入符号集合（等价 createFromIconfontCN scriptUrl）：icon-tuichu(Logout)/icon-facebook(FacebookFilled #1877F2)/icon-twitter(Twitter)", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
				row.Add(ctx.Build(&widgets.Iconfont{
					Type: "icon-tuichu", Sources: iconfontSources, HitLabel: "iconfont-tuichu",
				}))
				row.Add(ctx.Build(&widgets.Iconfont{
					Type: "icon-facebook", Sources: iconfontSources,
					Color: geom.Hex(0x1877F2), HitLabel: "iconfont-facebook",
				}))
				row.Add(ctx.Build(&widgets.Iconfont{
					Type: "icon-twitter", Sources: iconfontSources, HitLabel: "iconfont-twitter",
				}))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
			{Title: "使用 iconfont.cn 的多个资源", Note: "官方 scripturl demo（Space gap 8，默认 14）：scriptUrl 数组两个资源：icon-javascript(JavaScript)/icon-java(Java)/icon-shoppingcart（第二资源覆盖为 ShoppingCart）/icon-python(Python)", Build: func(ctx *ui.BuildContext) ui.Widget {
				row := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
				for _, tp := range []string{"icon-javascript", "icon-java", "icon-shoppingcart", "icon-python"} {
					row.Add(ctx.Build(&widgets.Iconfont{
						Type: tp, Sources: iconfontMultiSources, HitLabel: "iconfont-" + tp[len("icon-"):],
					}))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return row })
			}},
		},
		API: []doc.APIRow{
			{Name: "Name", Type: "string", Desc: "图标基名（官方 498 个 kebab 基名，见 IconNames）；antd 组件名 = 基名 PascalCase + Outlined/Filled/TwoTone 后缀（如 StarOutlined/StarFilled/StarTwoTone）"},
			{Name: "Theme", Type: "IconTheme", Default: "IconOutlined", Desc: "三主题：IconOutlined / IconFilled / IconTwoTone（对应官方 *Outlined/*Filled/*TwoTone 命名后缀；主题可用性按官方图标集）"},
			{Name: "Rotate", Type: "float32", Default: "0", Desc: "antd rotate：旋转角度（deg，顺时针；绕图标盒中心，等价 svg style transform:rotate(Ndeg)）"},
			{Name: "Spin", Type: "bool", Default: "false", Desc: "antd spin：旋转动画（loadingCircle 1s infinite linear）；Name=loading 等价 icon.name==='loading' 自动旋转（无需 Spin）"},
			{Name: "Size", Type: "float32", Default: "0 → 14", Desc: "antd style.fontSize / svg width&height 1em：<=0 取主题 Font.SizeBase=14"},
			{Name: "Color", Type: "geom.Color", Default: "零值 → 主题 Text", Desc: "antd style.color / svg fill=currentColor：零值沿用主题文字色（按钮等组合传前景色即 currentColor 继承）"},
			{Name: "TwoToneColor", Type: "[]geom.Color", Default: "nil", Desc: "antd twoToneColor（string | [string, string]）：空=全局 palette；[主色]=次色按 @ant-design/colors generate(主色)[0]；[主色,次色]=显式双色"},
			{Name: "Custom", Type: "*IconShape", Default: "nil", Desc: "antd 自定义 Icon component 等价：SVG 路径集合（ViewBox + []IconPath{D,Fill：零值=currentColor；非零=固定色}）；非空覆盖 Name/Theme"},
			{Name: "Get/SetTwoToneColor", Type: "func", Desc: "antd getTwoToneColor()/setTwoToneColor()：Set(主色) 或 Set(主,次)；Get 未显式次色返回 [主色]、显式次色返回 [主,次]（默认 #1677ff/#e6f4ff）"},
			{Name: "Iconfont", Type: "struct", Desc: "antd createFromIconfontCN + <IconFont type/children> 等价：Type 对应 type；Sources（[]IconfontSource{ScriptURL,Symbols map[string]IconShape}）对应 scriptUrl string|string[] 且后者覆盖重名；Shape 对应 children 优先于 type；Size/Color/Rotate/Spin/TwoToneColor 对应 extraCommonProps 公共属性"},
			{Name: "IconShape", Type: "struct", Desc: "antd 自定义 SVG 组件 props 等价：ViewBox→svg viewBox；Paths[].D→path d；Paths[].Fill 零值→fill=currentColor、非零→固定填充；EvenOdd→fill-rule=evenodd；height/width 1em→Size"},
			{Name: "HitLabel", Type: "string", Default: "\"icon\"", Desc: "wg 扩展：命中标签（审计定位用；非 antd 属性）"},
			{Name: "IconNames / IconCatalog", Type: "func", Desc: "IconNames() []string 返回 498 官方基名（排序稳定）；IconCatalog() []IconRef 返回 848 个 (Name,Theme) 定义（Outlined 447 / Filled 251 / TwoTone 150，按主题→基名排序）；旧别名不列入清单仍可解析"},
			{Name: "className / prefixCls / rootClassName / style(其余 CSS) / classNames / styles", Type: "N/A", Default: "—", Desc: "wg 无 CSS 类/DOM 样式体系（style 的 fontSize/color 分别映射 Size/Color）"},
			{Name: "SVG 自定义组件 className / style", Type: "N/A", Default: "—", Desc: "wg 无 CSS 类/DOM 样式体系（fill/width/height 已由 Color/Size 等价）"},
			{Name: "restProps（DOM role / aria-* / tabIndex / onClick 等）", Type: "N/A", Default: "—", Desc: "wg 无 DOM 属性/事件体系（交互通过 Button 等组合控件提供）"},
			{Name: "children（富 Node）", Type: "N/A", Default: "—", Desc: "富 Node：wg 以 Name/Theme、IconShape、Widget 组合表达"},
			{Name: "图标全集（官方 498 基名 / 848 定义）", Type: "已覆盖", Default: "—", Desc: "全量烘焙 @ant-design/icons-svg 4.6.0（Outlined 447 / Filled 251 / TwoTone 150；特殊：DotNet fill-opacity .88、XFilled 路径 evenodd、Login/Rest 空 style defs 忽略）；旧 99 名及别名仍可解析；iconfont.cn 在线 scriptUrl 不加载网络脚本，改宿主注入 Symbols"},
		},
	}
}
