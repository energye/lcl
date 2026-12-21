// Package platform 定义 wg 引擎的宿主平台接口（两层模型的公共契约）。
//
// 分层（见 docs/wg-engine/05-API-ROADMAP.md C17 与 backend-split plan）：
//   - 窗口壳 Shell（platform/lcl、未来的 win32/cocoa/x11/wayland/…）：
//     窗口生命周期、消息循环、画布提交点（Presenter）、尺寸/DPI 通知、
//     OS 级捕获与光标；
//   - 平台服务 Services（platform/windows、未来的 darwin/linux/…）：
//     IME 会话、字形掩版、剪贴板、系统字体枚举、动画偏好、计时精度。
//
// 本包只放接口与中性数据类型，不含任何平台实现，也不 import lcl：
// 引擎核心（wg.Container 及以下）只依赖这里的接口。平台调用（lcl/syscall/
// purego）只允许出现在 platform/** 的实现里（C17，checkdeps 强制）。
package platform

import (
	"errors"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/textinput"
)

// 平台层错误。全部为哨兵值，便于上层用 errors.Is 判断。
var (
	// ErrNoBackend 表示当前平台没有可用的默认后端（platform.Open）。
	//
	// P0 口径：LCL 永不作隐式默认（必须显式 Wrap），原生壳未落地前
	// Open 一律返回本错误；P1 起由平台默认工厂切到 win32 壳。
	ErrNoBackend = errors.New("wg/platform: 当前平台没有可用的默认后端")
	// ErrNoMessageLoop 表示该 App 没有平台消息循环（headless）。
	ErrNoMessageLoop = errors.New("wg/platform: 无平台消息循环")
	// ErrUnsupported 表示该壳不支持此操作。
	ErrUnsupported = errors.New("wg/platform: 该后端不支持此操作")
)

// Cursor 是引擎请求的语义光标（与 scene.Cursor 一一映射）。
type Cursor uint8

const (
	// CursorDefault 表示不改变（沿用窗口默认箭头）。
	CursorDefault Cursor = iota
	// CursorArrow 是显式箭头（交互面声明"保持箭头"）。
	CursorArrow
	// CursorPointer 是手形（可点击）。
	CursorPointer
	// CursorText 是文本竖线。
	CursorText
	// CursorCrosshair 是十字。
	CursorCrosshair
	// CursorMove 是四向移动。
	CursorMove
	// CursorResizeEW 是水平缩放。
	CursorResizeEW
	// CursorResizeNS 是垂直缩放。
	CursorResizeNS
	// CursorNotAllowed 是禁用。
	CursorNotAllowed
)

// PresentStats 是呈现统计（诊断与门控用，壳返回）。
type PresentStats struct {
	// Frames 是收到的合成帧数。
	Frames int
	// Painted 是成功提交到窗口的次数。
	Painted int
	// LastDamage 是最近一帧的脏区。
	LastDamage geom.Rect
	// Buffered 表示当前是否缓存了一帧像素。
	Buffered bool
	// LastPaintCost 是最近一次提交耗时。
	LastPaintCost time.Duration
}

// Presenter 是每窗的呈现出口（壳实现）。
//
// 契约：引擎交付 BGRA32 预乘的合成缓冲（raster.Backing，帧线程复用，
// Submit 返回后即可被下一帧覆写）+ 脏区。24bpp 行转换、DIB 位块传输、
// wl_shm 提交等全部属于壳内部——接口不暴露双格式，像素基线不因壳而变。
type Presenter interface {
	// Submit 记录一帧（帧线程调用；壳自行拷贝/转换并请求呈现）。
	Submit(backing *raster.Backing, damage geom.Rect)
	// SetSuppressPost 控制呈现是否还投递 posted 消息（渲染已在 UI 线程
	// 执行时置 true：渲染方随后同步 Present）。
	SetSuppressPost(bool)
	// SetResizePresent 设置 resize 过渡帧的呈现方式与填边背景色
	// （换主题时引擎刷新填边色）。
	SetResizePresent(stretch bool, bg geom.Color)
	// Present 在主线程同步提交最近一帧。
	Present()
	// Paint 把缓存像素提交到窗口（主线程，WM_PAINT / PresentNow 路径）。
	Paint() bool
	// Stats 返回呈现统计。
	Stats() PresentStats
	// Close 释放平台呈现资源（可重复调用）。
	Close()
}

// WindowState 是窗口的运行时状态（与 GTK gtk_window_maximize/
// gtk_window_fullscreen、Qt showMaximized/showFullScreen 同语义）。
type WindowState uint8

