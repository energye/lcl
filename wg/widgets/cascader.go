package widgets

// ── Cascader 级联选择（antd 5.29.3 现有 API 对齐）──────────────
//
// antd：<Cascader options value onChange placeholder showSearch multiple>
// 触发框 = Select 同源形态：184×32、内距 11、文字 14、占位 .25、
// 箭头 down 12 右 11；悬停边框 colorPrimaryHover、展开边框主色 +
// 2px 主色环（colorPrimaryOutline）、hover 显示清除钮；多选 tag
// 24 高/.06 底/4 圆角（0 4 0 8 内距、2 4 2 0 外边距），MaxTagCount
// 折叠 "+ N ..."。
//
// 面板 = 内容驱动的多列：列 min 111、高 180、内距 4、非末列 1px
// colorSplit 分隔；条目 32 高（padding 5 12、圆角 4），hover .04、
// 激活 #E6F4FF + 600 字重（官方激活是文字不变+浅底加粗，不是主色
// 文字）。单选打开时活动路径=当前值（官方 useActive 语义）。
//
// 多选（antd multiple）：行点击父级=只展开、叶子=勾选；复选框点击
// 整棵勾选；勾选态按 rc-tree conduction 传导（祖先全勾=勾/部分=半选），
// 回填按 SHOW_PARENT 去重（子级全选回落父路径）；tag 显示值路径末级
// label，× = 取消该路径整棵子树。
//
// showSearch：默认按路径任一 label 子串过滤（不区分大小写），单选只列
// 叶子、multiple 含父级，limit 50；结果行显示完整 label 链，命中段
// colorHighlight（#FF4D4F）高亮；选中后清搜索并关闭（multiple 不关）。
//
// 未实现（如实标注）：异步加载、changeOnSelect、expandTrigger=hover
// （默认 click）、键盘导航、禁用项/disableCheckbox、displayRender/
// optionRender、size/status/variant/placement、受控 searchValue、
// SHOW_CHILD、responsive maxTagCount、空态官方 Empty 插图（文本代替）。

import (
	"fmt"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// 面板尺寸令牌（antd 5.29.3 Cascader 组件 token + UMD 实测）。
const (
	cascaderDefaultW    = float32(184) // controlWidth
	cascaderHeight      = float32(32)  // controlHeight
	cascaderMenuMinW    = float32(111) // controlItemWidth
	cascaderMenuH       = float32(180) // dropdownHeight
	cascaderMenuPad     = float32(4)   // menuPadding paddingXXS
	cascaderItemH       = float32(32)  // optionPadding 5 + 行高 22 + 5
	cascaderItemPadX    = float32(12)  // paddingSM
	cascaderArrowSize   = float32(12)  // fontSizeIcon
	cascaderArrowRight  = float32(11)  // inputPaddingHorizontalBase（含边框在外的视觉右距）
	cascaderTextLeft    = float32(12)  // border 1 + padding 11
	cascaderTextReserve = float32(42)  // 左 12 + 右 12 + 箭位 18
	cascaderTagH        = float32(24)
	cascaderTagGap      = float32(4)
	cascaderEmptyH      = float32(99) // 官方空态实测外层高
	cascaderSearchLimit = 50
)

// cascaderKeySep 是路径键分隔符（官方 VALUE_SPLIT 语义：避免值里出现
// 常见分隔符时路径键碰撞）。
const cascaderKeySep = "\x1f"

// CascaderOption 级联选项（antd options 项）。
type CascaderOption struct {
	Value    string
	Label    string
	Children []*CascaderOption
}

// Cascader 是级联选择器。
type Cascader struct {
	controlBase
	Options     []*CascaderOption
	Value       []string // 选中路径（叶子链的 Value 链）
	Placeholder string
	Width       float32
	Disabled    bool
	Size        *ui.Size
	Variant     InputVariant
	Status      InputStatus
	OnChange    func(path []string)

	// ShowSearch 搜索框（antd showSearch）：触发框变输入框，输入按
	// 路径 label 过滤，搜索态扁平列表（显示完整路径）。
	ShowSearch bool
	// OnSearch 搜索内容变化回调（antd onSearch(search)）。
	OnSearch func(search string)
	// Filter 自定义过滤（antd showSearch.filter(inputValue, path)——
	// path 为完整路径；nil = 默认路径任意 label 含搜索子串（不区分大小写）。
	Filter func(inputValue string, path []*CascaderOption) bool

	// Multiple 多选（antd multiple）：面板项前嵌复选框显示勾选/半选态，
	// 父子勾选按 conduction 传导，回填 SHOW_PARENT 去重。
	Multiple bool
	// Values 多选值集合（antd value 形态 string[][]——每项完整路径链，
	// 父路径代表其全部子孙已选）。
	Values [][]string
	// MaxTagCount 触发框最多显示 tag 数，超出折叠 "+ N ..."（0=不限制；
	// antd maxTagCount 数值形态，tag 可换行增高）。
	MaxTagCount int
	// MaxTagCountResponsive 按可用宽度折叠（antd maxTagCount="responsive"）：
	// 单行显示能放下的 tag，其余折叠 "+ N ..."；优先于 MaxTagCount。
	MaxTagCountResponsive bool
	// OnValuesChange 多选值变化回调（antd onChange multiple 返回数组）。
	OnValuesChange func(paths [][]string)

	handle    overlay.Handle
	host      *overlay.Host
	panelOpen bool
	anchor    *scene.Node
	childNode *scene.Node
	// expandPath 面板打开期间的展开路径（每级下标；长度=已展开列数-1，
	// 末位可指向叶子——打开时按当前值预设）。
	expandPath []int
	// 搜索文本与池化输入框（跨 Build 持有，编辑态/焦点不丢）。
	search      string
	searchInput *Input
	// triggerHover 触发框悬停态（悬停边框/清除钮显隐；开态优先）。
	triggerHover bool
	triggerNode  *scene.Node
	clearNode    *scene.Node
	// 悬停状态（hover 视觉由 Build 状态驱动，只刷新所属槽位）。
	clearHover  bool
	tagXHover   string // tag × 悬停的 path key
	menuHover   string // 菜单项悬停的 path key
	checkHover  string // 复选框悬停的 path key
	searchHover string // 搜索行悬停的 path key
	// panelCtx 面板槽位上下文（refreshPanel 只重建浮层 Slot）。
	panelCtx      *ui.BuildContext
	lastPanelSize geom.Size
	// colScrolls 列滚动池（跨刷新保留滚动位置）。
	colScrolls []*Scroll
	// searchScroll 搜索列表滚动壳（与列分开，避免模式切换串位）。
	searchScroll *Scroll
	// tagXNodes 本轮 tag × 命中节点（组合触发框的 Capture 跳过它们）。
	tagXNodes []*scene.Node
}

// NewCascader 创建级联选择器（默认占位"请选择"）。
func NewCascader() *Cascader {
	return &Cascader{Placeholder: "请选择"}
}

// triggerWidth 触发框宽度（antd controlWidth 默认 184）。
func (c *Cascader) triggerWidth() float32 {
	if c.Width > 0 {
		return c.Width
	}
	return cascaderDefaultW
}

// cascaderPathKey 路径链唯一键（多选池化/集合判定标识）。
func cascaderPathKey(path []string) string {
	return strings.Join(path, cascaderKeySep)
}

// displayText 触发框显示文本：antd 默认 displayRender=Label 链 join
// （链对不上时兜底 Value join）。
func (c *Cascader) displayText() string {
	if len(c.Value) == 0 {
		return c.Placeholder
	}
	return c.labelsChain(c.Value)
}

// labelsChain 路径链的显示文本（label 链 " / " 分隔；断链兜底该级 Value）。
func (c *Cascader) labelsChain(path []string) string {
	labels := c.pathLabels(path)
	return strings.Join(labels, " / ")
}

// pathLabels 路径链各级 label（断链处用 Value 兜底）。
func (c *Cascader) pathLabels(path []string) []string {
	out := make([]string, 0, len(path))
	node := c.Options
	for _, v := range path {
		label := v
		next := []*CascaderOption(nil)
		for _, o := range node {
			if o.Value == v {
				label = o.Label
				next = o.Children
				break
			}
		}
		out = append(out, label)
		node = next
	}
	return out
}

// leafLabel 路径链的叶子显示 Label（混合组件语义：多选 tag 显示末级）。
func (c *Cascader) leafLabel(path []string) string {
	if len(path) == 0 {
		return ""
	}
	return c.pathLabels(path)[len(path)-1]
}

// valueIndexPath 当前 Value 的展开下标链（单选打开时活动路径=值路径）。
// 断链/越界即停止，叶子下标也计入（末列高亮用）。
func (c *Cascader) valueIndexPath() []int {
	return c.indexPathForValues(c.Value)
}

// indexPathForValues 任意值路径的展开下标链（断链/越界即停止）。
func (c *Cascader) indexPathForValues(values []string) []int {
	var idx []int
	node := c.Options
	for _, v := range values {
		found := -1
		for i, o := range node {
			if o.Value == v {
				found = i
				break
			}
		}
		if found < 0 {
			break
		}
		idx = append(idx, found)
		node = node[found].Children
	}
	return idx
}

// ellipsizeCascader 单行省略：超宽时截断并补 "…"（antd textEllipsis）。
func ellipsizeCascader(s string, f text.Font, maxW float32) string {
	if maxW <= 0 || text.Measure(s, f).W <= maxW {
		return s
	}
	const mark = "…"
	mw := text.Measure(mark, f).W
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if text.Measure(string(r), f).W+mw <= maxW {
			return string(r) + mark
		}
	}
	return mark
}

