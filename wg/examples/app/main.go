package main

// app 是一个"最大化 + 真实应用界面"的示例：模拟一个内容运营后台的复杂
// 工作台。与其它示例窗不同，它**不用文档页布局**（说明/演示/API 三段式），
// 而是整屏最大化、塞满真实业务界面——用来压测全屏复杂界面的滚动与交互
// 手感（用户实测滚动条是否卡顿）。
//
// 界面结构（自上而下、左右分栏）：
//   顶栏：Logo · 标题 · 面包屑 · 搜索框 · 通知徽标 · 头像（铺满全宽）
//   主体：[侧栏 纵向菜单 200px] | [主内容区（纵向滚动）]
//     侧栏 8 项各对应一个**独立业务页面**（数据总览 / 订单管理 / 客户中心 /
//     商品库 / 内容运营 / 报表分析 / 系统设置 / 权限成员），点菜单切换整页。
//
// 关键纪律（AGENTS.md 铁律）：**有状态控件实例必须跨重建持有**。
// 输入框/菜单/页签/表格/树/开关等每次 Build 都新建实例的话，任何交互
// 触发重建就换新实例，焦点与文本全丢（"文本框不能用"就是这条）。因此
// 它们全部放在 appRoot 字段里，首次 Build 惰性创建、之后复用。

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
	"github.com/energye/lcl/wg/widgets/chart"
)

func main() {
	launcher.MainApp(launcher.AppMeta{
		ID:    "app",
		Title: "应用工作台（最大化 · 复杂界面）",
		Group: "布局引擎",
		Build: func() ui.Widget { return &appRoot{} },
	})
}

// alertShowIcon 给 Alert 的 *bool 字段取真值（三态：nil=未指定）。
var alertShowIcon = func() *bool { v := true; return &v }()

// appRoot 是应用根 widget。有状态子控件作为字段跨重建持有（见文件头纪律）。
type appRoot struct {
	ui.Base

	menu   *widgets.Menu
	search *widgets.Input
	pane   *widgets.Scroll

	// lastCtx 最近一次 Build 的上下文（页头按钮弹全局消息用）。
	lastCtx *ui.BuildContext

	// 当前页面（菜单 Key）。空 = overview。
	page string

	// 各页有状态控件（惰性创建，跨重建复用）。
	orderTable  *widgets.Table
	orderTabs   *widgets.Tabs
	orderFilter *widgets.Select
	ovPager     *widgets.Pagination
	goodsTree   *widgets.Tree
	goodsSel    *widgets.TreeSelect
	custSeg     *widgets.Segmented
	custSearch  *widgets.Input
	custRate    *widgets.Rate
	contentTabs *widgets.Tabs
	contentCar  *widgets.Carousel
	reportSeg   *widgets.Segmented
	reportDate  *widgets.DatePicker
	reportCasc  *widgets.Cascader
	setName     *widgets.Input
	setSel      *widgets.Select
	setSw       *widgets.Switch
	setNum      *widgets.InputNumber
	setDate     *widgets.DatePicker
	setColor    *widgets.ColorPicker
	roleTrans   *widgets.Transfer
	roleColl    *widgets.Collapse
	roleUpload  *widgets.Upload

	// 页头按钮（持久化，否则每次重建换实例、hover/pressed 丢失）。
	btnRefresh *widgets.Button
	btnExport  *widgets.Button
	// 页内操作按钮（同样必须持久：Build 闭包内新建实例会丢 hover/pressed）。
	batchShipBtn  *widgets.Button
	editGoodsBtn  *widgets.Button
	genReportBtn  *widgets.Button
	custDetailBtn []*widgets.Button // 客户列表逐行「详情」（按行索引持久）
	// 订单页「仅看今日」复选框（持久化——否则点不动）。
	chkToday *widgets.Checkbox
	// 订单流程步骤条（持久化，避免重建换实例）。
	orderSteps *widgets.Steps
}

// pageTitle 返回菜单 Key 对应的页面标题。
func pageTitle(key string) string {
	switch key {
	case "overview":
		return "数据总览"
	case "orders":
		return "订单管理"
	case "customers":
		return "客户中心"
	case "goods":
		return "商品库"
	case "content":
		return "内容运营"
	case "reports":
		return "报表分析"
	case "settings":
		return "系统设置"
	case "roles":
		return "权限成员"
	}
	return "数据总览"
}