const (
	// WindowStateNormal 是普通（还原）状态。
	WindowStateNormal WindowState = iota
	// WindowStateMaximized 最大化。
	WindowStateMaximized
	// WindowStateMinimized 最小化（图标化）。
	WindowStateMinimized
	// WindowStateFullscreen 全屏（覆盖装饰与工作区）。
	WindowStateFullscreen
)

// WindowStateController 是可选接口：壳支持运行时窗口状态切换。
// 不支持时调用方可退化为关闭重建；实现方必须幂等。
type WindowStateController interface {
	SetWindowState(WindowState)
}

// TopmostController 是可选接口：置顶（always-on-top）开关。
type TopmostController interface {
	SetAlwaysOnTop(bool)
}

// Spec 描述一个新窗口（App.NewWindow 用）。
type Spec struct {
	Title  string
	Width  int32
	Height int32
	// Minimized 以最小化状态显示。
	Minimized bool
	// Maximized 以最大化状态显示（客户区=工作区；LCL 壳等价 WsMaximized）。
	Maximized bool
	// Fullscreen 以全屏状态显示。
	Fullscreen bool
	// AlwaysOnTop 置顶显示。
	AlwaysOnTop bool
	// MinWidth/MinHeight/MaxWidth/MaxHeight 是客户区尺寸约束（DIP 同窗口
	// 尺寸口径）。0 表示不约束；Min==Max 表示固定尺寸。
	MinWidth, MinHeight int32
	MaxWidth, MaxHeight int32
}

// PixelProbe 是可选接口：对窗口客户区做真实屏幕像素采样（--shot 证据）。
//
// 返回非白采样点数、总采样点数、客户区尺寸与是否可用。
type PixelProbe interface {
	WindowPixelStats(step int) (nonWhite, sampled, cw, ch int, ok bool)
}

// App 是进程/线程级应用：持有唯一的平台消息循环。
//
// 多窗口 = 一个 App 下多个 Window；主窗由 Container.Run 进入循环
// （Run 阻塞），副窗先 Start 再 MountWidget（不进循环）。
type App interface {
	// NewWindow 在 App 下创建一个新窗口（副窗；主窗进循环用 Run）。
	// LCL 壳在 P0 要求应用自己创建窗体并 lclhost.Wrap——本方法返回
	// ErrUnsupported，原生壳（P1 起）直接实现。
	NewWindow(Spec) (Window, error)
	// Run 进入唯一的平台消息循环，阻塞直到主窗关闭或 Quit。
	Run() error
	// Quit 请求消息循环退出。
	Quit()
}

// EventSink 接收壳归一化后的引擎事件（由 wg.Container 实现）。
type EventSink interface {
	// PushEvent 投递一个事件，返回是否被消费。
	PushEvent(ev input.Event) bool
	// RequestFrame 请求一帧（事件改变了状态就需要重绘）。
	RequestFrame()
}

// PlatformEventSink 是可选接口：区分"平台来源"与程序内合成事件。
type PlatformEventSink interface {
	PushPlatformEvent(ev input.Event) bool
}

// ResizeSink 是可选接口：客户区尺寸变化（壳→引擎，走节流调度器）。
type ResizeSink interface {
	ResizeRequest(w, h int)
}

// FullRepaintSink 是可选接口：请求下一帧整屏重绘（客户端候选面板/
// 平台清屏等场景，需重画底层内容而不只是补一块叠加层）。
type FullRepaintSink interface {
	RequestFullRepaint()
}

// DPISink 是可选接口：DPI 变化必须走容器路径（c.mu 下重排/重建/重绘）。
type DPISink interface {
	DPIChanged(scale float32)
}

// FocusSink 是可选接口：窗口失活（WA_INACTIVE）时必须清焦点。
type FocusSink interface {
	BlurFocus()
}

// TextInputSink 是可选接口：壳把平台化输入会话交给容器（A/B 迁移用）。
type TextInputSink interface {
	SetTextInputSession(sess *textinput.Session)
}

// StartHooks 是 Container 注入壳的引擎回调。
type StartHooks struct {
	// Render 在 UI 线程执行一整帧（布局+录制+合成+呈现）。
	Render func()
	// OnClose 在窗口关闭时调用（UI 线程：停帧泵、释放呈现层）。
	OnClose func()
	// ClientSizeChanged 在 WM_SIZE 后同步客户区记录（引擎宿主尺寸账本）。
	ClientSizeChanged func(w, h int)
	// Stretch 是 resize 过渡帧呈现方式（ResizePresentStretch）。
	Stretch bool
	// Background 是过渡帧填边色 / 呈现背景。
	Background geom.Color
}