// Build 实现 ui.Widget：触发框。
func (c *Cascader) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(c)
	th := ctx.ThemeOr()
	if c.Multiple {
		if c.ShowSearch {
			return c.buildMultiSearchTrigger(ctx, th)
		}
		return c.buildMultiTrigger(ctx, th)
	}
	if c.ShowSearch {
		return c.buildSearchTrigger(ctx, th)
	}
	return c.buildSingleTrigger(ctx, th)
}

// buildSingleTrigger 单选触发框（Select 单行形态）。
func (c *Cascader) buildSingleTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	w := c.triggerWidth()
	h := ui.MetricsFor(th, widgetEffSize(c.Size)).Height
	_, n := formTriggerBox(th, c.Variant, c.Disabled, c.triggerHover, c.panelOpen, c.Status, w, h)

	display := c.displayText()
	picked := len(c.Value) > 0
	fg := th.Color.Text
	// 官方 quirk：开面板时已选文本转占位色（rc-select -open 规则）。
	if !picked || c.panelOpen {
		fg = th.Color.TextPlaceholder
	}
	arrowColor := th.Color.TextPlaceholder
	if c.Disabled {
		fg, arrowColor = th.Color.TextDisabled, th.Color.TextDisabled
	}
	font := ui.FontOf(th, ui.MetricsFor(th, widgetEffSize(c.Size)).Font)
	reserve := cascaderTextReserve
	arrowX := w - cascaderArrowRight - cascaderArrowSize
	if fb := c.formFeedbackNode(ctx); fb != nil {
		reserve += 23
		arrowX -= 23
		fb.SetStackPosition(geom.Pt(w-26, (h-14)/2))
		n.Add(fb)
	}
	shown := ellipsizeCascader(display, font, w-reserve)
	l := text.LayoutText(shown, font, text.Options{})
	// Src 保留全文（诊断/审计读数），Layout 用省略串（视觉 antd textEllipsis）。
	tv := scene.Text(scene.TextSpec{Src: display, Layout: l, Color: fg})
	tv.SetPositionKeepSize(true)
	tv.SetStackPosition(geom.Pt(cascaderTextLeft, (h-l.Size.H)/2))
	n.Add(tv)

	ic := ctx.Build((&Icon{Name: "down", Size: cascaderArrowSize, Color: arrowColor}))
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(arrowX, (h-cascaderArrowSize)/2))
	n.Add(ic)

	if picked && !c.Disabled {
		c.addClearIcon(ctx, th, n, w, h, c.triggerHover)
	} else {
		c.clearNode = nil
	}

	c.wireTrigger(ctx, n)
	c.triggerNode = n
	c.childNode = n
	return n
}

// triggerBoxSpec 触发框底板：悬停/开态边框（antd hover=colorPrimaryHover；
// 开=colorPrimary + 0 0 0 2px colorPrimaryOutline）。
func (c *Cascader) triggerBoxSpec(th *theme.Data) scene.BoxSpec {
	vb := formVariantBox(th, c.Variant, c.Disabled, c.triggerHover, c.panelOpen, c.Status)
	spec := vb.boxSpec()
	if c.panelOpen && c.Variant == InputOutlined && !c.Disabled {
		spec.Shadow = &scene.ShadowSpec{Spread: 2, Color: th.Color.ControlOutline}
	}
	return spec
}

// cascaderTriggerBox 触发框底板（Select 形态）。
func cascaderTriggerBox(th *theme.Data) scene.BoxSpec {
	return scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: th.Radius.Base,
	}
}

// layoutMultiTags 把 Values/MaxTagCount 的 tag 流铺进 container（位置相对
// 触发框），返回下一个可用槽位 x 与当前行 y、已用行数。tag × 节点登记
// 到 c.tagXNodes（组合触发框的 Capture 需要跳过它们）。
func (c *Cascader) layoutMultiTags(ctx *ui.BuildContext, th *theme.Data, container *scene.Node, w float32, font text.Font) (x, y float32, rows int) {
	// selector padding：1px 24px 1px 3px（UMD 实测）。tag 起点 x=4
	// （border 1 + padding 3），行高 = tag 24 + 上下 margin 2 = 28；
	// 首个 tag 顶 = border1 + padding1 + margin2 = 4。
	left := float32(4)
	y = 4
	x = left
	right := w - 25 // border 1 + padding 24
	place := func(node *scene.Node, px, py float32) {
		node.SetPositionKeepSize(true)
		node.SetStackPosition(geom.Pt(px, py))
		container.Add(node)
	}
	c.tagXNodes = c.tagXNodes[:0]
	// addTag 放置一个 tag/chip，返回其宽度；chip（"+ N ..."）的命中锚用
	// 独立被动标签 cascader-tag-more（点击穿透到触发框开合）。
	addTagNode := func(label string, removable bool, path []string, hitLabel string) float32 {
		lw := text.Measure(label, font).W
		tw := lw + 8 + 4
		if removable {
			tw += 10
		}
		if x+tw > right && x > left {
			x = left
			y += cascaderTagH + 2 + 2
			rows++
		}
		tag := scene.Box(scene.BoxSpec{
			Fill:   scene.Solid(th.Color.BgTextHover),
			Radius: th.Radius.SM,
		}).SetSize2(tw, cascaderTagH)
		cl := text.LayoutText(label, font, text.Options{})
		lbl := scene.Text(scene.TextSpec{Src: label, Layout: cl, Color: th.Color.Text})
		lbl.SetPositionKeepSize(true)
		lbl.SetStackPosition(geom.Pt(8, (cascaderTagH-cl.Size.H)/2))
		tag.Add(lbl)
		if removable {
			// tag × 自绘（10×10 叉，色 .45，hover .88——官方 remove 图标）。
			xHover := c.tagXHover == cascaderPathKey(path)
			var xNode *scene.Node
			xNode = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
				col := th.Color.Icon
				if xHover {
					col = th.Color.IconHover
				}
				p := render.NewPath()
				p.MoveTo(1.5, 1.5).LineTo(8.5, 8.5)
				p.MoveTo(8.5, 1.5).LineTo(1.5, 8.5)
				cv.StrokePath(p, render.Stroke(col, 1.2).WithCap(render.CapRound))
			}).SetSize2(10, 10)
			xNode.SetPositionKeepSize(true)
			xNode.SetStackPosition(geom.Pt(tw-14, (cascaderTagH-10)/2))
			xNode.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-tag-x", Cursor: scene.CursorPointer})
			removed := append([]string(nil), path...)
			xKey := cascaderPathKey(path)
			xNode.SetKey(c.instanceKey() + "|tagx|" + xKey)
			if ctx.Input != nil {
				ctx.Input.Set(xNode, input.Handler{
					Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						c.togglePath(ctx, removed)
						return true
					},
					Enter: func(*input.PointerEvent) {
						if c.tagXHover != xKey {
							c.tagXHover = xKey
							ctx.RefreshSlot()
						}
					},
					Leave: func(*input.PointerEvent) {
						if c.tagXHover == xKey {
							c.tagXHover = ""
							ctx.RefreshSlot()
						}
					},
				})
			}
			tag.Add(xNode)
			c.tagXNodes = append(c.tagXNodes, xNode)
		}
		// tag 本体**被动锚**（不拦截触发框点击——antd 点 tag 本体=开面板；
		// × 热区独立 opaque 可删；MaxTag 折叠块同被动——点它等同点触发框）。
		tag.SetHit(scene.HitSpec{Label: hitLabel})
		place(tag, x, y)
		x += tw + cascaderTagGap
		return tw
	}
	if c.MaxTagCountResponsive && len(c.Values) > 0 {
		// antd maxTagCount="responsive"：单行按可用宽度折叠（rc-overflow）。
		// 从全量开始收缩，直到 "前 k 个 tag + 折叠 chip" 放得下；tag 换行
		// 检查在预拟合后不会触发（每项宽度已计入）。
		avail := right - left
		type foldTag struct {
			label string
			path  []string
			w     float32
		}
		list := make([]foldTag, len(c.Values))
		for i, p := range c.Values {
			label := c.leafLabel(p)
			list[i] = foldTag{label: label, path: p, w: text.Measure(label, font).W + 8 + 4 + 10}
		}
		chipW := func(omitted int) float32 {
			return text.Measure(fmt.Sprintf("+ %d ...", omitted), font).W + 8 + 4
		}
		show := len(list)
		for show > 0 {
			used := float32(0)
			for i := 0; i < show; i++ {
				if i > 0 {
					used += cascaderTagGap
				}
				used += list[i].w
			}
			if show < len(list) {
				if show > 0 {
					used += cascaderTagGap
				}
				used += chipW(len(list) - show)
			}
			if used <= avail {
				break
			}
			show--
		}
		for i := 0; i < show; i++ {
			addTagNode(list[i].label, true, list[i].path, "cascader-tag")
		}
		if show < len(list) {
			addTagNode(fmt.Sprintf("+ %d ...", len(list)-show), false, nil, "cascader-tag-more")
		}
		return x, y, 1
	}
	shown, overflow := c.Values, 0
	if c.MaxTagCount > 0 && len(c.Values) > c.MaxTagCount {
		shown, overflow = c.Values[:c.MaxTagCount], len(c.Values)-c.MaxTagCount
	}
	if len(shown) > 0 {
		rows = 1
		for _, path := range shown {
			addTagNode(c.leafLabel(path), true, path, "cascader-tag")
		}
		if overflow > 0 {
			addTagNode(fmt.Sprintf("+ %d ...", overflow), false, nil, "cascader-tag-more")
		}
	}
	return x, y, rows
}

