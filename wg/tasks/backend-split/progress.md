# backend-split · 进度

## 0. 开工必读

- `plan.md`（两层模型、接口清单、目录形态、P0–P3 迁移与验收）；
- 前置事实（源码核实，2026-12-16）：
  - 引擎内核已平台无关：除 4 个文件外 wg 不 import lcl——
    `wg/container.go`（NewContainer/Run）、`wg/host/host.go`（画布控件）、
    `wg/host/bind.go`（WndProc/捕获/光标）、`wg/host/present.go`（lcl.ICanvas 出口）；
  - 已存在的接口/接缝：`raster.Backend`、`textdraw.MaskProvider`、
    `frame.FrameClock`、`textinput.Service/Session`、`host.Router/Normalizer`
    （不含平台类型）、Presenter staged+damage+帧泵线程模型；
  - Windows 服务多数已是 syscall 直调（剪贴板/TSF/DPI/系统字体/动画偏好），
    天然可抽为 `platform/windows` 并被 LCL 壳与 Win32 壳共用；
  - `wg.NewHeadless` 完全不碰 LCL 即可出帧（110 窗单测/golden 均在跑），
    是"内核不依赖 LCL"的最强证据。

## 1. 状态（2026-12-16）

- 任务已创建：`backend-split`（NEW），component=Engine；
- 架构已拍板：**两层模型**（壳/服务分离，LCL 与原生壳平级）；
- **硬规则：全程禁用 cgo**——平台调用只允许 syscall / 纯 Go 协议 /
  purego（仅 `platform/**` 可引入，引擎核心禁止）。现状核实：wg 核心
  零 cgo；`go.mod` 已带 purego v0.10.0；门禁已对 android/ios 以
  CGO_ENABLED=0 交叉编译纯 Go 核心；
- **迁出 lcl（独立成库）为后置独立任务**：backend-split 全部完成、
  确认无问题后单独立项，本任务不实施（方案要点留在 plan 后置段）；
- 立项回归检查（§4）完成；P0 已实施（见 §5），全量门禁结果待收口。

## 2. P0 实施记录（2026-12-16，用户拍板：syscall 全部迁 platform/**）

### 2.1 新目录与接口（wg/platform）

```
wg/platform/platform.go      App/Window/Presenter/Services/Spec/StartHooks/
                             Cursor/PresentStats/GlyphMaskBackend/Open(ErrNoBackend)
wg/platform/headless/        一等壳（无窗口/无消息循环；Windows 上复用平台服务）
wg/platform/lcl/             LCL 壳（lclhost.Wrap(form)/App/Binder/Presenter/App.Run）
wg/platform/lcl/gdi/         原 raster/gdi（LCL 绑定的对照光栅后端）
wg/platform/windows/         Windows 服务（原 host 服务文件 + textinput 池/选择/预激活/计时精度）
wg/platform/windows/tsf|imm|dwrite|internal/prewarmwin  原 wg/textinput/*、textdraw/internal/dwrite
```

- 接口口径（与 plan §3 一致）：
  - `App`：`NewWindow/Run/Quit`；LCL 壳的 NewWindow 返回 ErrUnsupported
    （LCL 窗体由应用创建后 Wrap；原生壳 P1 实现）；
  - `Window`：ClientSize/Scale/Show/Close/Focus/SetTitle/Interactive/Start
    (sink,hooks)/OnUIThread/InvokeSync/Post/PostRender/SetCursor/PointerPos/
    SetInputScale/Capture/Invalidate/Presenter/App/Services；
  - `Presenter`：Submit（BGRA32 预乘+脏区）/SetSuppressPost/SetResizePresent/
    Present/Paint/Stats/Close（24bpp/DIB 属壳内部）；
  - `Services`：SystemUIFont/Clipboard/ClientAreaAnimation/AtLeastWindows10/
    TextInput/GlyphMasks/RaiseTimerResolution（不依赖渲染类型）；
  - `platform.Open` P0 恒返回 ErrNoBackend（LCL 永不隐式默认；P1 起切 win32）。
- 选择机制：examples launcher 增 `--host=lcl|headless`（缺省 lcl 显式 Wrap）；
  显式注入 > --host > 平台默认。

### 2.2 迁移与行为保持

- `Container`：`NewContainer(win platform.Window, opts)`（win=nil → headless）；
  `Run()` 委托 `win.App().Run()`；PushEvent/渲染投递/光标/归一化改经 Window
  （front 原子快照）；PresentStats 返回 platform.PresentStats；Form() 删除，
  增 Window()；textdraw 掩版改 `Services.GlyphMasks()` 注入（结构化接口，
  引擎零 platform 实现 import；headless 在 Windows 上也注入 DirectWrite，
  110 窗 selfcheck 像素基线不变）。
- 壳内部：Binder（WndProc/捕获/光标/Invoke 队列/IME 会话）、Presenter
  （staged/damage/闭环/presenting/missed/inputBreath 原样）、画布控件绑定、
  App.Run 全部原样搬入 platform/lcl；host 保留 Surface 树/Router/Normalizer/
  keys/DPI/Pool 并去 lcl 化。
- host 常量导出：WM*（wndproc.go）与 VKShift/VKControl/VKMenu/VKStateDown/
  ModsFrom（keys.go）——壳层 IME 路由/捕获/修饰键需要，语义不变。
