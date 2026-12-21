//go:build linux

package wayland

// 客户端自绘装饰（CSD）与 xdg-decoration 协商。
//
// GNOME/mutter 不自绘服务端装饰，Wayland 应用必须自绘标题栏；sway 等
// 提供 zxdg_decoration_manager_v1，则请求 server_side（由合成器绘制），
// 两路互斥。

import (
	"math"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

// csdTitleH 是客户端标题栏高度（surface-local px；缩放固定 1）。
const csdTitleH = 30

// ── zxdg_decoration_manager_v1 / zxdg_toplevel_decoration_v1 ─────────

// XdgDecorationManager 是 zxdg_decoration_manager_v1。
type XdgDecorationManager struct{ Object }

// NewXdgDecorationManager 绑定管理器（版本 1）。
func (r *Registry) NewXdgDecorationManager(g RegistryGlobal) *XdgDecorationManager {
	m := &XdgDecorationManager{}
	m.id = r.bind(g, 1, m)
	m.conn = r.conn
	return m
}

// GetToplevelDecoration 为 toplevel 创建装饰对象（new_id 先行）。
func (m *XdgDecorationManager) GetToplevelDecoration(top *XdgToplevel) *XdgToplevelDecoration {
	d := &XdgToplevelDecoration{}
	d.conn = m.conn
	d.id = m.conn.NewID()
	m.conn.objs[d.id] = d
	m.conn.newMsg(m.id, 1).u32(d.id).u32(top.id).Send()
	return d
}

// XdgToplevelDecoration 是 zxdg_toplevel_decoration_v1。
// Mode：0 未设、1 client_side、2 server_side。
type XdgToplevelDecoration struct {
	Object
	Mode uint32
	win  *Window // configure 结果回读：合成器选 client_side 时必须切 CSD
}

// SetMode 请求装饰模式（1=client_side、2=server_side）。
func (d *XdgToplevelDecoration) SetMode(mode uint32) {
	d.conn.newMsg(d.id, 1).u32(mode).Send()
}

func (d *XdgToplevelDecoration) handle(m *Msg) {
	if m.Op == 0 { // configure(mode)
		d.Mode = m.U32()
		if d.win != nil {
			d.win.applyDecorationMode(d.Mode)
		}
	}
}

// Destroy 销毁装饰对象。
func (d *XdgToplevelDecoration) Destroy() {
	if d.conn != nil {
		d.conn.newMsg(d.id, 0).Send()
		delete(d.conn.objs, d.id)
	}
}

// ── 标题栏像素绘制（Presenter 直接写入 staged BGRX 帧） ──────────────

// csdBarColor 由主题背景推导标题栏颜色（浅色压暗/深色提亮）。
func csdBarColor(bg geom.Color) geom.Color {
	sum := int(bg.R) + int(bg.G) + int(bg.B)
	sh := func(v uint8, d int) uint8 {
		n := int(v) + d
		if n < 0 {
			n = 0
		}
		if n > 255 {
			n = 255
		}
		return uint8(n)
	}
	if sum > 3*128 {
		return geom.Color{R: sh(bg.R, -16), G: sh(bg.G, -16), B: sh(bg.B, -16), A: 255}
	}
	return geom.Color{R: sh(bg.R, 24), G: sh(bg.G, 24), B: sh(bg.B, 24), A: 255}
}

func csdFgColor(bar geom.Color) geom.Color {
	if int(bar.R)+int(bar.G)+int(bar.B) > 3*128 {
		return geom.RGBA(48, 48, 48)
	}
	return geom.RGBA(222, 222, 222)
}

// csdGlyphs 是 5x7 ASCII 位图字体（小写/数字/常用符号；位 4=最左列）。
var csdGlyphs = map[byte][7]uint8{
	'a': {0b01110, 0b00001, 0b01111, 0b10001, 0b01111, 0, 0},
	'b': {0b10000, 0b10110, 0b11001, 0b10001, 0b11001, 0b10110, 0},
	'c': {0b00000, 0b01110, 0b10000, 0b10000, 0b10000, 0b01110, 0},
	'd': {0b00001, 0b01101, 0b10011, 0b10001, 0b10011, 0b01101, 0},
	'e': {0b00000, 0b01110, 0b10001, 0b11111, 0b10000, 0b01110, 0},
	'f': {0b00110, 0b01000, 0b11100, 0b01000, 0b01000, 0b01000, 0},
	'g': {0b00000, 0b01111, 0b10001, 0b10001, 0b01111, 0b00001, 0b01110},
	'h': {0b10000, 0b10000, 0b10110, 0b11001, 0b10001, 0b10001, 0},
	'i': {0b00100, 0b00000, 0b01100, 0b00100, 0b00100, 0b01110, 0},
	'j': {0b00010, 0b00000, 0b00110, 0b00010, 0b00010, 0b10010, 0b01100},
	'k': {0b10000, 0b10010, 0b10100, 0b11000, 0b10100, 0b10010, 0},
	'l': {0b01100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110, 0},
	'm': {0b00000, 0b11010, 0b10101, 0b10101, 0b10001, 0b10001, 0},
	'n': {0b00000, 0b10110, 0b11001, 0b10001, 0b10001, 0b10001, 0},
	'o': {0b00000, 0b01110, 0b10001, 0b10001, 0b10001, 0b01110, 0},
	'p': {0b00000, 0b10110, 0b11001, 0b10001, 0b11001, 0b10110, 0b10000},
	'q': {0b00000, 0b01101, 0b10011, 0b10001, 0b10011, 0b01101, 0b00001},
	'r': {0b00000, 0b10110, 0b11001, 0b10000, 0b10000, 0b10000, 0},
	's': {0b00000, 0b01110, 0b10000, 0b01110, 0b00001, 0b11110, 0},
	't': {0b01000, 0b11100, 0b01000, 0b01000, 0b01001, 0b00110, 0},
	'u': {0b00000, 0b10001, 0b10001, 0b10001, 0b10011, 0b01101, 0},
	'v': {0b00000, 0b10001, 0b10001, 0b10001, 0b01010, 0b00100, 0},
	'w': {0b00000, 0b10001, 0b10001, 0b10101, 0b10101, 0b01010, 0},
	'x': {0b00000, 0b10001, 0b01010, 0b00100, 0b01010, 0b10001, 0},
	'y': {0b00000, 0b10001, 0b10001, 0b01111, 0b00001, 0b01110, 0},
	'z': {0b00000, 0b11111, 0b00010, 0b00100, 0b01000, 0b11111, 0},
	'0': {0b01110, 0b10001, 0b10011, 0b10101, 0b11001, 0b10001, 0b01110},
	'1': {0b00100, 0b01100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110},
	'2': {0b01110, 0b10001, 0b00001, 0b00010, 0b00100, 0b01000, 0b11111},
	'3': {0b11110, 0b00001, 0b00001, 0b01110, 0b00001, 0b00001, 0b11110},
	'4': {0b00010, 0b00110, 0b01010, 0b10010, 0b11111, 0b00010, 0b00010},
	'5': {0b11111, 0b10000, 0b11110, 0b00001, 0b00001, 0b10001, 0b01110},
	'6': {0b00110, 0b01000, 0b10000, 0b11110, 0b10001, 0b10001, 0b01110},
	'7': {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b01000, 0b01000},
	'8': {0b01110, 0b10001, 0b10001, 0b01110, 0b10001, 0b10001, 0b01110},
	'9': {0b01110, 0b10001, 0b10001, 0b01111, 0b00001, 0b00010, 0b01100},
	'-': {0, 0, 0b11111, 0, 0, 0, 0},
	'_': {0, 0, 0, 0, 0, 0, 0b11111},
	'.': {0, 0, 0, 0, 0, 0b01100, 0b01100},
	' ': {},
}

func csdGlyph(c byte) ([7]uint8, bool) {
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	g, ok := csdGlyphs[c]
	return g, ok
}

// csdButton 是标题栏按钮位（按从右到左顺序）。
type csdButtonKind int

const (
	csdNone csdButtonKind = iota
	csdClose
	csdMaximize
	csdMinimize
)

// csdButtonWidth 是按钮点击区宽度。
const csdButtonWidth = 30

// csdButtonAt 返回 x 所在按钮（标题栏内）。
func csdButtonAt(x, w int) csdButtonKind {
	if w < csdButtonWidth*3 {
		return csdNone
	}
	switch {
	case x >= w-csdButtonWidth:
		return csdClose
	case x >= w-csdButtonWidth*2:
		return csdMaximize
	case x >= w-csdButtonWidth*3:
		return csdMinimize
	}
	return csdNone
}

// csdInactiveBar 非活动窗口标题条（向背景收敛、降低对比）。
func csdInactiveBar(bar, bg geom.Color) geom.Color {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*2 + int(b)) / 3) }
	return geom.Color{R: mix(bar.R, bg.R), G: mix(bar.G, bg.G), B: mix(bar.B, bg.B), A: 255}
}

