//go:build linux

// wg-platformtest 是 Linux 原生壳（X11/Wayland）功能验收工具：
//
//	wg-platformtest -host=x11 -mode=selftest
//	wg-platformtest -host=x11 -mode=states -hold=8s
//	wg-platformtest -host=wayland -mode=clipboard-write -hold=8s
//
// 输出 JSON（stdout 与 -out 文件）：窗口尺寸/Scale/剪贴板/多窗呈现统计。
// 仅用于验收与调试，不是产品组件。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/wayland"
	"github.com/energye/lcl/wg/platform/x11"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var (
	hostFlag = flag.String("host", "x11", "x11|wayland")
	modeFlag = flag.String("mode", "selftest", "selftest|states|multi|clipboard-write|clipboard-read|info")
	holdFlag = flag.Duration("hold", 6*time.Second, "保持时长")
	outFlag  = flag.String("out", "", "结果 JSON 输出文件")
	clipSize = flag.Int("clip-size", 0, "clipboard-write 生成文本字节数（INCR 验收）")
	clipWait = flag.Duration("clip-delay", 300*time.Millisecond, "clipboard-write 写前等待（等输入 serial）")
)

type result struct {
	Host           string    `json:"host"`
	Mode           string    `json:"mode"`
	Scale          float32   `json:"scale"`
	ClientW        int       `json:"clientW"`
	ClientH        int       `json:"clientH"`
	ClipWrite      string    `json:"clipWrite,omitempty"`
	ClipRead       string    `json:"clipRead,omitempty"`
	ClipLen        int       `json:"clipLen,omitempty"`
	ClipOK         bool      `json:"clipOK"`
	SecondW        int       `json:"secondW,omitempty"`
	SecondH        int       `json:"secondH,omitempty"`
	SecondPaint    int       `json:"secondPaint,omitempty"`
	MultiOK        bool      `json:"multiOK"`
	Scales         []float32 `json:"scales,omitempty"`
	Typed          string    `json:"typed,omitempty"`
	InputHit       bool      `json:"inputHit,omitempty"`
	NonWhite       int       `json:"nonWhite,omitempty"`
	Sampled        int       `json:"sampled,omitempty"`
	Painted        int       `json:"painted,omitempty"`
	PaintUs        int64     `json:"paintUs,omitempty"`
	SchedFrames    int       `json:"schedFrames,omitempty"`
	SchedPresents  int       `json:"schedPresents,omitempty"`
	SchedRequested int       `json:"schedRequested,omitempty"`
	Animating      bool      `json:"animating,omitempty"`
	Resizes        int       `json:"resizes,omitempty"`
	ResizeFires    int       `json:"resizeFires,omitempty"`
	FinalW         int       `json:"finalW,omitempty"`
	FinalH         int       `json:"finalH,omitempty"`
	RenderUs       int64     `json:"renderUs,omitempty"`
	RenderMaxUs    int64     `json:"renderMaxUs,omitempty"`
	RenderOver     int       `json:"renderOverBudget,omitempty"`
	RenderPreUs    int64     `json:"renderPreUs,omitempty"`
	RenderClearUs  int64     `json:"renderClearUs,omitempty"`
	RenderRastUs   int64     `json:"renderRasterUs,omitempty"`
	RenderTextUs   int64     `json:"renderTextUs,omitempty"`
	Clicks         []string  `json:"clicks,omitempty"`
	Error          string    `json:"error,omitempty"`
}

var (
	resMu sync.Mutex
	res   result
)

// preview 截断长文本（JSON 报告只留证据前缀）。
func preview(s string) string {
	if len(s) <= 64 {
		return s
	}
	return s[:64] + "…"
}

func note(fn func(*result)) {
	resMu.Lock()
	fn(&res)
	resMu.Unlock()
}

func finish(code int) {
	resMu.Lock()
	b, _ := json.MarshalIndent(res, "", "  ")
	resMu.Unlock()
	fmt.Println(string(b))
	if *outFlag != "" {
		_ = os.WriteFile(*outFlag, b, 0o644)
	}
	os.Exit(code)
}

