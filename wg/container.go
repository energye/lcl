package wg

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/energye/lcl/wg/composite"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/host"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/headless"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/software"
	"github.com/energye/lcl/wg/raster/textdraw"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/textinput"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// Painter 是"把一帧的内容录进 Canvas"的回调。
//
// M1 的过渡形态：场景树（scene）与组件（ui）在 M2/M3 才落地，在那之前
// 由调用方直接往录制器里画。这不是临时 API——它的形状与将来的
// scene.Node.Paint(canvas) 一致，迁移时只需把回调体换成树的遍历。
type Painter func(c render.Canvas)

// state 是容器生命周期。
type state uint8

const (
	stateCreated state = iota
	stateRunning
	stateClosed
)

// String 返回可读名。
func (s state) String() string {
	switch s {
	case stateCreated:
		return "created"
	case stateRunning:
		return "running"
	case stateClosed:
		return "closed"
	default:
		return "?"
	}
}

// Container 是**唯一的父容器**，也是整个引擎的组合根。
//
// 它持有：宿主（Form + 根画布）、帧时钟、光栅后端、合成器与录制器。
// 使用者只与 Container 打交道，不直接接触 Surface 树与像素。
//
// 线程模型：所有公开方法都是线程安全的（内部单锁）。但**结构性变更**
// （Resize/Close）只允许在帧外调用；帧内变更必须走 RequestFrame
// 投递到下一帧（契约 C18）。
type Container struct {
	mu    sync.Mutex
	win   platform.Window
	opts  Options
	host  *host.Host
	clock frame.FrameClock

	// 渲染管线（首次出帧时惰性装配）
	backend         raster.Backend
	backendOverride raster.Backend
	textPainter     composite.TextPainter
	comp            *composite.Compositor
	rec             *render.Recorder
	paint           Painter

	// 内容树（M2 起是主路径；M1 的 Painter 仍然可用，两者可叠加）
	scene   *scene.Node // 组合根：内容 + 浮层根
	content *scene.Node
	// lastBuildTpl 保存最近一次 buildContext 模板（浮层 Slotize 在事件回调
	// 里读取，避免抢容器锁或并发读写字段）。
	lastBuildTpl atomic.Pointer[ui.BuildContext]

	// widget 是声明式内容源；widgetNode 是它最近一次 Build 出的节点。
	// 只支持一个根 widget（表单页就是一棵树），与 Mount(*scene.Node) 二选一。
	widget     ui.Widget
	widgetNode *scene.Node
	// rootSlot 是根组件槽位（普通子组件状态变化不置它脏）；slotDirtyQ 是
	// 帧首待重建脏槽位队列（去重后按深度由浅到深处理）。
	rootSlot     *ui.Slot
	slotDirtyMu  sync.Mutex
	slotDirtyQ   []*ui.Slot
	slotDirtySet map[*ui.Slot]bool
	ov           *overlay.Host
	focus        *input.FocusManager
	disp         *input.Dispatcher
	// tiSess 是平台化输入会话（真实窗由 Binder 注入；headless 用 fake）。
	tiSessAtomic atomic.Pointer[textinput.Session]
	// headless 输入：fake 服务（formtest/自检注入组合用）。
	tiFakeSvc *textinput.Service
	tiFake    *textinput.FakeMethod
	th        *theme.Data
	// thLive 是主题的原子快照：BuildContext.ThemeLive 用它让捕获旧 ctx 的
	// 闭包（浮层内容重建）读到当前主题；热路径不抢 c.mu。
	thLive atomic.Pointer[theme.Data]
	// inherited 是沿组件树向下传的配置（BuildContext.Inherited 的数据源）。
	inherited map[any]any
	// layoutAll 表示下一帧必须整树重排（挂载/换主题/resize）。
	layoutAll bool
	// zoomBits 是运行时 DPI 缩放覆盖（SetZoom 写入 Float32bits；0 = 无
	// 覆盖，回落到 Options.Scale 再回落到系统 DPI）。用原子存储是因为
	// Build 在 MountWidget/重建时**持 c.mu** 执行，组件（如缩放工具条）
	// 需要无锁读取当前缩放（ZoomLive），不能再抢同一把锁（自死锁实证）。
	zoomBits atomic.Uint32
	// pointerDowns/inputFrozenBits/normScaleBits 实现"手势坐标基准冻结"：
	// 指针按下期间（pointerDowns>0）输入归一化 DPI 固定在按下时刻的
	// normScaleBits；否则跟随当帧 effectiveScale。中途改缩放不改变
	// 本手势的指针→DIP 映射，拖动滑块控制缩放的"自反馈振荡"由此消除。
	pointerDowns    atomic.Uint32
	inputFrozenBits atomic.Uint32
	normScaleBits   atomic.Uint32

	// layerTree 是当前帧的层树（缓存命中的层跨帧复用）。
	layerTree *composite.Tree
	// picCache 是子树录制复用缓存（跨帧；动画帧只重录脏子树）。
	// 结构换树（rebuildScene）时清空——节点 id 已全换，旧条目必失效。
	picCache *composite.SubtreeCache
	// presenter 是呈现链路的最后一公里：把合成出的 Backing 提交给壳。
	// headless 容器为 nil（合成结果只在内存里，供出图/自检读取）。
	presenter platform.Presenter
	// front 是给非 UI 线程（审计/自检注入）与帧泵用的壳快照：
	// PushEvent 依据它判断是否需要把分发搬回 UI 线程；渲染投递经它。
	front atomic.Pointer[windowFront]

	// postUIQ 是 headless 下的"UI 线程投递"队列：组件定时器 goroutine
	// 只入队，FrameOnce 在帧首（容器锁外）执行——没有消息循环时的 UI
	// 线程等价物（真实宿主走 Binder.InvokeAsync / wmRequestInvoke）。
	postUIMu sync.Mutex
	postUIQ  []func()

	// layoutHooks 是 AfterLayout 登记表（owner → 回调）：重建前清空、
	// Build 期间重登，布局段后每帧执行（纯滚动帧也要跑——固定项结算
	// 依赖它，不能只在布局脏帧执行）。
	layoutHooksMu sync.Mutex
	layoutHooks   map[any]func()

	// 帧泵（Run 启动；无窗口模式下由调用方手动 FrameOnce/Tick）
	sched *frame.Scheduler // schedAtomic 是给平台回调（WM_SIZE/WM_PAINT）用的无锁快照。
	//
	// 为什么需要：这些回调在消息线程上，不能为了读一个指针去抢 c.mu——
	// 整帧合成会持有 c.mu 20–30ms，实测把 WM_SIZE 处理拖成 avg 25ms /
	// max 108ms，窗口边框跟不上鼠标（一卡一卡）。平台回调只做
	// "请求一次"（s.RequestResize / RequestFrame），调度器自身线程安全。
	schedAtomic atomic.Pointer[frame.Scheduler]
	ticker      *frame.ManualTicker

	// lastCursor 是最近一次命中的光标（平台层据此换鼠标指针）。
	lastCursor scene.Cursor
	// cursorApply 把分发器算出的光标落到平台窗口（真窗注入
	// Binder.SetCursor；headless 为 nil）。原子值避免输入热路径抢锁。
	cursorApply atomic.Pointer[func(scene.Cursor)]

	index       int
	last        time.Duration
	requested   atomic.Bool
	fullRepaint atomic.Bool
	// hoverStale 标脏悬停链：只有重建/布局/DPI 变化后指针位置命中的节点
	// 才可能变，帧前重放按需执行（静止帧/纯重绘帧不再每帧 HitTest）。
	hoverStale atomic.Bool
	// ignorePlatformInput 在审计模式下屏蔽全部平台输入（见 SetIgnorePlatformInput）。
	ignorePlatformInput atomic.Bool
	// droppedPlatformInput 记录审计期间被屏蔽的平台输入条数（环境干扰可见）。
	droppedPlatformInput atomic.Uint64
	// lastDamage 是最近一帧提交的脏区（诊断与门禁用）。
	lastDamage geom.Rect
	// routeAllow 是本帧允许整屏失效/根重建的 D0 全局原因位（帧首捕获后
	// 清零；见 route.go）。
	routeAllow uint32
	// routeMu 保护违规明细/序号（与 c.mu 分开：审计 goroutine 按游标读取，
	// 帧内只短暂持锁写入）。
	routeMu         sync.Mutex
	routeSeq        int
	routeViolations []RouteViolation
	// routeSnap 是最近违规后的原子快照（HUD 在帧内无锁读取）。
	routeSnap atomic.Pointer[RouteSnapshot]
	// frameSlotOldRects/frameRebuiltSlots 记录本帧重建的非根槽位旧范围
	// 与槽位句柄，布局后补新范围用于过度伤害判定（帧首清空）。
	frameSlotOldRects []geom.Rect
	frameRebuiltSlots []*ui.Slot
	// disableScrollBlit 关闭滚动 blit（A/B 对照与像素等价测试用）。
	disableScrollBlit bool
	// disableMoveBlit 关闭布局刚性平移 blit（A/B 对照与像素等价测试用）。
	disableMoveBlit bool
	// moveBlitCount 是成功搬运的帧数（测试/诊断用）。
	moveBlitCount int64
	// lastMove 是最近一次通过判定的刚性平移（诊断用）。
	lastMove   scene.RigidMove
	lastMoveOK bool
	// deferred 记录"帧内有人请求了下一帧"。帧内回调已经持锁，
	// 直接走 RequestFrame 会自己和自己抢锁（死锁），因此先存标志、帧末合并。
	deferred atomic.Bool
	// animating 是"本窗有活跃动画"标志（SetAnimating/SetAnimatingClaim 合成）：
	// 置位后帧泵按 60Hz 节拍标脏场景并续帧（动态组件驱动渲染）；未置位的窗
	// 严格按需渲染——有变化才出帧，静止零帧（C14）。
	animating atomic.Bool
	// animExplicit 是窗口级显式动画标志（demo 的 Container.SetAnimating）。
	animExplicit atomic.Bool
	// animClaims 是组件级动画声明集合（见 SetAnimatingClaim）。
	// 独立锁：方法会在 Build 内被调用，而 Build 路径已持 c.mu。
	// claimGen 是声明代：每次根重建自增；重建期组件用 SetAnimatingClaim
	// 重新声明会被盖上当前代，重建后清掉没续上的旧代声明——组件被移除/
	// 转静态后其 claim 自动释放，避免 60Hz 空转（Tabs/Spin 教训）。
	animMu     sync.Mutex
	animClaims map[any]uint64
	claimGen   uint64
	// animTickers 是逐帧动画回调（BuildContext.Ticker）：{fn, gen}。
	// 与 claims 共用声明代——重建后未重新登记的会被清掉。
	animTickers map[any]tickerEntry
	// animLegacy 表示存在"整窗标脏"的粗粒度动画声明（显式 SetAnimating
	// 或组件 claim）。仅 ticker 活跃时为 false：帧泵照转，但标脏交给
	// 回调自己（只脏动画节点、保层缓存）。
	animLegacy atomic.Bool
	// frameNow 是最近一帧的帧时钟快照（纳秒）。BuildContext.FrameNow 的
	// 数据源：同一帧内所有动画读到同一时间（Flutter frame timestamp 语义）。
	frameNow atomic.Int64
	// reduceMotion 是“减少动效”偏好：系统“显示动画”关闭或
	// WG_REDUCE_MOTION 显式覆盖。语义 = antd theme.token.motion=false
	// （三档时长归零，状态变更照走）。
	reduceMotion atomic.Bool
	// viewportDep 记录"上次 Build 是否读取了视口"（ViewportSize）。
	// resize 只对依赖视口的页面重建；固定布局页面只重排布局，免全树
	// Build（成熟框架语义：只为声明依赖的组件重建）。
	viewportDep bool
	// renderUI 表示组合在窗口主线程执行（交互壳置位；headless 走帧线程内联）。
	renderUI atomic.Bool
	// renderReq 是当前在途的渲染请求（单 outstanding，与帧槽一致）。
	renderReq atomic.Pointer[renderRequest]
	// renderCostUs 是最近一次主线程整帧（布局+合成+呈现）的耗时。
	// 超过一帧预算时，投递下一帧前留 inputBreath 空档给输入
	// （showcase §9：posted 渲染消息若永不停歇会饿死硬件输入）。
	renderCostUs atomic.Int64
	// 帧内分段耗时（诊断/探针）：布局与构建、清屏、形状光栅、文字回放。
	framePreUs    atomic.Int64
	frameClearUs  atomic.Int64
	frameRasterUs atomic.Int64
	frameTextUs   atomic.Int64
	// imeAnchor 是输入控件上报的光标锚点（节点 + 局部矩形），
	// 布局后换算成客户区坐标交给平台输入法（组合窗/候选窗定位）。
	// imeAnchorOwner/caretOwner 是登记者身份（见 BuildContext 的同名钩子）。
	imeAnchor      *scene.Node
	imeAnchorLocal geom.Rect
	imeAnchorOwner any
	imeCaret       geom.Rect
	imeCaretOK     bool
	imeCaretLast   geom.Rect // 上次同步给平台的矩形（去重 IMM 往返）

	// 插入符闪烁：caretNode 非 nil 时按系统节奏切换可见性。
	caretNode  *scene.Node
	caretOwner any
	caretOn    bool
	caretNext  time.Duration
	caretArmed bool
	st         state
}

// NewContainer 创建容器并绑定平台窗口。
//
// win 为 nil 时得到**无窗口容器**（等价于 NewHeadless）：内部使用 headless
// 壳（无消息循环/无呈现器），根画布尺寸为 0，可手动 Resize，用于自检与出图。
// LCL 用户：wg.NewContainer(lclhost.Wrap(form), opts)；headless：
// wg.NewHeadless(opts)。
func NewContainer(win platform.Window, opts Options) *Container {
	if win == nil {
		win = headless.New()
	}
	// 平台字体输入必须先于**任何排版**下发：MountWidget 会立即 Build，
	// 布局对象引用解析器生成的物理字体——平台 Start 阶段再改 UIFamily
	// 会重建解析器，场景里烘焙好的 Layout 全部指向旧 face（FaceLocation
	// 失配 → 字形掩版整页取不到；Linux SystemUIFont≠默认族名实测踩中，
	// Windows 因族名与默认值相同而从未暴露）。
	svc := win.Services()
	if svc != nil {
		if fam := svc.SystemUIFont(); fam != "" {
			text.SetPlatformInputs(text.PlatformInputs{UIFamily: fam, DPIScale: win.Scale()})
		}
	}
	// 引擎一次性冷启动（字体索引缓存 + 默认 face 解析 + shaping 缓存）
	// 在容器创建阶段完成，不进入组件 mount/首帧计时（07-TEXT-ENGINE.md D4）。
	text.Prewarm()
	// 字形掩版来自平台服务（Windows：DirectWrite）：像素基线与平台后端
	// 一致，headless 与真窗走同一注入点。
	if svc != nil {
		if gm := svc.GlyphMasks(); gm != nil {
			textdraw.SetMaskProvider(gm)
		}
	}
	textdraw.Warmup()
	c := &Container{
		win:   win,
		opts:  opts.normalized(),
		clock: frame.NewWallClock(),
		st:    stateCreated,
	}
	c.front.Store(&windowFront{w: win})
	c.disableMoveBlit = c.opts.DisableMoveBlit
	if os.Getenv("WG_SCROLL_BLIT") == "0" {
		c.disableScrollBlit = true
	}
	c.reduceMotion.Store(reduceMotionPref(win.Interactive(), svc))
	sz := win.ClientSize()
	c.host = host.NewSize(int(sz.W), int(sz.H), win.Scale())
	if !win.Interactive() {
		// headless：fake 服务让新契约下的输入链路（含自检/审计）不依赖平台 IME。
		fake := textinput.NewFakeMethod()
		svc := textinput.NewService(nil, fake)
		if sess, err := svc.Attach(0); err == nil {
			c.tiFake, c.tiFakeSvc = fake, svc
			c.tiSessAtomic.Store(sess)
		}
	}
	return c
}

// NewHeadless 创建一个不绑定窗口的容器，用于无显示器环境（CI、golden 出图、
// 契约自检）。尺寸由 Resize 指定。
func NewHeadless(opts Options) *Container { return NewContainer(headless.New(), opts) }

// windowFront 是壳的原子快照（避免热路径抢容器锁）。
type windowFront struct{ w platform.Window }

// Window 返回绑定的平台窗口；无窗口模式下返回 headless 壳。
func (c *Container) Window() platform.Window { return c.win }

// Options 返回生效的选项（已补齐默认值）。
func (c *Container) Options() Options { return c.opts }