// initOnce 惰性创建有状态控件（只创建一次，之后跨重建复用）。
func (a *appRoot) initOnce(ctx *ui.BuildContext) {
	if a.menu == nil {
		a.menu = widgets.NewMenu(
			&widgets.MenuItem{Key: "overview", Label: "数据总览", Icon: "apartment"},
			&widgets.MenuItem{Key: "orders", Label: "订单管理", Icon: "shopping-cart"},
			&widgets.MenuItem{Key: "customers", Label: "客户中心", Icon: "team"},
			&widgets.MenuItem{Key: "goods", Label: "商品库", Icon: "database"},
			&widgets.MenuItem{Key: "content", Label: "内容运营", Icon: "file-text"},
			&widgets.MenuItem{Key: "reports", Label: "报表分析", Icon: "audit"},
			&widgets.MenuItem{Key: "settings", Label: "系统设置", Icon: "setting"},
			&widgets.MenuItem{Key: "roles", Label: "权限成员", Icon: "user"},
		)
		a.menu.Selected = "overview"
		a.menu.Mode = widgets.MenuVertical
		a.menu.Width = 200
		a.menu.OnClick = func(key string) {
			a.page = key
			a.pane.Offset = 0 // 切页回到顶部
			a.pane.MarkDirty()
			a.MarkDirty()
		}
	}
	if a.search == nil {
		a.search = widgets.NewInput("搜索订单、客户、商品…")
		a.search.Width = 280
	}
	if a.pane == nil {
		a.pane = &widgets.Scroll{Axis: scene.Vertical}
	}

	// 订单管理。
	if a.orderTable == nil {
		a.orderTable = newOrderTable()
	}
	if a.ovPager == nil {
		a.ovPager = widgets.NewPagination(1, 240)
	}
	if a.orderFilter == nil {
		a.orderFilter = widgets.NewSelect([]string{"全部状态", "已完成", "待支付", "已发货", "已取消", "处理中"})
		a.orderFilter.Selected = 0
		a.orderFilter.Width = 160
	}
	if a.orderTabs == nil {
		a.orderTabs = widgets.NewTabs(
			widgets.Tab{Key: "all", Label: "全部订单", Content: nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
				return ctx.Build(a.orderTable)
			})},
			widgets.Tab{Key: "pending", Label: "待处理", Content: widgets.NewTimeline([]widgets.TimelineItem{
				{Time: "09:12", Text: "NO202610001 待支付，已提醒客户", Color: widgets.TimelineBlue},
				{Time: "09:40", Text: "NO202610008 退款申请待审核", Color: widgets.TimelineRed},
				{Time: "10:05", Text: "NO202610012 待发货，仓库排队中", Color: widgets.TimelineGray},
			})},
			widgets.Tab{Key: "done", Label: "已完成", Content: widgets.NewTimeline([]widgets.TimelineItem{
				{Time: "昨天", Text: "NO202609988 客户已签收", Color: widgets.TimelineGreen},
				{Time: "昨天", Text: "NO202609991 评价 5 星", Color: widgets.TimelineGreen},
			})},
		)
	}

	// 商品库。
	if a.goodsTree == nil {
		a.goodsTree = newGoodsTree()
	}
	if a.goodsSel == nil {
		a.goodsSel = widgets.NewTreeSelect([]widgets.TreeNode{
			{Key: "root", Label: "商品中心", Children: []widgets.TreeNode{
				{Key: "digital", Label: "数码", Children: []widgets.TreeNode{
					{Key: "kb", Label: "键盘"}, {Key: "mouse", Label: "鼠标"},
				}},
				{Key: "home", Label: "家居", Children: []widgets.TreeNode{
					{Key: "chair", Label: "椅子"}, {Key: "lamp", Label: "台灯"},
				}},
			}},
		})
		a.goodsSel.Width = 240
	}

	// 客户中心。
	if a.custSeg == nil {
		a.custSeg = widgets.NewSegmented("全部", "活跃", "沉睡")
		a.custSeg.Selected = 0
	}
	if a.custSearch == nil {
		a.custSearch = widgets.NewInput("搜索客户名称 / 手机号")
		a.custSearch.Width = 240
	}
	if a.custRate == nil {
		a.custRate = widgets.NewRate()
		a.custRate.Value = 4
	}

	// 内容运营。
	if a.contentCar == nil {
		a.contentCar = widgets.NewCarousel([]ui.Widget{
			bannerSlide(ctx, "秋季大促 · 全场满减", "https://img.example.com/a"),
			bannerSlide(ctx, "新品首发 · 限时 8 折", "https://img.example.com/b"),
			bannerSlide(ctx, "会员日 · 双倍积分", "https://img.example.com/c"),
		})
		// 显式尺寸与页内容匹配（默认 480×180 与 slide 760×220 不符，会错位）。
		a.contentCar.Width = 760
		a.contentCar.Height = 220
	}
	if a.contentTabs == nil {
		a.contentTabs = widgets.NewTabs(
			widgets.Tab{Key: "banner", Label: "轮播图", Content: a.contentCar},
			widgets.Tab{Key: "notice", Label: "公告", Content: widgets.NewTimeline([]widgets.TimelineItem{
				{Time: "11-27", Text: "双十一活动复盘报告已发布", Color: widgets.TimelineBlue},
				{Time: "11-26", Text: "系统维护通知：今晚 23:00-24:00", Color: widgets.TimelineRed},
			})},
			widgets.Tab{Key: "media", Label: "素材", Content: widgets.NewImageGroup(
				widgets.NewImage(nil, 96, 96), widgets.NewImage(nil, 96, 96), widgets.NewImage(nil, 96, 96),
			)},
		)
	}

	// 报表分析。
	if a.reportSeg == nil {
		a.reportSeg = widgets.NewSegmented("近 7 天", "近 30 天", "近 90 天")
		a.reportSeg.Selected = 1
	}
	if a.reportDate == nil {
		a.reportDate = widgets.NewDatePicker()
		a.reportDate.Width = 200
	}
	if a.reportCasc == nil {
		a.reportCasc = widgets.NewCascader()
		a.reportCasc.Options = []*widgets.CascaderOption{
			{Value: "region", Label: "按区域", Children: []*widgets.CascaderOption{
				{Value: "east", Label: "华东"}, {Value: "north", Label: "华北"}, {Value: "south", Label: "华南"},
			}},
			{Value: "channel", Label: "按渠道", Children: []*widgets.CascaderOption{
				{Value: "app", Label: "App"}, {Value: "web", Label: "网站"}, {Value: "mini", Label: "小程序"},
			}},
		}
		a.reportCasc.Width = 200
	}

	// 系统设置。
	if a.setName == nil {
		a.setName = widgets.NewInput("云巢旗舰店")
		a.setName.Width = 280
	}
	if a.setSel == nil {
		a.setSel = widgets.NewSelect([]string{"华东仓", "华北仓", "华南仓", "西南仓"})
		a.setSel.Selected = 0
		a.setSel.Width = 240
	}
	if a.setSw == nil {
		a.setSw = widgets.NewSwitch(true)
	}
	if a.setNum == nil {
		a.setNum = widgets.NewInputNumber(0, 10000, 1284)
	}
	if a.setDate == nil {
		a.setDate = widgets.NewDatePicker()
		a.setDate.Width = 200
	}
	if a.setColor == nil {
		a.setColor = widgets.NewColorPicker()
	}

	// 权限成员。
	if a.roleTrans == nil {
		a.roleTrans = widgets.NewTransfer([]widgets.TransferItem{
			{Key: "u1", Title: "张三 · 运营"},
			{Key: "u2", Title: "李四 · 客服"},
			{Key: "u3", Title: "王五 · 仓储"},
			{Key: "u4", Title: "赵六 · 财务"},
			{Key: "u5", Title: "孙七 · 技术"},
			{Key: "u6", Title: "周八 · 市场"},
			{Key: "u7", Title: "吴九 · 设计"},
			{Key: "u8", Title: "郑十 · 人事"},
			{Key: "u9", Title: "钱一 · 法务"},
			{Key: "u10", Title: "冯二 · 采购"},
		})
		a.roleTrans.TargetKeys = []string{"u1", "u2"}
		a.roleTrans.ShowSearch = true
		a.roleTrans.Height = 220
	}
	if a.roleColl == nil {
		a.roleColl = widgets.NewCollapse(
			widgets.CollapsePanel{Title: "权限说明", Content: widgets.Paragraph{Text: "角色权限决定成员可访问的菜单与操作。管理员拥有全部权限；运营可管理商品与内容；客服仅可查看订单。"}},
			widgets.CollapsePanel{Title: "审批流", Content: widgets.Paragraph{Text: "新增成员需管理员审批，审批通过后自动分配对应角色。"}},
		)
		a.roleColl.ActiveKeys = []int{0}
	}
	if a.roleUpload == nil {
		a.roleUpload = widgets.NewUpload()
		a.roleUpload.ButtonText = "批量导入成员"
		a.roleUpload.Hint = "支持 CSV / XLSX"
		a.roleUpload.Width = 360
	}
	if a.btnRefresh == nil {
		a.btnRefresh = widgets.NewButton("刷新")
		a.btnRefresh.OnClick = func() {
			widgets.NewMessage(widgets.MessageInfo, "已刷新「"+pageTitle(a.page)+"」数据").Show(a.lastCtx)
		}
	}
	if a.btnExport == nil {
		a.btnExport = widgets.NewButton("导出")
		a.btnExport.Type = widgets.TypePrimary
		a.btnExport.OnClick = func() {
			widgets.NewMessage(widgets.MessageSuccess, "已导出「"+pageTitle(a.page)+"」报表").Show(a.lastCtx)
		}
	}
	if a.batchShipBtn == nil {
		a.batchShipBtn = widgets.NewButton("批量发货")
		a.batchShipBtn.Type = widgets.TypePrimary
	}
	if a.editGoodsBtn == nil {
		a.editGoodsBtn = widgets.NewButton("编辑商品")
		a.editGoodsBtn.Type = widgets.TypePrimary
	}
	if a.genReportBtn == nil {
		a.genReportBtn = widgets.NewButton("生成报表")
		a.genReportBtn.Type = widgets.TypePrimary
	}
	if a.custDetailBtn == nil {
		for i := 0; i < 5; i++ { // 客户列表固定 5 行
			a.custDetailBtn = append(a.custDetailBtn, widgets.NewButton("详情"))
		}
	}
	if a.chkToday == nil {
		a.chkToday = widgets.NewCheckbox("仅看今日", true)
	}
	if a.orderSteps == nil {
		a.orderSteps = &widgets.Steps{Labels: []string{"提交订单", "客户付款", "仓库拣货", "物流配送", "客户签收"}, Current: 3}
	}
}

