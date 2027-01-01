// Package scene 是渲染树与布局：Node、Constraints、measure/arrange、录制。
//
// 它只描述"多大、放哪、谁在上、画什么"，**不持有像素**，也不碰 lcl。
//
// # 为什么 Node 是具体 struct 而不是 interface
//
// 设计文档 03-ENGINE.md §2.1 规定节点是**封闭集合**（15 种）。封闭集合一旦
// 承认，interface 的唯一作用就消失了：不需要用类型断言分派、不需要为每种
// 节点分配不同的堆对象、字段访问也不需要经过接口间接层。整棵树因此可以是
// 扁平的对象图，遍历成本与 `[]*Node` 一致。
//
// 代价是 `Node` 是个大 struct（约 40 个字段）。这是**刻意的**：UI 节点的
// 数量级是 10³–10⁵，而节点类型的数量级是 10¹。为前者优化访问局部性，
// 比后者那点内存浪费重要得多。
//
// Kind 决定**布局语义**，paint spec（Box/Text/Path/Image）决定**画什么**。
// 两者必须一致，`Validate` 负责抓不一致——见 node_test.go。
//
// 依赖：geom / render / text / theme（见 05-API-ROADMAP §1 的 C17 表）。
package scene

import (
	"math"
	"sync/atomic"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// Kind 是节点类型（封闭集合，15 种）。
type Kind uint8

const (
	// KindEmpty 只有布局与命中，不画（间距、点击热区、焦点环承载）。
	KindEmpty Kind = iota
	// KindBox 背景/边框/圆角/阴影 + 子节点按对齐叠放。
	KindBox
	// KindText 单/多行文本。
	KindText
	// KindPath 任意路径填充/描边（图标、图表、连线）。
	KindPath
	// KindImage 位图（含 fit 缩放）。
	KindImage
	// KindStack 层叠定位（z 序 = 子节点顺序）。
	KindStack
	// KindFlex 主轴排列（Wrap=true 时换行）。
	KindFlex
	// KindGrid 行列 + span + gutter。
	KindGrid
	// KindScroll 视口 + 内容偏移（单子节点）。
	KindScroll
	// KindClip 裁剪（矩形/圆角/路径），单子节点。
	KindClip
	// KindTransform 2D 仿射，单子节点；不影响布局尺寸。
	KindTransform
	// KindOpacity 组透明度，单子节点。
	KindOpacity
	// KindEffect 模糊/阴影/发光作用于整组，单子节点。
	KindEffect
	// KindSurface 子画布边界，单子节点。
	KindSurface
	// KindCustomPaint 逃生舱：回调里用 Canvas 录制。
	KindCustomPaint
	// KindSlot 透明挂载节点：单子内容、无自身绘制、无裁剪，布局/命中透明。
	KindSlot
)

// KindCount 是 Kind 的总数（断言与遍历用）。
const KindCount = 16

// String 返回可读名。
func (k Kind) String() string {
	switch k {
	case KindEmpty:
		return "empty"
	case KindBox:
		return "box"
	case KindText:
		return "text"
	case KindPath:
		return "path"
	case KindImage:
		return "image"
	case KindStack:
		return "stack"
	case KindFlex:
		return "flex"
	case KindGrid:
		return "grid"
	case KindScroll:
		return "scroll"
	case KindClip:
		return "clip"
	case KindTransform:
		return "transform"
	case KindOpacity:
		return "opacity"
	case KindEffect:
		return "effect"
	case KindSurface:
		return "surface"
	case KindCustomPaint:
		return "custom-paint"
	case KindSlot:
		return "slot"
	default:
		return "?"
	}
}

// ClipOp 是裁剪运算。
type ClipOp uint8

const (
	// ClipIntersect 与已有裁剪求交（默认）。
	ClipIntersect ClipOp = iota
	// ClipDifference 从已有裁剪中减去（挖洞）。
	ClipDifference
)

// ClipSpec 是节点的裁剪描述。
//
// 矩形裁剪走 scissor（快）；圆角/路径裁剪走覆盖率（慢但正确）。
// 裁剪矩形默认是"节点自身内容区"，即 (0,0,size)。
type ClipSpec struct {
	// Rect 是相对节点内容原点的裁剪矩形；零值表示用节点尺寸。
	Rect geom.Rect
	// Radius > 0 时按圆角裁剪。
	Radius float32
	// Path 非 nil 时按路径裁剪（优先级高于 Radius）。
	Path *render.Path
	// Op 是裁剪运算。
	Op ClipOp
	// AA 是否抗锯齿（圆角/路径裁剪有效）。
	AA bool
}

// BoxSpec 是 KindBox 的绘制描述。
//
// Fill 与 Border 都是 `render.Paint` 值（可比较、可批处理），
// 因此"hover 换个颜色"只是换一个字段值，不需要重建节点。
type BoxSpec struct {
	Fill   render.Paint
	Border render.Paint
	Radius float32
	// Corners 非 nil 时分角覆盖 Radius（CSS border-radius 分角语义；
	// 按钮组首末项外角圆、内角方的形态）。
	Corners *Corners
	// Shadow 是投影参数；nil 表示不投影。
	Shadow *ShadowSpec
}

// Corners 是分角圆角半径（左上/右上/右下/左下）。
type Corners struct {
	TL, TR, BR, BL float32
}

// ShadowSpec 是阴影（dx,dy,blur,spread,color）。
//
// 语义对齐 CSS box-shadow：spread 把阴影矩形向外扩（负值向内收），
// radius 同步增减；blur>0 走离屏卷积，blur<=0 走硬阴影（直接填充）。
// antd 的焦点光晕是 `0 0 0 2px rgba(…)`（零模糊 + 2px spread），用
// Spread 表达即可免掉一条滤镜层，也避免模糊近似的偏差。
type ShadowSpec struct {
	Dx, Dy float32
	Blur   float32
	Spread float32
	Color  geom.Color
}

// TextClauseKind 是组合分段显示语义（input.CompClauseKind 的场景镜像，
// 避免 scene 反向依赖编辑内核）。
type TextClauseKind uint8

const (
	// TextClauseInput 未转换段（细下划线）。
	TextClauseInput TextClauseKind = iota
	// TextClauseConverted 已转换段（粗下划线）。
	TextClauseConverted
	// TextClauseTarget 当前目标段（双下划线）。
	TextClauseTarget
)

// TextClause 是组合串内的一个显示分段（绝对 rune 区间）。
type TextClause struct {
	Start, End int32
	Kind       TextClauseKind
}

// TextSpec 是 KindText 的绘制描述。
type TextSpec struct {
	// Src 是原始文本（重排时需要）。
	Src    string
	Layout *text.Layout
	Color  geom.Color
	// Composing 是 IME 预编辑区（rune 区间）；[0,0) 表示无。recordText 画下划线。
	ComposingStart, ComposingEnd int32
	// ComposingClauses 是组合串内的显示分段（绝对 rune 区间，空=整段
	// 默认下划线）：未转换细线 / 已转换粗线 / 目标双线。
	ComposingClauses []TextClause
	// Selection 是选区（rune 区间）与选区色。recordText 在其后、文字前画高亮。
	SelStart, SelEnd int32
	SelectionColor   geom.Color
	// MaxWidth/MaxLines/Ellipsis 参与重新排版（Resize 或主题变化时用）。
	MaxWidth float32
	MaxLines int
	Ellipsis string
	// LayoutFont 是排版用的字体。
	LayoutFont text.Font
	// LayoutW 是当前 Layout 是按多宽排的（0 = 不换行），用于判断要不要重排。
	LayoutW float32
}

// PathSpec 是 KindPath 的绘制描述。
type PathSpec struct {
	Path  *render.Path
	Paint render.Paint
}

// ImageSpec 是 KindImage 的绘制描述。
type ImageSpec struct {
	Image *render.ImageRef
	Fit   Fit
	Paint render.Paint
}

// EffectSpec 是 KindEffect 的效果描述（M2 只落阴影与不透明度近似）。
type EffectSpec struct {
	// BlurSigma > 0 时做组模糊。
	BlurSigma float32
	// Shadow 非 nil 时在组下方投影。
	Shadow *ShadowSpec
	// GlowRadius > 0 时在组外发光。
	GlowRadius float32
	GlowColor  geom.Color
}

// CustomPaint 是逃生舱回调：只允许用 render.Canvas 录制，不能碰像素。
type CustomPaint func(c render.Canvas, size geom.Size)

// HitBehavior 是命中穿透行为。
type HitBehavior uint8

const (
	// HitDeferToChild 自身不命中，只作为路径的一环（纯布局容器默认）。
	HitDeferToChild HitBehavior = iota
	// HitOpaque 命中即终止穿透。
	HitOpaque
	// HitTranslucent 自身可命中，同时允许继续向下（悬浮按钮、角标）。
	HitTranslucent
)

// HitShape 是命中形状。
type HitShape uint8

const (
	// ShapeRect 矩形（默认）。
	ShapeRect HitShape = iota
	// ShapeRRect 圆角矩形。
	ShapeRRect
	// ShapeCircle 椭圆/圆。
	ShapeCircle
	// ShapePath 任意路径。
	ShapePath
)

// Cursor 是鼠标指针形状（与平台无关的枚举）。
type Cursor uint8

const (
	// CursorDefault 默认箭头。
	CursorDefault Cursor = iota
	// CursorPointer 手型（可点击）。
	CursorPointer
	// CursorText 文本插入符。
	CursorText
	// CursorCrosshair 十字。
	CursorCrosshair
	// CursorMove 移动。
	CursorMove
	// CursorResizeEW 水平调整。
	CursorResizeEW
	// CursorResizeNS 垂直调整。
	CursorResizeNS
	// CursorNotAllowed 禁止。
	CursorNotAllowed
	// CursorArrow 显式箭头：声明"交互但保持系统箭头"（原生滚动条、
	// 轮播拖拽区、点选无落点的命中区等）。与 CursorDefault 的区别是
	// 它**阻断向祖先继承**，并让交互自检知道这是有意声明而非漏项。
	CursorArrow
)

// HitSpec 是节点的命中描述。
//
// 形状命中与绘制用**同一份几何**（圆角半径、路径），避免"点方角也响应"。
type HitSpec struct {
	Behavior HitBehavior
	Shape    HitShape
	// Radius 用于 ShapeRRect。
	Radius float32
	// Path 用于 ShapePath。
	Path *render.Path
	// Absorb 吞掉事件且不让下层收到（模态遮罩）。
	Absorb bool
	Cursor Cursor
	// Tooltip 非空时，hover 800ms 后在 Tooltip 层带弹出。
	Tooltip string
	// Label 语义标签（自动化测试选择器用）。
	Label string
	// Disabled 表示控件处于禁用态：命中仍吞事件，但点击不应产生任何
	// 视觉/状态变化。自动化据此区分"点击无反应是正确行为"与缺陷。
	Disabled bool
}

// idSeq 是全局节点 id 分配器。节点 id 参与缓存键与命中缓存，"重排不换 id"很重要。
var idSeq atomic.Uint64

// Node 是渲染树节点（见包注释：具体 struct 而非 interface）。
type Node struct {
	id     uint64
	kind   Kind
	key    string
	parent *Node
	// replacedBy 记录子槽位/容器重建时本节点被替换成的新节点。事件闭包
	// 与浮层锚点可能仍持有旧节点引用（指针捕获跨重建完成手势），定位/锚点
	// 解析沿该链回到当前活节点，避免旧节点脱离树后按 (0,0) 定位。
	replacedBy *Node
	// children 的顺序就是绘制顺序（后面的画在上面）；命中按逆序。
	children []*Node

	// ── 布局 ─────────────────────────────────────────────────────────
	constraints Constraints
	size        geom.Size
	// offset 是相对**父节点内容原点**的左上角位置，由 arrange 写入。
	offset geom.Point

	margin  geom.Insets
	padding geom.Insets
	// align 是 Box/Stack 内子节点的默认对齐。
	align Alignment

	// 尺寸覆盖：NaN 表示"由约束与内容决定"。
	fixedW, fixedH float32
	minW, maxW     float32
	minH, maxH     float32
	// ratio > 0 时按宽高比收口（宽定高、或高定宽）。
	ratio float32

	// flex 是 Flex 主轴权重（0 = 不参与分配）。
	flex    float32
	flexFit FlexFit
	// fillWidth 表示宽度铺满父级内容宽（CSS width:100%）。父级内宽无界
	// 或不定时退化为自然宽度（百分比在不定宽包含块中按 auto 处理）。
	fillWidth bool
	// hairline 请求把节点的 1px 细线（宽或高恰为 1 DIP）在纯平移矩阵下
	// 对齐到设备像素行：否则分数布局坐标会把 1px 线 AA 拆成相邻两行各
	// 半，浅色线（colorSplit）与背景混、边缘发虚（WPF SnapsToDevicePixels/
	// 引擎 1px 边框同款语义）。
	hairline bool
	// deviceScale 是 DIP→设备像素缩放（仅根节点持有；容器每帧写入）。
	// 1px 细线/边框吸附在设备空间取整，任意 DPI 下都落在物理像素行。
	deviceScale float32
	// position 是 Stack 内的绝对定位偏移（positioned=true 时生效）。
	position   geom.Point
	positioned bool
	// keepSize 表示绝对定位子节点保持自身尺寸（不拉满父内容区）。
	keepSize bool
	// paintOverscan 是绘制外扩量：节点在自身 bounds 之外还会绘制多少像素
	// （如波纹光晕）。伤害/PaintBoundsInRoot 需按此扩边，否则外溢墨迹残留。
	paintOverscan float32
	// span 是 Grid 跨列数（0/1 = 一列）。
	span int

	// ── Slot 透传（透明挂载节点） ───────────────────────────────────
	// slotDeco 记录 Slot 上被父级显式设置的盒属性（含 NaN/0 清除）。
	slotDeco uint8
	// parentDeco 记录 Slot/节点上面向父级的布局属性是否被父级显式设置过
	// （内容根构建期设值在上提时清零；父级后置装饰置位并优先保留）。
	parentDeco uint8
	// activeSlotBox 仅在一次 Slot 布局调用期间挂在内容节点上：把 Slot
	// 的盒属性覆盖作为内容节点本次布局的等效盒属性。
	activeSlotBox *slotBoxOverrides
	// 布局缓存键附带最近一次生效的覆盖，避免覆盖变化误命中旧尺寸。
	lastSlotBox slotBoxOverrides
	hasSlotBox  bool

	// Flex 参数
	axis        Axis
	gap         float32
	runGap      float32
	mainAlign   MainAlign
	crossAlign  CrossAlign
	wrap        bool
	wrapReverse bool
	// CSS flex 模式：仅 widgets.Flex / 显式 SetFlexItemStyle 启用，旧场景
	// 的 SetFlex 权重路径保持不变。
	cssFlexBox   bool
	cssFlexItem  bool
	cssGrow      float32
	cssShrink    float32
	cssBasisMode FlexBasisMode
	cssBasis     float32

	// Grid 参数
	columns int

	// Scroll 参数
	contentSize  geom.Size
	scrollOffset float32
	// renderedScroll 是上一次成功呈现时的滚动偏移；容器据此算本帧平移量，
	// 纯平移帧可把已呈现像素整体搬移、只重画新暴露边条（滚动丝滑的关键）。
	renderedScroll float32
	hasRendered    bool
	// scrollBar 标记"本节点是滚动条"：纯滚动帧里滑块的移动不算"其它脏源"，
	// 容器会整条重画滚动条带而不是拒绝 blit。
	scrollBar bool
	// scrollFixed 标记滚动视口固定层（Affix 钉住内容）：纯滚动 blit 会
	// 搬移视口内全部像素，固定层内容必须豁免“其它脏源”判定并在 blit 后
	// 按内容矩形无条件重画（ScrollFixedRect）。
	scrollFixed bool

	// ── 绘制 ─────────────────────────────────────────────────────────
	transform geom.Matrix
	// originAlign 是变换支点（归一化对齐；零值表示 Center）。
	originAlign Alignment
	opacity     float32
	// backdropBlur >0 时对节点 bounds 背后的已绘制内容做高斯模糊
	// （CSS backdrop-filter: blur(sigma)，圆角取 box.Radius）。
	backdropBlur    float32
	backdropBlurKey uint64
	clip            *ClipSpec
	box             *BoxSpec
	text            *TextSpec
	path            *PathSpec
	image           *ImageSpec
	effect          *EffectSpec
	custom          CustomPaint

	// paint 是本节点（含子树）的录制结果；nil 表示还没录。
	paint *render.DisplayList
	// signature 是"视觉签名"，重录时递增，参与缓存键。
	signature uint64

	// ── 合成 ─────────────────────────────────────────────────────────
	// repaintBoundary 显式声明"这里是可以整体复用的重绘边界"。
	repaintBoundary bool
	// overflow 表示子内容允许逃逸父裁剪（Popup 用）。
	overflow bool

	// ── 命中 ─────────────────────────────────────────────────────────
	hit     HitSpec
	visible bool
	enabled bool

	// ── 脏标记（三档，必须独立） ──────────────────────────────────────
	//
	// 常见错误是把三者合并成一个 dirty：改个 hover 颜色会触发整棵树布局，
	// 60 FPS 立刻掉到 30。
	needsLayout    bool
	needsPaint     bool
	needsComposite bool
	// selfDirty 表示"**这个节点自己的**视觉变了"（不含被子节点传染）。
	//
	// 为什么必须与 needsPaint 分开：needsPaint 会向上冒泡（父节点要重录，
	// 因为录制流是一段），但如果脏区也按冒泡算，改一个 8px 方块就会得到
	// 整屏脏区——局部重绘等于没做。DirtyRect 只认 selfDirty。
	selfDirty bool
	// damageRects 记录节点**移动前**旧位置的根空间矩形。
	//
	// DirtyRect/ContentDirtyRects 按当前 bounds 算脏区，paint-only 移动
	// （SetOffsetPaint/SetStackPositionPaint/SetMarginPaint）若不记录旧
	// 位置，旧像素不会被重画——输入框插入符跨行移动留残影的根因。
	damageRects []geom.Rect
	// onInvalidate 只在根节点上生效：子树任何层级变脏都会调到它。
	onInvalidate func()
	// layoutBoundary 表示本节点是布局边界：约束不变时其子树不重排。
	layoutBoundary bool
	// scrollPaintContent：滚动节点的内容可在纯滚动帧中重绘（行虚拟化列表）。
	// 置位后 PureScrollDelta 允许其后代 selfDirty，由容器把它们的脏矩形
	// 与新暴露条带一起重画。
	scrollPaintContent bool
	// laidOut 表示布局已算过；lastConstraints 是上次的输入，用于命中缓存。
	laidOut         bool
	lastConstraints Constraints

	// ── 布局移动/尺寸变化跟踪（刚性平移 blit 用） ─────────────────────
	//
	// 根节点的 moveSeq 是当前布局帧序号（BeginMoveFrame 递增）；节点在
	// 本帧首次被放置到新位置时记 moveEpoch/moveFrom，尺寸首次变化时记
	// resizeEpoch/sizeFrom。TakeRigidMove 依此判定"顶层刚性平移子树"。
	moveSeq     uint64 // 仅根节点使用
	moveTouched bool   // 仅根节点使用：本帧是否有移动/尺寸变化
	moveEpoch   uint64
	moveFrom    geom.Point
	moved       bool
	multiMoved  bool
	resizeEpoch uint64
	sizeFrom    geom.Size
	resized     bool
}

// ── 构造 ────────────────────────────────────────────────────────────

func newNode(kind Kind) *Node {
	return &Node{
		id:         idSeq.Add(1),
		kind:       kind,
		visible:    true,
		enabled:    true,
		opacity:    1,
		transform:  geom.Identity,
		fixedW:     nan,
		fixedH:     nan,
		minW:       nan,
		maxW:       nan,
		minH:       nan,
		maxH:       nan,
		align:      TopLeft,
		mainAlign:  MainStart,
		crossAlign: CrossStart,
		axis:       Vertical,
		columns:    1,
		flexFit:    FlexTight,
	}
}

// Empty 创建不绘制、只占位的节点。
func Empty() *Node { return newNode(KindEmpty) }

// Box 创建背景/边框/圆角节点。children 按 align 叠放在 padding 内。
func Box(box BoxSpec, children ...*Node) *Node {
	n := newNode(KindBox)
	spec := box
	n.box = &spec
	n.Add(children...)
	return n
}

// Text 创建文本节点。layout 为 nil 时按空文本处理（尺寸 0）。
func Text(spec TextSpec) *Node {
	n := newNode(KindText)
	s := spec
	n.text = &s
	if s.Layout != nil {
		n.size = s.Layout.Size
	}
	return n
}

// Path 创建路径节点。
func PathNode(spec PathSpec) *Node {
	n := newNode(KindPath)
	s := spec
	n.path = &s
	return n
}

// Image 创建位图节点。
func ImageNode(spec ImageSpec) *Node {
	n := newNode(KindImage)
	s := spec
	n.image = &s
	return n
}

// Stack 创建层叠节点。
func Stack(children ...*Node) *Node {
	n := newNode(KindStack)
	n.Add(children...)
	return n
}

// Flex 创建主轴排列节点（Row/Column）。
func Flex(axis Axis, gap float32, children ...*Node) *Node {
	n := newNode(KindFlex)
	n.axis = axis
	n.gap = gap
	n.Add(children...)
	return n
}

// Wrap 创建换行排列节点。
func Wrap(axis Axis, gap, runGap float32, children ...*Node) *Node {
	n := Flex(axis, gap, children...)
	n.wrap = true
	n.runGap = runGap
	return n
}

// Grid 创建行列节点。
func Grid(columns int, gap float32, children ...*Node) *Node {
	n := newNode(KindGrid)
	if columns < 1 {
		columns = 1
	}
	n.columns = columns
	n.gap = gap
	n.Add(children...)
	return n
}

// Scroll 创建滚动视口（单子节点）。
//
// 绘制时裁剪到自身边界：平移出去的内容不进指令流。此前只平移不裁剪，
// 溢出内容会盖住视口外的其它 UI（scroll 示例真窗可复现）。空 spec 的
// 语义是"按节点尺寸裁"（recordClip 与 composite 对空 Rect 的既定解释），
// 两条绘制路径（扁平 Record / composite 层树）都吃这条。
func Scroll(axis Axis, child *Node) *Node {
	n := newNode(KindScroll)
	n.axis = axis
	n.clip = &ClipSpec{}
	if child != nil {
		n.Add(child)
	}
	return n
}

// Clip 创建裁剪节点（单子节点）。
func Clip(spec ClipSpec, child *Node) *Node {
	n := newNode(KindClip)
	s := spec
	n.clip = &s
	if child != nil {
		n.Add(child)
	}
	return n
}

// Transform 创建仿射变换节点（单子节点，不影响布局尺寸）。
func Transform(m geom.Matrix, child *Node) *Node {
	n := newNode(KindTransform)
	n.transform = m
	if child != nil {
		n.Add(child)
	}
	return n
}

// Opacity 创建组透明度节点（单子节点）。
func Opacity(alpha float32, child *Node) *Node {
	n := newNode(KindOpacity)
	n.opacity = clampf(alpha, 0, 1)
	if child != nil {
		n.Add(child)
	}
	return n
}

// Effect 创建组效果节点（单子节点）。
func Effect(spec EffectSpec, child *Node) *Node {
	n := newNode(KindEffect)
	s := spec
	n.effect = &s
	if child != nil {
		n.Add(child)
	}
	return n
}

// SurfaceNode 创建子画布边界节点（单子节点）。
func SurfaceNode(child *Node) *Node {
	n := newNode(KindSurface)
	if child != nil {
		n.Add(child)
	}
	return n
}

// CustomPaintNode 创建逃生舱节点。
func CustomPaintNode(fn CustomPaint) *Node {
	n := newNode(KindCustomPaint)
	n.custom = fn
	return n
}

// ── 树结构 ──────────────────────────────────────────────────────────

// ID 返回节点 id（稳定，重排不变）。
func (n *Node) ID() uint64 { return n.id }

// Kind 返回节点类型。
func (n *Node) Kind() Kind { return n.kind }

// Key 返回 diff 用的 Key。
//
// 语义：**跨重建稳定的组件身份**。重建每次产出全新节点（id 全换），
// 有状态控件把自己的实例身份（如 "ctl-12"）钉在节点上，输入层的
// hover 差分就能认出"换节点不换控件"，不把重建误判成悬停迁移。
// 留空的节点退回指针同一性。
func (n *Node) Key() string { return n.key }

// SetKey 设置 Key 并返回自身（链式）。
func (n *Node) SetKey(k string) *Node { n.key = k; return n }

// Parent 返回父节点。
func (n *Node) Parent() *Node { return n.parent }

// ReplacedBy 返回本节点被替换后的新节点（未被替换为 nil）。
func (n *Node) ReplacedBy() *Node { return n.replacedBy }

// LiveNode 沿重建替换链返回当前仍挂在父级上的节点；未被替换或仍挂树
// 时返回自身。用于事件闭包/浮层锚点在跨重建后取实时几何。锚点可能位于
// 被整体替换的子树内部（如浮层面板刷新时的嵌套控件）：沿旧子树根找到
// 替换后的新根，再按稳定 Key（优先）或结构路径映射到新子树对应节点。
func (n *Node) LiveNode() *Node {
	cur := n
	for i := 0; cur != nil && i < 64; i++ {
		root := cur
		for root.parent != nil {
			root = root.parent
		}
		if root.replacedBy == nil {
			return cur
		}
		if cur == root {
			cur = root.replacedBy
			continue
		}
		next := mapReplacedNode(root, root.replacedBy, cur)
		if next == nil {
			return cur
		}
		cur = next
	}
	return cur
}

// mapReplacedNode 在 newRoot 子树中寻找 oldRoot 子树内 oldNode 的对应节点。
func mapReplacedNode(oldRoot, newRoot, oldNode *Node) *Node {
	if oldNode == nil || newRoot == nil {
		return nil
	}
	if key := oldNode.Key(); key != "" {
		var found *Node
		newRoot.Walk(func(x *Node) bool {
			if found != nil {
				return false
			}
			if x.Key() == key {
				found = x
				return false
			}
			return true
		})
		if found != nil {
			return found
		}
	}
	var path []int
	for x := oldNode; x != nil && x != oldRoot; x = x.parent {
		p := x.parent
		if p == nil {
			return nil
		}
		idx := -1
		for i, ch := range p.children {
			if ch == x {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil
		}
		path = append(path, idx)
	}
	cur := newRoot
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] < 0 || path[i] >= len(cur.children) {
			return nil
		}
		cur = cur.children[path[i]]
	}
	return cur
}

