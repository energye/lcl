// Package launcher 是 examples/<feature>/main.go 的共享运行器。
//
// M7 起每个功能一个独立 main 包（package main，单独 go run），窗口自举、
// 真窗截图自检（--shot）、headless 自检（--selfcheck）、元数据导出（--meta）
// 都在这里统一实现，各功能 main 只组装 doc.Meta 并调用 Main。
//
//	launcher.Main(meta)               # 交互浏览（真窗，缺省 win32 壳）
//	go run ./wg/examples/button --shot=out.png    # 真窗出图自检
//	go run ./wg/examples/button --selfcheck       # headless 像素/降级判定（供 go test 枚举）
//	go run ./wg/examples/button --meta            # 打印功能元数据 JSON
//
// 窗口壳选择（--host=lcl|win32|headless，缺省 win32；--host=lcl 逃生）：
// 显式注入 > --host/环境变量 > 平台默认（platform/default）。LCL 壳走
// lclhost.Wrap(form)，Win32 壳走 platform/win32 的 App.NewWindow。
//
// 依赖说明（C17）：examples 规则已放行组合根（wg.Container）、host、
// platform 与 lcl，本包是 examples 层里唯一被允许触碰它们的封装；
// 功能 main 不得绕过这里直接创建窗口。
package launcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/energye/lcl/lcl"
	"github.com/energye/lcl/types"
	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/audit"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/lcl"
	"github.com/energye/lcl/wg/platform/windows"
)

// 默认窗口尺寸（--width/--height 可覆盖）。
const (
	defaultW = 1080
	// defaultH 1100：4 卡 demo 页总高常超 760 视口的滚动上限，页尾卡
	// 底部元素在 ensureVisible 40 次滚动后仍不可达（pagination/simple
	// 轮反复踩）。1100 让内容高 ~1400px 的滚动上限覆盖页尾卡。
	// --height 可覆盖。
	defaultH = 1100
)

type options struct {
	shot      string
	selfcheck bool
	audit     bool
	auditMode string
	meta      bool
	theme     string // "dark" / "light"（缺省 light；audit/selfcheck 恒 light）
	host      string // 窗口壳："lcl" / "win32"（缺省）/ "headless"
	w, h      int
	zoom      float32 // DIP→物理缩放模拟（0 = 跟随系统 DPI；audit/selfcheck 恒 0）
}

// hostLabel 返回窗口标题里的壳标识（标题栏可见、不进客户区像素基线）。
func hostLabel(host string) string {
	switch host {
	case "win32":
		return "win32 原生壳"
	case "x11":
		return "x11 壳"
	case "wayland":
		return "wayland 壳"
	case "lcl":
		return "lcl 壳"
	}
	return host
}

// announceHost 在启动时打印当前窗口壳（终端可见；窗口标题栏同源标识）。
func announceHost(host string) {
	fmt.Printf("[host] 窗口壳=%s（标题栏后缀「%s」；--host=lcl|win32|x11|wayland|headless 切换）\n",
		host, hostLabel(host))
}

// resolveHost 解析窗口壳：--host 优先；缺省为平台默认
// （Windows=win32、Linux=x11）。
func resolveHost(o options) string {
	if o.host != "" {
		return o.host
	}
	switch runtime.GOOS {
	case "windows":
		return "win32"
	case "linux":
		return "x11"
	}
	return "lcl"
}

// validHostForGOOS 校验显式 --host 与 GOOS 匹配（避免把 win32 壳请求
// 悄悄落到别的默认实现上）。
func validHostForGOOS(host string) error {
	switch host {
	case "win32":
		if runtime.GOOS != "windows" {
			return fmt.Errorf("--host=win32 需要 GOOS=windows（当前 %s）", runtime.GOOS)
		}
	case "x11":
		if runtime.GOOS != "linux" {
			return fmt.Errorf("--host=x11 需要 GOOS=linux（当前 %s）", runtime.GOOS)
		}
	case "wayland":
		if runtime.GOOS != "linux" {
			return fmt.Errorf("--host=wayland 需要 GOOS=linux（当前 %s）", runtime.GOOS)
		}
	}
	return nil
}

