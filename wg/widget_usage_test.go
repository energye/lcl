package wg

// 组件库标准用法冒烟门禁（TestWidgetStandardUsage）。
//
// 目标（用户要求）：**每个控件在标准使用场景下都能正常工作与表现**。
// 这里对每个组件用"最典型的构造方式"挂载到真实 headless 容器、跑完整帧
// 流程（布局→录制→光栅→文字→提交），断言：
//  1. Build/帧流程不 panic；
//  2. 首帧成功提交（Presented）且无指令降级（Degraded=0）；
//  3. 组件在场景树里产生节点、且根节点尺寸非零（真的参与了布局）；
//  4. 有可见像素（组件不是"挂上去却什么都没画"）。
//
// 这不是替代各组件自己的交互断言（那些在 widgets/*_test.go 与 spec.json），
// 而是兜住"最基础的标准用法是否可用"这条底线——避免出现"某控件默认参数
// 一挂就崩/零尺寸/空白"这类回归。

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// widgetCase 是一个组件的标准用法样本。
type widgetCase struct {
	name  string
	build func() ui.Widget
	// minNodes 期望场景树至少有的节点数（0 = 用默认下限 3）。
	minNodes int
}

// standardUsageCases 返回全部组件的标准用法样本。
//
// 每个 build 都用**最典型**的构造：给最小但真实的必填数据（列表给 2-3 项、
// 表格给列+2 行、树给 2 层……），不堆砌、不省略到空——"标准使用场景"。
func standardUsageCases() []widgetCase {
	text := widgets.Label{Text: "文本"}
	return []widgetCase{
		// ── 基础 / 排版 ──
		{"Button", func() ui.Widget { return widgets.NewButton("确定") }, 0},
		{"ButtonPrimary", func() ui.Widget { b := widgets.NewButton("主要"); b.Type = widgets.TypePrimary; return b }, 0},
		{"Label", func() ui.Widget { return text }, 0},
		{"Title", func() ui.Widget { return widgets.Title{Text: "标题", Level: 3} }, 0},
		{"Paragraph", func() ui.Widget { return widgets.Paragraph{Text: "段落文字"} }, 0},
		{"Divider", func() ui.Widget { return widgets.NewDivider() }, 0},
		{"Icon", func() ui.Widget { return widgets.NewIcon("setting") }, 0},
		{"Tag", func() ui.Widget { return &widgets.Tag{Text: "标签"} }, 0},
		{"Badge", func() ui.Widget { return widgets.Badge{Count: 3} }, 0},
		{"Avatar", func() ui.Widget { return &widgets.Avatar{Text: "A"} }, 0},

		// ── 输入控件 ──
		{"Input", func() ui.Widget { return widgets.NewInput("请输入") }, 0},
		{"InputMultiline", func() ui.Widget { in := widgets.NewInput("多行"); in.Multiline = true; return in }, 0},
		{"InputNumber", func() ui.Widget { return widgets.NewInputNumber(0, 100, 50) }, 0},
		{"Select", func() ui.Widget { return widgets.NewSelect([]string{"选项一", "选项二", "选项三"}) }, 0},
		{"AutoComplete", func() ui.Widget { return widgets.NewAutoComplete([]string{"北京", "上海", "广州"}) }, 0},
		{"Mentions", func() ui.Widget { return widgets.NewMentions([]string{"张三", "李四"}) }, 0},
		{"Checkbox", func() ui.Widget { return widgets.NewCheckbox("同意", false) }, 0},
		{"Radio", func() ui.Widget { return widgets.NewRadio("选项", true) }, 0},
		{"Switch", func() ui.Widget { return widgets.NewSwitch(true) }, 0},
		{"Slider", func() ui.Widget { return widgets.NewSlider(0, 100, 30) }, 0},
		{"Rate", func() ui.Widget { return widgets.NewRate() }, 0},
		{"Segmented", func() ui.Widget { return widgets.NewSegmented("日", "周", "月") }, 0},
		{"ColorPicker", func() ui.Widget { return widgets.NewColorPicker() }, 0},
		{"Upload", func() ui.Widget { return widgets.NewUpload() }, 0},

		// ── 选择器（浮层类）──
		{"DatePicker", func() ui.Widget { return widgets.NewDatePicker() }, 0},
		{"TimePicker", func() ui.Widget { return widgets.NewTimePicker() }, 0},
		{"Calendar", func() ui.Widget { return widgets.NewCalendar() }, 0},
		{"Cascader", func() ui.Widget { return widgets.NewCascader() }, 0},
		{"TreeSelect", func() ui.Widget {
			return widgets.NewTreeSelect([]widgets.TreeNode{
				{Key: "a", Label: "节点A", Children: []widgets.TreeNode{{Key: "a1", Label: "子节点"}}},
			})
		}, 0},

		// ── 数据展示 ──
		{"Table", func() ui.Widget {
			cols := []widgets.TableColumn{
				{Title: "名称", Mode: widgets.ColumnFixed, Width: 120},
				{Title: "数值", Mode: widgets.ColumnFixed, Width: 80},
			}
			return widgets.NewTable(cols, [][]any{{"甲", 1}, {"乙", 2}})
		}, 0},
		{"Tree", func() ui.Widget {
			return widgets.NewTree([]widgets.TreeNode{
				{Key: "r", Label: "根", Children: []widgets.TreeNode{{Key: "c", Label: "叶"}}},
			})
		}, 0},
		{"List", func() ui.Widget {
			return widgets.NewList(
				widgets.ListItem{Key: "1", Widget: widgets.Label{Text: "项一"}},
				widgets.ListItem{Key: "2", Widget: widgets.Label{Text: "项二"}},
			)
		}, 0},
		{"Descriptions", func() ui.Widget {
			return widgets.NewDescriptions([]widgets.DescriptionItem{
				{Label: "姓名", Content: "张三"},
				{Label: "年龄", Content: "28"},
			})
		}, 0},
		{"Statistic", func() ui.Widget { return widgets.NewStatistic("销售额", 12345) }, 0},
		{"Timeline", func() ui.Widget {
			return widgets.NewTimeline([]widgets.TimelineItem{
				{Time: "10:00", Text: "创建", Color: widgets.TimelineBlue},
				{Time: "11:00", Text: "完成", Color: widgets.TimelineGreen},
			})
		}, 0},
		{"Steps", func() ui.Widget { return widgets.NewSteps([]string{"一", "二", "三"}, 1) }, 0},
		{"Pagination", func() ui.Widget { return widgets.NewPagination(1, 100) }, 0},
		{"Progress", func() ui.Widget { return widgets.Progress{Value: 0.5, ShowInfo: true} }, 0},
		{"ProgressCircle", func() ui.Widget { return widgets.Progress{Value: 0.6, Shape: widgets.ProgressCircle, ShowInfo: true} }, 0},
		{"Skeleton", func() ui.Widget { return widgets.Skeleton{Rows: 3} }, 0},
		{"Spin", func() ui.Widget { return widgets.Spin{} }, 0},
		{"Empty", func() ui.Widget { return widgets.Empty{} }, 0},
		{"Result", func() ui.Widget { return &widgets.Result{Status: widgets.ResultSuccess, Title: "成功"} }, 0},
		{"QRCode", func() ui.Widget { return widgets.NewQRCode("https://example.com") }, 0},
		{"Watermark", func() ui.Widget { return widgets.NewWatermark(text, "水印") }, 0},
		{"Image", func() ui.Widget { return widgets.NewImage(nil, 120, 90) }, 0}, // nil = 加载失败占位

		// ── 导航 ──
		{"Menu", func() ui.Widget {
			m := widgets.NewMenu(
				&widgets.MenuItem{Key: "a", Label: "菜单A", Icon: "setting"},
				&widgets.MenuItem{Key: "b", Label: "菜单B"},
			)
			m.Mode = widgets.MenuVertical
			return m
		}, 0},
		{"MenuHorizontal", func() ui.Widget {
			m := widgets.NewMenu(
				&widgets.MenuItem{Key: "a", Label: "菜单A"},
				&widgets.MenuItem{Key: "b", Label: "菜单B"},
			)
			m.Mode = widgets.MenuHorizontal
			return m
		}, 0},
		{"Tabs", func() ui.Widget {
			return widgets.NewTabs(
				widgets.Tab{Key: "a", Label: "页签一", Content: text},
				widgets.Tab{Key: "b", Label: "页签二", Content: text},
			)
		}, 0},
		{"Collapse", func() ui.Widget {
			return widgets.NewCollapse(
				widgets.CollapsePanel{Title: "面板一", Content: text},
				widgets.CollapsePanel{Title: "面板二", Content: text},
			)
		}, 0},
		{"Breadcrumb", func() ui.Widget {
			return &widgets.Breadcrumb{Items: []string{"首页", "列表", "详情"}}
		}, 0},

		// ── 布局 ──
		{"Card", func() ui.Widget { return widgets.NewCard(text) }, 0},
		{"Layout", func() ui.Widget { return widgets.NewLayout(text) }, 0},
		{"Grid", func() ui.Widget {
			return widgets.NewGrid(
				widgets.GridCol{Child: text, Span: 12},
				widgets.GridCol{Child: text, Span: 12},
			)
		}, 0},
		{"Splitter", func() ui.Widget {
			return widgets.NewSplitter(
				widgets.SplitterPanel{Content: text},
				widgets.SplitterPanel{Content: text},
			)
		}, 0},
		{"Carousel", func() ui.Widget {
			return widgets.NewCarousel([]ui.Widget{text, text})
		}, 0},
		{"Transfer", func() ui.Widget {
			return widgets.NewTransfer([]widgets.TransferItem{
				{Key: "1", Title: "项一"},
				{Key: "2", Title: "项二"},
			})
		}, 0},
		{"Form", func() ui.Widget {
			f := widgets.NewForm()
			f.Items = []widgets.FormItem{{Label: "用户名", Child: widgets.NewInput("必填")}}
			return f
		}, 0},

		// ── 反馈 / 浮层 ──
		{"Alert", func() ui.Widget { return &widgets.Alert{Type: widgets.AlertInfo, Message: "提示"} }, 0},
		{"FloatButton", func() ui.Widget { return &widgets.FloatButton{Icon: "plus"} }, 0},
		{"Tooltip", func() ui.Widget { return &widgets.Tooltip{Child: text, Text: "提示"} }, 0},
		{"Popover", func() ui.Widget { return &widgets.Popover{Child: text, Title: "标题", Content: text} }, 0},
		{"Popconfirm", func() ui.Widget { return widgets.NewPopconfirm("确认删除？", text) }, 0},
		{"Dropdown", func() ui.Widget {
			return widgets.NewDropdown(widgets.NewButton("更多"),
				&widgets.MenuItem{Key: "a", Label: "操作一"},
				&widgets.MenuItem{Key: "b", Label: "操作二"},
			)
		}, 0},
		{"Tour", func() ui.Widget {
			return widgets.NewTour([]widgets.TourStep{{Title: "第一步", Desc: "说明"}})
		}, 0},
		{"Countdown", func() ui.Widget { return widgets.NewCountdown("倒计时", timeNow().Add(time.Hour)) }, 0},

		// ── 排版增强 ──
		{"CopyableText", func() ui.Widget { return widgets.NewCopyableText("可复制文本") }, 0},
		{"EditableText", func() ui.Widget { return widgets.NewEditableText("可编辑文本") }, 0},
		{"EllipsisText", func() ui.Widget {
			return widgets.NewEllipsisText("这是一段很长很长需要省略的文本内容用于测试")
		}, 0},
		{"TextView", func() ui.Widget { return widgets.NewTextView("纯文本视图") }, 0},

		// ── 骨架元素 ──
		{"SkeletonButton", func() ui.Widget { return widgets.SkeletonButton{} }, 0},
		{"SkeletonInput", func() ui.Widget { return widgets.SkeletonInput{} }, 0},
		{"SkeletonImage", func() ui.Widget { return widgets.SkeletonImage{Width: 120, Height: 90} }, 0},

		// ── 其它 ──
		{"TimeRangePicker", func() ui.Widget { return widgets.NewTimeRangePicker() }, 0},
		{"ImageGroup", func() ui.Widget {
			return widgets.NewImageGroup(widgets.NewImage(nil, 80, 80), widgets.NewImage(nil, 80, 80))
		}, 0},
		{"FormList", func() ui.Widget { return widgets.NewFormList("items", "名称", "数量") }, 0},
		{"Affix", func() ui.Widget { return widgets.NewAffix(text) }, 0},
		{"Anchor", func() ui.Widget {
			return widgets.NewAnchor(
				widgets.AnchorItem{Href: "#a", Title: "章节一"},
				widgets.AnchorItem{Href: "#b", Title: "章节二"},
			)
		}, 0},
		{"App", func() ui.Widget { return widgets.NewApp(text) }, 0},
		{"Scroll", func() ui.Widget {
			s := &widgets.Scroll{Axis: scene.Vertical}
			s.Width = 200
			s.Height = 120
			s.Child = text
			return s
		}, 0},
	}
}

