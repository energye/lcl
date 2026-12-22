package main

import (
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var (
	ctxRef     *ui.BuildContext
	drawerOff  = false
	drawerZero float32
)

// ── 基础抽屉 ───────────────────────────────────────────────────────
var (
	basicBtn   = widgets.NewButton("打开基础抽屉")
	basicState = "未打开"
)

func init() {
	basicBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		basicState = "已打开"
		d := widgets.NewDrawer("基础抽屉", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 8)
			l := (&widgets.Label{Text: "Some contents...", MaxWidth: 320}).Build(ctx)
			l.SetHit(scene.HitSpec{Label: "drawer-demo-content"})
			col.Add(l)
			col.Add((&widgets.Label{Text: "Drawer 从边缘滑入，锚定视口一侧", MaxWidth: 320}).Build(ctx))
			return col
		}))
		d.OnClose = func() {
			basicState = "已关闭"
			basicBtn.MarkDirty()
		}
		d.Show(ctxRef)
	}
}

// ── 自定义位置（官方 placement：Radio 四向 + closable=false）──────────
var (
	placementSel    = "left"
	placementGroup  = &widgets.RadioGroup{Options: []string{"top", "right", "bottom", "left"}, Value: "left"}
	placementBtn    = widgets.NewButton("打开位置抽屉")
	placementLabels = map[string]widgets.DrawerPlacement{
		"top": widgets.DrawerTop, "right": widgets.DrawerRight,
		"bottom": widgets.DrawerBottom, "left": widgets.DrawerLeft,
	}
)

func init() {
	placementGroup.OnChange = func(v string) {
		placementSel = v
	}
	placementBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		p := placementLabels[placementSel]
		d := widgets.NewDrawer("Basic Drawer", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 8)
			col.Add((&widgets.Label{Text: "Some contents...", MaxWidth: 320}).Build(ctx))
			col.Add((&widgets.Label{Text: "Some contents...", MaxWidth: 320}).Build(ctx))
			return col
		}))
		d.Placement = p
		d.Closable = &drawerOff
		d.Show(ctxRef)
	}
}

// ── 加载中（官方 loading：2s 自动完成 + 重新加载）────────────────────
var (
	loadingBtn       = widgets.NewButton("打开加载抽屉")
	loadingReloadBtn = widgets.NewButton("Reload")
	loadingDrawer    *widgets.Drawer
	loadingGen       uint64
)

func scheduleLoadingDone(ctx *ui.BuildContext, d *widgets.Drawer, gen uint64) {
	if ctx == nil {
		return
	}
	time.AfterFunc(2*time.Second, func() {
		run := func() {
			if gen != loadingGen || d == nil || !d.IsOpen() {
				return
			}
			d.Loading = false
			d.Refresh()
		}
		if ctx.PostUI != nil {
			ctx.PostUI(run)
		} else {
			run()
		}
	})
}

func init() {
	loadingReloadBtn.OnClick = func() {
		if loadingDrawer == nil || !loadingDrawer.IsOpen() || ctxRef == nil {
			return
		}
		loadingGen++
		loadingDrawer.Loading = true
		loadingDrawer.Refresh()
		scheduleLoadingDone(ctxRef, loadingDrawer, loadingGen)
	}
	loadingBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		if loadingDrawer == nil {
			loadingDrawer = widgets.NewDrawer("Loading Drawer", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
				col := scene.Flex(scene.Vertical, 8)
				col.Add(loadingReloadBtn.Build(ctx))
				l := (&widgets.Label{Text: "加载完成内容", MaxWidth: 320}).Build(ctx)
				l.SetHit(scene.HitSpec{Label: "drawer-demo-loading-content"})
				col.Add(l)
				return col
			}))
		}
		loadingGen++
		loadingDrawer.Loading = true
		if loadingDrawer.IsOpen() {
			loadingDrawer.Refresh()
		} else {
			loadingDrawer.Show(ctxRef)
		}
		scheduleLoadingDone(ctxRef, loadingDrawer, loadingGen)
	}
}

// ── 额外操作（官方 extra：Space + Cancel/OK；含 footer 便于演示 footer 内距）──
var (
	extraBtn = widgets.NewButton("打开额外操作抽屉")
)

func init() {
	extraBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		d := widgets.NewDrawer("Drawer with extra actions", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 8)
			col.Add((&widgets.Label{Text: "Some contents...", MaxWidth: 420}).Build(ctx))
			return col
		}))
		d.Width = 500
		cancel := widgets.NewButton("Cancel")
		ok := widgets.NewButton("OK")
		cancel.OnClick = func() { d.Close() }
		ok.OnClick = func() { d.Close() }
		d.Extra = widgets.Row{Gap: 8, CrossAlign: scene.CrossCenter, Children: []ui.Widget{cancel, ok}}
		d.Footer = doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			n := (&widgets.Label{Text: "Footer"}).Build(ctx)
			n.SetHit(scene.HitSpec{Label: "drawer-demo-footer"})
			return n
		})
		d.Show(ctxRef)
	}
}