// Main 是每个功能 main 的唯一入口：解析参数 → 分派到对应运行模式。
// 返回的退出码通过 os.Exit 结束进程（headless 模式）或在消息循环结束后
// 返回（真窗模式）。
func Main(meta doc.Meta) {
	opts := parseArgs()
	if opts.w <= 0 {
		opts.w = defaultW
	}
	if opts.h <= 0 {
		opts.h = defaultH
	}
	if opts.meta {
		dumpMeta(meta)
		return
	}
	if opts.selfcheck {
		os.Exit(selfcheck(meta, opts))
		return
	}
	host := resolveHost(opts)
	if host != "headless" {
		if err := validHostForGOOS(host); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		announceHost(host)
	}
	switch host {
	case "lcl":
		if opts.audit {
			os.Exit(auditWindow(meta, opts))
			return
		}
		os.Exit(realWindow(meta, opts))
	case "win32", "x11", "wayland":
		if opts.audit {
			os.Exit(nativeAuditWindow(meta, opts, host))
			return
		}
		os.Exit(nativeRealWindow(meta, opts, host))
	case "headless":
		os.Exit(headlessWindow(meta, opts))
	default:
		fmt.Fprintf(os.Stderr, "--host=%s 不支持（可用: lcl|win32|x11|wayland|headless）\n", host)
		os.Exit(2)
	}
}

func parseArgs() options {
	var o options
	o.w, o.h = defaultW, defaultH
	for _, a := range os.Args[1:] {
		switch {
		case strings.HasPrefix(a, "--shot="):
			o.shot = strings.TrimPrefix(a, "--shot=")
		case a == "--selfcheck":
			o.selfcheck = true
		case a == "--audit":
			o.audit = true
		case strings.HasPrefix(a, "--audit="):
			o.audit = true
			o.auditMode = strings.TrimPrefix(a, "--audit=")
		case a == "--meta":
			o.meta = true
		case strings.HasPrefix(a, "--theme="):
			o.theme = strings.TrimPrefix(a, "--theme=")
		case strings.HasPrefix(a, "--host="):
			o.host = strings.TrimPrefix(a, "--host=")
		case strings.HasPrefix(a, "--zoom="):
			fmt.Sscanf(a, "--zoom=%f", &o.zoom)
		case strings.HasPrefix(a, "--width="):
			fmt.Sscanf(a, "--width=%d", &o.w)
		case strings.HasPrefix(a, "--height="):
			fmt.Sscanf(a, "--height=%d", &o.h)
		}
	}
	return o
}

