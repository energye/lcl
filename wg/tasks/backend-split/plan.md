# backend-split 立项 · 宿主后端拆分（两层抽象）

> 状态：NEW（已立项，未开工）。拍板：**两层模型**——窗口壳（按窗口技术）
> 与平台服务（按 OS）分离；LCL 后端与原生后端平级，同为接口实现。
> 本文只定架构与里程碑，不改变任何现有行为。

## 1. 目标与边界

- 同一套 wg 引擎（scene/ui/widgets/render/raster/composite/frame/input 一份），
  支持两类宿主支撑、**并存可选**：
  - LCL 后端（现状，Windows；示例/真窗审计默认继续用它）；
  - 原生后端（Win32、Cocoa、X11/Wayland、Android、iOS）。
- 引擎与组件层对后端**无感知**；换后端=换宿主实现，内容/像素语义不变。
- 同平台可并存多壳（Windows：LCL 壳 与 Win32 壳），可做同内容像素 A/B。
- 非目标（本轮不做）：GPU 光栅后端、DPI 语义变更、组件 API 变更、
  新平台功能裁剪以外的界面特性。
- **硬规则：全程禁用 cgo**（`CGO_ENABLED=0` 必须可编译可运行）。平台调用
  只允许三类：Win32/Linux 系统调用（syscall）、纯 Go 协议实现（X11/Wayland）、
  或 **purego**（github.com/ebitengine/purego，dlopen/dlsym 调系统库：objc_msgSend/
  CoreText/CoreGraphics/JNI 等）。purego 只允许出现在 `platform/**` 实现目录，
  引擎核心不得 import。现状核实：wg 核心目前零 cgo；`go.mod` 已带
  purego v0.10.0（lcl 的 cgo-disabled unix 路径在用）；门禁已对 android/ios
  以 `CGO_ENABLED=0` 交叉编译纯 Go 核心（07-TEXT-ENGINE T3）。
- wg 迁出 lcl 仓库（独立成库）**不在本任务实施**：作为后置独立任务，
  待 backend-split 全绿并经用户确认无问题后单独立项（见文末后置段）。

## 2. 两层抽象

```
引擎核心（scene/ui/render/raster/composite/frame/input/text/textinput）
        │ 只依赖接口（零 lcl/平台类型）
        ▼
┌──────────────────────────────────────────────────────┐
│ 窗口壳 Shell（按窗口技术）                            │
│  lcl | win32 | cocoa | x11 | wayland | android | ios │
│  职责：窗口生命周期、消息循环、画布提交点（PresentSink）、│
│        resize/DPI 通知、OS 级捕获/目标/光标设置         │
├──────────────────────────────────────────────────────┤
│ 平台服务 Services（按 OS）                            │
│  windows | darwin | linux | android | ios            │
│  职责：IME 会话、字形掩版（MaskProvider）、剪贴板、     │
│        系统字体枚举、动画偏好、UI 线程投递、系统版本     │
└──────────────────────────────────────────────────────┘
```

- 关系：`LCL 后端 = lcl 壳 + windows 服务`；`Win32 后端 = win32 壳 + windows 服务`。
  壳只解决"窗口怎么来、消息怎么进、像素怎么上屏"；服务解决"OS 能力"。
- Windows 服务当前多数已是 syscall 直调（剪贴板/TSF/DPI/系统字体/动画偏好），
  只需迁入 `platform/windows` 并定义接口，即可被两壳共用。

## 3. 接口清单（草案，P0 定稿）

`wg/platform`（只放接口与中性数据类型，可被引擎 import）：

- `App`（**进程/线程级**，对应 LCL Application / Win32 消息循环 / NSApplication
  / Android looper——消息循环不属于单个窗口）：
  `NewWindow(Spec) (Window, error)`、`Run() error`（主窗进循环）、`Quit()`。
  多窗口 = 同一 App 下多个 Window；副窗由容器 `Start`（不进循环）。