// ── 抽屉表单（官方 form-in-drawer：720 宽 + extra 提交）─────────────
var (
	formBtn    = widgets.NewButton("新建账户")
	formStatus = "未提交"
	formName   *widgets.Input
)

func init() {
	formBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		nameIn := &widgets.Input{Placeholder: "Please enter user name", Width: 320}
		urlIn := &widgets.Input{Placeholder: "Please enter url", Width: 320}
		ownerIn := &widgets.Input{Placeholder: "Please enter an owner", Width: 320}
		formName = nameIn
		formStatus = "未提交"
		d := widgets.NewDrawer("Create a new account", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 16)
			for _, f := range []struct {
				label string
				in    *widgets.Input
			}{
				{"Name", nameIn}, {"Url", urlIn}, {"Owner", ownerIn},
			} {
				col.Add((&widgets.Label{Text: f.label}).Build(ctx))
				col.Add(f.in.Build(ctx))
			}
			return col
		}))
		d.Width = 720
		cancel := widgets.NewButton("Cancel")
		submit := widgets.NewButton("Submit")
		cancel.OnClick = func() { d.Close() }
		submit.OnClick = func() {
			formStatus = "已提交：" + nameIn.Value
			d.Close()
			if ctxRef != nil && ctxRef.InvalidateRoot != nil {
				ctxRef.InvalidateRoot()
			}
		}
		d.Extra = widgets.Row{Gap: 8, CrossAlign: scene.CrossCenter, Children: []ui.Widget{cancel, submit}}
		d.Show(ctxRef)
	}
}

// ── 信息预览（官方 user-profile：640、closable=false、无 header）────
var (
	profileBtn = widgets.NewButton("查看资料")
)

func init() {
	profileBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		d := widgets.NewDrawer("", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 12)
			col.Add((&widgets.Label{Text: "User Profile", Size: 16, Weight: 700}).Build(ctx))
			col.Add((&widgets.Label{Text: "Personal"}).Build(ctx))
			col.Add((&widgets.Label{Text: "Full Name: Lily"}).Build(ctx))
			col.Add((&widgets.Label{Text: "Account: AntDesign@example.com"}).Build(ctx))
			col.Add((&widgets.Label{Text: "City: HangZhou"}).Build(ctx))
			col.Add((&widgets.Label{Text: "Country: China"}).Build(ctx))
			return col
		}))
		d.Width = 640
		d.Closable = &drawerOff
		d.Show(ctxRef)
	}
}

// ── 多层抽屉（官方 multi-level-drawer：父 520 + 子 320，push 推动）──
var (
	multiParentBtn = widgets.NewButton("打开多层抽屉")
	multiChildBtn  = widgets.NewButton("Two-level drawer")
	multiChildOpen *widgets.Drawer
)

func init() {
	multiChildBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		if multiChildOpen != nil && multiChildOpen.IsOpen() {
			return
		}
		cd := widgets.NewDrawer("Two-level Drawer", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			return (&widgets.Label{Text: "This is two-level drawer", MaxWidth: 260}).Build(ctx)
		}))
		cd.Width = 320
		cd.Closable = &drawerOff
		multiChildOpen = cd
		cd.Show(ctxRef)
	}
	multiParentBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		pd := widgets.NewDrawer("Multi-level drawer", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 12)
			col.Add(multiChildBtn.Build(ctx))
			return col
		}))
		pd.Width = 520
		pd.Closable = &drawerOff
		pd.Show(ctxRef)
	}
}

// ── 预设尺寸（官方 size：default 378 / large 736 + extra）────────────
var (
	sizeDefaultBtn = widgets.NewButton("Open Default Size (378px)")
	sizeLargeBtn   = widgets.NewButton("Open Large Size (736px)")
)

func openSizeDrawer(size widgets.DrawerSize, title string) {
	if ctxRef == nil || ctxRef.Overlay == nil {
		return
	}
	d := widgets.NewDrawer(title, doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 8)
		col.Add((&widgets.Label{Text: "Some contents...", MaxWidth: 300}).Build(ctx))
		return col
	}))
	d.Size = size
	cancel := widgets.NewButton("Cancel")
	ok := widgets.NewButton("OK")
	cancel.OnClick = func() { d.Close() }
	ok.OnClick = func() { d.Close() }
	d.Extra = widgets.Row{Gap: 8, CrossAlign: scene.CrossCenter, Children: []ui.Widget{cancel, ok}}
	d.Show(ctxRef)
}