// drawCSD 把标题栏画进整帧 BGRX 缓冲（stride = width*4；width/titleH 为
// 物理像素）。所有度量在 DIP（30px 标题栏/30px 按钮/13px 字体），按
// DeviceScale 放大绘制，保证 HiDPI 下清晰且尺寸正确。
func (win *Window) drawCSD(buf []byte, width, titleH int, bar, fg geom.Color, title string, maximized bool, hover, press csdButtonKind) {
	if titleH <= 0 || width <= 0 || len(buf) < width*4*titleH {
		return
	}
	s := win.Scale()
	if s <= 0 {
		s = 1
	}
	dipW := int(float32(width)/s + 0.5)
	dipH := int(float32(titleH)/s + 0.5)
	if dipW < 1 || dipH < 1 {
		return
	}
	put := func(x, y int, c geom.Color) {
		if x < 0 || y < 0 || x >= dipW || y >= dipH {
			return
		}
		x0 := int(float32(x) * s)
		y0 := int(float32(y) * s)
		x1 := int(float32(x+1)*s + 0.5)
		y1 := int(float32(y+1)*s + 0.5)
		for py := y0; py < y1; py++ {
			if py >= titleH {
				break
			}
			for px := x0; px < x1; px++ {
				if px >= width {
					break
				}
				o := (py*width + px) * 4
				buf[o+0], buf[o+1], buf[o+2], buf[o+3] = c.B, c.G, c.R, 0xFF
			}
		}
	}
	fill := func(x0, y0, x1, y1 int, c geom.Color) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				put(x, y, c)
			}
		}
	}
	fill(0, 0, dipW, dipH, bar)
	// 底部分隔线（在标题条底色上再压一档）。
	line := csdBarColor(bar)
	for x := 0; x < dipW; x++ {
		put(x, dipH-1, line)
	}
	// 按钮背景：hover 10% / pressed 18% 前景混合（成熟 CSD 语义：
	// 按下后移出取消，释放仅在同一按钮内生效）。
	blend := func(a, b geom.Color, pct int) geom.Color {
		m := func(x, y uint8) uint8 { return uint8((int(x)*(100-pct) + int(y)*pct) / 100) }
		return geom.Color{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: 255}
	}
	for _, kind := range []csdButtonKind{csdClose, csdMaximize, csdMinimize} {
		x0 := dipW - csdButtonWidth*int(kind)
		if kind == csdClose {
			x0 = dipW - csdButtonWidth
		} else if kind == csdMaximize {
			x0 = dipW - csdButtonWidth*2
		} else {
			x0 = dipW - csdButtonWidth*3
		}
		if press == kind {
			fill(x0, 0, x0+csdButtonWidth, dipH-1, blend(bar, fg, 18))
		} else if hover == kind {
			fill(x0, 0, x0+csdButtonWidth, dipH-1, blend(bar, fg, 10))
		}
	}
	// 标题文字：系统 UI 字体 + 平台字形掩版（灰度 AA）；字体后端不可用
	// 时退回 5x7 位图，保证裸环境仍可读。
	if !win.drawCSDTitleText(buf, width, titleH, fg, title) {
		drawCSDBitmapTitle(buf, width, titleH, fg, title, s)
	}
	// 按钮字形：最小化（─）、最大化（□/▣）、关闭（×），系统字体矢量。
	glyph := func(kind csdButtonKind, text string) {
		cx := dipW - csdButtonWidth/2 - csdButtonWidth*(int(kind)-1)
		if !win.drawCSDTextCentered(buf, width, titleH, fg, text, cx, dipH/2) {
			// 字体缺失时退回 10x10 线条图标。
			drawCSDLineIcon(buf, width, titleH, fg, kind, maximized)
		}
	}
	glyph(csdMinimize, "─")
	if maximized {
		glyph(csdMaximize, "▣")
	} else {
		glyph(csdMaximize, "□")
	}
	glyph(csdClose, "×")
}

