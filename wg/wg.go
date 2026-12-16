package wg

import (
	"os"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/theme"
)

// Version 是引擎版本。里程碑后缀标识能力边界。
const Version = "0.1.0-m7"

// Stage 是当前里程碑名（能力阶段；contracts.Current 记录的是契约到期阶段，二者独立）。
const Stage = "M7"

// Options 是容器选项。
//
// 取值约定：**零值 Options{} 表示"全部默认"**（AA 开启、缓存 64MiB、层数上限 64）。
// 若要关闭某项默认能力（例如 A/B 对比时关 AA），请基于 DefaultOptions() 改：
//
//	opts := wg.DefaultOptions()
//	opts.AA = false
//	c := wg.NewContainer(lclhost.Wrap(form), opts)   // headless：wg.NewHeadless(opts)
//
// 直接写 Options{AA: false} 与 Options{} 等价，仍然会得到默认开启的 AA——
// 这是为了避免"忘了填选项就关掉了抗锯齿"这类静默降级。
type Options struct {
	// Title 仅用于诊断输出（真实窗口标题仍由窗体决定）。
	Title string

	// AA 开启抗锯齿。零值 Options 视为 true；显式关闭请用 DefaultOptions()。
	AA bool
	// DebugDamage 把本帧脏区描成红色，用于确认"只重绘该重绘的地方"。
	DebugDamage bool
	// DebugLayers 在每个合成层的边界画 1px 边框，用于确认层数与嵌套。
	DebugLayers bool

	// Scale 覆盖 DPI 缩放（0 = 跟随窗体 DPI）。
	//
	// 只在需要固定出图的场景使用（golden 测试、截图回归）。
	Scale float32

	// CacheBytes 是光栅缓存预算上限（0 = 默认 64MiB）。
	CacheBytes int64
	// MaxLayers 是单帧合成层数上限（0 = 默认 64），超出时按 Reason 优先级降级。
	MaxLayers int

	// DisableSubtreeCache 关闭**子树录制复用**（dirty-subtree picture cache）。
	//
	// 默认开启：动画帧只重录"根→脏节点"路径与新脏子树，其余子树复用缓存
	// 指令（像素等价由 ON/OFF oracle 门禁守护）。置 true 用于 A/B 对照与
	// 像素等价测试（整树回放基线）。
	DisableSubtreeCache bool

	// DisableMoveBlit 关闭**布局刚性平移 blit**（整块平移帧的已呈现像素
	// 搬运）。默认开启；置 true 用于 A/B 对照与像素等价 oracle。
	DisableMoveBlit bool

	// FrameInterval 是目标帧间隔（0 = 跟随显示器刷新率）。
	FrameInterval time.Duration

	// Background 是清屏色（脏区清屏 + resize 过渡帧填边）。
	//
	// 零值 = **跟随当前主题背景**（theme.Data.Color.Background：亮色
	// #F5F5F5 / 暗色 #000000）——换主题时窗口底自动跟随（窗口背景
	// 属于主题的一部分，不能只换组件区域）。需要固定底色（截图基线/
	// 自绘应用）时显式赋值，显式值不随主题变化。
	Background geom.Color

	// ResizePresent 控制 resize 过渡帧（帧尺寸 ≠ 客户区）的呈现方式。
	//
	// 默认 ResizePresentExact：内容保持 1:1 不缩放，多出的客户区先用
	// Background 填色，下一帧（尺寸吻合）覆盖——与原生窗口的过场一致。
	// 布局场景本身会随视口重排（背景铺满、组件保持逻辑尺寸），
	// 这就是成熟框架的 resize 语义；整窗缩放只在显式要求时才发生。
	ResizePresent ResizePresent

	// Theme 是初始主题（零值 = theme.Default()）。
	// 运行期换主题用 Container.SetTheme。
	Theme *theme.Data
}

// ResizePresent 是 resize 过渡帧的呈现方式。
type ResizePresent uint8

const (
	// ResizePresentExact 是默认：内容 1:1，新暴露区填背景色（不缩放内容）。
	ResizePresentExact ResizePresent = iota
	// ResizePresentStretch 把过渡帧整窗缩放到客户区（会连组件一起缩放，
	// 仅在应用明确需要"背景/画面跟随缩放"时打开）。
	ResizePresentStretch
)

// DefaultOptions 返回推荐默认值。
func DefaultOptions() Options {
	return Options{
		AA:         true,
		CacheBytes: 64 << 20,
		MaxLayers:  64,
	}
}

// normalized 补齐零值，返回可直接使用的选项。
func (o Options) normalized() Options {
	if !o.AA && o == (Options{}) {
		o = DefaultOptions()
	}
	if o.CacheBytes <= 0 {
		o.CacheBytes = 64 << 20
	}
	if o.MaxLayers <= 0 {
		o.MaxLayers = 64
	}
	if os.Getenv("WG_PIC_CACHE") == "0" {
		// A/B 与像素等价 oracle：整树回放基线。
		o.DisableSubtreeCache = true
	}
	if os.Getenv("WG_MOVE_BLIT") == "0" {
		// A/B 与像素等价 oracle：关闭布局平移 blit。
		o.DisableMoveBlit = true
	}
	if o.FrameInterval < 0 {
		o.FrameInterval = 0
	}
	return o
}