// Children 返回子节点切片（只读视图，不要修改）。
func (n *Node) Children() []*Node { return n.children }

// Add 追加子节点（nil 会被忽略，用于"条件渲染不生成节点"的场景）。
//
// 追加会标 needsLayout + needsPaint：结构变了，尺寸与绘制都可能变。
func (n *Node) Add(children ...*Node) *Node {
	added := false
	for _, c := range children {
		if c == nil {
			continue
		}
		if c.parent != nil {
			c.parent.Remove(c)
		}
		c.parent = n
		c.replacedBy = nil
		n.children = append(n.children, c)
		added = true
	}
	if added {
		// 新节点的绘制范围在布局后由局部布局快照记入；已有节点被重挂时
		// 旧位置伤害已由旧父 Remove 记账。
		n.MarkNeedsLayout()
	}
	return n
}

// Remove 移除直接子节点，并先记录被移除子树旧位置的绘制伤害。
func (n *Node) Remove(c *Node) bool {
	for i, x := range n.children {
		if x == c {
			if old := c.subtreeDamageBoundsWithRecordedInRoot(); !old.IsEmpty() {
				n.RecordDamage(old)
			}
			n.children = append(n.children[:i], n.children[i+1:]...)
			c.parent = nil
			n.MarkNeedsLayout()
			return true
		}
	}
	return false
}