// drawCSDLineIcon 是字体后端缺失时的线条按钮图标（10x10）。
func drawCSDLineIcon(buf []byte, width, titleH int, fg geom.Color, kind csdButtonKind, maximized bool) {
	put := func(x, y int, c geom.Color) {
		if x < 0 || y < 0 || x >= width || y >= titleH {
			return
		}
		o := (y*width + x) * 4
		buf[o+0], buf[o+1], buf[o+2], buf[o+3] = c.B, c.G, c.R, 0xFF
	}
	cx := width - csdButtonWidth + (csdButtonWidth-10)/2
	switch kind {
	case csdMinimize:
		cx = width - csdButtonWidth*3 + (csdButtonWidth-10)/2
		by := (titleH - 10) / 2
		for x := 0; x < 10; x++ {
			put(cx+x, by+5, fg)
		}
	case csdMaximize:
		cx = width - csdButtonWidth*2 + (csdButtonWidth-10)/2
		by := (titleH - 10) / 2
		for x := 0; x < 10; x++ {
			put(cx+x, by, fg)
			put(cx+x, by+9, fg)
		}
		for y := 0; y < 10; y++ {
			put(cx, by+y, fg)
			put(cx+9, by+y, fg)
		}
		if maximized {
			for x := 2; x < 8; x++ {
				put(cx+x, by+2, fg)
				put(cx+x, by+7, fg)
			}
			for y := 2; y < 8; y++ {
				put(cx+2, by+y, fg)
				put(cx+7, by+y, fg)
			}
		}
	case csdClose:
		by := (titleH - 10) / 2
		for i := 0; i < 10; i++ {
			put(cx+i, by+i, fg)
			put(cx+9-i, by+i, fg)
		}
	}
}