// Host 返回宿主（画布树入口）。上层一般只需要 Root()。
func (c *Container) Host() *host.Host { return c.host }

// Root 返回根画布；容器关闭后返回 nil。
func (c *Container) Root() *host.Surface {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == stateClosed || c.host == nil {
		return nil
	}
	return c.host.Root()
}

// State 返回生命周期状态名（诊断用）。
func (c *Container) State() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st.String()
}

// Closed 表示容器已关闭。
func (c *Container) Closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st == stateClosed
}

// Clock 返回当前帧时钟。
func (c *Container) Clock() frame.FrameClock {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.clock
}

// SetClock 替换帧时钟（必须在 Run 之前调用）。
func (c *Container) SetClock(clk frame.FrameClock) {
	if clk == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == stateRunning {
		return
	}
	c.clock = clk
	c.last = clk.Now()
}

// SetPainter 设置每帧的内容录制回调。
func (c *Container) SetPainter(p Painter) {
	c.mu.Lock()
	c.paint = p
	c.mu.Unlock()
}

// SetBackend 替换光栅后端（A/B 对照与诊断用，必须在首次出帧前调用）。
func (c *Container) SetBackend(b raster.Backend) {
	c.mu.Lock()
	c.backendOverride = b
	c.mu.Unlock()
}

// ── 内容树 ──────────────────────────────────────────────────────────
//
// 树的形状：**组合根 Stack → [内容, 浮层根]**。
//
// 为什么浮层挂在同一棵树里而不是独立的第二棵树：
//   - 命中测试只走一遍，浮层天然"在前面"（同级后者在上），
//     不需要"先问浮层再问内容"的两段式判断，也就不会漏掉某一层；
//   - 合成层树也只有一棵，浮层的 z 与内容的 z 在同一个 Band 空间里排序；
//   - 悬浮/光标/捕获的路径都是"根→目标"，两棵树各算一次必然对不齐。

// Mount 挂载内容树根节点（nil 表示卸载）。
//
// 挂载后下一次出帧会整树重排。重复挂载会替换旧根，旧树的脏标记不再生效。
func (c *Container) Mount(root *scene.Node) {
	c.mu.Lock()
	if old := c.rootSlot; old != nil {
		c.rootSlot = nil
		old.Dispose()
	}
	c.clearSlotDirty()
	c.widget, c.widgetNode = nil, nil // 直接式树替换声明式树
	c.clearLayoutHooks()              // 换树后旧组件的布局钩子失效
	c.swapContent(root)
	c.mu.Unlock()
	c.RequestFrame()
}

// MountWidget 挂载一棵声明式组件树。
//
// 与 Mount(*scene.Node) 的关系：两者共用同一个内容槽，后挂的替换先挂的。
// 直接式节点（图表/画布）仍可走 Mount；表单页这类有状态的界面走这里。
//
// SetState 之后组件由帧循环自动按槽位局部重建——不需要调用方手动 Mount 第二次。
// 重建发生在帧内、布局之前，因此新节点的尺寸当帧就能生效。
func (c *Container) MountWidget(w ui.Widget) {
	if w == nil {
		c.mu.Lock()
		if old := c.rootSlot; old != nil {
			c.rootSlot = nil
			old.Dispose()
		}
		c.clearSlotDirty()
		c.widget, c.widgetNode = nil, nil
		c.clearLayoutHooks()
		c.swapContent(nil)
		c.mu.Unlock()
		c.RequestFrame()
		return
	}
	c.mu.Lock()
	c.ensureScene()
	c.viewportDep = false
	if old := c.rootSlot; old != nil {
		c.rootSlot = nil
		old.Dispose()
	}
	c.clearSlotDirty()
	c.clearLayoutHooks() // 替换挂载前清掉旧组件的布局钩子
	tpl := c.buildContext()
	slot := ui.NewRootSlot(w, tpl)
	c.widget, c.rootSlot = w, slot
	if slot != nil {
		c.widgetNode = slot.Child()
		c.swapContent(slot.Node())
	} else {
		c.widgetNode = nil
		c.swapContent(nil)
	}
	c.mu.Unlock()
	c.RequestFrame()
}

// SetInherited 设置沿组件树向下传递的值（主题之外的配置）。
// key 用私有类型的值，避免不同组件包之间撞键。
func (c *Container) SetInherited(key, value any) {
	c.mu.Lock()
	if c.inherited == nil {
		c.inherited = make(map[any]any)
	}
	c.inherited[key] = value
	c.mu.Unlock()
}

// Widget 返回当前挂载的组件（未挂载时为 nil）。
func (c *Container) Widget() ui.Widget {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.widget
}

// buildContext 组装 Build 环境（调用方持锁）。
func (c *Container) buildContext() *ui.BuildContext {
	scale := c.effectiveScale()
	th := c.th
	if th == nil {
		th = c.opts.Theme
	}
	if th == nil {
		th = theme.Default()
	}
	inherited := c.inherited
	ctx := &ui.BuildContext{
		Theme: th,
		Media: ui.MediaQuery{
			DPI:   geom.Size{W: 96 * scale, H: 96 * scale},
			Scale: scale, TextScale: 1,
			ReduceMotion: c.reduceMotion.Load(),
		},
		Focus: c.focus, Input: c.disp, Overlay: c.ov, Scheduler: c.sched,
		Inherited: func(key any) any {
			if inherited == nil {
				return nil
			}
			return inherited[key]
		},
		// 深层组件的状态变化 → 根 widget 置脏 + 请求帧。		// rebuildDirtyWidget 只扫根 widget 的脏位；深层组件直调 MarkDirty
		// 不请求帧的话，静止窗口（C14）永不重绘——真窗表现为"点了没反应"。
		// 置根脏必须用 SetDirtyOnly：根的 invalidate 往往就是本回调，
		// 走 MarkDirty 会形成 MarkDirty→InvalidateRoot→MarkDirty 无限递归。
		// 根 widget 必须**实时读**：buildContext 在首次 Build 前被调用，
		// 那时 c.widget 还没赋值——闭包捕获会拿到 nil，深层组件的置脏
		// 全部 no-op（动画窗只出两帧的根因）。
		RequestFrame: c.requestFrame,
		SetAnimating: c.SetAnimatingClaim,
		Ticker:       c.registerTicker,
		FrameNow:     c.frameNowValue,
		SlotRuntime:  c.slotRuntime(),
		InvalidateRoot: func() {
			if c.mu.TryLock() {
				w := c.widget
				c.mu.Unlock()
				if w != nil {
					if r, ok := w.(interface{ SetDirtyOnly() }); ok {
						r.SetDirtyOnly()
					}
				}
				c.requestFrame()
				return
			}
			// 帧内（本 goroutine 持锁，TryLock 必败）：直接置根脏，
			// 并经 deferred 让帧尾补一帧（见 FrameOnce 尾部的消费）。
			if w := c.widget; w != nil {
				if r, ok := w.(interface{ SetDirtyOnly() }); ok {
					r.SetDirtyOnly()
				}
			}
			c.deferred.Store(true)
		},
		// 视口是 **DIP**（契约见 ui.BuildContext.Viewport / c.viewport）。
		Viewport: c.viewport().Size(),
		// 视口依赖登记：本次 Build 有组件调用 ViewportSize() 即置位。
		ViewportUse: func() { c.viewportDep = true },
		// IME 光标锚点：输入控件在 Build 里上报（局部坐标，布局后换算）。
		// 按 owner 归属：未聚焦输入框的 nil 上报不得清掉已聚焦控件的锚点。
		ReportIMECaret: c.setIMECaretAnchor,
		// 新契约：任意可编辑组件经公开 Client 接入（迁移期需平台后端就绪）。
		TextInput: containerTextInput{c: c},
		// 插入符闪烁：输入控件上报光标节点，宿主负责 530ms 明暗切换。
		ReportCaret: c.setCaretNode,
		// 组件定时器（拖选自动滚动等）只能经 UI 线程改状态。
		PostUI: c.postUI,
		// 布局落定钩子（Scroll 固定项结算等；每帧布局段后执行）。
		AfterLayout: c.afterLayout,
		// 组件侧主题切换（doc 页头等）：整树重建 + 浮层跟随由 SetTheme 内部处理。
		SetTheme: c.SetTheme,
		// 实时主题通道：捕获旧 ctx 的浮层重建闭包读到当前主题。
		ThemeLive: func() *theme.Data { return c.thLive.Load() },
	}
	c.lastBuildTpl.Store(ctx)
	return ctx
}

// postUI 把回调异步投递到窗口 UI 线程。
//
// 真实壳经 Window.Post（WM_APP 消息）；headless 无消息循环时入队由
// FrameOnce 帧首执行（没有 UI 线程概念时的等价物）。组件定时器
// 的后台 goroutine 不得直接改模型/场景——与 UI 线程并发读写节点表会
// fatal: concurrent map read and map write（TextArea 真窗实证）。
func (c *Container) postUI(fn func()) {
	if fn == nil {
		return
	}
	if f := c.front.Load(); f != nil && f.w.Interactive() {
		f.w.Post(fn)
		return
	}
	c.postUIMu.Lock()
	c.postUIQ = append(c.postUIQ, fn)
	c.postUIMu.Unlock()
}

// drainPostUI 在帧首（容器锁外）执行 headless 投递队列。
//
// 回调里可能再次投递（续帧），循环执行到空；与 Binder.drainInvoke 同语义。
func (c *Container) drainPostUI() {
	for {
		c.postUIMu.Lock()
		if len(c.postUIQ) == 0 {
			c.postUIMu.Unlock()
			return
		}
		q := c.postUIQ
		c.postUIQ = nil
		c.postUIMu.Unlock()
		for _, fn := range q {
			fn()
		}
	}
}

// afterLayout 登记布局落定回调（见 BuildContext.AfterLayout）。
func (c *Container) afterLayout(owner any, fn func()) {
	if owner == nil {
		return
	}
	c.layoutHooksMu.Lock()
	if fn == nil {
		delete(c.layoutHooks, owner)
	} else {
		if c.layoutHooks == nil {
			c.layoutHooks = make(map[any]func(), 4)
		}
		c.layoutHooks[owner] = fn
	}
	c.layoutHooksMu.Unlock()
}

// clearLayoutHooks 清空登记（重建前/换树时；本轮 Build 会重新登记）。
func (c *Container) clearLayoutHooks() {
	c.layoutHooksMu.Lock()
	c.layoutHooks = nil
	c.layoutHooksMu.Unlock()
}

// runLayoutHooks 执行布局落定回调（帧内布局段后、伤害计算前）。
//
// 快照后锁外执行：回调可再登记/注销或标脏请求帧，不能持锁回调。
func (c *Container) runLayoutHooks() {
	c.layoutHooksMu.Lock()
	if len(c.layoutHooks) == 0 {
		c.layoutHooksMu.Unlock()
		return
	}
	hooks := make([]func(), 0, len(c.layoutHooks))
	for _, fn := range c.layoutHooks {
		hooks = append(hooks, fn)
	}
	c.layoutHooksMu.Unlock()
	for _, fn := range hooks {
		fn()
	}
}

func (c *Container) slotRuntime() *ui.SlotRuntime {
	return &ui.SlotRuntime{
		Dirty:          c.markSlotDirty,
		AfterLayout:    c.afterLayout,
		Ticker:         c.registerTicker,
		SetAnimating:   c.SetAnimatingClaim,
		ReportIMECaret: c.setIMECaretAnchor,
		ReportCaret:    c.setCaretNode,
	}
}

func (c *Container) queueSlotDirty(s *ui.Slot) {
	if s == nil {
		return
	}
	c.slotDirtyMu.Lock()
	if c.slotDirtySet == nil {
		c.slotDirtySet = make(map[*ui.Slot]bool, 4)
	}
	if !c.slotDirtySet[s] {
		c.slotDirtySet[s] = true
		c.slotDirtyQ = append(c.slotDirtyQ, s)
	}
	c.slotDirtyMu.Unlock()
}

// markSlotDirty 是 Slot 状态变更的宿主入口：入脏队列并请求下一帧。
func (c *Container) markSlotDirty(s *ui.Slot) {
	if s == nil {
		return
	}
	c.queueSlotDirty(s)
	if c.mu.TryLock() {
		c.mu.Unlock()
		c.RequestFrame()
		return
	}
	// 帧内/持锁回调（组件 Build 或主线程持有容器锁）：帧尾经 deferred 续帧。
	c.deferred.Store(true)
}

func (c *Container) clearSlotDirty() {
	c.slotDirtyMu.Lock()
	c.slotDirtyQ = nil
	c.slotDirtySet = nil
	c.slotDirtyMu.Unlock()
}

// dirtyAllSlotsLocked 标记整棵槽位树脏（主题/DPI/视口/动效偏好等全局语义）。
func (c *Container) dirtyAllSlotsLocked() {
	if c.rootSlot == nil {
		return
	}
	c.rootSlot.Visit(func(s *ui.Slot) {
		s.MarkDirtyOnly()
		c.queueSlotDirty(s)
	})
	if r, ok := c.widget.(interface{ SetDirtyOnly() }); ok {
		r.SetDirtyOnly()
	} else if m, ok := c.widget.(interface{ MarkDirty() }); ok {
		m.MarkDirty()
	}
}

// rebuildDirtySlots 在帧首只重建脏槽位（调用方持锁）。
//
// 同帧多脏槽位合批、按深度由浅到深处理；已被祖先重建带走或清理掉的
// 槽位由 Alive/ConsumeDirty 跳过。返回本帧是否有槽位内容被重建，以及
// 根槽位是否被重建（局部路径违规判定用）。
func (c *Container) rebuildDirtySlots() (rebuilt, rootRebuilt bool) {
	if c.rootSlot != nil {
		if d, ok := c.widget.(interface{ Dirty() bool }); ok && d.Dirty() {
			c.queueSlotDirty(c.rootSlot)
			c.rootSlot.MarkDirtyOnly()
		}
	}
	c.slotDirtyMu.Lock()
	q := c.slotDirtyQ
	c.slotDirtyQ = nil
	c.slotDirtySet = nil
	c.slotDirtyMu.Unlock()
	if len(q) == 0 {
		return false, false
	}
	sort.SliceStable(q, func(i, j int) bool { return q[i].Depth() < q[j].Depth() })
	count := 0
	for _, s := range q {
		if s == nil || !s.Alive() {
			continue
		}
		if !s.ConsumeDirty() {
			continue
		}
		if s == c.rootSlot {
			c.viewportDep = false
			s.RefreshTemplate(c.buildContext())
		}
		var slotOld geom.Rect
		if s != c.rootSlot {
			if old := s.Child(); old != nil {
				slotOld = old.SubtreePaintBoundsInRoot().RoundOut()
			}
		}
		if s.RebuildNow() {
			count++
			if s == c.rootSlot {
				rootRebuilt = true
			} else {
				if !slotOld.IsEmpty() {
					c.frameSlotOldRects = append(c.frameSlotOldRects, slotOld)
				}
				c.frameRebuiltSlots = append(c.frameRebuiltSlots, s)
			}
		}
	}
	if count > 0 {
		if c.rootSlot != nil {
			c.widgetNode = c.rootSlot.Child()
		}
	}
	return count > 0, rootRebuilt
}

// rebuildDirtyWidget 在帧首重建脏组件（兼容保留：词义已由脏槽位队列承担）。
func (c *Container) rebuildDirtyWidget() bool {
	r, _ := c.rebuildDirtySlots()
	return r
}

// swapContent 替换内容槽并同步组合根/分发器（调用方持锁）。
func (c *Container) swapContent(node *scene.Node) {
	old := c.content
	c.content = node
	c.layoutAll = true
	c.routeAllow |= routeAllowMount
	if c.scene != nil {
		c.rebuildScene()
		if c.disp != nil {
			c.disp.SetRoot(c.scene)
		}
	}
	if old != nil && old != node {
		old.ClearDirtyTree()
		// 旧树的 handler 登记必须清掉：重建每次产出全新节点，不清就是
		// 无界增长（悬停切换、逐键输入都是重建）。分发器会保留活跃
		// 捕获与悬停链引用的节点——手势要在"按下那一刻的路径"上完成。
		if c.disp != nil {
			c.disp.ForgetTree(old)
			// 再按"新场景树 ∪ 捕获 ∪ 悬停"整体清扫：ForgetTree 走不到
			// 更早树遗留在 keep 里的历史项（真窗连点 ~250KB/击泄漏根因）。
			c.disp.RetainRoot(c.scene)
		}
	}
	// 焦点树同理：瞬时控件的 FocusNode 会经 Node 指针钉住旧场景树
	//（卡片闭包每次 Build 新建控件的形态，~47KB/击）。
	if c.focus != nil {
		c.focus.PruneDetached(c.scene)
	}
}