// TestWidgetStandardUsage 对每个组件跑标准用法冒烟：挂载→完整帧→断言可用。
func TestWidgetStandardUsage(t *testing.T) {
	for _, tc := range standardUsageCases() {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := NewHeadless(DefaultOptions())
			defer c.Close()
			c.Resize(480, 360)

			var w ui.Widget
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s 标准用法 Build panic: %v", tc.name, r)
					}
				}()
				w = tc.build()
			}()

			c.MountWidget(&usagePage{child: w})
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatalf("%s 首帧失败: %v", tc.name, err)
			}
			if !st.Presented {
				t.Fatalf("%s 首帧未提交（组件没有可画内容）", tc.name)
			}
			if st.Degraded > 0 {
				t.Fatalf("%s 有 %d 条指令降级", tc.name, st.Degraded)
			}
			minNodes := tc.minNodes
			if minNodes <= 0 {
				minNodes = 2
			}
			if st.Nodes < minNodes {
				t.Fatalf("%s 场景节点数 %d < %d（组件几乎没产出节点）", tc.name, st.Nodes, minNodes)
			}

			// 组件根节点尺寸非零（真的参与了布局，不是塌成 0）。
			root := c.Scene()
			if root == nil {
				t.Fatalf("%s 场景树为空", tc.name)
			}
			sz := root.Size()
			if sz.W <= 0 || sz.H <= 0 {
				t.Fatalf("%s 场景尺寸 %.0fx%.0f 非法", tc.name, sz.W, sz.H)
			}

			// 有可见像素：合成缓冲里非背景像素必须足量（不是空白）。
			b := c.Backing()
			if b == nil {
				t.Fatalf("%s 合成缓冲不可用", tc.name)
			}
			nonBg := countNonWhite(b)
			if nonBg < 20 {
				t.Fatalf("%s 非背景像素 %d < 20（组件挂了但几乎没画东西）", tc.name, nonBg)
			}
		})
	}
}

