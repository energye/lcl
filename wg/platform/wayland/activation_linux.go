//go:build linux

package wayland

// xdg_activation_v1：请求合成器激活/置前窗口。
//
// Wayland 无 _NET_ACTIVE_WINDOW；成熟框架（GTK/Qt）用 activation token：
// get_activation_token + set_serial(最近输入 serial) + set_surface + commit，
// 合成器回 done(token) 后 activate(token, surface)。无 serial 时 token 通常
// 被合成器忽略（防焦点窃取），与协议一致。

// ActivationManager 是 xdg_activation_v1。
type ActivationManager struct{ Object }

// NewActivationManager 绑定 xdg_activation_v1（v1）。
func (r *Registry) NewActivationManager(g RegistryGlobal) *ActivationManager {
	m := &ActivationManager{}
	m.id = r.bind(g, 1, m)
	m.conn = r.conn
	return m
}

// Activate 为窗口发起一次激活请求。
func (m *ActivationManager) Activate(w *Window, serial uint32) {
	if w == nil || w.surface == nil {
		return
	}
	t := &activationToken{mgr: m, surface: w.surface}
	t.conn, t.id = m.conn, m.conn.NewID()
	m.conn.register(t.id, t)
	m.conn.newMsg(m.id, 1).u32(t.id).Send() // get_activation_token
	if serial != 0 {
		m.conn.newMsg(t.id, 1).u32(serial).Send()
	}
	m.conn.newMsg(t.id, 3).u32(w.surface.id).Send() // set_surface
	m.conn.newMsg(t.id, 4).Send()                   // commit
}

type activationToken struct {
	Object
	mgr     *ActivationManager
	surface *Surface
}

func (t *activationToken) handle(m *Msg) {
	if m.Op != 0 { // done(token)
		return
	}
	token := m.Str()
	if t.surface != nil {
		// activate 消耗 token（服务器随后 delete_id）；此后不得再 destroy。
		t.mgr.conn.newMsg(t.mgr.id, 2).str(token).u32(t.surface.id).Send() // activate
		t.mgr.conn.objs[t.id] = nil
		return
	}
	t.mgr.conn.newMsg(t.id, 0).Send() // token.destroy（未使用）
	t.mgr.conn.objs[t.id] = nil
}