// buildMultiTrigger 多选触发框：可删除 tag 按宽度换行（Select 多选同款
// 视觉），MaxTagCount 超出折叠 "+ N ..."，tag × 即删；显示叶子 Label。
func (c *Cascader) buildMultiTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	w := c.triggerWidth()
	n := scene.Box(c.triggerBoxSpec(th))
	font := ui.FontOf(th, th.Font.SizeBase)
	_, _, rows := c.layoutMultiTags(ctx, th, n, w, font)
	hh := float32(rows*(int(cascaderTagH)+4)) + 4
	if hh < cascaderHeight {
		hh = cascaderHeight
	}
	if len(c.Values) == 0 {
		pl := text.LayoutText(c.Placeholder, font, text.Options{})
		pt := scene.Text(scene.TextSpec{Src: c.Placeholder, Layout: pl, Color: th.Color.TextPlaceholder})
		pt.SetPositionKeepSize(true)
		pt.SetStackPosition(geom.Pt(cascaderTextLeft, (hh-pl.Size.H)/2))
		n.Add(pt)
	}
	n.SetSize2(w, hh)
	ic := ctx.Build((&Icon{Name: "down", Size: cascaderArrowSize, Color: th.Color.TextPlaceholder}))
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(w-cascaderArrowRight-cascaderArrowSize, (hh-cascaderArrowSize)/2))
	n.Add(ic)
	if len(c.Values) > 0 {
		c.addClearIcon(ctx, th, n, w, hh, c.triggerHover)
	} else {
		c.clearNode = nil
	}
	c.wireTrigger(ctx, n)
	c.triggerNode = n
	c.childNode = n
	return n
}

// buildMultiSearchTrigger 多选 + showSearch 触发框（antd rc-select
// multiple+showSearch 组合形态）：tag 流 + 行内无边框搜索输入。
// 输入在 tag 层之下（tag × 命中优先），文本从 tag 末尾槽位开始。
func (c *Cascader) buildMultiSearchTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	w := c.triggerWidth()
	box := scene.Box(c.triggerBoxSpec(th))
	font := ui.FontOf(th, th.Font.SizeBase)
	tagLayer := scene.Stack()
	x, y, rows := c.layoutMultiTags(ctx, th, tagLayer, w, font)
	right := w - 25
	slotX, slotY := x, y
	if rows == 0 {
		slotX, slotY = 4, 4
	}
	const minInput = float32(40)
	if slotX+minInput > right {
		slotX = 4
		slotY += cascaderTagH + 4
	}
	inputW := right - slotX
	if inputW < minInput {
		inputW = minInput
	}
	hh := slotY + cascaderTagH + 4
	if hh < cascaderHeight {
		hh = cascaderHeight
	}
	if c.searchInput == nil {
		c.searchInput = &Input{HitLabel: "cascader-input"}
	}
	c.searchInput.Variant = InputBorderless
	ph := c.Placeholder
	if len(c.Values) > 0 {
		ph = ""
	}
	inW := inputW + 11 // 抵消 borderless 内部 11 左内距
	if c.searchInput.Placeholder != ph || c.searchInput.Value != c.search ||
		c.searchInput.Width != inW || c.searchInput.Height != cascaderTagH {
		c.searchInput.Placeholder = ph
		c.searchInput.Value = c.search
		c.searchInput.Width = inW
		c.searchInput.Height = cascaderTagH
		c.searchInput.MarkDirty()
	}
	var anchorNode *scene.Node
	c.searchInput.OnChanged = func(v string) {
		c.search = v
		if c.OnSearch != nil {
			c.OnSearch(v)
		}
		uiPost(ctx, func() {
			if c.panelOpen {
				c.refreshPanel()
			} else {
				c.openPanel(ctx, anchorNode, th)
			}
		})
	}
	inputNode := ctx.Build(c.searchInput)
	inputNode.SetPositionKeepSize(true)
	inputNode.SetStackPosition(geom.Pt(slotX-11, slotY))
	box.Add(inputNode) // 先加：位于 tag 层之下
	tagLayer.SetPositionKeepSize(true)
	tagLayer.SetStackPosition(geom.Pt(0, 0))
	tagLayer.SetSize2(w, hh)
	box.Add(tagLayer)
	box.SetSize2(w, hh)
	ic := ctx.Build((&Icon{Name: "down", Size: cascaderArrowSize, Color: th.Color.TextPlaceholder}))
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(w-cascaderArrowRight-cascaderArrowSize, (hh-cascaderArrowSize)/2))
	box.Add(ic)
	if len(c.Values) > 0 {
		c.addClearIcon(ctx, th, box, w, hh, c.triggerHover)
	} else {
		c.clearNode = nil
	}
	wrapper := scene.Stack(box)
	wrapper.SetSize2(w, hh)
	wrapper.SetHit(scene.HitSpec{Label: "cascader"})
	anchorNode = wrapper
	h := input.Handler{
		Capture: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			if c.clearNode != nil && c.clearNode.Visible() && c.clearNode.BoundsInRoot().Contains(ev.PosRoot) {
				return false
			}
			for _, x := range c.tagXNodes {
				if x.BoundsInRoot().Contains(ev.PosRoot) {
					return false
				}
			}
			c.searchInput.focusFor(ctx)
			if c.panelOpen {
				c.closePanel()
			} else {
				c.openPanel(ctx, wrapper, th)
			}
			return false
		},
		Enter: func(*input.PointerEvent) { c.setTriggerHover(ctx, true) },
		Leave: func(*input.PointerEvent) { c.setTriggerHover(ctx, false) },
	}
	c.attach(ctx, wrapper, h, false)
	c.triggerNode = box
	c.childNode = wrapper
	return wrapper
}

