//go:build windows

package gdi

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

// ── 文字行覆盖率缓存（P1）───────────────────────────────────────────
//
// 背景：GDI 的 ExtTextOutW 每次调用都重新光栅化字形，无字形缓存。
// 实测 56 行文字在整屏重绘里占 12.4ms / 14.3ms（87%），其中 93% 是
// ExtTextOutW 本身。缓存单元选"文本行"：单行两趟 ~34KB，配 LRU 硬
// 上限后内存封顶，删文本也自然淘汰、不泄漏。
//
// 正确性依据（spike 实测）：对同一行、同字体、同颜色、同 DPI，
//
//	out = Pb + (Pw-Pb)*dst/255
//
// 其中 Pb/Pw 是该行画在黑底/白底上的 GDI 结果。回放到任意背景：
// 白底/黑底 0 差异、浅灰底 ≤1、主色底 ≤4（审计容差 14~24 可忽略）。
//
// 为什么颜色必须进键：ClearType 的 gamma 校正使"白字黑底"不等于
// 颜色无关的覆盖率（实测最大差 33）。故键含颜色，回放仅对同色精确。
// hover 换色/主题切换会 miss 一次、之后重新命中——代价可接受。
//
// 位置不进键：GDI 在整数原点上平移不变（TextPass 已把原点截断为整数
// 设备像素），所以同一行可平移到任意 (x,y) 复用。

// lineKey 是一行文字的缓存键。
type lineKey struct {
	font  text.Font
	text  string
	color uint32 // COLORREF 0x00BBGGRR
	scale int32  // DPI 缩放 × 1000
}

// lineEntry 是一行文字的覆盖率数据（黑底趟 + 白底趟，BGR 三字节/像素）。
type lineEntry struct {
	black []byte // 黑底趟像素
	white []byte // 白底趟像素
	w, h  int
	// xoff/yoff 是墨迹左上角相对基线起点的像素偏移（回放定位用）。
	xoff, yoff int
}

// textCache 是文字行覆盖率缓存（LRU + 字节预算）。
//
// 淘汰策略与 composite.RasterCache 一致：字节预算优先，超预算淘汰最久
// 未用。删除文本无需特殊处理——LRU 自然淘汰，不会泄漏。
type textCache struct {
	entries map[lineKey]*lineEntry
	lru     []lineKey // LRU 序：末尾最近使用
	used    int64     // 当前占用字节
	budget  int64     // 字节预算

	hits, misses int
}

// defaultTextCacheBytes 是文字缓存默认预算（8MiB ≈ 235 行 320×18×2趟）。
const defaultTextCacheBytes int64 = 8 << 20

func newTextCache(budget int64) *textCache {
	if budget <= 0 {
		budget = defaultTextCacheBytes
	}
	return &textCache{
		entries: make(map[lineKey]*lineEntry, 64),
		lru:     make([]lineKey, 0, 64),
		budget:  budget,
	}
}

// lookup 查缓存；命中时把键移到 LRU 末尾并返回条目。
func (c *textCache) lookup(k lineKey) *lineEntry {
	if c == nil {
		return nil
	}
	e, ok := c.entries[k]
	if !ok {
		c.misses++
		return nil
	}
	c.hits++
	c.touch(k)
	return e
}

// touch 把键移到 LRU 序末尾（最近使用）。
func (c *textCache) touch(k lineKey) {
	for i, x := range c.lru {
		if x == k {
			copy(c.lru[i:], c.lru[i+1:])
			c.lru[len(c.lru)-1] = k
			return
		}
	}
	c.lru = append(c.lru, k)
}

// store 放入一条记录（超预算时淘汰最久未用）。
func (c *textCache) store(k lineKey, e *lineEntry) {
	if c == nil || e == nil {
		return
	}
	bytes := int64(len(e.black) + len(e.white))
	if bytes > c.budget {
		return // 单行就超预算：不缓存（调用方用完即弃）
	}
	if old, ok := c.entries[k]; ok {
		c.used -= int64(len(old.black) + len(old.white))
		c.touch(k)
	} else {
		c.lru = append(c.lru, k)
	}
	c.entries[k] = e
	c.used += bytes
	c.evict()
}

// evict 按 LRU 序淘汰到预算内。
func (c *textCache) evict() {
	for c.used > c.budget && len(c.lru) > 0 {
		k := c.lru[0]
		c.lru = c.lru[1:]
		if e, ok := c.entries[k]; ok {
			c.used -= int64(len(e.black) + len(e.white))
			delete(c.entries, k)
		}
	}
}

// stats 返回命中统计与当前占用（诊断/门禁用）。
func (c *textCache) stats() (hits, misses int, bytes int64) {
	if c == nil {
		return 0, 0, 0
	}
	return c.hits, c.misses, c.used
}

// clampIntRect 把矩形裁到 [0,w)×[0,h)，返回半开区间。
func clampIntRect(r geom.Rect, w, h int) (x0, y0, x1, y1 int) {
	x0, y0 = int(r.Min.X), int(r.Min.Y)
	x1, y1 = int(r.Max.X+0.5), int(r.Max.Y+0.5)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	return
}