// RemoveAll 清空子节点（旧子树绘制范围整体记入宿主伤害）。
func (n *Node) RemoveAll() *Node {
	var old geom.Rect
	for _, c := range n.children {
		old = old.Union(c.subtreeDamageBoundsWithRecordedInRoot())
		c.parent = nil
	}
	n.children = n.children[:0]
	if !old.IsEmpty() {
		n.RecordDamage(old)
	}
	n.MarkNeedsLayout()
	return n
}

// ReplaceChild 原子替换单子内容（透明 Slot 重建用）：先接入新子节点再标
// 布局脏，避免先摘除造成的空窗把布局脏错误冒泡到祖先；旧/新子树按
// 实际绘制包围盒记入伤害。
//
// 新旧子树透传的固定尺寸不同时，布局脏必须越过本节点的"固定尺寸边界"
// 继续上冒：父级布局依赖本节点尺寸，多选 Cascader tag 换行 32→60 后
// 父级行仍按旧 32 约束把内容裁回 32（清除钮被裁到触发框外点不到）。
func (n *Node) ReplaceChild(old, new *Node) *Node {
	if old == new {
		return n
	}
	ow, oh := fixedSizeThroughSlots(old)
	nw, nh := fixedSizeThroughSlots(new)
	if old != nil && old.parent == n {
		if r := old.subtreeDamageBoundsWithRecordedInRoot(); !r.IsEmpty() {
			n.RecordDamage(r)
		}
		old.parent = nil
		old.replacedBy = new
	}
	if new != nil && new.parent != nil && new.parent != n {
		new.parent.Remove(new)
	}
	n.children = n.children[:0]
	if new != nil {
		new.parent = n
		new.replacedBy = nil
		n.children = append(n.children, new)
	}
	if !sameFixedExtent(ow, nw) || !sameFixedExtent(oh, nh) {
		n.markNeedsLayoutUpward()
	} else {
		n.MarkNeedsLayout()
	}
	return n
}

// ReplaceChildren 替换子节点表（结构伤害原语）：旧子树绘制范围记入宿主
// 伤害，重挂子树的旧父记账；新节点的落位/布局由调用方显式结算（绝对
// 定位层、虚拟化列表等自行管理子节点尺寸与位置的容器）。
func (n *Node) ReplaceChildren(children ...*Node) *Node {
	keep := make(map[*Node]bool, len(children))
	for _, c := range children {
		if c != nil && c != n {
			keep[c] = true
		}
	}
	var old geom.Rect
	for _, c := range n.children {
		if !keep[c] {
			old = old.Union(c.subtreeDamageBoundsWithRecordedInRoot())
		}
		c.parent = nil
	}
	n.children = n.children[:0]
	for _, c := range children {
		if c == nil || c == n {
			continue
		}
		if c.parent != nil && c.parent != n {
			if o := c.subtreeDamageBoundsWithRecordedInRoot(); !o.IsEmpty() {
				c.parent.RecordDamage(o)
			}
			c.parent.removeChild(c)
		}
		if c.parent == n {
			continue
		}
		c.parent = n
		c.replacedBy = nil
		n.children = append(n.children, c)
	}
	if !old.IsEmpty() {
		n.RecordDamage(old)
	}
	return n
}

func (n *Node) removeChild(c *Node) {
	for i, x := range n.children {
		if x == c {
			copy(n.children[i:], n.children[i+1:])
			n.children[len(n.children)-1] = nil
			n.children = n.children[:len(n.children)-1]
			c.parent = nil
			return
		}
	}
}

// IndexInParent 返回在父 children 中的位置（无父返回 -1）。
func (n *Node) IndexInParent() int {
	if n.parent == nil {
		return -1
	}
	for i, c := range n.parent.children {
		if c == n {
			return i
		}
	}
	return -1
}

// Depth 返回从根算起的深度（根为 0）。
func (n *Node) Depth() int {
	d := 0
	for p := n.parent; p != nil; p = p.parent {
		d++
	}
	return d
}

// Count 返回子树节点数（含自身）。
func (n *Node) Count() int {
	c := 1
	for _, ch := range n.children {
		c += ch.Count()
	}
	return c
}

