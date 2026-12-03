// Package text 是文本子系统：字体解析、度量、断行、整形与排版计算。
//
// 平台语义全部由吸收进本库的 typesetting 承担（见 07-TEXT-ENGINE.md）：
// fontscan 负责字体索引与匹配，harfbuzz 负责 shaping 与字体度量，UAX #14
// segmenter 负责断行。本包不画字、不含任何平台分支；平台只通过
// PlatformInputs 提供三样输入（UI 字体族名、DPI 缩放、字体索引缓存目录）。
// 字形像素由 raster/textdraw 用引擎光栅绘制。
package text

import (
	"math"
	"sync"

	"github.com/energye/lcl/wg/geom"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
)

// Weight 是字重（与 OpenType usWeightClass 对齐）。
//
// 字体族没有对应字重时匹配算法会选最接近的真实档位；本引擎不做合成
// 加粗（fake bold）。中文系统 UI 字体 Microsoft YaHei UI 只有 400/700，
// 需要强调用 Bold(700)。
type Weight uint16

const (
	// Thin 100
	Thin Weight = 100
	// Normal 400
	Normal Weight = 400
	// Medium 500
	Medium Weight = 500
	// SemiBold 600
	SemiBold Weight = 600
	// Bold 700
	Bold Weight = 700
	// Black 900
	Black Weight = 900
)

// Font 是字体描述（值类型，可比较，便于做缓存键）。
type Font struct {
	// Family 是字体族名；空字符串表示"平台 UI 字体"
	// （PlatformInputs.UIFamily，缺省时按回退链解析）。
	Family string
	// Size 是字号（DIP）。
	Size float32
	// Weight 是字重。
	Weight Weight
	// Italic 斜体。
	Italic bool
	// Underline 下划线。
	Underline bool
}

// SystemUIFont 返回当前生效的系统 UI 字体族名。
//
// 平台查询（Windows 的 SPI_GETNONCLIENTMETRICS）在 host 完成并通过
// SetPlatformInputs 下发；未下发时返回内置默认族名（defaultUIFamily）。
// 本函数不触达任何平台 API。
func SystemUIFont() string {
	return platformInputs().UIFamily
}

// DefaultFont 返回系统默认无衬线字体。
//
// Family 取自 PlatformInputs.UIFamily（Windows 中文系统即
// "Microsoft YaHei UI"）；平台未下发时用内置默认族名，保证度量与
// 平台字形后端使用同一字体族。
func DefaultFont(size float32) Font {
	if size <= 0 {
		size = 14
	}
	fam := SystemUIFont()
	if fam == "" {
		fam = defaultUIFamily
	}
	return Font{Family: fam, Size: size, Weight: Normal}
}

// WithSize 返回换字号的副本。
func (f Font) WithSize(size float32) Font { f.Size = size; return f }

// WithWeight 返回换字重的副本。
func (f Font) WithWeight(w Weight) Font { f.Weight = w; return f }

// WithFamily 返回换字体族的副本。
func (f Font) WithFamily(family string) Font { f.Family = family; return f }

// faceKey 是字体在度量/排版缓存中的唯一标识。
type faceKey struct {
	Family    string
	SizeMilli int32 // 字号 × 1000，避免浮点做 map key
	Weight    Weight
	Italic    bool
}

func (f Font) key() faceKey {
	return faceKey{Family: f.Family, SizeMilli: int32(f.Size*1000 + 0.5), Weight: f.Weight, Italic: f.Italic}
}

// Align 是水平对齐。
type Align uint8

const (
	// AlignStart 左对齐（LTR 语义）。
	AlignStart Align = iota
	// AlignCenter 居中。
	AlignCenter
	// AlignEnd 右对齐。
	AlignEnd
)

// Glyph 是一个已成形字形（DIP 坐标）。
//
// X 相对行起点向右为正；Y 相对基线向下为正（屏幕坐标）。Face 是该字形
// 实际使用的物理字体（混合文本可能跨多个 face 回退）。
type Glyph struct {
	GID     uint32
	Face    *tsfont.Face
	X       float32
	Y       float32
	Advance float32
	// Cluster 是字形所属整形簇的**行内 rune 起点**（选区/组合下划线
	// 按 rune 区间取 x 用；合字簇取簇起点）。
	Cluster int32
}

// Line 是一行排版结果。
type Line struct {
	// Text 是该行的文本（不含换行符）。
	Text string
	// Width 是行宽（DIP，按 shaping advance 累加）。
	Width float32
	// Baseline 是该行基线相对 Layout 顶部的偏移（DIP）。
	Baseline float32
	// Glyphs 是该行的成形字形（DIP）；空行可为 nil。
	Glyphs []Glyph
}

// Layout 是排版结果（不可变）。
type Layout struct {
	Font  Font
	Lines []Line
	// Size 是整体尺寸（DIP）。
	Size geom.Size
	// Align 是水平对齐（影响每行起始 x）。
	Align Align
	// Truncated 表示因 maxWidth/行数限制被省略。
	Truncated bool
	// LineHeight 是行高（DIP）。
	LineHeight float32
}

// Empty 表示没有可绘制内容。
func (l *Layout) Empty() bool { return l == nil || len(l.Lines) == 0 }