// buildSearchTrigger 搜索触发框：Input 承载（可编辑），down 图标贴右；
// 外层包装节点承接 hover 与"点击开合"（Capture 先于 Input 的目标回调）。
func (c *Cascader) buildSearchTrigger(ctx *ui.BuildContext, th *theme.Data) *scene.Node {
	w := c.triggerWidth()
	if c.searchInput == nil {
		c.searchInput = &Input{HitLabel: "cascader-input"}
	}
	ph := c.Placeholder
	if len(c.Value) > 0 {
		// 值文本由下方覆盖层绘制（官方选中项与搜索输入同区；关闭态
		// 选中项为正文色，开态转占位色），Input 自身不再显示占位。
		ph = ""
	}
	if c.searchInput.Placeholder != ph || c.searchInput.Value != c.search ||
		c.searchInput.Width != w || c.searchInput.Height != cascaderHeight {
		c.searchInput.Placeholder = ph
		c.searchInput.Value = c.search
		c.searchInput.Width = w
		c.searchInput.Height = cascaderHeight
		c.searchInput.MarkDirty()
	}
	c.searchInput.OnChanged = func(v string) {
		c.search = v
		if c.OnSearch != nil {
			c.OnSearch(v)
		}
		// 延迟到击键分发后（击键内直接改浮层扰动输入焦点）。
		uiPost(ctx, func() {
			if c.panelOpen {
				c.refreshPanel()
			} else {
				c.openPanel(ctx, c.anchor, th)
			}
		})
	}
	inputNode := ctx.Build(c.searchInput)
	wrapper := scene.Stack(inputNode)
	wrapper.SetSize2(w, cascaderHeight)
	wrapper.SetHit(scene.HitSpec{Label: "cascader"})

	// 已选值文本（搜索框为空时显示；官方选中项在搜索框下方同区）。
	if len(c.Value) > 0 && c.search == "" {
		font := ui.FontOf(th, th.Font.SizeBase)
		full := c.labelsChain(c.Value)
		shown := ellipsizeCascader(full, font, w-cascaderTextReserve)
		l := text.LayoutText(shown, font, text.Options{})
		col := th.Color.Text
		if c.panelOpen {
			col = th.Color.TextPlaceholder // 官方开态选中项转占位色
		}
		vt := scene.Text(scene.TextSpec{Src: full, Layout: l, Color: col})
		vt.SetPositionKeepSize(true)
		vt.SetStackPosition(geom.Pt(cascaderTextLeft, (cascaderHeight-l.Size.H)/2))
		vt.SetHit(scene.HitSpec{})
		wrapper.Add(vt)
	}

	ic := ctx.Build((&Icon{Name: "down", Size: cascaderArrowSize, Color: th.Color.TextPlaceholder}))
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(w-cascaderArrowRight-cascaderArrowSize, (cascaderHeight-cascaderArrowSize)/2))
	wrapper.Add(ic)
	if len(c.Value) > 0 {
		c.addClearIcon(ctx, th, wrapper, w, cascaderHeight, c.triggerHover)
	} else {
		c.clearNode = nil
	}

	h := input.Handler{
		Capture: func(ev *input.PointerEvent) bool {
			if !ev.Down() {
				return false
			}
			// 清除钮区域不参与开合（由清除钮自己的 Pointer 处理）。
			if c.clearNode != nil && c.clearNode.Visible() && c.clearNode.BoundsInRoot().Contains(ev.PosRoot) {
				return false
			}
			if c.panelOpen {
				c.closePanel()
			} else {
				c.openPanel(ctx, wrapper, th)
			}
			return false
		},
		Enter: func(*input.PointerEvent) { c.setTriggerHover(ctx, true) },
		Leave: func(*input.PointerEvent) { c.setTriggerHover(ctx, false) },
	}
	c.attach(ctx, wrapper, h, false)
	c.triggerNode = wrapper
	c.childNode = wrapper
	return wrapper
}

// wireTrigger 触发框交互（单选/多选盒）：点击开合 + 悬停态。
func (c *Cascader) wireTrigger(ctx *ui.BuildContext, n *scene.Node) {
	handler := input.Handler{
		Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() || c.Disabled {
				return false
			}
			if c.panelOpen {
				c.closePanel()
			} else {
				c.openPanel(ctx, n, c.themeOf(ctx))
			}
			return true
		},
		Enter: func(*input.PointerEvent) {
			if !c.Disabled {
				c.setTriggerHover(ctx, true)
			}
		},
		Leave: func(*input.PointerEvent) { c.setTriggerHover(ctx, false) },
	}
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader", Cursor: scene.CursorPointer, Disabled: c.Disabled})
	c.attach(ctx, n, handler, false)
}

// themeOf 取构建 ctx 的主题。
func (c *Cascader) themeOf(ctx *ui.BuildContext) *theme.Data {
	if ctx == nil {
		return theme.Default()
	}
	return ctx.ThemeOr()
}

// setTriggerHover 悬停态切换：状态驱动，重建本组件 Slot（边框 + 清除钮）。
func (c *Cascader) setTriggerHover(ctx *ui.BuildContext, hover bool) {
	if c.triggerHover == hover {
		return
	}
	c.triggerHover = hover
	ctx.RefreshSlot()
}

// addClearIcon 清除钮（CloseCircleFilled 近似：灰圆 + 白色叉，12×12，
// 右 11 覆盖箭头；触发框 hover 时显示；点击清空值，不开关面板）。
func (c *Cascader) addClearIcon(ctx *ui.BuildContext, th *theme.Data, parent *scene.Node, w, hgt float32, visible bool) {
	hover := c.clearHover
	icon := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		col := th.Color.TextPlaceholder
		if hover {
			col = th.Color.Icon
		}
		disc := render.NewPath()
		disc.AddCircle(6, 6, 6)
		cv.FillPath(disc, render.Fill(col))
		x := render.NewPath()
		x.MoveTo(3.7, 3.7).LineTo(8.3, 8.3)
		x.MoveTo(8.3, 3.7).LineTo(3.7, 8.3)
		cv.StrokePath(x, render.Stroke(th.Color.Surface, 1.2).WithCap(render.CapRound))
	}).SetSize2(cascaderArrowSize, cascaderArrowSize)
	icon.SetPositionKeepSize(true)
	clearX := w - cascaderArrowRight - cascaderArrowSize
	if c.hasFormFeedback() {
		clearX -= 20
	}
	icon.SetStackPosition(geom.Pt(clearX, (hgt-cascaderArrowSize)/2))
	icon.SetVisible(visible)
	icon.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-clear", Cursor: scene.CursorPointer})
	icon.SetKey(c.instanceKey() + "|clear")
	if ctx != nil && ctx.Input != nil {
		ctx.Input.Set(icon, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				c.clearHover = false
				c.clearValues(ctx)
				return true
			},
			Enter: func(*input.PointerEvent) {
				if !c.clearHover {
					c.clearHover = true
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.clearHover {
					c.clearHover = false
					ctx.RefreshSlot()
				}
			},
		})
	}
	parent.Add(icon)
	c.clearNode = icon
}

// clearValues 清空当前选择（单选 OnChange([])，多选 OnValuesChange([])）。
func (c *Cascader) clearValues(ctx *ui.BuildContext) {
	if c.Multiple {
		if len(c.Values) == 0 {
			return
		}
		c.Values = nil
		c.MarkDirty()
		if c.OnValuesChange != nil {
			c.OnValuesChange(nil)
		}
		c.formNotifyChange()
		if c.panelOpen {
			c.refreshPanel()
		}
		return
	}
	if len(c.Value) == 0 {
		return
	}
	c.Value = nil
	c.clearSearchText()
	c.MarkDirty()
	if c.OnChange != nil {
		c.OnChange(nil)
	}
	c.formNotifyChange()
	if c.panelOpen {
		c.refreshPanel()
	}
}

// Show 程序化打开面板（锚=最近构建的触发框节点；测试/自动化用）。
func (c *Cascader) Show(ctx *ui.BuildContext) {
	if c.childNode == nil || ctx == nil {
		return
	}
	c.openPanel(ctx, c.childNode, ctx.ThemeOr())
}

// IsOpen 返回面板是否打开。
func (c *Cascader) IsOpen() bool { return c.panelOpen }

// Close 关闭面板。
func (c *Cascader) Close() {
	if c.handle != 0 && c.host != nil {
		c.host.Close(c.handle)
	}
}

