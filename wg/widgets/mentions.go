package widgets

// ── Mentions 提及（M12 高级录入）─────────────────────────────────
//
// antd：<Mentions options defaultValue onChange placeholder prefix>
// 第一轮：**纯组合复用 Input**（Input 实例持久持有，HitLabel 自定义
// "mentions-input"——Input 注释明示此嵌入用法）+ 输入 "@" 弹选项
// 浮层（BandPopup+BottomStart，Select 同通道）+ 选项 **down 即执行**
// （浮层内 tap 配对不可靠结论）→ 插入 "@label " 到文本 + OnChange。
//
// 触发判定：OnChanged 文本末尾为 '@' 且面板未开 → 弹面板；
// 选项选中后文本末尾拼接 label+" "（antd 插入后跟分隔符）。
// 未实现（如实标注）：自动定位光标处的 @、多个 prefix（数组）、
// split 分隔、textarea 多行形态（Multiline 可经字段开启）、
// loading 选项、status/variant 定制（Input 字段透传可加）。
// 键盘上下选已交付（第一百三十二轮）：面板打开时 Input 的 Key 链
// 拦截 ↑↓Enter——↑↓ 移动高亮项（activeIdx+原地迁移渲染）、Enter
// 确认 pick；Esc 走浮层宿主关闭（DismissEsc 已有）。

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Mentions 是提及输入框（Input 组合 + @ 触发选项浮层）。
type Mentions struct {
	controlBase
	Options     []string // @ 候选（antd options 的 value/label 合一）
	Value       string
	Placeholder string
	Width       float32
	// Disabled 禁用（不可输入/开候选浮层）。
	Disabled bool
	// AllowClear 有值时显示清除图标（antd allowClear）。
	AllowClear bool
	// Variant 形态（转发到内部 Input，antd Mentions variant）。
	Variant InputVariant
	// Status 校验态（转发到内部 Input，antd Mentions status）。
	Status InputStatus
	// OnChange 文本变化（键入与选项插入都触发）。
	OnChange func(text string)

	input     *Input // 组合复用（持久实例——教训⑨）
	handle    overlay.Handle
	fb        feedbackHost
	anchor    *scene.Node
	panelOpen bool
	// activeIdx 键盘高亮项下标（↑↓ 移动、Enter 确认；-1=无高亮）。
	activeIdx int
	// panelCtx 面板槽位上下文（高亮迁移只刷新浮层 Slot）。
	panelCtx *ui.BuildContext
	// inserting 程序化插入标志：插入后的重建会再次走 OnChanged 路径
	// 前 Input.Value 已是新值，无需去重——保留字段供后续多前缀扩展。
	inserting bool
}

// mentionsRow 一行的节点与排版（诊断用）。
type mentionsRow struct {
	node   *scene.Node
	txt    *scene.Node
	src    string
	layout *text.Layout
}

// NewMentions 创建提及输入框。
func NewMentions(options []string) *Mentions {
	return &Mentions{Options: options, Placeholder: "输入 @ 唤起提及", Width: 260}
}

// Build 实现 ui.Widget：Input 组合（面板打开时 Key 链拦截 ↑↓Enter）。
func (m *Mentions) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(m)
	if m.input == nil {
		m.input = &Input{HitLabel: "mentions-input", Size: ui.SizeMedium, Height: ui.MetricsFor(nil, ui.SizeMedium).Height}
	}
	// 字段同步（持久实例跨 Build 复用）。子组件是独立槽位：属性变化需
	// 标脏才会重建（否则程序化赋值/清空后显示不更新）。
	if m.input.Value != m.Value {
		m.input.Value = m.Value
		m.input.MarkDirty()
	}
	effW := m.Width
	if effW <= 0 {
		effW = 260
	}
	if m.input.syncHostProps(hostInputProps{
		width: effW, height: ui.MetricsFor(nil, ui.SizeMedium).Height,
		placeholder: m.Placeholder, disabled: m.Disabled, allowClear: m.AllowClear,
		hitLabel: "mentions-input", size: ui.SizeMedium, variant: m.Variant, status: m.Status,
		fbIcon: m.formFeedbackIcon, fbColor: m.formFeedbackColor, fbSpin: m.formFeedbackSpin,
	}) {
		m.input.MarkDirty()
	}
	var inputNode *scene.Node
	m.input.OnChanged = func(s string) {
		m.Value = s
		if m.OnChange != nil {
			m.OnChange(s)
		}
		m.formNotifyChange()
		// 触发判定：文本末尾为 '@' → 弹选项浮层。
		// 自愈：panelOpen 与 handle 可能不一致（Show 异常返回 0 时 panelOpen
		// 被置 true 却无浮层登记）——只看 panelOpen 会让"再打 @ 不弹"，
		// rows 陈旧又让 ↓↓Enter 落空。handle==0 也视为未开，重开。
		if !m.Disabled && len(s) > 0 && s[len(s)-1] == '@' && (!m.panelOpen || m.handle == 0) {
			m.activeIdx = -1
			m.openPanel(ctx, inputNode)
		}
	}
	// 键盘上下选（antd 键盘交互）：面板打开时优先消费 ↑↓Enter——
	// Input 组合的 Key 链在 Build 后替换（白拿 Input 焦点/聚焦链）。
	m.input.OnKey = func(ev *input.KeyEvent) bool {
		if !m.panelOpen {
			return false
		}
		if ev.Kind == input.KeyUp {
			return false
		}
		switch ev.Code {
		case input.CodeDown:
			if m.activeIdx < len(m.Options)-1 {
				m.moveHighlight(m.activeIdx + 1)
			} else if m.activeIdx < 0 {
				m.moveHighlight(0)
			}
			return true
		case input.CodeUp:
			if m.activeIdx > 0 {
				m.moveHighlight(m.activeIdx - 1)
			} else if m.activeIdx < 0 {
				m.moveHighlight(len(m.Options) - 1)
			}
			return true
		case input.CodeEnter:
			if m.activeIdx >= 0 && m.activeIdx < len(m.Options) {
				m.pick(m.Options[m.activeIdx], ctx)
				return true
			}
		}
		return false
	}
	n := ctx.Build(m.input)
	m.anchor = n
	inputNode = n
	return n
}