func init() {
	sizeDefaultBtn.OnClick = func() { openSizeDrawer(widgets.DrawerSizeDefault, "default Drawer") }
	sizeLargeBtn.OnClick = func() { openSizeDrawer(widgets.DrawerSizeLarge, "large Drawer") }
}

// ── 关闭按钮位置（官方 closable-placement：placement='end'）──────────
var (
	closeEndBtn = widgets.NewButton("打开关闭按钮置右抽屉")
)

func init() {
	closeEndBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		d := widgets.NewDrawer("Drawer Closable Placement", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 8)
			col.Add((&widgets.Label{Text: "Take a look at the top-right corner...", MaxWidth: 300}).Build(ctx))
			return col
		}))
		d.ClosePlacement = widgets.DrawerCloseEnd
		d.Show(ctxRef)
	}
}

// ── 无遮罩（官方 no-mask：mask=false，外点穿透不关闭）───────────────
var (
	noMaskBtn    = widgets.NewButton("打开无遮罩抽屉")
	noMaskDrawer *widgets.Drawer
)

func init() {
	noMaskBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		if noMaskDrawer != nil && noMaskDrawer.IsOpen() {
			return
		}
		d := widgets.NewDrawer("Drawer without mask", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 8)
			col.Add((&widgets.Label{Text: "Some contents...", MaxWidth: 300}).Build(ctx))
			return col
		}))
		d.Mask = &drawerOff
		noMaskDrawer = d
		d.Show(ctxRef)
	}
}

// ── 长内容滚动（body overflow auto：长内容在 body 内滚动）───────────
var (
	scrollBtn = widgets.NewButton("打开长内容抽屉")
)

func init() {
	scrollBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		d := widgets.NewDrawer("长内容滚动", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			col := scene.Flex(scene.Vertical, 8).SetWidth(320)
			for i := 1; i <= 40; i++ {
				col.Add((&widgets.Label{Text: "长内容行 " + itoa(i) + "：用于验证 body 纵向滚动。", MaxWidth: 320}).Build(ctx))
			}
			return col
		}))
		d.Placement = widgets.DrawerTop
		d.Height = 300
		d.Closable = &drawerOff
		d.Show(ctxRef)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// ── 组件 Token（官方 component-token：footerPaddingBlock/Inline=0）──
var (
	tokenBtn = widgets.NewButton("打开 Token 抽屉")
)

func init() {
	tokenBtn.OnClick = func() {
		if ctxRef == nil || ctxRef.Overlay == nil {
			return
		}
		d := widgets.NewDrawer("组件 Token", doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			return (&widgets.Label{Text: "Hello Content", MaxWidth: 320}).Build(ctx)
		}))
		d.Footer = doc.Node(func(ctx *ui.BuildContext) *scene.Node {
			n := (&widgets.Label{Text: "Footer!"}).Build(ctx)
			n.SetHit(scene.HitSpec{Label: "drawer-demo-token-footer"})
			return n
		})
		d.Tokens = &widgets.DrawerTokens{
			FooterPaddingBlock:  &drawerZero,
			FooterPaddingInline: &drawerZero,
		}
		d.Show(ctxRef)
	}
}