// openPanel 打开级联面板：单选活动路径=当前值；多选仅第一列。
func (c *Cascader) openPanel(ctx *ui.BuildContext, anchor *scene.Node, th *theme.Data) {
	if c.Disabled || c.handle != 0 || ctx == nil || ctx.Overlay == nil || anchor == nil {
		return
	}
	if !c.Multiple && !c.ShowSearch {
		c.expandPath = c.valueIndexPath()
	}
	c.host = ctx.Overlay
	panel, sz := c.buildPanel(ctx, th)
	root := scene.Stack().SetSize2(sz.W, sz.H)
	root.Add(panel)
	c.lastPanelSize = sz
	c.panelOpen = true
	c.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Offset:    geom.Pt(0, 4),
		Size:      sz,
		// KeepAnchor：点击触发框是"开合"而不是外部关闭（antd 触发区
		// 属于浮层交互域）；由触发框自己的 Pointer 决策。
		Dismiss: overlay.DismissOutsideClick | overlay.DismissOutsideKeepAnchor | overlay.DismissEsc | overlay.DismissAnchorGone,
		Tag:     "cascader",
		OnClose: func() {
			c.handle = 0
			c.panelOpen = false
			c.panelCtx = nil
			c.menuHover, c.checkHover, c.searchHover = "", "", ""
			if c.ShowSearch && c.search != "" {
				c.clearSearchText()
			}
			ctx.RefreshSlot()
		},
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			c.panelCtx = sc
			th := sc.ThemeOr()
			panel, sz := c.buildPanel(sc, th)
			c.lastPanelSize = sz
			root := scene.Stack().SetSize2(sz.W, sz.H)
			root.Add(panel)
			return root
		},
	})
	ctx.RefreshSlot()
}

// closePanel 关闭面板。
func (c *Cascader) closePanel() {
	if c.handle != 0 && c.host != nil {
		c.host.Close(c.handle)
		return
	}
	c.handle = 0
	c.panelOpen = false
}

// refreshPanel 刷新面板内容/尺寸（展开列、勾选、搜索过滤）：走浮层 Slot
// 同步重建（保留滚动位与焦点），不 close+reopen。
func (c *Cascader) refreshPanel() {
	if !c.panelOpen || c.handle == 0 || c.panelCtx == nil {
		return
	}
	c.panelCtx.RebuildSlotNow()
	if c.host != nil && c.lastPanelSize.W > 0 {
		c.host.SetSize(c.handle, c.lastPanelSize)
	}
}

// openDepth 当前展开列数（1=仅第一列；值路径/点击展开链）。
func (c *Cascader) openDepth() int {
	depth := 1
	node := c.Options
	for i, idx := range c.expandPath {
		if idx < 0 || idx >= len(node) {
			break
		}
		if len(node[idx].Children) == 0 {
			break
		}
		node = node[idx].Children
		depth = i + 2
	}
	return depth
}

// nodesAtDepth 返回第 d 列（0 起）的选项集合；越界返回 nil。
func (c *Cascader) nodesAtDepth(d int) []*CascaderOption {
	node := c.Options
	for i := 0; i < d && i < len(c.expandPath); i++ {
		idx := c.expandPath[i]
		if idx < 0 || idx >= len(node) || len(node[idx].Children) == 0 {
			return nil
		}
		node = node[idx].Children
	}
	return node
}

// pathPrefix 第 d 列第 i 项的完整路径 Value 链（expandPath 前缀+本项）。
func (c *Cascader) pathPrefix(d, i int, opt *CascaderOption) []string {
	path := make([]string, 0, d+1)
	node := c.Options
	for k := 0; k < d && k < len(c.expandPath); k++ {
		idx := c.expandPath[k]
		if idx < 0 || idx >= len(node) {
			break
		}
		path = append(path, node[idx].Value)
		node = node[idx].Children
	}
	return append(path, opt.Value)
}

// buildPanel 构建浮层内容：搜索态扁平列表 / 菜单列 / 空态。
func (c *Cascader) buildPanel(ctx *ui.BuildContext, th *theme.Data) (*scene.Node, geom.Size) {
	if c.ShowSearch && c.search != "" {
		return c.buildSearchPanel(ctx, th)
	}
	depth := c.openDepth()
	cols := make([][]*CascaderOption, 0, depth)
	for d := 0; d < depth; d++ {
		items := c.nodesAtDepth(d)
		if len(items) == 0 {
			break
		}
		cols = append(cols, items)
	}
	if len(cols) == 0 || len(cols[0]) == 0 {
		return c.buildEmptyPanel(th)
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	colW := make([]float32, len(cols))
	totalW := float32(0)
	for d, items := range cols {
		w := cascaderMenuMinW
		for _, opt := range items {
			// 条目内：左 12 + 右 12 + 展开图标 12 + 图标 margin 4；
			// 列外：menu padding 4×2。多选再加复选框 16 + margin 8。
			tw := text.Measure(opt.Label, font).W + cascaderItemPadX*2 + cascaderMenuPad*2
			if len(opt.Children) > 0 {
				tw += 16
			}
			if c.Multiple {
				tw += 24
			}
			if tw > w {
				w = tw
			}
		}
		colW[d] = w
		totalW += w
	}
	if len(cols) > 1 {
		totalW += float32(len(cols) - 1)
	}
	panel := scene.Flex(scene.Horizontal, 0)
	panel.SetBox(cascaderPanelBox(th))
	panel.SetSize2(totalW, cascaderMenuH)
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-panel"})
	// 勾选/半选集合每帧只传导一次（逐条目复用，避免 O(n²)）。
	var checkedSet, halfSet map[string]bool
	if c.Multiple {
		_, _, _, cond, _ := c.casState()
		checkedSet, halfSet = cond.checked, cond.half
	}
	for d, items := range cols {
		if d > 0 {
			sep := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Split)}).SetSize2(1, cascaderMenuH)
			sep.SetHit(scene.HitSpec{Label: "cascader-sep"})
			panel.Add(sep)
		}
		d, items := d, items
		menu := nodeFn(func(ctx *ui.BuildContext) *scene.Node {
			return c.buildMenu(ctx, th, d, items, colW[d], checkedSet, halfSet)
		})
		scNode := ctx.Build(c.columnScroll(d, colW[d], menu))
		scNode.SetHit(scene.HitSpec{Label: "cascader-col"})
		panel.Add(scNode)
	}
	return panel, geom.Sz(totalW, cascaderMenuH)
}

// panelBox 下拉底板（antd：无边框、radius LG、Elevation[1] 阴影）。
func cascaderPanelBox(th *theme.Data) scene.BoxSpec {
	spec := scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: th.Radius.LG}
	if len(th.Elevation) > 1 {
		e := th.Elevation[1]
		spec.Shadow = &scene.ShadowSpec{Dx: e.Dx, Dy: e.Dy, Blur: e.Blur, Color: e.Color}
	}
	return spec
}

// columnScroll 列滚动池（跨刷新保留偏移；列宽/内容逐次更新）。
func (c *Cascader) columnScroll(d int, w float32, child ui.Widget) *Scroll {
	for len(c.colScrolls) <= d {
		c.colScrolls = append(c.colScrolls, &Scroll{Axis: scene.Vertical})
	}
	s := c.colScrolls[d]
	s.Width, s.Height = w, cascaderMenuH
	s.Child = child
	s.SetDirtyOnly()
	return s
}

// buildMenu 一列菜单（padding 4，条目 32 高）。
func (c *Cascader) buildMenu(ctx *ui.BuildContext, th *theme.Data, d int, items []*CascaderOption, colW float32, checkedSet, halfSet map[string]bool) *scene.Node {
	menu := scene.Flex(scene.Vertical, 0)
	menu.SetPadding(geom.InLTRB(cascaderMenuPad, cascaderMenuPad, cascaderMenuPad, cascaderMenuPad))
	menu.SetWidth(colW)
	for i, opt := range items {
		menu.Add(c.buildMenuItem(ctx, th, d, i, opt, colW-cascaderMenuPad*2, checkedSet, halfSet))
	}
	return menu
}

