package widgets

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── 控件公共基座 ───────────────────────────────────────────────────

// ctlSeq 是控件实例序号：生成跨重建稳定的节点身份（node.SetKey）。
var ctlSeq atomic.Uint64

// controlBase 管理控件的焦点节点与交互状态。
//
// 焦点节点必须跨 Build 存活：每次重建都新建 FocusNode 会让 Tab 链
// 长度随着重建次数增长，而且焦点会莫名其妙丢失。
type controlBase struct {
	ui.Base
	node    *scene.Node
	focus   *input.FocusNode
	hover   bool
	pressed bool
	tap     *ui.GestureDetector
	ctlKey  string // 跨重建稳定的实例身份（悬停差分认"换节点不换控件"用）
	// formChanged 是 Form 字段绑定的内部变更钩子（nil=未绑定）。
	// 控件在用户改值路径的公开回调之后调用 formNotifyChange()。
	formChanged func()
	// formFeedback* 是 Form.Item hasFeedback 的反馈图标（内部钩子；
	// 颜色/旋转由 Form 状态写入，控件在自己的后缀区渲染，antd 语义）。
	formFeedbackIcon  string
	formFeedbackColor geom.Color
	formFeedbackSpin  bool
}

func (b *controlBase) setFormFeedback(icon string, color geom.Color, spin bool) {
	if b == nil {
		return
	}
	b.formFeedbackIcon, b.formFeedbackColor, b.formFeedbackSpin = icon, color, spin
}

func (b *controlBase) hasFormFeedback() bool {
	return b != nil && b.formFeedbackIcon != ""
}

// formFeedbackNode 构建反馈图标节点（已设置 keepSize/命中标签）。
//
// 直接 Build 图标节点而不经 ctx.Build 子槽位：Icon 无状态，槽位包装会在控件
// 重建换指针时 ResetSlotDecorations 清掉外层槽位的命中标签（反馈锚丢失），
// 且图标内部把命中标签设为 "icon"；直接产出节点并覆盖标签最稳定。
func (b *controlBase) formFeedbackNode(ctx *ui.BuildContext) *scene.Node {
	if b == nil || b.formFeedbackIcon == "" || ctx == nil {
		return nil
	}
	n := (&Icon{Name: b.formFeedbackIcon, Size: 14, Color: b.formFeedbackColor, Spin: b.formFeedbackSpin}).Build(ctx)
	if n != nil {
		n.SetPositionKeepSize(true)
		n.SetHit(scene.HitSpec{Label: "form-feedback"})
	}
	return n
}

// ForegroundColorable 可选接口：装饰控件跟随宿主前景色着色（antd Input
// prefix/suffix 继承输入框文字色/状态色/禁用色）。
type ForegroundColorable interface {
	WithForeground(color geom.Color) ui.Widget
}

// tintForeground 按宿主前景色重建/着色常见装饰控件（Label/Icon/自定义实现）。
func tintForeground(w ui.Widget, color geom.Color) ui.Widget {
	if w == nil || color == (geom.Color{}) {
		return w
	}
	switch x := w.(type) {
	case Label:
		x.Color = color
		return x
	case *Label:
		if x == nil {
			return w
		}
		cp := *x
		cp.Color = color
		return &cp
	case *Icon:
		if x == nil {
			return w
		}
		cp := *x
		cp.Color = color
		return &cp
	case ForegroundColorable:
		return x.WithForeground(color)
	}
	return w
}

// builtNodeSize 返回刚构建出的节点尺寸：子槽位包装在布局前自身尺寸为 0，
// 需沿单子槽位下钻到内容节点取已设置的尺寸（Icon/Text 构建期即有尺寸）。
func builtNodeSize(n *scene.Node) geom.Size {
	for n != nil && n.Kind() == scene.KindSlot {
		ch := n.Children()
		if len(ch) != 1 {
			break
		}
		n = ch[0]
	}
	if n == nil {
		return geom.Size{}
	}
	return n.IntrinsicSize()
}

// formNotifyChange 通知 Form 字段绑定值已变更（内部钩子；无公开语义）。
func (b *controlBase) formNotifyChange() {
	if b != nil && b.formChanged != nil {
		b.formChanged()
	}
}

// setFormChangeHook 注入 Form 值变更钩子（Form 适配器统一接线入口）。
func (b *controlBase) setFormChangeHook(fn func()) {
	if b != nil {
		b.formChanged = fn
	}
}

