//go:build linux

package wayland

// 指针光标：优先 wp_cursor_shape_v1（合成器原生主题/缩放），缺失时
// 回退 Xcursor 主题文件（与 libwayland-cursor 同源数据），自己上传
// wl_shm 光标 surface。引擎语义光标与 CSD 边缘光标都走同一入口。

import (
	"encoding/binary"
	"os"
	"path/filepath"

	"github.com/energye/lcl/wg/platform"
)

// cursorKind 是壳内部光标种类（platform.Cursor + CSD 边缘方向）。
type cursorKind uint8

const (
	cursorKindArrow cursorKind = iota
	cursorKindPointer
	cursorKindText
	cursorKindCrosshair
	cursorKindMove
	cursorKindResizeEW
	cursorKindResizeNS
	cursorKindResizeNWSE
	cursorKindResizeNESW
	cursorKindNotAllowed
)

// cursorKindOf 把引擎语义光标映射为壳内部种类（Default=箭头）。
func cursorKindOf(c platform.Cursor) cursorKind {
	switch c {
	case platform.CursorPointer:
		return cursorKindPointer
	case platform.CursorText:
		return cursorKindText
	case platform.CursorCrosshair:
		return cursorKindCrosshair
	case platform.CursorMove:
		return cursorKindMove
	case platform.CursorResizeEW:
		return cursorKindResizeEW
	case platform.CursorResizeNS:
		return cursorKindResizeNS
	case platform.CursorNotAllowed:
		return cursorKindNotAllowed
	}
	return cursorKindArrow
}

// cursorForEdges 把 xdg_toplevel resize_edge 位映射为方向光标。
func cursorForEdges(e uint32) cursorKind {
	switch e {
	case 1, 2:
		return cursorKindResizeNS
	case 4, 8:
		return cursorKindResizeEW
	case 1 | 4, 2 | 8:
		return cursorKindResizeNWSE
	case 1 | 8, 2 | 4:
		return cursorKindResizeNESW
	}
	return cursorKindArrow
}

// cursorShape 是 wp_cursor_shape_device_v1 的 shape 枚举（v1 定值）。
func cursorShape(k cursorKind) uint32 {
	switch k {
	case cursorKindPointer:
		return 4 // pointer
	case cursorKindText:
		return 9 // text
	case cursorKindCrosshair:
		return 8 // crosshair
	case cursorKindMove:
		return 13 // move
	case cursorKindResizeEW:
		return 26 // ew-resize
	case cursorKindResizeNS:
		return 27 // ns-resize
	case cursorKindResizeNWSE:
		return 29 // nwse-resize
	case cursorKindResizeNESW:
		return 28 // nesw-resize
	case cursorKindNotAllowed:
		return 15 // not-allowed
	}
	return 1 // default
}

// cursorThemeNames 返回 Xcursor 主题中的候选文件名（按优先级）。
func cursorThemeNames(k cursorKind) []string {
	switch k {
	case cursorKindPointer:
		return []string{"pointer", "hand2", "hand1"}
	case cursorKindText:
		return []string{"text", "xterm", "ibeam"}
	case cursorKindCrosshair:
		return []string{"crosshair", "cross"}
	case cursorKindMove:
		return []string{"move", "fleur", "all-scroll"}
	case cursorKindResizeEW:
		return []string{"ew-resize", "sb_h_double_arrow", "e-resize", "w-resize"}
	case cursorKindResizeNS:
		return []string{"ns-resize", "sb_v_double_arrow", "n-resize", "s-resize"}
	case cursorKindResizeNWSE:
		return []string{"nwse-resize", "bottom_right_corner", "se-resize"}
	case cursorKindResizeNESW:
		return []string{"nesw-resize", "bottom_left_corner", "sw-resize"}
	case cursorKindNotAllowed:
		return []string{"not-allowed", "crossed_circle", "no-drop"}
	}
	return []string{"left_ptr", "default", "arrow"}
}

