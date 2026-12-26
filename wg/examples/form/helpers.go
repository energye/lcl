package main

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func boolPtr(v bool) *bool { return &v }

// formStage 把 demo 内容放进定宽舞台（与官方 demo iframe 的 width:100%
// 语义等价），内距 16×2。
func formStage(build func(w float32) ui.Widget) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		fw := doc.StageWidth(ctx)
		inner := fw - 32
		if inner < 200 {
			inner = 200
		}
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: th.Radius.Base})
		box.SetWidth(fw)
		box.SetPadding(geom.InLTRB(16, 16, 16, 16))
		box.Add(ctx.Build(build(inner)))
		box.SetHit(scene.HitSpec{Label: "form-stage"})
		return box
	})
}

// widthBox 只钉宽、高度随子内容（不可用 SizedBox：其 Height=0 为固定 0）。
type widthBox struct {
	width float32
	child ui.Widget
}

func (b widthBox) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{})
	n.SetWidth(b.width)
	if ch := ctx.Build(b.child); ch != nil {
		n.Add(ch)
	}
	return n
}

func maxW(avail, want float32) float32 {
	if avail < want {
		return avail
	}
	return want
}

// formCol 把子内容限制在官方 maxWidth 内的纵向表单列。
func formCol(avail, max float32, children ...ui.Widget) ui.Widget {
	col := &widgets.Flex{Vertical: true, Gap: widgets.FlexGapPx(0), Children: children}
	// 外层列宽 = min(avail, max)
	box := &widthBox{width: maxW(avail, max), child: col}
	return box
}

// vbox 纵向零间距容器（FillWidth 由父级决定）。
func vbox(gap float32, children ...ui.Widget) *widgets.Flex {
	return &widgets.Flex{Vertical: true, Gap: widgets.FlexGapPx(gap), Children: children}
}

// hbox 横向行（antd Space 缺省 inline 语义）。
func hbox(gap float32, children ...ui.Widget) *widgets.Flex {
	f := &widgets.Flex{Gap: widgets.FlexGapPx(gap), Align: widgets.FlexAlignCenter, Children: children}
	f.FillWidth = boolPtr(true)
	return f
}

func hboxBetween(children ...ui.Widget) *widgets.Flex {
	f := &widgets.Flex{Gap: widgets.FlexGapPx(8), Justify: widgets.FlexJustifySpaceBetween, Align: widgets.FlexAlignCenter, Children: children}
	f.FillWidth = boolPtr(true)
	return f
}

func hboxStart(gap float32, children ...ui.Widget) *widgets.Flex {
	f := &widgets.Flex{Gap: widgets.FlexGapPx(gap), Align: widgets.FlexAlignFlexStart, Children: children}
	f.FillWidth = boolPtr(true)
	return f
}

// formInput 构造带唯一命中标签的 Input。
func formInput(placeholder, hit string, width float32) *widgets.Input {
	return &widgets.Input{Placeholder: placeholder, Width: width, HitLabel: hit}
}

// dashedAdd 官方 Form.List 添加按钮（虚线 block + PlusOutlined）。
func dashedAdd(text, hit string, onClick func()) *widgets.Button {
	b := &widgets.Button{Text: text, Type: widgets.TypeDashed, Block: true,
		Icon: &widgets.Icon{Name: "plus", Size: 12}, HitLabel: hit, OnClick: onClick}
	return b
}

// iconButton 图标按钮（MinusCircle/Close/Holder 等，antd 无边框图标触发器）。
type iconButton struct {
	Icon   string
	Size   float32
	Color  geom.Color // 零值 = TextFaint
	Hit    string
	OnTap  func()
	Hover  bool
	Cursor scene.Cursor
}

func (b *iconButton) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	col := b.Color
	if col == (geom.Color{}) {
		col = th.Color.TextFaint
	}
	sz := b.Size
	if sz <= 0 {
		sz = 24
	}
	box := scene.Box(scene.BoxSpec{}).SetSize2(sz, sz)
	ic := ctx.Build(&widgets.Icon{Name: b.Icon, Size: sz, Color: col})
	if ic != nil {
		ic.SetPositionKeepSize(true)
		box.Add(ic)
	}
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: b.Hit, Cursor: scene.CursorPointer})
	if ctx.Input != nil && b.OnTap != nil {
		box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: b.Hit, Cursor: scene.CursorPointer})
		g := &ui.GestureDetector{OnTap: func(geom.Point) { b.OnTap() }}
		ctx.Input.Set(box, g.Handler())
	}
	return box
}

// linkText 可点击文本链接（antd Typography.Link 近似）。
type linkText struct {
	Text    string
	Hit     string
	OnClick func()
}

func (l *linkText) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	font := ui.FontOf(th, th.Font.SizeBase)
	lay := text.LayoutText(l.Text, font, text.Options{})
	n := scene.Text(scene.TextSpec{Src: l.Text, Layout: lay, Color: th.Color.Primary})
	if l.Hit != "" {
		n.SetHit(scene.HitSpec{Label: l.Hit, Cursor: scene.CursorPointer, Behavior: scene.HitOpaque})
	}
	if ctx.Input != nil && l.OnClick != nil {
		g := &ui.GestureDetector{OnTap: func(geom.Point) { l.OnClick() }}
		ctx.Input.Set(n, g.Handler())
	}
	return n
}

// preJSON 等宽文本块（antd Typography pre 近似；逐行渲染避免换行排版差异）。
type preJSON struct {
	Text  string
	Label string
}