// PaintHeight 返回绘制整个排版所需的墨迹高度（DIP）。
//
// 行盒按 LineHeight 堆叠，但字形单元可能更高（显式 LineHeight 小于
// 字体单元时，如压缩行距）。成熟框架（CSS/Qt/Flutter）只在祖先裁剪
// 或视口处裁字形，绝不用行盒裁墨迹——因此绘制矩形取行盒与末行字形
// 单元（基线 + descent）的并集，裁剪交给上传的祖先裁剪。
func (l *Layout) PaintHeight() float32 {
	if l == nil || len(l.Lines) == 0 {
		return 0
	}
	cellBottom := float32(len(l.Lines)-1)*l.LineHeight + ascentOf(l.Font) + descentOf(l.Font)
	if cellBottom > l.Size.H {
		return cellBottom
	}
	return l.Size.H
}

// LineX 返回第 i 行在给定对齐下的起始 x 偏移。
func (l *Layout) LineX(i int) float32 {
	if i < 0 || i >= len(l.Lines) {
		return 0
	}
	switch l.Align {
	case AlignCenter:
		return (l.Size.W - l.Lines[i].Width) * 0.5
	case AlignEnd:
		return l.Size.W - l.Lines[i].Width
	default:
		return 0
	}
}

// Options 是排版选项。
type Options struct {
	// MaxWidth 是换行宽度上限；<=0 表示不换行（单行）。
	MaxWidth float32
	// MaxLines 是行数上限；<=0 表示不限。
	MaxLines int
	// Ellipsis 是省略符，空字符串表示不省略（保留字段；当前仅在
	// MaxLines 截断时标记 Truncated）。
	Ellipsis string
	// Align 是水平对齐。
	Align Align
	// LineHeight 是行高倍数（0 表示字体默认行高：ascent+descent+leading）。
	LineHeight float32
}

// measureCache 缓存"字符串 + 字体"的度量。
var measureCache = struct {
	sync.RWMutex
	m map[string]geom.Size
}{m: make(map[string]geom.Size, 256)}

// layoutCache 缓存完整排版结果（Layout 不可变，可跨重建复用）。
var layoutCache = struct {
	sync.Mutex
	m map[string]*Layout
}{m: make(map[string]*Layout, 256)}

// Measure 返回字符串在给定字体下的尺寸（单行，DIP）。
func Measure(s string, f Font) geom.Size {
	if s == "" {
		return geom.Sz(0, f.lineHeight())
	}
	k := cacheKey(s, f)
	measureCache.RLock()
	v, ok := measureCache.m[k]
	measureCache.RUnlock()
	if ok {
		return v
	}
	v = measureStringEngine(s, f)
	measureCache.Lock()
	// 简单上限控制：超过 8192 条直接清空，避免长期运行无界增长。
	if len(measureCache.m) > 8192 {
		measureCache.m = make(map[string]geom.Size, 256)
	}
	measureCache.m[k] = v
	measureCache.Unlock()
	return v
}

// ClearMeasureCache 清空度量/排版缓存（切换 DPI/主题/字体时调用）。
func ClearMeasureCache() {
	clearLayoutCaches()
	resetEngineMetrics()
}

func clearLayoutCaches() {
	measureCache.Lock()
	measureCache.m = make(map[string]geom.Size, 256)
	measureCache.Unlock()
	layoutCache.Lock()
	layoutCache.m = make(map[string]*Layout, 256)
	layoutCache.Unlock()
}

func cacheKey(s string, f Font) string {
	k := f.key()
	// 用单字节分隔，避免 "a|b" 与 "a" + "|b" 碰撞。
	buf := make([]byte, 0, len(s)+24)
	buf = append(buf, k.Family...)
	buf = append(buf, 0, byte(k.SizeMilli>>16), byte(k.SizeMilli>>8), byte(k.SizeMilli),
		byte(k.Weight>>8), byte(k.Weight), 0)
	if k.Italic {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}
	buf = append(buf, 0)
	buf = append(buf, s...)
	return string(buf)
}

func layoutKey(s string, f Font, o Options) string {
	buf := make([]byte, 0, len(s)+40)
	buf = append(buf, cacheKey(s, f)...)
	buf = append(buf, 1)
	buf = appendU32(buf, math.Float32bits(o.MaxWidth))
	buf = appendU32(buf, uint32(o.MaxLines))
	buf = append(buf, byte(o.Align))
	buf = appendU32(buf, math.Float32bits(o.LineHeight))
	buf = appendU32(buf, uint32(len(o.Ellipsis)))
	buf = append(buf, o.Ellipsis...)
	return string(buf)
}

func appendU32(b []byte, v uint32) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}

// lineHeight 返回默认行高（DIP），即字体单元高 + 外部行距
// （ascent+descent+leading），与 Win32/Qt/DirectWrite 的 normal 行距语义一致。
func (f Font) lineHeight() float32 {
	if f.Size <= 0 {
		return 16
	}
	return defaultLineHeight(f)
}

// LayoutText 排版单一样式文本。
//
// 断行由 segmenter（UAX #14）给出机会，宽度来自 harfbuzz shaping 的
// 字形推进；CJK 逐字可断、拉丁按词/连字符断。结果按 Layout 缓存复用。
func LayoutText(s string, f Font, opts Options) *Layout {
	key := layoutKey(s, f, opts)
	layoutCache.Lock()
	if l, ok := layoutCache.m[key]; ok {
		layoutCache.Unlock()
		return l
	}
	layoutCache.Unlock()

	l := layoutTextEngine(s, f, opts)

	layoutCache.Lock()
	if len(layoutCache.m) > 2048 {
		layoutCache.m = make(map[string]*Layout, 256)
	}
	layoutCache.m[key] = l
	layoutCache.Unlock()
	return l
}
