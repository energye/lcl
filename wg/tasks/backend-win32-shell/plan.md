# backend-win32-shell 立项 · Win32 原生壳（backend-split P1）

> 状态：NEW（已立项，开工）。父任务 backend-split 的 P0 已 CLOSED
> （lcl 232c312 / docs de44c0b，门禁 tree=3cf62d2d 110/110）。本任务只做
> plan §5 P1：Win32 原生壳 + 双壳数值 A/B + 默认壳切换，不改像素语义。

## 1. 目标与边界

- 在 `wg/platform/win32` 实现 `platform.Window/App` 的纯 Go（syscall，无 cgo）
  原生壳：RegisterClassEx/WndProc/消息循环/SetCapture/TrackMouseEvent/
  WM_DPICHANGED/光标；呈现复用 DIB+脏区 BitBlt（platform/lcl/present_windows
  的逻辑平移，不 import lcl）；IME 复用 `platform/windows` 的 TSF/IMM 服务池
  与 failover（同一 Services）；字形掩版/剪贴板/系统字体/动画偏好/版本/
  计时精度全部复用 `platform/windows`。
- 选择机制：launcher 增 `--host=win32`；实现默认工厂 `wg/platform/default`
  （Windows→win32，其余 ErrNoBackend；LCL 永不隐式默认，仍显式 Wrap）。
- **验收（数值 A/B，plan §5 P1）**：同一 app 页、同客户端尺寸、同 S：
  1. 两壳各自 `app --audit failed=0`（含 zoom/主题用例）；
  2. `Container.Snapshot()` 全帧逐像素 diff 比例 ≤ 0.10%；
  3. 关键区域采样色差 ≤ 1 级；
  4. 通过后翻默认壳为 win32（launcher 缺省；`--host=lcl` 逃生），并记录。
- 非目标：P2/P3 平台；多窗原生壳示例（multi-window 保持 LCL）；GPU。

## 2. 设计

```
wg/platform/win32/
  api_windows.go   syscall procs/结构体/常量（user32/gdi32/kernel32）
  app.go           App：DPI awareness、类注册、NewWindow、Run（GetMessage 循环）、Quit
  window.go        Window：HWND、Start（binder+presenter+IME+OnClose）、WndProc trampoline
  binder.go        消息→host.Router/Normalizer、Invoke 队列、捕获/光标、DPI/尺寸、IME 转发
  presenter_windows.go  DIB 24bpp + staged/damage/闭环 BitBlt（BeginPaint HDC）
  probe_windows.go WindowPixelStats 方法（GetDC/GetPixel）
  win32_other.go   !windows 编译占位（ErrNoBackend）
wg/platform/default/
  open_windows.go  Windows→win32 App+Services
  open_other.go    ErrNoBackend
launcher           --host=lcl|win32|headless；缺省翻 win32；shot/exit 走 platform.Window
A/B 探针            wg/internal/gate/probes/shell_ab_test.go（gateprobe）
```

- 线程：App 创建 LockOSThread；消息循环在 UI 线程；GetMessage→TranslateMessage
  →DispatchMessage；WM_CLOSE→hooks.OnClose→DestroyWindow→WM_DESTROY→Quit
  （主窗）；副窗只销毁。
- 呈现：WM_PAINT → BeginPaint(hdc) → Presenter.paintTo(hdc) → EndPaint；
  PresentDone 路径 Repaint=InvalidateRect+UpdateWindow（同步，不等低优先级
  paint）；帧泵投递 wmRequestRender/wmRequestPresent/wmRequestInvoke 与 LCL
  壳同值同语义（WM_APP 区间），保证 container 的闭环/单 outstanding 原样。
- 输入：Normalizer/Router 原样；OS 捕获/TRACKMOUSEEVENT/GetKeyState 同 LCL；
  光标映射 platform.Cursor→IDC_*。DPI：GetDpiForWindow/96（fallback
  GetDpiForSystem），WM_DPICHANGED 走 Router.OnDPI→DPISink。
- IME：AttachTextInput(hwnd, services.TextInput(), scale)；WndProc 转发
  WM_IME_*/WM_KEY*，WM_CHAR 抑制队列，AfterDefault 摆位——与 LCL 壳同序。
- 默认切换：launcher 缺省 host 在 windows 上为 win32；`platform/default.Open`
  供宿主程序便捷构造；LCL 仍仅显式 `lclhost.Wrap(form)`。

## 3. 验收与门禁

1. `go build/vet ./wg/...`、checkdeps（platform/win32 + platform/default 规则）；
2. Win32 壳功能冒烟：`button --shot --host=win32`（窗口非白证据）；
3. A/B：`app --audit --host=lcl` vs `--host=win32`（同客户端尺寸 S 相同：
   Full diff ≤0.10%、关键区通道差 ≤1；两壳 failed=0）；
4. 翻默认后全量门禁（110 窗 + auditsDark 15 + 全 probes，真窗审计跑在
   win32 壳上；--host=lcl 逃生可用）；§6A 不放宽；
5. 台账：05-API-ROADMAP（win32 壳/default 工厂/C17）、coverage-audit 轮次、
   plan/progress/task、探针 covers（platform/win32、platform/default、launcher）。

## 4. 风险与对策

- 客户区尺寸口径：LCL `SetWidth/Height` 实测等于 ClientWidth/Height
  （button --shot：client=1080x1100）；Win32 用 AdjustWindowRectEx 反推外框，
  A/B 前先断言两壳 ClientSize 相同，不一致直接失败并给数值；
- 最大化：LCL WsMaximized 客户区=工作区；Win32 SW_SHOWMAXIMIZED 同口径，
  A/B 实测校准；
- A/B 非确定性（启动时序/DPI 消息）：页面截图在审计 settle 后取；两壳
  spec 注入同序；若 diff 源于尺寸/缩放不一致先判失败并定位；
- IME：TSF 线程亲和——App Run 所在线程即 UI 线程（LockOSThread）；
- 翻默认风险：保留 `--host=lcl` 与平台默认工厂单点，可快速回退。
