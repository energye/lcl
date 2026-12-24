package widgets

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// TextArea 是多行文本编辑控件（万行级虚拟化）。
//
// 结构对齐成熟方案（Qt QTextEdit 行缓存 + 滚动 blit / Scintilla 视口渲染）：
//   - **行缓存**：`lineNodes[line]` 持有该行 Text 节点，节点在内容坐标里的
//     位置固定为 line×行高；滚动只改 `scene.Scroll` 的偏移（纯滚动帧引擎
//     blit 已呈现像素、只重画新暴露边条），前进只新建进入视口的行，回滚
//     命中缓存零重排；
//   - **只 reshape 变化的行**：每帧对可见行比对 (文本, 选区, 组合) 行内子
//     区间，只有变化才 SetTextPaint（行排版缓存复用）；
//   - 编辑走静止路径：OnChanged → 原地刷新缓存行/插入符/IME 锚点/滚动，
//     不整页重建；`SetChangeLite` 避免每键物化全文。
//
// 边界（如实）：折行（wrap 虚拟化）未做——长行按水平窗口排版 + 水平滚动
// （逐字 advance 坐标系，见 hLine/hOff）；AutoSize 不适用大文本（高度由
// Height 固定）；只读态在 M4 追加。
type TextArea struct {
	controlBase
	Placeholder string
	Value       string
	Disabled    bool
	// ReadOnly 只读：可聚焦/选择/复制/全选，不可编辑；不拉起 IME。
	ReadOnly bool
	// Width/Height 是控件尺寸（DIP）；0 用默认（480×160）。
	Width, Height float32
	// LineHeight 覆盖行高；0 = 字号 × 1.5。
	LineHeight float32
	// MaxLength > 0 限制总 rune 数（超出截断尾部）。
	MaxLength int
	// VScrollbar/HScrollbar 纵/横滚动条显示策略（ScrollbarAuto 默认）。
	VScrollbar ScrollbarVisibility
	HScrollbar ScrollbarVisibility
	// ScrollbarThickness 覆盖滚动条粗细（0=组件默认），占位与轨道同源。
	ScrollbarThickness float32
	OnChanged          func(string)

	editor *input.TextEditor
	keys   *input.TextKeyHandler

	scrollLine int32   // 顶部可见行（= scrollPx/行高 派生，驱动虚拟化池）
	scrollPx   float32 // 视口纵向偏移（整像素；blit/量化契约）
	wheelAcc   float32 // 亚半步滚轮余量（高精度 delta 累积，GAP-WHEEL-HIPREC）
	hOff       float32
	maxLineW   float32
	hover      bool
	dragSel    bool
	dragMode   taDragMode
	dragSpan   input.TextRange  // 双击/三击按下时选中的初始词/行（拖动扩展的稳定端）
	dragPos    geom.Point       // 拖选最后指针位置（控件局部；自动滚动复用）
	dragTimer  *time.Timer      // 指针停在视口外时的重复步进（仅投递，不执行）
	dragRepeat time.Duration    // 重复间隔（0=50ms；测试可调大停用）
	showCtx    *ui.BuildContext // 最近 Build 上下文（拖选自动滚动投递用）
	// 目标列记忆（D4）：连续 ↑/↓/Page 沿用上次目标 x；插入符被点击/编辑/
	// 水平导航挪走后（当前位置 ≠ 上次纵向落点）自动按当前列重新取。
	xGoal   float32
	goalOff int32
	hasGoal bool
	// textDirty 标记自上轮 lite 回调以来发生过文本变更：lite 钩子对纯选区
	// 变化也会触发（绘制需要），但 OnChanged 只播报文本变更。
	textDirty bool

	font         text.Font
	th           *theme.Data
	lineH        float32
	padX, padY   float32
	innerW       float32
	innerH       float32
	rowsVisible  int32
	applied      bool
	contentLines int32
	lastOff      float32
	lastCaret    geom.Point

	view     *scene.Node           // KindScroll（裁剪 + 偏移 + blit）
	content  *scene.Node           // 行节点的内容容器（绝对行坐标）
	nodes    map[int32]*scene.Node // 行缓存
	nSel     map[int32]input.TextRange
	nComp    map[int32]input.TextRange
	nClauses map[int32][]scene.TextClause
	// 水平窗口化：每行 rune 序列与逐字 advance 前缀（cum[i]=前 i 个 rune
	// 的宽度，DIP）。窗口起点/滚动条量程/命中换算都走这套廉价度量；
	// 窗口内文字仍按 shaping 精确排版。
	hRunes     map[int32][]rune
	hCum       map[int32][]float32
	nodeX      map[int32]float32
	winSpan    map[int32][2]int32
	hLineCount int32
	hbarInit   bool
	maxWDirty  bool
	lastHOff   float32
	lastNeedH  bool
	needV      bool
	needH      bool
	caret      *scene.Node
	bg         *scene.Node
	sb         *scene.Node // 垂直滚动条轨道（无溢出时隐藏）
	hb         *scene.Node // 水平滚动条轨道（无溢出时隐藏）
	scroller   *Scrollbar
	hscroller  *Scrollbar
	reqFrame   func()

	caretReporter func(any, *scene.Node)
	imeReporter   func(any, *scene.Node, geom.Rect)
	menu          textContextMenu
	menuCtx       *ui.BuildContext
	rootNode      *scene.Node
	focusParent   *input.FocusManager
	tiConnect     ui.TextInputConnector
}

// 行缓存保留余量：视口上方保留的历史行（回滚命中缓存 → 纯滚动 blit），
// 下方预取一行；超出范围按批裁剪，避免长时间滚动后节点无限增长。
const (
	taKeepAbove  = 64
	taKeepBelow  = 8
	taCacheLimit = 600
	// 滚动条与内容之间的间隙 + 轨道外缘留白合计（仅在条显示时占位）。
	taBarGap = 4
	// 水平窗口左右保护像素：滚动窗口比视口多取一点，避免贴边字形被裁。
	taHGuard = 24
)

// taDragMode 是拖选的扩展粒度（普通字符 / 双击按词 / 三击按行）。
type taDragMode uint8

const (
	taDragChar taDragMode = iota
	taDragWord
	taDragLine
)

// taDragStepH 是水平自动滚动每步的像素量（DIP）。
const taDragStepH = 24

// taTabSize 是制表位宽度（空格数）。与 CSS tab-size/Chromium textarea
// 默认 8 一致：模型保留 `\t`，排版/命中按"空格列"量化到下一个制表位。
const taTabSize = 8

// taSpaceAdvance 返回字体的空格 advance（制表位的基本单位）。
func taSpaceAdvance(f text.Font) float32 { return text.Measure(" ", f).W }

// taTabSpaces 返回 x（DIP，行首起算）处 `\t` 展开成的空格数：
// 到下一个制表位（taTabSize 的整数倍空格列）。
func taTabSpaces(space, x float32) int {
	if space <= 0 {
		return 1
	}
	col := int(math.Round(float64(x / space)))
	n := taTabSize - col%taTabSize
	if n <= 0 {
		n = taTabSize
	}
	return n
}

// NewTextArea 创建多行输入（placeholder 可空）。
func NewTextArea(placeholder string) *TextArea {
	return &TextArea{Placeholder: placeholder, Width: 480, Height: 160}
}

// ScrollbarVisibility 是滚动条显示策略。
type ScrollbarVisibility uint8

