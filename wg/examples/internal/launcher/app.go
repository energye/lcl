package launcher

// App 入口：最大化窗口 + 自定义根 widget（真实应用界面，非文档页）。
//
// 文档页示例（launcher.Main）都是 doc.Page 的三段式布局，尺寸固定、内容
// 以"说明/演示/API 表"为主——它验证组件正确性，但不代表真实应用界面的
// 渲染与滚动负担。MainApp 挂载一棵任意 ui.Widget 树、把窗口最大化到整个
// 屏幕，用来压测"全屏复杂界面"的滚动与交互手感（用户实测用）。
//
// 复用 Main 的 --selfcheck/--audit/--shot 基础设施：自检/审计读的是同一
// Container，只是根 widget 换成应用界面。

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
	"github.com/energye/lcl/wg/examples/internal/audit"
	"github.com/energye/lcl/wg/platform/lcl"
	"github.com/energye/lcl/wg/ui"
)

// AppMeta 是应用窗的元数据（枚举门禁收集 ID/分组用）。
type AppMeta struct {
	ID    string
	Title string
	Group string
	// Build 返回应用界面的根 widget（每次重建都会调用）。
	Build func() ui.Widget
}

// MainApp 运行一个"最大化 + 自定义界面"的应用窗。
func MainApp(meta AppMeta) {
	opts := parseArgs()
	if opts.meta {
		dumpAppMeta(meta)
		return
	}
	if opts.selfcheck {
		os.Exit(selfcheckApp(meta, opts))
		return
	}
	if opts.audit {
		os.Exit(auditApp(meta, opts))
		return
	}
	os.Exit(realAppWindow(meta, opts))
}

func dumpAppMeta(meta AppMeta) {
	out, err := json.Marshal(map[string]any{
		"id": meta.ID, "title": meta.Title, "group": meta.Group,
		"demos": 1, "apiRows": 0,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "meta 序列化失败:", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}

// newMaximizedForm 建一个最大化的窗体并返回容器（调用方已 lcl.Init）。
func newMaximizedForm(meta AppMeta, o options) *featureForm {
	var form featureForm
	lcl.Application.NewForm(&form)
	form.SetCaption(meta.Title + " · wg 应用窗")
	// 先给一个初始尺寸（最大化前 SetWidth/Height 是客户区基线），再最大化。
	w, h := o.w, o.h
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 800
	}
	form.SetWidth(int32(w))
	form.SetHeight(int32(h))
	form.SetWindowState(types.WsMaximized)
	form.SetDoubleBuffered(false)
	form.container = wg.NewContainer(lclhost.Wrap(&form), themedOptions(o))
	form.container.MountWidget(wrapAppWithZoom(form.container, meta.Build()))
	return &form
}

func realAppWindow(meta AppMeta, o options) int {
	lcl.Init()
	lcl.Application.Initialize()
	lcl.Application.SetMainFormOnTaskBar(true)
	form := newMaximizedForm(meta, o)
	if o.shot != "" {
		startShot(form, o.shot)
	}
	if err := form.container.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "应用窗启动失败:", err)
		return 1
	}
	return exitCode
}

// selfcheckApp 以 headless 方式出帧（按最大化后的典型屏幕尺寸），
// 输出与文档页一致的 SelfCheckReport JSON。
func selfcheckApp(meta AppMeta, o options) int {
	rep := SelfCheckReport{ID: meta.ID, Title: meta.Title, Group: meta.Group, Demos: 1}
	fail := func(reason string) int {
		rep.OK, rep.Reason = false, reason
		printReport(rep)
		return 1
	}
	w, h := o.w, o.h
	if w <= 0 {
		w = 1920
	}
	if h <= 0 {
		h = 1080
	}
	c := wg.NewHeadless(wg.DefaultOptions())
	c.Resize(w, h)
	c.MountWidget(wrapAppWithZoom(c, meta.Build()))
	finishCount := layoutCountProbe(meta.ID, c)
	st, err := c.FrameOnce()
	if finishCount != nil {
		finishCount()
	}
	dumpBacking(meta.ID, c)
	dumpGeom(meta.ID, c)
	if err != nil {
		return fail("出帧失败: " + err.Error())
	}
	rep.Presented = st.Presented
	rep.Nodes = st.Nodes
	rep.Degraded = st.Degraded
	if !st.Presented {
		return fail("首帧未提交")
	}
	if st.Degraded > 0 {
		return fail(fmt.Sprintf("有 %d 条指令被降级", st.Degraded))
	}
	if v := c.ValidateInteractivity(); len(v) > 0 {
		return fail("交互节点缺少光标语义: " + strings.Join(v, ", "))
	}
	b := c.Backing()
	if b == nil {
		return fail("合成缓冲不可用")
	}
	px := b.Pix()
	nonBg := 0
	for i := 0; i < len(px); i += 16 {
		if px[i] != 0xFFFFFFFF {
			nonBg++
		}
	}
	rep.NonBg = nonBg
	if nonBg < 100 {
		return fail(fmt.Sprintf("非背景采样点 %d < 100（界面几乎空白）", nonBg))
	}
	rep.OK = true
	printReport(rep)
	return 0
}

// auditApp 打开最大化真窗后运行审计（同文档页审计，读 <id>/spec.json）。
// 审计恒浅色（--theme 忽略）：浅色 spec 的像素期望写死在浅色 token 上。
func auditApp(meta AppMeta, o options) int {
	o.theme = ""
	outDir := ".shots/audit/" + meta.ID
	lcl.Init()
	lcl.Application.Initialize()
	lcl.Application.SetMainFormOnTaskBar(true)
	form := newMaximizedForm(meta, o) // 审计只认合成事件：真实鼠标移动/离开会清掉合成 hover 状态。
	form.container.SetIgnorePlatformInput(true)
	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for form.container.PresentStats().Frames < 2 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		var spec *audit.Spec
		if data, err := os.ReadFile(auditSpecFile(meta.ID)); err == nil {
			if s, perr := audit.ParseSpec(data); perr == nil {
				spec = s
			}
		}
		rep := audit.Run(form.container, outDir, spec)
		data, _ := json.MarshalIndent(rep, "", "  ")
		if rf, err := os.Create(filepath.Join(outDir, "report.json")); err == nil {
			rf.WriteString(string(data))
			rf.Close()
		}
		fmt.Printf("[audit] %s pages=%d elements=%d failed=%d droppedInput=%d\n",
			meta.ID, rep.Pages, rep.Elements, rep.Failed, form.container.PlatformInputDropped())
		for _, fd := range rep.Findings {
			if !fd.OK {
				fmt.Printf("[audit]   FAIL %-8s %-8s %s\n", fd.Element, fd.Check, fd.Detail)
			}
		}
		// WG_MEMPROFILE：审计结束时导出 Go 堆 profile（内存回归诊断）。
		if mp := os.Getenv("WG_MEMPROFILE"); mp != "" {
			runtime.GC()
			if f, merr := os.Create(mp); merr == nil {
				_ = pprof.WriteHeapProfile(f)
				f.Close()
			}
		}
		code := rep.Failed
		if rep.Spec != "" {
			code = rep.SpecFailed
		}
		requestExit(form, minInt(code, 255))
	}()
	if err := form.container.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "审计窗启动失败:", err)
		return 1
	}
	return exitCode
}
