//go:build linux

package wayland

// libxkbcommon 的最小 purego 适配：合成器通过 wl_keyboard.keymap 下发 xkb
// keymap 字符串，按键（evdev keycode）经 xkb state 得 keysym 与 UTF-8 文本。
// C17：purego 仅 platform/** 允许。

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	xkbOnce sync.Once
	xkbErr  error

	xkbContextNew            func(flags uint32) uintptr
	xkbKeymapNewFromString   func(ctx uintptr, s *byte, format uint32, flags uint32) uintptr
	xkbStateNew              func(keymap uintptr) uintptr
	xkbStateKeyGetOneSym     func(state uintptr, key uint32) uint32
	xkbStateKeyGetUTF8       func(state uintptr, key uint32, buf *byte, size uint64) int32
	xkbStateUpdateMask       func(state uintptr, depressed, latched, locked, depressedLayout, latchedLayout, lockedLayout uint32, group uint32) uint32
	xkbKeymapModGetIndex     func(keymap uintptr, name *byte) uint32
	xkbStateModIndexIsActive func(state uintptr, idx, component uint32) uint32
)

const xkbKeymapFormatTextV1 = 1

func xkbLoad() error {
	xkbOnce.Do(func() {
		var lib uintptr
		var lastErr error
		for _, name := range []string{"libxkbcommon.so.0", "libxkbcommon.so"} {
			if l, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
				lib = l
				break
			} else {
				lastErr = err
			}
		}
		if lib == 0 {
			xkbErr = fmt.Errorf("wayland: libxkbcommon 不可用: %v", lastErr)
			return
		}
		purego.RegisterLibFunc(&xkbContextNew, lib, "xkb_context_new")
		purego.RegisterLibFunc(&xkbKeymapNewFromString, lib, "xkb_keymap_new_from_string")
		purego.RegisterLibFunc(&xkbStateNew, lib, "xkb_state_new")
		purego.RegisterLibFunc(&xkbStateKeyGetOneSym, lib, "xkb_state_key_get_one_sym")
		purego.RegisterLibFunc(&xkbStateKeyGetUTF8, lib, "xkb_state_key_get_utf8")
		purego.RegisterLibFunc(&xkbStateUpdateMask, lib, "xkb_state_update_mask")
		purego.RegisterLibFunc(&xkbKeymapModGetIndex, lib, "xkb_keymap_mod_get_index")
		purego.RegisterLibFunc(&xkbStateModIndexIsActive, lib, "xkb_state_mod_index_is_active")
	})
	return xkbErr
}

// XKB 是单个键盘会话的 xkb 状态。
type XKB struct {
	keymap uintptr
	state  uintptr

	modShift, modCtrl, modAlt, modSuper uint32
}

// baseMods 是内核 evdev keycode → xkb keycode 的偏移（xkb 含 8 个保留位）。
const xkbKeycodeOffset = 8

// NewXKB 用 keymap 字符串建 context/keymap/state。
func NewXKB(keymapStr string) (*XKB, error) {
	if err := xkbLoad(); err != nil {
		return nil, err
	}
	ctx := xkbContextNew(0)
	if ctx == 0 {
		return nil, fmt.Errorf("wayland: xkb_context_new 失败")
	}
	z := append([]byte(keymapStr), 0)
	km := xkbKeymapNewFromString(ctx, &z[0], xkbKeymapFormatTextV1, 0)
	if km == 0 {
		return nil, fmt.Errorf("wayland: xkb keymap 解析失败")
	}
	st := xkbStateNew(km)
	if st == 0 {
		return nil, fmt.Errorf("wayland: xkb_state_new 失败")
	}
	x := &XKB{keymap: km, state: st}
	x.modShift = x.modIndex("Shift")
	x.modCtrl = x.modIndex("Control")
	x.modAlt = x.modIndex("Mod1")
	x.modSuper = x.modIndex("Mod4")
	return x, nil
}

func (x *XKB) modIndex(name string) uint32 {
	z := append([]byte(name), 0)
	return xkbKeymapModGetIndex(x.keymap, &z[0])
}

// UpdateMask 用 wl_keyboard.modifiers 事件（depressed/latched/locked/group）。
func (x *XKB) UpdateMask(depressed, latched, locked, group uint32) {
	if x == nil || x.state == 0 {
		return
	}
	xkbStateUpdateMask(x.state, depressed, latched, locked, 0, 0, 0, group)
}