type probeWidget struct {
	ui.Base
	title  string
	clicks *[]string
	mu     *sync.Mutex
}

func (p *probeWidget) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 8)
	lay := text.LayoutText("wg-platformtest · "+p.title, text.DefaultFont(16), text.Options{})
	col.Add(scene.Text(scene.TextSpec{Src: "wg-platformtest · " + p.title, Layout: lay, Color: th.Color.Text}))
	// 输入框放在最上：外部注入键入验证 XKB/重复/IME 通道。
	inp := widgets.NewInput("type-here")
	inp.Width = 260
	inp.OnChanged = func(v string) {
		note(func(r *result) { r.Typed = preview(v) })
	}
	inp.OnPointerDown = func() {
		note(func(r *result) { r.InputHit = true })
	}
	col.Add(inp.Build(ctx))
	// 多枚整宽按钮铺满上半部：外部注入任意点击都有明确落点日志，
	// 用于多窗事件路由验收（不是产品组件）。
	for i := 0; i < 6; i++ {
		btn := widgets.NewButton(fmt.Sprintf("hit-%d", i))
		btn.Block = true
		btn.OnClick = func() {
			p.mu.Lock()
			*p.clicks = append(*p.clicks, p.title)
			p.mu.Unlock()
			note(func(r *result) { r.Clicks = append(r.Clicks, p.title) })
		}
		col.Add(btn.Build(ctx))
	}
	return col
}

