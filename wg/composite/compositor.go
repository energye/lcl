package composite

import (
	"errors"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// TextPainter 是文字回放通道（由 gdi 包实现并注入）。
//
// 为什么用接口注入而不是直接 import gdi：
//   - 保持 composite 的平台无关性（依赖表里 composite 不含 gdi）；
//   - headless 自检可以注入空实现，从而在非 Windows 上跑完整帧流程。
type TextPainter interface {
	// PaintText 在 dst 上回放 dl 中的文字指令，只处理与 clip 相交的部分。
	// opaqueDest=false 表示目标背后非全不透明像素（离屏组层/半透明合成），
	// 文字通道必须改用灰度 AA（子像素 LCD 会污染预乘合成）。
	PaintText(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool) int
}

// TextCacheReporter 是可选接口：文字通道实现它时，合成器把缓存命中/占用
// 透传进 Stats（诊断与门禁用）。不实现也不影响绘制——保持接口向后兼容。
type TextCacheReporter interface {
	TextCacheStats() (hits, misses int, bytes int64)
}

// ScaledTextPainter 是可选能力接口：文字通道支持设备缩放回放（S≠1 时
// 合成器优先使用；未实现则跳过文字并计入 TextSkipped，诚实上报）。
type ScaledTextPainter interface {
	PaintTextScaled(dst *raster.Backing, dl *render.DisplayList, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int
}

// OrderedTextPainter 是可选能力接口：文字通道支持按命令顺序绘制单条文字
// 指令（配合 raster.OrderedTextBackend 保持文字/形状的 painter's order）。
type OrderedTextPainter interface {
	PaintCommand(dst *raster.Backing, dl *render.DisplayList, cmd render.Command, clip geom.Rect, opaqueDest bool, scale float32, dx, dy int) int
}

// Options 是合成器选项。
type Options struct {
	// Backend 是形状光栅后端（必填）。
	Backend raster.Backend
	// Text 是文字通道（可为 nil，此时文字不出图但会计入 TextSkipped）。
	Text TextPainter
	// Width/Height 是初始尺寸。
	Width, Height int
	// Background 是清屏色（默认不透明白）。
	Background geom.Color
	// RasterCacheBytes 是层离屏缓存预算（0 = 默认 8MiB）。
	RasterCacheBytes int64
	// DisableRasterCache 关掉层缓存（只保留离屏与回收池）。
	//
	// 这是 A/B 对照开关：`--layers` 用它验证"开/关缓存像素完全一致"。
	// 关掉不等于关掉离屏——opacity/clip 层没有离屏就是错的。
	DisableRasterCache bool
}

// Stats 是一帧的合成统计。
type Stats struct {
	// Raster 是后端统计（形状光栅）。
	Raster raster.Stats
	// TextLines 是文字通道绘制的行数。
	TextLines int
	// TextSkipped 表示有文字但没装文字通道（headless 场景）。
	TextSkipped bool
	// TextCacheHits/TextCacheMisses 是文字行缓存的累计命中/未命中（需文字
	// 通道实现 TextCacheReporter）。
	TextCacheHits   int
	TextCacheMisses int
	// TextCacheBytes 是文字行缓存当前占用字节。
	TextCacheBytes int64
	// DamageArea 是本帧提交的面积（像素²）。
	DamageArea float32
	// DamageRects 是本帧提交的矩形数。
	DamageRects int
	// Presented 表示本帧是否真的提交了（静止帧为 false，对应 C14）。
	Presented bool
	// Duration 是本帧耗时。
	Duration time.Duration
	// Frame 是帧序号。
	Frame int

	// ── 分段耗时（调优用，对应 §6A 定位热点） ──
	//
	// ClearDuration 是脏区清屏，RasterDuration 是形状光栅，TextDuration 是
	// 文字通道回放。三者之和 ≈ Duration 的主体（树路径下文字在各层内回放，
	// 归入 RasterDuration；扁平 Draw 路径分段精确）。
	ClearDuration  time.Duration
	RasterDuration time.Duration
	TextDuration   time.Duration

	// ── 层与缓存（M2 新增） ──
	//
	// Layers 是层总数，LayerGroups 是其中需要合并语义的组层数。
	// 这两个数字是"扁平化是否生效"的直接指标：1000 节点 0 特效时
	// 应该是 1 组 + N 个指令切片，而不是 1000 层。
	Layers      int
	LayerGroups int
	// LayerRasters 是本帧真正栅格化的离屏层数（缓存未命中）。
	LayerRasters int
	// LayerCacheHits 是本帧直接复用缓存图层的层数。
	LayerCacheHits int
	// LayerSkipped 是因超出脏区而整层跳过的层数。
	LayerSkipped int
	// LayerDowngraded 是"有理由建层但被降级"的次数（C22：降级必须计数）。
	LayerDowngraded int
	// BlendedPixels 是离屏层混合写过的像素数。
	BlendedPixels int
}

// Compositor 负责"把指令表变成像素"并维护 damage。
//
// 一帧的顺序是固定的（对应 03-ENGINE.md §9）：
//
//	accumulate damage → clear(damage, bg) → backend.Draw(damage) → text pass → commit
//
// 注意清屏只清 damage 区：整屏清屏会让"局部重绘"失去意义（多画一倍像素），
// 也会把未变化的静态内容擦掉再重画（示例里 24.7ms 的整窗合成正是这么来的）。
type Compositor struct {
	backend  raster.Backend
	text     TextPainter
	dst      *raster.Backing
	bg       geom.Color
	damage   Region
	last     Region
	frame    int
	lastSize geom.Size

	// presentRegion 是本帧"已改写像素但不需要重绘"的呈现扩展区。
	//
	// 典型来源：纯滚动 blit 直接在 dst 上搬运已呈现像素——这些像素变了，
	// 但既不在 damage 里（无需清屏/回放），也不在屏幕/中间帧副本里。
	// Presenter 的转换与上屏按 LastPresented 的外包执行，必须把 blit 区
	// 并进来，否则"搬运"只发生在合成缓冲，屏幕上仍是旧帧（滚动残影）。
	presentRegion Region

	// cache 是层离屏缓存（C7：只有合成器持有它）。
	cache   *RasterCache
	cacheOn bool

	// scale 是 DIP→物理设备缩放：指令表按 DIP 录制，合成出口统一乘 S
	// （drawLayer/drawGroup/后端 DrawScaled）。damage 对外入口是 DIP，
	// 内部一律物理像素。S=1 全链路零变化。
	scale float32

	// st 是本帧的累加统计（drawLayer 逐层往里加）。
	st frameAcc
}

// frameAcc 是帧内累加统计。
type frameAcc struct {
	ops         int
	degraded    int
	textLines   int
	textSkipped bool
	layerRaster int
	layerHits   int
	layerSkip   int
	blended     int
	rasterTime  time.Duration
	textTime    time.Duration
}

// New 创建合成器。
func New(opts Options) (*Compositor, error) {
	if opts.Backend == nil {
		return nil, errors.New("wg/composite: 缺少光栅后端")
	}
	if opts.Width <= 0 || opts.Height <= 0 {
		return nil, errors.New("wg/composite: 尺寸非法")
	}
	bg := opts.Background
	if bg.A == 0 && opts.Background == (geom.Color{}) {
		bg = geom.RGBA(255, 255, 255)
	}
	c := &Compositor{
		backend: opts.Backend,
		text:    opts.Text,
		bg:      bg,
		cache:   NewRasterCache(opts.RasterCacheBytes),
		cacheOn: !opts.DisableRasterCache,
		scale:   1,
	}
	if err := c.Resize(opts.Width, opts.Height); err != nil {
		return nil, err
	}
	return c, nil
}

// Cache 返回层缓存（诊断与调优用）。
func (c *Compositor) Cache() *RasterCache { return c.cache }

// SetDeviceScale 更新 DIP→物理设备缩放（容器每帧写入，同值零开销）。
//
// 缩放变化时离屏层内容与落点全部失效：清层缓存并整屏标脏。子树录制
// 快照与缓存键无需携带 S——快照守卫矩阵来自每帧 Build，S 变化天然换号。
func (c *Compositor) SetDeviceScale(s float32) {
	if !(s > 0) {
		s = 1
	}
	if s == c.scale {
		return
	}
	c.scale = s
	if c.cache != nil {
		c.cache.Clear()
	}
	if c.dst != nil {
		c.damage.Add(c.dst.Bounds())
	}
}

// DeviceScale 返回当前 DIP→物理缩放。
func (c *Compositor) DeviceScale() float32 { return c.scale }

// scaleRect 把 DIP 矩形换算到物理像素；S=1 原样返回（零变化）。
func (c *Compositor) scaleRect(r geom.Rect) geom.Rect {
	if c.scale == 1 || r.IsEmpty() {
		return r
	}
	s := c.scale
	return geom.RectLTRB(r.Min.X*s, r.Min.Y*s, r.Max.X*s, r.Max.Y*s)
}

// roundDevice 把 DIP 坐标取整到物理像素（S=1 退化为整 DIP，与旧 roundf 一致）。
func (c *Compositor) roundDevice(v float32) int { return roundf(v * c.scale) }

// SetBackground 更新清屏色（主题切换时由容器同步）。
func (c *Compositor) SetBackground(bg geom.Color) {
	if bg == (geom.Color{}) {
		bg = geom.RGBA(255, 255, 255)
	}
	c.bg = bg
}

// SetRasterCache 开/关层缓存（A/B 对照用）。
func (c *Compositor) SetRasterCache(on bool) {
	c.cacheOn = on
	if !on && c.cache != nil {
		c.cache.Clear()
	}
}

// Backing 返回合成目标（32bpp 预乘 BGRA）。调用方只读，不得修改。
func (c *Compositor) Backing() *raster.Backing { return c.dst }

// Backend 返回光栅后端（诊断用）。
func (c *Compositor) Backend() raster.Backend { return c.backend }

// SetTextPainter 注入/替换文字通道。
func (c *Compositor) SetTextPainter(t TextPainter) { c.text = t }

// Resize 改变合成目标尺寸，并把整屏标脏（尺寸变化必须全重画）。
func (c *Compositor) Resize(w, h int) error {
	if w <= 0 || h <= 0 {
		return errors.New("wg/composite: 尺寸非法")
	}
	if c.dst != nil && c.lastSize.W == float32(w) && c.lastSize.H == float32(h) {
		return nil
	}
	dst := c.dst
	if dst == nil || !dst.Reset(w, h) {
		dst = raster.NewBacking(w, h)
		if dst == nil {
			return errors.New("wg/composite: 帧缓冲分配失败")
		}
	}
	c.dst = dst
	c.lastSize = geom.Sz(float32(w), float32(h))
	c.damage.Clear()
	c.damage.Add(dst.Bounds())
	c.presentRegion.Clear()
	c.last.Clear()
	// 尺寸变了，所有离屏层的落点与尺寸都变了：缓存必须整体作废。
	if c.cache != nil {
		c.cache.Clear()
	}
	return nil
}

// Invalidate 标记一块区域需要重绘（区域坐标 = DIP，入口统一换算物理）。
func (c *Compositor) Invalidate(r geom.Rect) {
	if r.IsEmpty() || c.dst == nil {
		return
	}
	c.damage.Add(c.scaleRect(r).Intersect(c.dst.Bounds()))
}

// ExtendPresent 把 r 并入本帧呈现区：只扩展 Presenter 的转换/上屏外包，
// 不参与清屏与指令回放（调用方保证该区像素已由 blit 等操作直接写入）。
func (c *Compositor) ExtendPresent(r geom.Rect) {
	if r.IsEmpty() || c.dst == nil {
		return
	}
	c.presentRegion.Add(c.scaleRect(r).Intersect(c.dst.Bounds()))
}

// InvalidateAll 标记整屏。
func (c *Compositor) InvalidateAll() {
	if c.dst == nil {
		return
	}
	c.damage.Add(c.dst.Bounds())
}

// Damage 返回当前累计的脏区（只读）。
func (c *Compositor) Damage() *Region { return &c.damage }

// LastPresented 返回上一帧提交的区域。
func (c *Compositor) LastPresented() *Region { return &c.last }

// Draw 执行一帧。
//
// dl 为 nil 表示"本帧没有新指令"（例如只有 damage 需要清屏），仍然会提交。
// 返回的 Stats.Presented=false 表示没有可提交内容（静止帧）。
func (c *Compositor) Draw(dl *render.DisplayList) (Stats, error) {
	began := time.Now()
	var st Stats
	if c.dst == nil {
		return st, errors.New("wg/composite: 合成目标未初始化")
	}
	c.beginFrame(&st)

	// 注意：这里**不**把 dl.Bounds() 自动并入脏区。
	//
	// damage 的唯一来源是上层（画布树/场景）的失效通知。如果录制完就把
	// 包围盒当地次脏区，那么"每帧重录"会让每帧都全量重画，C14（静止零帧）
	// 立刻失效——而重录本身在 M2 之后只在脏帧发生，所以这条捷径只会误导。
	// 忘了 Invalidate 的后果由 --damage 的面积断言暴露，而不是靠这里兜底。

	if c.damage.IsEmpty() {
		// 静止帧：不提交（C14）
		c.endFrame(&st, began, false)
		return st, nil
	}

	// 逐脏矩形清屏 + 裁剪回放：与 DrawTree 同口径（多矩形伤害不被外包放大）。
	var (
		clearDur  time.Duration
		rasterDur time.Duration
		textDur   time.Duration
		drew      bool
	)
	for _, dmgRect := range c.damage.Rects() {
		clip := dmgRect.Intersect(c.dst.Bounds())
		if clip.IsEmpty() {
			continue
		}
		drew = true
		// 1) 只清脏区，不做整屏清屏
		tClear := time.Now()
		c.dst.FillRect(clip, c.bg)
		clearDur += time.Since(tClear)

		// 2) 形状与文字（S≠1：后端按 DIP→物理统一缩放回放）
		if dl != nil && !dl.Empty() {
			tRaster := time.Now()
			if ob, tp, ok := c.orderedTextReady(); ok {
				drawSt, td := c.drawOrdered(ob, tp, c.dst, dl, clip, 0, 0, true)
				st.Raster.Add(drawSt)
				textDur += td
				if elapsed := time.Since(tRaster); elapsed > td {
					rasterDur += elapsed - td
				}
			} else {
				st.Raster.Add(c.drawCommands(c.dst, dl, clip, 0, 0))
				rasterDur += time.Since(tRaster)

				// 3) 文字回放（像素已就位，设备空间）
				if dl.HasText() {
					if c.text != nil {
						tText := time.Now()
						c.st.textLines += c.paintText(c.dst, dl, clip, true, 0, 0)
						textDur += time.Since(tText)
					} else {
						c.st.textSkipped = true
					}
				}
			}
		}
	}
	st.ClearDuration = clearDur
	st.RasterDuration = rasterDur
	st.TextDuration = textDur
	if !drew {
		c.damage.Clear()
		c.endFrame(&st, began, false)
		return st, nil
	}

	// 4) 提交
	c.endFrame(&st, began, true)
	return st, nil
}

// DrawTree 用层树执行一帧（M2 的主路径）。
//
// 与 Draw 的区别是"怎么画"：Draw 把一张扁平指令表丢给后端；
// DrawTree 按层序走——指令切片直接画，需要合并的组（透明/裁剪/缓存边界）
// 先进离屏再整体混合，缓存命中的层连指令都不回放。
//
// damage 语义完全一致：脏区为空即静止帧，不提交（C14）。
// 层裁剪用的是**脏区外包矩形**，所以脏区越碎收益越低；
// 按矩形分别走层（多矩形 × 多层的笛卡尔积）留给 M3 的 damage 细化。
func (c *Compositor) DrawTree(t *Tree) (Stats, error) {
	began := time.Now()
	var st Stats
	if c.dst == nil {
		return st, errors.New("wg/composite: 合成目标未初始化")
	}
	c.beginFrame(&st)

	if t != nil {
		st.Layers = t.Layers()
		st.LayerGroups = t.Groups()
		st.LayerDowngraded = t.Stats().Downgraded
		// 清上一帧的命中标记，否则 --layers 会把陈旧的"已缓存"当成事实。
		t.Walk(func(l *Layer) bool {
			l.cached = false
			return true
		})
	}

	if c.damage.IsEmpty() {
		c.endFrame(&st, began, false)
		return st, nil
	}
	if c.damage.Bounds().Intersect(c.dst.Bounds()).IsEmpty() {
		c.damage.Clear()
		c.endFrame(&st, began, false)
		return st, nil
	}

	// 逐脏矩形绘制：每个矩形独立清屏 + 独立裁剪回放。
	//
	// 为什么不再用「脏区外包矩形」一刀切：滚动 blit 把整视口重画收敛成
	// 「新暴露边条 + 滚动条带」两三个小矩形，它们的**外包**往往就是整视口
	// （底边条 ∪ 右侧竖条 = 全屏）——用外包矩形绘制等于白 blit。逐矩形
	// 绘制后，每个小矩形只回放与它相交的图元（软件后端按 bounds 快速跳过
	// 不相交者），滚动帧成本随之降到边条级别。
	//
	// 单矩形脏区（绝大多数帧）行为不变：循环一次，等价于原逻辑。
	tClear := time.Now()
	root := t.Root()
	for _, rc := range c.damage.Rects() {
		clip := rc.Intersect(c.dst.Bounds())
		if clip.IsEmpty() {
			continue
		}
		c.dst.FillRect(clip, c.bg)
		if root != nil {
			c.drawLayer(root, c.dst, geom.Point{}, clip, 1, true)
		}
	}
	st.ClearDuration = time.Since(tClear)

	c.endFrame(&st, began, true)
	return st, nil
}

// beginFrame 复位帧内状态。
func (c *Compositor) beginFrame(st *Stats) {
	c.st = frameAcc{}
	st.Frame = c.frame
	if c.cache != nil {
		c.cache.BeginFrame()
	}
}

// endFrame 填写统计并推进帧号。
func (c *Compositor) endFrame(st *Stats, began time.Time, presented bool) {
	st.TextLines = c.st.textLines
	st.TextSkipped = c.st.textSkipped
	// 文字行缓存统计（累计）：仅当文字通道实现了 TextCacheReporter。
	if r, ok := c.text.(TextCacheReporter); ok && r != nil {
		h, m, b := r.TextCacheStats()
		st.TextCacheHits, st.TextCacheMisses, st.TextCacheBytes = h, m, b
	}
	st.LayerRasters = c.st.layerRaster
	st.LayerCacheHits = c.st.layerHits
	st.LayerSkipped = c.st.layerSkip
	st.BlendedPixels = c.st.blended
	if presented {
		st.Raster.Ops += c.st.ops
		st.Raster.Degraded += c.st.degraded
		// 树路径：文字在各层内回放，分段耗时已在 drawPicture 累计。
		if st.RasterDuration == 0 {
			st.RasterDuration = c.st.rasterTime
		}
		if st.TextDuration == 0 {
			st.TextDuration = c.st.textTime
		}
		// 4) 提交：记录本帧区域后清空 damage（一次提交，C13）。
		// 呈现外包 = 重绘 damage ∪ 呈现扩展区（blit 直接改写的像素）。
		c.last.Clear()
		c.last.AddRegion(&c.damage)
		c.last.AddRegion(&c.presentRegion)
		c.presentRegion.Clear()
		st.DamageArea = c.damage.Area()
		st.DamageRects = c.damage.Len()
		st.Presented = true
		c.damage.Clear()
	} else {
		// 无提交帧：呈现扩展区没有对应像素提交，直接作废。
		c.presentRegion.Clear()
	}
	st.Duration = time.Since(began)
	c.frame++
}
