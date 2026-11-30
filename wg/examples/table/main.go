package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var tbl *widgets.Table

func init() {
	cols := []widgets.TableColumn{
		{Title: "字段", Mode: widgets.ColumnAuto, Sortable: true},
		{Title: "类型", Mode: widgets.ColumnAuto},
		{Title: "主键", Mode: widgets.ColumnFixed, Width: 60},
		{Title: "说明", Mode: widgets.ColumnFlex, Flex: 1},
	}
	rows := [][]any{
		{"id", "INTEGER", "是", "主键"},
		{"name", "TEXT", "否", "名称"},
		{"created_at", "DATETIME", "否", "创建时间"},
		{"owner_id", "INTEGER", "否", "外键 → user.id"},
	}
	tbl = widgets.NewTable(cols, rows)
	tbl.Width, tbl.Height = 620, 180

	// tblPage 分页卡（ShowPagination）：23 行 × 每页 5 行（Pagination
	// 组件组合复用，Total=总条目数语义）。
	pcols := []widgets.TableColumn{
		{Title: "序号", Mode: widgets.ColumnFixed, Width: 60},
		{Title: "字段", Mode: widgets.ColumnAuto}, // 不 Sortable：table-sort 锚与四列混排卡撞车
		{Title: "说明", Mode: widgets.ColumnFlex, Flex: 1},
	}
	var prows [][]any
	for i := 1; i <= 23; i++ {
		prows = append(prows, []any{i, fmt.Sprintf("field_%02d", i), "第 " + fmt.Sprintf("%02d", i) + " 个字段"})
	}
	tblPage = widgets.NewTable(pcols, prows)
	tblPage.Width, tblPage.Height = 620, 180
	tblPage.ShowPagination = true
	tblPage.PageSize = 5

	// tblFilter 筛选卡（Filters）：类型列筛选（Dropdown 组合复用弹选项）。
	// 数据独立（filter_a… 前缀——text 锚全页唯一，过滤断言不被其他卡撞）。
	fcols2 := []widgets.TableColumn{
		{Title: "字段", Mode: widgets.ColumnAuto},
		{Title: "类型", Mode: widgets.ColumnAuto, Filters: []string{"INTEGER", "TEXT", "DATETIME"}},
		{Title: "说明", Mode: widgets.ColumnFlex, Flex: 1},
	}
	frows2 := [][]any{
		{"filter_id", "INTEGER", "整数列"},
		{"filter_name", "TEXT", "文本列"},
		{"filter_created", "DATETIME", "时间列"},
		{"filter_owner", "INTEGER", "外键列"},
	}
	tblFilter = widgets.NewTable(fcols2, frows2)
	tblFilter.Width, tblFilter.Height = 620, 180

	// tblFreeze 固定列卡：列总宽 900 > 视口 620 → 横向滚动，
	// 左两列 Fixed="left" + 右一列 Fixed="right" 同时冻结（antd fixed
	// 双侧形态；右冻结叠层贴视口右缘不随滚动）。
	fcols := []widgets.TableColumn{
		{Title: "字段", Mode: widgets.ColumnAuto, Fixed: "left"},
		{Title: "主键", Mode: widgets.ColumnFixed, Width: 70, Fixed: "left"},
		{Title: "类型", Mode: widgets.ColumnFixed, Width: 110},
		{Title: "默认值", Mode: widgets.ColumnFixed, Width: 120},
		{Title: "说明", Mode: widgets.ColumnFixed, Width: 200},
		{Title: "操作", Mode: widgets.ColumnFixed, Width: 120, Fixed: "right"},
	}
	var frows [][]any
	for _, r := range rows {
		frows = append(frows, []any{r[0], r[2], r[1], "—", "说明 " + r[0].(string), "操作"})
	}
	tblFreeze = widgets.NewTable(fcols, frows)
	tblFreeze.Width = 620
	tblFreeze.Height = 150
}