// drawCSDTitleText 用系统字体渲染标题（false=字符未画出，调用方回退位图）。
func (win *Window) drawCSDTitleText(buf []byte, width, titleH int, fg geom.Color, title string) bool {
	if win == nil || title == "" {
		return false
	}
	s := win.Scale()
	if s <= 0 {
		s = 1
	}
	dipW := float32(width) / s
	maxW := dipW - csdButtonWidth*3 - 20
	if maxW < 16 {
		return false
	}
	font := text.DefaultFont(13)
	layout := text.LayoutText(title, font, text.Options{MaxWidth: maxW, MaxLines: 1})
	if layout.Empty() || len(layout.Lines) == 0 {
		return false
	}
	dipH := float32(titleH) / s
	top := (dipH - layout.LineHeight) * 0.5
	if top < 0 {
		top = 0
	}
	baseline := top + layout.Lines[0].Baseline
	return win.drawCSDLayout(buf, width, titleH, fg, layout, 10, baseline)
}

// drawCSDTextCentered 以 (cx,cy)（DIP）为中心用系统字体绘制按钮字形。
func (win *Window) drawCSDTextCentered(buf []byte, width, titleH int, fg geom.Color, str string, cx, cy int) bool {
	if win == nil || str == "" {
		return false
	}
	font := text.DefaultFont(13)
	layout := text.LayoutText(str, font, text.Options{MaxWidth: 28, MaxLines: 1})
	if layout.Empty() || len(layout.Lines) == 0 {
		return false
	}
	top := float32(cy) - layout.LineHeight*0.5
	baseline := top + layout.Lines[0].Baseline
	originX := float32(cx) - layout.Size.W*0.5
	return win.drawCSDLayout(buf, width, titleH, fg, layout, originX, baseline)
}

