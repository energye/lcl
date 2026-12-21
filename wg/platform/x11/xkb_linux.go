//go:build linux

package x11

// XKB 键映射（成熟 X11 客户端语义）：
//   - QueryExtension("XKB") + UseExtension 探测；
//   - GetMap 取 KeyTypes + KeySyms：每键的组/级别→修饰掩码映射；
//   - 组来源=核心 state 位 13-14（XkbGroupForCoreState 同式）；
//   - 死键/Compose 由 platform/linux 的 libxkbcommon compose 适配完成。
//
// 降级：XKB 不可用时继续用核心 GetKeyboardMapping（level 0/1）——旧
// 服务器/极简 Xvfb 上输入仍可用，不阻塞壳启动。

import (
	"encoding/binary"
	"errors"
)

// XKB 请求 minor。
const (
	xkbUseExtension  = 0
	xkbSelectEvents  = 1
	xkbGetMap        = 8
	xkbPerClientFlag = 21
)

// XKB 组件掩码。
const (
	xkbKeyTypesMask = 1 << 0
	xkbKeySymsMask  = 1 << 1
	xkbMapNotify    = 2
)

const xkbUseCoreKbd = 0x0100

var errNoXKB = errors.New("x11: 服务器不支持 XKB")

type xkbTypeEntry struct {
	mask  uint8
	level uint8
}

type xkbKeyType struct {
	mods    uint8
	entries []xkbTypeEntry
}

type xkbKeySym struct {
	ktIndex   [4]uint8
	groupInfo uint8
	width     int
	syms      []uint32
}

type xkbMap struct {
	types []xkbKeyType
	keys  map[uint8]*xkbKeySym
}

// InitXKB 探测 XKB 扩展并请求 MapNotify 事件（键映射热更新）。
func (c *Conn) InitXKB() error {
	if c.xkbChecked {
		if c.hasXKB {
			return nil
		}
		return errNoXKB
	}
	c.xkbChecked = true
	// XKB 扩展在服务器注册名为 "XKEYBOARD"（XkbQueryExtension 同）。
	name := "XKEYBOARD"
	buf := c.newReq(opQueryExtension, 0, 4+align4(len(name)))
	le := binary.LittleEndian
	le.PutUint16(buf[4:], uint16(len(name)))
	copy(buf[8:], name)
	rep, err := c.roundTrip(buf)
	if err != nil {
		return err
	}
	if rep[8] == 0 {
		return errNoXKB
	}
	c.xkbOpcode = rep[9]
	if rep[10] != 0 {
		c.xkbEventBase = rep[10]
	}
	// UseExtension(wantedMajor=1, wantedMinor=0)。
	req := c.newReq(c.xkbOpcode, xkbUseExtension, 4)
	le.PutUint16(req[4:], 1)
	le.PutUint16(req[6:], 0)
	rep, err = c.roundTrip(req)
	if err != nil {
		return err
	}
	if rep[8] == 0 {
		return errNoXKB
	}
	c.hasXKB = true
	// PerClientFlags：开启可检测自动重复（服务器只发重复 KeyPress，
	// 不发 KeyRelease+KeyPress 对；键重复归一为 KeyRepeat 的前提）。
	pcf := c.newReq(c.xkbOpcode, xkbPerClientFlag, 24)
	le.PutUint16(pcf[4:], xkbUseCoreKbd)
	le.PutUint32(pcf[8:], 1)  // change = DetectableAutoRepeatMask
	le.PutUint32(pcf[12:], 1) // value = on
	if rep, err := c.roundTrip(pcf); err == nil {
		if le.Uint32(rep[8:])&1 == 0 {
			trace("XKB: 服务器不支持 DetectableAutoRepeat")
		}
	}
	// SelectEvents：MapNotify（affectWhich=selectAll=MapNotifyMask）。
	sel := c.newReq(c.xkbOpcode, xkbSelectEvents, 12)
	le.PutUint16(sel[4:], xkbUseCoreKbd)
	le.PutUint16(sel[6:], xkbMapNotify)  // affectWhich
	le.PutUint16(sel[8:], 0)             // clear
	le.PutUint16(sel[10:], xkbMapNotify) // selectAll
	return c.sendNoReply(sel)
}