// ── 布局结果 ────────────────────────────────────────────────────────

// Size 返回布局得到的尺寸。
func (n *Node) Size() geom.Size { return n.size }

// IntrinsicSize 返回构建期即可确定的尺寸：优先已落定 size，否则取显式
// SetSize2/SetWidth/SetHeight 的固定尺寸（布局前 size 仍为 0）。
func (n *Node) IntrinsicSize() geom.Size {
	if n == nil {
		return geom.Size{}
	}
	w, h := n.size.W, n.size.H
	if w <= 0 && isSet(n.fixedW) {
		w = n.fixedW
	}
	if h <= 0 && isSet(n.fixedH) {
		h = n.fixedH
	}
	return geom.Sz(w, h)
}

// LaidOut 报告本节点是否已完成过一次布局（尺寸/offset 已算定）。
func (n *Node) LaidOut() bool { return n.laidOut }

// SetSize 直接设置尺寸（仅"直接式"改属性时用，会标 needsPaint）。
func (n *Node) SetSize(s geom.Size) *Node {
	if n.size == s {
		return n
	}
	n.recordPaintDamage()
	n.size = s
	n.MarkNeedsPaint()
	return n
}

// Offset 返回相对父内容原点的位置。
func (n *Node) Offset() geom.Point { return n.offset }

// Bounds 返回节点在**父内容坐标**下的矩形。
func (n *Node) Bounds() geom.Rect { return geom.RectXYWH(n.offset.X, n.offset.Y, n.size.W, n.size.H) }

// LocalMatrix 返回节点自身坐标系 → 父坐标系的矩阵。
func (n *Node) LocalMatrix() geom.Matrix {
	return geom.Translate(n.offset.X, n.offset.Y).Concat(n.transform)
}

// ContentOrigin 返回内容区（扣掉 padding）在节点坐标系下的原点。
func (n *Node) ContentOrigin() geom.Point {
	return geom.Pt(n.padding.Left, n.padding.Top)
}

// ContentSize 返回内容区尺寸。
func (n *Node) ContentSize() geom.Size {
	return geom.Sz(
		maxf(0, n.size.W-n.padding.Horizontal()),
		maxf(0, n.size.H-n.padding.Vertical()),
	)
}

// ── 脏标记 ──────────────────────────────────────────────────────────

// MarkNeedsLayout 标记布局脏，并向上冒泡到布局边界（含）。
//
// 之所以要冒泡：子节点变大后父节点的尺寸可能与内容不符（shrink-wrap），
// 但冒泡必须停在布局边界，否则"改一个叶子就重排整棵树"。
//
// 有效布局边界：显式 SetLayoutBoundary、上次布局收到双轴紧约束、或自身
// 固定宽高（尺寸不随内容变，父级布局不依赖它）。
func (n *Node) MarkNeedsLayout() {
	n.markLayout(true)
}

// markNeedsLayoutUpward 用于改变节点自身外部布局属性（宽高/边距/flex/
// 定位等）的 setter：父级摆放依赖这些值，即使本节点是有效边界也不得拦截。
//
// 透明 Slot 祖先同样不拦截：Slot 的尺寸就是内容的固定尺寸，内容外部属性
// 变化等价于 Slot 自身外部属性变化（嵌套 Slot 包装下也必须冒泡到真正的
// 非 Slot 父级，否则父级行仍按旧尺寸约束裁回内容）。
func (n *Node) markNeedsLayoutUpward() {
	n.signature++
	if !n.needsLayout {
		n.needsLayout = true
		n.needsPaint = true
		n.needsComposite = true
	}
	if n.parent == nil {
		return
	}
	if n.parent.kind == KindSlot {
		n.parent.markNeedsLayoutUpward()
		return
	}
	n.parent.markLayout(true)
}

func (n *Node) isRelayoutBoundary() bool {
	if n.layoutBoundary {
		return true
	}
	// 只有显式固定双轴尺寸（或显式边界）才是布局边界：紧约束可能来自父级
	// 单遍布局的"按内容测量后回填"（CSS flex 的 auto basis、Slot 透传等），
	// 此时父级尺寸仍依赖本节点内容，内容变高必须继续向上冒泡重排，否则
	// 父容器保持旧高、子内容溢出（动态 Form.List 行增加后示例卡不增高）。
	fw, fh := fixedSizeThroughSlots(n)
	return isSet(fw) && isSet(fh)
}

func (n *Node) markLayout(stopHere bool) {
	n.signature++
	if !n.needsLayout {
		n.needsLayout = true
		n.needsPaint = true
		n.needsComposite = true
	}
	if stopHere && n.isRelayoutBoundary() {
		return
	}
	if n.parent != nil {
		n.parent.markLayout(true)
	}
}

// MarkNeedsPaint 只标绘制脏（颜色、文本内容变化）。
//
// signature **无条件**递增：它是"视觉版本号"，参与合成层的缓存键
// （见 compositor 的 CacheKey）。脏标记的幂等去重只作用于标记与传播，
// 不能作用于版本号——否则"同一帧里改两次属性"会让缓存认为内容没变，
// 于是贴出上一帧的图。这一条在 --layers 的 cache-invalidates 上挂着。
func (n *Node) MarkNeedsPaint() {
	n.signature++
	// selfDirty 必须在去重之前置位：同一帧里改两次属性时 needsPaint 已经是
	// true，但"这个节点的像素变了"这个事实不能因此丢掉（脏区要用它）。
	n.selfDirty = true
	if n.needsPaint {
		return
	}
	n.needsPaint = true
	n.invalidate()
}

// MarkNeedsComposite 标记合成脏（transform/clip/层级变化）。
// signature 无条件递增，理由同 MarkNeedsPaint（变换/裁剪会改变层内坐标
// 系与裁剪结果，缓存的离屏位图不可复用）。
func (n *Node) MarkNeedsComposite() {
	n.signature++
	n.selfDirty = true
	if n.needsComposite {
		return
	}
	n.needsComposite = true
	n.invalidate()
}

// MarkNeedsCompositeProps 标记"仅合成属性脏"（透明度等）。
//
// 不递增签名：组透明度由合成阶段乘到离屏结果，录制内容不变，层位图
// 可跨透明度变化复用。仍要置合成脏并上卷伤害——合成树需要重建以更新
// 层的透明度值。
func (n *Node) MarkNeedsCompositeProps() {
	n.selfDirty = true
	if n.needsComposite {
		return
	}
	n.needsComposite = true
	n.invalidate()
}

// invalidate 把自身 bounds 上卷（渲染树没有 Surface 的 damage 机制时，
// 由 Container 在帧末统一收集——这里只标脏，不做几何）。
//
// 同时通知**根节点**上的变脏回调：树本身不知道帧循环在哪，而"有东西变了"
// 是帧泵唯一愿意被叫醒的理由。没有这层通知，改完节点必须由调用方手工
// RequestFrame——漏一处就是"界面不动，鼠标划过才刷新"。
func (n *Node) invalidate() {
	if n.parent != nil {
		n.parent.needsPaint = true
	}
	root := n
	for root.parent != nil {
		root = root.parent
	}
	if root.onInvalidate != nil {
		root.onInvalidate()
	}
}

// SetInvalidateHook 在根节点上安装"子树变脏"回调（Container 用它申请帧）。
//
// 只有挂在根上的回调会生效：节点的 invalidate 会向上找到根再调，
// 因此子树里的任何层级都能触发，不需要逐节点安装。
func (n *Node) SetInvalidateHook(fn func()) {
	n.onInvalidate = fn
}

// NeedsLayout 报告布局是否脏。
func (n *Node) NeedsLayout() bool { return n.needsLayout }

// NeedsPaint 报告绘制是否脏。
func (n *Node) NeedsPaint() bool { return n.needsPaint }

// NeedsComposite 报告合成是否脏。
func (n *Node) NeedsComposite() bool { return n.needsComposite }

// ClearDirty 清三档脏标记（帧末由 Container 调用）。
func (n *Node) ClearDirty() {
	n.needsLayout = false
	n.needsPaint = false
	n.needsComposite = false
	n.selfDirty = false
	n.damageRects = n.damageRects[:0]
}

// ClearDirtyTree 递归清脏标记。
func (n *Node) ClearDirtyTree() {
	n.ClearDirty()
	for _, c := range n.children {
		c.ClearDirtyTree()
	}
}

// Dirty 是树级脏标记汇总。
type Dirty struct {
	Layout    bool
	Paint     bool
	Composite bool
}

// Any 表示是否有任何一档脏。
func (d Dirty) Any() bool { return d.Layout || d.Paint || d.Composite }

// String 返回可读名（诊断输出用）。
func (d Dirty) String() string {
	if !d.Any() {
		return "clean"
	}
	s := ""
	if d.Layout {
		s += "L"
	}
	if d.Paint {
		s += "P"
	}
	if d.Composite {
		s += "C"
	}
	return s
}

// AnyDirty 汇总整棵子树的脏标记。
//
// 三档分开返回而不是合成一个 bool：布局脏要重排 + 重录，绘制脏只要重录，
// 合成脏连重录都省了（只重建层树）。合成一个 bool 会让"只改了个透明度"
// 也走全量重排——那正是"改颜色导致整页闪烁"的来源。
//
// 复杂度 O(n)。1000 节点每帧走一遍约几微秒，相对录制/光栅可忽略；
// 换成"节点里存一个向上传递的计数"会引入"忘了减一就永远脏"的调试噩梦。
func (n *Node) AnyDirty() Dirty {
	d := Dirty{Layout: n.needsLayout, Paint: n.needsPaint, Composite: n.needsComposite}
	for _, c := range n.children {
		cd := c.AnyDirty()
		d.Layout = d.Layout || cd.Layout
		d.Paint = d.Paint || cd.Paint
		d.Composite = d.Composite || cd.Composite
	}
	return d
}

// SetPaintOverscan 声明节点在 bounds 外的绘制外扩量（伤害按此扩边）。
// 典型场景：antd Wave 的 6px 光晕、需要画到父级内容区之外的装饰。
// SetPaintOverscan 声明节点在 bounds 外的绘制外扩量（伤害按此扩边）。
// 典型场景：antd Wave 的 6px 光晕、需要画到父级内容区之外的装饰。
func (n *Node) SetPaintOverscan(pad float32) *Node {
	if n.paintOverscan == pad {
		return n
	}
	n.recordPaintDamage()
	n.paintOverscan = pad
	n.MarkNeedsPaint()
	return n
}

// PaintBoundsInRoot 返回节点的**绘制**包围盒：在 bounds 基础上外扩阴影
// （Dx/Dy/Spread/Blur）与 paintOverscan。阴影/光晕画在节点边界之外，
// 脏区若只按 bounds 算会漏掉外扩像素——局部重绘/blit 帧里表现为
// "焦点光晕只在全量帧出现"、边缘残留旧像素。
func (n *Node) PaintBoundsInRoot() geom.Rect {
	return n.expandPaintBounds(n.BoundsInRoot())
}

