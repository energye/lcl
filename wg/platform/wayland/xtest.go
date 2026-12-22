//go:build linux && wgxtest

package wayland

// 虚拟输入注入（wlroots 扩展，headless/嵌套合成器验收用）：
//   - zwp_virtual_keyboard_manager_v1 → create_virtual_keyboard(seat)
//   - zwlr_virtual_pointer_manager_v1 → create_virtual_pointer(seat)
// 比 XTEST/ydotool 更确定：无需 root/uinput，走合成器协议原生通道。

import (
	"fmt"
	"os"
)

// VirtualInput 是虚拟键鼠（一个连接一份）。
type VirtualInput struct {
	c       *Conn
	vp      *virtualPointer
	vk      *virtualKeyboard
	xkb     *XKB
	depress uint32
	locked  uint32
}

const (
	ifaceVirtualKeyboardManager = "zwp_virtual_keyboard_manager_v1"
	ifaceVirtualPointerManager  = "zwlr_virtual_pointer_manager_v1"
)

// NewVirtualInput 绑定虚拟输入管理器并创建指针/键盘设备。
func NewVirtualInput(c *Conn) (*VirtualInput, error) {
	reg, err := c.GetRegistry(nil)
	if err != nil {
		return nil, err
	}
	if err := c.Roundtrip(); err != nil {
		return nil, err
	}
	kbdMgr, okK := reg.Globals[ifaceVirtualKeyboardManager]
	ptrMgr, okP := reg.Globals[ifaceVirtualPointerManager]
	seatG, okS := reg.Globals["wl_seat"]
	if !okK || !okP || !okS {
		return nil, fmt.Errorf("wayland: 合成器缺少虚拟输入扩展（kbd=%v ptr=%v seat=%v）", okK, okP, okS)
	}
	seat := reg.NewSeat(seatG)
	vi := &VirtualInput{c: c}

	// manager 绑定（动态接口：new_id 由我们管理，事件无）。
	kmgrID := reg.bindRaw(kbdMgr, 1)
	vi.vk = &virtualKeyboard{}
	vi.vk.conn, vi.vk.id = c, c.NewID()
	c.register(vi.vk.id, vi.vk)
	// zwp_virtual_keyboard_manager_v1.create_virtual_keyboard(seat) → new_id
	c.newMsg(kmgrID, 0).u32(seat.ID()).u32(vi.vk.id).Send()

	pmgrID := reg.bindRaw(ptrMgr, 1)
	vi.vp = &virtualPointer{}
	vi.vp.conn, vi.vp.id = c, c.NewID()
	c.register(vi.vp.id, vi.vp)
	// zwlr_virtual_pointer_manager_v1.create_virtual_pointer(seat) → new_id
	c.newMsg(pmgrID, 0).u32(seat.ID()).u32(vi.vp.id).Send()
	return vi, nil
}

// bindRaw 绑定一个无事件处理器的新对象（管理器用），返回对象 ID。
func (r *Registry) bindRaw(g RegistryGlobal, version uint32) uint32 {
	return r.bind(g, version, &Object{})
}

type virtualKeyboard struct{ Object }

// keymap 发送 xkb 字符串（format=1=V1）。
func (k *virtualKeyboard) keymap(str string) error {
	fd, err := shmTempFD(len(str) + 1)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "vk-keymap")
	defer f.Close()
	if _, err := f.Write(append([]byte(str), 0)); err != nil {
		return err
	}
	// keymap(format, fd, size)
	k.conn.newMsg(k.id, 0).u32(1).fd(fd).u32(uint32(len(str) + 1)).Send()
	return nil
}

func (k *virtualKeyboard) key(t uint32, keycode, state uint32) {
	k.conn.newMsg(k.id, 1).u32(t).u32(keycode).u32(state).Send()
}

// modifiers 发送修饰态（zwp_virtual_keyboard_v1.modifiers=2）。
//
// wlroots 不根据按键推导修饰——注入端必须自己维护并下发，否则
// 应用收到 Ctrl+Space 时 state=0（合成器明文要求，见协议 v1）。
func (k *virtualKeyboard) modifiers(depressed, latched, locked, group uint32) {
	k.conn.newMsg(k.id, 2).u32(depressed).u32(latched).u32(locked).u32(group).Send()
}

type virtualPointer struct{ Object }

func (p *virtualPointer) motionAbs(t uint32, x, y uint32, extentW, extentH uint32) {
	// motion_absolute(time, x, y, x_extent, y_extent)：zwlr_virtual_pointer_v1
	// 请求序 motion=0、motion_absolute=1、button=2、axis=3、frame=4。
	p.conn.newMsg(p.id, 1).u32(t).u32(x).u32(y).u32(extentW).u32(extentH).Send()
}

