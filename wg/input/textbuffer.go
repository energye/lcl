package input

import "sort"

// TextBuffer 是大文本编辑用的存储：rune 间隙缓冲 + 行首索引。
//
// 设计对齐成熟框架（Qt QTextDocument 的块索引 / Scintilla 的行缓存思想）：
//   - 编辑只搬动 gap 附近与后续行首（O(编辑距离 + 行数)），不做全量
//     []rune(text) 复制——万年行文档逐键不再 O(n)；
//   - 行首索引随编辑增量维护（插入 '\n' 增行、删除 '\n' 并行、其余行首平移），
//     供"只布局视口行"的编辑器 O(log 行数) 定位。
//
// 偏移一律 rune；行 i 的文本范围是 [LineStart(i), LineEnd(i))，不含换行符。
type TextBuffer struct {
	runes    []rune
	gapStart int // gap 前的 rune 数
	gapEnd   int // gap 起点（runes 下标）
	starts   []int32
}

// NewTextBuffer 用初始文本建缓冲。
func NewTextBuffer(s string) *TextBuffer {
	r := []rune(s)
	b := &TextBuffer{}
	n := len(r)
	// 初始 gap 留 1/4 余量（继续在末尾输入时零搬动）。
	capn := n + n/4 + 32
	b.runes = make([]rune, capn)
	copy(b.runes, r)
	b.gapStart = n
	b.gapEnd = capn
	b.starts = []int32{0}
	for i, ch := range r {
		if ch == '\n' {
			b.starts = append(b.starts, int32(i+1))
		}
	}
	return b
}

// Len 返回总 rune 数（含换行符）。
func (b *TextBuffer) Len() int32 { return int32(b.gapStart + len(b.runes) - b.gapEnd) }

// idx 把逻辑偏移换算到 runes 下标。
func (b *TextBuffer) idx(off int32) int {
	if int(off) < b.gapStart {
		return int(off)
	}
	return int(off) + (b.gapEnd - b.gapStart)
}

// ensureGap 把 gap 移到逻辑偏移 off 处。
func (b *TextBuffer) ensureGap(off int) {
	if off == b.gapStart {
		return
	}
	if off < b.gapStart {
		move := b.gapStart - off
		copy(b.runes[b.gapEnd-move:b.gapEnd], b.runes[off:b.gapStart])
		b.gapStart = off
		b.gapEnd -= move
		return
	}
	move := off - b.gapStart
	copy(b.runes[b.gapStart:b.gapStart+move], b.runes[b.gapEnd:b.gapEnd+move])
	b.gapStart = off
	b.gapEnd += move
}

// grow 保证 gap 至少能容纳 need 个 rune。
func (b *TextBuffer) grow(need int) {
	free := b.gapEnd - b.gapStart
	if free >= need {
		return
	}
	extra := need - free + (len(b.runes))/4 + 32
	nr := make([]rune, len(b.runes)+extra)
	copy(nr, b.runes[:b.gapStart])
	newGapEnd := b.gapEnd + extra
	copy(nr[newGapEnd:], b.runes[b.gapEnd:])
	b.runes = nr
	b.gapEnd = newGapEnd
}

// String 物化全文（O(n)；编辑器按需缓存，热路径不频繁调用）。
func (b *TextBuffer) String() string {
	n := 0
	out := make([]rune, b.Len())
	n = copy(out, b.runes[:b.gapStart])
	copy(out[n:], b.runes[b.gapEnd:])
	return string(out)
}

// Slice 返回 [r0, r1) 文本（r1 夹到 Len；r0 < r1 才有效）。
func (b *TextBuffer) Slice(r0, r1 int32) string {
	total := b.Len()
	if r0 < 0 {
		r0 = 0
	}
	if r1 > total {
		r1 = total
	}
	if r1 <= r0 {
		return ""
	}
	out := make([]rune, r1-r0)
	cut := int32(b.gapStart)
	switch {
	case r1 <= cut:
		copy(out, b.runes[r0:r1])
	case r0 >= cut:
		d := int32(b.gapEnd - b.gapStart)
		copy(out, b.runes[r0+d:r1+d])
	default:
		n := copy(out, b.runes[r0:cut])
		copy(out[n:], b.runes[b.gapEnd:])
	}
	return string(out)
}