func (a *appRoot) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(a)
	a.lastCtx = ctx
	a.initOnce(ctx)
	th := ctx.ThemeOr()
	page := a.page
	if page == "" {
		page = "overview"
	}

	// ── 顶栏（铺满全宽）──────────────────────────────────────
	header := scene.Flex(scene.Horizontal, 16).SetCrossAlign(scene.CrossCenter)
	header.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	header.SetPadding(geom.InLTRB(20, 12, 20, 12))
	header.Add(ctx.Build((&widgets.Icon{Name: "apartment", Size: 22, Color: th.Color.Primary})))
	header.Add(ctx.Build(widgets.Title{Text: "云巢运营台", Level: 4}))
	header.Add(ctx.Build((&widgets.Divider{Vertical: true})))
	header.Add(ctx.Build((&widgets.Label{Text: "工作台 / " + pageTitle(page), Color: th.Color.TextMuted})))
	spacer := scene.Box(scene.BoxSpec{})
	spacer.SetFlex(1, scene.FlexTight)
	header.Add(spacer)
	header.Add(ctx.Build(a.search))
	header.Add(ctx.Build((&widgets.Badge{Count: 5})))
	header.Add(ctx.Build((&widgets.Avatar{Text: "运", Size: 32, Color: th.Color.Primary})))
	header.Add(ctx.Build((&widgets.Label{Text: "运营专员", Color: th.Color.Text})))

	// ── 侧栏（纵向菜单，固定 200 宽，铺满高）─────────────────
	sider := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface)})
	sider.SetWidth(200)
	sider.SetPadding(geom.InLTRB(0, 12, 0, 12))
	sider.Add(ctx.Build(a.menu))

	// ── 主内容（当前页，纵向滚动）────────────────────────────
	content := scene.Flex(scene.Vertical, 16)
	content.SetPadding(geom.InLTRB(20, 20, 20, 20))
	content.SetCrossAlign(scene.CrossStretch)
	content.Add(a.pageHeader(ctx, page))
	switch page {
	case "orders":
		a.buildOrders(ctx, content)
	case "customers":
		a.buildCustomers(ctx, content)
	case "goods":
		a.buildGoods(ctx, content)
	case "content":
		a.buildContent(ctx, content)
	case "reports":
		a.buildReports(ctx, content)
	case "settings":
		a.buildSettings(ctx, content)
	case "roles":
		a.buildRoles(ctx, content)
	default:
		a.buildOverview(ctx, content)
	}

	// 滚动视口：宽=窗口宽-侧栏-滚动条余量，高=窗口高-顶栏。内容纵向溢出。
	vp := ctx.ViewportSize()
	a.pane.Width = vp.W - 200
	a.pane.Height = vp.H - 64
	if a.pane.Width < 400 {
		a.pane.Width = 400
	}
	if a.pane.Height < 300 {
		a.pane.Height = 300
	}
	a.pane.Child = nodeWidget(func(*ui.BuildContext) *scene.Node { return content })
	scrollNode := ctx.Build(a.pane)

	// 主体：横向 [侧栏 | 滚动内容]，滚动区 flex 占满剩余宽。
	body := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossStretch)
	body.Add(sider)
	scrollWrap := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.SurfaceSunken)})
	scrollWrap.SetFlex(1, scene.FlexTight)
	scrollWrap.Add(scrollNode)
	body.Add(scrollWrap)

	// 根：纵向 [顶栏 | 主体]，CrossStretch 铺满全宽、主体 flex 铺满剩余高。
	root := scene.Flex(scene.Vertical, 0)
	root.SetCrossAlign(scene.CrossStretch)
	root.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Background)})
	root.Add(header)
	body.SetFlex(1, scene.FlexTight)
	root.Add(body)
	return root
}

