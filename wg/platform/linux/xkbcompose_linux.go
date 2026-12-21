//go:build linux

package linux

// libxkbcommon 的 Compose（死键/组合序列）最小适配。
//
// 与 GTK3/Qt5 同源：xkb_compose_table_new_from_locale 读取系统
// Compose 数据（/usr/share/X11/locale），xkb_compose_state 逐 keysym
// 推进。X11 壳（核心键码 + XKB 键映射）与 Wayland 壳（xkbcommon state）
// 共用本适配，保证死键行为一致。

import (
	"os"
	"sync"

	"github.com/ebitengine/purego"
)

// Compose 状态（xkb_compose_status）。
const (
	ComposeNothing   = 0
	ComposeComposing = 1
	ComposeComposed  = 2
	ComposeCancelled = 3
)

var (
	xkbCOnce sync.Once
	xkbCErr  error

	xkbCContextNew  func(flags uint32) uintptr
	xkbCTableNew    func(ctx uintptr, locale *byte, flags uint32) uintptr
	xkbCStateNew    func(table uintptr, flags uint32) uintptr
	xkbCStateFeed   func(state uintptr, keysym uint32) int32
	xkbCStateStatus func(state uintptr) int32
	xkbCStateUTF8   func(state uintptr, buf *byte, size uint64) int32
	xkbCStateReset  func(state uintptr)
	xkbKeysymUTF8   func(keysym uint32, buf *byte, size uint64) int32
)

func xkbComposeLoad() error {
	xkbCOnce.Do(func() {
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
			xkbCErr = lastErr
			return
		}
		purego.RegisterLibFunc(&xkbCContextNew, lib, "xkb_context_new")
		purego.RegisterLibFunc(&xkbCTableNew, lib, "xkb_compose_table_new_from_locale")
		purego.RegisterLibFunc(&xkbCStateNew, lib, "xkb_compose_state_new")
		purego.RegisterLibFunc(&xkbCStateFeed, lib, "xkb_compose_state_feed")
		purego.RegisterLibFunc(&xkbCStateStatus, lib, "xkb_compose_state_get_status")
		purego.RegisterLibFunc(&xkbCStateUTF8, lib, "xkb_compose_state_get_utf8")
		purego.RegisterLibFunc(&xkbCStateReset, lib, "xkb_compose_state_reset")
		purego.RegisterLibFunc(&xkbKeysymUTF8, lib, "xkb_keysym_to_utf8")
	})
	return xkbCErr
}

// Compose 是一个组合序列状态机。
type Compose struct {
	state uintptr
	on    bool
}

// Active 报告是否处于死键/组合序列中。
func (c *Compose) Active() bool { return c != nil && c.on }

// NewCompose 按当前 locale 建组合表；不可用时返回 nil（调用方退回单键文本）。
func NewCompose() *Compose {
	if err := xkbComposeLoad(); err != nil {
		return nil
	}
	ctx := xkbCContextNew(0)
	if ctx == 0 {
		return nil
	}
	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LC_CTYPE")
	}
	if locale == "" {
		locale = os.Getenv("LANG")
	}
	if locale == "" {
		locale = "C"
	}
	// en_US.UTF-8：去掉编码后缀后 xkbcommon 会按 locale 目录解析。
	loc := append([]byte(locale), 0)
	table := xkbCTableNew(ctx, &loc[0], 0)
	if table == 0 {
		return nil
	}
	st := xkbCStateNew(table, 0)
	if st == 0 {
		return nil
	}
	return &Compose{state: st}
}

// Feed 推进组合状态。返回 (status, text)：
//   - ComposeComposing：已进入死键序列，调用方吞掉该键（不产文本）；
//   - ComposeComposed：序列完成，text 是组合结果；
//   - ComposeCancelled：无效序列，状态已复位，调用方应按普通键处理；
//   - ComposeNothing：普通键，调用方按单键文本处理。
func (c *Compose) Feed(keysym uint32) (int, string) {
	if c == nil || c.state == 0 {
		return ComposeNothing, ""
	}
	st := int(xkbCStateFeed(c.state, keysym)) // 返回值=是否消费，状态需另查
	_ = st
	status := int(xkbCStateStatus(c.state))
	switch status {
	case ComposeComposing:
		c.on = true
		return ComposeComposing, ""
	case ComposeComposed:
		c.on = false
		return ComposeComposed, c.text()
	case ComposeCancelled:
		c.on = false
		xkbCStateReset(c.state)
		return ComposeCancelled, ""
	default:
		c.on = false
		return ComposeNothing, ""
	}
}

// Reset 清空组合状态（失焦/窗口切换）。
func (c *Compose) Reset() {
	if c != nil && c.state != 0 {
		c.on = false
		xkbCStateReset(c.state)
	}
}

func (c *Compose) text() string {
	var buf [64]byte
	n := xkbCStateUTF8(c.state, &buf[0], uint64(len(buf)))
	if n <= 0 {
		return ""
	}
	return trimNUL(buf[:n])
}

// trimNUL 去掉 libxkbcommon "含结尾 NUL 的字节数" 语义带来的尾部 0。
func trimNUL(b []byte) string {
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return string(b)
}

// KeysymText 把 keysym 转 UTF-8 文本（Unicode keysym/可打印 Latin 等）。
// 返回空串表示该 keysym 不产文本。
func KeysymText(keysym uint32) string {
	if err := xkbComposeLoad(); err != nil || xkbKeysymUTF8 == nil {
		return fallbackKeysymText(keysym)
	}
	var buf [16]byte
	n := xkbKeysymUTF8(keysym, &buf[0], uint64(len(buf)))
	if n > 0 {
		return trimNUL(buf[:n])
	}
	return ""
}

// fallbackKeysymText 在 libxkbcommon 不可用时覆盖 Unicode/ASCII/Latin-1。
func fallbackKeysymText(ks uint32) string {
	if ks&0xff000000 == 0x01000000 {
		r := rune(ks & 0x00ffffff)
		if r > 0 && r <= 0x10ffff {
			return string(r)
		}
	}
	if (ks >= 0x20 && ks <= 0x7e) || (ks >= 0xa0 && ks <= 0xff) {
		return string(rune(ks))
	}
	return ""
}