func (p *preJSON) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 0)
	if p.Label != "" {
		col.SetHit(scene.HitSpec{Label: p.Label})
	}
	font := ui.FontOf(th, th.Font.SizeSM)
	for _, line := range strings.Split(p.Text, "\n") {
		lay := text.LayoutText(line, font, text.Options{})
		tn := scene.Text(scene.TextSpec{Src: line, Layout: lay, Color: th.Color.Text, LayoutFont: font})
		col.Add(tn)
	}
	return col
}

// splitFormKey 把规范化字段路径拆成段："users[0].first" → users,0,first。
func splitFormKey(k string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(k); i++ {
		switch k[i] {
		case '.':
			flush()
		case '[':
			flush()
			j := i + 1
			for j < len(k) && k[j] != ']' {
				j++
			}
			if j > i+1 {
				out = append(out, k[i+1:j])
			}
			i = j
		default:
			cur.WriteByte(k[i])
		}
	}
	flush()
	return out
}

func nestedSet(cur any, segs []string, val any) any {
	if len(segs) == 0 {
		return val
	}
	seg := segs[0]
	if idx, err := strconv.Atoi(seg); err == nil {
		arr, _ := cur.([]any)
		for len(arr) <= idx {
			arr = append(arr, nil)
		}
		arr[idx] = nestedSet(arr[idx], segs[1:], val)
		return arr
	}
	m, ok := cur.(map[string]any)
	if !ok {
		m = map[string]any{}
	}
	m[seg] = nestedSet(m[seg], segs[1:], val)
	return m
}

// nestedValues 把 Form 的扁平字段键转为 antd 提交值的嵌套结构。
func nestedValues(flat map[string]any) any {
	var root any = map[string]any{}
	for k, v := range flat {
		root = nestedSet(root, splitFormKey(k), v)
	}
	return root
}

func compactJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func prettyJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

// statusJSON 展示表单回调输出（JSON 紧凑形式）。
func statusJSON(s *doc.StatusLabel, prefix string, flat map[string]any) {
	if s == nil {
		return
	}
	s.SetText(prefix + compactJSON(nestedValues(flat)))
}

// valuesOf 返回提交/展示用嵌套值。
func valuesOf(f *widgets.Form) any { return nestedValues(f.GetFieldsValue()) }

// autoListRow 官方 Form.List 行的通用输入宽度。
const (
	listInputW  = float32(180)
	listInputW2 = float32(150)
)

// themedIcon 按主题占位色/淡色渲染图标（可被宿主通过 WithForeground 覆盖
// 前景色——antd Input prefix 继承输入框文字/状态/禁用色）。
type themedIcon struct {
	Name  string
	Size  float32
	Faint bool
	Color geom.Color
}

// WithForeground 实现 widgets.ForegroundColorable。
func (t *themedIcon) WithForeground(c geom.Color) ui.Widget {
	if t == nil {
		return nil
	}
	cp := *t
	cp.Color = c
	return &cp
}

func (t *themedIcon) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	col := t.Color
	if col == (geom.Color{}) {
		col = th.Color.TextPlaceholder
		if t.Faint {
			col = th.Color.TextFaint
		}
	}
	sz := t.Size
	if sz <= 0 {
		sz = 14
	}
	return ctx.Build(&widgets.Icon{Name: t.Name, Size: sz, Color: col})
}

// mbWidget 给子节点加底部外边距（用于自定义列表行间距）。
type mbWidget struct {
	mb    float32
	child ui.Widget
}

func (m mbWidget) Build(ctx *ui.BuildContext) *scene.Node {
	n := ctx.Build(m.child)
	if n != nil && m.mb > 0 {
		n.SetMargin(geom.InLTRB(0, 0, 0, m.mb))
	}
	return n
}

func withMB(mb float32, child ui.Widget) ui.Widget { return mbWidget{mb: mb, child: child} }

// topPadWidget 给子节点加顶部内距（用于图标与输入框顶部对齐）。
type topPadWidget struct {
	top   float32
	child ui.Widget
}

func (p topPadWidget) Build(ctx *ui.BuildContext) *scene.Node {
	n := ctx.Build(p.child)
	if n != nil && p.top > 0 {
		box := scene.Box(scene.BoxSpec{})
		box.SetPadding(geom.InLTRB(0, p.top, 0, 0))
		box.Add(n)
		return box
	}
	return n
}

// fixedW 只占固定宽度的空盒（标签列占位）。
type fixedW struct{ w float32 }

func (f fixedW) Build(ctx *ui.BuildContext) *scene.Node {
	return scene.Box(scene.BoxSpec{}).SetSize2(f.w, 1)
}

// labelCell 行内标签格：右对齐自然文本，宽度 w（空文本=占位）。
func labelCell(text string, w float32) ui.Widget {
	if text == "" {
		return fixedW{w: w}
	}
	return &widgets.Flex{Width: w, Justify: widgets.FlexJustifyFlexEnd,
		Children: []ui.Widget{widgets.Label{Text: text}}}
}

// live 是随表单重建而重建的动态视图（有状态指针：Form 每次构建都会
// formMarkDirty 子控件，只有可 MarkDirty 的指针才能让槽位重编）。
type live struct {
	ui.Base
	fn func() ui.Widget
}

func newLive(fn func() ui.Widget) *live { return &live{fn: fn} }

func (l *live) Build(ctx *ui.BuildContext) *scene.Node {
	if l.fn == nil {
		return scene.Empty()
	}
	return ctx.Build(l.fn())
}

// stateWidget 是可独立刷新槽位的自定义内容（读包级状态变量）。
type stateWidget struct {
	ui.Base
	build func() ui.Widget
}

func newStateWidget(build func() ui.Widget) *stateWidget { return &stateWidget{build: build} }

func (s *stateWidget) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(s)
	return ctx.Build(s.build())
}

func (s *stateWidget) Refresh() { s.MarkDirty() }
