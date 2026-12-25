package text

import (
	"sort"
	"sync"
	"unicode/utf8"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/third_party/go-text/typesetting/di"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
	"github.com/energye/lcl/wg/third_party/go-text/typesetting/language"
	"github.com/energye/lcl/wg/third_party/go-text/typesetting/segmenter"
	"github.com/energye/lcl/wg/third_party/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

var shaperPool = sync.Pool{New: func() any { return new(shaping.HarfbuzzShaper) }}

// paraFaceMap 是单段文本的 rune → face 映射（解析阶段在 engine 锁内
// 预填；shaping 的 SplitByFace 只读它，不再触达 FontMap）。
type paraFaceMap struct {
	m map[rune]*tsfont.Face
}

func (p *paraFaceMap) ResolveFace(r rune) *tsfont.Face { return p.m[r] }

// paraGlyph 是段落坐标下的字形（X 为段落起点向右的绝对 DIP）。
type paraGlyph struct {
	glyph   Glyph
	cluster int
	xAbs    float32
}

// clusterSpan 是一个整形簇覆盖的 rune 区间与推进宽度。
type clusterSpan struct {
	start, end int
	width      float32
}

// shapedParagraph 是一段文本整形后的几何信息。
type shapedParagraph struct {
	glyphs []paraGlyph
	spans  []clusterSpan
	prefix []float32 // prefix[i] = 前 i 个 span 的宽度和
	runes  int
	// monotonic 表示簇宽非负（前缀和单调），pickEnd 可二分；
	// 出现负推进（极端 kerning/RTL 标记）时退回线性扫描。
	monotonic bool
}

// widthAt 返回 rune 位置 pos 之前的累计推进（pos 应在簇边界上）。
func (p *shapedParagraph) widthAt(pos int) float32 {
	if p == nil || len(p.spans) == 0 || pos <= 0 {
		return 0
	}
	i := sort.Search(len(p.spans), func(i int) bool { return p.spans[i].start >= pos })
	if i == 0 {
		return 0
	}
	return p.prefix[i-1]
}

// nextClusterEnd 返回包含 pos 的簇的结束位置（硬断点）；pos 不在簇内时
// 返回下一个簇起点。
func (p *shapedParagraph) nextClusterEnd(pos int) int {
	if p == nil || len(p.spans) == 0 {
		return pos + 1
	}
	i := sort.Search(len(p.spans), func(i int) bool { return p.spans[i].start > pos }) - 1
	if i >= 0 && pos >= p.spans[i].start && pos < p.spans[i].end {
		return p.spans[i].end
	}
	if i+1 < len(p.spans) {
		return p.spans[i+1].start
	}
	return p.runes
}

// breakEnds 返回可断行位置（rune 下标），已过滤到簇边界。
func (p *shapedParagraph) breakEnds(runes []rune) []int {
	boundary := make(map[int]bool, len(p.spans)+1)
	for _, s := range p.spans {
		boundary[s.start] = true
	}
	boundary[len(runes)] = true

	var seg segmenter.Segmenter
	seg.Init(runes)
	it := seg.LineIterator()
	var out []int
	last := -1
	for it.Next() {
		l := it.Line()
		end := l.Offset + len(l.Text)
		if boundary[end] && end > last {
			out = append(out, end)
			last = end
		}
	}
	if last != len(runes) {
		out = append(out, len(runes))
	}
	return out
}

// lineGlyphs 截取 [start,end) 行内字形并平移到行坐标。
func (p *shapedParagraph) lineGlyphs(start, end int) []Glyph {
	if p == nil || len(p.glyphs) == 0 || end <= start {
		return nil
	}
	shift := p.widthAt(start)
	var out []Glyph
	for _, pg := range p.glyphs {
		if pg.cluster < start || pg.cluster >= end {
			continue
		}
		g := pg.glyph
		g.X = pg.xAbs - shift
		g.Cluster = int32(pg.cluster - start)
		out = append(out, g)
	}
	return out
}

// shapeParagraph 对一段（无显式换行）文本做字体回退 + harfbuzz shaping。
// 没有任何可用字体时返回 nil（布局退化为无字形行）。
func shapeParagraph(runes []rune, f Font) *shapedParagraph {
	if len(runes) == 0 {
		return &shapedParagraph{}
	}
	id := f.faceID()
	fm := &paraFaceMap{m: make(map[rune]*tsfont.Face, len(runes))}
	engine.mu.Lock()
	any := false
	for _, r := range runes {
		face := engine.faceForLocked(id, r)
		fm.m[r] = face
		if face != nil {
			any = true
		}
	}
	engine.mu.Unlock()
	if !any {
		return nil
	}

	size := fixed.Int26_6(int(f.Size*64 + 0.5))
	input := shaping.Input{
		Text:      runes,
		RunStart:  0,
		RunEnd:    len(runes),
		Direction: di.DirectionLTR,
		Size:      size,
	}
	runs := shaping.SplitByFace(input, fm)
	shaper := shaperPool.Get().(*shaping.HarfbuzzShaper)
	defer shaperPool.Put(shaper)

	faceMu.Lock()
	defer faceMu.Unlock()
	p := &shapedParagraph{runes: len(runes), monotonic: true}
	var runOrigin float32
	widths := make(map[int]float32)
	var starts []int
	seen := make(map[int]bool)
	for _, in := range runs {
		if in.Face == nil || in.RunEnd <= in.RunStart {
			continue
		}
		in.Script = language.LookupScript(runes[in.RunStart])
		out := shaper.Shape(in)
		pen := runOrigin
		extraAdv := float32(0)
		for _, g := range out.Glyphs {
			c := g.ClusterIndex
			first := !seen[c]
			if first {
				seen[c] = true
				starts = append(starts, c)
			}
			adv := float32(g.Advance) / 64
			// 每簇只补一次 1em（ZWJ 序列同簇多字形不能重复加宽）。
			if adv == 0 && first && c >= 0 && c < len(runes) && isEmojiBase(runes[c]) {
				extraAdv += f.Size
				adv = f.Size
			}
			widths[c] += adv
			p.glyphs = append(p.glyphs, paraGlyph{
				glyph: Glyph{
					GID:     uint32(g.GlyphID),
					Face:    out.Face,
					Y:       -float32(g.YOffset) / 64,
					Advance: adv,
				},
				cluster: c,
				xAbs:    pen + float32(g.XOffset)/64,
			})
			pen += adv
		}
		runOrigin += float32(out.Advance)/64 + extraAdv
	}

	sort.Ints(starts)
	if len(starts) > 0 && starts[0] > 0 {
		p.spans = append(p.spans, clusterSpan{start: 0, end: starts[0]})
	}
	for i, s := range starts {
		end := len(runes)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		p.spans = append(p.spans, clusterSpan{start: s, end: end, width: widths[s]})
	}
	p.prefix = make([]float32, len(p.spans))
	var acc float32
	for i, sp := range p.spans {
		if sp.width < 0 {
			p.monotonic = false
		}
		acc += sp.width
		p.prefix[i] = acc
	}
	return p
}

func (p *shapedParagraph) totalWidth() float32 {
	if p == nil || len(p.prefix) == 0 {
		return 0
	}
	return p.prefix[len(p.prefix)-1]
}

// pickEnd 选择不超过 maxWidth 的最远断点；一个簇都放不下时硬塞一个簇。
//
// 簇宽非负时按前缀和单调，二分找最远可容纳断点（长段落断行从
// O(断点数) 降到 O(log 断点 × log 簇)）；负推进的极端字形退回线性。
func (p *shapedParagraph) pickEnd(breaks []int, pos int, maxWidth float32) int {
	base := p.widthAt(pos)
	lo := sort.Search(len(breaks), func(i int) bool { return breaks[i] > pos })
	best := -1
	if p.monotonic {
		i := sort.Search(len(breaks)-lo, func(k int) bool {
			return p.widthAt(breaks[lo+k])-base > maxWidth
		})
		if i > 0 {
			best = breaks[lo+i-1]
		}
	} else {
		for _, e := range breaks[lo:] {
			if p.widthAt(e)-base <= maxWidth && e > best {
				best = e
			}
		}
	}
	if best > pos {
		return best
	}
	e := p.nextClusterEnd(pos)
	if e <= pos {
		e = pos + 1
	}
	if e > p.runes {
		e = p.runes
	}
	return e
}

// wrapShaped 对一段已整形文本做贪心断行。
func wrapShaped(p *shapedParagraph, runes []rune, opts Options, remaining int) ([]Line, bool) {
	if p == nil {
		text := string(runes)
		return []Line{{Text: text}}, false
	}
	if opts.MaxWidth <= 0 {
		return []Line{{
			Text:   string(runes),
			Width:  p.totalWidth(),
			Glyphs: p.lineGlyphs(0, len(runes)),
		}}, false
	}
	breaks := p.breakEnds(runes)
	var out []Line
	pos := 0
	for pos < len(runes) {
		if remaining > 0 && len(out) >= remaining {
			return out, true
		}
		end := p.pickEnd(breaks, pos, opts.MaxWidth)
		// CSS 语义：行尾空格可悬挂/裁剪——断点按去尾空白宽度判定，避免
		// 窄宽（如 32px 描述）下 "HELP INFO" 因空格超宽退化成逐字硬断。
		if p.monotonic && len(breaks) > 0 {
			base := p.widthAt(pos)
			lo := sort.Search(len(breaks), func(i int) bool { return breaks[i] > pos })
			idx := sort.Search(len(breaks)-lo, func(k int) bool {
				e := breaks[lo+k]
				te := e
				for te > pos && runes[te-1] == ' ' {
					te--
				}
				return p.widthAt(te)-base > opts.MaxWidth
			})
			if idx > 0 {
				if cand := breaks[lo+idx-1]; cand > end {
					end = cand
				}
			}
		}
		text := string(runes[pos:end])
		trimmed := trimTrailingSpaces(text)
		trimmedEnd := pos + utf8.RuneCountInString(trimmed)
		width := p.widthAt(trimmedEnd) - p.widthAt(pos)
		out = append(out, Line{
			Text:   trimmed,
			Width:  width,
			Glyphs: p.lineGlyphs(pos, trimmedEnd),
		})
		if end <= pos {
			end = pos + 1
		}
		pos = end
	}
	if pos < len(runes) {
		return out, true
	}
	return out, false
}

// layoutTextEngine 是 LayoutText 的实际实现（缓存之外）。
func layoutTextEngine(s string, f Font, opts Options) *Layout {
	lh := f.lineHeight()
	if opts.LineHeight > 0 {
		lh = f.Size * opts.LineHeight
	}
	lay := &Layout{Font: f, Align: opts.Align, LineHeight: lh}

	var lines []Line
	for _, para := range splitLines(s) {
		if opts.MaxLines > 0 && len(lines) >= opts.MaxLines {
			lay.Truncated = true
			break
		}
		if para == "" {
			lines = append(lines, Line{})
			continue
		}
		runes := []rune(para)
		remaining := 0
		if opts.MaxLines > 0 {
			remaining = opts.MaxLines - len(lines)
		}
		pls, truncated := wrapShaped(shapeParagraph(runes, f), runes, opts, remaining)
		lines = append(lines, pls...)
		if truncated {
			lay.Truncated = true
			break
		}
	}
	if len(lines) == 0 {
		lines = append(lines, Line{})
	}

	asc := ascentOf(f)
	maxW := float32(0)
	for i := range lines {
		lines[i].Baseline = float32(i)*lh + asc
		if lines[i].Width > maxW {
			maxW = lines[i].Width
		}
	}
	lay.Lines = lines
	lay.Size = geom.Sz(maxW, float32(len(lines))*lh)
	return lay
}

// measureStringEngine 是 Measure 的实际实现：单行 shaping 推进。
func measureStringEngine(s string, f Font) geom.Size {
	if s == "" {
		return geom.Sz(0, f.lineHeight())
	}
	p := shapeParagraph([]rune(s), f)
	return geom.Sz(p.totalWidth(), f.lineHeight())
}

// splitLines 把显式换行切段，保留空段。
func splitLines(s string) []string {
	out := make([]string, 0, 4)
	cur := make([]rune, 0, 32)
	for _, r := range s {
		if r == '\n' {
			out = append(out, string(cur))
			cur = cur[:0]
			continue
		}
		if r == '\r' {
			continue
		}
		cur = append(cur, r)
	}
	out = append(out, string(cur))
	return out
}

func trimTrailingSpaces(s string) string {
	i := len(s)
	for i > 0 && s[i-1] == ' ' {
		i--
	}
	return s[:i]
}
