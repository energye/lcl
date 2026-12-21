# linux-backend-complete · 进度（2026-12-20）

## 状态

- 功能矩阵：`docs/wg-engine/09-LINUX-BACKEND-MATRIX.md`（对齐 GTK3/Qt5/
  Chromium 基线；实施范围与不在本轮项已列明）。
- 平台契约：`WindowState/WindowStateController/TopmostController`；
  `Spec` 增 Fullscreen/AlwaysOnTop/Min/Max；`RawEvent.WheelX`。
- X11 已实现：
  - EWMH/ICCCM：WM_CLASS/_NET_WM_PID/_NET_WM_WINDOW_TYPE/WM_NORMAL_HINTS/
    _NET_WM_STATE（MAX/FULLSCREEN/ABOVE）/WM_CHANGE_STATE/_NET_ACTIVE_WINDOW；
    初始 Maximized/Fullscreen、居中、Show=Map+Raise；
  - XKB：XKEYBOARD 扩展（注意注册名不是 "XKB"）+ GetMap 解析
    KeyTypes/KeySyms + 核心组位（state bit13-14）+ PerClientFlags
    可检测重复 + XkbMapNotify/MappingNotify 重载；wire 细节：
    preserve 类型的 KB_KEYTYPE 后附 4×nMap 字节 preserve mods（漏读从该
    类型起整段错位）、KB_KEYSYMMAP=8+4n（无 pad）、groupInfo 直接给组数
    0..4（nSyms=groups×width）；在 us / us,ru 两布局验证组选择；
  - 键盘：CapsLock/NumLock/AltGr、死键 Compose（平台/linux libxkbcommon
    适配，状态用 xkb_compose_state_get_status；feed 返回值不是状态）、
    Unicode keysym 文本、数字/标点语义键码；
  - 剪贴板：INCR 读/写、UTF8→STRING→TEXT 回退、多窗口选择所有者；
  - 多窗口：事件按 window 查表、唤醒泵遍历全部窗口、副窗关闭不退出；
  - 无 MIT-SHM：App.ensure 容忍 InitSHM 失败，Presenter core PutImage 回退；
  - Xft.dpi → 整进程 Scale + 运行时 PropertyNotify 重算（DPISink）。
- Wayland 已实现：
  - wl_data_device_manager v3 剪贴板（set_selection 参数序=source,serial；
    MIME 优先级 text/plain;charset=utf-8 > UTF8_STRING > text/plain > TEXT >
    STRING；pipe 流式；1MB 双向通过）；
  - 多窗口：pointer/keyboard 按 surface 查窗、副窗呈现泵、主窗关闭才退出；
  - xdg_toplevel SetFullscreen/UnsetFullscreen/SetMin/MaxSize；装饰
    configure 回读（client_side 切 CSD）；xdg_activation_v1（token done
    后 activate，activate 消耗 token 不得再 destroy）；
  - 多输出：registry 全量 + wl_output scale + surface.enter 每窗输出；
  - 分数缩放：wp_fractional_scale_v1 + wp_viewporter；buffer_scale=1 +
    viewport source/destination；integer output scale 兜底；
  - 键盘：seat keymap 缓存（无窗时到达不丢，enter 时安装）；重复键归一；
    Compose 死键同源；axis_value120/axis_discrete/横向轴；pointer frame。
- 探针：`linux-backend-complete`（交叉编译 + 上述架构护栏），已注册
  `wg/gate.probes.json`。
- 单测：`xkb_linux_test`（级别/组/空表）、`xkb_live_test`（XWayland
  GetMap：types=28 keys=248）、`xkcompose_live_test`（dead_acute+e→é，
  KeysymText NUL 修剪）、`raw_wheel_test`（横向滚轮）。

## VM 功能测试（2026-12-20）

工具：`wg/cmd/wg-platformtest`（selftest/pixels/states/minimize/multi/
clipboard/info），`wg/cmd/wg-xtest`（X11 XTEST / Wayland 虚拟输入）。