var (
	tblPage   *widgets.Table
	tblFilter *widgets.Table
	tblFreeze *widgets.Table
	tblRender *widgets.Table
	tblExpand *widgets.Table
	tblSpan   *widgets.Table
	tblRenderInited bool
	// tblEditBtns 是单元格渲染卡的逐行「编辑」按钮（按行号持久——
	// Build 闭包内新建会让 hover/pressed 随重建丢失，教训⑨）。
	tblEditBtns = map[int]*widgets.Button{}
)

// tblEditBtn 取（或惰性创建）行号对应的编辑按钮实例。
func tblEditBtn(row int) *widgets.Button {
	b := tblEditBtns[row]
	if b == nil {
		b = &widgets.Button{Text: "编辑", Type: widgets.TypeLink, Size: ui.SizeSmall}
		tblEditBtns[row] = b
	}
	return b
}

func init() {
	// 单元格渲染卡（antd render 组件级对应）：状态列 Tag、操作列链接。
	rcols := []widgets.TableColumn{
		{Title: "名称", Mode: widgets.ColumnAuto,
			// Formatter 与 Render 优先级验证：Render 非空时 Formatter 失效。
			Formatter: func(int, any) string { return "不应显示" },
			Render: func(row int, v any) ui.Widget {
				return &widgets.Label{Text: v.(string)}
			}},
		{Title: "状态", Mode: widgets.ColumnFixed, Width: 90,
			Render: func(row int, _ any) ui.Widget {
				if row%2 == 0 {
					return &widgets.Tag{Text: "已上线", Color: geom.RGBA(82, 196, 26)}
				}
				return &widgets.Tag{Text: "开发中", Color: geom.RGBA(250, 140, 22)}
			}},
		{Title: "操作", Mode: widgets.ColumnFixed, Width: 120,
			Render: func(row int, _ any) ui.Widget {
				return tblEditBtn(row)
			}},
	}
	tblRender = widgets.NewTable(rcols, [][]any{
		{"用户表", 0}, {"订单表", 1}, {"商品表", 0},
	})
	tblRender.Width = 360
	tblRender.Height = 110
	_ = tblRenderInited

	// 展开行卡（antd expandable）：DefaultExpandRows 初始展开首行；
	// 图标点击切换，展开内容为说明文本组合。
	ecols := []widgets.TableColumn{
		{Title: "名称", Mode: widgets.ColumnAuto},
		{Title: "状态", Mode: widgets.ColumnFixed, Width: 90},
		{Title: "说明", Mode: widgets.ColumnFlex, Flex: 1},
	}
	erows := [][]any{
		{"用户服务", "运行中", "核心账户服务"},
		{"订单服务", "运行中", "交易主链路"},
		{"报表服务", "已停止", "夜间批处理"},
	}
	tblExpand = widgets.NewTable(ecols, erows)
	tblExpand.Width, tblExpand.Height = 620, 170
	tblExpand.Expandable = widgets.TableExpandable{
		ExpandedRowRender: func(row int) ui.Widget {
			return &widgets.Column{Gap: 4, Children: []ui.Widget{
				&widgets.Label{Text: fmt.Sprintf("%s · 部署详情", erows[row][0]), Size: 12},
				&widgets.Label{Text: "实例 2 个 · 最近发布 2026-11-20 · 内存 512MB", Size: 12},
			}}
		},
		DefaultExpandRows: []int{0},
	}

	// 行列合并卡（antd onCell rowSpan/colSpan）：服务列行 0-1 同名
	// rowSpan=2 合并（跨行格白底覆盖被合并行）、span 0 格不渲染。
	scols := []widgets.TableColumn{
		{Title: "服务", Mode: widgets.ColumnAuto},
		{Title: "环境", Mode: widgets.ColumnFixed, Width: 110},
		{Title: "状态", Mode: widgets.ColumnFixed, Width: 90},
	}
	srows := [][]any{
		{"用户服务", "生产", "运行中"},
		{"用户服务", "预发", "运行中"},
		{"订单服务", "生产", "运行中"},
		{"报表服务", "生产", "已停止"},
	}
	tblSpan = widgets.NewTable(scols, srows)
	tblSpan.Width, tblSpan.Height = 620, 150
	tblSpan.CellSpan = func(row, col int) (rs, cs int) {
		if col == 0 && row == 0 {
			return 2, 1
		}
		if col == 0 && row == 1 {
			return 0, 0
		}
		return 1, 1
	}
}