- `Window`：`ClientSize() geom.Size`、`Scale() float32`、`Show()`、`Close()`、
  `Invalidate(geom.Rect)`、`Post(func())`（UI 线程投递）、`Capture(bool)`
  （指针捕获）、`SetCursor(platform.Cursor)`、`Focus()`、`SetTitle(string)`；
  事件出口：构造时注入 `platform.EventSink`（RawEvent/Resize/DPI/Close）。
  LCL 专属（form/canvas 绑定）不进接口。
- `PresentSink`：`Submit(frame platform.Frame)`。**契约统一**：引擎交付
  BGRA32 预乘 backing（引用或拷贝）+ 尺寸 + 脏区 + S + resize 模式；
  24bpp 行转换、DIB、wl_shm 提交等全部属于各壳实现内部（不得把
  "BGRA 或 24bpp" 的双格式带进接口，否则各壳重复决策、破坏像素基线）。
  现有 Presenter 的分帧线程/staged/脏区模型保留，只替换出口。
- `Services`（子接口组合，按需取用）：
  `TextInputFactory`（返回 textinput.Service 的绑定，含 UI 线程亲和）、
  `Fonts`（**中性数据**：系统字体文件/面枚举结果；MaskProvider 的构造在
  text 侧完成——platform 不依赖 raster 类型，方向审查列入 checkdeps）、
  `Clipboard`、`CursorFactory`、`SystemPrefs`（reduceMotion/DPI 缩放/版本）、
  `UIThread`（Post/InvokeSync）。
- `Host` 组合：`Open(Spec) (App, Services, error)`；`Spec` 含标题/初始
  尺寸/回调注入点（引擎侧 Router/Normalizer/Scheduler 由 Container 接线）。
  能力表以现 `host/bind.go` 为准逐项映射（捕获/TrackMouseEvent/光标/
  DPI/设置变更），不漏项。

### 3.1 多窗口模型（现状语义，拆分后保持）

- 组成：**1 Container = 1 Window**；多窗口 = 一个 `App` 下 N 个
  Window/Container（现状：multi-window 示例，每窗独立 Form/Container）。
- 循环：每进程只有**一条平台消息循环**，由主窗 `Container.Run()` 进入
  （`App.Run()` 阻塞）；副窗 `Container.Start()` 只接线事件/帧泵，不进循环。
- 每窗独立：帧泵（goroutine，按需装填/静止零帧）、Presenter、输入分发
  （Router/Normalizer/Dispatcher）、IME 会话（每 UI 线程 Pool + 每窗
  Session）、DPI/光标/捕获；共用 UI 线程与消息循环。
- UI 线程亲和：`App.NewWindow`/`Window.Close`/`Resize`/呈现只允许在 UI
  线程；非 UI 线程经 `Window.Post`/`App` 投递（现状 Binder.InvokeSync 同义）。
- 关闭语义（保现状，P0 不改）：副窗关闭 → 停本窗帧泵+释放呈现层，其余窗
  不受影响；主窗关闭 → `App.Run` 返回、进程退出（未关副窗随进程回收）。
  `QuitOnLastWindow` 等策略留作后续能力，不进 P0。
- 约束保留：副窗**先 Start 后 MountWidget**（Build 期的续帧请求依赖
  调度器已就位；multi-window 示例有实证注释）；弹层（Popup/Modal overlay）
  不是 OS 窗口，仍在窗内层；OS 级模态对话框（EnableWindow/sheet/transient）
  为后续能力。
- 混壳限制：单进程同一时刻只运行**一个 App/一种壳**（一条消息循环）。
  "LCL 壳与 Win32 壳并存"指可编译、可运行期二选一，不是同进程双循环。

### 3.2 选择与切换机制（拍板口径）

Go 静态链接：**"有哪些壳"由 main import 决定；"用哪个"由显式构造决定**，
引擎不做全局注册表。

- 引擎侧 API：`wg.NewContainer(win platform.Window, opts)`；`Run()` 委托
  `platform.App.Run()`（主窗），多窗副窗用 `Start()`。