const (
	// ScrollbarAuto 仅在内容溢出时显示（默认）；不显示时不占位。
	ScrollbarAuto ScrollbarVisibility = iota
	// ScrollbarAlways 始终显示并占位（无溢出时滑块占满轨道）。
	ScrollbarAlways
	// ScrollbarNever 不显示也不占位（滚轮/键盘照常滚动）。
	ScrollbarNever
)

// Editor 返回编辑模型（诊断/测试用）。
func (w *TextArea) Editor() *input.TextEditor {
	w.ensureEditor()
	return w.editor
}

func (w *TextArea) ensureEditor() {
	if w.editor != nil {
		return
	}
	w.editor = input.NewTextEditor(true)
	w.editor.SetValue(input.EditingValue{Text: w.Value})
	w.editor.SetChangeLite(w.onLiteEdited)
	// 编辑钩子只在文本真变更时触发（纯选区变化不回调）：顺带标记
	// textDirty，供 lite 回调区分"编辑"与"导航"。
	w.editor.AddEditListener(func(ch *input.EditChange, _, _ int32) {
		w.textDirty = true
		w.invalidateH(ch)
	})
	w.keys = input.NewTextKeyHandler(w.editor)
}

// onLiteEdited 是编辑后的低成本回调：默认不物化全文（视口只按行取文本）；
// 仅当外部订阅了 OnChanged 且本轮确有文本变更时才生成完整快照并同步 Value
// （导航/点击/滚动只刷新视口，不触发 OnChanged）。
func (w *TextArea) onLiteEdited() {
	dirty := w.textDirty
	w.textDirty = false
	if dirty && w.OnChanged != nil {
		w.Value = w.editor.Value().Text
		w.OnChanged(w.Value)
	}
	w.refresh()
}

// Build 实现 ui.Widget。
func (w *TextArea) Build(ctx *ui.BuildContext) *scene.Node {
	w.ensureEditor()
	if w.ReadOnly {
		// 运行时切只读：先结束组合与 IME（CancelComposing 在只读置位后
		// 会被拒绝），再置位拒绝后续编辑。
		w.editor.ReadOnly = false
		w.editor.CancelComposing()
		if w.tiConnect != nil {
			w.tiConnect.Blur(input.TextInputClientOf(w.editor))
		}
	}
	w.editor.ReadOnly = w.ReadOnly
	w.editor.MaxLen = int32(w.MaxLength)
	// Value 是**初值/受控输入**：只在首次 Build 应用；编辑后以编辑器为事实源。
	if !w.applied && w.Value != "" && w.editor.Len() == 0 {
		w.editor.SetValue(input.EditingValue{Text: w.Value})
	}
	w.applied = true
	th := ctx.ThemeOr()
	if !(w.Width > 0) {
		w.Width = 480
	}
	if !(w.Height > 0) {
		w.Height = 160
	}
	w.font = text.DefaultFont(14)
	w.lineH = w.LineHeight
	if !(w.lineH > 0) {
		w.lineH = w.font.Size * 1.5
	}
	w.padX, w.padY = 11, 6
	// 视口初始按无滚动条铺满内边距；真实占位由 layoutMetrics 按
	// 策略/溢出两趟收敛（滚动条尺寸取自组件配置，不写死常数）。
	w.innerW = w.Width - 2*w.padX
	w.innerH = w.Height - 2*w.padY
	if w.innerW < 16 {
		w.innerW = 16
	}
	if w.innerH < w.lineH {
		w.innerH = w.lineH
	}
	w.rowsVisible = int32(math.Ceil(float64(w.innerH/w.lineH))) + 1

	root := scene.Stack().SetSize2(w.Width, w.Height)
	root.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "textarea", Cursor: scene.CursorText, Disabled: w.Disabled})
	border, bg := th.Color.Border, th.Color.Surface
	if w.Disabled {
		border, bg = th.Color.Border, th.Color.SurfaceDisabled
	}
	w.bg = scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(bg),
		Border: scene.Stroke(border, 1),
		Radius: 4,
	}).SetSize2(w.Width, w.Height)
	root.Add(w.bg)

	w.content = scene.Stack().SetSize2(w.innerW, float32(w.editor.LineCount())*w.lineH)
	w.nodes = make(map[int32]*scene.Node, w.rowsVisible+taKeepBelow+8)
	w.nSel = make(map[int32]input.TextRange, w.rowsVisible+taKeepBelow+8)
	w.nComp = make(map[int32]input.TextRange, w.rowsVisible+taKeepBelow+8)
	w.nClauses = make(map[int32][]scene.TextClause, w.rowsVisible+taKeepBelow+8)
	w.hRunes = make(map[int32][]rune, w.rowsVisible+taKeepBelow+8)
	w.hCum = make(map[int32][]float32, w.rowsVisible+taKeepBelow+8)
	w.nodeX = make(map[int32]float32, w.rowsVisible+taKeepBelow+8)
	w.winSpan = make(map[int32][2]int32, w.rowsVisible+taKeepBelow+8)
	w.hLineCount = w.editor.LineCount()
	// 每次 Build 都重建滚动条/视口节点：本次的首次绘制必须重新应用量程、
	// 偏移与可见性（否则新节点默认 0 偏移/默认可见——空内容露出横向滑块、
	// 重建后滚动位置丢失的真窗实证）。
	w.hbarInit = false
	w.lastOff = -1
	w.view = scene.Scroll(scene.Vertical, w.content).SetSize2(w.innerW, w.innerH)
	// 绝对定位子节点默认被父内容区紧约束拉满（拖满整个文本框）：视口必须
	// 保持 innerW×innerH，否则裁剪与滚动 blit 都按放大后的矩形算——内容
	// 越界绘制、blit 搬错像素（万行滚动切行/花屏的根因）。
	w.view.SetPositionKeepSize(true)
	w.view.SetScrollPaintContent(true)
	w.view.SetStackPosition(geom.Pt(w.padX, w.padY))
	root.Add(w.view)

	w.caret = scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Text)}).SetSize2(2, w.lineH*0.9)
	w.caret.SetPositionKeepSize(true)
	w.caret.SetVisible(false)
	w.content.Add(w.caret)
	// lastCaret 是"位置未变不重设"的跨帧缓存；重建换了新插入符节点，
	// 节点默认在 (0,0)——不清哨兵会把"应挪到当前位置"误判成未变，
	// 插入符残留第一行左上（真窗：重建后光标位置错）。
	w.lastCaret = geom.Pt(-1, -1)

	w.scroller = &Scrollbar{Axis: scene.Vertical, Length: w.innerH, Viewport: w.innerH, Thickness: w.ScrollbarThickness}
	w.scroller.OnChange = func(v float32) {
		// 滚动条拖动/翻页是像素语义：整像素收口以保留滚动 blit。
		w.scrollPx = float32(math.Round(float64(v)))
		w.paintLines(false)
	}
	sbNode := ctx.Build(w.scroller)
	// 轨道同样必须保持 8×innerH：默认紧约束会把 8px 宽的轨道拉成整个
	// 文本框大小的灰块（真窗"右侧灰色区域"实证）。
	sbNode.SetPositionKeepSize(true)
	sbNode.SetStackPosition(geom.Pt(w.Width-w.scroller.ThicknessPx()-2, 2))
	root.Add(sbNode)
	w.sb = sbNode

	// 水平滚动条：量程 = 最长行宽 − 视口宽（最长行按已见行惰性跟踪）。
	hsc := &Scrollbar{Axis: scene.Horizontal, Length: w.innerW, Viewport: w.innerW, Thickness: w.ScrollbarThickness}
	hsc.OnChange = func(v float32) {
		w.hOff = v
		w.clampH()
		w.paintLines(false)
	}
	hbNode := ctx.Build(hsc)
	hbNode.SetPositionKeepSize(true)
	hbNode.SetStackPosition(geom.Pt(w.padX, w.padY+w.innerH+2))
	root.Add(hbNode)
	w.hscroller = hsc
	w.hb = hbNode

	w.reqFrame = ctx.RequestFrame
	w.showCtx = ctx
	w.caretReporter = ctx.ReportCaret
	w.imeReporter = ctx.ReportIMECaret
	w.rootNode = root
	w.focusParent = ctx.Focus
	w.th = th
	w.tiConnect = ctx.TextInput
	w.menuCtx = ctx
	w.applyChrome()
	w.paintLines(true)
	if w.reqFrame != nil {
		w.reqFrame()
	}
	if w.Disabled {
		w.editor.HitTestACP = nil
	} else {
		w.editor.HitTestACP = func(p geom.Point) (int32, bool) {
			b := root.BoundsInRoot()
			lp := geom.Pt(p.X-b.Min.X, p.Y-b.Min.Y)
			if lp.X < w.padX || lp.Y < w.padY || lp.X > w.padX+w.innerW || lp.Y > w.padY+w.innerH {
				return 0, false
			}
			return w.offsetAt(lp), true
		}
	}
	w.attach(ctx, root, input.Handler{
		Pointer: w.onPointer,
		Key:     w.onKey,
		Wheel:   w.onWheel,
		Focus:   w.onFocus,
		Enter: func(*input.PointerEvent) {
			if !w.Disabled && !w.hover {
				w.hover = true
				w.applyChrome()
			}
		},
		Leave: func(*input.PointerEvent) {
			if w.hover {
				w.hover = false
				w.applyChrome()
			}
		},
	}, true)
	if w.Disabled && w.focusParent != nil {
		// 运行时切禁用：清理焦点/IME（组合随失焦取消；处理器已重新 attach，
		// FocusOut 会走新树）。
		w.focusParent.Blur()
	}
	return root
}