// formFocusNode 返回控件焦点节点（Form 适配器统一接线入口）。
func (b *controlBase) formFocusNode() *input.FocusNode {
	if b == nil {
		return nil
	}
	return b.focus
}

// Node 返回最近一次构建出的场景节点（诊断/自动化点击用）。
func (b *controlBase) Node() *scene.Node { return b.node }

// instanceKey 返回控件实例跨重建稳定的身份前缀（首调用即分配）。
func (b *controlBase) instanceKey() string {
	if b.ctlKey == "" {
		b.ctlKey = fmt.Sprintf("ctl-%d", ctlSeq.Add(1))
	}
	return b.ctlKey
}

// focusNode 返回控件的持久焦点节点（跨重建存活；Dropdown 关闭时归还焦点用）。
func (b *controlBase) focusNode() *input.FocusNode { return b.focus }

func (b *controlBase) states(disabled bool) ui.StateSet {
	var s ui.StateSet
	if disabled {
		s |= ui.StateDisabled
	}
	if b.hover {
		s |= ui.StateHover
	}
	if b.pressed {
		s |= ui.StateActive
	}
	if b.focus != nil && b.focus.Focused() {
		s |= ui.StateFocus
	}
	return s
}

// attach 注册事件处理器并把持久焦点节点指向新构建的节点。
//
// 重建后 Dispatcher 的焦点仍指向**旧**节点，必须手动重定向：
// FocusManager.SetCurrent 看到"还是同一个 FocusNode"会直接返回，
// 不补这一步，输入框重建一次后就再也收不到按键。
func (b *controlBase) attach(ctx *ui.BuildContext, node *scene.Node, h input.Handler, canFocus bool) {
	// 状态回调（MarkDirty/SetState）必须能叫醒帧泵并把根 widget 置脏：
	// 容器只重建根 widget 的 Build 结果，深层组件不接线的话，静止窗口
	// （C14）点击后永远不会重绘——真窗表现为"点了没反应"。
	if ctx != nil {
		if ctx.InvalidateRoot != nil {
			b.Base.Attach(ctx.InvalidateRoot)
		} else if ctx.RequestFrame != nil {
			b.Base.Attach(ctx.RequestFrame)
		}
	}
	oldNode := b.node
	b.node = node
	// 重建换节点：把锚在旧节点上的浮层（下拉/日期面板等）改锚到新节点，
	// 打开中的浮层在重建后继续跟随触发框（引擎按锚点根坐标每帧同步）。
	if ctx != nil && ctx.Overlay != nil && oldNode != nil && oldNode != node {
		ctx.Overlay.RetargetAnchors(oldNode, node)
	}
	// 实例身份钉到节点上：重建产出全新节点，但控件没换。输入层的
	// hover 差分按这个身份比较，"重建"不再被误判成"悬停迁移"
	// ——否则每次鼠标移动都触发一次整树重建（hover 风暴），而且
	// 重建落在 down/up 之间时指针捕获被破坏、tap 丢失。
	node.SetKey(b.instanceKey())
	if ctx.Input != nil {
		ctx.Input.Set(node, h)
	}
	if !canFocus {
		return
	}
	if b.focus == nil {
		b.focus = input.NewFocusNode(true)
	}
	old := b.focus.Node
	b.focus.Node = node
	if ctx.Focus == nil {
		return
	}
	root := ctx.Focus.Root()
	if root == nil {
		root = input.NewFocusNode(false)
		ctx.Focus.SetRoot(root)
	}
	if b.focus.Parent == nil {
		root.AddChild(b.focus)
	}
	if b.focus.Focused() && old != node && ctx.Input != nil {
		// 重建换新节点：焦点所有者未变，静默替换投递目标（不触发 FocusOut/In）。
		ctx.Input.ReplaceFocus(node)
	}
}

// tapHandler 生成"点一下就回调"的手势处理器。
func (b *controlBase) tapHandler(ctx *ui.BuildContext, disabled bool, onTap func()) input.Handler {
	g := &ui.GestureDetector{}
	if !disabled && onTap != nil {
		g.OnTap = func(geom.Point) { onTap() }
	}
	h := g.Handler()
	h.Enter = func(*input.PointerEvent) {
		// 状态真正变化才置脏：身份差分之外的第二道防线，重复 Enter
		//（路径里同一控件出现两次等边角）不再触发重建。
		if !disabled && !b.hover {
			b.hover = true
			b.MarkDirty()
		}
	}
	h.Leave = func(*input.PointerEvent) {
		if b.hover || b.pressed {
			b.hover, b.pressed = false, false
			b.MarkDirty()
		}
	}
	// GestureDetector 每次按下都会替换成员，闭包需要长期存活；
	// 存在控件上而不是局部变量，避免 GC 后回调消失。
	b.tap = g
	return h
}

