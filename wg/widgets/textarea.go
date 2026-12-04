package widgets

import (
	"math"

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
// 边界（如实）：折行（wrap 虚拟化）未做——超宽行视口裁剪；AutoSize 不适用
// 大文本（高度由 Height 固定）；只读态在 M4 追加。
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
	OnChanged func(string)

	editor *input.TextEditor
	keys   *input.TextKeyHandler

	scrollLine int32 // 顶部可见行
	dragSel    bool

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
	caret    *scene.Node
	bg       *scene.Node
	sb       *scene.Node // 滚动条轨道（无溢出时隐藏）
	scroller *Scrollbar
	reqFrame func()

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
)

// NewTextArea 创建多行输入（placeholder 可空）。
func NewTextArea(placeholder string) *TextArea {
	return &TextArea{Placeholder: placeholder, Width: 480, Height: 160}
}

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
	w.keys = input.NewTextKeyHandler(w.editor)
}

// onLiteEdited 是编辑后的低成本回调：默认不物化全文（视口只按行取文本）；
// 仅当外部订阅了 OnChanged 时才生成完整快照并同步 Value。
func (w *TextArea) onLiteEdited() {
	if w.OnChanged != nil {
		w.Value = w.editor.Value().Text
		w.OnChanged(w.Value)
	}
	w.refresh()
}

// Build 实现 ui.Widget。
func (w *TextArea) Build(ctx *ui.BuildContext) *scene.Node {
	w.ensureEditor()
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
	w.innerW = w.Width - 2*w.padX - scrollbarThickness - 4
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

	w.scroller = &Scrollbar{Axis: scene.Vertical, Length: w.innerH, Viewport: w.innerH}
	w.scroller.OnChange = func(v float32) {
		w.scrollLine = int32(math.Round(float64(v / w.lineH)))
		w.paintLines(false)
	}
	sbNode := w.scroller.Build(ctx)
	// 轨道同样必须保持 8×innerH：默认紧约束会把 8px 宽的轨道拉成整个
	// 文本框大小的灰块（真窗"右侧灰色区域"实证）。
	sbNode.SetPositionKeepSize(true)
	sbNode.SetStackPosition(geom.Pt(w.Width-scrollbarThickness-2, 2))
	root.Add(sbNode)
	w.sb = sbNode

	w.reqFrame = ctx.RequestFrame
	w.caretReporter = ctx.ReportCaret
	w.imeReporter = ctx.ReportIMECaret
	w.rootNode = root
	w.focusParent = ctx.Focus
	w.th = th
	w.tiConnect = ctx.TextInput
	w.menuCtx = ctx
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
		Enter:   func(*input.PointerEvent) {},
		Leave:   func(*input.PointerEvent) {},
	}, true)
	return root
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
	w.nSel[line] = input.TextRange{Start: -1} // 强制首次绘制
	w.nComp[line] = input.TextRange{}
	w.nClauses[line] = nil
	return n
}