// dumpMeta 打印功能元数据（枚举门禁收集 ID/分组用；specgen 用 demos 标题生成 L1 用例）。
func dumpMeta(meta doc.Meta) {
	titles := make([]string, len(meta.Demos))
	for i, d := range meta.Demos {
		titles[i] = d.Title
	}
	out, err := json.Marshal(map[string]any{
		"id": meta.ID, "title": meta.Title, "group": meta.Group,
		"demos": titles, "apiRows": len(meta.API),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "meta 序列化失败:", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}

// auditSpecFile 返回审计用例路径；WG_AUDIT_SPEC 可覆盖（内存/回归诊断用）。
func auditSpecFile(id string) string {
	if p := os.Getenv("WG_AUDIT_SPEC"); p != "" {
		return p
	}
	return filepath.Join("wg", "examples", id, "spec.json")
}

// auditDarkSpecFile 返回暗色审计用例路径（仅关键窗提供；缺失走结构断言）。
// WG_AUDIT_SPEC 同样可覆盖。
func auditDarkSpecFile(id string) string {
	if p := os.Getenv("WG_AUDIT_SPEC"); p != "" {
		return p
	}
	return filepath.Join("wg", "examples", id, "spec.dark.json")
}

// auditOutDir 返回审计输出目录；WG_AUDIT_OUT 可覆盖（A/B 双壳对照用）。
func auditOutDir(id string, dark bool) string {
	if d := os.Getenv("WG_AUDIT_OUT"); d != "" {
		return d
	}
	if dark {
		return ".shots/audit-dark/" + id
	}
	return ".shots/audit/" + id
}

// auditOptions 组装文档页审计的容器选项/主题/用例路径。
//
// --theme=dark 走暗色抽样审计（独立目录与 spec.dark.json）；其余情况
// **强制浅色**——110 窗浅色 spec 的像素期望写死在浅色 token 上。
func auditOptions(o options, id string) (opts wg.Options, dark bool, specFile, outDir string) {
	dark = o.theme == "dark"
	specFile = auditSpecFile(id)
	outDir = auditOutDir(id, dark)
	opts = wg.DefaultOptions()
	if o.zoom > 0 {
		opts.Scale = o.zoom // 手动缩放复验（门禁不传 --zoom，口径不变）
	}
	if dark {
		doc.SetThemeState(true, geom.Color{})
		opts.Theme = doc.InitialTheme()
		specFile = auditDarkSpecFile(id)
	} else if o.theme != "" && o.theme != "light" {
		fmt.Fprintln(os.Stderr, "--theme 只接受 light|dark；审计按浅色执行")
	}
	return
}

// prewarmInput 做输入法启动期预激活（必须在首个窗口创建之前：R0 时机
// 契约，见 docs/wg-engine/04-UI-INTERACTION.md §B7.2）。失败只退回系统
// 懒加载，不阻塞窗口。WG_NO_PREWARM=1 关掉预激活（冷态首键 A/B 用）。
func prewarmInput() {
	if os.Getenv("WG_NO_PREWARM") != "" {
		fmt.Fprintln(os.Stderr, "输入法预激活已禁用（WG_NO_PREWARM，A/B 用）")
	} else if err := windows.Prewarm(); err != nil {
		fmt.Fprintln(os.Stderr, "输入法预激活跳过:", err)
	}
}

// featureForm 是 LCL 功能窗宿主。每个功能一个独立进程，天然一窗一种。
type featureForm struct {
	lcl.TEngForm
	container *wg.Container
	win       platform.Window
}

// themedOptions 按 --theme 构造容器选项（文档壳状态先行，页头控件与
// 初始主题一致）。audit/selfcheck 不得调用本函数（恒浅色）。
//
// --zoom 注入 Options.Scale：DIP→物理设备缩放模拟（渲染等价于系统
// DPI，见 docs 03-ENGINE §9）；审计窗口不经本函数，zoom 恒 1。
func themedOptions(o options) wg.Options {
	opts := wg.DefaultOptions()
	if o.theme == "dark" {
		doc.SetThemeState(true, geom.Color{})
		opts.Theme = doc.InitialTheme()
	}
	if o.zoom > 0 {
		opts.Scale = o.zoom
	}
	return opts
}

// realWindow 创建 LCL 真窗并进入消息循环。返回进程退出码。
// 退出协议：先 ReleasePresent 再 Terminate（Terminate 之后运行时开始销毁，
// 再 Free 呈现位图会 0xc0000005）。
func realWindow(meta doc.Meta, o options) int {
	prewarmInput()
	lcl.Init()
	lcl.Application.Initialize()
	lcl.Application.SetMainFormOnTaskBar(true)

	var form featureForm
	lcl.Application.NewForm(&form)
	form.SetCaption(meta.Title + " · wg 功能窗 · " + hostLabel("lcl"))
	form.SetPosition(types.PoScreenCenter)
	form.SetWidth(int32(o.w))
	form.SetHeight(int32(o.h))
	// 场景自己持有离屏缓冲，关掉 LCL 层的二次缓冲，避免整窗多余拷贝。
	form.SetDoubleBuffered(false)

	form.win = lclhost.Wrap(&form)
	form.container = wg.NewContainer(form.win, themedOptions(o))
	form.container.MountWidget(wrapInteractive(form.container, doc.Page(meta), o))

	if o.shot != "" {
		startShot(form.win, form.container, o.shot)
	}
	// Container.Run 内部已调用 lcl.Application.Run()，此处不要再调一次。
	if err := form.container.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "功能窗启动失败:", err)
		return 1
	}
	return exitCode
}