// drawCSDLayout 把排版按 originX/baseline 合入标题条缓冲（灰度/ LCD 掩版）。
func (win *Window) drawCSDLayout(buf []byte, width, titleH int, fg geom.Color, layout *text.Layout, originX, baseline float32) bool {
	if win == nil || layout == nil || layout.Empty() || len(layout.Lines) == 0 {
		return false
	}
	prov := win.Services().GlyphMasks()
	if prov == nil {
		return false
	}
	line := layout.Lines[0]
	if len(line.Glyphs) == 0 {
		return false
	}
	s := win.Scale()
	if s <= 0 {
		s = 1
	}
	sizePx := layout.Font.Size * s
	if sizePx < 1 {
		sizePx = 13
	}
	drawn := false
	for _, g := range line.Glyphs {
		if g.Face == nil {
			continue
		}
		file, index, ok := text.FaceLocation(g.Face)
		if !ok {
			continue
		}
		gx := (originX + g.X) * s
		gy := (baseline + g.Y) * s
		baseX := int(math.Floor(float64(gx)))
		frac := int8(math.Round((float64(gx) - float64(baseX)) * 4))
		if frac >= 4 {
			baseX++
			frac = 0
		}
		mask, mw, mh, xoff, yoff, lcd, ok := prov.GlyphMask(file, index, g.GID, sizePx,
			[4]float32{1, 0, 0, 1}, frac, true)
		if !ok || mw <= 0 || mh <= 0 {
			// 彩色 emoji（FreeType CBDT）：灰度掩版不支持，改合成彩色位图。
			if cp, is := prov.(colorMaskProvider); is {
				if pix, cw, ch, cxo, cyo, cok := cp.ColorGlyphMask(file, index, g.GID, sizePx,
					[4]float32{1, 0, 0, 1}, frac); cok && cw > 0 && ch > 0 {
					px0 := baseX + cxo
					py0 := int(math.Floor(float64(gy)+0.5)) + cyo
					for row := 0; row < ch; row++ {
						dy := py0 + row
						if dy < 0 || dy >= titleH {
							continue
						}
						for col := 0; col < cw; col++ {
							dx := px0 + col
							if dx < 0 || dx >= width {
								continue
							}
							i := (row*cw + col) * 4
							if i+3 >= len(pix) {
								continue
							}
							a := int(pix[i+3])
							if a == 0 {
								continue
							}
							o := (dy*width + dx) * 4
							inv := 255 - a
							// pix 是预乘 BGRA：源已乘 alpha，不能再除 255（否则
							// 41→0，整只 emoji 变黑）。
							buf[o+0] = uint8(int(pix[i+0]) + int(buf[o+0])*inv/255)
							buf[o+1] = uint8(int(pix[i+1]) + int(buf[o+1])*inv/255)
							buf[o+2] = uint8(int(pix[i+2]) + int(buf[o+2])*inv/255)
							buf[o+3] = 0xFF
							drawn = true
						}
					}
					continue
				}
			}
			continue
		}
		px0 := baseX + xoff
		py0 := int(math.Floor(float64(gy)+0.5)) + yoff
		for row := 0; row < mh; row++ {
			dy := py0 + row
			if dy < 0 || dy >= titleH {
				continue
			}
			for col := 0; col < mw; col++ {
				dx := px0 + col
				if dx < 0 || dx >= width {
					continue
				}
				i := row*mw + col
				var cov int
				if lcd {
					if len(mask) < (i+1)*3 {
						continue
					}
					cov = (int(mask[i*3]) + int(mask[i*3+1]) + int(mask[i*3+2])) / 3
				} else {
					if i >= len(mask) {
						continue
					}
					cov = int(mask[i])
				}
				if cov <= 0 {
					continue
				}
				o := (dy*width + dx) * 4
				inv := 255 - cov
				buf[o+0] = uint8((int(fg.B)*cov + int(buf[o+0])*inv) / 255)
				buf[o+1] = uint8((int(fg.G)*cov + int(buf[o+1])*inv) / 255)
				buf[o+2] = uint8((int(fg.R)*cov + int(buf[o+2])*inv) / 255)
				buf[o+3] = 0xFF
				drawn = true
			}
		}
	}
	return drawn
}

// drawCSDBitmapTitle 是字体后端缺失时的最小可读标题（5x7 位图 2× DIP）。
func drawCSDBitmapTitle(buf []byte, width, titleH int, fg geom.Color, title string, scale float32) {
	if scale <= 0 {
		scale = 1
	}
	dipW := int(float32(width)/scale + 0.5)
	dipH := int(float32(titleH)/scale + 0.5)
	put := func(x, y int, c geom.Color) {
		if x < 0 || y < 0 || x >= dipW || y >= dipH {
			return
		}
		for py := int(float32(y) * scale); py < int(float32(y+1)*scale+0.5); py++ {
			for px := int(float32(x) * scale); px < int(float32(x+1)*scale+0.5); px++ {
				if px < 0 || py < 0 || px >= width || py >= titleH {
					continue
				}
				o := (py*width + px) * 4
				buf[o+0], buf[o+1], buf[o+2], buf[o+3] = c.B, c.G, c.R, 0xFF
			}
		}
	}
	const ts = 2
	tx, ty := 10, (dipH-7*ts)/2
	for _, r := range title {
		if tx+5*ts > dipW-csdButtonWidth*3-6 {
			break
		}
		c := byte(0)
		if r < 128 {
			c = byte(r)
		} else if r == '·' {
			c = '-'
		} else {
			continue
		}
		g, ok := csdGlyph(c)
		if !ok {
			tx += 6 * ts
			continue
		}
		for row := 0; row < 7; row++ {
			bits := g[row]
			for col := 0; col < 5; col++ {
				if bits&(1<<uint(4-col)) == 0 {
					continue
				}
				for dy := 0; dy < ts; dy++ {
					for dx := 0; dx < ts; dx++ {
						put(tx+col*ts+dx, ty+row*ts+dy, fg)
					}
				}
			}
		}
		tx += 6 * ts
	}
}