// expandPaintBounds 在节点根空间包围盒基础上外扩阴影/滤镜/overscan。
func (n *Node) expandPaintBounds(r geom.Rect) geom.Rect {
	expand := func(sh *ShadowSpec) {
		if sh == nil {
			return
		}
		pad := sh.Spread
		if sh.Blur > 0 {
			// 与 composite 的模糊外扩一致：3σ 覆盖 99.7%。
			pad += float32(math.Ceil(float64(sh.Blur) * 3))
		}
		dx, dy := sh.Dx, sh.Dy
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if pad > 0 || dx != 0 || dy != 0 {
			r = geom.Rect{
				Min: geom.Pt(r.Min.X-pad-dx, r.Min.Y-pad-dy),
				Max: geom.Pt(r.Max.X+pad+dx, r.Max.Y+pad+dy),
			}
		}
	}
	if n.box != nil {
		expand(n.box.Shadow)
	}
	if n.effect != nil {
		expand(n.effect.Shadow)
		if n.effect.BlurSigma > 0 {
			r = r.Expand(float32(math.Ceil(float64(n.effect.BlurSigma) * 3)))
		}
		if n.effect.GlowRadius > 0 {
			r = r.Expand(float32(math.Ceil(float64(n.effect.GlowRadius) * 3)))
		}
	}
	if n.paintOverscan > 0 {
		r = r.Expand(n.paintOverscan)
	}
	return r
}

func (n *Node) boundsInRootNow() geom.Rect {
	if n == nil || !n.visible || !n.laidOut || n.size.W <= 0 || n.size.H <= 0 {
		return geom.ZeroRect
	}
	return n.PaintBoundsInRoot()
}

// SubtreePaintBoundsInRoot 返回本节点及可见子树在根空间的绘制外包盒。
//
// 定位/移动一个容器会带着全部后代一起移（含被绝对定位到父盒之外
// 的箭头/浮层附件），伤害必须覆盖整棵子树的绘制范围。
func (n *Node) SubtreePaintBoundsInRoot() geom.Rect {
	if n == nil {
		return geom.ZeroRect
	}
	var out geom.Rect
	n.Walk(func(x *Node) bool {
		if !x.visible {
			return false
		}
		if x.laidOut && x.size.W > 0 && x.size.H > 0 {
			r := x.PaintBoundsInRoot()
			if r.IsEmpty() {
				return true
			}
			if out.IsEmpty() {
				out = r
			} else {
				out = out.Union(r)
			}
		}
		return true
	})
	return out
}

func (n *Node) recordSubtreeDamage() {
	if r := n.SubtreePaintBoundsInRoot(); !r.IsEmpty() {
		n.appendDamage(r.RoundOut())
	}
}

// DirtyRect 返回脏节点在根空间的包围盒并集（无脏时为零矩形）。
//
// 只统计 **selfDirty**（自己变了）的节点：needsPaint 会向上冒泡到祖先，
// 若按它算脏区，改一个 8px 方块会得到整屏脏区——局部重绘等于没做。
// 祖先的 needsPaint 只说明"要重录"，不代表它的像素变了。
//
// 前置条件：树已完成布局——BoundsInRoot 读的是当前 offset/size。
// 多矩形集合版本见 damage.go 的 DirtyRects。
func (n *Node) Signature() uint64 { return n.signature }

// DisplayList 返回最近一次录制结果（可能为 nil）。
func (n *Node) DisplayList() *render.DisplayList { return n.paint }

// SetDisplayList 写入录制结果（合成阶段用）。
func (n *Node) SetDisplayList(dl *render.DisplayList) { n.paint = dl }

// ── 属性读写（链式，便于声明式构造） ────────────────────────────────

// SetVisible 设置可见性（不可见节点不参与绘制与命中，但仍占布局空间）。
func (n *Node) SetVisible(v bool) *Node {
	if n.visible != v {
		if !v {
			// 隐藏前记录整棵可见子树旧范围（子节点越界/阴影不遗漏）。
			n.recordSubtreeDamage()
		}
		n.visible = v
		n.MarkNeedsPaint()
		if v {
			n.recordSubtreeDamage()
		}
	}
	return n
}

// Visible 报告是否可见。
func (n *Node) Visible() bool { return n.visible }

// SetEnabled 设置可用性（不可用不参与命中，视觉上通常叠加禁用色）。
func (n *Node) SetEnabled(v bool) *Node {
	if n.enabled != v {
		n.enabled = v
		n.MarkNeedsPaint()
	}
	return n
}

// Enabled 报告是否可用。
func (n *Node) Enabled() bool { return n.enabled }

// SetOpacity 设置节点透明度（<1 时合成阶段会产生 OpacityLayer）。
//
// 不递增视觉签名：组透明度在合成阶段乘到离屏结果上，**录制内容与像素
// 命令完全不变**。若递增签名，合成层的缓存键会逐帧变化——折叠动效这类
// 每帧改透明度的场景会让内容层位图永远不命中，文字每帧重新栅格化
// （卡顿 + 半透明帧文字发虚/发粗的根因）。
func (n *Node) SetOpacity(a float32) *Node {
	a = clampf(a, 0, 1)
	if n.opacity != a {
		n.recordPaintDamage()
		n.opacity = a
		n.MarkNeedsCompositeProps()
		n.recordPaintDamage()
	}
	return n
}

// Opacity 返回透明度。
func (n *Node) Opacity() float32 { return n.opacity }

// SetBackdropBlur 设置背景模糊 sigma（CSS backdrop-filter: blur）。
// 影响录制指令流（在节点自身填充前插入 OpBackdropBlur），因此递增签名。
func (n *Node) SetBackdropBlur(sigma float32) *Node {
	if sigma < 0 {
		sigma = 0
	}
	if n.backdropBlur == sigma {
		return n
	}
	n.recordSubtreeDamage()
	n.backdropBlur = sigma
	n.MarkNeedsPaint()
	n.recordSubtreeDamage()
	return n
}

// BackdropBlur 返回背景模糊 sigma（0=无）。
func (n *Node) BackdropBlur() float32 { return n.backdropBlur }

// SetBackdropBlurCached 设置背景模糊及稳定缓存键（非 0 时后端可复用模糊
// 结果；调用方须在背景内容或尺寸变化时更换键，0 表示实时卷积）。
func (n *Node) SetBackdropBlurCached(sigma float32, key uint64) *Node {
	if sigma < 0 {
		sigma = 0
	}
	if n.backdropBlur == sigma && n.backdropBlurKey == key {
		return n
	}
	n.recordSubtreeDamage()
	n.backdropBlur = sigma
	n.backdropBlurKey = key
	n.MarkNeedsPaint()
	n.recordSubtreeDamage()
	return n
}

// BackdropBlurKey 返回缓存键（0=无缓存）。
func (n *Node) BackdropBlurKey() uint64 { return n.backdropBlurKey }

// SetTransform 设置仿射变换（非轴对齐时合成阶段产生 TransformLayer）。
func (n *Node) SetTransform(m geom.Matrix) *Node {
	if n.transform == m {
		return n
	}
	n.recordSubtreeDamage()
	n.transform = m
	n.MarkNeedsComposite()
	n.recordSubtreeDamage()
	return n
}

// SetClip 设置裁剪。
func (n *Node) SetClip(spec *ClipSpec) *Node {
	n.recordSubtreeDamage()
	n.clip = spec
	n.MarkNeedsComposite()
	n.recordSubtreeDamage()
	return n
}

// Transform 返回仿射变换。
func (n *Node) Transform() geom.Matrix { return n.transform }

// TransformOrigin 返回变换支点（节点局部坐标，默认节点中心）。
//
// 合成层构建要用它复现边帧；不在那里硬编码"sized/2"是因为
// SetTransformOrigin 可以改，两处各算一遍迟早会分叉。
func (n *Node) TransformOrigin() geom.Point {
	a := n.transformOriginAlign()
	return a.AlignChild(n.size.W, n.size.H, 0, 0)
}

// Clip 返回裁剪描述；nil 表示不裁剪。
func (n *Node) Clip() *ClipSpec { return n.clip }

// Effect 返回组效果描述；nil 表示无效果。
func (n *Node) Effect() *EffectSpec { return n.effect }

// RepaintBoundary 表示该节点要求独立重绘与独立缓存。
func (n *Node) RepaintBoundary() bool { return n.repaintBoundary }

// Overflow 表示允许子树超出自身边界绘制（不自动裁剪）。
func (n *Node) Overflow() bool { return n.overflow }

// SetAlign 设置子节点对齐（Box/Stack 生效）。
func (n *Node) SetAlign(a Alignment) *Node {
	n.align = a
	n.MarkNeedsLayout()
	return n
}

// SetPadding 设置内边距。
func (n *Node) SetPadding(ins geom.Insets) *Node {
	n.padding = ins
	n.MarkNeedsLayout()
	return n
}

// SetMargin 设置外边距。
func (n *Node) SetMargin(ins geom.Insets) *Node {
	n.margin = ins
	n.parentDeco |= pdecoMargin
	n.markNeedsLayoutUpward()
	return n
}

// recordMoveDamage 在移动节点前抓拍旧位置的根空间矩形。
//
// 只服务于 paint-only 移动路径：这些路径不跑布局、不改树结构，帧末脏区
// 是按节点**当前** bounds 收集的，旧位置若不显式记账就是永久残影。
func (n *Node) recordMoveDamage() {
	if !n.visible || !n.laidOut || n.size.W <= 0 || n.size.H <= 0 {
		return
	}
	r := n.SubtreePaintBoundsInRoot().RoundOut()
	if r.IsEmpty() {
		return
	}
	n.appendDamage(r)
}

// RecordDamage 记录一块根空间矩形需要重画（不触发布局/自身视觉脏）。
//
// 供浮层/覆盖层等外部管理子树在增删替换后补记旧/新像素区域：被移除的
// 节点已不在遍历树里，其旧区域必须由仍挂在树上的宿主节点代为记账。
func (n *Node) RecordDamage(r geom.Rect) {
	if n == nil || r.IsEmpty() {
		return
	}
	n.appendDamage(r.RoundOut())
}

func (n *Node) appendDamage(r geom.Rect) {
	appendDamageRect(&n.damageRects, r)
}

// SetMarginPaint 设置外边距并只标绘制脏。
//
// 只用于父级尺寸固定、外距变化不影响兄弟布局的场景（输入框横向滚动）。
// 调用方必须同时 SetOffsetPaint 把节点当前偏移改到位：没有布局趟，
// margin 自己要等下一次布局才会转成 offset。
func (n *Node) SetMarginPaint(ins geom.Insets) *Node {
	n.recordMoveDamage()
	n.margin = ins
	n.parentDeco |= pdecoMargin
	n.MarkNeedsPaint()
	n.recordSubtreeDamage()
	return n
}