// pruneCache 批量裁剪远离视口的行缓存（结构脏只发生在裁剪/大跳帧）。
func (w *TextArea) pruneCache() {
	if len(w.nodes) <= taCacheLimit {
		return
	}
	lo := w.scrollLine - taKeepAbove
	for line, n := range w.nodes {
		if line < lo {
			w.content.Remove(n)
			delete(w.nodes, line)
			delete(w.nSel, line)
			delete(w.nComp, line)
			delete(w.nClauses, line)
		}
	}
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
	rows := w.rowsVisible
	// 底部钳制按**像素量程**：maxTop×lineH ≤ 内容高−视口高。
	// 用 total−rows 会出现"rowsVisible 比实际可见行多算"（ceil+1 预取）
	// 导致末尾 1–2 行永远滚不到（真窗"最后一行无法完整显示"实证）。
	maxTop := int32(math.Ceil(float64(float32(total)*w.lineH-w.innerH) / float64(w.lineH)))
	if maxTop < 0 {
		maxTop = 0
	}
	if w.scrollLine > maxTop {
		w.scrollLine = maxTop
	}
	if w.scrollLine < 0 {
		w.scrollLine = 0
	}

	focus := w.editor.FocusPosition()
	caretLine := w.editor.LineOf(focus)
	// 插入符可见性：只有编辑/导航触发的刷新才把光标滚入视口；
	// 滚轮/滚动条滚动视口不能把光标拽回来。
	if ensureCaret {
		if caretLine < w.scrollLine {
			w.scrollLine = caretLine
		}
		if caretLine >= w.scrollLine+rows {
			w.scrollLine = caretLine - rows + 1
		}
	}

	sel := w.editor.Selection()
	comp := w.editor.Composing()
	compClauses := w.editor.ComposingClauses()
	length := w.editor.Len()
	selC := sel.Clamp(length)
	compC := comp.Clamp(length)
	selColor := th.Color.Primary.WithAlpha(0x40)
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

	// 视口 + 向前预取：只建/改进入视口的行。
	last := w.scrollLine + rows + taKeepBelow
	if last > total-1 {
		last = total - 1
	}
	for line := w.scrollLine; line <= last; line++ {
		node := w.ensureLineNode(line)
		src := visiblePrefix(w.editor.LineText(line), w.innerW-2, w.font)
		ls := w.editor.LineStart(line)
		nrun := int32(len([]rune(src)))
		le := ls + nrun // 节点只覆盖可视前缀；区间按前缀裁剪
		news, newe := sub(selC, ls, le)
		cs, ce := sub(compC, ls, le)
		selR, compR := input.TextRange{Start: news, End: newe}, input.TextRange{Start: cs, End: ce}
		if placeholder {
			lay := text.LayoutText(w.Placeholder, w.font, text.Options{})
			node.SetTextPaint(scene.TextSpec{Src: w.Placeholder, Layout: lay, Color: th.Color.TextPlaceholder})
			node.SetVisible(true)
			w.nSel[line] = input.TextRange{Start: -1}
			w.nClauses[line] = nil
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
		if node.Text() != nil && node.Text().Src == src && w.nSel[line] == selR &&
			w.nComp[line] == compR && textClausesEqual(w.nClauses[line], lc) {
			node.SetVisible(true)
			continue
		}
		var lay *text.Layout
		if prev := node.Text(); prev != nil && prev.Src == src && prev.Layout != nil {
			lay = prev.Layout // Src 未变（仅选区/组合/分段变）：复用排版
		} else {
			lay = text.LayoutText(src, w.font, text.Options{})
		}
		node.SetTextPaint(scene.TextSpec{Src: src, Layout: lay, Color: th.Color.Text, SelectionColor: selColor,
			SelStart: news, SelEnd: newe, ComposingStart: cs, ComposingEnd: ce,
			ComposingClauses: lc})
		node.SetVisible(true)
		w.nSel[line], w.nComp[line] = selR, compR
		w.nClauses[line] = lc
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
		w.contentLines = total
		w.content.SetSize2(w.innerW, float32(total)*w.lineH)
	}
	if off := float32(w.scrollLine) * w.lineH; off != w.lastOff {
		w.lastOff = off
		w.view.SetScrollOffset(off)
	}

	// 插入符与 IME 锚点。
	lineStart := w.editor.LineStart(caretLine)
	lineTxt := w.editor.LineText(caretLine)
	caretX := textWidth(lineTxt, int(focus-lineStart), w.font)
	if w.innerW > 0 && caretX > w.innerW-3 {
		// 无水平滚动：行尾（及前缀外）插入符钉在可视右缘。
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
		w.scroller.UpdateExtent(maxScroll, w.innerH, float32(w.scrollLine)*w.lineH)
		if w.sb != nil {
			w.sb.SetVisible(maxScroll > 0)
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
			rect := geom.RectXYWH(w.padX+caretX, w.padY+float32(caretLine-w.scrollLine)*w.lineH+(w.lineH-w.font.Size)/2, 2, w.font.Size)
			w.imeReporter(w, w.rootNode, rect)
		} else {
			w.imeReporter(w, nil, geom.Rect{})
		}
	}
}

// visiblePrefix 返回一行中能放进视口宽度的前缀（无水平滚动：超宽行只
// 排版可视前缀，模型与导航仍按整行）。倍增+二分测量，代价 ≈ O(前缀)
// 而不是整行 shaping——万字符行长行拖滑块时的决定性成本项。
func visiblePrefix(s string, maxW float32, font text.Font) string {
	rs := []rune(s)
	n := len(rs)
	if n == 0 || maxW <= 0 {
		return s
	}
	lo, hi := 0, 16
	for hi < n && text.Measure(string(rs[:hi]), font).W <= maxW {
		lo = hi
		hi *= 2
	}
	if hi > n {
		hi = n
	}
	if text.Measure(string(rs[:hi]), font).W <= maxW {
		return s
	}
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if text.Measure(string(rs[:mid]), font).W <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(rs[:lo])
}

// TopLine 返回顶部可见行号（诊断/测试用）。
func (w *TextArea) TopLine() int32 { return w.scrollLine }

// CachedLines 返回行缓存节点数（虚拟化断言用：只缓存视口附近的行）。
func (w *TextArea) CachedLines() int { return len(w.nodes) }

func (w *TextArea) onFocus(ev *input.FocusEvent) bool {
	if w.Disabled {
		return false
	}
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
	}
	w.refresh()
	return true
}