func main() {
	launcher.Main(doc.Meta{
		ID: "drawer", Title: "Drawer 抽屉", Group: doc.GroupFeedback,
		What: []string{
			"边缘滑出的浮层面板：placement 四向（默认 right），左右通栏高 / 上下通栏宽贴边",
			"width/height/size（378/736，显式优先）；header（16×24 内距、Split 底线、title 16/24/600、24 关闭钮、extra）/ body（24 内距、纵向滚动、loading 5 行骨架屏）/ footer（8×16 内距、Split 顶线、Tokens 可覆盖）",
			"closable（bool/closeIcon/disabled/placement）、mask、maskClosable、keyboard、autoFocus、afterOpenChange、push 多层推动",
			"底部面板底 colorBgElevated + 四向阴影；遮罩 rgba(0,0,0,.45)；点击遮罩/Esc/关闭钮触发 onClose",
			"官方 16 demo 映射 12 卡；render-in-current/classNames/config-provider/render-panel 为 N/A（见对齐卡）",
		},
		Demos: []doc.Demo{
			{Title: "基础抽屉", Note: "默认 placement=right、宽 378；标题 16/24/600、关闭钮 24×24、body 内距 24（官方 basic-right）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					basicBtn,
					doc.Node(func(ctx *ui.BuildContext) *scene.Node {
						n := (&widgets.Label{Text: "状态：" + basicState}).Build(ctx)
						n.SetHit(scene.HitSpec{Label: "drawer-basic-state"})
						return n
					}),
				}}
			}},
			{Title: "自定义位置", Note: "Radio 选择 top/right/bottom/left + closable=false（官方 placement）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return widgets.Row{Gap: 12, CrossAlign: scene.CrossCenter, Children: []ui.Widget{
					placementGroup, placementBtn,
				}}
			}},
			{Title: "加载中", Note: "loading=true 时 body 为 5 行 active 骨架屏（header/footer 保留），2s 后切回内容；Reload（官方 loading）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return loadingBtn
			}},
			{Title: "额外操作", Note: "header 右侧 extra（Cancel/OK）+ footer（8×16 内距 + Split 顶线）（官方 extra + footer 语义）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return extraBtn
			}},
			{Title: "抽屉表单", Note: "720 宽 + extra Cancel/Submit + Input 表单真实键入/提交（官方 form-in-drawer）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return widgets.Column{Gap: 8, Children: []ui.Widget{
					formBtn,
					doc.Node(func(ctx *ui.BuildContext) *scene.Node {
						n := (&widgets.Label{Text: "表单状态：" + formStatus}).Build(ctx)
						n.SetHit(scene.HitSpec{Label: "drawer-form-state"})
						return n
					}),
				}}
			}},
			{Title: "信息预览", Note: "640 宽、closable=false、无 title 无 header，body 贴顶（官方 user-profile）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return profileBtn
			}},
			{Title: "多层抽屉", Note: "父 520 + 子 320；子打开时按 push 推动父 180，Esc 逐层关闭（官方 multi-level-drawer）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return multiParentBtn
			}},
			{Title: "预设尺寸", Note: "size=default 378 / size=large 736；可配 extra 操作（官方 size）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return widgets.Row{Gap: 8, Children: []ui.Widget{sizeDefaultBtn, sizeLargeBtn}}
			}},
			{Title: "关闭按钮位置", Note: "closable.placement='end'：关闭钮位于标题行末（官方 closable-placement）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return closeEndBtn
			}},
			{Title: "无遮罩", Note: "mask=false：不渲染遮罩，外侧点击穿透且不关闭（官方 no-mask）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return noMaskBtn
			}},
			{Title: "长内容滚动", Note: "上下抽屉 Height=300 + 长内容：body 内纵向滚动（官方 scroll-debug 的 body 滚动语义）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return scrollBtn
			}},
			{Title: "组件 Token", Note: "DrawerTokens footerPaddingBlock/Inline=0（官方 component-token）", Build: func(ctx *ui.BuildContext) ui.Widget {
				doc.CaptureCtx(&ctxRef, ctx)
				return tokenBtn
			}},
		},
		API: []doc.APIRow{
			{Name: "NewDrawer", Type: "func(title string, content ui.Widget) *Drawer", Desc: "构造（默认 Placement=Right, Size=Default）"},
			{Name: "Placement", Type: "DrawerPlacement", Default: "Right", Desc: "Right/Left/Top/Bottom（antd placement）"},
			{Name: "Width / Height / Size", Type: "float32 / float32 / DrawerSize", Default: "0 / 0 / Default(378)", Desc: "尺寸：显式 Width/Height 优先于 Size（378/736）；左右用宽、上下用高"},
			{Name: "Title / Content", Type: "string / ui.Widget", Desc: "标题（16/24/600；纯文本，富 Node N/A）/ 正文"},
			{Name: "Extra", Type: "ui.Widget", Desc: "header 右侧操作区（antd extra）"},
			{Name: "Footer / FooterNull", Type: "ui.Widget / bool", Default: "- / false", Desc: "自定义底部（8×16 内距+Split 顶线）；FooterNull 优先隐藏"},
			{Name: "Closable / CloseIcon / CloseDisabled / ClosePlacement", Type: "*bool / string / bool / DrawerClosePlacement", Default: "nil(true) / close / false / Start", Desc: "关闭钮开关、图标名、禁用、位置 Start/End"},
			{Name: "Loading", Type: "bool", Default: "false", Desc: "body 换 5 行 active 骨架屏（title/footer 保留）；可 Refresh 切换"},
			{Name: "Mask / MaskClosable / Keyboard", Type: "*bool / *bool / *bool", Default: "nil(true)", Desc: "遮罩显示/点遮罩关闭（外点穿透不关）/ Esc 关闭"},
			{Name: "AutoFocus / AfterOpenChange", Type: "*bool / func(open bool)", Default: "nil(true) / -", Desc: "打开自动迁移焦点（false 保留当前焦点）/ 开关完成回调"},
			{Name: "Push / PushDistance", Type: "*bool / float32", Default: "nil(true) / 180", Desc: "多层推动父 Drawer（反向平移）；false 关闭"},
			{Name: "Tokens / OnClose / Show·Close·IsOpen·Refresh", Type: "*DrawerTokens / func() / 方法", Desc: "footer 内距 token / 用户关闭回调 / 命令式开关与重渲染"},
		},
	})
}
