// Package proto 是 Wayland 核心协议的 opcode/事件常量表（纯常量，无状态）。
//
// 数值来自 wayland.xml / wayland-protocols 的接口声明顺序；集中定义避免
// opcode 散落各方法（历史踩坑：get_toplevel、set_selection 参数序、
// frame 请求时序）。扩展对象（data_device/scale/activation/text-input/
// cursor-shape）按批次继续迁入。
package proto

// wl_display。
const (
	DisplaySync        = 0
	DisplayGetRegistry = 1
)

// wl_registry 事件。
const (
	RegistryGlobal       = 0
	RegistryGlobalRemove = 1
)

// wl_registry 请求。
const RegistryBind = 0

// wl_compositor。
const CompositorCreateSurface = 0

// wl_surface 请求。
const (
	SurfaceDestroy        = 0
	SurfaceAttach         = 1
	SurfaceDamage         = 2
	SurfaceFrame          = 3
	SurfaceCommit         = 6
	SurfaceSetBufferScale = 8
	SurfaceDamageBuffer   = 9
)

// wl_callback 事件。
const CallbackDone = 0

// wl_shm。
const ShmCreatePool = 0

// wl_shm_pool。
const (
	ShmPoolCreateBuffer = 0
	ShmPoolDestroy      = 1
	ShmPoolResize       = 2
)

// wl_buffer。
const BufferDestroy = 0

// wl_seat。
const (
	SeatGetPointer  = 0
	SeatGetKeyboard = 1
)

// wl_pointer。
const PointerSetCursor = 0

// xdg_wm_base。
const (
	WMBaseDestroy          = 0
	WMBaseCreatePositioner = 1
	WMBaseGetXdgSurface    = 2
	WMBasePong             = 3
)

// xdg_wm_base 事件。
const WMBasePing = 0

// xdg_surface。
const (
	XdgSurfaceDestroy           = 0
	XdgSurfaceGetToplevel       = 1
	XdgSurfaceGetPopup          = 2
	XdgSurfaceSetWindowGeometry = 3
	XdgSurfaceAckConfigure      = 4
)

// xdg_surface 事件。
const XdgSurfaceConfigure = 0

// xdg_toplevel。
const (
	ToplevelDestroy         = 0
	ToplevelSetParent       = 1
	ToplevelSetTitle        = 2
	ToplevelSetAppID        = 3
	ToplevelShowWindowMenu  = 4
	ToplevelMove            = 5
	ToplevelResize          = 6
	ToplevelSetMaxSize      = 7
	ToplevelSetMinSize      = 8
	ToplevelSetMaximized    = 9
	ToplevelUnsetMaximized  = 10
	ToplevelSetFullscreen   = 11
	ToplevelUnsetFullscreen = 12
	ToplevelSetMinimized    = 13
)

// xdg_toplevel 事件。
const (
	ToplevelConfigure = 0
	ToplevelClosed    = 1
)

// wp_fractional_scale_v1 / wp_viewport（wp_viewporter 扩展）。
const (
	FractionalScaleDestroy = 0
	ViewportDestroy        = 0
)