// RuneAt 返回偏移处 rune（越界返回 0）。
func (b *TextBuffer) RuneAt(off int32) rune {
	if off < 0 || off >= b.Len() {
		return 0
	}
	return b.runes[b.idx(off)]
}

// Insert 在 off 处插入 runes（off 夹到 [0, Len]）。
func (b *TextBuffer) Insert(off int32, s []rune) {
	if len(s) == 0 {
		return
	}
	total := b.Len()
	if off < 0 {
		off = 0
	}
	if off > total {
		off = total
	}
	b.ensureGap(int(off))
	b.grow(len(s))
	copy(b.runes[b.gapStart:], s)
	b.gapStart += len(s)

	// 行首索引：> off 的行首整体平移 len(s)；插入的每个 '\n' 产生新行首。
	pos := int(off)
	shift := int32(len(s))
	ins := make([]int32, 0, 2)
	for i, ch := range s {
		if ch == '\n' {
			ins = append(ins, int32(pos+i+1))
		}
	}
	bound := sort.Search(len(b.starts), func(i int) bool { return b.starts[i] > off })
	for j := bound; j < len(b.starts); j++ {
		b.starts[j] += shift
	}
	if len(ins) > 0 {
		b.starts = append(b.starts, make([]int32, len(ins))...)
		copy(b.starts[bound+len(ins):], b.starts[bound:len(b.starts)-len(ins)])
		copy(b.starts[bound:], ins)
	}
}

// Delete 删除 [r0, r1)（r1 夹到 Len；区间外的行首平移，区间内的行首移除）。
func (b *TextBuffer) Delete(r0, r1 int32) {
	total := b.Len()
	if r0 < 0 {
		r0 = 0
	}
	if r1 > total {
		r1 = total
	}
	if r1 <= r0 {
		return
	}
	n := int(r1 - r0)
	b.ensureGap(int(r0))
	b.gapEnd += n

	lo := sort.Search(len(b.starts), func(i int) bool { return b.starts[i] > r0 })
	hi := sort.Search(len(b.starts), func(i int) bool { return b.starts[i] > r1 })
	b.starts = append(b.starts[:lo], b.starts[hi:]...)
	for j := lo; j < len(b.starts); j++ {
		b.starts[j] -= int32(n)
	}
	if len(b.starts) == 0 || b.starts[0] != 0 {
		b.starts = append([]int32{0}, b.starts...)
	}
}

// LineCount 返回行数（空文本为 1）。
func (b *TextBuffer) LineCount() int32 { return int32(len(b.starts)) }

// LineOf 返回偏移所在行号。
func (b *TextBuffer) LineOf(off int32) int32 {
	total := b.Len()
	if off < 0 {
		off = 0
	}
	if off > total {
		off = total
	}
	i := sort.Search(len(b.starts), func(i int) bool { return b.starts[i] > off }) - 1
	if i < 0 {
		i = 0
	}
	return int32(i)
}

// LineStart 返回行首偏移。
func (b *TextBuffer) LineStart(line int32) int32 {
	if line < 0 {
		line = 0
	}
	if int(line) >= len(b.starts) {
		return b.Len()
	}
	return b.starts[line]
}

// LineEnd 返回行尾偏移（不含换行符）。
func (b *TextBuffer) LineEnd(line int32) int32 {
	if int(line) >= len(b.starts)-1 {
		return b.Len()
	}
	return b.starts[line+1] - 1
}

// LineRunes 返回行文本（不含换行符）。
func (b *TextBuffer) LineRunes(line int32) []rune {
	s, e := b.LineStart(line), b.LineEnd(line)
	if e <= s {
		return nil
	}
	return []rune(b.Slice(s, e))
}