// applyChrome 应用背景/边框的交互态（与 Input 同款 antd 语义：悬停主色亮、
// 焦点主色 + 2px 主色 10% 光晕、禁用禁用底）。只改绘制，不触发重排。
func (w *TextArea) applyChrome() {
	if w.bg == nil || w.th == nil {
		return
	}
	th := w.th
	border, fill := th.Color.Border, th.Color.Surface
	focused := w.focus != nil && w.focus.Focused()
	if w.Disabled {
		fill = th.Color.SurfaceDisabled
	} else if focused {
		border = th.Color.Primary
	} else if w.hover {
		border = th.Color.PrimaryHover
	}
	spec := scene.BoxSpec{Fill: scene.Solid(fill), Border: scene.Stroke(border, 1), Radius: 4}
	if focused && !w.Disabled {
		// antd 焦点光晕 `0 0 0 2px` 主色 10%：零模糊 + 2px spread 硬阴影
		// （与 Input 同款；模糊阴影会开滤镜层，组合期每键重卷积）。
		spec.Shadow = &scene.ShadowSpec{Dx: 0, Dy: 0, Spread: 2, Color: geom.RGBAa(22, 119, 255, 26)}
	}
	w.bg.SetBox(spec)
	w.bg.MarkNeedsPaint()
}

// refresh 是编辑后的原地刷新入口（挂到 editor.OnChanged）。
func (w *TextArea) refresh() {
	w.paintLines(true)
	if w.reqFrame != nil {
		w.reqFrame()
	}
}

// ensureLineNode 返回行缓存节点（不存在则创建，位置固定 line×行高）。
func (w *TextArea) ensureLineNode(line int32) *scene.Node {
	if n := w.nodes[line]; n != nil {
		return n
	}
	n := scene.Text(scene.TextSpec{Src: "", Color: w.th.Color.Text}).
		SetPositionKeepSize(true).
		SetStackPosition(geom.Pt(0, float32(line)*w.lineH))
	w.content.Add(n)
	w.nodes[line] = n
	w.nodeX[line] = 0
	w.nSel[line] = input.TextRange{Start: -1} // 强制首次绘制
	w.nComp[line] = input.TextRange{}
	w.nClauses[line] = nil
	return n
}

// pruneCache 批量裁剪远离视口的行缓存（结构脏只发生在裁剪/大跳帧）。
//
// 双向裁剪：只裁视口上方会让"先深到底、再逐步回顶"留下的下方旧行
// 无限堆积（顶底/深浅往返后缓存失控——GAP-CACHE-JUMP）；下方同样保留
// taKeepAbove 的余量，回滚滚动仍命中纯滚动 blit。
func (w *TextArea) pruneCache() {
	if len(w.nodes) <= taCacheLimit {
		return
	}
	lo := w.scrollLine - taKeepAbove
	hi := w.scrollLine + w.rowsVisible + taKeepAbove
	for line, n := range w.nodes {
		if line < lo || line > hi {
			w.content.Remove(n)
			delete(w.nodes, line)
			delete(w.nSel, line)
			delete(w.nComp, line)
			delete(w.nClauses, line)
			delete(w.hRunes, line)
			delete(w.hCum, line)
			delete(w.nodeX, line)
			delete(w.winSpan, line)
		}
	}
}

// hLine 返回行的 rune 序列与逐字 advance 前缀和（cum[i]=前 i 个 rune 宽，
// DIP）。首次访问时构建并更新 maxLineW（Scintilla 式惰性量程跟踪）。
func (w *TextArea) hLine(line int32) ([]rune, []float32) {
	if rs, ok := w.hRunes[line]; ok {
		return rs, w.hCum[line]
	}
	total := w.editor.LineCount()
	if line < 0 {
		line = 0
	}
	if line >= total {
		line = total - 1
	}
	rs := []rune(w.editor.LineText(line))
	adv := text.RunAdvances(rs, w.font)
	space := taSpaceAdvance(w.font)
	cum := make([]float32, len(rs)+1)
	for i, a := range adv {
		// 字形层 `\t` 无 advance（零宽）；按空格列展开到下一个制表位，
		// 与 displayWindow 的视觉展开逐空格等宽（命中/插入符/选区共用一套坐标）。
		if rs[i] == '\t' && space > 0 {
			a = float32(taTabSpaces(space, cum[i])) * space
		}
		cum[i+1] = cum[i] + a
	}
	w.hRunes[line] = rs
	w.hCum[line] = cum
	if cum[len(rs)] > w.maxLineW {
		w.maxLineW = cum[len(rs)]
	}
	return rs, cum
}

// displayWindow 把模型窗口 [start,end) 展开为可排版字符串：`\t` 按制表位
// 展开为空格（与 hLine 的逐字累计同宽），并返回"模型窗口索引→显示 rune
// 索引"的映射（长度 = 窗口 rune 数+1，选区/组合/分段按映射换到显示坐标）。
func (w *TextArea) displayWindow(rs []rune, cum []float32, start, end int32) (string, []int32) {
	n := end - start
	disp := make([]int32, n+1)
	hasTab := false
	for i := start; i < end; i++ {
		if rs[i] == '\t' {
			hasTab = true
			break
		}
	}
	if !hasTab {
		for i := int32(0); i <= n; i++ {
			disp[i] = i
		}
		return string(rs[start:end]), disp
	}
	space := taSpaceAdvance(w.font)
	var b strings.Builder
	b.Grow(int(n))
	var d int32
	for i := start; i < end; i++ {
		disp[i-start] = d
		if rs[i] == '\t' {
			k := int32(taTabSpaces(space, cum[i]))
			for j := int32(0); j < k; j++ {
				b.WriteByte(' ')
			}
			d += k
		} else {
			b.WriteRune(rs[i])
			d++
		}
	}
	disp[n] = d
	return b.String(), disp
}