// pageHeader 是每页顶部的标题行（页面名 + 右侧操作按钮）。
func (a *appRoot) pageHeader(ctx *ui.BuildContext, page string) *scene.Node {
	row := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	row.Add(ctx.Build(widgets.Title{Text: pageTitle(page), Level: 4}))
	row.Add(ctx.Build((&widgets.Tag{Text: "实时", Preset: "processing"})))
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlex(1, scene.FlexTight)
	row.Add(sp)
	row.Add(ctx.Build(a.btnRefresh))
	row.Add(ctx.Build(a.btnExport))
	return row
}

// ── 数据总览页 ───────────────────────────────────────────────────────

func (a *appRoot) buildOverview(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	content.Add(statRow(ctx,
		statData{"今日订单", 12846, true},
		statData{"成交金额(元)", 892341, true},
		statData{"新增客户", 372, false},
		statData{"待处理工单", 28, true},
	))
	content.Add(statRow(ctx,
		statData{"退款金额(元)", 12048, false},
		statData{"转化率(%)", 3.62, true},
		statData{"客单价(元)", 268, true},
		statData{"复购率(%)", 41.7, true},
	))
	content.Add(ctx.Build((&widgets.Alert{Type: widgets.AlertWarning, Message: "库存预警",
		Description: "有 6 个 SKU 库存低于安全线，建议尽快补货。", ShowIcon: alertShowIcon})))
	content.Add(chartRow(ctx))
	content.Add(sectionCard(ctx, "近 7 天订单趋势", nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
		return ctx.Build((&chart.LineChart{
			Series: [][]float64{{320, 412, 380, 520, 610, 540, 720}},
			Labels: []string{"一", "二", "三", "四", "五", "六", "日"},
			Width:  1000, Height: 220, FillArea: true, ShowDots: true,
		}))

	})))
	content.Add(ctx.Build((&widgets.Label{Text: "最近动态", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(ctx.Build(recentLog()))
	// 流程与分页各占一行（此前挤在同一横向 Flex 里同行，观感错乱）。
	content.Add(sectionCard(ctx, "订单流程", nodeW{ctx.Build((&widgets.Steps{Labels: []string{"下单", "支付", "发货", "签收", "完成"}, Current: 2}))}))
	pagerRow := scene.Flex(scene.Horizontal, 0)
	pagerRow.SetCrossAlign(scene.CrossCenter)
	pagerRow.Add(ctx.Build(a.ovPager))
	content.Add(pagerRow)
}

// ── 订单管理页 ───────────────────────────────────────────────────────

func (a *appRoot) buildOrders(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	filters := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	filters.Add(ctx.Build((&widgets.Label{Text: "状态筛选", Color: th.Color.TextMuted})))
	filters.Add(ctx.Build(a.orderFilter))
	filters.Add(ctx.Build(a.chkToday))
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlex(1, scene.FlexTight)
	filters.Add(sp)
	filters.Add(ctx.Build(a.batchShipBtn))
	content.Add(filters)
	content.Add(ctx.Build(a.orderTabs))
	content.Add(sectionCard(ctx, "订单流程", a.orderSteps))
}

// ── 客户中心页 ───────────────────────────────────────────────────────

func (a *appRoot) buildCustomers(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	bar := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	bar.Add(ctx.Build(a.custSeg))
	bar.Add(ctx.Build(a.custSearch))
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlex(1, scene.FlexTight)
	bar.Add(sp)
	bar.Add(ctx.Build((&widgets.Label{Text: "整体满意度", Color: th.Color.TextMuted})))
	bar.Add(ctx.Build(a.custRate))
	content.Add(bar)

	content.Add(statRow(ctx,
		statData{"客户总数", 8620, true},
		statData{"活跃客户", 3120, true},
		statData{"沉睡客户", 980, false},
		statData{"平均客单价(元)", 268, true},
	))

	customers := []struct {
		name, phone, level, city string
		orders                   int
	}{
		{"张伟", "138****2210", "钻石", "上海", 128},
		{"李娜", "139****8801", "黄金", "北京", 76},
		{"王强", "137****4522", "白银", "广州", 41},
		{"赵敏", "136****9930", "钻石", "深圳", 152},
		{"孙悦", "135****1187", "普通", "杭州", 12},
	}
	col := scene.Flex(scene.Vertical, 10).SetCrossAlign(scene.CrossStretch)
	for i, c := range customers {
		row := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Border: scene.Stroke(th.Color.Border, 1), Radius: th.Radius.Base})
		row.SetPadding(geom.InLTRB(16, 12, 16, 12))
		line := scene.Flex(scene.Horizontal, 16).SetCrossAlign(scene.CrossCenter)
		line.Add(ctx.Build((&widgets.Avatar{Text: string([]rune(c.name)[0]), Size: 36, Color: th.Color.Primary})))
		nameCol := scene.Flex(scene.Vertical, 2)
		nameCol.Add(ctx.Build((&widgets.Label{Text: c.name, Color: th.Color.Text})))
		nameCol.Add(ctx.Build((&widgets.Label{Text: c.phone + " · " + c.city, Size: th.Font.SizeSM, Color: th.Color.TextFaint})))
		line.Add(nameCol)
		sp := scene.Box(scene.BoxSpec{})
		sp.SetFlex(1, scene.FlexTight)
		line.Add(sp)
		preset := "default"
		switch c.level {
		case "钻石":
			preset = "processing"
		case "黄金":
			preset = "warning"
		case "白银":
			preset = "success"
		}
		line.Add(ctx.Build((&widgets.Tag{Text: c.level, Preset: preset})))
		line.Add(ctx.Build((&widgets.Label{Text: fmt.Sprintf("累计 %d 单", c.orders), Color: th.Color.TextMuted})))
		line.Add(ctx.Build(a.custDetailBtn[i]))
		row.Add(line)
		col.Add(row)
	}
	content.Add(col)
	content.Add(ctx.Build((&widgets.Label{Text: "客户活跃度分布", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(sectionCard(ctx, "", nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
		return ctx.Build((&chart.PieChart{
			Values: []float64{3120, 4520, 980}, Labels: []string{"活跃", "普通", "沉睡"},
			Width: 520, Height: 240, Donut: true,
		}))

	})))
}

// ── 商品库页 ─────────────────────────────────────────────────────────

func (a *appRoot) buildGoods(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	row := scene.Flex(scene.Horizontal, 24).SetCrossAlign(scene.CrossStart)
	// 左栏：纵向 Flex（Box 是叠放布局，标题与树会重叠——此前商品分类标题
	// 压在菜单上、子项点不到就是这条）。
	left := scene.Flex(scene.Vertical, 8)
	left.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Border: scene.Stroke(th.Color.Border, 1), Radius: th.Radius.Base})
	left.SetPadding(geom.InLTRB(12, 12, 12, 12))
	left.SetWidth(280)
	left.SetCrossAlign(scene.CrossStart)
	left.Add(ctx.Build((&widgets.Label{Text: "商品分类", Color: th.Color.TextMuted})))
	left.Add(ctx.Build(a.goodsTree))
	row.Add(left)

	right := scene.Flex(scene.Vertical, 14)
	right.SetFlex(1, scene.FlexTight)
	top := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	top.Add(ctx.Build((&widgets.Label{Text: "所属分类", Color: th.Color.TextMuted})))
	top.Add(ctx.Build(a.goodsSel))
	right.Add(top)
	right.Add(descCard(ctx))
	right.Add(ctx.Build((&widgets.Label{Text: "价格与库存", Size: th.Font.SizeLG, Color: th.Color.Text})))
	right.Add(ctx.Build((&widgets.Progress{Value: 0.82, Width: 520, ShowInfo: true})))
	right.Add(ctx.Build((&widgets.Progress{Value: 0.35, Width: 520, ShowInfo: true, Status: widgets.ProgressException})))
	right.Add(ctx.Build(a.editGoodsBtn))
	row.Add(right)
	content.Add(row)
}

// ── 内容运营页 ───────────────────────────────────────────────────────

func (a *appRoot) buildContent(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	content.Add(ctx.Build((&widgets.Alert{Type: widgets.AlertInfo, Message: "内容审核",
		Description: "3 条草稿待审核，审核通过后将自动发布到首页。", ShowIcon: alertShowIcon, Closable: true})))
	content.Add(ctx.Build(a.contentTabs))
	// 待办审核 = 内容审核队列（示例业务数据，演示 List + Tag 组合）。
	content.Add(ctx.Build((&widgets.Label{Text: "待办审核（内容审核队列）", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(sectionCard(ctx, "", widgets.NewList(
		widgets.ListItem{Key: "1", Widget: contentRow(ctx, "秋季新品海报", "设计部 · 2 小时前 · 待审核", "待审核", "warning")},
		widgets.ListItem{Key: "2", Widget: contentRow(ctx, "会员权益文案", "运营部 · 昨天 · 已通过", "已通过", "success")},
		widgets.ListItem{Key: "3", Widget: contentRow(ctx, "双十一预热视频", "市场部 · 3 天前 · 已驳回", "已驳回", "error")},
	)))
}

// ── 报表分析页 ───────────────────────────────────────────────────────

func (a *appRoot) buildReports(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	bar := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	bar.Add(ctx.Build(a.reportSeg))
	bar.Add(ctx.Build(a.reportDate))
	bar.Add(ctx.Build(a.reportCasc))
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlex(1, scene.FlexTight)
	bar.Add(sp)
	bar.Add(ctx.Build(a.genReportBtn))
	content.Add(bar)

	content.Add(statRow(ctx,
		statData{"销售额(万)", 892.3, true},
		statData{"订单量", 12846, true},
		statData{"退货率(%)", 2.1, false},
		statData{"毛利率(%)", 34.6, true},
	))

	charts := scene.Flex(scene.Horizontal, 16)
	charts.SetHeight(260)
	charts.Add(flexCard(ctx, "各渠道销售占比", nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
		return ctx.Build((&chart.PieChart{Values: []float64{42, 31, 18, 9},
			Labels: []string{"App", "网站", "小程序", "其它"}, Width: 380, Height: 200, Donut: true}))

	})))
	charts.Add(flexCard(ctx, "区域销售额", nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
		return ctx.Build((&chart.BarChart{Groups: [][]float64{{320, 260}, {210, 190}, {180, 150}, {120, 96}},
			Labels: []string{"华东", "华北", "华南", "西南"}, Width: 460, Height: 200}))

	})))
	content.Add(charts)

	content.Add(ctx.Build((&widgets.Label{Text: "关键指标达成", Size: th.Font.SizeLG, Color: th.Color.Text})))
	gaugeRow := scene.Flex(scene.Horizontal, 24).SetCrossAlign(scene.CrossCenter)
	for _, g := range []struct {
		label string
		v     float64
	}{{"销售目标", 0.78}, {"新增客户", 0.62}, {"复购率", 0.41}} {
		gaugeRow.Add(ctx.Build((&chart.Gauge{Value: g.v, Label: g.label, Width: 180, Height: 180})))
	}
	content.Add(gaugeRow)
}

// ── 系统设置页 ───────────────────────────────────────────────────────

func (a *appRoot) buildSettings(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 16)
	col.Add(formRow(ctx, "店铺名称", a.setName))
	col.Add(formRow(ctx, "默认仓库", a.setSel))
	col.Add(formRow(ctx, "开启库存预警", a.setSw))
	col.Add(formRow(ctx, "安全库存线", a.setNum))
	col.Add(formRow(ctx, "开店日期", a.setDate))
	col.Add(formRow(ctx, "主题色", a.setColor))
	card := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Border: scene.Stroke(th.Color.Border, 1), Radius: th.Radius.Base})
	card.SetPadding(geom.InLTRB(20, 20, 20, 20))
	card.Add(col)
	content.Add(card)

	content.Add(ctx.Build((&widgets.Label{Text: "本月目标完成度", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(ctx.Build((&widgets.Progress{Value: 0.68, ShowInfo: true, Width: 520})))
	content.Add(ctx.Build((&widgets.Progress{Value: 0.42, ShowInfo: true, Width: 520, Status: widgets.ProgressException})))
	content.Add(ctx.Build((&widgets.Alert{Type: widgets.AlertSuccess, Message: "配置已保存",
		Description: "所有更改将在下次保存后生效。", ShowIcon: alertShowIcon})))
}

// ── 权限成员页 ───────────────────────────────────────────────────────

func (a *appRoot) buildRoles(ctx *ui.BuildContext, content *scene.Node) {
	th := ctx.ThemeOr()
	content.Add(ctx.Build((&widgets.Label{Text: "成员分配", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(ctx.Build(a.roleTrans))
	content.Add(ctx.Build((&widgets.Label{Text: "角色说明", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(ctx.Build(a.roleColl))
	content.Add(ctx.Build((&widgets.Label{Text: "批量导入", Size: th.Font.SizeLG, Color: th.Color.Text})))
	content.Add(ctx.Build(a.roleUpload))
}

// ── 统计卡 / 图表 / 卡片 ─────────────────────────────────────────────

type statData struct {
	title string
	val   float64
	up    bool
}

// statRow 一行统计卡，每卡 flex 均分整行宽度。
//
// 显式行高：横向 flex 里若子卡片全部 flex>0，测量阶段权重子主轴记 0、
// 行高（crossMax）会算成 0，导致整行塌陷、卡片叠到下方内容上。给行一个
// 确定高度，卡片 FlexTight 再铺满它。
func statRow(ctx *ui.BuildContext, cards ...statData) *scene.Node {
	row := scene.Flex(scene.Horizontal, 16)
	row.SetHeight(120)
	for _, d := range cards {
		row.Add(statCard(ctx, d))
	}
	return row
}

func statCard(ctx *ui.BuildContext, d statData) *scene.Node {
	th := ctx.ThemeOr()
	st := widgets.NewStatistic(d.title, d.val)
	if d.val != float64(int64(d.val)) {
		st.Precision = 2
	}
	trendText := "↑ 12.5%"
	tagColor := th.Color.Success
	if !d.up {
		tagColor = th.Color.Danger
		trendText = "↓ 3.2%"
	}
	body := scene.Flex(scene.Vertical, 6)
	body.Add(ctx.Build(st))
	body.Add(ctx.Build((&widgets.Tag{Text: trendText, Color: tagColor})))
	card := &widgets.Card{Content: nodeWidget(func(*ui.BuildContext) *scene.Node { return body })}
	node := ctx.Build(card)
	node.SetFlex(1, scene.FlexTight)
	return node
}

// chartRow 图表行：柱状图 + 折线图两张卡 flex 均分整行宽。
func chartRow(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	bar := nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
		return ctx.Build((&chart.BarChart{Groups: [][]float64{
			{120, 96}, {168, 132}, {150, 120}, {210, 168}, {188, 150}, {240, 196},
		}, Labels: []string{"1月", "2月", "3月", "4月", "5月", "6月"}, Width: 460, Height: 200}))

	})
	line := nodeWidget(func(ctx *ui.BuildContext) *scene.Node {
		return ctx.Build((&chart.LineChart{Series: [][]float64{
			{40, 62, 55, 80, 72, 96, 88, 110, 102, 130, 118, 140},
		}, Width: 460, Height: 200, FillArea: true, ShowDots: true}))

	})
	barCard := &widgets.Card{
		Title:   widgets.Label{Text: "近 6 个月订单量", Color: th.Color.Text},
		Content: bar,
	}
	lineCard := &widgets.Card{
		Title:   widgets.Label{Text: "近 24 小时访问趋势", Color: th.Color.Text},
		Content: line,
	}
	barNode := ctx.Build(barCard)
	barNode.SetFlex(1, scene.FlexTight)
	lineNode := ctx.Build(lineCard)
	lineNode.SetFlex(1, scene.FlexTight)
	row := scene.Flex(scene.Horizontal, 16)
	row.SetHeight(260)
	row.Add(barNode)
	row.Add(lineNode)
	return row
}

// sectionCard 单卡包一个自绘/图表内容（标题可选）。
func sectionCard(ctx *ui.BuildContext, title string, body ui.Widget) *scene.Node {
	th := ctx.ThemeOr()
	var card *widgets.Card
	if title != "" {
		card = &widgets.Card{Title: widgets.Label{Text: title, Color: th.Color.Text}, Content: body}
	} else {
		card = &widgets.Card{Content: body}
	}
	return ctx.Build(card)
}

// flexCard 等分宽度的卡片（图表行用）。
func flexCard(ctx *ui.BuildContext, title string, body ui.Widget) *scene.Node {
	n := sectionCard(ctx, title, body)
	n.SetFlex(1, scene.FlexTight)
	return n
}

// ── 表格 / 树 / 描述 ─────────────────────────────────────────────────

func newOrderTable() *widgets.Table {
	cols := []widgets.TableColumn{
		{Title: "订单号", Mode: widgets.ColumnFixed, Width: 140, Sortable: true},
		{Title: "客户", Mode: widgets.ColumnFixed, Width: 100},
		{Title: "商品", Mode: widgets.ColumnFlex, Flex: 1, Min: 140, Max: 280},
		{Title: "数量", Mode: widgets.ColumnFixed, Width: 80, Align: scene.CenterRight},
		{Title: "金额", Mode: widgets.ColumnFixed, Width: 120, Align: scene.CenterRight, Sortable: true},
		{Title: "状态", Mode: widgets.ColumnFixed, Width: 100},
		{Title: "下单时间", Mode: widgets.ColumnFixed, Width: 160},
	}
	states := []string{"已完成", "待支付", "已发货", "已取消", "处理中"}
	goods := []string{"无线键盘", "机械鼠标", "显示器 27 寸", "USB-C 集线器", "降噪耳机", "人体工学椅", "固态硬盘 1T", "网络摄像头"}
	rows := make([][]any, 0, 40)
	for i := 0; i < 40; i++ {
		rows = append(rows, []any{
			fmt.Sprintf("NO2026%05d", 10001+i),
			fmt.Sprintf("客户%c", 'A'+i%20),
			goods[i%len(goods)],
			(i%9 + 1) * 2,
			fmt.Sprintf("¥%d.%02d", 120+i*37, i*7%100),
			states[i%len(states)],
			fmt.Sprintf("2026-11-%02d %02d:%02d", 1+i%27, 8+i%12, i*13%60),
		})
	}
	t := widgets.NewTable(cols, rows)
	t.Width = 1140
	t.Height = 32 + 40*30 + 8
	t.RowLabel = "order-row"
	return t
}

func newGoodsTree() *widgets.Tree {
	tree := widgets.NewTree([]widgets.TreeNode{
		{Key: "root", Label: "商品中心", Children: []widgets.TreeNode{
			{Key: "digital", Label: "数码", Children: []widgets.TreeNode{
				{Key: "kb", Label: "键盘"}, {Key: "mouse", Label: "鼠标"}, {Key: "monitor", Label: "显示器"},
			}},
			{Key: "home", Label: "家居", Children: []widgets.TreeNode{
				{Key: "chair", Label: "椅子"}, {Key: "desk", Label: "桌"}, {Key: "lamp", Label: "台灯"},
			}},
			{Key: "audio", Label: "音频", Children: []widgets.TreeNode{
				{Key: "earphone", Label: "耳机"}, {Key: "speaker", Label: "音箱"},
			}},
		}},
	})
	tree.Expanded = map[string]bool{"root": true, "digital": true}
	tree.Selected = "kb"
	return tree
}

func descCard(ctx *ui.BuildContext) *scene.Node {
	desc := widgets.NewDescriptions([]widgets.DescriptionItem{
		{Label: "商品名称", Content: "机械键盘 K870"},
		{Label: "SKU", Content: "KB-K870-BLK"},
		{Label: "分类", Content: "数码 / 键盘"},
		{Label: "库存", Content: "1,284"},
		{Label: "单价", Content: "¥399.00"},
		{Label: "状态", Content: "在售"},
	})
	desc.Title = "商品详情"
	desc.Bordered = true
	desc.Columns = 2
	return ctx.Build(desc)
}

func recentLog() ui.Widget {
	return widgets.NewTimeline([]widgets.TimelineItem{
		{Time: "2026-11-27 09:12", Text: "运营专员 创建订单 NO202610001", Color: widgets.TimelineBlue},
		{Time: "2026-11-27 09:30", Text: "客户 A 完成支付 ¥399.00", Color: widgets.TimelineGreen},
		{Time: "2026-11-27 10:05", Text: "仓库 出库发货，运单号 SF1234567890", Color: widgets.TimelineBlue},
		{Time: "2026-11-27 11:20", Text: "系统 检测到 6 个 SKU 库存预警", Color: widgets.TimelineRed},
		{Time: "2026-11-27 13:45", Text: "客户 A 确认签收", Color: widgets.TimelineGreen},
		{Time: "2026-11-27 14:10", Text: "运营专员 调整商品价格 ¥419.00", Color: widgets.TimelineGray},
	})
}

// bannerSlide 轮播页：自绘渐变底 + 居中标题（不依赖图片资源）。
func bannerSlide(ctx *ui.BuildContext, title, _ string) ui.Widget {
	th := ctx.ThemeOr()
	return nodeWidget(func(*ui.BuildContext) *scene.Node {
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg), Radius: th.Radius.LG})
		box.SetSize2(760, 220)
		lbl := ctx.Build((&widgets.Label{Text: title, Size: th.Font.SizeXL, Color: th.Color.Primary}))
		lbl.SetMargin(geom.InLTRB(32, 96, 0, 0))
		box.Add(lbl)
		return box
	})
}

// contentRow 内容审核行。
func contentRow(ctx *ui.BuildContext, title, meta, status, preset string) ui.Widget {
	th := ctx.ThemeOr()
	row := scene.Flex(scene.Horizontal, 16).SetCrossAlign(scene.CrossCenter)
	row.Add(ctx.Build((&widgets.Icon{Name: "file-text", Size: 20, Color: th.Color.TextMuted})))
	col := scene.Flex(scene.Vertical, 2)
	col.Add(ctx.Build((&widgets.Label{Text: title, Color: th.Color.Text})))
	col.Add(ctx.Build((&widgets.Label{Text: meta, Size: th.Font.SizeSM, Color: th.Color.TextFaint})))
	row.Add(col)
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlex(1, scene.FlexTight)
	row.Add(sp)
	row.Add(ctx.Build((&widgets.Tag{Text: status, Preset: preset})))
	return nodeW{row}
}

func formRow(ctx *ui.BuildContext, label string, w ui.Widget) *scene.Node {
	row := scene.Flex(scene.Horizontal, 12).SetCrossAlign(scene.CrossCenter)
	lbl := scene.Box(scene.BoxSpec{})
	lbl.SetWidth(120)
	lbl.Add(ctx.Build((&widgets.Label{Text: label, Color: ctx.ThemeOr().Color.Text})))
	row.Add(lbl)
	row.Add(ctx.Build(w))
	return row
}

// ── 工具 ─────────────────────────────────────────────────────────────

type nodeWidget func(*ui.BuildContext) *scene.Node

func (w nodeWidget) Build(ctx *ui.BuildContext) *scene.Node { return w(ctx) }

// nodeW 把已构建好的节点包成 ui.Widget（复用现成子树，不重复 Build）。
type nodeW struct{ n *scene.Node }

func (w nodeW) Build(*ui.BuildContext) *scene.Node { return w.n }
