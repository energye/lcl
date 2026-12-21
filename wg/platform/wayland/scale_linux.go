//go:build linux

package wayland

import "github.com/energye/lcl/wg/platform/wayland/proto"

// wp_fractional_scale_v1 / wp_viewporter：Wayland 分数缩放标准通道。
//
// 语义（GTK4/Qt6 同）：
//   - 合成器按 surface 发 preferred_scale（120 = 1.0，180 = 1.5）；
//   - 客户端缓冲按物理像素渲染（logical × scale），buffer_scale 固定 1，
//     由 wp_viewport.set_source/set_destination 把缓冲映射到逻辑尺寸；
//   - 无 fractional 扩展时退回 wl_output.scale 整数倍（set_buffer_scale）。

// FractionalScaleManager 是 wp_fractional_scale_manager_v1。
type FractionalScaleManager struct{ Object }

// NewFractionalScaleManager 绑定 wp_fractional_scale_manager_v1（v1）。
func (r *Registry) NewFractionalScaleManager(g RegistryGlobal) *FractionalScaleManager {
	m := &FractionalScaleManager{}
	m.id = r.bind(g, 1, m)
	m.conn = r.conn
	return m
}

// GetFractionalScale 为 surface 创建分数缩放对象（opcode 1）。
func (m *FractionalScaleManager) GetFractionalScale(s *Surface) *FractionalScale {
	f := &FractionalScale{}
	f.conn, f.id = m.conn, m.conn.NewID()
	m.conn.register(f.id, f)
	m.conn.newMsg(m.id, 1).u32(f.id).u32(s.id).Send()
	return f
}

// FractionalScale 是 wp_fractional_scale_v1。
type FractionalScale struct {
	Object
	OnPreferred func(scale120 int)
}

func (f *FractionalScale) handle(m *Msg) {
	if m.Op == 0 {
		if f.OnPreferred != nil {
			f.OnPreferred(int(m.U32()))
		}
	}
}

// Destroy 销毁分数缩放对象。
func (f *FractionalScale) Destroy() {
	if f.conn == nil {
		return
	}
	f.conn.newMsg(f.id, proto.FractionalScaleDestroy).Send()
	delete(f.conn.objs, f.id)
}

// Viewporter 是 wp_viewporter。
type Viewporter struct{ Object }

// NewViewporter 绑定 wp_viewporter（v1）。
func (r *Registry) NewViewporter(g RegistryGlobal) *Viewporter {
	v := &Viewporter{}
	v.id = r.bind(g, 1, v)
	v.conn = r.conn
	return v
}

// GetViewport 为 surface 创建 viewport（opcode 1）。
func (v *Viewporter) GetViewport(s *Surface) *Viewport {
	vp := &Viewport{}
	vp.conn, vp.id = v.conn, v.conn.NewID()
	v.conn.register(vp.id, vp)
	v.conn.newMsg(v.id, 1).u32(vp.id).u32(s.id).Send()
	return vp
}

// Viewport 是 wp_viewport。
type Viewport struct{ Object }

// SetSource 设置源矩形（fixed，-1 表示整缓冲）。
func (v *Viewport) SetSource(x, y, w, h float32) {
	v.conn.newMsg(v.id, 1).fixed(x).fixed(y).fixed(w).fixed(h).Send()
}

// SetDestination 设置目标逻辑尺寸（-1 表示不缩放）。
func (v *Viewport) SetDestination(w, h int32) {
	v.conn.newMsg(v.id, 2).i32(w).i32(h).Send()
}

// Destroy 销毁 viewport 对象。
func (v *Viewport) Destroy() {
	if v.conn == nil {
		return
	}
	v.conn.newMsg(v.id, proto.ViewportDestroy).Send()
	delete(v.conn.objs, v.id)
}