// buildMenuItem 单个条目：hover 浅底、活动浅蓝底+600 字重、展开图标。
func (c *Cascader) buildMenuItem(ctx *ui.BuildContext, th *theme.Data, d, i int, opt *CascaderOption, itemW float32, checkedSet, halfSet map[string]bool) *scene.Node {
	active := d < len(c.expandPath) && c.expandPath[d] == i
	font := ui.FontOf(th, th.Font.SizeBase)
	if active {
		font = font.WithWeight(text.SemiBold)
	}
	textX := float32(cascaderItemPadX)
	textMax := itemW - cascaderItemPadX*2
	hasChildren := len(opt.Children) > 0
	if hasChildren {
		textMax -= 16
	}
	if c.Multiple {
		textX += 24
		textMax -= 24
	}
	label := ellipsizeCascader(opt.Label, font, textMax)
	l := text.LayoutText(label, font, text.Options{})
	itemPath := cascaderPathKey(c.pathPrefix(d, i, opt))
	box := scene.BoxSpec{Fill: scene.Solid(geom.Color{}), Radius: th.Radius.SM}
	if active {
		box.Fill = scene.Solid(th.Color.InfoBg)
	} else if c.menuHover == itemPath {
		box.Fill = scene.Solid(th.Color.FillHover)
	}
	item := scene.Box(box).SetSize2(itemW, cascaderItemH)
	item.SetKey(c.instanceKey() + "|item|" + itemPath)
	item.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-item", Cursor: scene.CursorPointer})

	if c.Multiple {
		path := c.pathPrefix(d, i, opt)
		key := cascaderPathKey(path)
		ck := c.buildMenuItemCheck(ctx, th, path, checkedSet[key], halfSet[key])
		ck.SetPositionKeepSize(true)
		ck.SetStackPosition(geom.Pt(cascaderItemPadX, (cascaderItemH-16)/2))
		item.Add(ck)
	}
	tv := scene.Text(scene.TextSpec{Src: label, Layout: l, Color: th.Color.Text})
	tv.SetPositionKeepSize(true)
	tv.SetStackPosition(geom.Pt(textX, (cascaderItemH-l.Size.H)/2))
	item.Add(tv)
	if hasChildren {
		ic := ctx.Build((&Icon{Name: "right", Size: cascaderArrowSize, Color: th.Color.Icon}))
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt(itemW-cascaderItemPadX-cascaderArrowSize, (cascaderItemH-cascaderArrowSize)/2))
		ic.SetHit(scene.HitSpec{Label: "cascader-expand"})
		item.Add(ic)
	}
	// hover 高亮（活动条目 hover 仍保持激活底——官方 active:hover 同底）：
	// 状态驱动，重建浮层 Slot。
	if ctx != nil && ctx.Input != nil {
		ctx.Input.Set(item, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				c.pick(ctx, th, d, i, opt)
				return true
			},
			Enter: func(*input.PointerEvent) {
				if !active && c.menuHover != itemPath {
					c.menuHover = itemPath
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.menuHover == itemPath {
					c.menuHover = ""
					ctx.RefreshSlot()
				}
			},
		})
	}
	return item
}

// buildMenuItemCheck 列条目复选框（点击切换，不触发行展开/不换活动路径）。
func (c *Cascader) buildMenuItemCheck(ctx *ui.BuildContext, th *theme.Data, path []string, checked, half bool) *scene.Node {
	p := append([]string(nil), path...)
	key := cascaderPathKey(p)
	return c.buildCheckNode(ctx, th, key, checked, half, func() {
		c.togglePath(ctx, p)
	})
}

// buildCheckNode 多选复选框：勾/半/常三态，hover 边框主色（antd 规则）。
func (c *Cascader) buildCheckNode(ctx *ui.BuildContext, th *theme.Data, key string, checked, half bool, onToggle func()) *scene.Node {
	hover := c.checkHover != "" && c.checkHover == key
	fill := th.Color.Surface
	border := th.Color.Border
	switch {
	case checked && hover:
		fill, border = th.Color.PrimaryHover, th.Color.PrimaryHover
	case checked:
		fill, border = th.Color.Primary, th.Color.Primary
	case hover:
		border = th.Color.Primary
	}
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(fill), Border: scene.Stroke(border, 1), Radius: th.Radius.SM}).SetSize2(16, 16)
	if checked {
		check := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			p := render.NewPath()
			p.MoveTo(2.5, 8).LineTo(6.5, 12).LineTo(13.5, 3.5)
			cv.StrokePath(p, render.Stroke(th.Color.OnPrimary, 2).WithCap(render.CapRound).WithJoin(render.JoinRound))
		}).SetSize2(16, 16)
		check.SetPositionKeepSize(true)
		box.Add(check)
	} else if half {
		dash := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Primary)}).SetSize2(8, 8)
		dash.SetPositionKeepSize(true)
		dash.SetStackPosition(geom.Pt(4, 4))
		box.Add(dash)
	}
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-check", Cursor: scene.CursorPointer})
	box.SetKey(c.instanceKey() + "|check|" + key)
	if ctx != nil && ctx.Input != nil {
		ctx.Input.Set(box, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				if onToggle != nil {
					onToggle()
				}
				return true
			},
			Enter: func(*input.PointerEvent) {
				if c.checkHover != key {
					c.checkHover = key
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.checkHover == key {
					c.checkHover = ""
					ctx.RefreshSlot()
				}
			},
		})
	}
	return box
}

// buildSearchPanel 搜索态扁平列表（完整路径行，命中段红字高亮）。
func (c *Cascader) buildSearchPanel(ctx *ui.BuildContext, th *theme.Data) (*scene.Node, geom.Size) {
	matches := c.searchMatches()
	if len(matches) == 0 {
		return c.buildEmptyPanel(th)
	}
	font := ui.FontOf(th, th.Font.SizeBase)
	maxW := float32(0)
	for _, path := range matches {
		w := float32(0)
		for i, label := range c.pathLabels(cascaderOptionValues(path)) {
			if i > 0 {
				w += text.Measure(" / ", font).W
			}
			w += text.Measure(label, font).W
		}
		if w > maxW {
			maxW = w
		}
	}
	colW := maxW + cascaderItemPadX*2 + cascaderMenuPad*2
	if c.Multiple {
		colW += 24 // 复选框 16 + margin 8
	}
	if colW < cascaderMenuMinW {
		colW = cascaderMenuMinW
	}
	var checkedSet, halfSet map[string]bool
	if c.Multiple {
		_, _, _, cond, _ := c.casState()
		checkedSet, halfSet = cond.checked, cond.half
	}
	panel := scene.Flex(scene.Vertical, 0)
	panel.SetBox(cascaderPanelBox(th))
	panel.SetSize2(colW, cascaderMenuH)
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-panel"})
	menu := nodeFn(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 0)
		col.SetPadding(geom.InLTRB(cascaderMenuPad, cascaderMenuPad, cascaderMenuPad, cascaderMenuPad))
		col.SetWidth(colW)
		for _, path := range matches {
			key := cascaderPathKey(cascaderOptionValues(path))
			col.Add(c.buildSearchItem(ctx, th, path, colW-cascaderMenuPad*2, checkedSet[key], halfSet[key]))
		}
		return col
	})
	if c.searchScroll == nil {
		c.searchScroll = &Scroll{Axis: scene.Vertical}
	}
	c.searchScroll.Width, c.searchScroll.Height = colW, cascaderMenuH
	c.searchScroll.Child = menu
	c.searchScroll.SetDirtyOnly()
	scNode := ctx.Build(c.searchScroll)
	scNode.SetHit(scene.HitSpec{Label: "cascader-col"})
	panel.Add(scNode)
	return panel, geom.Sz(colW, cascaderMenuH)
}