// Content 返回内容树根（未挂载时为 nil）。
func (c *Container) Content() *scene.Node {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.content
}

// Scene 返回组合根（内容 + 浮层）。命中测试与录制都从它开始。
func (c *Container) Scene() *scene.Node {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureScene()
	return c.scene
}

// Walk 在容器锁内遍历组合根（内容 + 浮层）。
//
// 供工作线程（审计等）安全读取场景树：Scene() 返回的指针在锁外遍历会
// 与主线程布局（帧内写 size/offset）并发读写同一 Node，实测偶发
// "unexpected signal during runtime execution"（--audit 全量第 36 窗）。
// 回调内只读节点属性，**不得调用会重新获取容器锁的方法**（Scene/Snapshot 等）。
func (c *Container) Walk(fn func(*scene.Node) bool) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ensureScene() || c.scene == nil {
		return
	}
	c.scene.Walk(fn)
}

// rebuildScene 按当前内容与浮层重建组合根的子节点（调用方持锁）。
func (c *Container) rebuildScene() {
	if c.scene == nil {
		return
	}
	c.scene.RemoveAll()
	if c.picCache != nil {
		c.picCache.Reset() // 结构换树：节点 id 全换，子树快照必失效
	}
	if c.content != nil {
		// 内容必须铺满视口：Stack 对普通子节点用 LooseConstraints（按内容
		// 自然尺寸），会让只含窄导航+文字的页面缩成一小条、右侧内容宽 0。
		// SetStackPosition(0,0) 让内容成为 positioned 且 keepSize=false，
		// 走 TightConstraints(视口)——这正是"父容器铺满"的语义（浮层遮罩同理）。
		c.content.SetStackPosition(geom.Pt(0, 0)).SetPositionKeepSize(false)
		c.scene.Add(c.content)
	}
	if c.ov != nil {
		c.scene.Add(c.ov.Root())
	}
}

// ensureScene 惰性装配场景/浮层/焦点/分发器（调用方持锁）。
//
// 需要客户区尺寸：Compositor 与根节点的尺寸都来自它，0 尺寸时无处安放。
// 返回是否就绪。
func (c *Container) ensureScene() bool {
	if c.scene != nil {
		return true
	}
	if c.host == nil {
		return false
	}
	sz := c.host.ClientSize()
	if sz.W <= 0 || sz.H <= 0 {
		return false
	}
	if c.th == nil {
		c.th = c.opts.Theme
		if c.th == nil {
			c.th = theme.Default()
		}
	}
	c.thLive.Store(c.th)
	c.scene = scene.Stack().SetSize2(sz.W, sz.H)
	c.picCache = composite.NewSubtreeCache()
	// 树变脏 → 申请下一帧。挂在组合根上，内容与浮层的任何变更都能叫醒帧泵。
	c.scene.SetInvalidateHook(c.requestFrame)
	c.focus = input.NewFocusManager(input.NewFocusNode(false))
	c.ov = overlay.New(overlay.Options{
		Viewport: c.viewport,
		Focus:    c.focus,
		Now:      func() time.Time { return time.Now() },
		// 浮层内容统一由槽位宿主托管（Build/BuildCtx 内容自动包装成 Slot，
		// 浮层内子组件只登记浮层自身 Slot）。
		Slotize: func(e *overlay.Entry) overlay.ContentSlot {
			tpl := c.lastBuildTpl.Load()
			if tpl == nil {
				return nil
			}
			var s *ui.Slot
			switch {
			case e.BuildCtx != nil:
				bc := e.BuildCtx
				s = ui.NewSlotBuild(tpl, func(ctx *ui.BuildContext) *scene.Node {
					return bc(ctx)
				})
			case e.Build != nil:
				b := e.Build
				s = ui.NewSlotFromTemplate(tpl, b)
			}
			if s == nil {
				return nil
			}
			return s
		},
		// 浮层集合变化必然要重画：靠这次请求帧把新浮层推到屏幕上。
		OnChange: c.requestFrame,
	})
	// 让宿主记住当前主题：之后 Show 的条目按此刻主题盖章，SetTheme 时
	// 只重建"盖章不等于当前主题"的条目。
	c.ov.SetTheme(c.th)
	c.disp = input.NewDispatcher(c.scene)
	// 焦点管理器必须挂到分发器：否则 SetCurrent 只改内部状态，
	// Key/IME 仍投给旧节点（表现为"输入框有焦点框但打不出字"）。
	c.focus.Attach(c.disp)
	c.disp.OnCursorChanged(func(cur scene.Cursor) {
		// 光标落地：真窗由壳 SetCursor 换成系统手形/竖线等。
		// 用原子钩子而不是读 c.win：分发在消息线程，不能在热路径抢
		// c.mu（整帧合成持锁 20–30ms）。
		c.lastCursor = cur
		if p := c.cursorApply.Load(); p != nil {
			(*p)(cur)
		}
	})
	c.rebuildScene()
	return true
}

// viewport 返回根空间可用区域。
//
// 契约与 BuildContext.Viewport 一致：**DIP**（客户区物理 ÷ S；S=1 逐位
// 不变）。浮层 PlacementTop 居中/Toast 贴底都按它计算——曾直接报物理
// 像素，zoom≠1 时提示消息按物理中心当 DIP 居中（150% 下右偏 480 DIP）。
func (c *Container) viewport() geom.Rect {
	if c.host == nil {
		return geom.ZeroRect
	}
	sz := c.host.ClientSize()
	if s := c.effectiveScale(); s > 0 && s != 1 {
		sz = geom.Sz(roundf(sz.W/s), roundf(sz.H/s))
	}
	return geom.RectXYWH(0, 0, sz.W, sz.H)
}

// Overlay 返回浮层宿主（首次调用时装配）。
//
// 未就绪（还没有尺寸）时返回 nil——调用方必须先 Resize/Show 再弹浮层，
// 否则浮层没有视口可定位。
func (c *Container) Overlay() *overlay.Host {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ensureScene() {
		return nil
	}
	return c.ov
}

// Focus 返回焦点管理器（键盘导航与焦点域）。
func (c *Container) Focus() *input.FocusManager {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ensureScene() {
		return nil
	}
	return c.focus
}

// Dispatcher 返回事件分发器（给节点挂处理器用）。
func (c *Container) Dispatcher() *input.Dispatcher {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ensureScene() {
		return nil
	}
	return c.disp
}

// SetHandler 给节点挂事件处理器（等价于 Dispatcher().Set）。
func (c *Container) SetHandler(n *scene.Node, h input.Handler) {
	if d := c.Dispatcher(); d != nil {
		d.Set(n, h)
	}
}

// ── 主题 ────────────────────────────────────────────────────────────

// Theme 返回当前主题（未设置时为默认浅色）。
func (c *Container) Theme() *theme.Data {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.th == nil {
		if c.opts.Theme != nil {
			return c.opts.Theme
		}
		return theme.Default()
	}
	return c.th
}

// SetTheme 替换主题。
//
// "换主题"在渲染上等价于"整树重排 + 重录"：颜色不进布局，但字号/行高/
// 内边距进度量，所以不能只标绘制脏。整树重排的代价只在切换那一帧。
func (c *Container) SetTheme(t *theme.Data) {
	if t == nil {
		t = theme.Default()
	}
	c.mu.Lock()
	c.th = t
	c.opts.Theme = t
	c.thLive.Store(t)
	c.layoutAll = true
	c.routeAllow |= routeAllowTheme
	// 窗口清屏色跟随新主题（显式 Options.Background 除外）：只换组件树
	// 不换窗口底会出现"内容变暗、边缘留白"的割裂（用户真窗反馈）。
	if c.comp != nil {
		c.comp.SetBackground(c.resizeBackground())
	}
	// 字号/行高/内边距都是度量，换主题必须让组件重新 Build。
	c.dirtyAllSlotsLocked()
	ov := c.ov
	if c.scene != nil {
		c.scene.Relayout(c.rootConstraints())
	}
	// resize 过渡帧的填边色跟随主题（否则深色主题拖动时会闪浅色条带）。
	if c.presenter != nil {
		c.presenter.SetResizePresent(c.opts.ResizePresent == ResizePresentStretch, c.resizeBackground())
	}
	c.mu.Unlock()
	// 已开浮层跟随（P1 验收）：浮层内容不在组件树内，宿主按条目记录的
	// 主题指针差分重建。广播在锁外——组件重建内容会登记新节点、也可能
	// 回调 MarkDirty/RequestFrame（锁内会自锁）。语义 = antd ConfigProvider
	// 变更后弹出层 rerender：单点广播，不做 per-widget 轮询。
	if ov != nil {
		ov.SetTheme(t)
	}
	// 被换下的旧浮层内容已脱离场景：handler 与焦点登记录取用同一口径
	// 清扫（旧内容里的瞬时控件不清理就是无界增长）。
	c.mu.Lock()
	if c.scene != nil {
		if c.disp != nil {
			c.disp.RetainRoot(c.scene)
		}
		if c.focus != nil {
			c.focus.PruneDetached(c.scene)
		}
	}
	c.mu.Unlock()
	c.RequestFrame()
}

// resizeBackground 返回 resize 过渡帧填边/脏区清屏用的背景色。
//
// 优先显式 Options.Background；零值跟随当前主题背景（theme.Color.Background：
// 亮 #F5F5F5 / 暗 #000）——换主题时窗口底与组件区域一起变，不会留白边
// （P1 验收：窗口背景属于主题的一部分）。
func (c *Container) resizeBackground() geom.Color {
	if bg := c.opts.Background; bg != (geom.Color{}) {
		return bg
	}
	if th := c.thLive.Load(); th != nil {
		return th.Color.Background
	}
	if th := c.opts.Theme; th != nil {
		return th.Color.Background
	}
	return theme.Default().Color.Background
}

// rootConstraints 返回根节点的布局约束（调用方持锁）。
func (c *Container) rootConstraints() scene.Constraints {
	sz := geom.Size{}
	if c.host != nil {
		sz = c.host.ClientSize()
	}
	// 客户区是物理像素；布局在 DIP：按设备缩放折算。S=1 零变化。
	if s := c.effectiveScale(); s > 0 && s != 1 {
		sz = geom.Sz(roundf(sz.W/s), roundf(sz.H/s))
	}
	return scene.TightConstraints(sz)
}

// effectiveScale 返回 DIP→物理缩放源。
//
// 优先级：运行时 SetZoom 覆盖 > Options.Scale（启动期显式覆盖：--zoom
// 模拟 / golden 固定出图）> 系统 DPI（host.Scale）。0/缺省表示跟随下一级。
// 可无锁调用：zoom 覆盖是原子量、Options 不可变、host.Scale 有自身锁。
func (c *Container) effectiveScale() float32 {
	if bits := c.zoomBits.Load(); bits != 0 {
		return math.Float32frombits(bits)
	}
	if s := c.opts.Scale; s > 0 {
		return s
	}
	if c.host != nil {
		if s := c.host.Scale(); s > 0 {
			return s
		}
	}
	return 1
}

// DeviceScale 返回当前 DIP→物理缩放（审计像素映射/诊断用）。
func (c *Container) DeviceScale() float32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.effectiveScale()
}

func roundf(v float32) float32 { return float32(int(v + 0.5)) }

// ── 浮层便捷入口 ────────────────────────────────────────────────────

// ShowToast 弹一条自动消失的提示，返回句柄（未就绪时为 0）。
//
// 这是"引擎提供默认行为"的一个样本：位置、层带、关闭策略、停留时长
// 都不该由调用方每次手写——写十次必然有九种尺寸。
func (c *Container) ShowToast(msg string, d time.Duration) overlay.Handle {
	ov := c.Overlay()
	if ov == nil {
		return 0
	}
	if d <= 0 {
		d = 3 * time.Second
	}
	vp := c.viewport()
	const (
		w = float32(260)
		h = float32(40)
	)
	return ov.Show(overlay.Entry{
		Band:      theme.BandToast,
		Anchor:    overlay.PointAnchor(geom.Pt((vp.W()-w)/2, vp.Max.Y-h-48)),
		Placement: overlay.PlacementPoint,
		Size:      geom.Size{W: w, H: h},
		Dismiss:   overlay.DismissTimeout,
		Duration:  d,
		Tag:       "toast",
		Build: func() *scene.Node {
			th := c.Theme()
			n := scene.Box(scene.BoxSpec{
				Fill:   scene.Solid(th.Color.Surface),
				Radius: th.Radius.Base,
				Border: scene.Stroke(th.Color.Border, 1),
			})
			n.SetSize2(w, h)
			n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "toast"})
			tx := scene.Text(scene.TextSpec{
				Src:    msg,
				Color:  th.Color.Text,
				Layout: text.LayoutText(msg, text.DefaultFont(th.Font.SizeBase), text.Options{}),
			})
			// Box 的子节点靠 margin + 对齐放置（不是 Stack 的绝对定位）。
			tx.SetMargin(geom.Insets{Left: 12, Top: (h - tx.Size().H) / 2})
			n.Add(tx)
			return n
		},
	})
}

// ── 输入 ────────────────────────────────────────────────────────────

// PushEvent 实现 host.EventSink：接收平台层归一化后的事件。
// PushEvent 投递引擎事件（宿主归一化输出与审计合成注入共用入口）。
//
// 真实窗口的消息在 UI 线程；审计/自检从后台 goroutine 注入。输入分发会
// 触达输入法后端（TSF 文本服务/ImmSet*，UI 线程亲和）——后台调用时经
// 壳把分发同步搬回 UI 线程，随后端线程亲和约定（跨线程裸调曾致
// 真窗 audit 偶发 0xc000041d）。
func (c *Container) PushEvent(ev input.Event) bool {
	if ev == nil {
		return false
	}
	if f := c.front.Load(); f != nil && !f.w.OnUIThread() {
		var ok bool
		f.w.InvokeSync(func() { ok = c.pushEvent(ev) })
		return ok
	}
	return c.pushEvent(ev)
}

// InvokeUI 在窗口 UI 线程同步执行 fn（已在该线程/无窗口时直接执行）。
// 后台工作线程访问窗口/浮层宿主等 UI 线程状态时应经此入口串行化。
func (c *Container) InvokeUI(fn func()) {
	if fn == nil {
		return
	}
	if f := c.front.Load(); f != nil && !f.w.OnUIThread() {
		f.w.InvokeSync(fn)
		return
	}
	fn()
}

// pushEvent 在 UI 线程执行分发。
func (c *Container) pushEvent(ev input.Event) bool {
	switch e := ev.(type) {
	case *input.PointerEvent:
		// 手势基准冻结（见 pointerDowns 字段注释）：首个按键按下时快照
		// 归一化基准，全部抬起/取消/离开后解冻。
		switch e.Kind {
		case input.PointerDown:
			if c.pointerDowns.Add(1) == 1 {
				base := c.effectiveScale()
				if b := c.normScaleBits.Load(); b != 0 {
					base = math.Float32frombits(b)
				}
				c.inputFrozenBits.Store(math.Float32bits(base))
			}
		case input.PointerUp:
			if n := c.pointerDowns.Load(); n > 0 {
				if n == 1 {
					c.pointerDowns.Store(0)
					c.inputFrozenBits.Store(0)
				} else {
					c.pointerDowns.Store(n - 1)
				}
			}
		case input.PointerCancel, input.PointerLeave:
			if c.pointerDowns.Load() > 0 {
				c.pointerDowns.Store(0)
				c.inputFrozenBits.Store(0)
			}
		}
		return c.HandlePointer(e)
	case *input.KeyEvent:
		// 按键先给浮层（Esc 关闭），未消费再走焦点链。
		if c.handleOverlayKey(e) {
			return true
		}
		if d := c.Dispatcher(); d != nil {
			return d.Key(e)
		}
	case *input.WheelEvent:
		if d := c.Dispatcher(); d != nil {
			return d.Wheel(e)
		}
	case *input.IMEEvent:
		if d := c.Dispatcher(); d != nil {
			return d.IME(e)
		}
	}
	return false
}

// SetIgnorePlatformInput 开关平台输入事件（真窗审计用）。
//
// 审计通过 PushEvent 注入合成事件；真实鼠标的 WM_MOUSEMOVE/LEAVE/WHEEL
// 会清掉合成悬停或滚走页面（button/table/dropdown/menu hover 偶发 0
// 变化、点击 0 变化的实证），真人键盘/IME 同样会干扰审计输入流。
// 开启后平台来源的指针/滚轮/键盘/IME 事件全部丢弃，只接受合成事件。
func (c *Container) SetIgnorePlatformInput(on bool) {
	c.ignorePlatformInput.Store(on)
}