// ModActive 判断某个修饰键是否激活。
func (x *XKB) ModActive(idx uint32) bool {
	if x == nil || idx == 0xFFFFFFFF || x.state == 0 {
		return false
	}
	// component=7=XKB_STATE_MODS_EFFECTIVE（depressed|latched|locked）
	return xkbStateModIndexIsActive(x.state, idx, 7) != 0
}

// Shift/Ctrl/Alt/Super 当前态。
func (x *XKB) Shift() bool { return x.ModActive(x.modShift) }
func (x *XKB) Ctrl() bool  { return x.ModActive(x.modCtrl) }
func (x *XKB) Alt() bool   { return x.ModActive(x.modAlt) }
func (x *XKB) Super() bool { return x.ModActive(x.modSuper) }

// KeySym 返回 keycode（evdev，未加偏移）对应的 keysym。
func (x *XKB) KeySym(keycode uint32) uint32 {
	if x == nil || x.state == 0 {
		return 0
	}
	return xkbStateKeyGetOneSym(x.state, keycode+xkbKeycodeOffset)
}

// KeyText 返回 keycode 对应的可打印文本（无则空串）。
func (x *XKB) KeyText(keycode uint32) string {
	if x == nil || x.state == 0 {
		return ""
	}
	var buf [16]byte
	n := xkbStateKeyGetUTF8(x.state, keycode+xkbKeycodeOffset, &buf[0], uint64(len(buf)))
	if n <= 0 {
		return ""
	}
	return string(buf[:n])
}

// ReadKeymapFD 从 wl_keyboard.keymap 的 fd 读 keymap 字符串。
func ReadKeymapFD(fd int, size uint32) (string, error) {
	f := os.NewFile(uintptr(fd), "wl-keymap")
	if f == nil {
		return "", fmt.Errorf("wayland: keymap fd 无效")
	}
	defer f.Close()
	buf := make([]byte, size)
	n, err := f.Read(buf)
	if err != nil && n <= 0 {
		return "", err
	}
	for len(buf) > 0 && buf[len(buf)-1] == 0 {
		buf = buf[:len(buf)-1]
	}
	return string(buf[:n]), nil
}

// ── 规则名/序列化（虚拟键盘 keymap 下发用） ────────────────────────

type xkbRuleNames struct {
	rules, model, layout, variant, options *byte
}

var (
	xkbKeymapNewFromNames func(ctx uintptr, names *xkbRuleNames, flags uint32) uintptr
	xkbKeymapGetAsString  func(keymap uintptr, format uint32) uintptr
)

func xkbLoadExtra() error {
	if err := xkbLoad(); err != nil {
		return err
	}
	// 与 xkbLoad 同一动态库：重复 RegisterLibFunc 幂等风险低（once 外的
	// 静态绑定放在 init 时不现实——延迟到此处用 Dlopen 句柄再注册一次）。
	lib, err := purego.Dlopen("libxkbcommon.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&xkbKeymapNewFromNames, lib, "xkb_keymap_new_from_names")
	purego.RegisterLibFunc(&xkbKeymapGetAsString, lib, "xkb_keymap_get_as_string")
	return nil
}

// cString 读取 NUL 结尾 C 字符串（uintptr→指针只经一次惯用转换）。
func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	up := *(*unsafe.Pointer)(unsafe.Pointer(&p)) // vet 安全惯用写法
	var out []byte
	for i := uintptr(0); ; i++ {
		b := *(*byte)(unsafe.Add(up, i))
		if b == 0 {
			return string(out)
		}
		out = append(out, b)
		if len(out) > 1<<20 {
			return string(out)
		}
	}
}

// KeySymWithShift 返回 Shift 层 keysym（xkb_state 当前 mask 之外，直接用
// get_one_sym 两次调用会依赖状态；这里用 raw keymap：level1 扫描由
// KeyCodeOf 的两次调用近似——先查 level0，再 UpdateMask 模拟 shift）。
func (x *XKB) KeySymWithShift(keycode uint32) uint32 {
	if x == nil || x.state == 0 {
		return 0
	}
	// depressed=ShiftMask(1) 后的 keysym。
	xkbStateUpdateMask(x.state, 1, 0, 0, 0, 0, 0, 0)
	sym := xkbStateKeyGetOneSym(x.state, keycode+xkbKeycodeOffset)
	xkbStateUpdateMask(x.state, 0, 0, 0, 0, 0, 0, 0)
	return sym
}