// buildSearchItem 搜索行：label 链拼接，命中段 Danger 色（colorHighlight）；
// 多选时行首带复选框（点击只 toggle、不换活动路径——官方 checkbox
// stopPropagation 语义），行点击=设活动路径（官方 isMergedLeaf=true 时
// onClick 先 triggerOpenPath）+ toggle。
func (c *Cascader) buildSearchItem(ctx *ui.BuildContext, th *theme.Data, path []*CascaderOption, rowW float32, checked, half bool) *scene.Node {
	font := ui.FontOf(th, th.Font.SizeBase)
	rowKey := cascaderPathKey(cascaderOptionValues(path))
	rowBox := scene.BoxSpec{}
	if c.searchHover == rowKey {
		rowBox = scene.BoxSpec{Fill: scene.Solid(th.Color.FillHover), Radius: th.Radius.SM}
	}
	row := scene.Box(rowBox).SetSize2(rowW, cascaderItemH)
	row.SetKey(c.instanceKey() + "|search|" + rowKey)
	row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-search-item", Cursor: scene.CursorPointer})
	values := cascaderOptionValues(path)
	x := cascaderItemPadX
	if c.Multiple {
		ck := c.buildCheckNode(ctx, th, "s:"+rowKey, checked, half, func() {
			c.clearSearchText()
			c.togglePath(ctx, values)
		})
		ck.SetPositionKeepSize(true)
		ck.SetStackPosition(geom.Pt(cascaderItemPadX, (cascaderItemH-16)/2))
		row.Add(ck)
		x += 24
	}
	addPiece := func(s string, hit bool) {
		if s == "" {
			return
		}
		l := text.LayoutText(s, font, text.Options{})
		col := th.Color.Text
		if hit {
			col = th.Color.Danger
		}
		t := scene.Text(scene.TextSpec{Src: s, Layout: l, Color: col})
		t.SetPositionKeepSize(true)
		t.SetStackPosition(geom.Pt(x, (cascaderItemH-l.Size.H)/2))
		row.Add(t)
		x += l.Size.W
	}
	for i, opt := range path {
		if i > 0 {
			addPiece(" / ", false)
		}
		for _, piece := range cascaderHighlight(opt.Label, c.search) {
			addPiece(piece.text, piece.hit)
		}
	}
	if ctx != nil && ctx.Input != nil {
		ctx.Input.Set(row, input.Handler{
			Pointer: func(ev *input.PointerEvent) bool {
				if !ev.Down() {
					return false
				}
				c.selectSearchPath(ctx, values)
				return true
			},
			Enter: func(*input.PointerEvent) {
				if c.searchHover != rowKey {
					c.searchHover = rowKey
					ctx.RefreshSlot()
				}
			},
			Leave: func(*input.PointerEvent) {
				if c.searchHover == rowKey {
					c.searchHover = ""
					ctx.RefreshSlot()
				}
			},
		})
	}
	return row
}

// clearSearchText 清空搜索文本并同步池化输入框（组合/单选搜索共用）。
func (c *Cascader) clearSearchText() {
	c.search = ""
	if c.searchInput != nil {
		c.searchInput.Value = ""
		c.searchInput.MarkDirty()
	}
}

// cascaderPiece 是高亮切分后的文本片段。
type cascaderPiece struct {
	text string
	hit  bool
}

// cascaderHighlight 按搜索词切分 label（不区分大小写；保留原文大小写）。
func cascaderHighlight(label, search string) []cascaderPiece {
	if search == "" {
		return []cascaderPiece{{text: label}}
	}
	lower := strings.ToLower(label)
	needle := strings.ToLower(search)
	if needle == "" || len(needle) > len(lower) {
		return []cascaderPiece{{text: label}}
	}
	var out []cascaderPiece
	pos := 0
	for pos < len(label) {
		i := strings.Index(lower[pos:], needle)
		if i < 0 {
			out = append(out, cascaderPiece{text: label[pos:]})
			break
		}
		if i > 0 {
			out = append(out, cascaderPiece{text: label[pos : pos+i]})
		}
		out = append(out, cascaderPiece{text: label[pos+i : pos+i+len(needle)], hit: true})
		pos += i + len(needle)
	}
	return out
}

// buildEmptyPanel 空态（无选项/无匹配）：触发框宽、高 99、文案"暂无数据"
// （官方为 Empty small 插图 + 描述；此处文本代替，如实标注）。
func (c *Cascader) buildEmptyPanel(th *theme.Data) (*scene.Node, geom.Size) {
	w := c.triggerWidth()
	panel := scene.Box(cascaderPanelBox(th)).SetSize2(w, cascaderEmptyH)
	panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "cascader-panel"})
	l := text.LayoutText("暂无数据", ui.FontOf(th, th.Font.SizeBase), text.Options{})
	tv := scene.Text(scene.TextSpec{Src: "暂无数据", Layout: l, Color: th.Color.TextDescription})
	tv.SetPositionKeepSize(true)
	tv.SetStackPosition(geom.Pt((w-l.Size.W)/2, (cascaderEmptyH-l.Size.H)/2))
	panel.Add(tv)
	return panel, geom.Sz(w, cascaderEmptyH)
}

// searchMatches 搜索匹配项（完整路径列表）：单选只列叶子（官方
// changeOnSelect=false 语义），multiple 含父级；limit 50。
func (c *Cascader) searchMatches() [][]*CascaderOption {
	if c.search == "" {
		return nil
	}
	var matches [][]*CascaderOption
	var walk func(node []*CascaderOption, path []*CascaderOption)
	walk = func(node []*CascaderOption, path []*CascaderOption) {
		for _, o := range node {
			if len(matches) >= cascaderSearchLimit {
				return
			}
			p := make([]*CascaderOption, len(path), len(path)+1)
			copy(p, path)
			p = append(p, o)
			leaf := len(o.Children) == 0
			if (leaf || c.Multiple) && c.matchSearch(p) {
				matches = append(matches, p)
			}
			if !leaf {
				walk(o.Children, p)
			}
		}
	}
	walk(c.Options, nil)
	return matches
}

// matchSearch 判断路径是否匹配搜索（默认：路径任意 label 含搜索子串，
// 不区分大小写）。
func (c *Cascader) matchSearch(path []*CascaderOption) bool {
	if c.search == "" {
		return true
	}
	if c.Filter != nil {
		return c.Filter(c.search, path)
	}
	needle := strings.ToLower(c.search)
	for _, o := range path {
		if strings.Contains(strings.ToLower(o.Label), needle) {
			return true
		}
	}
	return false
}

// cascaderOptionValues 选项链的 Value 链。
func cascaderOptionValues(path []*CascaderOption) []string {
	out := make([]string, 0, len(path))
	for _, o := range path {
		out = append(out, o.Value)
	}
	return out
}

// selectSearchPath 搜索行选择：单选设值+清搜索+关闭；多选设活动路径
// （官方 isMergedLeaf 行 onClick 先 triggerOpenPath）+ toggle+清搜索、不关面板。
func (c *Cascader) selectSearchPath(ctx *ui.BuildContext, path []string) {
	if c.Multiple {
		c.clearSearchText()
		c.expandPath = c.indexPathForValues(path)
		c.togglePath(ctx, path)
		c.MarkDirty()
		return
	}
	c.Value = append([]string(nil), path...)
	c.clearSearchText()
	c.MarkDirty()
	c.closePanel()
	if c.OnChange != nil {
		c.OnChange(c.Value)
	}
	c.formNotifyChange()
}

// selectPath 选中匹配的完整路径（单测/程序化入口）：设 Value+清搜索+关面板+回调。
func (c *Cascader) selectPath(ctx *ui.BuildContext, path []*CascaderOption) {
	values := cascaderOptionValues(path)
	if c.Multiple {
		c.togglePath(ctx, values)
		return
	}
	c.Value = values
	c.clearSearchText()
	c.MarkDirty()
	if ctx != nil && ctx.Overlay != nil && c.handle != 0 {
		ctx.Overlay.Close(c.handle)
	}
	c.handle = 0
	c.panelOpen = false
	if c.OnChange != nil {
		c.OnChange(values)
	}
	c.formNotifyChange()
}

// pick 选中某列某项：含子级→活动路径替换并原地刷新列（不关面板）；
// 叶子→单选设值关面板 / 多选设活动路径（官方叶子行 onClick 也走
// triggerOpenPath）+ toggle。
func (c *Cascader) pick(ctx *ui.BuildContext, th *theme.Data, d, i int, opt *CascaderOption) {
	path := c.pathPrefix(d, i, opt)
	if d > len(c.expandPath) {
		d = len(c.expandPath)
	}
	if len(opt.Children) > 0 {
		c.expandPath = append(c.expandPath[:d], i)
		c.refreshPanel()
		return
	}
	if c.Multiple {
		c.expandPath = append(c.expandPath[:d], i)
		c.togglePath(ctx, path)
		return
	}
	c.Value = path
	c.clearSearchText()
	c.MarkDirty() // 触发框路径文本随根重建刷新
	c.closePanel()
	if c.OnChange != nil {
		c.OnChange(c.Value)
	}
	c.formNotifyChange()
}

// ── 多选 conduction（rc-tree 语义）──────────────────────────────────