// ── 窗口侧命中/动作 ──────────────────────────────────────────────────

// csdEdges 返回 (x,y) 命中的缩放边（xdg_toplevel resize_edge 位：
// top=1 bottom=2 left=4 right=8）。
func csdEdges(x, y, w, h int) uint32 {
	const e = 8
	const corner = 12
	if x < 0 || y < 0 || x >= w || y >= h {
		return 0
	}
	ex, ey := e, e
	if (x < corner || x >= w-corner) && (y < corner || y >= h-corner) {
		ex, ey = corner, corner // 四角放大命中区（成熟 CSD 同语义）
	}
	var edges uint32
	if y < ey {
		edges |= 1
	}
	if y >= h-ey {
		edges |= 2
	}
	if x < ex {
		edges |= 4
	}
	if x >= w-ex {
		edges |= 8
	}
	return edges
}

// csdClickWindow 是双击判定窗口。
const csdClickWindow = 400 * time.Millisecond

// syncChromeState 把窗口状态推给 Presenter（标题栏重绘）。
func (w *Window) syncChromeState() {
	w.mu.Lock()
	p := w.presenter
	active, hover, press := w.active, w.hoverBtn, w.pressBtn
	tiled, full := w.tiled, w.fullscreen
	maximized := false
	if w.toplevel != nil {
		maximized = w.toplevel.Maximized
	}
	w.mu.Unlock()
	if p != nil {
		p.SetMaximizedState(maximized)
		p.SetChromeState(active, hover, press, tiled, full)
	}
}

// setActive 更新活动窗口态（wl_keyboard enter/leave / xdg activated）。
func (w *Window) setActive(active bool) {
	w.mu.Lock()
	if w.active == active {
		w.mu.Unlock()
		return
	}
	w.active = active
	w.mu.Unlock()
	w.syncChromeState()
}

// setHoverButton 更新标题栏按钮悬停态。
func (w *Window) setHoverButton(kind csdButtonKind) {
	w.mu.Lock()
	if w.hoverBtn == kind {
		w.mu.Unlock()
		return
	}
	w.hoverBtn = kind
	w.mu.Unlock()
	w.syncChromeState()
}

// setEdgeHover 标记/清除指针处于缩放边缘。
func (w *Window) setEdgeHover(on bool) {
	w.mu.Lock()
	w.edgeHover = on
	w.mu.Unlock()
}

// applyClientCursor 记录并按需应用引擎语义光标：指针在 CSD 标题栏或
// 缩放边缘时只记录（标题栏/边缘光标归壳），离开后由 restoreClientCursor
// 恢复（文本/手型/十字等不丢失）。
func (w *Window) applyClientCursor(k cursorKind) {
	w.mu.Lock()
	w.clientCursor = k
	block := w.edgeHover || (w.csdH > 0 && int(w.ptrY) < w.csdH)
	w.mu.Unlock()
	if block {
		return
	}
	w.app.setCursorKind(k)
}

// restoreClientCursor 离开边缘/标题栏后恢复引擎最近一次语义光标。
func (w *Window) restoreClientCursor() {
	w.mu.Lock()
	w.edgeHover = false
	k := w.clientCursor
	w.mu.Unlock()
	w.app.setCursorKind(k)
}

// ── 指针路由（标题栏/边缘归壳，客户区偏移后交引擎） ──────────────────

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (w *Window) leaveClientPointer() {
	w.mu.Lock()
	in := w.ptrInClient
	w.ptrInClient = false
	w.mu.Unlock()
	if in {
		if b := w.binder.Load(); b != nil {
			b.pointerLeave()
		}
	}
}