// SetOffsetPaint 直接改节点偏移并只标绘制脏。
//
// 布局器下一次运行仍会按 margin/position 重新定位；本方法只负责让
// 当前帧的像素与命中测试立刻用上新位置（文本内滚动、光标移动）。
func (n *Node) SetOffsetPaint(p geom.Point) *Node {
	n.recordMoveDamage()
	n.offset = p
	n.MarkNeedsPaint()
	n.recordSubtreeDamage()
	return n
}

// SetStackPositionPaint 更新绝对定位坐标并只标绘制脏。
//
// 与 SetStackPosition 的差别只是不冒泡布局脏。适用条件：父级尺寸固定，
// 本节点尺寸不参与父布局（光标条、被固定框包住的文本）。
func (n *Node) SetStackPositionPaint(p geom.Point) *Node {
	n.recordMoveDamage()
	return n.setStackPositionPaint(p)
}

// SetStackPositionPaintFresh 同 SetStackPositionPaint，但不记旧位置伤害。
//
// 用于首次定位或由宿主整体记账旧/新矩形的浮层子树：新内容布局前临时
// 落在 (0,0) 的矩形从未呈现，记账会制造一块无意义的原点脏区。
func (n *Node) SetStackPositionPaintFresh(p geom.Point) *Node {
	return n.setStackPositionPaint(p)
}

func (n *Node) setStackPositionPaint(p geom.Point) *Node {
	n.position = p
	n.positioned = true
	n.parentDeco |= pdecoPosition
	if n.parent != nil {
		o := n.parent.ContentOrigin()
		n.offset = geom.Pt(o.X+p.X+n.margin.Left, o.Y+p.Y+n.margin.Top)
	}
	n.MarkNeedsPaint()
	n.recordSubtreeDamage()
	return n
}

// SetWidth 固定宽度（NaN 恢复自动）。
func (n *Node) SetWidth(w float32) *Node {
	n.fixedW = w
	n.slotDeco |= slotDecoFixedW
	n.markNeedsLayoutUpward()
	return n
}

// SetFixedSizePaint 更新固定尺寸并立即落到当前 size，只标绘制脏。
//
// 用于"尺寸变化不影响兄弟布局"的绝对定位叶子：滚动条滑块长度随量程
// 变化时若走布局，脏标记会冒泡到滚动祖先，阻断纯滚动 blit 并整窗重绘
// （长行逐键 19ms 实证）。
func (n *Node) SetFixedSizePaint(w, h float32) *Node {
	if n.fixedW == w && n.fixedH == h {
		return n
	}
	n.recordMoveDamage()
	n.setFixedSizeSilent(w, h)
	n.MarkNeedsPaint()
	n.recordSubtreeDamage()
	return n
}

// SetFixedSizeSilent 更新固定尺寸与当前 size，但不标自身绘制脏。
//
// 用于不绘制自身、仅承载绝对定位子节点的布局容器（浮层根）：尺寸只
// 影响诊断/裁剪框，子节点由宿主显式定位并整体记账伤害。
func (n *Node) SetFixedSizeSilent(w, h float32) *Node {
	if n.fixedW == w && n.fixedH == h && n.size == geom.Sz(w, h) {
		return n
	}
	return n.setFixedSizeSilent(w, h)
}

func (n *Node) setFixedSizeSilent(w, h float32) *Node {
	n.fixedW, n.fixedH = w, h
	n.size = geom.Sz(w, h)
	return n
}

// SetHeight 固定高度（NaN 恢复自动）。
func (n *Node) SetHeight(h float32) *Node {
	n.fixedH = h
	n.slotDeco |= slotDecoFixedH
	n.markNeedsLayoutUpward()
	return n
}

// SetHeightAuto 恢复高度自动（由约束与内容决定）。
//
// 与 SetHeight(NaN) 等价；语义显式化：动画期固定高度的容器（Collapse
// 内容裁剪盒）落定后必须回到自动，后代尺寸变化（嵌套面板展开）才能
// 沿布局链自动撑开父级。
func (n *Node) SetHeightAuto() *Node {
	n.fixedH = nan
	n.slotDeco |= slotDecoFixedH
	n.markNeedsLayoutUpward()
	return n
}

// SetSize2 固定宽高。
func (n *Node) SetSize2(w, h float32) *Node {
	n.fixedW, n.fixedH = w, h
	n.slotDeco |= slotDecoFixedW | slotDecoFixedH
	n.markNeedsLayoutUpward()
	return n
}

// SetMinSize 设置最小尺寸。
func (n *Node) SetMinSize(w, h float32) *Node {
	n.minW, n.minH = w, h
	n.slotDeco |= slotDecoMinW | slotDecoMinH
	n.markNeedsLayoutUpward()
	return n
}

// SetMaxSize 设置最大尺寸。
func (n *Node) SetMaxSize(w, h float32) *Node {
	n.maxW, n.maxH = w, h
	n.slotDeco |= slotDecoMaxW | slotDecoMaxH
	n.markNeedsLayoutUpward()
	return n
}

// SetAspectRatio 设置宽高比（<=0 清除）。
func (n *Node) SetAspectRatio(r float32) *Node {
	n.ratio = r
	n.slotDeco |= slotDecoRatio
	n.markNeedsLayoutUpward()
	return n
}

// SetFlex 设置 flex 权重与 fit。
func (n *Node) SetFlex(f float32, fit FlexFit) *Node {
	n.flex, n.flexFit = f, fit
	n.parentDeco |= pdecoFlex
	n.markNeedsLayoutUpward()
	return n
}

// SetFillWidth 让节点宽度铺满父级内容宽（CSS width:100%）。
//
// 与 SetFlex 的区别：填充是**交叉于父级主轴**的宽度语义——纵向 Flex/Box
// 容器里同样生效（flex 权重在纵向容器里分配的是高度，Block 按钮会塌成 0）。
// 父级内容宽无界时退化为自然宽度。
func (n *Node) SetFillWidth(on bool) *Node {
	n.fillWidth = on
	n.parentDeco |= pdecoFillWidth
	n.markNeedsLayoutUpward()
	return n
}

// SetHairline 把 1px 细线节点对齐到设备像素行（纯平移、无旋转缩放时生效）。
//
// 布局是分数坐标（行高 1.5×14=21、25.14 行盒等），1px 线不吸附时会被 AA
// 拆成相邻两行各半——浅色分割线与背景混、边缘发虚。语义与引擎 1px 边框
// 的「CSS border 渲染语义：1px 就是 1px 实色」一致（scene/paint.go）。
func (n *Node) SetHairline(on bool) *Node {
	n.hairline = on
	n.MarkNeedsPaint()
	return n
}

// SetDeviceScale 设置根节点的 DIP→设备缩放（容器每帧写入；<=0 视为 1）。
func (n *Node) SetDeviceScale(s float32) *Node {
	if s <= 0 {
		s = 1
	}
	n.deviceScale = s
	return n
}

// DeviceScale 返回根节点设备缩放（非根节点沿 parent 上溯）。
func (n *Node) DeviceScale() float32 {
	r := n.rootNode()
	if r.deviceScale <= 0 {
		return 1
	}
	return r.deviceScale
}

// SnapHairlineOffset 返回 1px 细线在设备空间对齐后的 DIP 位移。
//
// 语义（WPF SnapsToDevicePixels 等价）：细线顶边落到物理像素整数边界，
// 厚度取 max(1, round(thick×S)) 个物理像素（见 HairlineSize）；S=1 时
// 退化为整 DIP 行。
func SnapHairlineOffset(offsetDev, thick, scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	topDev := float32(math.Round(float64(offsetDev)))
	return topDev / scale
}

// HairlineSize 返回细线在给定设备缩放下的 **DIP 尺寸**，使物理厚度为
// max(1, round(thick×S)) 整像素行（WPF SnapsToDevicePixels 的厚度半边；
// 位置半边由 SnapHairlineOffset 负责）。
//
// 用它的组件（如 Divider 的 1px 线）在缩放屏上得到整行实色而不是跨行
// 半覆盖；S=1 时返回 thick 本身（像素零变化）。
func HairlineSize(thick, scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	if thick <= 0 {
		thick = 1
	}
	tDev := thick * scale
	if tDev < 1 {
		tDev = 1
	}
	tDev = float32(math.Round(float64(tDev)))
	return tDev / scale
}

// SetStackPosition 设置 Stack 内的绝对定位偏移。
func (n *Node) SetStackPosition(p geom.Point) *Node {
	n.position = p
	n.positioned = true
	n.parentDeco |= pdecoPosition
	n.markNeedsLayoutUpward()
	return n
}

// SetPositionKeepSize 让绝对定位的子节点保持自身尺寸。
//
// 默认行为（positioned → 紧约束拉满内容区）对"铺满的遮罩/背景"是对的，
// 但对浮层、Tooltip、拖拽影子是灾难：它们由浮动位置决定尺寸，
// 拉满父级会变成一个盖住整屏的方块。
func (n *Node) SetPositionKeepSize(v bool) *Node {
	n.keepSize = v
	n.parentDeco |= pdecoKeepSize
	n.markNeedsLayoutUpward()
	return n
}

// KeepSize 返回是否保持自身尺寸。
func (n *Node) KeepSize() bool { return n.keepSize }

// SetSpan 设置 Grid 跨列数。
func (n *Node) SetSpan(s int) *Node {
	if s < 1 {
		s = 1
	}
	n.span = s
	n.parentDeco |= pdecoSpan
	n.markNeedsLayoutUpward()
	return n
}

// SetGap 设置主轴间距。
func (n *Node) SetGap(g float32) *Node { n.gap = g; n.MarkNeedsLayout(); return n }

// SetMainAlign 设置主轴对齐。
func (n *Node) SetMainAlign(a MainAlign) *Node { n.mainAlign = a; n.MarkNeedsLayout(); return n }

// SetCrossAlign 设置交叉轴对齐。
func (n *Node) SetCrossAlign(a CrossAlign) *Node { n.crossAlign = a; n.MarkNeedsLayout(); return n }

// SetWrapReverse 打开换行并反转交叉轴行序（CSS flex-wrap:wrap-reverse）。
func (n *Node) SetWrapReverse(on bool) *Node {
	n.wrapReverse = on
	if on {
		n.wrap = true
	}
	n.MarkNeedsLayout()
	return n
}

// SetCSSFlexContainer 声明容器使用 CSS flex 排布子项（含默认 shrink=1/
// basis=auto），供 widgets.Flex 使用；旧 scene.Flex 不设置，保持原行为。
func (n *Node) SetCSSFlexContainer(on bool) *Node {
	n.cssFlexBox = on
	n.MarkNeedsLayout()
	return n
}