// caretColAtX 把行内像素 x（行内绝对坐标）换算为最近的 rune 列，
// 用行前缀累计宽（与排版/命中同源，`\t` 制表位也一致）。
func (w *TextArea) caretColAtX(line int32, x float32) int32 {
	_, cum := w.hLine(line)
	n := len(cum) - 1
	if x <= 0 {
		return 0
	}
	if x >= cum[n] {
		return int32(n)
	}
	for i := 1; i <= n; i++ {
		if x < (cum[i-1]+cum[i])/2 {
			return int32(i - 1)
		}
	}
	return int32(n)
}

// invalidateH 在编辑后失效受影响行的水平度量缓存。
//
// 行数变化（换行增删、整篇替换）或平台编辑无精确区间（ch=nil）时整表
// 失效；普通行内编辑只删受影响行，下一次绘制按需重建（长行重建 ≈ 逐字
// advance，O(行 rune)，仅受影响行）。
func (w *TextArea) invalidateH(ch *input.EditChange) {
	if w.hRunes == nil {
		return
	}
	if ch == nil || w.editor.LineCount() != w.hLineCount {
		w.hRunes = make(map[int32][]rune, w.rowsVisible+taKeepBelow+8)
		w.hCum = make(map[int32][]float32, w.rowsVisible+taKeepBelow+8)
		w.nodeX = make(map[int32]float32, w.rowsVisible+taKeepBelow+8)
		w.winSpan = make(map[int32][2]int32, w.rowsVisible+taKeepBelow+8)
		w.hLineCount = w.editor.LineCount()
		w.maxWDirty = true
		return
	}
	lo := w.editor.LineOf(ch.Start) - 1
	hi := w.editor.LineOf(ch.NewEnd) + 1
	if lo < 0 {
		lo = 0
	}
	if n := w.editor.LineCount(); hi >= n {
		hi = n - 1
	}
	for line := lo; line <= hi; line++ {
		delete(w.hRunes, line)
		delete(w.hCum, line)
		delete(w.winSpan, line)
	}
	w.maxWDirty = true
}

// visibleLast 返回视口+预取的末行（与 paintLines 的绘制范围一致）。
func (w *TextArea) visibleLast() int32 {
	// 底部可见行 = floor((scrollPx+innerH)/行高)，再留预取余量。
	bottom := int32(math.Floor(float64((w.scrollPx + w.innerH) / w.lineH)))
	last := bottom + taKeepBelow
	if last > w.editor.LineCount()-1 {
		last = w.editor.LineCount() - 1
	}
	return last
}

// refreshMaxLineW 在编辑后按当前行缓存重算最长行宽（可增可减：
// 全选清空后必须归零，否则横向条永不消失）。
func (w *TextArea) refreshMaxLineW() {
	if !w.maxWDirty {
		return
	}
	w.maxWDirty = false
	maxW := float32(0)
	for _, cum := range w.hCum {
		if len(cum) > 0 {
			if v := cum[len(cum)-1]; v > maxW {
				maxW = v
			}
		}
	}
	w.maxLineW = maxW
}

// clampH 构建可见行度量并把 hOff 钳制到 [0, maxLineW−innerW]。
func (w *TextArea) clampH() {
	for line := w.scrollLine; line <= w.visibleLast(); line++ {
		w.hLine(line)
	}
	maxS := w.maxLineW - w.innerW
	if maxS < 0 {
		maxS = 0
	}
	if w.hOff < 0 {
		w.hOff = 0
	}
	if w.hOff > maxS {
		w.hOff = maxS
	}
}

// colAtX 把行内像素 x（含 hOff 的绝对坐标）换算为 rune 列。
func (w *TextArea) colAtX(line int32, x float32) int32 {
	rs, cum := w.hLine(line)
	if x <= 0 {
		return 0
	}
	if x >= cum[len(rs)] {
		return int32(len(rs))
	}
	i := sort.Search(len(cum), func(i int) bool { return cum[i] > x })
	if i <= 0 {
		return 0
	}
	return int32(i - 1)
}

// moveH 水平滚动 delta 像素（横向滚轮 / Shift+滚轮）。
func (w *TextArea) moveH(d float32) {
	w.hOff += d
	w.clampH()
	w.paintLines(false)
	if w.reqFrame != nil {
		w.reqFrame()
	}
}

// layoutMetrics 按滚动条策略与内容溢出决定视口尺寸与条占位。
//
// 尺寸一律取自滚动条组件自身配置（ThicknessPx），不在文本框里抄常数；
// 纵横两轴互相影响（右条出现缩短可用宽→可能触发底条，底条出现缩短
// 可用高→可能触发右条），用两趟迭代收敛。返回视口尺寸是否变化。
func (w *TextArea) layoutMetrics(total int32) bool {
	baseW := w.Width - 2*w.padX
	baseH := w.Height - 2*w.padY
	barT, hT := w.barThickness(), w.barThickness()
	if w.scroller != nil {
		barT = w.scroller.ThicknessPx()
	}
	if w.hscroller != nil {
		hT = w.hscroller.ThicknessPx()
	}
	contentH := float32(total) * w.lineH
	needV := w.VScrollbar == ScrollbarAlways
	needH := w.HScrollbar == ScrollbarAlways
	for pass := 0; pass < 2; pass++ {
		vW := baseW
		if needV {
			vW -= barT + taBarGap
		}
		if w.HScrollbar == ScrollbarAuto {
			needH = w.maxLineW > vW
		}
		vH := baseH
		if needH {
			vH -= hT + taBarGap
		}
		if w.VScrollbar == ScrollbarAuto {
			needV = contentH > vH
		}
	}
	if w.VScrollbar == ScrollbarNever {
		needV = false
	}
	if w.HScrollbar == ScrollbarNever {
		needH = false
	}
	nw, nh := baseW, baseH
	if needV {
		nw -= barT + taBarGap
	}
	if needH {
		nh -= hT + taBarGap
	}
	if nw < 16 {
		nw = 16
	}
	if nh < w.lineH {
		nh = w.lineH
	}
	changed := nw != w.innerW || nh != w.innerH
	w.needV, w.needH = needV, needH
	if changed {
		w.innerW, w.innerH = nw, nh
		w.rowsVisible = int32(math.Ceil(float64(nh/w.lineH))) + 1
		if w.content != nil {
			w.content.SetSize2(nw, contentH)
		}
		if w.view != nil {
			w.view.SetSize2(nw, nh)
		}
		if w.scroller != nil {
			w.scroller.SetLength(nh)
			maxS := contentH - nh
			if maxS < 0 {
				maxS = 0
			}
			w.scroller.UpdateExtent(maxS, nh, w.scrollPx)
		}
		if w.hscroller != nil {
			w.hscroller.SetLength(nw)
			maxSH := w.maxLineW - nw
			if maxSH < 0 {
				maxSH = 0
			}
			w.hscroller.UpdateExtent(maxSH, nw, w.hOff)
			w.hbarInit = true
			w.lastHOff, w.lastNeedH = w.hOff, w.needH
		}
		if w.hb != nil {
			w.hb.SetStackPosition(geom.Pt(w.padX, w.padY+nh+2))
		}
		// 视口尺寸变了：偏移需按新量程重新应用。
		w.lastOff = -1
	}
	if w.sb != nil {
		w.sb.SetVisible(needV)
	}
	if w.hb != nil {
		w.hb.SetVisible(needH)
	}
	return changed
}