// tapHandlerPassive 同 tapHandler，但不跟踪悬停状态/不因指针进出重建
// （组件表头/头像等没有 hover 视觉的触发区用）。
func (b *controlBase) tapHandlerPassive(ctx *ui.BuildContext, disabled bool, onTap func()) input.Handler {
	h := b.tapHandler(ctx, disabled, onTap)
	h.Enter, h.Leave = nil, nil
	return h
}

// tapHandlerPressed 在 tapHandler 基础上追踪按下态（antd :active 视觉）。
//
// 只有确实定义了 active 样式的控件（Button）才用：checkbox/switch 的样式
// 若把 StatusActive 映射到边框色，会让"按下瞬間边框变深"这种 antd 并不
// 存在的行为冒出来。按下→重建在旧手势实例上完成，up 仍走捕获路径触发 tap。
func (b *controlBase) tapHandlerPressed(ctx *ui.BuildContext, disabled bool, onTap func()) input.Handler {
	h := b.tapHandler(ctx, disabled, onTap)
	gp := h.Pointer
	h.Pointer = func(ev *input.PointerEvent) bool {
		if ev != nil && !disabled {
			switch ev.Kind {
			case input.PointerDown:
				if !b.pressed {
					b.pressed = true
					b.MarkDirty()
				}
			case input.PointerUp, input.PointerCancel:
				if b.pressed {
					b.pressed = false
					b.MarkDirty()
				}
			}
		}
		if gp != nil {
			return gp(ev)
		}
		return false
	}
	return h
}

// ── Button：见 button.go（M8 对齐 antd type 体系） ─────────────────

// ── Checkbox / Radio / Switch ──────────────────────────────────────

// Checkbox 是复选框（M8 对齐 antd：indeterminate 半选态）。
type Checkbox struct {
	controlBase
	Checked       bool
	Indeterminate bool // 半选：横杠代替勾（父级聚合状态用）
	Disabled      bool
	Label         string
	OnChange      func(bool)
	// HitLabel 自定义命中标签（空 = "checkbox"）。嵌入复合组件（如
	// Transfer header 全选）时设成非通用标签，避免被自动化审计当
	// 通用复选框枚举/撞车。
	HitLabel string

	wave waveState
}

// NewCheckbox 创建复选框。
func NewCheckbox(label string, checked bool) *Checkbox {
	return &Checkbox{Label: label, Checked: checked}
}