- 壳构造（同一份内容可挂任意壳）：
  - LCL：`win := lclhost.Wrap(form)`（form 由应用创建）；
  - Win32：`win := win32.New(win32.Options{Title, Size})`；
  - headless：`headless.New(...)`（自检/golden/CI）。
- 便捷默认工厂：`platform.Open(spec)`——按 GOOS 选默认壳与服务
  （linux：Wayland 会话默认 wayland 否则 x11；darwin→cocoa；android/ios
  固定；windows 在 P1 起→win32；LCL 永不作为隐式默认，必须显式 Wrap）。
- 运行期选择（示例/宿主程序）：`--host=lcl|win32|headless`（只能选已
  编译进来的壳）；优先级：**显式注入 > --host/环境变量 > 平台默认**。
- **默认切换时间表**：P0 Windows 默认仍 LCL（保像素基线与 110 窗门禁）；
  P1 Win32 壳通过 A/B+app audit+§6A 后翻默认为 win32，`--host=lcl` 保留
  逃生口；切换作为 P1 验收的一部分明确记录。
- 运行期"热切换"= 销毁 Container、用目标壳新建窗口再挂同一内容树；
  **不能原地换壳**（窗口句柄属于壳，HWND/NSView 不能换实现）。
- 审计基建与壳无关（已核实：grab=`Container.Snapshot()`、注入=
  `Container.PushEvent`，不依赖 LCL）——两壳同口径审计天然可行。

## 4. 目录形态（目标）

```
wg/platform/            接口与中性类型（Window/PresentSink/Services/Frame）
wg/platform/lcl/        LCL 壳（现 host/bind.go、host.go 壳部分、present 出口、Run 适配）
wg/platform/win32/      原生 Win32 壳（P1；syscall）
wg/platform/cocoa/      Cocoa 壳（P3；purego → objc_msgSend/CoreText）
wg/platform/x11/  wayland/   Linux 壳（P2；纯 Go 协议）
wg/platform/android/ ios/    （P3；purego → JNI / objc）
wg/platform/windows/    Windows 服务（剪贴板/TSF/系统字体/动画偏好/DPI/版本）
wg/platform/darwin/ linux/ android/ ios/   其余平台服务（P2/P3）
wg/host/                保留：Surface 树、Router/Normalizer、keys（平台无关）
```

依赖规则（C17 重写）：`wg/platform/**` 允许 import lcl/syscall/purego 与
平台 API（**禁 cgo**）；其余 wg 包禁止 lcl 与平台 API，只能 import
`wg/platform` 接口。`checkdeps` 规则表同轮更新，engine 与 examples 的
放行表重排；门禁保留 android/ios `CGO_ENABLED=0` 交叉编译步骤。

## 5. 迁移步骤与验收

### P0 接口抽取 + LCL 壳迁移（行为逐像素不变）——**已实施（2026-12-16）**