// barThickness 返回配置的滚动条厚度（0=默认），供 Build 期占位与建条。
func (w *TextArea) barThickness() float32 {
	if w.ScrollbarThickness > 0 {
		return w.ScrollbarThickness
	}
	return scrollbarThickness
}

// paintLines 刷新行缓存、插入符、IME 锚点与滚动（不重建）。
func (w *TextArea) paintLines(ensureCaret bool) {
	if w.view == nil {
		return
	}
	th := w.th
	if th == nil {
		th = theme.Default()
	}
	total := w.editor.LineCount()
	// 预扫当前可见行（构建逐字宽度），让"最长行宽"参与滚动条占位判定；
	// 随后两趟收敛：右条出现会缩宽、底条出现会缩高，互相影响。
	w.refreshMaxLineW()
	for line := w.scrollLine; line <= w.visibleLast(); line++ {
		w.hLine(line)
	}
	w.layoutMetrics(total)
	// 纵向偏移是**像素级**（成熟编辑器语义）：行号只是虚拟化池窗口派生量。
	// 行对齐的 scrollLine 会在文档末尾留下半行被裁（末行永远看不全），
	// 像素偏移允许偏移停在 contentH−innerH，末行完整可见。整像素保证
	// PureScrollDelta/量化契约（blit 仍生效）。
	maxScrollPx := float32(total)*w.lineH - w.innerH
	if maxScrollPx < 0 {
		maxScrollPx = 0
	}
	if w.scrollPx < 0 {
		w.scrollPx = 0
	}
	if w.scrollPx > maxScrollPx {
		w.scrollPx = maxScrollPx
	}

	focus := w.editor.FocusPosition()
	caretLine := w.editor.LineOf(focus)
	// 插入符可见性：只有编辑/导航触发的刷新才把光标滚入视口；
	// 滚轮/滚动条滚动视口不能把光标拽回来。
	if ensureCaret {
		// 按**像素几何**保证插入符整行可见（文档末尾由 maxScrollPx 收口，
		// 末行仍可完整露出）。rowsVisible 含 ceil+1 预取行，用它判断会让
		// 视口外的插入符"看似可见"而不滚动（多行回车后看不到最新内容的
		// 真窗实证）。
		top := w.scrollPx
		cy := float32(caretLine) * w.lineH
		if cy < top {
			w.scrollPx = cy
		} else if cy+w.lineH > top+w.innerH {
			w.scrollPx = cy + w.lineH - w.innerH
		}
		if w.scrollPx > maxScrollPx {
			w.scrollPx = maxScrollPx
		}
		if w.scrollPx < 0 {
			w.scrollPx = 0
		}
	}
	w.scrollLine = int32(math.Floor(float64(w.scrollPx / w.lineH)))
	if w.scrollLine < 0 {
		w.scrollLine = 0
	}

	sel := w.editor.Selection()
	comp := w.editor.Composing()
	compClauses := w.editor.ComposingClauses()
	length := w.editor.Len()
	selC := sel.Clamp(length)
	compC := comp.Clamp(length)
	selColor := th.Color.Primary.WithAlpha(0x40)
	textColor := th.Color.Text
	if w.Disabled {
		textColor = th.Color.BorderStrong // antd 禁用文字色 rgba(0,0,0,.25)
	}
	placeholder := total == 1 && length == 0 && w.Placeholder != ""

	sub := func(r input.TextRange, ls, le int32) (int32, int32) {
		lim := le - ls
		s, e := r.Start-ls, r.End-ls
		if s < 0 {
			s = 0
		}
		if s > lim {
			s = lim
		}
		if e > lim {
			e = lim
		}
		if e < s {
			e = s
		}
		return s, e
	}

	// 水平：先构建可见行度量并钳制偏移（最长行惰性跟踪）；编辑/导航
	// 触发的 ensureCaret 还要把插入符滚入水平视口（滚轮不拽回光标）。
	w.clampH()
	if ensureCaret {
		lsC := w.editor.LineStart(caretLine)
		_, cumC := w.hLine(caretLine)
		col := focus - lsC
		if col < 0 {
			col = 0
		}
		if int(col) >= len(cumC) {
			col = int32(len(cumC) - 1)
		}
		cx := cumC[col]
		if cx < w.hOff+2 {
			w.hOff = cx - 2
		}
		if cx > w.hOff+w.innerW-6 {
			w.hOff = cx - w.innerW + 6
		}
		maxS := w.maxLineW - w.innerW
		if maxS < 0 {
			maxS = 0
		}
		if w.hOff < 0 {
			w.hOff = 0
		}
		if w.hOff > maxS {
			w.hOff = maxS
		}
	}

	// 视口 + 向前预取：只建/改进入视口的行（水平方向只排版可视窗口）。
	last := w.visibleLast()
	if last > total-1 {
		last = total - 1
	}
	moveLine := func(line int32, node *scene.Node, x float32) {
		// 水平位置未变不标脏：否则每次编辑器刷新都会把整屏行标记重绘
		// （逐键 19ms 实证）。Y 在行节点创建后恒定，只需比较 X。
		//
		// 必须确认表项存在：invalidateH 的行数变化分支会清空 nodeX 表，
		// 但节点保留旧 StackPosition——缺失项按零值比较会把"应挪到 0"的
		// 新位置误判成未变，旧水平偏移残留在节点上（真窗：横滚后回车
		// 首帧文字整体左移/插入符错位，滚动一次才纠正）。
		prev, ok := w.nodeX[line]
		if ok && prev == x {
			return
		}
		w.nodeX[line] = x
		node.SetStackPositionPaint(geom.Pt(x, float32(line)*w.lineH))
	}
	for line := w.scrollLine; line <= last; line++ {
		node := w.ensureLineNode(line)
		rs, cum := w.hLine(line)
		start := 0
		if w.hOff > 0 {
			start = sort.Search(len(cum), func(i int) bool { return cum[i] > w.hOff-taHGuard })
			if start > 0 {
				start--
			}
		}
		end := sort.Search(len(cum), func(i int) bool { return cum[i] >= w.hOff+w.innerW+taHGuard })
		if end > len(rs) {
			end = len(rs)
		}
		if end < start {
			end = start
		}
		moveLine(line, node, cum[start]-w.hOff)
		ls := w.editor.LineStart(line) + int32(start)
		nrun := int32(end - start)
		le := ls + nrun // 节点只覆盖可视窗口；区间按窗口裁剪
		news, newe := sub(selC, ls, le)
		cs, ce := sub(compC, ls, le)
		selR, compR := input.TextRange{Start: news, End: newe}, input.TextRange{Start: cs, End: ce}
		if placeholder {
			lay := text.LayoutText(w.Placeholder, w.font, text.Options{})
			moveLine(line, node, 0)
			node.SetTextPaint(scene.TextSpec{Src: w.Placeholder, Layout: lay, Color: th.Color.TextPlaceholder})
			node.SetVisible(true)
			w.nSel[line] = input.TextRange{Start: -1}
			w.nClauses[line] = nil
			delete(w.winSpan, line)
			continue
		}
		var lc []scene.TextClause
		if len(compClauses) > 0 {
			for _, cl := range compClauses {
				s, e := cl.Range.Start, cl.Range.End
				if s < ls {
					s = ls
				}
				if e > le {
					e = le
				}
				if e <= s {
					continue
				}
				k := scene.TextClauseInput
				switch cl.Kind {
				case input.CompClauseConverted:
					k = scene.TextClauseConverted
				case input.CompClauseTarget:
					k = scene.TextClauseTarget
				}
				lc = append(lc, scene.TextClause{Start: s - ls, End: e - ls, Kind: k})
			}
		}
		// 窗口区间未变且节点已排版、选区/组合/分段一致：无需取子串与
		// 逐行文本比较（稳态帧免去每行一次字符串分配与 O(n) 比较）。
		// 必须确认记录存在：空行窗口恰为 {0,0}，与缺失键的零值相同，
		// 只看值会把"编辑后变空、旧文本残留"的行当成已同步（真窗残字）。
		span := [2]int32{int32(start), int32(end)}
		prevSpan, hasSpan := w.winSpan[line]
		if hasSpan && prevSpan == span && node.Text() != nil && node.Text().Layout != nil &&
			w.nSel[line] == selR && w.nComp[line] == compR &&
			textClausesEqual(w.nClauses[line], lc) {
			node.SetVisible(true)
			continue
		}
		src, disp := w.displayWindow(rs, cum, int32(start), int32(end))
		var lay *text.Layout
		if prev := node.Text(); prev != nil && prev.Src == src && prev.Layout != nil {
			lay = prev.Layout // Src 未变（仅选区/组合/分段变）：复用排版
		} else {
			lay = text.LayoutText(src, w.font, text.Options{})
		}
		var lcDisp []scene.TextClause
		if len(lc) > 0 {
			lcDisp = make([]scene.TextClause, 0, len(lc))
			for _, cl := range lc {
				lcDisp = append(lcDisp, scene.TextClause{
					Start: disp[cl.Start], End: disp[cl.End], Kind: cl.Kind,
				})
			}
		}
		node.SetTextPaint(scene.TextSpec{Src: src, Layout: lay, Color: textColor, SelectionColor: selColor,
			SelStart: disp[news], SelEnd: disp[newe], ComposingStart: disp[cs], ComposingEnd: disp[ce],
			ComposingClauses: lcDisp})
		node.SetVisible(true)
		w.winSpan[line] = span
		w.nSel[line], w.nComp[line] = selR, compR
		w.nClauses[line] = lc
	}
	// 新进入窗口的行可能更宽（触发底条）：收敛一次，变化则补一帧。
	if w.layoutMetrics(total) && w.reqFrame != nil {
		w.reqFrame()
	}
	if placeholder {
		for line, n := range w.nodes {
			if line != 0 {
				n.SetVisible(false)
			}
		}
	}
	w.pruneCache()
	if total != w.contentLines {
		// 文本缩短（如全选多行后粘贴少量行）：越过新行数的缓存节点必须
		// 隐藏，否则旧行文本残留在视口（不可编辑），拖拽选区按模型坐标
		// 绘制还会错位（真窗反馈 textarea-paste-shrink-residue）。
		for line, n := range w.nodes {
			if line >= total {
				n.SetVisible(false)
			}
		}
		w.contentLines = total
		w.content.SetSize2(w.innerW, float32(total)*w.lineH)
	}
	if off := w.scrollPx; off != w.lastOff {
		w.lastOff = off
		w.view.SetScrollOffset(off)
	}

	// 插入符与 IME 锚点（水平坐标 = 行内绝对 advance − hOff）。
	lineStart := w.editor.LineStart(caretLine)
	_, cumCaret := w.hLine(caretLine)
	colCaret := focus - lineStart
	if colCaret < 0 {
		colCaret = 0
	}
	if int(colCaret) >= len(cumCaret) {
		colCaret = int32(len(cumCaret) - 1)
	}
	caretX := cumCaret[colCaret] - w.hOff
	if caretX < 0 {
		caretX = 0
	}
	if w.innerW > 0 && caretX > w.innerW-3 {
		caretX = w.innerW - 3
	}
	focused := w.focus != nil && w.focus.Focused()
	w.caret.SetVisible(focused && !w.Disabled)
	if focused {
		// 插入符消息只在真正聚焦时更新；位置未变不标脏（否则纯滚动帧被
		// 插入符位移判脏，blit 失效退化为整视口重画）。
		if pos := (geom.Point{X: caretX, Y: float32(caretLine) * w.lineH}); pos != w.lastCaret {
			w.lastCaret = pos
			w.caret.SetStackPositionPaint(pos)
		}
	}

	if w.scroller != nil {
		// Max = 可滚动距离（内容 − 视口），不是内容总高：Scrollbar 的
		// 滑块比例/位置都按 Max 与 Viewport 计算，传总高会得到"永远到
		// 不了底"的滑块（真窗滚动条量程错误实证）。
		maxScroll := float32(total)*w.lineH - w.innerH
		if maxScroll < 0 {
			maxScroll = 0
		}
		w.scroller.UpdateExtent(maxScroll, w.innerH, w.scrollPx)
		if w.sb != nil {
			w.sb.SetVisible(w.needV)
		}
	}
	// 水平条量程只在初始化或用户横向交互帧更新：编辑帧（ensureCaret）
	// 里量程随逐字宽度微调，滑块长度随之微变会把"编辑行 + 底部条"并集
	// 成整段重绘（逐键 10ms 实证）；hOff==0 时量程对显示无影响。
	// 可见性策略每帧应用（SetVisible 自带去重，不产生额外脏）。
	if w.hscroller != nil {
		// 量程/滑块只在初始化、非编辑帧、横向偏移变化、显示状态变化
		// 时更新：正常打字（hOff==0）不缩滑块，避免编辑行+底部条并集
		// 重绘（逐键 10ms 实证）；而回车归位/粘贴到末尾/清空导致
		// hOff 或可见状态变化时必须跟随。
		force := !w.hbarInit || !ensureCaret || w.hOff != w.lastHOff || w.needH != w.lastNeedH
		if force {
			maxScrollH := w.maxLineW - w.innerW
			if maxScrollH < 0 {
				maxScrollH = 0
			}
			w.hscroller.UpdateExtent(maxScrollH, w.innerW, w.hOff)
			w.lastHOff, w.lastNeedH = w.hOff, w.needH
			w.hbarInit = true
		}
		if w.hb != nil {
			w.hb.SetVisible(w.needH)
		}
	}
	if w.caretReporter != nil && w.caret != nil {
		if w.caret.Visible() {
			w.caretReporter(w, w.caret)
		} else {
			w.caretReporter(w, nil)
		}
	}
	if w.imeReporter != nil {
		if focused && !w.Disabled && !w.ReadOnly {
			rect := geom.RectXYWH(w.padX+caretX, w.padY+float32(caretLine)*w.lineH-w.scrollPx+(w.lineH-w.font.Size)/2, 2, w.font.Size)
			w.imeReporter(w, w.rootNode, rect)
		} else {
			w.imeReporter(w, nil, geom.Rect{})
		}
	}
}

