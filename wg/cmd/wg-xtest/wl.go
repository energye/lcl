//go:build linux && wgxtest

package main

// wg-xtest 的 Wayland 模式：经 wlroots 虚拟输入协议注入（无 root/uinput），
// 截图走 grim（合成器侧整屏真值）。用于 headless/嵌套合成器自动化验收。

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/energye/lcl/wg/platform/wayland"
)

func runWayland(steps []step, extentW, extentH int) error {
	c, err := wayland.Dial()
	if err != nil {
		return err
	}
	defer c.Close()
	vi, err := wayland.NewVirtualInput(c)
	if err != nil {
		return err
	}
	if err := vi.SetKeymapFromXKB(); err != nil {
		return err
	}
	if err := vi.Commit(); err != nil {
		return err
	}
	fmt.Printf("wg-xtest(wl): virtual input ready extent=%dx%d\n", extentW, extentH)

	pressed := map[uint8]bool{}
	flush := func() error { return vi.Commit() }

	for _, st := range steps {
		switch st.kind {
		case "find":
			fmt.Println("wg-xtest(wl): find 不支持（Wayland 无窗口枚举），capture 为整屏")
		case "capture":
			cmd := exec.Command("grim", st.arg)
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("grim: %v %s", err, out)
			}
			fmt.Printf("wg-xtest(wl): capture -> %s\n", st.arg)
		case "query":
			fmt.Println("wg-xtest(wl): query 不支持（虚拟指针无回读）")
		case "move":
			var x, y int
			if _, err := fmt.Sscanf(st.arg, "%d,%d", &x, &y); err != nil {
				return err
			}
			if err := vi.MoveAbs(x, y, extentW, extentH); err != nil {
				return err
			}
		case "click", "press", "release":
			var n int
			if _, err := fmt.Sscanf(st.arg, "%d", &n); err != nil {
				return err
			}
			code, err := evdevButton(n)
			if err != nil {
				return err
			}
			switch st.kind {
			case "click":
				if err := vi.Button(code, true); err != nil {
					return err
				}
				if err := vi.Button(code, false); err != nil {
					return err
				}
			case "press":
				pressed[uint8(n)] = true
				if err := vi.Button(code, true); err != nil {
					return err
				}
			case "release":
				delete(pressed, uint8(n))
				if err := vi.Button(code, false); err != nil {
					return err
				}
			}
		case "wheel":
			var n int
			if _, err := fmt.Sscanf(st.arg, "%d", &n); err != nil {
				return err
			}
			// CLI 口径与 X11 模式一致：正数=向上滚；wl axis 正=向下 → 取反。
			if err := vi.Wheel(-n); err != nil {
				return err
			}
		case "key", "keydown", "keyup":
			ks, err := parseKeySym(st.arg)
			if err != nil {
				return err
			}
			code, ok := vi.KeyCodeOf(ks)
			if !ok {
				return fmt.Errorf("keysym %#x 无键码映射", ks)
			}
			switch st.kind {
			case "key":
				if err := vi.Key(code, true); err != nil {
					return err
				}
				if err := vi.Key(code, false); err != nil {
					return err
				}
			case "keydown":
				if err := vi.Key(code, true); err != nil {
					return err
				}
			case "keyup":
				if err := vi.Key(code, false); err != nil {
					return err
				}
			}
		case "type":
			for _, r := range st.arg {
				ks := runeKeySym(r)
				if ks == 0 {
					return fmt.Errorf("字符 %q 无 keysym 映射", r)
				}
				code, ok := vi.KeyCodeOf(ks)
				if !ok {
					return fmt.Errorf("字符 %q 无键码映射", r)
				}
				if err := vi.Key(code, true); err != nil {
					return err
				}
				if err := vi.Key(code, false); err != nil {
					return err
				}
			}
		case "sleep":
			var ms int
			if _, err := fmt.Sscanf(st.arg, "%d", &ms); err != nil {
				return err
			}
			if err := sleepMS(ms); err != nil {
				return err
			}
		default:
			return fmt.Errorf("未知步骤 %q", st.kind)
		}
		if err := flush(); err != nil {
			return err
		}
	}
	fmt.Printf("wg-xtest(wl): %d steps ok\n", len(steps))
	return nil
}

// evdevButton 把 X11 风格的 1/2/3 映射到 evdev 码。
func evdevButton(n int) (uint32, error) {
	switch n {
	case 1:
		return 0x110, nil // BTN_LEFT
	case 2:
		return 0x112, nil // BTN_MIDDLE
	case 3:
		return 0x111, nil // BTN_RIGHT
	}
	return 0, fmt.Errorf("按钮 %d 不支持（1=左 2=中 3=右）", n)
}

func wlEnv() bool { return os.Getenv("WAYLAND_DISPLAY") != "" }