// Build 实现 ui.Widget。
//
// 视觉对齐 antd 5.29.3（官方 UMD 实测，见对齐卡 checkbox.md）：
//   - 未选：底 colorBgContainer、边 colorBorder；hover 边框转 colorPrimary；
//   - 勾选：主色实底 + 白勾（官方 inner::after 矩阵解析的折线，2px 方头尖角）；
//     已选 hover 底转 colorPrimaryHover（官方边 transparent，背景垫在边框下视觉等价）；
//   - 半选 indeterminate：白底 + **colorBorder 灰边**（hover 转主色）+
//     8×8 主色实心方块居中（官方 fontSizeLG/2，非横杠）；
//   - 禁用：底/记号整体转 disabled 专色（colorBgContainerDisabled /
//     colorTextDisabled / colorBorder），不降透明度。
func (b *Checkbox) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	var boxFill, markColor, borderColor geom.Color
	switch {
	case b.Disabled:
		boxFill, markColor, borderColor = th.Color.SurfaceDisabled, th.Color.BorderStrong, th.Color.Border
	case b.Indeterminate:
		// 官方 indeterminate 只负责样式：默认灰边，hover 才转主色（#50074）。
		boxFill, markColor, borderColor = th.Color.Surface, th.Color.Primary, th.Color.Border
		if b.hover {
			borderColor = th.Color.Primary
		}
	case b.Checked:
		boxFill, markColor, borderColor = th.Color.Primary, th.Color.OnPrimary, th.Color.Primary
		if b.hover {
			boxFill, borderColor = th.Color.PrimaryHover, th.Color.PrimaryHover
		}
	default:
		borderColor = th.Color.Border
		if b.hover {
			borderColor = th.Color.Primary
		}
		boxFill, markColor = th.Color.Surface, th.Color.Primary
	}
	box := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(boxFill),
		Border: scene.Stroke(borderColor, 1),
		Radius: th.Radius.SM,
	}).SetSize2(16, 16)
	if b.Indeterminate {
		sq := scene.Box(scene.BoxSpec{Fill: scene.Solid(markColor)}).SetSize2(8, 8)
		sq.SetPositionKeepSize(true).SetStackPosition(geom.Pt(4, 4))
		box.Add(sq)
	} else if b.Checked {
		// 官方勾形：inner::after 5.703×9.141 右边+底边 2px（lineWidthBold）白框，
		// rotate(45°) 后等价于折线（16×16 盒内坐标，方头端帽+尖角）：
		// A(12.608,5.400) → B(6.852,11.156) → C(3.526,7.830)。
		check := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			p := render.NewPath()
			p.MoveTo(12.608, 5.400).LineTo(6.852, 11.156).LineTo(3.526, 7.830)
			cv.StrokePath(p, render.Stroke(markColor, 2))
		}).SetSize2(16, 16)
		check.SetPositionKeepSize(true).SetStackPosition(geom.Pt(0, 0))
		box.Add(check)
	}
	// 被动定位锚（HitDeferToChild 永不进命中路径，不影响交互）：自动化
	// 按锚采样盒子的边框/底色，免得用整行 bounds 混进 label 文字墨迹。
	box.SetHit(scene.HitSpec{Label: "checkbox-box"})
	// opacity 仅 disabled 时可能非 1（专色方案下保持 1，见 input 轮结论）。
	box.SetOpacity(1)
	// Wave 波纹（antd：Checkbox 仅在"勾上"方向、wave-quick 0.3s，
	// 光晕包小方盒）。官方 getTargetWaveColor 取的是 .ant-checkbox span
	// （无边框）→ currentColor = colorText，不是主色/边框色（UMD 实测
	// --wave-color=rgba(0,0,0,.88)）。
	if wn, _ := b.wave.build(ctx, b, b.MarkDirty, geom.Sz(16, 16), 0, th.Radius.SM, th.Color.Text); wn != nil {
		box.Add(wn)
	}

	// Label 文字必须渲染；整行可点。官方 label span padding 左右各 8：
	// 文字离盒 8（Flex gap），行尾再留 8（独立形态；嵌入形态自定义
	// HitLabel 不加，避免行布局漂移——D6）。
	root := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
	root.Add(box)
	if b.Label != "" {
		lc := th.Color.Text
		if b.Disabled {
			lc = th.Color.BorderStrong // antd colorTextDisabled #BFBFBF
		}
		root.Add(ctx.Build((&Label{Text: b.Label, Size: th.Font.SizeBase, Color: lc})))
		if b.HitLabel == "" {
			root.SetPadding(geom.InLTRB(0, 0, th.Space.MD, 0))
		}
	}
	hitLabel := b.HitLabel
	if hitLabel == "" {
		hitLabel = "checkbox"
	}
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: hitLabel, Cursor: scene.CursorPointer, Disabled: b.Disabled})

	toggle := func() {
		if b.Disabled {
			return
		}
		// antd：indeterminate 只负责样式（“设置 indeterminate 状态，只负责
		// 样式控制”），点击只 toggle checked；聚合态由宿主在 OnChange 里
		// 更新（官方 check-all demo 同构）。
		b.Checked = !b.Checked
		b.MarkDirty()
		// antd Checkbox 的 Wave 只在"变为勾选"的点击出现（取消勾选无波纹）。
		if b.Checked && b.wave.press(th, true) {
			b.MarkDirty()
		}
		if b.OnChange != nil {
			b.OnChange(b.Checked)
		}
		b.formNotifyChange()
	}
	h := b.tapHandler(ctx, b.Disabled, toggle)
	h.Key = func(e *input.KeyEvent) bool {
		if e.Code == input.CodeSpace && e.Kind != input.KeyUp && !b.Disabled {
			toggle()
			return true
		}
		return ctx.Focus != nil && ctx.Focus.HandleKey(e)
	}
	b.attach(ctx, root, h, !b.Disabled)
	return root
}

