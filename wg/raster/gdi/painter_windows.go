//go:build windows

package gdi

import (
	"os"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// Painter 把 GDI 文字通道接到 composite 的 TextPainter 接口上。
//
// 它内部维护一块 24bpp DIB（ClearType 需要 24/32bpp 的真实设备格式，且在
// 32bpp 上 GDI 会写坏 alpha），回放文字后把结果搬回目标缓冲。两条路径：
//
//   - 目标区域全不透明（主缓冲）：单趟白底往返，文字由 GDI 直接混进
//     已有像素，成本与实现都最简；
//   - 目标含透明像素（组层离屏）：黑白双底各渲染一次，从两趟的差里
//     逐通道提取文字覆盖率，按预乘合成回去。GDI 文字只写 RGB，直接
//     画进透明缓冲会把矩形写成不透明——双趟提取是文字能进组层
//     （透明度/裁剪蒙版/滤镜/缓存全部自动生效）的根本。
type Painter struct {
	dib   *DIB
	saved []byte // 黑底趟快照（BGR 三字节/像素，与 dib 同尺寸）
	areas []geom.Rect
	// cache 是文字行覆盖率缓存（P1）：命中时纯 Go 回放，跳过 GDI 光栅。
	cache *textCache
	// lineDIB 是单行 miss 时用的临时小 DIB（两趟渲染黑/白底）。
	lineDIB *DIB
	// pending 是两阶段回放的暂存行（复用切片避免每帧分配）。
	pending []cachedLine
}

// NewPainter 创建文字通道。
//
// WG_TEXT_CACHE=0 关闭文字行缓存（A/B 对照与回退用），此时走原 GDI 批量路径。
func NewPainter() *Painter {
	if os.Getenv("WG_TEXT_CACHE") == "0" {
		return &Painter{}
	}
	return &Painter{cache: newTextCache(0)}
}

// PaintText 实现 composite.TextPainter。
//
// 只转换**文字覆盖的矩形**，不做整帧往返：
// 一屏 1440×880 的 32bpp↔24bpp 来回转换约 250 万像素，实测占一帧开销的一半以上；
// 而文字通常只占几千像素。按矩形转换后，同一场景的转换量下降两个数量级。
//
// 转换与回放都是**批量**的：先把所有文字区域的像素搬进 DIB，再一次性回放
// 全部文字（TextPass 内部按"变化才重设"维护 GDI 状态），最后一次性搬回。
// 逐区域回放会让字体在每个区域开头被重新 SelectObject，触发 GDI 字体缓存抖动。
func (p *Painter) PaintText(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect) int {
	if dst == nil || dl == nil || !dl.HasText() {
		return 0
	}
	// P1 快路径：逐行覆盖率缓存。命中时纯 Go 回放，跳过 GDI 光栅化。
	// 未命中或含无法缓存的情形（空文本）时才走原 GDI 批量路径。
	if n, handled := p.paintCached(dst, dl, clip); handled {
		return n
	}
	if p.dib == nil || p.dib.W != dst.W() || p.dib.H != dst.H() {
		if p.dib != nil {
			p.dib.Delete()
			p.saved = nil
		}
		p.dib = NewDIB(dst.W(), dst.H(), 24)
		if p.dib == nil {
			return 0
		}
	}

	// 汇总文字指令覆盖的矩形（与裁剪求交），这就是需要格式转换的区域。
	p.areas = p.areas[:0]
	for _, cmd := range dl.Commands() {
		if cmd.Op != render.OpDrawText {
			continue
		}
		if a := cmd.Rect.Intersect(clip); !a.IsEmpty() {
			p.areas = append(p.areas, a.RoundOut())
		}
	}
	if len(p.areas) == 0 {
		return 0
	}

	// 快路径：目标区域全不透明（主缓冲清屏色不透明），单趟白底往返。
	if backingOpaque(dst, p.areas) {
		for _, a := range p.areas {
			toBGR24Rect(dst, p.dib, a)
		}
		n := TextPass(p.dib, dl, clip)
		if n == 0 {
			return 0
		}
		p.dib.Flush()
		for _, a := range p.areas {
			fromBGR24Rect(p.dib, dst, a)
		}
		return n
	}

	// alpha 路径：黑白双底各渲染一次，逐通道提取覆盖率后按预乘合成。
	//
	// 数学：黑底趟 P_b = a·C（预乘文字色），白底趟 P_w = P_b + (1-a)·255，
	// 所以 (P_w-P_b) 就是 255·(1-a)——"背景保留系数"，逐通道精确，
	// ClearType 彩色边缘保留，重叠文字栈的组合覆盖率也精确。
	// 两趟必须回放同一份 dl（同字体同坐标），几何才逐像素对齐。
	for _, a := range p.areas {
		fillDIBRect(p.dib, a, 0x00)
	}
	n := TextPass(p.dib, dl, clip)
	if n == 0 {
		return 0
	}
	p.dib.Flush()
	p.saved = saveDIBRects(p.dib, p.areas, p.saved)
	for _, a := range p.areas {
		fillDIBRect(p.dib, a, 0xFF)
	}
	TextPass(p.dib, dl, clip)
	p.dib.Flush()
	for _, a := range p.areas {
		compositeTextAlpha(dst, p.dib, p.saved, a)
	}
	return n
}

// backingOpaque 报告各矩形区域是否全部不透明（alpha=255）。
// 只扫文字覆盖的像素，主缓冲一次命中，成本可忽略。
//
// 主缓冲被不透明清屏填满时 Backing 已维护 Opaque 标记，直接短路——
// 省掉每帧对全部文字区域的逐像素扫描。
func backingOpaque(dst *raster.Backing, areas []geom.Rect) bool {
	if dst.Opaque() {
		return true
	}
	for _, r := range areas {
		x0, y0, x1, y1 := clampRect(r, dst.W(), dst.H(), dst.W(), dst.H())
		for y := y0; y < y1; y++ {
			row := dst.Row(y)
			for x := x0; x < x1; x++ {
				if row[x]>>24 != 255 {
					return false
				}
			}
		}
	}
	return true
}

// fillDIBRect 把 DIB 的矩形区域填成灰度 v（BGR 三字节同值）。
func fillDIBRect(d *DIB, r geom.Rect, v byte) {
	x0, y0, x1, y1 := clampRect(r, d.W, d.H, d.W, d.H)
	for y := y0; y < y1; y++ {
		row := d.Row(y)
		for x := x0; x < x1; x++ {
			row[x*3] = v
			row[x*3+1] = v
			row[x*3+2] = v
		}
	}
}

// saveDIBRects 把 DIB 的各矩形区域拷进 buf（BGR 三字节/像素），
// 返回复用/扩容后的 buf。作为黑底趟的快照。
func saveDIBRects(d *DIB, areas []geom.Rect, buf []byte) []byte {
	if len(buf) < d.W*d.H*3 {
		buf = make([]byte, d.W*d.H*3)
	}
	for _, r := range areas {
		x0, y0, x1, y1 := clampRect(r, d.W, d.H, d.W, d.H)
		for y := y0; y < y1; y++ {
			row := d.Row(y)
			copy(buf[(y*d.W+x0)*3:(y*d.W+x1)*3], row[x0*3:x1*3])
		}
	}
	return buf
}

// compositeTextAlpha 把黑底趟快照（saved）与白底趟（dib）的差作为文字
// 覆盖率，按预乘 source-over 合成进 dst 的矩形区域。
//
// 逐通道：inv = P_w - P_b 是 255·(1-a_ch)，out = P_b + inv·dst/255。
// alpha 字节取三通道覆盖率的最大值（inv 取最小），保证预乘不变式
// （RGB ≤ A）；ClearType 彩色边缘处三通道 a 不同，逐通道合成保住了
// 次像素着色，这是单覆盖率近似做不到的。
func compositeTextAlpha(dst *raster.Backing, d *DIB, saved []byte, r geom.Rect) {
	x0, y0, x1, y1 := clampRect(r, dst.W(), dst.H(), d.W, d.H)
	w := d.W
	for y := y0; y < y1; y++ {
		srow := d.Row(y)
		brow := saved[(y*w+x0)*3 : (y*w+x1)*3]
		drow := dst.Row(y)
		for x := x0; x < x1; x++ {
			i := (x - x0) * 3
			// 黑底趟 P_b（saved），白底趟 P_w（dib）
			pbb, pbg, pbr := int(brow[i]), int(brow[i+1]), int(brow[i+2])
			pwb := int(srow[x*3])
			pwg := int(srow[x*3+1])
			pwr := int(srow[x*3+2])
			invb, invg, invr := pwb-pbb, pwg-pbg, pwr-pbr // 255·(1-a_ch)
			a := 255 - mini3(invb, invg, invr)            // 覆盖率最大通道
			dp := drow[x]
			da := int(dp >> 24)
			or := pbr + invr*int((dp>>16)&0xFF)/255
			og := pbg + invg*int((dp>>8)&0xFF)/255
			ob := pbb + invb*int(dp&0xFF)/255
			oa := a + da*(255-a)/255
			// 量化取整可能让单通道略超 oa，夹一次保住预乘不变式。
			if or > oa {
				or = oa
			}
			if og > oa {
				og = oa
			}
			if ob > oa {
				ob = oa
			}
			drow[x] = uint32(oa)<<24 | uint32(or)<<16 | uint32(og)<<8 | uint32(ob)
		}
	}
}

func mini3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

func max3(a, b, c int) int {
	if b > a {
		a = b
	}
	if c > a {
		a = c
	}
	return a
}

// toBGR24Rect 把矩形区域从预乘 BGRA 转成 24bpp BGR（与白底合成）。
func toBGR24Rect(src *raster.Backing, d *DIB, r geom.Rect) {
	x0, y0, x1, y1 := clampRect(r, src.W(), src.H(), d.W, d.H)
	for y := y0; y < y1; y++ {
		srow := src.Row(y)
		drow := d.Row(y)
		for x := x0; x < x1; x++ {
			px := srow[x]
			a := px >> 24
			var rr, gg, bb uint32
			switch {
			case a == 255:
				rr, gg, bb = (px>>16)&0xFF, (px>>8)&0xFF, px&0xFF
			case a == 0:
				rr, gg, bb = 255, 255, 255
			default:
				// 预乘色与白底合成：out = premul + (255 - a)
				//（因为 premul 已经等于 unpremul*a/255，白底贡献 255*(255-a)/255）
				inv := uint32(255 - a)
				rr = min32(255, ((px>>16)&0xFF)+inv)
				gg = min32(255, ((px>>8)&0xFF)+inv)
				bb = min32(255, (px&0xFF)+inv)
			}
			drow[x*3] = byte(bb)
			drow[x*3+1] = byte(gg)
			drow[x*3+2] = byte(rr)
		}
	}
}

// fromBGR24Rect 把矩形区域从 24bpp BGR 转回不透明预乘 BGRA。
func fromBGR24Rect(d *DIB, dst *raster.Backing, r geom.Rect) {
	x0, y0, x1, y1 := clampRect(r, dst.W(), dst.H(), d.W, d.H)
	for y := y0; y < y1; y++ {
		srow := d.Row(y)
		drow := dst.Row(y)
		for x := x0; x < x1; x++ {
			bb := uint32(srow[x*3])
			gg := uint32(srow[x*3+1])
			rr := uint32(srow[x*3+2])
			drow[x] = 0xFF000000 | rr<<16 | gg<<8 | bb
		}
	}
}

// clampRect 把矩形裁到两边的像素范围内，返回半开区间。
func clampRect(r geom.Rect, w1, h1, w2, h2 int) (x0, y0, x1, y1 int) {
	x0, y0 = int(r.Min.X), int(r.Min.Y)
	x1, y1 = int(r.Max.X+0.5), int(r.Max.Y+0.5)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w1 {
		x1 = w1
	}
	if x1 > w2 {
		x1 = w2
	}
	if y1 > h1 {
		y1 = h1
	}
	if y1 > h2 {
		y1 = h2
	}
	return
}

// TextCacheStats 返回文字行缓存的命中/占用统计（诊断与门禁用）。
func (p *Painter) TextCacheStats() (hits, misses int, bytes int64) {
	return p.cache.stats()
}

// Close 释放内部 DIB。
func (p *Painter) Close() {
	if p.dib != nil {
		p.dib.Delete()
		p.dib = nil
	}
	if p.lineDIB != nil {
		p.lineDIB.Delete()
		p.lineDIB = nil
	}
	p.saved = nil
}

func min32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

// ── P1：逐行覆盖率缓存路径 ──────────────────────────────────────────

// cachedLine 是待回放的一行（两阶段绘制用：先确保全部行可用，再统一混合）。
type cachedLine struct {
	e         *lineEntry
	left, top int
	clip      geom.Rect
}

// paintCached 尝试用逐行缓存回放全部文字。
//
// 返回 (绘制行数, handled)。handled=false 表示无法走缓存路径（退回原
// GDI 批量路径），仅发生在临时 DIB 分配失败（极端内存压力）。
//
// 每条 DrawText 的每一行独立缓存：键=(字体,行文本,颜色,DPI)。命中则用
// Pb/Pw 两趟像素对目标背景回放；未命中则用临时 DIB 渲染黑/白两趟、扫描
// 真实墨迹范围裁剪后存入缓存，再回放。
//
// 两阶段：先查/渲染全部行（不碰目标像素），全部就绪后才统一混合。若中途
// 失败退回 TextPass 时目标还没有被本函数画过——否则已混合的行会被 GDI
// 二次叠画，字形变粗连黏（纯白文字曾触发：白底趟扫描误判空行）。
func (p *Painter) paintCached(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect) (int, bool) {
	if p.cache == nil {
		return 0, false
	}
	p.pending = p.pending[:0]
	for _, cmd := range dl.Commands() {
		if cmd.Op != render.OpDrawText {
			continue
		}
		item := dl.Text(cmd.Text)
		if item == nil || item.Layout.Empty() {
			continue
		}
		area := cmd.Rect.Intersect(clip)
		if area.IsEmpty() {
			continue
		}
		lay := item.Layout
		scale := cmd.Matrix.ScaleFactor()
		if scale <= 0 {
			scale = 1
		}
		cr := uint32(item.Color.B)<<16 | uint32(item.Color.G)<<8 | uint32(item.Color.R)
		scaleKey := int32(scale*1000 + 0.5)
		for i, line := range lay.Lines {
			if line.Text == "" {
				continue
			}
			// 行基线起点（设备像素整数）——与原 TextPass 一致。
			x := int32(item.Origin.X + lay.LineX(i)*scale)
			y := int32(item.Origin.Y + line.Baseline*scale)
			key := lineKey{font: lay.Font, text: line.Text, color: cr, scale: scaleKey}
			e := p.cache.lookup(key)
			if e == nil {
				e = p.renderLineEntry(lay, i, item.Color)
				if e == nil {
					return 0, false // 退回原路径（此时尚未画任何像素）
				}
				p.cache.store(key, e)
			}
			// 回放：entry 的墨迹原点相对基线的偏移是 (e.xoff, e.yoff)。
			// 裁剪用**命令矩形 ∩ 帧裁剪**（area），与 TextPass 的 ETO_CLIPPED
			// 口径一致：录制期祖先裁剪（滚动视口等）已并进 cmd.Rect，只用
			// 帧裁剪回放会让降部/墨迹越过滚动边界。
			p.pending = append(p.pending, cachedLine{
				e: e, left: int(x) + e.xoff, top: int(y) + e.yoff, clip: area,
			})
		}
	}
	for _, ln := range p.pending {
		p.blendLine(dst, ln.e, ln.left, ln.top, ln.clip)
	}
	return len(p.pending), true
}

// renderLineEntry 用临时 DIB 渲染一行的黑底/白底两趟像素（缓存 miss）。
//
// 关键正确性约束：临时 DIB 里的渲染必须与真实 TextPass **逐像素同构**。
// 真实 TextPass 用 cmd.Rect（整个 layout 的绘制矩形：Top=origin.Y、
// Bottom=origin.Y+PaintHeight）做 ETO_CLIPPED 裁剪，且每行基线
// y=int32(origin.Y + i*lineH+ascent)。为完全复刻这个整数化，临时 DIB
// 的高度取**整个 layout 的绘制像素高**，行画在其真实行位置（第 i 行基线 =
// int32(i*lineH+Baseline)），裁剪 rc 覆盖整幅。这样任意行（含第一行顶部、
// 末行底部降部的整数截断）都与真实一致。
func (p *Painter) renderLineEntry(lay *text.Layout, lineIdx int, color geom.Color) *lineEntry {
	line := lay.Lines[lineIdx]
	pad := 2
	// 绘制高取 PaintHeight：默认行高已含完整字形单元；显式压缩行距时
	// 末行降部会伸出行盒，绘制矩形同步延伸，缓存也要捕获到那几行墨迹。
	paintH := lay.PaintHeight()
	// 宽度：行宽 + 两侧边距（防左出挑/右溢出）。高度：整个 layout 绘制高。
	lw := int(line.Width+0.5) + 2*pad + 4
	lh := int(paintH+0.5) + 2*pad
	if lw <= 2*pad || lh <= 2*pad {
		return nil
	}
	if p.lineDIB == nil || p.lineDIB.W < lw || p.lineDIB.H < lh {
		if p.lineDIB != nil {
			p.lineDIB.Delete()
		}
		p.lineDIB = NewDIB(lw, lh, 24)
		if p.lineDIB == nil {
			return nil
		}
	}
	d := p.lineDIB
	// 行在临时 DIB 内的基线：与真实 TextPass 完全相同的整数公式
	// （真实 y = int32(origin.Y + line.Baseline*scale)，origin.Y=0 时
	// 即 int32(line.Baseline)；此处把 origin.Y 吸收进 pad）。
	baseX := int32(pad)
	// 基线用 int32 截断（与真实 y=int32(origin.Y+line.Baseline) 一致），
	// 不能用四舍五入——否则整数基线行（如首行 15.0）会与真实差 1px。
	baseY := int32(line.Baseline) + int32(pad)
	// rc 覆盖整幅（等价于真实 cmd.Rect 覆盖整个 layout 绘制盒）。
	// rc 高度复刻真实 cmd.Rect 的整数高度：真实 Bottom = int32(origin.Y +
	// PaintHeight)，origin.Y 整数时 = origin.Y + int32(PaintHeight)。用截断
	// int32(PaintHeight)（非四舍五入），平移 pad。
	rc := rect{Left: 0, Top: 0, Right: int32(lw), Bottom: int32(paintH) + int32(pad)}
	full := geom.RectXYWH(0, 0, float32(lw), float32(lh))

	// 黑底趟
	fillDIBRect(d, full, 0x00)
	drawLine(d, lay, lineIdx, baseX, baseY, color, rc)
	d.Flush()
	blackFull := make([]byte, lw*lh*3)
	copyRows(d, blackFull, lw, lh)

	// 白底趟
	fillDIBRect(d, full, 0xFF)
	drawLine(d, lay, lineIdx, baseX, baseY, color, rc)
	d.Flush()
	whiteFull := make([]byte, lw*lh*3)
	copyRows(d, whiteFull, lw, lh)

	// 扫描**文字可见**的那趟墨迹范围：深色字在白底趟可见，纯白/极浅色
	// 字（primary 按钮、Tag、Tooltip 白字）在白底趟是隐形的——按白底趟
	// 扫描会把整行误判为空行，paintCached 半途失败退回 GDI 重画，已混合
	// 的行被二次叠画变粗连黏。按"哪趟的通道偏离背景更大"选扫描趟。
	useWhitePass := max3(255-int(color.R), 255-int(color.G), 255-int(color.B)) >=
		max3(int(color.R), int(color.G), int(color.B))
	scanPass, scanBg := whiteFull, byte(0xFF)
	if !useWhitePass {
		scanPass, scanBg = blackFull, 0
	}
	minX, minY, maxX, maxY := lw, lh, -1, -1
	for yy := 0; yy < lh; yy++ {
		row := scanPass[yy*lw*3 : (yy+1)*lw*3]
		for xx := 0; xx < lw; xx++ {
			if row[xx*3] != scanBg || row[xx*3+1] != scanBg || row[xx*3+2] != scanBg {
				if xx < minX {
					minX = xx
				}
				if xx > maxX {
					maxX = xx
				}
				if yy < minY {
					minY = yy
				}
				if yy > maxY {
					maxY = yy
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil // 无墨迹（空白行）
	}
	// 四周各留 1px 余量（白底趟的边缘可能更宽）。
	minX--
	minY--
	maxX++
	maxY++
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= lw {
		maxX = lw - 1
	}
	if maxY >= lh {
		maxY = lh - 1
	}
	ew, eh := maxX-minX+1, maxY-minY+1

	black := make([]byte, ew*eh*3)
	white := make([]byte, ew*eh*3)
	for yy := 0; yy < eh; yy++ {
		sy := minY + yy
		copy(black[yy*ew*3:(yy+1)*ew*3], blackFull[(sy*lw+minX)*3:(sy*lw+maxX+1)*3])
		copy(white[yy*ew*3:(yy+1)*ew*3], whiteFull[(sy*lw+minX)*3:(sy*lw+maxX+1)*3])
	}
	// 墨迹原点相对**基线**的偏移。临时 DIB 内 origin=(pad,pad)，所以
	// 墨迹相对 layout 顶 = (minX-pad, minY-pad)；再减去基线在 layout 内
	// 的整数位置（int32 截断，与真实 y=int32(origin.Y+Baseline) 的截断
	// 一致）得到相对基线偏移。回放 top = realBaselineY + yoff 即对齐。
	baseLineI := int(int32(line.Baseline))
	return &lineEntry{
		black: black, white: white, w: ew, h: eh,
		xoff: minX - int(baseX),
		yoff: (minY - pad) - baseLineI,
	}
}

// copyRows 把 DIB 前 dh 行、每行 dw 像素拷进 buf（BGR 三字节/像素）。
func copyRows(d *DIB, buf []byte, dw, dh int) {
	for y := 0; y < dh; y++ {
		row := d.Row(y)
		copy(buf[y*dw*3:(y+1)*dw*3], row[:dw*3])
	}
}

// blendLine 把一行的 Pb/Pw 两趟按目标背景混进 dst（左上角在 (left,top)）。
// clip 是命令矩形与帧裁剪的交集（与 TextPass 的 ETO_CLIPPED 同口径）。
//
// 逐通道：inv = Pw-Pb = 255*(1-a)；out = Pb + dst*inv/255。
// 对不透明 dst 直接写 alpha=255；对半透明 dst 额外算 alpha=a+dst_a*(1-a)
// （a 取三通道覆盖率最大者），与旧 compositeTextAlpha 语义一致。
// Pb 是预乘文字色，所以公式对两种 dst 都成立。
func (p *Painter) blendLine(dst *raster.Backing, e *lineEntry, left, top int, clip geom.Rect) {
	if e == nil {
		return
	}
	for row := 0; row < e.h; row++ {
		dy := top + row
		if dy < 0 || dy >= dst.H() || float32(dy) < clip.Min.Y || float32(dy) >= clip.Max.Y {
			continue
		}
		drow := dst.Row(dy)
		bo := row * e.w * 3
		for col := 0; col < e.w; col++ {
			dx := left + col
			if dx < 0 || dx >= dst.W() || float32(dx) < clip.Min.X || float32(dx) >= clip.Max.X {
				continue
			}
			ci := bo + col*3
			// DIB 是 BGR：ci=B, ci+1=G, ci+2=R
			pbB, pbG, pbR := int(e.black[ci]), int(e.black[ci+1]), int(e.black[ci+2])
			pwB, pwG, pwR := int(e.white[ci]), int(e.white[ci+1]), int(e.white[ci+2])
			invB, invG, invR := pwB-pbB, pwG-pbG, pwR-pbR
			dp := drow[dx]
			da := int(dp >> 24)
			dB := int(dp & 0xFF)
			dG := int((dp >> 8) & 0xFF)
			dR := int((dp >> 16) & 0xFF)
			oB := pbB + dB*invB/255
			oG := pbG + dG*invG/255
			oR := pbR + dR*invR/255
			var oA int
			if da == 255 {
				oA = 255
			} else {
				// 覆盖率 a = 255 - min(inv)（三通道取最大覆盖率）
				amin := invB
				if invG < amin {
					amin = invG
				}
				if invR < amin {
					amin = invR
				}
				a := 255 - amin
				oA = a + da*(255-a)/255
				if oR > oA {
					oR = oA
				}
				if oG > oA {
					oG = oA
				}
				if oB > oA {
					oB = oA
				}
			}
			drow[dx] = uint32(oA)<<24 | uint32(oR)<<16 | uint32(oG)<<8 | uint32(oB)
		}
	}
}