// PushPlatformEvent 实现 host.PlatformEventSink：平台事件入口。
func (c *Container) PushPlatformEvent(ev input.Event) bool {
	if c.ignorePlatformInput.Load() {
		if ev != nil {
			c.droppedPlatformInput.Add(1)
		}
		return false
	}
	return c.PushEvent(ev)
}

// PlatformInputDropped 返回审计期间被屏蔽的平台输入条数。
//
// 非零表示运行期间发生过真人鼠标/滚轮/键盘干扰（已被隔离，不影响审计）。
func (c *Container) PlatformInputDropped() uint64 {
	return c.droppedPlatformInput.Load()
}

// HandlePointer 处理指针事件，返回是否被消费。
//
// 顺序固定：**浮层 → 内容树**。命中浮层时事件分发给**浮层内容子树**
// （浮层根挂在 scene 内，HitTest 以浮层 content 为根可达——吞掉分发会让
// autocomplete 建议、select 选项等浮层内可点项永远收不到点击，--audit 实测
// "点建议无回填"）；未命中浮层才走内容树，且 OutsideClick 在此时关闭浮层。
func (c *Container) HandlePointer(ev *input.PointerEvent) bool {
	if ev == nil {
		return false
	}
	c.mu.Lock()
	ready := c.ensureScene()
	ov, d, f, root := c.ov, c.disp, c.focus, c.scene
	c.mu.Unlock()
	if !ready {
		return false
	}
	if ov != nil {
		if content := ov.HitContent(ev.PosRoot); content != nil {
			// 命中浮层：事件只发给浮层内容子树（不透传下层内容树——
			// 浮层是"最上面的一层纸"；模态遮罩无 content 命中，自然被挡）。
			return d.PointerIn(content, ev)
		}
		// 未命中浮层矩形：宿主判定 OutsideClick 关闭 / 模态遮罩吞掉。
		// 非模态外部点击在关闭浮层后**继续下传内容树**（web/antd 语义：
		// 同一次点击也作用于被点元素——点另一个日期框触发框即直接切换）；
		// 模态遮罩返回 false 吞掉（selftest「点遮罩不透传」实证）。
		if !ov.HandlePointer(ev, ev.PosRoot) {
			return false
		}
	}
	if d == nil {
		return false
	}

	// 点击非焦点子树 → 失焦（标准行为）：先记按下前的焦点与命中目标，
	// 分发后若焦点没被控件主动迁移、且目标不在焦点子树内，就清焦点。
	var before *input.FocusNode
	var hit *scene.Node
	if ev.Down() && f != nil {
		before = f.Current()
		if before != nil && before.Node != nil && root != nil {
			hit = input.HitTest(root, ev.PosRoot).Target()
		}
	}
	handled := d.Pointer(ev)
	if before != nil && f.Current() == before && !nodeWithin(hit, before.Node) {
		f.Blur()
	}
	return handled
}

// setIMECaretAnchor 记录输入控件上报的光标锚点（owner 归属语义见
// BuildContext.ReportIMECaret）。
//
// 编辑时刻（组合串更新/键入，消息线程帧外）立即把新光标推给平台：
// TIP 在写组合后**同步**查询 GetTextExt，若等帧尾才推，候选窗会先落在
// 旧光标、帧后再跳到新光标——逐键左右跳的直接来源。帧内（Build/布局
// 持锁，新节点尚未接入场景）不做映射，帧尾统一同步。
func (c *Container) setIMECaretAnchor(owner any, n *scene.Node, local geom.Rect) {
	if n == nil {
		if owner == nil || c.imeAnchorOwner == owner {
			c.imeAnchor, c.imeAnchorLocal, c.imeAnchorOwner = nil, geom.Rect{}, nil
		}
		return
	}
	c.imeAnchor, c.imeAnchorLocal, c.imeAnchorOwner = n, local, owner
	if c.mu.TryLock() {
		c.syncIMECaretLocked()
		c.mu.Unlock()
	}
}

// containerTextInput 是 BuildContext.TextInput 的容器实现。
type containerTextInput struct{ c *Container }

func (k containerTextInput) Focus(cl textinput.Client, t textinput.InputType) {
	if sess := k.c.tiSessAtomic.Load(); sess != nil {
		_ = sess.Focus(cl, t)
		sess.SyncSurrounding()
	}
}

func (k containerTextInput) Blur(cl textinput.Client) {
	if sess := k.c.tiSessAtomic.Load(); sess != nil && sess.Client() == cl {
		sess.Blur()
	}
}

func (k containerTextInput) SetCaret(owner any, n *scene.Node, local geom.Rect) {
	k.c.setIMECaretAnchor(owner, n, local)
}

// updateIMECaretLocked 把输入控件上报的光标锚点换算成客户区坐标（持锁）。
//
// 只认仍在当前场景树里的节点：重建换树后旧节点若没被新 Build 重新上报，
// 就清空锚点（候选窗不动，但不会再定位到幽灵光标）。
func (c *Container) updateIMECaretLocked() {
	n := c.imeAnchor
	if n == nil || c.scene == nil {
		c.imeCaretOK = false
		return
	}
	var chain []*scene.Node
	for x := n; x != nil; x = x.Parent() {
		chain = append(chain, x)
	}
	if chain[len(chain)-1] != c.scene {
		c.imeCaretOK = false
		return
	}
	m := geom.Identity
	for i := len(chain) - 1; i >= 0; i-- {
		m = chain[i].FrameMatrix(m)
	}
	p := m.MapPoint(c.imeAnchorLocal.Min)
	c.imeCaret = geom.RectXYWH(p.X, p.Y, c.imeAnchorLocal.W(), c.imeAnchorLocal.H())
	c.imeCaretOK = true
}

// syncIMECaretLocked 计算映射并推送（调用方持锁；仅主线程）。
//
// 仅当光标矩形变化时才调用平台：每次 SetCaret 会触发 IMM 摆位往返或
// TSF 记录；组合期每键一帧，无条件下发会在部分输入法上明显卡顿。
// 只有会话存在时才记录已推矩形——会话晚于锚点建立时不会丢首次定位。
//
// 推送的是**物理像素**客户区矩形：IMM/TSF 的候选窗定位（GetTextExt）
// 以屏幕物理像素为单位，场景/DIP 坐标必须经 S 换算。
func (c *Container) syncIMECaretLocked() {
	c.updateIMECaretLocked()
	if !c.imeCaretOK || c.imeCaret == c.imeCaretLast {
		return
	}
	sess := c.tiSessAtomic.Load()
	if sess == nil {
		return
	}
	c.imeCaretLast = c.imeCaret
	caret := c.imeCaret
	if s := c.effectiveScale(); s != 1 {
		caret = geom.RectLTRB(caret.Min.X*s, caret.Min.Y*s, caret.Max.X*s, caret.Max.Y*s)
	}
	sess.SetCaret(caret)
	sess.SyncSurrounding()
}

// syncIMECaret 帧尾同步（持锁入口）。
func (c *Container) syncIMECaret() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncIMECaretLocked()
}

// FakeIME 返回 headless 容器的 fake 输入后端（formtest/自检用；真实窗为 nil）。
func (c *Container) FakeIME() *textinput.FakeMethod { return c.tiFake }

// TextInputEngine 返回当前输入法后端的引擎控制器（未接入/不支持时 nil）。
//
// 上层用它做输入法菜单：列表/当前引擎/切换/激活开关（详见
// textinput.EngineController）。
func (c *Container) TextInputEngine() textinput.EngineController {
	sess := c.tiSessAtomic.Load()
	if sess == nil {
		return nil
	}
	return sess.Service().EngineController()
}

// TextInputProperties 返回输入属性控制器（IBus 中英/全半角等；不支持时 nil）。
func (c *Container) TextInputProperties() textinput.PropertyController {
	sess := c.tiSessAtomic.Load()
	if sess == nil {
		return nil
	}
	return sess.Service().PropertyController()
}

// TextInputCandidates 返回候选控制器（翻页/点选；不支持时 nil）。
func (c *Container) TextInputCandidates() textinput.CandidateController {
	sess := c.tiSessAtomic.Load()
	if sess == nil {
		return nil
	}
	return sess.Service().CandidateController()
}

// SetTextInputSession 接收 Binder 建立/销毁的平台化输入会话（迁移 A/B）。
func (c *Container) SetTextInputSession(sess *textinput.Session) {
	c.tiSessAtomic.Store(sess)
	if sess != nil {
		c.syncIMECaret()
	}
}

// caretBlinkPeriod 是插入符明暗切换间隔（Windows 默认 530ms）。
const caretBlinkPeriod = 530 * time.Millisecond

// setCaretNode 记录/重置插入符节点（Build 与编辑时调用；node=nil 且
// owner 是当前登记者时停止闪烁）。
//
// owner 归属是必需的：一个页面上有多个输入框，未聚焦者也会上报 nil；
// 不区分 owner 时，后构建的未聚焦输入框会把已聚焦输入框的插入符
// 从闪烁队列里清掉（真窗表现：刚点进输入框/重新聚焦时光标不闪）。
//
// 与 IME 锚点同一线程约定：Build 在帧内（持锁），编辑刷新在消息线程；
// P0 下二者都是窗口主线程，不发生并发写。
func (c *Container) setCaretNode(owner any, n *scene.Node) {
	if n == nil {
		if owner != nil && c.caretOwner != owner {
			return
		}
		c.caretNode, c.caretOwner, c.caretArmed = nil, nil, false
		c.caretOn = true
		return
	}
	c.caretOwner = owner
	if c.caretNode != n {
		c.caretNode = n
		c.caretOn = true
		n.SetVisible(true)
	} else if !c.caretOn {
		// 同一个节点上的编辑/移动：立即恢复可见并重置相位（标准光标行为）。
		c.caretOn = true
		n.SetVisible(true)
	}
	c.caretNext = c.clock.Now() + caretBlinkPeriod
	c.caretArmed = true
}

// updateCaretBlinkLocked 在帧首推进闪烁相位（调用方持锁）。
func (c *Container) updateCaretBlinkLocked(now time.Duration) {
	if c.caretNode == nil {
		return
	}
	// 换树后旧光标节点可能已不在场景里（新内容没有输入框/组件没上报 nil）。
	// 锚点用"是否仍在当前场景"兜底，避免给孤儿节点持续排闪烁帧。
	if !c.caretNodeAlive(c.caretNode) {
		c.caretNode, c.caretOwner, c.caretArmed = nil, nil, false
		c.caretOn = true
		return
	}
	if !c.caretArmed {
		c.caretNext = now + caretBlinkPeriod
		c.caretArmed = true
		return
	}
	if now < c.caretNext {
		return
	}
	c.caretOn = !c.caretOn
	c.caretNode.SetVisible(c.caretOn)
	c.caretNext = now + caretBlinkPeriod
}

// caretNodeAlive 判断节点是否仍挂在当前场景树上。
func (c *Container) caretNodeAlive(n *scene.Node) bool {
	if n == nil || c.scene == nil {
		return false
	}
	for x := n; x != nil; x = x.Parent() {
		if x == c.scene {
			return true
		}
	}
	return false
}

// scheduleCaretBlink 申请下一次插入符切换的帧（帧末调用）。
func (c *Container) scheduleCaretBlink() {
	if c.caretNode == nil {
		return
	}
	if c.scene != nil && !c.caretNodeAlive(c.caretNode) {
		return
	}
	s := c.schedAtomic.Load()
	if s == nil {
		return
	}
	d := c.caretNext - c.clock.Now()
	if !c.caretArmed || d < 0 {
		d = 0
	}
	if d > caretBlinkPeriod {
		d = caretBlinkPeriod
	}
	s.RequestFrameIn(d)
}

// BlurFocus 实现 host.FocusSink：窗口失活时清焦点。
//
// 审计输入隔离开启时同样忽略：审计用合成事件驱动真实窗，外部窗口抢焦点
// 触发的 WA_INACTIVE 若清掉引擎焦点，后续合成键序列会静默丢给空焦点
//（auto-complete 键盘用例在全量门禁偶发失败：↓↓Enter 未进输入框）。
func (c *Container) BlurFocus() {
	if c.ignorePlatformInput.Load() {
		return
	}
	c.mu.Lock()
	f := c.focus
	c.mu.Unlock()
	if f != nil {
		f.Blur()
	}
}

var _ host.FocusSink = (*Container)(nil)

// nodeWithin 判断 n 是否在 root 子树内（含自身）。
func nodeWithin(n, root *scene.Node) bool {
	for x := n; x != nil; x = x.Parent() {
		if x == root {
			return true
		}
	}
	return false
}

// HandleKey 处理键盘事件（浮层优先）。
func (c *Container) HandleKey(ev *input.KeyEvent) bool {
	if ev == nil {
		return false
	}
	if c.handleOverlayKey(ev) {
		return true
	}
	if d := c.Dispatcher(); d != nil {
		return d.Key(ev)
	}
	return false
}

// handleOverlayKey 把按键交给浮层（仅 Esc 有关闭语义）。
func (c *Container) handleOverlayKey(ev *input.KeyEvent) bool {
	c.mu.Lock()
	ov := c.ov
	c.mu.Unlock()
	return ov != nil && ov.HandleKey(ev)
}

// TickTime 推进浮层计时与动画（由帧泵每帧调用，无窗口模式下由门禁手动调）。
func (c *Container) TickTime(now time.Time) {
	c.mu.Lock()
	ov := c.ov
	c.mu.Unlock()
	if ov != nil && ov.Tick(now) > 0 {
		c.RequestFrame()
	}
}

// ResizeRequest 实现 host.ResizeSink：把平台尺寸变化转给节流调度器。
//
// 不能直接调 Resize：拖动窗口时会来几十条 WM_SIZE，每次都重建合成缓冲
// 既慢又会让画面抖动。交给 scheduler 节流+尾随：拖动中每帧（~16.7ms）
// 跟随一次，停下后尾随保证最后尺寸落地（纯尾随在连续 WM_SIZE 下永不触发）。
//
// 无锁：WM_SIZE 在消息线程上，只读 schedAtomic 并登记请求；真正应用尺寸
// 在调度器的定时器 goroutine 上执行，消息线程绝不等整帧合成。
func (c *Container) ResizeRequest(w, h int) {
	if s := c.schedAtomic.Load(); s != nil {
		s.RequestResize(w, h)
		return
	}
	// 还没有调度器（启动早期）：直接同步一次，保证首帧尺寸正确。
	c.Resize(w, h)
	c.RequestFrame()
}

// DPIChanged 实现 host.DPISink：DPI 变更在容器锁内应用。
//
// 平台回调（WM_DPICHANGED）在消息线程上只传事件；场景重排、组件重建与
// 根画布失效都在 c.mu 下进行，与 resize goroutine、帧线程串行——消息
// 线程直接改 Surface 会与整帧合成竞争（-race 实测）。文字度量/布局可能
// 依赖新缩放，沿用 SetTheme 的保守整树重建。
func (c *Container) DPIChanged(scale float32) {
	c.mu.Lock()
	if c.st == stateClosed || c.host == nil {
		c.mu.Unlock()
		return
	}
	c.host.SetScale(scale)
	c.layoutAll = true
	c.routeAllow |= routeAllowDPI
	c.dirtyAllSlotsLocked()
	if c.scene != nil {
		c.scene.Relayout(c.rootConstraints())
	}
	c.host.Root().Invalidate(c.host.Root().LocalBounds())
	c.requested.Store(true)
	c.mu.Unlock()
	c.RequestFrame()
}

var _ host.DPISink = (*Container)(nil)

// SetZoom 设置运行时 DPI 缩放覆盖（浏览器 zoom 语义：物理窗口不动，
// DIP 视口 = 客户区物理 ÷ S；<=0 清除覆盖，回落到 Options.Scale/系统 DPI）。
//
// 只置状态、不立刻布局：layoutAll + 整树重建 + 整根失效 + requestFrame，
// 布局/重排/整屏重绘在下一帧 FrameOnce 统一执行——拖动滑块的 60Hz 事件
// 自然合并为"每帧最多一次全量"，无需额外节流。合成器在帧首
// SetDeviceScale(S) 变化时清层缓存并整屏标脏（见 hidpi T2）。
func (c *Container) SetZoom(scale float32) {
	if scale < 0 {
		scale = 0
	}
	c.mu.Lock()
	if c.st == stateClosed || c.host == nil {
		c.mu.Unlock()
		return
	}
	if old := c.zoomBits.Load(); old != 0 && math.Float32frombits(old) == scale {
		c.mu.Unlock()
		return
	}
	if scale == 0 {
		c.zoomBits.Store(0)
	} else {
		c.zoomBits.Store(math.Float32bits(scale))
	}
	c.layoutAll = true
	c.routeAllow |= routeAllowZoom
	c.dirtyAllSlotsLocked()
	c.host.Root().Invalidate(c.host.Root().LocalBounds())
	c.requested.Store(true)
	c.mu.Unlock()
	c.RequestFrame()
}

