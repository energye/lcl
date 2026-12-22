//go:build linux && wgxtest

package x11

// XTEST 输入注入（验收工具与自动化门禁用；与壳共用同一条 Conn 协议栈）。
//
// 布局经 XTEST 规范：FakeInput 请求 body 28 字节——type(1) detail(1)
// pad(2) time(4) root(4) pad(8) rootX(2) rootY(2) pad(4)。Motion 用
// rootX/rootY 绝对坐标；滚轮=button 4/5 的 press+release。

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	xtestMotion      = 6
	xtestButtonPress = 4
	xtestButtonRel   = 5
	xtestKeyPress    = 2
	xtestKeyRel      = 3
)

// InitXTEST 探测 XTEST 扩展（幂等）。
func (c *Conn) InitXTEST() error {
	if c.xtestChecked {
		if c.hasXTEST {
			return nil
		}
		return ErrNoXTEST
	}
	c.xtestChecked = true
	name := "XTEST"
	buf := c.newReq(opQueryExtension, 0, 4+align4(len(name)))
	binary.LittleEndian.PutUint16(buf[4:], uint16(len(name)))
	copy(buf[8:], name)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return err
	}
	if rep[8] == 0 {
		return ErrNoXTEST
	}
	c.xtestOpcode = rep[9]
	c.hasXTEST = true
	return nil
}

// ErrNoXTEST 表示服务器不支持 XTEST。
var ErrNoXTEST = errors.New("x11: 服务器不支持 XTEST")

// fakeInput 发送一条 XTestFakeInput。
//
// 布局以系统头 xtestproto.h 为准（实测 BadLength 教训）：minor=2，
// 请求体 32 字节——type(1) detail(1) pad0(2) time(4) root(4) pad1(4)
// pad2(4) rootX(2) rootY(2) pad3(4) pad4(2) pad5(1) deviceid(1)。
func (c *Conn) fakeInput(typ, detail uint8, rootX, rootY int16) error {
	if err := c.InitXTEST(); err != nil {
		return err
	}
	buf := c.newReq(c.xtestOpcode, 2, 32)
	buf[4] = typ
	buf[5] = detail
	// time=CurrentTime、root=None、deviceid=0（默认设备）。
	binary.LittleEndian.PutUint16(buf[24:], uint16(rootX))
	binary.LittleEndian.PutUint16(buf[26:], uint16(rootY))
	return c.sendNoReply(buf)
}

// XTestMove 绝对移动指针到 root 坐标。
func (c *Conn) XTestMove(x, y int16) error {
	return c.fakeInput(xtestMotion, 0, x, y)
}

// XTestButton 按下/抬起鼠标键（1=左 2=中 3=右 4/5=垂直滚轮 6/7=水平）。
func (c *Conn) XTestButton(button uint8, press bool) error {
	typ := uint8(xtestButtonPress)
	if !press {
		typ = xtestButtonRel
	}
	return c.fakeInput(typ, button, 0, 0)
}

// XTestWheel 注入一格滚轮（dir=+1 上/-1 下；纵向=button4/5）。
func (c *Conn) XTestWheel(dir int) error {
	btn := uint8(4)
	if dir < 0 {
		btn = 5
	}
	if err := c.XTestButton(btn, true); err != nil {
		return err
	}
	return c.XTestButton(btn, false)
}

// XTestKey 按下/抬起按键（按 keysym 查服务器键位表）。
func (c *Conn) XTestKey(keysym uint32, press bool) error {
	kc, ok := c.KeyCodeOf(keysym)
	if !ok {
		return fmt.Errorf("x11: keysym %#x 无对应键码", keysym)
	}
	typ := uint8(xtestKeyPress)
	if !press {
		typ = xtestKeyRel
	}
	return c.fakeInput(typ, kc, 0, 0)
}

// KeyCodeOf 在键盘映射里查找 keysym 的首个键位（level 0 优先）。
func (c *Conn) KeyCodeOf(keysym uint32) (uint8, bool) {
	if c.keymapCache == nil {
		km, err := c.GetKeyboardMapping()
		if err != nil {
			return 0, false
		}
		c.keymapCache = km
	}
	for _, kc := range sortedKeycodes(c.keymapCache) {
		for _, ks := range c.keymapCache[kc] {
			if ks == keysym {
				return kc, true
			}
		}
	}
	return 0, false
}

func sortedKeycodes(km map[uint8][]uint32) []uint8 {
	out := make([]uint8, 0, len(km))
	for kc := range km {
		out = append(out, kc)
	}
	for i := 1; i < len(out); i++ { // 键位数 <256，插入排序足够
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