// Window 是一个壳支撑的窗口（每窗独立帧泵/呈现/输入/IME）。
type Window interface {
	// ClientSize 返回客户区尺寸（物理像素）。
	ClientSize() geom.Size
	// Scale 返回设备缩放因子（96 DPI = 1）。
	Scale() float32
	// Show 显示窗口。
	Show()
	// Close 关闭窗口（程序主动关闭；用户关闭走壳的 OnClose 回调）。
	Close()
	// Focus 把窗口带到前台。
	Focus()
	// SetTitle 更新窗口标题。
	SetTitle(string)
	// Interactive 表示是否有平台消息循环与 UI 线程（headless 为 false）。
	Interactive() bool

	// Start 接线引擎端并安装平台消息接管（等价旧 Binder.Install + 呈现器装配）。
	Start(sink EventSink, hooks StartHooks) error
	// OnUIThread 报告调用方是否运行在该窗的 UI 线程。
	OnUIThread() bool
	// InvokeSync 在 UI 线程同步执行 fn（已在该线程则内联）。
	InvokeSync(fn func())
	// Post 把回调异步投递到 UI 线程（窗口已销毁时丢弃）。
	Post(fn func())
	// PostRender 请求在 UI 线程执行一帧；消息循环不可用时返回 false
	// （引擎退化为帧线程内联合成）。
	PostRender() bool
	// SetCursor 把语义光标落到 OS 窗口。
	SetCursor(Cursor)
	// PointerPos 返回最近一次指针位置（根空间 DIP）与有效性。
	PointerPos() (geom.Point, bool)
	// SetInputScale 更新指针归一化缩放（帧内同步 DIP 基准）。
	SetInputScale(scale float32)
	// Capture 设置 OS 级指针捕获（按下时抓住，全部抬起时释放）。
	Capture(on bool)
	// Invalidate 请求窗口客户区重绘（系统无效区语义）。
	Invalidate(geom.Rect)

	// Presenter 返回本窗的呈现出口；壳无呈现路径（headless）时为 nil。
	Presenter() Presenter
	// App 返回所属的进程级应用（消息循环持有者）。
	App() App
	// Services 返回平台服务（进程级，可被多窗共享）。
	Services() Services
}

// Services 是平台服务（按 OS 分，Windows 上 LCL 壳与 Win32 壳共用）。
//
// 方向约束：本接口不依赖引擎渲染类型——字形掩版以中性数据返回
// （GlyphMaskBackend），text 侧负责掩版合成与缓存。
type Services interface {
	// SystemUIFont 返回系统 UI 字体族名（如 "Microsoft YaHei UI"；
	// 空串表示查询失败，由 text 的回退链解析）。
	SystemUIFont() string
	// Clipboard 返回系统剪贴板；nil 表示不可用（headless）。
	Clipboard() input.Clipboard
	// ClientAreaAnimation 报告系统"显示动画"是否开启（减少动效偏好）。
	ClientAreaAnimation() bool
	// AtLeastWindows10 报告系统版本门（非 Windows 恒 true）。
	AtLeastWindows10() bool
	// TextInput 返回平台 IME 后端（TSF/IMM 选择与回退在这里决策；
	// nil 表示该平台未接入）。
	TextInput() textinput.Method
	// GlyphMasks 返回平台字形掩版后端（中性数据接口）；nil 表示无。
	GlyphMasks() GlyphMaskBackend
	// RaiseTimerResolution 把系统定时器精度提到 1ms（整进程一次，最佳努力）。
	RaiseTimerResolution()
}

// GlyphMaskBackend 是平台字形掩版来源（与 textdraw.MaskProvider 同构）。
type GlyphMaskBackend interface {
	// GlyphMask 返回字形掩版（参数语义见 raster/textdraw.MaskProvider）。
	GlyphMask(file string, faceIndex int, gid uint32, emSize float32, mat [4]float32, frac int8, gray bool) (mask []uint8, w, h, xoff, yoff int, lcd bool, ok bool)
}

// Open 返回当前平台的默认壳与服务（便捷工厂的接口包占位）。
//
// 实现位于 wg/platform/default（壳实现 import 接口包，接口包无法反向
// import 壳——工厂拆包避免依赖环）。优先级：显式注入 > --host/环境变量 >
// 平台默认；LCL 永不隐式默认（必须显式 lclhost.Wrap(form)）。
func Open(spec Spec) (App, Services, error) {
	return nil, nil, ErrNoBackend
}