// Radio 是单选钮（同一组的互斥由调用方的 OnChange 负责）。
type Radio struct {
	controlBase
	Checked  bool
	Disabled bool
	Label    string
	OnChange func(bool)

	wave waveState
}

// NewRadio 创建单选钮。
func NewRadio(label string, checked bool) *Radio {
	return &Radio{Label: label, Checked: checked}
}

// Build 实现 ui.Widget。
//
// 视觉对齐 antd：选中态主色圆点 + 主色边框；未选 hover 边框转 colorPrimary
// （antd radio hover 用主色本尊）；禁用底 colorBgContainerDisabled、圆点与
// 边框转灰，label 转 colorTextDisabled，不降透明度。
func (b *Radio) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	border, dotColor := th.Color.Border, th.Color.Primary
	boxFill := th.Color.Surface
	if b.hover && !b.Checked && !b.Disabled {
		border = th.Color.Primary
	}
	if b.Checked {
		border = th.Color.Primary
	}
	if b.Disabled {
		border, dotColor = th.Color.Border, th.Color.BorderStrong
		boxFill = th.Color.SurfaceDisabled
	}
	n := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(boxFill),
		Border: scene.Stroke(border, 1),
		Radius: 8,
	}).SetSize2(16, 16)
	if b.Checked {
		dot := scene.Box(scene.BoxSpec{Fill: scene.Solid(dotColor), Radius: 4}).SetSize2(8, 8)
		dot.SetPositionKeepSize(true).SetStackPosition(geom.Pt(4, 4))
		n.Add(dot)
	}
	// 被动定位锚（同 checkbox-box）：断言采样打在圆钮上，不被 label 墨迹污染。
	n.SetHit(scene.HitSpec{Label: "radio-box"})
	n.SetOpacity(1)
	// Wave 波纹（antd Radio/Radio.Button：wave-quick 0.3s，每次点击都出现，
	// 已选中项同样有波纹；颜色随边框色）。
	if wn, _ := b.wave.build(ctx, b, b.MarkDirty, geom.Sz(16, 16), 0, 8, border); wn != nil {
		n.Add(wn)
	}

	// Label 文字（修复同 Checkbox 的丢字 bug）；整行可点。
	root := scene.Flex(scene.Horizontal, 8).SetCrossAlign(scene.CrossCenter)
	root.Add(n)
	if b.Label != "" {
		lc := th.Color.Text
		if b.Disabled {
			lc = th.Color.BorderStrong // antd colorTextDisabled #BFBFBF
		}
		root.Add(ctx.Build((&Label{Text: b.Label, Size: th.Font.SizeBase, Color: lc})))
	}
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "radio", Cursor: scene.CursorPointer, Disabled: b.Disabled})

	selectIt := func() {
		if b.Disabled {
			return
		}
		// antd：点击已选中项不改变状态，但 Wave 波纹照常出现。
		if b.wave.press(th, true) {
			b.MarkDirty()
		}
		if b.Checked {
			return
		}
		b.Checked = true
		b.MarkDirty()
		if b.OnChange != nil {
			b.OnChange(true)
		}
		b.formNotifyChange()
	}
	h := b.tapHandler(ctx, b.Disabled, selectIt)
	b.attach(ctx, root, h, !b.Disabled)
	return root
}

// RadioButtons 是按钮形态单选组（antd Radio.Group optionType="button" 的
// outline 默认风格）：相邻按钮共享 1px 边框（-1 重叠、选中项浮于上层），
// 组首末外角圆角、内角方角；选中白底主色边与字、未选 hover 字转主色。
// 互斥由 Value 单值维护（组内点击即切换）。
type RadioButtons struct {
	controlBase
	Options  []string
	Value    int // 选中下标；-1 = 无
	Disabled bool
	OnChange func(int)

	waves    []waveState // 与 Options 等长（实例跨重建存活）
	hoverIdx int         // -1 = 无
}

// NewRadioButtons 创建按钮组单选。
func NewRadioButtons(options ...string) *RadioButtons {
	return &RadioButtons{Options: options, Value: -1, hoverIdx: -1}
}