// SetFlexItemStyle 设置节点作为父 flex 子项的 CSS flex 简写语义
// （antd Flex `flex` prop）。只影响 flex 父级的布局分配。
func (n *Node) SetFlexItemStyle(s FlexItemStyle) *Node {
	n.cssFlexItem = true
	n.cssGrow, n.cssShrink = s.Grow, s.Shrink
	n.cssBasisMode, n.cssBasis = s.Basis, s.BasisValue
	n.parentDeco |= pdecoCSSFlex
	n.markNeedsLayoutUpward()
	return n
}

// SetHit 设置命中描述。
func (n *Node) SetHit(h HitSpec) *Node { n.hit = h; return n }

// SetHitLabel 只替换命中标签，保留其余命中语义（Behavior/Cursor/Disabled）。
//
// 组合包装节点（Descriptions 的 Extra/Value、Typography 编辑态等）给
// 子组件改定位锚时必须用它：整份 SetHit 覆盖会抹掉子组件的交互契约，
// 可点击、文本光标与禁用态会一起丢失。
func (n *Node) SetHitLabel(label string) *Node {
	n.hit.Label = label
	return n
}

// Hit 返回命中描述（值拷贝）。
func (n *Node) HitSpec() HitSpec { return n.hit }

// SetRepaintBoundary 显式声明重绘边界（对应 ReasonCache 层）。
func (n *Node) SetRepaintBoundary(v bool) *Node {
	n.repaintBoundary = v
	n.MarkNeedsComposite()
	return n
}

// SetScrollPaintContent 声明滚动内容允许在纯滚动帧中重绘（虚拟化列表）。
func (n *Node) SetScrollPaintContent(v bool) *Node { n.scrollPaintContent = v; return n }

// ScrollPaintContent 报告该声明。
func (n *Node) ScrollPaintContent() bool { return n.scrollPaintContent }

// SetLayoutBoundary 显式声明布局边界（约束不变时子树不重排）。
func (n *Node) SetLayoutBoundary(v bool) *Node { n.layoutBoundary = v; return n }

// SetOverflow 设置是否允许子内容逃逸父裁剪。
func (n *Node) SetOverflow(v bool) *Node { n.overflow = v; return n }

// SetScrollOffset 设置滚动偏移（会自动 clamp 到内容范围内）。
//
// 滚动**不触发重排**：只重摆自己的子节点（placeScroll），因为内容尺寸不随
// 偏移改变。子节点的 Layout 会命中约束缓存，所以这里只改写 offset，O(子树)。
// 如果走 MarkNeedsLayout，一次滚轮就会把整页重排一遍——这是滚动掉帧的经典原因。
// SetScrollOffset 设置滚动偏移。
//
// 内容尺寸还没测量（Build 期恢复跨重建偏移）时按原值记录，布局阶段
// placeScroll 会按真实内容钳制——否则首次恢复会被 maxScroll()=0 吃掉。
func (n *Node) SetScrollOffset(v float32) *Node {
	if n.kind != KindScroll {
		return n
	}
	ext := n.contentExtent()
	// 量程"已知"按**滚动轴**判断：另一轴有固定尺寸不代表本轴内容已就绪
	// （重建时子节点仅固定宽、高仍待布局，纵向偏移必须原样保留）。
	axisExt := ext.H
	if n.axis == Horizontal {
		axisExt = ext.W
	}
	known := axisExt > 0
	next := v
	if known {
		next = clampf(v, 0, n.maxScroll())
	}
	if next == n.scrollOffset {
		return n
	}
	n.scrollOffset = next
	// 内容尺寸未知（首次 Build、尚未布局）：不能调 placeScroll——它按
	// maxScroll()（此时=0）把偏移钳成 0，导致重建后设的偏移丢失（滚动
	// 归位）。先只记值+标脏，真实布局的 placeScroll 会按实际内容再钳。
	if known {
		n.placeScroll()
	}
	n.MarkNeedsPaint()
	return n
}

// ScrollOffset 返回滚动偏移。
func (n *Node) ScrollOffset() float32 { return n.scrollOffset }

// MarkScrollRendered 记录"当前偏移已呈现"，供下一帧算 blit 位移。
func (n *Node) MarkScrollRendered() {
	n.renderedScroll = n.scrollOffset
	n.hasRendered = true
}

// SetScrollBar 标记本节点是滚动条（纯滚动帧判定用）。
func (n *Node) SetScrollBar(v bool) *Node { n.scrollBar = v; return n }

// IsScrollBar 报告本节点是否为滚动条。
func (n *Node) IsScrollBar() bool { return n.scrollBar }

// SetScrollFixed 标记滚动视口固定层子树（blit 后重画 + 纯滚动豁免）。
func (n *Node) SetScrollFixed(v bool) *Node { n.scrollFixed = v; return n }

// IsScrollFixed 报告本节点是否为固定层根。
func (n *Node) IsScrollFixed() bool { return n.scrollFixed }

// ScrollAxis 返回滚动轴向（仅 KindScroll 有意义）。
func (n *Node) ScrollAxis() Axis { return n.axis }

// LayoutDirtyConfinedToScrollPaintContent 报告当前全部布局脏节点都落在
// 已呈现的 scrollPaintContent 滚动节点的内容子树内（虚拟化行增删/重排
// 的正常滚动帧）：这类布局脏不改变滚动视口外几何，纯滚动 blit 仍可搬运。
func (n *Node) LayoutDirtyConfinedToScrollPaintContent() bool {
	if n == nil {
		return false
	}
	found := false
	ok := true
	var walk func(x *Node, under bool)
	walk = func(x *Node, under bool) {
		if !ok {
			return
		}
		if x.needsLayout {
			if !under {
				ok = false
				return
			}
			found = true
		}
		if !under && x.kind == KindScroll && x.hasRendered && x.scrollPaintContent {
			for _, c := range x.children {
				walk(c, true)
			}
			return
		}
		for _, c := range x.children {
			walk(c, under)
		}
	}
	walk(n, false)
	return ok && found
}

// PureScrollDelta 判定整棵树是否处于"纯滚动"帧，返回那个滚动节点与
// 整数像素平移量（正=向下/向右滚，内容上移）。
//
// 纯滚动 = 唯一实质变化是某个 Scroll 节点的偏移，且其余 selfDirty 节点
// 全部落在滚动条内部（滑块移动）。满足时容器可 blit 已呈现像素、只重画
// 新暴露边条，而不整视口重画。任何布局脏、结构脏或其它节点变脏都返回
// ok=false（退回全量重画，宁可不省也不能花屏）。
func (n *Node) PureScrollDelta() (scroller *Node, delta int, ok bool) {
	if n == nil {
		return nil, 0, false
	}
	var scrolls []*Node
	var layoutDirty []*Node
	var otherDirty bool
	var walk func(*Node)
	walk = func(x *Node) {
		if otherDirty {
			return
		}
		// 滚动条/固定层子树内的布局脏属于自身重画，不算其它脏源。
		if x.needsLayout && !x.underScrollBar() && !x.underScrollFixed() {
			layoutDirty = append(layoutDirty, x)
		}
		if x.kind == KindScroll && x.hasRendered {
			if d := x.scrollOffset - x.renderedScroll; d != 0 {
				scrolls = append(scrolls, x)
			}
		}
		// selfDirty 只允许出现在滚动节点、滚动条/固定层子树，或声明了
		// scrollPaintContent 的滚动内容里（虚拟化行列表：新暴露行在纯滚动
		// 帧内重绘，容器把它们并入边条重画）。
		if x.selfDirty && x.kind != KindScroll && !x.underScrollBar() && !x.underScrollFixed() {
			allow := false
			for p := x.parent; p != nil; p = p.parent {
				if p.kind == KindScroll && p.hasRendered && p.scrollPaintContent {
					allow = true
					break
				}
			}
			if !allow {
				otherDirty = true
				return
			}
		}
		for _, c := range x.children {
			walk(c)
		}
	}
	walk(n)
	if otherDirty || len(scrolls) != 1 {
		return nil, 0, false
	}
	s := scrolls[0]
	// 布局脏只允许来自滚动节点自身及其祖先（Scroll 偏移是布局操作，
	// 脏标记会沿父链冒泡；这些祖先只会原样摆放滚动节点，不影响像素平移）。
	for _, ld := range layoutDirty {
		if ld == s || isAncestorOf(ld, s) || (s.scrollPaintContent && isAncestorOf(s, ld)) {
			continue
		}
		return nil, 0, false
	}
	d := s.scrollOffset - s.renderedScroll
	di := int(d)
	if di == 0 || float32(di) != d {
		return nil, 0, false // 亚像素平移不做 blit（量化到整像素才安全）
	}
	return s, di, true
}

// underScrollBar 报告本节点或其祖先是否被标记为滚动条。
func (n *Node) underScrollBar() bool {
	for x := n; x != nil; x = x.parent {
		if x.scrollBar {
			return true
		}
	}
	return false
}

// underScrollFixed 报告本节点或其祖先是否位于滚动固定层内。
func (n *Node) underScrollFixed() bool {
	for x := n; x != nil; x = x.parent {
		if x.scrollFixed {
			return true
		}
	}
	return false
}

// ScrollFixedRect 返回固定层可见内容与已记录移动伤害的根空间矩形并集。
//
// 纯滚动 blit 帧用：视口像素整体搬移会把钉住内容一起拖走，blit 后必须
// 按本矩形无条件重画（即使固定项自身没有脏）。层根自身的视口尺寸不参与
// 并集；只取被钉住的内容及其旧位置伤害。
func (n *Node) ScrollFixedRect() geom.Rect {
	var out geom.Rect
	union := func(r geom.Rect) {
		if r.IsEmpty() {
			return
		}
		if out.IsEmpty() {
			out = r
		} else {
			out = out.Union(r)
		}
	}
	var walk func(x *Node, under bool)
	walk = func(x *Node, under bool) {
		root := x.scrollFixed
		if root {
			under = true
		}
		if under && !root {
			if x.visible && x.laidOut && x.size.W > 0 && x.size.H > 0 {
				union(x.PaintBoundsInRoot())
			}
			for _, dr := range x.damageRects {
				union(dr)
			}
		}
		for _, c := range x.children {
			walk(c, under)
		}
	}
	walk(n, false)
	return out
}

// ContentSize 返回滚动内容尺寸。
func (n *Node) ScrollContentSize() geom.Size { return n.contentSize }