func main() {
	flag.Parse()
	res.Host = *hostFlag
	res.Mode = *modeFlag

	var app platform.App
	switch *hostFlag {
	case "wayland":
		app = wayland.NewApp()
	default:
		app = x11.NewApp()
	}
	win, err := app.NewWindow(platform.Spec{
		Title: "wg-platformtest-main", Width: 800, Height: 600,
		MinWidth: 400, MinHeight: 300,
	})
	if err != nil {
		res.Error = "NewWindow: " + err.Error()
		finish(1)
	}
	c := wg.NewContainer(win, wg.DefaultOptions())
	clicks := []string{}
	var clickMu sync.Mutex
	c.MountWidget(&probeWidget{title: "main", clicks: &clicks, mu: &clickMu})
	win.Show()
	go func() {
		time.Sleep(300 * time.Millisecond)
		win.Post(func() { win.Focus() })
	}()

	note(func(r *result) {
		r.Scale = win.Scale()
		cs := win.ClientSize()
		r.ClientW, r.ClientH = int(cs.W), int(cs.H)
	})

	switch *modeFlag {
	case "selftest":
		go runSelftest(app, win)
	case "states":
		go runStates(win)
	case "minimize":
		go func() {
			time.Sleep(600 * time.Millisecond)
			if sc, ok := win.(platform.WindowStateController); ok {
				win.Post(func() { sc.SetWindowState(platform.WindowStateMinimized) })
			}
			time.Sleep(*holdFlag)
			win.Post(func() { win.Close() })
		}()
	case "multi":
		go runMulti(app, win)
	case "clipboard-write":
		go func() {
			time.Sleep(*clipWait)
			text := fmt.Sprintf("wg-clipboard-probe-%d", time.Now().UnixNano())
			if *clipSize > 0 {
				b := make([]byte, *clipSize)
				for i := range b {
					b[i] = byte('A' + i%26)
				}
				copy(b, text)
				text = string(b)
			}
			win.Post(func() {
				cb := win.Services().Clipboard()
				if cb == nil {
					note(func(r *result) { r.Error = "Clipboard()=nil" })
					finish(1)
				}
				cb.WriteText(text)
				note(func(r *result) { r.ClipLen = len(text); r.ClipWrite = preview(text) })
			})
			time.Sleep(*holdFlag)
			win.Close()
		}()
	case "clipboard-read":
		go func() {
			time.Sleep(*holdFlag)
			win.Post(func() {
				cb := win.Services().Clipboard()
				if cb == nil {
					note(func(r *result) { r.Error = "Clipboard()=nil" })
					finish(1)
				}
				s, ok := cb.ReadText()
				note(func(r *result) { r.ClipOK, r.ClipLen = ok, len(s); r.ClipRead = preview(s) })
				win.Close()
			})
		}()
	case "pixels":
		go func() {
			time.Sleep(700 * time.Millisecond)
			win.InvokeSync(func() {
				if pp, ok := win.(platform.PixelProbe); ok {
					nw, sampled, _, _, ok2 := pp.WindowPixelStats(8)
					note(func(r *result) {
						r.NonWhite, r.Sampled = nw, sampled
						if !ok2 {
							r.Error = "PixelProbe 不可用"
						}
					})
				} else {
					note(func(r *result) { r.Error = "壳不支持 PixelProbe" })
				}
			})
			win.Post(func() { win.Close() })
		}()
	case "stats":
		go func() {
			// 采样窗内每次渲染耗时：拖动 resize 期间每帧变化，
			// 只看 hold 末尾的 LastRenderCost 会读到空闲帧（微秒级）。
			end := time.Now().Add(*holdFlag)
			var maxUs int64
			over := 0
			prev := int64(-1)
			var preUs, clearUs, rastUs, textUs int64
			for time.Now().Before(end) {
				us := int64(c.LastRenderCost() / time.Microsecond)
				if us != prev {
					prev = us
					if us > maxUs {
						maxUs = us
						pre, cl, ra, tx := c.LastFrameBreakdown()
						preUs, clearUs, rastUs, textUs = int64(pre/time.Microsecond), int64(cl/time.Microsecond), int64(ra/time.Microsecond), int64(tx/time.Microsecond)
					}
					if us > 16667 {
						over++
					}
				}
				time.Sleep(5 * time.Millisecond)
			}
			win.InvokeSync(func() {
				ps := c.PresentStats()
				ss := frame.SchedStats{}
				if s := c.Scheduler(); s != nil {
					ss = s.Stats()
				}
				note(func(r *result) {
					r.Painted = ps.Painted
					r.PaintUs = int64(ps.LastPaintCost / time.Microsecond)
					r.SchedFrames = ss.Frames
					r.SchedPresents = ss.Presents
					r.SchedRequested = ss.Requested
					r.Animating = c.Animating()
					r.Resizes = ss.Resizes
					r.ResizeFires = ss.ResizeFires
					r.RenderUs = int64(c.LastRenderCost() / time.Microsecond)
					r.RenderMaxUs = maxUs
					r.RenderOver = over
					r.RenderPreUs, r.RenderClearUs, r.RenderRastUs, r.RenderTextUs = preUs, clearUs, rastUs, textUs
				})
			})
			win.Post(func() { win.Close() })
		}()
	case "info":
		go func() {
			// 采样窗口 Scale 变化（外部改 Xft.dpi / 输出 scale 的运行时验证）。
			end := time.Now().Add(*holdFlag)
			last := float32(-1)
			for time.Now().Before(end) {
				var sc float32
				var cw, ch int
				win.InvokeSync(func() {
					sc = win.Scale()
					cs := win.ClientSize()
					cw, ch = int(cs.W), int(cs.H)
				})
				if sc != last {
					last = sc
					note(func(r *result) { r.Scales = append(r.Scales, sc); r.ClientW, r.ClientH, r.Scale = cw, ch, sc })
				}
				time.Sleep(400 * time.Millisecond)
			}
			win.Post(func() { win.Close() })
		}()
	}

	if err := c.Run(); err != nil {
		note(func(r *result) { r.Error = "Run: " + err.Error() })
		finish(1)
	}
	if cs := win.ClientSize(); cs.W > 0 {
		note(func(r *result) { r.FinalW, r.FinalH = int(cs.W), int(cs.H) })
	}
	resMu.Lock()
	bad := res.Error != ""
	resMu.Unlock()
	if bad {
		finish(1)
	}
	finish(0)
}