var exitCode = -1 // -1 = 正常窗口运行；>=0 = 自检结束后退出

// headlessWindow 用 headless 壳跑一页（--host=headless）：无窗口出帧、
// 打印呈现统计后退出。
func headlessWindow(meta doc.Meta, o options) int {
	opts := wg.DefaultOptions()
	if o.zoom > 0 {
		opts.Scale = o.zoom
	}
	c := wg.NewHeadless(opts)
	c.Resize(o.w, o.h)
	c.MountWidget(doc.Page(meta))
	st, err := c.FrameOnce()
	if err != nil {
		fmt.Fprintln(os.Stderr, "headless 出帧失败:", err)
		return 1
	}
	fmt.Printf("[host=headless] %s presented=%v nodes=%d degraded=%d damage=%v\n",
		meta.ID, st.Presented, st.Nodes, st.Degraded, st.Damage)
	if !st.Presented || st.Degraded > 0 {
		return 1
	}
	return 0
}

// auditWindow 用 LCL 壳打开真窗后运行全自动审计。
// 退出码 = 审计失败条数（上限 255）。
func auditWindow(meta doc.Meta, o options) int {
	opts, _, specFile, outDir := auditOptions(o, meta.ID)
	lcl.Init()
	lcl.Application.Initialize()
	lcl.Application.SetMainFormOnTaskBar(true)

	var form featureForm
	lcl.Application.NewForm(&form)
	form.SetCaption(meta.Title + " · 审计 · " + hostLabel("lcl"))
	form.SetPosition(types.PoScreenCenter)
	form.SetWidth(int32(o.w))
	form.SetHeight(int32(o.h))
	form.SetDoubleBuffered(false)

	form.win = lclhost.Wrap(&form)
	form.container = wg.NewContainer(form.win, opts)
	form.container.MountWidget(doc.Page(meta))
	// 审计只认合成事件：平台指针/滚轮/键盘/IME 全部屏蔽，
	// 避免真人操作鼠标/键盘干扰 hover、滚动与点击坐标。
	form.container.SetIgnorePlatformInput(true)

	startAudit(meta.ID, form.win, form.container, o, specFile, outDir, true, false)
	if err := form.container.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "审计窗启动失败:", err)
		return 1
	}
	return exitCode
}

// applyExampleMin 给示例窗口声明内容最小尺寸（GTK compute_toplevel_size
// 语义的显式等价）：窗口不得被拖到标题栏互叠的塌缩态（input 实测
// 1703×21）。示例是固定内容页，自然最小值由这里给出。
func applyExampleMin(sp *platform.Spec, id string) {
	sp.MinWidth, sp.MinHeight = 320, 240
	if id == "input" {
		sp.MinWidth, sp.MinHeight = 400, 300
	}
}

// nativeRealWindow 用平台默认原生壳（win32/x11）打开真窗。
func nativeRealWindow(meta doc.Meta, o options, host string) int {
	prewarmInput()
	app, _, err := openHostApp(host)
	if err != nil {
		fmt.Fprintln(os.Stderr, "功能窗启动失败:", err)
		return 1
	}
	spec := platform.Spec{
		Title: meta.Title + " · wg 功能窗 · " + hostLabel(host), Width: int32(o.w), Height: int32(o.h),
	}
	applyExampleMin(&spec, meta.ID)
	win, err := app.NewWindow(spec)
	if err != nil {
		fmt.Fprintln(os.Stderr, "功能窗启动失败:", err)
		return 1
	}
	c := wg.NewContainer(win, themedOptions(o))
	c.MountWidget(wrapInteractive(c, doc.Page(meta), o))
	if o.shot != "" {
		startShot(win, c, o.shot)
	}
	win.Show()
	if err := c.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "功能窗启动失败:", err)
		return 1
	}
	return exitCode
}