// moveHighlight 高亮项迁移（状态驱动：刷新浮层 Slot 由 Build 渲染高亮底；
// 越界钳制：无行时保持 -1）。
func (m *Mentions) moveHighlight(idx int) {
	n := len(m.Options)
	if n == 0 {
		m.activeIdx = -1
		return
	}
	if idx < 0 {
		idx = -1
	}
	if idx > n-1 {
		idx = n - 1
	}
	if m.activeIdx == idx {
		return
	}
	m.activeIdx = idx
	if m.panelCtx != nil && m.panelCtx.InSlot() {
		m.panelCtx.RefreshSlot()
	} else if m.fb.host != nil && m.handle != 0 {
		m.fb.host.Refresh(m.handle)
	}
}

// Show 程序化弹出选项面板（测试/自动化用）。
func (m *Mentions) Show(ctx *ui.BuildContext) {
	if m.anchor != nil {
		m.openPanel(ctx, m.anchor)
	}
}

// IsOpen 返回选项面板是否打开。
func (m *Mentions) IsOpen() bool { return m.panelOpen }

// Close 关闭选项面板。
func (m *Mentions) Close() {
	if m.fb.host != nil {
		m.closePanel(nil)
	}
}

// openPanel 弹选项浮层（锚=Input 节点）。
func (m *Mentions) openPanel(ctx *ui.BuildContext, anchor *scene.Node) {
	if ctx == nil || ctx.Overlay == nil {
		return
	}
	// 已有登记浮层：先收起，按"重开"处理（切换分支语义——避免 panelOpen
	// 与 handle 不一致时旧面板残留挡住新面板）。无登记则直接建。
	if m.handle != 0 {
		ctx.Overlay.Close(m.handle)
		m.handle = 0
	}
	th := ctx.ThemeOr()
	_ = th
	if m.activeIdx < 0 {
		m.activeIdx = -1
	}
	w := m.Width
	if w <= 0 {
		w = 260
	}
	h := ctx.Overlay.Show(overlay.Entry{
		Offset:    geom.Pt(0, 4),
		Band:      theme.BandPopup,
		Anchor:    overlay.NodeAnchor(anchor),
		Placement: overlay.PlacementBottomStart,
		Size:      geom.Size{W: w, H: 0}, // 高自适应
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissEsc,
		Tag:       "mentions",
		OnClose: func() {
			m.handle = 0
			m.panelOpen = false
			m.panelCtx = nil
		},
		// 槽位上下文：高亮迁移/主题变更只重建浮层 Slot。
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			m.panelCtx = sc
			th := sc.ThemeOr()
			panel := scene.Flex(scene.Vertical, 0)
			panel.SetBox(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Border: scene.Stroke(th.Color.Border, 1),
				Radius: th.Radius.Base,
			})
			panel.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "mentions-panel"})
			for i, opt := range m.Options {
				i, opt := i, opt
				rowBox := scene.BoxSpec{}
				txtColor := th.Color.Text
				if i == m.activeIdx {
					rowBox = scene.BoxSpec{Fill: scene.Solid(th.Color.InfoBg)}
					txtColor = th.Color.Primary
				}
				row := scene.Box(rowBox)
				row.SetWidth(w)
				row.SetHeight(30)
				l := text.LayoutText(opt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
				txt := scene.Text(scene.TextSpec{Src: opt, Layout: l, Color: txtColor})
				txt.SetMargin(geom.InLTRB(12, (30-l.Size.H)/2, 0, 0))
				row.Add(txt)
				row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "mentions-option", Cursor: scene.CursorPointer})
				if sc.Input != nil {
					sc.Input.Set(row, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						// down 即执行（浮层内 tap 配对不可靠结论复用）。
						m.pick(opt, sc)
						return true
					}})
				}
				panel.Add(row)
			}
			return panel
		},
	})
	// panelOpen 只在真正登记成功后置位：Show 返回 0（逻辑错误/无宿主）
	// 时保持关闭态，下一次 @ 仍能重试。
	m.handle = h
	m.panelOpen = h != 0
}

// pick 选中选项：去掉触发 '@'、插入 "@label "，经 Input 重建同步文本。
func (m *Mentions) pick(opt string, ctx *ui.BuildContext) {
	base := m.Value
	if len(base) > 0 && base[len(base)-1] == '@' {
		base = base[:len(base)-1]
	}
	m.Value = base + "@" + opt + " "
	if m.input != nil {
		m.input.Value = m.Value
		m.input.MarkDirty()
	}
	m.MarkDirty() // Input 重建同步 editor 文本 + 触发框刷新
	if ctx != nil && ctx.Overlay != nil && m.handle != 0 {
		ctx.Overlay.Close(m.handle)
	}
	m.handle = 0
	m.panelOpen = false
	if m.OnChange != nil {
		m.OnChange(m.Value)
	}
	m.formNotifyChange()
}

// closePanel 关闭面板。
func (m *Mentions) closePanel(ctx *ui.BuildContext) {
	if m.handle != 0 && m.fb.host != nil {
		m.fb.host.Close(m.handle)
	}
	m.handle = 0
	m.panelOpen = false
}