func (w *Window) inputEnter(sx, sy float32) {
	w.mu.Lock()
	w.ptrX, w.ptrY = sx, sy
	csd, sw, sh := w.csdH, w.surfaceW, w.surfaceH
	w.mu.Unlock()
	if csd > 0 {
		if e := csdEdges(int(sx), int(sy), sw, sh); e != 0 {
			w.setEdgeHover(true)
			w.setHoverButton(csdNone)
			w.app.setCursorKind(cursorForEdges(e))
		} else if int(sy) < csd {
			w.setEdgeHover(false)
			w.setHoverButton(csdButtonAt(int(sx), sw))
			w.app.setCursorKind(cursorKindArrow)
		} else {
			w.setEdgeHover(false)
			w.restoreClientCursor()
		}
	}
	if csd > 0 && int(sy) < csd {
		return
	}
	if b := w.binder.Load(); b != nil {
		if csd > 0 {
			sy -= float32(csd)
		}
		b.pointerEnter(sx, sy)
		w.mu.Lock()
		w.ptrInClient = true
		w.mu.Unlock()
	}
}

func (w *Window) inputLeave() {
	w.mu.Lock()
	w.ptrInClient = false
	w.edgeHover = false
	w.mu.Unlock()
	w.setHoverButton(csdNone)
	w.app.setCursorKind(cursorKindArrow)
	if b := w.binder.Load(); b != nil {
		b.pointerLeave()
	}
}

func (w *Window) inputMotion(sx, sy float32) {
	w.mu.Lock()
	w.ptrX, w.ptrY = sx, sy
	csd, sw, sh := w.csdH, w.surfaceW, w.surfaceH
	armed := w.moveArmed
	msX, msY := w.moveStartX, w.moveStartY
	w.mu.Unlock()
	if traceWL {
		tracef("csd: motion %.1f,%.1f surface=%dx%d csd=%d", sx, sy, sw, sh, csd)
	}
	w.updateCandidateHover(sx, sy)
	e := csdEdges(int(sx), int(sy), sw, sh)
	inTitle := csd > 0 && int(sy) < csd
	if csd > 0 {
		if inTitle && e == 0 {
			w.setHoverButton(csdButtonAt(int(sx), sw))
		} else {
			w.setHoverButton(csdNone)
		}
	}
	b := w.binder.Load()
	if b == nil {
		return
	}
	if csd == 0 {
		b.pointerMotion(sx, sy)
		return
	}
	if armed {
		if absF(sx-msX)+absF(sy-msY) > 6 {
			w.mu.Lock()
			serial := w.moveSerial
			w.moveArmed = false
			w.lastClick = time.Time{}
			w.mu.Unlock()
			if top := w.toplevel; top != nil {
				top.Move(w.app.seat.ID(), serial)
			}
		}
		return
	}
	// 缩放边缘优先（含标题栏内上边缘）：方向光标不得被标题栏箭头或
	// 引擎光标覆盖；离开边缘后恢复引擎语义光标（文本/手型等）。
	if e != 0 {
		w.setEdgeHover(true)
		w.app.setCursorKind(cursorForEdges(e))
	} else {
		w.setEdgeHover(false)
	}
	if inTitle {
		if e == 0 {
			w.app.setCursorKind(cursorKindArrow)
		}
		w.leaveClientPointer()
		return
	}
	if e == 0 {
		w.restoreClientCursor()
	}
	b.pointerMotion(sx, sy-float32(csd))
	w.mu.Lock()
	w.ptrInClient = true
	w.mu.Unlock()
}

func (w *Window) inputAxis(value float32, horizontal bool) {
	if w.candidateAxis(value, horizontal) {
		return
	}
	if b := w.binder.Load(); b != nil {
		b.inputAxis(value, horizontal)
	}
}

func (w *Window) inputAxis120(value120 int32, horizontal bool) {
	if w.candidateAxis(float32(value120)/120, horizontal) {
		return
	}
	if b := w.binder.Load(); b != nil {
		b.inputAxis120(value120, horizontal)
	}
}

// candidateAxis 候选面板内滚轮翻页（classicui WheelForPaging=true；横向不翻页）。
func (w *Window) candidateAxis(value float32, horizontal bool) bool {
	if horizontal {
		return false
	}
	w.mu.Lock()
	csd := w.csdH
	x, y := w.ptrX, w.ptrY
	w.mu.Unlock()
	if p := w.presenter; p != nil && p.CandVisible() {
		if kind, _ := p.CandidateHit(x, y); kind != 0 {
			if value > 0 {
				w.pageCandidate(true)
			} else if value < 0 {
				w.pageCandidate(false)
			}
			return true
		}
	}
	if csd > 0 && int(y) < csd {
		return true
	}
	return false
}