// xkbGetMap 拉取 KeyTypes+KeySyms（全键）。
func (c *Conn) xkbGetMap() (*xkbMap, error) {
	if !c.hasXKB {
		return nil, errNoXKB
	}
	req := c.newReq(c.xkbOpcode, xkbGetMap, 24)
	le := binary.LittleEndian
	le.PutUint16(req[4:], xkbUseCoreKbd)
	le.PutUint16(req[6:], xkbKeyTypesMask|xkbKeySymsMask) // full
	le.PutUint16(req[8:], 0)                              // partial
	// firstType=0,nTypes=0 / firstKeySym=0,nKeySyms=0 表示全量。
	rep, err := c.roundTrip(req)
	if err != nil {
		return nil, err
	}
	if len(rep) < 40 {
		return nil, ErrBadReply
	}
	nTypes := int(rep[15])
	firstType := int(rep[14])
	totalTypes := int(rep[16])
	present := binary.LittleEndian.Uint16(rep[12:])
	trace("xkb hdr: present=%#x min=%d max=%d firstType=%d nTypes=%d totalTypes=%d", present, rep[10], rep[11], firstType, nTypes, totalTypes)
	if totalTypes == 0 {
		totalTypes = nTypes
	}
	firstKey := int(rep[17])
	totalSyms := int(le.Uint16(rep[18:]))
	nKeys := int(rep[20])
	if nKeys == 0 {
		nKeys = int(rep[11]) - int(rep[10]) + 1 // maxKey-minKey+1
	}
	m := &xkbMap{types: make([]xkbKeyType, firstType+totalTypes), keys: map[uint8]*xkbKeySym{}}
	off := 40
	// KeyTypes：preserve=1 的类型在 map entries 后附 nMap 个
	// XkbModsWireDesc（4 字节/条）；漏读会从该类型起整段错位。
	for i := 0; i < totalTypes; i++ {
		if off+8 > len(rep) {
			return nil, ErrBadReply
		}
		mods := rep[off+1]
		nMap := int(rep[off+5])
		preserve := rep[off+6] != 0
		off += 8
		entries := make([]xkbTypeEntry, 0, nMap)
		for j := 0; j < nMap; j++ {
			if off+8 > len(rep) {
				return nil, ErrBadReply
			}
			entries = append(entries, xkbTypeEntry{mask: rep[off+1], level: rep[off+2]})
			off += 8
		}
		if preserve {
			off += nMap * 4
			if off > len(rep) {
				return nil, ErrBadReply
			}
		}
		m.types[firstType+i] = xkbKeyType{mods: mods, entries: entries}
	}
	// KeySyms：每键描述符 8 字节 + nSyms 个 keysym。
	sumSyms := 0
	for k := 0; k < nKeys; k++ {
		if off+8 > len(rep) {
			return nil, ErrBadReply
		}
		ks := &xkbKeySym{width: int(rep[off+5]), groupInfo: rep[off+4]}
		copy(ks.ktIndex[:], rep[off:off+4])
		n := int(le.Uint16(rep[off+6:]))
		off += 8
		if off+n*4 > len(rep) {
			return nil, ErrBadReply
		}
		ks.syms = make([]uint32, n)
		for i := 0; i < n; i++ {
			ks.syms[i] = le.Uint32(rep[off+i*4:])
		}
		off += n * 4
		sumSyms += n
		m.keys[uint8(firstKey+k)] = ks
	}
	trace("xkb map: types=%d keys=%d sumSyms=%d totalSyms=%d end=%d len=%d", totalTypes, nKeys, sumSyms, totalSyms, off, len(rep))
	_ = totalSyms
	return m, nil
}

// numGroups 返回该键的符号组数（XKB 规范：groupInfo 直接给组数 0..4，
// 且 nSyms 必须等于 groups×width）。
func (k *xkbKeySym) numGroups() int {
	g := int(k.groupInfo)
	if g < 0 {
		return 0
	}
	if g > 4 {
		g = 4
	}
	return g
}

// keySym 按 (keycode, X 核心修饰位, 组) 取 keysym。
func (m *xkbMap) keySym(keycode uint8, state uint16, group int) uint32 {
	if m == nil {
		return 0
	}
	k := m.keys[keycode]
	if k == nil || len(k.syms) == 0 || k.width <= 0 {
		return 0
	}
	ng := k.numGroups()
	if ng < 1 {
		return 0
	}
	if group < 0 || group >= ng {
		group %= ng
	}
	ti := int(k.ktIndex[group])
	if ti <= 0 || ti >= len(m.types) {
		// 类型 0 或越界：按 level 0。
		if group*k.width < len(k.syms) {
			return k.syms[group*k.width]
		}
		return 0
	}
	t := m.types[ti]
	mods := uint8(state & 0xff)
	eff := mods & t.mods
	level := 0
	found := false
	for _, e := range t.entries {
		if e.mask == eff {
			level = int(e.level)
			found = true
			break
		}
	}
	if !found {
		for _, e := range t.entries {
			if e.mask == 0 {
				level = int(e.level)
				break
			}
		}
	}
	idx := group*k.width + level
	if idx < 0 || idx >= len(k.syms) {
		return 0
	}
	return k.syms[idx]
}

// reloadKeymap 重读核心映射与 XKB 映射（启动与 MappingNotify/MapNotify）。
func (a *App) reloadKeymap() {
	c := a.conn
	if c == nil {
		return
	}
	if km, err := c.GetKeyboardMapping(); err == nil {
		a.mu.Lock()
		a.keymap = km
		a.mu.Unlock()
	}
	if c.hasXKB {
		if m, err := c.xkbGetMap(); err == nil {
			a.mu.Lock()
			a.xkb = m
			a.mu.Unlock()
			trace("xkb map: %d types, %d keys", len(m.types), len(m.keys))
		} else {
			trace("xkb map 读取失败: %v", err)
		}
	}
}

// initXKB 在 ensure 阶段探测并加载（失败仅降级核心映射）。
func (a *App) initXKB(c *Conn) {
	if err := c.InitXKB(); err != nil {
		trace("XKB 不可用（核心映射降级）: %v", err)
		return
	}
	a.reloadKeymap()
}