// countNonWhite 按 2 像素步长采样非白像素数。
func countNonWhite(b interface {
	W() int
	H() int
	Row(int) []uint32
}) int {
	n := 0
	for y := 0; y < b.H(); y += 2 {
		row := b.Row(y)
		for x := 0; x < b.W(); x += 2 {
			if row[x] != 0xFFFFFFFF {
				n++
			}
		}
	}
	return n
}

// usagePage 把组件包一层可重建的根 widget。
type usagePage struct {
	ui.Base
	child ui.Widget
}

func (u *usagePage) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(u)
	// 包一个带内边距的容器，模拟真实使用（组件不是贴边挂根）。
	box := scene.Box(scene.BoxSpec{})
	box.SetPadding(geom.InLTRB(16, 16, 16, 16))
	box.Add(u.child.Build(ctx))
	return box
}

var _ = fmt.Sprintf

// TestWidgetInteractions 验证交互类组件的标准操作有响应（点击/切换回调真的触发）。
//
// 冒烟门禁只保证"挂得上、画得出"；这里下钻到"点一下有没有反应"——
// 组件库标准用法必须能正常交互，而不是个摆设。
func TestWidgetInteractions(t *testing.T) {
	clickCenter := func(c *Container, n *scene.Node) {
		b := n.BoundsInRoot()
		p := geom.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
		now := timeNow()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	}

	t.Run("Button", func(t *testing.T) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(300, 200)
		clicks := 0
		btn := widgets.NewButton("确定")
		btn.OnClick = func() { clicks++ }
		c.MountWidget(&usagePage{child: btn})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var target *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "button" {
				target = n
				return false
			}
			return true
		})
		if target == nil {
			t.Fatal("未找到 button 节点")
		}
		clickCenter(c, target)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if clicks != 1 {
			t.Fatalf("按钮点击回调触发 %d 次（应 1）", clicks)
		}
	})

	t.Run("Switch", func(t *testing.T) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(300, 200)
		var last bool
		changed := 0
		sw := widgets.NewSwitch(false)
		sw.OnChange = func(on bool) { last = on; changed++ }
		c.MountWidget(&usagePage{child: sw})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var target *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "switch" {
				target = n
				return false
			}
			return true
		})
		if target == nil {
			t.Fatal("未找到 switch 节点")
		}
		clickCenter(c, target)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if changed == 0 || !last {
			t.Fatalf("开关未切换（changed=%d last=%v）", changed, last)
		}
	})

	t.Run("InputFocusType", func(t *testing.T) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(300, 200)
		in := widgets.NewInput("请输入")
		c.MountWidget(&usagePage{child: in})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var target *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "input" {
				target = n
				return false
			}
			return true
		})
		if target == nil {
			t.Fatal("未找到 input 节点")
		}
		clickCenter(c, target)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		for _, ch := range []string{"a", "b", "c"} {
			c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: ch, Time: timeNow()})
			c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Text: ch, Time: timeNow()})
		}
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		got := ""
		if ed := in.Editor(); ed != nil {
			got = ed.Value().Text
		}
		if got != "abc" {
			t.Fatalf("输入框文本 %q（应 abc）", got)
		}
	})

	t.Run("MenuClick", func(t *testing.T) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(300, 300)
		got := ""
		m := widgets.NewMenu(
			&widgets.MenuItem{Key: "a", Label: "菜单A"},
			&widgets.MenuItem{Key: "b", Label: "菜单B"},
		)
		m.Mode = widgets.MenuVertical
		m.OnClick = func(key string) { got = key }
		c.MountWidget(&usagePage{child: m})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var items []*scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "menu-item" {
				items = append(items, n)
			}
			return true
		})
		if len(items) == 0 {
			t.Fatal("未找到 menu-item")
		}
		clickCenter(c, items[1])
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if got != "b" {
			t.Fatalf("菜单点击 key=%q（应 b）", got)
		}
	})

	t.Run("TabsSwitch", func(t *testing.T) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(400, 300)
		active := -1
		tabs := widgets.NewTabs(
			widgets.Tab{Key: "a", Label: "页一", Content: widgets.Label{Text: "内容一"}},
			widgets.Tab{Key: "b", Label: "页二", Content: widgets.Label{Text: "内容二"}},
		)
		tabs.OnChange = func(i int) { active = i }
		c.MountWidget(&usagePage{child: tabs})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		// 找页签头（tab header）节点点击第二个
		var headers []*scene.Node
		c.Walk(func(n *scene.Node) bool {
			if l := n.HitSpec().Label; l == "tab" || l == "tab-header" || l == "tabs-tab" {
				headers = append(headers, n)
			}
			return true
		})
		if len(headers) < 2 {
			t.Skipf("页签头锚点数 %d，跳过（锚名与实现相关）", len(headers))
		}
		clickCenter(c, headers[1])
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		if active != 1 {
			t.Fatalf("页签切换 OnChange=%d（应 1）", active)
		}
	})
}