// Build 实现 ui.Widget。
func (b *RadioButtons) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	font := ui.FontOf(th, th.Font.SizeBase)
	// antd Radio.Button：高 32、padding 0 15、行高 30、字号 14；
	// 宽 = 文本 + 30 padding + 2 边框（border-box）。
	type seg struct {
		lay   *text.Layout
		w, x  float32
		label string
	}
	segs := make([]seg, len(b.Options))
	total := float32(0)
	for i, opt := range b.Options {
		lay := text.LayoutText(opt, font, text.Options{})
		w := lay.Size.W + 32
		segs[i] = seg{lay: lay, w: w, x: total, label: opt}
		total += w
	}
	groupW := total - float32(len(segs)-1) // 相邻 -1 边框重叠
	root := scene.Stack().SetSize2(groupW, 32)
	root.SetHit(scene.HitSpec{Label: "radio-buttons"})
	if len(b.waves) < len(segs) {
		b.waves = make([]waveState, len(segs))
	}

	// 绘制顺序：未选中者在前、选中者在后（antd 选中项 z-index:1，
	// 共享边框线上选中色覆盖相邻未选中色）。
	order := make([]int, 0, len(segs))
	for i := range segs {
		if i != b.Value {
			order = append(order, i)
		}
	}
	if b.Value >= 0 && b.Value < len(segs) {
		order = append(order, b.Value)
	}
	for _, i := range order {
		s := segs[i]
		checked := i == b.Value
		hover := b.hoverIdx == i && !b.Disabled
		fill := th.Color.Surface
		border := th.Color.Border
		fg := th.Color.Text
		if b.Disabled {
			fill = th.Color.SurfaceDisabled
			border = th.Color.Border
			fg = th.Color.TextPlaceholder // antd colorTextDisabled #BFBFBF
		} else if checked {
			border = th.Color.Primary
			fg = th.Color.Primary
			if hover {
				border = th.Color.PrimaryHover
				fg = th.Color.PrimaryHover
			}
		} else if hover {
			fg = th.Color.Primary
		}
		corners := &scene.Corners{}
		if i == 0 {
			corners.TL, corners.BL = th.Radius.Base, th.Radius.Base
		}
		if i == len(segs)-1 {
			corners.TR, corners.BR = th.Radius.Base, th.Radius.Base
		}
		box := scene.Box(scene.BoxSpec{
			Fill:    scene.Solid(fill),
			Border:  scene.Stroke(border, 1),
			Corners: corners,
		}).SetSize2(s.w, 32)
		box.SetPositionKeepSize(true).SetStackPosition(geom.Pt(s.x-float32(i), 0))
		tv := scene.Text(scene.TextSpec{Src: s.label, Layout: s.lay, Color: fg})
		tv.SetPositionKeepSize(true)
		tv.SetStackPosition(geom.Pt((s.w-s.lay.Size.W)/2, (32-s.lay.Size.H)/2))
		box.Add(tv)
		// Wave（antd Radio.Button 同 Radio 波源：wave-quick，颜色随边框色）。
		if wn, _ := b.waves[i].build(ctx, &b.waves[i], b.MarkDirty, geom.Sz(s.w, 32), 0, th.Radius.Base, border); wn != nil {
			box.Add(wn)
		}
		box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "radio-button", Cursor: scene.CursorPointer, Disabled: b.Disabled})
		if ctx.Input != nil {
			wv, idx := &b.waves[i], i
			g := &ui.GestureDetector{OnTap: func(geom.Point) {
				if b.Disabled {
					return
				}
				// antd：点击已选中项值不变，但 Wave 照常出现。
				if wv.press(th, true) {
					b.MarkDirty()
				}
				if b.Value == idx {
					return
				}
				b.Value = idx
				b.MarkDirty()
				if b.OnChange != nil {
					b.OnChange(idx)
				}
				b.formNotifyChange()
			}}
			h := g.Handler()
			h.Enter = func(*input.PointerEvent) {
				if b.hoverIdx != idx {
					b.hoverIdx = idx
					b.MarkDirty()
				}
			}
			h.Leave = func(*input.PointerEvent) {
				if b.hoverIdx == idx {
					b.hoverIdx = -1
					b.MarkDirty()
				}
			}
			ctx.Input.Set(box, h)
		}
		root.Add(box)
	}
	b.attach(ctx, root, input.Handler{}, false)
	return root
}

// Switch 是开关（M8 对齐 antd：checkedChildren/unCheckedChildren 文案、
// loading 态、small 尺寸）。
type Switch struct {
	controlBase
	On                bool
	CheckedChildren   string // 开态文案（显示在滑块外侧）
	UnCheckedChildren string // 关态文案
	Loading           bool   // 加载中：旋转指示并忽略点击
	Small             bool   // antd size="small"（24×12）
	Disabled          bool
	OnChange          func(bool)

	wave waveState
}