func runSelftest(app platform.App, win platform.Window) {
	time.Sleep(500 * time.Millisecond)
	fail := func(msg string) {
		note(func(r *result) { r.Error = msg })
		win.Post(func() { win.Close() })
	}
	win.Post(func() {
		cs := win.ClientSize()
		note(func(r *result) { r.ClientW, r.ClientH, r.Scale = int(cs.W), int(cs.H), win.Scale() })
		cb := win.Services().Clipboard()
		if cb == nil {
			fail("Clipboard()=nil")
			return
		}
		text := fmt.Sprintf("wg-clipboard-selftest-%d", time.Now().UnixNano())
		cb.WriteText(text)
		got, ok := cb.ReadText()
		note(func(r *result) { r.ClipWrite, r.ClipRead, r.ClipOK = preview(text), preview(got), ok && got == text })
		if !ok || got != text {
			fail("clipboard roundtrip 失败")
			return
		}
		// 多窗：副窗独立装配/呈现，关闭副窗不退出主循环。
		w2, err := app.NewWindow(platform.Spec{Title: "wg-platformtest-second", Width: 420, Height: 320})
		if err != nil {
			fail("NewWindow(second): " + err.Error())
			return
		}
		c2 := wg.NewContainer(w2, wg.DefaultOptions())
		clicks2 := []string{}
		var mu2 sync.Mutex
		c2.MountWidget(&probeWidget{title: "second", clicks: &clicks2, mu: &mu2})
		if err := c2.Start(); err != nil {
			fail("second Start: " + err.Error())
			return
		}
		w2.Show()
		time.AfterFunc(900*time.Millisecond, func() {
			win.Post(func() {
				cs2 := w2.ClientSize()
				painted := 0
				if p := w2.Presenter(); p != nil {
					painted = p.Stats().Painted
				}
				note(func(r *result) {
					r.SecondW, r.SecondH, r.SecondPaint = int(cs2.W), int(cs2.H), painted
					r.MultiOK = painted > 0
				})
				w2.Close()
				time.AfterFunc(300*time.Millisecond, func() {
					win.Post(func() { win.Close() })
				})
			})
		})
	})
	// 运行期兜底：任何一步卡住也在 hold+5s 后退出（超时视为失败）。
	time.Sleep(*holdFlag + 5*time.Second)
	win.Post(func() { win.Close() })
}

func runStates(win platform.Window) {
	sc, ok := win.(platform.WindowStateController)
	if !ok {
		note(func(r *result) { r.Error = "壳不支持 WindowStateController" })
		win.Post(func() { win.Close() })
		return
	}
	time.Sleep(400 * time.Millisecond)
	win.Post(func() { sc.SetWindowState(platform.WindowStateMaximized) })
	time.Sleep(1500 * time.Millisecond)
	win.Post(func() { sc.SetWindowState(platform.WindowStateFullscreen) })
	time.Sleep(1500 * time.Millisecond)
	win.Post(func() { sc.SetWindowState(platform.WindowStateNormal) })
	time.Sleep(*holdFlag)
	win.Post(func() { win.Close() })
}

func runMulti(app platform.App, main platform.Window) {
	time.Sleep(400 * time.Millisecond)
	main.Post(func() {
		w2, err := app.NewWindow(platform.Spec{Title: "wg-platformtest-second", Width: 420, Height: 320})
		if err != nil {
			note(func(r *result) { r.Error = "NewWindow(second): " + err.Error() })
			main.Close()
			return
		}
		c2 := wg.NewContainer(w2, wg.DefaultOptions())
		clicks2 := []string{}
		var mu2 sync.Mutex
		c2.MountWidget(&probeWidget{title: "second", clicks: &clicks2, mu: &mu2})
		if err := c2.Start(); err != nil {
			note(func(r *result) { r.Error = "second Start: " + err.Error() })
			main.Close()
			return
		}
		w2.Show()
	})
	time.Sleep(*holdFlag)
	main.Post(func() { main.Close() })
}
