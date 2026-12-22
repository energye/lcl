//go:build linux && wgxtest

// wg-xtest 是 X11 XTEST 输入注入工具（Linux 壳验收专用；与壳共用同一条
// 纯 Go 协议栈）。
//
//	wg-xtest -display :99 -move 100,80 -click 1 -sleep 100 -wheel -1 -type "hello"
//
// 步骤参数按命令行出现顺序执行；-key 取 X keysym 名称（Return/space/a 等）。
// 仅用于自动化验收与调试，不是产品组件。
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"time"

	"github.com/energye/lcl/wg/platform/x11"
)

// 截图/找窗目标（-find 设置，-capture 使用）。
var target uint32

func sleepMS(ms int) error {
	if ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
	return nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// windowTitle 读取窗口标题（_NET_WM_NAME UTF8 优先，WM_NAME 兜底）。
func windowTitle(c *x11.Conn, win uint32) string {
	netName, err := c.InternAtom("_NET_WM_NAME", false)
	if err != nil {
		return ""
	}
	if data, typ, err := c.GetProperty(win, netName, 0, 4096); err == nil && typ != 0 {
		return strings.TrimRight(string(data), "\x00")
	}
	return ""
}

// closeWindow 向目标窗口发送 WM_DELETE_WINDOW（验证关窗协议链路）。
func closeWindow(c *x11.Conn) error {
	if target == 0 {
		return fmt.Errorf("未找到目标窗口（先 -find）")
	}
	if err := c.SendWMDelete(target); err != nil {
		return err
	}
	return c.Sync()
}

// findWindow 从根窗口递归查找标题包含 sub 的窗口。
func findWindow(c *x11.Conn, sub string) uint32 {
	root := c.Setup().Root
	var walk func(win uint32, depth int) uint32
	walk = func(win uint32, depth int) uint32 {
		if depth > 6 {
			return 0
		}
		if t := windowTitle(c, win); t != "" && strings.Contains(t, sub) {
			if _, _, w, h, err := c.GetGeometry(win); err == nil && w > 1 && h > 1 {
				return win
			}
		}
		_, _, children, err := c.QueryTree(win)
		if err != nil {
			return 0
		}
		for _, ch := range children {
			if got := walk(ch, depth+1); got != 0 {
				return got
			}
		}
		return 0
	}
	return walk(root, 0)
}

// captureWindow 把目标窗口客户区读回并编码 PNG（BGRX→NRGBA）。
func captureWindow(c *x11.Conn, path string) error {
	if target == 0 {
		return fmt.Errorf("未找到目标窗口（先 -find）")
	}
	_, _, w, h, err := c.GetGeometry(target)
	if err != nil {
		return err
	}
	if w == 0 || h == 0 {
		return fmt.Errorf("目标窗口尺寸为 0")
	}
	img, err := c.GetImage(target, 0, 0, w, h)
	if err != nil {
		return err
	}
	out := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	for y := 0; y < int(h); y++ {
		for x := 0; x < int(w); x++ {
			o := (y*int(w) + x) * 4
			d := y*out.Stride + x*4
			out.Pix[d+0] = img[o+2]
			out.Pix[d+1] = img[o+1]
			out.Pix[d+2] = img[o+0]
			out.Pix[d+3] = 0xFF
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, out); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

type step struct {
	kind string
	arg  string
}

// multiFlag 收集按出现顺序的步骤参数（flag 名即步骤类型）。
type multiFlag struct {
	name  string
	steps *[]step
}

func (m multiFlag) String() string { return "" }

func (m multiFlag) Set(v string) error {
	arg := ""
	if i := strings.IndexByte(v, '='); i >= 0 {
		_, arg = v[:i], v[i+1:]
	} else {
		arg = v
	}
	*m.steps = append(*m.steps, step{kind: m.name, arg: arg})
	return nil
}

func main() {
	display := flag.String("display", os.Getenv("DISPLAY"), "X 显示（如 :99）")
	wl := flag.Bool("wl", false, "Wayland 模式（虚拟输入 + grim 截图；WAYLAND_DISPLAY 环境）")
	extent := flag.String("extent", "1280x1024", "Wayland 模式逻辑屏尺寸（绝对坐标归一）")
	var steps []step
	for _, name := range []string{"find", "capture", "close", "query", "move", "click", "press", "release", "wheel", "key", "keydown", "keyup", "type", "sleep", "resize", "resizeloop"} {
		flag.Var(multiFlag{name: name, steps: &steps}, name, name+" 步骤")
	}
	flag.Parse()
	if *wl {
		var ew, eh int
		if _, err := fmt.Sscanf(*extent, "%dx%d", &ew, &eh); err != nil || ew <= 0 || eh <= 0 {
			fmt.Fprintln(os.Stderr, "wg-xtest: -extent 需要 WxH")
			os.Exit(2)
		}
		if err := runWayland(steps, ew, eh); err != nil {
			fmt.Fprintln(os.Stderr, "wg-xtest:", err)
			os.Exit(1)
		}
		return
	}
	if *display == "" {
		*display = ":0"
	}
	c, err := x11.Dial(*display)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wg-xtest:", err)
		os.Exit(1)
	}
	defer c.Close()
	if err := c.InitXTEST(); err != nil {
		fmt.Fprintln(os.Stderr, "wg-xtest:", err)
		os.Exit(1)
	}
	for _, st := range steps {
		if err := runStep(c, st); err != nil {
			fmt.Fprintf(os.Stderr, "wg-xtest %s=%s: %v\n", st.kind, st.arg, err)
			os.Exit(1)
		}
	}
	_ = c.Sync()
	fmt.Printf("wg-xtest: %d steps ok\n", len(steps))
	if err := c.AsyncError(); err != nil {
		fmt.Println("wg-xtest: 异步错误:", err)
	}
}

func runStep(c *x11.Conn, st step) error {
	switch st.kind {
	case "find":
		target = findWindow(c, st.arg)
		if target == 0 {
			return fmt.Errorf("没找到标题包含 %q 的窗口", st.arg)
		}
		fmt.Printf("wg-xtest: target window=%#x\n", target)
		return nil
	case "capture":
		if err := captureWindow(c, st.arg); err != nil {
			return err
		}
		fmt.Printf("wg-xtest: capture -> %s\n", st.arg)
		return nil
	case "move":
		var x, y int
		if _, err := fmt.Sscanf(st.arg, "%d,%d", &x, &y); err != nil {
			return err
		}
		return c.XTestMove(int16(x), int16(y))
	case "click":
		btn, err := parseByte(st.arg)
		if err != nil {
			return err
		}
		if err := c.XTestButton(btn, true); err != nil {
			return err
		}
		return c.XTestButton(btn, false)
	case "press":
		btn, err := parseByte(st.arg)
		if err != nil {
			return err
		}
		return c.XTestButton(btn, true)
	case "release":
		btn, err := parseByte(st.arg)
		if err != nil {
			return err
		}
		return c.XTestButton(btn, false)
	case "wheel":
		var n int
		if _, err := fmt.Sscanf(st.arg, "%d", &n); err != nil {
			return err
		}
		dir := 1
		if n < 0 {
			dir = -1
		}
		for i := 0; i < abs(n); i++ {
			if err := c.XTestWheel(dir); err != nil {
				return err
			}
		}
		return nil
	case "key":
		ks, err := parseKeySym(st.arg)
		if err != nil {
			return err
		}
		if err := c.XTestKey(ks, true); err != nil {
			return err
		}
		return c.XTestKey(ks, false)
	case "keydown":
		ks, err := parseKeySym(st.arg)
		if err != nil {
			return err
		}
		return c.XTestKey(ks, true)
	case "keyup":
		ks, err := parseKeySym(st.arg)
		if err != nil {
			return err
		}
		return c.XTestKey(ks, false)
	case "type":
		for _, r := range st.arg {
			ks := runeKeySym(r)
			if ks == 0 {
				return fmt.Errorf("字符 %q 无 keysym 映射", r)
			}
			if err := c.XTestKey(ks, true); err != nil {
				return err
			}
			if err := c.XTestKey(ks, false); err != nil {
				return err
			}
		}
		return nil
	case "resize":
		var w, h int
		if _, err := fmt.Sscanf(st.arg, "%dx%d", &w, &h); err != nil {
			return fmt.Errorf("resize 参数应为 WxH: %q", st.arg)
		}
		if target == 0 {
			return fmt.Errorf("未找到目标窗口（先 -find）")
		}
		if err := c.ConfigureWindow(target, uint16(w), uint16(h)); err != nil {
			return err
		}
		return c.Sync()
	case "resizeloop":
		var w0, h0, step, n, delay int
		if _, err := fmt.Sscanf(st.arg, "%d,%d,%d,%d,%d", &w0, &h0, &step, &n, &delay); err != nil {
			return fmt.Errorf("resizeloop 参数应为 w0,h0,step,n,delayMs: %q", st.arg)
		}
		if target == 0 {
			return fmt.Errorf("未找到目标窗口（先 -find）")
		}
		for i := 0; i < n; i++ {
			w, h := w0+i*step, h0+i*step/2
			if err := c.ConfigureWindow(target, uint16(w), uint16(h)); err != nil {
				return err
			}
			if err := c.Sync(); err != nil {
				return err
			}
			if delay > 0 {
				time.Sleep(time.Duration(delay) * time.Millisecond)
			}
		}
		return nil
	case "close":
		if err := closeWindow(c); err != nil {
			return err
		}
		fmt.Println("wg-xtest: WM_DELETE sent")
		return nil
	case "query":
		x, y, err := c.QueryPointer(c.Setup().Root)
		if err != nil {
			return err
		}
		fmt.Printf("wg-xtest: pointer at %d,%d\n", x, y)
		return nil
	case "sleep":
		var ms int
		if _, err := fmt.Sscanf(st.arg, "%d", &ms); err != nil {
			return err
		}
		return sleepMS(ms)
	}
	return fmt.Errorf("未知步骤 %q", st.kind)
}

func parseByte(s string) (uint8, error) {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0, err
	}
	if n < 1 || n > 255 {
		return 0, fmt.Errorf("按钮号 %d 越界", n)
	}
	return uint8(n), nil
}

// parseKeySym 把常用名/单字符映射为 keysym。
func parseKeySym(s string) (uint32, error) {
	if len(s) == 1 {
		if ks := runeKeySym(rune(s[0])); ks != 0 {
			return ks, nil
		}
	}
	switch s {
	case "Return", "Enter":
		return 0xff0d, nil
	case "space":
		return 0x20, nil
	case "Tab":
		return 0xff09, nil
	case "Escape":
		return 0xff1b, nil
	case "BackSpace":
		return 0xff08, nil
	case "Delete":
		return 0xffff, nil
	case "Left":
		return 0xff51, nil
	case "Up":
		return 0xff52, nil
	case "Right":
		return 0xff53, nil
	case "Down":
		return 0xff54, nil
	case "Home":
		return 0xff50, nil
	case "End":
		return 0xff57, nil
	case "Page_Up":
		return 0xff55, nil
	case "Page_Down":
		return 0xff56, nil
	case "Shift_L":
		return 0xffe1, nil
	case "Control_L":
		return 0xffe3, nil
	case "Alt_L":
		return 0xffe9, nil
	case "Super_L":
		return 0xffeb, nil
	case "Caps_Lock":
		return 0xffe5, nil
	case "dead_acute":
		return 0xfe51, nil
	case "dead_grave":
		return 0xfe50, nil
	case "Multi_key":
		return 0xff20, nil
	case "ISO_Level3_Shift":
		return 0xfe03, nil
	}
	return 0, fmt.Errorf("未知 keysym %q", s)
}

// runeKeySym 把 ASCII 可打印字符映射为 keysym（Latin-1 区即码点）。
func runeKeySym(r rune) uint32 {
	if r >= 0x20 && r <= 0x7e {
		return uint32(r)
	}
	return 0
}
