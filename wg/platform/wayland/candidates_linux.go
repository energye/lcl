//go:build linux

package wayland

// 客户端候选面板（fcitx ClientSideInputPanel 的 Wayland 渲染）。
//
// 对齐 fcitx classicui 默认主题/布局（theme.conf + inputwindow.cpp）：
//   - 默认横向列表（Vertical Candidate List=false），layoutHint 可覆盖；
//   - 白底 2px #c0c0c0 边框，文字黑，选中/悬停底 #808080、字白；
//   - 文字边距 5、内容边距 2，候选标签自带间隔；
//   - 可翻页时右下角绘制 prev/next 箭头，滚轮/点击翻页；
//   - 候选点选/悬停高亮，点击面板空白不透传到底层控件。

import (
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
)

// colorMaskProvider 是平台字形后端的可选彩色位图能力（CBDT emoji）。
type colorMaskProvider interface {
	ColorGlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8) (pixels []uint8, w, h, xoff, yoff int, ok bool)
}

const (
	candBorder        = 2
	candTextMargin    = 5
	candContentMargin = 2
	candPageW         = 16
	candPageH         = 24
)

type candLayout struct {
	rect  geom.Rect
	prev  geom.Rect
	next  geom.Rect
	items []geom.Rect
}

// refreshCandidates 请求重绘候选面板（叠加层只影响整帧合成）。
func (win *Window) refreshCandidates() {
	if b := win.binder.Load(); b != nil {
		if s, ok := b.sink.(platform.FullRepaintSink); ok {
			s.RequestFullRepaint()
		} else {
			b.sink.RequestFrame()
		}
	}
}

// showCandidates 是 textinput.CandidatePopupHost 的 Wayland 实现。
func (win *Window) showCandidates(winID uintptr, popup textinput.CandidatePopup) {
	p := win.presenter
	if p == nil {
		return
	}
	p.SetCandidates(popup)
	win.refreshCandidates()
}

// updateCandidateHover 按指针位置更新候选悬停（mature 面板 hover 优先于选中）。
func (win *Window) updateCandidateHover(x, y float32) {
	p := win.presenter
	if p == nil || !p.CandVisible() {
		return
	}
	kind, idx := p.CandidateHit(x, y)
	hover := -1
	if kind == 1 {
		hover = idx
	}
	if p.SetCandidateHover(hover) {
		win.refreshCandidates()
	}
}

// candidateHit 处理候选面板鼠标：返回 true 表示事件已消费。
func (win *Window) candidateHit(x, y float32) bool {
	p := win.presenter
	if p == nil || !p.CandVisible() {
		return false
	}
	kind, idx := p.CandidateHit(x, y)
	if traceWL {
		tracef("cand: hit(%.0f,%.0f) kind=%d idx=%d", x, y, kind, idx)
	}
	switch kind {
	case 0:
		return false
	case 1:
		win.selectCandidate(idx)
	case 2:
		win.pageCandidate(false)
	case 3:
		win.pageCandidate(true)
	}
	return true
}

func (win *Window) selectCandidate(idx int) {
	b := win.binder.Load()
	if b == nil || b.ti == nil {
		return
	}
	if svc := b.ti.Service(); svc != nil {
		if cc := svc.CandidateController(); cc != nil {
			_ = cc.SelectCandidate(idx)
		}
	}
}

func (win *Window) pageCandidate(next bool) {
	b := win.binder.Load()
	if b == nil || b.ti == nil {
		return
	}
	if svc := b.ti.Service(); svc != nil {
		if cc := svc.CandidateController(); cc != nil {
			if next {
				_ = cc.NextPage()
			} else {
				_ = cc.PrevPage()
			}
		}
	}
}