func (w *TextArea) onWheel(ev *input.WheelEvent) bool {
	if w.Disabled {
		return false
	}
	steps := int32(math.Round(float64(ev.Delta.Y / w.lineH)))
	if steps == 0 {
		if ev.Delta.Y > 0 {
			steps = 3
		} else if ev.Delta.Y < 0 {
			steps = -3
		}
	}
	w.scrollLine += steps
	w.paintLines(false)
	if w.reqFrame != nil {
		w.reqFrame()
	}
	return true
}

// onPointer 处理点击/拖选/双击选词/三击选行。
func (w *TextArea) onPointer(ev *input.PointerEvent) bool {
	if w.Disabled {
		return false
	}
	switch ev.Kind {
	case input.PointerMove:
		if w.dragSel {
			w.editor.ExtendTo(w.offsetAt(ev.Pos))
			return true
		}
		return false
	case input.PointerUp, input.PointerCancel:
		if w.dragSel {
			w.dragSel = false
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
		case ev.ClickCount == 2:
			w.editor.SelectWordAt(off)
			w.dragSel = true
		default:
			w.editor.SetSelection(input.RangeAt(off))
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

// offsetAt 把控件局部坐标换算成文档 rune 偏移（行 = y/lineH，列 = 前缀宽）。
func (w *TextArea) offsetAt(p geom.Point) int32 {
	// 控件局部 y → 可见行号（Scroll 已把内容上移 scrollLine 行）。
	line := w.scrollLine + int32((p.Y-w.padY)/w.lineH)
	if line < 0 {
		line = 0
	}
	if line > w.editor.LineCount()-1 {
		line = w.editor.LineCount() - 1
	}
	lx := p.X - w.padX
	if lx < 0 {
		lx = 0
	}
	col := int32(caretFromX(w.editor.LineText(line), lx, w.font))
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
	lineTxt := w.editor.LineText(line)
	colX := textWidth(lineTxt, int(cur-lineStart), w.font)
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
		txt := w.editor.LineText(target)
		col := int32(caretFromX(txt, goalX, w.font))
		moveTo(w.editor.LineStart(target) + col)
	}

	switch ev.Code {
	case input.CodeUp:
		moveLine(line-1, colX)
		return true
	case input.CodeDown:
		moveLine(line+1, colX)
		return true
	case input.CodePageUp:
		moveLine(line-w.rowsVisible, colX)
		return true
	case input.CodePageDown:
		moveLine(line+w.rowsVisible, colX)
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