// Zoom 返回当前 DIP→物理缩放（运行时覆盖 > Options.Scale > 系统 DPI）。
func (c *Container) Zoom() float32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.effectiveScale()
}

// ZoomLive 是 Zoom 的**无锁**版本：Build 在容器锁内执行（MountWidget/
// 重建），组件不能在 Build 里调 Zoom（自死锁）；读缩放显示值用本方法。
func (c *Container) ZoomLive() float32 { return c.effectiveScale() }

// inputScaleFor 返回本帧写入输入归一化的缩放：指针按下期间冻结在手势
// 起点基准（inputFrozenBits），否则为当帧有效缩放。冻结让拖动过程中
// 指针→DIP 的映射保持不变（缩放控件自身拖动时防止自反馈振荡）。
func (c *Container) inputScaleFor(frameScale float32) float32 {
	if c.pointerDowns.Load() > 0 {
		if b := c.inputFrozenBits.Load(); b != 0 {
			return math.Float32frombits(b)
		}
	}
	return frameScale
}

// Resize 修改客户区尺寸并重建帧缓冲。
//
// 这里**不做旧帧缩放**：resize 节流窗口是一帧，每次尺寸落地后
// fireResize 都会立刻申请一帧整屏重绘（Resize 已 Invalidate 全根 +
// layoutAll + widget MarkDirty），过渡帧由 DWM 拉伸上一张已提交帧兜底。
// 旧版逐像素最近邻铺满（4.5M 像素 ×2 次整数除法）实测 2880×1557 一次
// 要 46–55ms，全部花在消息线程上——最大化卡顿的主因，且那些像素从未
// 被提交（Presenter 只提交与客户区同尺寸的帧），已删。
func (c *Container) Resize(w, h int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == stateClosed || c.host == nil {
		return
	}
	c.routeAllow |= routeAllowResize
	c.host.Resize(w, h)
	if c.comp != nil {
		_ = c.comp.Resize(w, h)
	}
	c.host.Root().Invalidate(c.host.Root().LocalBounds())
	if c.scene != nil {
		// 根节点按 DIP 跟随视口（客户区物理尺寸 ÷ 设备缩放）；
		// 整树重排因为换行/份额都会变。
		s := c.effectiveScale()
		lw, lh := float32(w), float32(h)
		if s > 0 && s != 1 {
			lw, lh = roundf(lw/s), roundf(lh/s)
		}
		c.scene.SetSize2(lw, lh)
		c.layoutAll = true
	}
	// 组件可能按 MediaQuery 分支（窄屏换布局），尺寸变了就得重建。
	//
	// 但只重建**声明了视口依赖**的页面（上次 Build 调过 ViewportSize）：
	// 固定布局页面 resize 时只做布局重排，免全树 Build（成熟框架语义）。
	if c.viewportDep || c.rootSlot == nil {
		if c.rootSlot != nil {
			c.dirtyAllSlotsLocked()
		}
		if m, ok := c.widget.(interface{ MarkDirty() }); ok && c.rootSlot == nil {
			m.MarkDirty()
		}
	}
}

// RequestFrame 请求在下一帧处理（无 damage 的场景，如异步结果回填）。
//
// 除了记标志，还要**装填帧闹钟**：帧泵是"按需装填"的（C14），
// 没有这一句的话帧泵根本不会被叫醒——界面会停在上一帧，
// 直到别的原因（拖动窗口、鼠标划过）触发了帧。
//
// 无锁：输入/平台回调在消息线程调用它，不能为了读 sched 指针去抢 c.mu
// （整帧合成持有 c.mu 20–30ms）。
// RequestFullRepaint 请求下一帧整屏重绘（客户端候选面板变化/平台清屏后）。
func (c *Container) RequestFullRepaint() {
	c.fullRepaint.Store(true)
	c.RequestFrame()
}

// RequestFrame 请求下一帧（异步线程安全；帧泵按需装填）。
func (c *Container) RequestFrame() {
	c.requested.Store(true)
	if s := c.schedAtomic.Load(); s != nil {
		s.RequestFrame()
	}
}

// FramePending 报告是否有尚未呈现的帧请求（deferred 也算）。
//
// 帧泵按需装填：没有待处理请求时不会有新帧。审计的落帧握手必须据此
// 判断"要不要等"，否则空等到超时（message 3s TTL 断言在门禁负载下
// 因 click→断言延迟过期判 0 的实证）。
func (c *Container) FramePending() bool {
	return c.requested.Load() || c.deferred.Load()
}

// requestFrame 是"可能已经在帧内"的安全版本。
//
// 浮层宿主的 OnChange 既可能被用户代码调用（帧外），也可能被帧内的
// Relayout 触发。帧内不能直接装帧（本帧末会把 requested 清掉），
// 用 TryLock 区分：帧外直接装下一拍，帧内记 deferred 由帧末合并。
func (c *Container) requestFrame() {
	c.requested.Store(true)
	if c.mu.TryLock() {
		c.mu.Unlock()
		if s := c.schedAtomic.Load(); s != nil {
			c.requestNextTick(s)
		}
		return
	}
	c.deferred.Store(true)
}

// requestNextTick 申请"下一个 60Hz 边界"的帧（动画/自驱动续帧专用）。
//
// 为什么不是固定的"当前时刻 +16ms"：相对延迟会把每帧的合成耗时累加进
// 周期（帧尾 +16ms → 实测 29ms/帧 ≈ 34fps）。钉在墙钟的绝对 16.667ms
// 网格上，周期恒为 60Hz；超过一拍的慢帧自然跳到下一个边界（不补帧，
// 与 showcase/Flutter 的 vsync 语义一致）。
// 手动时钟保持固定 16ms：确定性门禁按 16ms 片推进，不引入网格相位。
func (c *Container) requestNextTick(s *frame.Scheduler) {
	s.RequestFrameIn(nextTickDelay(c.clock.Kind(), c.clock.Now(), frame.DefaultStep))
}

// nextTickDelay 计算"到下一个 60Hz 边界"的延迟。
//
// 墙钟：钉在绝对网格（delay ∈ (0, step]）；手动时钟保持固定 16ms 片长，
// 确定性门禁不引入网格相位（详见 requestNextTick 的说明）。
func nextTickDelay(kind frame.ClockKind, now, step time.Duration) time.Duration {
	if kind == frame.Manual {
		return 16 * time.Millisecond
	}
	delay := step - now%step
	if delay <= 0 {
		delay = step
	}
	return delay
}

// ensureCompositor 装配渲染管线（调用方持锁）。
func (c *Container) ensureCompositor() error {
	if c.comp != nil {
		return nil
	}
	size := c.host.ClientSize()
	w, h := int(size.W), int(size.H)
	if w <= 0 || h <= 0 {
		return ErrNotReady
	}
	be := c.backendOverride
	if be == nil {
		be = software.New(software.Options{DisableAA: !c.opts.AA})
	}
	c.backend = be
	// 文字通道：平台字形掩版 + 引擎合成（07-TEXT-ENGINE.md）。
	c.textPainter = textdraw.New()
	comp, err := composite.New(composite.Options{
		Backend:    be,
		Text:       c.textPainter,
		Width:      w,
		Height:     h,
		Background: c.resizeBackground(),
	})
	if err != nil {
		return err
	}
	c.comp = comp
	c.rec = render.NewRecorder(render.NewDisplayList(128))
	return nil
}

// Backing 返回合成结果（32bpp 预乘 BGRA，只读）；未出帧时为 nil。
func (c *Container) Backing() *raster.Backing {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.comp == nil {
		return nil
	}
	return c.comp.Backing()
}

// Snapshot 在容器锁内拷贝当前合成缓冲，返回独立的 32bpp BGRA 预乘位图。
//
// 与 Backing 的区别：Backing 返回的是主线程复用的活缓冲，跨线程在锁外读取
// 会与下一帧光栅写竞争。审计等需要在工作线程采样像素的场景必须用本方法，
// 拷贝在锁内完成，返回的缓冲与合成器再无关联。未出帧时返回 nil。
func (c *Container) Snapshot() *raster.Backing {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.comp == nil {
		return nil
	}
	b := c.comp.Backing()
	if b == nil || b.W() <= 0 || b.H() <= 0 {
		return nil
	}
	out := raster.NewBacking(b.W(), b.H())
	if out == nil {
		return nil
	}
	copy(out.Pix(), b.Pix())
	return out
}

// refreshCursorLocked 按最近指针位置重算光标（调用方持锁）。
//
// 光标是"指针位置 + 当前场景"的纯函数：浮层弹出/关闭、列表行删除、
// resize 等变化不伴随鼠标移动，必须主动刷新（Win32 WM_SETCURSOR 语义）。
// 真窗才有指针输入；headless 跳过。
func (c *Container) refreshCursorLocked() {
	f := c.front.Load()
	if f == nil || !f.w.Interactive() || c.disp == nil {
		return
	}
	if p, ok := f.w.PointerPos(); ok {
		c.disp.RefreshCursorAt(p)
	}
}

// ValidateInteractivity 检查"带指针处理器"的交互节点是否声明了光标语义。
//
// 光标是交互契约的一部分（antd/Web 语义）：可点击却显示箭头属于缺陷。
// 本检查由各功能窗的 --selfcheck 调用，机械门禁覆盖全部 108 窗——未来
// 新组件漏声明会在 go test ./wg/... 阶段直接失败，而不是靠人工查漏。
//
// 规则：节点注册了 Pointer 处理器（点击/拖动）且未 Disabled 时，
// HitSpec.Cursor 不得是 Default——必须显式声明语义光标；确实需要箭头
// 的交互面（原生滚动条、轮播拖拽区）声明 CursorArrow，这同时阻断
// 向祖先继承。返回人类可读的违规列表（空 = 通过）。
func (c *Container) ValidateInteractivity() []string {
	c.mu.Lock()
	root, d := c.scene, c.disp
	c.mu.Unlock()
	if root == nil || d == nil {
		return nil
	}
	var out []string
	root.Walk(func(n *scene.Node) bool {
		if n.Kind() == scene.KindSlot {
			// 透明 Slot 节点只承载组合身份/布局透传；处理器挂在其上时
			// 光标语义由实际命中子内容决定（Slot 自身不可见）。
			return true
		}
		h := n.HitSpec()
		if h.Cursor != scene.CursorDefault || h.Disabled {
			return true
		}
		if !d.HasPointerHandler(n) {
			return true
		}
		label := h.Label
		if label == "" {
			label = "<unlabeled>"
		}
		out = append(out, fmt.Sprintf("%s (kind=%v)", label, n.Kind()))
		return true
	})
	return out
}

// ReleasePresent 在主线程释放呈现层的 LCL 资源（位图/像素视图）。
//
// 必须在 Application.Run 返回前调用：Run 之后 LCL 运行时开始销毁，
// 再 Free 位图会访问违例。Application.Terminate 不会触发 OnClose，
// 所以退出路径要显式调这个。可重复调用（内部置空）。
func (c *Container) ReleasePresent() {
	c.mu.Lock()
	p := c.presenter
	c.mu.Unlock()
	if p != nil {
		p.Close()
	}
}

// PresentNow 立即把最近一帧提交到窗口 DC（必须在主线程调用）。
//
// 正常路径是 WM_PAINT → Presenter.Paint；但刚显示窗口时系统可能还没投递
// paint，自检/截图如果只看 WM_PAINT 会得到"painted=0"的假阴性。这个入口
// 让调用方能同步确认像素真的落地，不依赖消息时机。
func (c *Container) PresentNow() bool {
	c.mu.Lock()
	p := c.presenter
	c.mu.Unlock()
	if p == nil {
		return false
	}
	return p.Paint()
}

// PresentStats 返回呈现链路统计（帧提交到窗口 DC 的次数）。
// headless 容器没有 Presenter，返回零值。
func (c *Container) PresentStats() platform.PresentStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.presenter == nil {
		return platform.PresentStats{}
	}
	return c.presenter.Stats()
}

// LastRenderCost 返回最近一次主线程整帧（布局+合成+呈现）耗时。
func (c *Container) LastRenderCost() time.Duration {
	return time.Duration(c.renderCostUs.Load())
}

// LastFrameBreakdown 返回最近一帧的分段耗时：布局与构建、清屏、
// 形状光栅、文字回放（诊断/性能探针用）。
func (c *Container) LastFrameBreakdown() (pre, clear, raster, text time.Duration) {
	return time.Duration(c.framePreUs.Load()), time.Duration(c.frameClearUs.Load()),
		time.Duration(c.frameRasterUs.Load()), time.Duration(c.frameTextUs.Load())
}

// LastDamage 返回最近一帧提交的脏区（未提交过时为零矩形）。
func (c *Container) LastDamage() geom.Rect {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastDamage
}