func (p *virtualPointer) motion(t uint32, dx, dy int32) {
	p.conn.newMsg(p.id, 0).u32(t).i32(dx).i32(dy).Send() // op 0: motion
}

func (p *virtualPointer) button(t uint32, btn, state uint32) {
	p.conn.newMsg(p.id, 2).u32(t).u32(btn).u32(state).Send() // op 2
}

func (p *virtualPointer) axis(t uint32, axis uint32, value float32) {
	p.conn.newMsg(p.id, 3).u32(t).u32(axis).i32(int32(value * 256)).Send() // op 3 (fixed)
}

func (p *virtualPointer) frame() {
	p.conn.newMsg(p.id, 4).Send() // op 4: frame
}

// ── 对外 API（wg-xtest 用） ─────────────────────────────────────────

// SetKeymapFromXKB 用系统 libxkbcommon 规则生成默认键映射并下发。
func (vi *VirtualInput) SetKeymapFromXKB() error {
	if err := xkbLoadExtra(); err != nil {
		return err
	}
	// xkb_context → keymap_new_from_names(evdev/pc105/us) → get_as_string
	ctx := xkbContextNew(0)
	if ctx == 0 {
		return fmt.Errorf("wayland: xkb_context_new 失败")
	}
	rules := append([]byte("evdev"), 0)
	model := append([]byte("pc105"), 0)
	layout := append([]byte("us"), 0)
	names := xkbRuleNames{rules: &rules[0], model: &model[0], layout: &layout[0]}
	km := xkbKeymapNewFromNames(ctx, &names, 0)
	if km == 0 {
		return fmt.Errorf("wayland: xkb_keymap_new_from_names 失败")
	}
	strPtr := xkbKeymapGetAsString(km, xkbKeymapFormatTextV1)
	if strPtr == 0 {
		return fmt.Errorf("wayland: xkb_keymap_get_as_string 失败")
	}
	kmStr := cString(strPtr)
	if x, err := NewXKB(kmStr); err == nil {
		vi.xkb = x
	}
	return vi.vk.keymap(kmStr)
}

// KeyCodeOf 把 keysym 反查为 evdev keycode（按本连接下发的 us 键映射扫表，
// level0 优先再试 Shift 层）。
func (vi *VirtualInput) KeyCodeOf(keysym uint32) (uint32, bool) {
	if vi.xkb == nil {
		return 0, false
	}
	for kc := uint32(0); kc < 128; kc++ {
		if vi.xkb.KeySym(kc) == keysym {
			return kc, true
		}
		if vi.xkb.KeySymWithShift(kc) == keysym {
			return kc, true
		}
	}
	return 0, false
}

// Commit 冲刷（无回复请求，靠 roundtrip 保证处理）。
func (vi *VirtualInput) Commit() error { return vi.c.Sync() }

// MoveAbs 指针绝对移动（extent 为逻辑屏尺寸）。
func (vi *VirtualInput) MoveAbs(x, y, extentW, extentH int) error {
	vi.vp.motionAbs(0, uint32(x), uint32(y), uint32(extentW), uint32(extentH))
	vi.vp.frame()
	return nil
}

// Button 鼠标按键（evdev 码：0x110 左 / 0x111 右 / 0x112 中）。
func (vi *VirtualInput) Button(btn uint32, pressed bool) error {
	st := uint32(0)
	if pressed {
		st = 1
	}
	vi.vp.button(0, btn, st)
	vi.vp.frame()
	return nil
}

// Wheel 垂直滚动（一格 = ±15 单位，与 libinput 一致）。
func (vi *VirtualInput) Wheel(notches int) error {
	v := float32(15 * notches)
	vi.vp.axis(0, 0, v)
	vi.vp.frame()
	return nil
}

// Key 键盘按键（evdev 码，无 xkb 偏移）。
func (vi *VirtualInput) Key(keycode uint32, pressed bool) error {
	bit := uint32(0)
	switch keycode {
	case 42, 54: // Shift_L/R
		bit = 1
	case 29, 97: // Control_L/R
		bit = 4
	case 56, 100: // Alt_L/R
		bit = 8
	case 125, 126: // Super_L/R
		bit = 64 // Mod4
	case 58: // CapsLock
		if pressed {
			vi.locked ^= 2
		}
	}
	if bit != 0 {
		if pressed {
			vi.depress |= bit
		} else {
			vi.depress &^= bit
		}
	}
	if bit != 0 || keycode == 58 {
		vi.vk.modifiers(vi.depress, 0, vi.locked, 0)
	}
	st := uint32(0)
	if pressed {
		st = 1
	}
	vi.vk.key(0, keycode, st)
	return nil
}