// CursorShapeManager 是 wp_cursor_shape_manager_v1。
type CursorShapeManager struct{ Object }

func (r *Registry) NewCursorShapeManager(g RegistryGlobal) *CursorShapeManager {
	m := &CursorShapeManager{}
	m.id = r.bind(g, 1, m)
	m.conn = r.conn
	return m
}

// GetPointer 为 wl_pointer 创建 shape device（new_id 先行）。
func (m *CursorShapeManager) GetPointer(p *Pointer) *CursorShapeDevice {
	d := &CursorShapeDevice{}
	d.conn = m.conn
	d.id = m.conn.NewID()
	m.conn.objs[d.id] = d
	m.conn.newMsg(m.id, 0).u32(d.id).u32(p.id).Send()
	return d
}

// CursorShapeDevice 是 wp_cursor_shape_device_v1。
type CursorShapeDevice struct{ Object }

// SetShape 请求合成器按名称绘制光标。
func (d *CursorShapeDevice) SetShape(serial, shape uint32) {
	d.conn.newMsg(d.id, 0).u32(serial).u32(shape).Send()
}

// cursorImage 是 Xcursor 图像（ARGB32 预乘，行主序）。
type cursorImage struct {
	w, h, hotX, hotY int
	pix              []byte
}

// loadXCursor 解析 Xcursor 文件，选最接近目标尺寸的图像。
func loadXCursor(path string, target int) (*cursorImage, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 16 || string(data[:4]) != "Xcur" {
		return nil, false
	}
	ntoc := int(binary.LittleEndian.Uint32(data[12:16]))
	bestScore := 1 << 30
	var best *cursorImage
	for i := 0; i < ntoc; i++ {
		off := 16 + i*12
		if off+12 > len(data) {
			break
		}
		typ := binary.LittleEndian.Uint32(data[off:])
		pos := int(binary.LittleEndian.Uint32(data[off+8:]))
		if typ&0xffff != 2 || pos+36 > len(data) { // 2=image chunk
			continue
		}
		w := int(binary.LittleEndian.Uint32(data[pos+16:]))
		h := int(binary.LittleEndian.Uint32(data[pos+20:]))
		xh := int(binary.LittleEndian.Uint32(data[pos+24:]))
		yh := int(binary.LittleEndian.Uint32(data[pos+28:]))
		delay := int(binary.LittleEndian.Uint32(data[pos+32:]))
		if w <= 0 || h <= 0 || w > 256 || h > 256 {
			continue
		}
		need := w * h * 4
		if pos+36+need > len(data) {
			continue
		}
		score := absInt(w-target)*10 + delay
		if score < bestScore {
			pix := make([]byte, need)
			copy(pix, data[pos+36:pos+36+need])
			best = &cursorImage{w: w, h: h, hotX: xh, hotY: yh, pix: pix}
			bestScore = score
		}
	}
	return best, best != nil
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// cursorThemeDirs 返回候选 Xcursor 主题目录。
func cursorThemeDirs() []string {
	var dirs []string
	home, _ := os.UserHomeDir()
	if t := os.Getenv("XCURSOR_THEME"); t != "" {
		dirs = append(dirs, filepath.Join(home, ".icons", t, "cursors"))
		dirs = append(dirs, filepath.Join("/usr/share/icons", t, "cursors"))
	}
	for _, t := range []string{"Yaru", "Adwaita", "DMZ-White", "hicolor", "default"} {
		dirs = append(dirs, filepath.Join("/usr/share/icons", t, "cursors"))
	}
	dirs = append(dirs, "/usr/share/icons/default/cursors")
	return dirs
}

// loadCursorImage 按语义种类查找第一个可解析的 Xcursor 图像。
func loadCursorImage(k cursorKind, target int) (*cursorImage, string, bool) {
	for _, name := range cursorThemeNames(k) {
		for _, dir := range cursorThemeDirs() {
			path := filepath.Join(dir, name)
			if img, ok := loadXCursor(path, target); ok {
				return img, name, true
			}
		}
	}
	return nil, "", false
}

// setCursorKind 记录并应用语义光标（UI 线程；ptrSerial 来自 enter）。
func (a *App) setCursorKind(k cursorKind) {
	a.mu.Lock()
	if a.cursorKindSet && a.cursorKind == k {
		a.mu.Unlock()
		return
	}
	a.cursorKind = k
	a.cursorKindSet = true
	serial := a.ptrSerial
	a.mu.Unlock()
	a.applyCursorKind(k, serial)
}

// applyCursorKind 把种类落到合成器（shape 协议优先，Xcursor 回退）。
func (a *App) applyCursorKind(k cursorKind, serial uint32) {
	a.mu.Lock()
	mgr := a.cursorMgr
	dev := a.cursorShapeDev
	ptr := a.ptr
	a.mu.Unlock()
	if serial == 0 || ptr == nil {
		return
	}
	if mgr != nil {
		if dev == nil {
			dev = mgr.GetPointer(ptr)
			a.mu.Lock()
			a.cursorShapeDev = dev
			a.mu.Unlock()
		}
		dev.SetShape(serial, cursorShape(k))
		if traceWL {
			tracef("cursor: shape=%d kind=%s", cursorShape(k), cursorKindName(k))
		}
		return
	}
	if a.applyXCursor(k, serial) && traceWL {
		tracef("cursor: xcursor kind=%s", cursorKindName(k))
	}
}

// applyXCursor 上传 Xcursor 图像并 set_cursor（shape 协议缺失时）。
func (a *App) applyXCursor(k cursorKind, serial uint32) bool {
	a.mu.Lock()
	if a.cursorSegs == nil {
		a.cursorSegs = map[string]*ShmSegment{}
	}
	segs := a.cursorSegs
	surf := a.cursorSurf
	ptr := a.ptr
	a.mu.Unlock()
	if ptr == nil {
		return false
	}
	img, name, ok := loadCursorImage(k, 24)
	if !ok {
		return false
	}
	seg := segs[name]
	if seg == nil {
		s, err := a.shm.NewSegmentFormat(img.w, img.h, FormatARGB8888)
		if err != nil {
			return false
		}
		copy(s.Frame(0), img.pix)
		segs[name] = s
		seg = s
	}
	if surf == nil {
		surf = a.comp.CreateSurface()
		a.mu.Lock()
		a.cursorSurf = surf
		a.mu.Unlock()
	}
	surf.Attach(seg.Buffers[0], 0, 0)
	surf.Damage(0, 0, int32(img.w), int32(img.h))
	surf.Commit()
	ptr.SetCursor(serial, surf, int32(img.hotX), int32(img.hotY))
	return true
}

// releaseCursor 释放应用级光标资源（cursor surface 与各主题图像段）。
// 在事件循环退出时调用；窗口关闭不重复释放。
func (a *App) releaseCursor() {
	a.mu.Lock()
	surf := a.cursorSurf
	segs := a.cursorSegs
	a.cursorSurf = nil
	a.cursorSegs = nil
	a.mu.Unlock()
	if surf != nil {
		surf.Destroy()
	}
	for _, s := range segs {
		if s != nil {
			s.Close()
		}
	}
}

// cursorKindName 仅诊断用。
func cursorKindName(k cursorKind) string {
	switch k {
	case cursorKindPointer:
		return "pointer"
	case cursorKindText:
		return "text"
	case cursorKindCrosshair:
		return "crosshair"
	case cursorKindMove:
		return "move"
	case cursorKindResizeEW:
		return "ew"
	case cursorKindResizeNS:
		return "ns"
	case cursorKindResizeNWSE:
		return "nwse"
	case cursorKindResizeNESW:
		return "nesw"
	case cursorKindNotAllowed:
		return "no"
	}
	return "arrow"
}