// nativeAuditWindow 用平台默认原生壳（win32/x11）打开真窗后运行全自动审计。
func nativeAuditWindow(meta doc.Meta, o options, host string) int {
	opts, _, specFile, outDir := auditOptions(o, meta.ID)
	app, _, err := openHostApp(host)
	if err != nil {
		fmt.Fprintln(os.Stderr, "审计窗启动失败:", err)
		return 1
	}
	win, err := app.NewWindow(platform.Spec{
		Title: meta.Title + " · 审计 · " + hostLabel(host), Width: int32(o.w), Height: int32(o.h),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "审计窗启动失败:", err)
		return 1
	}
	c := wg.NewContainer(win, opts)
	c.MountWidget(doc.Page(meta))
	c.SetIgnorePlatformInput(true)
	startAudit(meta.ID, win, c, o, specFile, outDir, true, false)
	win.Show()
	if err := c.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "审计窗启动失败:", err)
		return 1
	}
	return exitCode
}

// startAudit 在容器就绪后运行全自动审计（文档页与 app 窗共用）。
//
// draft=true 时支持 --audit=draft 生成用例初稿；memProfile=true 时按
// WG_MEMPROFILE 在审计结束导出 Go 堆 profile（内存回归诊断）。
func startAudit(id string, w platform.Window, c *wg.Container, o options, specFile, outDir string, draft, memProfile bool) {
	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for c.PresentStats().Frames < 2 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)

		// draft 模式：逐屏枚举生成用例初稿，不跑断言。
		if draft && o.auditMode == "draft" {
			spec := audit.DraftSpec(c)
			data, merr := json.MarshalIndent(spec, "", "  ")
			if merr == nil {
				rf, ferr := os.Create(filepath.Join(outDir, "spec-draft.json"))
				if ferr == nil {
					rf.WriteString(string(data) + "\n")
					rf.Close()
				}
			}
			fmt.Printf("[audit] %s draft cases=%d → %s\n",
				id, len(spec.Sections[0].Cases), filepath.Join(outDir, "spec-draft.json"))
			requestExit(w, c, 0)
			return
		}

		// 声明式用例：wg/examples/<id>/spec.json（规范见 docs §06；
		// 暗色审计读 spec.dark.json）。
		var spec *audit.Spec
		if data, err := os.ReadFile(specFile); err == nil {
			if s, perr := audit.ParseSpec(data); perr != nil {
				fmt.Fprintln(os.Stderr, "spec 解析失败:", perr)
			} else {
				spec = s
			}
		}
		rep := audit.Run(c, outDir, spec)
		data, _ := json.MarshalIndent(rep, "", "  ")
		rf, err := os.Create(filepath.Join(outDir, "report.json"))
		if err == nil {
			rf.WriteString(string(data))
			rf.Close()
		}
		fmt.Printf("[audit] %s pages=%d elements=%d failed=%d droppedInput=%d\n",
			id, rep.Pages, rep.Elements, rep.Failed, c.PlatformInputDropped())
		for _, fd := range rep.Findings {
			if !fd.OK {
				fmt.Printf("[audit]   FAIL %-8s %-8s %s\n", fd.Element, fd.Check, fd.Detail)
			}
		}
		if memProfile {
			if mp := os.Getenv("WG_MEMPROFILE"); mp != "" {
				runtime.GC()
				if f, merr := os.Create(mp); merr == nil {
					_ = pprof.WriteHeapProfile(f)
					f.Close()
				}
			}
		}
		// 门禁退出码：spec 模式取声明式用例失败数（启发式偶发不阻塞）。
		code := rep.Failed
		if rep.Spec != "" {
			code = rep.SpecFailed
		}
		requestExit(w, c, minInt(code, 255))
	}()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// requestExit 统一退出协议（壳无关）：先 ReleasePresent 再 Quit（UI 线程）。
func requestExit(w platform.Window, c *wg.Container, code int) {
	if w == nil {
		exitCode = code
		os.Exit(code)
		return
	}
	w.Post(func() {
		exitCode = code
		if c != nil {
			c.ReleasePresent()
		}
		if app := w.App(); app != nil {
			app.Quit()
		}
	})
}