// drawCandidates 按 classicui 默认主题绘制候选面板；返回命中区域（DIP）。
// w,h 为物理缓冲尺寸；所有布局度量按 DIP 计算、按 DeviceScale 放大绘制。
func (win *Window) drawCandidates(buf []byte, w, h int, popup textinput.CandidatePopup,
	hover, csdH int, themeBG geom.Color) candLayout {
	var out candLayout
	if w <= 0 || h <= 0 || len(buf) < w*4*h {
		return out
	}
	s := win.Scale()
	if s <= 0 {
		s = 1
	}
	dipW := int(float32(w)/s + 0.5)
	dipH := int(float32(h)/s + 0.5)
	if len(popup.Items) == 0 {
		return win.drawAuxStatus(buf, w, h, popup, csdH, themeBG)
	}
	light := int(themeBG.R)+int(themeBG.G)+int(themeBG.B) > 3*128
	bg := geom.RGBA(255, 255, 255)
	fg := geom.RGBA(0, 0, 0)
	border := geom.RGBA(192, 192, 192)
	hlBG := geom.RGBA(128, 128, 128)
	hlFG := geom.RGBA(255, 255, 255)
	dim := geom.RGBA(230, 230, 230)
	arrow := geom.RGBA(192, 192, 192)
	if !light {
		bg = geom.RGBA(45, 45, 45)
		fg = geom.RGBA(235, 235, 235)
		border = geom.RGBA(90, 90, 90)
		hlBG = geom.RGBA(90, 90, 90)
		hlFG = geom.RGBA(255, 255, 255)
		dim = geom.RGBA(70, 70, 70)
		arrow = geom.RGBA(160, 160, 160)
	}
	font := text.DefaultFont(13)
	lineH := layoutLineHeight(font)

	type row struct {
		layout *text.Layout
		isAux  bool
		off    int
	}
	rows := make([]row, 0, len(popup.Items)+2)
	if popup.AuxUp != "" {
		lay := text.LayoutText(popup.AuxUp, font, text.Options{MaxWidth: 420, MaxLines: 1})
		rows = append(rows, row{layout: lay, isAux: true})
	}
	// classicui 默认 verticalCandidateList=false：NotSet 走横向；仅 Vertical 竖排。
	vertical := popup.Layout == 1
	maxTextW := float32(420)
	if !vertical {
		maxTextW = 200
	}
	for _, it := range popup.Items {
		lay := text.LayoutText(it.Label+it.Text, font, text.Options{MaxWidth: maxTextW, MaxLines: 1})
		rows = append(rows, row{layout: lay})
	}
	if popup.AuxDown != "" {
		lay := text.LayoutText(popup.AuxDown, font, text.Options{MaxWidth: 420, MaxLines: 1})
		rows = append(rows, row{layout: lay, isAux: true})
	}
	if len(rows) == 0 {
		return out
	}
	rowH := lineH + candTextMargin*2
	// 经典布局：竖向=每候选一行；横向=候选同一行，auxUp/auxDown 各自独立行。
	auxUp := popup.AuxUp != ""
	auxDown := popup.AuxDown != ""
	var rowsH int
	if vertical {
		for i := range rows {
			rows[i].off = i * rowH
		}
		rowsH = len(rows) * rowH
	} else {
		off := 0
		idx := 0
		if auxUp {
			rows[idx].off = 0
			off += rowH
			idx++
		}
		for i := idx; i < len(rows) && !rows[i].isAux; i++ {
			rows[i].off = off
		}
		off += rowH
		if auxDown {
			rows[len(rows)-1].off = off
			off += rowH
		}
		rowsH = off
	}
	pageW := 0
	if popup.HasPrev || popup.HasNext {
		pageW = candPageW * 2
	}
	textW := float32(0)
	if vertical {
		for _, r := range rows {
			if r.layout.Size.W > textW {
				textW = r.layout.Size.W
			}
		}
	} else {
		candSum := float32(0)
		auxMax := float32(0)
		for _, r := range rows {
			w := r.layout.Size.W + candTextMargin*2
			if r.isAux {
				if w > auxMax {
					auxMax = w
				}
			} else {
				candSum += w
			}
		}
		textW = candSum
		if auxMax > textW {
			textW = auxMax
		}
	}
	extraX := candTextMargin * 2
	if !vertical {
		extraX = 0 // 横向每个候选宽已含左右 textMargin
	}
	boxW := int(textW) + candContentMargin*2 + extraX + pageW + candBorder*2
	minW := 80
	if len(popup.Items) == 0 {
		// aux-only（Shift 切中英状态）按文本宽度收紧，不套候选列最小宽。
		minW = 24
	}
	if boxW < minW {
		boxW = minW
	}
	if boxW > dipW-8 {
		boxW = dipW - 8
	}
	boxH := rowsH + candContentMargin*2 + candBorder*2
	if boxH < 30 {
		boxH = 30
	}
	if boxH > dipH-8 {
		boxH = dipH - 8
	}
	ax := int(popup.Caret.Min.X)
	ay := int(popup.Caret.Min.Y) + csdH
	if ax+boxW > dipW-4 {
		ax = dipW - 4 - boxW
	}
	if ax < 4 {
		ax = 4
	}
	// 候选框默认显示在光标下方；下方放不下再翻到上方。
	by := ay + int(popup.Caret.H()) + 4
	if by+boxH > dipH-4 {
		by = ay - boxH - 4
	}
	if by < 4 {
		by = 4
	}
	out.rect = geom.RectXYWH(float32(ax), float32(by), float32(boxW), float32(boxH))

	put := func(x, y int, c geom.Color) {
		if x < 0 || y < 0 || x >= dipW || y >= dipH {
			return
		}
		for py := int(float32(y) * s); py < int(float32(y+1)*s+0.5); py++ {
			for px := int(float32(x) * s); px < int(float32(x+1)*s+0.5); px++ {
				if px < 0 || py < 0 || px >= w || py >= h {
					continue
				}
				o := (py*w + px) * 4
				buf[o+0], buf[o+1], buf[o+2], buf[o+3] = c.B, c.G, c.R, 0xFF
			}
		}
	}
	fill := func(x0, y0, x1, y1 int, c geom.Color) {
		for yy := y0; yy < y1; yy++ {
			for xx := x0; xx < x1; xx++ {
				put(xx, yy, c)
			}
		}
	}
	fill(ax, by, ax+boxW, by+boxH, bg)
	fill(ax, by, ax+boxW, by+candBorder, border)
	fill(ax, by+boxH-candBorder, ax+boxW, by+boxH, border)
	fill(ax, by, ax+candBorder, by+boxH, border)
	fill(ax+boxW-candBorder, by, ax+boxW, by+boxH, border)

	innerX := ax + candBorder + candContentMargin
	innerY := by + candBorder + candContentMargin
	textX0 := innerX + candTextMargin
	highlight := popup.Selected
	if hover >= 0 && hover < len(popup.Items) {
		highlight = hover
	}
	itemIdx := 0
	curX := float32(innerX)
	for _, r := range rows {
		rowY := innerY + r.off
		var rowRect geom.Rect
		if vertical {
			rowRect = geom.RectXYWH(float32(innerX), float32(rowY),
				float32(boxW-candBorder*2-candContentMargin*2-pageW), float32(rowH))
		} else if !r.isAux {
			rowRect = geom.RectXYWH(float32(int(curX)), float32(rowY),
				float32(int(r.layout.Size.W)+candTextMargin*2), float32(rowH))
		}
		isHL := !r.isAux && itemIdx == highlight
		if isHL && !rowRect.IsEmpty() {
			fill(int(rowRect.Min.X), int(rowRect.Min.Y), int(rowRect.Max.X), int(rowRect.Max.Y), hlBG)
		}
		col := fg
		if isHL {
			col = hlFG
		}
		baseline := float32(rowY) + (float32(rowH)-r.layout.LineHeight)*0.5
		if len(r.layout.Lines) > 0 {
			baseline += r.layout.Lines[0].Baseline
		}
		drawX := float32(textX0)
		if !vertical && !r.isAux {
			// 高亮框左右各 5px 对称 textMargin：文字在框内水平居中。
			drawX = curX + candTextMargin
		}
		win.drawCSDLayout(buf, w, h, col, r.layout, drawX, baseline)
		if !r.isAux {
			if !rowRect.IsEmpty() {
				out.items = append(out.items, rowRect)
			}
			itemIdx++
			if !vertical {
				curX += float32(rowRect.W())
			}
		}
	}
	// 翻页箭头（右下，classicui 同尺寸/位置；无可用变暗）。
	if pageW > 0 {
		prevX := ax + boxW - candBorder - candContentMargin - pageW
		nextX := prevX + candPageW
		arrowY := by + (boxH-candPageH)/2
		out.prev = geom.RectXYWH(float32(prevX), float32(arrowY), candPageW, candPageH)
		out.next = geom.RectXYWH(float32(nextX), float32(arrowY), candPageW, candPageH)
		drawArrow := func(r geom.Rect, left bool, enabled bool) {
			c := arrow
			if !enabled {
				c = dim
			}
			cx := int(r.Min.X) + 8
			cy := int(r.Min.Y) + 12
			// fcitx 默认 prev/next 是实心三角（底边在各行右/左侧，中心出尖）。
			for i := 0; i < 12; i++ {
				w := i + 1
				if i > 5 {
					w = 12 - i
				}
				for j := 0; j < w; j++ {
					px := cx + 2 - j
					if !left {
						px = cx - 2 + j
					}
					put(px, cy-6+i, c)
				}
			}
		}
		drawArrow(out.prev, true, popup.HasPrev)
		drawArrow(out.next, false, popup.HasNext)
	}
	return out
}