| 场景 | 结果 |
|---|---|
| X11 Xvfb :99 selftest | EXIT=0；clipboard 往返 OK；secondPaint=1；多窗 OK |
| X11 XWayland :0 selftest | EXIT=0；secondPaint=2；多窗 OK |
| X11 20 次无交互启动（:99） | 20/20 nonWhite=5018（PixelProbe） |
| X11 5 次无交互启动（XWayland） | 5/5 nonWhite=5018 |
| X11 无 MIT-SHM（Xvfb :98） | EXIT=0；nonWhite=5018 |
| X11 外部剪贴板 | xclip 读 app=ok；app 读 xclip=ok |
| X11 INCR 1MB 双向 | 写 xclip 读 1048577B；读 clip 1048576B |
| X11 EWMH | _NET_WM_STATE: MAXIMIZED→FULLSCREEN→空；WM_CLASS/PID/TYPE 正确；WM_NORMAL_HINTS min=400x300；WM_STATE Iconic |
| X11 Xft.dpi 运行时 | scales [1, 1.5, 1] |
| X11 XKB 键入 | WG_IME=none 下 typed=hello123；CapsLock/Shift 由 GetMap live 断言 |
| X11 多窗点击 | clicks=[second, main]（独立 XTEST 点击） |
| Wayland selftest（sway headless） | EXIT=0；clipboard OK；secondPaint=1；多窗 OK |
| Wayland 跨进程剪贴板 | writer→reader 1KB/1MB 均 OK |
| Wayland 输入 | typed=hi（虚拟键盘，xkb=true）；多窗点击 [second]/[main] 独立通过 |
| Wayland 全屏 | sway tree fullscreen_mode 0→1→0；rect 0,0,1280,1024 |
| Wayland 整数缩放 | output scale=2 → Scale=2（scale 事件 1→2） |
| XKB live（终） | :0 types=28 keys=248；us: 'a'=keycode38 width2 groups1；us,ru: groups2、group1=0x6c6（已恢复 us）；CapsLock/Shift 断言 PASS |
| CapsLock 端到端 | Xvfb 核心映射回退：CapsLock 下键入 `ABC` |
| WM_NORMAL_HINTS 类型 | xprop 显示 `WM_NORMAL_HINTS(WM_SIZE_HINTS)` min 400×300 |
| 最终 20 次启动 | 沿用修正后的 XKB/事件解码：20/20 nonWhite=5018 |

已知环境边界：
- Xvfb 无 XKEYBOARD 扩展 → X11 核心 GetKeyboardMapping 回退路径（已验证
  键入 hello123）；XWayland 走 XKB（live 测试通过）。
- sway 无 wp_fractional_scale_manager_v1；分数缩放代码路径按协议实现，
  本 VM 仅整数输出 scale 实测。
- mutter XWayland 的 _NET_WM_SYNC_REQUEST 不发送 ClientMessage（既有边界）。

## 待办

- 用户复测（X11/Wayland 功能清单按 09 矩阵）；
- 全量门禁（用户授权后）：gates 110 浅 + 15 暗、diag 矩阵、§6A；
- close + 提交（lcl/docs 分仓，不 push）。

## 2026-12-20 交互 resize 跟手（用户反馈两壳拖动卡顿）

### 根因

- X11/XWayland：拖动每步 Configure 的整帧呈现做两次全窗 GetImage 读回
  （pixmap 校验 + 窗口校验），XWayland 单次 ~2MB 往返实测 40ms/帧，
  消息线程被钉住 → 60 步拖动只出 5 帧。
- Wayland：① 每步 resize 重建 wl_shm 池（ftruncate+mmap）使呈现 6.3ms；
  ② viewport destination 钉在旧 surface 尺寸，configure 后旧缓冲不随窗
  拉伸（整数倍也启用 viewport，合成器无法自动缩放）。

### 修复

- X11：拖动中整帧 **SHM→离屏 pixmap→CopyArea**；读回校验只在启动/重新
  可见（verifyNext），过渡 replay 不读回；拖动空闲 180ms 后补一帧整屏
  重画（不读回）兜边条，松手无顿挫。
- Wayland：SHM 池 2 的幂容量预留 + `Reconfigure` 同池重建 wl_buffer；
  整数倍停用 viewport（合成器拉伸旧缓冲）；分数缩放 configure 立即
  set_destination+空提交（旧帧立即拉伸）；整数↔分数切换清 viewport。
- 引擎：`Container.LastRenderCost()` 诊断接口；`wg-platformtest` 增
  `stats` 模式（Painted/PaintUs/renderUs/sched resize 计数）。

### 实测

| 壳 | 修复前 | 修复后 |
|---|---|---|
| X11（XWayland 60 步） | 呈现 39746µs/帧；schedFrames=5/60 | 呈现 p50 0.5ms、p95 ~7ms；resizeFires 44/60（16.7ms 帧节流），schedFrames 48 |
| Wayland（sway 60Hz IPC，57 步） | 呈现 6.3ms；render p90 34.9ms；每步建池 | 呈现 p50 0.63ms；render p50 6.5ms/p90 9.0ms；resizeFires=57、presents=58 |
| 回归 | — | X11 20/20 启动 nonWhite=5018；Wayland scale=2 拖动 30 步无协议错误（最终物理=逻辑×2）；双壳 selftest/clipboard PASS |

探针：linux-backend-complete 增 resize 护栏（verifyNext/replay/idle 整帧/
SHM 全帧；Wayland OnConfigure/vpActive/空提交/viewport 清空/池复用）。