func (w *Window) inputButton(serial, button uint32, pressed bool) {
	w.mu.Lock()
	csd := w.csdH
	x, y := w.ptrX, w.ptrY
	sw, sh := w.surfaceW, w.surfaceH
	w.mu.Unlock()
	if traceWL {
		tracef("csd: button=%d pressed=%v serial=%d local=%.1f,%.1f surface=%dx%d csd=%d", button, pressed, serial, x, y, sw, sh, csd)
	}
	b := w.binder.Load()
	// 候选面板命中优先于客户区/窗口装饰（独立 popup 语义；SSD 下
	// csd=0 也不能把点击透传到编辑器）。
	if button == btnLeft {
		if !pressed {
			w.mu.Lock()
			cand := w.candPressed
			w.candPressed = false
			w.mu.Unlock()
			if cand {
				return
			}
		} else if w.candidateHit(x, y) {
			w.mu.Lock()
			w.candPressed = true
			w.mu.Unlock()
			return
		}
	}
	if csd == 0 {
		if b != nil {
			b.pointerButton(pressed)
		}
		return
	}
	inTitle := int(y) < csd
	if !pressed {
		w.mu.Lock()
		pb := w.pressBtn
		w.pressBtn = csdNone
		w.moveArmed = false
		in := w.ptrInClient
		w.mu.Unlock()
		if pb != csdNone {
			if csdButtonAt(int(x), sw) == pb {
				w.activateButton(pb)
			}
			w.syncChromeState()
			return
		}
		if b != nil && in {
			b.pointerButton(false)
		}
		return
	}
	// 右键标题栏 = 合成器窗口菜单（xdg_toplevel.show_window_menu）。
	if button == btnRight {
		if inTitle && w.toplevel != nil {
			w.toplevel.ShowWindowMenu(w.app.seat.ID(), serial, int32(x), int32(y))
		}
		return
	}
	if button != btnLeft {
		if b != nil {
			b.pointerButton(true)
		}
		return
	}
	// 边缘缩放（含标题栏内上边缘；角落命中区 12px）。
	if e := csdEdges(int(x), int(y), sw, sh); e != 0 && w.toplevel != nil {
		if traceWL {
			tracef("csd: resize edge=%d serial=%d", e, serial)
		}
		w.toplevel.Resize(w.app.seat.ID(), serial, e)
		return
	}
	if inTitle {
		if kind := csdButtonAt(int(x), sw); kind != csdNone {
			w.mu.Lock()
			w.pressBtn = kind
			w.pressSerial = serial
			w.mu.Unlock()
			w.syncChromeState()
			return
		}
		now := time.Now()
		w.mu.Lock()
		if !w.lastClick.IsZero() &&
			now.Sub(w.lastClick) < csdClickWindow &&
			absF(x-w.lastClickX) < 6 && absF(y-w.lastClickY) < 6 {
			w.lastClick = time.Time{}
			w.mu.Unlock()
			w.toggleMaximize()
			return
		}
		w.lastClick, w.lastClickX, w.lastClickY = now, x, y
		w.moveArmed = true
		w.moveSerial = serial
		w.moveStartX, w.moveStartY = x, y
		w.mu.Unlock()
		return
	}
	if b != nil {
		b.pointerButton(true)
	}
}

// activateButton 执行窗口控制按钮动作（释放且仍在同一按钮内）。
func (w *Window) activateButton(kind csdButtonKind) {
	switch kind {
	case csdClose:
		w.requestClose()
	case csdMaximize:
		w.toggleMaximize()
	case csdMinimize:
		if w.toplevel != nil {
			w.toplevel.SetMinimized()
		}
	}
}

func (w *Window) toggleMaximize() {
	if w.toplevel == nil {
		return
	}
	if w.toplevel.Maximized {
		w.toplevel.UnsetMaximized()
	} else {
		w.toplevel.SetMaximized()
	}
}

// requestClose 与 WM_DELETE 同语义（标题栏关闭按钮）。
func (w *Window) requestClose() {
	w.mu.Lock()
	closed := w.closed
	w.closed = true
	w.mu.Unlock()
	if closed {
		return
	}
	if b := w.binder.Load(); b != nil {
		b.disableTextInput()
	}
	if w.hooks.OnClose != nil {
		w.hooks.OnClose()
	}
	w.app.Quit()
}

// csdOffsetY 返回内容面相对 surface 的 y 偏移（text-input 光标矩形用）。
func (w *Window) csdOffsetY() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.csdH
}