// TopLine 返回顶部可见行号（诊断/测试用）。
func (w *TextArea) TopLine() int32 { return w.scrollLine }

// CachedLines 返回行缓存节点数（虚拟化断言用：只缓存视口附近的行）。
func (w *TextArea) CachedLines() int { return len(w.nodes) }

func (w *TextArea) onFocus(ev *input.FocusEvent) bool {
	if w.Disabled {
		return false
	}
	w.applyChrome()
	if ev.Kind == input.FocusIn {
		if w.tiConnect != nil && !w.ReadOnly {
			w.tiConnect.Focus(input.TextInputClientOf(w.editor), textinput.InputMultiline)
		}
	} else {
		if w.tiConnect != nil {
			w.tiConnect.Blur(input.TextInputClientOf(w.editor))
		}
		if w.imeReporter != nil {
			w.imeReporter(w, nil, geom.Rect{})
		}
		// D5：失焦把编辑结果同步回 Value——未订阅 OnChanged 时 Value 也
		// 保持可控（编辑中以 Editor 为事实源，失焦收口）。
		w.Value = w.editor.Value().Text
	}
	w.refresh()
	return true
}

func (w *TextArea) onWheel(ev *input.WheelEvent) bool {
	if w.Disabled {
		return false
	}
	// 横向滚轮（WM_MOUSEHWHEEL）直接滚水平；Shift+滚轮为横向的通用约定。
	if ev.Delta.X != 0 {
		w.moveH(ev.Delta.X)
		return true
	}
	if ev.Delta.Y != 0 && ev.Mods.Has(input.ModShift) {
		w.moveH(ev.Delta.Y)
		return true
	}
	// 滚轮是像素量：整格（≥ 半行）按行取整并清空亚半步余量；亚半步
	// delta（触控板/高精度滚轮）累积到半步再步进一行，不再强制放大成
	// ±3 行（GAP-WHEEL-HIPREC）。
	if math.Abs(float64(ev.Delta.Y)) >= float64(w.lineH)/2 {
		steps := int32(math.Round(float64(ev.Delta.Y / w.lineH)))
		w.wheelAcc = 0
		w.scrollPx += float32(steps) * w.lineH
	} else {
		w.wheelAcc += ev.Delta.Y
		if steps := int32(math.Round(float64(w.wheelAcc / w.lineH))); steps != 0 {
			w.wheelAcc -= float32(steps) * w.lineH
			w.scrollPx += float32(steps) * w.lineH
		}
	}
	w.paintLines(false)
	if w.reqFrame != nil {
		w.reqFrame()
	}
	return true
}