func main() {
	launcher.Main(doc.Meta{
		ID: "table", Title: "Table 表格", Group: doc.GroupData,
		What: []string{
			"虚拟化表格：只构建可见区 ±Overscan 行的节点，十万行也不撑爆节点树",
			"列宽三档（Q9）：Auto 按内容 / Fixed 固定 / Flex 按权重分配",
			"点击可排序列的表头排序（稳定排序）；斑马纹 + 行选中",
			"展开行（antd expandable）：折叠图标/行点击展开内容行",
			"行列合并（antd onCell rowSpan/colSpan 直译）：CellSpan 按数据行声明跨度，0=格不渲染；排序/筛选后合并关系按数据行走（显示序错位与 antd 一致——如实标注）",
			"计划（M9）：固定列/列拖宽/行悬停/分页/筛选/自定义单元格渲染",
		},
		Demos: []doc.Demo{
			{Title: "分页表格", Note: "23 行 × 每页 5 行：底部分页器翻页（组合复用 Pagination）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tblPage
			}},
			{Title: "列筛选", Note: "类型列 Filters：漏斗图标点击弹选项菜单（组合复用 Dropdown）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tblFilter
			}},
			{Title: "固定列", Note: "列总宽 900>视口 620：横向滚动，左两列+右一列双侧冻结不随动（antd fixed left/right）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tblFreeze
			}},
			{Title: "四列混排", Note: "Auto+Fixed+Flex 三档列宽；点击「字段」表头排序", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tbl
			}},
			{Title: "单元格渲染", Note: "antd render 组件级对应：状态列 Tag 组合复用、操作列链接按钮；Render 优先于 Formatter", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tblRender
			}},
			{Title: "展开行", Note: "antd expandable 对应：首列折叠图标点击展开内容行（ExpandedRowRender），DefaultExpandRows 初始展开首行", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tblExpand
			}},
			{Title: "行列合并", Note: "antd onCell rowSpan/colSpan：服务列行 0-1 rowSpan=2 合并（跨行白底覆盖），span 0 格不渲染", Build: func(ctx *ui.BuildContext) ui.Widget {
				return tblSpan
			}},
		},
		API: []doc.APIRow{
			{Name: "NewTable", Type: "func(cols []TableColumn, rows [][]any) *Table", Desc: "构造"},
			{Name: "Columns", Type: "[]TableColumn", Desc: "列定义（Title/Mode/Width/Flex/Sortable/Align/Formatter）"},
			{Name: "Rows", Type: "[][]any", Desc: "行数据；单元格 any → 默认格式化为文本"},
			{Name: "CellSpan", Type: "func(row, col int) (rowSpan, colSpan int)", Desc: "行列合并（antd onCell 直译；0=该格不渲染被覆盖）"},
			{Name: "Width/Height", Type: "float32", Default: "640 / 240", Desc: "视口尺寸"},
			{Name: "RowHeight", Type: "float32", Default: "30", Desc: "行高"},
			{Name: "SortColumn/Asc", Type: "int / bool", Desc: "排序状态（点表头切换）"},
			{Name: "OnSort", Type: "func(col int, asc bool)", Desc: "排序回调"},
			{Name: "OnSelect", Type: "func(row int)", Desc: "行选中回调"},
			{Name: "Expandable", Type: "TableExpandable", Desc: "展开行（ExpandedRowRender/DefaultExpandRows/ExpandRowByClick/ExpandedRowHeight）"},
			{Name: "SetScrollOffset", Type: "func(v float32)", Desc: "滚动偏移（虚拟化唯一真相）"},
		},
	})
}
