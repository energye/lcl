# backend-linux-x11 立项 · Linux X11 原生壳（backend-split P2 第一轮）

> 状态：NEW（已立项，开工）。父任务 backend-split 的 P0/P1 已 CLOSED
> （P1 Win32 壳 lcl 413c7e6，门禁 tree=fdffa222 110/110 全跑 win32 缺省壳）。
> 本任务按 plan §5 P2 先交付 X11 壳；Wayland 后续独立轮次。

## 1. 目标与边界

- `wg/platform/x11`：**纯 Go X11 协议**（无 cgo；unix socket）：连接/setup、
  InternAtom、CreateWindow/Map/事件掩码、MIT-SHM（ShmPutImage 脏区呈现）、
  GetKeyboardMapping、cursorfont 光标、WM_DELETE_WINDOW、XTEST（验收注入）。
- `wg/platform/linux`：平台服务（SystemUIFont 探测、Clipboard=X selections、
  **GlyphMasks= purego 调系统 FreeType（spike 实测选型）**、TextInput=nil
  （基础键流；IBus/fcitx 后补）、计时 no-op）。
- launcher：`--host=x11`；linux 构建缺省壳=x11（`platform/default`
  open_linux.go；Wayland 轮次再加会话探测）。
- **验收（plan §5 P2）**：vmrun + Ubuntu 22.04 + Xvfb 全自动：
  最小壳跑 button 静态页 + app 页 `--audit failed=0`/`--shot` 出图拉回；
  XTEST 真实注入（hover/click/drag/wheel/key）链路生效像素证据；
  headless golden 不变（Windows 侧照旧）；Windows 全量门禁口径不变
  （linux/amd64 交叉编译纳入 build 步）。
- 非目标：Wayland（下一轮）；IBus/fcitx 输入法协议；GPU；多屏。

## 2. 里程碑

- **T0 环境打通（已完成，2026-12-16）**：vmrun 客机通道
  （`MSYS_NO_PATHCONV=1`，账密 yanghy）；Xvfb :99（X.Org 1.21.1.4，
  1280×1024，-dpi 96 由验收脚本指定）；扩展 MIT-SHM/SHAPE/XFIXES/XTEST ✓；
  CJK=Noto Serif CJK SC；libfreetype 6.18.1 ✓；apt 可用（cdrom 源已禁用）。
- **T1 X11 wire**：连接（/tmp/.X11-unix/X99）+ setup 解析（screen/visual/
  pixfmt，TrueColor 24）+ 请求/回复/事件编解码 + InternAtom/ChangeProperty
  (_NET_WM_NAME)/CreateWindow/Map/Configure/事件掩码 + MIT-SHM
  （QueryVersion→Attach→ShmPutImage）+ GetKeyboardMapping + cursorfont。
  自检：linux 集成测试（`WG_X11_INTEGRATION=1`，VM 内跑）出图 PNG 拉回。
- **T2 壳**：platform/x11 Window/App（事件循环=poll(xfd, wake-pipe)；
  Expose/ConfigureNotify/Motion/Button/Key/Enter/Leave/Focus/ClientMessage）；
  binder（事件→host.RawEvent→Normalizer→sink；OS 捕获=XGrabPointer；
  光标=XC_*；DPI=Xvfb -dpi 96→S=1）；presenter（BGRA32→BGRX 行转换 +
  damage SHM PutImage + 闭环 presenting/missed/inputBreath 同语义）。
- **T3 linux 服务**：SystemUIFont（fc-list 探测，优先 Noto Sans CJK SC/
  Noto Serif CJK SC）；Clipboard（CLIPBOARD/PRIMARY UTF8_STRING 选择器）；
  GlyphMasks（purego FreeType adapter：FT_Init_FreeType/New_Face/
  Set_Pixel_Sizes/Load_Glyph/Render_Glyph→中性掩版）；TextInput nil。
- **T4 输入链路验收**：XTEST 注入工具（同协议栈，Move/Button/Wheel/Key）+
  button 页 hover/click 像素与状态证据；app 页审计。
- **T5 字形选型数据**：FreeType 掩版 vs 纯 Go 光栅评估（覆盖率连续性/
  亚像素/性能），数据交用户拍板。
- **T6 收口**：探针（covers platform/x11、platform/linux、launcher）、
  §6A（Windows 侧不回归）、台账（05-API-ROADMAP/coverage-audit）、close。

## 3. 关键语义（与 Windows 壳对齐）

- 帧线程 Submit → staged（BGRA32 预乘）；UI 线程（X 连接唯一使用者）经
  唤醒管道执行 PutImage；闭环槽/慢帧 inputBreath/needsFull 与 Win32 壳同值；
- 输入：X 事件时间戳（event.Time → UnixMilli，禁处理时刻）；连击由
  Normalizer 按 500ms/4DIP 合成；滚轮 button 4/5（垂直）6/7（水平）；
  Enter/Leave 用 LeaveNotify/EnterNotify 等价 TrackMouseEvent；
- 捕获：ButtonPress→XGrabPointer（owner_events=False），全抬起→Ungrab；
  Grab 中断（NotifyGrab/Ungrab 他人的 GrabNotify）→ PointerCancel；
- 关窗：WM_DELETE_WINDOW→hooks.OnClose→DestroyWindow；无 WM 的 Xvfb 下
  接受进程退出回收；
- DPI：S=1 由 Xvfb `-dpi 96` 固定（真实桌面 = Xft.dpi/96，后续轮次）。

## 4. 风险与对策

- X11 协议手工实现面大：以 Xvfb+xdpyinfo 交叉验证每个请求（错误以
  XError 事件回读，测试即失败）；先最小路径后补能力；
- SHM 不可用环境：回退 PutImage（非 SHM）路径（MIT-SHM 探测）；
- 字体差异导致像素与 Windows 不可比：P2 只做 linux 侧自洽验收
  （页面结构/交互/无降级/非背景像素），跨平台像素基线不在 plan 口径内；
- 键盘映射差异：keysym→input.KeyCode 表覆盖常见键；文本经 keysym→rune。