// onPointer 处理点击/拖选/双击选词/三击选行/右键菜单。
func (w *TextArea) onPointer(ev *input.PointerEvent) bool {
	if w.Disabled {
		return false
	}
	switch ev.Kind {
	case input.PointerMove:
		if w.dragSel {
			w.dragPos = ev.Pos
			w.dragUpdate()
			return true
		}
		return false
	case input.PointerUp, input.PointerCancel:
		if w.dragSel {
			w.dragSel = false
			w.dragMode = taDragChar
			w.stopDragScroll()
			return true
		}
		return false
	}
	if !ev.Down() {
		return false
	}
	// 先按**当前滚动位置**换算落点，再聚焦：FocusIn 的 refresh 会把
	// 光标滚入视口（滑动看文档时焦点事件会先把视口拽回旧光标行），
	// 先聚焦再换算会点到"滚动前的行号"（深滚动点击落错行的实证）。
	off := w.offsetAt(ev.Pos)
	w.dragPos = ev.Pos
	w.dragMode = taDragChar
	w.dragSpan = input.TextRange{}
	right := ev.Buttons.Has(input.ButtonRight)
	if right {
		// 右键：选区内保留选区，否则光标落到点击位置（随后弹菜单）。
		selr := w.editor.Selection()
		if selr.IsEmpty() || off < selr.Start || off > selr.End {
			w.editor.SetSelection(input.RangeAt(off))
		}
	} else {
		switch {
		case ev.ClickCount >= 3:
			w.editor.SelectLineAt(off)
			w.dragSel = true
			w.dragMode = taDragLine
			w.dragSpan = w.editor.Selection()
		case ev.ClickCount == 2:
			w.editor.SelectWordAt(off)
			w.dragSel = true
			w.dragMode = taDragWord
			w.dragSpan = w.editor.Selection()
		default:
			if ev.Mods.Has(input.ModShift) {
				// Shift+单击：从锚点扩展到点击处（成熟编辑器语义）。
				w.editor.ExtendTo(off)
			} else {
				w.editor.SetSelection(input.RangeAt(off))
			}
			w.dragSel = true
		}
	}
	if w.focus != nil && w.focusParent != nil {
		w.focusParent.Focus(w.focus)
	}
	if w.tiConnect != nil && !w.ReadOnly {
		w.tiConnect.Focus(input.TextInputClientOf(w.editor), textinput.InputMultiline)
	}
	if right {
		w.menu.Open(w.menuCtx, ev.PosRoot, textMenuItems(w.editor, w.ReadOnly))
	}
	return true
}

// dragUpdate 处理拖选移动：视口内直接扩展；越界时步进滚动并投影到视口边缘。
func (w *TextArea) dragUpdate() {
	x, y := w.dragPos.X-w.padX, w.dragPos.Y-w.padY
	if x < 0 || x > w.innerW || y < 0 || y > w.innerH {
		w.dragScrollStep()
		w.ensureDragScroll()
		return
	}
	w.stopDragScroll()
	w.extendDragTo(w.offsetAt(w.dragPos))
}

// dragScrollStep 拖选自动滚动一步（纵向一行 / 横向 taDragStepH），
// 并把选区焦点投影到视口边缘（指针越界的距离不放大跳变）。
// 指针停在边缘外时由重复定时器调用同一入口（真实宿主帧泵）。
func (w *TextArea) dragScrollStep() {
	x, y := w.dragPos.X-w.padX, w.dragPos.Y-w.padY
	if y < 0 {
		w.scrollPx -= w.lineH
	} else if y > w.innerH {
		w.scrollPx += w.lineH
	}
	if x < 0 {
		w.hOff -= taDragStepH
	} else if x > w.innerW {
		w.hOff += taDragStepH
	}
	maxV := float32(w.editor.LineCount())*w.lineH - w.innerH
	if maxV < 0 {
		maxV = 0
	}
	if w.scrollPx < 0 {
		w.scrollPx = 0
	}
	if w.scrollPx > maxV {
		w.scrollPx = maxV
	}
	w.clampH()
	ex, ey := w.dragPos.X, w.dragPos.Y
	if ex < w.padX {
		ex = w.padX
	}
	if ex > w.padX+w.innerW {
		ex = w.padX + w.innerW
	}
	if ey < w.padY {
		ey = w.padY
	}
	if ey > w.padY+w.innerH {
		ey = w.padY + w.innerH
	}
	wantPx, wantH := w.scrollPx, w.hOff
	w.extendDragTo(w.offsetAt(geom.Pt(ex, ey)))
	// 扩展触发 refresh（含插入符跟随），恢复步进偏移再按新偏移重画：
	// 自动滚动的量由指针/步进决定，不能被"滚入插入符"二次放大。
	w.scrollPx, w.hOff = wantPx, wantH
	w.paintLines(false)
	if w.reqFrame != nil {
		w.reqFrame()
	}
}