> 实施记录见 progress.md §2；用户拍板：syscall 也全部迁入 platform/**
> （tsf/imm/prewarmwin/dwrite/gdi/timerres），checkdeps 一次落实"仅
> platform/** 可 import lcl/syscall/purego"。验收（110 窗+暗色+§6A）
> 与任务状态机收口见 progress.md §3。

1. 新建 `wg/platform` 接口（含 `App/Window/PresentSink/Services`）；先落
   **`platform/headless`**（假窗口/假服务/ManualClock，无 OS）——它是接口
   试金石：引擎全量单测/golden/§6A 必须先在 headless 壳上通过。
2. 把 host 中壳职责（BindCanvas/WndProc/捕获/光标/Presenter 出口/
   PostPresent/Application.Run）迁入 `platform/lcl`；Windows 服务迁入
   `platform/windows`（先原样搬移，不改实现）。
3. `Container`：`NewContainer(win platform.Window, opts)`；删除对 lcl 的引用。
   LCL 用户：`lclhost.Wrap(form)`；`Run()` 委托 `App.Run()`（lcl 壳内部
   仍走 `lcl.Application.Run`；副窗 `Start` 语义不变）。
4. examples/launcher/audit/diag/migration/compat 同步改注入方式；launcher
   增加 `--host=lcl|headless`（P1 起加 win32）；行为不变。
5. 选择机制按 §3.2：P0 Windows 默认仍 LCL（显式 Wrap），`platform.Open`
   非 Windows 先返回 ErrNoBackend；LCL 永不隐式默认。
6. 验收：build/vet/checkdeps；全量单测；`app --audit` 全页 failed=0（多页/
   浮层/表格/主题/缩放）+ **multi-window**（Start/Stop 多窗语义）；
   §6A zoom 探针同门槛；台账同步（05-API-ROADMAP 包结构/C17、
   coverage-audit 轮次、task.specs 增补）；全量门禁 110 窗 + auditsDark 15。
   **P0 结束条件：LCL 壳逐像素不变（A/B 出图/审计基线一致）。**

### 后置独立任务：独立成库（wg 迁出 lcl，不在本任务实施）

> 用户拍板：迁出在 backend-split **全部完成且经确认无问题后**，单独立项实施。
> 前置：P0 完成后 wg 核心对 lcl 的引用为 0（只剩 `platform/lcl` 适配器）。
> 以下为届时方案要点，本轮不执行、不写代码。

- 模块拆分（建议三模块，开发期用 go.work 联调，均保持无 cgo）：
  - `github.com/energye/wg`（核心）：引擎+组件+gate 工具+probes/tasks；
    零 lcl；纯 Go 平台壳（win32/x11/wayland）含在本模块（build tag 隔离）；
  - `github.com/energye/wg-lcl`（适配器，独立模块）：lcl 壳 + windows 服务
    复用，依赖 wg + lcl；可放 wg 仓库嵌套模块或 lcl 仓库嵌套模块（待拍板）；
  - `github.com/energye/wg-examples`（示例/真窗审计/launcher，独立模块）：
    依赖 wg + wg-lcl；可放 wg 仓库 `examples/` 嵌套模块（待拍板）。
  - 全部模块维持 `CGO_ENABLED=0` 可编译；purego 只进 `platform/**`。
- 机械改造清单：
  - import 全量重写 `github.com/energye/lcl/wg` → 新模块路径；
  - `checkdeps` 的 ModulePrefix/规则表、`wg-gate` 的 examples 枚举与执行
    工作目录（嵌套模块后 `go run ./<id>` 需在 examples 模块根执行）；
  - `.githooks`/`.shots`/tasks/probes 路径、docs 全量路径引用；
  - `third_party/go-text/LICENSE` 随迁（已存在）。
- 已验证的耦合面（源码核实）：除 4 个待迁文件外，仅
  `wg/host/cursor_windows_test.go`（lcl/types）在核心；`wg/diag` 中
  "lcl" 仅为字符串规则表不是依赖；examples 直接 import lcl 的只有
  `launcher/{app,launcher,shot}.go` 与 `multi-window/main.go`。
- 红线：`wg/internal/*` 不得被外部适配器模块 import（适配器只用 public
  API；当前 host 无 internal 引用，迁移后保持）。
- 验收：模块重组后**同一套门禁仍全绿**——`app --audit` 110 窗口径不变、
  headless golden/单测全绿、§6A 探针同口径；像素基线不变（只动
  import/模块边界，不动行为）。

### P1 Win32 原生壳（首个真实原生后端）

- RegisterClassEx/WndProc/消息循环/SetCapture/TrackMouseEvent/WM_DPICHANGED/
  光标；呈现复用 DIB+脏区 BitBlt（现 present_windows 逻辑平移）。
- IME 接 platform/windows TSF（同一服务）；`--host=win32` 切换。
- 验收：**数值 A/B 定义**——同一 app 页、同窗口尺寸、S=1：两壳各自
  `app --audit failed=0` + `Container.Snapshot()` 全帧逐像素 diff 比例
  ≤阈值 + 关键区域采样色差 ≤1 级（审计 grab/注入本身不依赖壳，双击
  同口径）；通过后按 §3.2 翻默认壳并记录。

### P2 Linux（X11/Wayland）

- X11：xcb/纯协议 + SHM PutImage；Wayland：wl_shm + xdg-shell（均纯 Go，
  无 cgo）；剪贴板、光标、屏幕缩放；字形掩版二选一评估：purego 调系统
  FreeType，或纯 Go 光栅（x/image/vector + go-text shaping）；文本输入
  先走基础键流（IBus/fcitx/wayland text-input-v3 后补）。
- 验收：X11 与 Wayland 各一最小壳跑 showcase/app 静态页 + 输入链路；
  headless golden 不变。

### P3 Apple / Android（purego 可行性 spike 先行）

- 先做技术 spike：purego 在 darwin 调 objc_msgSend/CoreText/CoreGraphics、
  在 Android 调 JNI 的可行性（注册/回调/生命周期/线程约束），结论落
  progress；不可行则如实阻塞该平台，**不引入 cgo**。
- cocoa：NSView/CALayer contents 上屏 + NSTextInputClient + CoreText 掩版
  （全部经 purego）；ios：CALayer + UITextInput + CoreText；
  android：ANativeWindow lock/queueBuffer + InputConnection + 纯 Go 光栅或
  purego dlopen 自带 rasterizer（应用侧可带 Java/Kotlin 薄胶水，wg 库本体
  保持纯 Go）。
- 验收：每平台最小壳 + 静态页像素基线 + 输入/IME 冒烟 + **生命周期冒烟**
  （切后台/恢复、DPR/backing scale 变化不崩、帧泵可暂停恢复）。

## 6. app 整体测试口径（P0/P1 共用）

- `go run ./wg/examples/app --audit`：全部页面 failed=0（含既有 zoom/主题用例）。
- `multi-window`：Start/Stop 多窗语义与副窗生命周期（唯一直接 import lcl 的
  示例，迁移后必须仍全绿）。
- 关键交互链路：切换页面、开浮层、表格滚动、缩放 100↔150、主题浅/暗
  （P0 走 LCL 壳；P1 再跑 Win32 壳并做 §5 P1 定义的数值 A/B）。
- 审计基建与壳无关：grab=`Container.Snapshot()`（合成缓冲）、注入=
  `Container.PushEvent`——换壳后同一套 spec/用例原样跑，不依赖 LCL。
- headless oracle 全量：`go test ./wg/...` 与 golden 不因拆分变化。
- 全量回归：`wg-gate task verify`（探针 covers 覆盖 platform 新路径）→
  `wg-gate run`（110 窗 + auditsDark 15 + §6A）→ `task close`。

## 7. 风险与对策

- C17/checkdeps 重写影响面大 → 先改规则表 + 单测夹具，再动代码；
- 公共签名变更（NewContainer）→ 提供 lclhost 适配器，examples 同轮迁移，
  保证一次编译通过；
- host 包拆动测试多（surface/keys/router 测试留在 host，壳测试随迁）→
  文件移动后先跑 `go test ./wg/host ./wg/...`；
- Apple/Android 走 purego（objc_msgSend/CoreText/JNI）存在可行性风险 →
  P3 先做 spike，结论落 progress；不可行则如实阻塞该平台，**不引入 cgo**；
- 纯 Go 约束下的字形后端：Apple/Android 需在 purego(CoreText) 与纯 Go
  光栅（x/image/vector）间做性能/质量实测后拍板；
- 验收分级：Windows 门禁口径不变；新平台先 headless + 最小壳冒烟，
  真窗审计基建按平台补（不把它当 P0 门槛）。

## 8. 验收节点（与用户约定）

1. 立项（本文件）；
2. P0 实施 → app 整体测试 → 全量回归（110 窗+暗色+§6A）→ 停用户复验；
3. P1/P2/P3 各自独立任务/轮次推进；
4. **独立成库（迁出 lcl）**：backend-split 全部完成、确认无问题后
   单独立项，不在本任务内实施。
