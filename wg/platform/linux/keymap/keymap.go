// Package keymap 是 X11 keysym → 引擎语义键码的共享表（X11/Wayland 壳共用）。
package keymap

import "github.com/energye/lcl/wg/input"

// Code 返回两壳共有的功能键 keysym → 语义键码。
//
// 不包含字母键与数字键盘：X11/Wayland 对这些键的历史映射不同
// （X11 走 ASCII 文本通道，Wayland 走键码扩表），由各壳局部补齐，
// 避免共享表改变既有行为。
func Code(ks uint32) (input.KeyCode, bool) {
	switch ks {
	case 0xff0d, 0xff8d:
		return input.CodeEnter, true
	case 0xff08:
		return input.CodeBackspace, true
	case 0xff09, 0xfe20:
		return input.CodeTab, true
	case 0xff1b:
		return input.CodeEscape, true
	case 0xff51:
		return input.CodeLeft, true
	case 0xff52:
		return input.CodeUp, true
	case 0xff53:
		return input.CodeRight, true
	case 0xff54:
		return input.CodeDown, true
	case 0xff50:
		return input.CodeHome, true
	case 0xff57:
		return input.CodeEnd, true
	case 0xff55:
		return input.CodePageUp, true
	case 0xff56:
		return input.CodePageDown, true
	case 0xff63:
		return input.CodeInsert, true
	case 0xffff:
		return input.CodeDelete, true
	case 0xffe1, 0xffe2:
		return input.CodeShift, true
	case 0xffe3, 0xffe4:
		return input.CodeControl, true
	case 0xffe9, 0xffea, 0xff7e:
		return input.CodeAlt, true
	case 0xffeb, 0xffec, 0xffe7, 0xffe8:
		return input.CodeMeta, true
	case 0xffe5:
		return input.CodeCapsLock, true
	}
	if ks >= 0xffbe && ks <= 0xffc9 { // F1..F12
		return input.CodeF1 + input.KeyCode(ks-0xffbe), true
	}
	return input.CodeUnknown, false
}