- timerres：frame/scheduler 不再直接 timeBeginPeriod；Container.Start/
  RunManual 经 `Services.RaiseTimerResolution()`（整进程一次，headless 同口径）。
- textinput：契约包只剩 Client/Method/Service/Session/fake；Windows 后端
  （tsf/imm/failover/池/预激活）整体迁 platform/windows，`windows.Prewarm()`
  由 launcher/multi-window 在首窗前调用（R0 时机契约不变）。

### 2.3 checkdeps C17 重写

- 新规则：**lcl/syscall/purego 只允许 platform/**；引擎核心与组件禁止**
  （purego 前缀 github.com/ebitengine/purego 直接拦截；syscall 越界即报）；
- platform 子树内部按前缀放行（platform/windows → windows/imm 等）；
- 例外登记：examples 组合根允许 import lcl（宿主侧创建窗体并显式 Wrap）；
- 放行表重排：host 去 lcl/unsafe/textinput；textinput 只剩 geom；
  contracts/diag 增加 platform 实现（dwrite/gdi 校验组合根用法）；
  examples 增 platform/platform-lcl/platform-windows。

### 2.4 验收进行中（详见 §3）

- 预检全绿：`go build ./wg/...`、`go vet ./wg/...`、checkdeps、
  `go test -count=1 ./wg/...`（包含 gates 枚举 110 窗 selfcheck）；
- 真窗：`app --audit` failed=0（spec 命中，含 zoom/主题用例所在页链）；
  `multi-window --audit` EXIT=0（Start/Stop 多窗生命周期）；
  `button --shot` 窗口非白采样通过（lclhost.WindowPixelStats）；
- 待收口：全量门禁（110 窗 + auditsDark 15 + §6A 探针）与任务状态机。

## 3. 门禁收口（2026-12-16）

- **全量门禁 PASS**：`tree=3cf62d2de007bff9008e03f4849dc67eacd7e8d2`，
  233 步全 PASS，**audits 110/110（含 auditsDark 15/15）**；
  报告 `.shots/gates/report-3cf62d2d….json`；任务探针 `backend-shell-split`
  verify 通过（tree=af56aca2）。
- **门禁第一轮 109/110**：`input` 窗「filled 聚焦底色转白（colorBgContainer）」
  colorRatio 0.000 —— 与 coverage-audit 第 677 行登记的同签名一次性 flake
  一致（"input（filled 聚焦底…）出现一次性失败、复跑通过"）；单跑 3 连
  failed=0（droppedInput=151/212/0）→ 按"同签名历史+单跑过记录证据整轮
  重跑"纪律，代码零变更，整轮重跑通过（见上）。
- 停用户真窗复验与提交授权；未授权不提交、不 push。

## 4. 待后续轮次

1. P1 Win32 原生壳（双壳 app audit + Snapshot 全帧逐像素 A/B 后翻默认）；
2. P2 Linux（x11/wayland）、P3 Apple/Android（purego spike 先行）；
3. wg 迁出 lcl（独立成库）——backend-split 全部完成后单独立项。

## 4. 立项回归检查（2026-12-16，按目标需求审计）

结论：总体一致（两层模型/无 cgo+purego/迁移后置/app→全量回归顺序均对齐）；
修正 3 处口径、补齐 7 项遗漏（已更新 plan/task）：

- 修正①选择机制自相矛盾 → §3.1 定义"显式注入 > --host/环境变量 > 平台
  默认"与分阶段默认（P0 Windows=LCL；P1 翻 win32）+ 热切换=新窗口重挂
  内容（不能原地换壳）；
- 修正②`Window.Run()` 模型错位 → 拆 `App`（进程级 Run/NewWindow/Quit）与
  `Window`（生命周期/投递/捕获）；多窗副窗 Start 语义保留；
- 修正③Present 双格式（"BGRA32 或 24bpp"）→ 接口统一为引擎交付 BGRA32
  预乘+脏区+S，24bpp/DIB/wl_shm 属壳内部；
- 补齐：platform/headless 一等壳（单测/golden/§6A 先过它）；Linux 双壳
  默认探测（WAYLAND_DISPLAY/XDG_SESSION_TYPE）；multi-window 进整体测试；
  Services 不依赖 raster 类型（字体中性数据）；P0 台账同步与 task.specs；
  P3 生命周期冒烟；P1 数值 A/B 判据（Snapshot 全帧 diff 比例+关键区
  采样，审计 grab/注入本身与壳无关已核实）。

## 5. 坑与红线（开工前登记，实施中补充）

- 公共签名变更必须"一次编译通过"：适配器 + examples 同轮改（已按此执行）；
- host 包的 Surface/Router/keys 留在 host（平台无关），壳职责才迁出（已按此执行）；
- 现有像素契约不变（S=1 逐位、blit 开关、单 outstanding 帧、静止零帧）；
- 门禁口径不变：110 窗 + auditsDark 15 + §6A，P0 不允许任何放宽；
- **实施中补充**：
  - textdraw 默认掩版改注入后，`SetMaskProvider(nil)` 必须回落到"平台默认槽"
    （新增 `SetDefaultMaskProvider`）而不是无后端——否则测试临时换 fake 后
    静默掉字（textdraw 单测首跑红实证）；
  - `platform/windows/dwrite` 输出中性数据、由 `Services.GlyphMasks()` 注入，
    引擎核心不 import 平台实现（C17 方向不破）；
  - Window.binder 用原子快照（后台定时器 Post 与 UI 线程 Start 无锁竞争）。