// FrameOnce 走一遍完整帧流程并返回统计。
//
// 顺序（与 03-ENGINE.md §9 一致）：
//
//	damage 汇总 → 清脏区 → 录制（仅脏帧）→ 光栅 → 文字回放 → 提交 → 清画布脏标记
//
// 静止帧（无 damage、无结构变更、无帧请求）直接返回，不录制也不光栅（C14）。
func (c *Container) FrameOnce() (frame.Stats, error) {
	// 组件定时器的 UI 线程投递在帧首、容器锁外执行（回调内可能再次
	// 投递/请求帧，持锁执行会与回调里的容器调用死锁）。
	c.drainPostUI()
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.st == stateClosed || c.host == nil {
		return frame.Stats{}, ErrClosed
	}
	// 局部路径：捕获本帧的 D0 全局允许原因（帧内新产生的全局变更留给下一帧），
	// 早退路径恢复未消费的白名单位。
	frameAllow := c.routeAllow
	c.routeAllow = 0
	c.frameSlotOldRects = c.frameSlotOldRects[:0]
	c.frameRebuiltSlots = c.frameRebuiltSlots[:0]

	began := time.Now()
	now := c.clock.Now()
	// 先落帧时钟快照：本帧的布局钩子/paint 闭包/组件重建读到的都是同一个
	// 时间（动画相位一致性；manual 时钟下确定可复现）。
	c.frameNow.Store(int64(now))
	var st frame.Stats
	st.Index = c.index
	st.Now = now
	if c.index > 0 {
		st.Delta = now - c.last
	}

	// 浮层计时/动画标脏在容器锁内推进：帧线程与 resize goroutine（异步
	// 应用尺寸）会并发改场景树，锁外 MarkNeedsPaint 与整树布局竞争
	// （-race 实测）。
	if c.ov != nil && c.ov.Tick(time.Now()) > 0 {
		c.requested.Store(true)
	}
	if c.animLegacy.Load() && c.scene != nil {
		// 粗粒度通道（显式 SetAnimating / 组件 claim）：整窗标脏+关缓存。
		// MarkNeedsPaint 只递增根签名，独立子层（CustomPaint 图标等）的
		// 缓存键不变会命中旧画面（实测加载图标帧在跑但像素不动）。
		c.scene.MarkNeedsPaint()
		if c.comp != nil {
			c.comp.SetRasterCache(false)
		}
	} else if c.comp != nil {
		c.comp.SetRasterCache(true)
	}
	// 逐帧动画回调（Ticker）：布局前执行、UI 线程内，回调自己标动画节点
	// 的 paint 脏——伤区收敛到节点矩形，层缓存保留（重页动画 60Hz 的关键）。
	c.runAnimTickers(now)
	// 插入符闪烁：到点切换可见性并让脏区自然收敛到光标矩形。
	c.updateCaretBlinkLocked(now)

	// 组件重建要在布局之前：SetState 改了内容，当帧就得用新尺寸排版，
	// 否则界面会晚一帧才跟上状态（肉眼见"点一下慢半拍"）。
	slotRebuilt, rootRebuilt := c.rebuildDirtySlots()
	slotsRebuilt := slotRebuilt
	if slotRebuilt {
		c.requested.Store(true)
		// 重建换树后旧悬停链指向已卸载节点：帧前按最近指针位置重放
		// （见 refreshHoverFromPointer）。纯重绘/静止帧不重放。
		c.hoverStale.Store(true)
	}

	root := c.host.Root()
	if root != nil {
		st.Surfaces = root.Count()
	}

	if err := c.ensureCompositor(); err != nil {
		// 还没有尺寸（headless 未 Resize）：只做结构统计，与 M0 行为一致
		if root != nil {
			st.Damage = root.Damage()
			st.Dirty = root.HasDamage() || root.StructureDirty() || c.requested.Load()
			if st.Dirty && st.Damage.IsEmpty() {
				st.Damage = root.LocalBounds()
			}
		}
		st.FrameDuration = time.Since(began)
		c.index++
		c.last = now
		c.requested.Store(false)
		c.routeAllow |= frameAllow
		return st, nil
	}

	if root == nil {
		st.FrameDuration = time.Since(began)
		c.index++
		c.routeAllow |= frameAllow
		return st, nil
	}

	// 场景树：布局 → 脏区 → 录制。（M1 的 Painter 路径保留，可与场景树叠加）
	var (
		sceneDirty   scene.Dirty
		needLayout   bool
		fullRelayout bool
		layoutDone   bool
		sceneNodes   int
		// layoutContentOnly 表示本帧布局脏只落在虚拟化滚动内容子树内
		//（scrollPaintContent 行增删/重排）：纯滚动 blit 仍可安全搬运。
		layoutContentOnly bool
	)
	// 设备缩放（DIP→物理像素）：合成出口统一乘 S；1px 细线/边框吸附在
	// 设备空间取整。缩放源 = Options.Scale（覆盖）或系统 DPI。
	scale := c.effectiveScale()
	if c.comp != nil {
		c.comp.SetDeviceScale(scale)
	}
	// 输入归一化跟随同一个缩放源：Pointer 坐标为物理像素，命中在 DIP。
	// 指针按下期间冻结在手势起点基准（inputScaleFor）——拖动缩放滑块时
	// 映射不随 S 漂移，否则滑块值被反复重映射 → 放大/缩小振荡。
	if f := c.front.Load(); f != nil && f.w.Interactive() {
		ns := c.inputScaleFor(scale)
		c.normScaleBits.Store(math.Float32bits(ns))
		f.w.SetInputScale(ns)
	}
	if c.ensureScene() {
		// 布局帧序号：本帧的移动/尺寸变化在 TakeRigidMove 中按序号消费。
		c.scene.BeginMoveFrame()
		c.scene.SetDeviceScale(scale)
		if c.layoutAll {
			c.scene.Relayout(c.rootConstraints())
			c.layoutAll = false
			needLayout = true
			fullRelayout = true
		}
		sceneDirty = c.scene.AnyDirty()
		if sceneDirty.Layout {
			layoutContentOnly = c.scene.LayoutDirtyConfinedToScrollPaintContent()
			if c.scene.LayoutDirty(c.rootConstraints()) {
				needLayout = true
			}
			layoutDone = true
			sceneDirty = c.scene.AnyDirty()
			sceneDirty.Layout = false
		}
		if needLayout {
			// 布局落定后节点位置变化，指针下的命中可能改变：重放悬停链。
			c.hoverStale.Store(true)
			if c.ov != nil && c.ov.Count() > 0 {
				c.ov.Relayout() // 布局变了，锚点跟着走（空浮层没有锚点，跳过——
				// 否则滚动引起的布局会把空浮层根标脏，纯滚动 blit 被拒）
			}
		}
	}
	// 布局落定钩子：固定项结算等必须在伤害计算前、每帧执行（含纯滚动帧）。
	// 钩子内可标脏/请求帧，本帧后续伤害计算一并纳入。
	c.runLayoutHooks()
	if slotsRebuilt {
		// 布局钩子可能把新节点（如固定层内容）挂入场景后再清扫资源引用，
		// 否则局部重建期间临时脱离场景的节点会被误删 handler/焦点。
		if c.disp != nil && c.scene != nil {
			c.disp.RetainRoot(c.scene)
		}
		if c.focus != nil && c.scene != nil {
			c.focus.PruneDetached(c.scene)
		}
	}
	// 锚点同步：纯滚动不产生布局脏，锚在场景节点上的浮层（下拉建议/
	// 选择器/日期面板等）必须每帧按锚点当前根坐标重新对齐，否则页面
	// 滚动时浮层停在旧位置（真窗实测）。锚点未动的条目零开销早退。
	if c.ov != nil && c.ov.Count() > 0 {
		c.ov.SyncAnchors()
	}
	// IME 光标锚点：布局后把控件局部矩形换算成客户区坐标并推送
	// （焦点点击当帧就把候选窗定位到真实光标）。
	c.syncIMECaretLocked()

	// 结构/布局变化按场景局部伤害提交；仅 D0 白名单（平台画布结构变化、
	// 全量重排、显式 RequestFullRepaint）才整屏失效。
	fullRepaint := c.fullRepaint.Swap(false)
	var sceneRects []geom.Rect
	if c.scene != nil {
		// 单趟汇总脏标记/伤害矩形/节点数（空闲帧从三次全树遍历收敛为一次）。
		stt := c.scene.CollectState()
		sceneDirty = stt.Dirty
		if layoutDone {
			sceneDirty.Layout = false
		}
		sceneRects = stt.DamageRects
		sceneNodes = stt.Nodes
	}
	// 局部路径：记录本帧实际触发的整屏失效原因，供违规判定（白名单内不算）。
	var fullCauses []string
	if root.StructureDirty() {
		fullCauses = append(fullCauses, "structureDirty")
	}
	if fullRelayout {
		fullCauses = append(fullCauses, "fullRelayout")
	}
	if fullRepaint {
		fullCauses = append(fullCauses, "fullRepaint")
	}
	fullViolation := len(fullCauses) > 0 && frameAllow == 0 &&
		!(fullRepaint && !root.StructureDirty() && !fullRelayout)
	rootViolation := rootRebuilt && frameAllow == 0
	// 浮层合法变更范围每帧取走（即使本帧不做过度伤害判定也要清空）。
	var ovChangeRects []geom.Rect
	if c.ov != nil {
		ovChangeRects = c.ov.TakeChangeRects()
	}
	routeBlitFrame := false
	dirty := root.HasDamage() || root.StructureDirty() || c.requested.Load() || sceneDirty.Any() ||
		len(sceneRects) > 0 || fullRepaint || fullRelayout
	switch {
	case root.StructureDirty() || fullRelayout:
		c.comp.InvalidateAll()
	case fullRepaint:
		c.comp.InvalidateAll()
	case !root.Damage().IsEmpty():
		c.comp.Invalidate(root.Damage())
	default:
		for _, rc := range sceneRects {
			c.comp.Invalidate(damageBleed(rc))
		}
	}

	// 滚动 blit：纯平移帧把已呈现像素整体搬移、只重画新暴露边条。
	//
	// 为什么值得：滚动帧里 GDI 文字回放 + 软件光栅占大头，而内容只是平移，
	// 已呈现的像素完全可以复用。blit 后 damage 从"整视口"收敛到"新暴露
	// 边条 + 滚动条带"，滚动帧成本随之降到边条级别（丝滑的关键）。
	//
	// 安全前提（任一不满足就退回全量重画）：
	//   - 本帧是纯滚动（PureScrollDelta），无布局/结构/其它节点变脏；
	//   - 合成矩阵是 1:1 轴对齐（无 DPI 缩放），blit 像素量与设备像素一致；
	//   - 滚动节点在根空间无旋转/缩放（FrameInRoot 轴对齐）。
	// 注意：Scroll 偏移本身走布局（把子内容整体上移），因此 needLayout 不能
	// 作为否决条件——纯滚动与否由 PureScrollDelta 判定（它独立拒绝滚动条
	// 子树之外的任何布局/绘制脏源）。
	if dirty && c.paint == nil && c.scene != nil && !root.StructureDirty() {
		sc, delta, pureScroll := c.scene.PureScrollDelta()
		if pureScroll {
			routeBlitFrame = true
		}
		// S≠1 时 blit 的像素量与设备像素对不上（blit 按 DIP 量搬运物理缓冲）：
		// 退回全量重绘，正确性优先（成熟框架的缩放层同样禁用缓存平移）。
		// 本帧发生过局部/全量布局重排时禁止纯滚动搬运：布局可能改变
		// 节点结构/尺寸（如浮层/固钉状态切换），纯偏移搬运会丢掉结构伤害。
		// 例外：布局脏只落在 scrollPaintContent 虚拟化滚动内容子树内
		//（行节点增删/重排的常规滚动帧），内容变化由 ContentDirtyRects 并
		// 入暴露条带重画，blit 安全。
		if pureScroll && !c.disableScrollBlit && (!needLayout || layoutContentOnly) && c.effectiveScale() == 1 {
			// 有效视口 = 滚动节点自身矩形 ∩ 祖先裁剪（页面视口等）。
			// 祖先裁剪之外的像素既不在绘制回放里，也绝不能参与 blit/清屏。
			view := sc.ClipRectInRoot()
			// 位移 ≥ 视口尺寸时没有可复用的像素：跳过搬运，整视口一次重画。
			// （大块拷贝 + 条带与逐行脏矩形叠加会让同一文本被回放多次。）
			big := false
			if sc.ScrollAxis() == scene.Vertical {
				big = delta <= -int(view.H()+0.5) || delta >= int(view.H()+0.5)
			} else {
				big = delta <= -int(view.W()+0.5) || delta >= int(view.W()+0.5)
			}
			if sc.LayerInTree() {
				// 层内的滚动内容由各自离屏缓冲栅格化/缓存，根缓冲上的
				// blit 语义不成立：退回整有效视口重绘（正确性优先）。
				c.comp.Damage().Clear()
				c.comp.Invalidate(damageBleed(view))
			} else if big {
				c.comp.Damage().Clear()
				c.comp.Invalidate(damageBleed(view))
			} else if vp, ok2 := c.scrollBlit(c.comp.Backing(), sc, delta); ok2 {
				// blit 直接改写了已呈现像素：整块视口必须进入呈现区
				// （Presenter 按外包转换/上屏），否则框外的上沿条带
				// 只改在合成缓冲里，屏幕保留旧帧（滚动残影）。
				c.comp.ExtendPresent(view)
				c.comp.Damage().Clear()
				for _, rc := range vp {
					c.comp.Invalidate(damageBleed(rc))
				}
				// 虚拟化滚动内容：新暴露行并入条带。逐行矩形对**超宽行**是
				// 灾难（每条文本 op 与每个矩形都相交 → 回放次数≈行宽×矩形数）；
				// 合并成一个矩形并裁到滚动视口（预取行在视口外，不该带光）。
				if sc.ScrollPaintContent() {
					var u geom.Rect
					for _, rc := range sc.ContentDirtyRects() {
						rc = rc.Intersect(view)
						if rc.IsEmpty() {
							continue
						}
						if u.IsEmpty() {
							u = rc
						} else {
							u = u.Union(rc)
						}
					}
					if !u.IsEmpty() {
						c.comp.Invalidate(damageBleed(u))
					}
				}
			}
			// 滚动条子树自身（滑块位移/悬停）也必须重画：blit 只搬
			// 视口内容，滑块像素不跟着走。条是视口的兄弟节点，只受
			// 祖先视口（页面视口）约束——不能裁到滚动视口自身矩形。
			if rc := c.scene.ScrollBarDirtyRect(); !rc.IsEmpty() {
				if anc, ok := sc.AncestorClipRectInRoot(); ok {
					rc = rc.Intersect(anc)
				}
				if !rc.IsEmpty() {
					c.comp.Invalidate(damageBleed(rc))
				}
			}
			// 固定层（Affix）同理且更严格：blit 会把钉住的像素整块搬走，
			// 即使固定项自身没有脏也必须重画。两处都要：
			//   ① 原位（重画正确内容）；② blit 落点（清掉被搬过去的旧像素）。
			if rc := c.scene.ScrollFixedRect(); !rc.IsEmpty() {
				rc = rc.Intersect(view)
				if !rc.IsEmpty() {
					c.comp.Invalidate(damageBleed(rc))
					moved := rc
					if sc.ScrollAxis() == scene.Vertical {
						d := float32(-delta)
						moved = geom.Rect{Min: geom.Pt(rc.Min.X, rc.Min.Y+d), Max: geom.Pt(rc.Max.X, rc.Max.Y+d)}
					} else {
						d := float32(-delta)
						moved = geom.Rect{Min: geom.Pt(rc.Min.X+d, rc.Min.Y), Max: geom.Pt(rc.Max.X+d, rc.Max.Y)}
					}
					if moved = moved.Intersect(view); !moved.IsEmpty() {
						c.comp.Invalidate(damageBleed(moved))
					}
				}
			}
		}
		// 布局刚性平移：整块平移帧把已呈现像素按位移搬运，只重画暴露条带
		// 与内容真正变化的矩形（高度动画/列表位移的帧成本从"整片重画"
		// 收敛到条带）。纯滚动帧优先走上面的滚动 blit。
		if !pureScroll && needLayout && !c.disableMoveBlit {
			if mv, ok := c.scene.TakeRigidMove(); ok {
				if c.moveBlitLocked(mv) {
					routeBlitFrame = true
				}
			} else {
				c.lastMoveOK = false
			}
		}
	}

	// 两条绘制路径：
	//   - 场景树 → Build 层树 → DrawTree：组透明/路径裁剪/滤镜/层缓存都在这条；
	//   - 外部 Painter（c.paint）→ 扁平指令表 → Draw：兼容逃生舱，不带层。
	// 早期这里只走扁平路径，导致层能力（阴影模糊、组透明度、蒙版裁剪）
	// 在真窗里从未生效——单测与真窗表现不一致的根源。
	var (
		cs  composite.Stats
		err error
	)
	drawStart := time.Now()
	if dirty {
		if c.paint == nil && c.scene != nil {
			bopts := composite.BuildOptions{Cache: true}
			if c.picCache != nil && !c.opts.DisableSubtreeCache {
				bopts.Subtree = c.picCache
			}
			tree := composite.Build(c.scene, bopts)
			c.layerTree = tree
			cs, err = c.comp.DrawTree(tree)
		} else {
			c.rec.Reset()
			if c.scene != nil {
				c.scene.Record(c.rec)
			}
			if c.paint != nil {
				c.paint(c.rec)
			}
			cs, err = c.comp.Draw(c.rec.Finish())
		}
	} else {
		cs, err = c.comp.Draw(nil)
	}
	if err != nil {
		c.routeAllow |= frameAllow
		return st, err
	}
	st.Presented = cs.Presented
	st.Dirty = cs.Presented
	st.RasterOps = cs.Raster.Ops
	st.Degraded = cs.Raster.Degraded
	st.TextLines = cs.TextLines
	st.TextCacheHits = cs.TextCacheHits
	st.TextCacheMisses = cs.TextCacheMisses
	st.TextCacheBytes = cs.TextCacheBytes
	st.ClearDuration = cs.ClearDuration
	st.RasterDuration = cs.RasterDuration
	st.TextDuration = cs.TextDuration
	st.Layers = cs.Layers
	st.Nodes = sceneNodes
	if c.layerTree != nil {
		st.ReusedSubtrees = c.layerTree.ReusedSubtrees()
		st.ReusedCmds = c.layerTree.ReusedCmds()
		st.RecordedCmds = c.layerTree.RecordedCmds()
	}
	st.Damage = c.comp.LastPresented().Bounds()
	st.DamageArea = cs.DamageArea
	st.DamageRects = cs.DamageRects
	if cs.Presented {
		c.lastDamage = st.Damage
	}
	// 局部路径：过度伤害判定——本帧提交伤害超出合法变更范围
	//（场景脏区 ∪ 重建槽位旧/新范围 ∪ 浮层合法变更）。滚动/平移 blit、
	// 白名单纯重绘与全局语义帧不做判定。
	overSpill, overSpillRects := float32(0), 0
	skipOverCheck := frameAllow != 0 || fullRepaint || fullViolation || rootViolation ||
		routeBlitFrame || c.paint != nil
	if !skipOverCheck && cs.Presented && st.DamageArea > 0 {
		explained := make([]geom.Rect, 0, len(sceneRects)+len(c.frameSlotOldRects)+len(c.frameRebuiltSlots)+len(ovChangeRects))
		explained = append(explained, sceneRects...)
		explained = append(explained, c.frameSlotOldRects...)
		for _, s := range c.frameRebuiltSlots {
			if s == nil || !s.Alive() {
				continue
			}
			if ch := s.Child(); ch != nil {
				if r := ch.SubtreePaintBoundsInRoot().RoundOut(); !r.IsEmpty() {
					explained = append(explained, r)
				}
			}
		}
		explained = append(explained, ovChangeRects...)
		covers := routePhysicalCovers(explained, c.effectiveScale())
		overSpill, overSpillRects = routeDamageSpillArea(c.comp.LastPresented().Rects(), covers)
	}
	overViolation := overSpill > 2
	if fullViolation || rootViolation || overViolation {
		// 局部路径违规：非白名单整屏失效、根槽位重建或过度伤害。尾随帧
		// 让 HUD 在本次交互内刷新（该尾随帧自身不产生违规）。
		var kinds RouteViolationKind
		var causes []string
		if fullViolation {
			kinds |= RouteFullInvalidate
			causes = append(causes, fullCauses...)
		}
		if rootViolation {
			kinds |= RouteRootRebuild
			causes = append(causes, "root-widget")
		}
		if overViolation {
			kinds |= RouteOverDamage
			causes = append(causes, "unexplained-damage")
		}
		rootType := ""
		if rootViolation {
			rootType = fmt.Sprintf("%T", c.widget)
		}
		lb := root.LocalBounds()
		scale := c.effectiveScale()
		if scale <= 0 {
			scale = 1
		}
		vpArea := lb.W() * lb.H() * scale * scale
		c.recordRouteViolation(kinds, strings.Join(causes, "+"), rootType, st.DamageArea, st.DamageRects, vpArea, overSpill, overSpillRects)
		c.deferred.Store(true)
	}

	if cs.Presented {
		root.ClearDamageTree()
		root.ClearStructureDirty()
		if c.scene != nil {
			c.scene.ClearDirtyTree()
			// 记录各滚动节点"当前偏移已呈现"，供下一帧算 blit 位移。
			c.scene.Walk(func(n *scene.Node) bool {
				if n.Kind() == scene.KindScroll {
					n.MarkScrollRendered()
				}
				return true
			})
		}
		// 最后一公里：把本帧合成结果交给壳的呈现出口，驱动上屏。
		// 必须在清脏之前取 Damage（st.Damage 已保存），且只在真窗下存在。
		if c.presenter != nil {
			c.presenter.Submit(c.comp.Backing(), st.Damage)
		}
	} else if dirty {
		// 无像素伤害的脏帧（零尺寸/不可见节点等）：清脏避免空转续帧。
		root.ClearDamageTree()
		root.ClearStructureDirty()
		if c.scene != nil {
			c.scene.ClearDirtyTree()
		}
	}

	// 光标刷新：场景/布局变化（浮层弹出、行删除、resize、窗口激活后
	// 的首帧）时指针可能没有移动，光标仍须反映当前命中目标——这是
	// Win32 WM_SETCURSOR 的语义。headless 无 Binder，自然跳过。
	c.refreshCursorLocked()

	st.FrameDuration = time.Since(began)
	c.framePreUs.Store(int64(drawStart.Sub(began)))
	c.frameClearUs.Store(int64(cs.ClearDuration))
	c.frameRasterUs.Store(int64(cs.RasterDuration))
	c.frameTextUs.Store(int64(cs.TextDuration))
	c.index++
	c.last = now
	c.requested.Store(false)
	// 帧内的置脏/请求（组件 Build 尾的 MarkDirty、浮层 Relayout 回调）
	// 必须落到下一帧：无论本帧是否提交成功都补一帧——动画页靠这条
	// "每帧重建自己"续命；普通组件帧内 MarkDirty 也同样需要下帧生效。
	// （旧语义"没提交成功才补"会把动画页的续帧吞掉，动画停在第二帧。）
	if c.deferred.Swap(false) {
		c.requested.Store(true)
		if s := c.sched; s != nil {
			// 续帧钉在 60Hz 绝对网格（见 requestNextTick）；相对 16ms 会把
			// 合成耗时累加进周期，且帧内自驱动的动画页没有这一拍间隔就会
			// 全速空转（deferred 链实测跑出 400fps 拉满 CPU）。
			c.requestNextTick(s)
		}
	}
	return st, nil
}