// extendDragTo 按拖选粒度（字符/词/行）把焦点扩展到 off。
//
// 词/行拖选以按下时选中的词/行为"初始段"：向两侧拖动时稳定端固定在初始段
// 的远侧（反向拖不会丢掉初始词/行，成熟编辑器语义）。
func (w *TextArea) extendDragTo(off int32) {
	switch w.dragMode {
	case taDragWord:
		wr := taWordRangeAt(w.editor, off)
		if off < w.dragSpan.Start {
			w.editor.SetSelection(input.RangeAt(w.dragSpan.End))
			w.editor.ExtendTo(wr.Start)
		} else {
			w.editor.SetSelection(input.RangeAt(w.dragSpan.Start))
			w.editor.ExtendTo(wr.End)
		}
	case taDragLine:
		line := w.editor.LineOf(off)
		if line < w.editor.LineOf(w.dragSpan.Start) {
			w.editor.SetSelection(input.RangeAt(w.dragSpan.End))
			w.editor.ExtendTo(w.editor.LineStart(line))
		} else {
			w.editor.SetSelection(input.RangeAt(w.dragSpan.Start))
			w.editor.ExtendTo(w.editor.LineEnd(line))
		}
	default:
		w.editor.ExtendTo(off)
	}
}

// ensureDragScroll 启动"指针停在视口外"的重复步进。
//
// 停留重复经 uiTimer 在 UI 线程执行（跨线程直接 paintLines 会与布局/
// 绘制并发读写节点表：真窗 fatal: concurrent map read and map write）。
// 无 UI 线程（headless）不做停留重复，只由移动事件同步驱动。
func (w *TextArea) ensureDragScroll() {
	if w.dragTimer != nil {
		return
	}
	d := w.dragRepeat
	if d <= 0 {
		d = 50 * time.Millisecond
	}
	uiTimer(w.showCtx, &w.dragTimer, d, w.dragScrollTick)
}

// dragScrollTick 是重复步进的执行入口（UI 线程；测试可直接调用以驱动停留语义）。
func (w *TextArea) dragScrollTick() {
	if !w.dragSel {
		return
	}
	x, y := w.dragPos.X-w.padX, w.dragPos.Y-w.padY
	if x >= 0 && x <= w.innerW && y >= 0 && y <= w.innerH {
		return
	}
	w.dragScrollStep()
	w.ensureDragScroll()
}

func (w *TextArea) stopDragScroll() {
	if w.dragTimer != nil {
		w.dragTimer.Stop()
		w.dragTimer = nil
	}
}

// taWordRangeAt 返回 pos 所在"词"的区间，语义与 input.TextEditor.SelectWordAt
// 一致：连续空白/连续非空白各算一段，词不跨行。
func taWordRangeAt(e *input.TextEditor, pos int32) input.TextRange {
	line := e.LineOf(pos)
	ls := e.LineStart(line)
	runes := []rune(e.LineText(line))
	n := int32(len(runes))
	if n == 0 {
		return input.RangeAt(ls)
	}
	if pos >= e.Len() {
		pos = e.Len() - 1
	}
	c := pos - ls
	if c < 0 {
		c = 0
	}
	if c >= n {
		c = n - 1
	}
	space := taWordSpace(runes[c])
	start, end := c, c+1
	for start > 0 && taWordSpace(runes[start-1]) == space {
		start--
	}
	for end < n && taWordSpace(runes[end]) == space {
		end++
	}
	return input.RangeOf(ls+start, ls+end)
}

func taWordSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

// offsetAt 把控件局部坐标换算成文档 rune 偏移（行 = y/lineH，列 = 前缀宽）。
func (w *TextArea) offsetAt(p geom.Point) int32 {
	// 控件局部 y → 文档行号（像素偏移语义：行 = floor((scrollPx+局部y)/行高)）。
	line := int32(math.Floor(float64((w.scrollPx + p.Y - w.padY) / w.lineH)))
	if line < 0 {
		line = 0
	}
	if line > w.editor.LineCount()-1 {
		line = w.editor.LineCount() - 1
	}
	lx := p.X - w.padX + w.hOff
	if lx < 0 {
		lx = 0
	}
	col := w.colAtX(line, lx)
	return w.editor.LineStart(line) + col
}

// onKey 先处理多行导航（上下/翻页/行首尾），其余交给 TextKeyHandler。
func (w *TextArea) onKey(ev *input.KeyEvent) bool {
	if w.Disabled {
		return false
	}
	// 组合期间普通编辑键归输入法（Enter 上屏/Tab 空格选词/方向键选候选）：
	// 不能让 navKey 先移动光标、也不能让焦点导航接管 Tab。
	if ev.Kind != input.KeyUp && !ev.Mods.Has(input.ModControl) && !ev.Mods.Has(input.ModAlt) &&
		!w.editor.Composing().IsEmpty() {
		return false
	}
	if ev.Kind != input.KeyUp && w.navKey(ev) {
		return true
	}
	if w.keys.Handle(ev) {
		if ev.Code == input.CodeTab && w.focusParent != nil {
			w.focusParent.HandleKey(ev)
		}
		return true
	}
	return w.focusParent != nil && w.focusParent.HandleKey(ev)
}

// navKey 处理 Up/Down/PageUp/PageDown/Home/End（含 Shift 扩选、Ctrl 文档首尾）。
func (w *TextArea) navKey(ev *input.KeyEvent) bool {
	cur := w.editor.FocusPosition()
	line := w.editor.LineOf(cur)
	lineStart := w.editor.LineStart(line)
	_, cumLine := w.hLine(line)
	ci := int(cur - lineStart)
	if ci < 0 {
		ci = 0
	}
	if ci > len(cumLine)-1 {
		ci = len(cumLine) - 1
	}
	colX := cumLine[ci]
	shift := ev.Mods.Has(input.ModShift)
	ctrl := ev.Mods.Has(input.ModControl)

	moveTo := func(off int32) {
		if shift {
			w.editor.ExtendTo(off)
		} else {
			w.editor.SetSelection(input.RangeAt(off))
		}
	}
	moveLine := func(target int32, goalX float32) {
		n := w.editor.LineCount()
		if target < 0 {
			target = 0
		}
		if target > n-1 {
			target = n - 1
		}
		col := w.caretColAtX(target, goalX)
		moveTo(w.editor.LineStart(target) + col)
	}
	// 纵向移动：连续移动沿用目标列（短行夹到行尾后，再回到长行不漂移）；
	// 当前位置与上次纵向落点不一致说明光标被其他操作挪过，按当前列重取。
	vertical := func(target int32) {
		goalX := colX
		if w.hasGoal && w.goalOff == cur {
			goalX = w.xGoal
		}
		moveLine(target, goalX)
		w.xGoal, w.goalOff, w.hasGoal = goalX, w.editor.FocusPosition(), true
	}
	// 有选区时普通 ↑/↓ 先折叠（左/上折起点，右/下折终点），不额外跨行。
	if !shift {
		if sel := w.editor.Selection(); !sel.IsEmpty() && !ctrl {
			switch ev.Code {
			case input.CodeUp:
				moveTo(sel.Start)
				return true
			case input.CodeDown:
				moveTo(sel.End)
				return true
			}
		}
	}

	switch ev.Code {
	case input.CodeUp:
		vertical(line - 1)
		return true
	case input.CodeDown:
		vertical(line + 1)
		return true
	case input.CodePageUp:
		vertical(line - w.rowsVisible)
		return true
	case input.CodePageDown:
		vertical(line + w.rowsVisible)
		return true
	case input.CodeHome:
		if ctrl {
			moveTo(0)
		} else {
			moveTo(lineStart)
		}
		return true
	case input.CodeEnd:
		if ctrl {
			moveTo(w.editor.Len())
		} else {
			moveTo(w.editor.LineEnd(line))
		}
		return true
	}
	return false
}

var _ ui.Widget = (*TextArea)(nil)