// NewSwitch 创建开关。
func NewSwitch(on bool) *Switch { return &Switch{On: on} }

// Build 实现 ui.Widget。
func (b *Switch) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	// antd Switch tokens：trackMinWidth 44、trackHeight 22、handleSize 18
	//（上下内缩 2）；small：28×16、handle 12。
	trackW, trackH, knob := float32(44), float32(22), float32(18)
	if b.Small {
		trackW, trackH, knob = 28, 16, 12
	}
	// 轨道色直接取 antd Switch 语义（开=主色/悬停主色亮、关=中性灰），
	// 不经 VariantSoft——那个变体是"浅底标签"语义，会给开态返回
	// SurfaceSunken，蓝轨道在同类色舞台上隐形（M8 对照漏检）。
	track := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(bgOf(th, b.On, b.hover, b.Disabled || b.Loading)),
		Radius: trackH / 2,
	}).SetSize2(trackW, trackH)

	// 文案：显示在滑块对侧（antd checkedChildren/unCheckedChildren）。
	labelText := ""
	if b.On && b.CheckedChildren != "" {
		labelText = b.CheckedChildren
	} else if !b.On && b.UnCheckedChildren != "" {
		labelText = b.UnCheckedChildren
	}
	if labelText != "" && !b.Small {
		// antd switch-inner 文字 = fontSizeSM(12)。
		font := ui.FontOf(th, th.Font.SizeSM)
		lay := text.LayoutText(labelText, font, text.Options{})
		t := scene.Text(scene.TextSpec{Src: labelText, Layout: lay, Color: th.Color.OnPrimary})
		tx := float32(4)
		if b.On {
			tx = 2 // 滑块在右，文字靠左
		} else {
			tx = trackW - 2 - lay.Size.W - 2 // 滑块在左，文字靠右
		}
		t.SetPositionKeepSize(true).SetStackPosition(geom.Pt(tx, (trackH-lay.Size.H)/2))
		track.Add(t)
	}

	knobX := float32(2)
	if b.On {
		knobX = trackW - knob - 2
	}
	if b.Loading {
		ic := ctx.Build((&Icon{Name: "loading", Size: knob - 4, Color: th.Color.Primary, Spin: true}))
		ic.SetPositionKeepSize(true).SetStackPosition(geom.Pt(knobX+2, 2))
		track.Add(ic)
		if ctx.Scheduler != nil {
			ctx.Scheduler.RequestFrameIn(33 * time.Millisecond)
		}
	} else {
		k := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Surface), Radius: knob / 2}).SetSize2(knob, knob)
		k.SetPositionKeepSize(true).SetStackPosition(geom.Pt(knobX, (trackH-knob)/2))
		track.Add(k)
	}
	track.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "switch", Cursor: scene.CursorPointer, Disabled: b.Disabled})
	// Wave 波纹（antd Switch：正常时长；颜色随轨道色；loading 中点击仍有
	// 波纹——antd Wave 只被 disabled 关闭）。
	if wn, _ := b.wave.build(ctx, b, b.MarkDirty, geom.Sz(trackW, trackH), 0, trackH/2,
		bgOf(th, b.On, b.hover, b.Disabled || b.Loading)); wn != nil {
		track.Add(wn)
	}

	toggle := func() {
		if b.Disabled || b.Loading {
			return
		}
		b.On = !b.On
		b.MarkDirty()
		if b.OnChange != nil {
			b.OnChange(b.On)
		}
		b.formNotifyChange()
	}
	// 点击波纹在加载中也出现（antd 语义），toggle 内部自行拦截。
	h := b.tapHandler(ctx, b.Disabled, func() {
		if b.wave.press(th, false) {
			b.MarkDirty()
		}
		toggle()
	})
	b.attach(ctx, track, h, !b.Disabled)
	return track
}

// bgOf 取轨道语义色（antd Switch：开=主色，悬停=主色亮；关=中性灰，
// 即 colorTextQuaternary 的实色等价；禁用=浅灰轨道）。
func bgOf(th *theme.Data, on, hover, disabled bool) geom.Color {
	if disabled {
		return th.Color.SurfaceHover
	}
	if on {
		if hover {
			return th.Color.PrimaryHover
		}
		return th.Color.Primary
	}
	return th.Color.BorderStrong
}