// scrollBlit 在纯滚动帧把已呈现像素整体平移，返回本帧真正需要重画的
// 矩形。返回 false 表示不满足 blit 前提，调用方应退回全量重画。
//
// 前提：合成矩阵 1:1 轴对齐（无 DPI 缩放），滚动节点在根空间无旋转缩放。
// 不满足时返回 false——blit 的像素量与设备像素对不上会错位。
//
// 滚动条是压在视口之上的不透明覆盖层。blit 平移整个视口后，条带区里
// "被条盖住的内容"也一起搬了，而条自身位置变了——所以条带必须整块重画，
// 且重画带要覆盖**条的整列（行）直到视口边缘**：条右边/下边那几像素
// 内容被 blit 搬动过，不能留旧值，也不能漏画。
// damageBleed 把场景脏矩形外扩 1px 再交给合成器。
//
// 增量重绘按矩形裁剪回放；AA/圆角/描边的覆盖会跨出几何边界，边界像素
// 若只画"半份覆盖"，blit 搬运后与全量重绘差 1–2 级色阶（文字/插入符
// AA 边界实证）。外扩 1px 让边界像素按完整覆盖绘制。
func damageBleed(r geom.Rect) geom.Rect { return r.Expand(1) }

func (c *Container) scrollBlit(dst *raster.Backing, sc *scene.Node, delta int) ([]geom.Rect, bool) {
	if dst == nil || sc == nil {
		return nil, false
	}
	// 机制级守卫：DIP 位移 × 物理缓冲在 S≠1 下不成立（调用点还有一道
	// effectiveScale 门，这里防御绕过）。
	if c.effectiveScale() != 1 {
		return nil, false
	}
	m := sc.FrameInRoot()
	if !m.IsAxisAligned() || m.ScaleFactor() != 1 {
		return nil, false
	}
	// 有效视口：与祖先裁剪求交（页面视口等）。祖先裁剪之外没有绘制
	// 回放，blit/清屏越界就是白色条带残影的根源。
	view := sc.ClipRectInRoot()
	x0 := int(view.Min.X + 0.5)
	y0 := int(view.Min.Y + 0.5)
	x1 := int(view.Max.X + 0.5)
	y1 := int(view.Max.Y + 0.5)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > dst.W() {
		x1 = dst.W()
	}
	if y1 > dst.H() {
		y1 = dst.H()
	}
	if x0 >= x1 || y0 >= y1 {
		return nil, false
	}

	out := make([]geom.Rect, 0, 4)
	bars := c.scrollBarsOverlapping(sc, view)

	// blit 范围：沿滚动轴平移，但**交叉轴方向要避开垂直的那条条**——
	// 否则横向滚动会把竖条的像素横向拖进内容区（纵向滚动同理拖横条），
	// 红画带只覆盖条当前位置，被拖走的旧像素就留在内容里（花屏）。
	bx1, by1 := x1, y1
	for _, bar := range bars {
		if !bar.VisibleInTree() {
			continue
		}
		b := bar.BoundsInRoot().RoundOut()
		if b.IsEmpty() {
			continue
		}
		if sc.ScrollAxis() == scene.Vertical {
			// 纵向滚动：横向滚动条（在底部）会被纵向拖进内容，限制 y 上界。
			if bar.ScrollAxis() == scene.Horizontal {
				if v := int(b.Min.Y + 0.5); v > y0 && v < by1 {
					by1 = v
				}
			}
		} else {
			// 横向滚动：纵向滚动条（在右侧）会被横向拖进内容，限制 x 上界。
			if bar.ScrollAxis() == scene.Vertical {
				if v := int(b.Min.X + 0.5); v > x0 && v < bx1 {
					bx1 = v
				}
			}
		}
	}

	// 1) blit 视口（交叉轴裁到避让条后的范围）。
	var dx, dy int
	if sc.ScrollAxis() == scene.Vertical {
		dy = -delta
	} else {
		dx = -delta
	}
	if x0 < bx1 && y0 < by1 {
		exposed := dst.ScrollBlit(geom.RectLTRB(float32(x0), float32(y0), float32(bx1), float32(by1)), dx, dy)
		if !exposed.IsEmpty() {
			out = append(out, exposed)
		}
	}

	// 2) 滚动条带：每条整列（行）重画，从条的近侧边缘一直到视口边缘。
	for _, bar := range bars {
		if !bar.VisibleInTree() {
			continue
		}
		b := bar.BoundsInRoot().RoundOut()
		if b.IsEmpty() {
			continue
		}
		var band geom.Rect
		if bar.ScrollAxis() == scene.Horizontal {
			by := int(b.Min.Y + 0.5)
			band = geom.RectLTRB(float32(x0), float32(by), float32(x1), float32(y1))
		} else {
			bx := int(b.Min.X + 0.5)
			band = geom.RectLTRB(float32(bx), float32(y0), float32(x1), float32(y1))
		}
		if !band.IsEmpty() {
			out = append(out, band)
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// scrollBarsOverlapping 返回与给定视口（根空间矩形）相交的所有滚动条节点。
//
// 不能只找视口的兄弟节点：Both 模式下纵向视口嵌套在横向视口里，两条滚动条
// 是更外层 Stack 的兄弟，与内层滚动节点不同父。全树按"覆盖带与视口相交"
// 收集，才能同时覆盖单轴与双轴（含嵌套）情形。
// moveBlitLocked 处理布局刚性平移帧：把已呈现像素按整数位移搬运，
// 只把暴露条带与"内容真正变化"的矩形并入伤害。
//
// 成功时清掉调用方已置的全量伤害并重建目标伤害；失败时不做任何修改，
// 保留全量重画（正确性优先）。前提与滚动 blit 一致：合成 1:1、整数位移、
// 移动区可整块复用（由 scene.TakeRigidMove 判定）。
func (c *Container) moveBlitLocked(mv scene.RigidMove) bool {
	dst := c.comp.Backing()
	if dst == nil || (mv.Dx == 0 && mv.Dy == 0) || mv.Region.IsEmpty() {
		return false
	}
	if c.effectiveScale() != 1 {
		return false
	}
	rc := mv.Region.RoundOut()
	if rc.IsEmpty() {
		return false
	}
	// 位移量不小于搬运区维度时没有可复用像素（等价整片翻新）。
	if mv.Dy != 0 && (mv.Dy >= int(rc.H()) || -mv.Dy >= int(rc.H())) {
		return false
	}
	if mv.Dx != 0 && (mv.Dx >= int(rc.W()) || -mv.Dx >= int(rc.W())) {
		return false
	}
	exposed := dst.ScrollBlit(rc, mv.Dx, mv.Dy)
	if exposed.IsEmpty() {
		return false
	}
	// blit 直接改写了已呈现像素：搬运区必须进入呈现区（Presenter 按外包
	// 转换/上屏），再重建"暴露条带 + 变化矩形"的绘制伤害。
	c.comp.ExtendPresent(rc)
	c.comp.Damage().Clear()
	c.comp.Invalidate(damageBleed(exposed))
	for _, pr := range mv.Paint {
		c.comp.Invalidate(damageBleed(pr))
	}
	c.moveBlitCount++
	c.lastMove, c.lastMoveOK = mv, true
	return true
}

// LastRigidMove 返回最近一次通过判定并尝试搬运的刚性平移（诊断用）。
func (c *Container) LastRigidMove() (scene.RigidMove, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastMove, c.lastMoveOK
}

// MoveBlitCount 返回成功执行刚性平移 blit 的帧数（诊断/测试用）。
func (c *Container) MoveBlitCount() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.moveBlitCount
}

func (c *Container) scrollBarsOverlapping(sc *scene.Node, view geom.Rect) []*scene.Node {
	if c.scene == nil {
		return nil
	}
	var out []*scene.Node
	c.scene.Walk(func(n *scene.Node) bool {
		if n != sc && n.IsScrollBar() && n.VisibleInTree() {
			if n.BoundsInRoot().RoundOut().Intersects(view) {
				out = append(out, n)
			}
		}
		return true
	})
	return out
}

// countNodes 统计场景节点数（诊断用）。
func countNodes(n *scene.Node) int {
	if n == nil {
		return 0
	}
	c := 1
	for _, ch := range n.Children() {
		c += countNodes(ch)
	}
	return c
}

// Frames 返回已走过的帧数。
func (c *Container) Frames() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.index
}

// Start 启动本窗的帧泵/消息接管/呈现器，但**不进入平台消息循环**。
//
// 多窗口入口：平台消息循环全局只有一条（主窗 Run 里的 App.Run），
// 每个窗的帧泵/事件分发/呈现全部按容器隔离——Start 之后各窗即可独立
// 接收输入、独立出帧（静止零帧 C14，动画窗 60Hz 单 outstanding）。
// 主窗调 Run()（= Start + App.Run）；其余窗调 Start()。
//
// 窗口关闭（壳的 OnClose 回调）会停本窗帧泵并释放呈现层；主窗 Run 返回
// 即程序退出。
func (c *Container) Start() error {
	c.mu.Lock()
	if c.st == stateClosed {
		c.mu.Unlock()
		return ErrClosed
	}
	if c.win == nil || !c.win.Interactive() {
		c.mu.Unlock()
		return ErrNilForm
	}
	if c.sched != nil {
		c.mu.Unlock()
		return nil // 已在跑
	}
	win := c.win
	sched, err := frame.NewScheduler(frame.Options{
		Clock:  c.clock,
		Ticker: frame.NewTicker(),
		OnFrame: func(now, delta time.Duration) bool {
			// P0：组合在**窗口主线程**执行（与输入同线程），帧时钟只投递
			// 并等待完成。headless 时退化为帧线程内联。
			if c.renderUI.Load() {
				return c.renderOnMain()
			}
			return c.frameOnceAndContinue()
		},
		OnResize: c.fireResize,
	})
	if err != nil {
		c.mu.Unlock()
		return err
	}
	c.sched = sched
	c.schedAtomic.Store(sched)
	c.st = stateRunning
	c.renderUI.Store(true)
	c.mu.Unlock()

	// 平台服务：帧节拍计时精度（整进程一次）与系统剪贴板（headless 保持
	// nil，测试注入内存版）。
	svc := win.Services()
	if svc != nil {
		svc.RaiseTimerResolution()
		if cb := svc.Clipboard(); cb != nil {
			input.SetClipboard(cb)
		}
	}
	// 光标落地：Dispatcher 命中的 HitSpec.Cursor → 窗口鼠标指针。
	// 壳只在变化时调 SetCursor（避免每帧 FFI）。
	setCursor := func(cur scene.Cursor) { win.SetCursor(platformCursorOf(cur)) }
	c.cursorApply.Store(&setCursor)
	// 平台消息必须在消息循环启动前接管（否则鼠标键盘到不了分发器，输入法
	// 完全失联）。壳内部完成：Binder（Router/Normalizer）+ 输入法会话 +
	// 呈现器 + 无句柄画布控件 + OnClose。
	onClose := func() {
		sched.Stop()
		c.mu.Lock()
		p := c.presenter
		c.mu.Unlock()
		if p != nil {
			p.Close()
		}
		c.mu.Lock()
		c.st = stateClosed
		c.sched = nil
		c.schedAtomic.Store(nil)
		c.presenter = nil
		c.cursorApply.Store(nil)
		c.mu.Unlock()
		c.tiSessAtomic.Store(nil)
	}
	if err := win.Start(c, platform.StartHooks{
		Render:            c.renderFrame,
		OnClose:           onClose,
		ClientSizeChanged: func(w, h int) { c.host.SetClientSize(w, h) },
		Stretch:           c.opts.ResizePresent == ResizePresentStretch,
		Background:        c.resizeBackground(),
	}); err != nil {
		c.mu.Lock()
		c.sched = nil
		c.schedAtomic.Store(nil)
		c.renderUI.Store(false)
		c.st = stateCreated
		c.presenter = nil
		c.cursorApply.Store(nil)
		c.mu.Unlock()
		sched.Stop()
		return err
	}
	c.mu.Lock()
	c.presenter = win.Presenter()
	c.mu.Unlock()

	sched.RequestFrame()
	return nil
}

// Run 启动帧泵并进入消息循环，阻塞直到窗口关闭或 Close 被调用。
//
// 帧泵的形状：**按需装填**。没有脏帧、没有浮层计时、没有输入时不装闹钟，
// 于是静止界面一帧都不出（C14）——这是"CPU 占用 0%"与"每帧 0.1ms 但每秒
// 60 次"之间的区别，也是笔记本风扇转不转的区别。
//
// 多窗口：本方法 = Start + 平台消息循环（App.Run），作为**主窗**入口；
// 其余窗在 Run 之前调 Start()（见 Start 的注释）。
//
// 无窗口容器（NewHeadless）没有消息循环可进，返回 ErrNilForm；
// 那种场景请用 FrameOnce + ManualTicker 自己驱动。
func (c *Container) Run() error {
	// Start 已建好本窗的帧泵/消息接管/呈现器（含 OnClose 清理）；
	// 这里只进平台消息循环（全局唯一），返回即程序退出。
	if err := c.Start(); err != nil {
		return err
	}
	// 进入平台消息循环：帧闹钟在别的 goroutine 上触发，消息循环负责
	// 输入与窗口生命周期，两者不互相阻塞（否则拖动窗口时动画会停）。
	if app := c.win.App(); app != nil {
		if err := app.Run(); err != nil {
			return err
		}
	}

	c.mu.Lock()
	s := c.sched
	c.sched = nil
	c.schedAtomic.Store(nil)
	c.st = stateClosed
	c.mu.Unlock()
	if s != nil {
		s.Stop()
	}
	return nil
}

// platformCursorOf 把场景光标映射为平台语义光标（壳再落到系统枚举）。
func platformCursorOf(c scene.Cursor) platform.Cursor {
	switch c {
	case scene.CursorPointer:
		return platform.CursorPointer
	case scene.CursorText:
		return platform.CursorText
	case scene.CursorCrosshair:
		return platform.CursorCrosshair
	case scene.CursorMove:
		return platform.CursorMove
	case scene.CursorResizeEW:
		return platform.CursorResizeEW
	case scene.CursorResizeNS:
		return platform.CursorResizeNS
	case scene.CursorNotAllowed:
		return platform.CursorNotAllowed
	case scene.CursorArrow:
		return platform.CursorArrow
	}
	return platform.CursorDefault
}

// tickerEntry 是一条逐帧动画回调（BuildContext.Ticker）。
type tickerEntry struct {
	fn  func(now time.Duration)
	gen uint64
}

// renderRequest 是一次"主线程整帧渲染"请求（单 outstanding）。
type renderRequest struct {
	done       chan struct{}
	dispatched atomic.Bool
	presented  bool
}

// frameOnceAndContinue 执行一帧并续动画节拍（渲染入口的唯一实现）。
func (c *Container) frameOnceAndContinue() bool {
	st, ferr := c.FrameOnce()
	if ferr == nil && c.animating.Load() {
		// 60Hz 节拍续帧：动态组件驱动渲染；静止窗不进此分支（C14）。
		// 钉在绝对帧网格上（requestNextTick），慢帧跳过错过的边界。
		if s := c.schedAtomic.Load(); s != nil {
			c.requestNextTick(s)
		}
	}
	if ferr == nil {
		// 光标闪烁是低频率自驱动帧：按相位续装闹钟（静止窗也只每 530ms 一帧）。
		c.scheduleCaretBlink()
		// 浮层超时（Message/Notification）也要在空闲窗到点唤醒：按最近一条
		// 待超时浮层的剩余时长申请一帧，否则静止窗里消息永不自动消失。
		c.scheduleOverlayTimeout()
	}
	return ferr == nil && st.Presented
}

// scheduleOverlayTimeout 按最近一条待超时浮层的到期时刻申请一帧。
func (c *Container) scheduleOverlayTimeout() {
	c.mu.Lock()
	ov := c.ov
	c.mu.Unlock()
	if ov == nil || ov.Count() == 0 {
		return
	}
	remain := ov.NextTimeout(time.Now())
	if remain < 0 {
		return
	}
	if s := c.schedAtomic.Load(); s != nil {
		s.RequestFrameIn(remain)
	}
}

// postRender 请求壳在 UI 线程执行一帧；消息循环不可用时返回 false。
func (c *Container) postRender() bool {
	if f := c.front.Load(); f != nil && f.w.Interactive() {
		return f.w.PostRender()
	}
	return false
}

// renderOnMain 把一帧投递到窗口主线程执行并等待完成（帧时钟 goroutine）。
//
// P0 方案①：布局/录制/合成/呈现与输入分发同线程，消除场景树的穿线竞态。
// 无法投递（无窗/壳不支持）时退化为本 goroutine 内联合成一次（headless）。
//
// 投递成功后帧**只允许**在 UI 线程合成：消息循环尚未启动（窗口启动早期）
// 或唤醒在管道里丢失时，每 250ms 重投一次唤醒继续等待，绝不降级为本线程
// 内联——内联会与 UI 线程的输入分发并发碰场景树（x11 壳死锁轮实证）。
func (c *Container) renderOnMain() bool {
	req := &renderRequest{done: make(chan struct{}, 1)}
	c.renderReq.Store(req)
	// 慢帧后先留空队列让输入先走，再投下一帧（showcase §9 的 inputBreath）。
	if c.renderCostUs.Load() > int64(frame.DefaultStep) {
		time.Sleep(1500 * time.Microsecond)
	}
	if !c.postRender() {
		return c.frameOnceAndContinue()
	}
	for {
		select {
		case <-req.done:
			return req.presented
		case <-time.After(250 * time.Millisecond):
			if req.dispatched.Load() {
				// 主线程已开始渲染但较慢：等它完成（闭环，不叠加第二帧）。
				<-req.done
				return req.presented
			}
			if c.schedAtomic.Load() == nil {
				return false // 调度器已停（窗口关闭/退出）：不再指望派发
			}
			if !c.postRender() {
				// 壳在等待期间失活（窗口关闭）：本帧不再有 UI 线程可承接。
				return false
			}
		}
	}
}

// renderFrame 在窗口主线程执行一帧（Binder 收到 wmRequestRender）。
// refreshHoverFromPointer 按最近指针位置重放悬停链（帧前调用，锁外）。
//
// hover 是"指针位置 + 当前树"的纯函数：重建换树后旧链指向已卸载节点，
// 不重放则新节点收不到 Enter，悬停视觉丢失（--audit dropdown/table hover
// 0 变化实证）。放在帧前，重建帧当帧就能带上悬停视觉。
func (c *Container) refreshHoverFromPointer() {
	c.mu.Lock()
	d := c.disp
	c.mu.Unlock()
	if d == nil {
		return
	}
	if p, ok := d.LastPos(); ok {
		d.RefreshHoverAt(p)
	}
}

func (c *Container) renderFrame() {
	req := c.renderReq.Load()
	if req == nil || !req.dispatched.CompareAndSwap(false, true) {
		return
	}
	c.mu.Lock()
	p := c.presenter
	c.mu.Unlock()
	if p != nil {
		// 渲染方在主线程：present 不需要再走 posted 消息。
		p.SetSuppressPost(true)
	}
	began := time.Now()
	presented := c.frameOnceAndContinue()
	// 悬停是"指针位置 + 当前树"的纯函数：只有重建/布局后链上的节点
	// 身份才可能失效。帧后按需重放——Enter/Leave 会自行请求下一帧重绘
	// （此前每帧 HitTest，纯重绘帧白耗；放帧前会与持锁的 Build 竞争）。
	if c.hoverStale.Swap(false) {
		c.refreshHoverFromPointer()
	}
	if p != nil {
		p.SetSuppressPost(false)
		if presented {
			p.Present() // 同步 Invalidate+Update → Paint
		}
	}
	c.renderCostUs.Store(int64(time.Since(began)))
	c.syncIMECaret() // 组合窗/候选窗跟随光标
	req.presented = presented
	req.done <- struct{}{}
}

// fireResize 是节流前沿或尾随到期后的真正 resize。
//
// 尺寸取**当前客户区**而不是请求快照：WM_SIZE 在消息线程已即时更新
// host.client，异步 fire 若用 1–2ms 前的快照会把客户区回滚到旧值
// （host.Resize 会无条件写回），导致合成尺寸与窗口来回摆动。
func (c *Container) fireResize(w, h int) {
	if cs := c.host.ClientSize(); cs.W > 0 && cs.H > 0 {
		w, h = int(cs.W), int(cs.H)
	}
	c.Resize(w, h)
	c.RequestFrame()
}

// Scheduler 返回帧泵（未运行时为 nil）。
func (c *Container) Scheduler() *frame.Scheduler {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sched
}

// RunManual 启动一个由调用方手动推进的帧泵（无窗口门禁用）。
//
// 与 Run 的差别只有时钟与闹钟的来源：逻辑完全同一条路径，
// 否则门禁测的就不是真实运行的那套代码了。
func (c *Container) RunManual(clock *frame.ManualClock) *frame.ManualTicker {
	c.mu.Lock()
	if c.st == stateClosed {
		c.mu.Unlock()
		return nil
	}
	// 帧节拍计时精度（整进程一次）：headless 在 Windows 上也与真窗同口径。
	if svc := c.win.Services(); svc != nil {
		svc.RaiseTimerResolution()
	}
	tk := frame.NewManualTicker(clock)
	c.clock = clock
	c.ticker = tk
	sched, err := frame.NewScheduler(frame.Options{
		Clock:        clock,
		Ticker:       tk,
		ResizeTicker: tk,
		OnFrame: func(now, delta time.Duration) bool {
			// 浮层计时/动画标脏由 FrameOnce 在容器锁内统一推进。
			return c.frameOnceAndContinue()
		},
		OnResize: c.fireResize,
	})
	if err != nil {
		c.mu.Unlock()
		return nil
	}
	c.sched = sched
	c.schedAtomic.Store(sched)
	c.st = stateRunning
	c.mu.Unlock()
	sched.RequestFrame()
	return tk
}

// Close 关闭容器并释放整条管线。
//
// 释放顺序遵守 C21：先解绑视图（Surface），再释放位图（Backing/DIB），
// 最后归还池（M2 引入池后在此回收）。
func (c *Container) Close() {
	c.mu.Lock()
	if c.st == stateClosed {
		c.mu.Unlock()
		return
	}
	c.st = stateClosed
	h := c.host
	tp := c.textPainter
	s := c.sched
	tk := c.ticker
	c.host = nil
	c.comp = nil
	c.rec = nil
	c.sched = nil
	c.schedAtomic.Store(nil)
	c.ticker = nil
	c.ov = nil
	c.scene = nil
	c.content = nil
	c.disp = nil
	c.focus = nil
	c.mu.Unlock()

	if s != nil {
		s.Stop()
	}
	if tk != nil {
		tk.Stop()
	}
	if tp != nil {
		if cl, ok := tp.(interface{ Close() }); ok {
			cl.Close()
		}
	}
	if h == nil {
		return
	}
	if root := h.Root(); root != nil {
		// 视图解绑：从叶子往上摘；Detach 会改父的 children，所以先取快照。
		var detach func(*host.Surface)
		detach = func(s *host.Surface) {
			kids := make([]*host.Surface, len(s.Children()))
			copy(kids, s.Children())
			for _, child := range kids {
				detach(child)
			}
			s.Detach()
		}
		detach(root)
	}
}

// SetAnimating 设置"本窗有活跃动画"标志：置位后帧泵按 60Hz 节拍标脏
// 场景并续帧（动态组件驱动渲染）；清除后恢复严格按需渲染——有变化才出
// 帧，静止零帧（C14）。多窗隔离：每个容器独立持有自己的标志。
//
// 粗粒度通道：活跃期间整窗标脏并关闭层缓存。逐帧动画请优先用
// BuildContext.Ticker（只标动画节点自身脏，伤害区重画）。
func (c *Container) SetAnimating(on bool) {
	c.animExplicit.Store(on)
	c.animMu.Lock()
	c.recomputeAnimatingLocked()
	c.animMu.Unlock()
	if on {
		c.armAnimFrame()
	}
}

// SetAnimatingClaim 是组件级动画声明：按身份去重，任一组件仍在动画时
// 全窗保持 60Hz 标脏重录（不重建）。按钮等控件在 Build 里每帧调用（幂等）。
// 布尔覆盖会让"别的按钮重建时的 false"把 loading 的 true 冲掉（实测帧停）。
// 用 requestNextTick 而非 requestFrame：Build 常在帧内，帧内 requestFrame
// 走 deferred，实测该链在重建路径上不续帧。
func (c *Container) SetAnimatingClaim(id any, on bool) {
	c.animMu.Lock()
	if c.animClaims == nil {
		c.animClaims = map[any]uint64{}
	}
	if on {
		c.animClaims[id] = c.claimGen
	} else {
		delete(c.animClaims, id)
	}
	n := len(c.animClaims)
	c.recomputeAnimatingLocked()
	c.animMu.Unlock()
	if on && n > 0 {
		c.armAnimFrame()
	}
}

// registerTicker 登记/注销逐帧动画回调（BuildContext.Ticker；见 ui.BuildContext）。
func (c *Container) registerTicker(owner any, fn func(now time.Duration)) {
	if owner == nil {
		return
	}
	c.animMu.Lock()
	if fn == nil {
		delete(c.animTickers, owner)
	} else {
		if c.animTickers == nil {
			c.animTickers = map[any]tickerEntry{}
		}
		c.animTickers[owner] = tickerEntry{fn: fn, gen: c.claimGen}
	}
	n := len(c.animTickers)
	c.recomputeAnimatingLocked()
	c.animMu.Unlock()
	if fn != nil && n > 0 {
		c.armAnimFrame()
	}
}

// recomputeAnimatingLocked 由 animMu 持锁调用：合成本窗动画状态。
//
// animLegacy 只由显式动画与组件 claim 置位（整窗标脏+关缓存）；
// ticker 只维持帧泵（animating），标脏交给逐帧回调自己。
func (c *Container) recomputeAnimatingLocked() {
	legacy := c.animExplicit.Load() || len(c.animClaims) > 0
	c.animLegacy.Store(legacy)
	c.animating.Store(legacy || len(c.animTickers) > 0)
}

// beginClaimGen 在根重建前调用：代自增，重建期重新声明的组件会盖上新一代。
func (c *Container) beginClaimGen() {
	c.animMu.Lock()
	c.claimGen++
	c.animMu.Unlock()
}

// pruneClaims 在根重建后调用：清掉没在本次重建续声明的旧代 claim 与
// ticker（组件被移除/转静态后自动释放，避免 60Hz 空转）。
func (c *Container) pruneClaims() {
	c.animMu.Lock()
	gen := c.claimGen
	for id, g := range c.animClaims {
		if g != gen {
			delete(c.animClaims, id)
		}
	}
	for id, e := range c.animTickers {
		if e.gen != gen {
			delete(c.animTickers, id)
		}
	}
	c.recomputeAnimatingLocked()
	c.animMu.Unlock()
}

// runAnimTickers 执行本帧的逐帧动画回调（帧内、布局前、UI 线程）。
//
// 快照后锁外执行：回调可以再登记/注销（animMu）或标节点脏（场景变更在
// 帧内本就由帧线程/主线程完成）。
func (c *Container) runAnimTickers(now time.Duration) {
	c.animMu.Lock()
	if len(c.animTickers) == 0 {
		c.animMu.Unlock()
		return
	}
	fns := make([]func(time.Duration), 0, len(c.animTickers))
	for _, e := range c.animTickers {
		fns = append(fns, e.fn)
	}
	c.animMu.Unlock()
	for _, fn := range fns {
		fn(now)
	}
}

// armAnimFrame 装下一拍（线程安全；供动画声明直接驱动帧泵）。
func (c *Container) armAnimFrame() {
	if s := c.schedAtomic.Load(); s != nil {
		c.requestNextTick(s)
	}
}

// Animating 返回动画活跃标志。
func (c *Container) Animating() bool { return c.animating.Load() }

// ReduceMotion 返回当前“减少动效”偏好。
func (c *Container) ReduceMotion() bool { return c.reduceMotion.Load() }

// SetReduceMotion 设置“减少动效”偏好并重建内容树。
//
// 语义等价 antd `theme.token.motion=false`：三档时长全部归零，状态变更与
// 完成回调照走、无中间帧。用于运行期切换（系统设置变化/测试/演示）。
func (c *Container) SetReduceMotion(on bool) {
	c.mu.Lock()
	if c.reduceMotion.Swap(on) == on {
		c.mu.Unlock()
		return
	}
	c.routeAllow |= routeAllowMotion
	c.dirtyAllSlotsLocked()
	c.mu.Unlock()
	c.RequestFrame()
}

// frameNowValue 返回最近一帧的时钟快照（BuildContext.FrameNow 数据源）。
func (c *Container) frameNowValue() time.Duration {
	return time.Duration(c.frameNow.Load())
}

// reduceMotionPref 解析“减少动效”初始偏好。
//
// 优先级：WG_REDUCE_MOTION 显式覆盖（1/0）→ 交互壳读系统“显示动画”设置
// （平台服务 ClientAreaAnimation）→ headless 默认不减少（确定性门禁）。
func reduceMotionPref(interactive bool, svc platform.Services) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WG_REDUCE_MOTION"))) {
	case "1", "true", "on", "yes":
		return true
	case "0", "false", "off", "no":
		return false
	}
	if interactive && svc != nil {
		return !svc.ClientAreaAnimation()
	}
	return false
}
