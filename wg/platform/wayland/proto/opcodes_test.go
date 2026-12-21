package proto

import "testing"

// TestCoreOpcodes 锁定核心接口 opcode（wayland.xml 声明序）。
// 这些数值一旦变化就是协议错误；测试作为表驱动回归。
func TestCoreOpcodes(t *testing.T) {
	cases := []struct {
		name string
		got  int
		want int
	}{
		{"display.sync", DisplaySync, 0},
		{"display.get_registry", DisplayGetRegistry, 1},
		{"registry.bind", RegistryBind, 0},
		{"compositor.create_surface", CompositorCreateSurface, 0},
		{"surface.attach", SurfaceAttach, 1},
		{"surface.damage", SurfaceDamage, 2},
		{"surface.frame", SurfaceFrame, 3},
		{"surface.commit", SurfaceCommit, 6},
		{"surface.set_buffer_scale", SurfaceSetBufferScale, 8},
		{"surface.damage_buffer", SurfaceDamageBuffer, 9},
		{"shm.create_pool", ShmCreatePool, 0},
		{"shm_pool.create_buffer", ShmPoolCreateBuffer, 0},
		{"shm_pool.destroy", ShmPoolDestroy, 1},
		{"shm_pool.resize", ShmPoolResize, 2},
		{"seat.get_pointer", SeatGetPointer, 0},
		{"seat.get_keyboard", SeatGetKeyboard, 1},
		{"pointer.set_cursor", PointerSetCursor, 0},
		{"xdg_wm_base.get_xdg_surface", WMBaseGetXdgSurface, 2},
		{"xdg_wm_base.pong", WMBasePong, 3},
		{"xdg_surface.get_toplevel", XdgSurfaceGetToplevel, 1},
		{"xdg_surface.set_window_geometry", XdgSurfaceSetWindowGeometry, 3},
		{"xdg_surface.ack_configure", XdgSurfaceAckConfigure, 4},
		{"xdg_toplevel.set_title", ToplevelSetTitle, 2},
		{"xdg_toplevel.set_app_id", ToplevelSetAppID, 3},
		{"xdg_toplevel.show_window_menu", ToplevelShowWindowMenu, 4},
		{"xdg_toplevel.move", ToplevelMove, 5},
		{"xdg_toplevel.resize", ToplevelResize, 6},
		{"xdg_toplevel.set_max_size", ToplevelSetMaxSize, 7},
		{"xdg_toplevel.set_min_size", ToplevelSetMinSize, 8},
		{"xdg_toplevel.set_maximized", ToplevelSetMaximized, 9},
		{"xdg_toplevel.unset_maximized", ToplevelUnsetMaximized, 10},
		{"xdg_toplevel.set_fullscreen", ToplevelSetFullscreen, 11},
		{"xdg_toplevel.unset_fullscreen", ToplevelUnsetFullscreen, 12},
		{"xdg_toplevel.set_minimized", ToplevelSetMinimized, 13},
		{"fractional_scale.destroy", FractionalScaleDestroy, 0},
		{"viewport.destroy", ViewportDestroy, 0},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Fatalf("%s: got=%d want=%d", c.name, c.got, c.want)
		}
	}
	// xdg_toplevel 请求必须严格按 0..13 递增，防止插入/交换。
	for i := 0; i <= 13; i++ {
		if v := xdgToplevelOpAt(i); v != i {
			t.Fatalf("xdg_toplevel op[%d]=%d", i, v)
		}
	}
}

func xdgToplevelOpAt(i int) int {
	return [...]int{
		ToplevelDestroy, ToplevelSetParent, ToplevelSetTitle, ToplevelSetAppID,
		ToplevelShowWindowMenu, ToplevelMove, ToplevelResize, ToplevelSetMaxSize,
		ToplevelSetMinSize, ToplevelSetMaximized, ToplevelUnsetMaximized,
		ToplevelSetFullscreen, ToplevelUnsetFullscreen, ToplevelSetMinimized,
	}[i]
}