// drawAuxStatus 绘制 aux-only 状态条（Shift 切中英的“拼/英/en”提示）。
//
// fcitx 无候选时只发 auxUp/auxDown；这里用紧凑小条：小字号、窄边距、
// 文本水平/垂直居中，位置同样贴光标下方。
func (win *Window) drawAuxStatus(buf []byte, w, h int, popup textinput.CandidatePopup,
	csdH int, themeBG geom.Color) candLayout {
	var out candLayout
	lines := make([]string, 0, 2)
	if popup.AuxUp != "" {
		lines = append(lines, popup.AuxUp)
	}
	if popup.AuxDown != "" {
		lines = append(lines, popup.AuxDown)
	}
	if len(lines) == 0 {
		return out
	}
	sc := win.Scale()
	if sc <= 0 {
		sc = 1
	}
	dipW := int(float32(w)/sc + 0.5)
	dipH := int(float32(h)/sc + 0.5)
	light := int(themeBG.R)+int(themeBG.G)+int(themeBG.B) > 3*128
	bg := geom.RGBA(255, 255, 255)
	fg := geom.RGBA(0, 0, 0)
	border := geom.RGBA(192, 192, 192)
	if !light {
		bg = geom.RGBA(45, 45, 45)
		fg = geom.RGBA(235, 235, 235)
		border = geom.RGBA(90, 90, 90)
	}
	font := text.DefaultFont(12)
	lineH := layoutLineHeight(font)
	layouts := make([]*text.Layout, len(lines))
	maxW := float32(0)
	for i, s := range lines {
		lay := text.LayoutText(s, font, text.Options{MaxWidth: 240, MaxLines: 1})
		layouts[i] = lay
		if lay.Size.W > maxW {
			maxW = lay.Size.W
		}
	}
	const (
		padX    = 6
		padY    = 3
		borderW = 2
	)
	boxW := int(maxW) + padX*2 + borderW*2
	boxH := len(lines)*lineH + padY*2 + borderW*2
	if boxW < 20 {
		boxW = 20
	}
	ax := int(popup.Caret.Min.X)
	ay := int(popup.Caret.Min.Y) + csdH
	if ax+boxW > dipW-4 {
		ax = dipW - 4 - boxW
	}
	if ax < 4 {
		ax = 4
	}
	by := ay + int(popup.Caret.H()) + 4
	if by+boxH > dipH-4 {
		by = ay - boxH - 4
	}
	if by < 4 {
		by = 4
	}
	out.rect = geom.RectXYWH(float32(ax), float32(by), float32(boxW), float32(boxH))
	if traceWL {
		tracef("cand: aux box=%v text=%q", out.rect, strings.Join(lines, "/"))
	}
	put := func(x, y int, c geom.Color) {
		if x < 0 || y < 0 || x >= dipW || y >= dipH {
			return
		}
		for py := int(float32(y) * sc); py < int(float32(y+1)*sc+0.5); py++ {
			for px := int(float32(x) * sc); px < int(float32(x+1)*sc+0.5); px++ {
				if px < 0 || py < 0 || px >= w || py >= h {
					continue
				}
				o := (py*w + px) * 4
				buf[o+0], buf[o+1], buf[o+2], buf[o+3] = c.B, c.G, c.R, 0xFF
			}
		}
	}
	fill := func(x0, y0, x1, y1 int, c geom.Color) {
		for yy := y0; yy < y1; yy++ {
			for xx := x0; xx < x1; xx++ {
				put(xx, yy, c)
			}
		}
	}
	fill(ax, by, ax+boxW, by+boxH, bg)
	fill(ax, by, ax+boxW, by+borderW, border)
	fill(ax, by+boxH-borderW, ax+boxW, by+boxH, border)
	fill(ax, by, ax+borderW, by+boxH, border)
	fill(ax+boxW-borderW, by, ax+boxW, by+boxH, border)
	for i, lay := range layouts {
		lineTop := by + borderW + padY + i*lineH
		baseline := float32(lineTop) + (float32(lineH)-lay.LineHeight)*0.5
		if len(lay.Lines) > 0 {
			baseline += lay.Lines[0].Baseline
		}
		x := float32(ax) + (float32(boxW)-lay.Size.W)*0.5
		win.drawCSDLayout(buf, w, h, fg, lay, x, baseline)
	}
	return out
}

func layoutLineHeight(f text.Font) int {
	lay := text.LayoutText("国", f, text.Options{MaxLines: 1})
	if len(lay.Lines) > 0 {
		return int(lay.LineHeight + 0.5)
	}
	return 18
}