// casEntity 是多选传导用的树实体。
type casEntity struct {
	key      string
	path     []string
	parent   *casEntity
	children []*casEntity
}

// casEntities 建立路径键实体表（DFS；根为哨兵）。
func (c *Cascader) casEntities() (*casEntity, map[string]*casEntity) {
	root := &casEntity{}
	index := map[string]*casEntity{}
	var walk func(parent *casEntity, opts []*CascaderOption, prefix []string)
	walk = func(parent *casEntity, opts []*CascaderOption, prefix []string) {
		for _, o := range opts {
			path := make([]string, len(prefix), len(prefix)+1)
			copy(path, prefix)
			path = append(path, o.Value)
			e := &casEntity{key: cascaderPathKey(path), path: path, parent: parent}
			parent.children = append(parent.children, e)
			index[e.key] = e
			if len(o.Children) > 0 {
				walk(e, o.Children, path)
			}
		}
	}
	walk(root, c.Options, nil)
	return root, index
}

// casConduct 是一次传导的结果。顺序与 rc-tree conductCheck 对齐：
// 种子顺序 + 自顶向下补齐的子孙顺序 + 自底向上追加的父键顺序；
// SHOW_PARENT 回填直接消费该顺序（决定 tag/onChange 的值序）。
type casConduct struct {
	checkedOrder []string
	checked      map[string]bool
	half         map[string]bool
}

// casLevels 按层收集实体（层内顺序 = DFS 发现序，与 rc-tree
// levelEntities 的 Object.keys 分组顺序一致）。
func (c *Cascader) casLevels(root *casEntity) [][]*casEntity {
	levels := make([][]*casEntity, 0, 8)
	cur := root.children
	for len(cur) > 0 {
		levels = append(levels, cur)
		next := make([]*casEntity, 0, len(cur)*2)
		for _, e := range cur {
			next = append(next, e.children...)
		}
		cur = next
	}
	return levels
}

// conductFill 复刻 rc-tree fillConductCheck：种子顺序保持；自顶向下补
// 子孙；自底向上"全勾=勾"追加父键、"部分=半选"。
func conductFill(seed []string, levels [][]*casEntity, index map[string]*casEntity) casConduct {
	res := casConduct{checked: map[string]bool{}, half: map[string]bool{}}
	add := func(k string) {
		if !res.checked[k] {
			res.checked[k] = true
			res.checkedOrder = append(res.checkedOrder, k)
		}
	}
	for _, k := range seed {
		if _, ok := index[k]; ok {
			add(k)
		}
	}
	for _, level := range levels {
		for _, e := range level {
			if !res.checked[e.key] {
				continue
			}
			for _, ch := range e.children {
				add(ch.key)
			}
		}
	}
	half := map[string]bool{}
	visited := map[string]bool{}
	for i := len(levels) - 1; i >= 1; i-- {
		for _, e := range levels[i] {
			p := e.parent
			if p == nil || visited[p.key] {
				continue
			}
			all, partial := true, false
			for _, ch := range p.children {
				if !res.checked[ch.key] {
					all = false
				}
				if res.checked[ch.key] || half[ch.key] {
					partial = true
				}
			}
			if all {
				add(p.key)
			}
			if partial && !res.checked[p.key] {
				half[p.key] = true
			}
			visited[p.key] = true
		}
	}
	for k := range res.checked {
		delete(half, k)
	}
	res.half = half
	return res
}

// conductClean 复刻 rc-tree cleanConductCheck（取消勾选路径）：自顶向下
// 移除"既非勾也非半"节点的子孙勾选；自底向上重算父级（不全勾则删父键）。
// 键序 = 传入种子序（删除不改剩余顺序），与官方 Set 删除语义一致。
func conductClean(seed []string, halfSeed map[string]bool, levels [][]*casEntity) casConduct {
	checked := map[string]bool{}
	for _, k := range seed {
		checked[k] = true
	}
	half := map[string]bool{}
	for k := range halfSeed {
		half[k] = true
	}
	for _, level := range levels {
		for _, e := range level {
			if checked[e.key] || half[e.key] {
				continue
			}
			for _, ch := range e.children {
				delete(checked, ch.key)
			}
		}
	}
	half = map[string]bool{}
	visited := map[string]bool{}
	for i := len(levels) - 1; i >= 1; i-- {
		for _, e := range levels[i] {
			p := e.parent
			if p == nil || visited[p.key] {
				continue
			}
			all, partial := true, false
			for _, ch := range p.children {
				if !checked[ch.key] {
					all = false
				}
				if checked[ch.key] || half[ch.key] {
					partial = true
				}
			}
			if !all {
				delete(checked, p.key)
			}
			if partial {
				half[p.key] = true
			}
			visited[p.key] = true
		}
	}
	for k := range checked {
		delete(half, k)
	}
	order := make([]string, 0, len(checked))
	seen := map[string]bool{}
	for _, k := range seed {
		if checked[k] && !seen[k] {
			seen[k] = true
			order = append(order, k)
		}
	}
	return casConduct{checkedOrder: order, checked: checked, half: half}
}

// casState 由 Values 传导出当前勾选/半选与缺失值（官方 useValues +
// showCheckedStrategy=SHOW_PARENT 的组合语义）。
func (c *Cascader) casState() (root *casEntity, levels [][]*casEntity, index map[string]*casEntity, cond casConduct, missing [][]string) {
	root, index = c.casEntities()
	levels = c.casLevels(root)
	seed := make([]string, 0, len(c.Values))
	for _, v := range c.Values {
		k := cascaderPathKey(v)
		if _, ok := index[k]; ok {
			seed = append(seed, k)
		} else {
			missing = append(missing, append([]string(nil), v...))
		}
	}
	return root, levels, index, conductFill(seed, levels, index), missing
}

// formatConduct SHOW_PARENT 回填：父键已勾则弃子键（保持传导顺序）。
func formatConduct(cond casConduct, index map[string]*casEntity) [][]string {
	out := make([][]string, 0, len(cond.checkedOrder))
	for _, k := range cond.checkedOrder {
		e := index[k]
		if e == nil {
			continue
		}
		if e.parent != nil && cond.checked[e.parent.key] {
			continue
		}
		out = append(out, append([]string(nil), e.path...))
	}
	return out
}

// togglePath 多选路径切换（conduction + SHOW_PARENT 回填）；未知值
// （不在选项树内）按"原样在/不在集合"切换并保留。
func (c *Cascader) togglePath(ctx *ui.BuildContext, path []string) {
	key := cascaderPathKey(path)
	_, levels, index, cond, missing := c.casState()
	if _, ok := index[key]; !ok {
		found := false
		next := make([][]string, 0, len(c.Values)+1)
		for _, p := range c.Values {
			if cascaderPathKey(p) == key {
				found = true
				continue
			}
			next = append(next, p)
		}
		if !found {
			next = append(next, append([]string(nil), path...))
		}
		c.Values = next
		c.MarkDirty()
		if c.OnValuesChange != nil {
			c.OnValuesChange(c.Values)
		}
		c.formNotifyChange()
		if c.panelOpen {
			uiPost(ctx, func() { c.refreshPanel() })
		}
		return
	}
	var next casConduct
	if cond.checked[key] {
		seed := make([]string, 0, len(cond.checkedOrder))
		for _, k := range cond.checkedOrder {
			if k != key {
				seed = append(seed, k)
			}
		}
		next = conductClean(seed, cond.half, levels)
	} else {
		seed := append(append([]string(nil), cond.checkedOrder...), key)
		next = conductFill(seed, levels, index)
	}
	values := missing
	values = append(values, formatConduct(next, index)...)
	c.Values = values
	c.MarkDirty()
	if c.OnValuesChange != nil {
		c.OnValuesChange(c.Values)
	}
	c.formNotifyChange()
	// 面板开着时刷新浮层勾选态。分发内直接改浮层子树会扰动指针捕获，
	// 投递到 UI 线程（定时器统一契约）。
	if c.panelOpen {
		uiPost(ctx, func() { c.refreshPanel() })
	}
}

// hasPath 多选集合是否含该路径（测试/判定用）。
func (c *Cascader) hasPath(path []string) bool {
	key := cascaderPathKey(path)
	for _, p := range c.Values {
		if cascaderPathKey(p) == key {
			return true
		}
	}
	return false
}