// contentExtent 返回滚动内容的最新尺寸：优先子节点的**固定尺寸**
// （SetSize2 后立即可用，不等下一趟布局），未固定的轴退回布局缓存。
//
// 为什么需要：编辑在帧前把内容 SetSize2 增行后立刻 SetScrollOffset
// （插入符滚入末尾），若仍按布局缓存的旧 contentSize 钳制，偏移会被
// 旧量程截住、且 lastOff 已记账导致后续帧不再重设——表现为"最后一行
// 不可见，需再滚一次才出现"（真窗实证）。
func (n *Node) contentExtent() geom.Size {
	if len(n.children) > 0 {
		w, h := fixedSizeThroughSlots(n.children[0])
		if !math.IsNaN(float64(w)) || !math.IsNaN(float64(h)) {
			if math.IsNaN(float64(w)) {
				w = n.contentSize.W
			}
			if math.IsNaN(float64(h)) {
				h = n.contentSize.H
			}
			return geom.Sz(w, h)
		}
	}
	return n.contentSize
}

// maxScroll 返回可滚动距离（滚动轴）。
func (n *Node) maxScroll() float32 {
	var view, content float32
	ext := n.contentExtent()
	if n.axis == Horizontal {
		view, content = n.size.W, ext.W
	} else {
		view, content = n.size.H, ext.H
	}
	if content <= view {
		return 0
	}
	return content - view
}

// Text 返回文本 spec（非文本节点为 nil）。
func (n *Node) Text() *TextSpec { return n.text }

// SetText 替换文本内容并重排（内容变化 → needsLayout）。
func (n *Node) SetText(spec TextSpec) *Node {
	if n.kind != KindText {
		return n
	}
	n.recordSubtreeDamage()
	s := spec
	n.text = &s
	if s.Layout != nil {
		n.size = s.Layout.Size
	}
	n.MarkNeedsLayout()
	return n
}

// SetTextPaint 更新文本内容并只标绘制脏。
//
// 与 SetText 的差别：不冒泡布局脏。适用条件是"文本尺寸变化不影响父/兄弟
// 布局"——输入框文本层（父框固定尺寸）、固定宽状态栏。变短时旧字形区域
// 由抓拍的旧 bounds 覆盖（damageRects），调用方不必再把父容器标脏。
func (n *Node) SetTextPaint(spec TextSpec) *Node {
	if n.kind != KindText {
		return n
	}
	n.recordMoveDamage()
	s := spec
	n.text = &s
	if s.Layout != nil {
		n.size = s.Layout.Size
	}
	n.MarkNeedsPaint()
	return n
}

// Box 返回 Box spec（文本/路径等叶节点为 nil；容器可有背景）。
func (n *Node) Box() *BoxSpec { return n.box }

// SetBox 替换 Box 样式。
//
// 容器（Stack/Flex）也允许设置：表格行斑马纹与选中态、树节点选中、
// 下拉项高亮都直接写在容器的 box 上（recordSelf 一并绘制）。
func (n *Node) SetBox(spec BoxSpec) *Node {
	switch n.kind {
	case KindBox, KindStack, KindFlex:
	default:
		return n
	}
	n.recordPaintDamage()
	s := spec
	n.box = &s
	n.MarkNeedsPaint()
	return n
}

// Walk 深度优先遍历子树（draw 序：父先于子，子按 children 顺序）。
// fn 返回 false 时剪掉该子树。
func (n *Node) Walk(fn func(*Node) bool) {
	if n == nil {
		return
	}
	if !fn(n) {
		return
	}
	for _, c := range n.children {
		c.Walk(fn)
	}
}

// WalkHit 按命中序（逆绘制序）遍历：子节点从后往前，父在最后。
func (n *Node) WalkHit(fn func(*Node) bool) {
	if n == nil {
		return
	}
	if !fn(n) {
		return
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		n.children[i].WalkHit(fn)
	}
}

// Validate 检查 Kind 与 paint spec 的一致性，以及显而易见的结构错误。
//
// 它只在测试与 --selftest 里跑：每帧跑一遍会把性能门禁打穿。
// 返回第一个问题，nil 表示没问题。
func (n *Node) Validate() error {
	return n.walkValidate(nil)
}

// nan 是"未设置"的尺寸哨兵。
//
// 用 NaN 而不是 0：0 是合法的固定尺寸（`SetWidth(0)` 有意义），
// 用 0 当哨兵会让"显式设成 0"与"没设"无法区分。
var nan = float32(math.NaN())

// isSet 报告一个尺寸覆盖值是否被设置过。
func isSet(v float32) bool { return !math.IsNaN(float64(v)) }

// FrameInRoot 返回本节点到根空间的变换（祖先链自根向下合成）。
//
// 为什么需要它：浮层定位、Tooltip、拖拽影子都要知道"某个节点在屏幕上的
// 实际位置"，而节点只存相对父的 offset。让每个调用方自己爬父链迟早
// 会漏掉 transform（旋转过的锚点定位会偏）。
func (n *Node) FrameInRoot() geom.Matrix {
	var chain []*Node
	for x := n; x != nil; x = x.Parent() {
		chain = append(chain, x)
	}
	m := geom.Identity
	for i := len(chain) - 1; i >= 0; i-- {
		m = chain[i].FrameMatrix(m)
	}
	return m
}

// AbsOrigin 返回节点左上角在根空间的坐标。
func (n *Node) AbsOrigin() geom.Point {
	return n.FrameInRoot().MapPoint(geom.Point{})
}

// BoundsInRoot 返回节点在根空间的轴对齐外接矩形。
//
// 旋转/缩放过的节点返回外接框（不是最小包围盒）：浮层定位要的是
// "能对齐的那个矩形"，紧贴旋转后的斜四边形既难算也没有视觉收益。
func (n *Node) BoundsInRoot() geom.Rect {
	return n.FrameInRoot().MapRect(geom.RectXYWH(0, 0, n.size.W, n.size.H))
}

// NeedsLayer 报告节点自身是否会触发离屏合成层。判定与
// composite.reasonOf 保持一致（两侧同改；composite 侧以本函数为前置）。
func (n *Node) NeedsLayer() bool {
	if e := n.effect; e != nil && (e.BlurSigma > 0 || e.GlowRadius > 0 || e.Shadow != nil) {
		return true
	}
	if bs := n.box; bs != nil && bs.Shadow != nil && bs.Shadow.Blur > 0 && bs.Shadow.Color.A > 0 {
		return true
	}
	if n.kind == KindSurface {
		return true
	}
	if n.opacity < 1 {
		return true
	}
	if n.clip != nil && (n.clip.Path != nil || n.clip.Radius > 0) {
		return true
	}
	if n.repaintBoundary {
		return true
	}
	return false
}

// LayerInTree 报告节点自身或祖先是否会开离屏合成层。
//
// 纯滚动 blit 直接改写根合成缓冲；而离屏层内容有自己的栅格化/缓存语义
// （层内像素不属于根缓冲的搬运对象）。存在层祖先时必须放弃 blit，
// 退回整有效视口重绘——正确性优先，代价只落在这一组合上。
func (n *Node) LayerInTree() bool {
	for x := n; x != nil; x = x.parent {
		if x.NeedsLayer() {
			return true
		}
	}
	return false
}

// AncestorClipRectInRoot 返回**祖先链**（不含自身）裁剪在根空间的交集；
// 第二返回值为 false 表示祖先链上没有任何裁剪。
//
// 滚动条是滚动视口的兄弟节点（视口右外侧），它只受祖先视口（页面视口）
// 约束，不受滚动视口自身矩形约束。
func (n *Node) AncestorClipRectInRoot() (geom.Rect, bool) {
	var r geom.Rect
	ok := false
	for x := n.parent; x != nil; x = x.Parent() {
		switch {
		case x.kind == KindScroll:
			if !ok {
				r, ok = x.BoundsInRoot(), true
			} else {
				r = r.Intersect(x.BoundsInRoot())
			}
		case x.clip != nil && x.clip.Path == nil && x.clip.Radius == 0:
			cr := x.clip.Rect
			if cr.IsEmpty() {
				cr = geom.RectXYWH(0, 0, x.size.W, x.size.H)
			}
			if !ok {
				r, ok = x.FrameInRoot().MapRect(cr), true
			} else {
				r = r.Intersect(x.FrameInRoot().MapRect(cr))
			}
		}
	}
	return r, ok
}

// ClipRectInRoot 返回节点在根空间的**有效裁剪矩形**：自身视口与祖先链上
// 所有裁剪（Scroll 视口 / 矩形 Clip 节点）的交集。
//
// 滚动 blit 必须以它为界：祖先视口之外（例如页面视口把文本区下半截切在
// 屏幕外）既不在绘制回放里，也不该被 blit 搬运/清屏——否则清出的白色
// 条带会随滚动逐帧上移，形成真窗“空白槽/细条/行距翻倍”残影。
func (n *Node) ClipRectInRoot() geom.Rect {
	r := n.BoundsInRoot()
	if anc, ok := n.AncestorClipRectInRoot(); ok {
		r = r.Intersect(anc)
	}
	return r
}

// VisibleInTree 表示节点自身与所有祖先都可见。
func (n *Node) VisibleInTree() bool {
	for x := n; x != nil; x = x.Parent() {
		if !x.Visible() {
			return false
		}
	}
	return true
}

// isAncestorOf 报告 a 是否为 b 的祖先（含 a==b 的父判断由调用方处理）。
func isAncestorOf(a, b *Node) bool {
	for p := b.parent; p != nil; p = p.parent {
		if p == a {
			return true
		}
	}
	return false
}

// ContentDirtyRects 返回滚动节点子树内 selfDirty 节点的根空间矩形
// （供容器在纯滚动 blit 后把"内容增量"并入重画条带；仅 scrollPaintContent
// 节点有意义）。
func (n *Node) ContentDirtyRects() []geom.Rect {
	var out []geom.Rect
	var walk func(*Node)
	walk = func(x *Node) {
		if x.selfDirty && x.kind != KindScroll {
			out = append(out, x.BoundsInRoot())
		}
		out = append(out, x.damageRects...)
		for _, c := range x.children {
			walk(c)
		}
	}
	walk(n)
	return out
}

// ScrollBarDirtyRect 返回滚动条子树内变脏节点的根空间矩形并集。
//
// 纯滚动 blit 帧用：滑块移动/悬停等滚动条**自身**的像素变化必须进入
// 重画集合，但滚动视口本体由 blit 负责——不能像 DirtyRect 那样把
// KindScroll 自身的脏算进来（那会把整个视口判脏，blit 等于没做）。
func (n *Node) ScrollBarDirtyRect() geom.Rect {
	var out geom.Rect
	union := func(r geom.Rect) {
		if r.IsEmpty() {
			return
		}
		if out.IsEmpty() {
			out = r
		} else {
			out = out.Union(r)
		}
	}
	var walk func(x *Node, under bool)
	walk = func(x *Node, under bool) {
		under = under || x.scrollBar
		if under {
			if x.selfDirty {
				union(x.BoundsInRoot())
			}
			for _, dr := range x.damageRects {
				union(dr)
			}
		}
		for _, c := range x.children {
			walk(c, under)
		}
	}
	walk(n, false)
	return out
}