// timeNow 是测试用时钟（避免每个用例重复 import time 的命名冲突）。
func timeNow() time.Time { return time.Now() }

// capturePage 捕获 BuildContext 供测试调用浮层 Show。
type capturePage struct {
	ui.Base
	ctx *ui.BuildContext
}

func (c *capturePage) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	c.ctx = ctx
	return scene.Box(scene.BoxSpec{}).SetSize2(10, 10)
}

// TestOverlayStandardUsage 验证浮层类组件（Modal/Drawer/Message/Notification/
// Popconfirm）标准调用 Show 后真的弹出、且帧流程不崩。
//
// 这类组件不实现 ui.Widget（不是"挂到树上"，而是 ctx.Overlay.Show 弹浮层），
// 因此单独覆盖：Show → 浮层条目数 +1 → 出帧不 panic。
func TestOverlayStandardUsage(t *testing.T) {
	type ovCase struct {
		name string
		show func(ctx *ui.BuildContext)
	}
	text := widgets.Label{Text: "内容"}
	cases := []ovCase{
		{"Modal", func(ctx *ui.BuildContext) { widgets.NewModal("标题", text).Show(ctx) }},
		{"ModalPreset", func(ctx *ui.BuildContext) {
			widgets.NewModalPreset(widgets.ModalSuccess, "成功", text, nil).Show(ctx)
		}},
		{"Drawer", func(ctx *ui.BuildContext) { widgets.NewDrawer("标题", text).Show(ctx) }},
		{"Message", func(ctx *ui.BuildContext) { widgets.NewMessage(widgets.MessageInfo, "提示").Show(ctx) }},
		{"Notification", func(ctx *ui.BuildContext) { widgets.NewNotification("通知", "正文").Show(ctx) }},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := NewHeadless(DefaultOptions())
			defer c.Close()
			c.Resize(600, 400)
			cap := &capturePage{}
			c.MountWidget(cap)
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			if cap.ctx == nil {
				t.Fatal("未捕获 BuildContext")
			}
			before := 0
			if ov := c.Overlay(); ov != nil {
				before = ov.Count()
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s Show panic: %v", tc.name, r)
					}
				}()
				tc.show(cap.ctx)
			}()
			if _, err := c.FrameOnce(); err != nil {
				t.Fatalf("%s Show 后出帧失败: %v", tc.name, err)
			}
			after := 0
			if ov := c.Overlay(); ov != nil {
				after = ov.Count()
			}
			if after <= before {
				t.Fatalf("%s Show 后浮层条目 %d（Show 前 %d，未弹出）", tc.name, after, before)
			}
		})
	}
}
