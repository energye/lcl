# backend-win32-shell · 进度

## 1. 实施记录（2026-12-16）

### 1.1 新增 Win32 原生壳（wg/platform/win32）

- `api_windows.go`：user32/gdi32/kernel32 syscall 声明（无 cgo）；WNDCLASSEXW/
  MSG/PAINTSTRUCT/RECT/TRACKMOUSEEVENT/BITMAPINFOHEADER；WM_APP 私有消息
  （wmRequestRender/Present/Invoke 与 LCL 壳同值）；IDC 光标枚举。
- `app.go`：NewApp（LockOSThread + PER_MONITOR_AWARE_V2 + 类注册）、
  NewWindow（AdjustWindowRectEx 客户区精确 w×h、居中、注册表关联）、
  Run（GetMessage→TranslateMessage→DispatchMessage）、Quit（PostQuitMessage）。
- `window.go`：WndProc 分发（WM_CLOSE→hooks.OnClose→DestroyWindow；
  WM_DESTROY→主窗 PostQuitMessage；WM_ERASEBKGND 吃掉；WM_SETCURSOR 应用
  语义光标；WM_PAINT→BeginPaint HDC）；Start 装配 Binder/IME/Presenter；
  **Start 时客户区重同步**（Show 先于 Start 时最大化 WM_SIZE 无 binder 可
  通知——A/B 首跑 1080×1100 vs 2880×1557 实测抓出）。
- `binder.go`：Router/Normalizer 原样复用；消息序与 LCL 壳完全一致（IME 预
  处理→Router→OS 捕获/TrackMouseEvent→DefWindowProc→IME 默认处理后置）；
  **WM_MOUSEWHEEL lParam 屏幕坐标→客户区换算**（LCL 内部已换算，原生按
  Router 客户区约定补齐）；WM_DPICHANGED 应用系统建议矩形；InvokeSync/
  Async 经 PostMessage(wmRequestInvoke)；IME 复用 windows.AttachTextInput
  （同一服务池 + TSF/IMM failover）。
- `presenter.go`：DIB 24bpp + staged/damage/闭环 presenting/missed/
  inputBreath/needsFull/suppressPost 与 platform/lcl 逐语义平移；提交目标
  换成 BeginPaint/GetDC 的 HDC；Paint/Stats/Close/PresentDone 同契约。
- `probe_windows.go`：WindowPixelStats（GetDC+GetPixel）。
- `stub_other.go`：!windows 编译占位（ErrNoBackend），linux/darwin 交叉编译过。

### 1.2 默认工厂与 launcher

- `wg/platform/default`：`Open()` Windows→win32 App+Services；其余 ErrNoBackend
  （拆包避免 壳→接口 依赖环；`platform.Open` 保留为接口包占位）。
- `platform.Spec` 增 `Maximized`；`platform.PixelProbe` 可选接口
  （lclhost.Window / win32.Window 均实现，shot 采样壳无关）。
- launcher：`--host=lcl|win32|headless`，**缺省翻 win32**（`--host=lcl` 逃生）；
  `startAudit`/`requestExit`/`startShot` 统一为 platform.Window 口径；
  `WG_AUDIT_OUT` 覆盖审计输出目录（A/B 用）；MainApp 同步多宿主。
- checkdeps：`platform/win32` platformRule；`platform/default` 放行
  platform/platform-win32/platform-windows；examples 放行 platform/default。

### 1.3 冒烟与 A/B 数值（初测）

- `button --shot --host=win32`：frames=1 painted=2、窗口非白 11379/18630、
  非背景 45317 —— 与 LCL 壳 `--shot` **逐项相同**；
- 双壳 `app --audit`：lcl failed=0 / win32 failed=0；
- **全帧 Snapshot A/B（2880×1557 最大化，S=1）**：total=4484160、
  diffAny=0（0.0000%）、maxDelta=0、grid16MaxDelta=0 —— **逐位一致**；
- 文档页/暗色冒烟（win32 壳）：button failed=0、card（--theme=dark）failed=0。

### 1.4 壳可见标识（用户提问"界面上怎么看出用哪个后端"）

- 窗口**标题栏**追加壳标识：`… · wg 功能窗 · win32 原生壳` / `… · lcl 壳`
  （不进客户区，不影响 110 窗像素基线；multi-window 标题同步 `· lcl 壳`）；
- 启动**终端日志**：`[host] 窗口壳=win32（标题栏后缀「win32 原生壳」；
  --host=lcl|win32|headless 切换）`；
- 程序化辨认：窗口类名 `WgWin32Window`（原生）vs LCL 窗体类；进程模块
  （LCL 进程额外加载 LCL/libenergy 运行时，原生壳只有系统 DLL）。

### 1.5 验收口径（用户拍板，2026-12-16）

- 双壳验证 = **app 页两后端各跑一遍 + Snapshot 逐像素对比**
  （diff=0 已达成）+ **全量 110 窗 + 暗色 15 只在缺省壳（win32）跑**；
  不做"110 窗 × 2 壳"全量双跑（同一引擎代码，壳特有面已被 app 页 A/B 覆盖；
  全量双跑只翻倍门禁时长）。
- 缺省后端：不加 `--host` = **win32 原生壳**（Windows；plan §3.2 P1 翻默认），
  `--host=lcl` 逃生、`--host=headless` 无窗出帧。

### 1.6 门禁收口（2026-12-16）

- **全量门禁 PASS**：`tree=fdffa22234fb38fc6eac15d11442db1f8ed314d7`，
  234 步全 PASS，**audits 110/110（含 auditsDark 15/15）——全部跑在缺省
  win32 壳上**（首轮即全绿）；报告 `.shots/gates/report-fdffa222….json`。
- 任务探针 `win32-shell-ab` verify PASS（tree=fc293ad6）：双壳 app 审计
  + Snapshot 逐像素对比在探针内自动执行（阈值 diff≤0.10%、grid≤1 级；
  实测 0.0000%/0 级）。
- 停用户真窗复验与提交授权；未授权不提交、不 push。
- 复验重点（win32 壳）：**真实 IME 输入**（TSF 实机首键/候选窗跟随，
  此前仅注入事件覆盖）、窗口缩放 100↔150、主题浅/暗、关窗退出协议；
  `--host=lcl` 逃生路径可对照。

## 2. 待后续轮次

1. P2 Linux（x11/wayland 纯 Go 协议壳）；
2. P3 Apple/Android（purego spike 先行）；
3. wg 迁出 lcl（独立成库）——backend-split 全部完成后单独立项。
